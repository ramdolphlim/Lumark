package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// Same behaviour as mac/Sources/FileSystem.swift.

func fsStat(p string) map[string]any {
	if p == "" {
		return map[string]any{"exists": false}
	}
	fi, err := os.Stat(p)
	if err != nil {
		return map[string]any{"exists": false}
	}
	return map[string]any{"exists": true, "dir": fi.IsDir(), "path": toJS(p)}
}

func fsList(dir string, showHidden bool) []map[string]any {
	entries, err := os.ReadDir(dir)
	out := []map[string]any{}
	if err != nil {
		return out
	}
	for _, e := range entries {
		full := filepath.Join(dir, e.Name())
		info, err := e.Info()
		if err != nil {
			continue
		}
		if !showHidden && isHidden(e.Name(), info) {
			continue
		}
		isDir := e.IsDir()
		if e.Type()&fs.ModeSymlink != 0 { // follow links like Finder does
			if fi, err := os.Stat(full); err == nil {
				isDir = fi.IsDir()
				info = fi
			}
		}
		out = append(out, map[string]any{
			"name":  e.Name(),
			"path":  toJS(full),
			"dir":   isDir,
			"mtime": float64(info.ModTime().UnixMilli()),
		})
	}
	return out
}

func fsRead(p string) map[string]any {
	name := filepath.Base(p)
	fi, err := os.Stat(p)
	if err != nil {
		return map[string]any{"error": "无法读取：" + name}
	}
	if fi.Size() > 50*1024*1024 {
		return map[string]any{"error": fmt.Sprintf("文件过大（%d MB）", fi.Size()/1024/1024)}
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return map[string]any{"error": "没有权限读取：" + name}
	}
	return map[string]any{"text": decodeText(data), "mtime": float64(fi.ModTime().UnixMilli())}
}

func decodeText(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		return string(b[3:])
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}):
		return decodeUTF16(b[2:], false)
	case bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		return decodeUTF16(b[2:], true)
	case utf8.Valid(b):
		return string(b)
	}
	if s, err := simplifiedchinese.GB18030.NewDecoder().Bytes(b); err == nil {
		return string(s)
	}
	return strings.ToValidUTF8(string(b), "�")
}

func decodeUTF16(b []byte, bigEndian bool) string {
	u := make([]uint16, len(b)/2)
	for i := range u {
		if bigEndian {
			u[i] = uint16(b[2*i])<<8 | uint16(b[2*i+1])
		} else {
			u[i] = uint16(b[2*i+1])<<8 | uint16(b[2*i])
		}
	}
	return string(utf16.Decode(u))
}

// fsFind is the Obsidian-style lookup: `name` relative to `near`, then to `root`, then anywhere below `root`.
func fsFind(name, root, near string) string {
	nameNative := filepath.FromSlash(name)
	for _, base := range []string{near, root} {
		if base == "" {
			continue
		}
		p := filepath.Clean(filepath.Join(base, nameNative))
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p
		}
	}
	if root == "" {
		return ""
	}
	target := strings.ToLower(filepath.Base(nameNative))
	suffix := strings.ToLower(string(filepath.Separator) + nameNative)
	skip := map[string]bool{"node_modules": true, ".git": true, ".obsidian": true, ".trash": true, "build": true, "dist": true, ".build": true}
	count, best := 0, ""
	errStop := fmt.Errorf("stop")
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		count++
		if count > 50000 {
			return errStop
		}
		n := d.Name()
		if p != root && (skip[n] || strings.HasPrefix(n, ".")) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.IsDir() && strings.ToLower(n) == target {
			if strings.HasSuffix(strings.ToLower(p), suffix) {
				best = p
				return errStop
			}
			if best == "" {
				best = p
			}
		}
		return nil
	})
	return best
}
