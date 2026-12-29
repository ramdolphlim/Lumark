package main

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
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

// fsRead: mode "meta" returns size and date only (HTML documents are streamed, see serveFile); mode "source" is for
// the source view, where over-long lines (embedded data) of big files are shortened. Otherwise it returns the whole
// text, or the beginning of it when the file is very big.
func fsRead(p, mode string) map[string]any {
	name := filepath.Base(p)
	fi, err := os.Stat(p)
	if err != nil {
		return map[string]any{"error": "无法读取：" + name}
	}
	f, err := os.Open(p)
	if err != nil {
		return map[string]any{"error": "没有权限读取：" + name}
	}
	defer f.Close()
	out := map[string]any{"size": fi.Size(), "mtime": float64(fi.ModTime().UnixMilli())}
	if mode == "meta" {
		return out
	}
	source := mode == "source"
	full, limit := int64(50<<20), 20<<20
	if source {
		full, limit = 10<<20, 5<<20
	}
	if fi.Size() > full {
		out["text"], out["clipped"], out["truncated"] = fsExcerpt(f, limit, source)
		return out
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return map[string]any{"error": "无法读取：" + name}
	}
	out["text"] = decodeText(data)
	return out
}

// fsExcerpt reads a big file piece by piece and returns at most about limit bytes of it, cut at a line end.
// With clipLines, lines over 10 000 bytes keep their first 2 000.
func fsExcerpt(r io.Reader, limit int, clipLines bool) (text string, clipped int, truncated bool) {
	maxLine := limit
	if clipLines {
		maxLine = 10_000
	}
	var out, line []byte
	lineLen := 0
	endLine := func() {
		switch {
		case lineLen <= maxLine:
			out = append(out, line...)
		case clipLines:
			n := cutPoint(line, 2_000)
			out = append(out, line[:n]...)
			out = fmt.Appendf(out, "\x01%d\x01", lineLen-n)
			clipped++
		default:
			out = append(out, line[:cutPoint(line, len(line)-4)]...)
			truncated = true
		}
		line, lineLen = line[:0], 0
	}
	buf := make([]byte, 1<<20)
	first := true
reading:
	for {
		n, err := io.ReadFull(r, buf)
		chunk := buf[:n]
		if first {
			first = false
			if bytes.HasPrefix(chunk, []byte{0xFF, 0xFE}) || bytes.HasPrefix(chunk, []byte{0xFE, 0xFF}) { // UTF-16: no line handling
				rest, _ := io.ReadAll(io.LimitReader(r, int64(limit)))
				all := append(bytes.Clone(chunk), rest...)
				return decodeText(all[:len(all)&^1]), 0, true
			}
		}
		for len(chunk) > 0 {
			nl := bytes.IndexByte(chunk, '\n')
			seg := chunk
			if nl >= 0 {
				seg = chunk[:nl]
			}
			if len(line) < maxLine {
				line = append(line, seg[:min(len(seg), maxLine-len(line))]...)
			}
			lineLen += len(seg)
			if nl < 0 {
				break
			}
			endLine()
			out = append(out, '\n')
			chunk = chunk[nl+1:]
			if len(out) >= limit {
				truncated = true
				break reading
			}
		}
		if !clipLines && len(out)+lineLen > limit { // the next line would not fit
			if len(out) > 0 {
				line, lineLen, truncated = line[:0], 0, true
			}
			break
		}
		if err != nil {
			break
		}
	}
	if lineLen > 0 {
		endLine()
	}
	text = decodeText(out)
	if clipped > 0 {
		text = clipMarker.ReplaceAllStringFunc(text, func(m string) string {
			n, _ := strconv.Atoi(strings.Trim(m, "\x01"))
			return " …〔此行过长，已省略 " + sizeText(n) + "〕"
		})
	}
	return text, clipped, truncated
}

var clipMarker = regexp.MustCompile("\x01[0-9]+\x01")

func sizeText(n int) string {
	if n >= 1<<20 {
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%d KB", max(1, n/1024))
}

// cutPoint is the last place at or before n where text can be cut without splitting a character, in UTF-8 and GB18030.
func cutPoint(b []byte, n int) int {
	i := min(max(n, 0), len(b))
	for k := i; k > max(0, i-1000); k-- {
		if b[k-1] < 0x30 { // never part of a multi-byte character
			return k
		}
	}
	for i > 0 && i < len(b) && b[i]&0xC0 == 0x80 {
		i--
	}
	return i
}

// validUTF8 checks a whole stream without loading it into memory.
func validUTF8(r io.Reader) bool {
	buf := make([]byte, 1<<20)
	carry := 0
	for {
		n, err := io.ReadFull(r, buf[carry:])
		d := buf[:carry+n]
		if err != nil {
			return (err == io.EOF || err == io.ErrUnexpectedEOF) && utf8.Valid(d)
		}
		cut := len(d) // keep an incomplete character at the end for the next round
		for k := len(d) - 1; k >= len(d)-3; k-- {
			if utf8.RuneStart(d[k]) {
				if !utf8.FullRune(d[k:]) {
					cut = k
				}
				break
			}
		}
		if !utf8.Valid(d[:cut]) {
			return false
		}
		carry = copy(buf, d[cut:])
	}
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
