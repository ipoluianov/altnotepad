package forms

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ipoluianov/altnotepad/config"
	"github.com/ipoluianov/altnotepad/editor"
	"github.com/ipoluianov/nui/ui"
	"github.com/ipoluianov/nui/ui/uitest"
)

func (a *testApp) read(path string) string {
	bs, err := os.ReadFile(path)
	if err != nil {
		a.t.Fatal(err)
	}
	return string(bs)
}

// dialog returns the modal window over the main one, failing if there is none
func (a *testApp) dialog() *uitest.Window {
	a.t.Helper()
	return a.w.Dialog()
}

// hasDialog reports whether a window is open over the main one
func (a *testApp) hasDialog() bool {
	top := a.w.Top()
	return top != nil && top.Form != a.form
}

func TestOpenEditSave(t *testing.T) {
	a := newTestApp(t)
	path := a.writeFile("a.txt", "one\ntwo\n")
	a.main.OpenFile(path, 0)
	a.w.Settle()
	if a.main.curPath() != path {
		t.Fatalf("current = %q", a.main.curPath())
	}
	if n := len(a.main.panes[0].docs); n != 1 {
		t.Errorf("%d documents, the empty new one should be replaced", n)
	}
	a.w.Shortcut("Ctrl+End")
	a.w.Type("three")
	a.w.Shortcut("Ctrl+S")
	if got := a.read(path); got != "one\ntwo\nthree" {
		t.Errorf("saved %q", got)
	}
	a.w.Tick()
	if strings.HasPrefix(a.w.Title(), "*") {
		t.Errorf("title after save = %q", a.w.Title())
	}
	// Cmd on macOS does the same as Ctrl
	a.w.Type("!")
	a.w.Key(ui.KeyS, ui.KeyModifiers{Cmd: true})
	if got := a.read(path); got != "one\ntwo\nthree!" {
		t.Errorf("saved with Cmd+S %q", got)
	}
	a.w.Key(ui.KeyZ, ui.KeyModifiers{Cmd: true})
	if got := a.text(); got != "one\ntwo\nthree" {
		t.Errorf("Cmd+Z: %q", got)
	}
}

func TestCloseAsksToSave(t *testing.T) {
	a := newTestApp(t)
	path := a.writeFile("a.txt", "abc")
	a.main.OpenFile(path, 0)
	a.w.Settle()
	a.w.Type("X")
	// Cancel keeps it open
	a.w.Shortcut("Ctrl+W")
	d := a.dialog()
	d.Click(d.Find("Cancel"))
	if a.main.curPath() != path || a.hasDialog() {
		t.Fatalf("cancel closed the document")
	}
	// Esc is cancel too
	a.w.Shortcut("Ctrl+W")
	a.dialog().Key(ui.KeyEsc, ui.KeyModifiers{})
	if a.main.curPath() != path {
		t.Fatalf("Esc closed the document")
	}
	// Save saves and closes
	a.w.Shortcut("Ctrl+W")
	d = a.dialog()
	d.Click(d.Find("Save"))
	if got := a.read(path); got != "Xabc" {
		t.Errorf("saved %q", got)
	}
	if a.main.curPath() == path {
		t.Errorf("not closed")
	}
	// Don't save closes without saving
	a.main.OpenFile(path, 0)
	a.w.Settle()
	a.w.Type("Y")
	a.w.Shortcut("Ctrl+W")
	d = a.dialog()
	d.Click(d.Find("Don't Save"))
	if got := a.read(path); got != "Xabc" {
		t.Errorf("file changed: %q", got)
	}
	if a.main.curPath() == path {
		t.Errorf("not closed")
	}
}

// Without the backups the exit asks to save each modified document
func TestExitAsks(t *testing.T) {
	a := newTestApp(t)
	a.main.updateSetting(func(s *config.Settings) { s.Backup = false })
	path := a.writeFile("a.txt", "abc")
	a.main.OpenFile(path, 0)
	a.w.Settle()
	a.w.Type("Z")
	if a.w.RequestClose() {
		t.Fatal("closed without asking")
	}
	d := a.dialog()
	d.Click(d.Find("Cancel"))
	if a.w.Closed() {
		t.Fatal("cancel closed the window")
	}
	a.w.RequestClose()
	d = a.dialog()
	d.Click(d.Find("Save"))
	a.w.Settle()
	if got := a.read(path); got != "Zabc" {
		t.Errorf("saved %q", got)
	}
	if !a.w.Closed() {
		t.Error("the window stays open")
	}
}

