package editor

import (
	"image/color"
	"math"
	"unicode/utf8"

	"github.com/ipoluianov/nui/ui"
)

// DocMap is the document map: the text of a view drawn small, a line a
// couple of pixels high, with the part shown in the view framed. A click or
// a drag moves the view there.
type DocMap struct {
	ui.Widget

	view     *View
	top      int // the first line drawn
	dragging bool
	styles   LineStyles
	// scale is the scale of the screen at the last paint: the map is drawn
	// in the pixels of the screen, a line mapLineH logical pixels high
	scale float64
}

const (
	mapLineH  = 2
	mapColW   = 1
	mapMaxCol = 400
)

func NewDocMap() *DocMap {
	m := &DocMap{scale: 1}
	m.InitWidget()
	m.SetTypeName("DocMap")
	m.SetXExpandable(true)
	m.SetYExpandable(true)
	m.SetMouseCursor(ui.MouseCursorPointer)
	m.SetOnPaint(m.paint)
	m.SetOnMouseDown(func(button ui.MouseButton, x, y int, mods ui.KeyModifiers) bool {
		if button == ui.MouseButtonLeft {
			m.dragging = true
			m.scrollTo(y)
		}
		return true
	})
	m.SetOnMouseMove(func(x, y int, mods ui.KeyModifiers) bool {
		if m.dragging {
			m.scrollTo(y)
		}
		return true
	})
	m.SetOnMouseUp(func(button ui.MouseButton, x, y int, mods ui.KeyModifiers) bool {
		m.dragging = false
		return true
	})
	m.SetOnMouseWheel(func(dx, dy int) bool {
		if m.view != nil {
			m.view.ScrollLines(-dy * 3)
		}
		return true
	})
	return m
}

// SetView shows the text of the view
func (m *DocMap) SetView(v *View) {
	if m.view != nil && m.view.docMap == m {
		m.view.docMap = nil
	}
	m.view = v
	if v != nil {
		v.docMap = m
	}
	m.Update()
}

// scrollTo scrolls the view so the line at y of the map is in its middle
func (m *DocMap) scrollTo(y int) {
	v := m.view
	if v == nil {
		return
	}
	line := m.lineAt(y)
	v.ScrollToLine(max(0, line-v.visibleRows()/2))
}

// lineH and colW are the height of a line and the width of a column of the
// map in pixels of the screen
func (m *DocMap) lineH() int { return max(1, int(math.Round(mapLineH*m.scale))) }
func (m *DocMap) colW() int  { return max(1, int(math.Round(mapColW*m.scale))) }

// lineAt returns the line drawn at y, in logical pixels
func (m *DocMap) lineAt(y int) int {
	st := m.view.st
	py := int(math.Round(float64(max(0, y)) * m.scale))
	k := st.visibleIndexOf(m.top) + py/m.lineH()
	return st.lineOfVisibleIndex(k)
}

func (m *DocMap) paint(cnv *ui.Canvas) {
	v := m.view
	if v == nil {
		return
	}
	img := cnv.RGBA()
	at := cnv.PixelOrigin()
	ox, oy := at.X, at.Y
	clip := cnv.ClipRect()
	m.scale = cnv.Scale()
	lineH, colW := m.lineH(), m.colW()
	sc := v.scheme
	w, h := int(math.Round(float64(m.Width())*m.scale)), int(math.Round(float64(m.Height())*m.scale))
	fillRect(img, clip, ox, oy, w, h, sc.Background)
	st := v.st
	doc := v.doc
	st.rebuildHidden(v.tabSize())
	rows := h / lineH
	// The lines shown in the view
	// (worked out here: the rows the view painted last may be of a scroll
	// it has not painted yet, when the map is painted first)
	first := st.topLine
	last, _ := v.stepRows(st.topLine, st.topSub, v.visibleRows()-1)
	// Keep the frame of the view within the map
	fi, li := st.visibleIndexOf(first), st.visibleIndexOf(last)
	ti := st.visibleIndexOf(m.top)
	total := st.visibleCount()
	switch {
	case total <= rows:
		ti = 0
	case li-fi+1 >= rows:
		// The frame is taller than the map: its top is shown, the same at
		// every paint
		ti = fi
	case fi < ti:
		ti = fi
	case li >= ti+rows:
		ti = li - rows + 1
	}
	ti = max(0, min(ti, total-rows))
	m.top = st.lineOfVisibleIndex(ti)
	tab := v.tabSize()
	line := m.top
	for r := 0; r < rows && line >= 0; r++ {
		y := oy + r*lineH
		ls := doc.LineStart(line)
		le := doc.LineEnd(line)
		text := doc.buf.View(ls, min(le, ls+mapMaxCol*2))
		if le-ls <= maxStyledLine && !doc.large {
			doc.LineStyles(line, doc.buf.View(ls, le), &m.styles)
		} else {
			m.styles.reset()
		}
		runs := m.styles.Runs
		ri := 0
		style := StyleDefault
		col := 0
		for i := 0; i < len(text) && col < mapMaxCol; {
			c, size := rune(text[i]), 1
			if c >= utf8.RuneSelf {
				c, size = utf8.DecodeRune(text[i:])
			}
			for ri < len(runs) && int(runs[ri].Start) <= i {
				style = runs[ri].Style
				ri++
			}
			cells := runeCells(c, size, col, tab)
			if c != ' ' && c != '\t' {
				fg := sc.Styles[style].Fore
				fillRect(img, clip, ox+2*colW+col*colW, y, max(1, cells)*colW, max(1, lineH-colW), color.RGBA{fg.R, fg.G, fg.B, 190})
			}
			col += cells
			i += size
		}
		line = st.nextVisible(line)
	}
	// The frame of the view
	fy := oy + (fi-ti)*lineH
	fh := max(2*lineH, (li-fi+1)*lineH)
	fillRect(img, clip, ox, fy, w, fh, withA(sc.Selection, 70))
	border := withA(sc.Foreground, 110)
	fillRect(img, clip, ox, fy, w, colW, border)
	fillRect(img, clip, ox, fy+fh-colW, w, colW, border)
}
