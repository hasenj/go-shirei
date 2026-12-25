package shirei

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"math"
	"testing"
	"time"
)

func rgbaAt(img *image.RGBA, x, y int) color.RGBA {
	return img.RGBAAt(x, y)
}

func render1x(w, h int, fn FrameFn) *image.RGBA {
	u := NewUI()
	u.Host.WindowSize = Vec2{float32(w), float32(h)}
	u.Host.WindowScale = 1
	u.Host.HeadlessRender = true
	defer EnterUI(u)()

	var out FrameOutputData
	for i := 0; i < 4; i++ {
		out = RunFrameFnLocked(fn)
		if i >= 1 && !out.NextFrameRequested {
			break
		}
	}
	var sr SoftRenderer
	return sr.Render(out.Surfaces, out.GlyphRuns, w, h, 1).ToRGBA()
}

func colorClose(a, b color.RGBA, tol int) bool {
	diff := func(x, y uint8) int {
		d := int(x) - int(y)
		if d < 0 {
			return -d
		}
		return d
	}
	return diff(a.R, b.R) <= tol && diff(a.G, b.G) <= tol && diff(a.B, b.B) <= tol && diff(a.A, b.A) <= tol
}

func TestPerSideAndStyledBorders(t *testing.T) {
	red := color.RGBA{255, 0, 0, 255}
	white := color.RGBA{255, 255, 255, 255}

	t.Run("PerSideSquare", func(t *testing.T) {
		img := render1x(80, 60, func() {
			Container(Attrs(NoAnimate, FixSize(80, 60), Background(0, 0, 100, 1)), func() {
				Element(Attrs(NoAnimate, FixSize(60, 40), Float(10, 10),
					BorderWidth4(4, 0, 8, 2), BorderColor(0, 100, 50, 1)))
			})
		})
		// Top border: y in [10, 14)
		if got := rgbaAt(img, 40, 12); !colorClose(got, red, 2) {
			t.Fatalf("top border (40,12)=%v want red", got)
		}
		if got := rgbaAt(img, 40, 15); !colorClose(got, white, 2) {
			t.Fatalf("below top border (40,15)=%v want white", got)
		}
		// Right border width = 0 -> white
		if got := rgbaAt(img, 69, 30); !colorClose(got, white, 2) {
			t.Fatalf("zero right border (69,30)=%v want white", got)
		}
		// Bottom border: y in [42, 50)
		if got := rgbaAt(img, 40, 44); !colorClose(got, red, 2) {
			t.Fatalf("bottom border (40,44)=%v want red", got)
		}
		if got := rgbaAt(img, 40, 40); !colorClose(got, white, 2) {
			t.Fatalf("above bottom border (40,40)=%v want white", got)
		}
		// Left border: x in [10, 12)
		if got := rgbaAt(img, 11, 30); !colorClose(got, red, 2) {
			t.Fatalf("left border (11,30)=%v want red", got)
		}
		if got := rgbaAt(img, 13, 30); !colorClose(got, white, 2) {
			t.Fatalf("right of left border (13,30)=%v want white", got)
		}
	})

	t.Run("PerSideRoundedTopOnly", func(t *testing.T) {
		img := render1x(80, 60, func() {
			Container(Attrs(NoAnimate, FixSize(80, 60), Background(0, 0, 100, 1)), func() {
				Element(Attrs(NoAnimate, FixSize(60, 40), Float(10, 10), Corners(12),
					BorderTop(4), BorderColor(0, 100, 50, 1)))
			})
		})
		// Top straight edge has 4px red border.
		if got := rgbaAt(img, 40, 12); !colorClose(got, red, 2) {
			t.Fatalf("rounded top-only border (40,12)=%v want red", got)
		}
		// Bottom edge has 0px border -> white.
		if got := rgbaAt(img, 40, 48); !colorClose(got, white, 2) {
			t.Fatalf("rounded top-only bottom edge (40,48)=%v want white", got)
		}
		// Left straight edge has 0px border -> white.
		if got := rgbaAt(img, 11, 30); !colorClose(got, white, 2) {
			t.Fatalf("rounded top-only left edge (11,30)=%v want white", got)
		}
		// Outer corner cut remains white.
		if got := rgbaAt(img, 10, 10); !colorClose(got, white, 2) {
			t.Fatalf("outer rounded corner (10,10)=%v want white", got)
		}
	})

	t.Run("DashedSquareAndRounded", func(t *testing.T) {
		img := render1x(120, 80, func() {
			Container(Attrs(NoAnimate, FixSize(120, 80), Background(0, 0, 100, 1)), func() {
				Element(Attrs(NoAnimate, FixSize(100, 60), Float(10, 10), Corners(14),
					BorderWidth(3), DashedBorder, BorderColor(0, 100, 50, 1)))
			})
		})
		// Scan top straight edge y=11 from x=24..96: must see both red dashes and white gaps.
		var redPx, whitePx int
		for x := 24; x < 96; x++ {
			c := rgbaAt(img, x, 11)
			if c.R > 200 && c.G < 60 && c.B < 60 {
				redPx++
			} else if c.R > 240 && c.G > 240 && c.B > 240 {
				whitePx++
			}
		}
		if redPx < 10 || whitePx < 10 {
			t.Fatalf("dashed top edge expected alternating dashes and gaps: red=%d white=%d", redPx, whitePx)
		}
		// Rounded TL corner box [10,24) x [10,24) must have painted arc pixels and empty outer corner.
		if got := rgbaAt(img, 10, 10); !colorClose(got, white, 2) {
			t.Fatalf("dashed rounded outer corner (10,10)=%v want white", got)
		}
		cornerRed := 0
		for y := 10; y < 24; y++ {
			for x := 10; x < 24; x++ {
				c := rgbaAt(img, x, y)
				if c.R > 180 && c.G < 120 && c.B < 120 {
					cornerRed++
				}
			}
		}
		if cornerRed == 0 {
			t.Fatal("dashed rounded TL corner has no painted arc pixels")
		}
	})

	t.Run("DottedSquareAndRounded", func(t *testing.T) {
		img := render1x(120, 80, func() {
			Container(Attrs(NoAnimate, FixSize(120, 80), Background(0, 0, 100, 1)), func() {
				Element(Attrs(NoAnimate, FixSize(100, 60), Float(10, 10), Corners(14),
					BorderWidth(4), DottedBorder, BorderColor(240, 100, 50, 1)))
			})
		})
		// Scan top straight edge centerline y=12 from x=24..96: must see multiple distinct blue dots separated by white.
		transitions := 0
		inDot := false
		for x := 24; x < 96; x++ {
			c := rgbaAt(img, x, 12)
			isBlue := c.B > 180 && c.R < 100
			if isBlue != inDot {
				transitions++
				inDot = isBlue
			}
		}
		if transitions < 6 {
			t.Fatalf("dotted top edge expected multiple distinct dots, got %d transitions", transitions)
		}
	})
}

