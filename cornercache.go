package shirei

import (
	"image"
	"math"

	"golang.org/x/image/vector"
)

// Corner-coverage cache (phase 2 of the software renderer). The expensive curved
// work in a rounded rect is at the corners; the interiors and edges are plain
// fills. So we cache the *corner*, not the whole shape: a quarter-disk alpha mask
// keyed by device-px radius (fills) or by radius + stroke (borders). A design
// system uses a handful of radii, so a few cached masks are reused across thousands
// of surfaces — the same hit-rate story as the glyph cache (glyphcache.go), and the
// same idea: cache device-px-keyed coverage, apply color per pixel.
//
// Coverage is cached, not color, so one mask composes with solid fills, gradients,
// and the clip mask alike. The canonical mask is the top-left orientation; the
// other three corners read it flipped (free), so the cache holds one entry per
// radius regardless of which corner uses it.
//
// Single-threaded use only (frame production and painting both run on one thread,
// like the glyph cache). Maps are cleared wholesale past a soft cap so an animated
// corner radius (a new radius per frame) cannot grow them without bound.

const cornerCacheCap = 512

// cornerMask is a cached corner coverage mask plus per-row spans. The spans let the
// blend skip the empty region and straight-fill the fully-covered run, blending
// only the thin antialiased arc (see drawCorner). All coords are canonical
// top-left orientation; callers apply free H/V flips. For every row j (0..dim):
//
//	[nzLo,nzHi)  nonzero coverage (cov > 0)   — outside it, skip
//	[fLo,fHi)    full coverage   (cov == 255) — straight-fill / constant-blend
//
// nzLo/fLo default to dim and nzHi/fHi to 0 for an empty row/run. fLo/fHi is only
// set when the 255 run is contiguous (it always is for a quarter disk or ring); a
// non-contiguous row disables the fast full run for that row (safe fallback).
type cornerMask struct {
	pix        []byte // coverage, stride == dim
	dim        int
	nzLo, nzHi []int16
	fLo, fHi   []int16
}

func newCornerMask(pix []byte, dim int) *cornerMask {
	cm := &cornerMask{
		pix: pix, dim: dim,
		nzLo: make([]int16, dim), nzHi: make([]int16, dim),
		fLo: make([]int16, dim), fHi: make([]int16, dim),
	}
	for j := 0; j < dim; j++ {
		row := pix[j*dim : j*dim+dim]
		lo, hi, flo, fhi, n255 := dim, 0, dim, 0, 0
		for i := 0; i < dim; i++ {
			v := row[i]
			if v == 0 {
				continue
			}
			if i < lo {
				lo = i
			}
			hi = i + 1
			if v == 255 {
				if i < flo {
					flo = i
				}
				fhi = i + 1
				n255++
			}
		}
		if fhi-flo != n255 { // 255 run not contiguous: no fast full run this row
			flo, fhi = dim, 0
		}
		cm.nzLo[j], cm.nzHi[j] = int16(lo), int16(hi)
		cm.fLo[j], cm.fHi[j] = int16(flo), int16(fhi)
	}
	return cm
}

// fillCornerMask returns the cached quarter-disk corner mask for a fill corner of
// the given device-px radius (canonical top-left, dim == rad). nil for rad <= 0.
// CornerFillCoverage is the canonical top-left quarter-disk coverage for a fill
// corner of the given device-px radius. pix is one byte per pixel, stride == dim.
// The other three corners are this stamp flipped. nil if rad <= 0.
func CornerFillCoverage(rad int) (pix []byte, dim int) {
	m := fillCornerMask(rad)
	if m == nil {
		return nil, 0
	}
	return m.pix, m.dim
}

// CornerBorderCoverage is the canonical top-left inside-stroke ring for a border
// corner (outer radius rad, uniform thickness stroke). Same layout as CornerFillCoverage.
func CornerBorderCoverage(rad, stroke int) (pix []byte, dim int) {
	return CornerBorderCoverage2(rad, stroke, stroke)
}

// CornerBorderCoverage2 is the canonical top-left inside-stroke ring for a border
// corner with outer radius rad and adjacent horizontal/vertical thicknesses (sH, sV).
func CornerBorderCoverage2(rad, sH, sV int) (pix []byte, dim int) {
	m := borderCornerMask(rad, sH, sV)
	if m == nil {
		return nil, 0
	}
	return m.pix, m.dim
}

