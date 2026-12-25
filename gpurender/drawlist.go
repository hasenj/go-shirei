//go:build darwin || linux || android || windows || js

package gpurender

import (
	"image"
	"image/color"
	"math"

	"go.hasen.dev/shirei"
)

// Draw list: fills, linear/radial gradients, per-side/dashed/dotted borders,
// rect+rounded clip, group alpha, glyphs, fitted/9-slice images. Rounded fills
// and solid borders use CPU corner-mask stamps (same decompose as softrender).
// Rounded dashed corners use analytic SDF (texDashCorner). Rounded clip is an SDF.

type Quad struct {
	X, Y, W, H     float32
	U, V, UW, VH   float32
	R, G, B, A     float32
	R2, G2, B2, A2 float32
	P0, P1, P2, P3 float32
}

type Batch struct {
	First, Count               int32
	ClipX, ClipY, ClipW, ClipH int32
	TexKind, TexKey            int32
	ClipN, ClipGen             int32
	ClipRect                   [4][4]float32
	ClipRad                    [4][4]float32
}

type clipFrame struct {
	scissor image.Rectangle
	shape   image.Rectangle
	radii   [4]float32
	round   bool
}

type builder struct {
	quads       []Quad
	batches     []Batch
	clip        image.Rectangle
	clipStack   []clipFrame
	curRound    bool
	curShape    image.Rectangle
	curRadii    [4]float32
	clipGen     int32
	alpha       float32
	alphaPrev   []float32
	scale       float32
	viewport    image.Rectangle
	skipClear   bool
	interiorBuf [5]image.Rectangle
	cornerBuf   [4]cornerPlace
	glyphRuns   []shirei.GlyphRun
}

type cornerPlace struct {
	rect         image.Rectangle
	rad          int
	flipH, flipV bool
}

func (b *builder) reset(devW, devH int, scale float32) {
	b.quads = b.quads[:0]
	b.batches = b.batches[:0]
	b.clipStack = b.clipStack[:0]
	b.alphaPrev = b.alphaPrev[:0]
	b.alpha = 1
	b.scale = scale
	b.viewport = image.Rect(0, 0, devW, devH)
	b.clip = b.viewport
	b.curRound = false
	b.curShape = image.Rectangle{}
	b.curRadii = [4]float32{}
	b.clipGen = 0
	b.skipClear = false
}

func (b *builder) devRect(rect shirei.Rect) image.Rectangle {
	x0 := int(shirei.Roundf32(rect.Origin[0] * b.scale))
	y0 := int(shirei.Roundf32(rect.Origin[1] * b.scale))
	x1 := int(shirei.Roundf32((rect.Origin[0] + rect.Size[0]) * b.scale))
	y1 := int(shirei.Roundf32((rect.Origin[1] + rect.Size[1]) * b.scale))
	return image.Rect(x0, y0, x1, y1)
}

func (b *builder) build(surfaces []shirei.Surface, runs []shirei.GlyphRun, scale float32, devW, devH int) {
	b.reset(devW, devH, scale)
	b.glyphRuns = runs
	if len(surfaces) > 0 && coversViewportOpaque(&surfaces[0], b) {
		b.skipClear = true
	}
	for i := range surfaces {
		b.one(&surfaces[i])
	}
}

func coversViewportOpaque(s *shirei.Surface, b *builder) bool {
	if s.Stroke != 0 || s.Stroke4 != (shirei.Vec4{}) || s.ImageId != 0 || s.GlyphId != 0 || s.GlyphRunCount != 0 || s.Transparency != 0 {
		return false
	}
	if s.Corners != (shirei.Vec4{}) || s.Color1[3] < 1 || s.Color2[3] < 1 {
		return false
	}
	dr := b.devRect(s.Rect)
	return dr.Min.X <= 0 && dr.Min.Y <= 0 && dr.Max.X >= b.viewport.Max.X && dr.Max.Y >= b.viewport.Max.Y
}

