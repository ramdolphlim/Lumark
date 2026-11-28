//go:build windows

package main

import (
	"sync"
	"time"

	"golang.org/x/sys/windows"
)

// treeWatcher watches a whole folder tree with ReadDirectoryChangesW (bWatchSubtree = TRUE).
type treeWatcher struct {
	h    windows.Handle
	ov   *windows.Overlapped
	once sync.Once
	done chan struct{}
}

func newTreeWatcher(root string, onChange func()) closer {
	p, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return nil
	}
	h, err := windows.CreateFile(p, windows.FILE_LIST_DIRECTORY,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil
	}
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		windows.CloseHandle(h)
		return nil
	}
	t := &treeWatcher{h: h, ov: &windows.Overlapped{HEvent: ev}, done: make(chan struct{})}
	db := &debouncer{d: 300 * time.Millisecond, fn: onChange}
	go func() {
		defer func() {
			windows.CloseHandle(ev)
			windows.CloseHandle(h)
		}()
		buf := make([]byte, 64*1024)
		const mask = windows.FILE_NOTIFY_CHANGE_FILE_NAME | windows.FILE_NOTIFY_CHANGE_DIR_NAME | windows.FILE_NOTIFY_CHANGE_LAST_WRITE
		for {
			windows.ResetEvent(ev)
			if err := windows.ReadDirectoryChanges(h, &buf[0], uint32(len(buf)), true, mask, nil, t.ov, 0); err != nil {
				return
			}
			var n uint32
			err := windows.GetOverlappedResult(h, t.ov, &n, true)
			select {
			case <-t.done:
				return
			default:
			}
			if err != nil && err != windows.ERROR_NOTIFY_ENUM_DIR {
				return
			}
			db.poke()
		}
	}()
	return t
}

func (t *treeWatcher) Close() {
	t.once.Do(func() {
		close(t.done)
		windows.CancelIoEx(t.h, t.ov)
	})
}