func TestAnimBorder4Eases(t *testing.T) {
	u := NewUI()
	u.Host.WindowSize = Vec2{200, 100}
	u.Host.HeadlessRender = true
	u.pinnedTimeDelta = true
	u.timeDelta = 0.016
	defer EnterUI(u)()

	var id ContainerId
	build := func(topW float32) {
		RunFrameFnLocked(func() {
			Container(Attrs(AnimateOnly(AnimBorder), FixSize(80, 80), Background(0, 0, 50, 1),
				BorderWidth4(topW, 0, 2, 0), BorderColor(0, 0, 0, 1)), func() {
				id = CurrentId()
			})
		})
	}
	build(2)
	build(20)
	mid := GetRenderDataOf(id).BorderWidths[PAD_TOP]
	if !(mid > 2 && mid < 20) {
		t.Fatalf("per-side top border should ease between 2 and 20, got %v", mid)
	}
	if GetRenderDataOf(id).BorderWidths[PAD_BOTTOM] != 2 {
		t.Fatalf("unchanged bottom border should remain 2, got %v", GetRenderDataOf(id).BorderWidths[PAD_BOTTOM])
	}
}

func TestAngledAndRadialGradients(t *testing.T) {
	t.Run("HorizontalLinear", func(t *testing.T) {
		img := render1x(100, 40, func() {
			Element(Attrs(NoAnimate, FixSize(100, 40),
				Background(0, 0, 0, 1), Grad(0, 0, 100, 0), GradHorizontal))
		})
		leftTop := rgbaAt(img, 2, 5)
		leftBot := rgbaAt(img, 2, 35)
		mid := rgbaAt(img, 50, 20)
		right := rgbaAt(img, 97, 20)
		if leftTop.R > 15 || right.R < 240 {
			t.Fatalf("horizontal gradient endpoints wrong: left=%v right=%v", leftTop, right)
		}
		if !colorClose(leftTop, leftBot, 1) {
			t.Fatalf("horizontal gradient should be Y-invariant: top=%v bot=%v", leftTop, leftBot)
		}
		if mid.R < 115 || mid.R > 140 {
			t.Fatalf("horizontal gradient midpoint=%v want ~128", mid)
		}
	})

	t.Run("Angled45LinearNonSquare", func(t *testing.T) {
		// Angle +pi/4: dx = +sin(pi/4), dy = +cos(pi/4) -> top-left is t=0 (black), bottom-right is t=1 (white).
		img := render1x(200, 60, func() {
			Element(Attrs(NoAnimate, FixSize(200, 60), Corners(10),
				Background(0, 0, 0, 1), Grad(0, 0, 100, 0), GradAngle(math.Pi/4)))
		})
		tl := rgbaAt(img, 12, 12)
		mid := rgbaAt(img, 100, 30)
		br := rgbaAt(img, 188, 48)
		tr := rgbaAt(img, 188, 12)
		bl := rgbaAt(img, 12, 48)
		if !(tl.R < mid.R && mid.R < br.R) {
			t.Fatalf("45deg gradient should progress TL->mid->BR: tl=%d mid=%d br=%d", tl.R, mid.R, br.R)
		}
		// Because rect is 200x60 (wide), TR has larger X than BL so TR must be brighter than BL at true 45deg.
		if !(tr.R > bl.R+40) {
			t.Fatalf("45deg gradient on 200x60 rect should preserve true angle (TR > BL): tr=%d bl=%d", tr.R, bl.R)
		}
	})

	t.Run("RadialCenteredAndOffset", func(t *testing.T) {
		img := render1x(100, 100, func() {
			Element(Attrs(NoAnimate, FixSize(100, 100), Corners(16),
				Background(0, 0, 100, 1), Grad(0, 0, -100, 0), RadialGrad))
		})
		center := rgbaAt(img, 50, 50)
		ring := rgbaAt(img, 75, 50)
		edge := rgbaAt(img, 98, 50)
		if center.R < 245 || edge.R > 15 || !(ring.R > 90 && ring.R < 165) {
			t.Fatalf("radial centered gradient wrong: center=%v ring=%v edge=%v", center, ring, edge)
		}

		imgOff := render1x(100, 100, func() {
			Element(Attrs(NoAnimate, FixSize(100, 100),
				Background(0, 0, 100, 1), Grad(0, 0, -100, 0), RadialGradAt(0.25, 0.25)))
		})
		peak := rgbaAt(imgOff, 25, 25)
		far := rgbaAt(imgOff, 85, 85)
		if peak.R < 245 || far.R > 10 {
			t.Fatalf("offset radial gradient wrong: peak(25,25)=%v far(85,85)=%v", peak, far)
		}
	})
}

