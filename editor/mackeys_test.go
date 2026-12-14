package editor

import (
	"testing"

	"github.com/ipoluianov/nui/ui"
)

func TestMacKeys(t *testing.T) {
	cases := []struct {
		key  ui.Key
		mods ui.KeyModifiers
		want string
	}{
		{ui.KeyArrowLeft, ui.KeyModifiers{Cmd: true}, "home"},
		{ui.KeyArrowRight, ui.KeyModifiers{Cmd: true, Shift: true}, "end-extend"},
		{ui.KeyArrowUp, ui.KeyModifiers{Cmd: true}, "doc-start"},
		{ui.KeyArrowDown, ui.KeyModifiers{Cmd: true, Shift: true}, "doc-end-extend"},
		{ui.KeyArrowLeft, ui.KeyModifiers{Alt: true}, "word-left"},
		{ui.KeyArrowRight, ui.KeyModifiers{Alt: true, Shift: true}, "word-right-extend"},
		{ui.KeyArrowUp, ui.KeyModifiers{Alt: true}, "move-lines-up"},
		{ui.KeyArrowDown, ui.KeyModifiers{Alt: true, Shift: true}, "line-down-rect"},
		{ui.KeyBackspace, ui.KeyModifiers{Cmd: true}, "delete-line-left"},
		{ui.KeyBackspace, ui.KeyModifiers{Alt: true}, "delete-word-left"},
		{ui.KeyDelete, ui.KeyModifiers{Alt: true}, "delete-word-right"},
		{ui.KeyZ, ui.KeyModifiers{Cmd: true, Shift: true}, "redo"},
		{ui.KeyArrowUp, ui.KeyModifiers{Ctrl: true, Shift: true}, "move-lines-up"},
		{ui.KeyArrowLeft, ui.KeyModifiers{}, "char-left"},
	}
	for _, c := range cases {
		k, m := macKey(c.key, c.mods)
		if got := keyCommand(k, m); got != c.want {
			t.Errorf("%v %+v: %q, want %q", c.key, c.mods, got, c.want)
		}
	}
}
