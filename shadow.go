package shirei

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"github.com/anthonynsimon/bild/blur"
	"golang.org/x/image/vector"
)

// ShadowMapKey is the cache key for a generated blur shadow. It is comparable
// so it can sit in the shared imageKeys map alongside string path/app keys
// (map[any] keeps the types distinct — no collision with paths).
type ShadowMapKey struct {
	w, h           int
	c0, c1, c2, c3 uint8
	r              uint8
	a              uint8
	cr, cg, cb     uint8
	ox, oy         int16 // quantized logical offset; 0 for outer shadows (applied via shRect.Origin)
	inset          bool
}

func resolvedShadowColor(sh Shadow) (color.NRGBA, bool) {
	if sh.Color == (Vec4{}) {
		if sh.Alpha <= 0 {
			return color.NRGBA{}, false
		}
		a := uint8(clamp01(sh.Alpha) * 0xff)
		if a == 0 {
			return color.NRGBA{}, false
		}
		return color.NRGBA{R: 0, G: 0, B: 0, A: a}, true
	}
	effA := sh.Alpha
	if effA <= 0 {
		effA = sh.Color[3]
	} else if sh.Color[3] > 0 && sh.Color[3] < 1 {
		effA *= sh.Color[3]
	}
	if effA <= 0 {
		return color.NRGBA{}, false
	}
	col := HSLAColor(Vec4{sh.Color[0], sh.Color[1], sh.Color[2], clamp01(effA)})
	if col.A == 0 {
		return color.NRGBA{}, false
	}
	return col, true
}

func clampShadowCorners(size Vec2, corners Vec4) Vec4 {
	maxR := max(0, min(size[0], size[1])*0.5)
	for i := range corners {
		if corners[i] < 0 {
			corners[i] = 0
		} else if corners[i] > maxR {
			corners[i] = maxR
		}
	}
	return corners
}

func quantizeOffset16(v float32) int16 {
	q := int(Roundf32(v * 2)) // 0.5pt precision
	if q < -32768 {
		return -32768
	}
	if q > 32767 {
		return 32767
	}
	return int16(q)
}

// returns an image handle via the shared image registry (getOrPutImage).
func _IMBlurShadow(size Vec2, corners Vec4, radius float32, alpha float32) ImageId {
	return _IMBlurShadowSpec(size, corners, Shadow{Blur: radius, Alpha: alpha})
}

func _IMBlurShadowSpec(size Vec2, corners Vec4, sh Shadow) ImageId {
	col, ok := resolvedShadowColor(sh)
	if !ok {
		return 0
	}
	corners = clampShadowCorners(size, corners)
	radius := max(float32(0), sh.Blur)
	params := ShadowMapKey{
		w:     int(Roundf32(size[0])),
		h:     int(Roundf32(size[1])),
		c0:    uint8(min(255, Roundf32(corners[0]))),
		c1:    uint8(min(255, Roundf32(corners[1]))),
		c2:    uint8(min(255, Roundf32(corners[2]))),
		c3:    uint8(min(255, Roundf32(corners[3]))),
		r:     uint8(min(255, radius*10)),
		a:     col.A,
		cr:    col.R,
		cg:    col.G,
		cb:    col.B,
		inset: sh.Inset,
	}
	if sh.Inset {
		params.ox = quantizeOffset16(sh.Offset[0])
		params.oy = quantizeOffset16(sh.Offset[1])
	}
	makeShadow := func() *ImageData {
		if sh.Inset {
			return _GenerateInsetShadow(size, corners, radius, sh.Offset, col)
		}
		return _GenerateBlurShadowColor(size, corners, radius, col)
	}
	id := getOrPutImage(params, makeShadow)
	// Stamp pixel size must match this card. A hit with a different bitmap
	// (recycled ImageId, stale slot) is replaced.
	var wantW, wantH int
	if sh.Inset {
		wantW, wantH = insetShadowStampPx(size)
	} else {
		wantW, wantH = shadowStampPx(size, radius)
	}
	if img := LookupImage(id); img != nil {
		b := img.RGBA.Bounds()
		if b.Dx() == wantW && b.Dy() == wantH {
			return id
		}
	}
	id, old := putImage(params, makeShadow())
	releaseExternalFrame(old)
	touchImage(id)
	return id
}

func shadowStampPx(size Vec2, radius float32) (w, h int) {
	w = int(Roundf32(size[0] + radius*4))
	h = int(Roundf32(size[1] + radius*4))
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return w, h
}

func insetShadowStampPx(size Vec2) (w, h int) {
	w = int(Roundf32(size[0]))
	h = int(Roundf32(size[1]))
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return w, h
}