func TestColoredOuterAndInsetShadows(t *testing.T) {
	t.Run("ColoredOuterShadow", func(t *testing.T) {
		img := render1x(120, 120, func() {
			Container(Attrs(NoAnimate, FixSize(120, 120), Background(0, 0, 100, 1)), func() {
				Element(Attrs(NoAnimate, FixSize(40, 40), Float(40, 40), Corners(6),
					Background(0, 0, 100, 1),
					ShadowBlur(6), ShadowOffset(0, 4), ShadowColor(0, 100, 50, 0.8)))
			})
		})
		// Just below the white card at (60, 83): must show red-tinted shadow over white (R >> G, B).
		p := rgbaAt(img, 60, 83)
		if !(p.R > 220 && p.G < 180 && p.B < 180) {
			t.Fatalf("colored red outer shadow below card (60,83)=%v want red tint over white", p)
		}
		// Far corner stays pure white.
		far := rgbaAt(img, 2, 2)
		if !colorClose(far, color.RGBA{255, 255, 255, 255}, 1) {
			t.Fatalf("far corner (2,2)=%v want white", far)
		}
	})

	t.Run("ColoredInsetShadowRounded", func(t *testing.T) {
		img := render1x(120, 120, func() {
			Container(Attrs(NoAnimate, FixSize(120, 120), Background(0, 0, 100, 1)), func() {
				Element(Attrs(NoAnimate, FixSize(80, 80), Float(20, 20), Corners(16),
					Background(0, 0, 100, 1),
					InsetShadow(6), ShadowOffset(0, 4), ShadowColor(240, 100, 50, 0.8)))
			})
		})
		// Inside near top edge (60, 22): blue-tinted inner shadow over white (B >> R, G).
		topIn := rgbaAt(img, 60, 22)
		if !(topIn.B > 220 && topIn.R < 200 && topIn.G < 200) {
			t.Fatalf("colored blue inset shadow top inner edge (60,22)=%v want blue tint", topIn)
		}
		// Deep center (60, 60) should be unaffected white.
		center := rgbaAt(img, 60, 60)
		if !colorClose(center, color.RGBA{255, 255, 255, 255}, 3) {
			t.Fatalf("inset shadow center (60,60)=%v want white", center)
		}
		// Outside the rounded corner cut (21, 21) and outside the card (15, 60) must stay pure white.
		if got := rgbaAt(img, 21, 21); !colorClose(got, color.RGBA{255, 255, 255, 255}, 1) {
			t.Fatalf("inset shadow leaked into rounded corner cut (21,21)=%v", got)
		}
		if got := rgbaAt(img, 15, 60); !colorClose(got, color.RGBA{255, 255, 255, 255}, 1) {
			t.Fatalf("inset shadow leaked outside box (15,60)=%v", got)
		}
	})
}

