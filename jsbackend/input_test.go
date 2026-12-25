package jsbackend

import (
	"slices"
	"testing"
	"time"

	"go.hasen.dev/shirei"
)

func clearFrameInput() {
	*shirei.GetFrameInput() = shirei.FrameInputData{}
}

// TestWheelPixelModePositiveIsScrollDown: browser WheelEvent positive deltaY
// means scroll down; that must map to positive FrameInput.Scroll.Y (same as
// X11 wheel-down). Negating to "match Cocoa" inverts trackpad/page feel.
func TestWheelPixelModePositiveIsScrollDown(t *testing.T) {
	shirei.ResetInputSession()
	a := newInputAccum(false)

	a.wheel(0, 40, 0, false) // deltaMode pixel
	a.sample()
	if got := shirei.GetFrameInput().Scroll; got != (shirei.Vec2{0, 40}) {
		t.Fatalf("Scroll = %v, want {0, 40}", got)
	}

	clearFrameInput()
	a.wheel(-12, -8, 0, false)
	a.sample()
	if got := shirei.GetFrameInput().Scroll; got != (shirei.Vec2{-12, -8}) {
		t.Fatalf("Scroll = %v, want {-12, -8}", got)
	}
}

// TestWheelLineModeScales: deltaMode 1 (line) multiplies by 16 before sample.
func TestWheelLineModeScales(t *testing.T) {
	shirei.ResetInputSession()
	a := newInputAccum(false)

	a.wheel(0, 3, 1, false) // 3 lines → 48 px
	a.sample()
	if got := shirei.GetFrameInput().Scroll; got != (shirei.Vec2{0, 48}) {
		t.Fatalf("Scroll = %v, want {0, 48}", got)
	}
}

// TestWheelAccumulatesAcrossEvents: multiple wheel events before sample sum.
func TestWheelAccumulatesAcrossEvents(t *testing.T) {
	shirei.ResetInputSession()
	a := newInputAccum(false)

	a.wheel(0, 10, 0, false)
	a.wheel(0, 15, 0, false)
	a.sample()
	if got := shirei.GetFrameInput().Scroll; got != (shirei.Vec2{0, 25}) {
		t.Fatalf("Scroll = %v, want {0, 25}", got)
	}

	clearFrameInput()
	a.sample()
	if got := shirei.GetFrameInput().Scroll; got != (shirei.Vec2{}) {
		t.Fatalf("second sample Scroll = %v, want zero", got)
	}
}

// TestWheelShiftFallback: Firefox delivers Shift+Wheel as deltaY != 0 with
// shiftKey=true (must redirect to X), whereas Chromium pre-translates to
// deltaX != 0, deltaY == 0 (must not double-swap or zero X). Diagonal 2D
// trackpad swipes and Ctrl+Shift chords stay untouched.
func TestWheelShiftFallback(t *testing.T) {
	shirei.ResetInputSession()
	a := newInputAccum(false)

	// Firefox case: Shift + vertical wheel -> horizontal
	a.wheel(0, 32, 0, true)
	a.sample()
	if got := shirei.GetFrameInput().Scroll; got != (shirei.Vec2{32, 0}) {
		t.Fatalf("Firefox Shift+Wheel Scroll = %v, want {32, 0}", got)
	}

	// Chrome case: already translated to deltaX -> stays {32, 0}
	clearFrameInput()
	a.wheel(32, 0, 0, true)
	a.sample()
	if got := shirei.GetFrameInput().Scroll; got != (shirei.Vec2{32, 0}) {
		t.Fatalf("Chrome Shift+Wheel Scroll = %v, want {32, 0}", got)
	}

	// Diagonal trackpad swipe with Shift held -> preserves both axes
	clearFrameInput()
	a.wheel(12, 20, 0, true)
	a.sample()
	if got := shirei.GetFrameInput().Scroll; got != (shirei.Vec2{12, 20}) {
		t.Fatalf("diagonal Shift+Wheel Scroll = %v, want {12, 20}", got)
	}

	// Ctrl+Shift chord -> stays vertical
	clearFrameInput()
	a.setMods(true, true, false, false)
	a.wheel(0, 32, 0, true)
	a.sample()
	if got := shirei.GetFrameInput().Scroll; got != (shirei.Vec2{0, 32}) {
		t.Fatalf("Ctrl+Shift+Wheel Scroll = %v, want {0, 32}", got)
	}
}

