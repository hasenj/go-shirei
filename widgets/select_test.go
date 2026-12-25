package widgets

import (
	"fmt"
	"testing"

	"go.hasen.dev/shirei"
	. "go.hasen.dev/shirei"
)

func TestSelectClickScrollIntoViewDisabledSkipAndKeyboardCommit(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	win := Vec2{600, 320}
	options := make([]SelectOption[int], 50)
	for i := range options {
		options[i] = SelectOption[int]{
			Value:    i,
			Label:    fmt.Sprintf("Option %02d", i),
			Disabled: i == 36, // disabled right after pre-selected 35
		}
	}
	selected := 35
	changeCount := 0
	var selectId, afterBtnId ContainerId

	view := func() {
		Container(Attrs(Pad(16), Gap(8)), func() {
			NextAccessName("region-select")
			NextAccessLabel("Region")
			if SelectExt(&selected, options, SelectAttrs{Width: 200}) {
				changeCount++
			}
			selectId = GetLastId()

			NextAccessName("after-btn")
			Button(NoIcon, "After")
			afterBtnId = GetLastId()
		})
	}

	out := runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	cb, ok := QueryContainer("region-select")
	if !ok {
		t.Fatal("combobox access node not found")
	}
	if cb.Role != "combobox" || cb.Value != "Option 35" || cb.Label != "Region" || cb.Checked {
		t.Fatalf("closed combobox access = %+v, want role=combobox value='Option 35' label='Region' checked=false", cb)
	}

	// Open via pointer click on trigger.
	out = clickCenterOf(win, selectId, view)
	cb, _ = QueryContainer("region-select")
	if !cb.Checked {
		t.Fatal("combobox Checked should be true while popup is open")
	}

	// Pre-selected item 35 must be checked and scrolled into visible viewport!
	opt35, ok := findMenuItemNode(out.Access, "Option 35")
	if !ok {
		t.Fatal("Option 35 menuitem not found while open")
	}
	if !opt35.Checked {
		t.Fatalf("Option 35 should have Checked=true, got %+v", opt35)
	}
	if opt35.Rect.Size[1] <= 0 {
		t.Fatalf("Option 35 should be scrolled into visible clipped rect on open, got Rect=%+v Bounds=%+v", opt35.Rect, opt35.Bounds)
	}
	// Popup width must be at least trigger width (200).
	if opt35.Bounds.Size[0] < 180 {
		t.Fatalf("popup item width = %.1f, expected popup >= trigger width (200)", opt35.Bounds.Size[0])
	}

	// Press Down once: must skip disabled Option 36 and highlight Option 37, then Enter commits Option 37.
	runCtrlFrame(win, offscreen, 0, KeyDown, 0, "", view)
	out = runCtrlFrame(win, offscreen, 0, KeyEnter, 0, "", view)
	if selected != 37 || changeCount != 1 {
		t.Fatalf("Down(skip disabled)+Enter: selected=%d changeCount=%d, want 37 / 1", selected, changeCount)
	}
	if !IdHasFocus(selectId) {
		t.Fatal("focus should return to Select trigger after Enter commit")
	}
	// Follow-up idle frame must not double-fire changeCount or ghost-reopen popup.
	out = runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if changeCount != 1 {
		t.Fatalf("idle frame after commit incremented changeCount to %d", changeCount)
	}
	if len(findMenuItems(out.Access)) != 0 {
		t.Fatalf("popup ghost-reopened after Enter commit: items=%v", findMenuItems(out.Access))
	}

	// Re-open via keyboard Space, then press Tab -> closes popup and advances focus to After button.
	runCtrlFrame(win, offscreen, 0, KeySpace, 0, " ", view)
	out = runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if len(findMenuItems(out.Access)) == 0 {
		t.Fatal("Space on focused trigger should open popup")
	}
	runCtrlFrame(win, offscreen, 0, KeyTab, 0, "", view)
	out = runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if len(findMenuItems(out.Access)) != 0 {
		t.Fatal("Tab while popup open should close popup")
	}
	if !IdHasFocus(afterBtnId) {
		t.Fatalf("Tab from open Select should focus After button, got FocusedId=%v want %v", FocusedId(), afterBtnId)
	}
}

