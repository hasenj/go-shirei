package widgets

import (
	"testing"
	"time"

	"go.hasen.dev/shirei"

	. "go.hasen.dev/shirei"
)

func findTooltipAccess(nodes []AccessNode) (AccessNode, bool) {
	for _, n := range nodes {
		if n.Role == "tooltip" {
			return n, true
		}
	}
	return AccessNode{}, false
}

func runOverlayFrame(winSize Vec2, mouse Vec2, action MouseAction, btn MouseButton, scroll Vec2, key KeyCode, mods Modifiers, view func()) FrameOutputData {
	shirei.GetHost().WindowSize = winSize
	prev := shirei.GetInputState().MousePoint
	shirei.GetInputState().MousePoint = mouse
	shirei.GetInputState().MouseButton = btn
	shirei.GetInputState().Modifiers = mods
	fi := shirei.GetFrameInput()
	fi.Mouse = action
	fi.Scroll = scroll
	fi.Key = key
	if prev != mouse {
		fi.Motion = Vec2Sub(mouse, prev)
	}
	return shirei.RunFrameFn(func() {
		shirei.ModAttrs(NoAnimate)
		view()
	})
}

// TestTooltipHoverDelayZeroSpinAndEdgeFlip verifies that hovering a tooltipped
// target schedules a single delayed wakeup (NextFrameDelay > 0, NextFrameRequested == false),
// appears once TooltipDelay elapses with ClickThrough (preserving underlying hover/cursor),
// auto-flips above when near the bottom window edge, and settles back to idle.
func TestTooltipHoverDelayZeroSpinAndEdgeFlip(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	savedDelay := TooltipDelay
	TooltipDelay = 30 * time.Millisecond
	defer func() { TooltipDelay = savedDelay }()

	win := Vec2{400, 200}
	var bottomBtnId ContainerId
	var btnHovered bool
	view := func() {
		Container(Attrs(FixSizeVec(win)), func() {
			Container(Attrs(Float(160, 168), FixSize(80, 26), Cursor(CursorPointer)), func() {
				bottomBtnId = CurrentId()
				btnHovered = IsHovered()
				Tooltip("Save changes")
				Label("Save")
			})
		})
	}

	// Settle initial geometry offscreen.
	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)
	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)

	// Move pointer over bottom button.
	inBtn := Vec2{200, 180}
	out := runOverlayFrame(win, inBtn, 0, MousePrimary, Vec2{}, 0, 0, view)
	if _, ok := findTooltipAccess(out.Access); ok {
		t.Fatal("tooltip must not appear immediately before TooltipDelay")
	}

	// Follow-up frame with no input: must wait via NextFrameDelay without spinning.
	out = runOverlayFrame(win, inBtn, 0, MousePrimary, Vec2{}, 0, 0, view)
	if _, ok := findTooltipAccess(out.Access); ok {
		t.Fatal("tooltip appeared before TooltipDelay elapsed")
	}
	if out.NextFrameRequested {
		t.Fatal("waiting tooltip must not set NextFrameRequested=true (zero spin)")
	}
	if out.NextFrameDelay <= 0 || out.NextFrameDelay > TooltipDelay {
		t.Fatalf("NextFrameDelay = %v, want in (0, %v]", out.NextFrameDelay, TooltipDelay)
	}

	// Wait for delay to elapse and run a frame: tooltip must appear and flip ABOVE button.
	time.Sleep(40 * time.Millisecond)
	out = runOverlayFrame(win, inBtn, 0, MousePrimary, Vec2{}, 0, 0, view)
	tip, ok := findTooltipAccess(out.Access)
	if !ok {
		t.Fatal("tooltip did not appear after TooltipDelay elapsed")
	}
	if tip.Value != "Save changes" {
		t.Fatalf("tooltip value = %q, want %q", tip.Value, "Save changes")
	}

	btnRect := GetScreenRectOf(bottomBtnId)
	if tip.Rect.Origin[1]+tip.Rect.Size[1] > btnRect.Origin[1] {
		t.Fatalf("bottom-edge tooltip should flip above button: tip=%+v btn=%+v", tip.Rect, btnRect)
	}
	if tip.Rect.Origin[0] < 0 || tip.Rect.Origin[1] < 0 ||
		tip.Rect.Origin[0]+tip.Rect.Size[0] > win[0] || tip.Rect.Origin[1]+tip.Rect.Size[1] > win[1] {
		t.Fatalf("tooltip out of viewport bounds: tip=%+v win=%v", tip.Rect, win)
	}

	// Follow-up idle frames: tooltip stays visible with 0% spin, and ClickThrough
	// preserves underlying button hover & CursorPointer!
	out = runOverlayFrame(win, inBtn, 0, MousePrimary, Vec2{}, 0, 0, view)
	if _, ok := findTooltipAccess(out.Access); !ok {
		t.Fatal("tooltip disappeared on follow-up idle frame")
	}
	if out.NextFrameRequested || out.NextFrameDelay != 0 {
		t.Fatalf("visible tooltip must idle: NextFrameRequested=%v NextFrameDelay=%v", out.NextFrameRequested, out.NextFrameDelay)
	}
	if !btnHovered {
		t.Fatal("ClickThrough tooltip must not steal hover from underlying button")
	}
	if out.Cursor != CursorPointer {
		t.Fatalf("ClickThrough tooltip must preserve underlying CursorPointer, got %v", out.Cursor)
	}
}

