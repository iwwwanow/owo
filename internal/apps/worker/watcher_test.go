package worker

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

func TestFSWatcherFactoryAndEvents(t *testing.T) {
	root := t.TempDir()
	dirty := make(chan struct{}, 1)
	handle, err := newFSWatcher([]string{root}, func() {
		select {
		case dirty <- struct{}{}:
		default:
		}
	}, nil)
	if err != nil {
		t.Fatalf("newFSWatcher: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case <-dirty:
	case <-time.After(2 * time.Second):
		t.Fatal("dirty callback not observed")
	}
	if err := handle.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := handle.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}

	// Add error closes the watcher.
	if _, err := newFSWatcher([]string{filepath.Join(root, "missing")}, nil, nil); err == nil {
		t.Fatal("Add missing dir expected error")
	}

	oldFactory := fsNotifyNewWatcher
	fsNotifyNewWatcher = func() (*fsnotify.Watcher, error) {
		return nil, errors.New("watch failed")
	}
	t.Cleanup(func() { fsNotifyNewWatcher = oldFactory })
	if _, err := newFSWatcher(nil, nil, nil); err == nil {
		t.Fatal("factory error expected")
	}
}

func TestFSWatcherLoopBranches(t *testing.T) {
	// Events channel path.
	w := &fsnotify.Watcher{Events: make(chan fsnotify.Event, 1), Errors: make(chan error, 1)}
	fw := &fsWatcher{w: w, done: make(chan struct{})}
	dirty := make(chan struct{}, 2)
	done := make(chan struct{})
	go func() {
		defer close(done)
		fw.loop(func() { dirty <- struct{}{} }, nil)
	}()
	w.Events <- fsnotify.Event{Name: "x"}
	select {
	case <-dirty:
	case <-time.After(2 * time.Second):
		t.Fatal("dirty callback missing")
	}
	// nil error and error with nil onFull are ignored.
	w.Errors <- nil
	w.Errors <- errors.New("overflow")
	close(w.Errors)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("loop did not exit on Errors close")
	}

	// Errors path with onFull callback and nil onDirty.
	w2 := &fsnotify.Watcher{Events: make(chan fsnotify.Event, 1), Errors: make(chan error, 1)}
	fw2 := &fsWatcher{w: w2, done: make(chan struct{})}
	full := make(chan struct{}, 1)
	done2 := make(chan struct{})
	go func() {
		defer close(done2)
		fw2.loop(nil, func() { full <- struct{}{} })
	}()
	w2.Errors <- errors.New("overflow")
	select {
	case <-full:
	case <-time.After(2 * time.Second):
		t.Fatal("full callback missing")
	}
	close(w2.Events)
	select {
	case <-done2:
	case <-time.After(2 * time.Second):
		t.Fatal("loop did not exit on Events close")
	}

	// Done channel path with nil callbacks.
	w3 := &fsnotify.Watcher{Events: make(chan fsnotify.Event), Errors: make(chan error)}
	fw3 := &fsWatcher{w: w3, done: make(chan struct{})}
	done3 := make(chan struct{})
	go func() {
		defer close(done3)
		fw3.loop(nil, nil)
	}()
	close(fw3.done)
	select {
	case <-done3:
	case <-time.After(2 * time.Second):
		t.Fatal("loop did not exit on done")
	}
}

func TestCollectWatchDirs(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"repo/sub", "repo/.git", "other"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "repo", "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "other"), filepath.Join(root, "symlink")); err != nil {
		t.Fatal(err)
	}
	dirs := collectWatchDirs(root, []string{"repo", "missing"})
	want := []string{root, filepath.Join(root, "repo"), filepath.Join(root, "repo", "sub")}
	if !reflect.DeepEqual(dirs, want) {
		t.Fatalf("collectWatchDirs = %v, want %v", dirs, want)
	}
	if got := collectWatchDirs(filepath.Join(root, "missing-root"), nil); len(got) != 0 {
		t.Fatalf("missing root dirs = %v", got)
	}
}
