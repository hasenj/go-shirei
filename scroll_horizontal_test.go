package shirei

import (
	"testing"
)

func TestShiftWheelNormalization(t *testing.T) {
	ResetInputSession()
	defer ResetInputSession()

	var scroller ContainerId
	view := func() {
		ModAttrs(NoAnimate)
		scroller = Container(Attrs(Viewport, FixSize(200, 200)), func() {
			ScrollOnInput()
			Element(Attrs(FixSize(600, 600)))
		})
	}

	step := func(mods Modifiers, scroll Vec2) Vec2 {
		ui.Host.WindowSize = Vec2{400, 400}
		ui.Host.Input.MousePoint = Vec2{50, 50}
		ui.Host.Input.Modifiers = mods
		ui.Host.FrameInput.Scroll = scroll
		RunFrameFn(view)
		return GetScrollOffsetOf(scroller)
	}

	// Establish hover and layout geometry.
	step(0, Vec2{})

	// Shift + vertical wheel -> pans X only.
	if got := step(ModShift, Vec2{0, 40}); got != (Vec2{40, 0}) {
		t.Fatalf("Shift+vertical wheel: offset = %v, want {40, 0}", got)
	}

	// macOS/Chrome pre-translated Shift+Wheel (Scroll[0] != 0, Scroll[1] == 0)
	// must NOT be double-translated or zeroed.
	if got := step(ModShift, Vec2{15, 0}); got != (Vec2{55, 0}) {
		t.Fatalf("pre-translated Shift+Wheel: offset = %v, want {55, 0}", got)
	}

	// Diagonal trackpad swipe with Shift held keeps both axes intact.
	if got := step(ModShift, Vec2{12, 20}); got != (Vec2{67, 20}) {
		t.Fatalf("diagonal Shift+Wheel: offset = %v, want {67, 20}", got)
	}

	// Ctrl+Shift chord leaves vertical wheel untouched.
	if got := step(ModCtrl|ModShift, Vec2{0, 30}); got != (Vec2{67, 50}) {
		t.Fatalf("Ctrl+Shift+Wheel: offset = %v, want {67, 50}", got)
	}

	// Strict orthogonality: unshifted vertical wheel must NOT scroll an X-only container.
	ResetInputSession()
	var xOnly ContainerId
	xView := func() {
		ModAttrs(NoAnimate)
		xOnly = Container(Attrs(Viewport, FixSize(200, 200)), func() {
			ScrollOnInput()
			Element(Attrs(FixSize(600, 100)))
		})
	}
	ui.Host.WindowSize = Vec2{400, 400}
	ui.Host.Input.MousePoint = Vec2{50, 50}
	RunFrameFn(xView)
	ui.Host.Input.Modifiers = 0
	ui.Host.FrameInput.Scroll = Vec2{0, 40}
	RunFrameFn(xView)
	if got := GetScrollOffsetOf(xOnly); got != (Vec2{}) {
		t.Fatalf("unshifted vertical wheel scrolled X-only container to %v, want {0, 0}", got)
	}
}

