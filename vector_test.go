package shirei

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"golang.org/x/image/vector"
)

// rasterizeNaiveFullCanvas is a reference full-canvas rasterizer (no bbox
// clipping) used to verify pixel parity of VectorCanvas.rasterize().
func rasterizeNaiveFullCanvas(c *VectorCanvas) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, c.devW, c.devH))
	ras := vector.NewRasterizer(c.devW, c.devH)
	ras.DrawOp = draw.Over
	sc := c.scale

	for i := range c.cmds {
		cmd := &c.cmds[i]
		switch cmd.kind {
		case vecCmdClear:
			if cmd.color.A == 0 {
				clear(img.Pix)
			} else {
				a := uint32(cmd.color.A)
				pr := byte(uint32(cmd.color.R) * a / 255)
				pg := byte(uint32(cmd.color.G) * a / 255)
				pb := byte(uint32(cmd.color.B) * a / 255)
				pa := byte(a)
				for off := 0; off < len(img.Pix); off += 4 {
					img.Pix[off+0] = pr
					img.Pix[off+1] = pg
					img.Pix[off+2] = pb
					img.Pix[off+3] = pa
				}
			}
		case vecCmdFill:
			ras.Reset(c.devW, c.devH)
			ras.DrawOp = draw.Over
			verbs := c.verbs[cmd.verbStart:cmd.verbEnd]
			coords := c.coords[cmd.coordStart:cmd.coordEnd]
			traceFillToRasterizer(ras, verbs, coords, sc, 0, 0)
			ras.Draw(img, img.Bounds(), image.NewUniform(cmd.color), image.Point{})
		case vecCmdStroke:
			ras.Reset(c.devW, c.devH)
			ras.DrawOp = draw.Over
			verbs := c.verbs[cmd.verbStart:cmd.verbEnd]
			coords := c.coords[cmd.coordStart:cmd.coordEnd]
			dashes := c.dashes[cmd.dashStart:cmd.dashEnd]
			expandStrokeToRasterizer(ras, verbs, coords, sc, 0, 0, cmd.width, cmd.cap, cmd.join, cmd.miterLimit, dashes, cmd.dashOffset)
			ras.Draw(img, img.Bounds(), image.NewUniform(cmd.color), image.Point{})
		}
	}
	return img
}

func populateParityVectorScene(c *VectorCanvas) {
	w, h := c.Size()[0], c.Size()[1]
	c.Clear(Vec4{45, 30, 96, 0.9})

	// Filled shapes: rect, rounded rect, circle, concave quad/cubic curve.
	c.FillRect(12, 14, 42, 26, Vec4{210, 80, 45, 0.85})
	c.FillRoundRect(68, 12, 48, 30, 8, Vec4{140, 65, 42, 0.8})
	c.FillCircle(38, 78, 18, Vec4{0, 85, 50, 0.75})

	var curve Path
	curve.MoveTo(70, 95)
	curve.QuadTo(105, 52, 140, 95)
	curve.CubicTo(128, 125, 84, 118, 70, 95)
	curve.Close()
	c.Fill(&curve, Vec4{280, 70, 50, 0.7})

	// Sharp acute miter join with high MiterLimit (tests miter spike bbox pad).
	var miter Path
	miter.MoveTo(18, 150)
	miter.LineTo(95, 130)
	miter.LineTo(22, 162)
	c.StrokeExt(&miter, StrokeStyle{
		Width:      6,
		Color:      Vec4{15, 90, 48, 1},
		Cap:        CapSquare,
		Join:       JoinMiter,
		MiterLimit: 10,
	})

	// Closed polygon with JoinRound and JoinBevel.
	var tri Path
	tri.MoveTo(130, 125)
	tri.LineTo(170, 145)
	tri.LineTo(140, 175)
	tri.Close()
	c.StrokeExt(&tri, StrokeStyle{Width: 5, Color: Vec4{190, 90, 40, 0.9}, Join: JoinRound})

	var bev Path
	bev.MoveTo(155, 20)
	bev.LineTo(190, 40)
	bev.LineTo(160, 70)
	c.StrokeExt(&bev, StrokeStyle{Width: 7, Color: Vec4{320, 80, 45, 1}, Cap: CapButt, Join: JoinBevel})

	// Dashed cubic curve with Round cap and non-zero offset.
	var dash Path
	dash.MoveTo(14, h-28)
	dash.CubicTo(w*0.33, h-60, w*0.66, h-6, w-14, h-32)
	c.StrokeExt(&dash, StrokeStyle{
		Width:      4,
		Color:      Vec4{240, 90, 45, 1},
		Cap:        CapRound,
		Join:       JoinRound,
		Dash:       []float32{9, 5, 3, 5},
		DashOffset: 4,
	})

	// Partially off-canvas shapes crossing all 4 edges.
	c.FillCircle(-4, 40, 16, Vec4{60, 90, 45, 0.8})
	c.FillCircle(w+3, h-40, 18, Vec4{170, 80, 40, 0.8})
	c.Line(-10, -6, 36, 22, 5, Vec4{0, 0, 15, 0.9})
	c.Line(w-20, h-10, w+15, h+12, 6, Vec4{300, 80, 45, 0.9})

	// Completely off-canvas fill and stroke (must be skipped cleanly).
	c.FillRect(-200, -200, 40, 40, Vec4{0, 100, 50, 1})
	c.Line(w+100, h+100, w+200, h+200, 4, Vec4{120, 100, 40, 1})
}

