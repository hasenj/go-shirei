package shirei

import (
	"testing"
	"time"
)

// TestClickStreakDetection pins the core double-click rule: a click within
// DoubleClickInterval and DoubleClickSlop of the previous one continues the
// streak; breaking either resets to 1. Test frames run back to back (well
// inside the interval), so time-expiry is exercised by shrinking the
// tunable rather than sleeping.
// TestInputRequestsFollowUp: a pass that saw pointer/key/text/wheel/touch
// asks for exactly one more produce, then idles.
func TestInputRequestsFollowUp(t *testing.T) {
	ResetInputSession()
	ui.Host.WindowSize = Vec2{400, 300}
	empty := func() { RunFrameFn(func() {}) }
	for i := 0; i < 3; i++ {
		empty()
	}
	ui.Host.FrameInput.Mouse = MouseClick
	out := RunFrameFn(func() {})
	if !out.NextFrameRequested {
		t.Fatal("input frame must request one follow-up produce")
	}
	out = RunFrameFn(func() {})
	if out.NextFrameRequested {
		t.Fatal("follow-up with no input must idle")
	}
}

func TestClickStreakDetection(t *testing.T) {
	ResetInputSession()
	ui.Host.WindowSize = Vec2{400, 300}
	scope := new(int)

	click := func(at Vec2) int {
		ui.Host.Input.MousePoint = at
		ui.Host.FrameInput.Mouse = MouseClick
		var count int
		RunFrameFn(func() {
			ContainerWithKey(scope, AttrSet{}, func() {
				count = ui.Host.FrameInput.ClickCount
			})
		})
		return count
	}

	p := Vec2{100, 100}
	if got := click(p); got != 1 {
		t.Errorf("first click: ClickCount = %d, want 1", got)
	}
	if got := click(p); got != 2 {
		t.Errorf("second click same spot: ClickCount = %d, want 2", got)
	}
	if got := click(p); got != 3 {
		t.Errorf("third click same spot: ClickCount = %d, want 3", got)
	}

	// moving beyond the slop breaks the streak
	if got := click(Vec2{200, 100}); got != 1 {
		t.Errorf("click far away: ClickCount = %d, want 1", got)
	}
	// a nudge within the slop continues it
	if got := click(Vec2{200 + DoubleClickSlop - 1, 100}); got != 2 {
		t.Errorf("click within slop: ClickCount = %d, want 2", got)
	}

	// expiring the interval breaks the streak
	saved := DoubleClickInterval
	DoubleClickInterval = time.Nanosecond
	defer func() { DoubleClickInterval = saved }()
	if got := click(Vec2{200 + DoubleClickSlop - 1, 100}); got != 1 {
		t.Errorf("click after interval expiry: ClickCount = %d, want 1", got)
	}
}

// TestPressActionCompletesWhenPressAndReleaseShareAFrame: FrameInput.Mouse
// can carry both bits. PressAction arms on the press and fires on the
// release inside that one frame. A press alone still only captures, and a
// later release still completes the gesture.
func TestPressActionCompletesWhenPressAndReleaseShareAFrame(t *testing.T) {
	ResetInputSession()
	defer ResetInputSession()
	ui.Host.WindowSize = Vec2{200, 100}

	var clicked, active bool
	view := func() {
		Container(Attrs(FixSize(80, 40)), func() {
			clicked = PressAction()
			active = IsActive()
		})
	}
	RunFrameFn(view)

	ui.Host.Input.MousePoint = Vec2{10, 10}
	ui.Host.FrameInput.Mouse = MouseClick | MouseRelease
	RunFrameFn(view)
	if !clicked {
		t.Fatal("press and release in one frame did not complete PressAction")
	}
	if active {
		t.Fatal("same-frame release should leave the container inactive")
	}

	ui.Host.FrameInput.Mouse = MouseClick
	RunFrameFn(view)
	if clicked {
		t.Fatal("press alone completed PressAction")
	}
	if !active {
		t.Fatal("press alone should capture the container")
	}

	ui.Host.FrameInput.Mouse = MouseRelease
	RunFrameFn(view)
	if !clicked {
		t.Fatal("release on a later frame did not complete PressAction")
	}
	if active {
		t.Fatal("release should clear the capture")
	}
}

// TestRequestOpenURLMirroredToOutput: Host.OpenURL is copied into FrameOutputData
// and cleared after the pass (same as Copy/Paste).
func TestRequestOpenURLMirroredToOutput(t *testing.T) {
	out := RunFrameFn(func() {
		RequestOpenURL("https://example.com/a")
		RequestOpenURL("https://example.com/b") // last wins
	})
	if out.OpenURL != "https://example.com/b" {
		t.Fatalf("OpenURL=%q want last write", out.OpenURL)
	}
	if GetHost().OpenURL != "" {
		t.Fatal("Host.OpenURL should be cleared after frame")
	}
	out = RunFrameFn(func() {})
	if out.OpenURL != "" {
		t.Fatalf("stale OpenURL leaked: %q", out.OpenURL)
	}
}

