package shirei

import (
	"math"
	"testing"
)

func assertNear(t *testing.T, label string, got, want float32) {
	t.Helper()
	if Absf32(got-want) > 0.05 {
		t.Fatalf("%s = %.3f, want %.3f", label, got, want)
	}
}

func runLayoutFrame(w, h float32, fn FrameFn) FrameOutputData {
	ui.Host.WindowSize = Vec2{w, h}
	return RunFrameFn(fn)
}

func TestAspectRatioInsideAndOutside(t *testing.T) {
	InitFontSubsystem()
	ResetInputSession()

	var (
		fixW, fixH, bothFixed, maxClamped, minClamped, badge, invalid ContainerId
		banner, feed                                                  ContainerId
	)
	runLayoutFrame(400, 600, func() {
		Container(Attrs(NoAnimate, FixSize(400, 600)), func() {
			fixW = Element(Attrs(FixWidth(160), AspectRatio(16.0/9.0)))
			fixH = Element(Attrs(FixHeight(90), AspectRatio(16.0/9.0)))
			bothFixed = Element(Attrs(FixSize(100, 100), AspectRatio(2)))
			// Content 200x10 inside MaxWidth(120) -> width clamped to 120, height -> 60.
			maxClamped = Container(Attrs(MaxWidth(120), AspectRatio(2)), func() {
				Element(Attrs(FixSize(200, 10)))
			})
			// Width 100 with ratio 2 wants height 50, clamped up by MinHeight(80).
			minClamped = Element(Attrs(FixWidth(100), MinHeight(80), AspectRatio(2)))
			// Unconstrained badge with 20x10 content and AspectRatio(1) -> 20x20.
			badge = Container(Attrs(AspectRatio(1)), func() {
				Element(Attrs(FixSize(20, 10)))
			})
			// Non-positive / NaN / Inf ratios are ignored.
			invalid = Element(Attrs(FixWidth(50), AspectRatio(float32(math.NaN()))))
		})
	})

	assertNear(t, "fixW.W", GetResolvedRectOf(fixW).Size[0], 160)
	assertNear(t, "fixW.H", GetResolvedRectOf(fixW).Size[1], 90)
	assertNear(t, "fixH.W", GetResolvedRectOf(fixH).Size[0], 160)
	assertNear(t, "fixH.H", GetResolvedRectOf(fixH).Size[1], 90)
	assertNear(t, "bothFixed.W", GetResolvedRectOf(bothFixed).Size[0], 100)
	assertNear(t, "bothFixed.H", GetResolvedRectOf(bothFixed).Size[1], 100)
	assertNear(t, "maxClamped.W", GetResolvedRectOf(maxClamped).Size[0], 120)
	assertNear(t, "maxClamped.H", GetResolvedRectOf(maxClamped).Size[1], 60)
	assertNear(t, "minClamped.W", GetResolvedRectOf(minClamped).Size[0], 100)
	assertNear(t, "minClamped.H", GetResolvedRectOf(minClamped).Size[1], 80)
	assertNear(t, "badge.W", GetResolvedRectOf(badge).Size[0], 20)
	assertNear(t, "badge.H", GetResolvedRectOf(badge).Size[1], 20)
	assertNear(t, "invalid.W", GetResolvedRectOf(invalid).Size[0], 50)
	assertNear(t, "invalid.H", GetResolvedRectOf(invalid).Size[1], 0)

	// Direct Expand + AspectRatio sibling ahead of Grow(1) feed in a Column.
	runLayoutFrame(400, 500, func() {
		Container(Attrs(NoAnimate, FixSize(400, 500)), func() {
			banner = Element(Attrs(Expand, AspectRatio(2))) // 400x200
			feed = Element(Attrs(Expand, Grow(1)))          // remaining 400x300
		})
	})
	assertNear(t, "banner.W", GetResolvedRectOf(banner).Size[0], 400)
	assertNear(t, "banner.H", GetResolvedRectOf(banner).Size[1], 200)
	assertNear(t, "feed.Y", GetResolvedRectOf(feed).Origin[1], 200)
	assertNear(t, "feed.H", GetResolvedRectOf(feed).Size[1], 300)
}

func TestAspectRatioUnwindReflowAndMeasure(t *testing.T) {
	InitFontSubsystem()
	ResetInputSession()

	// Responsive Expand + AspectRatio nested inside a 2-level content-height
	// Card with Padding, alongside a Grow(1) Feed sibling.
	var outerCard, innerCard, banner, feed ContainerId
	runLayoutFrame(400, 500, func() {
		Container(Attrs(NoAnimate, FixSize(400, 500)), func() {
			outerCard = Container(Attrs(Expand, Pad(10)), func() {
				innerCard = Container(Attrs(Expand), func() {
					banner = Element(Attrs(Expand, AspectRatio(2))) // width 380 -> height 190
				})
			})
			feed = Element(Attrs(Expand, Grow(1))) // remaining 500 - 210 = 290
		})
	})

	assertNear(t, "banner.W", GetResolvedRectOf(banner).Size[0], 380)
	assertNear(t, "banner.H", GetResolvedRectOf(banner).Size[1], 190)
	assertNear(t, "innerCard.H", GetResolvedRectOf(innerCard).Size[1], 190)
	assertNear(t, "outerCard.H", GetResolvedRectOf(outerCard).Size[1], 210)
	assertNear(t, "feed.Y", GetResolvedRectOf(feed).Origin[1], 210)
	assertNear(t, "feed.H", GetResolvedRectOf(feed).Size[1], 290)

	// Measure sees the unwound content height on the first call.
	measured := Measure(Vec2{320, 0}, func() {
		Container(Attrs(FixWidth(320), Pad(10)), func() {
			Element(Attrs(Expand, AspectRatio(2))) // 300x150 + 20 pad = 320x170
		})
	})
	assertNear(t, "measured.W", measured[0], 320)
	assertNear(t, "measured.H", measured[1], 170)

	// Row with Grow(1)+AspectRatio beside Grow(1)+Expand inside content-height Row:
	// cross height unwinds and the Expand sibling stretches to match.
	var row, left, right ContainerId
	runLayoutFrame(400, 500, func() {
		Container(Attrs(NoAnimate, FixSize(400, 500)), func() {
			row = Container(Attrs(Row, Expand), func() {
				left = Element(Attrs(Grow(1), AspectRatio(1))) // 200x200
				right = Element(Attrs(Grow(1), Expand))        // 200x200
			})
		})
	})
	assertNear(t, "row.H", GetResolvedRectOf(row).Size[1], 200)
	assertNear(t, "left.Size.W", GetResolvedRectOf(left).Size[0], 200)
	assertNear(t, "left.Size.H", GetResolvedRectOf(left).Size[1], 200)
	assertNear(t, "right.Size.W", GetResolvedRectOf(right).Size[0], 200)
	assertNear(t, "right.Size.H", GetResolvedRectOf(right).Size[1], 200)
}