func (b *builder) one(s *shirei.Surface) {
	if s.Transparency > 0 {
		b.alphaPrev = append(b.alphaPrev, b.alpha)
		b.alpha *= 1 - s.Transparency
	}
	if s.Clip == shirei.ClipPop {
		if len(b.clipStack) == 0 {
			panic("gpurender: uneven push/pop clip stack")
		}
		prev := b.clipStack[len(b.clipStack)-1]
		b.clipStack = b.clipStack[:len(b.clipStack)-1]
		b.clip = prev.scissor
		b.curRound = prev.round
		b.curShape = prev.shape
		b.curRadii = prev.radii
		b.clipGen++
	}

	if b.contentVisible(s) {
		b.emit(s)
	}

	if s.Clip == shirei.ClipPush {
		b.clipStack = append(b.clipStack, clipFrame{
			scissor: b.clip,
			shape:   b.curShape,
			radii:   b.curRadii,
			round:   b.curRound,
		})
		dr := b.devRect(s.Rect)
		b.clip = b.clip.Intersect(dr)
		b.curRound = s.Corners != (shirei.Vec4{})
		b.curShape = dr
		if b.curRound {
			b.curRadii = b.deviceRadii(dr, s.Corners)
		} else {
			b.curRadii = [4]float32{}
		}
		b.clipGen++
	}
	if s.PopTransparency {
		if len(b.alphaPrev) == 0 {
			panic("gpurender: uneven push/pop transparency stack")
		}
		b.alpha = b.alphaPrev[len(b.alphaPrev)-1]
		b.alphaPrev = b.alphaPrev[:len(b.alphaPrev)-1]
	}
}

func (b *builder) contentVisible(s *shirei.Surface) bool {
	dr := b.devRect(s.Rect)
	if dr.Min.X >= b.viewport.Max.X || dr.Min.Y >= b.viewport.Max.Y || dr.Max.X <= 0 || dr.Max.Y <= 0 {
		return false
	}
	switch {
	case s.GlyphRunCount > 0:
		return true
	case s.FontId > 0 && s.GlyphId > 0:
		return true
	case s.ImageId > 0:
		return true
	case s.Stroke > 0 || s.Stroke4 != (shirei.Vec4{}):
		return true
	case s.Color2 != s.Color1:
		return true
	default:
		return s.Color1[3] > 0
	}
}

func (b *builder) emit(s *shirei.Surface) {
	switch {
	case s.GlyphRunCount > 0:
		b.emitGlyphRun(s)
	case s.FontId > 0 && s.GlyphId > 0:
		g := shirei.GlyphRun{Rect: s.Rect, Color: s.Color1,
			FontId: s.FontId, GlyphId: s.GlyphId, GlyphOffset: s.GlyphOffset}
		b.emitGlyph(&g, b.glyphColor(g.Color))
	case s.ImageId > 0:
		b.emitImage(s)
	case s.Stroke > 0 || s.Stroke4 != (shirei.Vec4{}):
		b.emitBorder(s)
	default:
		b.emitFill(s)
	}
}

type gradSpec struct {
	active   bool
	isRadial bool
	cx, cy   float32
	dx, dy   float32
	invDenom float32
	invRx    float32
	invRy    float32
}

func makeGradSpec(full image.Rectangle, s *shirei.Surface, active bool) gradSpec {
	if !active {
		return gradSpec{}
	}
	fw, fh := float32(full.Dx()), float32(full.Dy())
	fx, fy := float32(full.Min.X), float32(full.Min.Y)
	if s.GradType == shirei.GradRadial {
		var invRx, invRy float32
		if fw > 0 {
			invRx = 2 / fw
		}
		if fh > 0 {
			invRy = 2 / fh
		}
		return gradSpec{
			active:   true,
			isRadial: true,
			cx:       fx + (0.5+s.GradOffset[0])*fw,
			cy:       fy + (0.5+s.GradOffset[1])*fh,
			invRx:    invRx,
			invRy:    invRy,
		}
	}
	dx := float32(math.Sin(float64(s.GradAngle)))
	dy := float32(math.Cos(float64(s.GradAngle)))
	adx, ady := dx, dy
	if adx < 0 {
		adx = -adx
	}
	if ady < 0 {
		ady = -ady
	}
	denom := fw*adx + fh*ady
	var invDenom float32
	if denom > 0 {
		invDenom = 1 / denom
	}
	return gradSpec{
		active:   true,
		cx:       fx + 0.5*fw,
		cy:       fy + 0.5*fh,
		dx:       dx,
		dy:       dy,
		invDenom: invDenom,
	}
}