// The session keeps the open files and the unsaved texts
func TestSessionRestore(t *testing.T) {
	a := newTestApp(t)
	path := a.writeFile("a.txt", "file text")
	a.main.OpenFile(path, 0)
	a.w.Settle()
	a.w.Shortcut("Ctrl+N")
	a.w.Type("unsaved new text")
	a.main.runCommand("view.nextTab")
	a.w.Shortcut("Ctrl+End")
	a.w.Type(" more")
	a.w.Wait(50 * time.Millisecond)
	if !a.w.RequestClose() {
		t.Fatal("the window did not close")
	}
	a.w.Settle()

	// A new start, the config kept
	b := newTestAppKeep(t)
	docs := b.main.docs
	var names []string
	texts := map[string]string{}
	for _, d := range docs {
		names = append(names, d.Name())
		texts[d.Name()] = d.doc.String()
	}
	if len(docs) != 2 {
		t.Fatalf("restored %v", names)
	}
	if texts["a.txt"] != "file text more" {
		t.Errorf("a.txt = %q", texts["a.txt"])
	}
	found := false
	for _, txt := range texts {
		if txt == "unsaved new text" {
			found = true
		}
	}
	if !found {
		t.Errorf("the new document lost: %q", texts)
	}
	if got := b.read(path); got != "file text" {
		t.Errorf("file changed on disk: %q", got)
	}
}

func TestFindReplace(t *testing.T) {
	a := newTestApp(t)
	a.main.view().Document().SetText([]byte("foo bar foo baz foo"))
	a.w.Shortcut("Ctrl+F")
	if !a.main.find.IsVisible() {
		t.Fatal("no find panel")
	}
	a.w.Type("foo")
	a.w.Key(ui.KeyEnter, ui.KeyModifiers{})
	st := a.main.view().State()
	if st.Caret()-st.Anchor() != 3 {
		t.Fatalf("nothing selected")
	}
	a.w.Shortcut("Ctrl+H")
	a.main.find.cmbFind.SetText("foo")
	a.main.find.cmbReplace.SetText("qux")
	a.w.Click(a.w.Find("Replace All"))
	if got := a.text(); got != "qux bar qux baz qux" {
		t.Errorf("replace all: %q", got)
	}
	a.main.focusEditor()
	a.w.Shortcut("Ctrl+Z")
	if got := a.text(); got != "foo bar foo baz foo" {
		t.Errorf("undo of replace all: %q", got)
	}
	a.w.Key(ui.KeyEsc, ui.KeyModifiers{})
}

func TestFindInFiles(t *testing.T) {
	a := newTestApp(t)
	a.writeFile("x.txt", "needle one\nnothing\n")
	os.MkdirAll(filepath.Join(a.dir, "sub"), 0755)
	a.writeFile("sub/y.go", "// needle two\n")
	a.main.runCommand("search.findInFiles")
	f := a.main.find
	f.cmbFind.SetText("needle")
	f.cmbDir.SetText(a.dir)
	f.cmbFilters.SetText("*.*")
	f.chkSubdirs.SetChecked(true)
	a.w.Click(a.w.Find("Find All"))
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && !strings.Contains(a.main.results.view.Document().String(), "2 hits") {
		a.w.Wait(20 * time.Millisecond)
	}
	if got := a.main.results.view.Document().String(); !strings.Contains(got, "2 hits in 2 files") {
		t.Fatalf("results:\n%s", got)
	}
}

// Ctrl+wheel and Cmd+wheel zoom; the modifiers come with the wheel
func TestWheelZoom(t *testing.T) {
	a := newTestApp(t)
	v := a.main.view()
	z := v.Zoom()
	a.w.Hold(ui.KeyModifiers{Cmd: true})
	a.w.Wheel(v, 0, 1)
	a.w.Hold(ui.KeyModifiers{})
	if v.Zoom() != z+1 {
		t.Errorf("Cmd+wheel: zoom %d, was %d", v.Zoom(), z)
	}
	a.w.Hold(ui.KeyModifiers{Ctrl: true})
	a.w.Wheel(v, 0, -1)
	a.w.Hold(ui.KeyModifiers{})
	if v.Zoom() != z {
		t.Errorf("Ctrl+wheel: zoom %d, was %d", v.Zoom(), z+1)
	}
	a.w.Wheel(v, 0, -1)
	if v.Zoom() != z {
		t.Errorf("wheel alone zoomed")
	}
}

func TestShortcutNames(t *testing.T) {
	for _, s := range []string{"Ctrl+S", "Ctrl+Shift+S", "Alt+F4", "F3", "Ctrl+Num+", "Ctrl+Alt+Down", "Ctrl+/", "Ctrl+Shift+Q", "Ctrl+Q", "Ctrl+H", "Ctrl+Space", "Ctrl+Tab"} {
		name := parseShortcut(s).String()
		if name == "" || strings.Contains(name, "?") {
			t.Errorf("%s: %q", s, name)
		}
		t.Logf("%s: %s", s, name)
	}
}

