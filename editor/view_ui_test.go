package editor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ipoluianov/nui/ui"
	"github.com/ipoluianov/nui/ui/uitest"
)

// The mouse on the margins, the scroll bars and the completion list of the
// editor at the scales of the screens: the view works in the pixels of the
// screen, the mouse comes in logical ones

func showView(t *testing.T, scale float64, text string) (*View, *uitest.Window) {
	t.Helper()
	uitest.SetScreen(4000, 3000, scale)
	t.Cleanup(func() { uitest.SetScreen(1920, 1080, 1) })
	form := ui.NewForm()
	form.SetSize(800, 600)
	v := NewView()
	form.Panel().SetPanelPadding(0)
	form.Panel().AddWidget(0, 0, v)
	w := uitest.Show(t, form)
	v.Document().SetText([]byte(text))
	v.SetCaret(0)
	v.ScrollToLine(0)
	v.Focus()
	w.Screenshot()
	return v, w
}

// at is the logical point of the pixel (x, y) of the view
func at(v *View, x, y int) uitest.Point {
	vx, vy := v.RectClientAreaOnWindow()
	return uitest.Point{X: vx + v.logical(x), Y: vy + v.logical(y)}
}

// rowY is the middle of the row in the pixels of the view
func rowY(v *View, row int) int {
	return row*v.font.LineHeight + v.font.LineHeight/2
}

func goSample(lines int) string {
	var b strings.Builder
	b.WriteString("package main\n\nfunc main() {\n")
	for i := 0; i < lines; i++ {
		fmt.Fprintf(&b, "\tprintln(%d) // a comment long enough to need the horizontal scroll bar of the view, %s\n", i, strings.Repeat("x", 60))
	}
	b.WriteString("}\n")
	return b.String()
}

func TestMouseMargins(t *testing.T) {
	for _, scale := range []float64{1, 1.5, 2} {
		t.Run(fmt.Sprint(scale), func(t *testing.T) {
			v, w := showView(t, scale, goSample(100))
			v.doc.SetLanguage(LanguageByID("go"))
			w.Screenshot()
			// The bookmark margin of the fourth line
			w.Click(at(v, v.lineNumW+v.markerW/2, rowY(v, 3)))
			if !v.doc.Bookmarks.Has(3) {
				t.Errorf("no bookmark on line 4")
			}
			// The fold margin of "func main() {": the block folds
			w.Click(at(v, v.lineNumW+v.markerW+v.foldW/2, rowY(v, 2)))
			if !v.st.folded.Has(2) {
				t.Errorf("not folded")
			}
			w.Click(at(v, v.lineNumW+v.markerW+v.foldW/2, rowY(v, 2)))
			if v.st.folded.Has(2) {
				t.Errorf("not unfolded")
			}
			// The line numbers select the line
			w.Click(at(v, v.lineNumW/2, rowY(v, 5)))
			if s := v.st.sels.MainSel(); v.doc.LineOfOffset(s.Start()) != 5 || s.Empty() {
				t.Errorf("line number click: %d-%d", s.Anchor, s.Caret)
			}
			// The thumb of the horizontal scroll bar dragged to the right
			w.Screenshot()
			tx, tw, _ := v.hScrollGeometry()
			y := v.pixelHeight() - v.scrollW/2
			from := at(v, v.gutterW+tx+tw/2, y)
			w.Drag(from, uitest.Point{X: from.X + 200, Y: from.Y})
			if v.st.scrollX == 0 {
				t.Errorf("the horizontal scroll bar did not scroll")
			}
			// The vertical one
			ty, th, _, _ := v.vScrollGeometry()
			from = at(v, v.pixelWidth()-v.scrollW/2, ty+th/2)
			w.Drag(from, uitest.Point{X: from.X, Y: from.Y + 150})
			if v.st.topLine == 0 {
				t.Errorf("the vertical scroll bar did not scroll")
			}
		})
	}
}