// CircleCoverage is the cached d×d R8 full-circle coverage mask used for dotted borders.
func CircleCoverage(d int) (pix []byte, dim int) {
	m := circleMask(d)
	if m == nil {
		return nil, 0
	}
	return m.pix, m.dim
}

func fillCornerMask(rad int) *cornerMask {
	if rad <= 0 || rad > 65535 {
		return nil
	}
	key := uint16(rad)
	if m, ok := res.fillCornerCache[key]; ok {
		return m
	}
	if len(res.fillCornerCache) >= cornerCacheCap {
		res.fillCornerCache = map[uint16]*cornerMask{}
	}
	m := newCornerMask(quarterEllipseAt(rad, rad, float32(rad), float32(rad), float32(rad), float32(rad)), rad)
	res.fillCornerCache[key] = m
	return m
}

type borderCornerKey struct{ rad, sH, sV uint16 }

// borderCornerMask returns the cached coverage-ring corner mask for an
// inside-stroke border: outer arc radius = rad (flush with the fill corner),
// inner elliptical cutout rx = max(0, rad-sH), ry = max(0, rad-sV). dim == rad;
// nil if the corner is degenerate. When sH >= rad or sV >= rad the ring is a
// solid quarter disk. When sH == sV it shares the same key as uniform borders.
func borderCornerMask(rad, sH, sV int) *cornerMask {
	if rad <= 0 || (sH <= 0 && sV <= 0) || rad > 65535 || sH < 0 || sV < 0 || sH > 65535 || sV > 65535 {
		return nil
	}
	key := borderCornerKey{uint16(rad), uint16(sH), uint16(sV)}
	if m, ok := res.borderCornerCache[key]; ok {
		return m
	}
	if len(res.borderCornerCache) >= cornerCacheCap {
		res.borderCornerCache = map[borderCornerKey]*cornerMask{}
	}
	n := rad
	fn := float32(n)
	ro := float32(rad)
	outer := quarterEllipseAt(n, n, fn, fn, ro, ro) // centered at the box's bottom-right
	ring := outer
	rx := float32(rad - sH)
	ry := float32(rad - sV)
	if rx > 0 && ry > 0 {
		inner := quarterEllipseAt(n, n, fn, fn, rx, ry)
		ring = make([]byte, len(outer))
		for i := range outer {
			if d := int(outer[i]) - int(inner[i]); d > 0 {
				ring[i] = byte(d)
			}
		}
	}
	m := newCornerMask(ring, n)
	res.borderCornerCache[key] = m
	return m
}

func circleMask(d int) *cornerMask {
	if d <= 0 || d > 65535 {
		return nil
	}
	key := uint16(d)
	if m, ok := res.circleMaskCache[key]; ok {
		return m
	}
	if len(res.circleMaskCache) >= cornerCacheCap {
		res.circleMaskCache = map[uint16]*cornerMask{}
	}
	const k = 0.5522847498307936
	r := float32(d) * 0.5
	cx, cy := r, r
	kr := k * r
	ras := vector.NewRasterizer(d, d)
	ras.MoveTo(cx, cy-r)
	ras.CubeTo(cx+kr, cy-r, cx+r, cy-kr, cx+r, cy)
	ras.CubeTo(cx+r, cy+kr, cx+kr, cy+r, cx, cy+r)
	ras.CubeTo(cx-kr, cy+r, cx-r, cy+kr, cx-r, cy)
	ras.CubeTo(cx-r, cy-kr, cx-kr, cy-r, cx, cy-r)
	ras.ClosePath()
	dst := image.NewAlpha(image.Rect(0, 0, d, d))
	ras.Draw(dst, dst.Bounds(), image.Opaque, image.Point{})
	m := newCornerMask(dst.Pix, d)
	res.circleMaskCache[key] = m
	return m
}