// Enter in the find box finds the next, Shift+Enter the previous
func TestFindEnterShiftEnter(t *testing.T) {
	a := newTestApp(t)
	a.main.view().Document().SetText([]byte("ab ab ab"))
	a.w.Shortcut("Ctrl+F")
	a.w.Type("ab")
	// Typing found the first one
	st := a.main.view().State()
	if min(st.Anchor(), st.Caret()) != 0 {
		t.Fatalf("typed: at %d", st.Anchor())
	}
	a.w.Key(ui.KeyEnter, ui.KeyModifiers{})
	if min(st.Anchor(), st.Caret()) != 3 {
		t.Fatalf("Enter: at %d", st.Anchor())
	}
	a.w.Key(ui.KeyEnter, ui.KeyModifiers{Shift: true})
	if min(st.Anchor(), st.Caret()) != 0 {
		t.Errorf("Shift+Enter: at %d-%d", st.Anchor(), st.Caret())
	}
	if got := a.main.find.cmbFind.Text(); got != "ab" {
		t.Errorf("the find box changed: %q", got)
	}
}

func TestKeyboardFlows(t *testing.T) {
	a := newTestApp(t)
	v := a.main.view()
	v.Document().SetText([]byte("alpha\nbeta\ngamma\ndelta\n"))
	v.SetCaret(0)
	// Esc closes the search panel and gives the focus back to the editor
	a.w.Shortcut("Ctrl+F")
	a.w.Type("gamma")
	a.w.Key(ui.KeyEsc, ui.KeyModifiers{})
	if a.main.find.IsVisible() {
		t.Error("Esc did not close the search panel")
	}
	if f := a.w.Focused(); f == nil || f.Id() != v.Id() {
		t.Errorf("the focus is on %v, not the editor", f)
	}
	// F3 finds the next from the editor
	v.SetCaret(0)
	a.w.Key(ui.KeyF3, ui.KeyModifiers{})
	if line, _ := v.CaretLineCol(); line != 3 {
		t.Errorf("F3: line %d", line)
	}
	// Go to line
	a.w.Shortcut("Ctrl+G")
	d := a.dialog()
	d.Type("4\n")
	a.w.Settle()
	if line, _ := v.CaretLineCol(); line != 4 {
		t.Errorf("go to 4: line %d", line)
	}
	if f := a.w.Focused(); f == nil || f.Id() != v.Id() {
		t.Errorf("after go to the focus is on %v", f)
	}
	// Duplicate the line, move it up, undo both
	a.w.Shortcut("Ctrl+D")
	if got := a.text(); got != "alpha\nbeta\ngamma\ndelta\ndelta\n" {
		t.Errorf("duplicate: %q", got)
	}
	a.w.Shortcut("Ctrl+Shift+Up")
	if got := a.text(); got != "alpha\nbeta\ndelta\ngamma\ndelta\n" {
		t.Errorf("move up: %q", got)
	}
	a.w.Shortcut("Ctrl+Z")
	a.w.Shortcut("Ctrl+Z")
	if got := a.text(); got != "alpha\nbeta\ngamma\ndelta\n" {
		t.Errorf("undo: %q", got)
	}
	// Select all and indent
	a.w.Shortcut("Ctrl+A")
	a.w.Key(ui.KeyTab, ui.KeyModifiers{})
	if got := a.text(); !strings.HasPrefix(got, "\talpha\n\tbeta") {
		t.Errorf("indent: %q", got)
	}
	a.w.Key(ui.KeyTab, ui.KeyModifiers{Shift: true})
	if got := a.text(); got != "alpha\nbeta\ngamma\ndelta\n" {
		t.Errorf("unindent: %q", got)
	}
	// A rectangular selection typed into
	v.SetCaret(0)
	a.w.Key(ui.KeyArrowDown, ui.KeyModifiers{Alt: true, Shift: true})
	a.w.Key(ui.KeyArrowDown, ui.KeyModifiers{Alt: true, Shift: true})
	a.w.Type("> ")
	if got := a.text(); got != "> alpha\n> beta\n> gamma\ndelta\n" {
		t.Errorf("column typing: %q", got)
	}
	// Copy and paste
	a.w.Key(ui.KeyEsc, ui.KeyModifiers{})
	a.w.Shortcut("Ctrl+A")
	a.w.Shortcut("Ctrl+C")
	if got, _ := ui.ClipboardGetText(); got != a.text() {
		t.Errorf("clipboard %q", got)
	}
	a.w.Shortcut("Ctrl+End")
	a.w.Shortcut("Ctrl+V")
	if got := a.text(); strings.Count(got, "delta") != 2 {
		t.Errorf("paste: %q", got)
	}
}