func TestVectorCanvasBBoxClipParity(t *testing.T) {
	// 1. Fills-only scene in fixed-point range (<=512px) should match bit-for-bit.
	t.Run("FillsExact2x", func(t *testing.T) {
		size := Vec2{220, 200}
		const scale = float32(2)
		devW, devH := int(Roundf32(size[0]*scale)), int(Roundf32(size[1]*scale))
		var vc VectorCanvas
		vc.reset(size, devW, devH, scale)
		vc.Clear(Vec4{45, 30, 96, 0.9})
		vc.FillRect(12, 14, 42, 26, Vec4{210, 80, 45, 0.85})
		vc.FillRoundRect(68, 12, 48, 30, 8, Vec4{140, 65, 42, 0.8})
		vc.FillCircle(38, 78, 18, Vec4{0, 85, 50, 0.75})
		var curve Path
		curve.MoveTo(70, 95)
		curve.QuadTo(105, 52, 140, 95)
		curve.CubicTo(128, 125, 84, 118, 70, 95)
		curve.Close()
		vc.Fill(&curve, Vec4{280, 70, 50, 0.7})
		vc.FillCircle(-4, 40, 16, Vec4{60, 90, 45, 0.8})
		vc.FillCircle(size[0]+3, size[1]-40, 18, Vec4{170, 80, 40, 0.8})
		vc.FillRect(-200, -200, 40, 40, Vec4{0, 100, 50, 1})

		got := vc.rasterize()
		want := rasterizeNaiveFullCanvas(&vc)
		for y := 0; y < devH; y++ {
			for x := 0; x < devW; x++ {
				if g, w := got.RGBAAt(x, y), want.RGBAAt(x, y); !colorClose(g, w, 1) {
					t.Fatalf("fill parity mismatch at (%d,%d): got %v want %v", x, y, g, w)
				}
			}
		}
	})

	// 2. Full mixed scene (fills, curves, sharp MiterLimit=10 spikes, round/bevel joins,
	// square/round/butt caps, dashes, partially & completely off-canvas shapes).
	// Every uniform interior/background pixel (3x3 constant in reference) must match
	// bit-for-bit (tol=0); AA boundary pixels allow minor subpixel rounding from
	// x/image/vector's fixedLineTo truncation and 512px fixed/float threshold.
	cases := []struct {
		name    string
		size    Vec2
		scale   float32
		edgeTol int
	}{
		{"Fixed1x", Vec2{220, 200}, 1, 24},
		{"Fixed2x", Vec2{220, 200}, 2, 28},
		{"LargeCrossingFloatThreshold3x", Vec2{260, 220}, 3, 28},
	}

	isUniform3x3 := func(img *image.RGBA, x, y, w, h int) bool {
		c := img.RGBAAt(x, y)
		for dy := -1; dy <= 1; dy++ {
			ny := y + dy
			if ny < 0 || ny >= h {
				continue
			}
			for dx := -1; dx <= 1; dx++ {
				nx := x + dx
				if nx < 0 || nx >= w {
					continue
				}
				if img.RGBAAt(nx, ny) != c {
					return false
				}
			}
		}
		return true
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			devW := int(Roundf32(tc.size[0] * tc.scale))
			devH := int(Roundf32(tc.size[1] * tc.scale))
			var vc VectorCanvas
			vc.reset(tc.size, devW, devH, tc.scale)
			populateParityVectorScene(&vc)

			got := vc.rasterize()
			want := rasterizeNaiveFullCanvas(&vc)

			if got.Bounds() != want.Bounds() {
				t.Fatalf("bounds mismatch: got %v want %v", got.Bounds(), want.Bounds())
			}
			mismatches := 0
			for y := 0; y < devH; y++ {
				for x := 0; x < devW; x++ {
					g := got.RGBAAt(x, y)
					w := want.RGBAAt(x, y)
					if g == w {
						continue
					}
					if isUniform3x3(want, x, y, devW, devH) {
						if mismatches < 5 {
							t.Errorf("interior/bg pixel (%d,%d): got %v want %v (must be exact)", x, y, g, w)
						}
						mismatches++
						continue
					}
					if !colorClose(g, w, tc.edgeTol) {
						if mismatches < 5 {
							t.Errorf("edge pixel (%d,%d): got %v want %v (tol=%d)", x, y, g, w, tc.edgeTol)
						}
						mismatches++
					}
				}
			}
			if mismatches > 0 {
				t.Fatalf("total pixel mismatches: %d / %d", mismatches, devW*devH)
			}

			// Positive check: sharp miter spike tip past vertex (95, 130) must be painted (not clipped!).
			// At vertex (95, 130) with segments from (18,150) and to (22,162), the miter spike extends past x=112.
			spikeX := int(Roundf32(114 * tc.scale))
			spikeY := int(Roundf32(124 * tc.scale))
			bg := got.RGBAAt(1, 1)
			spikePx := got.RGBAAt(spikeX, spikeY)
			if colorClose(spikePx, bg, 20) {
				t.Fatalf("miter spike tip at (%d,%d)=%v looks clipped (matches bg %v)", spikeX, spikeY, spikePx, bg)
			}
		})
	}
}

