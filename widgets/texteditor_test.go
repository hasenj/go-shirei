package widgets

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	. "go.hasen.dev/shirei"
)

func TestTextEditorTabGeometryAndEditing(t *testing.T) {
	h := newDocumentHarness(t, "a\tb\nabc\tb\nabcd\tb", false)
	style := TextStyle(Fonts(Monospace...))
	style.FontSize *= ComfortScale()
	space := ShapeText(" ", style).Lines[0].Width
	x0 := h.view.Caret.Origin[0]
	h.key(KeyRight, 0)
	h.key(KeyRight, 0)
	if abs32(h.view.Caret.Origin[0]-x0-space*4) > .01 {
		t.Fatalf("caret after tab: %+v", h.view.Caret)
	}
	h.key(KeyDown, 0)
	if _, p := h.doc.Selection(); p != (LinePos{1, 4}) {
		t.Fatalf("vertical movement loses visual tab column: %v", p)
	}
	GetInputState().MousePoint = Vec2Add(h.view.Caret.Origin, Vec2{.1, 3})
	h.doc.SetSelection(LinePos{}, LinePos{})
	h.frame()
	GetFrameInput().Mouse = MouseClick
	h.frame()
	GetFrameInput().Mouse = MouseRelease
	h.frame()
	if _, p := h.doc.Selection(); p != (LinePos{1, 4}) {
		t.Fatalf("click after tab: %v", p)
	}
	h.key(KeyLeft, ModShift)
	if h.doc.SelectedText() != "\t" {
		t.Fatalf("tab selection does not preserve document text: %q", h.doc.SelectedText())
	}
	h.key(KeyDeleteBackward, 0)
	if h.doc.Line(1) != "abcb" {
		t.Fatal("backspace does not delete one tab", h.doc.Line(1))
	}
	h.key(KeyZ, PrimaryMod())
	if h.doc.Line(1) != "abc\tb" {
		t.Fatal("undo does not restore the tab")
	}
}

func TestTextEditorSelectionFillsRows(t *testing.T) {
	h := newDocumentHarness(t, "a\tb\n\nabc\tb\nabאבcd", false)
	firstY := h.view.Caret.Origin[1]
	h.doc.SetSelection(LinePos{1, 0}, LinePos{1, 0})
	h.frame()
	rowHeight := h.view.Caret.Origin[1] - firstY
	for _, readOnly := range []bool{false, true} {
		h.attrs.ReadOnly = readOnly
		// The final range ends inside the RTL run and has two visual bands.
		h.doc.SetSelection(LinePos{0, 1}, LinePos{3, 3})
		h.frame()
		var rows []float32
		lastBands := 0
		for _, s := range h.out.Surfaces {
			if s.Color1 != CurrentColorScheme.TextInput.Selection || s.Stroke != 0 || s.GlyphRunCount != 0 {
				continue
			}
			if abs32(s.Rect.Size[1]-rowHeight) > .01 {
				t.Fatalf("selection does not fill its row: %+v; row height %g", s.Rect, rowHeight)
			}
			y := s.Rect.Origin[1]
			if !slices.Contains(rows, y) {
				rows = append(rows, y)
			}
			if len(rows) == 4 {
				lastBands++
			}
		}
		if len(rows) != 4 || lastBands != 2 {
			t.Fatalf("selection misses a blank line or bridges bidi bands: rows=%v last bands=%d", rows, lastBands)
		}
		for i := 1; i < len(rows); i++ {
			if abs32(rows[i]-rows[i-1]-rowHeight) > .01 {
				t.Fatalf("gap between selected rows: %v", rows)
			}
		}
	}
}