func TestSelectFilterableSpaceGuardEscapeAndTabExit(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	win := Vec2{600, 360}
	options := []SelectOption[string]{
		{Value: "ny", Label: "New York"},
		{Value: "nz", Label: "New Zealand"},
		{Value: "ldn", Label: "London"},
		{Value: "tok", Label: "Tokyo"},
	}
	selected := ""
	changes := 0
	var prevBtnId, selectId, nextBtnId ContainerId

	view := func() {
		Container(Attrs(Pad(16), Gap(8)), func() {
			Button(NoIcon, "Prev")
			prevBtnId = GetLastId()

			NextAccessName("city-select")
			if SelectExt(&selected, options, SelectAttrs{
				Placeholder: "Pick a city...",
				Filterable:  true,
				FilterHint:  "Search...",
				Width:       220,
			}) {
				changes++
			}
			selectId = GetLastId()

			Button(NoIcon, "Next")
			nextBtnId = GetLastId()
		})
	}

	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	cb, ok := QueryContainer("city-select")
	if !ok || cb.Value != "" || cb.Label != "Pick a city..." {
		t.Fatalf("placeholder combobox access = %+v, want Value='' Label='Pick a city...'", cb)
	}

	// Open with keyboard: Tab to Prev, Tab to Select, Enter to open.
	runCtrlFrame(win, offscreen, 0, KeyTab, 0, "", view)
	runCtrlFrame(win, offscreen, 0, KeyTab, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if !IdHasFocus(selectId) {
		t.Fatal("Select trigger should have focus after two Tabs")
	}

	runCtrlFrame(win, offscreen, 0, KeyEnter, 0, "", view)
	// Let filter field claim focus.
	out := runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if len(findMenuItems(out.Access)) != 4 {
		t.Fatalf("expected 4 items on open, got %v", findMenuItems(out.Access))
	}

	// Type "new" then Space + "z": Space must NOT prematurely activate "New York"!
	runCtrlFrame(win, offscreen, 0, 0, 0, "new", view)
	out = runCtrlFrame(win, offscreen, 0, KeySpace, 0, " ", view)
	if selected != "" || changes != 0 {
		t.Fatalf("Space while filter visible prematurely committed %q (changes=%d)", selected, changes)
	}
	out = runCtrlFrame(win, offscreen, 0, 0, 0, "z", view)
	items := findMenuItems(out.Access)
	if len(items) != 1 || items[0] != "New Zealand" {
		t.Fatalf("after typing 'new z', visible items = %v, want ['New Zealand']", items)
	}

	// First Escape clears filter query without closing popup; second Escape closes popup.
	out = runCtrlFrame(win, offscreen, 0, KeyEscape, 0, "", view)
	items = findMenuItems(out.Access)
	if len(items) != 4 {
		t.Fatalf("first Escape should clear filter and restore all 4 items, got %v", items)
	}
	out = runCtrlFrame(win, offscreen, 0, KeyEscape, 0, "", view)
	if len(findMenuItems(out.Access)) != 0 {
		t.Fatalf("second Escape should close popup, still got %v", findMenuItems(out.Access))
	}
	if !IdHasFocus(selectId) {
		t.Fatal("second Escape should restore focus to Select trigger")
	}

	// Re-open, type "tok", press Enter to commit "Tokyo" (and verify no ghost-reopen on next frame).
	runCtrlFrame(win, offscreen, 0, KeyDown, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "tok", view)
	runCtrlFrame(win, offscreen, 0, KeyEnter, 0, "", view)
	if selected != "tok" || changes != 1 {
		t.Fatalf("filter+Enter commit: selected=%q changes=%d, want 'tok' / 1", selected, changes)
	}
	out = runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if len(findMenuItems(out.Access)) != 0 {
		t.Fatalf("popup ghost-reopened after filter+Enter: %v", findMenuItems(out.Access))
	}

	// Re-open filterable popup and press Shift+Tab -> closes popup and moves focus to Prev!
	runCtrlFrame(win, offscreen, 0, KeyDown, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "lo", view) // filter strip visible & focused
	runCtrlFrame(win, offscreen, 0, KeyTab, ModShift, "", view)
	out = runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if len(findMenuItems(out.Access)) != 0 {
		t.Fatal("Shift+Tab from open filterable Select should close popup")
	}
	if !IdHasFocus(prevBtnId) {
		t.Fatalf("Shift+Tab should focus Prev button, got %v want %v", FocusedId(), prevBtnId)
	}

	// Also verify forward Tab from open filterable popup reaches Next button.
	runCtrlFrame(win, offscreen, 0, KeyTab, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	runCtrlFrame(win, offscreen, 0, KeyDown, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "lo", view)
	runCtrlFrame(win, offscreen, 0, KeyTab, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if !IdHasFocus(nextBtnId) {
		t.Fatalf("Tab should focus Next button, got %v want %v", FocusedId(), nextBtnId)
	}
}