func (g gradSpec) paramFor(sub image.Rectangle) (p0, p1, p2, p3 float32) {
	if !g.active {
		return 0, 0, 0, 0
	}
	sx0, sy0 := float32(sub.Min.X), float32(sub.Min.Y)
	if g.isRadial {
		return (sx0 - g.cx) * g.invRx, (sy0 - g.cy) * g.invRy,
			float32(sub.Dx()) * g.invRx, float32(sub.Dy()) * g.invRy
	}
	rawT := func(px, py float32) float32 {
		return 0.5 + ((px-g.cx)*g.dx+(py-g.cy)*g.dy)*g.invDenom
	}
	p0 = rawT(sx0, sy0)
	p1 = rawT(float32(sub.Max.X), sy0) - p0
	p2 = rawT(sx0, float32(sub.Max.Y)) - p0
	return p0, p1, p2, 0
}

func (b *builder) emitFill(s *shirei.Surface) {
	c1 := shirei.HSLAColor(s.Color1)
	c2 := c1
	grad := s.Color2 != s.Color1
	if grad {
		c2 = shirei.HSLAColor(s.Color2)
	}
	dr := b.devRect(s.Rect)
	gs := makeGradSpec(dr, s, grad)
	if s.Corners == (shirei.Vec4{}) {
		b.appendFillRectGrad(dr, c1, c2, gs)
		return
	}
	ni, nc := b.decompose(dr, s.Corners)
	for i := 0; i < ni; i++ {
		b.appendFillRectGrad(b.interiorBuf[i], c1, c2, gs)
	}
	for i := 0; i < nc; i++ {
		b.appendCorner(&b.cornerBuf[i], c1, c2, gs, 0, 0)
	}
}

func (b *builder) emitGlyphRun(s *shirei.Surface) {
	n := int(s.GlyphRunCount)
	var color, tint shirei.Vec4
	for i := 0; i < n; i++ {
		g := s.GlyphRunAt(i, b.glyphRuns)
		// Consecutive glyphs commonly share a color, including uniform runs.
		if i == 0 || g.Color != color {
			color = g.Color
			tint = b.glyphColor(color)
		}
		b.emitGlyph(&g, tint)
	}
}

func (b *builder) glyphColor(hsla shirei.Vec4) shirei.Vec4 {
	c := shirei.HSLAColor(hsla)
	return shirei.Vec4{float32(c.R) / 255, float32(c.G) / 255,
		float32(c.B) / 255, float32(c.A) / 255 * b.alpha}
}

func (b *builder) emitGlyph(g *shirei.GlyphRun, tint shirei.Vec4) {
	px := int(g.Rect.Size[1]*b.scale + 0.5)
	if px < 1 || px > 65535 {
		return
	}
	key := shirei.GlyphKey{FontId: g.FontId, GlyphId: g.GlyphId, Px: uint16(px)}
	bm, ok := shirei.GlyphBitmap(key)
	if !ok || bm.W == 0 || bm.H == 0 {
		return
	}
	penX := (g.Rect.Origin[0] + g.GlyphOffset[0]) * b.scale
	penY := (g.Rect.Origin[1] + g.Rect.Size[1]*0.82 + g.GlyphOffset[1]) * b.scale
	x0 := int(shirei.Roundf32(penX + bm.OffX))
	y0 := int(shirei.Roundf32(penY + bm.OffY))
	dr := image.Rect(x0, y0, x0+bm.W, y0+bm.H)
	// Test bitmap bounds, not the advance box: italic and combining glyphs
	// can paint beyond their nominal cell. The clip already includes the viewport.
	if !dr.Overlaps(b.clip) {
		return
	}

	if len(bm.RGBA) > 0 {
		slot, ok := packColorGlyph(key, bm)
		if !ok {
			gpu.failed = true
			return
		}
		a := b.alpha
		b.appendQuad(Quad{
			X: float32(dr.Min.X), Y: float32(dr.Min.Y),
			W: float32(dr.Dx()), H: float32(dr.Dy()),
			U: slot.u, V: slot.v, UW: slot.uw, VH: slot.vh,
			R: 1, G: 1, B: 1, A: a,
			R2: 1, G2: 1, B2: 1, A2: a,
		}, texColorGlyph, 0)
		return
	}
	if len(bm.Alpha) == 0 {
		return
	}
	slot, ok := packGlyph(key, bm)
	if !ok {
		gpu.failed = true
		return
	}
	b.appendQuad(Quad{
		X: float32(dr.Min.X), Y: float32(dr.Min.Y),
		W: float32(dr.Dx()), H: float32(dr.Dy()),
		U: slot.u, V: slot.v, UW: slot.uw, VH: slot.vh,
		R: tint[0], G: tint[1], B: tint[2], A: tint[3],
		R2: tint[0], G2: tint[1], B2: tint[2], A2: tint[3],
	}, texGlyph, 0)
}

