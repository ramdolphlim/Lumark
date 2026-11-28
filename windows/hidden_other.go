//go:build !windows

package main

import (
	"io/fs"
	"strings"
)

func isHidden(name string, _ fs.FileInfo) bool { return strings.HasPrefix(name, ".") }