func TestFlexShrinkWaterFillingAndDefaultStability(t *testing.T) {
	InitFontSubsystem()
	ResetInputSession()

	// Default Shrink == 0 never shrinks overflowing children.
	var noShrinkA, noShrinkB ContainerId
	runLayoutFrame(200, 100, func() {
		Container(Attrs(NoAnimate, Row, FixSize(200, 100)), func() {
			noShrinkA = Container(Attrs(), func() { Element(Attrs(FixSize(150, 30))) })
			noShrinkB = Container(Attrs(), func() { Element(Attrs(FixSize(150, 30))) })
		})
	})
	assertNear(t, "noShrinkA.W", GetResolvedRectOf(noShrinkA).Size[0], 150)
	assertNear(t, "noShrinkB.W", GetResolvedRectOf(noShrinkB).Size[0], 150)

	// Multi-step water-filling with MinWidth clamp:
	// A: base=120, Shrink(2), MinWidth(80) -> hits floor 80 (absorbs 40)
	// B: base=180, Shrink(1), MinWidth(20) -> absorbs remaining 60 -> 120
	// Total fits 200 exactly.
	var shrinkA, shrinkB ContainerId
	runLayoutFrame(200, 100, func() {
		Container(Attrs(NoAnimate, Row, FixSize(200, 100)), func() {
			shrinkA = Container(Attrs(Shrink(2), MinWidth(80)), func() { Element(Attrs(FixSize(120, 30))) })
			shrinkB = Container(Attrs(Shrink(1), MinWidth(20)), func() { Element(Attrs(FixSize(180, 30))) })
		})
	})
	assertNear(t, "shrinkA.W", GetResolvedRectOf(shrinkA).Size[0], 80)
	assertNear(t, "shrinkB.W", GetResolvedRectOf(shrinkB).Size[0], 120)
	assertNear(t, "shrinkB.X", GetResolvedRectOf(shrinkB).Origin[0], 80)

	// Shrinking an item with AspectRatio updates its cross axis and line height.
	var row, sq ContainerId
	runLayoutFrame(100, 200, func() {
		Container(Attrs(NoAnimate, FixSize(100, 200)), func() {
			row = Container(Attrs(Row, FixWidth(100)), func() {
				sq = Container(Attrs(Shrink(1), AspectRatio(1)), func() { Element(Attrs(FixSize(200, 200))) })
			})
		})
	})
	assertNear(t, "sq.W", GetResolvedRectOf(sq).Size[0], 100)
	assertNear(t, "sq.H", GetResolvedRectOf(sq).Size[1], 100)
	assertNear(t, "row.H", GetResolvedRectOf(row).Size[1], 100)
}