func (b *builder) emitImage(s *shirei.Surface) {
	var iw, ih int
	var ok bool
	shirei.WithImage(s.ImageId, func(imgData *shirei.ImageData) {
		iw, ih = int(imgData.Config.Width), int(imgData.Config.Height)
		if ext := imgData.External; ext != nil {
			if ext.Width > 0 && ext.Height > 0 {
				iw, ih = ext.Width, ext.Height
			}
		}
		if iw == 0 || ih == 0 {
			ib := imgData.RGBA.Bounds()
			iw, ih = ib.Dx(), ib.Dy()
		}
		if iw <= 0 || ih <= 0 {
			return
		}

		drawn := false
		if ext := imgData.External; ext != nil && gpuExternalImage != nil {
			if m, hit := gpu.image[s.ImageId]; hit && m.external && m.gen == imgData.Generation && m.w == iw && m.h == ih {
				drawn = true
			} else if gpuExternalImage(uint32(s.ImageId), ext, iw, ih) {
				gpu.image[s.ImageId] = gpuImg{gen: imgData.Generation, w: iw, h: ih, external: true}
				drawn = true
			}
		}
		if !drawn {
			src := &imgData.RGBA
			if len(src.Pix) == 0 {
				return
			}
			if !ensureImage(s.ImageId, imgData) {
				gpu.failed = true
				return
			}
		}
		ok = true
	})
	if !ok {
		return
	}

	pushedClip := false
	if s.Corners != (shirei.Vec4{}) {
		b.clipStack = append(b.clipStack, clipFrame{
			scissor: b.clip,
			shape:   b.curShape,
			radii:   b.curRadii,
			round:   b.curRound,
		})
		dr := b.devRect(s.Rect)
		b.clip = b.clip.Intersect(dr)
		b.curRound = true
		b.curShape = dr
		b.curRadii = b.deviceRadii(dr, s.Corners)
		b.clipGen++
		pushedClip = true
	}
	if pushedClip {
		defer func() {
			prev := b.clipStack[len(b.clipStack)-1]
			b.clipStack = b.clipStack[:len(b.clipStack)-1]
			b.clip = prev.scissor
			b.curRound = prev.round
			b.curShape = prev.shape
			b.curRadii = prev.radii
			b.clipGen++
		}()
	}

	a := b.alpha
	if s.ImageSlice != (shirei.Vec4{}) {
		var cells [9]shirei.ImageSliceCell
		n := shirei.ResolveImage9Slice(s, iw, ih, b.scale, image.Point{}, &cells)
		fiw, fih := float32(iw), float32(ih)
		for i := 0; i < n; i++ {
			cell := cells[i]
			u0, u1 := float32(cell.Src.Min.X)/fiw, float32(cell.Src.Max.X)/fiw
			v0, v1 := float32(cell.Src.Min.Y)/fih, float32(cell.Src.Max.Y)/fih
			// Inset stretched middle segment UVs by half a texel to prevent
			// linear-sampler bleed across corner seams.
			if cell.Col == 1 {
				if cell.Src.Dx() == 1 {
					mid := (float32(cell.Src.Min.X) + 0.5) / fiw
					u0, u1 = mid, mid
				} else if cell.Src.Dx() > 1 {
					u0 += 0.5 / fiw
					u1 -= 0.5 / fiw
				}
			}
			if cell.Row == 1 {
				if cell.Src.Dy() == 1 {
					mid := (float32(cell.Src.Min.Y) + 0.5) / fih
					v0, v1 = mid, mid
				} else if cell.Src.Dy() > 1 {
					v0 += 0.5 / fih
					v1 -= 0.5 / fih
				}
			}
			b.appendQuad(Quad{
				X: float32(cell.Dst.Min.X), Y: float32(cell.Dst.Min.Y),
				W: float32(cell.Dst.Dx()), H: float32(cell.Dst.Dy()),
				U: u0, V: v0, UW: u1 - u0, VH: v1 - v0,
				R: 1, G: 1, B: 1, A: a,
				R2: 1, G2: 1, B2: 1, A2: a,
			}, texImage, int32(s.ImageId))
		}
		return
	}

	dst, srcUV := shirei.ResolveImagePlacement(s, iw, ih)
	if dst.Size[0] <= 0 || dst.Size[1] <= 0 {
		return
	}
	x0 := int(shirei.Roundf32(dst.Origin[0] * b.scale))
	y0 := int(shirei.Roundf32(dst.Origin[1] * b.scale))
	dw := int(shirei.Roundf32(dst.Size[0] * b.scale))
	dh := int(shirei.Roundf32(dst.Size[1] * b.scale))
	if dw <= 0 || dh <= 0 {
		return
	}
	fullUV := srcUV.Origin == (shirei.Vec2{}) && srcUV.Size == (shirei.Vec2{1, 1})
	// Pre-scaled ImageScale stamps may land 1px off; snap to the bitmap.
	// Shadows size the quad from the card rect, not the stamp pixels.
	if s.ImageFit == shirei.ImageFitAuto && s.ImageScale && fullUV && absInt(dw-iw) <= 1 && absInt(dh-ih) <= 1 {
		dw, dh = iw, ih
	}
	b.appendQuad(Quad{
		X: float32(x0), Y: float32(y0),
		W: float32(dw), H: float32(dh),
		U: srcUV.Origin[0], V: srcUV.Origin[1], UW: srcUV.Size[0], VH: srcUV.Size[1],
		R: 1, G: 1, B: 1, A: a,
		R2: 1, G2: 1, B2: 1, A2: a,
	}, texImage, int32(s.ImageId))
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func (b *builder) emitBorder(s *shirei.Surface) {
	c := shirei.HSLAColor(s.Color1)
	if c.A == 0 {
		return
	}
	st, sr, sb, sl := shirei.BorderResolveWidths(s, b.scale)
	if st == 0 && sr == 0 && sb == 0 && sl == 0 {
		return
	}
	dr := b.devRect(s.Rect)
	ox0, oy0, ox1, oy1 := dr.Min.X, dr.Min.Y, dr.Max.X, dr.Max.Y
	if ox1 <= ox0 || oy1 <= oy0 {
		return
	}

	var tl, tr, br, bl int
	if s.Corners != (shirei.Vec4{}) {
		maxr := float32(min(ox1-ox0, oy1-oy0)) / 2
		rd := func(v float32) int {
			d := int(v*b.scale + 0.5)
			if float32(d) > maxr {
				d = int(maxr)
			}
			if d < 0 {
				d = 0
			}
			return d
		}
		tl, tr, br, bl = rd(s.Corners[0]), rd(s.Corners[1]), rd(s.Corners[2]), rd(s.Corners[3])
	}

	if s.BorderStyle == shirei.BorderDashed {
		a := float32(c.A) / 255 * b.alpha
		if a == 0 {
			return
		}
		cr, cg, cb := float32(c.R)/255, float32(c.G)/255, float32(c.B)/255
		shirei.EmitDashedBorder(dr, tl, tr, br, bl, st, sr, sb, sl,
			func(rect image.Rectangle) {
				b.appendFillRectSolid(rect, c)
			},
			func(spec shirei.DashCornerSpec) {
				if spec.Box.Empty() {
					return
				}
				b.appendQuad(Quad{
					X: float32(spec.Box.Min.X), Y: float32(spec.Box.Min.Y),
					W: float32(spec.Box.Dx()), H: float32(spec.Box.Dy()),
					U: spec.U, V: spec.V, UW: spec.UW, VH: spec.VH,
					R: cr, G: cg, B: cb, A: a,
					R2: spec.Rad, G2: spec.SH, B2: spec.SV, A2: spec.StartPhase,
					P0: spec.DashLen, P1: spec.GapLen, P2: spec.SignedRMid, P3: 0,
				}, texDashCorner, 0)
			},
		)
		return
	}

	if s.BorderStyle == shirei.BorderDotted {
		shirei.EmitDottedBorder(dr, tl, tr, br, bl, st, sr, sb, sl,
			func(box image.Rectangle, d int) {
				slot, ok := packCircle(d)
				if !ok {
					gpu.failed = true
					return
				}
				b.appendCoverageGrad(box, slot, false, false, c, c, gradSpec{})
			},
		)
		return
	}

	// Solid borders: square case.
	if tl == 0 && tr == 0 && br == 0 && bl == 0 {
		if s.Stroke4 == (shirei.Vec4{}) {
			si := st
			ix0, iy0 := ox0+si, oy0+si
			ix1, iy1 := ox1-si, oy1-si
			if ix1 <= ix0 || iy1 <= iy0 {
				b.appendFillRectSolid(dr, c)
				return
			}
			b.appendFillRectSolid(image.Rect(ox0, oy0, ox1, iy0), c)
			b.appendFillRectSolid(image.Rect(ox0, iy1, ox1, oy1), c)
			b.appendFillRectSolid(image.Rect(ox0, iy0, ix0, iy1), c)
			b.appendFillRectSolid(image.Rect(ix1, iy0, ox1, iy1), c)
			return
		}
		topY1 := min(oy1, oy0+st)
		botY0 := max(topY1, oy1-sb)
		leftX1 := min(ox1, ox0+sl)
		rightX0 := max(leftX1, ox1-sr)
		if st > 0 {
			b.appendFillRectSolid(image.Rect(ox0, oy0, ox1, topY1), c)
		}
		if sb > 0 {
			b.appendFillRectSolid(image.Rect(ox0, botY0, ox1, oy1), c)
		}
		if sl > 0 {
			b.appendFillRectSolid(image.Rect(ox0, topY1, leftX1, botY0), c)
		}
		if sr > 0 {
			b.appendFillRectSolid(image.Rect(rightX0, topY1, ox1, botY0), c)
		}
		return
	}

	// Solid borders: rounded case (uniform or per-side).
	tlcx, tlcy := ox0+tl, oy0+tl
	trcx, trcy := ox1-tr, oy0+tr
	brcx, brcy := ox1-br, oy1-br
	blcx, blcy := ox0+bl, oy1-bl

	topY1 := min(oy1, oy0+st)
	botY0 := max(topY1, oy1-sb)
	leftX1 := min(ox1, ox0+sl)
	rightX0 := max(leftX1, ox1-sr)

	leftY0, leftY1 := tlcy, blcy
	if tl == 0 {
		leftY0 = topY1
	}
	if bl == 0 {
		leftY1 = botY0
	}
	rightY0, rightY1 := trcy, brcy
	if tr == 0 {
		rightY0 = topY1
	}
	if br == 0 {
		rightY1 = botY0
	}

	if st > 0 && trcx > tlcx {
		b.appendFillRectSolid(image.Rect(tlcx, oy0, trcx, topY1), c)
	}
	if sb > 0 && brcx > blcx {
		b.appendFillRectSolid(image.Rect(blcx, botY0, brcx, oy1), c)
	}
	if sl > 0 && leftY1 > leftY0 {
		b.appendFillRectSolid(image.Rect(ox0, leftY0, leftX1, leftY1), c)
	}
	if sr > 0 && rightY1 > rightY0 {
		b.appendFillRectSolid(image.Rect(rightX0, rightY0, ox1, rightY1), c)
	}

	ring := func(cx, cy, rad, sH, sV int, fh, fv bool) {
		if rad <= 0 || (sH <= 0 && sV <= 0) {
			return
		}
		slot, ok := packCorner(rad, sH, sV)
		if !ok {
			gpu.failed = true
			return
		}
		n := slot.w
		var box image.Rectangle
		switch {
		case !fh && !fv:
			box = image.Rect(cx-n, cy-n, cx, cy)
		case fh && !fv:
			box = image.Rect(cx, cy-n, cx+n, cy)
		case fh && fv:
			box = image.Rect(cx, cy, cx+n, cy+n)
		default:
			box = image.Rect(cx-n, cy, cx, cy+n)
		}
		b.appendCoverageGrad(box, slot, fh, fv, c, c, gradSpec{})
	}
	ring(tlcx, tlcy, tl, sl, st, false, false)
	ring(trcx, trcy, tr, sr, st, true, false)
	ring(brcx, brcy, br, sr, sb, true, true)
	ring(blcx, blcy, bl, sl, sb, false, true)
}

func (b *builder) decompose(dr image.Rectangle, corners shirei.Vec4) (ni, nc int) {
	maxr := float32(min(dr.Dx(), dr.Dy())) / 2
	rd := func(v float32) int {
		d := int(v*b.scale + 0.5)
		if float32(d) > maxr {
			d = int(maxr)
		}
		if d < 0 {
			d = 0
		}
		return d
	}
	tl, tr, br, bl := rd(corners[0]), rd(corners[1]), rd(corners[2]), rd(corners[3])
	x0, y0, x1, y1 := dr.Min.X, dr.Min.Y, dr.Max.X, dr.Max.Y
	add := func(xA, yA, xB, yB int) {
		if xB > xA && yB > yA {
			b.interiorBuf[ni] = image.Rect(xA, yA, xB, yB)
			ni++
		}
	}
	yTop := y0 + max(tl, tr)
	yBot := y1 - max(bl, br)
	add(x0, yTop, x1, yBot)
	mt := min(tl, tr)
	add(x0+tl, y0, x1-tr, y0+mt)
	if tl > tr {
		add(x0+tl, y0+mt, x1, yTop)
	} else if tr > tl {
		add(x0, y0+mt, x1-tr, yTop)
	}
	mb := min(bl, br)
	add(x0+bl, y1-mb, x1-br, y1)
	if bl > br {
		add(x0+bl, yBot, x1, y1-mb)
	} else if br > bl {
		add(x0, yBot, x1-br, y1-mb)
	}
	addCorner := func(rect image.Rectangle, rad int, fh, fv bool) {
		if rad > 0 {
			b.cornerBuf[nc] = cornerPlace{rect, rad, fh, fv}
			nc++
		}
	}
	addCorner(image.Rect(x0, y0, x0+tl, y0+tl), tl, false, false)
	addCorner(image.Rect(x1-tr, y0, x1, y0+tr), tr, true, false)
	addCorner(image.Rect(x1-br, y1-br, x1, y1), br, true, true)
	addCorner(image.Rect(x0, y1-bl, x0+bl, y1), bl, false, true)
	return ni, nc
}

func (b *builder) appendCorner(cp *cornerPlace, c1, c2 color.NRGBA, gs gradSpec, sH, sV int) {
	slot, ok := packCorner(cp.rad, sH, sV)
	if !ok {
		gpu.failed = true
		return
	}
	b.appendCoverageGrad(cp.rect, slot, cp.flipH, cp.flipV, c1, c2, gs)
}

func (b *builder) appendCoverageGrad(box image.Rectangle, slot atlasSlot, fh, fv bool, c1, c2 color.NRGBA, gs gradSpec) {
	if box.Empty() {
		return
	}
	u, v, uw, vh := flipUV(slot, fh, fv)
	a := b.alpha
	p0, p1, p2, p3 := gs.paramFor(box)
	q := Quad{
		X: float32(box.Min.X), Y: float32(box.Min.Y),
		W: float32(box.Dx()), H: float32(box.Dy()),
		U: u, V: v, UW: uw, VH: vh,
		R: float32(c1.R) / 255, G: float32(c1.G) / 255, B: float32(c1.B) / 255, A: float32(c1.A) / 255 * a,
		R2: float32(c2.R) / 255, G2: float32(c2.G) / 255, B2: float32(c2.B) / 255, A2: float32(c2.A) / 255 * a,
		P0: p0, P1: p1, P2: p2, P3: p3,
	}
	if q.A == 0 && q.A2 == 0 {
		return
	}
	kind := texGlyph
	if gs.active && gs.isRadial {
		kind = texGlyphRadial
	}
	b.appendQuad(q, kind, 0)
}

func (b *builder) appendFillRectSolid(dr image.Rectangle, c color.NRGBA) {
	b.appendFillRectGrad(dr, c, c, gradSpec{})
}

func (b *builder) appendFillRectGrad(dr image.Rectangle, c1, c2 color.NRGBA, gs gradSpec) {
	if dr.Empty() {
		return
	}
	a := b.alpha
	p0, p1, p2, p3 := gs.paramFor(dr)
	q := Quad{
		X: float32(dr.Min.X), Y: float32(dr.Min.Y),
		W: float32(dr.Dx()), H: float32(dr.Dy()),
		R: float32(c1.R) / 255, G: float32(c1.G) / 255, B: float32(c1.B) / 255, A: float32(c1.A) / 255 * a,
		R2: float32(c2.R) / 255, G2: float32(c2.G) / 255, B2: float32(c2.B) / 255, A2: float32(c2.A) / 255 * a,
		P0: p0, P1: p1, P2: p2, P3: p3,
	}
	if q.A == 0 && q.A2 == 0 {
		return
	}
	kind := texFill
	if gs.active && gs.isRadial {
		kind = texFillRadial
	}
	b.appendQuad(q, kind, 0)
}

func (b *builder) deviceRadii(shape image.Rectangle, corners shirei.Vec4) [4]float32 {
	maxr := float32(min(shape.Dx(), shape.Dy())) / 2
	rd := func(v float32) float32 {
		d := float32(int(v*b.scale + 0.5))
		if d > maxr {
			d = maxr
		}
		if d < 0 {
			d = 0
		}
		return d
	}
	return [4]float32{rd(corners[0]), rd(corners[1]), rd(corners[2]), rd(corners[3])}
}

func (b *builder) gatherClips() (n int32, rects, rads [4][4]float32) {
	add := func(round bool, shape image.Rectangle, radii [4]float32) {
		if !round || n >= 4 || shape.Empty() {
			return
		}
		rects[n] = [4]float32{float32(shape.Min.X), float32(shape.Min.Y), float32(shape.Dx()), float32(shape.Dy())}
		rads[n] = radii
		n++
	}
	for i := range b.clipStack {
		f := b.clipStack[i]
		add(f.round, f.shape, f.radii)
	}
	add(b.curRound, b.curShape, b.curRadii)
	return
}

func (b *builder) appendQuad(q Quad, kind, key int32) {
	sc := b.clip.Intersect(b.viewport)
	if sc.Empty() {
		return
	}
	n := int32(len(b.quads))
	cx, cy := int32(sc.Min.X), int32(sc.Min.Y)
	cw, ch := int32(sc.Dx()), int32(sc.Dy())
	if len(b.batches) > 0 {
		last := &b.batches[len(b.batches)-1]
		if last.ClipX == cx && last.ClipY == cy && last.ClipW == cw && last.ClipH == ch &&
			last.TexKind == kind && last.TexKey == key && last.ClipGen == b.clipGen {
			b.quads = append(b.quads, q)
			last.Count++
			return
		}
	}
	cn, rects, rads := b.gatherClips()
	b.quads = append(b.quads, q)
	b.batches = append(b.batches, Batch{
		First: n, Count: 1,
		ClipX: cx, ClipY: cy, ClipW: cw, ClipH: ch,
		TexKind: kind, TexKey: key,
		ClipN: cn, ClipGen: b.clipGen,
		ClipRect: rects, ClipRad: rads,
	})
}
