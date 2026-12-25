package shirei

import (
	"testing"
)

func TestFloatAnchorSinglePassResizeHoverAndGrid(t *testing.T) {
	ResetInputSession()
	defer ResetInputSession()

	win := Vec2{400, 300}
	parentSize := Vec2{300, 200}
	scope := new(int)

	var parentId, trId, blId, brId, centerId, tcId, bcId, lcId, rcId, gridTrId ContainerId
	var trHovered bool

	build := func() {
		ModAttrs(NoAnimate)
		ContainerWithKey(scope, Attrs(NoAnimate, Gap(10)), func() {
			parentId = Container(Attrs(FixSizeVec(parentSize), Background(0, 0, 95, 1)), func() {
				// Top-right 42x42 button 14pt inside top & right edges.
				trId = Container(Attrs(FloatTopRight(14, 14), FixSize(42, 42), InFront, Background(10, 80, 50, 1)), func() {
					trHovered = IsHovered()
				})
				// Bottom-left 30x20 badge 10pt inside left & bottom edges.
				blId = Element(Attrs(FloatBottomLeft(10, 12), FixSize(30, 20), Background(120, 70, 45, 1)))
				// Bottom-right 50x24 pill 8pt inside right & bottom edges.
				brId = Element(Attrs(FloatBottomRight(8, 16), FixSize(50, 24), Background(210, 70, 45, 1)))
				// Center 40x30 shifted by (+5, -4).
				centerId = Element(Attrs(FloatAt(FloatAnchorCenter, 5, -4), FixSize(40, 30), Background(280, 70, 50, 1)))
				// Edge centers.
				tcId = Element(Attrs(FloatAt(FloatAnchorTopCenter, 0, 6), FixSize(60, 10)))
				bcId = Element(Attrs(FloatAt(FloatAnchorBottomCenter, -4, 6), FixSize(60, 10)))
				lcId = Element(Attrs(FloatAt(FloatAnchorLeftCenter, 6, 0), FixSize(10, 40)))
				rcId = Element(Attrs(FloatAtVec(FloatAnchorRightCenter, Vec2{6, 2}), FixSize(10, 40)))
			})

			// Grid parent with anchored floating overlay.
			Container(Attrs(Grid(2), FixSize(200, 60)), func() {
				Element(Attrs(FixSize(80, 30)))
				Element(Attrs(FixSize(80, 30)))
				gridTrId = Element(Attrs(FloatTopRight(5, 7), FixSize(20, 16)))
			})
		})
	}

	// Frame 1: must settle in ONE pass (stabilizeRequested == false, no GetResolvedWidth).
	ui.Host.WindowSize = win
	before := ui.FrameNumber
	RunFrameFn(build)
	if passes := ui.FrameNumber - before; passes != 1 {
		t.Fatalf("frame 1 ran %d passes, want 1 (anchored Float must not require settle pass)", passes)
	}
	if ui.stabilizeRequested {
		t.Fatal("stabilizeRequested must be false for anchored Float")
	}

	assertRect := func(name string, id ContainerId, wantOrigin, wantSize Vec2) {
		t.Helper()
		got := GetResolvedRectOf(id)
		if got.Origin != wantOrigin || got.Size != wantSize {
			t.Fatalf("%s rect = %+v, want Origin=%v Size=%v", name, got, wantOrigin, wantSize)
		}
	}

	pOrigin := GetResolvedRectOf(parentId).Origin
	assertRect("TopRight", trId, Vec2Add(pOrigin, Vec2{300 - 42 - 14, 14}), Vec2{42, 42})
	assertRect("BottomLeft", blId, Vec2Add(pOrigin, Vec2{10, 200 - 20 - 12}), Vec2{30, 20})
	assertRect("BottomRight", brId, Vec2Add(pOrigin, Vec2{300 - 50 - 8, 200 - 24 - 16}), Vec2{50, 24})
	assertRect("Center", centerId, Vec2Add(pOrigin, Vec2{(300-40)/2 + 5, (200-30)/2 - 4}), Vec2{40, 30})
	assertRect("TopCenter", tcId, Vec2Add(pOrigin, Vec2{(300 - 60) / 2, 6}), Vec2{60, 10})
	assertRect("BottomCenter", bcId, Vec2Add(pOrigin, Vec2{(300-60)/2 - 4, 200 - 10 - 6}), Vec2{60, 10})
	assertRect("LeftCenter", lcId, Vec2Add(pOrigin, Vec2{6, (200 - 40) / 2}), Vec2{10, 40})
	assertRect("RightCenter", rcId, Vec2Add(pOrigin, Vec2{300 - 10 - 6, (200-40)/2 + 2}), Vec2{10, 40})

	gridRect := GetResolvedRectOf(gridTrId)
	if gridRect.Origin[0] != 200-20-5 {
		t.Fatalf("grid TopRight X = %.1f, want %.1f", gridRect.Origin[0], float32(200-20-5))
	}

	// Hover hit-testing at the anchored top-right button rect.
	trRect := GetScreenRectOf(trId)
	ui.Host.Input.MousePoint = Vec2{trRect.Origin[0] + 21, trRect.Origin[1] + 21}
	RunFrameFn(build)
	if !trHovered {
		t.Fatalf("expected TopRight anchored float to be hovered at %v (rect=%+v)", ui.Host.Input.MousePoint, trRect)
	}

	// Resize parent: all anchored floats reposition in 1 pass without settle.
	parentSize = Vec2{360, 240}
	before = ui.FrameNumber
	RunFrameFn(build)
	if passes := ui.FrameNumber - before; passes != 1 {
		t.Fatalf("resize ran %d passes, want 1", passes)
	}
	assertRect("TopRight after resize", trId, Vec2Add(pOrigin, Vec2{360 - 42 - 14, 14}), Vec2{42, 42})
	assertRect("BottomRight after resize", brId, Vec2Add(pOrigin, Vec2{360 - 50 - 8, 240 - 24 - 16}), Vec2{50, 24})
	assertRect("Center after resize", centerId, Vec2Add(pOrigin, Vec2{(360-40)/2 + 5, (240-30)/2 - 4}), Vec2{40, 30})
}

func TestFloatAnchorMeasureAndResetToTopLeft(t *testing.T) {
	// Measure must ignore anchored floats in intrinsic parent sizing (same as Float).
	sz := Measure(Vec2{400, 300}, func() {
		Container(Attrs(Pad(10)), func() {
			Element(Attrs(FixSize(120, 60)))
			Element(Attrs(FloatBottomRight(4, 4), FixSize(200, 200)))
		})
	})
	if sz != (Vec2{140, 80}) {
		t.Fatalf("Measure size = %v, want {140 80} (anchored float must stay out-of-flow)", sz)
	}

	// Applying Float(x, y) after FloatTopRight resets FloatAnchor to TopLeft.
	a := Attrs(FloatTopRight(14, 14), Float(5, 7))
	if a.FloatAnchor != FloatAnchorTopLeft || a.Float != (Vec2{5, 7}) {
		t.Fatalf("Float after FloatTopRight = anchor=%v float=%v, want TopLeft {5 7}", a.FloatAnchor, a.Float)
	}
}