func TestSpaceAlignmentsAndCrossGap(t *testing.T) {
	InitFontSubsystem()
	ResetInputSession()

	// MainSpaceBetween with Gap(10) and an interspersed Float sibling.
	// Row width = 220, items = 3 x 40, base gaps = 2 x 10 -> content = 140, extra = 80 -> between = 40 -> total step = 50.
	// Origins: 0, 90, 180. Float at (5, 5) does not consume any space-between gap.
	var sb0, sb1, sb2, flt ContainerId
	runLayoutFrame(220, 60, func() {
		Container(Attrs(NoAnimate, Row, Gap(10), FixSize(220, 60), MainSpaceBetween), func() {
			sb0 = Element(Attrs(FixSize(40, 20)))
			flt = Element(Attrs(Float(5, 5), FixSize(10, 10)))
			sb1 = Element(Attrs(FixSize(40, 20)))
			sb2 = Element(Attrs(FixSize(40, 20)))
		})
	})
	assertNear(t, "sb0.X", GetResolvedRectOf(sb0).Origin[0], 0)
	assertNear(t, "sb1.X", GetResolvedRectOf(sb1).Origin[0], 90)
	assertNear(t, "sb2.X", GetResolvedRectOf(sb2).Origin[0], 180)
	assertNear(t, "flt.X", GetResolvedRectOf(flt).Origin[0], 5)

	// MainSpaceAround: width 200, 2 x 40 (no gap) -> extra = 120 -> step = 60, lead = 30 -> origins 30, 130.
	var sa0, sa1 ContainerId
	runLayoutFrame(200, 60, func() {
		Container(Attrs(NoAnimate, Row, FixSize(200, 60), MainSpaceAround), func() {
			sa0 = Element(Attrs(FixSize(40, 20)))
			sa1 = Element(Attrs(FixSize(40, 20)))
		})
	})
	assertNear(t, "sa0.X", GetResolvedRectOf(sa0).Origin[0], 30)
	assertNear(t, "sa1.X", GetResolvedRectOf(sa1).Origin[0], 130)

	// MainSpaceEvenly: width 200, 2 x 40 -> extra = 120 -> step = 40, lead = 40 -> origins 40, 120.
	var se0, se1 ContainerId
	runLayoutFrame(200, 60, func() {
		Container(Attrs(NoAnimate, Row, FixSize(200, 60), MainSpaceEvenly), func() {
			se0 = Element(Attrs(FixSize(40, 20)))
			se1 = Element(Attrs(FixSize(40, 20)))
		})
	})
	assertNear(t, "se0.X", GetResolvedRectOf(se0).Origin[0], 40)
	assertNear(t, "se1.X", GetResolvedRectOf(se1).Origin[0], 120)

	// Overflow (extra < 0) clamps to start (0) and never produces negative spacing.
	var ov0, ov1 ContainerId
	runLayoutFrame(60, 40, func() {
		Container(Attrs(NoAnimate, Row, FixSize(60, 40), MainSpaceBetween), func() {
			ov0 = Element(Attrs(FixSize(50, 20)))
			ov1 = Element(Attrs(FixSize(50, 20)))
		})
	})
	assertNear(t, "ov0.X", GetResolvedRectOf(ov0).Origin[0], 0)
	assertNear(t, "ov1.X", GetResolvedRectOf(ov1).Origin[0], 50)

	// CrossGap(0) stays 0 (does not fall back to Gap), unset falls back to Gap,
	// and CrossAlign(AlignSpaceBetween) distributes space across wrap lines.
	var line2ZeroCross, line2DefaultCross, line2SpaceBetween ContainerId
	runLayoutFrame(300, 300, func() {
		Container(Attrs(NoAnimate, FixSize(300, 300)), func() {
			// Gap(10) + CrossGap(0): two 60px items in 100px width -> wraps; row 2 starts at y = 20.
			Container(Attrs(Row, Wrap, Gap(10), CrossGap(0), FixWidth(100)), func() {
				Element(Attrs(FixSize(60, 20)))
				line2ZeroCross = Element(Attrs(FixSize(60, 20)))
			})
			// Gap(10) without CrossGap: row 2 starts at y = 20 + 10 = 30 relative to container.
			Container(Attrs(Row, Wrap, Gap(10), FixWidth(100)), func() {
				Element(Attrs(FixSize(60, 20)))
				line2DefaultCross = Element(Attrs(FixSize(60, 20)))
			})
			// Multi-line Wrap with CrossAlign(AlignSpaceBetween) in height 100:
			// line 1 at y=0 (h=20), line 2 pushed flush to bottom y=80 (h=20).
			Container(Attrs(Row, Wrap, Gap2(10, 0), FixSize(100, 100), CrossAlign(AlignSpaceBetween)), func() {
				Element(Attrs(FixSize(60, 20)))
				line2SpaceBetween = Element(Attrs(FixSize(60, 20)))
			})
		})
	})
	assertNear(t, "line2ZeroCross.Y", GetResolvedRectOf(line2ZeroCross).Origin[1], 20)
	// Second container starts at y=40 (20+20); its line 2 is at 40 + 30 = 70.
	assertNear(t, "line2DefaultCross.Y", GetResolvedRectOf(line2DefaultCross).Origin[1], 70)
	// Third container starts at y=40+50=90; its line 2 is at 90 + 80 = 170.
	assertNear(t, "line2SpaceBetween.Y", GetResolvedRectOf(line2SpaceBetween).Origin[1], 170)
}

