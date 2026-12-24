package main

import (
	"os"
	"strings"
	"sync"
	"unicode"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernelConsole = windows.NewLazySystemDLL("kernel32.dll")
	readInput     = kernelConsole.NewProc("ReadConsoleInputW")
	cursorInfo    = kernelConsole.NewProc("GetConsoleCursorInfo")
)

type console struct {
	inMode, outMode uint32
	showCursor      bool
	stop            chan struct{}
	reader          sync.WaitGroup
}

func openConsole() (*console, error) {
	c := &console{stop: make(chan struct{})}
	if err := windows.GetConsoleMode(windows.Stdin, &c.inMode); err != nil {
		return nil, err
	}
	if err := windows.GetConsoleMode(windows.Stdout, &c.outMode); err != nil {
		return nil, err
	}
	var cursor struct{ size, visible uint32 }
	if ok, _, err := cursorInfo.Call(uintptr(windows.Stdout), uintptr(unsafe.Pointer(&cursor))); ok == 0 {
		return nil, err
	}
	c.showCursor = cursor.visible != 0
	// Deliver Ctrl+C as a key so the usual cleanup path runs on cancellation.
	input := (c.inMode | windows.ENABLE_EXTENDED_FLAGS) &^ (windows.ENABLE_LINE_INPUT |
		windows.ENABLE_ECHO_INPUT | windows.ENABLE_PROCESSED_INPUT |
		windows.ENABLE_QUICK_EDIT_MODE | windows.ENABLE_VIRTUAL_TERMINAL_INPUT)
	if err := windows.SetConsoleMode(windows.Stdin, input); err != nil {
		return nil, err
	}
	output := c.outMode | windows.ENABLE_PROCESSED_OUTPUT | windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING
	if err := windows.SetConsoleMode(windows.Stdout, output); err != nil {
		windows.SetConsoleMode(windows.Stdin, c.inMode)
		return nil, err
	}
	if _, err := os.Stdout.WriteString("\x1b[?1049h\x1b[?25l"); err != nil {
		c.close()
		return nil, err
	}
	return c, nil
}

func (c *console) close() {
	close(c.stop)
	c.reader.Wait()
	restore := "\x1b[0m\x1b[?1049l"
	if c.showCursor {
		restore += "\x1b[?25h"
	} else {
		restore += "\x1b[?25l"
	}
	os.Stdout.WriteString(restore)
	windows.SetConsoleMode(windows.Stdout, c.outMode)
	windows.SetConsoleMode(windows.Stdin, c.inMode)
}

func (c *console) size() (int, int) {
	var info windows.ConsoleScreenBufferInfo
	if err := windows.GetConsoleScreenBufferInfo(windows.Stdout, &info); err != nil {
		return 80, 24
	}
	w := info.Window
	return int(w.Right-w.Left) + 1, int(w.Bottom-w.Top) + 1
}

func (c *console) draw(frame string) error {
	// Go writes UTF-8 strings to Windows consoles via WriteConsoleW.
	// Overwrite first, then erase only the unused part of each row.
	frame = strings.ReplaceAll(frame, "\r\n", "\x1b[0m\x1b[K\r\n")
	_, err := os.Stdout.WriteString("\x1b[H" + frame + "\x1b[0m\x1b[J")
	return err
}

// Win32 INPUT_RECORD with the union interpreted as a KEY_EVENT_RECORD.
type inputRecord struct {
	event, padding uint16
	down           int32
	repeat, vk     uint16
	scan, char     uint16
	control        uint32
}

func (e inputRecord) key() string {
	if e.event != 1 || e.down == 0 {
		return ""
	}
	const ctrl = 0x04 | 0x08
	if e.char == 3 || (e.vk == 'C' && e.control&ctrl != 0) {
		return "ctrl+c"
	}
	switch e.vk {
	case 0x08:
		return "backspace"
	case 0x0d:
		return "enter"
	case 0x1b:
		return "esc"
	case 0x21:
		return "pgup"
	case 0x22:
		return "pgdn"
	case 0x23:
		return "end"
	case 0x24:
		return "home"
	case 0x25:
		return "left"
	case 0x26:
		return "up"
	case 0x27:
		return "right"
	case 0x28:
		return "down"
	}
	if unicode.IsPrint(rune(e.char)) {
		return string(rune(e.char))
	}
	return ""
}

func (c *console) keys() <-chan string {
	keys := make(chan string)
	c.reader.Go(func() {
		defer close(keys)
		for {
			select {
			case <-c.stop:
				return
			default:
			}
			// A bounded wait lets close stop the reader without another key.
			state, err := windows.WaitForSingleObject(windows.Stdin, 80)
			if err != nil {
				return
			}
			if state == uint32(windows.WAIT_TIMEOUT) {
				continue
			}
			var e inputRecord
			var n uint32
			ok, _, _ := readInput.Call(uintptr(windows.Stdin), uintptr(unsafe.Pointer(&e)), 1, uintptr(unsafe.Pointer(&n)))
			if ok == 0 || n == 0 {
				return
			}
			if key := e.key(); key != "" {
				for range e.repeat {
					select {
					case keys <- key:
					case <-c.stop:
						return
					}
				}
			}
		}
	})
	return keys
}