func makeTestColorImage(w, h int, fn func(x, y int) color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, fn(x, y))
		}
	}
	return img
}

func TestImageFitAnd9Slice(t *testing.T) {
	// 40x20 image: left half red, right half blue.
	src := makeTestColorImage(40, 20, func(x, y int) color.RGBA {
		if x < 20 {
			return color.RGBA{255, 0, 0, 255}
		}
		return color.RGBA{0, 0, 255, 255}
	})
	id := UseImage("test-batch5b-fit-src", src)
	defer ReleaseImage("test-batch5b-fit-src")

	t.Run("ContainWithBackground", func(t *testing.T) {
		img := render1x(80, 80, func() {
			// Green background + 40x20 image contained in 80x80 -> image occupies y in [20, 60).
			Element(Attrs(NoAnimate, FixSize(80, 80),
				Background(120, 100, 50, 1),
				BackgroundImage(id), SetImageFit(ImageFitContain)))
		})
		// Top letterbox bar (40, 5) must be green background.
		if got := rgbaAt(img, 40, 5); !colorClose(got, color.RGBA{0, 255, 0, 255}, 2) {
			t.Fatalf("contain top letterbox (40,5)=%v want green", got)
		}
		// Middle-left (10, 40) must be red, middle-right (70, 40) must be blue.
		if got := rgbaAt(img, 10, 40); !colorClose(got, color.RGBA{255, 0, 0, 255}, 2) {
			t.Fatalf("contain left (10,40)=%v want red", got)
		}
		if got := rgbaAt(img, 70, 40); !colorClose(got, color.RGBA{0, 0, 255, 255}, 2) {
			t.Fatalf("contain right (70,40)=%v want blue", got)
		}
	})

	t.Run("CoverCropsCenter", func(t *testing.T) {
		// 40x20 image: left quarter yellow, middle half red, right quarter blue.
		covSrc := makeTestColorImage(40, 20, func(x, y int) color.RGBA {
			if x < 10 {
				return color.RGBA{255, 255, 0, 255}
			}
			if x < 30 {
				return color.RGBA{255, 0, 0, 255}
			}
			return color.RGBA{0, 0, 255, 255}
		})
		covId := UseImage("test-batch5b-cover-src", covSrc)
		defer ReleaseImage("test-batch5b-cover-src")

		img := render1x(80, 80, func() {
			// Covering 80x80 with centered 40x20 crops x in [10, 30) -> all red!
			ImageViewExt(covId, Vec2{80, 80}, ImageAttrs{Fit: ImageFitCover})
		})
		for _, pt := range [][2]int{{5, 5}, {40, 40}, {75, 75}} {
			if got := rgbaAt(img, pt[0], pt[1]); !colorClose(got, color.RGBA{255, 0, 0, 255}, 4) {
				t.Fatalf("cover centered (%d,%d)=%v want red (cropped side bands)", pt[0], pt[1], got)
			}
		}
	})

	t.Run("StretchAndFill", func(t *testing.T) {
		for _, fit := range []ImageFit{ImageFitStretch, ImageFitFill} {
			img := render1x(80, 80, func() {
				ImageViewExt(id, Vec2{80, 80}, ImageAttrs{Fit: fit})
			})
			if got := rgbaAt(img, 10, 5); !colorClose(got, color.RGBA{255, 0, 0, 255}, 2) {
				t.Fatalf("fit=%d top-left (10,5)=%v want red", fit, got)
			}
			if got := rgbaAt(img, 70, 75); !colorClose(got, color.RGBA{0, 0, 255, 255}, 2) {
				t.Fatalf("fit=%d bottom-right (70,75)=%v want blue", fit, got)
			}
		}
	})

	t.Run("NineSlicePreservesCorners", func(t *testing.T) {
		// 30x30 image with 6px insets: corners red, edges green, center blue.
		sliceSrc := makeTestColorImage(30, 30, func(x, y int) color.RGBA {
			inX := x >= 6 && x < 24
			inY := y >= 6 && y < 24
			switch {
			case !inX && !inY:
				return color.RGBA{255, 0, 0, 255} // corners
			case inX && inY:
				return color.RGBA{0, 0, 255, 255} // center
			default:
				return color.RGBA{0, 255, 0, 255} // edges
			}
		})
		sId := UseImage("test-batch5b-9slice", sliceSrc)
		defer ReleaseImage("test-batch5b-9slice")

		img := render1x(120, 80, func() {
			Image9Slice(sId, Vec2{120, 80}, Vec4{6, 6, 6, 6})
		})
		// Corners stay exact 6x6 red.
		for _, pt := range [][2]int{{2, 2}, {117, 2}, {2, 77}, {117, 77}} {
			if got := rgbaAt(img, pt[0], pt[1]); !colorClose(got, color.RGBA{255, 0, 0, 255}, 2) {
				t.Fatalf("9-slice corner (%d,%d)=%v want red", pt[0], pt[1], got)
			}
		}
		// Immediately past 6px corner inset at (8, 2) must be green top edge (not stretched red corner!).
		if got := rgbaAt(img, 8, 2); !colorClose(got, color.RGBA{0, 255, 0, 255}, 2) {
			t.Fatalf("9-slice top edge (8,2)=%v want green (corner stretched?)", got)
		}
		// Center (60, 40) must be blue.
		if got := rgbaAt(img, 60, 40); !colorClose(got, color.RGBA{0, 0, 255, 255}, 2) {
			t.Fatalf("9-slice center (60,40)=%v want blue", got)
		}
	})
}