func TestTextEditorWordMotionDragAndHorizontalScroll(t *testing.T) {
	h := newDocumentHarness(t, "alpha  \n\n   beta\n"+strings.Repeat("long ", 200), false)
	h.doc.SetSelection(LinePos{0, 5}, LinePos{0, 5})
	h.frame()
	h.key(KeyRight, ModAlt)
	if _, p := h.doc.Selection(); p != (LinePos{2, 7}) {
		t.Fatalf("word forward across whitespace: %v", p)
	}
	h.key(KeyLeft, ModAlt)
	h.key(KeyLeft, ModAlt)
	if _, p := h.doc.Selection(); p != (LinePos{}) {
		t.Fatalf("word backward across whitespace: %v", p)
	}
	h.doc.SetSelection(LinePos{1, 0}, LinePos{2, 4})
	h.frame()
	h.key(KeyLeft, 0)
	if a, p := h.doc.Selection(); a != (LinePos{1, 0}) || p != a {
		t.Fatalf("left collapse: %v %v", a, p)
	}
	h.doc.SetSelection(LinePos{0, 1}, LinePos{0, 1})
	h.frame()
	start := Vec2Add(h.view.Caret.Origin, Vec2{1, 4})
	h.doc.SetSelection(LinePos{2, 4}, LinePos{2, 4})
	h.frame()
	end := Vec2Add(h.view.Caret.Origin, Vec2{1, 4})
	GetInputState().MousePoint = start
	h.frame()
	GetFrameInput().Mouse = MouseClick
	h.frame()
	GetInputState().MousePoint = end
	GetFrameInput().Motion = Vec2{10, 30}
	h.frame()
	GetFrameInput().Mouse = MouseRelease
	h.frame()
	if text := h.doc.SelectedText(); text != "lpha  \n\n   b" {
		t.Fatalf("drag selection: %q", text)
	}
	h.key(KeyDown, PrimaryMod())
	if h.view.Scroll[0] < 1000 {
		t.Fatal("long line caret does not scroll horizontally")
	}
	h.key(KeyHome, 0)
	if h.view.Scroll[0] != 0 {
		t.Fatal("Home does not reveal line start")
	}
}

func TestTextEditorTabFocusEscape(t *testing.T) {
	h := newDocumentHarness(t, "body", false)
	scope := new(int)
	var before ContainerId
	h.frame = func() {
		h.out = RunFrameFn(func() {
			ContainerWithKey(scope, Attrs(Viewport), func() {
				before = Container(Attrs(Focusable, FixSize(20, 20)), func() {})
				h.view = TextEditor(&h.doc)
			})
		})
	}
	ClearFocus()
	for range 3 {
		h.frame()
	}
	h.key(KeyTab, 0)
	h.text("x")
	if h.doc.Text() != "\txbody" {
		t.Fatal("plain Tab cycles focus", h.doc.Text())
	}
	h.key(KeyTab, ModShift)
	if !IdHasFocus(before) {
		t.Fatal("Shift+Tab cannot leave the editor")
	}
}

func TestTextEditorScrollbarsKeepBothAxes(t *testing.T) {
	h := newDocumentHarness(t, strings.Repeat(strings.Repeat("long ", 200)+"\n", 300), false)
	click := func(point Vec2) {
		GetInputState().MousePoint = point
		h.frame()
		GetFrameInput().Mouse = MouseClick
		h.frame()
		GetFrameInput().Mouse = MouseRelease
		h.frame()
	}
	click(Vec2{300, 275})
	x := h.view.Scroll[0]
	if x < 100 {
		t.Fatalf("horizontal track does not scroll: %+v", h.view)
	}
	click(Vec2{515, 140})
	if h.view.Scroll[1] < 100 || h.view.Scroll[0] != x {
		t.Fatalf("vertical track resets horizontal position: %+v", h.view)
	}
	if a, c := h.doc.Selection(); a != (LinePos{}) || c != a {
		t.Fatalf("scrollbar changes selection: %v %v", a, c)
	}
}

func BenchmarkTextEditorViewport(b *testing.B) {
	InitFontSubsystem()
	for _, lines := range []int{1000, 100000} {
		b.Run(fmt.Sprint(lines), func(b *testing.B) {
			ResetInputSession()
			GetHost().WindowSize = Vec2{800, 600}
			var doc TextDocument
			doc.SetText(strings.Repeat("Text with 日本語 and an ordinary source line.\n", lines))
			frame := func() { RunFrameFn(func() { TextEditor(&doc) }) }
			for range 3 {
				frame()
			}
			b.ResetTimer()
			b.ReportAllocs()
			for range b.N {
				frame()
			}
		})
	}
}

type documentHarness struct {
	doc   TextDocument
	attrs TextEditorAttrs
	view  TextEditorState
	out   FrameOutputData
	frame func()
}

func newDocumentHarness(t *testing.T, text string, readOnly bool) *documentHarness {
	t.Helper()
	InitFontSubsystem()
	ResetInputSession()
	GetHost().WindowSize = Vec2{520, 280}
	GetHost().WindowFocused = true
	GetInputState().Composition = ""
	GetInputState().Modifiers = 0
	h := &documentHarness{attrs: TextEditorAttrs{LineNumbers: true, ReadOnly: readOnly}}
	h.doc.SetText(text)
	scope := new(int)
	h.frame = func() {
		h.out = RunFrameFn(func() {
			ContainerWithKey(scope, Attrs(Viewport), func() {
				h.view = TextEditorExt(&h.doc, h.attrs)
			})
		})
	}
	for range 3 {
		h.frame()
	}
	return h
}

