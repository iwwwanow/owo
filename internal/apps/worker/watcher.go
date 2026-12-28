package worker

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/fsnotify/fsnotify"
)

// WatchHandle is a running filesystem watch.
type WatchHandle interface {
	Close() error
}

// WatchFactory creates a watcher for the given directories.
type WatchFactory func(dirs []string, onDirty func(), onFull func()) (WatchHandle, error)

var fsNotifyNewWatcher = fsnotify.NewWatcher

type fsWatcher struct {
	w         *fsnotify.Watcher
	done      chan struct{}
	closeOnce sync.Once
}

func newFSWatcher(dirs []string, onDirty func(), onFull func()) (WatchHandle, error) {
	w, err := fsNotifyNewWatcher()
	if err != nil {
		return nil, err
	}
	handle := &fsWatcher{w: w, done: make(chan struct{})}
	for _, dir := range dirs {
		if err := w.Add(dir); err != nil {
			_ = handle.Close()
			return nil, err
		}
	}
	go handle.loop(onDirty, onFull)
	return handle, nil
}

func (f *fsWatcher) loop(onDirty func(), onFull func()) {
	for {
		select {
		case <-f.done:
			return
		case _, ok := <-f.w.Events:
			if !ok {
				return
			}
			if onDirty != nil {
				onDirty()
			}
		case err, ok := <-f.w.Errors:
			if !ok {
				return
			}
			if err != nil && onFull != nil {
				onFull()
			}
		}
	}
}

func (f *fsWatcher) Close() error {
	var err error
	f.closeOnce.Do(func() {
		close(f.done)
		err = f.w.Close()
	})
	return err
}

func collectWatchDirs(root string, repoPaths []string) []string {
	dirs := make(map[string]struct{})
	add := func(p string) {
		info, err := os.Lstat(p)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return
		}
		dirs[p] = struct{}{}
	}
	add(root)
	for _, repoPath := range repoPaths {
		repoFull := filepath.Join(root, filepath.FromSlash(repoPath))
		_ = filepath.WalkDir(repoFull, func(full string, entry fs.DirEntry, err error) error {
			if err != nil || !entry.IsDir() {
				return nil
			}
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			add(full)
			return nil
		})
	}
	out := make([]string, 0, len(dirs))
	for dir := range dirs {
		out = append(out, dir)
	}
	sort.Strings(out)
	return out
}
