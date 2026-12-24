package main

import (
	"strings"
	"testing"

	"github.com/rivo/uniseg"
)

func TestBrowserSelectionAndOrder(t *testing.T) {
	root := &Entry{Name: "C:\\", Dir: &Directory{Children: []Entry{
		{Name: "dados", Disk: 20, Size: 80, Dir: &Directory{Children: []Entry{
			{Name: "pequeno", Disk: 5, Size: 70},
			{Name: "grande", Disk: 15, Size: 10},
		}}},
		{Name: "z", Disk: 30, Size: 30},
		{Name: "a", Disk: 20, Size: 10},
	}}}
	b := browse(root)
	check := func(path, order, selected string) {
		t.Helper()
		names := make([]string, 0)
		for _, e := range b.entry.Dir.Children {
			names = append(names, e.Name)
		}
		if b.path != path || strings.Join(names, ",") != order || b.selected() == nil || b.selected().Name != selected {
			t.Fatalf("path %q, list %q, selection %+v, want %q, %q, %q", b.path, names, b.selected(), path, order, selected)
		}
	}
	check("C:\\", "z,a,dados", "z")
	b.handle("end", 2)
	b.handle("a", 2)
	check("C:\\", "dados,z,a", "dados")
	b.handle("n", 2)
	check("C:\\", "a,dados,z", "dados")
	b.handle("right", 2)
	check("C:\\dados", "grande,pequeno", "grande")
	b.handle("n", 2)
	check("C:\\dados", "pequeno,grande", "grande")
	b.handle("enter", 2)
	if !b.info {
		t.Fatal("opening a file should show its details")
	}
	b.handle("esc", 2)
	if b.info || len(b.parents) != 1 {
		t.Fatal("closing details must not leave the directory")
	}
	b.handle("backspace", 2)
	check("C:\\", "dados,z,a", "dados")
	b.handle("left", 2)
	check("C:\\", "dados,z,a", "dados")
}

func TestBrowserBoundaries(t *testing.T) {
	b := browse(&Entry{Name: "C:\\temp", Dir: &Directory{Children: []Entry{
		{Name: "a"}, {Name: "b"}, {Name: "c"}, {Name: "d", Dir: &Directory{}},
	}}})
	for _, step := range []struct {
		key   string
		index int
	}{
		{"up", 0}, {"pgdn", 2}, {"pgdn", 3}, {"down", 3},
		{"pgup", 1}, {"pgup", 0}, {"end", 3}, {"home", 0},
		{"?", 0}, {"down", 0}, {"down", 1}, {"G", 3},
	} {
		b.handle(step.key, 2)
		if b.index != step.index {
			t.Fatalf("%q moved selection to %d, want %d", step.key, b.index, step.index)
		}
	}
	b.offset = 2
	b.handle("enter", 2)
	for _, key := range []string{"up", "down", "pgdn", "end", "i", "enter", "n"} {
		b.handle(key, 2)
		if b.selected() != nil || b.info || b.index != 0 || b.path != "C:\\temp\\d" {
			t.Fatalf("unexpected state in empty directory after %q: %+v", key, b)
		}
	}
	b.handle("esc", 2)
	if b.index != 3 || b.offset != 2 || b.path != "C:\\temp" {
		t.Fatalf("original position not restored: %+v", b)
	}
}

func TestClipGraphemes(t *testing.T) {
	const sample = "a\u0301界文e\u0301"
	for _, test := range []struct {
		width     int
		head, end string
	}{
		{-1, "", ""}, {0, "", ""}, {1, "…", "…"},
		{2, "a\u0301…", "…e\u0301"}, {3, "a\u0301…", "…e\u0301"},
		{4, "a\u0301界…", "…文e\u0301"}, {6, sample, sample},
	} {
		if h, e := clip(sample, test.width), tail(sample, test.width); h != test.head || e != test.end {
			t.Errorf("width %d: got %q and %q, want %q and %q", test.width, h, e, test.head, test.end)
		}
	}
	const wide = "🇵🇹🙂á文"
	for i := 1; i <= uniseg.StringWidth(wide); i++ {
		if uniseg.StringWidth(clip(wide, i)) > i || uniseg.StringWidth(tail(wide, i)) > i {
			t.Errorf("clipped text exceeds %d columns", i)
		}
	}
}

func TestTerminalSanitization(t *testing.T) {
	for _, r := range "\x00\t\r\n\x1b\x7f\u009b\u200e\u2028\u2029\u202e\u2066\u2069" {
		name := "á" + string(r) + "文"
		if got := clean(name); got != "á�文" {
			t.Errorf("unexpected sanitization for %U: %q", r, got)
		}
	}
	d := Entry{Name: "logs\x1b[2J", Dir: &Directory{Errors: 1}}
	if d.label() != "logs�[2J\\" || d.marker() != "!" || (&Entry{Duplicate: true}).marker() != "=" {
		t.Fatal("incorrect directory label or warning markers")
	}
}

func TestDiskFormatting(t *testing.T) {
	for bytes, want := range map[int64]string{
		0: "0 B", 1023: "1023 B", 1024: "1,0 KiB", 1536: "1,5 KiB",
		1 << 20: "1,0 MiB", 1 << 30: "1,0 GiB", 1 << 40: "1,0 TiB", 1 << 60: "1,0 EiB",
	} {
		if got := human(bytes); got != want {
			t.Errorf("human(%d) = %q, want %q", bytes, got, want)
		}
	}
	if number(12345678) != "12 345 678" || number(0) != "0" {
		t.Error("incorrect thousands grouping")
	}
	if percent(1, 3) != "33,3%" || percent(1, 10000) != "<0,1%" || percent(0, 0) != "0,0%" ||
		percent(4, 3) != "100,0%" || percent(-1, 3) != "0,0%" {
		t.Error("incorrect percentage formatting or bounds")
	}
}