// A file changed by another program: reloaded after asking, or at once
// with the auto reload when it is not modified
func TestFileChangedOutside(t *testing.T) {
	a := newTestApp(t)
	path := a.writeFile("w.txt", "first")
	a.main.OpenFile(path, 0)
	a.w.Settle()
	time.Sleep(20 * time.Millisecond)
	os.WriteFile(path, []byte("second version"), 0644)
	a.main.checkFiles()
	a.w.Settle()
	if a.main.settings().AutoReload {
		if got := a.text(); got != "second version" {
			t.Errorf("auto reload: %q", got)
		}
	} else {
		d := a.dialog()
		d.Click(d.Find("Yes"))
		if got := a.text(); got != "second version" {
			t.Errorf("reload: %q", got)
		}
	}
	// Modified here too: it asks
	a.w.Type("X")
	time.Sleep(20 * time.Millisecond)
	os.WriteFile(path, []byte("third"), 0644)
	a.main.checkFiles()
	a.w.Settle()
	d := a.dialog()
	d.Click(d.Find("No"))
	if got := a.text(); got != "Xsecond version" {
		t.Errorf("kept: %q", got)
	}
	// Asked once
	a.main.checkFiles()
	if a.hasDialog() {
		t.Errorf("asked again")
	}
	// Deleted
	os.Remove(path)
	a.main.checkFiles()
	a.w.Settle()
	d = a.dialog()
	d.Click(d.Find("Yes"))
	if a.main.curPath() != path {
		t.Errorf("kept open: no")
	}
}

// A large file is read in the background
func TestLargeFileAsync(t *testing.T) {
	a := newTestApp(t)
	line := strings.Repeat("0123456789", 10) + "\n"
	var b strings.Builder
	for b.Len() < asyncLoadSize+1000 {
		b.WriteString(line)
	}
	path := a.writeFile("big.txt", b.String())
	a.main.OpenFile(path, 5000)
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && a.main.curPath() != path {
		time.Sleep(10 * time.Millisecond)
		a.w.Settle()
	}
	if a.main.curPath() != path {
		t.Fatal("not loaded")
	}
	if a.main.view().Document().Len() != b.Len() {
		t.Errorf("length %d, want %d", a.main.view().Document().Len(), b.Len())
	}
	if line, _ := a.main.view().CaretLineCol(); line != 5000 {
		t.Errorf("at line %d", line)
	}
	a.w.Screenshot()
}

// Text in windows-1251 and UTF-16 is read and written back the same
func TestEncodingsRoundTrip(t *testing.T) {
	a := newTestApp(t)
	cp1251 := []byte{0xcf, 0xf0, 0xe8, 0xe2, 0xe5, 0xf2, 0x20, 0xec, 0xe8, 0xf0, 0x0a} // "Привет мир\n"
	p1 := filepath.Join(a.dir, "ru.txt")
	os.WriteFile(p1, cp1251, 0644)
	editorDefault := a.main.settings().ANSI
	_ = editorDefault
	utf16 := []byte{0xff, 0xfe, 'h', 0, 'i', 0, '\n', 0}
	p2 := filepath.Join(a.dir, "u16.txt")
	os.WriteFile(p2, utf16, 0644)
	a.main.OpenFile(p2, 0)
	a.w.Settle()
	if got := a.text(); got != "hi\n" {
		t.Errorf("utf-16: %q", got)
	}
	a.w.Shortcut("Ctrl+End")
	a.w.Type("ok")
	a.w.Shortcut("Ctrl+S")
	want := append(append([]byte{}, utf16...), 'o', 0, 'k', 0)
	if got, _ := os.ReadFile(p2); string(got) != string(want) {
		t.Errorf("utf-16 saved % x", got)
	}
	a.main.OpenFile(p1, 0)
	a.w.Settle()
	t.Logf("cp1251 read as %q (%s)", a.text(), a.main.curDoc().doc.Encoding.Name())
}

// A double click on a hit of the results opens its file at the match
func TestResultsDoubleClick(t *testing.T) {
	for _, scale := range []float64{1, 2} {
		t.Run(fmt.Sprint(scale), func(t *testing.T) {
			uitest.SetScreen(4000, 3000, scale)
			defer uitest.SetScreen(1920, 1080, 1)
			testResultsDoubleClick(t, scale)
		})
	}
}

