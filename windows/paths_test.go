package main

import "testing"

func TestWinPaths(t *testing.T) {
	cases := []struct{ win, js string }{
		{`C:\Users\me\a.md`, "/C:/Users/me/a.md"},
		{`C:\`, "/C:"},
		{`d:\笔记\文档 1.md`, "/D:/笔记/文档 1.md"},
		{`\\server\share\x\y.md`, "/UNC/server/share/x/y.md"},
	}
	for _, c := range cases {
		if got := winToJS(c.win); got != c.js {
			t.Errorf("winToJS(%q) = %q, want %q", c.win, got, c.js)
		}
		back := jsToWin(c.js)
		want := c.win
		if want[0] == 'd' {
			want = "D" + want[1:]
		}
		if back != want {
			t.Errorf("jsToWin(%q) = %q, want %q", c.js, back, want)
		}
	}
	// paths produced by the web UI's own normalize()/resolvePath()
	if got := jsToWin("/C:/a/b/../c.md"); got != `C:\a\b\..\c.md` {
		t.Errorf("got %q", got)
	}
	if got := jsToWin("C:/a/b.md"); got != `C:\a\b.md` {
		t.Errorf("native-ish input: got %q", got)
	}
}
