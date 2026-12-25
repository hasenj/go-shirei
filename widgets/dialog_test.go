package widgets

import (
	"testing"

	"go.hasen.dev/shirei"
	. "go.hasen.dev/shirei"
)

func TestConfirmDialogDangerDefaultFocusAndFocusRestoration(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	win := Vec2{640, 420}
	openDanger := false
	confirmed := 0
	var triggerBtnId ContainerId

	view := func() {
		Container(Attrs(Pad(20), Gap(12)), func() {
			if Button(NoIcon, "Delete Project") {
				openDanger = true
			}
			triggerBtnId = GetLastId()
		})
		if ConfirmDialogExt(&openDanger, "Delete project?", "This cannot be undone.", DialogAttrs{
			Tone:         ToneDanger,
			ConfirmLabel: "Delete",
			CancelLabel:  "Keep",
		}) {
			confirmed++
		}
	}

	// Focus trigger button via Tab, then open danger dialog.
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	runCtrlFrame(win, offscreen, 0, KeyTab, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if !IdHasFocus(triggerBtnId) {
		t.Fatal("trigger button should be focused before opening dialog")
	}

	openDanger = true
	// Frame 1 mounts dialog & runs AutoFocusOn(cancelId); Frame 2 commits focus.
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	out := runCtrlFrame(win, offscreen, 0, 0, 0, "", view)

	// Verify Cancel ("Keep") button has keyboard focus (not destructive "Delete").
	var keepFocused, deleteFocused bool
	for _, n := range out.Access {
		if n.Role == "button" && n.Label == "Keep" {
			keepFocused = n.KeyboardFocused
		}
		if n.Role == "button" && n.Label == "Delete" {
			deleteFocused = n.KeyboardFocused
		}
	}
	if !keepFocused || deleteFocused {
		t.Fatalf("ToneDanger default focus: Keep=%v Delete=%v, want Keep=true Delete=false", keepFocused, deleteFocused)
	}

	// Pressing Enter while Keep is focused must cancel (NOT confirm!).
	runCtrlFrame(win, offscreen, 0, KeyEnter, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if openDanger || confirmed != 0 {
		t.Fatalf("Enter on ToneDanger default Cancel: open=%v confirmed=%d, want false / 0", openDanger, confirmed)
	}
	// Focus must be restored to triggerBtnId via Batch 2A FocusTrap unmount restoration!
	if !IdHasFocus(triggerBtnId) {
		t.Fatalf("focus should return to trigger button after dialog cancel, got FocusedId=%v want %v", FocusedId(), triggerBtnId)
	}

	// Re-open, Tab to Delete button, press Enter -> confirms once and restores focus!
	openDanger = true
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	runCtrlFrame(win, offscreen, 0, KeyTab, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	runCtrlFrame(win, offscreen, 0, KeyEnter, 0, "", view)
	if openDanger || confirmed != 1 {
		t.Fatalf("Tab to Delete + Enter: open=%v confirmed=%d, want false / 1", openDanger, confirmed)
	}
	// Next frame completes FocusTrap unmount focus restoration & must not double-confirm.
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if confirmed != 1 {
		t.Fatalf("confirm fired twice: confirmed=%d", confirmed)
	}
	if !IdHasFocus(triggerBtnId) {
		t.Fatalf("focus should return to trigger button after confirm, got %v want %v", FocusedId(), triggerBtnId)
	}
}

func TestDialogConsecutiveSwapBodyAutoFocusNestedSelectAndAlertNoDismiss(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	win := Vec2{640, 480}
	openA := false
	openB := false
	openAlert := false
	confirmedA := 0
	confirmedB := 0
	ackedAlert := 0
	name := "v1"
	choice := "a"
	opts := []SelectOption[string]{
		{Value: "a", Label: "Alpha"},
		{Value: "b", Label: "Beta"},
	}
	var inputId, selectId ContainerId

	view := func() {
		Container(Attrs(Pad(16)), func() {
			Label("Main view")
		})
		if ConfirmDialogExt(&openA, "Rename", "Enter a new name.", DialogAttrs{
			Content: func() {
				TextInput(&name) // default AutoFocus = true; must beat Confirm button!
				inputId = GetLastId()
				NextAccessName("dialog-select")
				Select(&choice, opts)
				selectId = GetLastId()
			},
		}) {
			confirmedA++
		}
		if ConfirmDialogExt(&openB, "Second Dialog", "Consecutive swap test.", DialogAttrs{
			ConfirmLabel: "Proceed",
		}) {
			confirmedB++
		}
		if AlertDialogExt(&openAlert, "Important", "Must acknowledge.", DialogAttrs{
			Tone:      ToneWarning,
			NoDismiss: true,
		}) {
			ackedAlert++
		}
	}

	// Open Dialog A: TextInput inside Content calls AutoFocus() and must win over Confirm button.
	openA = true
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if !IdHasFocus(inputId) {
		t.Fatalf("body TextInput with AutoFocus should win initial focus, got %v want %v", FocusedId(), inputId)
	}

	// Open nested Select inside Dialog A, then press Escape: must close Select ONLY, keeping Dialog A open!
	clickCenterOf(win, selectId, view)
	out := runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if len(findMenuItems(out.Access)) != 2 {
		t.Fatalf("nested Select should be open with 2 options, got %v", findMenuItems(out.Access))
	}
	out = runCtrlFrame(win, offscreen, 0, KeyEscape, 0, "", view)
	if !openA {
		t.Fatal("Escape while nested Select is open must NOT dismiss enclosing ConfirmDialog")
	}
	if len(findMenuItems(out.Access)) != 0 {
		t.Fatalf("Escape should have closed nested Select, still got %v", findMenuItems(out.Access))
	}

	// Second Escape (no child popup) dismisses Dialog A.
	runCtrlFrame(win, offscreen, 0, KeyEscape, 0, "", view)
	if openA || confirmedA != 0 {
		t.Fatalf("second Escape should close Dialog A without confirming: openA=%v confirmedA=%d", openA, confirmedA)
	}

	// Consecutive frame swap: open Dialog A, then immediately swap openA=false, openB=true!
	openA = true
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)

	openA = false
	openB = true
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	out = runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	var proceedFocused bool
	for _, n := range out.Access {
		if n.Role == "button" && n.Label == "Proceed" {
			proceedFocused = n.KeyboardFocused
		}
	}
	if !proceedFocused {
		t.Fatal("Dialog B after consecutive swap should receive AutoFocusOn('Proceed') via distinct key")
	}
	// Enter confirms Dialog B in 1 frame.
	runCtrlFrame(win, offscreen, 0, KeyEnter, 0, "", view)
	if openB || confirmedB != 1 {
		t.Fatalf("Enter on Dialog B: openB=%v confirmedB=%d, want false / 1", openB, confirmedB)
	}

	// AlertDialog with NoDismiss ignores Escape and scrim clicks, confirms on Enter.
	openAlert = true
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	runCtrlFrame(win, offscreen, 0, KeyEscape, 0, "", view)
	runCtrlFrame(win, Vec2{10, 10}, MouseClick, 0, 0, "", view)
	runCtrlFrame(win, Vec2{10, 10}, MouseRelease, 0, 0, "", view)
	if !openAlert || ackedAlert != 0 {
		t.Fatalf("NoDismiss AlertDialog closed prematurely: open=%v acked=%d", openAlert, ackedAlert)
	}
	runCtrlFrame(win, offscreen, 0, KeyEnter, 0, "", view)
	if openAlert || ackedAlert != 1 {
		t.Fatalf("AlertDialog Enter acknowledge: open=%v acked=%d, want false / 1", openAlert, ackedAlert)
	}

	// Multiline TextArea inside ConfirmDialog Content: Enter inserts newline without submitting;
	// single-line TextInput inside ConfirmDialog Content: Enter submits in 1 frame.
	openMulti := true
	multiConfirmed := 0
	notes := "hello"
	multiView := func() {
		if ConfirmDialogExt(&openMulti, "Notes", "", DialogAttrs{
			Content: func() {
				TextArea(&notes)
			},
		}) {
			multiConfirmed++
		}
	}
	runCtrlFrame(win, offscreen, 0, 0, 0, "", multiView)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", multiView)
	runCtrlFrame(win, offscreen, 0, KeyEnter, 0, "", multiView)
	if !openMulti || multiConfirmed != 0 || notes != "\nhello" {
		t.Fatalf("Enter in dialog TextArea: open=%v confirmed=%d notes=%q, want true / 0 / \"\\nhello\"", openMulti, multiConfirmed, notes)
	}
	// Clicking scrim while open (after first render) dismisses dialog without confirming.
	runCtrlFrame(win, Vec2{10, 10}, 0, 0, 0, "", multiView)
	runCtrlFrame(win, Vec2{10, 10}, MouseClick, 0, 0, "", multiView)
	runCtrlFrame(win, Vec2{10, 10}, MouseRelease, 0, 0, "", multiView)
	if openMulti || multiConfirmed != 0 {
		t.Fatalf("scrim click on ConfirmDialog: open=%v confirmed=%d, want false / 0", openMulti, multiConfirmed)
	}

	// Single-line TextInput inside ConfirmDialog Content: Enter submits in 1 frame.
	openSingle := true
	singleConfirmed := 0
	titleBuf := "abc"
	singleView := func() {
		if ConfirmDialogExt(&openSingle, "Rename", "", DialogAttrs{
			Content: func() {
				TextInput(&titleBuf)
			},
		}) {
			singleConfirmed++
		}
	}
	runCtrlFrame(win, offscreen, 0, 0, 0, "", singleView)
	runCtrlFrame(win, offscreen, 0, 0, 0, "", singleView)
	runCtrlFrame(win, offscreen, 0, KeyEnter, 0, "", singleView)
	if openSingle || singleConfirmed != 1 {
		t.Fatalf("Enter in dialog single-line TextInput: open=%v confirmed=%d, want false / 1", openSingle, singleConfirmed)
	}
}