// TestMotionAccumulatedFromSamplePoints pins FrameInput.Motion: each sample
// after the first reports the delta from the previous sample point. Drag-drop
// and other Motion consumers rely on this; the old shell never set Motion.
func TestMotionAccumulatedFromSamplePoints(t *testing.T) {
	shirei.ResetInputSession()
	a := newInputAccum(false)

	a.setPoint(10, 20)
	a.sample()
	if m := shirei.GetFrameInput().Motion; m != (shirei.Vec2{}) {
		t.Fatalf("first sample Motion = %v, want zero", m)
	}
	if p := shirei.GetInputState().MousePoint; p != (shirei.Vec2{10, 20}) {
		t.Fatalf("MousePoint = %v, want {10,20}", p)
	}

	clearFrameInput()
	a.setPoint(40, 50)
	a.sample()
	want := shirei.Vec2{30, 30}
	if m := shirei.GetFrameInput().Motion; m != want {
		t.Fatalf("Motion = %v, want %v", m, want)
	}
	if p := shirei.GetInputState().MousePoint; p != (shirei.Vec2{40, 50}) {
		t.Fatalf("MousePoint = %v, want {40,50}", p)
	}
}

// TestPrimaryReleaseOutsideCanvasStillDeliversRelease: pointer capture on the
// DOM is what ensures primaryUp arrives after a drag outside the canvas; the
// accumulator must not drop that release based on coordinates (regression for
// stuck IsActive / drag-drop when the shell forgets to feed up).
func TestPrimaryReleaseOutsideCanvasStillDeliversRelease(t *testing.T) {
	shirei.ResetInputSession()
	a := newInputAccum(false)

	a.setPoint(100, 100)
	a.primaryDown()
	a.sample()
	if shirei.GetFrameInput().Mouse != shirei.MouseClick {
		t.Fatalf("down: Mouse = %v, want MouseClick", shirei.GetFrameInput().Mouse)
	}

	clearFrameInput()
	// Pointer moved outside the logical canvas; up still arrives (capture).
	a.setPoint(-20, 500)
	a.primaryUp()
	a.sample()
	if shirei.GetFrameInput().Mouse != shirei.MouseRelease {
		t.Fatalf("up outside: Mouse = %v, want MouseRelease", shirei.GetFrameInput().Mouse)
	}
	if p := shirei.GetInputState().MousePoint; p != (shirei.Vec2{-20, 500}) {
		t.Fatalf("MousePoint after outside up = %v", p)
	}
}

// TestCompositionSuppressesFrameKey: during IME composition, Backspace/arrows
// must not set FrameInput.Key (textinput trusts the backend and would delete
// from the document while the IME still owns the preedit).
func TestCompositionSuppressesFrameKey(t *testing.T) {
	shirei.ResetInputSession()
	a := newInputAccum(false)

	a.compositionStart()
	a.compositionUpdate("に")
	a.setMods(false, false, false, false)
	if a.keyDown("Backspace") {
		t.Fatal("Backspace during composition should not preventDefault via key path")
	}
	a.sample()
	if shirei.GetFrameInput().Key != 0 {
		t.Fatalf("Key = %v during composition, want 0", shirei.GetFrameInput().Key)
	}
	if shirei.GetInputState().Composition != "に" {
		t.Fatalf("Composition = %q, want に", shirei.GetInputState().Composition)
	}

	clearFrameInput()
	a.compositionEnd("日")
	a.sample()
	if shirei.GetFrameInput().Key != 0 {
		t.Fatalf("Key after composition end = %v, want 0", shirei.GetFrameInput().Key)
	}
	if shirei.GetFrameInput().Text != "日" {
		t.Fatalf("Text = %q, want 日", shirei.GetFrameInput().Text)
	}
	if shirei.GetInputState().Composition != "" {
		t.Fatalf("Composition still set: %q", shirei.GetInputState().Composition)
	}

	// After composition, Backspace is a normal edit key again.
	clearFrameInput()
	a.keyDown("Backspace")
	a.sample()
	if shirei.GetFrameInput().Key != shirei.KeyDeleteBackward {
		t.Fatalf("Key = %v, want KeyDeleteBackward", shirei.GetFrameInput().Key)
	}
}

