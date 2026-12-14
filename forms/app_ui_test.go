package forms

import (
	"fmt"
	"hash/fnv"
	"math/rand"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ipoluianov/altnotepad/app"
	"github.com/ipoluianov/altnotepad/config"
	"github.com/ipoluianov/altnotepad/editor"
	"github.com/ipoluianov/nui/ui"
	"github.com/ipoluianov/nui/ui/uitest"
)

// The tests of the main window run headless (nui's uitest) with every
// partial repaint checked against a whole one

func TestMain(m *testing.M) {
	switch os.Getenv("NUI_CHECK_REPAINT") {
	case "":
		os.Setenv("NUI_CHECK_REPAINT", "panic")
	case "off":
		os.Unsetenv("NUI_CHECK_REPAINT")
	}
	home, err := os.MkdirTemp("", "altnotepad-test-home")
	if err != nil {
		panic(err)
	}
	os.Setenv("HOME", home)
	app.NoExternal = true
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}

type testApp struct {
	t    *testing.T
	main *MainForm
	form *ui.Form
	w    *uitest.Window
	dir  string
}

// newTestApp builds the main window as main.go does, with a fresh config
func newTestApp(t *testing.T) *testApp {
	t.Helper()
	os.RemoveAll(config.ConfigDirectory())
	return newTestAppKeep(t)
}

// newTestAppKeep builds the main window with the config left by the last one
func newTestAppKeep(t *testing.T) *testApp {
	t.Helper()
	config.Init()
	s := config.GetSettings()
	SetLanguage("en")
	ApplyTheme(s.Theme)
	ApplyANSI(s)
	form := ui.NewForm()
	mf := NewMainForm()
	form.Panel().SetPanelPadding(0)
	form.Panel().AddWidget(0, 0, mf)
	form.SetMenuBar(mf.BuildMenuBar())
	mf.RestoreWindowState(form)
	form.OnClose = mf.RequestExit
	form.SetOnGlobalKeyDown(mf.OnGlobalKeyDown)
	form.SetOnLanguageChanged(mf.ApplyLanguage)
	form.SetOnActivated(mf.WindowActivated)
	form.SetOnFilesDropped(func(files []string, x, y int) { mf.OpenFiles(files) })
	mf.RestoreSession()
	mf.EnsureDocument()
	w := uitest.Show(t, form)
	mf.Activate()
	w.Settle()
	return &testApp{t: t, main: mf, form: form, w: w, dir: t.TempDir()}
}

func (a *testApp) text() string {
	return a.main.view().Document().String()
}

func (a *testApp) writeFile(name, content string) string {
	p := filepath.Join(a.dir, name)
	if err := os.WriteFile(p, []byte(content), 0644); err != nil {
		a.t.Fatal(err)
	}
	return p
}

func TestSmokeTyping(t *testing.T) {
	a := newTestApp(t)
	a.w.Type("hello world\nsecond line")
	if got := a.text(); got != "hello world\nsecond line" {
		t.Fatalf("text = %q", got)
	}
	a.w.Shortcut("Ctrl+Z")
	if got := a.text(); strings.Contains(got, "second line") {
		t.Fatalf("undo did nothing: %q", got)
	}
	a.w.Wait(100e6)
	if !strings.HasPrefix(a.w.Title(), "*new 1") {
		t.Errorf("title = %q", a.w.Title())
	}
}

// The commands not run by TestAllCommands: the exit, the deletion of the file
// (the others that start programs do nothing in the tests: app.NoExternal)
var externalCommands = map[string]bool{"file.exit": true, "file.deleteFile": true}

const sampleGo = `package main

import "fmt"

// main says hello
func main() {
	x := []int{3, 1, 2}
	for i, v := range x {
		fmt.Println(i, v) // print
	}
	if len(x) > 0 {
		fmt.Println("done")
	}
}

func helper(a, b int) int {
	return a + b
}
`

// closeDialogs closes the windows opened over the main one
func (a *testApp) closeDialogs() {
	for i := 0; i < 5; i++ {
		top := a.w.Top()
		if top == nil || top.Form == a.form {
			return
		}
		top.Key(ui.KeyEsc, ui.KeyModifiers{})
		if top.Closed() {
			continue
		}
		top.RequestClose()
		if !top.Closed() {
			top.Form.Close()
		}
		a.w.Settle()
	}
}

