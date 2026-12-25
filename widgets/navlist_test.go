package widgets

import (
	"bytes"
	"fmt"
	"testing"

	"go.hasen.dev/shirei"

	. "go.hasen.dev/shirei"
)

func TestNavListKeyboardNavSectionsDisabledAndReveal(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	win := Vec2{480, 150}
	offscreen := Vec2{470, 140}
	active := 0
	itemIDs := make([]ContainerId, 10)
	disabledIdx := map[int]bool{1: true, 5: true}

	view := func() {
		Container(Attrs(Row, FixSize(480, 150)), func() {
			NavListExt(NavListAttrs{Width: 200}, func() {
				NavSection("Primary")
				for i := range 5 {
					NextAccessName(fmt.Sprintf("nav-%d", i))
					var trailing func()
					if i == 0 {
						trailing = func() { Label("42", FontSize(11), MutedText) }
					}
					if NavItemExt(i, fmt.Sprintf("Section Item %d", i), active == i, NavItemAttrs{
						Icon:     IcoLayers,
						Disabled: disabledIdx[i],
						Trailing: trailing,
					}) {
						active = i
					}
					itemIDs[i] = GetLastId()
				}
				NavSection("Secondary")
				for i := 5; i < 10; i++ {
					NextAccessName(fmt.Sprintf("nav-%d", i))
					if NavItemExt(i, fmt.Sprintf("Section Item %d", i), active == i, NavItemAttrs{
						Icon:     IcoFile,
						Disabled: disabledIdx[i],
					}) {
						active = i
					}
					itemIDs[i] = GetLastId()
				}
			})
			Container(Attrs(Grow(1), Expand), func() {
				Label(fmt.Sprintf("Active: %d", active))
			})
		})
	}

	// Settle initial layout.
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	out := runCtrlFrame(win, offscreen, 0, 0, 0, "", view)

	// Verify accessibility metadata on selected and disabled items.
	if n0, ok := findAccessByName(out.Access, "nav-0"); !ok || !n0.Selected || n0.Disabled {
		t.Fatalf("nav-0 access = %+v (found=%v), want Selected=true Disabled=false", n0, ok)
	}
	if n1, ok := findAccessByName(out.Access, "nav-1"); !ok || !n1.Disabled || n1.Selected {
		t.Fatalf("nav-1 access = %+v (found=%v), want Disabled=true Selected=false", n1, ok)
	}

	// Clicking disabled item 1 must not activate it.
	clickCenterOf(win, itemIDs[1], view)
	if active != 0 {
		t.Fatalf("clicking disabled NavItem activated it: active=%d", active)
	}

	// Tab focuses first enabled item (0).
	runCtrlFrame(win, offscreen, 0, KeyTab, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if !IdHasFocus(itemIDs[0]) {
		t.Fatal("Tab should focus item 0")
	}

	// Horizontal arrow keys must be ignored by vertical NavList.
	runCtrlFrame(win, offscreen, 0, KeyRight, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if !IdHasFocus(itemIDs[0]) {
		t.Fatal("KeyRight should not move focus in vertical NavList")
	}

	// KeyDown skips disabled item 1 and focuses item 2 with visible focus.
	runCtrlFrame(win, offscreen, 0, KeyDown, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if !IdHasFocus(itemIDs[2]) || !IdHasVisibleFocus(itemIDs[2]) {
		t.Fatalf("KeyDown should skip disabled item 1 and focus item 2: focused=%v visible=%v",
			IdHasFocus(itemIDs[2]), IdHasVisibleFocus(itemIDs[2]))
	}

	// Pressing Enter activates focused item 2.
	runCtrlFrame(win, offscreen, 0, KeyEnter, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if active != 2 {
		t.Fatalf("Enter on focused NavItem 2 should activate it: active=%d", active)
	}

	// KeyEnd jumps to last enabled item (9) and scrolls it into the 150px viewport.
	runCtrlFrame(win, offscreen, 0, KeyEnd, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if !IdHasFocus(itemIDs[9]) {
		t.Fatal("KeyEnd should focus item 9")
	}
	r9 := GetScreenRectOf(itemIDs[9])
	if r9.Size[1] <= 0 || r9.Origin[1] < 0 || r9.Origin[1]+r9.Size[1] > 151 {
		t.Fatalf("KeyEnd should reveal item 9 inside 150px viewport: rect=%+v", r9)
	}

	// KeyHome jumps back to item 0 and reveals it; KeyUp wraps to item 9.
	runCtrlFrame(win, offscreen, 0, KeyHome, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if !IdHasFocus(itemIDs[0]) {
		t.Fatal("KeyHome should focus item 0")
	}
	runCtrlFrame(win, offscreen, 0, KeyUp, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if !IdHasFocus(itemIDs[9]) {
		t.Fatal("KeyUp from item 0 should wrap to item 9")
	}

	// Jump back to top, then test programmatic selection change scrolls item 8 into view.
	runCtrlFrame(win, offscreen, 0, KeyHome, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	active = 8
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	r8 := GetScreenRectOf(itemIDs[8])
	if r8.Size[1] <= 0 || r8.Origin[1] < 0 || r8.Origin[1]+r8.Size[1] > 151 {
		t.Fatalf("selecting item 8 should scroll it into 150px viewport: rect=%+v", r8)
	}
}

func TestNavListStyledSchemeIsolation(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	prevScheme := CurrentColorScheme
	defer func() { CurrentColorScheme = prevScheme }()

	literalStyle := NavListStyleForScheme(LightColorScheme())
	styledView := func() {
		Container(Attrs(Row, FixSize(240, 200)), func() {
			NavListStyled(NavListAttrs{Width: 200}, literalStyle, func() {
				NavSectionStyled("Workspace", literalStyle.SectionText)
				NavItemStyled("a", "Overview", true, NavItemAttrs{Icon: IcoTable}, literalStyle)
				NavItemStyled("b", "Settings", false, NavItemAttrs{Icon: IcoSliders}, literalStyle)
				NavItemStyled("c", "Locked", false, NavItemAttrs{Icon: IcoLock, Disabled: true}, literalStyle)
			})
		})
	}

	CurrentColorScheme = LightColorScheme()
	imgLight := RenderToImage(240, 200, styledView)

	CurrentColorScheme = DarkColorScheme()
	imgDark := RenderToImage(240, 200, styledView)

	if !bytes.Equal(imgLight.Pix, imgDark.Pix) {
		t.Fatal("NavListStyled / NavSectionStyled / NavItemStyled changed pixels when CurrentColorScheme changed")
	}

	// Conversely, themed NavList must follow CurrentColorScheme changes.
	themedView := func() {
		Container(Attrs(Row, FixSize(240, 200)), func() {
			NavListExt(NavListAttrs{Width: 200}, func() {
				NavSection("Workspace")
				NavItem("a", IcoTable, "Overview", true)
				NavItem("b", IcoSliders, "Settings", false)
			})
		})
	}
	CurrentColorScheme = LightColorScheme()
	tLight := RenderToImage(240, 200, themedView)
	CurrentColorScheme = DarkColorScheme()
	tDark := RenderToImage(240, 200, themedView)
	if bytes.Equal(tLight.Pix, tDark.Pix) {
		t.Fatal("themed NavList did not change appearance between Light and Dark schemes")
	}
}

func TestVerticalTabStripKeyboardScrollDisabledIconAndClose(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	win := Vec2{480, 160}
	offscreen := Vec2{470, 150}
	active := 0
	closed := -1
	added := 0
	tabIDs := make([]ContainerId, 8)
	var closeBtnID, addBtnID ContainerId

	labels := []string{
		"Overview",
		"Disabled Tab",
		"Very Long Tab Title That Should Truncate With Ellipsis Before Close",
		"Metrics",
		"Deployments",
		"Alerts",
		"Audit Log",
		"Quotas",
	}

	view := func() {
		Container(Attrs(Row, FixSize(480, 160)), func() {
			TabStripExt(TabStripAttrs{Vertical: true, Width: 190}, func() {
				for i, lbl := range labels {
					var extra func()
					if i == 2 {
						extra = func() {
							if TabCloseButton() {
								closed = i
							}
							closeBtnID = GetLastId()
						}
					}
					if TabItemExt(i, lbl, active == i, TabItemAttrs{
						Icon:     IcoFile,
						Disabled: i == 1,
					}, extra) {
						active = i
					}
					tabIDs[i] = GetLastId()
				}
			}, func() {
				if CtrlButton(IcoPlus, "Add", true) {
					added++
				}
				addBtnID = GetLastId()
			})
			Container(Attrs(Grow(1), Expand), func() {
				Label(fmt.Sprintf("Tab %d", active))
			})
		})
	}

	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)

	// Verify vertical stacking & full-width expansion + close button fits inside 190px strip.
	r0 := GetScreenRectOf(tabIDs[0])
	r2 := GetScreenRectOf(tabIDs[2])
	rClose := GetScreenRectOf(closeBtnID)
	if r2.Origin[1] <= r0.Origin[1] {
		t.Fatalf("vertical TabItems should stack vertically: r0=%+v r2=%+v", r0, r2)
	}
	if r0.Size[0] < 180 || r0.Size[0] > 190 {
		t.Fatalf("vertical TabItem width = %v, want ~189 (inside 190px strip minus 1px divider)", r0.Size[0])
	}
	if rClose.Size[0] <= 0 || rClose.Origin[0]+rClose.Size[0] > 190 {
		t.Fatalf("TabCloseButton on long vertical tab overflowed 190px strip: rect=%+v", rClose)
	}

	// Clicking disabled tab 1 does not select it.
	clickCenterOf(win, tabIDs[1], view)
	if active != 0 {
		t.Fatalf("clicking disabled vertical TabItem selected it: active=%d", active)
	}

	// Clicking close button on tab 2 fires close.
	clickCenterOf(win, closeBtnID, view)
	if closed != 2 {
		t.Fatalf("clicking TabCloseButton in vertical TabItem: closed=%d, want 2", closed)
	}

	// Clicking trailing button fires trailing action.
	clickCenterOf(win, addBtnID, view)
	if added != 1 {
		t.Fatalf("clicking vertical TabStrip trailing button: added=%d, want 1", added)
	}

	// Reset focus and verify Up/Down/Home/End keyboard navigation skipping disabled tab 1.
	shirei.ResetInputSession()
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	runCtrlFrame(win, offscreen, 0, KeyTab, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if !IdHasFocus(tabIDs[0]) {
		t.Fatal("Tab should focus vertical tab 0")
	}

	// KeyRight must be ignored in vertical TabStrip.
	runCtrlFrame(win, offscreen, 0, KeyRight, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if !IdHasFocus(tabIDs[0]) {
		t.Fatal("KeyRight should not move focus in vertical TabStrip")
	}

	// KeyDown skips disabled tab 1 -> lands on tab 2.
	runCtrlFrame(win, offscreen, 0, KeyDown, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if !IdHasFocus(tabIDs[2]) || !IdHasVisibleFocus(tabIDs[2]) {
		t.Fatalf("KeyDown should skip disabled tab 1 and focus tab 2: focused=%v visible=%v",
			IdHasFocus(tabIDs[2]), IdHasVisibleFocus(tabIDs[2]))
	}

	// KeyEnd jumps to last tab (7) and scrolls it into the 160px viewport.
	runCtrlFrame(win, offscreen, 0, KeyEnd, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if !IdHasFocus(tabIDs[7]) {
		t.Fatal("KeyEnd should focus vertical tab 7")
	}
	r7 := GetScreenRectOf(tabIDs[7])
	if r7.Size[1] <= 0 || r7.Origin[1] < 0 || r7.Origin[1]+r7.Size[1] > 161 {
		t.Fatalf("KeyEnd should scroll vertical tab 7 into view: rect=%+v", r7)
	}

	// KeyHome jumps back to tab 0.
	runCtrlFrame(win, offscreen, 0, KeyHome, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if !IdHasFocus(tabIDs[0]) {
		t.Fatal("KeyHome should focus vertical tab 0")
	}

	// Scheme isolation for TabStripStyledExt / TabItemStyledExt.
	prevScheme := CurrentColorScheme
	defer func() { CurrentColorScheme = prevScheme }()
	literal := TabStyleForScheme(LightColorScheme())
	styledVert := func() {
		Container(Attrs(Row, FixSize(220, 160)), func() {
			TabStripStyledExt(TabStripAttrs{Vertical: true, Width: 180}, func() {
				TabItemStyledExt(0, "Alpha", true, TabItemAttrs{Icon: IcoTable}, nil, literal)
				TabItemStyledExt(1, "Beta", false, TabItemAttrs{Icon: IcoLock, Disabled: true}, nil, literal)
			}, nil, literal)
		})
	}
	CurrentColorScheme = LightColorScheme()
	imgL := RenderToImage(220, 160, styledVert)
	CurrentColorScheme = DarkColorScheme()
	imgD := RenderToImage(220, 160, styledVert)
	if !bytes.Equal(imgL.Pix, imgD.Pix) {
		t.Fatal("TabStripStyledExt / TabItemStyledExt changed pixels when CurrentColorScheme changed")
	}
}