// TestWantsKeyboardEarnsKeep: flag is cleared each frame pass and only stays
// true if something called WantKeyboard during that pass. Backends read it
// after RunFrameFn.
func TestWantsKeyboardEarnsKeep(t *testing.T) {
	ResetInputSession()
	ui.Host.WindowSize = Vec2{200, 100}
	scope := new(int)

	RunFrameFn(func() {
		ContainerWithKey(scope, AttrSet{}, func() {
			WantKeyboard()
		})
	})
	if !ui.Host.WantsKeyboard {
		t.Fatal("WantKeyboard during frame should leave ui.Host.WantsKeyboard true after RunFrameFn")
	}

	RunFrameFn(func() {
		ContainerWithKey(scope, AttrSet{}, func() {
			// intentionally not WantKeyboard
		})
	})
	if ui.Host.WantsKeyboard {
		t.Fatal("next frame without WantKeyboard must clear the flag")
	}

	ui.Host.WantsKeyboard = true // stale external set
	RunFrameFn(func() {
		ContainerWithKey(scope, AttrSet{}, func() {})
	})
	if ui.Host.WantsKeyboard {
		t.Fatal("pass start must clear a stale ui.Host.WantsKeyboard")
	}
}

// TestMouseButtonIsolationAndCaptureSlots verifies that primary helpers ignore
// secondary clicks, FocusOnClick ignores secondary clicks, alternating buttons
// reset ClickCount, and simultaneous primary + secondary PressActionButton
// captures stay isolated in their own active slots.
func TestMouseButtonIsolationAndCaptureSlots(t *testing.T) {
	ResetInputSession()
	defer ResetInputSession()
	ui.Host.WindowSize = Vec2{300, 200}

	var boxId ContainerId
	var primClicked, secClicked, primPressed, secPressed, secDbl bool
	var primActive, secActive, hasFocus bool
	var clickCount int

	view := func() {
		boxId = Container(Attrs(FixSize(120, 60), Focusable), func() {
			FocusOnClick()
			primClicked = IsClicked()
			secClicked = IsSecondaryClicked()
			secDbl = IsDoubleClickedButton(MouseSecondary)
			primPressed = PressAction()
			secPressed = PressActionButton(MouseSecondary)
			primActive = IsActive()
			secActive = IsActiveButton(MouseSecondary)
			hasFocus = HasFocus()
			clickCount = ui.Host.FrameInput.ClickCount
		})
	}
	RunFrameFn(view)

	// Right-click down: must NOT fire primary click/press or take focus.
	ui.Host.Input.MousePoint = Vec2{30, 30}
	ui.Host.Input.MouseButton = MouseSecondary
	ui.Host.FrameInput.Mouse = MouseClick
	RunFrameFn(view)
	if primClicked || primPressed || primActive || hasFocus {
		t.Fatalf("secondary click leaked to primary/focus: primClicked=%v primPressed=%v primActive=%v hasFocus=%v",
			primClicked, primPressed, primActive, hasFocus)
	}
	if !secClicked || !secActive || clickCount != 1 {
		t.Fatalf("secondary click state: secClicked=%v secActive=%v clickCount=%d", secClicked, secActive, clickCount)
	}
	if !HasSecondaryTargetAt(Vec2{30, 30}) {
		t.Fatal("container with secondary click helpers should report HasSecondaryTargetAt=true")
	}
	if HasSecondaryTargetAt(Vec2{250, 150}) {
		t.Fatal("untargeted background should report HasSecondaryTargetAt=false")
	}

	// Right-click release completes secondary press.
	ui.Host.Input.MouseButton = MouseSecondary
	ui.Host.FrameInput.Mouse = MouseRelease
	RunFrameFn(view)
	if !secPressed || secActive || primPressed {
		t.Fatalf("secondary release: secPressed=%v secActive=%v primPressed=%v", secPressed, secActive, primPressed)
	}

	// Second right-click at same spot continues secondary click streak (ClickCount=2).
	ui.Host.Input.MouseButton = MouseSecondary
	ui.Host.FrameInput.Mouse = MouseClick | MouseRelease
	RunFrameFn(view)
	if !secDbl || clickCount != 2 {
		t.Fatalf("second secondary click: secDbl=%v clickCount=%d, want true, 2", secDbl, clickCount)
	}

	// Primary click immediately after at same spot must reset ClickCount to 1 (different button).
	ui.Host.Input.MouseButton = MousePrimary
	ui.Host.FrameInput.Mouse = MouseClick
	RunFrameFn(view)
	if clickCount != 1 || !primClicked || !primActive || !hasFocus {
		t.Fatalf("primary click after secondary: clickCount=%d primClicked=%v primActive=%v hasFocus=%v",
			clickCount, primClicked, primActive, hasFocus)
	}
	if !IdHasFocus(boxId) {
		t.Fatal("primary FocusOnClick should focus box")
	}

	// While primary drag is held active, a secondary click+release must NOT disturb primary capture!
	ui.Host.Input.MouseButton = MouseSecondary
	ui.Host.FrameInput.Mouse = MouseClick | MouseRelease
	RunFrameFn(view)
	if !primActive || primPressed {
		t.Fatalf("secondary click disturbed primary capture: primActive=%v primPressed=%v", primActive, primPressed)
	}
	if !secPressed || secActive {
		t.Fatalf("secondary click during primary hold: secPressed=%v secActive=%v", secPressed, secActive)
	}

	// Finally releasing primary completes the primary press.
	ui.Host.Input.MouseButton = MousePrimary
	ui.Host.FrameInput.Mouse = MouseRelease
	RunFrameFn(view)
	if !primPressed || primActive {
		t.Fatalf("primary release after interleaved secondary: primPressed=%v primActive=%v", primPressed, primActive)
	}
}

