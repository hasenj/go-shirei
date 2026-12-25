package widgets

import (
	"strings"
	"testing"

	"go.hasen.dev/shirei"

	. "go.hasen.dev/shirei"
)

func findAccessByName(nodes []AccessNode, name string) (AccessNode, bool) {
	for _, n := range nodes {
		if n.Name == name {
			return n, true
		}
	}
	return AccessNode{}, false
}

func runCtrlFrame(win Vec2, mouse Vec2, action MouseAction, key KeyCode, mods Modifiers, text string, view func()) FrameOutputData {
	shirei.GetHost().WindowSize = win
	shirei.GetHost().WindowFocused = true
	prev := shirei.GetInputState().MousePoint
	shirei.GetInputState().MousePoint = mouse
	shirei.GetInputState().MouseButton = MousePrimary
	shirei.GetInputState().Modifiers = mods
	fi := shirei.GetFrameInput()
	fi.Mouse = action
	fi.Key = key
	fi.Text = text
	if prev != mouse {
		fi.Motion = Vec2Sub(mouse, prev)
	}
	return shirei.RunFrameFn(func() {
		shirei.ModAttrs(NoAnimate)
		view()
	})
}

func clickCenterOf(win Vec2, id ContainerId, view func()) FrameOutputData {
	r := GetScreenRectOf(id)
	pt := Vec2{r.Origin[0] + r.Size[0]/2, r.Origin[1] + r.Size[1]/2}
	runCtrlFrame(win, pt, MouseClick, 0, 0, "", view)
	return runCtrlFrame(win, pt, MouseRelease, 0, 0, "", view)
}