func (h *documentHarness) key(key KeyCode, mods Modifiers) {
	GetInputState().Modifiers = mods
	GetFrameInput().Key = key
	h.frame()
	GetInputState().Modifiers = 0
	h.frame()
}
func (h *documentHarness) text(s string) { GetFrameInput().Text = s; h.frame(); h.frame() }

func TestTextEditorDocumentNavigationAndEditing(t *testing.T) {
	h := newDocumentHarness(t, "abcdef\nx\nabcdef\n\n日本語🙂\n", false)
	h.doc.SetSelection(LinePos{0, 5}, LinePos{0, 5})
	h.frame()
	h.key(KeyDown, 0)
	h.key(KeyDown, 0)
	if _, p := h.doc.Selection(); p != (LinePos{2, 5}) {
		t.Fatalf("sticky column: %v", p)
	}
	h.key(KeyEnd, 0)
	h.key(KeyRight, 0)
	if _, p := h.doc.Selection(); p != (LinePos{3, 0}) {
		t.Fatalf("empty line: %v", p)
	}
	h.key(KeyEnter, 0)
	h.text("new")
	h.key(KeyZ, PrimaryMod())
	h.key(KeyZ, PrimaryMod())
	if h.doc.Text() != "abcdef\nx\nabcdef\n\n日本語🙂\n" {
		t.Fatal("undo sequence", h.doc.Text())
	}
	h.key(KeyDown, PrimaryMod())
	h.text("tail")
	if h.doc.Line(5) != "tail" {
		t.Fatal("trailing line is not editable")
	}
	h.key(KeyTab, 0)
	h.text("indented")
	if h.doc.Line(5) != "tail\tindented" {
		t.Fatal("tab leaves editor", h.doc.Line(5))
	}
	h.doc.SetSelection(LinePos{1, 0}, LinePos{4, 3})
	h.frame()
	h.key(KeyC, PrimaryMod())
	// Capture the copy request on the actual input frame, before its settle.
	GetInputState().Modifiers = PrimaryMod()
	GetFrameInput().Key = KeyC
	h.frame()
	if h.out.Copy != "x\nabcdef\n\n日本語" {
		t.Fatalf("copy: %q", h.out.Copy)
	}
	GetInputState().Modifiers = 0
	h.text("replacement\nsecond")
	if h.doc.Text() != "abcdef\nreplacement\nsecond🙂\ntail\tindented" {
		t.Fatal(h.doc.Text())
	}
}

func TestTextEditorVirtualizationRevealAndWheel(t *testing.T) {
	h := newDocumentHarness(t, strings.Repeat("one two 日本語 three\n", 10000), false)
	if h.view.LastVisible-h.view.FirstVisible > 30 {
		t.Fatal("view builds offscreen lines")
	}
	h.key(KeyPageDown, 0)
	if _, p := h.doc.Selection(); p.Line < 5 {
		t.Fatalf("Page Down does not advance a page: %v", p)
	}
	h.key(KeyPageUp, ModShift)
	if a, p := h.doc.Selection(); a == p {
		t.Fatal("Shift+Page Up does not extend selection")
	}
	h.key(KeyDown, PrimaryMod())
	if h.view.LastVisible != 10000 || h.view.Scroll[1] < 100000 {
		t.Fatalf("document end not visible: %+v", h.view)
	}
	h.text("last")
	if h.doc.Line(10000) != "last" {
		t.Fatal("cannot edit document end")
	}
	GetInputState().MousePoint = Vec2{250, 120}
	h.frame()
	GetFrameInput().Scroll = Vec2{0, -200}
	h.frame()
	after := h.view.Scroll[1]
	for range 3 {
		h.frame()
	}
	if h.view.Scroll[1] != after {
		t.Fatal("wheel snaps back to caret")
	}
	h.key(KeyLeft, 0)
	if h.view.Scroll[1] <= after {
		t.Fatal("motion does not reveal offscreen caret")
	}
	h.key(KeyA, PrimaryMod())
	h.text("small")
	if h.doc.Text() != "small" || h.view.Scroll[1] != 0 {
		t.Fatalf("shrink leaves stale scroll: %+v", h.view)
	}
	h.key(KeyZ, PrimaryMod())
	if h.doc.LineCount() != 10001 {
		t.Fatal("large selection undo")
	}
}

