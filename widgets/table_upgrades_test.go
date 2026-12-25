package widgets

import (
	"fmt"
	"testing"
	"time"

	"go.hasen.dev/shirei"
	. "go.hasen.dev/shirei"
)

type tableTestRow struct {
	ID   int
	Name string
	Val  int
}

func runTableFrame(winSize Vec2, setup func(*FrameInputData, *InputStateData), view func()) FrameOutputData {
	h := GetHost()
	h.WindowSize = winSize
	h.FrameInput = FrameInputData{}
	if setup != nil {
		setup(&h.FrameInput, &h.Input)
	}
	return RunFrameFn(func() {
		ModAttrs(func(a *AttrSet) { a.Animations = 0 })
		view()
	})
}

func TestTable2DScrollLockAndBottomGutter(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	ResetInputSession()

	scope := new(int)
	rows := make([]*tableTestRow, 30)
	for i := range rows {
		rows[i] = &tableTestRow{ID: i, Name: fmt.Sprintf("row-%02d", i), Val: i * 10}
	}

	var firstRowCol0Id, firstRowCol2Id, lastRowId ContainerId
	var scrollY, scrollXA, scrollXB f32
	ownerX := &scrollXA
	activeRows := rows

	cols := []TableColumn[*tableTestRow]{
		{
			Label: "ColA", AccessName: "col-a", Width: 180,
			Cell: func(r *tableTestRow) {
				if r.ID == 0 {
					firstRowCol0Id = CurrentId()
				}
				Label(r.Name)
			},
		},
		{
			Label: "ColB", AccessName: "col-b", Width: 180,
			Cell: func(r *tableTestRow) { Label("mid") },
		},
		{
			Label: "ColC", AccessName: "col-c", Width: 180,
			Cell: func(r *tableTestRow) {
				if r.ID == 0 {
					firstRowCol2Id = CurrentId()
				}
				Label(fmt.Sprintf("%d", r.Val))
			},
		},
	}

	view := func() {
		ContainerWithKey(scope, Attrs(Viewport, FixSize(320, 200)), func() {
			NextAccessName("wide-table")
			TableExt("wide", TableAttrs[*tableTestRow]{
				RowHeight:     24,
				ScrollOffset:  &scrollY,
				ScrollOffsetX: ownerX,
				OnRow: func(index int, r *tableTestRow) {
					if r.ID == len(rows)-1 {
						lastRowId = CurrentId()
					}
				},
			}, cols, activeRows, func(r *tableTestRow) any { return r.ID })
		})
	}

	win := Vec2{320, 200}
	for range 3 {
		runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
			in.MousePoint = Vec2{-10, -10}
			in.Modifiers = 0
		}, view)
	}

	hdrA, ok := QueryContainer("wide-table col-a")
	if !ok {
		t.Fatal("missing header col-a")
	}
	hdrC, ok := QueryContainer("wide-table col-c")
	if !ok {
		t.Fatal("missing header col-c")
	}
	bodyA0 := GetRenderDataOf(firstRowCol0Id).ResolvedOrigin[0]
	if Absf32(hdrA.Bounds.Origin[0]-bodyA0) > 0.5 {
		t.Fatalf("initial header/body col-a X mismatch: header=%.1f body=%.1f", hdrA.Bounds.Origin[0], bodyA0)
	}
	startHeaderX := hdrA.Bounds.Origin[0]

	// 1. Horizontal wheel over body moves header and body in lockstep on the exact same frame.
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = Vec2{100, 100}
		in.Modifiers = 0
		fi.Scroll = Vec2{60, 0}
	}, view)
	hdrA, _ = QueryContainer("wide-table col-a")
	bodyA1 := GetRenderDataOf(firstRowCol0Id).ResolvedOrigin[0]
	if Absf32(scrollXA-60) > 0.5 {
		t.Fatalf("after body wheel scrollX=%.1f, want 60", scrollXA)
	}
	if Absf32(hdrA.Bounds.Origin[0]-(startHeaderX-60)) > 0.5 {
		t.Fatalf("header did not sync on same frame: got %.1f want %.1f", hdrA.Bounds.Origin[0], startHeaderX-60)
	}
	if Absf32(hdrA.Bounds.Origin[0]-bodyA1) > 0.5 {
		t.Fatalf("header/body desync after body wheel: header=%.1f body=%.1f", hdrA.Bounds.Origin[0], bodyA1)
	}

	// 2. Shift+Wheel while hovering header forwards horizontal scroll and syncs on the same frame.
	// First hover header so ui.hoverList reflects header position.
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
		in.MousePoint = Vec2{100, 15}
		in.Modifiers = 0
	}, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = Vec2{100, 15}
		in.Modifiers = ModShift
		fi.Scroll = Vec2{0, 40}
	}, view)
	hdrA, _ = QueryContainer("wide-table col-a")
	bodyA2 := GetRenderDataOf(firstRowCol0Id).ResolvedOrigin[0]
	if Absf32(scrollXA-100) > 0.5 {
		t.Fatalf("after header Shift+Wheel scrollX=%.1f, want 100", scrollXA)
	}
	if Absf32(hdrA.Bounds.Origin[0]-bodyA2) > 0.5 {
		t.Fatalf("header/body desync after header Shift+Wheel: header=%.1f body=%.1f", hdrA.Bounds.Origin[0], bodyA2)
	}

	// 3. Horizontal scrollbar drag moves header and body in lockstep on the exact same frame.
	// Bottom horizontal track sits at y ∈ [188..200]; click inside thumb area (left half) and drag right.
	barY := f32(194)
	dragStartX := f32(80)
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
		in.MousePoint = Vec2{dragStartX, barY}
		in.Modifiers = 0
		in.MouseButton = MousePrimary
	}, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = Vec2{dragStartX, barY}
		in.MouseButton = MousePrimary
		fi.Mouse = MouseClick
	}, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = Vec2{dragStartX + 40, barY}
		in.MouseButton = MousePrimary
		fi.Motion = Vec2{40, 0}
	}, view)
	hdrC, _ = QueryContainer("wide-table col-c")
	bodyC := GetRenderDataOf(firstRowCol2Id).ResolvedOrigin[0]
	if scrollXA <= 100.5 {
		t.Fatalf("horizontal scrollbar drag did not advance scrollX (got %.1f)", scrollXA)
	}
	if Absf32(hdrC.Bounds.Origin[0]-bodyC) > 0.5 {
		t.Fatalf("header/body desync during horizontal scrollbar drag: header=%.1f body=%.1f", hdrC.Bounds.Origin[0], bodyC)
	}
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = Vec2{dragStartX + 40, barY}
		in.MouseButton = MousePrimary
		fi.Mouse = MouseRelease
	}, view)

	// 4. Bottom gutter keeps the last row completely above the floating horizontal scrollbar.
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
		in.MousePoint = Vec2{100, 100}
	}, view)
	for range 3 {
		runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
			in.MousePoint = Vec2{100, 100}
			fi.Scroll = Vec2{0, 2000}
		}, view)
	}
	if lastRowId == nil {
		t.Fatal("last row was not rendered at max vertical scroll")
	}
	lastRect := GetScreenRectOf(lastRowId)
	lastBottom := lastRect.Origin[1] + lastRect.Size[1]
	wantMaxBottom := win[1] - SCROLLBAR_WIDTH + 0.5
	if lastBottom > wantMaxBottom {
		t.Fatalf("last row bottom %.1f overlaps horizontal scrollbar (must be <= %.1f)", lastBottom, wantMaxBottom)
	}

	// 5. ScrollOffsetX pointer-owner switch saves/restores independently.
	savedXA := scrollXA
	ownerX = &scrollXB
	for range 4 {
		runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
			in.MousePoint = Vec2{-10, -10}
		}, view)
	}
	if Absf32(scrollXB) > 0.5 {
		t.Fatalf("owner B scrollX should start at 0, got %.1f", scrollXB)
	}
	ownerX = &scrollXA
	for range 4 {
		runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
			in.MousePoint = Vec2{-10, -10}
		}, view)
	}
	if Absf32(scrollXA-savedXA) > 0.5 {
		t.Fatalf("owner A scrollX did not restore: got %.1f want %.1f", scrollXA, savedXA)
	}

	// 6. Empty (0-row filtered) table still preserves horizontal header scrolling.
	activeRows = nil
	scrollXB = 0
	ownerX = &scrollXB
	for range 3 {
		runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
			in.MousePoint = Vec2{100, 15}
		}, view)
	}
	hdrBefore, _ := QueryContainer("wide-table col-a")
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = Vec2{100, 15}
		fi.Scroll = Vec2{75, 0}
	}, view)
	hdrAfter, _ := QueryContainer("wide-table col-a")
	if Absf32(scrollXB-75) > 0.5 || Absf32(hdrAfter.Bounds.Origin[0]-(hdrBefore.Bounds.Origin[0]-75)) > 0.5 {
		t.Fatalf("0-row table header did not scroll: scrollX=%.1f hdrBefore=%.1f hdrAfter=%.1f",
			scrollXB, hdrBefore.Bounds.Origin[0], hdrAfter.Bounds.Origin[0])
	}
}

