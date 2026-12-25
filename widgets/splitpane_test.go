package widgets

import (
	"math"
	"testing"

	"go.hasen.dev/shirei"
	. "go.hasen.dev/shirei"
)

func TestSplitPaneDragClampNarrowPreservationAndDoubleClickReset(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	win := Vec2{601, 400} // usable = 600 with 1px divider
	ratio := f32(0.5)
	var pane1Id, pane2Id ContainerId

	view := func() {
		ContainerWithKey(t.Name(), Attrs(Expand, Grow(1)), func() {
			SplitPaneExt(&ratio, SplitPaneAttrs{
				DefaultRatio: 0.4,
				MinFirst:     120,
				MinSecond:    150,
				DividerSize:  1,
				SashSize:     8,
			}, func() {
				pane1Id = CurrentId()
				Label("Left")
			}, func() {
				pane2Id = CurrentId()
				Label("Right")
			})
		})
	}

	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	r1 := GetResolvedRectOf(pane1Id)
	r2 := GetResolvedRectOf(pane2Id)
	if abs32(r1.Size[0]-300) > 1 || abs32(r2.Size[0]-300) > 1 {
		t.Fatalf("initial split widths = %.1f / %.1f, want 300 / 300", r1.Size[0], r2.Size[0])
	}

	// Hover over sash center (x=300.5, y=200) -> CursorEWResize.
	sashPt := Vec2{300.5, 200}
	out := runCtrlFrame(win, sashPt, 0, 0, 0, "", view)
	if out.Cursor != CursorEWResize {
		t.Fatalf("sash hover cursor = %v, want CursorEWResize", out.Cursor)
	}

	// Drag left past MinFirst (120) to x=40 -> clamped at 120, cursor stays locked off-sash.
	runCtrlFrame(win, sashPt, MouseClick, 0, 0, "", view)
	out = runCtrlFrame(win, Vec2{40, 200}, 0, 0, 0, "", view)
	if out.Cursor != CursorEWResize {
		t.Fatalf("drag off-sash cursor = %v, want CursorEWResize", out.Cursor)
	}
	if abs32(GetResolvedRectOf(pane1Id).Size[0]-120) > 1 {
		t.Fatalf("clamped pane1 width = %.1f, want 120", GetResolvedRectOf(pane1Id).Size[0])
	}

	// Drag back right to x=240.5 -> must track cursor 1:1 without drift from overshoot!
	runCtrlFrame(win, Vec2{240.5, 200}, 0, 0, 0, "", view)
	if abs32(GetResolvedRectOf(pane1Id).Size[0]-240) > 1 {
		t.Fatalf("post-overshoot drag pane1 width = %.1f, want 240", GetResolvedRectOf(pane1Id).Size[0])
	}

	// Drag right past MinSecond (maxFirst = 600 - 150 = 450) to x=580 -> clamped at 450.
	runCtrlFrame(win, Vec2{580, 200}, 0, 0, 0, "", view)
	if abs32(GetResolvedRectOf(pane1Id).Size[0]-450) > 1 || abs32(GetResolvedRectOf(pane2Id).Size[0]-150) > 1 {
		t.Fatalf("clamped right panes = %.1f / %.1f, want 450 / 150", GetResolvedRectOf(pane1Id).Size[0], GetResolvedRectOf(pane2Id).Size[0])
	}
	// Release mouse at x=450 -> ratio should be 450/600 = 0.75.
	runCtrlFrame(win, Vec2{580, 200}, MouseRelease, 0, 0, "", view)
	savedRatio := ratio
	if abs32(savedRatio-0.75) > 0.01 {
		t.Fatalf("savedRatio = %.4f, want 0.75", savedRatio)
	}

	// Shrink window narrower than MinFirst+MinSecond (270): e.g. width=181 (usable=180).
	// Neither pane may go negative or overflow, AND *ratio must NOT be mutated!
	narrowWin := Vec2{181, 400}
	runCtrlFrame(narrowWin, offscreen, 0, 0, 0, "", view)
	nr1 := GetResolvedRectOf(pane1Id).Size[0]
	nr2 := GetResolvedRectOf(pane2Id).Size[0]
	if nr1 < 0 || nr2 < 0 || abs32((nr1+nr2)-180) > 1 {
		t.Fatalf("narrow window panes = %.1f + %.1f, want non-negative summing to 180", nr1, nr2)
	}
	if ratio != savedRatio {
		t.Fatalf("narrow window mutated *ratio from %.4f to %.4f", savedRatio, ratio)
	}

	// Re-expand window -> user's saved ratio (0.75 -> 450px) is restored!
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if abs32(GetResolvedRectOf(pane1Id).Size[0]-450) > 1 {
		t.Fatalf("re-expanded pane1 width = %.1f, want 450", GetResolvedRectOf(pane1Id).Size[0])
	}

	// Double-click sash at x=450.5 -> resets ratio to DefaultRatio (0.4 -> 240px).
	dblPt := Vec2{450.5, 200}
	runCtrlFrame(win, dblPt, 0, 0, 0, "", view)
	runCtrlFrame(win, dblPt, MouseClick, 0, 0, "", view)
	runCtrlFrame(win, dblPt, MouseRelease, 0, 0, "", view)
	runCtrlFrame(win, dblPt, MouseClick, 0, 0, "", view)
	runCtrlFrame(win, dblPt, MouseRelease, 0, 0, "", view)
	if abs32(ratio-0.4) > 0.01 || abs32(GetResolvedRectOf(pane1Id).Size[0]-240) > 1 {
		t.Fatalf("double-click reset: ratio=%.4f pane1=%.1f, want 0.4 / 240", ratio, GetResolvedRectOf(pane1Id).Size[0])
	}
}

