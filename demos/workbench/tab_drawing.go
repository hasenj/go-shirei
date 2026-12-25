package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"math"

	. "go.hasen.dev/shirei"
	. "go.hasen.dev/shirei/widgets"
)

func (w *workbenchState) initDrawingAssets() {
	w.patternImg = makeTestPatternRGBA(180, 100)
	w.sliceImg = makeNineSliceFrameRGBA(48, 48)
	w.animGifBytes = makeAnimatedGIFBytes(64, 64, 12)
}

// makeTestPatternRGBA generates a crisp 180x100 test image (checkerboard +
// color bands + concentric ring + border ticks) with zero external files.
func makeTestPatternRGBA(width, height int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	cx, cy := float64(width)/2, float64(height)/2
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			var c color.RGBA
			// Outer 3px crisp border
			if x < 3 || x >= width-3 || y < 3 || y >= height-3 {
				c = color.RGBA{30, 41, 59, 255}
			} else {
				// Soft checkerboard background
				if ((x / 12) + (y / 12))%2 == 0 {
					c = color.RGBA{236, 242, 252, 255}
				} else {
					c = color.RGBA{210, 224, 246, 255}
				}
				// Diagonal accent band
				band := x*height - y*width
				if band > -width*10 && band < width*10 {
					c = color.RGBA{59, 130, 246, 255}
				}
				// Top-left & bottom-right corner color blocks to make cover-crop obvious
				if x < 36 && y < 24 {
					c = color.RGBA{239, 68, 68, 255}
				} else if x >= width-36 && y >= height-24 {
					c = color.RGBA{16, 185, 129, 255}
				}
				// Concentric circle at center (reveals aspect distortion immediately)
				dx, dy := float64(x)-cx, float64(y)-cy
				r := math.Hypot(dx, dy)
				if math.Abs(r-26) < 3.0 {
					c = color.RGBA{245, 158, 11, 255}
				} else if r < 9 {
					c = color.RGBA{30, 41, 59, 255}
				}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

// makeNineSliceFrameRGBA builds a 48x48 rounded ornamental frame with 14px corners
// so 9-slice stretching keeps corners razor-sharp while edges & center stretch cleanly.
func makeNineSliceFrameRGBA(width, height int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			c := color.RGBA{241, 245, 255, 255}
			border := x < 3 || x >= width-3 || y < 3 || y >= height-3
			inner := (x == 6 || x == width-7) && y >= 6 && y <= height-7 ||
				(y == 6 || y == height-7) && x >= 6 && x <= width-7
			corner := (x < 12 && y < 12) || (x >= width-12 && y < 12) ||
				(x < 12 && y >= height-12) || (x >= width-12 && y >= height-12)
			if border {
				c = color.RGBA{37, 99, 235, 255}
			} else if corner && ((x >= 4 && x <= 9 && y >= 4 && y <= 9) ||
				(x >= width-10 && x <= width-5 && y >= 4 && y <= 9) ||
				(x >= 4 && x <= 9 && y >= height-10 && y <= height-5) ||
				(x >= width-10 && x <= width-5 && y >= height-10 && y <= height-5)) {
				c = color.RGBA{245, 158, 11, 255}
			} else if inner {
				c = color.RGBA{147, 197, 253, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

// makeAnimatedGIFBytes encodes a smooth 12-frame orbital radar animation in memory.
func makeAnimatedGIFBytes(width, height, frames int) []byte {
	pal := color.Palette{
		color.RGBA{15, 23, 42, 255},   // 0: slate bg
		color.RGBA{30, 41, 59, 255},   // 1: ring track
		color.RGBA{56, 189, 248, 255}, // 2: sky cyan
		color.RGBA{99, 102, 241, 255}, // 3: indigo
		color.RGBA{244, 114, 182, 255}, // 4: pink accent
		color.RGBA{248, 250, 252, 255}, // 5: bright dot
	}
	g := &gif.GIF{
		LoopCount: 0,
		Config:    image.Config{ColorModel: pal, Width: width, Height: height},
	}
	cx, cy := float64(width)/2, float64(height)/2
	orbitR := float64(min(width, height)) * 0.31
	for f := 0; f < frames; f++ {
		im := image.NewPaletted(image.Rect(0, 0, width, height), pal)
		angle := float64(f) * (2 * math.Pi / float64(frames))
		ox := cx + math.Cos(angle)*orbitR
		oy := cy + math.Sin(angle)*orbitR
		ox2 := cx + math.Cos(angle+math.Pi)*orbitR*0.58
		oy2 := cy + math.Sin(angle+math.Pi)*orbitR*0.58

		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				dx, dy := float64(x)-cx, float64(y)-cy
				r := math.Hypot(dx, dy)
				idx := uint8(0)
				if math.Abs(r-orbitR) < 1.8 {
					idx = 1
				}
				if math.Hypot(float64(x)-ox2, float64(y)-oy2) < 5.5 {
					idx = 4
				}
				d1 := math.Hypot(float64(x)-ox, float64(y)-oy)
				if d1 < 7.5 {
					idx = 2
				}
				if d1 < 3.6 {
					idx = 5
				}
				if r < 4.5 {
					idx = 3
				}
				im.SetColorIndex(x, y, idx)
			}
		}
		g.Image = append(g.Image, im)
		g.Delay = append(g.Delay, 8) // 80ms per frame
		g.Disposal = append(g.Disposal, gif.DisposalNone)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		return nil
	}
	return buf.Bytes()
}

func (w *workbenchState) renderDrawingLabTab() {
	patternID := UseImage("workbench-drawing-pattern", w.patternImg)
	sliceID := UseImage("workbench-drawing-9slice", w.sliceImg)
	gifID := UseGIF("workbench-drawing-gif", w.animGifBytes)

	Container(Attrs(Grow(1), Expand, Extrinsic, Clip), func() {
		ScrollOnInput()
		ScrollBars()

		Container(Attrs(Expand, Pad(12), Gap(12)), func() {
			// 1. Borders: per-side BorderWidth4, DashedBorder, DottedBorder (straight & rounded)
			Container(Attrs(UseSurface(SurfacePanel), Expand, Pad(12), Gap(10), Corners(8), BorderWidth(1)), func() {
				Container(Attrs(Row, CrossMid, Gap(8)), func() {
					Icon(IcoPalette, FontSize(14), ToneText(ToneAccent))
					Label("1. Borders — Per-Side BorderWidth4, DashedBorder & DottedBorder (Straight & Rounded)", FontSize(13), FontWeight(WeightSemibold))
				})

				accentBorder := ToneFor(ToneAccent).Solid
				warnBorder := ToneFor(ToneWarning).Solid
				successBorder := ToneFor(ToneSuccess).Solid
				dangerBorder := ToneFor(ToneDanger).Solid

				Container(Attrs(Row, Wrap, Expand, Gap(12)), func() {
					Container(Attrs(UseSurface(SurfaceCanvas), FixSize(164, 68), Center,
						BorderWidth4(5, 1, 8, 2), BorderColorVec(accentBorder)), func() {
						Label("BorderWidth4(5,1,8,2)", FontSize(11), FontWeight(WeightSemibold))
						Label("Straight box", FontSize(10), MutedText)
					})

					Container(Attrs(UseSurface(SurfaceCanvas), FixSize(164, 68), Center, Corners(14),
						BorderTop(5), BorderColorVec(dangerBorder)), func() {
						Label("BorderTop(5)", FontSize(11), FontWeight(WeightSemibold))
						Label("Rounded Corners(14)", FontSize(10), MutedText)
					})

					Container(Attrs(UseSurface(SurfaceCanvas), FixSize(164, 68), Center,
						BorderWidth(2.5), DashedBorder, BorderColorVec(accentBorder)), func() {
						Label("DashedBorder", FontSize(11), FontWeight(WeightSemibold))
						Label("Straight 2.5px", FontSize(10), MutedText)
					})

					Container(Attrs(UseSurface(SurfaceCanvas), FixSize(164, 68), Center, Corners(14),
						BorderWidth(2.5), DashedBorder, BorderColorVec(successBorder)), func() {
						Label("DashedBorder", FontSize(11), FontWeight(WeightSemibold))
						Label("Rounded Corners(14)", FontSize(10), MutedText)
					})

					Container(Attrs(UseSurface(SurfaceCanvas), FixSize(164, 68), Center,
						BorderWidth(3), DottedBorder, BorderColorVec(warnBorder)), func() {
						Label("DottedBorder", FontSize(11), FontWeight(WeightSemibold))
						Label("Straight 3px", FontSize(10), MutedText)
					})

					Container(Attrs(UseSurface(SurfaceCanvas), FixSize(164, 68), Center, Corners(14),
						BorderWidth(3), DottedBorder, BorderColorVec(dangerBorder)), func() {
						Label("DottedBorder", FontSize(11), FontWeight(WeightSemibold))
						Label("Rounded Corners(14)", FontSize(10), MutedText)
					})
				})
			})

			// 2. Gradients: GradHorizontal, interactive GradAngle, RadialGrad, RadialGradAt
			Container(Attrs(UseSurface(SurfacePanel), Expand, Pad(12), Gap(10), Corners(8), BorderWidth(1)), func() {
				Container(Attrs(Row, Wrap, CrossMid, Expand, Gap(10)), func() {
					Label("2. Gradients — GradHorizontal, Interactive GradAngle, RadialGrad & RadialGradAt", FontSize(13), FontWeight(WeightSemibold))
					Filler(1)
					Label(fmt.Sprintf("Angle: %.0f°", w.gradAngleDeg), FontSize(11.5), FontWeight(WeightMedium))
					Slider(&w.gradAngleDeg, SliderAttrs{Min: 0, Max: 360, Step: 5, Width: 170})
				})

				rad := w.gradAngleDeg * math.Pi / 180
				Container(Attrs(Row, Wrap, Expand, Gap(12)), func() {
					Container(Attrs(FixSize(210, 74), Corners(10), Center,
						Background(215, 85, 52, 1), Grad(65, -10, 6, 0), GradHorizontal), func() {
						Label("GradHorizontal", FontSize(12), FontWeight(WeightSemibold), TextColor(0, 0, 100, 1))
						Label("Left → Right", FontSize(10.5), TextColor(0, 0, 100, 0.85))
					})

					Container(Attrs(FixSize(210, 74), Corners(10), Center,
						Background(335, 82, 54, 1), Grad(-115, 5, -4, 0), GradAngle(rad)), func() {
						Label(fmt.Sprintf("GradAngle(%.0f°)", w.gradAngleDeg), FontSize(12), FontWeight(WeightSemibold), TextColor(0, 0, 100, 1))
						Label("Drag slider above", FontSize(10.5), TextColor(0, 0, 100, 0.85))
					})

					Container(Attrs(FixSize(210, 74), Corners(10), Center,
						Background(165, 78, 48, 1), Grad(55, 8, -24, 0), RadialGrad), func() {
						Label("RadialGrad", FontSize(12), FontWeight(WeightSemibold), TextColor(0, 0, 100, 1))
						Label("Centered (0.5, 0.5)", FontSize(10.5), TextColor(0, 0, 100, 0.85))
					})

					Container(Attrs(FixSize(210, 74), Corners(10), Center,
						Background(42, 95, 62, 1), Grad(-28, -5, -32, 0), RadialGradAt(0.24, 0.25)), func() {
						Label("RadialGradAt(0.24, 0.25)", FontSize(12), FontWeight(WeightSemibold), TextColor(0, 0, 100, 1))
						Label("Top-left spotlight", FontSize(10.5), TextColor(0, 0, 100, 0.85))
					})
				})
			})

			// 3. Shadows: ShadowColor & InsetShadow
			Container(Attrs(UseSurface(SurfacePanel), Expand, Pad(12), Gap(10), Corners(8), BorderWidth(1)), func() {
				Label("3. Shadows — Colored Drop Shadows (ShadowColor) & Inner Wells (InsetShadow)", FontSize(13), FontWeight(WeightSemibold))

				Container(Attrs(Row, Wrap, Expand, Gap(20), Pad(10)), func() {
					Container(Attrs(UseSurface(SurfaceCanvas), FixSize(185, 68), Corners(10), BorderWidth(1), Center,
						BoxShadow(14), ShadowOffset(0, 5), ShadowColor(220, 90, 54, 0.45)), func() {
						Label("Blue Glow Shadow", FontSize(11.5), FontWeight(WeightSemibold))
						Label("ShadowColor(220, 90, 54)", FontSize(10), MutedText)
					})

					Container(Attrs(UseSurface(SurfaceCanvas), FixSize(185, 68), Corners(10), BorderWidth(1), Center,
						BoxShadow(14), ShadowOffset(4, 6), ShadowColor(340, 86, 56, 0.42)), func() {
						Label("Rose Offset Shadow", FontSize(11.5), FontWeight(WeightSemibold))
						Label("ShadowOffset(4, 6)", FontSize(10), MutedText)
					})

					Container(Attrs(UseSurface(SurfaceCanvas), FixSize(185, 68), Corners(10), BorderWidth(1), Center,
						InsetShadow(10)), func() {
						Label("InsetShadow(10)", FontSize(11.5), FontWeight(WeightSemibold))
						Label("Recessed inner well", FontSize(10), MutedText)
					})

					Container(Attrs(UseSurface(SurfaceCanvas), FixSize(185, 68), Corners(10), BorderWidth(1), Center,
						InsetShadow(14), ShadowColor(155, 80, 42, 0.45)), func() {
						Label("Tinted InsetShadow", FontSize(11.5), FontWeight(WeightSemibold))
						Label("Emerald inner glow", FontSize(10), MutedText)
					})
				})
			})

			// 4. Images, ImageFit, Image9Slice, Animated GIF
			Container(Attrs(UseSurface(SurfacePanel), Expand, Pad(12), Gap(12), Corners(8), BorderWidth(1)), func() {
				Container(Attrs(Row, CrossMid, Gap(8)), func() {
					Icon(IcoImage, FontSize(14), ToneText(ToneAccent))
					Label("4. Images — ImageFit Modes, Resizable Image9Slice & Programmatic Animated GIF", FontSize(13), FontWeight(WeightSemibold))
				})

				// ImageFit side-by-side cards
				Container(Attrs(Row, Wrap, Expand, Gap(12)), func() {
					fits := []struct {
						name string
						fit  ImageFit
					}{
						{"ImageFitContain", ImageFitContain},
						{"ImageFitCover", ImageFitCover},
						{"ImageFitStretch", ImageFitStretch},
						{"ImageFitFill", ImageFitFill},
					}
					for _, item := range fits {
						Container(Attrs(UseSurface(SurfaceCanvas), Pad(8), Gap(6), Corners(6), BorderWidth(1), CrossMid), func() {
							Label(item.name, FontSize(11), FontWeight(WeightSemibold))
							Container(Attrs(UseSurface(SurfaceSubtle), FixSize(116, 102), Corners(4), BorderWidth(1), Clip), func() {
								ImageViewExt(patternID, Vec2{116, 102}, ImageAttrs{Fit: item.fit})
							})
						})
					}

					// Animated GIF card
					Container(Attrs(UseSurface(SurfaceCanvas), Pad(8), Gap(6), Corners(6), BorderWidth(1), CrossMid), func() {
						Container(Attrs(Row, CrossMid, Gap(6)), func() {
							Label("Animated GIF", FontSize(11), FontWeight(WeightSemibold))
							ico := IcoPause
							lbl := "Pause"
							if w.gifPaused {
								ico = IcoPlay
								lbl = "Play"
							}
							if CtrlButton(ico, lbl, true) {
								w.gifPaused = !w.gifPaused
								w.statusText = fmt.Sprintf("Animated GIF paused = %v", w.gifPaused)
							}
						})
						Container(Attrs(UseSurface(SurfaceSubtle), FixSize(116, 102), Center, Corners(4), BorderWidth(1), Clip), func() {
							AnimatedImage(gifID, Vec2{88, 88}, AnimatedImageAttrs{
								ImageAttrs: ImageAttrs{Fit: ImageFitContain},
								Paused:     w.gifPaused,
							})
						})
					})
				})

				// Resizable Image9Slice card
				Container(Attrs(UseSurface(SurfaceCanvas), Expand, Pad(10), Gap(8), Corners(6), BorderWidth(1)), func() {
					Container(Attrs(Row, Wrap, CrossMid, Expand, Gap(12)), func() {
						Label("Image9Slice (14px corners stay crisp while center stretches):", FontSize(11.5), FontWeight(WeightSemibold))
						Label(fmt.Sprintf("W: %.0f", w.sliceW), FontSize(11), MutedText)
						Slider(&w.sliceW, SliderAttrs{Min: 72, Max: 280, Step: 4, Width: 110})
						Label(fmt.Sprintf("H: %.0f", w.sliceH), FontSize(11), MutedText)
						Slider(&w.sliceH, SliderAttrs{Min: 56, Max: 136, Step: 4, Width: 110})
					})
					Container(Attrs(Row, CrossMid, Gap(14)), func() {
						Image9Slice(sliceID, Vec2{w.sliceW, w.sliceH}, Vec4{14, 14, 14, 14})
						Label("Corner amber squares remain 1:1 unstretched at any target width/height.", FontSize(11), MutedText)
					})
				})
			})

			// 5. Vector DrawCanvas / Path
			Container(Attrs(UseSurface(SurfacePanel), Expand, Pad(12), Gap(10), Corners(8), BorderWidth(1)), func() {
				Container(Attrs(Row, Wrap, CrossMid, Expand, Gap(12)), func() {
					Icon(IcoActivity, FontSize(14), ToneText(ToneAccent))
					Label("5. Vector DrawCanvas & Path — Live Sparkline, Cubic Bézier & Dashed Strokes", FontSize(13), FontWeight(WeightSemibold))
					Filler(1)
					Label(fmt.Sprintf("Amplitude: %.0f", w.vectorWaveAmp), FontSize(11), MutedText)
					Slider(&w.vectorWaveAmp, SliderAttrs{Min: 6, Max: 44, Step: 1, Width: 120})
					Label(fmt.Sprintf("Phase: %.2f", w.vectorPhase), FontSize(11), MutedText)
					Slider(&w.vectorPhase, SliderAttrs{Min: 0, Max: 6.28, Step: 0.05, Width: 120})
				})

				accent := ToneFor(ToneAccent).Solid
				success := ToneFor(ToneSuccess).Solid
				warn := ToneFor(ToneWarning).Solid
				danger := ToneFor(ToneDanger).Solid
				gridCol := CurrentColorScheme.Divider

				Container(Attrs(Row, Wrap, Expand, Gap(14)), func() {
					// Sparkline + translucent area chart
					Container(Attrs(UseSurface(SurfaceCanvas), Pad(8), Gap(6), Corners(6), BorderWidth(1)), func() {
						Label("Area Sparkline (Path Fill + StrokeExt CapRound/JoinRound)", FontSize(11), MutedText)
						DrawCanvas("workbench-sparkline", Vec2{450, 140}, func(c *VectorCanvas) {
							sz := c.Size()
							// Subtle horizontal grid lines
							for i := 1; i <= 3; i++ {
								y := sz[1] * float32(i) / 4
								c.Line(8, y, sz[0]-8, y, 1, Vec4{gridCol[0], gridCol[1], gridCol[2], 0.45})
							}

							const pts = 18
							var area, line Path
							baseY := sz[1] * 0.56
							for i := 0; i < pts; i++ {
								t := float32(i) / float32(pts-1)
								x := 14 + t*(sz[0]-28)
								y := baseY - float32(math.Sin(float64(t*2.6*math.Pi+w.vectorPhase)))*w.vectorWaveAmp -
									float32(math.Cos(float64(t*5.0*math.Pi)))*w.vectorWaveAmp*0.35
								if i == 0 {
									line.MoveTo(x, y)
									area.MoveTo(x, sz[1]-10)
									area.LineTo(x, y)
								} else {
									line.LineTo(x, y)
									area.LineTo(x, y)
								}
							}
							area.LineTo(sz[0]-14, sz[1]-10)
							area.Close()

							c.Fill(&area, Vec4{accent[0], accent[1], accent[2], 0.22})
							c.StrokeExt(&line, StrokeStyle{
								Width: 2.5,
								Color: accent,
								Cap:   CapRound,
								Join:  JoinRound,
							})

							// Highlight data vertices
							for i := 0; i < pts; i += 3 {
								t := float32(i) / float32(pts-1)
								x := 14 + t*(sz[0]-28)
								y := baseY - float32(math.Sin(float64(t*2.6*math.Pi+w.vectorPhase)))*w.vectorWaveAmp -
									float32(math.Cos(float64(t*5.0*math.Pi)))*w.vectorWaveAmp*0.35
								c.FillCircle(x, y, 3.8, accent)
							}
						})
					})

					// Cubic Bezier + dashed control polygon + geometric shapes
					Container(Attrs(UseSurface(SurfaceCanvas), Pad(8), Gap(6), Corners(6), BorderWidth(1)), func() {
						Label("Cubic Bézier + Dashed Handles + Stroked RoundRect & Arc", FontSize(11), MutedText)
						DrawCanvas("workbench-bezier", Vec2{450, 140}, func(c *VectorCanvas) {
							amp := w.vectorWaveAmp
							// Control polygon (dashed)
							p0x, p0y := float32(24), float32(110)
							c1x, c1y := float32(100), float32(62-amp)
							c2x, c2y := float32(190), float32(78+amp)
							p3x, p3y := float32(258), float32(30)

							var handles Path
							handles.MoveTo(p0x, p0y)
							handles.LineTo(c1x, c1y)
							handles.MoveTo(p3x, p3y)
							handles.LineTo(c2x, c2y)
							c.StrokeExt(&handles, StrokeStyle{
								Width: 1.5,
								Color: Vec4{warn[0], warn[1], warn[2], 0.85},
								Dash:  []float32{5, 4},
							})

							// Cubic Bezier curve
							var curve Path
							curve.MoveTo(p0x, p0y)
							curve.CubicTo(c1x, c1y, c2x, c2y, p3x, p3y)
							c.StrokeExt(&curve, StrokeStyle{
								Width: 3.5,
								Color: danger,
								Cap:   CapRound,
							})
							c.FillCircle(c1x, c1y, 4, warn)
							c.FillCircle(c2x, c2y, 4, warn)
							c.FillCircle(p0x, p0y, 4, danger)
							c.FillCircle(p3x, p3y, 4, danger)

							// Dashed RoundRect + filled/stroked Arc gauge
							var box Path
							box.RoundRect(284, 18, 146, 104, 14)
							c.Fill(&box, Vec4{success[0], success[1], success[2], 0.12})
							c.StrokeExt(&box, StrokeStyle{
								Width: 2,
								Color: success,
								Dash:  []float32{7, 5},
							})

							var arc Path
							sweep := float32(math.Pi*0.75 + float64(w.vectorPhase)*0.32)
							arc.Arc(357, 72, 34, -math.Pi*0.75, sweep)
							c.StrokeExt(&arc, StrokeStyle{
								Width: 6,
								Color: accent,
								Cap:   CapRound,
							})
							c.StrokeCircle(357, 72, 16, 2, Vec4{success[0], success[1], success[2], 0.7})
						})
					})
				})
			})
		})
	})
}