// TestSpaceDeliversAsFrameKey: Space must appear on FrameInput.Key for hotkeys
// (games jump, etc.). Typed space still also arrives as Text via beforeinput
// when the hidden field is focused; editdecode ignores KeySpace for insert.
// preventDefault is false so beforeinput can still deliver " " into text fields.
func TestSpaceDeliversAsFrameKey(t *testing.T) {
	shirei.ResetInputSession()
	a := newInputAccum(false)
	a.setMods(false, false, false, false)
	if a.keyDown("Space") {
		t.Fatal("Space must not preventDefault (would block beforeinput space)")
	}
	a.sample()
	if shirei.GetFrameInput().Key != shirei.KeySpace {
		t.Fatalf("Key = %v, want KeySpace", shirei.GetFrameInput().Key)
	}
}

// TestMetaMapsToKeyCommandOnAppleHost: Cocoa uses KeyCommand for ⌘; web-Mac
// must put KeyCommand in DownKeys, not KeySuper.
func TestMetaMapsToKeyCommandOnAppleHost(t *testing.T) {
	if got := mapCode("MetaLeft", true); got != shirei.KeyCommand {
		t.Fatalf("apple MetaLeft = %v, want KeyCommand", got)
	}
	if got := mapCode("MetaRight", true); got != shirei.KeyCommand {
		t.Fatalf("apple MetaRight = %v, want KeyCommand", got)
	}
	if got := mapCode("MetaLeft", false); got != shirei.KeySuper {
		t.Fatalf("non-apple MetaLeft = %v, want KeySuper", got)
	}

	shirei.ResetInputSession()
	a := newInputAccum(true)
	a.setMods(false, false, false, true)
	a.keyDown("MetaLeft")
	a.sample()
	if !slices.Contains(shirei.GetInputState().DownKeys, shirei.KeyCommand) {
		t.Fatalf("DownKeys = %v, want KeyCommand", shirei.GetInputState().DownKeys)
	}
	if shirei.GetInputState().Modifiers&shirei.ModCmd == 0 {
		t.Fatal("mods missing ModCmd on apple meta")
	}
	if shirei.GetInputState().Modifiers&shirei.ModSuper != 0 {
		t.Fatal("mods must not set ModSuper on apple meta")
	}
}

// TestCmdADeliversEditShortcut: primary-mod letter chords set FrameInput.Key
// and request preventDefault so the browser does not select-all the page.
func TestCmdADeliversEditShortcut(t *testing.T) {
	shirei.ResetInputSession()
	a := newInputAccum(true)
	a.setMods(false, false, false, true) // meta → ModCmd
	if !a.keyDown("KeyA") {
		t.Fatal("Cmd+A should preventDefault")
	}
	a.sample()
	if shirei.GetFrameInput().Key != shirei.KeyA {
		t.Fatalf("Key = %v, want KeyA", shirei.GetFrameInput().Key)
	}
	if shirei.GetInputState().Modifiers&shirei.ModCmd == 0 {
		t.Fatal("expected ModCmd")
	}
}

