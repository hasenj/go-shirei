package main

import (
	"fmt"

	. "go.hasen.dev/shirei"
	. "go.hasen.dev/shirei/widgets"
)

func (w *workbenchState) renderLayoutLabTab() {
	Container(Attrs(Grow(1), Expand, Extrinsic, Clip, Pad(12), Gap(10)), func() {
		// Top interactive width controller so Grid, AspectRatio, Shrink, Space*, and Wrap reflow visibly.
		Container(Attrs(UseSurface(SurfacePanel), Row, Wrap, Expand, CrossMid, Pad2(8, 12), Gap(12), Corners(8), BorderWidth(1)), func() {
			Icon(IcoLayoutGrid, FontSize(14), ToneText(ToneAccent))
			Label("Layout Lab (Batch 5A)", FontSize(13), FontWeight(WeightSemibold))
			VDivider()
			CheckBox(&w.layoutAutoFill, "Auto-fill viewport")
			Label("Lab Width:", FontSize(11.5), MutedText)
			Slider(&w.layoutWidth, SliderAttrs{
				Min:      460,
				Max:      1040,
				Step:     10,
				Width:    190,
				Disabled: w.layoutAutoFill,
			})
			if w.layoutAutoFill {
				Label("Full", FontSize(11.5), MutedText)
			} else {
				Label(fmt.Sprintf("%.0f px", w.layoutWidth), FontSize(11.5), FontWeight(WeightMedium))
			}
			Filler(1)
			Label("Uncheck Auto-fill and drag slider to watch Grid, AspectRatio & Shrink reflow live", FontSize(11), SubtleText)
		})

		// Scrollable lab canvas
		Container(Attrs(UseSurface(SurfacePanel), Grow(1), Expand, Extrinsic, Clip, Corners(8), BorderWidth(1)), func() {
			ScrollOnInput()
			ScrollBars()

			bodyAttr := Attrs(Expand, Pad(14), Gap(14))
			if !w.layoutAutoFill {
				bodyAttr = Attrs(FixWidth(w.layoutWidth), Pad(14), Gap(14))
			}

			Container(bodyAttr, func() {
				// 1. 2D Grid
				Container(Attrs(UseSurface(SurfaceCanvas), Expand, Pad(12), Gap(10), Corners(8), BorderWidth(1)), func() {
					Label("1. 2D Grid — Grid(3) Equal Columns & GridTracks(Fixed, Auto, 1fr, 2fr) with ColSpan(2)", FontSize(13), FontWeight(WeightSemibold))

					// Equal 3-column card grid
					cards := []struct {
						title, metric, detail string
						tone                  ToneRole
					}{
						{"Frame Time", "1.4 ms", "p95 steady layout", ToneAccent},
						{"Active Surfaces", "142", "Flat slice contract", ToneSuccess},
						{"Glyph Cache", "3.2 MB", "HiDPI 2× atlas", ToneWarning},
						{"Grid Pass", "O(N)", "2-pass track solve", ToneAccent},
						{"AspectRatio", "Unwind", "Content-height cards", ToneSuccess},
						{"Sticky Headers", "Z=1", "Zero-lag scroll pin", ToneNeutral},
					}
					Container(Attrs(Expand, Grid(3), GridGap(10, 10)), func() {
						for _, c := range cards {
							Container(Attrs(UseSurface(SurfacePanel), Expand, Pad(10), Gap(4), Corners(6), BorderWidth(1)), func() {
								Container(Attrs(Row, Expand, CrossMid, Gap(6)), func() {
									Label(c.title, FontSize(11.5), MutedText)
									Filler(1)
									Badge(NoIcon, c.metric, c.tone)
								})
								Label(c.detail, FontSize(11), SubtleText)
							})
						}
					})

					HDivider()
					Label("Mixed GridTracks(TrackFixed(110), TrackAuto(), TrackFr(1), TrackFr(2)) with ColSpan(2) + live widgets:", FontSize(11.5), MutedText)

					roleOpts := []SelectOption[string]{
						{Value: "primary", Label: "Primary"},
						{Value: "replica", Label: "Read Replica"},
						{Value: "canary", Label: "Canary"},
					}

					Container(Attrs(Expand, GridTracks(TrackFixed(110), TrackAuto(), TrackFr(1), TrackFr(2)), GridGap(10, 8)), func() {
						// Header row using ColSpan(2)
						Container(Attrs(UseTone(ToneAccent), Expand, Pad2(5, 8), Corners(5), ColSpan(2)), func() {
							Label("Fixed(110) + Auto — ColSpan(2) Header", FontSize(11), FontWeight(WeightSemibold))
						})
						Container(Attrs(UseSurface(SurfaceSubtle), Expand, Pad2(5, 8), Corners(5)), func() {
							Label("TrackFr(1)", FontSize(11), FontWeight(WeightSemibold))
						})
						Container(Attrs(UseSurface(SurfaceSubtle), Expand, Pad2(5, 8), Corners(5)), func() {
							Label("TrackFr(2) — 2× wider", FontSize(11), FontWeight(WeightSemibold))
						})

						// Row 1: real stock widgets in cells
						Container(Attrs(Row, CrossMid), func() {
							Label("Node Role", FontSize(11.5), FontWeight(WeightMedium))
						})
						ToggleSwitch(&w.layoutGridToggle)
						SelectExt(&w.layoutGridRole, roleOpts, SelectAttrs{Expand: true, MinWidth: 110})
						inAttrs := DefaultTextInputAttrs()
						inAttrs.NoAutoFocus = true
						inAttrs.Placeholder = "TrackFr(2) note..."
						TextInputExt(&w.layoutGridNote, inAttrs)

						// Row 2: ColSpan(2) control cell
						Container(Attrs(Row, CrossMid), func() {
							Label("Traffic Cap", FontSize(11.5), FontWeight(WeightMedium))
						})
						CheckBox(&w.layoutGridCheck, "Cap")
						Container(Attrs(UseSurface(SurfacePanel), Row, CrossMid, Expand, Pad2(5, 8), Corners(5), BorderWidth(1), Gap(10), ColSpan(2)), func() {
							Slider(&w.layoutGridWeight, SliderAttrs{Min: 0, Max: 100, Step: 1, Width: 150})
							Label(fmt.Sprintf("%.0f%% (ColSpan(2) across Fr(1)+Fr(2))", w.layoutGridWeight), FontSize(11), MutedText)
							Filler(1)
							if CtrlButton(IcoRotateCcw, "Reset", true) {
								w.layoutGridWeight = 72
								w.statusText = "Layout Lab: reset Grid traffic cap slider to 72%"
							}
						})
					})
				})

				// 2. AspectRatio inside content-height cards
				Container(Attrs(UseSurface(SurfaceCanvas), Expand, Pad(12), Gap(10), Corners(8), BorderWidth(1)), func() {
					Label("2. AspectRatio — Responsive 16:9 Banner & 1:1 Square in Content-Height Cards", FontSize(13), FontWeight(WeightSemibold))

					Container(Attrs(Expand, GridTracks(TrackFr(2), TrackFr(1), TrackFr(2)), GridGap(12, 12)), func() {
						// 16:9 card
						Container(Attrs(UseSurface(SurfacePanel), Expand, Pad(10), Gap(6), Corners(6), BorderWidth(1)), func() {
							Label("16:9 Hero Banner (AspectRatio(16/9))", FontSize(11.5), FontWeight(WeightMedium))
							Container(Attrs(
								Expand,
								AspectRatio(16.0/9.0),
								Corners(6),
								BorderWidth(1),
								UseTone(ToneAccent),
								Center,
							), func() {
								Label("16 : 9", FontSize(16), FontWeight(WeightBold))
								Label("Unwinds card height live", FontSize(10.5), MutedText)
							})
						})

						// 1:1 square card
						Container(Attrs(UseSurface(SurfacePanel), Expand, Pad(10), Gap(6), Corners(6), BorderWidth(1)), func() {
							Label("1:1 Square Tile", FontSize(11.5), FontWeight(WeightMedium))
							Container(Attrs(
								Expand,
								AspectRatio(1),
								Corners(6),
								BorderWidth(1),
								UseTone(ToneSuccess),
								Center,
							), func() {
								Label("1 : 1", FontSize(16), FontWeight(WeightBold))
								Label("Square", FontSize(10.5), MutedText)
							})
						})

						// Sibling matching row height
						Container(Attrs(UseSurface(SurfacePanel), Expand, Pad(10), Gap(6), Corners(6), BorderWidth(1)), func() {
							Label("Live Reflow Notes", FontSize(11.5), FontWeight(WeightMedium))
							Label("Both AspectRatio cards sit inside content-height containers. Uncheck Auto-fill above and drag Lab Width narrower to watch card heights unwind and reflow in a single layout pass.", FontSize(11), MutedText)
							Filler(1)
							Badge(IcoSparkles, "Single-pass AspectRatio unwind", ToneAccent)
						})
					})
				})

				// 3. Flex parity: Shrink vs No-Shrink, MainSpace*, Gap2/CrossGap Wrap
				Container(Attrs(UseSurface(SurfaceCanvas), Expand, Pad(12), Gap(10), Corners(8), BorderWidth(1)), func() {
					Label("3. Flex Parity — Shrink vs Default (No Shrink), MainSpace*, and Gap2 / CrossGap Wrap", FontSize(13), FontWeight(WeightSemibold))

					Container(Attrs(Row, Wrap, Expand, Gap(12)), func() {
						// Non-shrinking row (default Shrink == 0)
						Container(Attrs(UseSurface(SurfacePanel), FixWidth(320), Pad(8), Gap(6), Corners(6), BorderWidth(1), Clip), func() {
							Label("Default (Shrink 0) in 320px box — overflows/clips:", FontSize(11), MutedText)
							Container(Attrs(Row, Expand, Gap(6), Clip), func() {
								Container(Attrs(UseTone(ToneWarning), FixWidth(180), Pad2(6, 8), Corners(4)), func() {
									Label("180px fixed (no shrink)", FontSize(11))
								})
								Container(Attrs(UseTone(ToneDanger), FixWidth(180), Pad2(6, 8), Corners(4)), func() {
									Label("180px clipped ->", FontSize(11))
								})
							})
						})

						// Shrinking row (Shrink(1) + Shrink(2) with MinWidth floors)
						Container(Attrs(UseSurface(SurfacePanel), FixWidth(320), Pad(8), Gap(6), Corners(6), BorderWidth(1)), func() {
							Label("Opt-in Shrink(1) & Shrink(2) in 320px — water-fills cleanly:", FontSize(11), MutedText)
							Container(Attrs(Row, Expand, Gap(6)), func() {
								Container(Attrs(UseTone(ToneAccent), Shrink(1), MinWidth(90), Pad2(6, 8), Corners(4)), func() {
									Element(Attrs(FixSize(180, 0)))
									Label("Shrink(1) min 90", FontSize(11), MaxLines(1), TextEllipsis())
								})
								Container(Attrs(UseTone(ToneSuccess), Shrink(2), MinWidth(80), Pad2(6, 8), Corners(4)), func() {
									Element(Attrs(FixSize(180, 0)))
									Label("Shrink(2) min 80", FontSize(11), MaxLines(1), TextEllipsis())
								})
							})
						})
					})

					// MainSpaceBetween / MainSpaceAround / MainSpaceEvenly
					for _, sp := range []struct {
						name string
						fn   AttrsFn
					}{
						{"MainSpaceBetween", MainSpaceBetween},
						{"MainSpaceAround", MainSpaceAround},
						{"MainSpaceEvenly", MainSpaceEvenly},
					} {
						Container(Attrs(Expand, Gap(3)), func() {
							Label(sp.name, FontSize(11), MutedText)
							Container(Attrs(UseSurface(SurfacePanel), Row, Expand, sp.fn, Pad2(6, 8), Corners(6), BorderWidth(1)), func() {
								for i := 1; i <= 4; i++ {
									Badge(NoIcon, fmt.Sprintf("Item %d", i), ToneAccent)
								}
							})
						})
					}

					// Gap2(main, cross) Wrap grid
					Label("Row + Wrap + Gap2(20, 8) (20px horizontal gap, 8px row CrossGap):", FontSize(11), MutedText)
					Container(Attrs(UseSurface(SurfacePanel), Row, Wrap, Expand, Gap2(20, 8), Pad(10), Corners(6), BorderWidth(1)), func() {
						tags := []string{"GridTracks", "AspectRatio", "Shrink", "MainSpaceBetween", "MainSpaceAround", "MainSpaceEvenly", "Gap2", "CrossGap", "Offset", "StickyTop", "StickyBottom"}
						for _, t := range tags {
							Badge(IcoTag, t, ToneNeutral)
						}
					})
				})

				// 4. Offset & Sticky
				Container(Attrs(UseSurface(SurfaceCanvas), Expand, Pad(12), Gap(12), Corners(8), BorderWidth(1)), func() {
					Label("4. In-Flow Offset(x, y) & Scrollport StickyTop Headers", FontSize(13), FontWeight(WeightSemibold))

					Container(Attrs(Row, Wrap, Expand, Gap(16)), func() {
						// Offset demo
						Container(Attrs(UseSurface(SurfacePanel), Grow(1), MinWidth(260), Pad(12), Gap(10), Corners(6), BorderWidth(1)), func() {
							Label("In-flow Offset(x, y) — shifts visually & hit-tests without disturbing siblings", FontSize(11.5), FontWeight(WeightMedium))
							Container(Attrs(Row, CrossMid, Gap(8)), func() {
								Label(fmt.Sprintf("X: %.0f", w.offsetX), FontSize(11), MutedText)
								Slider(&w.offsetX, SliderAttrs{Min: -20, Max: 40, Step: 1, Width: 100})
								Label(fmt.Sprintf("Y: %.0f", w.offsetY), FontSize(11), MutedText)
								Slider(&w.offsetY, SliderAttrs{Min: -20, Max: 20, Step: 1, Width: 100})
							})
							Container(Attrs(Row, CrossMid, Gap(8), Pad2(14, 10)), func() {
								Container(Attrs(UseSurface(SurfaceCanvas), Pad2(10, 14), Corners(6), BorderWidth(1)), func() {
									Label("Anchor Card", FontSize(12), FontWeight(WeightSemibold))
								})
								Container(Attrs(UseSolidTone(ToneDanger), Pad2(4, 10), Corners(12), Offset(w.offsetX, w.offsetY), Cursor(CursorPointer)), func() {
									if PressAction() {
										w.statusText = fmt.Sprintf("Clicked Offset badge at (%.0f, %.0f)", w.offsetX, w.offsetY)
									}
									Label("Offset Badge", FontSize(11), FontWeight(WeightSemibold))
								})
								Container(Attrs(UseSurface(SurfaceCanvas), Pad2(10, 14), Corners(6), BorderWidth(1)), func() {
									Label("Unmoved Sibling", FontSize(12))
								})
							})
						})

						// StickyTop multi-section scroll list
						Container(Attrs(UseSurface(SurfacePanel), Grow(1), MinWidth(300), Pad(10), Gap(6), Corners(6), BorderWidth(1)), func() {
							Label("Scrollable List with StickyTop(0) Section Headers (scroll inside):", FontSize(11.5), FontWeight(WeightMedium))
							Container(Attrs(UseSurface(SurfaceCanvas), Expand, FixHeight(210), Extrinsic, Clip, Corners(6), BorderWidth(1)), func() {
								ScrollOnInput()
								ScrollBars()
								sections := []struct {
									name string
									tone ToneRole
									rows []string
								}{
									{"Section A — Core Layout", ToneAccent, []string{"Grid track solver", "AspectRatio unwind", "Flex Shrink water-fill", "MainSpace distribution", "CrossGap line spacing"}},
									{"Section B — Sticky & Offset", ToneSuccess, []string{"StickyTop header clamp", "StickyBottom footer clamp", "Z-order paint priority", "Visual Offset hit-test", "Zero-lag scroll snap"}},
									{"Section C — Rendering Parity", ToneWarning, []string{"Per-side BorderWidth4", "Dashed & Dotted borders", "Linear & Radial gradients", "ShadowColor & InsetShadow", "Vector DrawCanvas HiDPI"}},
								}
								for _, sec := range sections {
									Container(Attrs(Expand), func() {
										Container(Attrs(UseSurface(SurfaceToolbar), Expand, Row, CrossMid, Pad2(6, 10), BorderBottom(1), StickyTop(0)), func() {
											Badge(IcoPin, sec.name, sec.tone)
										})
										for i, row := range sec.rows {
											Container(Attrs(Expand, Row, CrossMid, Pad2(6, 12), BorderBottom(1)), func() {
												Label(fmt.Sprintf("%d. %s", i+1, row), FontSize(11.5))
											})
										}
									})
								}
							})
						})
					})
				})
			})
		})
	})
}