// quarterEllipseAt rasterizes a quarter ellipse with semi-axes (rx, ry) centered
// at (cx, cy), covering the top-left quadrant (x <= cx, y <= cy), into a w×h
// alpha buffer (stride == w). Its two straight sides (x=cx and y=cy) are full
// coverage so the mask blends seamlessly into adjacent straight bands; the arc
// is antialiased. Used for fill corners (rx == ry == rad) and per-side border rings.
func quarterEllipseAt(w, h int, cx, cy, rx, ry float32) []byte {
	if w <= 0 || h <= 0 || rx <= 0 || ry <= 0 {
		return nil
	}
	const k = 0.5522847498307936 // 4/3 * (sqrt(2)-1): cubic approx of a quarter ellipse
	ras := vector.NewRasterizer(w, h)
	ras.MoveTo(cx, cy-ry)
	ras.LineTo(cx, cy)
	ras.LineTo(cx-rx, cy)
	ras.CubeTo(cx-rx, cy-k*ry, cx-k*rx, cy-ry, cx, cy-ry) // arc back to start
	ras.ClosePath()
	dst := image.NewAlpha(image.Rect(0, 0, w, h))
	ras.Draw(dst, dst.Bounds(), image.Opaque, image.Point{})
	return dst.Pix
}

// BorderResolveWidths converts a Surface's border width specification into
// device-pixel side thicknesses (top, right, bottom, left). Shared by
// SoftRenderer and gpurender.
func BorderResolveWidths(s *Surface, scale float32) (st, sr, sb, sl int) {
	if s.Stroke4 == (Vec4{}) {
		if s.Stroke <= 0 {
			return 0, 0, 0, 0
		}
		si := max(1, int(s.Stroke*scale+0.5))
		return si, si, si, si
	}
	side := func(v float32) int {
		if v <= 0 {
			return 0
		}
		return max(1, int(v*scale+0.5))
	}
	return side(s.Stroke4[0]), side(s.Stroke4[1]), side(s.Stroke4[2]), side(s.Stroke4[3])
}

// DashCornerSpec describes one rounded corner arc for dashed border rendering
// (shared by SoftRenderer.drawDashedCorner and gpurender texDashCorner mode 8).
type DashCornerSpec struct {
	Box        image.Rectangle
	U, V       float32 // canonical corner-center coords at top-left of Box
	UW, VH     float32 // delta across Box
	Rad        float32
	SH, SV     float32 // adjacent horizontal / vertical thicknesses
	StartPhase float32
	DashLen    float32
	GapLen     float32
	SignedRMid float32 // >0 for TL/BR (atan2(py, px)), <0 for TR/BL (atan2(px, py))
}

