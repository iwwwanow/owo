// Package events implements the core-owned durable event outbox and delivery
// store backed by SQLite. Events are recorded transactionally together with one
// pending delivery row per subscribed module.
//
// Delivery is at-least-once: a delivery is marked delivered only after the
// callback returns nil. A crash or failed update after the callback can deliver
// the same event again with the same EventID, so consumers must be idempotent
// by EventID.
package events

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/iwwwanow/owo/internal/packages/domain"
	_ "modernc.org/sqlite"
)

// Event names, payload sources and internal defaults.
const (
	ResourceChanged = "resource.changed"
	ResourceDeleted = "resource.deleted"
	InstanceStarted = "instance.started"
	SourceGit       = "git"

	schemaVersion      = 1
	defaultMaxAttempts = 5
	defaultBackoffMin  = time.Second
	defaultBackoffMax  = 5 * time.Minute
	defaultRunInterval = time.Second
	dispatchBatchSize  = 100

	statusPending   = "pending"
	statusDelivered = "delivered"
	statusDead      = "dead"

	removedSubscriberError = "subscriber removed"
)

const (
	migrateEventsSQL = `CREATE TABLE IF NOT EXISTS events (
		event_id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		payload TEXT NOT NULL,
		created_at TEXT NOT NULL
	)`
	migrateDeliveriesSQL = `CREATE TABLE IF NOT EXISTS deliveries (
		event_id TEXT NOT NULL,
		subscriber TEXT NOT NULL,
		status TEXT NOT NULL,
		attempts INTEGER NOT NULL DEFAULT 0,
		next_attempt_at TEXT NOT NULL,
		last_error TEXT NOT NULL DEFAULT '',
		delivered_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (event_id, subscriber)
	)`
	migrateIndexSQL = `CREATE INDEX IF NOT EXISTS idx_deliveries_status_next_attempt
		ON deliveries (status, next_attempt_at)`
)

// Test seams for failure paths that are otherwise hard to trigger.
var (
	sqlOpen     = sql.Open
	randRead    = rand.Read
	jsonMarshal = json.Marshal
	txCommit    = func(tx *sql.Tx) error { return tx.Commit() }
)

// Options configures the durable event store.
type Options struct {
	DBPath      string
	Clock       func() time.Time
	Logger      *slog.Logger
	MaxAttempts int
	BackoffMin  time.Duration
	BackoffMax  time.Duration
}

// Delivery is one pending event delivery for a subscriber.
type Delivery struct {
	EventID    string
	Name       string
	Subscriber string
	Payload    map[string]any
	Attempts   int
}

// Store is a SQLite-backed durable event outbox and delivery store.
type Store struct {
	db          *sql.DB
	clock       func() time.Time
	logger      *slog.Logger
	maxAttempts int
	backoffMin  time.Duration
	backoffMax  time.Duration
	subMu       sync.RWMutex
	subs        map[string]map[string]struct{}
	dispatchMu  sync.Mutex
}