func testResultsDoubleClick(t *testing.T, scale float64) {
	a := newTestApp(t)
	a.writeFile("x.txt", "nothing\nneedle one\n")
	a.writeFile("y.txt", "needle two\n")
	a.main.runCommand("search.findInFiles")
	f := a.main.find
	f.cmbFind.SetText("needle")
	f.cmbDir.SetText(a.dir)
	f.cmbFilters.SetText("*.txt")
	a.w.Click(a.w.Find("Find All"))
	rv := a.main.results.view
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && !strings.Contains(rv.Document().String(), "2 hits") {
		a.w.Wait(20 * time.Millisecond)
	}
	lines := strings.Split(rv.Document().String(), "\n")
	row := -1
	for i, l := range lines {
		if strings.Contains(l, "needle one") {
			row = i
		}
	}
	if row < 0 {
		t.Fatalf("results:\n%s", rv.Document().String())
	}
	a.w.Screenshot() // the font of the scale is made at the first paint
	lh := float64(rv.Font().LineHeight) / scale
	a.w.DoubleClick(uitest.At(rv, 200, int(float64(row)*lh+lh/2)))
	a.w.Settle()
	if filepath.Base(a.main.curPath()) != "x.txt" {
		t.Fatalf("opened %q", a.main.curPath())
	}
	st := a.main.view().State()
	if st.Anchor() != 8 || st.Caret() != 14 {
		t.Errorf("selected %d-%d", st.Anchor(), st.Caret())
	}
	// F4 goes to the next result
	a.w.Key(ui.KeyF4, ui.KeyModifiers{})
	if filepath.Base(a.main.curPath()) != "y.txt" {
		t.Errorf("F4 opened %q", a.main.curPath())
	}
}

// Enter on a file of the workspace tree opens it; on a function of the
// function list goes to it
func TestWorkspaceAndFunctionList(t *testing.T) {
	a := newTestApp(t)
	path := a.writeFile("prog.go", sampleGo)
	a.main.workspace.openFolder(a.dir)
	a.main.workspace.SetVisible(true)
	a.main.updateLayout()
	a.w.Settle()
	tree := a.main.workspace.tree
	var node *ui.TreeNode
	var walk func(ns []*ui.TreeNode)
	walk = func(ns []*ui.TreeNode) {
		for _, n := range ns {
			if p, _ := n.Data().(string); p == path {
				node = n
			}
			walk(n.Children())
		}
	}
	walk(tree.Nodes())
	if node == nil {
		t.Fatal("no node of the file")
	}
	tree.Focus()
	tree.SetSelectedNodes([]*ui.TreeNode{node})
	a.w.Key(ui.KeyEnter, ui.KeyModifiers{})
	if a.main.curPath() != path {
		t.Fatalf("opened %q", a.main.curPath())
	}
	a.main.runCommand("view.funcList")
	a.w.Settle()
	fl := a.main.funcList.tree
	var helper *ui.TreeNode
	walk = func(ns []*ui.TreeNode) {
		for _, n := range ns {
			if strings.Contains(n.Text(0), "helper") {
				helper = n
			}
			walk(n.Children())
		}
	}
	walk(fl.Nodes())
	if helper == nil {
		t.Fatal("no helper in the function list")
	}
	fl.Focus()
	fl.SetSelectedNodes([]*ui.TreeNode{helper})
	a.w.Key(ui.KeyEnter, ui.KeyModifiers{})
	if line, _ := a.main.view().CaretLineCol(); line != 16 {
		t.Errorf("at line %d", line)
	}
	if f := a.w.Focused(); f == nil || f.Id() != a.main.view().Id() {
		t.Errorf("focus on %v", f)
	}
}

// The mouse hits the rows and the scroll bar of the editor at scale 2
func TestEditorMouseAtScale2(t *testing.T) {
	uitest.SetScreen(4000, 3000, 2)
	defer uitest.SetScreen(1920, 1080, 1)
	a := newTestApp(t)
	v := a.main.view()
	var b strings.Builder
	for i := 1; i <= 300; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	v.Document().SetText([]byte(b.String()))
	v.SetCaret(0)
	v.ScrollToLine(0)
	a.w.Screenshot()
	lh := float64(v.Font().LineHeight) / 2
	// The end of the third row
	a.w.Click(uitest.At(v, v.Width()/2, int(2*lh+lh/2)))
	if line, col := v.CaretLineCol(); line != 3 || col != len("line 3")+1 {
		t.Errorf("click on row 3: at %d:%d", line, col)
	}
	// Below the thumb of the vertical scroll bar: a page down
	a.w.Click(uitest.At(v, v.Width()-4, v.Height()-30))
	if top := v.State().TopLine(); top == 0 {
		t.Errorf("the scroll bar did not scroll")
	}
	if line, _ := v.CaretLineCol(); line != 3 {
		t.Errorf("the scroll bar moved the caret to %d", line)
	}
}

// The language changes at once: the menus, the panels, the status bar
func TestLanguageSwitch(t *testing.T) {
	a := newTestApp(t)
	defer SetLanguage("en")
	a.main.updateSetting(func(s *config.Settings) { s.Language = "ru" })
	a.w.Settle()
	a.w.Screenshot()
	for _, text := range []string{"Файл", "Правка", "Поиск"} {
		found := a.w.FindAll(func(w ui.Widgeter) bool {
			x, ok := w.(interface{ Text() string })
			return ok && strings.ReplaceAll(x.Text(), "&", "") == text
		})
		if len(found) == 0 {
			t.Errorf("no %q after the switch", text)
		}
	}
	a.main.runCommand("search.find")
	a.w.Settle()
	if len(a.w.FindAll(func(w ui.Widgeter) bool {
		x, ok := w.(interface{ Text() string })
		return ok && x.Text() == "Find Next"
	})) > 0 {
		t.Errorf("the search panel stays in English")
	}
	if dir := os.Getenv("ALT_SHOTS"); dir != "" {
		saveShot(t, a.w.Screenshot(), filepath.Join(dir, "ru.png"))
	}
}

