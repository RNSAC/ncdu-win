package main

import (
	"context"
	"errors"
	"io/fs"
	"strconv"
	"sync/atomic"
	"testing"
)

type testEmitter = func(string, bool, int64, int64, uint64, bool)

func TestTreeTotals(t *testing.T) {
	list := func(_ context.Context, path string, emit testEmitter) error {
		switch path {
		case "":
			emit("one", false, 4096, 12, 72, false)
			emit("folder", true, 0, 0, 0, false)
			emit("hidden", true, 0, 0, 0, true)
		case "folder":
			emit("link", false, 4096, 12, 72, false)
			emit("two", false, 4096, 9, 0, false)
			emit("three", false, 0, 7, 0, false)
			emit("cloud", false, 4096, 12, 33, true)
			emit("private", true, 0, 0, 0, false)
		case "folder\\private":
			return fs.ErrPermission
		default:
			t.Errorf("unexpected path %q", path)
		}
		return nil
	}
	var p Progress
	root, err := scan(t.Context(), "volume", list, &p)
	if err != nil {
		t.Fatal(err)
	}
	d := root.Dir
	if root.Name != "volume" || root.Disk != 8192 || root.Size != 28 ||
		d.Files != 4 || d.Dirs != 2 || d.Duplicates != 1 || d.Errors != 1 || d.Skipped != 2 || len(d.Children) != 2 {
		t.Fatalf("incorrect root %+v, totals %+v", root, d)
	}
	if p.Files.Load() != d.Files || p.Dirs.Load() != d.Dirs || p.Disk.Load() != root.Disk ||
		p.Errors.Load() != d.Errors || p.Skipped.Load() != d.Skipped {
		t.Fatal("progress differs from root totals")
	}
	folder := d.Children[1]
	if folder.Disk != 4096 || folder.Size != 16 || folder.Dir.Skipped != 1 || len(folder.Dir.Children) != 4 {
		t.Fatalf("incorrect subtree %+v", folder)
	}
	link := folder.Dir.Children[0]
	if link.Name != "link" || !link.Duplicate || link.Disk != 0 || link.Size != 0 {
		t.Fatalf("incorrect hard link %+v", link)
	}
	if folder.Dir.Children[3].Dir.Errors != 1 {
		t.Fatal("missing error on inaccessible folder")
	}
}

func TestTreeBoundedWorkers(t *testing.T) {
	const n = 64
	var readers atomic.Int64
	list := func(_ context.Context, path string, emit testEmitter) error {
		if readers.Add(1) > scanWorkers {
			t.Error("exceeded reader limit")
		}
		defer readers.Add(-1)
		if path == "" {
			for i := range n {
				emit(strconv.Itoa(i), true, 0, 0, 0, false)
			}
		} else {
			for i := range n {
				emit(strconv.Itoa(i), false, 4096, 10, uint64(i+1), false)
			}
		}
		return nil
	}
	root, err := scan(t.Context(), "volume", list, &Progress{})
	if err != nil {
		t.Fatal(err)
	}
	if readers.Load() != 0 || root.Dir.Dirs != n || root.Dir.Files != n*n || root.Dir.Duplicates != n*(n-1) ||
		root.Disk != 4096*n || root.Size != 10*n {
		t.Fatal("workers did not finish or hard links counted more than once")
	}
}

func TestTreeRootFailure(t *testing.T) {
	list := func(context.Context, string, testEmitter) error { return fs.ErrPermission }
	root, err := scan(t.Context(), "volume", list, &Progress{})
	if root != nil || !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("expected root access error, got %v, %v", root, err)
	}
}

func TestTreeCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	list := func(_ context.Context, path string, emit testEmitter) error {
		if path == "" {
			emit("folder", true, 0, 0, 0, false)
		} else {
			cancel()
		}
		return nil
	}
	root, err := scan(ctx, "volume", list, &Progress{})
	if root != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v, %v", root, err)
	}
}