func TestGrid2DTracksColSpanCascadeAndAspectRatio(t *testing.T) {
	InitFontSubsystem()
	ResetInputSession()

	// 1. Mixed GridTracks(TrackFixed(100), TrackAuto(), TrackFr(1), TrackFr(2)) with GridGap(10, 20).
	// Total width = 500, gaps = 3*10 = 30.
	// Col 0 = 100 (Fixed), Col 1 = 70 (Auto, widest item), remaining = 500 - 30 - 100 - 70 = 300 -> Col 2 = 100, Col 3 = 200.
	var c0, c1, c2, c3, r2c0, spanCell, tallCell ContainerId
	runLayoutFrame(500, 300, func() {
		Container(Attrs(NoAnimate, FixSize(500, 300)), func() {
			Container(Attrs(Expand, GridTracks(TrackFixed(100), TrackAuto(), TrackFr(1), TrackFr(2)), GridGap(10, 20)), func() {
				c0 = Element(Attrs(Expand, FixHeight(30)))
				c1 = Element(Attrs(FixSize(70, 30)))
				c2 = Element(Attrs(Expand, FixHeight(30)))
				c3 = Element(Attrs(Expand, FixHeight(30)))
				// Row 2: 1-col item + ColSpan(2) + 1-col item with Grow(1) stretching to tallest cell in row.
				r2c0 = Element(Attrs(Expand, FixHeight(50)))
				spanCell = Element(Attrs(Expand, ColSpan(2), FixHeight(25)))
				tallCell = Element(Attrs(Expand, Grow(1)))
			})
		})
	})

	assertNear(t, "c0.X", GetResolvedRectOf(c0).Origin[0], 0)
	assertNear(t, "c0.W", GetResolvedRectOf(c0).Size[0], 100)
	assertNear(t, "c1.X", GetResolvedRectOf(c1).Origin[0], 110)
	assertNear(t, "c1.W", GetResolvedRectOf(c1).Size[0], 70)
	assertNear(t, "c2.X", GetResolvedRectOf(c2).Origin[0], 190)
	assertNear(t, "c2.W", GetResolvedRectOf(c2).Size[0], 100)
	assertNear(t, "c3.X", GetResolvedRectOf(c3).Origin[0], 300)
	assertNear(t, "c3.W", GetResolvedRectOf(c3).Size[0], 200)
	assertNear(t, "r2c0.Y", GetResolvedRectOf(r2c0).Origin[1], 50) // 30 + rowGap(20)
	assertNear(t, "spanCell.X", GetResolvedRectOf(spanCell).Origin[0], 110)
	assertNear(t, "spanCell.W", GetResolvedRectOf(spanCell).Size[0], 180) // 70 + 10 + 100
	assertNear(t, "tallCell.X", GetResolvedRectOf(tallCell).Origin[0], 300)
	assertNear(t, "tallCell.W", GetResolvedRectOf(tallCell).Size[0], 200)
	assertNear(t, "tallCell.H", GetResolvedRectOf(tallCell).Size[1], 50) // Grow(1) stretches to rowH

	// 2. ColSpan wrapping when remaining columns < span + ColSpan > K clamp.
	var w0, w1, w2 ContainerId
	runLayoutFrame(320, 200, func() {
		Container(Attrs(NoAnimate, FixWidth(320), Grid(3), Gap(10)), func() {
			w0 = Element(Attrs(Expand, FixHeight(20)))              // col 0
			w1 = Element(Attrs(Expand, ColSpan(2), FixHeight(20)))  // cols 1..2
			w2 = Element(Attrs(Expand, ColSpan(99), FixHeight(20))) // clamps to 3, wraps to row 2
		})
	})
	assertNear(t, "w0.W", GetResolvedRectOf(w0).Size[0], 100)
	assertNear(t, "w1.X", GetResolvedRectOf(w1).Origin[0], 110)
	assertNear(t, "w1.W", GetResolvedRectOf(w1).Size[0], 210)
	assertNear(t, "w2.Y", GetResolvedRectOf(w2).Origin[1], 30)
	assertNear(t, "w2.W", GetResolvedRectOf(w2).Size[0], 320)

	// 3. Open-time MaxSize[0] cascade wraps text inside TrackFixed(90) on frame 1,
	//    and ModAttrs(ColSpan(2)) updates cascaded MaxWidth before children build.
	longText := "word word word word word word word word word word"
	var fixedTextCell, spanModCell ContainerId
	singleLineH := Measure(Vec2{1000, 0}, func() { Label(longText, FontSize(14)) })[1]
	runLayoutFrame(600, 400, func() {
		Container(Attrs(NoAnimate, GridTracks(TrackFixed(90), TrackFixed(90), TrackFr(1)), Gap(10)), func() {
			fixedTextCell = Container(Attrs(), func() {
				Label(longText, FontSize(14))
			})
			// Starts at col 1 (TrackFixed(90)), ModAttrs(ColSpan(2)) spans col 1+2
			// (no grid MaxWidth -> unbounded, or under fixed grid -> wider than 90).
			spanModCell = Container(Attrs(), func() {
				ModAttrs(ColSpan(2))
				Label(longText, FontSize(14))
			})
		})
	})
	if GetResolvedRectOf(fixedTextCell).Size[0] > 91 {
		t.Fatalf("TrackFixed(90) text cell width = %.1f, want <= 90 (frame-1 wrap cascade)", GetResolvedRectOf(fixedTextCell).Size[0])
	}
	if GetResolvedRectOf(fixedTextCell).Size[1] <= singleLineH*1.5 {
		t.Fatalf("TrackFixed(90) text cell height = %.1f, expected wrapped > %.1f", GetResolvedRectOf(fixedTextCell).Size[1], singleLineH*1.5)
	}
	if GetResolvedRectOf(spanModCell).Size[0] <= 95 {
		t.Fatalf("ModAttrs(ColSpan(2)) text cell width = %.1f, expected wider than single 90px column", GetResolvedRectOf(spanModCell).Size[0])
	}

	// 4. AspectRatio inside a content-height Grid unwinds parent height cleanly.
	var gridBox, cardCell, belowGrid ContainerId
	runLayoutFrame(420, 400, func() {
		Container(Attrs(NoAnimate, FixSize(420, 400)), func() {
			gridBox = Container(Attrs(Expand, Grid(2), Gap(20)), func() {
				cardCell = Element(Attrs(Expand, AspectRatio(2))) // cellW=200 -> h=100
				Element(Attrs(Expand, FixHeight(40)))
			})
			belowGrid = Element(Attrs(Expand, FixHeight(30)))
		})
	})
	assertNear(t, "cardCell.W", GetResolvedRectOf(cardCell).Size[0], 200)
	assertNear(t, "cardCell.H", GetResolvedRectOf(cardCell).Size[1], 100)
	assertNear(t, "gridBox.H", GetResolvedRectOf(gridBox).Size[1], 100)
	assertNear(t, "belowGrid.Y", GetResolvedRectOf(belowGrid).Origin[1], 100)
}