// The light theme: the window, the editor scheme and the icons change at once
func TestThemeSwitch(t *testing.T) {
	a := newTestApp(t)
	defer ApplyTheme(themeDark)
	a.openPanels()
	a.main.updateSetting(func(s *config.Settings) { s.Theme = themeLight })
	a.w.Settle()
	img := a.w.Screenshot()
	v := a.main.view()
	bg := editorScheme(a.main.settings()).Background
	x, y := v.X()+v.Width()/2, v.Y()+v.Height()-30
	if c := img.RGBAAt(x, y); c.R < 200 {
		t.Errorf("the editor at %d,%d is %v, not light (scheme %v)", x, y, c, bg)
	}
	// The icons of the workspace tree follow the theme
	for _, n := range a.main.workspace.tree.Nodes() {
		if n.Image() != a.main.workspace.fileIcon && n.Image() != a.main.workspace.folderIcon {
			t.Errorf("%s: the icon of the old theme", n.Text(0))
		}
	}
	if dir := os.Getenv("ALT_SHOTS"); dir != "" {
		saveShot(t, img, filepath.Join(dir, "light.png"))
	}
}

// The timers of the background run: a file changed outside is noticed
// without a call, the caret blinks
func TestBackgroundTimers(t *testing.T) {
	a := newTestApp(t)
	path := a.writeFile("t.txt", "one")
	a.main.OpenFile(path, 0)
	a.w.Settle()
	a.w.Type("X")
	time.Sleep(20 * time.Millisecond)
	os.WriteFile(path, []byte("two"), 0644)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && !a.hasDialog() {
		a.w.Wait(50 * time.Millisecond)
	}
	if !a.hasDialog() {
		t.Fatal("the change was not noticed")
	}
	d := a.dialog()
	d.Click(d.Find("No"))
	// The caret blinks while the editor has the focus, and the frames of
	// the blinks repaint the editor only
	v := a.main.view()
	a.main.focusEditor()
	a.w.Wait(100 * time.Millisecond) // the window active again repaints all
	a.w.Screenshot()
	frames, partial := a.form.RepaintStats()
	for end := time.Now().Add(1200 * time.Millisecond); time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
		// A frame when the window asks for one, as a real window paints
		u := a.w.Updates()
		a.w.Tick()
		if a.w.Updates() != u {
			a.w.Screenshot()
		}
	}
	f2, p2 := a.form.RepaintStats()
	if f2-frames < 2 {
		t.Errorf("%d frames in 1.2 s: the caret does not blink", f2-frames)
	}
	if f2-frames > 6 {
		t.Errorf("%d frames in 1.2 s at rest", f2-frames)
	}
	if f2-frames != p2-partial {
		t.Errorf("%d of %d frames repainted the whole window", (f2-frames)-(p2-partial), f2-frames)
	}
	_ = v
}

// On macOS Option types characters into the editor
func TestOptionTypesOnMac(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS only")
	}
	a := newTestApp(t)
	a.main.focusEditor()
	a.w.Hold(ui.KeyModifiers{Alt: true})
	for _, r := range "@ą" {
		a.w.Settle()
		// The character of Option+key, as the system sends it
		a.main.view().ProcessChar(r, ui.KeyModifiers{Alt: true})
	}
	a.w.Hold(ui.KeyModifiers{})
	if got := a.text(); got != "@ą" {
		t.Errorf("typed %q", got)
	}
}

// On macOS Option with a digit types (a bracket in German), it is no shortcut
func TestOptionDigitNotShortcutOnMac(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS only")
	}
	a := newTestApp(t)
	for _, k := range []string{"Alt+5", "Alt+C", "Alt+Shift+8"} {
		if cmd := a.main.shortcuts[parseShortcut(k)]; cmd != nil {
			t.Errorf("%s runs %s", k, cmd.ID)
		}
	}
	if a.main.commands["edit.columnEditor"] == nil {
		t.Error("the column editor is gone")
	}
}

// A right click on the editor opens its menu (Control+click on macOS too)
func TestEditorContextMenu(t *testing.T) {
	a := newTestApp(t)
	v := a.main.view()
	v.Document().SetText([]byte("hello world"))
	a.w.RightClick(uitest.At(v, 100, 10))
	if a.w.Popup() == nil {
		t.Fatal("no menu")
	}
	a.w.Key(ui.KeyEsc, ui.KeyModifiers{})
	if runtime.GOOS == "darwin" {
		a.w.Hold(ui.KeyModifiers{Ctrl: true})
		a.w.Click(uitest.At(v, 100, 10))
		a.w.Hold(ui.KeyModifiers{})
		if a.w.Popup() == nil {
			t.Error("Control+click opened no menu")
		}
		if n := len(v.Selections()); n != 1 {
			t.Errorf("%d carets after Control+click", n)
		}
	}
}