func TestAnimatedGIFDisposalAndZeroSpinAdvance(t *testing.T) {
	pal := color.Palette{
		color.RGBA{0, 0, 0, 0},       // 0: transparent
		color.RGBA{255, 0, 0, 255},   // 1: red
		color.RGBA{0, 255, 0, 255},   // 2: green
		color.RGBA{0, 0, 255, 255},   // 3: blue
	}
	fillPal := func(r image.Rectangle, idx uint8) *image.Paletted {
		im := image.NewPaletted(r, pal)
		for i := range im.Pix {
			im.Pix[i] = idx
		}
		return im
	}
	// 3-frame 16x16 GIF exercising DisposalNone, DisposalBackground, DisposalPrevious:
	// Frame 0 (full 16x16 red, DisposalNone, delay 30ms)
	// Frame 1 (left 8x16 green, DisposalPrevious, delay 30ms) -> frame 1 shows green left + red right; restores red before frame 2
	// Frame 2 (bottom-right 8x8 blue, DisposalBackground, delay 30ms) -> frame 2 shows red except bottom-right blue
	g := &gif.GIF{
		Image: []*image.Paletted{
			fillPal(image.Rect(0, 0, 16, 16), 1),
			fillPal(image.Rect(0, 0, 8, 16), 2),
			fillPal(image.Rect(8, 8, 16, 16), 3),
		},
		Delay:     []int{3, 3, 3},
		Disposal:  []byte{gif.DisposalNone, gif.DisposalPrevious, gif.DisposalBackground},
		LoopCount: 0,
		Config:    image.Config{ColorModel: pal, Width: 16, Height: 16},
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}

	decoded, err := DecodeGIF(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Anim == nil || len(decoded.Anim.Frames) != 3 {
		t.Fatalf("expected 3 animated frames, got %v", decoded.Anim)
	}
	// Verify DisposalPrevious worked: frame 1 left is green, frame 2 left reverted back to red!
	if got := decoded.Anim.Frames[1].RGBA.RGBAAt(2, 2); !colorClose(got, color.RGBA{0, 255, 0, 255}, 1) {
		t.Fatalf("GIF frame 1 left=%v want green", got)
	}
	if got := decoded.Anim.Frames[2].RGBA.RGBAAt(2, 2); !colorClose(got, color.RGBA{255, 0, 0, 255}, 1) {
		t.Fatalf("GIF frame 2 left=%v want red (DisposalPrevious)", got)
	}
	if got := decoded.Anim.Frames[2].RGBA.RGBAAt(12, 12); !colorClose(got, color.RGBA{0, 0, 255, 255}, 1) {
		t.Fatalf("GIF frame 2 bottom-right=%v want blue", got)
	}

	// Verify zero-spin playback via FrameTime + RequestNextFrameAfter + frame advancement.
	u := NewUI()
	u.Host.WindowSize = Vec2{32, 32}
	u.Host.WindowScale = 1
	u.Host.HeadlessRender = true
	defer EnterUI(u)()

	gifId := UseGIF("test-batch5b-gif", buf.Bytes())
	defer ReleaseImage("test-batch5b-gif")

	// Frame 1: settles at GIF frame 0; frame 2 (immediate) has no changes and reports NextFrameDelay > 0 without spinning.
	RunFrameFnLocked(func() { ImageView(gifId, Vec2{32, 32}) })
	outIdle := RunFrameFnLocked(func() { ImageView(gifId, Vec2{32, 32}) })
	if outIdle.NextFrameRequested {
		t.Fatal("GIF playback should not spin NextFrameRequested=true on idle frame")
	}
	if outIdle.NextFrameDelay <= 0 || outIdle.NextFrameDelay > 35*time.Millisecond {
		t.Fatalf("expected NextFrameDelay in (0, 35ms], got %v", outIdle.NextFrameDelay)
	}

	var sr SoftRenderer
	fb0 := sr.Render(outIdle.Surfaces, outIdle.GlyphRuns, 32, 32, 1).ToRGBA()
	if got := rgbaAt(fb0, 2, 2); !colorClose(got, color.RGBA{255, 0, 0, 255}, 2) {
		t.Fatalf("GIF frame 0 pixel (2,2)=%v want red", got)
	}

	// Wait past frame 0's 30ms delay and advance to frame 1.
	time.Sleep(38 * time.Millisecond)
	out1 := RunFrameFnLocked(func() { ImageView(gifId, Vec2{32, 32}) })
	fb1 := sr.Render(out1.Surfaces, out1.GlyphRuns, 32, 32, 1).ToRGBA()
	if got := rgbaAt(fb1, 2, 2); !colorClose(got, color.RGBA{0, 255, 0, 255}, 2) {
		t.Fatalf("GIF frame 1 pixel (2,2)=%v want green", got)
	}
}

func TestVectorCanvasShapesHiDPIAndCacheStability(t *testing.T) {
	// 1. Measure must not invoke fn.
	measureCalls := 0
	measured := Measure(Vec2{200, 200}, func() {
		DrawCanvas("measure-canvas", Vec2{60, 40}, func(c *VectorCanvas) {
			measureCalls++
			c.FillCircle(30, 20, 15, Vec4{0, 100, 50, 1})
		})
	})
	if measureCalls != 0 {
		t.Fatalf("DrawCanvas invoked fn %d times during Measure, want 0", measureCalls)
	}
	if measured != (Vec2{60, 40}) {
		t.Fatalf("measured canvas size=%v want {60, 40}", measured)
	}

	u := NewUI()
	u.Host.WindowSize = Vec2{120, 120}
	u.Host.WindowScale = 2
	u.Host.HeadlessRender = true
	defer EnterUI(u)()

	// 2. Render vector art at 2x HiDPI: closed stroked circle (hollow center!), Bezier curve, dashed line.
	radius := float32(25)
	drawScene := func() FrameOutputData {
		return RunFrameFnLocked(func() {
			Container(Attrs(NoAnimate, FixSize(120, 120), Background(0, 0, 100, 1)), func() {
				DrawCanvas("hero-canvas", Vec2{100, 100}, func(c *VectorCanvas) {
					c.StrokeCircle(50, 50, radius, 6, Vec4{240, 100, 50, 1})
					var p Path
					p.MoveTo(10, 15)
					p.QuadTo(50, 5, 90, 15)
					c.StrokeExt(&p, StrokeStyle{
						Width: 4,
						Color: Vec4{0, 100, 50, 1},
						Cap:   CapRound,
						Join:  JoinRound,
					})
					var dash Path
					dash.MoveTo(10, 90)
					dash.LineTo(90, 90)
					c.StrokeExt(&dash, StrokeStyle{
						Width: 4,
						Color: Vec4{120, 100, 40, 1},
						Dash:  []float32{8, 6},
					})
				})
			})
		})
	}

	out1 := drawScene()
	var canvasImgId ImageId
	for _, s := range out1.Surfaces {
		if s.ImageId != 0 {
			canvasImgId = s.ImageId
			break
		}
	}
	if canvasImgId == 0 {
		t.Fatal("DrawCanvas did not emit an ImageId surface")
	}
	img1 := LookupImage(canvasImgId)
	if img1 == nil || img1.Config.Width != 200 || img1.Config.Height != 200 {
		t.Fatalf("expected 2x HiDPI 200x200 canvas bitmap, got %+v", img1)
	}
	gen1 := img1.Generation

	// Second identical frame must hit cache: same Generation, same SurfacesHash, no FrameHasChanges.
	out2 := drawScene()
	if out2.SurfacesHash != out1.SurfacesHash || out2.FrameHasChanges {
		t.Fatalf("steady DrawCanvas frame should not change hash: h1=%x h2=%x changed=%v",
			out1.SurfacesHash, out2.SurfacesHash, out2.FrameHasChanges)
	}
	if img2 := LookupImage(canvasImgId); img2 == nil || img2.Generation != gen1 {
		t.Fatalf("steady DrawCanvas frame must not re-rasterize: gen1=%d gen2=%v", gen1, img2)
	}

	// Render pixels via SoftRenderer at 2x and verify stroked circle ring (blue) + hollow center (white) + dashed line.
	var sr SoftRenderer
	fb := sr.Render(out2.Surfaces, out2.GlyphRuns, 240, 240, 2).ToRGBA()
	// Center of hollow circle (50*2, 50*2) = (100, 100) must be white.
	if got := rgbaAt(fb, 100, 100); !colorClose(got, color.RGBA{255, 255, 255, 255}, 2) {
		t.Fatalf("stroked circle center (100,100)=%v want hollow white", got)
	}
	// Ring right edge (50+25)*2 = 150, y=100 must be blue.
	if got := rgbaAt(fb, 150, 100); !colorClose(got, color.RGBA{0, 0, 255, 255}, 4) {
		t.Fatalf("stroked circle ring (150,100)=%v want blue", got)
	}
	// Dashed green line at y=90*2=180 across x=20..180 must alternate green and white.
	var greenPx, whitePx int
	for x := 24; x < 176; x++ {
		c := rgbaAt(fb, x, 180)
		if c.G > 160 && c.R < 60 && c.B < 60 {
			greenPx++
		} else if c.R > 240 && c.G > 240 && c.B > 240 {
			whitePx++
		}
	}
	if greenPx < 20 || whitePx < 20 {
		t.Fatalf("dashed vector line expected alternating green/white, got green=%d white=%d", greenPx, whitePx)
	}

	// Mutating draw input must invalidate hash and bump Generation.
	radius = 30
	out3 := drawScene()
	if !out3.FrameHasChanges || LookupImage(canvasImgId).Generation == gen1 {
		t.Fatal("mutated DrawCanvas must re-rasterize and bump Generation")
	}
}
