package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestExcerptClipsLongLines(t *testing.T) {
	long := `var d="` + strings.Repeat("数据,", 3<<20) + `";` // about 21 MB in one line
	for _, enc := range []string{"utf8", "gbk"} {
		src := []byte("<h1>标题</h1>\n" + long + "\n<p>结尾</p>\n")
		if enc == "gbk" {
			src, _ = simplifiedchinese.GB18030.NewEncoder().Bytes(src)
		}
		got, clipped, truncated := fsExcerpt(bytes.NewReader(src), 5<<20, true)
		if clipped != 1 || truncated {
			t.Fatalf("%s: clipped=%d truncated=%v", enc, clipped, truncated)
		}
		lines := strings.Split(got, "\n")
		if len(lines) != 4 || lines[0] != "<h1>标题</h1>" || lines[2] != "<p>结尾</p>" {
			t.Fatalf("%s: other lines changed: %q", enc, lines[0])
		}
		if !strings.HasPrefix(lines[1], `var d="数据,`) || !strings.Contains(lines[1], "已省略") || strings.Contains(got, "�") || len(lines[1]) > 4000 {
			t.Fatalf("%s: long line: %d bytes", enc, len(lines[1]))
		}
	}
}

func TestExcerptTruncates(t *testing.T) {
	line := "一行文字 abc\n"
	got, _, truncated := fsExcerpt(strings.NewReader(strings.Repeat(line, 200000)), 1<<20, false)
	if !truncated || len(got) > 1<<20+len(line) || len(got) < 1<<19 || !strings.HasSuffix(got, line) {
		t.Fatalf("truncated=%v len=%d", truncated, len(got))
	}
	// one endless line
	got, _, truncated = fsExcerpt(strings.NewReader(strings.Repeat("字", 1<<20)), 1<<20, false)
	if !truncated || strings.Contains(got, "�") || len(got) < 1<<19 {
		t.Fatalf("one line: truncated=%v len=%d", truncated, len(got))
	}
}

func TestValidUTF8(t *testing.T) {
	for pad := 0; pad < 4; pad++ { // characters split at every position of the 1 MB pieces
		s := strings.Repeat("x", pad) + strings.Repeat("字😀", 400000)
		if !validUTF8(strings.NewReader(s)) {
			t.Fatalf("pad %d: valid text rejected", pad)
		}
		if validUTF8(strings.NewReader(s+"\xff")) || validUTF8(strings.NewReader(s[:len(s)-1])) {
			t.Fatalf("pad %d: invalid text accepted", pad)
		}
	}
	if !validUTF8(strings.NewReader("")) {
		t.Fatal("empty")
	}
}

func TestReadModes(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.html")
	_ = os.WriteFile(p, []byte("<p>你好</p>"), 0o644)
	if m := fsRead(p, "meta"); m["text"] != nil || m["size"] != int64(13) {
		t.Fatal(m)
	}
	if m := fsRead(p, "source"); m["text"] != "<p>你好</p>" {
		t.Fatal(m)
	}
	if m := fsRead(p+"x", ""); m["error"] == nil {
		t.Fatal(m)
	}
}