func TestOffsetPreservesFlowAndShiftsHitTest(t *testing.T) {
	InitFontSubsystem()
	ResetInputSession()

	var shifted, sibling ContainerId
	var shiftedHovered, siblingHovered bool
	build := func() {
		Container(Attrs(NoAnimate, FixSize(300, 200)), func() {
			shifted = Container(Attrs(FixSize(80, 40), Offset(25, 15)), func() {
				shiftedHovered = IsHovered()
			})
			sibling = Container(Attrs(FixSize(80, 40)), func() {
				siblingHovered = IsHovered()
			})
		})
	}

	// Frame 1: build layout.
	runLayoutFrame(300, 200, build)
	assertNear(t, "shifted.X", GetResolvedRectOf(shifted).Origin[0], 25)
	assertNear(t, "shifted.Y", GetResolvedRectOf(shifted).Origin[1], 15)
	// Sibling remains at normal flow Y=40 (unaffected by shifted's Offset).
	assertNear(t, "sibling.X", GetResolvedRectOf(sibling).Origin[0], 0)
	assertNear(t, "sibling.Y", GetResolvedRectOf(sibling).Origin[1], 40)

	// Pointer at (95, 25) is inside shifted's offset rect [25..105, 15..55] and outside its original [0..80, 0..40].
	ui.Host.Input.MousePoint = Vec2{95, 25}
	runLayoutFrame(300, 200, build)
	if !shiftedHovered || siblingHovered {
		t.Fatalf("hover at offset point (95,25): shifted=%v sibling=%v, want true/false", shiftedHovered, siblingHovered)
	}

	// Pointer at (10, 10) is inside original rect [0..80, 0..40] but outside shifted [25..105, 15..55].
	ui.Host.Input.MousePoint = Vec2{10, 10}
	runLayoutFrame(300, 200, build)
	if shiftedHovered || siblingHovered {
		t.Fatalf("hover at original point (10,10): shifted=%v sibling=%v, want false/false", shiftedHovered, siblingHovered)
	}
}

func TestStickyClampingHitTestPaintOrderAndZeroAnimLag(t *testing.T) {
	InitFontSubsystem()
	ResetInputSession()

	scrollY := float32(0)
	var (
		vp, sec1, hdr1, row1, hdr2, explicitZ0 ContainerId
		hdr1Hovered, row1Hovered               bool
		hdr1Focus, row1Focus                   ContainerId
	)
	build := func() {
		vp = Container(Attrs(Viewport, FixSize(300, 200)), func() {
			ScrollOnInput()
			SetScrollOffset(Vec2{0, scrollY})
			// Section 1: height 200 (header 40 + 4 rows of 40)
			sec1 = Container(Attrs(Expand), func() {
				// Enable YesAnimate on header to verify Sticky has ZERO scroll lag even with AnimPos!
				hdr1 = Container(Attrs(Expand, FixHeight(40), StickyTop(10), Focusable, YesAnimate, Background(210, 50, 50, 1)), func() {
					hdr1Focus = CurrentId()
					hdr1Hovered = IsHovered()
				})
				row1 = Container(Attrs(Expand, FixHeight(40), Focusable, Background(120, 50, 50, 1)), func() {
					row1Focus = CurrentId()
					row1Hovered = IsHovered()
				})
				Element(Attrs(Expand, FixHeight(40)))
				Element(Attrs(Expand, FixHeight(40)))
				Element(Attrs(Expand, FixHeight(40)))
			})
			// Section 2: height 300 (header 40 + 260 body)
			Container(Attrs(Expand), func() {
				hdr2 = Container(Attrs(Expand, FixHeight(40), Sticky, Background(30, 50, 50, 1)), nil)
				explicitZ0 = Element(Attrs(Expand, FixHeight(260), Sticky, Z(0)))
			})
		})
	}

	// Frame 1 (scrollY = 0): hdr1 sits at natural Y=10? No, natural Y=0 clamped up by StickyTop(10) -> Y=10!
	// Wait: natural Y=0 < viewMin(0)+10 = 10 -> pinned at Y=10!
	runLayoutFrame(300, 200, build)
	assertNear(t, "hdr1.Y@0", GetResolvedRectOf(hdr1).Origin[1], 10)
	assertNear(t, "row1.Y@0", GetResolvedRectOf(row1).Origin[1], 40) // sibling flow untouched
	assertNear(t, "sec1.H@0", GetResolvedRectOf(sec1).Size[1], 200)
	assertNear(t, "hdr2.Y@0", GetResolvedRectOf(hdr2).Origin[1], 200)
	// Explicit Z(0) override was not clobbered by Sticky default Z=1.
	if explicitZ0Node := findContainerByNode(ui.current, resolveIdent(explicitZ0)); explicitZ0Node != nil {
		if explicitZ0Node.Z != 0 {
			t.Fatalf("explicit Z(0) on Sticky got Z=%v, want 0", explicitZ0Node.Z)
		}
	}
	// Source-order Tab focusables preserved despite hdr1 having default Z=1.
	if len(ui.focusables) < 2 || ui.focusables[0] != resolveIdent(hdr1Focus) || ui.focusables[1] != resolveIdent(row1Focus) {
		t.Fatalf("focusables order scrambled by Sticky default Z=1: %v", ui.focusables)
	}

	// Frame 2 (scrollY = 40, with non-zero timeDelta to exercise AnimPos):
	// row1 scrolls directly underneath hdr1's pinned band [10..50] (row1 is at Y=0..40).
	// hdr1 MUST snap immediately to Y=10 (zero animation lag) and win hit-test & paint order!
	ui.pinnedTimeDelta = true
	ui.timeDelta = 0.016
	scrollY = 40
	runLayoutFrame(300, 200, build)
	assertNear(t, "hdr1.Y@40", GetResolvedRectOf(hdr1).Origin[1], 10)
	assertNear(t, "row1.Y@40", GetResolvedRectOf(row1).Origin[1], 0)

	// Verify paint order: hdr1's blue fill (H=210) appears AFTER row1's green fill (H=120).
	surfs := LastFrameSurfaces()
	hdrIdx, rowIdx := -1, -1
	for i, s := range surfs {
		if s.Color1 == (Vec4{210, 50, 50, 1}) {
			hdrIdx = i
		}
		if s.Color1 == (Vec4{120, 50, 50, 1}) {
			rowIdx = i
		}
	}
	if hdrIdx < 0 || rowIdx < 0 || hdrIdx <= rowIdx {
		t.Fatalf("Sticky header should paint after scrolled-under row: hdrIdx=%d rowIdx=%d", hdrIdx, rowIdx)
	}

	// Hit-test at (50, 25) — inside BOTH hdr1 [10..50] and row1 [0..40]; hdr1 must win!
	ui.Host.Input.MousePoint = Vec2{50, 25}
	runLayoutFrame(300, 200, build)
	if !hdr1Hovered || row1Hovered {
		t.Fatalf("hit-test over pinned Sticky header: hdr1=%v row1=%v, want true/false", hdr1Hovered, row1Hovered)
	}

	// Frame 4 (scrollY = 170): sec1 spans [-170..30], so boundMax-40 = -10 -> hdr1 smoothly pushed to Y=-10!
	scrollY = 170
	runLayoutFrame(300, 200, build)
	assertNear(t, "hdr1.Y@170", GetResolvedRectOf(hdr1).Origin[1], -10)
	assertNear(t, "hdr2.Y@170", GetResolvedRectOf(hdr2).Origin[1], 30)

	// Idle stability: two consecutive frames at constant scrollY produce identical SurfacesHash
	// and FrameHasChanges == false.
	ui.pinnedTimeDelta = false
	outA := runLayoutFrame(300, 200, build)
	outB := runLayoutFrame(300, 200, build)
	if outA.SurfacesHash != outB.SurfacesHash || outB.FrameHasChanges {
		t.Fatalf("idle sticky frame should be stable: hashA=%d hashB=%d changed=%v", outA.SurfacesHash, outB.SurfacesHash, outB.FrameHasChanges)
	}
	_ = vp
}

