package widgets

import (
	"testing"

	"go.hasen.dev/shirei"

	. "go.hasen.dev/shirei"
)

func findMenuItems(nodes []AccessNode) []string {
	var out []string
	for _, n := range nodes {
		if n.Role == "menuitem" {
			out = append(out, n.Label)
		}
	}
	return out
}

// TestContextMenuNestedPrecedenceAndEdgeFlip verifies cursor-anchored right-click
// opening, primary-click isolation (Button/PressAction don't fire on right-click),
// innermost-hovered precedence regardless of build order, and edge flip-left /
// flip-above placement (plus MenuButton flip-above near bottom edge).
func TestContextMenuNestedPrecedenceAndEdgeFlip(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	win := Vec2{400, 300}
	outerAfter := false
	var primaryClicks int
	var picked string
	var menuId ContainerId

	view := func() {
		Container(Attrs(FixSizeVec(win)), func() {
			Container(Attrs(Float(20, 20), FixSize(360, 260), Pad(10)), func() {
				if !outerAfter {
					ContextMenu(func() {
						menuId = CurrentId()
						if MenuItem(NoIcon, "Outer Action") {
							picked = "outer"
						}
					})
				}
				Container(Attrs(FixSize(120, 40)), func() {
					if PressAction() {
						primaryClicks++
					}
					ContextMenu(func() {
						menuId = CurrentId()
						if MenuItem(NoIcon, "Inner Copy") {
							picked = "inner-copy"
						}
						if MenuItem(NoIcon, "Inner Delete") {
							picked = "inner-delete"
						}
					})
					Label("Inner")
				})
				if outerAfter {
					ContextMenu(func() {
						menuId = CurrentId()
						if MenuItem(NoIcon, "Outer Action") {
							picked = "outer"
						}
					})
				}
			})
		})
	}

	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)

	// Right-click inside Inner: must open ONLY Inner menu and NOT trigger PressAction().
	innerPt := Vec2{60, 45}
	out := runOverlayFrame(win, innerPt, MouseClick|MouseRelease, MouseSecondary, Vec2{}, 0, 0, view)
	if primaryClicks != 0 {
		t.Fatalf("right-click triggered primary PressAction: primaryClicks=%d", primaryClicks)
	}
	items := findMenuItems(out.Access)
	if len(items) != 2 || items[0] != "Inner Copy" {
		t.Fatalf("outer-before-inner items = %v, want [Inner Copy Inner Delete]", items)
	}

	// Flip build order (outer ContextMenu after child): inner must STILL win.
	outerAfter = true
	out = runOverlayFrame(win, innerPt, MouseClick, MouseSecondary, Vec2{}, 0, 0, view)
	items = findMenuItems(out.Access)
	if len(items) != 2 || items[0] != "Inner Copy" {
		t.Fatalf("outer-after-inner items = %v, want [Inner Copy Inner Delete]", items)
	}

	// Right-click near bottom-right corner of outer container: opens outer menu and
	// flips left & above so the menu stays inside the 400x300 window.
	cornerPt := Vec2{370, 275}
	out = runOverlayFrame(win, cornerPt, MouseClick, MouseSecondary, Vec2{}, 0, 0, view)
	items = findMenuItems(out.Access)
	if len(items) != 1 || items[0] != "Outer Action" {
		t.Fatalf("outer corner items = %v, want [Outer Action]", items)
	}
	menuRect := GetScreenRectOf(menuId)
	if menuRect.Size[0] <= 0 || menuRect.Size[1] <= 0 {
		t.Fatalf("invalid context menu rect: %+v", menuRect)
	}
	if menuRect.Origin[0]+menuRect.Size[0] > win[0] || menuRect.Origin[1]+menuRect.Size[1] > win[1] {
		t.Fatalf("context menu overflowed viewport: rect=%+v win=%v", menuRect, win)
	}
	if menuRect.Origin[0] >= cornerPt[0] || menuRect.Origin[1] >= cornerPt[1] {
		t.Fatalf("near bottom-right corner (%v), menu should flip left and above: rect=%+v", cornerPt, menuRect)
	}

	// Clicking the menu item activates it and closes the menu.
	itemPt := Vec2{menuRect.Origin[0] + 20, menuRect.Origin[1] + 15}
	runOverlayFrame(win, itemPt, MouseClick|MouseRelease, MousePrimary, Vec2{}, 0, 0, view)
	out = runOverlayFrame(win, itemPt, 0, MousePrimary, Vec2{}, 0, 0, view)
	if picked != "outer" {
		t.Fatalf("picked = %q, want outer", picked)
	}
	if len(findMenuItems(out.Access)) != 0 {
		t.Fatal("context menu should close after activating item")
	}

	// MenuButton near bottom edge must flip ABOVE its trigger instead of covering it.
	shirei.ResetInputSession()
	var trigId, ddId ContainerId
	mbView := func() {
		Container(Attrs(FixSizeVec(win)), func() {
			Container(Attrs(Float(40, 260)), func() {
				MenuButton(NoIcon, "Bottom Menu", func() {
					ddId = CurrentId()
					MenuItem(NoIcon, "One")
					MenuItem(NoIcon, "Two")
					MenuItem(NoIcon, "Three")
				})
				trigId = GetLastId()
			})
		})
	}
	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, mbView)
	tr := GetResolvedRectOf(trigId)
	clickPt := Vec2{tr.Origin[0] + 10, tr.Origin[1] + 10}
	runOverlayFrame(win, clickPt, MouseClick|MouseRelease, MousePrimary, Vec2{}, 0, 0, mbView)
	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, mbView)
	ddRect := GetScreenRectOf(ddId)
	if ddRect.Size[1] <= 0 {
		t.Fatalf("MenuButton dropdown did not open: %+v", ddRect)
	}
	if ddRect.Origin[1]+ddRect.Size[1] > tr.Origin[1] {
		t.Fatalf("bottom-edge MenuButton should flip above trigger: menu=%+v trigger=%+v", ddRect, tr)
	}
}