func TestTextEditorCompositionAndClusterDeletion(t *testing.T) {
	h := newDocumentHarness(t, "hello\n", false)
	h.doc.SetSelection(LinePos{1, 0}, LinePos{1, 0})
	h.frame()
	GetInputState().Composition = "にほんご"
	GetInputState().CompositionSel = [2]int{4, 4}
	h.frame()
	if h.doc.Modified() || h.doc.Text() != "hello\n" {
		t.Fatal("preedit enters document")
	}
	if GetHost().CompositionPos[1] <= 0 {
		t.Fatal("missing IME candidate anchor")
	}
	GetInputState().Composition = ""
	h.text("日本語")
	h.key(KeyZ, PrimaryMod())
	if h.doc.Text() != "hello\n" {
		t.Fatal("IME undo")
	}
	h.text("a\u0301")
	h.key(KeyDeleteBackward, 0)
	if h.doc.Text() != "hello\n" {
		t.Fatal("backspace splits combining cluster", h.doc.Text())
	}
	h.doc.SetSelection(LinePos{0, 0}, LinePos{0, 5})
	h.frame()
	GetInputState().Composition = "か"
	h.frame()
	GetInputState().Composition = ""
	h.frame()
	if h.doc.Text() != "hello\n" {
		t.Fatal("cancelled composition destroys selection")
	}
}

func TestTextEditorReadOnlyAndMouseSelection(t *testing.T) {
	h := newDocumentHarness(t, "first line\nsecond line\nthird", false)
	h.doc.SetSelection(LinePos{1, 3}, LinePos{1, 3})
	h.frame()
	point := Vec2Add(h.view.Caret.Origin, Vec2{1, 4})
	h.doc.SetSelection(LinePos{}, LinePos{})
	h.frame()
	GetInputState().MousePoint = point
	h.frame()
	GetFrameInput().Mouse = MouseClick
	h.frame()
	GetFrameInput().Mouse = MouseRelease
	h.frame()
	if _, p := h.doc.Selection(); p != (LinePos{1, 3}) {
		t.Fatalf("click position: %v at %v", p, point)
	}
	h.text("X")
	if h.doc.Line(1) != "secXond line" {
		t.Fatal("clicked insertion", h.doc.Text())
	}
	h = newDocumentHarness(t, "read only", true)
	h.key(KeyA, PrimaryMod())
	h.text("replacement")
	h.key(KeyDeleteBackward, 0)
	if h.doc.Text() != "read only" || h.doc.Modified() {
		t.Fatal("read-only mutation")
	}
}

func TestTextEditorReadOnlyTransitionPreservesDocument(t *testing.T) {
	h := newDocumentHarness(t, "original 日本語\nsecond line", false)
	h.text("draft ")
	want := h.doc.Text()
	h.key(KeyA, PrimaryMod())
	anchor, cursor := h.doc.Selection()
	GetInputState().Composition = "か"
	h.frame()
	h.attrs.ReadOnly = true
	h.frame()
	GetInputState().Composition = ""
	h.text("committed composition")
	for _, key := range []KeyCode{KeyDeleteBackward, KeyDeleteForward, KeyEnter, KeyTab} {
		h.key(key, 0)
	}
	for _, key := range []KeyCode{KeyX, KeyV, KeyZ} {
		h.key(key, PrimaryMod())
	}
	h.key(KeyZ, PrimaryMod()|ModShift)
	if h.doc.Text() != want || !h.doc.Modified() {
		t.Fatal("locking changes document or dirty state", h.doc.Text())
	}
	if a, c := h.doc.Selection(); a != anchor || c != cursor {
		t.Fatal("locking loses selection", a, c)
	}
	GetInputState().Modifiers = PrimaryMod()
	GetFrameInput().Key = KeyC
	h.frame()
	if h.out.Copy != want {
		t.Fatal("locked selection cannot be copied", h.out.Copy)
	}
	GetInputState().Modifiers = 0
	h.key(KeyLeft, 0)
	if _, c := h.doc.Selection(); c != (LinePos{}) {
		t.Fatal("locked view cannot navigate", c)
	}
	h.attrs.ReadOnly = false
	h.frame()
	h.key(KeyZ, PrimaryMod())
	if h.doc.Text() != "original 日本語\nsecond line" || h.doc.Modified() {
		t.Fatal("unlocking loses undo or saved state", h.doc.Text())
	}
	h.key(KeyZ, PrimaryMod()|ModShift)
	if h.doc.Text() != want {
		t.Fatal("unlocking loses redo")
	}
}