func TestStickyDirectChildAndNestedOrthogonalScrollports(t *testing.T) {
	InitFontSubsystem()
	ResetInputSession()

	// 1. Direct child of scrollport (container == scrollAnc): StickyTop + StickyBottom.
	var topPin, botPin ContainerId
	runLayoutFrame(200, 200, func() {
		Container(Attrs(Viewport, FixSize(200, 200)), func() {
			ScrollOnInput()
			SetScrollOffset(Vec2{0, 100})
			topPin = Element(Attrs(Expand, FixHeight(30), StickyTop(0)))
			Element(Attrs(Expand, FixHeight(440)))
			botPin = Element(Attrs(Expand, FixHeight(30), StickyBottom(0)))
		})
	})
	assertNear(t, "direct topPin.Y", GetResolvedRectOf(topPin).Origin[1], 0)
	assertNear(t, "direct botPin.Y", GetResolvedRectOf(botPin).Origin[1], 170)

	// 2. Orthogonal nested scrollports: horizontal strip inside vertical viewport.
	//    A StickyTop+StickyLeft element pins vertically to the outer vertical viewport
	//    and horizontally to the inner horizontal scrollport.
	var orthoPin ContainerId
	runLayoutFrame(200, 200, func() {
		Container(Attrs(Viewport, FixSize(200, 200)), func() {
			ScrollOnInput()
			SetScrollOffset(Vec2{0, 60})
			Element(Attrs(Expand, FixHeight(30)))
			// Horizontal-only scrollport (height 80, content width 600).
			Container(Attrs(Row, Clip, Extrinsic, FixSize(200, 80), NoAnimate), func() {
				ScrollOnInput()
				SetScrollOffset(Vec2{120, 0})
				orthoPin = Element(Attrs(FixSize(50, 30), StickyTop(0), StickyLeft(5)))
				Element(Attrs(FixSize(550, 30)))
			})
			Element(Attrs(Expand, FixHeight(400)))
		})
	})
	// Horizontal strip is at Y = 30 - 60 = -30 .. +50.
	// Outer vertical scrollport viewMin = 0, strip boundMax - 30 = 20 -> orthoPin Y = 0!
	// Inner horizontal scrollport viewMin = 0, StickyLeft(5) -> orthoPin X = 5!
	assertNear(t, "orthoPin.X", GetResolvedRectOf(orthoPin).Origin[0], 5)
	assertNear(t, "orthoPin.Y", GetResolvedRectOf(orthoPin).Origin[1], 0)
}