// TestDOMButtonMappingAndHeldMask verifies DOM button 0/2/1 mapping,
// same-button click+release coalescing, multi-button heldMask tracking, and
// HasSecondaryTargetAt gating for the canvas contextmenu listener.
func TestDOMButtonMappingAndHeldMask(t *testing.T) {
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	if btn, ok := mapDOMButton(0); !ok || btn != shirei.MousePrimary {
		t.Fatalf("DOM button 0 = (%v, %v), want Primary", btn, ok)
	}
	if btn, ok := mapDOMButton(2); !ok || btn != shirei.MouseSecondary {
		t.Fatalf("DOM button 2 = (%v, %v), want Secondary", btn, ok)
	}
	if btn, ok := mapDOMButton(1); !ok || btn != shirei.MouseTertiary {
		t.Fatalf("DOM button 1 = (%v, %v), want Tertiary", btn, ok)
	}
	if _, ok := mapDOMButton(4); ok {
		t.Fatal("unmapped DOM button 4 should return ok=false")
	}

	a := newInputAccum(false)

	// Quick right-click (down+up before next rAF) coalesces to Click|Release on Secondary.
	a.buttonDown(shirei.MouseSecondary)
	a.buttonUp(shirei.MouseSecondary)
	a.sample()
	if shirei.GetFrameInput().Mouse != (shirei.MouseClick | shirei.MouseRelease) {
		t.Fatalf("quick right-click Mouse = %v, want Click|Release", shirei.GetFrameInput().Mouse)
	}
	if shirei.GetInputState().MouseButton != shirei.MouseSecondary {
		t.Fatalf("quick right-click MouseButton = %v, want Secondary", shirei.GetInputState().MouseButton)
	}
	if a.anyHeld() {
		t.Fatal("quick right-click should leave heldMask empty")
	}

	// Primary held while secondary clicks+releases: heldMask preserves Primary.
	clearFrameInput()
	a.buttonDown(shirei.MousePrimary)
	a.sample()
	if !a.isHeld(shirei.MousePrimary) {
		t.Fatal("primary should be held")
	}

	clearFrameInput()
	a.buttonDown(shirei.MouseSecondary)
	a.buttonUp(shirei.MouseSecondary)
	a.sample()
	if shirei.GetInputState().MouseButton != shirei.MouseSecondary {
		t.Fatalf("interleaved secondary MouseButton = %v, want Secondary", shirei.GetInputState().MouseButton)
	}
	if !a.isHeld(shirei.MousePrimary) || a.isHeld(shirei.MouseSecondary) {
		t.Fatalf("heldMask after secondary click during primary hold: prim=%v sec=%v",
			a.isHeld(shirei.MousePrimary), a.isHeld(shirei.MouseSecondary))
	}

	// Idle tick while primary still held restores MouseButton to Primary.
	clearFrameInput()
	a.sample()
	if shirei.GetInputState().MouseButton != shirei.MousePrimary {
		t.Fatalf("held tick MouseButton = %v, want Primary", shirei.GetInputState().MouseButton)
	}

	clearFrameInput()
	a.buttonUp(shirei.MousePrimary)
	a.sample()
	if shirei.GetFrameInput().Mouse != shirei.MouseRelease || shirei.GetInputState().MouseButton != shirei.MousePrimary {
		t.Fatalf("primary release: Mouse=%v Button=%v", shirei.GetFrameInput().Mouse, shirei.GetInputState().MouseButton)
	}
	if a.anyHeld() {
		t.Fatal("all buttons released: anyHeld should be false")
	}

	// Verify HasSecondaryTargetAt matches SecondaryTarget containers and ignores background.
	shirei.GetHost().WindowSize = shirei.Vec2{300, 200}
	shirei.RunFrameFn(func() {
		shirei.Container(shirei.Attrs(shirei.FixSize(300, 200)), func() {
			shirei.Container(shirei.Attrs(shirei.FixSize(100, 50), shirei.SecondaryTarget), func() {})
		})
	})
	if !shirei.HasSecondaryTargetAt(shirei.Vec2{20, 20}) {
		t.Fatal("expected HasSecondaryTargetAt=true inside SecondaryTarget container")
	}
	if shirei.HasSecondaryTargetAt(shirei.Vec2{250, 150}) {
		t.Fatal("expected HasSecondaryTargetAt=false on untargeted canvas background")
	}
}

