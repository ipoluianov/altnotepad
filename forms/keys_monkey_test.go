package forms

import (
	"fmt"
	"math/rand"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"

	"github.com/ipoluianov/nui/ui"
)

// TestKeysMonkey presses the shortcuts of the commands, the editing keys
// and types at random; a panic fails it with the last keys.
// ALT_KEYS_MONKEY=n runs n seeds.
func TestKeysMonkey(t *testing.T) {
	seeds, steps := 2, 400
	if testing.Short() {
		seeds, steps = 1, 150
	}
	if n, err := strconv.Atoi(os.Getenv("ALT_KEYS_MONKEY")); err == nil && n > 0 {
		seeds = n
	}
	for seed := 0; seed < seeds; seed++ {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			a := newTestApp(t)
			a.openPanels()
			rnd := rand.New(rand.NewSource(int64(seed)))
			var shortcuts []Shortcut
			for sc, cmd := range a.main.shortcuts {
				if !externalCommands[cmd.ID] {
					shortcuts = append(shortcuts, sc)
				}
			}
			// The map's order is random: sorted for the same run each time
			sortShortcuts(shortcuts)
			editKeys := []ui.Key{ui.KeyArrowLeft, ui.KeyArrowRight, ui.KeyArrowUp, ui.KeyArrowDown, ui.KeyHome, ui.KeyEnd,
				ui.KeyPageUp, ui.KeyPageDown, ui.KeyBackspace, ui.KeyDelete, ui.KeyEnter, ui.KeyTab, ui.KeyEsc, ui.KeyZ, ui.KeyY, ui.KeyA, ui.KeyC, ui.KeyV, ui.KeyX}
			var log []string
			defer func() {
				if r := recover(); r != nil {
					if len(log) > 20 {
						log = log[len(log)-20:]
					}
					t.Fatalf("panic: %v\n%s\nthe last keys:\n  %s", r, debug.Stack(), strings.Join(log, "\n  "))
				}
			}()
			for i := 0; i < steps; i++ {
				if a.hasDialog() {
					log = append(log, "close the dialog "+a.w.Top().Title())
					a.closeDialogs()
					continue
				}
				if a.w.Popup() != nil {
					a.w.Key(ui.KeyEsc, ui.KeyModifiers{})
				}
				switch n := rnd.Intn(10); {
				case n < 3:
					sc := shortcuts[rnd.Intn(len(shortcuts))]
					log = append(log, sc.String()+" "+a.main.shortcuts[sc].ID)
					a.w.Key(sc.Key, ui.KeyModifiers{Ctrl: sc.Ctrl, Shift: sc.Shift, Alt: sc.Alt})
				case n < 7:
					k := editKeys[rnd.Intn(len(editKeys))]
					mods := ui.KeyModifiers{Shift: rnd.Intn(3) == 0, Ctrl: rnd.Intn(3) == 0, Alt: rnd.Intn(6) == 0}
					log = append(log, fmt.Sprintf("key %v %+v", k, mods))
					a.w.Key(k, mods)
				case n < 9:
					s := []string{"x", "foo ", "{\n", "\t", "ä€", "\"", "(", "fmt", "中文"}[rnd.Intn(9)]
					log = append(log, fmt.Sprintf("type %q", s))
					a.w.Type(s)
				default:
					log = append(log, "wait")
					a.w.Wait(60 * 1e6)
				}
				if a.main.curDoc() == nil && !a.w.Closed() {
					a.main.EnsureDocument()
				}
			}
		})
	}
}

func sortShortcuts(s []Shortcut) {
	key := func(sc Shortcut) string { return fmt.Sprintf("%04d%v%v%v", sc.Key, sc.Ctrl, sc.Shift, sc.Alt) }
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && key(s[j]) < key(s[j-1]); j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