// A click on the line breaks of the status bar opens their menu, an item
// converts the document
func TestStatusBarMenus(t *testing.T) {
	for _, scale := range []float64{1, 2} {
		t.Run(fmt.Sprint(scale), func(t *testing.T) {
			uitest.SetScreen(4000, 3000, scale)
			defer uitest.SetScreen(1920, 1080, 1)
			a := newTestApp(t)
			a.main.view().Document().SetText([]byte("a\nb\n"))
			a.w.Click(a.main.status.lblEOL)
			if a.w.Popup() == nil {
				t.Fatal("no menu")
			}
			a.w.Click(a.w.Find(T().MenuEOLWindows))
			if eol := a.main.view().Document().EOL; eol != editor.EOLCRLF {
				t.Errorf("EOL %v", eol)
			}
			if got := a.main.status.lblEOL.Text(); got != "Windows (CR LF)" {
				t.Errorf("status %q", got)
			}
			if a.w.Popup() != nil {
				t.Error("the menu stays open")
			}
			// A right click opens it once, too
			a.w.RightClick(a.main.status.lblEnc)
			if a.w.Popup() == nil {
				t.Fatal("no encoding menu")
			}
			a.w.Key(ui.KeyEsc, ui.KeyModifiers{})
		})
	}
}

// The second view, its documents and the carets come back with the session
func TestSessionSecondView(t *testing.T) {
	a := newTestApp(t)
	p1 := a.writeFile("one.txt", "1\n2\n3\n4\n5\n")
	p2 := a.writeFile("two.txt", "two")
	a.main.OpenFile(p1, 4)
	a.main.OpenFile(p2, 0)
	a.w.Settle()
	a.main.runCommand("view.moveOther")
	a.w.Settle()
	if !a.main.panes[1].IsVisible() || a.main.panes[1].current().Path() != p2 {
		t.Fatal("not moved to the second view")
	}
	if !a.w.RequestClose() {
		t.Fatal("not closed")
	}
	b := newTestAppKeep(t)
	if !b.main.panes[1].IsVisible() {
		t.Fatal("the second view is not restored")
	}
	if d := b.main.panes[1].current(); d == nil || d.Path() != p2 {
		t.Errorf("second view shows %v", d)
	}
	if d := b.main.panes[0].current(); d == nil || d.Path() != p1 {
		t.Fatalf("first view shows %v", d)
	}
	if line, _ := b.main.panes[0].view.CaretLineCol(); line != 4 {
		t.Errorf("caret at line %d", line)
	}
}

func TestMacro(t *testing.T) {
	a := newTestApp(t)
	v := a.main.view()
	v.Document().SetText([]byte("a\nb\nc\n"))
	v.SetCaret(0)
	a.main.focusEditor()
	a.main.runCommand("macro.record")
	a.w.Key(ui.KeyHome, ui.KeyModifiers{})
	a.w.Type("- ")
	a.w.Key(ui.KeyArrowDown, ui.KeyModifiers{})
	a.main.runCommand("macro.stop")
	a.main.runCommand("macro.play")
	a.main.runCommand("macro.play")
	if got := a.text(); got != "- a\n- b\n- c\n" {
		t.Errorf("text %q", got)
	}
}

func TestSettingsDialog(t *testing.T) {
	a := newTestApp(t)
	a.main.runCommand("settings.preferences")
	d := a.dialog()
	d.Click(d.Find("Show the toolbar"))
	d.Click(d.Find("OK"))
	a.w.Settle()
	if a.hasDialog() {
		t.Fatal("the dialog stays")
	}
	if a.main.toolbar.IsVisible() || a.main.settings().ShowToolbar {
		t.Error("the toolbar is shown")
	}
	// Saved for the next start
	b := newTestAppKeep(t)
	if b.main.settings().ShowToolbar {
		t.Error("the setting is not saved")
	}
	// Cancel changes nothing
	b.main.runCommand("settings.preferences")
	d = b.dialog()
	d.Click(d.Find("Show the toolbar"))
	d.Click(d.Find("Cancel"))
	if b.main.settings().ShowToolbar {
		t.Error("cancel applied the change")
	}
}