// TestTooltipWarmSwitchDismissAndNesting verifies warm-group instant switch,
// instant dismissal on click/scroll/key/leave, and innermost-wins nesting
// regardless of parent-before-child or child-before-parent build order.
func TestTooltipWarmSwitchDismissAndNesting(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	savedDelay := TooltipDelay
	savedWarm := TooltipWarmDuration
	TooltipDelay = 25 * time.Millisecond
	TooltipWarmDuration = 500 * time.Millisecond
	defer func() {
		TooltipDelay = savedDelay
		TooltipWarmDuration = savedWarm
	}()

	win := Vec2{500, 300}
	outerAfter := false
	view := func() {
		Container(Attrs(Row, Gap(10), Pad(10)), func() {
			Container(Attrs(FixSize(120, 60), Pad(10)), func() {
				if !outerAfter {
					Tooltip("Outer tip")
				}
				Container(Attrs(FixSize(60, 30)), func() {
					Tooltip("Inner tip")
				})
				if outerAfter {
					Tooltip("Outer tip")
				}
			})
			Button(NoIcon, "Sibling")
			TooltipFor(GetLastId(), "Sibling tip")
		})
	}

	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)

	// Hover inner box (at 10+10+15 = 35, 10+10+10 = 30).
	innerPt := Vec2{35, 30}
	runOverlayFrame(win, innerPt, 0, MousePrimary, Vec2{}, 0, 0, view)
	time.Sleep(35 * time.Millisecond)
	out := runOverlayFrame(win, innerPt, 0, MousePrimary, Vec2{}, 0, 0, view)
	tip, ok := findTooltipAccess(out.Access)
	if !ok || tip.Value != "Inner tip" {
		t.Fatalf("outer-before-inner: got (%v, %q), want Inner tip", ok, tip.Value)
	}

	// Flip call order (outer Tooltip called AFTER child): inner must STILL win!
	outerAfter = true
	out = runOverlayFrame(win, innerPt, 0, MousePrimary, Vec2{}, 0, 0, view)
	tip, ok = findTooltipAccess(out.Access)
	if !ok || tip.Value != "Inner tip" {
		t.Fatalf("outer-after-inner: got (%v, %q), want Inner tip", ok, tip.Value)
	}

	// Move to Sibling within TooltipWarmDuration: must appear IMMEDIATELY without waiting!
	siblingPt := Vec2{160, 24}
	out = runOverlayFrame(win, siblingPt, 0, MousePrimary, Vec2{}, 0, 0, view)
	tip, ok = findTooltipAccess(out.Access)
	if !ok || tip.Value != "Sibling tip" {
		t.Fatalf("warm-group switch: got (%v, %q), want immediate Sibling tip", ok, tip.Value)
	}

	// Click dismisses immediately and stays dismissed while hovering.
	out = runOverlayFrame(win, siblingPt, MouseClick, MousePrimary, Vec2{}, 0, 0, view)
	if _, ok := findTooltipAccess(out.Access); ok {
		t.Fatal("MouseClick must dismiss tooltip immediately")
	}
	time.Sleep(35 * time.Millisecond)
	out = runOverlayFrame(win, siblingPt, 0, MousePrimary, Vec2{}, 0, 0, view)
	if _, ok := findTooltipAccess(out.Access); ok {
		t.Fatal("dismissed tooltip must stay hidden until pointer leaves target")
	}

	// Leave and re-enter outer area (outside inner box): scroll dismisses it.
	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)
	outerOnlyPt := Vec2{115, 55}
	out = runOverlayFrame(win, outerOnlyPt, 0, MousePrimary, Vec2{}, 0, 0, view)
	if tip, ok := findTooltipAccess(out.Access); !ok || tip.Value != "Outer tip" {
		t.Fatalf("warm re-enter outer: got (%v, %q), want Outer tip", ok, tip.Value)
	}
	out = runOverlayFrame(win, outerOnlyPt, 0, MousePrimary, Vec2{0, 20}, 0, 0, view)
	if _, ok := findTooltipAccess(out.Access); ok {
		t.Fatal("Scroll must dismiss tooltip immediately")
	}

	// Leave and re-enter: key press dismisses it.
	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)
	out = runOverlayFrame(win, outerOnlyPt, 0, MousePrimary, Vec2{}, 0, 0, view)
	if _, ok := findTooltipAccess(out.Access); !ok {
		t.Fatal("expected Outer tip to re-appear")
	}
	out = runOverlayFrame(win, outerOnlyPt, 0, MousePrimary, Vec2{}, KeyEscape, 0, view)
	if _, ok := findTooltipAccess(out.Access); ok {
		t.Fatal("Key press must dismiss tooltip immediately")
	}
}

