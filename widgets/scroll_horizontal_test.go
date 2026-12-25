package widgets

import (
	"fmt"
	"testing"

	"go.hasen.dev/shirei"
	. "go.hasen.dev/shirei"
)

func TestScrollBars2DMetricsCornerGapAndDrag(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	ResetInputSession()
	defer ResetInputSession()

	scope := new(int)
	var scroller ContainerId
	var st ScrollBarState
	var yTrack ContainerId

	view := func() {
		ModAttrs(NoAnimate)
		Container(Attrs(FixSize(200, 160)), func() {
			ContainerWithKey(scope, Attrs(Viewport, Pad(10)), func() {
				scroller = CurrentId()
				ScrollOnInput()
				st = GetScrollingState()
				yTrack = ScrollBars()
				Element(Attrs(FixSize(500, 400)))
			})
		})
	}

	run := func(mouse Vec2, action MouseAction, motion Vec2) {
		GetHost().WindowSize = Vec2{400, 300}
		GetInputState().MousePoint = mouse
		GetFrameInput().Mouse = action
		GetFrameInput().Motion = motion
		RunFrameFn(view)
	}

	// Settle initial geometry and inspect state.
	run(Vec2{-100, -100}, 0, Vec2{})
	run(Vec2{-100, -100}, 0, Vec2{})

	if st.Available != (Vec2{180, 140}) {
		t.Fatalf("Available = %v, want {180, 140}", st.Available)
	}
	if st.MaxOffset != (Vec2{320, 260}) {
		t.Fatalf("MaxOffset = %v, want {320, 260}", st.MaxOffset)
	}
	if !st.Axes[0].Needed || !st.Axes[1].Needed {
		t.Fatalf("Axes needed = (%v, %v), want (true, true)", st.Axes[0].Needed, st.Axes[1].Needed)
	}
	if st.Needed != st.Axes[1].Needed || st.TrackLength != st.Axes[1].TrackLength || st.ThumbLength != st.Axes[1].ThumbLength {
		t.Fatalf("legacy vertical fields do not mirror Axes[1]: %+v", st)
	}

	// Verify Y track reserves the bottom-right corner gap.
	if yTrack == nil {
		t.Fatal("ScrollBars() returned nil when overflowing")
	}
	if yr := GetResolvedRectOf(yTrack); yr.Origin[1]+yr.Size[1] > 160-SCROLLBAR_WIDTH+0.5 {
		t.Fatalf("Y track overlaps bottom-right corner: %v", yr)
	}

	// Click directly on the Y thumb at (194, 10) — MUST NOT jump offset.
	run(Vec2{194, 10}, 0, Vec2{})
	run(Vec2{194, 10}, MouseClick, Vec2{})
	if got := GetScrollOffsetOf(scroller); got != (Vec2{}) {
		t.Fatalf("clicking Y thumb jumped offset to %v, want {0, 0}", got)
	}
	// Drag Y thumb down by 30px -> only Y changes, X stays 0.
	run(Vec2{194, 40}, 0, Vec2{0, 30})
	run(Vec2{194, 40}, MouseRelease, Vec2{})
	afterY := GetScrollOffsetOf(scroller)
	if afterY[1] <= 0 || afterY[0] != 0 {
		t.Fatalf("dragging Y thumb: offset = %v, want X=0 and Y>0", afterY)
	}

	// Click directly on the X thumb at (10, 154) and drag right by 40px -> only X changes.
	run(Vec2{10, 154}, 0, Vec2{})
	run(Vec2{10, 154}, MouseClick, Vec2{})
	if got := GetScrollOffsetOf(scroller); got != afterY {
		t.Fatalf("clicking X thumb jumped offset from %v to %v", afterY, got)
	}
	run(Vec2{50, 154}, 0, Vec2{40, 0})
	run(Vec2{50, 154}, MouseRelease, Vec2{})
	afterX := GetScrollOffsetOf(scroller)
	if afterX[0] <= 0 || afterX[1] != afterY[1] {
		t.Fatalf("dragging X thumb: offset = %v, want X>0 and Y=%v", afterX, afterY[1])
	}

	// Clicking open track space far right on the X track jumps X further right.
	run(Vec2{175, 154}, 0, Vec2{})
	run(Vec2{175, 154}, MouseClick, Vec2{})
	run(Vec2{175, 154}, MouseRelease, Vec2{})
	afterJumpX := GetScrollOffsetOf(scroller)
	if afterJumpX[0] <= afterX[0]+20 || afterJumpX[1] != afterX[1] {
		t.Fatalf("clicking X track did not jump X: %v -> %v", afterX, afterJumpX)
	}
}

