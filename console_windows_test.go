package main

import (
	"testing"
	"unsafe"
)

func TestConsoleKeyEvents(t *testing.T) {
	if unsafe.Sizeof(inputRecord{}) != 20 {
		t.Fatal("invalid Win32 INPUT_RECORD layout")
	}
	for _, test := range []struct {
		event inputRecord
		want  string
	}{
		{inputRecord{event: 1, down: 1, vk: 0x26}, "up"},
		{inputRecord{event: 1, down: 1, vk: 0x0d}, "enter"},
		{inputRecord{event: 1, down: 1, vk: 'C', control: 8}, "ctrl+c"},
		{inputRecord{event: 1, down: 1, char: 3}, "ctrl+c"},
		{inputRecord{event: 1, down: 1, char: '?'}, "?"},
		{inputRecord{event: 1, down: 1, char: 'ç'}, "ç"},
		{inputRecord{event: 1, down: 0, char: 'q'}, ""},
		{inputRecord{event: 4, down: 1, char: 'q'}, ""},
	} {
		if got := test.event.key(); got != test.want {
			t.Errorf("%+v => %q, want %q", test.event, got, test.want)
		}
	}
}