// Open opens or creates the event database and applies the v1 schema.
func Open(opts Options) (*Store, error) {
	if opts.DBPath == "" {
		return nil, errors.New("events: empty db path")
	}
	if opts.Clock == nil {
		opts.Clock = time.Now
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.MaxAttempts <= 0 {
		opts.MaxAttempts = defaultMaxAttempts
	}
	if opts.BackoffMin <= 0 {
		opts.BackoffMin = defaultBackoffMin
	}
	if opts.BackoffMax <= 0 {
		opts.BackoffMax = defaultBackoffMax
	}
	if opts.BackoffMax < opts.BackoffMin {
		opts.BackoffMax = opts.BackoffMin
	}
	if err := os.MkdirAll(filepath.Dir(opts.DBPath), 0o755); err != nil {
		return nil, fmt.Errorf("events: create db dir: %w", err)
	}
	db, err := sqlOpen("sqlite", opts.DBPath)
	if err != nil {
		return nil, fmt.Errorf("events: open db: %w", err)
	}
	db.SetMaxOpenConns(1)
	store := &Store{
		db:          db,
		clock:       opts.Clock,
		logger:      opts.Logger,
		maxAttempts: opts.MaxAttempts,
		backoffMin:  opts.BackoffMin,
		backoffMax:  opts.BackoffMax,
		subs:        make(map[string]map[string]struct{}),
	}
	if err := store.init(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func (s *Store) init() error {
	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA busy_timeout=5000",
		"PRAGMA synchronous=NORMAL",
	} {
		if _, err := s.db.Exec(pragma); err != nil {
			return fmt.Errorf("events: init db pragma: %w", err)
		}
	}
	var version int
	_ = s.db.QueryRow("PRAGMA user_version").Scan(&version)
	if version > schemaVersion {
		return fmt.Errorf("events: unsupported schema version %d", version)
	}
	if version == schemaVersion {
		return nil
	}
	for _, stmt := range []string{
		migrateEventsSQL,
		migrateDeliveriesSQL,
		migrateIndexSQL,
		"PRAGMA user_version = 1",
	} {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("events: migrate schema: %w", err)
		}
	}
	return nil
}

// Close closes the underlying database.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) now() time.Time {
	return s.clock().UTC()
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func parseTime(value string) (time.Time, error) {
	return time.Parse(time.RFC3339Nano, value)
}

func newEventID() (string, error) {
	var raw [16]byte
	if _, err := randRead(raw[:]); err != nil {
		return "", fmt.Errorf("events: generate event id: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}

// RecordResourceChanges validates source and paths and records one
// resource.changed event per path.
func (s *Store) RecordResourceChanges(source string, paths []string) (int, error) {
	return s.recordPathEvents(source, paths, ResourceChanged)
}

// RecordResourceDeletes validates source and paths and records one
// resource.deleted event per path.
func (s *Store) RecordResourceDeletes(source string, paths []string) (int, error) {
	return s.recordPathEvents(source, paths, ResourceDeleted)
}

func (s *Store) recordPathEvents(source string, paths []string, name string) (int, error) {
	if source != SourceGit {
		return 0, fmt.Errorf("events: unsupported event source %q", source)
	}
	for _, path := range paths {
		if !domain.ValidGitPath(path) {
			return 0, fmt.Errorf("events: invalid event path %q", path)
		}
	}
	if len(paths) == 0 {
		return 0, nil
	}
	payloads := make([]map[string]string, len(paths))
	for i, path := range paths {
		payloads[i] = map[string]string{"source": source, "path": path}
	}
	if err := s.recordEvents(name, payloads); err != nil {
		return 0, err
	}
	return len(paths), nil
}

// RecordInstanceStarted records the instance.started event.
func (s *Store) RecordInstanceStarted() error {
	return s.recordEvents(InstanceStarted, []map[string]string{{}})
}

// Emit records one catalog event emitted by a module or other producer.
func (s *Store) Emit(name string, payload map[string]any) error {
	switch name {
	case ResourceChanged, ResourceDeleted, InstanceStarted:
	default:
		return fmt.Errorf("events: unknown event name %q", name)
	}
	body := map[string]any{}
	for key, value := range payload {
		body[key] = value
	}
	return s.recordPayloads(name, []any{body})
}

func (s *Store) recordEvents(name string, payloads []map[string]string) error {
	items := make([]any, len(payloads))
	for i := range payloads {
		items[i] = payloads[i]
	}
	return s.recordPayloads(name, items)
}

func (s *Store) recordPayloads(name string, payloads []any) error {
	if len(payloads) == 0 {
		return nil
	}
	s.subMu.RLock()
	defer s.subMu.RUnlock()

	now := s.now()
	createdAt := formatTime(now)
	tx, err := s.db.BeginTx(context.Background(), nil)
	if err != nil {
		return fmt.Errorf("events: begin record tx: %w", err)
	}
	for _, payload := range payloads {
		if _, err := s.insertEventTx(tx, name, payload, createdAt, now); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	if err := txCommit(tx); err != nil {
		return fmt.Errorf("events: commit record tx: %w", err)
	}
	return nil
}

func (s *Store) insertEventTx(tx *sql.Tx, name string, payload any, createdAt string, now time.Time) (string, error) {
	raw, err := jsonMarshal(payload)
	if err != nil {
		return "", fmt.Errorf("events: encode payload: %w", err)
	}
	eventID, err := newEventID()
	if err != nil {
		return "", err
	}
	if _, err := tx.Exec(`INSERT INTO events (event_id, name, payload, created_at) VALUES (?, ?, ?, ?)`,
		eventID, name, string(raw), createdAt); err != nil {
		return "", fmt.Errorf("events: insert event: %w", err)
	}
	nextAttemptAt := formatTime(now)
	for _, subscriber := range s.subscribersFor(name) {
		if _, err := tx.Exec(`INSERT INTO deliveries
			(event_id, subscriber, status, attempts, next_attempt_at, last_error, delivered_at)
			VALUES (?, ?, ?, 0, ?, '', '')`,
			eventID, subscriber, statusPending, nextAttemptAt); err != nil {
			return "", fmt.Errorf("events: insert delivery: %w", err)
		}
	}
	return eventID, nil
}

// subscribersFor must be called with subMu held for reading or writing.
func (s *Store) subscribersFor(name string) []string {
	var out []string
	for subscriber, names := range s.subs {
		if _, ok := names[name]; ok {
			out = append(out, subscriber)
		}
	}
	sort.Strings(out)
	return out
}

func placeholders(n int) string {
	return strings.Repeat("?,", n-1) + "?"
}

// SyncSubscribers atomically replaces the active subscriber map. Future events
// are delivered only to modules present in subs. Pending deliveries belonging
// to removed subscribers are marked dead.
func (s *Store) SyncSubscribers(subs map[string][]string) error {
	normalized := make(map[string]map[string]struct{}, len(subs))
	names := make([]string, 0, len(subs))
	for subscriber, eventNames := range subs {
		set := make(map[string]struct{}, len(eventNames))
		for _, name := range eventNames {
			set[name] = struct{}{}
		}
		normalized[subscriber] = set
		names = append(names, subscriber)
	}
	sort.Strings(names)

	s.subMu.Lock()
	defer s.subMu.Unlock()

	tx, err := s.db.BeginTx(context.Background(), nil)
	if err != nil {
		return fmt.Errorf("events: begin sync subscribers tx: %w", err)
	}
	selectQuery := `SELECT event_id, subscriber FROM deliveries WHERE status = ?`
	selectArgs := []any{statusPending}
	if len(names) > 0 {
		selectQuery += ` AND subscriber NOT IN (` + placeholders(len(names)) + `)`
		for _, name := range names {
			selectArgs = append(selectArgs, name)
		}
	}
	rows, err := tx.Query(selectQuery, selectArgs...)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("events: query pending subscribers: %w", err)
	}
	type pendingRef struct {
		eventID    string
		subscriber string
	}
	var removed []pendingRef
	for rows.Next() {
		var ref pendingRef
		if err := rows.Scan(&ref.eventID, &ref.subscriber); err != nil {
			_ = rows.Close()
			_ = tx.Rollback()
			return fmt.Errorf("events: scan pending subscriber: %w", err)
		}
		removed = append(removed, ref)
	}
	_ = rows.Close()
	if len(removed) > 0 {
		updateQuery := `UPDATE deliveries SET status = ?, last_error = ? WHERE status = ?`
		updateArgs := []any{statusDead, removedSubscriberError, statusPending}
		if len(names) > 0 {
			updateQuery += ` AND subscriber NOT IN (` + placeholders(len(names)) + `)`
			for _, name := range names {
				updateArgs = append(updateArgs, name)
			}
		}
		if _, err := tx.Exec(updateQuery, updateArgs...); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("events: dead-letter removed subscribers: %w", err)
		}
	}
	if err := txCommit(tx); err != nil {
		return fmt.Errorf("events: commit sync subscribers tx: %w", err)
	}
	s.subs = normalized
	for _, ref := range removed {
		s.logger.Warn("events: dead-lettered pending delivery for removed subscriber",
			"event_id", ref.eventID, "subscriber", ref.subscriber)
	}
	return nil
}

// PendingCount returns the number of deliveries still waiting for delivery.
func (s *Store) PendingCount() (int, error) {
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM deliveries WHERE status = ?`, statusPending).Scan(&count); err != nil {
		return 0, fmt.Errorf("events: count pending deliveries: %w", err)
	}
	return count, nil
}

func (s *Store) backoff(attempts int) time.Duration {
	delay := s.backoffMin
	for i := 1; i < attempts; i++ {
		if delay >= s.backoffMax/2 {
			return s.backoffMax
		}
		delay *= 2
	}
	if delay > s.backoffMax {
		return s.backoffMax
	}
	return delay
}

// DispatchOnce delivers up to one batch of due pending deliveries. The
// callback receives the same EventID across retries and subscribers.
func (s *Store) DispatchOnce(ctx context.Context, deliver func(context.Context, Delivery) error) (int, error) {
	if deliver == nil {
		return 0, errors.New("events: deliver callback is nil")
	}
	s.dispatchMu.Lock()
	defer s.dispatchMu.Unlock()

	now := s.now()
	rows, err := s.db.QueryContext(ctx, `
		SELECT d.event_id, d.subscriber, d.attempts, d.next_attempt_at, e.name, e.payload
		FROM deliveries d
		JOIN events e ON e.event_id = d.event_id
		WHERE d.status = ?
		ORDER BY e.rowid, d.rowid`, statusPending)
	if err != nil {
		return 0, fmt.Errorf("events: query pending deliveries: %w", err)
	}
	type pendingDelivery struct {
		delivery   Delivery
		payloadErr error
	}
	due := make([]pendingDelivery, 0)
	for rows.Next() {
		var (
			d        Delivery
			attempts int
			nextAt   string
			payload  string
		)
		if err := rows.Scan(&d.EventID, &d.Subscriber, &attempts, &nextAt, &d.Name, &payload); err != nil {
			_ = rows.Close()
			return 0, fmt.Errorf("events: scan pending delivery: %w", err)
		}
		d.Attempts = attempts
		parsedNext, err := parseTime(nextAt)
		if err != nil {
			_ = rows.Close()
			return 0, fmt.Errorf("events: parse next attempt time: %w", err)
		}
		if parsedNext.After(now) {
			continue
		}
		d.Payload = map[string]any{}
		var payloadErr error
		if err := json.Unmarshal([]byte(payload), &d.Payload); err != nil {
			payloadErr = fmt.Errorf("events: decode payload: %w", err)
		}
		due = append(due, pendingDelivery{delivery: d, payloadErr: payloadErr})
		if len(due) >= dispatchBatchSize {
			break
		}
	}
	_ = rows.Close()

	processed := 0
	for _, item := range due {
		if err := ctx.Err(); err != nil {
			return processed, err
		}
		d := item.delivery
		deliverErr := item.payloadErr
		if deliverErr == nil {
			deliverErr = deliver(ctx, d)
		}
		if deliverErr == nil {
			if _, err := s.db.ExecContext(context.WithoutCancel(ctx),
				`UPDATE deliveries SET status = ?, delivered_at = ? WHERE event_id = ? AND subscriber = ?`,
				statusDelivered, formatTime(s.now()), d.EventID, d.Subscriber); err != nil {
				return processed, fmt.Errorf("events: mark delivered: %w", err)
			}
			processed++
			continue
		}
		newAttempts := d.Attempts + 1
		if newAttempts >= s.maxAttempts {
			if _, err := s.db.ExecContext(context.WithoutCancel(ctx),
				`UPDATE deliveries SET status = ?, attempts = ?, last_error = ? WHERE event_id = ? AND subscriber = ?`,
				statusDead, newAttempts, deliverErr.Error(), d.EventID, d.Subscriber); err != nil {
				return processed, fmt.Errorf("events: mark dead-letter: %w", err)
			}
			s.logger.Warn("events: delivery dead-lettered",
				"event_id", d.EventID, "name", d.Name, "subscriber", d.Subscriber,
				"attempts", newAttempts, "error", deliverErr.Error())
			processed++
			continue
		}
		nextAttemptAt := formatTime(s.now().Add(s.backoff(newAttempts)))
		if _, err := s.db.ExecContext(ctx,
			`UPDATE deliveries SET attempts = ?, next_attempt_at = ?, last_error = ? WHERE event_id = ? AND subscriber = ?`,
			newAttempts, nextAttemptAt, deliverErr.Error(), d.EventID, d.Subscriber); err != nil {
			return processed, fmt.Errorf("events: reschedule delivery: %w", err)
		}
		s.logger.Warn("events: delivery failed, will retry",
			"event_id", d.EventID, "name", d.Name, "subscriber", d.Subscriber,
			"attempts", newAttempts, "error", deliverErr.Error())
		processed++
	}
	return processed, nil
}

// Run dispatches due deliveries on a ticker until ctx is canceled.
func (s *Store) Run(ctx context.Context, interval time.Duration, deliver func(context.Context, Delivery) error) {
	if interval <= 0 {
		interval = defaultRunInterval
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, err := s.DispatchOnce(ctx, deliver); err != nil && ctx.Err() == nil {
				s.logger.Error("events: dispatch failed", "error", err)
			}
		}
	}
}

// Event is a recorded event with a string payload for inspection/tests.
type Event struct {
	Name    string
	Payload map[string]string
	At      time.Time
}

// Events returns recorded events ordered by insertion.
func (s *Store) Events() []Event {
	rows, err := s.db.Query(`SELECT name, payload, created_at FROM events ORDER BY rowid`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var name, payload, createdAt string
		if err := rows.Scan(&name, &payload, &createdAt); err != nil {
			return out
		}
		var values map[string]any
		_ = json.Unmarshal([]byte(payload), &values)
		flat := make(map[string]string, len(values))
		for k, v := range values {
			if text, ok := v.(string); ok {
				flat[k] = text
			}
		}
		at, _ := parseTime(createdAt)
		out = append(out, Event{Name: name, Payload: flat, At: at})
	}
	return out
}
