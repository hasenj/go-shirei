package shirei

import (
	"math"
	"testing"
)

func TestTouchingListIsTouched(t *testing.T) {
	ResetInputSession()
	ui.Host.WindowSize = Vec2{200, 200}
	scope := new(int)
	box := Attrs(FixSize(100, 100))

	// Contact over the top-left box.
	ui.Host.Input.Touches[0] = TouchInfo{Active: true, Id: 7, Pos: Vec2{40, 40}}
	ui.Host.Input.MousePoint = Vec2{40, 40}

	var touched, direct, hovered bool
	var ids []uint32
	// Same builder closure both frames so ContainerWithKey keeps identity
	// (a new func literal each frame remounts and breaks hover/touch lists).
	body := func() {
		hovered = IsHovered()
		touched = IsTouched()
		direct = IsTouchedDirectly()
		ids = TouchingIds(nil)
	}
	frame := func() {
		Container(Attrs(Viewport), func() {
			ContainerWithKey(scope, box, body)
		})
	}

	// First frame: produce ui.hoverables (ui.touchingList uses previous ui.hoverables).
	RunFrameFn(frame)
	if len(ui.hoverables) == 0 {
		t.Fatal("expected ui.hoverables after first frame")
	}

	RunFrameFn(frame)
	if !hovered {
		t.Fatal("expected IsHovered at (40,40)")
	}
	if !touched {
		t.Fatalf("expected IsTouched under ui.active contact; ui.touchingList=%d", len(ui.touchingList))
	}
	if !direct {
		t.Fatal("expected IsTouchedDirectly on the leaf box")
	}
	if len(ids) != 1 || ids[0] != 7 {
		t.Fatalf("TouchingIds = %v, want [7]", ids)
	}

	// Far away: not touched.
	ui.Host.Input.Touches[0].Pos = Vec2{180, 180}
	touched = true
	hovered = true
	RunFrameFn(frame)
	if touched {
		t.Fatal("expected not IsTouched when contact is outside the box")
	}
}

func TestTouchById(t *testing.T) {
	ResetInputSession()
	ui.Host.Input.Touches[2] = TouchInfo{Active: true, Id: 99, Pos: Vec2{1, 2}}
	ti, ok := TouchById(99)
	if !ok || ti.Pos != (Vec2{1, 2}) {
		t.Fatalf("TouchById(99) = %+v %v", ti, ok)
	}
	if _, ok := TouchById(1); ok {
		t.Fatal("expected miss for unknown id")
	}
}

func TestTouchVelocityStallReversalAndCancel(t *testing.T) {
	ResetInputSession()
	ui.Host.WindowSize = Vec2{375, 728}

	// 1. Fast 35pt / 40ms upward thumb flick: Vel[1] ≈ -875 pt/s, preserved in EndedTouches.
	RecordTouchBegin(0, 11, Vec2{180, 500}, 10.000)
	RecordTouchMove(0, Vec2{180, 482}, 10.020)
	RecordTouchMove(0, Vec2{180, 465}, 10.040)
	ti, ok := TouchById(11)
	if !ok {
		t.Fatal("expected active touch 11")
	}
	if math.Abs(float64(ti.Vel[1]+875)) > 25 {
		t.Fatalf("expected flick Vel[1] ≈ -875 pt/s, got %+v", ti.Vel)
	}
	if math.Abs(float64(ti.MaxTravel-35)) > 0.1 {
		t.Fatalf("expected MaxTravel = 35, got %v", ti.MaxTravel)
	}
	if IsTouchTapCandidate(11) {
		t.Fatal("35pt flick must not remain a tap candidate")
	}

	RecordTouchEnd(0, Vec2{180, 465}, 10.044, false)
	var endedInFrame TouchInfo
	var foundEnded bool
	RunFrameFn(func() {
		endedInFrame, foundEnded = EndedTouchById(11)
	})
	if !foundEnded || endedInFrame.Cancelled || math.Abs(float64(endedInFrame.Vel[1]+875)) > 25 {
		t.Fatalf("expected EndedTouchById(11) with Vel[1] ≈ -875, got ok=%v %+v", foundEnded, endedInFrame)
	}
	// EndedTouches clears at end of frame.
	if GetFrameInput().TouchesEndedCount != 0 || GetFrameInput().EndedTouches[0].Id != 0 {
		t.Fatalf("expected EndedTouches cleared after frame, got count=%d slot0=%+v",
			GetFrameInput().TouchesEndedCount, GetFrameInput().EndedTouches[0])
	}

	// 2. 80ms stationary hold before lift decays Vel to 0 while keeping MaxTravel.
	RecordTouchBegin(0, 12, Vec2{180, 500}, 20.000)
	RecordTouchMove(0, Vec2{180, 420}, 20.040)
	endedStall := RecordTouchEnd(0, Vec2{180, 420}, 20.125, false) // 85ms idle > 65ms
	if endedStall.Vel != (Vec2{}) {
		t.Fatalf("expected 85ms stationary hold to decay Vel to 0, got %+v", endedStall.Vel)
	}
	if math.Abs(float64(endedStall.MaxTravel-80)) > 0.1 {
		t.Fatalf("expected MaxTravel=80 preserved after stall, got %v", endedStall.MaxTravel)
	}
	RunFrameFn(func() {})

	// 3. -80pt upward drag then +20pt downward reversal (with minor X wobble):
	//    Vel[1] must immediately turn positive (downward).
	RecordTouchBegin(0, 13, Vec2{180, 500}, 30.000)
	RecordTouchMove(0, Vec2{182, 460}, 30.016)
	RecordTouchMove(0, Vec2{179, 420}, 30.032) // trough at y=420 (-80pt)
	RecordTouchMove(0, Vec2{180, 430}, 30.048) // reversed +10pt down
	RecordTouchMove(0, Vec2{180, 440}, 30.064) // reversed +20pt down in 32ms -> +625 pt/s
	endedRev := RecordTouchEnd(0, Vec2{180, 440}, 30.066, false)
	if endedRev.Vel[1] < 500 || endedRev.Vel[1] > 750 {
		t.Fatalf("expected positive downward Vel[1] ≈ +625 pt/s after reversal, got %+v", endedRev.Vel)
	}
	RunFrameFn(func() {})

	// 4. OS touch cancel marks Cancelled=true, zeroes Vel, and disqualifies tap.
	RecordTouchBegin(0, 14, Vec2{100, 100}, 40.000)
	RecordTouchMove(0, Vec2{101, 102}, 40.016)
	RecordTouchEnd(0, Vec2{101, 102}, 40.024, true)
	var cancelSnap TouchInfo
	var tapCand bool
	RunFrameFn(func() {
		cancelSnap, _ = EndedTouchById(14)
		tapCand = IsTouchTapCandidate(14)
	})
	if !cancelSnap.Cancelled || cancelSnap.Vel != (Vec2{}) || tapCand {
		t.Fatalf("expected cancelled touch Vel=0 tapCand=false, got %+v tapCand=%v", cancelSnap, tapCand)
	}
}