// EmitDashedBorder decomposes a dashed border (square or rounded, uniform or
// per-side) into axis-aligned dash rectangles and (for rounded corners) analytic
// DashCornerSpec corner arcs. Shared by SoftRenderer and gpurender for exact parity.
func EmitDashedBorder(
	dr image.Rectangle,
	tl, tr, br, bl int,
	st, sr, sb, sl int,
	emitRect func(image.Rectangle),
	emitCorner func(DashCornerSpec),
) {
	ox0, oy0, ox1, oy1 := dr.Min.X, dr.Min.Y, dr.Max.X, dr.Max.Y
	if ox1 <= ox0 || oy1 <= oy0 {
		return
	}
	pStroke := max(max(st, sr), max(sb, sl))
	if pStroke <= 0 {
		return
	}
	dashTarget := max(float32(2), float32(3*pStroke))
	gapTarget := max(float32(2), float32(2*pStroke))

	// Square case: symmetric dashes anchored at corners, disjoint edge bands.
	if tl == 0 && tr == 0 && br == 0 && bl == 0 {
		topY1 := min(oy1, oy0+st)
		botY0 := max(topY1, oy1-sb)
		leftX1 := min(ox1, ox0+sl)
		rightX0 := max(leftX1, ox1-sr)

		emitSymH := func(x0, x1, y0, y1 int) {
			L := float32(x1 - x0)
			if L <= 0 || y1 <= y0 {
				return
			}
			if L <= dashTarget {
				emitRect(image.Rect(x0, y0, x1, y1))
				return
			}
			n := max(1, int(Roundf32((L-dashTarget)/(dashTarget+gapTarget))))
			sc := L / (float32(n+1)*dashTarget + float32(n)*gapTarget)
			dash, gap := dashTarget*sc, gapTarget*sc
			step := dash + gap
			for k := 0; k <= n; k++ {
				a := x0 + int(Roundf32(float32(k)*step))
				b := x0 + int(Roundf32(float32(k)*step+dash))
				if a < x0 {
					a = x0
				}
				if b > x1 {
					b = x1
				}
				if b > a {
					emitRect(image.Rect(a, y0, b, y1))
				}
			}
		}
		emitSymV := func(y0, y1, x0, x1 int) {
			L := float32(y1 - y0)
			if L <= 0 || x1 <= x0 {
				return
			}
			if L <= dashTarget {
				emitRect(image.Rect(x0, y0, x1, y1))
				return
			}
			n := max(1, int(Roundf32((L-dashTarget)/(dashTarget+gapTarget))))
			sc := L / (float32(n+1)*dashTarget + float32(n)*gapTarget)
			dash, gap := dashTarget*sc, gapTarget*sc
			step := dash + gap
			for k := 0; k <= n; k++ {
				a := y0 + int(Roundf32(float32(k)*step))
				b := y0 + int(Roundf32(float32(k)*step+dash))
				if a < y0 {
					a = y0
				}
				if b > y1 {
					b = y1
				}
				if b > a {
					emitRect(image.Rect(x0, a, x1, b))
				}
			}
		}

		if st > 0 {
			emitSymH(ox0, ox1, oy0, topY1)
		}
		if sb > 0 {
			emitSymH(ox0, ox1, botY0, oy1)
		}
		if sl > 0 {
			emitSymV(topY1, botY0, ox0, leftX1)
		}
		if sr > 0 {
			emitSymV(topY1, botY0, rightX0, ox1)
		}
		return
	}

	// Rounded case: continuous closed perimeter loop clockwise from TL->TR.
	tlcx, tlcy := ox0+tl, oy0+tl
	trcx, trcy := ox1-tr, oy0+tr
	brcx, brcy := ox1-br, oy1-br
	blcx, blcy := ox0+bl, oy1-bl

	leftY0, leftY1 := tlcy, blcy
	if tl == 0 {
		leftY0 = min(oy1, oy0+st)
	}
	if bl == 0 {
		leftY1 = max(leftY0, oy1-sb)
	}
	rightY0, rightY1 := trcy, brcy
	if tr == 0 {
		rightY0 = min(oy1, oy0+st)
	}
	if br == 0 {
		rightY1 = max(rightY0, oy1-sb)
	}

	cornerRMid := func(rad, sH, sV int) float32 {
		if rad <= 0 {
			return 0
		}
		r := float32(rad) - 0.25*float32(sH+sV)
		if r < 0.5 {
			r = 0.5
		}
		return r
	}

	lenT := float32(max(0, trcx-tlcx))
	rTR := cornerRMid(tr, sr, st)
	arcTR := float32(math.Pi*0.5) * rTR
	lenR := float32(max(0, rightY1-rightY0))
	rBR := cornerRMid(br, sr, sb)
	arcBR := float32(math.Pi*0.5) * rBR
	lenB := float32(max(0, brcx-blcx))
	rBL := cornerRMid(bl, sl, sb)
	arcBL := float32(math.Pi*0.5) * rBL
	lenL := float32(max(0, leftY1-leftY0))
	rTL := cornerRMid(tl, sl, st)
	arcTL := float32(math.Pi*0.5) * rTL

	totalPerim := lenT + arcTR + lenR + arcBR + lenB + arcBL + lenL + arcTL
	if totalPerim <= 0 {
		return
	}
	nPeriods := max(1, int(Roundf32(totalPerim/(dashTarget+gapTarget))))
	period := totalPerim / float32(nPeriods)
	dashLen := period * (dashTarget / (dashTarget + gapTarget))
	gapLen := period - dashLen

	emitStraight := func(phase, segLen float32, makeRect func(d0, d1 float32) image.Rectangle) {
		if segLen <= 0 {
			return
		}
		kStart := int(math.Floor(float64(phase / period)))
		if kStart < 0 {
			kStart = 0
		}
		for k := kStart; ; k++ {
			a := float32(k) * period
			if a >= phase+segLen {
				break
			}
			b := a + dashLen
			d0 := max(float32(0), a-phase)
			d1 := min(segLen, b-phase)
			if d1 > d0 {
				if r := makeRect(d0, d1); !r.Empty() {
					emitRect(r)
				}
			}
		}
	}

	phase := float32(0)

	// 1. Top straight (left -> right)
	if st > 0 && lenT > 0 {
		y1 := min(oy1, oy0+st)
		emitStraight(phase, lenT, func(d0, d1 float32) image.Rectangle {
			return image.Rect(tlcx+int(Roundf32(d0)), oy0, tlcx+int(Roundf32(d1)), y1)
		})
	}
	phase += lenT

	// 2. TR corner (top -> right, atan2(px, py) => signedRMid = -rTR)
	if tr > 0 && (sr > 0 || st > 0) {
		f := float32(tr)
		emitCorner(DashCornerSpec{
			Box: image.Rect(trcx, oy0, ox1, trcy),
			U: 0, V: f, UW: f, VH: -f,
			Rad: f, SH: float32(sr), SV: float32(st),
			StartPhase: phase, DashLen: dashLen, GapLen: gapLen, SignedRMid: -rTR,
		})
	}
	phase += arcTR

	// 3. Right straight (top -> bottom)
	if sr > 0 && lenR > 0 {
		x0 := max(ox0, ox1-sr)
		emitStraight(phase, lenR, func(d0, d1 float32) image.Rectangle {
			return image.Rect(x0, rightY0+int(Roundf32(d0)), ox1, rightY0+int(Roundf32(d1)))
		})
	}
	phase += lenR

	// 4. BR corner (right -> bottom, atan2(py, px) => signedRMid = +rBR)
	if br > 0 && (sr > 0 || sb > 0) {
		f := float32(br)
		emitCorner(DashCornerSpec{
			Box: image.Rect(brcx, brcy, ox1, oy1),
			U: 0, V: 0, UW: f, VH: f,
			Rad: f, SH: float32(sr), SV: float32(sb),
			StartPhase: phase, DashLen: dashLen, GapLen: gapLen, SignedRMid: rBR,
		})
	}
	phase += arcBR

	// 5. Bottom straight (right -> left)
	if sb > 0 && lenB > 0 {
		y0 := max(oy0, oy1-sb)
		emitStraight(phase, lenB, func(d0, d1 float32) image.Rectangle {
			return image.Rect(brcx-int(Roundf32(d1)), y0, brcx-int(Roundf32(d0)), oy1)
		})
	}
	phase += lenB

	// 6. BL corner (bottom -> left, atan2(px, py) => signedRMid = -rBL)
	if bl > 0 && (sl > 0 || sb > 0) {
		f := float32(bl)
		emitCorner(DashCornerSpec{
			Box: image.Rect(ox0, blcy, blcx, oy1),
			U: f, V: 0, UW: -f, VH: f,
			Rad: f, SH: float32(sl), SV: float32(sb),
			StartPhase: phase, DashLen: dashLen, GapLen: gapLen, SignedRMid: -rBL,
		})
	}
	phase += arcBL

	// 7. Left straight (bottom -> top)
	if sl > 0 && lenL > 0 {
		x1 := min(ox1, ox0+sl)
		emitStraight(phase, lenL, func(d0, d1 float32) image.Rectangle {
			return image.Rect(ox0, leftY1-int(Roundf32(d1)), x1, leftY1-int(Roundf32(d0)))
		})
	}
	phase += lenL

	// 8. TL corner (left -> top, atan2(py, px) => signedRMid = +rTL)
	if tl > 0 && (sl > 0 || st > 0) {
		f := float32(tl)
		emitCorner(DashCornerSpec{
			Box: image.Rect(ox0, oy0, tlcx, tlcy),
			U: f, V: f, UW: -f, VH: -f,
			Rad: f, SH: float32(sl), SV: float32(st),
			StartPhase: phase, DashLen: dashLen, GapLen: gapLen, SignedRMid: rTL,
		})
	}
}