func TestVectorCanvasSharedDeduplicationInvalidationAndReclaim(t *testing.T) {
	u := NewUI()
	u.Host.WindowSize = Vec2{320, 240}
	u.Host.WindowScale = 2
	u.Host.HeadlessRender = true
	defer EnterUI(u)()

	const sharedKey = "test-shared-grid-asset"
	lineHue := float32(0) // red initially
	mountShared := true
	mountOtherSize := false

	drawGrid := func(c *VectorCanvas) {
		sz := c.Size()
		c.FillRect(0, 0, sz[0], sz[1], Vec4{0, 0, 100, 1})
		c.Line(0, sz[1]*0.5, sz[0], sz[1]*0.5, 4, Vec4{lineHue, 100, 50, 1})
	}

	run := func() FrameOutputData {
		return RunFrameFnLocked(func() {
			Container(Attrs(NoAnimate, FixSize(320, 240)), func() {
				if mountShared {
					// 2 direct siblings using DrawSharedCanvas (positional container keys)
					Container(Attrs(Row, NoAnimate), func() {
						DrawSharedCanvas(sharedKey, Vec2{80, 60}, drawGrid)
						DrawSharedCanvas(sharedKey, Vec2{80, 60}, drawGrid)
					})
					// 2 separate keyed card containers using DrawSharedCanvasExt
					Container(Attrs(Row, NoAnimate), func() {
						ContainerWithKey("card-1", Attrs(NoAnimate), func() {
							DrawSharedCanvasExt("bg", sharedKey, Attrs(FixSize(80, 60)), drawGrid)
						})
						ContainerWithKey("card-2", Attrs(NoAnimate), func() {
							DrawSharedCanvasExt("bg", sharedKey, Attrs(FixSize(80, 60)), drawGrid)
						})
					})
				}
				if mountOtherSize {
					DrawSharedCanvas(sharedKey, Vec2{40, 30}, drawGrid)
				}
			})
		})
	}

	// Frame 1: 4 instances share ONE ImageId.
	out1 := run()
	var ids []ImageId
	for _, s := range out1.Surfaces {
		if s.ImageId != 0 {
			ids = append(ids, s.ImageId)
		}
	}
	if len(ids) != 4 {
		t.Fatalf("expected 4 image surfaces, got %d", len(ids))
	}
	sharedId := ids[0]
	for i, id := range ids {
		if id != sharedId {
			t.Fatalf("surface %d has ImageId=%d, want shared id %d", i, id, sharedId)
		}
	}
	img1 := LookupImage(sharedId)
	if img1 == nil || img1.Config.Width != 160 || img1.Config.Height != 120 {
		t.Fatalf("unexpected shared bitmap dimensions: %+v", img1)
	}
	gen1 := img1.Generation

	// Frame 2 (steady): same hash, zero re-rasterization, no changes.
	out2 := run()
	if out2.SurfacesHash != out1.SurfacesHash || out2.FrameHasChanges {
		t.Fatalf("steady DrawSharedCanvas frame changed: h1=%x h2=%x changed=%v",
			out1.SurfacesHash, out2.SurfacesHash, out2.FrameHasChanges)
	}
	if gotGen := LookupImage(sharedId).Generation; gotGen != gen1 {
		t.Fatalf("steady DrawSharedCanvas re-rasterized: gen1=%d gen2=%d", gen1, gotGen)
	}

	// Verify pixel color is red on the centerline.
	if got := LookupImage(sharedId).RGBA.RGBAAt(80, 60); !colorClose(got, color.RGBA{255, 0, 0, 255}, 2) {
		t.Fatalf("initial centerline pixel=%v want red", got)
	}

	// Frame 3: mutate fn output (red -> blue). Must re-rasterize ONCE across all 4 containers!
	lineHue = 240
	out3 := run()
	if !out3.FrameHasChanges {
		t.Fatal("mutated DrawSharedCanvas must report FrameHasChanges")
	}
	img3 := LookupImage(sharedId)
	if img3 == nil {
		t.Fatal("shared image missing after mutation")
	}
	if img3.Generation != gen1+1 {
		t.Fatalf("mutated DrawSharedCanvas across 4 containers bumped Generation from %d to %d (want +1, single rasterization)", gen1, img3.Generation)
	}
	if got := img3.RGBA.RGBAAt(80, 60); !colorClose(got, color.RGBA{0, 0, 255, 255}, 2) {
		t.Fatalf("mutated centerline pixel=%v want blue", got)
	}

	// Different size with the same assetKey gets a distinct ImageId without clobbering 80x60.
	mountOtherSize = true
	out4 := run()
	var distinctIds = map[ImageId]bool{}
	for _, s := range out4.Surfaces {
		if s.ImageId != 0 {
			distinctIds[s.ImageId] = true
		}
	}
	if len(distinctIds) != 2 {
		t.Fatalf("expected 2 distinct ImageIds (80x60 and 40x30), got %v", distinctIds)
	}

	// Unmount all shared canvases and advance past contentCachePruneAfterFrames: must reclaim!
	mountShared = false
	mountOtherSize = false
	for i := 0; i < int(contentCachePruneAfterFrames)+3; i++ {
		run()
	}
	if LookupImage(sharedId) != nil {
		t.Fatalf("unreferenced shared canvas ImageId=%d was not reclaimed after %d idle frames",
			sharedId, contentCachePruneAfterFrames+3)
	}

	// Re-mount: must re-rasterize cleanly and render blue.
	mountShared = true
	outRemount := run()
	var remountId ImageId
	for _, s := range outRemount.Surfaces {
		if s.ImageId != 0 {
			remountId = s.ImageId
			break
		}
	}
	if remountId == 0 || LookupImage(remountId) == nil {
		t.Fatal("remounted DrawSharedCanvas did not produce a valid image")
	}
	if got := LookupImage(remountId).RGBA.RGBAAt(80, 60); !colorClose(got, color.RGBA{0, 0, 255, 255}, 2) {
		t.Fatalf("remounted centerline pixel=%v want blue", got)
	}
}

func BenchmarkVectorCanvasSparseGrid3x(b *testing.B) {
	const logicalW, logicalH = float32(600), float32(960)
	const scale = float32(3)
	devW, devH := int(logicalW*scale), int(logicalH*scale)

	var vc VectorCanvas
	vc.reset(Vec2{logicalW, logicalH}, devW, devH, scale)
	col := Vec4{220, 15, 75, 0.35}
	for i := 1; i <= 10; i++ {
		x := logicalW * float32(i) / 11
		vc.Line(x, 0, x, logicalH, 1, col)
	}
	for i := 1; i <= 12; i++ {
		y := logicalH * float32(i) / 13
		vc.Line(0, y, logicalW, y, 1, col)
	}

	b.Run("Clipped", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			img := vc.rasterize()
			if len(img.Pix) == 0 {
				b.Fatal("empty image")
			}
		}
	})
	b.Run("NaiveFullCanvas", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			img := rasterizeNaiveFullCanvas(&vc)
			if len(img.Pix) == 0 {
				b.Fatal("empty image")
			}
		}
	})
}