func TestScrollBarCornerGapSeparateCallsEpsilonAndDuplicateGuard(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)

	t.Run("Grow(1) fractional rounding produces no phantom horizontal bar", func(t *testing.T) {
		ResetInputSession()
		defer ResetInputSession()

		scope := new(int)
		var st ScrollBarState
		var barId ContainerId
		view := func() {
			ModAttrs(NoAnimate)
			Container(Attrs(FixSize(200, 100)), func() {
				ContainerWithKey(scope, Attrs(Row, Viewport), func() {
					ScrollOnInput()
					st = GetScrollingState()
					barId = ScrollBars()
					// 3 equal Grow(1) columns in 200px => 66.66667 * 3 can exceed 200 by ~1e-4.
					for range 3 {
						Element(Attrs(Grow(1), FixHeight(50)))
					}
				})
			})
		}
		GetHost().WindowSize = Vec2{300, 200}
		RunFrameFn(view)
		RunFrameFn(view)
		if st.Axes[0].Needed || barId != nil {
			t.Fatalf("phantom horizontal scrollbar on Grow(1) row: Axes[0]=%+v barId=%v maxOff=%v", st.Axes[0], barId, st.MaxOffset)
		}
	})

	t.Run("separate V then H calls reserve corner gap on first RunFrameFn", func(t *testing.T) {
		ResetInputSession()
		defer ResetInputSession()

		scope := new(int)
		var yId, xId ContainerId
		view := func() {
			ModAttrs(NoAnimate)
			Container(Attrs(FixSize(200, 160)), func() {
				ContainerWithKey(scope, Attrs(Viewport), func() {
					ScrollOnInput()
					yId = ScrollBarExt(ScrollBarAttrs{})
					xId = ScrollBarExt(ScrollBarAttrs{Horizontal: true})
					Element(Attrs(FixSize(500, 400)))
				})
			})
		}

		GetHost().WindowSize = Vec2{300, 300}
		// Frame 1 establishes content size; Frame 2 mounts both bars and stabilizes V's corner gap in one call.
		RunFrameFn(view)
		RunFrameFn(view)

		if yId == nil || xId == nil {
			t.Fatalf("expected both tracks to mount, got yId=%v xId=%v", yId, xId)
		}
		yr := GetResolvedRectOf(yId)
		xr := GetResolvedRectOf(xId)
		if yr.Origin[1]+yr.Size[1] > 160-SCROLLBAR_WIDTH+0.5 {
			t.Fatalf("vertical track overlaps bottom-right corner: %v (viewport H=160, trackW=%d)", yr, SCROLLBAR_WIDTH)
		}
		if xr.Origin[0]+xr.Size[0] > 200-SCROLLBAR_WIDTH+0.5 {
			t.Fatalf("horizontal track overlaps bottom-right corner: %v (viewport W=200, trackW=%d)", xr, SCROLLBAR_WIDTH)
		}
	})

	t.Run("ScrollBars plus legacy horizontal ScrollBarExt does not duplicate track", func(t *testing.T) {
		ResetInputSession()
		defer ResetInputSession()

		scope := new(int)
		var bothId, legacyXId ContainerId
		view := func() {
			ModAttrs(NoAnimate)
			Container(Attrs(FixSize(200, 160)), func() {
				ContainerWithKey(scope, Attrs(Viewport), func() {
					ScrollOnInput()
					bothId = ScrollBars()
					legacyXId = ScrollBarExt(ScrollBarAttrs{Horizontal: true})
					Element(Attrs(FixSize(500, 400)))
				})
			})
		}

		GetHost().WindowSize = Vec2{300, 300}
		RunFrameFn(view)
		RunFrameFn(view)

		if bothId == nil || legacyXId == nil {
			t.Fatalf("expected non-nil track ids, got bothId=%v legacyXId=%v", bothId, legacyXId)
		}
		if bothId == legacyXId {
			t.Fatalf("expected vertical track id and horizontal track id to be distinct")
		}
		yr := GetResolvedRectOf(bothId)
		xr := GetResolvedRectOf(legacyXId)
		if yr.Origin[1]+yr.Size[1] > 160-SCROLLBAR_WIDTH+0.5 || xr.Origin[0]+xr.Size[0] > 200-SCROLLBAR_WIDTH+0.5 {
			t.Fatalf("tracks overlap at corner: y=%v x=%v", yr, xr)
		}
	})
}

