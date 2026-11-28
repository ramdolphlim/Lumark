//go:build !windows

package main

import (
	"time"

	"github.com/fsnotify/fsnotify"
)

// Development stand-in: watches only the top folder (Windows uses a real recursive watcher).
type treeWatcher struct{ w *fsnotify.Watcher }

func newTreeWatcher(root string, onChange func()) closer {
	w, err := fsnotify.NewWatcher()
	if err != nil || w.Add(root) != nil {
		return nil
	}
	db := &debouncer{d: 300 * time.Millisecond, fn: onChange}
	go func() {
		for range w.Events {
			db.poke()
		}
	}()
	return &treeWatcher{w: w}
}

func (t *treeWatcher) Close() { t.w.Close() }
