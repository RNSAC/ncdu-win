package main

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"github.com/rivo/uniseg"
)

func TestScreenSize(t *testing.T) {
	v := &volume{path: "C:\\", free: 10000, total: 20000}
	root := &Entry{Name: v.path, Disk: 10000, Dir: &Directory{Errors: 1, Children: []Entry{
		{Name: "leitura\t\x1b]0;dados\a", Disk: 9950, Dir: &Directory{Errors: 1}},
		{Name: strings.Repeat("ç文", 15), Disk: 50},
	}}}
	b := browse(root)
	styles := regexp.MustCompile("\x1b\\[[0-9;]*m")
	for _, cols := range []int{20, 31, 42, 43, 59, 60, 78, 80, 81, 120, 160} {
		for _, height := range []int{8, 10, 24, 38} {
			screen := styles.ReplaceAllString(b.frame(v, cols, height), "")
			if strings.ContainsAny(screen, "\x1b\a\t") {
				t.Fatal("unescaped controls")
			}
			rows := strings.Split(screen, "\r\n")
			if len(rows) > height {
				t.Errorf("%d rows on a %d-row screen", len(rows), height)
			}
			for _, row := range rows {
				if n := uniseg.StringWidth(row); n >= cols {
					t.Errorf("%d columns of %d in %q", n, cols, row)
				}
			}
		}
	}
}

func TestPlainReport(t *testing.T) {
	v := &volume{path: "C:\\"}
	root := &Entry{Name: v.path, Disk: 21000, Dir: &Directory{Files: 2, Children: []Entry{
		{Name: "small", Disk: 1000},
		{Name: "large\x1b[2J", Disk: 20000},
	}}}
	var buf bytes.Buffer
	report(&buf, v, root)
	out := buf.String()
	if strings.ContainsRune(out, '\x1b') || !strings.Contains(out, "large�[2J") ||
		strings.Index(out, "large") >= strings.Index(out, "small") || !strings.Contains(out, "95,2%") {
		t.Fatal(out)
	}
}