func TestSplitPaneNestedVerticalKeyboardAndAccessActions(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	win := Vec2{801, 601}
	hRatio := f32(0.25)
	vRatio := f32(0.5)
	var leftId, topId, bottomId, tableWrapId ContainerId
	doc := &TextDocument{}
	doc.SetText("line 1\nline 2\nline 3")
	rows := []string{"alpha", "beta", "gamma"}

	view := func() {
		ContainerWithKey(t.Name(), Attrs(Expand, Grow(1)), func() {
			SplitPaneExt(&hRatio, SplitPaneAttrs{MinFirst: 100, MinSecond: 200}, func() {
				leftId = CurrentId()
				Label("Sidebar")
			}, func() {
				SplitPaneExt(&vRatio, SplitPaneAttrs{Vertical: true, MinFirst: 100, MinSecond: 100}, func() {
					topId = CurrentId()
					tableWrapId = Container(Attrs(Expand, Grow(1), Clip), func() {
						Table(nil, 28, []TableColumn[string]{
							{Label: "Name", Width: 120, Cell: func(s string) { Label(s) }},
						}, rows, func(s string) any { return s }, 1)
					})
				}, func() {
					bottomId = CurrentId()
					TextEditor(doc)
				})
			})
		})
	}

	// Frame 1 settles outer SplitPane; Frame 2 settles inner nested SplitPane.
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	out := runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	lr := GetResolvedRectOf(leftId)
	tr := GetResolvedRectOf(topId)
	br := GetResolvedRectOf(bottomId)
	twr := GetResolvedRectOf(tableWrapId)
	if abs32(lr.Size[0]-200) > 1 || abs32(tr.Size[0]-600) > 1 || abs32(tr.Size[1]-300) > 1 || abs32(br.Size[1]-300) > 1 {
		t.Fatalf("nested split rects: left=%+v top=%+v bottom=%+v", lr.Size, tr.Size, br.Size)
	}
	if twr.Size[0] < 590 || twr.Size[1] < 290 {
		t.Fatalf("inner table wrapper collapsed: size=%+v", twr.Size)
	}

	// Hover vertical sash -> CursorNSResize.
	vSashPt := Vec2{500, 300.5}
	out = runCtrlFrame(win, vSashPt, 0, 0, 0, "", view)
	if out.Cursor != CursorNSResize {
		t.Fatalf("vertical sash hover cursor = %v, want CursorNSResize", out.Cursor)
	}

	// Find slider access nodes for horizontal and vertical sashes.
	var sliders []AccessNode
	for _, n := range out.Access {
		if n.Role == "slider" {
			sliders = append(sliders, n)
		}
	}
	if len(sliders) != 2 {
		t.Fatalf("expected 2 slider access nodes for nested SplitPanes, got %d", len(sliders))
	}
	hSlider := sliders[0]
	vSlider := sliders[1]

	// Focus horizontal sash via AccessFocus, then nudge with Right (+16px), Shift+Left (-4px), Home, End.
	shirei.GetFrameInput().AccessAction = AccessAction{ID: hSlider.ID, Kind: AccessFocus}
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	runCtrlFrame(win, offscreen, 0, KeyRight, 0, "", view)
	if abs32(GetResolvedRectOf(leftId).Size[0]-216) > 1 {
		t.Fatalf("KeyRight: left width = %.1f, want 216", GetResolvedRectOf(leftId).Size[0])
	}
	runCtrlFrame(win, offscreen, 0, KeyLeft, ModShift, "", view)
	if abs32(GetResolvedRectOf(leftId).Size[0]-212) > 1 {
		t.Fatalf("Shift+KeyLeft: left width = %.1f, want 212", GetResolvedRectOf(leftId).Size[0])
	}
	runCtrlFrame(win, offscreen, 0, KeyHome, 0, "", view)
	if abs32(GetResolvedRectOf(leftId).Size[0]-100) > 1 {
		t.Fatalf("KeyHome: left width = %.1f, want 100", GetResolvedRectOf(leftId).Size[0])
	}
	runCtrlFrame(win, offscreen, 0, KeyEnd, 0, "", view)
	if abs32(GetResolvedRectOf(leftId).Size[0]-600) > 1 {
		t.Fatalf("KeyEnd: left width = %.1f, want 600", GetResolvedRectOf(leftId).Size[0])
	}

	// Vertical sash: AccessIncrement (+2%) and AccessSetValue (0.35).
	prevV := vRatio
	shirei.GetFrameInput().AccessAction = AccessAction{ID: vSlider.ID, Kind: AccessIncrement}
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if math.Abs(float64(vRatio-(prevV+0.02))) > 0.005 {
		t.Fatalf("AccessIncrement on vertical sash: vRatio=%.4f, want %.4f", vRatio, prevV+0.02)
	}
	shirei.GetFrameInput().AccessAction = AccessAction{ID: vSlider.ID, Kind: AccessSetValue, Value: 0.35}
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if abs32(vRatio-0.35) > 0.005 {
		t.Fatalf("AccessSetValue on vertical sash: vRatio=%.4f, want 0.35", vRatio)
	}
}
