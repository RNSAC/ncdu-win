package main

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/rivo/uniseg"
)

func number(n int64) string {
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + " " + s[i:]
	}
	return s
}

func decimal(n float64) string { return strings.Replace(fmt.Sprintf("%.1f", n), ".", ",", 1) }

func human(bytes int64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B", bytes)
	}
	units := [...]string{"B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}
	n := float64(bytes)
	u := 0
	for n >= 1024 && u+1 < len(units) {
		n /= 1024
		u++
	}
	return decimal(n) + " " + units[u]
}

func share(part, whole int64) float64 {
	if whole <= 0 {
		return 0
	}
	return min(1, max(0, float64(part)/float64(whole)))
}

func percent(part, whole int64) string {
	f := share(part, whole) * 100
	if f > 0 && f < 0.05 {
		return "<0,1%"
	}
	return decimal(f) + "%"
}

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			return '�'
		}
		return r
	}, s)
}

func clip(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if uniseg.StringWidth(s) <= width {
		return s
	}
	it := uniseg.NewGraphemes(s)
	i := 0
	for it.Next() {
		width -= it.Width()
		if width < 1 {
			break
		}
		i += len(it.Str())
	}
	return s[:i] + "…"
}

func tail(s string, width int) string {
	if width <= 0 {
		return ""
	}
	n := uniseg.StringWidth(s)
	if n <= width {
		return s
	}
	it := uniseg.NewGraphemes(s)
	i := 0
	for n >= width && it.Next() {
		n -= it.Width()
		i += len(it.Str())
	}
	return "…" + s[i:]
}

func (v *volume) usage() string {
	if v.total <= 0 {
		return ""
	}
	used := v.total - v.free
	return fmt.Sprintf("%s  %s usados de %s  ·  %s livres  ·  %s", v.path[:2], human(used), human(v.total), human(v.free), percent(used, v.total))
}

func count(n int64, singular, plural string) string {
	if n == 1 {
		return "1 " + singular
	}
	return number(n) + " " + plural
}

func counts(files, dirs int64) string {
	return count(files, "ficheiro", "ficheiros") + "  ·  " + count(dirs, "pasta", "pastas")
}

func issues(failed, skipped int64) string {
	return count(failed, "erro", "erros") + "  ·  " + count(skipped, "excluído", "excluídos")
}

func (d *Directory) notes() string {
	return issues(d.Errors, d.Skipped) + "  ·  " + count(d.Duplicates, "ligação já contada", "ligações já contadas")
}

func (e *Entry) label() string {
	name := clean(e.Name)
	if e.Dir != nil {
		return name + "\\"
	}
	return name
}

func (e *Entry) marker() string {
	if e.Dir != nil && e.Dir.Errors > 0 {
		return "!"
	}
	if e.Duplicate {
		return "="
	}
	return " "
}

func (e *Entry) bytes(apparent bool) int64 {
	if apparent {
		return e.Size
	}
	return e.Disk
}
