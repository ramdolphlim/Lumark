//go:build windows

package main

import (
	"io/fs"
	"strings"
	"syscall"
)

func isHidden(name string, fi fs.FileInfo) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	if a, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok {
		return a.FileAttributes&(syscall.FILE_ATTRIBUTE_HIDDEN|syscall.FILE_ATTRIBUTE_SYSTEM) != 0
	}
	return false
}
