package forms

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ipoluianov/nui/ui/uitest"
)

// TestPerfBlink measures the frame of a caret blink at scale 2 (ALT_PERF=1)
func TestPerfBlink(t *testing.T) {
	if os.Getenv("ALT_PERF") == "" {
		t.Skip()
	}
	uitest.SetScreen(4000, 3000, 2)
	defer uitest.SetScreen(1920, 1080, 1)
	a := newTestApp(t)
	a.w.Resize(1600, 1000)
	a.openPanels()
	a.main.focusEditor()
	a.w.Screenshot()
	v := a.main.view()
	n := 30
	start := time.Now()
	for i := 0; i < n; i++ {
		v.Update()
		a.w.Screenshot()
	}
	t.Logf("view only: %v a frame", time.Since(start)/time.Duration(n))
	start = time.Now()
	for i := 0; i < n; i++ {
		a.form.Update()
		a.w.Screenshot()
	}
	t.Logf("whole window: %v a frame", time.Since(start)/time.Duration(n))
}

// TestPerfTyping measures a key typed into a large file at scale 2 with
// its frame (ALT_PERF=1)
func TestPerfTyping(t *testing.T) {
	if os.Getenv("ALT_PERF") == "" {
		t.Skip()
	}
	uitest.SetScreen(4000, 3000, 2)
	defer uitest.SetScreen(1920, 1080, 1)
	a := newTestApp(t)
	a.w.Resize(1600, 1000)
	var b strings.Builder
	for i := 0; i < 100000; i++ {
		fmt.Fprintf(&b, "\tfunc line%d(x int) string { return fmt.Sprintf(\"%%d\", x+%d) } // comment\n", i, i)
	}
	path := a.writeFile("big.go", b.String())
	a.main.OpenFile(path, 50000)
	for time.Now().Add(0); a.main.curPath() != path; {
		time.Sleep(5 * time.Millisecond)
		a.w.Settle()
	}
	a.main.focusEditor()
	a.w.Screenshot()
	n := 40
	start := time.Now()
	for i := 0; i < n; i++ {
		a.w.Type("x")
		a.w.Screenshot()
	}
	t.Logf("a key with its frame: %v", time.Since(start)/time.Duration(n))
}
