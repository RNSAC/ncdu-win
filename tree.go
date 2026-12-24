package main

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
)

type Entry struct {
	Name       string
	Disk, Size int64
	Dir        *Directory
	Duplicate  bool
}

type Directory struct {
	Children                                 []Entry
	Files, Dirs, Errors, Skipped, Duplicates int64
}

type Progress struct {
	Files, Dirs, Disk, Errors, Skipped atomic.Int64
}

// listFunc calls emit synchronously for each entry of a single directory.
type listFunc func(ctx context.Context, relative string, emit func(name string, isDir bool, disk, size int64, id uint64, skip bool)) error

const scanWorkers = 8

type treeScanner struct {
	list     listFunc
	progress *Progress
	slots    chan struct{}
	ids      [32]struct {
		sync.Mutex
		seen map[uint64]struct{}
	}
}

// The first link we encounter owns the bytes. A zero ID is not a usable
// identity, so two such entries must be counted independently.
func (s *treeScanner) duplicate(id uint64) bool {
	if id == 0 {
		return false
	}
	shard := &s.ids[id%uint64(len(s.ids))]
	shard.Lock()
	defer shard.Unlock()
	if shard.seen == nil {
		shard.seen = make(map[uint64]struct{})
	}
	if _, ok := shard.seen[id]; ok {
		return true
	}
	shard.seen[id] = struct{}{}
	return false
}

func scan(ctx context.Context, rootLabel string, list listFunc, p *Progress) (*Entry, error) {
	root := &Entry{Name: rootLabel, Dir: &Directory{}}
	s := treeScanner{list: list, progress: p, slots: make(chan struct{}, scanWorkers-1)}
	err := s.walk(ctx, "", root)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	return root, nil
}

func (s *treeScanner) walk(ctx context.Context, relative string, parent *Entry) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	d, p := parent.Dir, s.progress
	err := s.list(ctx, relative, func(name string, isDir bool, disk, size int64, id uint64, skip bool) {
		if ctx.Err() != nil {
			return
		}
		if skip || name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\:\x00") || disk < 0 || size < 0 {
			d.Skipped++
			p.Skipped.Add(1)
			return
		}
		e := Entry{Name: name}
		if isDir {
			e.Dir = &Directory{}
			d.Dirs++
			p.Dirs.Add(1)
		} else {
			d.Files++
			p.Files.Add(1)
			if s.duplicate(id) {
				e.Duplicate = true
				d.Duplicates++
			} else {
				e.Disk, e.Size = disk, size
				parent.Disk += disk
				parent.Size += size
				p.Disk.Add(disk)
			}
		}
		d.Children = append(d.Children, e)
	})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		d.Errors++
		p.Errors.Add(1)
		if relative == "" {
			return err
		}
	}

	// Complete the slice before handing out pointers to its elements. Each
	// worker owns one subtree. When all slots are in use, descend in place
	// instead of blocking a parent while waiting for one of its children.
	var workers sync.WaitGroup
	for i := range d.Children {
		if ctx.Err() != nil {
			break
		}
		child := &d.Children[i]
		if child.Dir == nil {
			continue
		}
		path := child.Name
		if relative != "" {
			path = relative + "\\" + path
		}
		select {
		case s.slots <- struct{}{}:
			workers.Go(func() {
				defer func() { <-s.slots }()
				s.walk(ctx, path, child)
			})
		default:
			s.walk(ctx, path, child)
		}
	}
	workers.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	for i := range d.Children {
		e := &d.Children[i]
		if c := e.Dir; c != nil {
			parent.Disk += e.Disk
			parent.Size += e.Size
			d.Files += c.Files
			d.Dirs += c.Dirs
			d.Errors += c.Errors
			d.Skipped += c.Skipped
			d.Duplicates += c.Duplicates
		}
	}
	return nil
}
