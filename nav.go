package main

import (
	"cmp"
	"slices"
	"strings"
)

type folder struct {
	entry         *Entry
	path          string
	index, offset int
}

type browser struct {
	folder
	parents                      []folder
	apparent, byName, help, info bool
}

func browse(root *Entry) *browser {
	b := &browser{folder: folder{entry: root, path: root.Name}}
	b.order()
	b.index = 0
	return b
}

func (b *browser) selected() *Entry {
	rows := b.entry.Dir.Children
	if len(rows) == 0 {
		return nil
	}
	return &rows[b.index]
}

func (b *browser) order() {
	rows := b.entry.Dir.Children
	if len(rows) == 0 {
		return
	}
	name := rows[b.index].Name
	slices.SortFunc(rows, func(a, c Entry) int {
		if !b.byName {
			if n := cmp.Compare(c.bytes(b.apparent), a.bytes(b.apparent)); n != 0 {
				return n
			}
		}
		return strings.Compare(a.Name, c.Name)
	})
	for i := range rows {
		if rows[i].Name == name {
			b.index = i
			return
		}
	}
}

func (b *browser) move(delta int) {
	end := len(b.entry.Dir.Children) - 1
	b.index = max(0, min(end, b.index+delta))
}

func (b *browser) handle(key string, page int) {
	if b.help || b.info {
		b.help, b.info = false, false
		return
	}
	rows := b.entry.Dir.Children
	switch key {
	case "up", "k":
		b.move(-1)
	case "down", "j":
		b.move(1)
	case "pgup":
		b.move(-page)
	case "pgdn":
		b.move(page)
	case "home", "g":
		b.index = 0
	case "end", "G":
		b.move(len(rows))
	case "enter", "right", "l":
		e := b.selected()
		if e == nil {
			return
		}
		if e.Dir == nil {
			b.info = true
			return
		}
		b.parents = append(b.parents, b.folder)
		b.folder = folder{entry: e, path: strings.TrimSuffix(b.path, "\\") + "\\" + e.Name}
		b.order()
		b.index = 0
	case "left", "backspace", "esc", "h":
		if n := len(b.parents); n > 0 {
			b.folder = b.parents[n-1]
			b.parents = b.parents[:n-1]
			b.order()
		}
	case "a":
		b.apparent = !b.apparent
		b.order()
	case "n":
		b.byName = !b.byName
		b.order()
	case "i":
		b.info = b.selected() != nil
	case "?":
		b.help = true
	}
}