func TestMouseCompletion(t *testing.T) {
	for _, scale := range []float64{1, 2} {
		t.Run(fmt.Sprint(scale), func(t *testing.T) {
			v, w := showView(t, scale, "alphabet alphanumeric alpine\n\nal")
			v.SetCaret(v.doc.Len())
			v.Complete(false)
			w.Screenshot()
			if !v.comp.active || len(v.comp.shown) != 3 {
				t.Fatalf("the list: %v %v", v.comp.active, v.comp.shown)
			}
			// The second item
			lh := v.font.LineHeight
			w.Click(at(v, v.comp.x+v.comp.w/2, v.comp.y+v.px(2)+lh+lh/2))
			if got := string(v.doc.LineText(2)); got != v.comp.shown[1] && got != "alphanumeric" {
				t.Errorf("inserted %q", got)
			}
		})
	}
}

func TestMouseSelection(t *testing.T) {
	for _, scale := range []float64{1, 2} {
		t.Run(fmt.Sprint(scale), func(t *testing.T) {
			v, w := showView(t, scale, goSample(200))
			x := v.textLeft + v.font.CharWidth*2 // after the tab... column 2
			// A double click selects the word
			w.DoubleClick(at(v, v.textLeft+v.font.CharWidth*1, rowY(v, 0)))
			if s := v.st.sels.MainSel(); string(v.doc.Text(s.Start(), s.End())) != "package" {
				t.Errorf("double click selected %q", v.doc.Text(s.Start(), s.End()))
			}
			// A drag below the text scrolls while the button is held
			w.Press(ui.MouseButtonLeft, at(v, x, rowY(v, 1)))
			w.Move(at(v, x, v.pixelHeight()+v.px(40)))
			top := v.st.topLine
			w.Wait(300 * 1e6)
			if v.st.topLine <= top {
				t.Errorf("no scrolling while dragging below: top %d", v.st.topLine)
			}
			w.Release(ui.MouseButtonLeft, at(v, x, v.pixelHeight()+v.px(40)))
			if s := v.st.sels.MainSel(); v.doc.LineOfOffset(s.End()) <= 10 {
				t.Errorf("the selection ends at line %d", v.doc.LineOfOffset(s.End()))
			}
			top = v.st.topLine
			w.Wait(100 * 1e6)
			if v.st.topLine != top {
				t.Errorf("scrolls after the release")
			}
			// Alt+drag: a rectangle over three lines
			v.ScrollToLine(0)
			w.Screenshot()
			w.Hold(ui.KeyModifiers{Alt: true})
			w.Drag(at(v, v.textLeft+1, rowY(v, 3)), at(v, v.textLeft+v.font.CharWidth*3+1, rowY(v, 5)))
			w.Hold(ui.KeyModifiers{})
			if n := len(v.st.sels.List); n != 3 || !v.st.sels.Rect {
				t.Errorf("Alt+drag: %d selections, rect %v", n, v.st.sels.Rect)
			}
		})
	}
}

func TestWrapAtScale(t *testing.T) {
	for _, scale := range []float64{1, 2} {
		t.Run(fmt.Sprint(scale), func(t *testing.T) {
			v, w := showView(t, scale, strings.Repeat("word ", 400)+"\nend")
			o := v.Options()
			o.WordWrap = true
			v.SetOptions(o)
			w.Screenshot()
			rows := v.rowCount(0)
			// About as many rows at any scale: the columns are of the view's
			// logical width
			cols := v.wrapCols
			want := (800 - 60) / 8 // roughly, logical width / char width
			if cols < want/2 || cols > want*2 {
				t.Errorf("%d columns", cols)
			}
			if rows < 2000/cols/2 {
				t.Errorf("%d rows of %d columns", rows, cols)
			}
			// The end of the second line is reached with Ctrl+End and shown
			w.Key(ui.KeyEnd, ui.KeyModifiers{Ctrl: true})
			if line, _ := v.CaretLineCol(); line != 2 {
				t.Errorf("Ctrl+End: line %d", line)
			}
			t.Logf("scale %v: %d columns, %d rows", scale, cols, rows)
		})
	}
}