// Every command of the menus runs without a panic and repaints right, on a
// document with a selection
func TestAllCommands(t *testing.T) {
	a := newTestApp(t)
	path := a.writeFile("sample.go", sampleGo)
	a.main.OpenFile(path, 0)
	a.w.Settle()
	ids := make([]string, 0, len(a.main.commands))
	for id := range a.main.commands {
		if !externalCommands[id] {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for pass, prepare := range []func(v *editor.View){
		func(v *editor.View) { v.Exec("select-all", "") },
		func(v *editor.View) { v.SetCaret(v.Document().Len() / 2) },
		func(v *editor.View) { v.Document().SetText(nil) },
	} {
		for _, id := range ids {
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Errorf("pass %d: %s: panic: %v\n%s", pass, id, r, debug.Stack())
					}
				}()
				if a.main.curDoc() == nil {
					a.main.EnsureDocument()
				}
				v := a.main.view()
				if v.Document().Len() < 20 {
					v.Document().SetText([]byte(sampleGo))
				}
				prepare(v)
				a.main.runCommand(id)
				a.w.Settle()
				a.w.Tick()
				a.closeDialogs()
				a.w.Key(ui.KeyArrowDown, ui.KeyModifiers{Shift: true})
				a.w.Tick()
			}()
		}
	}
}

// openPanels opens a file in both views and shows the side panels, the
// search panel and the results
func (a *testApp) openPanels() {
	path := a.writeFile("sample.go", sampleGo)
	a.writeFile("other.txt", "alpha beta\ngamma fmt delta\n")
	a.main.OpenFile(path, 0)
	a.w.Settle()
	a.main.runCommand("view.cloneOther")
	a.main.workspace.openFolder(a.dir)
	a.main.workspace.SetVisible(true)
	a.main.runCommand("view.funcList")
	a.main.runCommand("view.docMap")
	a.main.runCommand("search.find")
	a.main.find.cmbFind.SetText("fmt")
	a.main.find.findAllIn(true)
	a.w.Settle()
	a.main.updateLayout()
	a.w.Settle()
}

func TestRepaintMonkey(t *testing.T) {
	steps, seeds := 300, 1
	if testing.Short() {
		steps = 80
	}
	// ALT_MONKEY=n runs n seeds of each scale
	if n, err := strconv.Atoi(os.Getenv("ALT_MONKEY")); err == nil && n > 0 {
		seeds = n
	}
	for _, scale := range []float64{1, 1.5, 2} {
		for seed := 0; seed < seeds; seed++ {
			t.Run(fmt.Sprintf("%v-%d", scale, seed), func(t *testing.T) {
				uitest.SetScreen(4000, 3000, scale)
				defer uitest.SetScreen(1920, 1080, 1)
				a := newTestApp(t)
				if seed%2 == 1 {
					a.w.Resize(1600, 1000)
				}
				a.openPanels()
				h := fnv.New64a()
				h.Write([]byte(t.Name()))
				monkey(t, a, rand.New(rand.NewSource(int64(h.Sum64()))), steps)
				frames, partial := a.form.RepaintStats()
				t.Logf("%d frames, %d in part", frames, partial)
			})
		}
	}
}