func traceRoundRect(p *vector.Rasterizer, x, y, w, h float32, corners Vec4) {
	// based on gio/op/clip/shapes.go & https://pomax.github.io/bezierinfo/#circles_cubic
	const q = 4 * (math.Sqrt2 - 1) / 3
	const iq = 1 - q
	nw := corners[0]
	ne := corners[1]
	se := corners[2]
	sw := corners[3]
	e := x + w
	s := y + h
	p.MoveTo(x+nw, y)
	p.LineTo(e-ne, y) // N
	if ne > 0 {
		p.CubeTo(e-ne*iq, y, e, y+ne*iq, e, y+ne) // NE
	}
	p.LineTo(e, s-se) // E
	if se > 0 {
		p.CubeTo(e, s-se*iq, e-se*iq, s, e-se, s) // SE
	}
	p.LineTo(x+sw, s) // S
	if sw > 0 {
		p.CubeTo(x+sw*iq, s, x, s-sw*iq, x, s-sw) // SW
	}
	p.LineTo(x, y+nw) // W
	if nw > 0 {
		p.CubeTo(x, y+nw*iq, x+nw*iq, y, x+nw, y) // NW
	}
	p.ClosePath()
}

func _GenerateBlurShadow(size Vec2, corners Vec4, radius float32, alpha float32) *ImageData {
	return _GenerateBlurShadowColor(size, corners, radius, color.NRGBA{R: 0, G: 0, B: 0, A: uint8(clamp01(alpha) * 0xff)})
}

func _GenerateBlurShadowColor(size Vec2, corners Vec4, radius float32, col color.NRGBA) *ImageData {
	corners = clampShadowCorners(size, corners)
	width, height := shadowStampPx(size, radius)

	rect := image.NewRGBA(image.Rect(0, 0, width, height))
	p := vector.NewRasterizer(width, height)
	p.DrawOp = draw.Over
	traceRoundRect(p, radius*2, radius*2, size[0], size[1], corners)
	p.Draw(rect, rect.Bounds(), image.NewUniform(col), image.Point{})

	img := new(ImageData)
	img.Config.ColorModel = rect.ColorModel()
	img.Config.Width = rect.Rect.Dx()
	img.Config.Height = rect.Rect.Dy()
	img.Generation = nextImageGeneration()

	if radius <= 0 {
		img.RGBA = *rect
	} else {
		img.RGBA = *blur.Gaussian(rect, float64(radius))
	}

	return img
}

func _GenerateInsetShadow(size Vec2, corners Vec4, radius float32, offset Vec2, col color.NRGBA) *ImageData {
	corners = clampShadowCorners(size, corners)
	w, h := insetShadowStampPx(size)
	pad := int(math.Ceil(float64(radius*2+max(Absf32(offset[0]), Absf32(offset[1]))))) + 2
	tw, th := w+2*pad, h+2*pad

	// Rasterize shifted inner hole cutout.
	holeRas := vector.NewRasterizer(tw, th)
	holeRas.DrawOp = draw.Src
	traceRoundRect(holeRas, float32(pad)+offset[0], float32(pad)+offset[1], size[0], size[1], corners)
	hole := image.NewAlpha(image.Rect(0, 0, tw, th))
	holeRas.Draw(hole, hole.Bounds(), image.Opaque, image.Point{})

	// Fill inverted hole with premultiplied shadow color.
	tmp := image.NewRGBA(image.Rect(0, 0, tw, th))
	cR, cG, cB, cA := uint32(col.R), uint32(col.G), uint32(col.B), uint32(col.A)
	for i, hv := range hole.Pix {
		cov := uint32(255 - hv)
		if cov == 0 {
			continue
		}
		effA := cA * cov / 255
		di := i * 4
		tmp.Pix[di+0] = byte(cR * effA / 255)
		tmp.Pix[di+1] = byte(cG * effA / 255)
		tmp.Pix[di+2] = byte(cB * effA / 255)
		tmp.Pix[di+3] = byte(effA)
	}

	if radius > 0 {
		tmp = blur.Gaussian(tmp, float64(radius))
	}

	// Mask cropped [pad:pad+w, pad:pad+h] strictly inside the unshifted rounded rect.
	outerRas := vector.NewRasterizer(w, h)
	outerRas.DrawOp = draw.Src
	traceRoundRect(outerRas, 0, 0, size[0], size[1], corners)
	outerMask := image.NewAlpha(image.Rect(0, 0, w, h))
	outerRas.Draw(outerMask, outerMask.Bounds(), image.Opaque, image.Point{})

	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			m := uint32(outerMask.Pix[y*outerMask.Stride+x])
			if m == 0 {
				continue
			}
			si := tmp.PixOffset(pad+x, pad+y)
			di := out.PixOffset(x, y)
			if m == 255 {
				out.Pix[di+0] = tmp.Pix[si+0]
				out.Pix[di+1] = tmp.Pix[si+1]
				out.Pix[di+2] = tmp.Pix[si+2]
				out.Pix[di+3] = tmp.Pix[si+3]
			} else {
				out.Pix[di+0] = byte(uint32(tmp.Pix[si+0]) * m / 255)
				out.Pix[di+1] = byte(uint32(tmp.Pix[si+1]) * m / 255)
				out.Pix[di+2] = byte(uint32(tmp.Pix[si+2]) * m / 255)
				out.Pix[di+3] = byte(uint32(tmp.Pix[si+3]) * m / 255)
			}
		}
	}

	return &ImageData{
		Config: image.Config{
			ColorModel: out.ColorModel(),
			Width:      w,
			Height:     h,
		},
		RGBA:       *out,
		Generation: nextImageGeneration(),
	}
}
