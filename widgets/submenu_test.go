package widgets

import (
	"testing"
	"time"

	"go.hasen.dev/shirei"

	. "go.hasen.dev/shirei"
)

func findMenuItemNode(nodes []AccessNode, label string) (AccessNode, bool) {
	for _, n := range nodes {
		if n.Role == "menuitem" && n.Label == label {
			return n, true
		}
	}
	return AccessNode{}, false
}

func TestMenuCheckRadioShortcutAndDisabledSkip(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	win := Vec2{500, 360}
	bold := true
	align := "left"
	picked := ""
	var triggerId ContainerId

	view := func() {
		Container(Attrs(Pad(16)), func() {
			MenuButton(NoIcon, "Format", func() {
				if MenuItemWith("Disabled Top", MenuItemAttrs{Disabled: true}) {
					picked = "disabled-top"
				}
				if MenuCheckItem("Bold", bold) {
					bold = !bold
					picked = "bold"
				}
				if MenuItemWith("Disabled Mid", MenuItemAttrs{Disabled: true, Shortcut: "⌘D"}) {
					picked = "disabled-mid"
				}
				if MenuRadioItem("Align Left", align == "left") {
					align = "left"
					picked = "left"
				}
				if MenuItemWith("Save", MenuItemAttrs{Shortcut: "⌘S"}) {
					picked = "save"
				}
			})
			triggerId = GetLastId()
		})
	}

	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)
	// Focus trigger via Tab, then open with KeyDown -> must snap past disabled item 0 to "Bold"!
	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, KeyTab, 0, view)
	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)
	if !IdHasFocusWithin(triggerId) {
		t.Fatal("setup: MenuButton trigger should be focused")
	}

	out := runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, KeyDown, 0, view)
	boldNode, ok := findMenuItemNode(out.Access, "Bold")
	if !ok || !boldNode.Checked {
		t.Fatalf("Bold check item access = %+v (ok=%v), want Checked=true", boldNode, ok)
	}
	radioNode, ok := findMenuItemNode(out.Access, "Align Left")
	if !ok || !radioNode.Checked {
		t.Fatalf("Align Left radio item access = %+v (ok=%v), want Checked=true", radioNode, ok)
	}
	saveNode, ok := findMenuItemNode(out.Access, "Save")
	if !ok || saveNode.Description != "⌘S" {
		t.Fatalf("Save item access = %+v (ok=%v), want Label='Save' Description='⌘S'", saveNode, ok)
	}

	// Enter should activate "Bold" (not "Disabled Top").
	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, KeyEnter, 0, view)
	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)
	if picked != "bold" || bold {
		t.Fatalf("KeyDown open + Enter: picked=%q bold=%v, want bold / false", picked, bold)
	}

	// Re-open with KeyDown (snaps to Bold=1), press KeyDown once -> must skip Disabled Mid (2) and land on Align Left (3).
	picked = ""
	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, KeyDown, 0, view)
	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, KeyDown, 0, view)
	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, KeyEnter, 0, view)
	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)
	if picked != "left" {
		t.Fatalf("KeyDown skip disabled + Enter: picked=%q, want left", picked)
	}
}