func TestMaxWidthCascadeAndExpandClamp(t *testing.T) {
	InitFontSubsystem()
	ResetInputSession()

	var card, inner ContainerId
	buildResponsive := func() {
		Container(Attrs(NoAnimate, Viewport, CrossMid, Pad(10)), func() {
			card = Container(Attrs(Expand, MaxWidth(530), Pad(10)), func() {
				inner = Element(Attrs(MinWidth(500), FixHeight(20)))
			})
		})
	}

	// Narrow 375pt viewport (Pad 10 -> 355pt avail): MaxWidth(530) clamps down to 355pt
	// and cascades 335pt (355 - 20 card pad) to inner.
	runLayoutFrame(375, 400, buildResponsive)
	assertNear(t, "narrow card.X", GetResolvedRectOf(card).Origin[0], 10)
	assertNear(t, "narrow card.W", GetResolvedRectOf(card).Size[0], 355)
	assertNear(t, "narrow inner.W", GetResolvedRectOf(inner).Size[0], 335)

	// Wide 900pt viewport (Pad 10 -> 880pt avail): Expand caps at MaxWidth(530)
	// and CrossMid centers it at (900 - 530) / 2 = 185.
	runLayoutFrame(900, 400, buildResponsive)
	assertNear(t, "wide card.W", GetResolvedRectOf(card).Size[0], 530)
	assertNear(t, "wide card.X", GetResolvedRectOf(card).Origin[0], 185)
	assertNear(t, "wide inner.W", GetResolvedRectOf(inner).Size[0], 500)

	// FixWidth / FixSize inside a narrow 200pt scrollport must NOT be crushed.
	var scrollPort, fixWBox, fixSizeBox, optOutBox ContainerId
	runLayoutFrame(200, 300, func() {
		scrollPort = Container(Attrs(NoAnimate, Viewport, FixSize(200, 300)), func() {
			ScrollOnInput()
			fixWBox = Element(Attrs(FixWidth(600), FixHeight(40)))
			fixSizeBox = Element(Attrs(FixSize(600, 100)))
			optOutBox = Container(Attrs(UnsetMaxCross, MaxWidth(530)), func() {
				Element(Attrs(MinWidth(600), FixHeight(20)))
			})
		})
	})
	assertNear(t, "fixWBox.W", GetResolvedRectOf(fixWBox).Size[0], 600)
	assertNear(t, "fixSizeBox.W", GetResolvedRectOf(fixSizeBox).Size[0], 600)
	assertNear(t, "fixSizeBox.H", GetResolvedRectOf(fixSizeBox).Size[1], 100)
	assertNear(t, "scrollPort.ContentW", GetRenderDataOf(scrollPort).ContentSize[0], 600)
	// Attrs(UnsetMaxCross, MaxWidth(530)) overrides the 200pt parent cascade while keeping 530pt cap.
	assertNear(t, "optOutBox.W", GetResolvedRectOf(optOutBox).Size[0], 530)

	// Grid ModAttrs(ColSpan(2)) preserves explicit MaxWidth(300) when 1-col (200)
	// widens to 2-col (410).
	var gridSpanCell, gridSpanInner ContainerId
	runLayoutFrame(410, 200, func() {
		Container(Attrs(NoAnimate, Grid(2), Gap(10), FixWidth(410)), func() {
			gridSpanCell = Container(Attrs(Expand, MaxWidth(300)), func() {
				ModAttrs(ColSpan(2))
				gridSpanInner = Element(Attrs(MinWidth(400), FixHeight(20)))
			})
		})
	})
	assertNear(t, "gridSpanCell.W", GetResolvedRectOf(gridSpanCell).Size[0], 300)
	assertNear(t, "gridSpanInner.W", GetResolvedRectOf(gridSpanInner).Size[0], 300)
}

func TestPerAxisExtrinsicWidthAndHeight(t *testing.T) {
	InitFontSubsystem()
	ResetInputSession()

	// 1. ExtrinsicWidth toolbar: takes parent's 300pt width (never widens parent)
	//    while sizing height from children (32 + 12 pad = 44pt).
	var col, toolbar ContainerId
	runLayoutFrame(500, 300, func() {
		Container(Attrs(NoAnimate, Row, FixSize(500, 300)), func() {
			col = Container(Attrs(FixWidth(300), Expand), func() {
				toolbar = Container(Attrs(Row, Expand, ExtrinsicWidth, Clip, Pad(6), Gap(8)), func() {
					Element(Attrs(FixSize(300, 32)))
					Element(Attrs(FixSize(300, 24)))
				})
			})
		})
	})
	assertNear(t, "col.W", GetResolvedRectOf(col).Size[0], 300)
	assertNear(t, "toolbar.W", GetResolvedRectOf(toolbar).Size[0], 300)
	assertNear(t, "toolbar.H", GetResolvedRectOf(toolbar).Size[1], 44)
	assertNear(t, "toolbar.ContentW", GetRenderDataOf(toolbar).ContentSize[0], 608)

	// 2. ExtrinsicHeight strip: sizes width from children (110 + 8 pad = 118pt)
	//    while taking parent Row's 180pt height (never pushes Row taller).
	var row, strip ContainerId
	runLayoutFrame(500, 300, func() {
		row = Container(Attrs(NoAnimate, Row, FixHeight(180)), func() {
			strip = Container(Attrs(Expand, ExtrinsicHeight, Clip, Pad(4), Gap(4)), func() {
				for range 10 {
					Element(Attrs(FixSize(110, 46)))
				}
			})
		})
	})
	assertNear(t, "row.H", GetResolvedRectOf(row).Size[1], 180)
	assertNear(t, "strip.W", GetResolvedRectOf(strip).Size[0], 118)
	assertNear(t, "strip.H", GetResolvedRectOf(strip).Size[1], 180)

	// 3. Collapsed-extrinsic diagnostic triggers ONLY on the collapsed extrinsic axis.
	var okBar, badW, badH ContainerId
	prevWarn := layoutWarnings
	layoutWarnings = true
	defer func() { layoutWarnings = prevWarn }()
	runLayoutFrame(300, 300, func() {
		Container(Attrs(NoAnimate, FixSize(300, 300)), func() {
			// Healthy ExtrinsicWidth with Expand: no warning on either axis.
			okBar = Container(Attrs(Row, Expand, ExtrinsicWidth, Clip), func() {
				Element(Attrs(FixSize(50, 20)))
			})
			// Collapsed ExtrinsicWidth (no Expand/Grow/MinWidth): warns on width (bit 0) only.
			badW = Container(Attrs(Row, ExtrinsicWidth, Clip), func() {
				Element(Attrs(FixSize(50, 20)))
			})
			// Collapsed ExtrinsicHeight (no Grow/MinHeight in Column): warns on height (bit 1) only.
			badH = Container(Attrs(ExtrinsicHeight, Clip), func() {
				Element(Attrs(FixSize(50, 20)))
			})
		})
	})
	if got := resolveIdent(okBar).layoutWarned; got != 0 {
		t.Fatalf("okBar.layoutWarned = %d, want 0", got)
	}
	if got := resolveIdent(badW).layoutWarned; got != 1 {
		t.Fatalf("badW.layoutWarned = %d, want 1 (width only)", got)
	}
	if got := resolveIdent(badH).layoutWarned; got != 2 {
		t.Fatalf("badH.layoutWarned = %d, want 2 (height only)", got)
	}
}