// TestContextMenuPreservesTextInputFocusAndSelection verifies that opening and
// navigating a ContextMenu with Down/Enter/Escape/Tab never steals ui.focused
// from a TextInput and preserves its selection & text untouched.
func TestContextMenuPreservesTextInputFocusAndSelection(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	win := Vec2{400, 200}
	buf := "hello world"
	var tiId ContainerId
	var receivedFocusCount int
	var copied string

	view := func() {
		Container(Attrs(FixSizeVec(win), Pad(16)), func() {
			TextInput(&buf)
			tiId = GetLastId()
			if IdReceivedFocusNow(tiId) {
				receivedFocusCount++
			}
			ContextMenuFor(tiId, func() {
				if MenuItem(NoIcon, "Copy") {
					copied = buf
				}
				if MenuItem(NoIcon, "Clear") {
					buf = ""
				}
			})
		})
	}

	// Focus TextInput and select all (PrimaryMod+A).
	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)
	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)
	if !IdHasFocus(tiId) {
		t.Fatal("setup: TextInput should be focused")
	}
	if receivedFocusCount != 1 {
		t.Fatalf("setup: receivedFocusCount=%d, want 1", receivedFocusCount)
	}
	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, KeyA, PrimaryMod(), view)

	// Right-click inside TextInput to open ContextMenu.
	tr := GetScreenRectOf(tiId)
	inTI := Vec2{tr.Origin[0] + 20, tr.Origin[1] + 10}
	out := runOverlayFrame(win, inTI, MouseClick|MouseRelease, MouseSecondary, Vec2{}, 0, 0, view)
	if len(findMenuItems(out.Access)) != 2 {
		t.Fatalf("context menu did not open on TextInput: %v", findMenuItems(out.Access))
	}
	if !IdHasFocus(tiId) {
		t.Fatal("opening ContextMenu must not steal ui.focused from TextInput")
	}

	// Navigate with Down then Enter: must request follow-up paint for highlight,
	// activate "Copy", close menu, and NOT edit TextInput or trigger ReceivedFocusNow.
	downOut := runOverlayFrame(win, inTI, 0, MousePrimary, Vec2{}, KeyDown, 0, view)
	if !downOut.NextFrameRequested {
		t.Fatal("KeyDown on open ContextMenu must request follow-up frame to paint selection highlight")
	}
	runOverlayFrame(win, inTI, 0, MousePrimary, Vec2{}, KeyEnter, 0, view)
	out = runOverlayFrame(win, inTI, 0, MousePrimary, Vec2{}, 0, 0, view)

	if copied != "hello world" {
		t.Fatalf("Down+Enter did not activate Copy: copied=%q", copied)
	}
	if buf != "hello world" {
		t.Fatalf("TextInput text was mutated while menu was open: buf=%q", buf)
	}
	if len(findMenuItems(out.Access)) != 0 {
		t.Fatal("menu should close after Enter")
	}
	if !IdHasFocus(tiId) || receivedFocusCount != 1 {
		t.Fatalf("TextInput focus disturbed: hasFocus=%v receivedFocusCount=%d", IdHasFocus(tiId), receivedFocusCount)
	}

	// Typing a character now still replaces the preserved selection (proving selection survived!).
	shirei.GetFrameInput().Text = "X"
	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)
	if buf != "X" {
		t.Fatalf("typing after ContextMenu close: buf=%q, want %q (selection must survive menu)", buf, "X")
	}
}