// EmitDottedBorder places evenly spaced circular dot boxes (diameter d) along
// active border edges and rounded corners. Shared by SoftRenderer and gpurender.
func EmitDottedBorder(
	dr image.Rectangle,
	tl, tr, br, bl int,
	st, sr, sb, sl int,
	emitDot func(box image.Rectangle, d int),
) {
	ox0, oy0, ox1, oy1 := dr.Min.X, dr.Min.Y, dr.Max.X, dr.Max.Y
	if ox1 <= ox0 || oy1 <= oy0 {
		return
	}
	pStroke := max(max(st, sr), max(sb, sl))
	if pStroke <= 0 {
		return
	}
	placeDot := func(cx, cy float32, d int) {
		if d <= 0 {
			return
		}
		x0 := int(Roundf32(cx - float32(d)*0.5))
		y0 := int(Roundf32(cy - float32(d)*0.5))
		emitDot(image.Rect(x0, y0, x0+d, y0+d), d)
	}

	// Square case: anchor dots cleanly at corners without duplicating corner dots.
	if tl == 0 && tr == 0 && br == 0 && bl == 0 {
		if st > 0 {
			d := st
			fd := float32(d)
			xA, xB := float32(ox0)+fd*0.5, float32(ox1)-fd*0.5
			cy := float32(oy0) + fd*0.5
			if xB <= xA {
				placeDot((xA+xB)*0.5, cy, d)
			} else {
				L := xB - xA
				n := max(1, int(Roundf32(L/(2*fd))))
				step := L / float32(n)
				for k := 0; k <= n; k++ {
					placeDot(xA+float32(k)*step, cy, d)
				}
			}
		}
		if sb > 0 {
			d := sb
			fd := float32(d)
			xA, xB := float32(ox0)+fd*0.5, float32(ox1)-fd*0.5
			cy := float32(oy1) - fd*0.5
			if xB <= xA {
				placeDot((xA+xB)*0.5, cy, d)
			} else {
				L := xB - xA
				n := max(1, int(Roundf32(L/(2*fd))))
				step := L / float32(n)
				for k := 0; k <= n; k++ {
					placeDot(xA+float32(k)*step, cy, d)
				}
			}
		}
		if sl > 0 {
			d := sl
			fd := float32(d)
			yA, yB := float32(oy0)+fd*0.5, float32(oy1)-fd*0.5
			cx := float32(ox0) + fd*0.5
			if yB > yA {
				L := yB - yA
				n := max(1, int(Roundf32(L/(2*fd))))
				step := L / float32(n)
				k0, k1 := 0, n
				if st > 0 {
					k0 = 1
				}
				if sb > 0 {
					k1 = n - 1
				}
				for k := k0; k <= k1; k++ {
					placeDot(cx, yA+float32(k)*step, d)
				}
			} else if st == 0 && sb == 0 {
				placeDot(cx, (yA+yB)*0.5, d)
			}
		}
		if sr > 0 {
			d := sr
			fd := float32(d)
			yA, yB := float32(oy0)+fd*0.5, float32(oy1)-fd*0.5
			cx := float32(ox1) - fd*0.5
			if yB > yA {
				L := yB - yA
				n := max(1, int(Roundf32(L/(2*fd))))
				step := L / float32(n)
				k0, k1 := 0, n
				if st > 0 {
					k0 = 1
				}
				if sb > 0 {
					k1 = n - 1
				}
				for k := k0; k <= k1; k++ {
					placeDot(cx, yA+float32(k)*step, d)
				}
			} else if st == 0 && sb == 0 {
				placeDot(cx, (yA+yB)*0.5, d)
			}
		}
		return
	}

	// Rounded case: sample closed centerline perimeter evenly.
	tlcx, tlcy := float32(ox0+tl), float32(oy0+tl)
	trcx, trcy := float32(ox1-tr), float32(oy0+tr)
	brcx, brcy := float32(ox1-br), float32(oy1-br)
	blcx, blcy := float32(ox0+bl), float32(oy1-bl)

	arcRadii := func(rad, sH, sV int) (rx, ry, arcLen float32) {
		if rad <= 0 {
			return 0, 0, 0
		}
		rx = max(float32(0.5), float32(rad)-float32(sH)*0.5)
		ry = max(float32(0.5), float32(rad)-float32(sV)*0.5)
		arcLen = float32(math.Pi*0.25) * (rx + ry)
		return
	}

	lenT := max(float32(0), trcx-tlcx)
	rxTR, ryTR, arcTR := arcRadii(tr, sr, st)
	lenR := max(float32(0), brcy-trcy)
	rxBR, ryBR, arcBR := arcRadii(br, sr, sb)
	lenB := max(float32(0), brcx-blcx)
	rxBL, ryBL, arcBL := arcRadii(bl, sl, sb)
	lenL := max(float32(0), blcy-tlcy)
	rxTL, ryTL, arcTL := arcRadii(tl, sl, st)

	totalPerim := lenT + arcTR + lenR + arcBR + lenB + arcBL + lenL + arcTL
	if totalPerim <= 0 {
		return
	}
	nDots := max(1, int(Roundf32(totalPerim/float32(2*pStroke))))
	step := totalPerim / float32(nDots)

	for k := 0; k < nDots; k++ {
		dist := float32(k) * step
		if dist < lenT {
			if st > 0 {
				placeDot(tlcx+dist, float32(oy0)+float32(st)*0.5, st)
			}
			continue
		}
		dist -= lenT
		if dist < arcTR {
			if tr > 0 && (st > 0 || sr > 0) {
				u := dist / arcTR
				th := float64(u) * (math.Pi * 0.5)
				d := int(Roundf32(float32(st) + (float32(sr)-float32(st))*u))
				placeDot(trcx+rxTR*float32(math.Sin(th)), trcy-ryTR*float32(math.Cos(th)), d)
			}
			continue
		}
		dist -= arcTR
		if dist < lenR {
			if sr > 0 {
				placeDot(float32(ox1)-float32(sr)*0.5, trcy+dist, sr)
			}
			continue
		}
		dist -= lenR
		if dist < arcBR {
			if br > 0 && (sr > 0 || sb > 0) {
				u := dist / arcBR
				th := float64(u) * (math.Pi * 0.5)
				d := int(Roundf32(float32(sr) + (float32(sb)-float32(sr))*u))
				placeDot(brcx+rxBR*float32(math.Cos(th)), brcy+ryBR*float32(math.Sin(th)), d)
			}
			continue
		}
		dist -= arcBR
		if dist < lenB {
			if sb > 0 {
				placeDot(brcx-dist, float32(oy1)-float32(sb)*0.5, sb)
			}
			continue
		}
		dist -= lenB
		if dist < arcBL {
			if bl > 0 && (sb > 0 || sl > 0) {
				u := dist / arcBL
				th := float64(u) * (math.Pi * 0.5)
				d := int(Roundf32(float32(sb) + (float32(sl)-float32(sb))*u))
				placeDot(blcx-rxBL*float32(math.Sin(th)), blcy+ryBL*float32(math.Cos(th)), d)
			}
			continue
		}
		dist -= arcBL
		if dist < lenL {
			if sl > 0 {
				placeDot(float32(ox0)+float32(sl)*0.5, blcy-dist, sl)
			}
			continue
		}
		dist -= lenL
		if arcTL > 0 && tl > 0 && (sl > 0 || st > 0) {
			u := min(float32(1), dist/arcTL)
			th := float64(u) * (math.Pi * 0.5)
			d := int(Roundf32(float32(sl) + (float32(st)-float32(sl))*u))
			placeDot(tlcx-rxTL*float32(math.Cos(th)), tlcy-ryTL*float32(math.Sin(th)), d)
		}
	}
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// ResolveImagePlacement resolves logical destination rect and normalized [0..1]
// source UV rect for an image surface given source dimensions (iw, ih).
// Shared by SoftRenderer and gpurender.
func ResolveImagePlacement(s *Surface, iw, ih int) (dst Rect, srcUV Rect) {
	uv := s.ImageUV
	if uv == (Rect{}) {
		uv = Rect{Size: Vec2{1, 1}}
	}
	srcW := float32(iw) * uv.Size[0]
	srcH := float32(ih) * uv.Size[1]
	if srcW <= 0 || srcH <= 0 || s.Rect.Size[0] <= 0 || s.Rect.Size[1] <= 0 {
		return Rect{}, Rect{}
	}
	ax := clamp01(0.5 + s.ImageAlign[0])
	ay := clamp01(0.5 + s.ImageAlign[1])
	W, H := s.Rect.Size[0], s.Rect.Size[1]

	switch s.ImageFit {
	case ImageFitAuto:
		if s.ImageScale {
			fit := H / srcH
			return Rect{
				Origin: s.Rect.Origin,
				Size:   Vec2{srcW * fit, srcH * fit},
			}, uv
		}
		return s.Rect, uv

	case ImageFitStretch, ImageFitFill:
		return s.Rect, uv

	case ImageFitContain:
		sc := min(W/srcW, H/srcH)
		dw, dh := srcW*sc, srcH*sc
		return Rect{
			Origin: Vec2{
				s.Rect.Origin[0] + (W-dw)*ax,
				s.Rect.Origin[1] + (H-dh)*ay,
			},
			Size: Vec2{dw, dh},
		}, uv

	case ImageFitCover:
		sc := max(W/srcW, H/srcH)
		visW := min(float32(1), (W/sc)/srcW)
		visH := min(float32(1), (H/sc)/srcH)
		return s.Rect, Rect{
			Origin: Vec2{
				uv.Origin[0] + (1-visW)*ax*uv.Size[0],
				uv.Origin[1] + (1-visH)*ay*uv.Size[1],
			},
			Size: Vec2{
				visW * uv.Size[0],
				visH * uv.Size[1],
			},
		}

	default:
		return s.Rect, uv
	}
}

// ImageSliceCell is one non-empty sub-quad of a 9-slice expansion.
type ImageSliceCell struct {
	Dst      image.Rectangle // device pixels
	Src      image.Rectangle // source pixels (0..iw, 0..ih)
	Col, Row int             // 0, 1, or 2
}

// ResolveImage9Slice expands a 9-slice Surface into up to 9 disjoint device-pixel
// cells stored into out, returning the number of cells written. Shared by
// SoftRenderer and gpurender.
func ResolveImage9Slice(s *Surface, iw, ih int, scale float32, devOrigin image.Point, out *[9]ImageSliceCell) int {
	if iw <= 0 || ih <= 0 || s.Rect.Size[0] <= 0 || s.Rect.Size[1] <= 0 {
		return 0
	}
	t := max(float32(0), s.ImageSlice[0])
	r := max(float32(0), s.ImageSlice[1])
	b := max(float32(0), s.ImageSlice[2])
	l := max(float32(0), s.ImageSlice[3])
	if l+r > float32(iw) && l+r > 0 {
		k := float32(iw) / (l + r)
		l *= k
		r *= k
	}
	if t+b > float32(ih) && t+b > 0 {
		k := float32(ih) / (t + b)
		t *= k
		b *= k
	}
	sx := [4]int{0, int(Roundf32(l)), iw - int(Roundf32(r)), iw}
	if sx[1] > sx[2] {
		mid := (sx[1] + sx[2]) / 2
		sx[1], sx[2] = mid, mid
	}
	sy := [4]int{0, int(Roundf32(t)), ih - int(Roundf32(b)), ih}
	if sy[1] > sy[2] {
		mid := (sy[1] + sy[2]) / 2
		sy[1], sy[2] = mid, mid
	}

	sliceScale := s.ImageSliceScale
	if sliceScale <= 0 {
		sliceScale = 1
	}
	dl, dr, dt, db := l/sliceScale, r/sliceScale, t/sliceScale, b/sliceScale
	W, H := s.Rect.Size[0], s.Rect.Size[1]
	if dl+dr > W && dl+dr > 0 {
		k := W / (dl + dr)
		dl *= k
		dr *= k
	}
	if dt+db > H && dt+db > 0 {
		k := H / (dt + db)
		dt *= k
		db *= k
	}

	ox, oy := s.Rect.Origin[0], s.Rect.Origin[1]
	dx := [4]int{
		int(Roundf32(ox*scale)) - devOrigin.X,
		int(Roundf32((ox+dl)*scale)) - devOrigin.X,
		int(Roundf32((ox+W-dr)*scale)) - devOrigin.X,
		int(Roundf32((ox+W)*scale)) - devOrigin.X,
	}
	dy := [4]int{
		int(Roundf32(oy*scale)) - devOrigin.Y,
		int(Roundf32((oy+dt)*scale)) - devOrigin.Y,
		int(Roundf32((oy+H-db)*scale)) - devOrigin.Y,
		int(Roundf32((oy+H)*scale)) - devOrigin.Y,
	}
	if dx[1] < dx[0] {
		dx[1] = dx[0]
	}
	if dx[2] > dx[3] {
		dx[2] = dx[3]
	}
	if dx[1] > dx[2] {
		mid := (dx[1] + dx[2]) / 2
		dx[1], dx[2] = mid, mid
	}
	if dy[1] < dy[0] {
		dy[1] = dy[0]
	}
	if dy[2] > dy[3] {
		dy[2] = dy[3]
	}
	if dy[1] > dy[2] {
		mid := (dy[1] + dy[2]) / 2
		dy[1], dy[2] = mid, mid
	}

	n := 0
	for row := 0; row < 3; row++ {
		if dy[row+1] <= dy[row] || sy[row+1] <= sy[row] {
			continue
		}
		for col := 0; col < 3; col++ {
			if dx[col+1] <= dx[col] || sx[col+1] <= sx[col] {
				continue
			}
			out[n] = ImageSliceCell{
				Dst: image.Rect(dx[col], dy[row], dx[col+1], dy[row+1]),
				Src: image.Rect(sx[col], sy[row], sx[col+1], sy[row+1]),
				Col: col,
				Row: row,
			}
			n++
		}
	}
	return n
}