func TestTextEditorGutterPointerAndReveal(t *testing.T) {
	h := newDocumentHarness(t, strings.Repeat("\t日本語 alpha\n", 1000), true)
	var gutter Rect
	clicked := -1
	h.attrs.GutterWidth = 24
	h.attrs.GutterView = func(line int) {
		if line == 0 {
			gutter = GetScreenRect()
		}
		if IsClicked() {
			clicked = line
		}
		Label("•")
	}
	h.attrs.LineBackground = func(line int) Vec4 { return Vec4{50, 60, 90, 1} }
	h.attrs.LineSpans = func(line int, base TextStyleAttrs) []StyleSpan {
		return []StyleSpan{ResolveSpan(1, 4, base, TextUnderline(true))}
	}
	h.doc.SetSelection(LinePos{0, 2}, LinePos{0, 3})
	for range 3 {
		h.frame()
	}
	click := func(point Vec2) {
		GetInputState().MousePoint = point
		h.frame()
		GetFrameInput().Mouse = MouseClick
		h.frame()
		GetFrameInput().Mouse = MouseRelease
		h.frame()
	}
	click(Vec2Add(gutter.Origin, Vec2{8, 8}))
	if a, c := h.doc.Selection(); clicked != 0 || a != (LinePos{0, 2}) || c != (LinePos{0, 3}) {
		t.Fatalf("gutter input changes selection: click=%d, %v %v", clicked, a, c)
	}
	var pointer LinePos
	h.attrs.OnPointer = func(pos LinePos) bool { pointer = pos; return true }
	click(Vec2Add(h.view.Caret.Origin, Vec2{1, 4}))
	if a, c := h.doc.Selection(); pointer != c || a != (LinePos{0, 2}) || c != (LinePos{0, 3}) {
		t.Fatalf("pointer geometry or consumed click: pointer=%v, %v %v", pointer, a, c)
	}
	TextEditorScrollToLine(&h.doc, 600, .4)
	h.frame()
	h.frame()
	if h.view.FirstVisible >= 600 || h.view.LastVisible <= 600 {
		t.Fatal("requested line is not in view", h.view)
	}
	if a, c := h.doc.Selection(); a != (LinePos{0, 2}) || c != (LinePos{0, 3}) {
		t.Fatal("scroll request moves selection", a, c)
	}
	TextEditorScrollToLine(&h.doc, 600, -1)
	before := h.view.Scroll
	h.frame()
	if before != h.view.Scroll {
		t.Fatal("revealing a visible line moves viewport")
	}
	TextEditorScrollToLine(&h.doc, 300, 0)
	h.frame()
	if h.view.FirstVisible != 300 {
		t.Fatal("top alignment does not restore scroll", h.view)
	}
}

