package forms

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// TestShots saves screenshots of the main window and the dialogs to
// $ALT_SHOTS, to look at them: go test ./forms -run Shots
func TestShots(t *testing.T) {
	dir := os.Getenv("ALT_SHOTS")
	if dir == "" {
		t.Skip("ALT_SHOTS is not set")
	}
	a := newTestApp(t)
	a.openPanels()
	shot := func(name string) {
		top := a.w.Top()
		img := top.Screenshot()
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, img)
		f.Close()
	}
	shot("main")
	for _, id := range []string{
		"settings.preferences", "settings.shortcuts", "search.goto", "edit.columnEditor", "view.summary",
		"window.list", "help.about", "run.run", "hash.text.MD5", "macro.runMulti", "file.rename",
	} {
		if a.main.commands[id] == nil {
			t.Logf("no command %s", id)
			continue
		}
		a.main.runCommand(id)
		a.w.Settle()
		shot(id)
		a.closeDialogs()
	}
	for _, mode := range []string{"search.replace", "search.findInFiles", "search.mark"} {
		a.main.runCommand(mode)
		a.w.Settle()
		shot(mode)
	}
}

func saveShot(t *testing.T, img image.Image, path string) {
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	png.Encode(f, img)
	f.Close()
}