// TestTooltipFocusRevealAndModalOverlay verifies keyboard-focus reveal via
// IdHasVisibleFocus, resilience to pointer motion elsewhere, and rendering
// inside a Modal via RegisterOverlayPopup.
func TestTooltipFocusRevealAndModalOverlay(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	win := Vec2{400, 300}
	showModal := false
	view := func() {
		Container(Attrs(Pad(16), Gap(8)), func() {
			Container(Attrs(FixSize(100, 30), Focusable), func() {
				TooltipExt("Keyboard help", TooltipAttrs{Delay: -1})
				Label("Focus target")
			})
		})
		if showModal {
			Modal(200, func() { showModal = false }, func() {
				Container(Attrs(FixSize(120, 30), Focusable), func() {
					TooltipExt("Modal tip", TooltipAttrs{Delay: -1})
					Label("Inside modal")
				})
			})
		}
	}

	// Initial frame + Tab focuses the button with visible focus indicator.
	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)
	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, KeyTab, 0, view)
	out := runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)
	tip, ok := findTooltipAccess(out.Access)
	if !ok || tip.Value != "Keyboard help" {
		t.Fatalf("keyboard focus reveal: got (%v, %q), want Keyboard help", ok, tip.Value)
	}

	// Moving pointer to unrelated empty area must keep the focused tooltip visible.
	out = runOverlayFrame(win, Vec2{350, 250}, 0, MousePrimary, Vec2{}, 0, 0, view)
	tip, ok = findTooltipAccess(out.Access)
	if !ok || tip.Value != "Keyboard help" {
		t.Fatalf("focus tooltip after moving pointer away: got (%v, %q), want Keyboard help", ok, tip.Value)
	}

	// Opening a Modal and focusing its child shows the tooltip via overlayPopupSources.
	showModal = true
	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)
	runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, KeyTab, 0, view)
	out = runOverlayFrame(win, offscreen, 0, MousePrimary, Vec2{}, 0, 0, view)
	tip, ok = findTooltipAccess(out.Access)
	if !ok || tip.Value != "Modal tip" {
		t.Fatalf("tooltip inside Modal: got (%v, %q), want Modal tip", ok, tip.Value)
	}
}