func TestTextEditorWordWrapNavigationClickAndEditing(t *testing.T) {
	longLine := "alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu nu xi omicron pi rho sigma tau upsilon"
	h := newDocumentHarness(t, longLine+"\nsecond line\n"+strings.Repeat("x", 180), false)
	h.attrs.Wrap = true
	for range 4 {
		h.frame()
	}

	// Horizontal scroll must stay suppressed in wrapped mode.
	if h.view.Scroll[0] != 0 {
		t.Fatalf("wrapped editor scrolled horizontally: %+v", h.view.Scroll)
	}

	// Verify line 0 wrapped into multiple visual rows: moving Down stays on logical
	// line 0 while advancing caret Y by one exact rowHeight.
	h.doc.SetSelection(LinePos{0, 6}, LinePos{0, 6})
	h.frame()
	y0 := h.view.Caret.Origin[1]
	x0 := h.view.Caret.Origin[0]

	h.key(KeyDown, 0)
	_, p1 := h.doc.Selection()
	y1 := h.view.Caret.Origin[1]
	if p1.Line != 0 || p1.Rune <= 6 {
		t.Fatalf("visual Down inside wrapped line 0 failed: pos=%v", p1)
	}
	rowH := y1 - y0
	if rowH <= 10 {
		t.Fatalf("visual Down did not advance caret Y: y0=%.1f y1=%.1f", y0, y1)
	}

	// Moving Down again advances to visual row 2 (or line 1) and preserves sticky X on return Up.
	h.key(KeyUp, 0)
	_, pBack := h.doc.Selection()
	if pBack != (LinePos{0, 6}) || abs32(h.view.Caret.Origin[0]-x0) > 1.5 {
		t.Fatalf("visual Up did not restore sticky column: pos=%v x=%.1f want x=%.1f", pBack, h.view.Caret.Origin[0], x0)
	}

	// Visual End moves to the end of visual row 0 (soft-wrap boundary) with
	// caret still drawn on visual row 0 (preferPrevLineCaret), NOT row 1 col 0!
	h.key(KeyEnd, 0)
	_, pEnd := h.doc.Selection()
	if pEnd.Line != 0 || pEnd.Rune == 0 || pEnd.Rune >= len([]rune(longLine)) {
		t.Fatalf("visual End did not stop at soft-wrap boundary: pos=%v", pEnd)
	}
	if abs32(h.view.Caret.Origin[1]-y0) > 1 {
		t.Fatalf("visual End caret jumped to next visual row: y=%.1f want %.1f", h.view.Caret.Origin[1], y0)
	}
	// Visual Home from preferPrevLineCaret returns to start of visual row 0.
	h.key(KeyHome, 0)
	if _, pHome := h.doc.Selection(); pHome != (LinePos{0, 0}) {
		t.Fatalf("visual Home from soft-wrap end = %v, want {0 0}", pHome)
	}

	// Click mapping on visual row 1 (y0 + rowH) lands inside logical line 0's continuation,
	// and clicking past the right edge of visual row 0 keeps caret on row 0.
	click := func(pt Vec2) {
		GetInputState().MousePoint = pt
		h.frame()
		GetFrameInput().Mouse = MouseClick
		h.frame()
		GetFrameInput().Mouse = MouseRelease
		h.frame()
	}
	click(Vec2{x0, y0 + rowH + 4})
	_, pClick1 := h.doc.Selection()
	if pClick1.Line != 0 || pClick1.Rune <= 6 {
		t.Fatalf("click on visual row 1 mapped to %v, want line 0 continuation", pClick1)
	}
	click(Vec2{480, y0 + 4})
	if abs32(h.view.Caret.Origin[1]-y0) > 1 {
		t.Fatalf("right-edge click on visual row 0 jumped to row 1: y=%.1f want %.1f", h.view.Caret.Origin[1], y0)
	}

	// Editing a wrapped line (splitting with Enter) updates wrap cache so logical
	// line 1 ("second line") shifts down and stays reachable by caret & click.
	h.doc.SetSelection(LinePos{0, 10}, LinePos{0, 10})
	h.frame()
	h.key(KeyEnter, 0)
	if h.doc.LineCount() != 4 {
		t.Fatalf("Enter in wrapped mode: LineCount=%d, want 4", h.doc.LineCount())
	}
	// Undo restores the original 3 logical lines cleanly.
	h.key(KeyZ, PrimaryMod())
	if h.doc.LineCount() != 3 || h.doc.Line(0) != longLine {
		t.Fatalf("Undo after wrapped edit failed: lines=%d line0=%q", h.doc.LineCount(), h.doc.Line(0))
	}

	// Long unbroken identifier on line 2 wraps cleanly with zero horizontal scroll.
	h.doc.SetSelection(LinePos{2, 175}, LinePos{2, 175})
	for range 3 {
		h.frame()
	}
	if h.view.Scroll[0] != 0 {
		t.Fatalf("unbroken token caused horizontal scroll: %+v", h.view.Scroll)
	}
}

func TestTextEditorWordWrapTallParagraphSubRowRevealAndScrollToLine(t *testing.T) {
	// Single tall paragraph (~30+ visual rows in a 280px viewport) plus 200 short lines.
	tall := strings.Repeat("word ", 260)
	var sb strings.Builder
	sb.WriteString(tall)
	sb.WriteByte('\n')
	for i := 1; i <= 200; i++ {
		fmt.Fprintf(&sb, "line %d body\n", i)
	}
	h := newDocumentHarness(t, sb.String(), false)
	h.attrs.Wrap = true
	for range 4 {
		h.frame()
	}

	// Navigate to the very end of logical line 0 (deep below viewport bottom).
	h.doc.SetSelection(LinePos{0, len([]rune(tall))}, LinePos{0, len([]rune(tall))})
	for range 4 {
		h.frame()
	}
	if h.view.Scroll[1] <= 100 {
		t.Fatalf("sub-row caret reveal inside tall wrapped line did not scroll: scrollY=%.1f", h.view.Scroll[1])
	}
	if h.view.Caret.Origin[1] < 0 || h.view.Caret.Origin[1] >= 280 {
		t.Fatalf("revealed sub-row caret outside viewport: %+v", h.view.Caret)
	}

	// TextEditorScrollToLine jumps cleanly in wrapped mode without moving selection.
	selBeforeA, selBeforeC := h.doc.Selection()
	TextEditorScrollToLine(&h.doc, 150, 0.25)
	for range 3 {
		h.frame()
	}
	if h.view.FirstVisible > 150 || h.view.LastVisible < 150 {
		t.Fatalf("TextEditorScrollToLine(150) in wrap mode: visible=[%d, %d]", h.view.FirstVisible, h.view.LastVisible)
	}
	if a, c := h.doc.Selection(); a != selBeforeA || c != selBeforeC {
		t.Fatalf("TextEditorScrollToLine moved selection: (%v, %v)", a, c)
	}
}