// monkey does random actions on the window; a frame that differs from the
// whole repaint fails the test, with the last actions
func monkey(t *testing.T, a *testApp, rnd *rand.Rand, steps int) {
	w := a.w
	var log []string
	defer func() {
		if r := recover(); r != nil {
			if len(log) > 15 {
				log = log[len(log)-15:]
			}
			msg := fmt.Sprint(r)
			if !strings.HasPrefix(msg, "nui: repaint check") {
				msg += "\n" + string(debug.Stack())
			}
			t.Fatalf("%s\nthe last actions:\n  %s", msg, strings.Join(log, "\n  "))
		}
	}()
	width, height := w.Size()
	point := func() uitest.Point { return uitest.Point{X: rnd.Intn(width), Y: rnd.Intn(height)} }
	for i := 0; i < steps && !w.Closed(); i++ {
		if top := w.Top(); top.Form != w.Form {
			log = append(log, "close the dialog "+top.Title())
			top.Key(ui.KeyEsc, ui.KeyModifiers{})
			if top = w.Top(); top.Form != w.Form {
				top.Form.Close()
				uitest.RunPosted()
			}
			continue
		}
		widgets := w.FindAll(func(x ui.Widgeter) bool { return x.IsVisible() && x.Width() > 0 && x.Height() > 0 })
		widget := func() ui.Widgeter { return widgets[rnd.Intn(len(widgets))] }
		switch n := rnd.Intn(100); {
		case n < 35:
			p := point()
			log = append(log, fmt.Sprintf("move to %v", p))
			w.Move(p)
		case n < 50:
			x := widget()
			log = append(log, fmt.Sprintf("hover %s", describe(x)))
			w.Move(x)
		case n < 62:
			p, dy := point(), rnd.Intn(7)-3
			log = append(log, fmt.Sprintf("wheel %d at %v", dy, p))
			w.Wheel(p, 0, dy)
		case n < 68:
			x, p := widget(), point()
			log = append(log, fmt.Sprintf("drag %s to %v", describe(x), p))
			w.Drag(x, p)
		case n < 78:
			x := widget()
			if risky(x) {
				continue
			}
			log = append(log, fmt.Sprintf("click %s", describe(x)))
			w.Click(x)
		case n < 88:
			log = append(log, "wait")
			w.Wait(time.Duration(rnd.Intn(4)) * 50 * time.Millisecond)
		default:
			keys := []ui.Key{ui.KeyTab, ui.KeyArrowDown, ui.KeyArrowUp, ui.KeyArrowRight, ui.KeyEsc, ui.KeyPageDown, ui.KeyEnter}
			if rnd.Intn(2) == 0 {
				log = append(log, "type")
				w.Type("ab")
			} else {
				k := keys[rnd.Intn(len(keys))]
				log = append(log, fmt.Sprintf("key %v", k))
				w.Key(k, ui.KeyModifiers{})
			}
		}
	}
	if !w.Closed() {
		w.Screenshot()
	}
}

func describe(x ui.Widgeter) string {
	s := x.TypeName()
	if x.Name() != "" {
		s += " " + x.Name()
	}
	if t, ok := x.(interface{ Text() string }); ok && t.Text() != "" {
		s += fmt.Sprintf(" %q", t.Text())
	}
	if tt, ok := x.(interface{ Tooltip() string }); ok && tt.Tooltip() != "" {
		s += fmt.Sprintf(" [%s]", tt.Tooltip())
	}
	return s
}

// risky tells the widgets not to click: those that quit or delete
func risky(x ui.Widgeter) bool {
	t, ok := x.(interface{ Text() string })
	if !ok {
		return false
	}
	s := strings.ToLower(t.Text())
	for _, word := range []string{"exit", "quit", "delete", "print"} {
		if strings.Contains(s, word) {
			return true
		}
	}
	return false
}

// On a screen of scale 2 the editor paints all of its area, in the pixels
// of the screen (it used to paint at scale 1 in its top left quarter)
func TestEditorFillsAtScale2(t *testing.T) {
	uitest.SetScreen(4000, 3000, 2)
	defer uitest.SetScreen(1920, 1080, 1)
	a := newTestApp(t)
	var b strings.Builder
	for i := 0; i < 200; i++ {
		b.WriteString(strings.Repeat("W", 300) + "\n")
	}
	a.main.view().Document().SetText([]byte(b.String()))
	img := a.w.Screenshot()
	v := a.main.view()
	bg := editorScheme(a.main.settings()).Background
	// The bottom right corner of the text, in the pixels of the image
	x0 := (v.X() + v.Width()*3/4) * 2
	y0 := (v.Y() + v.Height()*3/4) * 2
	ink, back := 0, 0
	for y := y0; y < y0+40; y++ {
		for x := x0; x < x0+40; x++ {
			c := img.RGBAAt(x, y)
			if c.R == bg.R && c.G == bg.G && c.B == bg.B {
				back++
			} else {
				ink++
			}
		}
	}
	if ink == 0 || back == 0 {
		t.Fatalf("no text drawn at the bottom right of the editor: %d pixels of ink, %d of the background", ink, back)
	}
}
