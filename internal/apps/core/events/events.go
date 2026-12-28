// Package events contains the core-owned in-memory event log for the initial
// event contract. Persistence and delivery are tracked separately.
package events

import (
	"fmt"
	"sync"
	"time"

	"github.com/iwwwanow/owo/internal/packages/domain"
)

// Event names and payload sources in the initial catalog.
const (
	ResourceChanged = "resource.changed"
	SourceGit       = "git"
)

// Event is one recorded event with a flat string payload.
type Event struct {
	Name    string
	Payload map[string]string
	At      time.Time
}

// Options configures the event log.
type Options struct {
	Clock func() time.Time
}

// Log is an in-memory ordered event log.
type Log struct {
	mu     sync.Mutex
	clock  func() time.Time
	events []Event
}

// New creates an event log.
func New(opts Options) *Log {
	if opts.Clock == nil {
		opts.Clock = time.Now
	}
	return &Log{clock: opts.Clock}
}

// RecordResourceChanges validates source and paths and appends one
// resource.changed event per path with payload source and path.
func (l *Log) RecordResourceChanges(source string, paths []string) (int, error) {
	if source != SourceGit {
		return 0, fmt.Errorf("unsupported event source %q", source)
	}
	for _, path := range paths {
		if !domain.ValidGitPath(path) {
			return 0, fmt.Errorf("invalid event path %q", path)
		}
	}
	if len(paths) == 0 {
		return 0, nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	at := l.clock()
	for _, path := range paths {
		l.events = append(l.events, Event{
			Name:    ResourceChanged,
			Payload: map[string]string{"source": source, "path": path},
			At:      at,
		})
	}
	return len(paths), nil
}

// Events returns a copy of the recorded events.
func (l *Log) Events() []Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]Event, len(l.events))
	for i, event := range l.events {
		payload := make(map[string]string, len(event.Payload))
		for k, v := range event.Payload {
			payload[k] = v
		}
		out[i] = Event{Name: event.Name, Payload: payload, At: event.At}
	}
	return out
}