func TestOutsideWrapReflowSinglePass(t *testing.T) {
	InitFontSubsystem()
	ResetInputSession()

	var card, outerRow, chipWrap, trailingBtn, siblingBody ContainerId
	var chips [5]ContainerId

	build := func(cardW float32, chipWrapExpand bool) func() {
		return func() {
			Container(Attrs(NoAnimate, FixSize(cardW, 500)), func() {
				card = Container(Attrs(FixWidth(cardW), Pad(12)), func() {
					outerRow = Container(Attrs(Row, Expand, Gap(8)), func() {
						wrapAttrs := Attrs(Row, Grow(1), ExtrinsicWidth, Wrap, Gap(6))
						if chipWrapExpand {
							wrapAttrs = AttrsWith(wrapAttrs, Expand)
						}
						chipWrap = Container(wrapAttrs, func() {
							for i := range chips {
								chips[i] = Element(Attrs(FixSize(70, 28)))
							}
						})
						trailingBtn = Element(Attrs(FixSize(74, 32)))
					})
				})
				siblingBody = Element(Attrs(Expand, Grow(1)))
			})
		}
	}

	// Single-pass verification: FrameNumber advances by exactly 1 (no settle pass!).
	// Card inner width = 324 - 24 = 300. TrailingBtn = 74, Gap = 8 -> ChipWrap width = 218.
	// 5 chips of 70x28 with Gap(6): 2 per row (70+6+70 = 146 <= 218; 3rd = 222 > 218) -> 3 rows.
	// Wrapped height = 3*28 + 2*6 = 96. Card height = 96 + 24 = 120.
	startFrame := ui.FrameNumber
	runLayoutFrame(324, 500, build(324, false))
	if got := ui.FrameNumber - startFrame; got != 1 {
		t.Fatalf("outside Wrap reflow used %d passes, want 1 (single pass)", got)
	}
	assertNear(t, "chipWrap.W", GetResolvedRectOf(chipWrap).Size[0], 218)
	assertNear(t, "chipWrap.H", GetResolvedRectOf(chipWrap).Size[1], 96)
	assertNear(t, "trailingBtn.X", GetResolvedRectOf(trailingBtn).Origin[0], 12+218+8)
	assertNear(t, "trailingBtn.W", GetResolvedRectOf(trailingBtn).Size[0], 74)
	assertNear(t, "outerRow.H", GetResolvedRectOf(outerRow).Size[1], 96)
	assertNear(t, "card.H", GetResolvedRectOf(card).Size[1], 120)
	assertNear(t, "siblingBody.Y", GetResolvedRectOf(siblingBody).Origin[1], 120)
	assertNear(t, "siblingBody.H", GetResolvedRectOf(siblingBody).Size[1], 380)
	// Verify actual chip positions across all 3 rows.
	assertNear(t, "chip[0].Y", GetResolvedRectOf(chips[0]).Origin[1], 12)
	assertNear(t, "chip[2].Y", GetResolvedRectOf(chips[2]).Origin[1], 12+28+6)
	assertNear(t, "chip[4].Y", GetResolvedRectOf(chips[4]).Origin[1], 12+2*(28+6))

	// Even when caller also sets Expand on ChipWrap inside a content-height Row,
	// height still unwinds cleanly into OuterRow and Card.
	runLayoutFrame(324, 500, build(324, true))
	assertNear(t, "expand chipWrap.H", GetResolvedRectOf(chipWrap).Size[1], 96)
	assertNear(t, "expand card.H", GetResolvedRectOf(card).Size[1], 120)

	// Measure returns exact wrapped card height on the first call.
	measured := Measure(Vec2{324, 0}, func() {
		Container(Attrs(FixWidth(324), Pad(12)), func() {
			Container(Attrs(Row, Expand, Gap(8)), func() {
				Container(Attrs(Row, Grow(1), ExtrinsicWidth, Wrap, Gap(6)), func() {
					for range 5 {
						Element(Attrs(FixSize(70, 28)))
					}
				})
				Element(Attrs(FixSize(74, 32)))
			})
		})
	})
	assertNear(t, "measured.W", measured[0], 324)
	assertNear(t, "measured.H", measured[1], 120)

	// Resize wide (500pt -> ChipWrap = 394 >= 374): unwraps to 1 row (height 28, outerRow = 32 from button).
	runLayoutFrame(500, 500, build(500, false))
	assertNear(t, "wide chipWrap.H", GetResolvedRectOf(chipWrap).Size[1], 28)
	assertNear(t, "wide outerRow.H", GetResolvedRectOf(outerRow).Size[1], 32)
	assertNear(t, "wide card.H", GetResolvedRectOf(card).Size[1], 56)

	// Idle stability: two consecutive frames produce identical SurfacesHash.
	outA := runLayoutFrame(324, 500, build(324, false))
	outB := runLayoutFrame(324, 500, build(324, false))
	if outA.SurfacesHash != outB.SurfacesHash || outB.FrameHasChanges {
		t.Fatalf("idle wrap reflow frame should be stable: hashA=%d hashB=%d changed=%v", outA.SurfacesHash, outB.SurfacesHash, outB.FrameHasChanges)
	}
}