func TestTableColumnResizeDragAutoFitAndKeyboard(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	ResetInputSession()

	scope := new(int)
	rows := []*tableTestRow{
		{ID: 1, Name: "short", Val: 10},
		{ID: 2, Name: "a-much-longer-name-for-double-click-autofit", Val: 20},
	}

	var colWidths []f32
	sortState := TableSortState{Column: 0, Desc: false}
	mounted := true
	var col0CellId ContainerId

	cols := []TableColumn[*tableTestRow]{
		{
			Label: "Name", AccessName: "name",
			MinWidth: 60, MaxWidth: 320, Resizable: true,
			Cell: func(r *tableTestRow) {
				if r.ID == 1 {
					col0CellId = CurrentId()
				}
				Label(r.Name)
			},
			Less: func(a, b *tableTestRow) bool { return a.Name < b.Name },
		},
		{
			Label: "Val", AccessName: "val",
			Width: 100, MinWidth: 50, MaxWidth: 200, Resizable: true,
			Cell: func(r *tableTestRow) { Label(fmt.Sprintf("%d", r.Val)) },
			Less: func(a, b *tableTestRow) bool { return a.Val < b.Val },
		},
	}

	view := func() {
		ContainerWithKey(scope, Attrs(Viewport, FixSize(420, 200)), func() {
			if mounted {
				NextAccessName("res-table")
				TableExt("res", TableAttrs[*tableTestRow]{
					RowHeight:    24,
					SortState:    &sortState,
					ColumnWidths: &colWidths,
				}, cols, rows, func(r *tableTestRow) any { return r.ID })
			} else {
				Label("unmounted")
			}
		})
	}

	win := Vec2{420, 200}
	for range 3 {
		runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
			in.MousePoint = Vec2{-10, -10}
		}, view)
	}

	h0, ok := QueryContainer("res-table name-resize")
	if !ok {
		t.Fatal("missing resize handle access node name-resize")
	}
	if h0.Role != "slider" {
		t.Fatalf("resize handle role = %q, want slider", h0.Role)
	}
	handleCenter := Vec2{h0.Rect.Origin[0] + h0.Rect.Size[0]/2, h0.Rect.Origin[1] + h0.Rect.Size[1]/2}

	// Hovering resize handle requests CursorEWResize.
	out := runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
		in.MousePoint = handleCenter
	}, view)
	if out.Cursor != CursorEWResize {
		t.Fatalf("hover resize handle cursor = %v, want CursorEWResize", out.Cursor)
	}

	// Plain click+release without movement does NOT pin flex column and does NOT sort.
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = handleCenter
		in.MouseButton = MousePrimary
		fi.Mouse = MouseClick
	}, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = handleCenter
		in.MouseButton = MousePrimary
		fi.Mouse = MouseRelease
	}, view)
	if len(colWidths) >= 1 && colWidths[0] != 0 {
		t.Fatalf("plain click without movement should not pin flex column, got %.1f", colWidths[0])
	}
	if sortState.Column != 0 || sortState.Desc != false {
		t.Fatalf("click on resize handle triggered sort: %+v", sortState)
	}

	// Drag col 1 (fixed 100px, [50..200]) right by +50 -> 150, then far right -> clamped 200,
	// then far left -> clamped 50, while cursor stays CursorEWResize off-handle and release doesn't sort.
	h1, ok := QueryContainer("res-table val-resize")
	if !ok {
		t.Fatal("missing val-resize handle")
	}
	h1Center := Vec2{h1.Rect.Origin[0] + h1.Rect.Size[0]/2, h1.Rect.Origin[1] + h1.Rect.Size[1]/2}
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
		in.MousePoint = h1Center
	}, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = h1Center
		in.MouseButton = MousePrimary
		fi.Mouse = MouseClick
	}, view)
	out = runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
		in.MousePoint = Vec2{h1Center[0] + 50, 120} // moved off header into body
		in.MouseButton = MousePrimary
	}, view)
	if out.Cursor != CursorEWResize {
		t.Fatalf("drag off-handle cursor = %v, want CursorEWResize", out.Cursor)
	}
	if Absf32(colWidths[1]-150) > 0.5 {
		t.Fatalf("drag +50 on 100px col: got %.1f, want 150", colWidths[1])
	}
	// Clamp at MaxWidth = 200
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
		in.MousePoint = Vec2{h1Center[0] + 400, 120}
		in.MouseButton = MousePrimary
	}, view)
	if Absf32(colWidths[1]-200) > 0.5 {
		t.Fatalf("drag past MaxWidth: got %.1f, want 200", colWidths[1])
	}
	// Clamp at MinWidth = 50
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
		in.MousePoint = Vec2{h1Center[0] - 400, 120}
		in.MouseButton = MousePrimary
	}, view)
	if Absf32(colWidths[1]-50) > 0.5 {
		t.Fatalf("drag past MinWidth: got %.1f, want 50", colWidths[1])
	}
	// Release over column 0 header must NOT sort
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = Vec2{40, 15}
		in.MouseButton = MousePrimary
		fi.Mouse = MouseRelease
	}, view)
	if sortState.Column != 0 || sortState.Desc != false {
		t.Fatalf("releasing resize drag over header triggered sort: %+v", sortState)
	}

	// Double-click col 0 handle auto-fits to the long cell string.
	// First narrow col 0 explicitly via ColumnWidths so auto-fit visibly grows it.
	colWidths[0] = 70
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
		in.MousePoint = Vec2{-10, -10}
	}, view)
	h0, _ = QueryContainer("res-table name-resize")
	h0Center := Vec2{h0.Rect.Origin[0] + h0.Rect.Size[0]/2, h0.Rect.Origin[1] + h0.Rect.Size[1]/2}
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
		in.MousePoint = h0Center
	}, view)
	// Ensure fresh click streak (advance past any earlier click time).
	time.Sleep(5 * time.Millisecond)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = h0Center
		in.MouseButton = MousePrimary
		fi.Mouse = MouseClick
	}, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = h0Center
		in.MouseButton = MousePrimary
		fi.Mouse = MouseRelease
	}, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = h0Center
		in.MouseButton = MousePrimary
		fi.Mouse = MouseClick
	}, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = h0Center
		in.MouseButton = MousePrimary
		fi.Mouse = MouseRelease
	}, view)
	if colWidths[0] <= 150 || colWidths[0] > 320 {
		t.Fatalf("double-click auto-fit width = %.1f, expected > 150 and <= 320", colWidths[0])
	}
	fittedW := colWidths[0]
	if cellW := GetScreenRectOf(col0CellId).Size[0]; Absf32(cellW-fittedW) > 1 {
		t.Fatalf("body cell width %.1f does not match fitted width %.1f", cellW, fittedW)
	}

	// Caller-owned ColumnWidths persists across unmount and remount.
	mounted = false
	for range 3 {
		runTableFrame(win, nil, view)
	}
	mounted = true
	for range 3 {
		runTableFrame(win, nil, view)
	}
	if Absf32(colWidths[0]-fittedW) > 0.5 || Absf32(colWidths[1]-50) > 0.5 {
		t.Fatalf("ColumnWidths did not persist across remount: %v", colWidths)
	}

	// Keyboard resize & Accessibility Increment/Decrement on divider handle.
	h1, _ = QueryContainer("res-table val-resize")
	FocusImmediateOn(h1.Container)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.Modifiers = 0
		fi.Key = KeyRight
	}, view)
	if Absf32(colWidths[1]-60) > 0.5 {
		t.Fatalf("KeyRight on handle: got %.1f want 60", colWidths[1])
	}
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.Modifiers = ModShift
		fi.Key = KeyRight
	}, view)
	if Absf32(colWidths[1]-62) > 0.5 {
		t.Fatalf("Shift+KeyRight on handle: got %.1f want 62", colWidths[1])
	}
	h1, _ = QueryContainer("res-table val-resize")
	runTableFrame(win, func(fi *FrameInputData, _ *InputStateData) {
		fi.AccessAction = AccessAction{ID: h1.ID, Kind: AccessIncrement}
	}, view)
	if Absf32(colWidths[1]-72) > 0.5 {
		t.Fatalf("AccessIncrement on handle: got %.1f want 72", colWidths[1])
	}
	runTableFrame(win, func(fi *FrameInputData, _ *InputStateData) {
		fi.AccessAction = AccessAction{ID: h1.ID, Kind: AccessSetValue, Value: 130}
	}, view)
	if Absf32(colWidths[1]-130) > 0.5 {
		t.Fatalf("AccessSetValue on handle: got %.1f want 130", colWidths[1])
	}
}

