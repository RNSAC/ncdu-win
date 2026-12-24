package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/rivo/uniseg"
)

const (
	cyan    = "\x1b[1;36m"
	bold    = "\x1b[1m"
	muted   = "\x1b[90m"
	warning = "\x1b[1;33m"
	active  = "\x1b[7;1m"
	reset   = "\x1b[0m"
)

func fill(s string, n int) string {
	return s + strings.Repeat(" ", max(0, n-uniseg.StringWidth(s)))
}

func heading(v *volume, w int) string {
	title := " ncdu-win "
	usage := v.usage()
	if len(title)+uniseg.StringWidth(usage)+3 > w {
		usage = "Só de leitura"
		if v.total > 0 {
			usage = fmt.Sprintf("%s  %s livres  ·  %s usado", v.path[:2], human(v.free), percent(v.total-v.free, v.total))
		}
	}
	return cyan + title + reset + "  " + clip(usage, w-len(title)-2)
}

func simple(title string, body []string, footer string, w, h int) string {
	lines := []string{cyan + clip(title, w) + reset}
	for i, s := range body {
		if len(lines) >= h-1 {
			break
		}
		if i == 0 {
			lines = append(lines, bold+tail(s, w)+reset)
		} else {
			lines = append(lines, clip(s, w))
		}
	}
	if h > 1 {
		lines = append(lines, cyan+clip(footer, w)+reset)
	}
	return strings.Join(lines, "\r\n")
}

func loading(v *volume, p *Progress, elapsed time.Duration, cols, h int) string {
	w := max(1, cols-1)
	anim := [...]string{"◐", "◓", "◑", "◒"}
	spin := anim[int(elapsed/(150*time.Millisecond))%len(anim)]
	lines := []string{" " + clean(v.path), fmt.Sprintf(" %s  A analisar   %s", spin, elapsed.Truncate(time.Second)),
		" " + human(p.Disk.Load()) + " contabilizados",
		" " + counts(p.Files.Load(), p.Dirs.Load()),
		" " + issues(p.Errors.Load(), p.Skipped.Load()),
		" " + v.usage(), ""}
	return simple(" ncdu-win    Só de leitura", lines, " q  Cancelar", w, h)
}

func pageSize(h int) int { return max(1, h-8) }

func bar(ratio float64, n int) string {
	ticks := int(ratio*float64(8*n) + 0.5)
	if ratio > 0 && ticks == 0 {
		ticks = 1
	}
	s := strings.Repeat("█", ticks/8)
	remain := n - ticks/8
	if ticks%8 > 0 {
		s += string(rune('█') + rune(8-ticks%8))
		remain--
	}
	return s + strings.Repeat("·", remain)
}

func (b *browser) grid(w, lines int) []string {
	d := b.entry.Dir
	rows := d.Children
	b.offset = max(0, min(b.offset, len(rows)-lines))
	if b.index < b.offset {
		b.offset = b.index
	}
	if b.index >= b.offset+lines {
		b.offset = b.index - lines + 1
	}
	metric := "No disco"
	if b.apparent {
		metric = "Lógico"
	}
	order := "Nome"
	if b.byName {
		order += " ↑"
	} else {
		metric += " ↓"
	}
	bw := 0
	if w >= 59 {
		bw = min(26, (w-32)/3)
	}
	columns := fmt.Sprintf("  %11s", metric)
	if w >= 42 {
		columns += "   Parte"
	}
	if bw > 0 {
		columns += "  " + fill("Na pasta", bw)
	}
	table := []string{muted + clip(columns+"    "+order, w) + reset}
	if len(rows) == 0 {
		msg := "  Pasta vazia"
		if d.Skipped > 0 {
			msg = "  Sem entradas incluídas"
		}
		if d.Errors > 0 {
			msg = "  Não foi possível ler esta pasta."
		}
		table = append(table, warning+clip(msg, w)+reset)
	}
	total := b.entry.bytes(b.apparent)
	for i := b.offset; i < min(len(rows), b.offset+lines); i++ {
		e := &rows[i]
		selected := i == b.index
		ptr := "  "
		if selected {
			ptr = "> "
		}
		n := e.bytes(b.apparent)
		line := ptr + fmt.Sprintf("%11s", human(n))
		if w >= 42 {
			line += fmt.Sprintf("  %6s", percent(n, total))
		}
		used := len(line)
		if bw > 0 {
			graph := bar(share(n, total), bw)
			if !selected {
				graph = cyan + graph + reset
			}
			line += "  " + graph
			used += 2 + bw
		}
		mark := e.marker()
		label := clip(e.label(), w-used-4)
		if selected {
			line = active + line + "  " + mark + " " + fill(label, w-used-4) + reset
		} else {
			if mark == "!" {
				mark = warning + mark + reset
			}
			if e.Dir != nil {
				label = bold + label + reset
			}
			line += "  " + mark + " " + label
		}
		table = append(table, line)
	}
	for len(table) < lines+1 {
		table = append(table, "")
	}
	return table
}