func TestScrollIntoViewNested2DClampingAndFloats(t *testing.T) {
	t.Run("nested 2D scroll ports settle in one frame even when inner is clipped out", func(t *testing.T) {
		ResetInputSession()
		defer ResetInputSession()

		var outer, inner, target ContainerId
		var triggerReveal bool
		view := func() {
			ModAttrs(NoAnimate)
			if triggerReveal {
				// Forward-reference from a sibling before target is built.
				ScrollIntoView(target)
				triggerReveal = false
			}
			outer = Container(Attrs(Clip, Extrinsic, NoAnimate, FixSize(200, 200), Pad(10)), func() {
				ScrollOnInput()
				// Place inner far past outer's viewport so inner.ScreenRect is empty initially.
				Container(Attrs(UnsetMaxCross, Pad4(400, 0, 0, 400)), func() {
					inner = Container(Attrs(Clip, Extrinsic, NoAnimate, FixSize(150, 150), Pad(8)), func() {
						ScrollOnInput()
						Container(Attrs(UnsetMaxCross, Pad4(300, 0, 0, 300)), func() {
							target = Element(Attrs(FixSize(40, 30)))
						})
					})
				})
			})
		}

		ui.Host.WindowSize = Vec2{400, 400}
		RunFrameFn(view)
		if GetScreenRectOf(inner).Size != (Vec2{}) {
			t.Fatalf("setup: expected inner to be clipped out of outer initially, got ScreenRect=%v", GetScreenRectOf(inner))
		}

		// One RunFrameFn must reveal target inside inner AND inner/target inside outer.
		triggerReveal = true
		out1 := RunFrameFn(view)

		outerRect := GetResolvedRectOf(outer)
		innerRect := GetResolvedRectOf(inner)
		targetRect := GetResolvedRectOf(target)

		assertInside := func(label string, child, box Rect, pad float32) {
			t.Helper()
			if child.Origin[0] < box.Origin[0]+pad-0.5 ||
				child.Origin[1] < box.Origin[1]+pad-0.5 ||
				child.Origin[0]+child.Size[0] > box.Origin[0]+box.Size[0]-pad+0.5 ||
				child.Origin[1]+child.Size[1] > box.Origin[1]+box.Size[1]-pad+0.5 {
				t.Fatalf("%s: target %v not inside %v (pad=%v); outerOff=%v innerOff=%v",
					label, child, box, pad, GetScrollOffsetOf(outer), GetScrollOffsetOf(inner))
			}
		}
		assertInside("inner", targetRect, innerRect, 8)
		assertInside("outer", targetRect, outerRect, 10)

		// Calling ScrollIntoView when already visible must not move scroll or change SurfacesHash.
		outerBefore := GetScrollOffsetOf(outer)
		innerBefore := GetScrollOffsetOf(inner)
		ScrollIntoView(target)
		out2 := RunFrameFn(view)
		if GetScrollOffsetOf(outer) != outerBefore || GetScrollOffsetOf(inner) != innerBefore {
			t.Fatalf("already-visible reveal moved offsets: outer %v->%v inner %v->%v",
				outerBefore, GetScrollOffsetOf(outer), innerBefore, GetScrollOffsetOf(inner))
		}
		if out2.SurfacesHash != out1.SurfacesHash {
			t.Fatalf("already-visible reveal changed SurfacesHash")
		}
		// Subsequent idle frame stays idle-stable.
		out3 := RunFrameFn(view)
		if out3.FrameHasChanges {
			t.Fatalf("subsequent idle frame reported FrameHasChanges=true")
		}
	})

	t.Run("inner clamp projects only clamped delta to outer port", func(t *testing.T) {
		ResetInputSession()
		defer ResetInputSession()

		// Outer is 120x120. Inner is 100x100 starting at x=60 inside outer (partially
		// hanging past outer's right edge by 40px). Inner has content 200px wide
		// (maxScrollX = 100), scrolled to x=90 (only 10px of scroll left).
		// Target sits at x=160..200 inside inner -> local x = 70..110 inside inner,
		// so inner needs +10px (clamped at 100, moving target to 60..100 inside inner
		// = 120..160 in outer coordinates). Outer must then scroll by +40px (not +30px
		// or +0px) to bring 120..160 inside [0, 120].
		var outer, inner, target ContainerId
		initScroll := true
		view := func() {
			ModAttrs(NoAnimate)
			outer = Container(Attrs(Clip, Extrinsic, NoAnimate, FixSize(120, 120)), func() {
				ScrollOnInput()
				Container(Attrs(UnsetMaxCross, Pad4(0, 0, 0, 60)), func() {
					inner = Container(Attrs(Clip, Extrinsic, NoAnimate, FixSize(100, 100)), func() {
						ScrollOnInput()
						if initScroll {
							SetScrollOffset(Vec2{90, 0})
							initScroll = false
						}
						Container(Attrs(Row, UnsetMaxCross), func() {
							Element(Attrs(FixSize(160, 40)))
							target = Element(Attrs(FixSize(40, 40)))
						})
					})
				})
			})
		}

		ui.Host.WindowSize = Vec2{300, 300}
		RunFrameFn(view)

		ScrollIntoView(target)
		RunFrameFn(view)

		if got := GetScrollOffsetOf(inner)[0]; got != 100 {
			t.Fatalf("inner scrollX = %v, want 100 (clamped max)", got)
		}
		if got := GetScrollOffsetOf(outer)[0]; got < 39.5 || got > 40.5 {
			t.Fatalf("outer scrollX = %v, want 40", got)
		}
		tr := GetResolvedRectOf(target)
		or := GetResolvedRectOf(outer)
		if tr.Origin[0]+tr.Size[0] > or.Origin[0]+or.Size[0]+0.5 {
			t.Fatalf("target %v still overflows outer %v", tr, or)
		}
	})

	t.Run("floating child skips immediate scroll port but reveals in outer port", func(t *testing.T) {
		ResetInputSession()
		defer ResetInputSession()

		var outer, inner, floatingTarget ContainerId
		view := func() {
			ModAttrs(NoAnimate)
			outer = Container(Attrs(Clip, Extrinsic, NoAnimate, FixSize(150, 150)), func() {
				ScrollOnInput()
				Container(Attrs(UnsetMaxCross, Pad4(0, 0, 0, 200)), func() {
					inner = Container(Attrs(Clip, Extrinsic, NoAnimate, FixSize(120, 120)), func() {
						ScrollOnInput()
						Element(Attrs(FixSize(300, 300)))
						floatingTarget = Element(Attrs(Float(10, 10), FixSize(30, 30)))
					})
				})
			})
		}

		ui.Host.WindowSize = Vec2{400, 400}
		RunFrameFn(view)

		ScrollIntoView(floatingTarget)
		RunFrameFn(view)

		if got := GetScrollOffsetOf(inner); got != (Vec2{}) {
			t.Fatalf("inner scroll port moved for floating child: %v, want {0, 0}", got)
		}
		if got := GetScrollOffsetOf(outer)[0]; got < 89.5 {
			t.Fatalf("outer scrollX = %v, want >= 90 to reveal floating child", got)
		}
	})

	t.Run("nil and unbuilt ids are safe no-ops", func(t *testing.T) {
		ResetInputSession()
		defer ResetInputSession()

		var built ContainerId
		show := true
		view := func() {
			ModAttrs(NoAnimate)
			if show {
				built = Element(Attrs(FixSize(20, 20)))
			}
		}
		ui.Host.WindowSize = Vec2{200, 200}
		RunFrameFn(view)

		show = false
		ScrollIntoView(nil)
		ScrollIntoView(built)
		out := RunFrameFn(view)
		if len(ui.pendingReveals) != 0 {
			t.Fatalf("pendingReveals not cleared after final pass: %d", len(ui.pendingReveals))
		}
		outIdle := RunFrameFn(view)
		if outIdle.NextFrameRequested || out.SurfacesHash != outIdle.SurfacesHash {
			t.Fatalf("unbuilt reveal caused extra work on idle frame")
		}
	})
}