func TestTableRowSelectionAndOnRowComposition(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	ResetInputSession()

	scope := new(int)
	rows := []*tableTestRow{
		{ID: 1, Name: "delta", Val: 40},
		{ID: 2, Name: "alpha", Val: 10},
		{ID: 3, Name: "charlie", Val: 30},
		{ID: 4, Name: "bravo", Val: 20},
	}

	sel := TableSelection{Multi: false}
	sortState := TableSortState{Column: 1, Desc: true} // display order: delta(40), charlie(30), bravo(20), alpha(10)
	rowIds := map[int]ContainerId{}
	pinBtnIds := map[int]ContainerId{}
	pinClicks := 0
	var rightClickObservedCount int
	var rightClickObservedSelected bool
	var rightClickRowActive bool
	var lastActivated *tableTestRow
	var lastActivatedOk bool

	cols := []TableColumn[*tableTestRow]{
		{
			Label: "Name",
			Cell: func(r *tableTestRow) {
				Container(Attrs(Row, Gap(6), CrossMid), func() {
					Container(Attrs(FixSize(16, 16)), func() {
						pinBtnIds[r.ID] = CurrentId()
						if PressAction() {
							pinClicks++
						}
					})
					Label(r.Name)
				})
			},
			Less: func(a, b *tableTestRow) bool { return a.Name < b.Name },
		},
		{
			Label: "Val", Width: 80, DefaultDesc: true,
			Cell: func(r *tableTestRow) { Label(fmt.Sprintf("%d", r.Val)) },
			Less: func(a, b *tableTestRow) bool { return a.Val < b.Val },
		},
	}

	view := func() {
		ContainerWithKey(scope, Attrs(Viewport, FixSize(360, 220)), func() {
			lastActivated, lastActivatedOk = TableExt("sel-table", TableAttrs[*tableTestRow]{
				RowHeight: 28,
				SortState: &sortState,
				Selection: &sel,
				OnRow: func(index int, r *tableTestRow) {
					rowIds[r.ID] = CurrentId()
					if IsHovered() && GetFrameInput().Mouse.Has(MouseClick) && GetInputState().MouseButton == MouseSecondary {
						rightClickObservedCount = sel.Count()
						rightClickObservedSelected = sel.IsSelected(r.ID)
						rightClickRowActive = IsActive()
					}
				},
			}, cols, rows, func(r *tableTestRow) any { return r.ID })
		})
	}

	win := Vec2{360, 220}
	for range 3 {
		runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
			in.MousePoint = Vec2{-10, -10}
		}, view)
	}

	rowClickPoint := func(id int) Vec2 {
		r := GetScreenRectOf(rowIds[id])
		return Vec2{r.Origin[0] + r.Size[0] - 30, r.Origin[1] + r.Size[1]/2}
	}
	clickRow := func(id int, mods Modifiers) {
		pt := rowClickPoint(id)
		runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
			in.MousePoint = pt
			in.Modifiers = mods
			in.MouseButton = MousePrimary
		}, view)
		runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
			in.MousePoint = pt
			in.Modifiers = mods
			in.MouseButton = MousePrimary
			fi.Mouse = MouseClick
		}, view)
		runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
			in.MousePoint = pt
			in.Modifiers = mods
			in.MouseButton = MousePrimary
			fi.Mouse = MouseRelease
		}, view)
	}

	// Single-select: click selects row 1 (delta).
	clickRow(1, 0)
	if !sel.IsSelected(1) || sel.Count() != 1 || !sel.Changed {
		t.Fatalf("single click row 1: active=%v count=%d changed=%v", sel.Active, sel.Count(), sel.Changed)
	}
	// Idle frame clears Changed & Activated.
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
		in.MousePoint = Vec2{-10, -10}
		in.Modifiers = 0
	}, view)
	if sel.Changed || sel.Activated {
		t.Fatalf("idle frame did not clear Changed/Activated: %+v", sel)
	}
	// PrimaryMod+click on active row clears single selection.
	clickRow(1, PrimaryMod())
	if sel.Count() != 0 || sel.Active != nil {
		t.Fatalf("PrimaryMod+click should clear single selection: %+v", sel)
	}

	// Double-click activates row 3 (charlie) and returns (row, true).
	pt3 := rowClickPoint(3)
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) { in.MousePoint = pt3; in.Modifiers = 0 }, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) { in.MousePoint = pt3; in.MouseButton = MousePrimary; fi.Mouse = MouseClick }, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) { in.MousePoint = pt3; in.MouseButton = MousePrimary; fi.Mouse = MouseRelease }, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) { in.MousePoint = pt3; in.MouseButton = MousePrimary; fi.Mouse = MouseClick }, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) { in.MousePoint = pt3; in.MouseButton = MousePrimary; fi.Mouse = MouseRelease }, view)
	if !lastActivatedOk || lastActivated == nil || lastActivated.ID != 3 || !sel.Activated {
		t.Fatalf("double-click activation failed: ok=%v row=%+v sel.Activated=%v", lastActivatedOk, lastActivated, sel.Activated)
	}

	// Switch to Multi-select.
	sel = TableSelection{Multi: true}
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) { in.MousePoint = Vec2{-10, -10} }, view)

	// Displayed sorted order is [1(delta), 3(charlie), 4(bravo), 2(alpha)].
	// Click row 1 (index 0), Shift+click row 4 (index 2) -> selects {1, 3, 4}, NOT 2!
	clickRow(1, 0)
	clickRow(4, ModShift)
	if !sel.IsSelected(1) || !sel.IsSelected(3) || !sel.IsSelected(4) || sel.IsSelected(2) {
		t.Fatalf("Shift+click range should follow displayed sorted order {1,3,4}: %+v", sel.Selected)
	}
	if sel.Anchor != 1 || sel.Active != 4 {
		t.Fatalf("Shift+click anchor/active = %v/%v, want 1/4", sel.Anchor, sel.Active)
	}

	// PrimaryMod+click toggles row 3 off while keeping {1, 4}.
	clickRow(3, PrimaryMod())
	if sel.IsSelected(3) || !sel.IsSelected(1) || !sel.IsSelected(4) || sel.Count() != 2 {
		t.Fatalf("PrimaryMod+click toggle off failed: %+v", sel.Selected)
	}

	// Secondary click on ALREADY selected row 4 preserves multi-selection {1, 4},
	// runs before OnRow, and does NOT capture ui.active.
	pt4 := rowClickPoint(4)
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) { in.MousePoint = pt4; in.Modifiers = 0 }, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = pt4
		in.MouseButton = MouseSecondary
		fi.Mouse = MouseClick
	}, view)
	if rightClickObservedCount != 2 || !rightClickObservedSelected || rightClickRowActive {
		t.Fatalf("right-click on selected row: count=%d selected=%v active=%v (want 2, true, false)",
			rightClickObservedCount, rightClickObservedSelected, rightClickRowActive)
	}

	// Secondary click on UNSELECTED row 2 single-selects row 2 BEFORE OnRow runs, without capturing ui.active.
	pt2 := rowClickPoint(2)
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) { in.MousePoint = pt2; in.Modifiers = 0 }, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = pt2
		in.MouseButton = MouseSecondary
		fi.Mouse = MouseClick
	}, view)
	if rightClickObservedCount != 1 || !rightClickObservedSelected || rightClickRowActive || !sel.IsSelected(2) {
		t.Fatalf("right-click on unselected row: count=%d selected=%v active=%v sel=%+v",
			rightClickObservedCount, rightClickObservedSelected, rightClickRowActive, sel.Selected)
	}

	// Clicking an inline button inside col.Cell(row) fires the button and does NOT change row selection.
	pinRect := GetScreenRectOf(pinBtnIds[1])
	pinPt := Vec2{pinRect.Origin[0] + pinRect.Size[0]/2, pinRect.Origin[1] + pinRect.Size[1]/2}
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) { in.MousePoint = pinPt; in.Modifiers = 0 }, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = pinPt
		in.MouseButton = MousePrimary
		fi.Mouse = MouseClick
	}, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = pinPt
		in.MouseButton = MousePrimary
		fi.Mouse = MouseRelease
	}, view)
	if pinClicks != 1 {
		t.Fatalf("inline cell button clicks = %d, want 1", pinClicks)
	}
	if !sel.IsSelected(2) || sel.IsSelected(1) || sel.Count() != 1 {
		t.Fatalf("inline cell button click misfired row selection: %+v", sel.Selected)
	}
}