func TestPointerLeaveNoJumpAndDragGuard(t *testing.T) {
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	a := newInputAccum(false)
	a.setPoint(80, 90)
	a.sample()

	// Leave with no button held -> parks at (-1, -1) with zero Motion.
	clearFrameInput()
	a.leave()
	a.sample()
	if got := shirei.GetInputState().MousePoint; got != (shirei.Vec2{-1, -1}) {
		t.Fatalf("after leave MousePoint = %v, want {-1 -1}", got)
	}
	if got := shirei.GetFrameInput().Motion; got != (shirei.Vec2{}) {
		t.Fatalf("after leave Motion = %v, want {0 0}", got)
	}

	// Re-entry must not emit a jump from (-1, -1).
	clearFrameInput()
	a.setPoint(200, 150)
	a.sample()
	if got := shirei.GetInputState().MousePoint; got != (shirei.Vec2{200, 150}) {
		t.Fatalf("after re-entry MousePoint = %v, want {200 150}", got)
	}
	if got := shirei.GetFrameInput().Motion; got != (shirei.Vec2{}) {
		t.Fatalf("re-entry Motion = %v, want {0 0}", got)
	}

	// Leave while button held is ignored.
	clearFrameInput()
	a.primaryDown()
	a.leave()
	a.sample()
	if got := shirei.GetInputState().MousePoint; got != (shirei.Vec2{200, 150}) {
		t.Fatalf("leave while held clobbered MousePoint = %v", got)
	}
}

func TestDroppedFilesSingleFrameFlush(t *testing.T) {
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	a := newInputAccum(false)
	a.setPointNoJump(42, 64)
	a.dropFiles([]string{"photo.png", "", "notes.md"})
	a.sample()

	if got := shirei.GetInputState().MousePoint; got != (shirei.Vec2{42, 64}) {
		t.Fatalf("drop MousePoint = %v, want {42 64}", got)
	}
	if got := shirei.GetFrameInput().Motion; got != (shirei.Vec2{}) {
		t.Fatalf("drop Motion = %v, want {0 0}", got)
	}
	want := []string{"photo.png", "notes.md"}
	if !slices.Equal(shirei.GetFrameInput().DroppedFiles, want) {
		t.Fatalf("DroppedFiles = %v, want %v", shirei.GetFrameInput().DroppedFiles, want)
	}

	clearFrameInput()
	a.sample()
	if len(shirei.GetFrameInput().DroppedFiles) != 0 {
		t.Fatalf("second frame DroppedFiles = %v, want empty", shirei.GetFrameInput().DroppedFiles)
	}
}

func TestMultiTouchSlotsAndSameTickBeganEnded(t *testing.T) {
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	a := newInputAccum(false)
	t0 := time.Unix(1000, 0)

	// Finger 1 stays active; finger 2 begins and ends before next sample.
	a.touchBeginAt(1, 10, 20, t0)
	a.touchBeginAt(2, 50, 60, t0.Add(2*time.Millisecond))
	a.touchEndAt(2, 52, 62, t0.Add(5*time.Millisecond))
	a.sampleAt(t0.Add(8 * time.Millisecond))

	fi := shirei.GetFrameInput()
	in := shirei.GetInputState()
	if fi.TouchesBeganCount != 2 {
		t.Fatalf("TouchesBeganCount = %d, want 2", fi.TouchesBeganCount)
	}
	if fi.TouchesEndedCount != 1 {
		t.Fatalf("TouchesEndedCount = %d, want 1", fi.TouchesEndedCount)
	}
	if fi.TouchesEnded[0] != fi.TouchesBegan[1] {
		t.Fatalf("ended touch ID %d != second began ID %d", fi.TouchesEnded[0], fi.TouchesBegan[1])
	}
	activeCount := 0
	for _, ti := range in.Touches {
		if ti.Active {
			activeCount++
		}
	}
	if activeCount != 1 {
		t.Fatalf("active touch count = %d, want 1", activeCount)
	}
}