func TestDirectTouchMutationReconciliationAndScrollPhase(t *testing.T) {
	ResetInputSession()
	now := 100.0
	SetTouchClock(func() float64 { return now })
	t.Cleanup(func() { SetTouchClock(nil) })

	ui.Host.WindowSize = Vec2{375, 728}

	// Headless test mutates Input.Touches directly without calling RecordTouch*.
	GetInputState().Touches[0] = TouchInfo{Active: true, Id: 55, Pos: Vec2{150, 400}}
	GetFrameInput().TouchesBegan[0] = 55
	GetFrameInput().TouchesBeganCount = 1
	RunFrameFn(func() {})

	now += 0.020
	GetInputState().Touches[0].Pos = Vec2{150, 360}
	var liveVel Vec2
	var liveTravel float32
	RunFrameFn(func() {
		if ti, ok := TouchById(55); ok {
			liveVel = ti.Vel
			liveTravel = ti.MaxTravel
		}
	})
	if math.Abs(float64(liveVel[1]+2000)) > 20 || math.Abs(float64(liveTravel-40)) > 0.1 {
		t.Fatalf("expected auto-reconciled Vel[1]=-2000 MaxTravel=40, got vel=%+v travel=%v", liveVel, liveTravel)
	}

	now += 0.016
	GetInputState().Touches[0] = TouchInfo{}
	GetFrameInput().TouchesEnded[0] = 55
	GetFrameInput().TouchesEndedCount = 1
	var lifted TouchInfo
	var liftedOK bool
	RunFrameFn(func() {
		lifted, liftedOK = EndedTouchById(55)
	})
	if !liftedOK || lifted.Origin != (Vec2{150, 400}) || lifted.Pos != (Vec2{150, 360}) || lifted.Vel[1] > -1500 {
		t.Fatalf("expected reconciled EndedTouches snapshot on lift, got ok=%v %+v", liftedOK, lifted)
	}

	// Zero-delta ScrollPhaseEnded counts as transient input and resets cleanly;
	// Shift+vertical wheel normalizes both Scroll and ScrollDirect.
	GetFrameInput().ScrollPhase = ScrollPhaseEnded
	out := RunFrameFn(func() {
		if !GetFrameInput().ScrollPhase.Has(ScrollPhaseEnded) {
			t.Fatal("expected ScrollPhaseEnded visible during frame")
		}
	})
	if !out.NextFrameRequested {
		t.Fatal("expected zero-delta ScrollPhaseEnded to trigger transient-input follow-up frame")
	}
	if GetFrameInput().ScrollPhase != ScrollPhaseNone {
		t.Fatalf("expected ScrollPhase reset after frame, got %v", GetFrameInput().ScrollPhase)
	}

	GetInputState().Modifiers = ModShift
	GetFrameInput().Scroll = Vec2{0, -24}
	GetFrameInput().ScrollDirect = Vec2{0, -24}
	GetFrameInput().ScrollPhase = ScrollPhaseChanged
	var seenScroll, seenDirect Vec2
	RunFrameFn(func() {
		seenScroll = GetFrameInput().Scroll
		seenDirect = GetFrameInput().ScrollDirect
	})
	GetInputState().Modifiers = 0
	if seenScroll != (Vec2{-24, 0}) || seenDirect != (Vec2{-24, 0}) {
		t.Fatalf("expected Shift+Wheel horizontal normalization on both Scroll & ScrollDirect, got scroll=%+v direct=%+v",
			seenScroll, seenDirect)
	}
}