func TestTabStripHorizontalScrollAndReveal(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	ResetInputSession()
	defer ResetInputSession()

	scope := new(int)
	selected := 0
	var tabIds [12]ContainerId
	var stripContainer ContainerId

	view := func() {
		ModAttrs(NoAnimate)
		stripContainer = ContainerWithKey(scope, Attrs(FixWidth(220)), func() {
			TabStrip(func() {
				for i := range tabIds {
					if TabItem(i, fmt.Sprintf("Tab %02d", i), i == selected, nil) {
						selected = i
					}
					tabIds[i] = GetLastId()
				}
			}, nil)
		})
	}

	step := func(mouse Vec2, mods Modifiers, scroll Vec2) {
		GetHost().WindowSize = Vec2{220, 100}
		GetInputState().MousePoint = mouse
		GetInputState().Modifiers = mods
		GetFrameInput().Scroll = scroll
		RunFrameFn(view)
	}

	// Settle initial mount.
	step(Vec2{100, 16}, 0, Vec2{})
	step(Vec2{100, 16}, 0, Vec2{})

	stripRect := GetResolvedRectOf(stripContainer)
	tab10Before := GetResolvedRectOf(tabIds[10])
	if tab10Before.Origin[0] < stripRect.Origin[0]+stripRect.Size[0] {
		t.Fatalf("setup: expected tab 10 (%v) to overflow narrow strip (%v)", tab10Before, stripRect)
	}

	// Shift+Wheel pans the tab strip horizontally.
	tab0BeforeWheel := GetResolvedRectOf(tabIds[0])
	step(Vec2{100, 16}, ModShift, Vec2{0, 60})
	tab0AfterWheel := GetResolvedRectOf(tabIds[0])
	if tab0AfterWheel.Origin[0] >= tab0BeforeWheel.Origin[0]-10 {
		t.Fatalf("Shift+Wheel did not scroll TabStrip horizontally: tab0 x %v -> %v",
			tab0BeforeWheel.Origin[0], tab0AfterWheel.Origin[0])
	}

	// Switching selected to off-screen tab 10 calls ScrollIntoView and brings it into the strip.
	selected = 10
	step(Vec2{100, 16}, 0, Vec2{})
	tab10After := GetResolvedRectOf(tabIds[10])
	if tab10After.Origin[0] < stripRect.Origin[0]-0.5 ||
		tab10After.Origin[0]+tab10After.Size[0] > stripRect.Origin[0]+stripRect.Size[0]+0.5 {
		t.Fatalf("selecting off-screen tab 10 did not reveal it inside strip %v: got %v", stripRect, tab10After)
	}

	// Manual Shift+Wheel while tab 10 stays selected must NOT be fought by selection reveal.
	step(Vec2{100, 16}, ModShift, Vec2{0, -80})
	tab10Manual := GetResolvedRectOf(tabIds[10])
	if tab10Manual.Origin[0] <= tab10After.Origin[0]+10 {
		t.Fatalf("manual Shift+Wheel back left was fought or ignored: x %v -> %v",
			tab10After.Origin[0], tab10Manual.Origin[0])
	}

	// Switching selected back to tab 0 reveals tab 0 inside the strip.
	selected = 0
	step(Vec2{100, 16}, 0, Vec2{})
	tab0Revealed := GetResolvedRectOf(tabIds[0])
	if tab0Revealed.Origin[0] < stripRect.Origin[0]-0.5 ||
		tab0Revealed.Origin[0]+tab0Revealed.Size[0] > stripRect.Origin[0]+stripRect.Size[0]+0.5 {
		t.Fatalf("selecting tab 0 did not reveal it inside strip %v: got %v", stripRect, tab0Revealed)
	}

	// Clicking the horizontal scrollbar track along the bottom of the strip pans horizontally.
	tab0BeforeTrack := GetResolvedRectOf(tabIds[0])
	trackY := stripRect.Origin[1] + stripRect.Size[1] - 4
	GetHost().WindowSize = Vec2{220, 100}
	GetInputState().MousePoint = Vec2{200, trackY}
	GetInputState().Modifiers = 0
	RunFrameFn(view)
	GetFrameInput().Mouse = MouseClick
	RunFrameFn(view)
	GetFrameInput().Mouse = MouseRelease
	RunFrameFn(view)
	tab0AfterTrack := GetResolvedRectOf(tabIds[0])
	if tab0AfterTrack.Origin[0] >= tab0BeforeTrack.Origin[0]-20 {
		t.Fatalf("clicking TabStrip horizontal scrollbar track did not scroll tabs: tab0 x %v -> %v",
			tab0BeforeTrack.Origin[0], tab0AfterTrack.Origin[0])
	}
}