// TestContextMenuInsideModalEscapeIsolation verifies that ContextMenu works
// inside a Modal (via RegisterOverlayPopup) and pressing Escape closes ONLY
// the ContextMenu while keeping the Modal open.
func TestContextMenuInsideModalEscapeIsolation(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	win := Vec2{500, 400}
	modalOpen := true
	var targetId ContainerId

	view := func() {
		Container(Attrs(FixSizeVec(win)), func() {})
		if modalOpen {
			Modal(240, func() { modalOpen = false }, func() {
				Container(Attrs(FixSize(180, 40)), func() {
					targetId = CurrentId()
					ContextMenu(func() {
						MenuItem(NoIcon, "Modal Item")
					})
					Label("Right-click me")
				})
			})
		}
	}

	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)
	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)

	tr := GetScreenRectOf(targetId)
	pt := Vec2{tr.Origin[0] + 20, tr.Origin[1] + 15}
	out := runOverlayFrame(win, pt, MouseClick|MouseRelease, MouseSecondary, Vec2{}, 0, 0, view)
	if items := findMenuItems(out.Access); len(items) != 1 || items[0] != "Modal Item" {
		t.Fatalf("ContextMenu inside Modal did not open: items=%v", items)
	}

	// Escape must close ONLY the ContextMenu, NOT the Modal!
	runOverlayFrame(win, pt, 0, MousePrimary, Vec2{}, KeyEscape, 0, view)
	out = runOverlayFrame(win, pt, 0, MousePrimary, Vec2{}, 0, 0, view)
	if len(findMenuItems(out.Access)) != 0 {
		t.Fatal("Escape should close ContextMenu inside Modal")
	}
	if !modalOpen {
		t.Fatal("Escape while ContextMenu is open must NOT dismiss the parent Modal")
	}

	// Second Escape now dismisses the Modal.
	runOverlayFrame(win, pt, 0, MousePrimary, Vec2{}, KeyEscape, 0, view)
	if modalOpen {
		t.Fatal("second Escape should dismiss the Modal")
	}
}

// TestContextMenuComposesWithTableRowSelection verifies end-to-end integration
// with Stage 3's Table: right-clicking an unselected row selects it AND opens
// its ContextMenu on the same click, right-clicking a row in a multi-selection
// preserves the multi-selection, and Down+Enter navigates the menu without moving
// the table's row selection.
func TestContextMenuComposesWithTableRowSelection(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	type row struct {
		id   int
		name string
	}
	rows := []row{{1, "Alpha"}, {2, "Beta"}, {3, "Gamma"}}
	cols := []TableColumn[row]{
		{Label: "Name", Width: 200, Cell: func(r row) { Label(r.name) }},
	}
	sel := &TableSelection{Multi: true}
	var actionRow string
	var rowRects [3]Rect

	win := Vec2{400, 300}
	view := func() {
		Container(Attrs(FixSizeVec(win)), func() {
			TableExt("ctx-table", TableAttrs[row]{
				RowHeight: 28,
				Selection: sel,
				OnRow: func(i int, r row) {
					rowRects[i] = GetScreenRect()
					ContextMenu(func() {
						if MenuItem(NoIcon, "Inspect "+r.name) {
							actionRow = r.name
						}
					})
				},
			}, cols, rows, func(r row) any { return r.id })
		})
	}

	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)
	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)

	// Right-click unselected row 1 ("Beta"): selects row 1 AND opens its ContextMenu!
	pt1 := Vec2{rowRects[1].Origin[0] + 40, rowRects[1].Origin[1] + 14}
	out := runOverlayFrame(win, pt1, MouseClick|MouseRelease, MouseSecondary, Vec2{}, 0, 0, view)
	if !sel.IsSelected(2) || sel.Count() != 1 {
		t.Fatalf("right-click unselected row: selected=%v, want only id=2", sel.Selected)
	}
	if items := findMenuItems(out.Access); len(items) != 1 || items[0] != "Inspect Beta" {
		t.Fatalf("row context menu items = %v, want [Inspect Beta]", items)
	}

	// Down + Enter activates the menu item WITHOUT moving Table selection to row 2 ("Gamma")!
	runOverlayFrame(win, pt1, 0, MousePrimary, Vec2{}, KeyDown, 0, view)
	runOverlayFrame(win, pt1, 0, MousePrimary, Vec2{}, KeyEnter, 0, view)
	runOverlayFrame(win, pt1, 0, MousePrimary, Vec2{}, 0, 0, view)
	if actionRow != "Beta" {
		t.Fatalf("actionRow = %q, want Beta", actionRow)
	}
	if !sel.IsSelected(2) || sel.Count() != 1 {
		t.Fatalf("menu Down+Enter moved table selection: selected=%v, want only id=2", sel.Selected)
	}

	// Multi-select rows 0 and 1, then right-click row 1: preserves multi-selection AND opens menu!
	sel.Select(1)
	sel.Selected[2] = true
	sel.Active = 2
	out = runOverlayFrame(win, pt1, MouseClick|MouseRelease, MouseSecondary, Vec2{}, 0, 0, view)
	if !sel.IsSelected(1) || !sel.IsSelected(2) || sel.Count() != 2 {
		t.Fatalf("right-click on multi-selected row clobbered selection: %v", sel.Selected)
	}
	if items := findMenuItems(out.Access); len(items) != 1 || items[0] != "Inspect Beta" {
		t.Fatalf("multi-select row context menu items = %v, want [Inspect Beta]", items)
	}
}
