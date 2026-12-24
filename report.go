package main

import (
	"fmt"
	"io"
)

func report(out io.Writer, v *volume, root *Entry) {
	b := browse(root)
	d := b.entry.Dir
	fmt.Fprintf(out, "ncdu-win  ·  %s  ·  só de leitura\n", clean(root.Name))
	if s := v.usage(); s != "" {
		fmt.Fprintln(out, s)
	}
	fmt.Fprintf(out, "\n%11s  %6s    %s\n", "No disco", "Parte", "Nome")
	for _, e := range d.Children[:min(20, len(d.Children))] {
		fmt.Fprintf(out, "%11s  %6s  %s %s\n", human(e.Disk), percent(e.Disk, root.Disk), e.marker(), e.label())
	}
	if n := len(d.Children) - 20; n > 0 {
		fmt.Fprintf(out, "… mais %s\n", count(int64(n), "entrada", "entradas"))
	}
	fmt.Fprintf(out, "\n%s contabilizados  ·  %s\n", human(root.Disk), counts(d.Files, d.Dirs))
	fmt.Fprintln(out, d.notes())
	if d.Errors > 0 {
		fmt.Fprintln(out, "! Leitura parcial da pasta ou de uma subpasta.")
	}
	if d.Skipped > 0 {
		fmt.Fprintln(out, "Excluem-se pontos de reanálise e entradas offline.")
	}
	if d.Duplicates > 0 {
		fmt.Fprintln(out, "= O espaço de cada ficheiro é contado apenas na primeira ligação física encontrada.")
	}
}