func TestSubMenuKeyboardHoverFlipLeftAndContextMenuParity(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	savedHover := SubMenuHoverDelay
	savedClose := SubMenuCloseDelay
	SubMenuHoverDelay = 25 * time.Millisecond
	SubMenuCloseDelay = 30 * time.Millisecond
	defer func() {
		SubMenuHoverDelay = savedHover
		SubMenuCloseDelay = savedClose
	}()

	// --- 1. Multi-level keyboard cascade (Right / Down / Left / Escape / Enter) inside MenuButton ---
	t.Run("MenuButtonKeyboardCascade", func(t *testing.T) {
		shirei.ResetInputSession()
		win := Vec2{600, 400}
		picked := ""
		view := func() {
			Container(Attrs(Pad(16)), func() {
				MenuButton(NoIcon, "File", func() {
					if MenuItem(NoIcon, "New") {
						picked = "new"
					}
					SubMenu("Export", func() {
						if MenuItem(NoIcon, "PNG") {
							picked = "png"
						}
						SubMenu("Vector", func() {
							if MenuItem(NoIcon, "SVG") {
								picked = "svg"
							}
							if MenuItem(NoIcon, "PDF") {
								picked = "pdf"
							}
						})
					})
				})
			})
		}

		runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)
		runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, KeyTab, 0, view)
		runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)

		// Open File (New=0), Down -> Export=1, Right -> opens Export submenu (PNG=0).
		runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, KeyDown, 0, view)
		runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, KeyDown, 0, view)
		out := runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, KeyRight, 0, view)
		if _, ok := findMenuItemNode(out.Access, "PNG"); !ok {
			t.Fatalf("Right on Export should open Export submenu: items=%v", findMenuItems(out.Access))
		}

		// Down in Export moves to Vector=1, Right opens Vector submenu (SVG=0).
		runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, KeyDown, 0, view)
		out = runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, KeyRight, 0, view)
		if _, ok := findMenuItemNode(out.Access, "SVG"); !ok {
			t.Fatalf("Right on Vector should open 2nd-level submenu: items=%v", findMenuItems(out.Access))
		}

		// Left closes ONLY Vector (Export stays open!).
		runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, KeyLeft, 0, view)
		out = runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)
		if _, ok := findMenuItemNode(out.Access, "SVG"); ok {
			t.Fatal("Left should close innermost Vector submenu")
		}
		if _, ok := findMenuItemNode(out.Access, "PNG"); !ok {
			t.Fatal("Left from Vector must keep Export submenu open")
		}

		// Re-open Vector with Enter, move Down to PDF, Enter activates PDF and closes entire cascade.
		runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, KeyEnter, 0, view)
		runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, KeyDown, 0, view)
		runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, KeyEnter, 0, view)
		out = runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)
		if picked != "pdf" {
			t.Fatalf("leaf Enter picked = %q, want pdf", picked)
		}
		if items := findMenuItems(out.Access); len(items) != 0 {
			t.Fatalf("activating leaf item should close entire cascade: remaining items=%v", items)
		}
	})

	// --- 2. Hover intent + close grace + auto-flip-left near right window edge ---
	t.Run("HoverTimersAndFlipLeft", func(t *testing.T) {
		shirei.ResetInputSession()
		win := Vec2{420, 300}
		var parentMenuId, subMenuId ContainerId
		view := func() {
			Container(Attrs(FixSizeVec(win)), func() {
				// Place trigger near the right edge so submenu must flip left.
				Container(Attrs(Float(320, 20)), func() {
					MenuButton(NoIcon, "More", func() {
						parentMenuId = CurrentId()
						MenuItem(NoIcon, "Sibling")
						SubMenu("Share", func() {
							subMenuId = CurrentId()
							MenuItem(NoIcon, "Copy Link")
							MenuItem(NoIcon, "Email")
						})
					})
				})
			})
		}

		runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)
		// Open MenuButton by clicking its trigger rect.
		out := runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)
		var btnRect Rect
		for _, n := range out.Access {
			if n.Role == "button" && n.Label == "More" {
				btnRect = n.Rect
				break
			}
		}
		btnPt := Vec2{btnRect.Origin[0] + btnRect.Size[0]/2, btnRect.Origin[1] + btnRect.Size[1]/2}
		runOverlayFrame(win, btnPt, MouseClick, MousePrimary, Vec2{}, 0, 0, view)
		out = runOverlayFrame(win, btnPt, MouseRelease, MousePrimary, Vec2{}, 0, 0, view)
		shareNode, ok := findMenuItemNode(out.Access, "Share")
		if !ok {
			t.Fatalf("Share row missing: %v", findMenuItems(out.Access))
		}
		sibNode, _ := findMenuItemNode(out.Access, "Sibling")

		// Hover Share: must NOT open immediately, must schedule NextFrameDelay > 0.
		sharePt := Vec2{shareNode.Rect.Origin[0] + 15, shareNode.Rect.Origin[1] + shareNode.Rect.Size[1]/2}
		out = runOverlayFrame(win, sharePt, 0, MousePrimary, Vec2{}, 0, 0, view)
		out = runOverlayFrame(win, sharePt, 0, MousePrimary, Vec2{}, 0, 0, view)
		if _, open := findMenuItemNode(out.Access, "Copy Link"); open {
			t.Fatal("SubMenu opened before SubMenuHoverDelay elapsed")
		}
		if out.NextFrameDelay <= 0 {
			t.Fatalf("hovering SubMenu should request timed wakeup: NextFrameDelay=%v", out.NextFrameDelay)
		}

		time.Sleep(SubMenuHoverDelay + 15*time.Millisecond)
		out = runOverlayFrame(win, sharePt, 0, MousePrimary, Vec2{}, 0, 0, view)
		if _, open := findMenuItemNode(out.Access, "Copy Link"); !open {
			t.Fatalf("SubMenu did not open after SubMenuHoverDelay: items=%v", findMenuItems(out.Access))
		}

		// Verify flip-left placement inside window bounds.
		pRect := GetScreenRectOf(parentMenuId)
		sRect := GetScreenRectOf(subMenuId)
		if sRect.Origin[0]+sRect.Size[0] > pRect.Origin[0]+1 {
			t.Fatalf("near right edge, submenu must flip left of parent: parent=%+v sub=%+v", pRect, sRect)
		}
		if sRect.Origin[0] < 0 {
			t.Fatalf("flipped submenu went off left edge: sub=%+v", sRect)
		}

		// Move to Sibling row: submenu stays open during grace window, then closes after SubMenuCloseDelay.
		sibPt := Vec2{sibNode.Rect.Origin[0] + 15, sibNode.Rect.Origin[1] + sibNode.Rect.Size[1]/2}
		runOverlayFrame(win, sibPt, 0, MousePrimary, Vec2{}, 0, 0, view)
		out = runOverlayFrame(win, sibPt, 0, MousePrimary, Vec2{}, 0, 0, view)
		if _, open := findMenuItemNode(out.Access, "Copy Link"); !open {
			t.Fatal("SubMenu closed immediately without honoring SubMenuCloseDelay grace")
		}
		time.Sleep(SubMenuCloseDelay + 15*time.Millisecond)
		runOverlayFrame(win, sibPt, 0, MousePrimary, Vec2{}, 0, 0, view)
		out = runOverlayFrame(win, sibPt, 0, MousePrimary, Vec2{}, 0, 0, view)
		if _, open := findMenuItemNode(out.Access, "Copy Link"); open {
			t.Fatal("SubMenu should close after hovering sibling past SubMenuCloseDelay")
		}
	})

	// --- 3. SubMenu inside ContextMenu + ClosePopupPanel + inside Modal ---
	t.Run("ContextMenuAndModalSubMenu", func(t *testing.T) {
		shirei.ResetInputSession()
		win := Vec2{500, 360}
		picked := ""
		modalOpen := true
		view := func() {
			Container(Attrs(FixSizeVec(win)), func() {
				if modalOpen {
					Modal(320, func() { modalOpen = false }, func() {
						Container(Attrs(FixSize(240, 120), Pad(10)), func() {
							ContextMenu(func() {
								MenuItem(NoIcon, "Inspect")
								SubMenu("Refactor", func() {
									if MenuItem(NoIcon, "Rename") {
										picked = "rename"
									}
									if MenuItem(NoIcon, "Custom Close") {
										picked = "custom"
										ClosePopupPanel()
									}
								})
							})
							Label("Right-click inside modal")
						})
					})
				}
			})
		}

		runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)
		runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)

		// Right-click center of modal.
		center := Vec2{250, 180}
		out := runOverlayFrame(win, center, MouseClick|MouseRelease, MouseSecondary, Vec2{}, 0, 0, view)
		refNode, ok := findMenuItemNode(out.Access, "Refactor")
		if !ok {
			t.Fatalf("ContextMenu inside Modal did not open: items=%v", findMenuItems(out.Access))
		}

		// Click Refactor row to open submenu immediately.
		refPt := Vec2{refNode.Rect.Origin[0] + 15, refNode.Rect.Origin[1] + refNode.Rect.Size[1]/2}
		runOverlayFrame(win, refPt, MouseClick, MousePrimary, Vec2{}, 0, 0, view)
		out = runOverlayFrame(win, refPt, MouseRelease, MousePrimary, Vec2{}, 0, 0, view)
		renameNode, ok := findMenuItemNode(out.Access, "Rename")
		if !ok {
			t.Fatalf("clicking Refactor inside ContextMenu did not open submenu: items=%v", findMenuItems(out.Access))
		}

		// Click Rename leaf item -> must activate AND close entire ContextMenu cascade without closing Modal!
		renPt := Vec2{renameNode.Rect.Origin[0] + 15, renameNode.Rect.Origin[1] + renameNode.Rect.Size[1]/2}
		runOverlayFrame(win, renPt, MouseClick, MousePrimary, Vec2{}, 0, 0, view)
		runOverlayFrame(win, renPt, MouseRelease, MousePrimary, Vec2{}, 0, 0, view)
		out = runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)
		if picked != "rename" {
			t.Fatalf("ContextMenu submenu leaf picked = %q, want rename", picked)
		}
		if items := findMenuItems(out.Access); len(items) != 0 {
			t.Fatalf("ContextMenu cascade should be closed after leaf click: items=%v", items)
		}
		if !modalOpen {
			t.Fatal("closing ContextMenu submenu must not close parent Modal")
		}

		// Verify ClosePopupPanel() from inside a SubMenu closes the entire cascade too.
		picked = ""
		out = runOverlayFrame(win, center, MouseClick|MouseRelease, MouseSecondary, Vec2{}, 0, 0, view)
		refNode, _ = findMenuItemNode(out.Access, "Refactor")
		refPt = Vec2{refNode.Rect.Origin[0] + 15, refNode.Rect.Origin[1] + refNode.Rect.Size[1]/2}
		runOverlayFrame(win, refPt, MouseClick, MousePrimary, Vec2{}, 0, 0, view)
		out = runOverlayFrame(win, refPt, MouseRelease, MousePrimary, Vec2{}, 0, 0, view)
		customNode, ok := findMenuItemNode(out.Access, "Custom Close")
		if !ok {
			t.Fatalf("Custom Close missing: items=%v", findMenuItems(out.Access))
		}
		cPt := Vec2{customNode.Rect.Origin[0] + 15, customNode.Rect.Origin[1] + customNode.Rect.Size[1]/2}
		runOverlayFrame(win, cPt, MouseClick, MousePrimary, Vec2{}, 0, 0, view)
		runOverlayFrame(win, cPt, MouseRelease, MousePrimary, Vec2{}, 0, 0, view)
		out = runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)
		if picked != "custom" || len(findMenuItems(out.Access)) != 0 {
			t.Fatalf("ClosePopupPanel inside SubMenu: picked=%q items=%v", picked, findMenuItems(out.Access))
		}
	})
}
