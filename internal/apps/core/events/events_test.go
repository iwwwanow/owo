package events

import (
	"testing"
	"time"
)

func TestLogRecordResourceChanges(t *testing.T) {
	fixed := time.Date(2026, 12, 28, 20, 0, 0, 0, time.UTC)
	log := New(Options{Clock: func() time.Time { return fixed }})
	count, err := log.RecordResourceChanges(SourceGit, []string{"repo/a", "repo/b"})
	if err != nil {
		t.Fatalf("RecordResourceChanges error: %v", err)
	}
	if count != 2 {
		t.Fatalf("count = %d, want 2", count)
	}
	events := log.Events()
	if len(events) != 2 {
		t.Fatalf("events = %d, want 2", len(events))
	}
	if events[0].Name != ResourceChanged || events[0].Payload["source"] != "git" || events[0].Payload["path"] != "repo/a" || !events[0].At.Equal(fixed) {
		t.Errorf("event[0] = %+v", events[0])
	}
	events[0].Payload["path"] = "mutated"
	if got := log.Events()[0].Payload["path"]; got != "repo/a" {
		t.Errorf("Events copy mutated log: %q", got)
	}
}

func TestLogEdgeCases(t *testing.T) {
	log := New(Options{})
	if count, err := log.RecordResourceChanges(SourceGit, nil); err != nil || count != 0 {
		t.Fatalf("empty paths = %d, %v", count, err)
	}
	if _, err := log.RecordResourceChanges("other", []string{"a"}); err == nil {
		t.Fatal("unsupported source expected error")
	}
	if _, err := log.RecordResourceChanges(SourceGit, []string{"../bad"}); err == nil {
		t.Fatal("invalid path expected error")
	}
	if len(log.Events()) != 0 {
		t.Fatal("failed calls must not record events")
	}
}
