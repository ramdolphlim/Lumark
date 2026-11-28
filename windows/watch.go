package main

import (
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// debouncer coalesces bursts of file-system events into one callback.
type debouncer struct {
	mu sync.Mutex
	t  *time.Timer
	d  time.Duration
	fn func()
}

func (d *debouncer) poke() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.t != nil {
		d.t.Stop()
	}
	d.t = time.AfterFunc(d.d, d.fn)
}

// fileWatcher watches one file. It watches the parent folder so atomic saves (write temp + rename) are caught.
type fileWatcher struct{ w *fsnotify.Watcher }

func newFileWatcher(path string, onChange func()) *fileWatcher {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil
	}
	if err := w.Add(filepath.Dir(path)); err != nil {
		w.Close()
		return nil
	}
	db := &debouncer{d: 120 * time.Millisecond, fn: onChange}
	clean := strings.ToLower(filepath.Clean(path))
	go func() {
		for {
			select {
			case ev, ok := <-w.Events:
				if !ok {
					return
				}
				if strings.ToLower(filepath.Clean(ev.Name)) == clean && !ev.Has(fsnotify.Chmod) {
					db.poke()
				}
			case _, ok := <-w.Errors:
				if !ok {
					return
				}
			}
		}
	}()
	return &fileWatcher{w: w}
}

func (f *fileWatcher) Close() {
	if f != nil && f.w != nil {
		f.w.Close()
	}
}

type closer interface{ Close() }
