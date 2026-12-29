package events

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

type clockBox struct {
	t time.Time
}

func (c *clockBox) Now() time.Time {
	return c.t
}

func (c *clockBox) Advance(d time.Duration) {
	c.t = c.t.Add(d)
}

func newTestStore(t *testing.T, opts Options) *Store {
	t.Helper()
	if opts.DBPath == "" {
		opts.DBPath = filepath.Join(t.TempDir(), "events.db")
	}
	s, err := Open(opts)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

type deliveryRow struct {
	eventID       string
	subscriber    string
	status        string
	attempts      int
	nextAttemptAt string
	lastError     string
	deliveredAt   string
}

func listDeliveries(t *testing.T, s *Store) []deliveryRow {
	t.Helper()
	rows, err := s.db.Query(`SELECT event_id, subscriber, status, attempts, next_attempt_at, last_error, delivered_at
		FROM deliveries ORDER BY rowid`)
	if err != nil {
		t.Fatalf("query deliveries: %v", err)
	}
	defer rows.Close()
	var out []deliveryRow
	for rows.Next() {
		var row deliveryRow
		if err := rows.Scan(&row.eventID, &row.subscriber, &row.status, &row.attempts, &row.nextAttemptAt, &row.lastError, &row.deliveredAt); err != nil {
			t.Fatalf("scan delivery: %v", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate deliveries: %v", err)
	}
	return out
}

func listEventRows(t *testing.T, s *Store) []struct {
	id, name, payload, createdAt string
} {
	t.Helper()
	rows, err := s.db.Query(`SELECT event_id, name, payload, created_at FROM events ORDER BY rowid`)
	if err != nil {
		t.Fatalf("query events: %v", err)
	}
	defer rows.Close()
	var out []struct {
		id, name, payload, createdAt string
	}
	for rows.Next() {
		var row struct {
			id, name, payload, createdAt string
		}
		if err := rows.Scan(&row.id, &row.name, &row.payload, &row.createdAt); err != nil {
			t.Fatalf("scan event: %v", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate events: %v", err)
	}
	return out
}

func TestOpenValidationAndDefaults(t *testing.T) {
	if _, err := Open(Options{}); err == nil {
		t.Fatal("empty DBPath expected error")
	}

	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatalf("write blocker: %v", err)
	}
	if _, err := Open(Options{DBPath: filepath.Join(blocker, "events.db")}); err == nil {
		t.Fatal("mkdir failure expected error")
	}

	origOpen := sqlOpen
	sqlOpen = func(string, string) (*sql.DB, error) { return nil, errors.New("open failed") }
	_, err := Open(Options{DBPath: filepath.Join(t.TempDir(), "events.db")})
	sqlOpen = origOpen
	if err == nil || !strings.Contains(err.Error(), "open failed") {
		t.Fatalf("sqlOpen failure = %v", err)
	}

	if _, err := Open(Options{DBPath: t.TempDir()}); err == nil {
		t.Fatal("invalid sqlite path expected error")
	}

	store := newTestStore(t, Options{})
	if store.clock == nil || store.logger == nil {
		t.Fatal("default clock and logger must be set")
	}
	if store.maxAttempts != defaultMaxAttempts || store.backoffMin != defaultBackoffMin || store.backoffMax != defaultBackoffMax {
		t.Fatalf("defaults = max %d min %v max %v", store.maxAttempts, store.backoffMin, store.backoffMax)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	var nilStore *Store
	if err := nilStore.Close(); err != nil {
		t.Fatalf("nil Store Close: %v", err)
	}
	if err := (&Store{}).Close(); err != nil {
		t.Fatalf("empty Store Close: %v", err)
	}

	versionPath := filepath.Join(t.TempDir(), "version.db")
	versionStore, err := Open(Options{DBPath: versionPath})
	if err != nil {
		t.Fatalf("Open version db: %v", err)
	}
	if _, err := versionStore.db.Exec("PRAGMA user_version = 2"); err != nil {
		t.Fatalf("set user_version: %v", err)
	}
	if err := versionStore.Close(); err != nil {
		t.Fatalf("close version db: %v", err)
	}
	if _, err := Open(Options{DBPath: versionPath}); err == nil || !strings.Contains(err.Error(), "unsupported schema version") {
		t.Fatalf("future schema version = %v", err)
	}

	migratePath := filepath.Join(t.TempDir(), "migrate.db")
	raw, err := sql.Open("sqlite", migratePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`CREATE TABLE deliveries (x TEXT)`); err != nil {
		t.Fatal(err)
	}
	_ = raw.Close()
	if _, err := Open(Options{DBPath: migratePath}); err == nil || !strings.Contains(err.Error(), "migrate schema") {
		t.Fatalf("migration schema failure = %v", err)
	}
}

func TestRecordEventsAndPersistence(t *testing.T) {
	fixed := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	clk := &clockBox{t: fixed}
	dbPath := filepath.Join(t.TempDir(), "events.db")
	s, err := Open(Options{DBPath: dbPath, Clock: clk.Now})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := s.SyncSubscribers(map[string][]string{
		"mod/a": {ResourceChanged, ResourceDeleted, InstanceStarted},
		"mod/b": {InstanceStarted},
		"mod/c": {ResourceChanged},
	}); err != nil {
		t.Fatalf("SyncSubscribers: %v", err)
	}

	count, err := s.RecordResourceChanges(SourceGit, []string{"repo/a", "repo/b"})
	if err != nil || count != 2 {
		t.Fatalf("RecordResourceChanges = %d, %v", count, err)
	}
	if pending, err := s.PendingCount(); err != nil || pending != 4 {
		t.Fatalf("pending after changes = %d, %v", pending, err)
	}

	if _, err := s.RecordResourceChanges("other", []string{"repo/x"}); err == nil {
		t.Fatal("unsupported source expected error")
	}
	if _, err := s.RecordResourceChanges(SourceGit, []string{"../bad"}); err == nil {
		t.Fatal("invalid path expected error")
	}
	if count, err := s.RecordResourceChanges(SourceGit, nil); err != nil || count != 0 {
		t.Fatalf("empty paths = %d, %v", count, err)
	}
	if _, err := s.RecordResourceDeletes("other", nil); err == nil {
		t.Fatal("unsupported source with empty paths expected error")
	}
	if count, err := s.RecordResourceDeletes(SourceGit, []string{"repo/a"}); err != nil || count != 1 {
		t.Fatalf("RecordResourceDeletes = %d, %v", count, err)
	}
	if pending, err := s.PendingCount(); err != nil || pending != 5 {
		t.Fatalf("pending after delete = %d, %v", pending, err)
	}
	if err := s.RecordInstanceStarted(); err != nil {
		t.Fatalf("RecordInstanceStarted: %v", err)
	}
	if pending, err := s.PendingCount(); err != nil || pending != 7 {
		t.Fatalf("pending after start = %d, %v", pending, err)
	}

	events := listEventRows(t, s)
	if len(events) != 4 {
		t.Fatalf("events = %d, want 4", len(events))
	}
	wantNames := []string{ResourceChanged, ResourceChanged, ResourceDeleted, InstanceStarted}
	for i, event := range events {
		if event.name != wantNames[i] {
			t.Fatalf("event[%d].name = %q, want %q", i, event.name, wantNames[i])
		}
		if event.createdAt != formatTime(fixed) {
			t.Fatalf("event[%d].createdAt = %q", i, event.createdAt)
		}
		if len(event.id) != 32 {
			t.Fatalf("event[%d].id = %q, want 32 hex chars", i, event.id)
		}
	}
	if !strings.Contains(events[0].payload, `"source":"git"`) || !strings.Contains(events[0].payload, `"path":"repo/a"`) {
		t.Fatalf("change payload = %q", events[0].payload)
	}
	if events[3].payload != `{}` {
		t.Fatalf("instance.started payload = %q", events[3].payload)
	}
	seenIDs := map[string]bool{}
	for _, event := range events {
		if seenIDs[event.id] {
			t.Fatalf("duplicate event id %q", event.id)
		}
		seenIDs[event.id] = true
	}

	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	s2, err := Open(Options{DBPath: dbPath, Clock: clk.Now})
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	t.Cleanup(func() { _ = s2.Close() })
	if pending, err := s2.PendingCount(); err != nil || pending != 7 {
		t.Fatalf("pending after reopen = %d, %v", pending, err)
	}
	if count, err := s2.RecordResourceChanges(SourceGit, []string{"repo/z"}); err != nil || count != 1 {
		t.Fatalf("record without subscribers = %d, %v", count, err)
	}
	if pending, err := s2.PendingCount(); err != nil || pending != 7 {
		t.Fatalf("pending after subscriberless record = %d, %v", pending, err)
	}

	type deliveryKey struct {
		name    string
		path    string
		payload string
	}
	idsByKey := map[deliveryKey]string{}
	delivered := 0
	callback := func(_ context.Context, d Delivery) error {
		delivered++
		if len(d.EventID) != 32 {
			t.Fatalf("delivery event id = %q", d.EventID)
		}
		if d.Payload == nil {
			t.Fatalf("delivery payload is nil for %s", d.Name)
		}
		key := deliveryKey{name: d.Name}
		if d.Name == ResourceChanged || d.Name == ResourceDeleted {
			source, _ := d.Payload["source"].(string)
			path, _ := d.Payload["path"].(string)
			if source != SourceGit {
				t.Fatalf("payload source = %v", d.Payload["source"])
			}
			key.path = path
		} else if len(d.Payload) != 0 {
			t.Fatalf("instance.started payload = %v", d.Payload)
		}
		if prev, ok := idsByKey[key]; ok && prev != d.EventID {
			t.Fatalf("event id for %+v changed: %s vs %s", key, prev, d.EventID)
		}
		idsByKey[key] = d.EventID
		return nil
	}
	processed, err := s2.DispatchOnce(context.Background(), callback)
	if err != nil || processed != 7 {
		t.Fatalf("DispatchOnce = %d, %v", processed, err)
	}
	if delivered != 7 {
		t.Fatalf("delivered = %d, want 7", delivered)
	}
	for _, row := range listDeliveries(t, s2) {
		if row.status != statusDelivered || row.deliveredAt != formatTime(fixed) {
			t.Fatalf("delivered row = %+v", row)
		}
	}
	if pending, err := s2.PendingCount(); err != nil || pending != 0 {
		t.Fatalf("pending after dispatch = %d, %v", pending, err)
	}
	if processed, err := s2.DispatchOnce(context.Background(), callback); err != nil || processed != 0 {
		t.Fatalf("second DispatchOnce = %d, %v", processed, err)
	}
}

func TestSyncSubscribersDeadLettersRemoved(t *testing.T) {
	fixed := time.Date(2026, 12, 29, 13, 0, 0, 0, time.UTC)
	s := newTestStore(t, Options{Clock: func() time.Time { return fixed }})
	if err := s.SyncSubscribers(map[string][]string{
		"mod/a": {ResourceChanged},
		"mod/b": {ResourceChanged},
	}); err != nil {
		t.Fatalf("SyncSubscribers: %v", err)
	}
	if _, err := s.RecordResourceChanges(SourceGit, []string{"repo/a"}); err != nil {
		t.Fatalf("record: %v", err)
	}
	if err := s.SyncSubscribers(map[string][]string{
		"mod/a": {ResourceChanged},
		"mod/c": {ResourceChanged},
		"mod/d": {ResourceChanged, ResourceChanged},
	}); err != nil {
		t.Fatalf("SyncSubscribers remove: %v", err)
	}
	rows := listDeliveries(t, s)
	if len(rows) != 2 {
		t.Fatalf("deliveries = %d, want 2", len(rows))
	}
	removedFound := false
	for _, row := range rows {
		switch row.subscriber {
		case "mod/a":
			if row.status != statusPending {
				t.Fatalf("mod/a row = %+v", row)
			}
		case "mod/b":
			removedFound = true
			if row.status != statusDead || row.lastError != removedSubscriberError || row.attempts != 0 ||
				row.nextAttemptAt != formatTime(fixed) || row.deliveredAt != "" {
				t.Fatalf("mod/b row = %+v", row)
			}
		default:
			t.Fatalf("unexpected subscriber %q", row.subscriber)
		}
	}
	if !removedFound {
		t.Fatal("removed subscriber row not found")
	}
	if pending, err := s.PendingCount(); err != nil || pending != 1 {
		t.Fatalf("pending after removal = %d, %v", pending, err)
	}

	if _, err := s.RecordResourceChanges(SourceGit, []string{"repo/b"}); err != nil {
		t.Fatalf("record after removal: %v", err)
	}
	if pending, err := s.PendingCount(); err != nil || pending != 4 {
		t.Fatalf("pending after new event = %d, %v", pending, err)
	}
	rows = listDeliveries(t, s)
	seenNew := false
	for _, row := range rows {
		if row.subscriber == "mod/b" && row.eventID != rows[0].eventID {
			t.Fatal("removed subscriber received a new delivery")
		}
		if row.subscriber == "mod/a" && row.status == statusPending && row.eventID != rows[0].eventID {
			seenNew = true
		}
	}
	if !seenNew {
		t.Fatal("active subscriber missing new pending delivery")
	}
	if err := s.SyncSubscribers(map[string][]string{}); err != nil {
		t.Fatalf("clear subscribers: %v", err)
	}
	if pending, err := s.PendingCount(); err != nil || pending != 0 {
		t.Fatalf("pending after clear = %d, %v", pending, err)
	}
	for _, row := range listDeliveries(t, s) {
		if row.status != statusDead || row.lastError != removedSubscriberError {
			t.Fatalf("row after clear = %+v", row)
		}
	}

	if err := s.SyncSubscribers(map[string][]string{"mod/d": {ResourceChanged, ResourceChanged}}); err != nil {
		t.Fatalf("re-add duplicate subscription: %v", err)
	}
	if _, err := s.RecordResourceChanges(SourceGit, []string{"repo/c"}); err != nil {
		t.Fatalf("record dedup: %v", err)
	}
	if pending, err := s.PendingCount(); err != nil || pending != 1 {
		t.Fatalf("pending after dedup subscription = %d, %v", pending, err)
	}

	broken := newTestStore(t, Options{})
	if err := broken.db.Close(); err != nil {
		t.Fatalf("close broken db: %v", err)
	}
	if err := broken.SyncSubscribers(nil); err == nil {
		t.Fatal("closed db SyncSubscribers expected error")
	}

	commitStore := newTestStore(t, Options{})
	origCommit := txCommit
	txCommit = func(tx *sql.Tx) error {
		_ = tx.Rollback()
		return errors.New("commit failed")
	}
	err := commitStore.SyncSubscribers(nil)
	txCommit = origCommit
	if err == nil || !strings.Contains(err.Error(), "commit failed") {
		t.Fatalf("sync commit failure = %v", err)
	}

	triggerStore := newTestStore(t, Options{})
	if err := triggerStore.SyncSubscribers(map[string][]string{"mod/x": {ResourceChanged}}); err != nil {
		t.Fatalf("trigger store sync: %v", err)
	}
	if _, err := triggerStore.RecordResourceChanges(SourceGit, []string{"repo/x"}); err != nil {
		t.Fatalf("trigger store record: %v", err)
	}
	if _, err := triggerStore.db.Exec(`CREATE TRIGGER block_delivery_update BEFORE UPDATE ON deliveries
		BEGIN SELECT RAISE(ABORT, 'blocked'); END`); err != nil {
		t.Fatalf("create trigger: %v", err)
	}
	if err := triggerStore.SyncSubscribers(nil); err == nil || !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("sync update failure = %v", err)
	}
}

func TestDispatchBackoffDeadLetterAndSuccess(t *testing.T) {
	t0 := time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC)
	clk := &clockBox{t: t0}
	s := newTestStore(t, Options{
		Clock:       clk.Now,
		MaxAttempts: 3,
		BackoffMin:  time.Second,
		BackoffMax:  4 * time.Second,
	})
	if err := s.SyncSubscribers(map[string][]string{"mod/a": {ResourceChanged}}); err != nil {
		t.Fatalf("SyncSubscribers: %v", err)
	}
	if _, err := s.RecordResourceChanges(SourceGit, []string{"repo/a"}); err != nil {
		t.Fatalf("record: %v", err)
	}
	if _, err := s.DispatchOnce(context.Background(), nil); err == nil {
		t.Fatal("nil callback expected error")
	}

	var eventIDs []string
	var attemptsSeen []int
	fail := func(_ context.Context, d Delivery) error {
		eventIDs = append(eventIDs, d.EventID)
		attemptsSeen = append(attemptsSeen, d.Attempts)
		if d.Payload["path"] != "repo/a" || d.Payload["source"] != "git" {
			t.Fatalf("payload = %v", d.Payload)
		}
		return errors.New("boom")
	}

	if processed, err := s.DispatchOnce(context.Background(), fail); err != nil || processed != 1 {
		t.Fatalf("first dispatch = %d, %v", processed, err)
	}
	rows := listDeliveries(t, s)
	if rows[0].status != statusPending || rows[0].attempts != 1 || rows[0].lastError != "boom" ||
		rows[0].nextAttemptAt != formatTime(t0.Add(time.Second)) {
		t.Fatalf("row after first failure = %+v", rows[0])
	}
	if processed, err := s.DispatchOnce(context.Background(), fail); err != nil || processed != 0 {
		t.Fatalf("not-due dispatch = %d, %v", processed, err)
	}
	clk.Advance(500 * time.Millisecond)
	if processed, err := s.DispatchOnce(context.Background(), fail); err != nil || processed != 0 {
		t.Fatalf("early dispatch = %d, %v", processed, err)
	}
	clk.Advance(500 * time.Millisecond)
	if processed, err := s.DispatchOnce(context.Background(), fail); err != nil || processed != 1 {
		t.Fatalf("second dispatch = %d, %v", processed, err)
	}
	rows = listDeliveries(t, s)
	if rows[0].attempts != 2 || rows[0].nextAttemptAt != formatTime(t0.Add(3*time.Second)) {
		t.Fatalf("row after second failure = %+v", rows[0])
	}
	clk.Advance(2 * time.Second)
	if processed, err := s.DispatchOnce(context.Background(), fail); err != nil || processed != 1 {
		t.Fatalf("third dispatch = %d, %v", processed, err)
	}
	rows = listDeliveries(t, s)
	if rows[0].status != statusDead || rows[0].attempts != 3 || rows[0].lastError != "boom" {
		t.Fatalf("dead row = %+v", rows[0])
	}
	if len(eventIDs) != 3 || eventIDs[0] != eventIDs[1] || eventIDs[1] != eventIDs[2] {
		t.Fatalf("event ids across retries = %v", eventIDs)
	}
	if attemptsSeen[0] != 0 || attemptsSeen[1] != 1 || attemptsSeen[2] != 2 {
		t.Fatalf("attempts seen = %v", attemptsSeen)
	}
	if pending, err := s.PendingCount(); err != nil || pending != 0 {
		t.Fatalf("pending after dead-letter = %d, %v", pending, err)
	}
	if processed, err := s.DispatchOnce(context.Background(), fail); err != nil || processed != 0 {
		t.Fatalf("dead-letter dispatch = %d, %v", processed, err)
	}

	successClk := &clockBox{t: t0}
	sSuccess := newTestStore(t, Options{
		Clock:       successClk.Now,
		MaxAttempts: 3,
		BackoffMin:  time.Second,
	})
	if err := sSuccess.SyncSubscribers(map[string][]string{"mod/a": {ResourceChanged}}); err != nil {
		t.Fatalf("success SyncSubscribers: %v", err)
	}
	if _, err := sSuccess.RecordResourceChanges(SourceGit, []string{"repo/s"}); err != nil {
		t.Fatalf("success record: %v", err)
	}
	if processed, err := sSuccess.DispatchOnce(context.Background(), func(context.Context, Delivery) error {
		return errors.New("temp")
	}); err != nil || processed != 1 {
		t.Fatalf("success fail dispatch = %d, %v", processed, err)
	}
	successClk.Advance(time.Second)
	var got Delivery
	processed, err := sSuccess.DispatchOnce(context.Background(), func(_ context.Context, d Delivery) error {
		got = d
		return nil
	})
	if err != nil || processed != 1 {
		t.Fatalf("success dispatch = %d, %v", processed, err)
	}
	if got.Attempts != 1 || got.Payload["path"] != "repo/s" {
		t.Fatalf("success delivery = %+v", got)
	}
	successRows := listDeliveries(t, sSuccess)
	if successRows[0].status != statusDelivered || successRows[0].attempts != 1 ||
		successRows[0].deliveredAt != formatTime(t0.Add(time.Second)) {
		t.Fatalf("success row = %+v", successRows[0])
	}
	if pending, err := sSuccess.PendingCount(); err != nil || pending != 0 {
		t.Fatalf("success pending = %d, %v", pending, err)
	}

	capClk := &clockBox{t: t0}
	sCap := newTestStore(t, Options{
		Clock:       capClk.Now,
		MaxAttempts: 5,
		BackoffMin:  2 * time.Second,
		BackoffMax:  5 * time.Second,
	})
	if err := sCap.SyncSubscribers(map[string][]string{"mod/a": {ResourceChanged}}); err != nil {
		t.Fatalf("cap SyncSubscribers: %v", err)
	}
	if _, err := sCap.RecordResourceChanges(SourceGit, []string{"repo/c"}); err != nil {
		t.Fatalf("cap record: %v", err)
	}
	failCap := func(context.Context, Delivery) error { return errors.New("cap") }
	wantNext := []time.Duration{2 * time.Second, 4 * time.Second, 5 * time.Second, 5 * time.Second}
	now := t0
	for i, want := range wantNext {
		if processed, err := sCap.DispatchOnce(context.Background(), failCap); err != nil || processed != 1 {
			t.Fatalf("cap dispatch %d = %d, %v", i, processed, err)
		}
		row := listDeliveries(t, sCap)[0]
		now = now.Add(want)
		if row.status != statusPending || row.attempts != i+1 || row.nextAttemptAt != formatTime(now) {
			t.Fatalf("cap row %d = %+v, want next %s", i, row, formatTime(now))
		}
		capClk.t = now
	}
	if processed, err := sCap.DispatchOnce(context.Background(), failCap); err != nil || processed != 1 {
		t.Fatalf("cap dead dispatch = %d, %v", processed, err)
	}
	final := listDeliveries(t, sCap)[0]
	if final.status != statusDead || final.attempts != 5 {
		t.Fatalf("cap dead row = %+v", final)
	}
}

func TestDispatchErrorsAndSeams(t *testing.T) {
	fixed := time.Date(2026, 12, 29, 15, 0, 0, 0, time.UTC)
	clock := func() time.Time { return fixed }

	closed := newTestStore(t, Options{Clock: clock})
	if err := closed.db.Close(); err != nil {
		t.Fatalf("close closed store: %v", err)
	}
	if _, err := closed.DispatchOnce(context.Background(), func(context.Context, Delivery) error { return nil }); err == nil {
		t.Fatal("closed db DispatchOnce expected error")
	}
	if _, err := closed.PendingCount(); err == nil {
		t.Fatal("closed db PendingCount expected error")
	}
	if _, err := closed.RecordResourceChanges(SourceGit, []string{"repo/a"}); err == nil {
		t.Fatal("closed db record expected error")
	}

	badNext := newTestStore(t, Options{Clock: clock})
	if err := badNext.SyncSubscribers(map[string][]string{"mod/a": {ResourceChanged}}); err != nil {
		t.Fatalf("badNext sync: %v", err)
	}
	if _, err := badNext.RecordResourceChanges(SourceGit, []string{"repo/a"}); err != nil {
		t.Fatalf("badNext record: %v", err)
	}
	if _, err := badNext.db.Exec(`UPDATE deliveries SET next_attempt_at = 'bad-time'`); err != nil {
		t.Fatalf("corrupt next_attempt_at: %v", err)
	}
	if _, err := badNext.DispatchOnce(context.Background(), func(context.Context, Delivery) error { return nil }); err == nil {
		t.Fatal("bad next_attempt_at expected error")
	}

	badPayload := newTestStore(t, Options{Clock: clock})
	if err := badPayload.SyncSubscribers(map[string][]string{"mod/a": {ResourceChanged}}); err != nil {
		t.Fatalf("badPayload sync: %v", err)
	}
	if _, err := badPayload.RecordResourceChanges(SourceGit, []string{"repo/a"}); err != nil {
		t.Fatalf("badPayload record: %v", err)
	}
	if _, err := badPayload.db.Exec(`UPDATE events SET payload = 'not-json'`); err != nil {
		t.Fatalf("corrupt payload: %v", err)
	}
	processed, err := badPayload.DispatchOnce(context.Background(), func(context.Context, Delivery) error {
		t.Fatal("callback must not run for corrupt payload")
		return nil
	})
	if err != nil || processed != 1 {
		t.Fatalf("bad payload dispatch = %d, %v", processed, err)
	}
	row := listDeliveries(t, badPayload)[0]
	if row.status != statusPending || row.attempts != 1 || !strings.Contains(row.lastError, "decode payload") {
		t.Fatalf("bad payload row = %+v", row)
	}

	for _, tc := range []struct {
		name        string
		maxAttempts int
		callbackErr bool
		wantErr     string
	}{
		{name: "mark delivered", maxAttempts: 3, callbackErr: false, wantErr: "mark delivered"},
		{name: "reschedule", maxAttempts: 3, callbackErr: true, wantErr: "reschedule delivery"},
		{name: "dead letter", maxAttempts: 1, callbackErr: true, wantErr: "mark dead-letter"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := newTestStore(t, Options{Clock: clock, MaxAttempts: tc.maxAttempts})
			if err := store.SyncSubscribers(map[string][]string{"mod/a": {ResourceChanged}}); err != nil {
				t.Fatalf("sync: %v", err)
			}
			if _, err := store.RecordResourceChanges(SourceGit, []string{"repo/a"}); err != nil {
				t.Fatalf("record: %v", err)
			}
			if _, err := store.db.Exec(`CREATE TRIGGER block_delivery_update BEFORE UPDATE ON deliveries
				BEGIN SELECT RAISE(ABORT, 'blocked'); END`); err != nil {
				t.Fatalf("trigger: %v", err)
			}
			callback := func(context.Context, Delivery) error {
				if tc.callbackErr {
					return errors.New("callback failed")
				}
				return nil
			}
			if _, err := store.DispatchOnce(context.Background(), callback); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("dispatch error = %v, want %q", err, tc.wantErr)
			}
		})
	}

	seamStore := newTestStore(t, Options{Clock: clock})
	if err := seamStore.SyncSubscribers(map[string][]string{"mod/a": {ResourceChanged}}); err != nil {
		t.Fatalf("seam sync: %v", err)
	}
	origMarshal := jsonMarshal
	jsonMarshal = func(any) ([]byte, error) { return nil, errors.New("marshal failed") }
	_, err = seamStore.RecordResourceChanges(SourceGit, []string{"repo/a"})
	jsonMarshal = origMarshal
	if err == nil || !strings.Contains(err.Error(), "marshal failed") {
		t.Fatalf("marshal failure = %v", err)
	}
	origRand := randRead
	randRead = func([]byte) (int, error) { return 0, errors.New("rand failed") }
	_, err = seamStore.RecordResourceChanges(SourceGit, []string{"repo/a"})
	randRead = origRand
	if err == nil || !strings.Contains(err.Error(), "rand failed") {
		t.Fatalf("rand failure = %v", err)
	}
	origCommit := txCommit
	txCommit = func(tx *sql.Tx) error {
		_ = tx.Rollback()
		return errors.New("commit failed")
	}
	_, err = seamStore.RecordResourceChanges(SourceGit, []string{"repo/a"})
	if err == nil || !strings.Contains(err.Error(), "commit failed") {
		t.Fatalf("record commit failure = %v", err)
	}
	err = seamStore.RecordInstanceStarted()
	txCommit = origCommit
	if err == nil || !strings.Contains(err.Error(), "commit failed") {
		t.Fatalf("instance started commit failure = %v", err)
	}
	if pending, err := seamStore.PendingCount(); err != nil || pending != 0 {
		t.Fatalf("pending after failed records = %d, %v", pending, err)
	}
}

func TestRunLoopAndCancellation(t *testing.T) {
	s := newTestStore(t, Options{})
	if err := s.SyncSubscribers(map[string][]string{"mod/a": {ResourceChanged}}); err != nil {
		t.Fatalf("sync: %v", err)
	}
	if _, err := s.RecordResourceChanges(SourceGit, []string{"repo/a"}); err != nil {
		t.Fatalf("record: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	delivered := make(chan Delivery, 1)
	done := make(chan struct{})
	go func() {
		s.Run(ctx, 5*time.Millisecond, func(_ context.Context, d Delivery) error {
			delivered <- d
			return nil
		})
		close(done)
	}()
	select {
	case d := <-delivered:
		if d.Name != ResourceChanged || d.Payload["path"] != "repo/a" {
			t.Fatalf("run delivery = %+v", d)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Run delivery")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop after cancel")
	}
	if pending, err := s.PendingCount(); err != nil || pending != 0 {
		t.Fatalf("pending after Run = %d, %v", pending, err)
	}

	canceledCtx, cancelCanceled := context.WithCancel(context.Background())
	cancelCanceled()
	start := time.Now()
	s.Run(canceledCtx, 0, func(context.Context, Delivery) error {
		t.Fatal("callback must not run with canceled context")
		return nil
	})
	if time.Since(start) > time.Second {
		t.Fatal("Run with canceled context did not return promptly")
	}

	broken := newTestStore(t, Options{})
	if err := broken.db.Close(); err != nil {
		t.Fatalf("close broken: %v", err)
	}
	errCtx, cancelErrCtx := context.WithCancel(context.Background())
	errDone := make(chan struct{})
	go func() {
		broken.Run(errCtx, time.Millisecond, func(context.Context, Delivery) error { return nil })
		close(errDone)
	}()
	time.Sleep(20 * time.Millisecond)
	cancelErrCtx()
	select {
	case <-errDone:
	case <-time.After(2 * time.Second):
		t.Fatal("error Run did not stop after cancel")
	}
}

func TestBackoffEdges(t *testing.T) {
	s := &Store{backoffMin: 10 * time.Second, backoffMax: 5 * time.Second}
	if got := s.backoff(1); got != 5*time.Second {
		t.Fatalf("backoff(1) = %v, want cap 5s", got)
	}
	s = &Store{backoffMin: 2 * time.Second, backoffMax: 5 * time.Second}
	if got := s.backoff(1); got != 2*time.Second {
		t.Fatalf("backoff(1) = %v", got)
	}
	if got := s.backoff(2); got != 4*time.Second {
		t.Fatalf("backoff(2) = %v", got)
	}
	if got := s.backoff(3); got != 5*time.Second {
		t.Fatalf("backoff(3) = %v", got)
	}
	if got := s.backoff(10); got != 5*time.Second {
		t.Fatalf("backoff(10) = %v", got)
	}
	if got := placeholders(1); got != "?" {
		t.Fatalf("placeholders(1) = %q", got)
	}
	if got := placeholders(3); got != "?,?,?" {
		t.Fatalf("placeholders(3) = %q", got)
	}
}

func TestEmitAndEvents(t *testing.T) {
	fixed := time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC)
	s := newTestStore(t, Options{Clock: func() time.Time { return fixed }})
	if err := s.SyncSubscribers(map[string][]string{"mod/a": {ResourceChanged, ResourceDeleted, InstanceStarted}}); err != nil {
		t.Fatalf("SyncSubscribers: %v", err)
	}
	if err := s.Emit("unknown.event", map[string]any{}); err == nil {
		t.Fatal("expected unknown event error")
	}
	for _, name := range []string{ResourceChanged, ResourceDeleted, InstanceStarted} {
		if err := s.Emit(name, map[string]any{"n": 1, "path": "p", "nested": map[string]any{"x": true}}); err != nil {
			t.Fatalf("Emit(%s): %v", name, err)
		}
	}
	all := s.Events()
	if len(all) != 3 || all[0].Name != ResourceChanged || all[0].Payload["path"] != "p" || !all[0].At.Equal(fixed) {
		t.Fatalf("Events = %+v", all)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if got := s.Events(); len(got) != 0 {
		t.Fatalf("Events after close = %+v", got)
	}
}

func TestEventsCoverageEdges(t *testing.T) {
	// backoff max clamped to min.
	s := newTestStore(t, Options{BackoffMin: 2 * time.Second, BackoffMax: time.Second})
	if s.backoffMax != 2*time.Second {
		t.Fatalf("backoffMax = %v", s.backoffMax)
	}
	// recordPayloads empty is no-op.
	if err := s.recordPayloads(ResourceChanged, nil); err != nil {
		t.Fatal(err)
	}
	// SyncSubscribers query error, scan error.
	if err := s.SyncSubscribers(map[string][]string{"m": {ResourceChanged}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`DROP TABLE deliveries`); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncSubscribers(nil); err == nil {
		t.Fatal("expected sync query error")
	}
	// Recreate deliveries with nullable incompatible row for scan error.
	if _, err := s.db.Exec(`CREATE TABLE deliveries (event_id TEXT, subscriber TEXT, status TEXT, attempts INTEGER, next_attempt_at TEXT, last_error TEXT, delivered_at TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO deliveries VALUES ('e', NULL, 'pending', 0, '2026-12-29T12:00:00Z', '', '')`); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncSubscribers(nil); err == nil {
		t.Fatal("expected sync scan error")
	}
	// Insert event/delivery errors via trigger on a fresh store.
	s2 := newTestStore(t, Options{})
	if err := s2.SyncSubscribers(map[string][]string{"m": {ResourceChanged}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s2.db.Exec(`CREATE TRIGGER block_event BEFORE INSERT ON events BEGIN SELECT RAISE(ABORT, 'no'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s2.RecordResourceChanges(SourceGit, []string{"repo/a"}); err == nil {
		t.Fatal("expected event insert error")
	}
	if _, err := s2.db.Exec(`DROP TRIGGER block_event; CREATE TRIGGER block_delivery BEFORE INSERT ON deliveries BEGIN SELECT RAISE(ABORT, 'no'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s2.RecordResourceChanges(SourceGit, []string{"repo/a"}); err == nil {
		t.Fatal("expected delivery insert error")
	}
	// Dispatch scan error with corrupt schema.
	s3 := newTestStore(t, Options{})
	if _, err := s3.db.Exec(`DROP TABLE deliveries; DROP TABLE events; CREATE TABLE events (event_id TEXT, name TEXT, payload TEXT, created_at TEXT); CREATE TABLE deliveries (event_id TEXT, subscriber TEXT, status TEXT, attempts INTEGER, next_attempt_at TEXT, last_error TEXT, delivered_at TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := s3.db.Exec(`INSERT INTO events VALUES ('e', 'resource.changed', '{}', '2026-12-29T12:00:00Z'); INSERT INTO deliveries VALUES ('e', NULL, 'pending', 0, '2026-12-29T00:00:00Z', '', '')`); err != nil {
		t.Fatal(err)
	}
	if _, err := s3.DispatchOnce(context.Background(), func(context.Context, Delivery) error { return nil }); err == nil {
		t.Fatal("expected dispatch scan error")
	}
	// Dispatch batch break (>100 due deliveries) and context cancellation inside loop.
	s4 := newTestStore(t, Options{})
	if err := s4.SyncSubscribers(map[string][]string{"m": {ResourceChanged}}); err != nil {
		t.Fatal(err)
	}
	paths := make([]string, 101)
	for i := range paths {
		paths[i] = "repo/" + strconv.Itoa(i)
	}
	if _, err := s4.RecordResourceChanges(SourceGit, paths); err != nil {
		t.Fatal(err)
	}
	count, err := s4.DispatchOnce(context.Background(), func(context.Context, Delivery) error { return nil })
	if err != nil || count != 100 {
		t.Fatalf("batch = %d %v", count, err)
	}
	// Context cancel after first callback triggers processed return.
	s5 := newTestStore(t, Options{})
	if err := s5.SyncSubscribers(map[string][]string{"m": {ResourceChanged}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s5.RecordResourceChanges(SourceGit, []string{"repo/a", "repo/b"}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	count, err = s5.DispatchOnce(ctx, func(context.Context, Delivery) error {
		calls++
		cancel()
		return nil
	})
	if err == nil || calls != 1 || count != 1 {
		t.Fatalf("cancel dispatch = %d %v calls=%d", count, err, calls)
	}
	// Run branches: interval <= 0, immediate cancel, dispatch error logging.
	s6 := newTestStore(t, Options{})
	doneCtx, doneCancel := context.WithCancel(context.Background())
	doneCancel()
	s6.Run(doneCtx, 0, nil) // interval default and ctx.Err path
	_ = s6.Close()
	runCtx, runCancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		s6.Run(runCtx, time.Millisecond, func(context.Context, Delivery) error { return nil })
		close(finished)
	}()
	time.Sleep(5 * time.Millisecond)
	runCancel()
	<-finished
	// Blocking select branch: long interval and cancel after loop enters select.
	waitCtx, waitCancel := context.WithCancel(context.Background())
	waitDone := make(chan struct{})
	go func() { s6.Run(waitCtx, time.Hour, nil); close(waitDone) }()
	time.Sleep(5 * time.Millisecond)
	waitCancel()
	<-waitDone
	// Events scan error.
	s7 := newTestStore(t, Options{})
	if _, err := s7.db.Exec(`DROP TABLE events; CREATE TABLE events (event_id TEXT, name TEXT, payload TEXT, created_at TEXT); INSERT INTO events VALUES ('e', NULL, '{}', '')`); err != nil {
		t.Fatal(err)
	}
	if got := s7.Events(); len(got) != 0 {
		t.Fatalf("Events with scan error = %+v", got)
	}
}
