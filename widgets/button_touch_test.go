package widgets

import (
	"testing"

	. "go.hasen.dev/shirei"
)

func TestProcessButtonEventsCancelsUnderOneToOneMovingContainer(t *testing.T) {
	ResetInputSession()
	t.Cleanup(ResetInputSession)
	now := 50.0
	SetTouchClock(func() float64 { return now })
	t.Cleanup(func() { SetTouchClock(nil) })

	GetHost().WindowSize = Vec2{375, 728}
	GetInputState().MouseFromTouch = true

	var (
		dragOffsetY float32
		btnState    ButtonState
		clickCount  int
	)

	build := func() {
		ContainerWithKey("stage", Attrs(Viewport), func() {
			ContainerWithKey("sliding-card", Attrs(Float(0, dragOffsetY), FixSize(375, 728)), func() {
				ContainerWithKey("tile-btn", Attrs(Float(40, 300), FixSize(200, 80)), func() {
					btnState = ProcessButtonEvents(false)
					if btnState.Clicked {
						clickCount++
					}
				})
			})
		})
	}

	// Prime hoverables geometry on frame 0.
	RunFrameFn(build)

	// 1. Touch down inside the button at (100, 340): Active == true.
	RecordTouchBegin(0, 1, Vec2{100, 340}, now)
	RunFrameFn(build)
	if !btnState.Active || btnState.Clicked {
		t.Fatalf("touch down: expected Active=true Clicked=false, got %+v", btnState)
	}

	// 2. Move -6pt (under 10pt slop) while sliding container moves 1:1 (-6pt): still Active.
	now += 0.016
	dragOffsetY = -6
	RecordTouchMove(0, Vec2{100, 334}, now)
	RunFrameFn(build)
	if !btnState.Active || btnState.Clicked {
		t.Fatalf("6pt sub-slop move: expected Active=true Clicked=false, got %+v", btnState)
	}

	// 3. Move to -24pt (>= 10pt slop) while sliding container moves 1:1 (-24pt)
	//    so the button remains directly underneath the finger!
	//    Active must drop immediately to false.
	now += 0.016
	dragOffsetY = -24
	RecordTouchMove(0, Vec2{100, 316}, now)
	RunFrameFn(build)
	if btnState.Active || btnState.Clicked {
		t.Fatalf("24pt 1:1 drag: expected Active=false Clicked=false, got %+v", btnState)
	}

	// 4. Lift finger while still directly over the moved button: Clicked must NOT fire!
	now += 0.016
	RecordTouchEnd(0, Vec2{100, 316}, now, false)
	RunFrameFn(build)
	if btnState.Clicked || clickCount != 0 {
		t.Fatalf("lift after 1:1 drag must NOT click button, got Clicked=%v clickCount=%d", btnState.Clicked, clickCount)
	}

	// 5. Reset card to 0, prime geometry, and verify a < 10pt tap DOES click cleanly.
	dragOffsetY = 0
	RunFrameFn(build)
	now += 0.016
	RecordTouchBegin(0, 2, Vec2{100, 340}, now)
	RunFrameFn(build)
	now += 0.016
	RecordTouchMove(0, Vec2{100, 336}, now) // 4pt < 10pt slop
	RunFrameFn(build)
	now += 0.016
	RecordTouchEnd(0, Vec2{100, 336}, now, false)
	RunFrameFn(build)
	if !btnState.Clicked || clickCount != 1 {
		t.Fatalf("expected <10pt tap to fire Clicked=true, got Clicked=%v clickCount=%d", btnState.Clicked, clickCount)
	}

	// 6. ClaimTouch(id) on touch-down (e.g. catching an in-flight spring) prevents Active & Clicked.
	now += 0.016
	RecordTouchBegin(0, 3, Vec2{100, 340}, now)
	RunFrameFn(func() {
		ClaimTouch(3)
		build()
	})
	if btnState.Active {
		t.Fatalf("ClaimTouch on touch-down must prevent button Active state")
	}
	now += 0.016
	RecordTouchEnd(0, Vec2{100, 340}, now, false)
	RunFrameFn(build)
	if btnState.Clicked || clickCount != 1 {
		t.Fatalf("ClaimTouch contact must not fire Clicked on lift, clickCount=%d", clickCount)
	}
}
