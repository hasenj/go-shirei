package widgets

import (
	"strings"
	"testing"

	"go.hasen.dev/shirei"
	. "go.hasen.dev/shirei"
)

func TestSelectableTextGesturesCopyFocusAndEscape(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	ResetInputSession()
	defer ResetInputSession()

	win := Vec2{520, 320}
	textA := "Alpha beta gamma\nSecond paragraph here"
	textB := "Another selectable block"
	var boxA, boxB, btnBefore, btnAfter ContainerId
	var stA, stB SelectableTextState
	var escapeLeaked bool

	view := func() {
		ModAttrs(NoAnimate)
		Container(Attrs(Pad(16), Gap(10)), func() {
			Button(NoIcon, "Before")
			btnBefore = GetLastId()

			stA = SelectableTextExt(textA, SelectableTextAttrs{
				Style: TextStyle(FontSize(14)),
			})
			boxA = GetLastId()

			stB = SelectableTextExt(textB, SelectableTextAttrs{
				Style:     TextStyle(FontSize(14)),
				Focusable: true,
			})
			boxB = GetLastId()

			Button(NoIcon, "After")
			btnAfter = GetLastId()

			// Simulate an enclosing modal checking for unconsumed KeyEscape.
			if GetFrameInput().Key == KeyEscape {
				escapeLeaked = true
			}
		})
	}

	step := func(pt Vec2, act MouseAction, key KeyCode, mods Modifiers, clicks int) FrameOutputData {
		GetHost().WindowSize = win
		GetInputState().MousePoint = pt
		GetInputState().MouseButton = MousePrimary
		GetInputState().Modifiers = mods
		GetFrameInput().Mouse = act
		GetFrameInput().Key = key
		GetFrameInput().ClickCount = clicks
		return RunFrameFn(view)
	}

	// Settle geometry.
	step(Vec2{490, 290}, 0, 0, 0, 0)
	step(Vec2{490, 290}, 0, 0, 0, 0)

	rectA := GetScreenRectOf(boxA)
	rectB := GetScreenRectOf(boxB)
	if rectA.Size[0] <= 0 || rectB.Size[0] <= 0 {
		t.Fatalf("expected non-empty rects: A=%+v B=%+v", rectA, rectB)
	}

	// 1. Click+drag across first line of A -> selects substring, paints selection surface, never requests keyboard.
	line1Y := rectA.Origin[1] + 8
	startPt := Vec2{rectA.Origin[0] + 4, line1Y}
	endPt := Vec2{rectA.Origin[0] + 75, line1Y}
	step(startPt, MouseClick, 0, 0, 1)
	if GetHost().WantsKeyboard {
		t.Fatal("SelectableText must never call WantKeyboard()")
	}
	out := step(endPt, 0, 0, 0, 0)
	out = step(endPt, MouseRelease, 0, 0, 0)
	if !stA.HasSelection || stA.SelectedText == "" {
		t.Fatalf("drag selection failed: stA=%+v", stA)
	}
	if !strings.HasPrefix(textA, stA.SelectedText) {
		t.Fatalf("drag selected %q, expected prefix of %q", stA.SelectedText, textA)
	}
	if GetHost().WantsKeyboard {
		t.Fatal("SelectableText must not call WantKeyboard() after drag")
	}

	// Verify selection highlight rect is painted in both light and dark schemes.
	for _, dark := range []bool{false, true} {
		SetDarkMode(dark)
		selColor := CurrentColorScheme.TextInput.Selection
		out = step(Vec2{490, 290}, 0, 0, 0, 0)
		found := false
		for i := range out.Surfaces {
			if out.Surfaces[i].Color1 == selColor && out.Surfaces[i].Rect.Size[0] > 0 {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("dark=%v: selection highlight color %v not found in surfaces", dark, selColor)
		}
	}
	SetDarkMode(false)

	// Idle stability: focused SelectableText must not spin NextFrameRequested when idle.
	step(Vec2{490, 290}, 0, 0, 0, 0)
	idle := step(Vec2{490, 290}, 0, 0, 0, 0)
	if idle.NextFrameRequested {
		t.Fatal("idle focused SelectableText should not request next frame")
	}

	// 2. PrimaryMod+C copies SelectedText.
	copied := step(Vec2{490, 290}, 0, KeyC, PrimaryMod(), 0)
	if copied.Copy != stA.SelectedText {
		t.Fatalf("PrimaryMod+C copied %q, want %q", copied.Copy, stA.SelectedText)
	}

	// 3. Escape clears selection and consumes KeyEscape (modal doesn't see it).
	escapeLeaked = false
	step(Vec2{490, 290}, 0, KeyEscape, 0, 0)
	if stA.HasSelection {
		t.Fatalf("Escape should have cleared selection, got %q", stA.SelectedText)
	}
	if escapeLeaked {
		t.Fatal("Escape with active selection must consume KeyEscape")
	}

	// 4. Double-click (two real clicks at the same spot) selects a whole word.
	wordPt := Vec2{rectA.Origin[0] + 12, line1Y}
	step(wordPt, MouseClick|MouseRelease, 0, 0, 0)
	step(wordPt, MouseClick|MouseRelease, 0, 0, 0)
	if stA.SelectedText != "Alpha" {
		t.Fatalf("double-click selected %q, want %q", stA.SelectedText, "Alpha")
	}

	// 5. Triple-click (third real click at the same spot) selects containing paragraph only.
	step(wordPt, MouseClick|MouseRelease, 0, 0, 0)
	if stA.SelectedText != "Alpha beta gamma" {
		t.Fatalf("triple-click selected %q, want %q", stA.SelectedText, "Alpha beta gamma")
	}

	// 6. Shift+Click extends from existing anchor (click at start, then Shift+click further right).
	step(Vec2{rectA.Origin[0] + 2, line1Y}, MouseClick|MouseRelease, 0, 0, 0)
	shiftPt := Vec2{rectA.Origin[0] + 85, line1Y}
	step(shiftPt, MouseClick|MouseRelease, 0, ModShift, 0)
	if len(stA.SelectedText) <= len("Alpha") {
		t.Fatalf("Shift+Click should extend selection beyond Alpha, got %q", stA.SelectedText)
	}

	// 7. PrimaryMod+A selects entire text across paragraphs.
	step(Vec2{490, 290}, 0, KeyA, PrimaryMod(), 0)
	if stA.SelectedText != textA {
		t.Fatalf("PrimaryMod+A selected %q, want %q", stA.SelectedText, textA)
	}

	// 8. Selecting in B immediately clears A (single selection owner per UI).
	ptB := Vec2{rectB.Origin[0] + 15, rectB.Origin[1] + 8}
	step(ptB, MouseClick|MouseRelease, 0, 0, 0)
	step(ptB, MouseClick|MouseRelease, 0, 0, 0)
	if stA.HasSelection {
		t.Fatalf("selecting B should clear A, got A=%q", stA.SelectedText)
	}
	if stB.SelectedText != "Another" {
		t.Fatalf("double-click B selected %q, want %q", stB.SelectedText, "Another")
	}

	// 9. Outside click blurs and clears B.
	step(Vec2{490, 290}, MouseClick|MouseRelease, 0, 0, 0)
	if stB.HasSelection {
		t.Fatalf("outside click should clear B, got %q", stB.SelectedText)
	}

	// 10. Tab ring skips non-Focusable A and visits Focusable B.
	FocusImmediateOn(btnBefore)
	step(Vec2{490, 290}, 0, KeyTab, 0, 0)
	out = step(Vec2{490, 290}, 0, 0, 0, 0)
	if !IdHasFocus(boxB) {
		t.Fatalf("Tab from btnBefore should skip non-Focusable boxA and focus boxB (focused: before=%v A=%v B=%v after=%v)",
			IdHasFocus(btnBefore), IdHasFocus(boxA), IdHasFocus(boxB), IdHasFocus(btnAfter))
	}
	// Focusable B should expose a read-only "text" access node.
	var foundTextNode bool
	for _, n := range out.Access {
		if n.Container == boxB {
			foundTextNode = true
			if n.Role != "text" || n.Editable || n.Value != textB {
				t.Fatalf("Focusable SelectableText access = %+v, want role=text editable=false value=%q", n, textB)
			}
		}
	}
	if !foundTextNode {
		t.Fatal("Focusable SelectableText missing access node")
	}
}

func TestLargeTextMultiRowSelectionCopyAndStability(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	ResetInputSession()
	defer ResetInputSession()

	win := Vec2{480, 240}
	doc := "First line alpha beta\nSecond line gamma delta\nThird line epsilon zeta\nFourth line eta theta"

	view := func() {
		ModAttrs(NoAnimate)
		Container(Attrs(FixSizeVec(win)), func() {
			LargeText(doc, FontSize(14))
		})
	}

	step := func(pt Vec2, act MouseAction, key KeyCode, mods Modifiers, clicks int) FrameOutputData {
		GetHost().WindowSize = win
		GetInputState().MousePoint = pt
		GetInputState().MouseButton = MousePrimary
		GetInputState().Modifiers = mods
		GetFrameInput().Mouse = act
		GetFrameInput().Key = key
		GetFrameInput().ClickCount = clicks
		return RunFrameFn(view)
	}

	// Settle virtual list layout.
	for range 4 {
		step(Vec2{460, 220}, 0, 0, 0, 0)
	}

	// Verify CursorText over content rows.
	row0Pt := Vec2{20, 10}
	hoverOut := step(row0Pt, 0, 0, 0, 0)
	if hoverOut.Cursor != CursorText {
		t.Fatalf("LargeText row hover cursor = %v, want CursorText", hoverOut.Cursor)
	}

	// Drag from row 0 across row 1 and copy.
	step(Vec2{1, 10}, MouseClick, 0, 0, 0)
	step(Vec2{110, 34}, 0, 0, 0, 0)
	step(Vec2{110, 34}, MouseRelease, 0, 0, 0)
	copied := step(Vec2{110, 34}, 0, KeyC, PrimaryMod(), 0)
	if !strings.Contains(copied.Copy, "\n") || !strings.HasPrefix(copied.Copy, "First line") {
		t.Fatalf("LargeText multi-row drag copy = %q, want multi-line selection starting with 'First line'", copied.Copy)
	}

	// Double-click (two real clicks at same spot) selects a single word.
	step(Vec2{12, 10}, MouseClick|MouseRelease, 0, 0, 0)
	step(Vec2{12, 10}, MouseClick|MouseRelease, 0, 0, 0)
	wordCopy := step(Vec2{12, 10}, 0, KeyC, PrimaryMod(), 0)
	if wordCopy.Copy != "First" {
		t.Fatalf("LargeText double-click copy = %q, want %q", wordCopy.Copy, "First")
	}

	// PrimaryMod+A selects entire document while viewport is focused.
	step(Vec2{12, 10}, 0, KeyA, PrimaryMod(), 0)
	allCopy := step(Vec2{12, 10}, 0, KeyC, PrimaryMod(), 0)
	if allCopy.Copy != doc {
		t.Fatalf("LargeText PrimaryMod+A copy = %q, want full doc", allCopy.Copy)
	}

	// Escape clears selection; idle SurfacesHash stays stable across frames.
	step(Vec2{12, 10}, 0, KeyEscape, 0, 0)
	afterEsc := step(Vec2{12, 10}, 0, KeyC, PrimaryMod(), 0)
	if afterEsc.Copy != "" {
		t.Fatalf("after Escape, copy should be empty, got %q", afterEsc.Copy)
	}
	f1 := step(Vec2{460, 220}, 0, 0, 0, 0)
	f2 := step(Vec2{460, 220}, 0, 0, 0, 0)
	if f1.SurfacesHash != f2.SurfacesHash {
		t.Fatalf("LargeText idle SurfacesHash unstable: %x != %x", f1.SurfacesHash, f2.SurfacesHash)
	}
}

func TestSelectableTextLineHeightLineGapHitAndSelection(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	ResetInputSession()
	defer ResetInputSession()

	win := Vec2{340, 320}
	sample := "First line words here then second line visits Shirei documentation and third line finishes"
	linkWord := "Shirei documentation"
	from := strings.Index(sample, linkWord)
	to := from + len(linkWord)
	const linkURL = "https://go.hasen.dev/shirei"

	var boxId ContainerId
	var st SelectableTextState
	style := TextStyleWith(DefaultTextStyle(), FontSize(14), LineHeight(1.6), LineGap(8))

	view := func() {
		ModAttrs(NoAnimate)
		Container(Attrs(Pad(12), MaxWidth(200)), func() {
			st = SelectableTextExt(sample, SelectableTextAttrs{
				Style: style,
				Spans: []TextSpan{LinkSpan(from, to, linkURL)},
			})
			boxId = GetLastId()
		})
	}

	step := func(pt Vec2, act MouseAction) FrameOutputData {
		GetHost().WindowSize = win
		GetInputState().MousePoint = pt
		GetInputState().MouseButton = MousePrimary
		GetFrameInput().Mouse = act
		GetFrameInput().ClickCount = 1
		return RunFrameFn(view)
	}

	step(Vec2{300, 300}, 0)
	step(Vec2{300, 300}, 0)

	rect := GetContentRectOf(boxId)
	shaped := ShapeTextMax(sample, style, rect.Size[0])
	if len(shaped.Lines) < 3 {
		t.Fatalf("expected >= 3 lines, got %d", len(shaped.Lines))
	}

	// Verify line 2 (index 2) drag selection selects characters from line 2 (not line 1!)
	// proving ComputeCursorIndex accounts for LineHeight + LineGap accurately.
	line2Y := rect.Origin[1] + shaped.BlockPadTop() + shaped.Lines[0].Height + shaped.Lines[1].Height + 6
	step(Vec2{rect.Origin[0] + 2, line2Y}, MouseClick)
	step(Vec2{rect.Origin[0] + 60, line2Y}, 0)
	step(Vec2{rect.Origin[0] + 60, line2Y}, MouseRelease)
	if !st.HasSelection || st.SelFrom == 0 {
		t.Fatalf("expected drag on line 2 to select mid-paragraph text, got Sel=[%d,%d) %q", st.SelFrom, st.SelTo, st.SelectedText)
	}

	// Find a point inside LinkSpan on a wrapped line and verify hover + click opens URL.
	textRect := rect
	textRect.Origin[1] += shaped.BlockPadTop()
	flat := ResolveTextSpans(style, []TextSpan{LinkSpan(from, to, linkURL)}, nil)
	var linkPt Vec2
	found := false
	for dy := float32(4); dy < textRect.Size[1]; dy += 4 {
		for dx := float32(2); dx < textRect.Size[0]; dx += 4 {
			p := Vec2{textRect.Origin[0] + dx, textRect.Origin[1] + dy}
			if tag, _, ok := HitSpan(shaped, textRect, Vec2{}, p, flat); ok && tag == SpanURL(linkURL) {
				linkPt = p
				found = true
				break
			}
		}
		if found {
			break
		}
	}
	if !found {
		t.Fatal("could not locate LinkSpan under LineHeight+LineGap")
	}
	hoverOut := step(linkPt, 0)
	if hoverOut.Cursor != CursorPointer || st.HoveredTag != SpanURL(linkURL) {
		t.Fatalf("spaced LinkSpan hover: cursor=%v tag=%v", hoverOut.Cursor, st.HoveredTag)
	}
	step(linkPt, MouseClick)
	clickOut := step(linkPt, MouseRelease)
	if clickOut.OpenURL != linkURL {
		t.Fatalf("spaced LinkSpan click OpenURL = %q, want %q", clickOut.OpenURL, linkURL)
	}
}
