package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// The web UI was written for POSIX paths ("/Users/me/a.md"): it splits on "/", and treats a leading "/" as absolute.
// On Windows every path crossing the bridge is therefore written in a POSIX-like form:
//
//	C:\Users\me\a.md        <->  /C:/Users/me/a.md
//	C:\                     <->  /C:
//	\\server\share\a.md     <->  /UNC/server/share/a.md
//
// winToJS / jsToWin are pure string functions so they can be unit-tested on any OS.

func winToJS(p string) string {
	if p == "" {
		return ""
	}
	p = strings.ReplaceAll(p, `\`, "/")
	if strings.HasPrefix(p, "//") { // UNC
		return "/UNC/" + strings.TrimRight(strings.TrimLeft(p, "/"), "/")
	}
	if len(p) >= 2 && p[1] == ':' && isLetter(p[0]) {
		rest := strings.TrimRight(p[2:], "/")
		return "/" + strings.ToUpper(p[:1]) + ":" + rest
	}
	return p
}

func jsToWin(s string) string {
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, `\`, "/")
	switch {
	case strings.HasPrefix(s, "/UNC/"):
		s = "//" + s[len("/UNC/"):]
	case len(s) >= 3 && s[0] == '/' && s[2] == ':' && isLetter(s[1]):
		s = s[1:]
	}
	if len(s) == 2 && s[1] == ':' {
		s += "/"
	}
	return strings.ReplaceAll(s, "/", `\`)
}

func isLetter(b byte) bool { return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') }

// toJS converts a native path for the web UI.
func toJS(p string) string {
	if runtime.GOOS == "windows" {
		return winToJS(p)
	}
	return p
}

// fromJS converts a path coming from the web UI to a clean native absolute path ("~" expanded).
func fromJS(s string) string {
	if s == "" {
		return ""
	}
	if s == "~" || strings.HasPrefix(s, "~/") {
		home, _ := os.UserHomeDir()
		s = filepath.Join(home, filepath.FromSlash(strings.TrimPrefix(s[1:], "/")))
		return filepath.Clean(s)
	}
	if runtime.GOOS == "windows" {
		s = jsToWin(s)
	}
	return filepath.Clean(s)
}