func TestTextEditorFindReplaceOverlayWorkflowAndReadOnly(t *testing.T) {
	h := newDocumentHarness(t, "foo bar\nFOO baz\nfoo foo\nalpha=10 beta=20\nend", false)
	var findState TextEditorFindState
	h.attrs.Find = &findState
	h.attrs.LineSpans = func(line int, base TextStyleAttrs) []StyleSpan {
		return []StyleSpan{ResolveSpan(0, 3, base, TextColorVec(Vec4{210, 80, 45, 1}))}
	}
	h.frame()

	// Select "foo" on line 0 and press PrimaryMod+F: opens Find bar, pre-fills
	// single-line selection, moves focus to Find input (so editor loses direct focus).
	h.doc.SetSelection(LinePos{0, 0}, LinePos{0, 3})
	h.frame()
	h.key(KeyF, PrimaryMod())
	h.frame()
	if !findState.Open || findState.ReplaceOpen {
		t.Fatalf("PrimaryMod+F state: %+v", findState)
	}
	if findState.Query != "foo" {
		t.Fatalf("PrimaryMod+F did not pre-fill selection: query=%q", findState.Query)
	}
	if h.view.HasFocus {
		t.Fatal("editor kept direct focus after PrimaryMod+F (Find input should be focused)")
	}

	// Verify match highlight surfaces (both non-active wash and active solid warning)
	// are emitted alongside caller LineSpans.
	w := CurrentColorScheme.Tones.Warning.Solid
	matchWash := Vec4{w[0], w[1], w[2], 0.28}
	sawWash, sawActive := false, false
	for _, s := range h.out.Surfaces {
		if s.Color1 == matchWash {
			sawWash = true
		}
		if s.Color1 == w {
			sawActive = true
		}
	}
	if !sawWash || !sawActive {
		t.Fatalf("missing find highlight surfaces: sawWash=%v sawActive=%v", sawWash, sawActive)
	}

	// Enter inside Find input steps forward through matches and selects them in doc.
	// Matches for case-insensitive "foo": line 0 [0..3], line 1 [0..3], line 2 [0..3], line 2 [4..7].
	h.key(KeyEnter, 0)
	if findState.ActiveMatch != 1 {
		t.Fatalf("Enter did not advance ActiveMatch to 1: got %d", findState.ActiveMatch)
	}
	if a, c := h.doc.Selection(); a != (LinePos{1, 0}) || c != (LinePos{1, 3}) {
		t.Fatalf("Enter did not select match 1: (%v, %v)", a, c)
	}
	// Shift+Enter steps backward.
	h.key(KeyEnter, ModShift)
	if findState.ActiveMatch != 0 {
		t.Fatalf("Shift+Enter did not step back to 0: got %d", findState.ActiveMatch)
	}

	// PrimaryMod+H opens Replace and moves focus to Replace input (since Find is focused & non-empty).
	h.key(KeyH, PrimaryMod())
	h.frame()
	if !findState.ReplaceOpen {
		t.Fatal("PrimaryMod+H did not open Replace")
	}

	// Test self-loop prevention on single Replace: replace "foo" -> "foobar" on line 0
	// must advance to next match ("FOO" on line 1), NOT re-match inside "foobar"!
	findState.Replacement = "foobar"
	h.frame()
	h.key(KeyEnter, 0) // single Replace via Enter in Replace input
	if h.doc.Line(0) != "foobar bar" {
		t.Fatalf("single Replace failed: line 0 = %q", h.doc.Line(0))
	}
	if a, c := h.doc.Selection(); a != (LinePos{1, 0}) || c != (LinePos{1, 3}) {
		t.Fatalf("single Replace self-looped or failed to advance to line 1: (%v, %v)", a, c)
	}

	// Regex ReplaceAll via PrimaryMod+Enter in Replace input, then single-step Undo.
	findState.Query = `(\w+)=(\d+)`
	findState.Replacement = "$1:$2"
	findState.Options = TextSearchOptions{Regex: true}
	h.frame()
	h.key(KeyEnter, PrimaryMod())
	if h.doc.Line(3) != "alpha:10 beta:20" {
		t.Fatalf("PrimaryMod+Enter ReplaceAll regex failed: line 3 = %q", h.doc.Line(3))
	}

	// Escape closes Find bar, consumes Escape, and returns focus to editor.
	h.key(KeyEscape, 0)
	h.frame()
	if findState.Open {
		t.Fatal("Escape did not close Find bar")
	}
	if !h.view.HasFocus {
		t.Fatal("Escape did not return focus to editor")
	}

	// Undo inside editor reverts the entire ReplaceAll in one step.
	h.key(KeyZ, PrimaryMod())
	if h.doc.Line(3) != "alpha=10 beta=20" {
		t.Fatalf("single Undo after ReplaceAll failed: line 3 = %q", h.doc.Line(3))
	}

	// ReadOnly blocks Replace UI / PrimaryMod+H replace expansion while keeping Find working.
	h.attrs.ReadOnly = true
	findState.ReplaceOpen = false
	h.frame()
	h.key(KeyH, PrimaryMod())
	h.frame()
	if !findState.Open {
		t.Fatal("ReadOnly should still allow opening Find")
	}
	if findState.ReplaceOpen {
		t.Fatal("ReadOnly must not open Replace controls on PrimaryMod+H")
	}

	// DisableFind opts out of PrimaryMod+F completely.
	findState.Open = false
	h.attrs.DisableFind = true
	h.key(KeyEscape, 0)
	h.frame()
	h.key(KeyF, PrimaryMod())
	if findState.Open {
		t.Fatal("DisableFind did not suppress PrimaryMod+F")
	}
}