func TestTableKeyboardNav100kRowsAndAccessibility(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	ResetInputSession()

	scope := new(int)
	const totalRows = 100_000
	rows := make([]int, totalRows)
	for i := range rows {
		rows[i] = i
	}

	sel := TableSelection{Multi: true}
	var scrollY, scrollX f32
	var activated int
	var activatedOk bool

	cols := []TableColumn[int]{
		{
			Label: "Index", Width: 260,
			Cell: func(n int) { Label(fmt.Sprintf("item-%d", n)) },
		},
		{
			Label: "Extra", Width: 260,
			Cell: func(n int) { Label("col2") },
		},
	}

	view := func() {
		ContainerWithKey(scope, Attrs(Viewport, FixSize(340, 210)), func() {
			NextAccessName("big-table")
			activated, activatedOk = TableExt("big", TableAttrs[int]{
				RowHeight:     24,
				ScrollOffset:  &scrollY,
				ScrollOffsetX: &scrollX,
				Selection:     &sel,
				OnRow: func(_ int, n int) {
					NextAccessName(fmt.Sprintf("r%d", n))
					AssignAccess()
				},
			}, cols, rows, func(n int) any { return n })
		})
	}

	win := Vec2{340, 210}
	for range 3 {
		runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
			in.MousePoint = Vec2{-10, -10}
		}, view)
	}

	// Verify table and row accessibility roles.
	tblNode, ok := QueryContainer("big-table")
	if !ok || tblNode.Role != "table" {
		t.Fatalf("table access node: ok=%v role=%q", ok, tblNode.Role)
	}
	r0, ok := QueryContainer("big-table r0")
	if !ok || r0.Role != "row" || r0.Selected {
		t.Fatalf("row 0 access node: ok=%v role=%q selected=%v", ok, r0.Role, r0.Selected)
	}

	// AccessPress on row 0 selects it and focuses body.
	runTableFrame(win, func(fi *FrameInputData, _ *InputStateData) {
		fi.AccessAction = AccessAction{ID: r0.ID, Kind: AccessPress}
	}, view)
	if !sel.IsSelected(0) {
		t.Fatalf("AccessPress did not select row 0: %+v", sel)
	}
	r0, _ = QueryContainer("big-table r0")
	if !r0.Selected {
		t.Fatalf("selected row 0 should expose Selected=true in AccessNode")
	}

	// Keyboard nav: Down -> row 1, Shift+Down -> {1, 2}, Enter activates row 2.
	sendKey := func(k KeyCode, mods Modifiers) FrameOutputData {
		return runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
			in.Modifiers = mods
			fi.Key = k
		}, view)
	}
	sendKey(KeyDown, 0)
	if sel.Active != 1 || sel.Count() != 1 {
		t.Fatalf("KeyDown: active=%v count=%d, want 1/1", sel.Active, sel.Count())
	}
	sendKey(KeyDown, ModShift)
	if sel.Active != 2 || !sel.IsSelected(1) || !sel.IsSelected(2) || sel.Count() != 2 {
		t.Fatalf("Shift+KeyDown: active=%v sel=%+v", sel.Active, sel.Selected)
	}
	sendKey(KeyEnter, 0)
	if !activatedOk || activated != 2 || !sel.Activated {
		t.Fatalf("KeyEnter activation failed: ok=%v activated=%d sel.Activated=%v", activatedOk, activated, sel.Activated)
	}

	// KeyEnd jumps to row 99,999 in O(1) and brings it into view.
	t0 := time.Now()
	sendKey(KeyEnd, 0)
	runTableFrame(win, nil, view) // settle frame for VirtualList paint
	elapsed := time.Since(t0)
	if sel.Active != totalRows-1 {
		t.Fatalf("KeyEnd active=%v, want %d", sel.Active, totalRows-1)
	}
	if elapsed > 200*time.Millisecond {
		t.Fatalf("KeyEnd on 100k rows took too long: %v", elapsed)
	}
	rLast, ok := QueryContainer(fmt.Sprintf("big-table r%d", totalRows-1))
	if !ok || !rLast.Selected {
		t.Fatalf("row 99999 not rendered/selected after KeyEnd: ok=%v selected=%v scrollY=%.1f", ok, rLast.Selected, scrollY)
	}

	// KeyHome jumps back to row 0.
	sendKey(KeyHome, 0)
	runTableFrame(win, nil, view)
	if sel.Active != 0 || scrollY > 1 {
		t.Fatalf("KeyHome: active=%v scrollY=%.1f", sel.Active, scrollY)
	}

	// KeyPageDown advances by visible page rows.
	sendKey(KeyPageDown, 0)
	if activeIdx, ok := sel.Active.(int); !ok || activeIdx < 4 {
		t.Fatalf("KeyPageDown did not advance by a page: active=%v", sel.Active)
	}

	// KeyRight / KeyLeft scroll horizontally when overflowing.
	sendKey(KeyRight, 0)
	if scrollX < 40 {
		t.Fatalf("KeyRight did not scroll horizontally: scrollX=%.1f", scrollX)
	}
	prevX := scrollX
	sendKey(KeyLeft, 0)
	if scrollX >= prevX {
		t.Fatalf("KeyLeft did not scroll back: prev=%.1f now=%.1f", prevX, scrollX)
	}

	// Idle frame stability: two consecutive idle frames produce identical SurfacesHash.
	out1 := runTableFrame(win, nil, view)
	out2 := runTableFrame(win, nil, view)
	if out1.SurfacesHash != out2.SurfacesHash {
		t.Fatalf("idle frames produced different SurfacesHash: %x vs %x", out1.SurfacesHash, out2.SurfacesHash)
	}
}