func TestDisabledControlsParityAndSchemeEquality(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	// ColorScheme must remain Go-comparable (==).
	if LightColorScheme() != LightColorScheme() {
		t.Fatal("LightColorScheme() should equal itself")
	}
	if DarkColorScheme() == LightColorScheme() {
		t.Fatal("DarkColorScheme() should differ from LightColorScheme()")
	}

	win := Vec2{600, 480}
	chk := false
	opt := "a"
	sw := false
	seg := "one"
	segAll := "x"
	sl := f32(0.5)
	txt := "hello"
	txtDisabled := false

	var chkId, optId, swId, segDisId, segAllId, slId, txtId ContainerId

	view := func() {
		Container(Attrs(Pad(10), Gap(8)), func() {
			NextAccessName("chk")
			CheckBoxExt(&chk, "Disabled Check", CheckBoxAttrs{Disabled: true})
			chkId = GetLastId()

			OptionGroup(&opt, func() {
				NextAccessName("opt-b")
				OptionButtonExt(&opt, "Disabled Opt", "b", OptionButtonAttrs{Disabled: true})
				optId = GetLastId()
			})

			NextAccessName("sw")
			ToggleSwitchExt(&sw, ToggleSwitchAttrs{Disabled: true})
			swId = GetLastId()

			SegmentedControl(&seg, func() {
				SegmentedCell("One", "one")
				NextAccessName("seg-two")
				SegmentedCellExt("Two", "two", SegmentedCellAttrs{Disabled: true})
				segDisId = GetLastId()
			})

			segAttrs := DefaultSegmentedControlAttrs()
			segAttrs.Disabled = true
			SegmentedControlExt(&segAll, segAttrs, func() {
				SegmentedCell("X", "x")
				NextAccessName("seg-y")
				SegmentedCell("Y", "y")
				segAllId = GetLastId()
			})

			NextAccessName("sl")
			Slider(&sl, SliderAttrs{Min: 0, Max: 1, Step: 0.1, Width: 160, Disabled: true})
			slId = GetLastId()

			tiAttrs := DefaultTextInputAttrs()
			tiAttrs.NoAutoFocus = true
			tiAttrs.Disabled = txtDisabled
			NextAccessName("ti")
			TextInputExt(&txt, tiAttrs)
			txtId = GetLastId()
		})
	}

	// First focus txt while enabled, then dynamically disable it and verify ClearFocus + !WantsKeyboard.
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	clickCenterOf(win, txtId, view)
	if !IdHasFocus(txtId) || !GetHost().WantsKeyboard {
		t.Fatalf("setup: enabled TextInput should be focused (%v) and want keyboard (%v)", IdHasFocus(txtId), GetHost().WantsKeyboard)
	}
	txtDisabled = true
	out := runCtrlFrame(win, offscreen, 0, 0, 0, "z", view)
	if IdHasFocus(txtId) || GetHost().WantsKeyboard {
		t.Fatalf("dynamically disabled TextInput must clear focus (%v) and stop wanting keyboard (%v)", IdHasFocus(txtId), GetHost().WantsKeyboard)
	}
	if txt != "hello" {
		t.Fatalf("disabled TextInput mutated to %q", txt)
	}

	// Verify Disabled access attribute on every disabled control.
	for _, name := range []string{"chk", "opt-b", "sw", "seg-two", "seg-y", "sl", "ti"} {
		n, ok := findAccessByName(out.Access, name)
		if !ok {
			t.Fatalf("missing AccessNode %q", name)
		}
		if !n.Disabled {
			t.Errorf("AccessNode %q Disabled = false, want true", name)
		}
		if n.Focusable {
			t.Errorf("AccessNode %q Focusable = true while disabled, want false", name)
		}
	}

	// Click every disabled control and verify cursor == CursorDefault and state unchanged.
	for _, tc := range []struct {
		name string
		id   ContainerId
	}{
		{"chk", chkId},
		{"opt-b", optId},
		{"sw", swId},
		{"seg-two", segDisId},
		{"seg-y", segAllId},
		{"sl", slId},
		{"ti", txtId},
	} {
		r := GetScreenRectOf(tc.id)
		pt := Vec2{r.Origin[0] + r.Size[0]/2, r.Origin[1] + r.Size[1]/2}
		o := runCtrlFrame(win, pt, 0, 0, 0, "", view)
		if o.Cursor != CursorDefault {
			t.Errorf("hovering disabled %s gave cursor %v, want CursorDefault", tc.name, o.Cursor)
		}
		runCtrlFrame(win, pt, MouseClick, 0, 0, "", view)
		runCtrlFrame(win, pt, MouseRelease, 0, 0, "", view)
	}

	// Deliver accessibility actions against disabled controls and verify ignored.
	for _, name := range []string{"chk", "opt-b", "sw", "seg-two", "seg-y"} {
		n, _ := findAccessByName(out.Access, name)
		GetFrameInput().AccessAction = AccessAction{ID: n.ID, Kind: AccessPress}
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	}
	slNode, _ := findAccessByName(out.Access, "sl")
	GetFrameInput().AccessAction = AccessAction{ID: slNode.ID, Kind: AccessIncrement}
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)

	if chk || opt != "a" || sw || seg != "one" || segAll != "x" || sl != 0.5 || txt != "hello" {
		t.Fatalf("disabled controls mutated: chk=%v opt=%q sw=%v seg=%q segAll=%q sl=%v txt=%q",
			chk, opt, sw, seg, segAll, sl, txt)
	}
}