func TestTouchTapReleaseRetainsHoverUntilAfterFrame(t *testing.T) {
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	a := newInputAccum(false)
	t0 := time.Unix(2000, 0)
	shirei.GetHost().WindowSize = shirei.Vec2{200, 200}

	// Tap at (50, 50). Run one initial layout frame so the container exists
	// before the tap, matching a real app with one shared FrameFn.
	var clicked bool
	var hoveredOnRelease bool
	frameFn := func() {
		shirei.Container(shirei.Attrs(shirei.FixSize(100, 100)), func() {
			if shirei.GetFrameInput().Mouse.Has(shirei.MouseRelease) {
				hoveredOnRelease = shirei.IsHovered()
			}
			if shirei.PressAction() {
				clicked = true
			}
		})
	}
	shirei.RunFrameFn(frameFn)

	a.touchBeginAt(1, 50, 50, t0)
	a.touchEndAt(1, 52, 51, t0.Add(20*time.Millisecond))

	// Frame 1: MouseClick delivered with MouseFromTouch=true and MousePoint inside target.
	a.sampleAt(t0.Add(20 * time.Millisecond))
	shirei.RunFrameFn(frameFn)
	a.afterFrame()
	if clicked {
		t.Fatal("tap should not fire release before clickHoldDuration")
	}
	if !shirei.GetInputState().MouseFromTouch {
		t.Fatal("expected MouseFromTouch=true during tap hold")
	}

	// Frame 2 (after 100ms hold): MouseRelease fires while MousePoint is STILL inside target!
	a.sampleAt(t0.Add(130 * time.Millisecond))
	shirei.RunFrameFn(frameFn)
	if !hoveredOnRelease || !clicked {
		t.Fatalf("expected tap release frame to hover & click (hovered=%v, clicked=%v)", hoveredOnRelease, clicked)
	}

	// afterFrame parks MousePoint offscreen so hover clears on the next frame.
	a.afterFrame()
	if got := shirei.GetInputState().MousePoint; got != (shirei.Vec2{-1, -1}) {
		t.Fatalf("afterFrame MousePoint = %v, want {-1 -1}", got)
	}
}

func TestTouchScrollFlingDecayAndInterrupt(t *testing.T) {
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	a := newInputAccum(false)
	t0 := time.Unix(3000, 0)

	// Begin at (100, 200), drag upward past slop -> positive scrollY.
	a.touchBeginAt(1, 100, 200, t0)
	a.touchMoveAt(1, 100, 195, t0.Add(10*time.Millisecond)) // within slop
	a.sampleAt(t0.Add(10 * time.Millisecond))
	if shirei.GetFrameInput().Scroll != (shirei.Vec2{}) {
		t.Fatalf("within-slop scroll = %v, want zero", shirei.GetFrameInput().Scroll)
	}

	clearFrameInput()
	a.touchMoveAt(1, 100, 170, t0.Add(20*time.Millisecond)) // crosses slop (-25 dy -> +25 scrollY)
	a.touchMoveAt(1, 100, 130, t0.Add(36*time.Millisecond)) // fast upward swipe
	a.sampleAt(t0.Add(36 * time.Millisecond))
	if shirei.GetFrameInput().Scroll[1] <= 50 {
		t.Fatalf("scrollY during swipe = %v, want > 50", shirei.GetFrameInput().Scroll[1])
	}
	// MousePoint stays anchored at touchOrigin during scroll.
	if got := shirei.GetInputState().MousePoint; got != (shirei.Vec2{100, 200}) {
		t.Fatalf("MousePoint during scroll = %v, want {100 200}", got)
	}

	// Lift finger -> enters fling coasting.
	clearFrameInput()
	a.touchEndAt(1, 100, 130, t0.Add(40*time.Millisecond))
	if a.touchState != touchFling {
		t.Fatalf("touchState after fast swipe = %v, want touchFling", a.touchState)
	}
	a.sampleAt(t0.Add(56 * time.Millisecond))
	coast1 := shirei.GetFrameInput().Scroll[1]
	if coast1 <= 0 {
		t.Fatalf("fling frame 1 scrollY = %v, want > 0", coast1)
	}

	clearFrameInput()
	a.sampleAt(t0.Add(72 * time.Millisecond))
	coast2 := shirei.GetFrameInput().Scroll[1]
	if coast2 <= 0 || coast2 >= coast1 {
		t.Fatalf("fling frame 2 scrollY = %v, want decaying positive (< %v)", coast2, coast1)
	}

	// New touch interrupts fling cleanly.
	clearFrameInput()
	a.touchBeginAt(2, 120, 120, t0.Add(80*time.Millisecond))
	if a.touchState != touchPending {
		t.Fatalf("touchState after fling interrupt = %v, want touchPending", a.touchState)
	}
	a.sampleAt(t0.Add(96 * time.Millisecond))
	if shirei.GetFrameInput().Scroll != (shirei.Vec2{}) {
		t.Fatalf("scroll after fling interrupt = %v, want zero", shirei.GetFrameInput().Scroll)
	}
}
