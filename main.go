package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

//go:embed LICENCAS.txt
var licenses string

const version = "1.0.0"

const usage = `ncdu-win  ` + version + `  ·  Windows x64  ·  NTFS

  ncdu                     Analisar C:\
  ncdu .                   Explorar a pasta atual
  ncdu --resumo "D:\Jogos" Ver as 20 maiores entradas

Usa as setas para navegar, ? para ajuda e q para sair.
O analisador só lê metadados. Não apaga ficheiros.

  --version   Mostrar a versão
  --licencas  Consultar as licenças de terceiros`

func run(args []string) error {
	path := "C:\\"
	summary, provided := false, false
	for _, arg := range args {
		switch arg {
		case "--version":
			fmt.Println("ncdu-win", version)
			return nil
		case "--licencas":
			fmt.Print(licenses)
			return nil
		case "--help", "-h", "/?":
			fmt.Println(usage)
			return nil
		case "--resumo":
			summary = true
		default:
			if provided || strings.HasPrefix(arg, "-") {
				return errors.New(usage)
			}
			path, provided = arg, true
		}
	}
	v, err := openVolume(path)
	if err != nil {
		return err
	}
	var mode uint32
	if summary || windows.GetConsoleMode(windows.Stdin, &mode) != nil || windows.GetConsoleMode(windows.Stdout, &mode) != nil {
		root, err := scan(context.Background(), v.path, v.list, &Progress{})
		if err != nil {
			return err
		}
		v.refresh()
		report(os.Stdout, v, root)
		return nil
	}
	c, err := openConsole()
	if err != nil {
		return fmt.Errorf("não foi possível iniciar a consola (%w)", err)
	}
	defer c.close()
	keys := c.keys()
	for {
		root, err := readTree(c, v, keys)
		if err != nil {
			return err
		}
		v.refresh()
		again, err := navigate(c, v, browse(root), keys)
		if !again || err != nil {
			return err
		}
		v, err = openVolume(v.path)
		if err != nil {
			return err
		}
	}
}

func readTree(c *console, v *volume, keys <-chan string) (*Entry, error) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := new(Progress)
	start := time.Now()
	tick := time.NewTicker(150 * time.Millisecond)
	defer tick.Stop()
	done := make(chan struct{})
	var root *Entry
	var err error
	go func() {
		defer close(done)
		root, err = scan(ctx, v.path, v.list, p)
	}()
	for {
		cols, h := c.size()
		if drawErr := c.draw(loading(v, p, time.Since(start), cols, h)); drawErr != nil {
			cancel()
			<-done
			return nil, drawErr
		}
		select {
		case <-done:
			return root, err
		case k, ok := <-keys:
			if !ok || k == "q" || k == "Q" || k == "esc" || k == "ctrl+c" {
				cancel()
				<-done
				return nil, context.Canceled
			}
		case <-tick.C:
		}
	}
}

func navigate(c *console, v *volume, b *browser, keys <-chan string) (bool, error) {
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	cols, h := c.size()
	for {
		if err := c.draw(b.frame(v, cols, h)); err != nil {
			return false, err
		}
	wait:
		for {
			select {
			case k, ok := <-keys:
				if !ok || k == "ctrl+c" || k == "q" || k == "Q" {
					return false, nil
				}
				if k == "r" && !b.info && !b.help {
					return true, nil
				}
				b.handle(k, pageSize(h))
				break wait
			case <-tick.C:
				x, y := c.size()
				if x != cols || y != h {
					cols, h = x, y
					break wait
				}
			}
		}
	}
}

func main() {
	if err := run(os.Args[1:]); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, "ncdu-win —", err)
		os.Exit(1)
	}
}