func TestTextInputReadOnlyMaxLengthErrorClearableSlotsAndTextAreaScrollBar(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	win := Vec2{560, 480}

	// --- 1. ReadOnly: selects & copies, blocks mutations & IME & WantKeyboard ---
	t.Run("ReadOnly", func(t *testing.T) {
		shirei.ResetInputSession()
		buf := "readonly-secret"
		var id ContainerId
		view := func() {
			a := DefaultTextInputAttrs()
			a.ReadOnly = true
			a.NoAutoFocus = true
			NextAccessName("ro")
			TextInputExt(&buf, a)
			id = GetLastId()
		}
		out := runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		n, ok := findAccessByName(out.Access, "ro")
		if !ok || n.Editable || n.Disabled {
			t.Fatalf("ReadOnly access = %+v, want Editable=false Disabled=false", n)
		}

		clickCenterOf(win, id, view)
		if !IdHasFocus(id) {
			t.Fatal("ReadOnly TextInput should still be focusable on click")
		}
		if GetHost().WantsKeyboard {
			t.Fatal("ReadOnly TextInput must not assert WantsKeyboard")
		}

		// SelectAll + Copy must work.
		runCtrlFrame(win, offscreen, 0, KeyA, editPrimaryMod(), "", view)
		out = runCtrlFrame(win, offscreen, 0, KeyC, editPrimaryMod(), "", view)
		if out.Copy != "readonly-secret" {
			t.Fatalf("ReadOnly copy = %q, want %q", out.Copy, "readonly-secret")
		}

		// Typing, Backspace, Cut, Paste, and IME composition must all be ignored.
		runCtrlFrame(win, offscreen, 0, 0, 0, "abc", view)
		runCtrlFrame(win, offscreen, 0, KeyDeleteBackward, 0, "", view)
		out = runCtrlFrame(win, offscreen, 0, KeyX, editPrimaryMod(), "", view)
		if out.Copy != "" {
			t.Fatalf("ReadOnly Cut produced copy %q", out.Copy)
		}
		out = runCtrlFrame(win, offscreen, 0, KeyV, editPrimaryMod(), "", view)
		if out.Paste {
			t.Fatal("ReadOnly Paste requested clipboard paste")
		}
		GetInputState().Composition = "にほん"
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		GetInputState().Composition = ""
		if buf != "readonly-secret" {
			t.Fatalf("ReadOnly buffer mutated to %q", buf)
		}
	})

	// --- 2. MaxLength with grapheme clusters (combining marks, ZWJ, flags) and ASCII "fi" ---
	t.Run("MaxLengthGraphemeSafe", func(t *testing.T) {
		shirei.ResetInputSession()
		buf := ""
		maxLen := 4
		var id ContainerId
		view := func() {
			ContainerWithKey("max-len-scope", Attrs(), func() {
				a := DefaultTextInputAttrs()
				a.MaxLength = maxLen
				TextInputExt(&buf, a)
				id = GetLastId()
			})
		}
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		if !IdHasFocus(id) {
			clickCenterOf(win, id, view)
		}

		// "fi" must count as 2 runes (not merged as a HarfBuzz ligature).
		runCtrlFrame(win, offscreen, 0, 0, 0, "fi", view)
		if buf != "fi" {
			t.Fatalf("got %q, want %q", buf, "fi")
		}
		// Remaining budget is 2 runes: pasting "e\u0301z" (3 runes; first cluster is 2 runes) must insert "e\u0301".
		runCtrlFrame(win, offscreen, 0, 0, 0, "e\u0301z", view)
		if buf != "fie\u0301" {
			t.Fatalf("combining cluster paste got %q, want %q", buf, "fie\u0301")
		}

		// At capacity (4/4), typing another char is blocked.
		runCtrlFrame(win, offscreen, 0, 0, 0, "x", view)
		if buf != "fie\u0301" {
			t.Fatalf("over-capacity insert got %q", buf)
		}

		// Delete 1 rune? Backspace deletes whole cluster "e\u0301" -> "fi" (2 runes), then type "a" -> 3 runes (avail=1).
		// Pasting "e\u0301" (2-rune cluster) when avail=1 must NOT insert a split base 'e'!
		runCtrlFrame(win, offscreen, 0, KeyDeleteBackward, 0, "", view)
		runCtrlFrame(win, offscreen, 0, 0, 0, "a", view)
		if buf != "fia" {
			t.Fatalf("setup avail=1 got %q, want fia", buf)
		}
		runCtrlFrame(win, offscreen, 0, 0, 0, "e\u0301", view)
		if buf != "fia" {
			t.Fatalf("split combining mark inserted: got %q, want fia", buf)
		}
		// Regional indicator pair (2 runes) also must not split at avail=1.
		runCtrlFrame(win, offscreen, 0, 0, 0, "🇺🇸", view)
		if buf != "fia" {
			t.Fatalf("split regional indicator inserted: got %q, want fia", buf)
		}

		// Selection replacement: select all (avail=maxLen) and paste ZWJ family (7 runes) with maxLen=6 vs maxLen=7.
		family := "👨‍👩‍👧‍👦"
		maxLen = 6
		runCtrlFrame(win, offscreen, 0, KeyA, editPrimaryMod(), "", view)
		runCtrlFrame(win, offscreen, 0, 0, 0, family, view)
		if buf != "fia" {
			t.Fatalf("ZWJ family must not split or delete selection at maxLen=6: got %q", buf)
		}
		maxLen = 7
		runCtrlFrame(win, offscreen, 0, 0, 0, family+"!", view)
		if buf != family {
			t.Fatalf("ZWJ family at maxLen=7 got %q, want %q", buf, family)
		}

		// Pre-existing buffer exceeding MaxLength is not silently truncated on render, and Backspace works.
		buf = "toolongvalue"
		maxLen = 4
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		if buf != "toolongvalue" {
			t.Fatalf("pre-existing value was truncated to %q", buf)
		}
		runCtrlFrame(win, offscreen, 0, KeyEnd, 0, "", view)
		runCtrlFrame(win, offscreen, 0, KeyDeleteBackward, 0, "", view)
		if buf != "toolongvalu" {
			t.Fatalf("backspace on over-length buffer got %q, want toolongvalu", buf)
		}
	})

	// --- 3. Error / Clearable / Prefix / Suffix ---
	t.Run("ErrorClearablePrefixSuffix", func(t *testing.T) {
		shirei.ResetInputSession()
		buf := "abc"
		var prefixId, suffixId ContainerId
		view := func() {
			Container(Attrs(Pad(10), FixWidth(320)), func() {
				a := DefaultTextInputAttrs()
				a.NoAutoFocus = true
				a.Clearable = true
				a.Error = "Must be valid"
				a.Prefix = func() {
					prefixId = Container(Attrs(), func() { Icon(IcoSearch, FontSize(12)) })
				}
				a.Suffix = func() {
					suffixId = Container(Attrs(), func() { Label("px", FontSize(11)) })
				}
				NextAccessName("email")
				TextInputExt(&buf, a)
			})
		}

		out := runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		emailNode, ok := findAccessByName(out.Access, "email")
		if !ok {
			t.Fatal("missing email TextInput access node")
		}
		if emailNode.Description != "Must be valid" {
			t.Fatalf("error description = %q, want %q", emailNode.Description, "Must be valid")
		}
		foundErrLabel := false
		var clearNode AccessNode
		foundClear := false
		for _, n := range out.Access {
			if n.Role == "statictext" && n.Label == "Must be valid" {
				foundErrLabel = true
			}
			if n.Role == "button" && n.Label == "Clear" {
				clearNode = n
				foundClear = true
			}
		}
		if !foundErrLabel {
			t.Fatal("error caption Label was not rendered")
		}
		if !foundClear {
			t.Fatal("Clearable button was not rendered when buffer is non-empty")
		}
		if clearNode.Focusable {
			t.Fatal("Clearable button must not be Focusable (should not clutter Tab order)")
		}
		// Prefix left of text box, Suffix right of text box.
		pRect := GetScreenRectOf(prefixId)
		sRect := GetScreenRectOf(suffixId)
		if !(pRect.Origin[0] < emailNode.Rect.Origin[0] && emailNode.Rect.Origin[0] < sRect.Origin[0]) {
			t.Fatalf("slot ordering wrong: prefix=%+v input=%+v suffix=%+v", pRect, emailNode.Rect, sRect)
		}

		// Clicking Clear empties buf and focuses the text box so typing enters immediately.
		pt := Vec2{clearNode.Rect.Origin[0] + clearNode.Rect.Size[0]/2, clearNode.Rect.Origin[1] + clearNode.Rect.Size[1]/2}
		runCtrlFrame(win, pt, MouseClick, 0, 0, "", view)
		runCtrlFrame(win, pt, MouseRelease, 0, 0, "", view)
		out = runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		if buf != "" {
			t.Fatalf("after Clear click: buf = %q, want empty", buf)
		}
		for _, n := range out.Access {
			if n.Role == "button" && n.Label == "Clear" {
				t.Fatal("Clearable button should hide when buffer is empty")
			}
		}
		// Typing now should enter the field because Clear focused *innerId.
		runCtrlFrame(win, offscreen, 0, 0, 0, "ok", view)
		if buf != "ok" {
			t.Fatalf("typing after Clear got %q, want ok", buf)
		}
	})

	// --- 4. TextArea visible scrollbar, hit isolation, scroll preserved on blur ---
	t.Run("TextAreaScrollBarAndBlurPreserve", func(t *testing.T) {
		shirei.ResetInputSession()
		var lines []string
		for i := range 24 {
			lines = append(lines, "Line number "+string(rune('A'+i%26))+" content")
		}
		buf := strings.Join(lines, "\n")
		var areaId, otherId ContainerId
		view := func() {
			Container(Attrs(Pad(10), Gap(12), FixWidth(260)), func() {
				a := DefaultMultilineTextInputAttrs()
				a.Rows = 4
				a.NoAutoFocus = true
				TextInputExt(&buf, a)
				areaId = GetLastId()

				Button(NoIcon, "Other")
				otherId = GetLastId()
			})
		}

		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)

		// Click TextArea, select all, then click the vertical scrollbar track near the bottom.
		clickCenterOf(win, areaId, view)
		runCtrlFrame(win, offscreen, 0, KeyA, editPrimaryMod(), "", view)
		ai := activeTextInput()
		selBefore := [2]int{ai.anchor, ai.cursor}
		if selBefore[0] == selBefore[1] {
			t.Fatal("setup: SelectAll did not select text in TextArea")
		}

		ar := GetScreenRectOf(areaId)
		// Scrollbar track sits on the right edge of the TextArea viewport (inside right padding).
		// Click near the bottom of the vertical scrollbar track.
		sbPt := Vec2{ar.Origin[0] + ar.Size[0] - 12, ar.Origin[1] + ar.Size[1] - 14}
		// Hover first so IdIsHovered(barIds[1]) is live for ProcessTextInput's hit isolation.
		runCtrlFrame(win, sbPt, 0, 0, 0, "", view)
		runCtrlFrame(win, sbPt, MouseClick, 0, 0, "", view)
		runCtrlFrame(win, sbPt, MouseRelease, 0, 0, "", view)

		if ai.anchor != selBefore[0] || ai.cursor != selBefore[1] {
			t.Fatalf("clicking TextArea scrollbar collapsed/changed selection: before=%v after=[%d %d]",
				selBefore, ai.anchor, ai.cursor)
		}

		// Verify scroll offset moved > 0 via wheel or scrollbar click, then blur onto Other button
		// and verify multiline TextArea preserves its vertical scroll offset!
		// Capture scroll via mouse wheel too in case click landed on thumb.
		shirei.GetFrameInput().Scroll = Vec2{0, 60}
		runCtrlFrame(win, Vec2{ar.Origin[0] + 40, ar.Origin[1] + 20}, 0, 0, 0, "", view)

		// Blur TextArea by clicking Other button.
		clickCenterOf(win, otherId, view)
		if IdHasFocus(areaId) {
			t.Fatal("setup: TextArea should be blurred after clicking Other")
		}
		// Check internal scroll preserved by reading AccessNode.Scroll on the TextArea's child viewport.
		out := runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		scrolled := false
		for _, n := range out.Access {
			if n.ScrollPort && n.Scroll[1] > 0 {
				scrolled = true
				break
			}
		}
		if !scrolled {
			// Also verify via re-hovering/wheel: wait, the viewport container is not an AccessNode unless stamped,
			// so verify via surfaces/scroll state directly by checking click at top hits a scrolled line (>0).
			topPt := Vec2{ar.Origin[0] + 16, ar.Origin[1] + 12}
			runCtrlFrame(win, topPt, MouseClick, 0, 0, "", view)
			runCtrlFrame(win, topPt, MouseRelease, 0, 0, "", view)
			if activeTextInput().cursor <= 15 {
				t.Fatalf("TextArea scroll offset was lost on blur (clicking top landed at cursor=%d, line 0)", activeTextInput().cursor)
			}
		}
	})
}