func TestTextEditorStyledFindIsolationFromColorScheme(t *testing.T) {
	InitFontSubsystem()
	ResetInputSession()
	defer ResetInputSession()
	GetHost().WindowSize = Vec2{520, 280}
	GetHost().WindowFocused = true

	var doc TextDocument
	doc.SetText("hello world hello")
	findState := TextEditorFindState{Open: true, ReplaceOpen: true, Query: "hello"}
	litStyle := TextInputStyle{
		Background: Vec4{120, 40, 20, 1},
		Border:     Vec4{120, 50, 50, 1},
		Text:       Vec4{0, 0, 95, 1},
		Selection:  Vec4{200, 60, 40, 0.4},
		Caret:      Vec4{0, 0, 100, 1},
	}

	saved := CurrentColorScheme
	defer func() { CurrentColorScheme = saved }()

	// Mutate CurrentColorScheme to a wildly distinct sentinel color; TextEditorStyled
	// must never read CurrentColorScheme for Find bar or match highlights.
	sentinel := Vec4{300, 99, 51, 1}
	CurrentColorScheme.Tones.Warning.Solid = sentinel
	CurrentColorScheme.Surfaces.Elevated.Background = sentinel
	CurrentColorScheme.Surfaces.Panel.Background = sentinel

	scope := new(int)
	var out FrameOutputData
	for range 3 {
		out = RunFrameFn(func() {
			ContainerWithKey(scope, Attrs(Viewport), func() {
				TextEditorStyled(&doc, TextEditorAttrs{Find: &findState}, litStyle, ScrollBarStyle{})
			})
		})
	}
	for _, s := range out.Surfaces {
		if s.Color1 == sentinel || s.Color1 == (Vec4{sentinel[0], sentinel[1], sentinel[2], 0.28}) {
			t.Fatalf("TextEditorStyled leaked CurrentColorScheme color: %+v", s.Color1)
		}
	}
}

func BenchmarkTextEditorWrappedViewport(b *testing.B) {
	InitFontSubsystem()
	ResetInputSession()
	GetHost().WindowSize = Vec2{640, 480}
	var doc TextDocument
	doc.SetText(strings.Repeat("A soft-wrapped line with 日本語 and several words that wrap across visual rows.\n", 10000))
	attrs := TextEditorAttrs{LineNumbers: true, Wrap: true}
	frame := func() { RunFrameFn(func() { TextEditorExt(&doc, attrs) }) }
	for range 3 {
		frame()
	}
	b.ResetTimer()
	b.ReportAllocs()
	for range b.N {
		frame()
	}
}