// TestRequestNextFrameAfterZeroSpinAndCancel verifies that RequestNextFrameAfter
// schedules a single delayed wakeup without spinning, cancels cleanly if a later
// frame stops asking, and sets FrameRequested when the timer elapses.
func TestRequestNextFrameAfterZeroSpinAndCancel(t *testing.T) {
	// Run against an isolated UI so an async background system-font scan
	// calling RequestNextFrame() on activeUI cannot flake the cancel check.
	u := NewUI()
	prev := ui
	ui = u
	defer func() {
		cancelWakeTimer(u)
		ui = prev
	}()
	ui.Host.WindowSize = Vec2{200, 100}

	wantDelay := 25 * time.Millisecond
	view := func() {
		if wantDelay > 0 {
			RequestNextFrameAfter(wantDelay)
		}
	}

	// Settle initial empty surface hash.
	RunFrameFn(func() {})
	RunFrameFn(func() {})

	// Arm a delayed wake: must report NextFrameRequested=false and NextFrameDelay>0.
	out := RunFrameFn(view)
	if out.NextFrameRequested {
		t.Fatal("delayed wake must not spin NextFrameRequested=true")
	}
	if out.NextFrameDelay != 25*time.Millisecond {
		t.Fatalf("NextFrameDelay = %v, want 25ms", out.NextFrameDelay)
	}
	if FrameRequested() {
		t.Fatal("FrameRequested should still be false immediately after scheduling")
	}

	// Cancel by running a frame that stops requesting; waiting past 25ms must NOT wake.
	wantDelay = 0
	out = RunFrameFn(view)
	if out.NextFrameDelay != 0 {
		t.Fatalf("canceled NextFrameDelay = %v, want 0", out.NextFrameDelay)
	}
	time.Sleep(45 * time.Millisecond)
	if FrameRequested() {
		t.Fatal("canceled timer must not set FrameRequested")
	}

	// Re-arm and allow timer to fire.
	wantDelay = 20 * time.Millisecond
	out = RunFrameFn(view)
	if out.NextFrameRequested || out.NextFrameDelay != 20*time.Millisecond {
		t.Fatalf("re-arm: NextFrameRequested=%v NextFrameDelay=%v", out.NextFrameRequested, out.NextFrameDelay)
	}
	deadline := time.Now().Add(250 * time.Millisecond)
	for !FrameRequested() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !FrameRequested() {
		t.Fatal("RequestNextFrameAfter timer did not wake FrameRequested")
	}
}

// TestHasSecondaryTargetAtPopups verifies that dismissable popups (Modal/Popup)
// suppress browser native context menus everywhere while ClickThrough overlays
// (like tooltips) do not.
func TestHasSecondaryTargetAtPopups(t *testing.T) {
	ResetInputSession()
	defer ResetInputSession()
	ui.Host.WindowSize = Vec2{300, 200}

	showModal := false
	showClickThrough := false
	view := func() {
		Container(Attrs(FixSize(300, 200)), func() {
			Container(Attrs(FixSize(80, 40), SecondaryTarget), func() {})
		})
		if showModal {
			Modal(120, func() { showModal = false }, func() {})
		}
		if showClickThrough {
			Popup(func() {
				Container(Attrs(Float(10, 10), FixSize(60, 20), ClickThrough), func() {})
			})
		}
	}

	RunFrameFn(view)
	if !HasSecondaryTargetAt(Vec2{20, 20}) {
		t.Fatal("SecondaryTarget container should match")
	}
	if HasSecondaryTargetAt(Vec2{200, 150}) {
		t.Fatal("plain background should not match")
	}

	// ClickThrough popup must not make background a secondary target.
	showClickThrough = true
	RunFrameFn(view)
	if HasSecondaryTargetAt(Vec2{200, 150}) {
		t.Fatal("ClickThrough popup should not suppress contextmenu on background")
	}
	showClickThrough = false

	// Modal (dismissable popup) suppresses contextmenu everywhere while open.
	showModal = true
	RunFrameFn(view)
	if !HasSecondaryTargetAt(Vec2{200, 150}) {
		t.Fatal("open Modal should report HasSecondaryTargetAt=true everywhere")
	}
}
