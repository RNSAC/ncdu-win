package main

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalOnly(t *testing.T) {
	for _, arg := range []string{"", "\\\\example.invalid\\share", "//example.invalid/share", "\\\\?\\C:\\", "\\\\.\\PhysicalDrive0", "C:relative", "C:\\file:stream", "C:\\one\x1btwo", "C:\\*.txt"} {
		if _, err := localPath(arg); err == nil {
			t.Errorf("accepted %q", arg)
		}
	}
}

func TestVolumeTree(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "grande ç")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, "á.bin")
	if err := os.WriteFile(f, make([]byte, 8193), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(f, filepath.Join(base, "link")); err != nil {
		t.Fatal(err)
	}
	v, err := openVolume(base)
	if err != nil {
		t.Fatal(err)
	}
	result, err := scan(context.Background(), base, v.list, &Progress{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Dir.Dirs != 1 || result.Dir.Files != 2 || result.Dir.Duplicates != 1 || result.Size != 8193 || result.Dir.Errors != 0 {
		t.Fatalf("tree: %+v %+v", result, result.Dir)
	}
	t.Log("allocated", result.Disk, "logical", result.Size)
}

func TestBadRecords(t *testing.T) {
	b := new(dirBatch)
	for _, p := range [][2]uint32{{0, 0}, {0, 600}, {120, 1}, {4, 2}, {112, 2}, {107, 2}} {
		buf := make([]byte, 128)
		buf[104] = 'a'
		binary.LittleEndian.PutUint32(buf, p[0])
		binary.LittleEndian.PutUint32(buf[60:], p[1])
		if err := b.parse(buf, nil); err == nil {
			t.Fatal("accepted invalid entry")
		}
	}
}