func (b *browser) frame(v *volume, cols, h int) string {
	w := max(1, cols-1)
	if w < 30 || h < 10 {
		return simple(" ncdu-win", []string{" Alarga o terminal"}, " q  Sair", w, h)
	}
	if b.help {
		return simple(" ncdu-win    Ajuda", []string{
			" Só de leitura     As barras mostram a parte de cada entrada na pasta.",
			" ↑ ↓      Mover a seleção      PgUp / PgDn   Mover uma página",
			" → Enter  Abrir ou ver dados   ← Backspace   Voltar à pasta anterior",
			" a        Disco / lógico       n             Ordenar por nome / tamanho",
			" i        Ver detalhes         r             Reler a partir da raiz",
			" q        Sair                 Home / End    Início / fim",
			"",
			" !  Leitura parcial da pasta ou de uma subpasta.",
			" =  Ligação física já contabilizada. A primeira encontrada recebe o total.",
			"    A atribuição entre pastas pode variar de uma análise para outra.",
			"    Excluem-se pontos de reanálise e entradas offline.",
			"    O Windows inclui no espaço usado dados de sistema que podem não surgir aqui.",
		}, " Prima uma tecla para voltar", w, h)
	}
	if e := b.selected(); b.info && e != nil {
		details := []string{" " + clean(e.Name), " Em " + clean(b.path), "",
			" No disco     " + human(e.Disk) + "  ·  " + number(e.Disk) + " bytes",
			" Lógico       " + human(e.Size) + "  ·  " + number(e.Size) + " bytes",
		}
		if e.Duplicate {
			details = []string{" " + clean(e.Name), " Ligação física já contabilizada noutra entrada."}
		}
		if e.Dir != nil {
			details = append(details, " "+counts(e.Dir.Files, e.Dir.Dirs), " "+e.Dir.notes())
		}
		return simple(" ncdu-win    Detalhes", details, " Prima uma tecla para voltar", w, h)
	}
	d := b.entry.Dir
	pos := min(len(d.Children), b.index+1)
	counter := fmt.Sprintf("  %d/%d ", pos, len(d.Children))
	trail := tail(clean(b.path), w-1-len(counter))
	summary := " " + human(b.entry.bytes(b.apparent)) + "  ·  " + counts(d.Files, d.Dirs)
	out := []string{heading(v, w), bold + " " + fill(trail, w-1-len(counter)) + reset + muted + counter + reset, clip(summary, w)}
	out = append(out, b.grid(w, pageSize(h))...)
	hints := " ↑↓ Mover    → Entrar    ← Voltar    i Detalhes    r Reler    ? Ajuda    q Sair"
	if w < 80 {
		hints = " ↑↓ Mover  → Abrir  ← Voltar  r Reler  ? Ajuda  q Sair"
	}
	if w < 54 {
		hints = " ↑↓  →  ←    ? Ajuda   q Sair"
	}
	note := d.notes()
	accent := muted
	if d.Errors > 0 {
		accent = warning
		note = "! Parcial  ·  " + note
	}
	desc := " Só de leitura"
	if e := b.selected(); e != nil {
		if e.Dir != nil {
			desc = " " + e.label() + "   " + counts(e.Dir.Files, e.Dir.Dirs)
			if e.Dir.Errors > 0 {
				desc += "  ·  " + count(e.Dir.Errors, "erro", "erros")
			}
		} else if e.Duplicate {
			desc = " = Ligação física já contabilizada"
		} else {
			desc = " " + e.label() + "   " + human(e.Disk) + " no disco  ·  " + human(e.Size) + " lógicos"
		}
	}
	out = append(out, muted+strings.Repeat("─", w)+reset, clip(desc, w), accent+clip(" "+note, w)+reset, cyan+clip(hints, w)+reset)
	return strings.Join(out, "\r\n")
}