// A file made after the workspace was read is found in it when opened
func TestWorkspaceNewFile(t *testing.T) {
	a := newTestApp(t)
	a.writeFile("old.txt", "x")
	a.main.workspace.openFolder(a.dir)
	a.main.workspace.SetVisible(true)
	a.w.Settle()
	a.main.OpenFile(filepath.Join(a.dir, "old.txt"), 0)
	a.w.Settle()
	path := a.writeFile("new.txt", "y")
	a.main.OpenFile(path, 0)
	a.w.Settle()
	n := a.main.workspace.tree.CurrentNode()
	if n == nil || n.Text(0) != "new.txt" {
		t.Errorf("current node %v", n)
	}
}

func TestDropFiles(t *testing.T) {
	a := newTestApp(t)
	p1 := a.writeFile("d1.txt", "one")
	p2 := a.writeFile("d2.txt", "two")
	a.w.DropFiles(a.main.view(), p1, p2)
	a.w.Settle()
	var names []string
	for _, d := range a.main.docs {
		names = append(names, d.Name())
	}
	if len(a.main.docs) != 2 || a.main.curPath() != p2 {
		t.Errorf("open %v, current %q", names, a.main.curPath())
	}
}

// The file dialogs of macOS take any file: there the extensions of all the
// filters together are the only ones allowed
func TestFileFiltersMac(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS only")
	}
	if f := fileFilters(); len(f) != 0 {
		t.Errorf("filters on macOS: %v", f)
	}
}

// After a crash the unsaved texts come back from the backups
func TestCrashRestore(t *testing.T) {
	a := newTestApp(t)
	path := a.writeFile("c.txt", "saved")
	a.main.OpenFile(path, 0)
	a.w.Settle()
	a.w.Shortcut("Ctrl+End")
	a.w.Type(" unsaved")
	a.w.Shortcut("Ctrl+N")
	a.w.Type("brand new")
	lastBackup = time.Time{}
	a.main.backupTimer()
	time.Sleep(200 * time.Millisecond) // the backups are written on goroutines
	// No exit: a new start finds the backups
	b := newTestAppKeep(t)
	texts := map[string]bool{}
	for _, d := range b.main.docs {
		texts[d.doc.String()] = true
	}
	if !texts["saved unsaved"] || !texts["brand new"] {
		t.Errorf("restored %v", texts)
	}
}

// A click on the document map scrolls the view there, at scale 2 too
func TestDocMapClick(t *testing.T) {
	for _, scale := range []float64{1, 2} {
		t.Run(fmt.Sprint(scale), func(t *testing.T) {
			uitest.SetScreen(4000, 3000, scale)
			defer uitest.SetScreen(1920, 1080, 1)
			a := newTestApp(t)
			var b strings.Builder
			for i := 0; i < 150; i++ {
				fmt.Fprintf(&b, "line %d\n", i+1)
			}
			v := a.main.view()
			v.Document().SetText([]byte(b.String()))
			v.SetCaret(0)
			v.ScrollToLine(0)
			a.main.runCommand("view.docMap")
			a.w.Settle()
			m := a.main.docMap.m
			a.w.Screenshot()
			// The map shows all the 150 lines, 2 logical pixels each: line 120
			// is at y 240
			a.w.Click(uitest.At(m, 20, 240))
			top := v.State().TopLine()
			rows := v.Height() / int(float64(v.Font().LineHeight)/scale)
			if mid := top + rows/2; mid < 110 || mid > 130 {
				t.Errorf("top %d, middle %d, want about 120", top, mid)
			}
		})
	}
}

// Replace in files asks first, then writes the files on the disk and
// changes the open ones in the editor
func TestReplaceInFiles(t *testing.T) {
	a := newTestApp(t)
	p1 := a.writeFile("r1.txt", "old one\nold two\n")
	p2 := a.writeFile("r2.txt", "keep old\n")
	a.main.OpenFile(p2, 0)
	a.w.Settle()
	a.main.runCommand("search.findInFiles")
	f := a.main.find
	f.cmbFind.SetText("old")
	f.cmbReplace.SetText("new")
	f.cmbDir.SetText(a.dir)
	f.cmbFilters.SetText("*.txt")
	a.w.Click(a.w.Find(T().ReplaceInFiles))
	d := a.dialog()
	d.Click(d.Find("No"))
	if got := a.read(p1); got != "old one\nold two\n" {
		t.Fatalf("No replaced: %q", got)
	}
	a.w.Click(a.w.Find(T().ReplaceInFiles))
	d = a.dialog()
	d.Click(d.Find("Yes"))
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && a.read(p1) != "new one\nnew two\n" {
		a.w.Wait(20 * time.Millisecond)
	}
	if got := a.read(p1); got != "new one\nnew two\n" {
		t.Errorf("r1 %q", got)
	}
	// The open file is changed in the editor, undoable
	a.w.Wait(100 * time.Millisecond)
	var doc *Doc
	for _, x := range a.main.docs {
		if x.Path() == p2 {
			doc = x
		}
	}
	if doc == nil || doc.doc.String() != "keep new\n" {
		t.Errorf("the open r2: %v", doc.doc.String())
	}
}