func TestKeyboardNavOptionGroupSegmentedTabStripAndVirtualList(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	win := Vec2{500, 360}

	// --- 1. OptionGroup arrow nav skips disabled options and wraps ---
	t.Run("OptionGroupSkipsDisabled", func(t *testing.T) {
		shirei.ResetInputSession()
		choice := "a"
		var idA, idC ContainerId
		view := func() {
			OptionGroup(&choice, func() {
				OptionButton("A", "a")
				idA = GetLastId()
				OptionButtonExt(&choice, "B (disabled)", "b", OptionButtonAttrs{Disabled: true})
				OptionButton("C", "c")
				idC = GetLastId()
			})
		}
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		clickCenterOf(win, idA, view)
		if choice != "a" || !IdHasFocus(idA) {
			t.Fatalf("setup: choice=%q focusA=%v", choice, IdHasFocus(idA))
		}
		// Down skips disabled B and lands on C with visible focus.
		runCtrlFrame(win, offscreen, 0, KeyDown, 0, "", view)
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		if choice != "c" || !IdHasFocus(idC) || !IdHasVisibleFocus(idC) {
			t.Fatalf("after Down: choice=%q focusC=%v visible=%v", choice, IdHasFocus(idC), IdHasVisibleFocus(idC))
		}
		// Down again wraps back to A.
		runCtrlFrame(win, offscreen, 0, KeyDown, 0, "", view)
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		if choice != "a" || !IdHasFocus(idA) {
			t.Fatalf("after wrap Down: choice=%q focusA=%v", choice, IdHasFocus(idA))
		}
		// Left wraps backward skipping B to C.
		runCtrlFrame(win, offscreen, 0, KeyLeft, 0, "", view)
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		if choice != "c" || !IdHasFocus(idC) {
			t.Fatalf("after wrap Left: choice=%q focusC=%v", choice, IdHasFocus(idC))
		}
	})

	// --- 2. SegmentedControl arrow nav skips disabled cells ---
	t.Run("SegmentedControlSkipsDisabled", func(t *testing.T) {
		shirei.ResetInputSession()
		choice := "one"
		var idOne, idThree ContainerId
		view := func() {
			SegmentedControl(&choice, func() {
				SegmentedCell("One", "one")
				idOne = GetLastId()
				SegmentedCellExt("Two", "two", SegmentedCellAttrs{Disabled: true})
				SegmentedCell("Three", "three")
				idThree = GetLastId()
			})
		}
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		clickCenterOf(win, idOne, view)
		runCtrlFrame(win, offscreen, 0, KeyRight, 0, "", view)
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		if choice != "three" || !IdHasFocus(idThree) {
			t.Fatalf("SegmentedControl Right should skip disabled Two: choice=%q focusThree=%v", choice, IdHasFocus(idThree))
		}
	})

	// --- 3. TabStrip Left/Right/Home/End moves focus + ScrollIntoView ---
	t.Run("TabStripArrowHomeEndAndReveal", func(t *testing.T) {
		shirei.ResetInputSession()
		active := 0
		tabIDs := make([]ContainerId, 8)
		view := func() {
			// Narrow strip so trailing tabs overflow horizontally.
			Container(Attrs(FixWidth(220)), func() {
				TabStrip(func() {
					for i := range 8 {
						if TabItem(i, "TabNumber-"+string(rune('0'+i)), active == i, nil) {
							active = i
						}
						tabIDs[i] = GetLastId()
					}
				}, nil)
			})
		}
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)

		// Tab to first tab.
		runCtrlFrame(win, offscreen, 0, KeyTab, 0, "", view)
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		if !IdHasFocus(tabIDs[0]) {
			t.Fatal("Tab should focus tab 0")
		}

		// Right moves focus to tab 1 (without forcibly mutating active until Enter/Space).
		runCtrlFrame(win, offscreen, 0, KeyRight, 0, "", view)
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		if !IdHasFocus(tabIDs[1]) || !IdHasVisibleFocus(tabIDs[1]) {
			t.Fatalf("Right should focus tab 1 with visible focus: focused=%v visible=%v", IdHasFocus(tabIDs[1]), IdHasVisibleFocus(tabIDs[1]))
		}
		if active != 0 {
			t.Fatalf("arrow skim should not activate tab yet: active=%d", active)
		}

		// End jumps to last tab (7) and scrolls it into view inside the 220px strip.
		runCtrlFrame(win, offscreen, 0, KeyEnd, 0, "", view)
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		if !IdHasFocus(tabIDs[7]) {
			t.Fatal("End should focus last tab")
		}
		r7 := GetScreenRectOf(tabIDs[7])
		if r7.Size[0] <= 0 || r7.Origin[0]+r7.Size[0] > 221 {
			t.Fatalf("End should reveal last tab in 220px strip: rect=%+v", r7)
		}

		// Home jumps back to tab 0.
		runCtrlFrame(win, offscreen, 0, KeyHome, 0, "", view)
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		if !IdHasFocus(tabIDs[0]) {
			t.Fatal("Home should focus tab 0")
		}
		// Left wraps from tab 0 to tab 7.
		runCtrlFrame(win, offscreen, 0, KeyLeft, 0, "", view)
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		if !IdHasFocus(tabIDs[7]) {
			t.Fatal("Left from tab 0 should wrap to last tab")
		}
	})

	// --- 4. VirtualListView KeyboardScroll (vertical + End + horizontal) ---
	t.Run("VirtualListKeyboardScroll", func(t *testing.T) {
		shirei.ResetInputSession()
		listKey := new(int)
		var scrollY, scrollX, maxY f32
		var firstVis, lastVis int
		var listId ContainerId
		view := func() {
			Container(Attrs(FixSize(240, 160)), func() {
				VirtualListViewExt(listKey, VirtualListAttrs{
					ItemCount:          200,
					ItemKey:            func(i int) any { return i },
					ItemHeight:         func(i int, _ f32) f32 { return f32(24 + (i%3)*8) },
					ItemView:           func(i int, _ f32) { Label("Row") },
					ContentWidth:       500,
					KeyboardScroll:     true,
					OutScrollOffset:    &scrollY,
					OutScrollOffsetX:   &scrollX,
					OutMaxScrollOffset: &maxY,
					OutFirstVisible:    &firstVis,
					OutLastVisible:     &lastVis,
				})
				listId = GetLastId()
			})
		}
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)

		// Tab focuses the list.
		runCtrlFrame(win, offscreen, 0, KeyTab, 0, "", view)
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		if !IdHasFocus(listId) {
			t.Fatal("KeyboardScroll VirtualListView should receive focus on Tab")
		}

		// Down scrolls vertically.
		runCtrlFrame(win, offscreen, 0, KeyDown, 0, "", view)
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		if scrollY <= 0 {
			t.Fatalf("Down should scroll vertically: scrollY=%v", scrollY)
		}
		afterDown := scrollY

		// PageDown scrolls further.
		runCtrlFrame(win, offscreen, 0, KeyPageDown, 0, "", view)
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		if scrollY <= afterDown {
			t.Fatalf("PageDown should advance scrollY: before=%v after=%v", afterDown, scrollY)
		}

		// Right scrolls horizontally when ContentWidth overflows.
		runCtrlFrame(win, offscreen, 0, KeyRight, 0, "", view)
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		if scrollX <= 0 {
			t.Fatalf("Right should scroll horizontally: scrollX=%v", scrollX)
		}
		runCtrlFrame(win, offscreen, 0, KeyLeft, 0, "", view)
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		if scrollX != 0 {
			t.Fatalf("Left should return scrollX to 0: scrollX=%v", scrollX)
		}

		// End reaches the bottom (last item visible).
		runCtrlFrame(win, offscreen, 0, KeyEnd, 0, "", view)
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		if lastVis != 199 {
			t.Fatalf("End should reach last row 199: lastVis=%d scrollY=%v maxY=%v", lastVis, scrollY, maxY)
		}

		// Home returns to top.
		runCtrlFrame(win, offscreen, 0, KeyHome, 0, "", view)
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		if scrollY != 0 || firstVis != 0 {
			t.Fatalf("Home should return to top: scrollY=%v firstVis=%d", scrollY, firstVis)
		}
	})

	// --- 5. Selection-less Table supports vertical KeyboardScroll ---
	t.Run("SelectionLessTableKeyboardScroll", func(t *testing.T) {
		shirei.ResetInputSession()
		type row struct{ id int }
		rows := make([]row, 80)
		for i := range rows {
			rows[i] = row{id: i}
		}
		var scrollY f32
		cols := []TableColumn[row]{
			{Label: "ID", Width: 120, Cell: func(r row) { Label("row") }},
		}
		view := func() {
			Container(Attrs(FixSize(240, 160)), func() {
				TableExt("sel-less-tbl", TableAttrs[row]{
					RowHeight:    28,
					ScrollOffset: &scrollY,
				}, cols, rows, func(r row) any { return r.id })
			})
		}
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		// Focus table body via Tab (or click body) and press PageDown.
		runCtrlFrame(win, Vec2{80, 80}, MouseClick, 0, 0, "", view)
		runCtrlFrame(win, Vec2{80, 80}, MouseRelease, 0, 0, "", view)
		runCtrlFrame(win, offscreen, 0, KeyPageDown, 0, "", view)
		runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
		if scrollY <= 0 {
			t.Fatalf("selection-less Table PageDown should scroll vertically: scrollY=%v", scrollY)
		}
	})
}
