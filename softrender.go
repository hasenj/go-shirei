package shirei

import (
	"image"
	"image/color"
	"math"
	"time"
)

// Core software renderer: turn a flat []Surface into a single pixel buffer a
// backend can put on screen with no further per-pixel processing. Data is
// cheap; smart rendering lives here so a software backend shrinks to a
// window + a frame driver + input translation + one blit.
//
// Output format — 8 bits/channel, premultiplied alpha, top-down rows, device-pixel
// dimensions — with channel order from Host.PixelOrder (default BGRA for win32 /
// cocoa / wayland / x11; RGBA for canvas and Android). Host.TransparentBackground
// selects a transparent canvas; the default canvas is opaque white.
//
// Everything reduces to a single primitive: blend a color (solid or vertical
// gradient) through a coverage mask, clipped by the current clip. Only the
// coverage differs per shape — full for a plain rect, an antialiased mask for a
// rounded shape (x/image/vector), the cached alpha mask for a glyph
// (glyphcache.go), the image's own alpha for an image.

// Framebuffer is a reusable BGRA, premultiplied, top-down pixel buffer at device
// resolution. Pix is a raw []byte (NOT image.RGBA, which is RGBA): we composite
// into BGRA directly so the buffer is presentable without a per-pixel swizzle.
type Framebuffer struct {
	W, H   int    // device pixels
	Stride int    // bytes per row (== W*4)
	Pix    []byte // BGRA, premultiplied, top-down; reused across frames
}

func (fb *Framebuffer) ensure(w, h int) {
	fb.W, fb.H, fb.Stride = w, h, w*4
	need := fb.Stride * h
	if cap(fb.Pix) < need {
		fb.Pix = make([]byte, need)
	} else {
		fb.Pix = fb.Pix[:need]
	}
}

// clearWhite paints the opaque white background the cocoa offscreen oracle uses,
// so a backgroundless scene matches the parity reference. Every byte 0xFF =>
// B=G=R=A=255.
func (fb *Framebuffer) clearWhite() {
	fillByte(fb.Pix, 0xff) // every byte 0xFF == opaque white BGRA
}

// fillByte sets every byte of p to v via span-doubling: seed one byte, then keep
// copying the filled prefix onto the rest. copy is a vectorized memmove, so this
// runs several times faster than a scalar byte loop — the Go compiler only lowers
// the byte loop to a fast memset for the zero value, not arbitrary bytes.
func fillByte(p []byte, v byte) {
	if len(p) == 0 {
		return
	}
	p[0] = v
	for i := 1; i < len(p); i *= 2 {
		copy(p[i:], p[:i])
	}
}

// ToRGBA copies the framebuffer into an *image.RGBA in standard R,G,B,A order
// (inverting Host.PixelOrder). For tests only: snapshot/parity comparisons go
// through PNG, which the runtime never touches.
func (fb *Framebuffer) ToRGBA() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, fb.W, fb.H))
	o := pixelOrder()
	var inv [4]uint8
	for k := 0; k < 4; k++ {
		inv[o[k]&3] = uint8(k)
	}
	// Fast path: already RGBA.
	if o == PixelOrderRGBA {
		for y := 0; y < fb.H; y++ {
			copy(img.Pix[y*img.Stride:y*img.Stride+fb.W*4], fb.Pix[y*fb.Stride:y*fb.Stride+fb.W*4])
		}
		return img
	}
	for y := 0; y < fb.H; y++ {
		src := fb.Pix[y*fb.Stride:]
		dst := img.Pix[y*img.Stride:]
		for x := 0; x < fb.W; x++ {
			s := x * 4
			dst[s+0] = src[s+int(inv[0])] // R
			dst[s+1] = src[s+int(inv[1])] // G
			dst[s+2] = src[s+int(inv[2])] // B
			dst[s+3] = src[s+int(inv[3])] // A
		}
	}
	return img
}

// pixelOrder returns the active framebuffer channel order (BGRA if unset).
func pixelOrder() [4]uint8 {
	o := ui.Host.PixelOrder
	if o == ([4]uint8{}) {
		return PixelOrderBGRA
	}
	return o
}

// pixChannels returns c's R,G,B,A bytes permuted into destination slot order.
func pixChannels(c color.NRGBA) [4]byte {
	b := [4]byte{c.R, c.G, c.B, c.A}
	o := pixelOrder()
	return [4]byte{b[o[0]&3], b[o[1]&3], b[o[2]&3], b[o[3]&3]}
}

// orderPremul maps straight (R,G,B) premultiplied by effA into dest slots 0..2.
func orderPremul(R, G, B, effA uint32) (s0, s1, s2 uint32) {
	pr, pg, pb := R*effA/255, G*effA/255, B*effA/255
	ch := [4]uint32{pr, pg, pb, 0}
	o := pixelOrder()
	return ch[o[0]&3], ch[o[1]&3], ch[o[2]&3]
}

// clipState is the current clip: a scissor rect plus an optional per-pixel
// coverage mask. The mask is nil for the fast rectangular case (a plain scroll
// container) and non-nil only for rounded clips; when present it is sized to rect
// (stride == rect.Dx()) and holds 0..255 coverage. Drawing always clamps to rect
// first, so a pixel being inside rect is guaranteed before the mask is sampled.
//
// corners.cornerOnly/corners.squares are the key to keeping rounded clips cheap: a
// rounded clip's coverage is 255 everywhere except in its (small) corner squares.
// When cornerOnly is set, a draw that avoids all squares needs no per-pixel mask at
// all — it takes the plain-rect fast path. So the bulk of a rounded-clipped scene
// (scroll content away from the four corners) pays nothing for the clip.
//
// corners lives behind a pointer (nil for a plain-rect clip) so this struct — copied
// by value on every clip push and pop — stays 64 bytes instead of duffcopying the
// 128-byte [4]Rectangle every time. Profiling a text-heavy scroll list showed those
// copies (clipCoverage-by-value in the mask build, and the push/pop saves) at ~36%
// of render time.
type clipState struct {
	rect    image.Rectangle
	mask    []byte
	corners *clipCorners // nil for plain-rect / full-coverage clips
}

// clipCorners records where a coverage clip's mask may be < 255. It is set once when
// the clip is built and never mutated after, so value-copies of a clipState may
// share (alias) the same clipCorners safely.
type clipCorners struct {
	squares    [4]image.Rectangle // device regions where mask may be < 255
	cornerOnly bool               // mask is 255 except within squares
}

// SoftRenderer holds the reusable framebuffer and the clip/transparency stacks.
// One per window/consumer; not safe for concurrent use (neither is a frame).
type SoftRenderer struct {
	fb        Framebuffer
	glyphRuns []GlyphRun // GlyphRunFirst/Count index into this for the current paint
	scale     float32
	clip      clipState
	clipStack []clipState
	alpha     float32 // cumulative transparency-group alpha (1 = opaque)
	alphaPrev []float32

	// devOrigin shifts every device coordinate by an integer pixel amount, so a
	// region can be rasterized into a local buffer whose top-left corresponds to
	// the region's device origin (see regioncache.go). Zero for normal rendering,
	// so it adds only an int subtract on the hot path. Integer-only ⇒ no sub-pixel
	// drift, which is what keeps a cached region's blit pixel-identical to inline.
	devOrigin image.Point

	// scratch for the rounded-rect decomposition (decompose), reused per shape to
	// avoid per-call allocation. Five interior rects + four corners is the maximum.
	interiorBuf [5]image.Rectangle
	cornerBuf   [4]cornerPlace

	// reusable per-clip-depth coverage buffers, so a rounded clip costs no
	// allocation across frames. Only one mask is live per depth at a time (clips
	// nest and pop LIFO; siblings at one depth never overlap in time).
	clipMaskArena [][]byte

	// region cache / measurement (see regioncache.go).
	regions regionCache

	// noRegionCache opts THIS renderer out of the region raster cache (which is
	// otherwise always on). Used by the golden test's inline reference and by
	// benchmarks that want to measure raw rasterization.
	noRegionCache bool

	// isolated scratch for renderRegionInto: separate clip/alpha stacks and
	// clip-mask arena so rasterizing a region into its own buffer cannot clobber
	// the in-progress main render's live clip masks. Reused across regions/frames.
	regionClipStack []clipState
	regionAlphaPrev []float32
	regionMaskArena [][]byte

	regionVerifyRaster regionRaster // scratch for SHIREI_REGION_VERIFY re-render
}

// RegionCacheBytes reports the number of cached region bitmaps and their total
// byte size, for the perf printer.
func (r *SoftRenderer) RegionCacheBytes() (entries int, bytes int64) {
	for _, e := range r.regions.entries {
		entries++
		bytes += int64(cap(e.raster.pix))
	}
	return entries, bytes
}

var defaultRenderer SoftRenderer

// RenderToBuffer renders the surfaces into a shared reusable buffer at the device
// size implied by ui.Host.WindowSize * scale. Convenience entry point mirroring the
// frameSurfaces reuse pattern; backends that own their buffer use a SoftRenderer
// directly.
func RenderToBuffer(surfaces []Surface, scale float32) *Framebuffer {
	devW := int(Roundf32(ui.Host.WindowSize[0] * scale))
	devH := int(Roundf32(ui.Host.WindowSize[1] * scale))
	return defaultRenderer.Render(surfaces, ui.glyphRuns, devW, devH, scale)
}

// Render rasterizes the surface list into the renderer's own (reused) framebuffer
// at the given device dimensions and scale (device pixels per logical point), and
// returns it.
func (r *SoftRenderer) Render(surfaces []Surface, runs []GlyphRun, devW, devH int, scale float32) *Framebuffer {
	t0 := time.Now()
	if ui != nil {
		ui.Host.ImageScaleTime = 0
	}
	r.glyphRuns = runs
	r.fb.ensure(devW, devH)
	r.renderSurfaces(surfaces, scale)
	if ui != nil {
		ui.Host.PaintTime = time.Since(t0)
		ui.Host.PaintGPU = false
		ui.Host.PaintGen++
	}
	return &r.fb
}

// RenderInto rasterizes into a caller-owned BGRA buffer instead of the renderer's
// own — e.g. an IOSurface / DIB section / shm region that the backend presents
// zero-copy. dst must be at least stride*devH bytes; stride is bytes per row and
// may exceed devW*4 (row padding/alignment is honored).
func (r *SoftRenderer) RenderInto(dst []byte, stride, devW, devH int, scale float32, surfaces []Surface, runs []GlyphRun) {
	t0 := time.Now()
	if ui != nil {
		ui.Host.ImageScaleTime = 0
	}
	r.glyphRuns = runs
	r.fb.W, r.fb.H, r.fb.Stride, r.fb.Pix = devW, devH, stride, dst
	r.renderSurfaces(surfaces, scale)
	if ui != nil {
		ui.Host.PaintTime = time.Since(t0)
		ui.Host.PaintGPU = false
		ui.Host.PaintGen++
	}
}

// RegionStats returns and resets the measure-only region-cache counters.
// A backend's perf printer reads it once a second.
func (r *SoftRenderer) RegionStats() RegionStats { return r.regions.fetchStats() }

func (r *SoftRenderer) renderSurfaces(surfaces []Surface, scale float32) {
	if r.scale != scale {
		// Region bitmaps contain device pixels; logical surface hashes do not
		// change when a window moves to a display with a different scale.
		clear(r.regions.entries)
		clear(r.regions.prevHashes)
		clear(r.regions.curHashes)
	}
	r.scale = scale
	r.devOrigin = image.Point{} // the main render is always at the buffer origin
	// The canvas clear is only needed where nothing paints over it. If the backmost
	// surface is an opaque fill covering the whole viewport (a typical app/root
	// background), it overwrites every pixel anyway, so skip the clear.
	if len(surfaces) == 0 || !r.coversViewportOpaque(&surfaces[0]) {
		if ui.Host.TransparentBackground {
			clear(r.fb.Pix)
		} else {
			r.fb.clearWhite()
		}
	}
	r.clip = clipState{rect: image.Rect(0, 0, r.fb.W, r.fb.H)}
	r.clipStack = r.clipStack[:0]
	r.alpha = 1
	r.alphaPrev = r.alphaPrev[:0]

	if !r.noRegionCache {
		r.renderCached(surfaces)
		return
	}
	for i := range surfaces {
		r.renderOne(&surfaces[i])
	}
}

// renderOne applies one surface's transparency/clip stack ops and draws its
// content, against the renderer's current clip and group alpha. Split out of the
// render loop so the region cache can replay a sub-range of surfaces into a local
// buffer with the exact same semantics (regioncache.go).
func (r *SoftRenderer) renderOne(s *Surface) {
	if s.Transparency > 0 {
		r.alphaPrev = append(r.alphaPrev, r.alpha)
		r.alpha *= 1 - s.Transparency
	}
	// A clip constrains the surfaces BETWEEN the push and the pop, not
	// the carriers themselves: the pushing surface is the container's
	// own background (already shaped by its Corners) and the popping
	// surface is its border. Borders paint fully inside the rect; they
	// still ride the ClipPop slot so the stream shape stays
	// ClipPush…children…ClipPop. Hence: pop before drawing, push after.
	if s.Clip == ClipPop {
		if len(r.clipStack) == 0 {
			panic("softrender: uneven push/pop clip stack")
		}
		r.clip = r.clipStack[len(r.clipStack)-1]
		r.clipStack = r.clipStack[:len(r.clipStack)-1]
	}

	// Skip surfaces that paint nothing (transparent per-container backgrounds)
	// or fall entirely outside the buffer (scrolled away) — but only the
	// content draw; the clip/transparency stack ops above and below still run.
	// This is the per-frame work reduction the cocoa backend does, centralized
	// here so every software backend inherits it (architecture.md).
	if r.visible(s) {
		r.drawContent(s)
	}

	if s.Clip == ClipPush {
		r.pushClip(s)
	}
	if s.PopTransparency {
		if len(r.alphaPrev) == 0 {
			panic("softrender: uneven push/pop transparency stack")
		}
		r.alpha = r.alphaPrev[len(r.alphaPrev)-1]
		r.alphaPrev = r.alphaPrev[:len(r.alphaPrev)-1]
	}
}

// coversViewportOpaque reports whether s is a plain, fully opaque fill (solid or
// opaque gradient) with square corners that covers the entire device viewport — so
// painting it overwrites every pixel and the white clear can be skipped. Called
// only for the backmost surface, where no clip or group transparency is in effect.
func (r *SoftRenderer) coversViewportOpaque(s *Surface) bool {
	if s.Stroke != 0 || s.Stroke4 != (Vec4{}) || s.ImageId != 0 || s.GlyphId != 0 || s.GlyphRunCount != 0 || s.Transparency != 0 {
		return false
	}
	if s.Corners != (Vec4{}) || s.Color1[3] < 1 || s.Color2[3] < 1 {
		return false
	}
	dr := r.devRect(s.Rect)
	return dr.Min.X <= 0 && dr.Min.Y <= 0 && dr.Max.X >= r.fb.W && dr.Max.Y >= r.fb.H
}

// visible mirrors the cocoa backend's surfaceHasVisibleContent: a surface is
// worth rasterizing only if it lies in the viewport and actually paints. The
// clip/transparency ops are handled by the caller regardless.
func (r *SoftRenderer) visible(s *Surface) bool {
	dr := r.devRect(s.Rect)
	if dr.Min.X >= r.fb.W || dr.Min.Y >= r.fb.H || dr.Max.X <= 0 || dr.Max.Y <= 0 {
		return false
	}
	switch {
	case s.GlyphRunCount > 0:
		return true
	case s.FontId > 0 && s.GlyphId > 0: // glyph
		return true
	case s.ImageId > 0: // image
		return true
	case s.Stroke > 0 || s.Stroke4 != (Vec4{}): // border
		return true
	case s.Color2 != s.Color1: // gradient
		return true
	default: // plain fill: visible only if not fully transparent
		return s.Color1[3] > 0
	}
}

func (r *SoftRenderer) drawContent(s *Surface) {
	if s.GlyphRunCount > 0 {
		r.drawGlyphRun(s)
		return
	}
	switch {
	case s.FontId > 0 && s.GlyphId > 0:
		r.drawGlyph(s)
	case s.ImageId > 0:
		r.drawImage(s)
	case s.Stroke > 0 || s.Stroke4 != (Vec4{}):
		r.drawBorder(s)
	case s.Color2 != s.Color1:
		r.drawGradient(s)
	default:
		r.drawSolid(s)
	}
}

// devRect maps a logical surface rect to device pixels, rounding each edge so
// fills stay crisp (the rounding-after-scale equivalent of the layout_tests seed).
func (r *SoftRenderer) devRect(rect Rect) image.Rectangle {
	x0 := int(Roundf32(rect.Origin[0]*r.scale)) - r.devOrigin.X
	y0 := int(Roundf32(rect.Origin[1]*r.scale)) - r.devOrigin.Y
	x1 := int(Roundf32((rect.Origin[0]+rect.Size[0])*r.scale)) - r.devOrigin.X
	y1 := int(Roundf32((rect.Origin[1]+rect.Size[1])*r.scale)) - r.devOrigin.Y
	return image.Rect(x0, y0, x1, y1)
}

func (r *SoftRenderer) galpha() uint32 { return uint32(r.alpha*255 + 0.5) }

// -----------------------------------------------------------------------------
//  Shapes
// -----------------------------------------------------------------------------

// A rounded rect is drawn as a plain-fill interior (the bulk of the pixels, on the
// solidRect fast path) plus up to four corner coverage masks. The corner mask is
// the only curved work, and it is cached by device-px radius (cornercache.go), so
// the per-frame vector rasterization that dominated phase-1 perf happens once per
// distinct radius and is then reused across thousands of surfaces — the same
// hit-rate story as glyphs. Color (solid or gradient) is applied per pixel as
// color × coverage, so the same coverage mask serves fills, gradients, and the
// clip mask alike (the plan's single primitive).

func (r *SoftRenderer) drawSolid(s *Surface) {
	dr := r.devRect(s.Rect)
	c := HSLAColor(s.Color1)
	if s.Corners == (Vec4{}) {
		r.solidRect(dr, c)
		return
	}
	ni, nc := r.decompose(dr, s.Corners)
	for i := 0; i < ni; i++ {
		r.solidRect(r.interiorBuf[i], c)
	}
	for i := 0; i < nc; i++ {
		cp := &r.cornerBuf[i]
		r.blendCornerSolid(cp.rect, fillCornerMask(cp.rad), cp.flipH, cp.flipV, c)
	}
}

type gradEval struct {
	isRadial          bool
	cx, cy            float32
	dx, dy, invDenom  float32 // linear
	invRx, invRy      float32 // radial
}

func makeGradEval(full image.Rectangle, gtype GradType, angle float32, offset Vec2) gradEval {
	fw, fh := float32(full.Dx()), float32(full.Dy())
	fx, fy := float32(full.Min.X), float32(full.Min.Y)
	if gtype == GradRadial {
		var invRx, invRy float32
		if fw > 0 {
			invRx = 2 / fw
		}
		if fh > 0 {
			invRy = 2 / fh
		}
		return gradEval{
			isRadial: true,
			cx:       fx + (0.5+offset[0])*fw,
			cy:       fy + (0.5+offset[1])*fh,
			invRx:    invRx,
			invRy:    invRy,
		}
	}
	dx := float32(math.Sin(float64(angle)))
	dy := float32(math.Cos(float64(angle)))
	denom := fw*Absf32(dx) + fh*Absf32(dy)
	var invDenom float32
	if denom > 0 {
		invDenom = 1 / denom
	}
	return gradEval{
		cx:       fx + 0.5*fw,
		cy:       fy + 0.5*fh,
		dx:       dx,
		dy:       dy,
		invDenom: invDenom,
	}
}

func (ge gradEval) evalT(px, py float32) float32 {
	if ge.isRadial {
		nx := (px - ge.cx) * ge.invRx
		ny := (py - ge.cy) * ge.invRy
		t := float32(math.Sqrt(float64(nx*nx + ny*ny)))
		if t > 1 {
			return 1
		}
		return t
	}
	return clamp01(0.5 + ((px-ge.cx)*ge.dx+(py-ge.cy)*ge.dy)*ge.invDenom)
}

func (r *SoftRenderer) drawGradient(s *Surface) {
	dr := r.devRect(s.Rect)
	c1 := HSLAColor(s.Color1)
	c2 := HSLAColor(s.Color2)
	// Fast path: row-invariant vertical linear gradient.
	if s.GradType == GradLinear && s.GradAngle == 0 {
		if s.Corners == (Vec4{}) {
			r.gradientArea(dr, dr, c1, c2)
			return
		}
		ni, nc := r.decompose(dr, s.Corners)
		for i := 0; i < ni; i++ {
			r.gradientArea(r.interiorBuf[i], dr, c1, c2)
		}
		for i := 0; i < nc; i++ {
			cp := &r.cornerBuf[i]
			r.gradientCorner(cp, dr, fillCornerMask(cp.rad), c1, c2)
		}
		return
	}
	ge := makeGradEval(dr, s.GradType, s.GradAngle, s.GradOffset)
	if s.Corners == (Vec4{}) {
		r.gradientArea2D(dr, ge, c1, c2)
		return
	}
	ni, nc := r.decompose(dr, s.Corners)
	for i := 0; i < ni; i++ {
		r.gradientArea2D(r.interiorBuf[i], ge, c1, c2)
	}
	for i := 0; i < nc; i++ {
		cp := &r.cornerBuf[i]
		r.gradientCorner2D(cp, ge, fillCornerMask(cp.rad), c1, c2)
	}
}

// cornerPlace locates one corner of a rounded shape: the device square it occupies,
// the cache radius, and how to read the canonical (top-left) mask for this corner
// (a horizontal/vertical flip — free, no separate mask per orientation).
type cornerPlace struct {
	rect         image.Rectangle
	rad          int
	flipH, flipV bool
}

// decompose partitions a rounded rect's device bounds EXACTLY (disjoint, no gaps)
// into up to five interior rectangles (filled flat) plus up to four corner squares
// (filled through a coverage mask). Disjointness matters: overlapping fills would
// double-blend a translucent color. Handles per-corner radii; a zero radius folds
// into the interior rects (sharp corner). Results land in r.interiorBuf / cornerBuf
// to avoid per-call allocation.
func (r *SoftRenderer) decompose(dr image.Rectangle, corners Vec4) (ni, nc int) {
	maxr := float32(min(dr.Dx(), dr.Dy())) / 2
	rd := func(v float32) int {
		d := int(v*r.scale + 0.5)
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

	add := func(a, b, c, d int) {
		if c > a && d > b {
			r.interiorBuf[ni] = image.Rect(a, b, c, d)
			ni++
		}
	}
	yTop := y0 + max(tl, tr)
	yBot := y1 - max(bl, br)
	add(x0, yTop, x1, yBot) // middle, full width

	mt := min(tl, tr) // top region: both corners cut, then the larger one only
	add(x0+tl, y0, x1-tr, y0+mt)
	if tl > tr {
		add(x0+tl, y0+mt, x1, yTop)
	} else if tr > tl {
		add(x0, y0+mt, x1-tr, yTop)
	}

	mb := min(bl, br) // bottom region, symmetric
	add(x0+bl, y1-mb, x1-br, y1)
	if bl > br {
		add(x0+bl, yBot, x1, y1-mb)
	} else if br > bl {
		add(x0, yBot, x1-br, y1-mb)
	}

	addCorner := func(rect image.Rectangle, rad int, fh, fv bool) {
		if rad > 0 {
			r.cornerBuf[nc] = cornerPlace{rect, rad, fh, fv}
			nc++
		}
	}
	addCorner(image.Rect(x0, y0, x0+tl, y0+tl), tl, false, false)
	addCorner(image.Rect(x1-tr, y0, x1, y0+tr), tr, true, false)
	addCorner(image.Rect(x1-br, y1-br, x1, y1), br, true, true)
	addCorner(image.Rect(x0, y1-bl, x0+bl, y1), bl, false, true)
	return ni, nc
}

// drawBorder paints a border stroke fully inside the rect (outer edge flush with
// the fill edge; thickness grows inward). Supports uniform and per-side widths,
// and solid, dashed, or dotted styles on both square and rounded rects.
func (r *SoftRenderer) drawBorder(s *Surface) {
	c := HSLAColor(s.Color1)
	if c.A == 0 {
		return
	}
	st, sr, sb, sl := BorderResolveWidths(s, r.scale)
	if st == 0 && sr == 0 && sb == 0 && sl == 0 {
		return
	}
	dr := r.devRect(s.Rect)
	ox0, oy0, ox1, oy1 := dr.Min.X, dr.Min.Y, dr.Max.X, dr.Max.Y
	if ox1 <= ox0 || oy1 <= oy0 {
		return
	}

	var tl, tr, br, bl int
	if s.Corners != (Vec4{}) {
		maxr := float32(min(ox1-ox0, oy1-oy0)) / 2
		rd := func(v float32) int {
			d := int(v*r.scale + 0.5)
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

	if s.BorderStyle == BorderDashed {
		EmitDashedBorder(dr, tl, tr, br, bl, st, sr, sb, sl,
			func(rect image.Rectangle) { r.solidRect(rect, c) },
			func(spec DashCornerSpec) { r.drawDashedCorner(spec, c) },
		)
		return
	}
	if s.BorderStyle == BorderDotted {
		EmitDottedBorder(dr, tl, tr, br, bl, st, sr, sb, sl,
			func(box image.Rectangle, d int) {
				if cm := circleMask(d); cm != nil {
					r.maskColor(box, cm.pix, cm.dim, c)
				}
			},
		)
		return
	}

	// Solid borders: square case.
	if tl == 0 && tr == 0 && br == 0 && bl == 0 {
		if s.Stroke4 == (Vec4{}) {
			si := st
			ix0, iy0 := ox0+si, oy0+si
			ix1, iy1 := ox1-si, oy1-si
			if ix1 <= ix0 || iy1 <= iy0 { // stroke meets in the middle: solid fill
				r.solidRect(dr, c)
				return
			}
			r.solidRect(image.Rect(ox0, oy0, ox1, iy0), c) // top
			r.solidRect(image.Rect(ox0, iy1, ox1, oy1), c) // bottom
			r.solidRect(image.Rect(ox0, iy0, ix0, iy1), c) // left
			r.solidRect(image.Rect(ix1, iy0, ox1, iy1), c) // right
			return
		}
		topY1 := min(oy1, oy0+st)
		botY0 := max(topY1, oy1-sb)
		leftX1 := min(ox1, ox0+sl)
		rightX0 := max(leftX1, ox1-sr)
		if st > 0 {
			r.solidRect(image.Rect(ox0, oy0, ox1, topY1), c)
		}
		if sb > 0 {
			r.solidRect(image.Rect(ox0, botY0, ox1, oy1), c)
		}
		if sl > 0 {
			r.solidRect(image.Rect(ox0, topY1, leftX1, botY0), c)
		}
		if sr > 0 {
			r.solidRect(image.Rect(rightX0, topY1, ox1, botY0), c)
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
		r.solidRect(image.Rect(tlcx, oy0, trcx, topY1), c)
	}
	if sb > 0 && brcx > blcx {
		r.solidRect(image.Rect(blcx, botY0, brcx, oy1), c)
	}
	if sl > 0 && leftY1 > leftY0 {
		r.solidRect(image.Rect(ox0, leftY0, leftX1, leftY1), c)
	}
	if sr > 0 && rightY1 > rightY0 {
		r.solidRect(image.Rect(rightX0, rightY0, ox1, rightY1), c)
	}

	ringCorner := func(cx, cy, rad, sH, sV int, fh, fv bool) {
		cm := borderCornerMask(rad, sH, sV)
		if cm == nil {
			return
		}
		n := cm.dim
		var box image.Rectangle
		switch {
		case !fh && !fv: // TL: center is bottom-right of the box
			box = image.Rect(cx-n, cy-n, cx, cy)
		case fh && !fv: // TR: center bottom-left
			box = image.Rect(cx, cy-n, cx+n, cy)
		case fh && fv: // BR: center top-left
			box = image.Rect(cx, cy, cx+n, cy+n)
		default: // BL: center top-right
			box = image.Rect(cx-n, cy, cx, cy+n)
		}
		r.blendCornerSolid(box, cm, fh, fv, c)
	}
	ringCorner(tlcx, tlcy, tl, sl, st, false, false)
	ringCorner(trcx, trcy, tr, sr, st, true, false)
	ringCorner(brcx, brcy, br, sr, sb, true, true)
	ringCorner(blcx, blcy, bl, sl, sb, false, true)
}

// drawDashedCorner evaluates the exact same analytic SDF dashed corner arc as
// gpurender's texDashCorner (mode 8) shader, guaranteeing CPU/GPU pixel parity.
func (r *SoftRenderer) drawDashedCorner(spec DashCornerSpec, c color.NRGBA) {
	area := spec.Box.Intersect(r.clip.rect)
	if area.Empty() || c.A == 0 {
		return
	}
	bw, bh := float32(spec.Box.Dx()), float32(spec.Box.Dy())
	if bw <= 0 || bh <= 0 {
		return
	}
	cr := r.clip.rect
	cmask := r.clipMaskFor(area)
	cstride := cr.Dx()
	ga := r.galpha()
	R, G, B, A := uint32(c.R), uint32(c.G), uint32(c.B), uint32(c.A)

	rx := max(float32(0), spec.Rad-spec.SH)
	ry := max(float32(0), spec.Rad-spec.SV)
	hasInner := rx > 0 && ry > 0
	var invRx, invRy, invRx2, invRy2 float32
	if hasInner {
		invRx, invRy = 1/rx, 1/ry
		invRx2, invRy2 = invRx*invRx, invRy*invRy
	}
	minR := min(rx, ry)
	rMid := Absf32(spec.SignedRMid)
	period := spec.DashLen + spec.GapLen
	if period <= 0 {
		return
	}
	halfDash := 0.5 * spec.DashLen
	halfPer := 0.5 * period

	for y := area.Min.Y; y < area.Max.Y; y++ {
		cy := (float32(y-spec.Box.Min.Y) + 0.5) / bh
		py := spec.V + cy*spec.VH
		i := y*r.fb.Stride + area.Min.X*4
		ci := 0
		if cmask != nil {
			ci = (y-cr.Min.Y)*cstride + (area.Min.X - cr.Min.X)
		}
		for x := area.Min.X; x < area.Max.X; x++ {
			cx := (float32(x-spec.Box.Min.X) + 0.5) / bw
			px := spec.U + cx*spec.UW

			dOut := float32(math.Sqrt(float64(px*px+py*py))) - spec.Rad
			covOut := clamp01(0.5 - dOut)
			covIn := float32(1)
			if hasInner {
				nx, ny := px*invRx, py*invRy
				k0 := float32(math.Sqrt(float64(nx*nx + ny*ny)))
				var dIn float32
				if k0 < 1e-5 {
					dIn = -minR
				} else {
					gx, gy := px*invRx2, py*invRy2
					k1 := float32(math.Sqrt(float64(gx*gx + gy*gy)))
					if k1 < 1e-5 {
						k1 = 1e-5
					}
					dIn = k0 * (k0 - 1) / k1
				}
				covIn = clamp01(0.5 + dIn)
			}
			ringCov := clamp01(covOut + covIn - 1)
			if ringCov > 0 {
				var theta float32
				if spec.SignedRMid >= 0 {
					theta = float32(math.Atan2(float64(py), float64(px)))
				} else {
					theta = float32(math.Atan2(float64(px), float64(py)))
				}
				arcDist := spec.StartPhase + theta*rMid
				xMod := arcDist - halfDash + halfPer
				u := xMod - period*float32(math.Floor(float64(xMod/period))) - halfPer
				sdDash := Absf32(u) - halfDash
				covDash := clamp01(0.5 - sdDash)
				cov := uint32(ringCov*covDash*255 + 0.5)
				if cmask != nil {
					cov = cov * uint32(cmask[ci]) / 255
				}
				if effA := A * cov / 255 * ga / 255; effA > 0 {
					s0, s1, s2 := orderPremul(R, G, B, effA)
					blendPixel(r.fb.Pix[i:i+4:i+4], s0, s1, s2, effA)
				}
			}
			if cmask != nil {
				ci++
			}
			i += 4
		}
	}
}

// -----------------------------------------------------------------------------
//  Glyphs & images
// -----------------------------------------------------------------------------

func (r *SoftRenderer) drawGlyphRun(s *Surface) {
	n := int(s.GlyphRunCount)
	var tmp Surface
	for i := 0; i < n; i++ {
		g := s.GlyphRunAt(i, r.glyphRuns)
		tmp = Surface{
			Rect:        g.Rect,
			Color1:      g.Color,
			Color2:      g.Color,
			FontId:      g.FontId,
			GlyphId:     g.GlyphId,
			GlyphOffset: g.GlyphOffset,
		}
		r.drawGlyph(&tmp)
	}
}

// drawGlyph composites a cached glyph stamp (glyphcache.go). Outline glyphs are
// an alpha mask tinted with the text color (Color1). Color-bitmap glyphs are a
// precolored RGBA stamp and are not tinted. Placement: baseline ~0.82 down from
// the rect top; the cached device-px OffX/OffY locate the bitmap. Requires
// ui.Host.GlyphCacheBudgetBytes > 0 (the cache must be populated for this frame).
func (r *SoftRenderer) drawGlyph(s *Surface) {
	key, ok := GlyphKeyForSurface(s)
	if !ok {
		return
	}
	bm, ok := GlyphBitmap(key)
	if !ok || bm.W == 0 || bm.H == 0 {
		return // not cached yet, or an empty glyph (whitespace)
	}
	penX := (s.Rect.Origin[0] + s.GlyphOffset[0]) * r.scale
	penY := (s.Rect.Origin[1] + s.Rect.Size[1]*0.82 + s.GlyphOffset[1]) * r.scale
	x0 := int(Roundf32(penX+bm.OffX)) - r.devOrigin.X
	y0 := int(Roundf32(penY+bm.OffY)) - r.devOrigin.Y
	dest := image.Rect(x0, y0, x0+bm.W, y0+bm.H)
	if len(bm.RGBA) > 0 {
		src := &image.RGBA{Pix: bm.RGBA, Stride: bm.Stride, Rect: image.Rect(0, 0, bm.W, bm.H)}
		r.blitPremul(dest, src, false)
		return
	}
	if len(bm.Alpha) == 0 {
		return
	}
	r.maskColor(dest, bm.Alpha, bm.Stride, HSLAColor(s.Color1))
}

// drawImage paints an image surface (a loaded image, 9-slice, fitted image,
// vector canvas, or generated shadow). Supports rounded clipping via s.Corners,
// ImageFit modes, UV cropping, and 9-slice expansion.
func (r *SoftRenderer) drawImage(s *Surface) {
	imgData := LookupImage(s.ImageId)
	if imgData == nil {
		return
	}
	src := &imgData.RGBA
	b := src.Bounds()
	iw, ih := b.Dx(), b.Dy()
	if iw == 0 || ih == 0 || len(src.Pix) == 0 {
		return // not decoded yet (large images decode in the background)
	}

	pushedClip := false
	if s.Corners != (Vec4{}) {
		r.pushClip(s)
		pushedClip = true
	}
	if pushedClip {
		defer func() {
			r.clip = r.clipStack[len(r.clipStack)-1]
			r.clipStack = r.clipStack[:len(r.clipStack)-1]
		}()
	}

	if s.ImageSlice != (Vec4{}) {
		var cells [9]ImageSliceCell
		n := ResolveImage9Slice(s, iw, ih, r.scale, r.devOrigin, &cells)
		for i := 0; i < n; i++ {
			cell := cells[i]
			subRect := image.Rect(
				b.Min.X+cell.Src.Min.X, b.Min.Y+cell.Src.Min.Y,
				b.Min.X+cell.Src.Max.X, b.Min.Y+cell.Src.Max.Y,
			)
			subSrc := src.SubImage(subRect).(*image.RGBA)
			scaled := scaledImage(s.ImageId, subSrc, cell.Dst.Dx(), cell.Dst.Dy())
			r.blitPremul(cell.Dst, scaled.img, scaled.opaque)
		}
		return
	}

	dst, srcUV := ResolveImagePlacement(s, iw, ih)
	if dst.Size[0] <= 0 || dst.Size[1] <= 0 {
		return
	}
	x0 := int(Roundf32(dst.Origin[0]*r.scale)) - r.devOrigin.X
	y0 := int(Roundf32(dst.Origin[1]*r.scale)) - r.devOrigin.Y
	dw := int(Roundf32(dst.Size[0] * r.scale))
	dh := int(Roundf32(dst.Size[1] * r.scale))
	if dw <= 0 || dh <= 0 {
		return
	}

	fullUV := srcUV.Origin == (Vec2{}) && srcUV.Size == (Vec2{1, 1})
	cropSrc := src
	if !fullUV {
		cx0 := b.Min.X + int(Roundf32(clamp01(srcUV.Origin[0])*float32(iw)))
		cy0 := b.Min.Y + int(Roundf32(clamp01(srcUV.Origin[1])*float32(ih)))
		cx1 := b.Min.X + int(Roundf32(clamp01(srcUV.Origin[0]+srcUV.Size[0])*float32(iw)))
		cy1 := b.Min.Y + int(Roundf32(clamp01(srcUV.Origin[1]+srcUV.Size[1])*float32(ih)))
		if cx1 <= cx0 {
			cx1 = min(b.Max.X, cx0+1)
			cx0 = max(b.Min.X, cx1-1)
		}
		if cy1 <= cy0 {
			cy1 = min(b.Max.Y, cy0+1)
			cy0 = max(b.Min.Y, cy1-1)
		}
		cropRect := image.Rect(cx0, cy0, cx1, cy1).Intersect(b)
		if cropRect.Empty() {
			return
		}
		if cropRect != b {
			cropSrc = src.SubImage(cropRect).(*image.RGBA)
		}
	}

	// Pre-scaled images land at 1:1. Snap 1px dest jitter to the source so
	// blitPremul dest matches src and scaledImage does not resample.
	if s.ImageFit == ImageFitAuto && s.ImageScale && fullUV && absInt(dw-iw) <= 1 && absInt(dh-ih) <= 1 {
		dw, dh = iw, ih
	}
	dest := image.Rect(x0, y0, x0+dw, y0+dh)

	// Always go through scaledImage so the result is in Host.PixelOrder
	// (even at 1:1 size — source image.RGBA is package R,G,B,A).
	scaled := scaledImage(s.ImageId, cropSrc, dw, dh)
	r.blitPremul(dest, scaled.img, scaled.opaque)
}

// -----------------------------------------------------------------------------
//  Compositing primitives (the single "blend through coverage" operation)
// -----------------------------------------------------------------------------

// blendPixel src-over composites a premultiplied source whose color channels are
// already in destination slot order (s0,s1,s2) with effective alpha effA.
func blendPixel(p []byte, s0, s1, s2, effA uint32) {
	inv := 255 - effA
	p[0] = uint8(s0 + uint32(p[0])*inv/255)
	p[1] = uint8(s1 + uint32(p[1])*inv/255)
	p[2] = uint8(s2 + uint32(p[2])*inv/255)
	p[3] = uint8(effA + uint32(p[3])*inv/255)
}

// solidRect fills a device rect with a solid color, honoring the clip and group
// alpha. Three cases by cost: no clip mask + opaque → a memmove fill; no clip mask
// + translucent → a constant-coverage src-over (effA hoisted out of the loop); a
// clip coverage mask present → the general per-pixel blend.
func (r *SoftRenderer) solidRect(dr image.Rectangle, c color.NRGBA) {
	area := dr.Intersect(r.clip.rect)
	if area.Empty() || c.A == 0 {
		return
	}
	mask := r.clipMaskFor(area)
	ga := r.galpha()
	R, G, B, A := uint32(c.R), uint32(c.G), uint32(c.B), uint32(c.A)

	if mask == nil {
		// Coverage is a constant 255, so effA is loop-invariant.
		effA := A * ga / 255
		if effA == 0 {
			return
		}
		if effA == 255 { // opaque: fill with one repeated pixel via memmove
			r.fillRectOpaque(area, c)
			return
		}
		s0, s1, s2 := orderPremul(R, G, B, effA)
		for y := area.Min.Y; y < area.Max.Y; y++ {
			i := y*r.fb.Stride + area.Min.X*4
			for x := area.Min.X; x < area.Max.X; x++ {
				blendPixel(r.fb.Pix[i:i+4:i+4], s0, s1, s2, effA)
				i += 4
			}
		}
		return
	}

	// Clip coverage varies per pixel.
	cr := r.clip.rect
	cstride := cr.Dx()
	for y := area.Min.Y; y < area.Max.Y; y++ {
		i := y*r.fb.Stride + area.Min.X*4
		mi := (y-cr.Min.Y)*cstride + (area.Min.X - cr.Min.X)
		for x := area.Min.X; x < area.Max.X; x++ {
			cov := uint32(mask[mi])
			effA := A * cov / 255 * ga / 255
			if effA > 0 {
				s0, s1, s2 := orderPremul(R, G, B, effA)
				blendPixel(r.fb.Pix[i:i+4:i+4], s0, s1, s2, effA)
			}
			mi++
			i += 4
		}
	}
}

// fillRectOpaque fills area with opaque c using memmove: seed one pixel,
// double-fill the first row, then copy that row onto the rest.
func (r *SoftRenderer) fillRectOpaque(area image.Rectangle, c color.NRGBA) {
	span := area.Dx() * 4
	if span <= 0 {
		return
	}
	ch := pixChannels(c)
	stride := r.fb.Stride
	p := r.fb.Pix
	row0 := area.Min.Y*stride + area.Min.X*4
	p[row0], p[row0+1], p[row0+2], p[row0+3] = ch[0], ch[1], ch[2], 0xff
	dst := p[row0 : row0+span]
	for n := 4; n < span; n *= 2 {
		copy(dst[n:], dst[:n])
	}
	for y := area.Min.Y + 1; y < area.Max.Y; y++ {
		o := y*stride + area.Min.X*4
		copy(p[o:o+span], dst)
	}
}

// maskColor blends a solid color through a shape coverage mask (rounded fill,
// border ring, or glyph). The mask is aligned to dr (one byte per pixel,
// smask[(y-dr.Min.Y)*sstride + (x-dr.Min.X)]); coverage is combined with the clip
// mask and group alpha.
func (r *SoftRenderer) maskColor(dr image.Rectangle, smask []byte, sstride int, c color.NRGBA) {
	area := dr.Intersect(r.clip.rect)
	if area.Empty() || c.A == 0 || len(smask) == 0 {
		return
	}
	cr := r.clip.rect
	cmask := r.clipMaskFor(area)
	cstride := cr.Dx()
	ga := r.galpha()
	R, G, B, A := uint32(c.R), uint32(c.G), uint32(c.B), uint32(c.A)

	for y := area.Min.Y; y < area.Max.Y; y++ {
		i := y*r.fb.Stride + area.Min.X*4
		si := (y-dr.Min.Y)*sstride + (area.Min.X - dr.Min.X)
		ci := 0
		if cmask != nil {
			ci = (y-cr.Min.Y)*cstride + (area.Min.X - cr.Min.X)
		}
		for x := area.Min.X; x < area.Max.X; x++ {
			cov := uint32(smask[si])
			if cmask != nil {
				cov = cov * uint32(cmask[ci]) / 255
				ci++
			}
			effA := A * cov / 255 * ga / 255
			if effA > 0 {
				s0, s1, s2 := orderPremul(R, G, B, effA)
				blendPixel(r.fb.Pix[i:i+4:i+4], s0, s1, s2, effA)
			}
			si++
			i += 4
		}
	}
}

// gradientArea fills a device rect with a vertical gradient (Color1 at the top of
// `full`, Color2 at its bottom; interpolated in straight RGBA, matching the CG
// oracle), honoring clip and group alpha. `area` is the rect to paint; `full` is
// the whole surface rect that parameterizes the gradient (so an interior sub-rect
// of a rounded gradient still samples the right color band).
func (r *SoftRenderer) gradientArea(area, full image.Rectangle, c1, c2 color.NRGBA) {
	area = area.Intersect(r.clip.rect)
	if area.Empty() {
		return
	}
	fh := float32(full.Dy())
	if fh <= 0 {
		return
	}
	cr := r.clip.rect
	cmask := r.clipMaskFor(area)
	cstride := cr.Dx()
	ga := r.galpha()

	for y := area.Min.Y; y < area.Max.Y; y++ {
		R, G, B, A := gradientRow(full, y, c1, c2)
		i := y*r.fb.Stride + area.Min.X*4
		ci := 0
		if cmask != nil {
			ci = (y-cr.Min.Y)*cstride + (area.Min.X - cr.Min.X)
		}
		for x := area.Min.X; x < area.Max.X; x++ {
			cov := uint32(255)
			if cmask != nil {
				cov = uint32(cmask[ci])
				ci++
			}
			effA := A * cov / 255 * ga / 255
			if effA > 0 {
				s0, s1, s2 := orderPremul(R, G, B, effA)
				blendPixel(r.fb.Pix[i:i+4:i+4], s0, s1, s2, effA)
			}
			i += 4
		}
	}
}

// gradientRow returns the straight-RGBA gradient color for device row y, sampled
// over the full surface rect (Color1 at top, Color2 at bottom).
func gradientRow(full image.Rectangle, y int, c1, c2 color.NRGBA) (R, G, B, A uint32) {
	t := (float32(y-full.Min.Y) + 0.5) / float32(full.Dy())
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return lerp8(c1.R, c2.R, t), lerp8(c1.G, c2.G, t), lerp8(c1.B, c2.B, t), lerp8(c1.A, c2.A, t)
}

func (r *SoftRenderer) blendCornerSolid(box image.Rectangle, cm *cornerMask, flipH, flipV bool, c color.NRGBA) {
	r.drawCorner(box, cm, flipH, flipV, c, c, false, image.Rectangle{})
}

func (r *SoftRenderer) gradientCorner(cp *cornerPlace, full image.Rectangle, cm *cornerMask, c1, c2 color.NRGBA) {
	r.drawCorner(cp.rect, cm, cp.flipH, cp.flipV, c1, c2, true, full)
}

func (r *SoftRenderer) gradientArea2D(area image.Rectangle, ge gradEval, c1, c2 color.NRGBA) {
	area = area.Intersect(r.clip.rect)
	if area.Empty() {
		return
	}
	cr := r.clip.rect
	cmask := r.clipMaskFor(area)
	cstride := cr.Dx()
	ga := r.galpha()
	for y := area.Min.Y; y < area.Max.Y; y++ {
		py := float32(y) + 0.5
		i := y*r.fb.Stride + area.Min.X*4
		ci := 0
		if cmask != nil {
			ci = (y-cr.Min.Y)*cstride + (area.Min.X - cr.Min.X)
		}
		for x := area.Min.X; x < area.Max.X; x++ {
			t := ge.evalT(float32(x)+0.5, py)
			A := lerp8(c1.A, c2.A, t)
			cov := uint32(255)
			if cmask != nil {
				cov = uint32(cmask[ci])
				ci++
			}
			if effA := A * cov / 255 * ga / 255; effA > 0 {
				R := lerp8(c1.R, c2.R, t)
				G := lerp8(c1.G, c2.G, t)
				B := lerp8(c1.B, c2.B, t)
				s0, s1, s2 := orderPremul(R, G, B, effA)
				blendPixel(r.fb.Pix[i:i+4:i+4], s0, s1, s2, effA)
			}
			i += 4
		}
	}
}

func (r *SoftRenderer) gradientCorner2D(cp *cornerPlace, ge gradEval, cm *cornerMask, c1, c2 color.NRGBA) {
	if cm == nil {
		return
	}
	box := cp.rect
	area := box.Intersect(r.clip.rect)
	if area.Empty() {
		return
	}
	dim := cm.dim
	cmask := r.clipMaskFor(area)
	cr := r.clip.rect
	cstride := cr.Dx()
	ga := r.galpha()
	bx := box.Min.X

	for y := area.Min.Y; y < area.Max.Y; y++ {
		j := y - box.Min.Y
		if cp.flipV {
			j = dim - 1 - j
		}
		nzLo, nzHi := int(cm.nzLo[j]), int(cm.nzHi[j])
		if nzHi <= nzLo {
			continue
		}
		dLo, dHi := mapSpan(bx, dim, nzLo, nzHi, cp.flipH)
		if dLo < area.Min.X {
			dLo = area.Min.X
		}
		if dHi > area.Max.X {
			dHi = area.Max.X
		}
		if dLo >= dHi {
			continue
		}
		row := cm.pix[j*dim:]
		py := float32(y) + 0.5
		ii, step := canonIndex(bx, dim, dLo, cp.flipH)
		ci := 0
		if cmask != nil {
			ci = (y-cr.Min.Y)*cstride + (dLo - cr.Min.X)
		}
		i := y*r.fb.Stride + dLo*4
		for x := dLo; x < dHi; x++ {
			cov := uint32(row[ii])
			if cmask != nil {
				cov = cov * uint32(cmask[ci]) / 255
				ci++
			}
			if cov > 0 {
				t := ge.evalT(float32(x)+0.5, py)
				A := lerp8(c1.A, c2.A, t)
				if effA := A * cov / 255 * ga / 255; effA > 0 {
					R := lerp8(c1.R, c2.R, t)
					G := lerp8(c1.G, c2.G, t)
					B := lerp8(c1.B, c2.B, t)
					s0, s1, s2 := orderPremul(R, G, B, effA)
					blendPixel(r.fb.Pix[i:i+4:i+4], s0, s1, s2, effA)
				}
			}
			ii += step
			i += 4
		}
	}
}

// drawCorner blends a corner coverage mask, tinted by a solid color (gradient
// false) or a vertical gradient over `full` (gradient true). It uses the mask's
// per-row spans so the empty region is skipped entirely and the fully-covered run
// is a straight write (or a constant-color blend) — only the antialiased arc takes
// the per-pixel coverage blend. Output is identical to a full per-pixel loop; this
// only avoids touching pixels whose contribution is 0 or whose coverage is 255.
//
// When a clip coverage mask actually applies to this corner (rare — only corners
// that overlap the clip's own corners), coverage varies per pixel, so it falls
// back to a per-pixel loop bounded by the nonzero span.
func (r *SoftRenderer) drawCorner(box image.Rectangle, cm *cornerMask, flipH, flipV bool, c1, c2 color.NRGBA, gradient bool, full image.Rectangle) {
	if cm == nil {
		return
	}
	area := box.Intersect(r.clip.rect)
	if area.Empty() {
		return
	}
	dim := cm.dim
	cmask := r.clipMaskFor(area)
	cr := r.clip.rect
	cstride := cr.Dx()
	ga := r.galpha()
	bx := box.Min.X

	R, G, B, A := uint32(c1.R), uint32(c1.G), uint32(c1.B), uint32(c1.A)
	if !gradient && A == 0 {
		return
	}

	for y := area.Min.Y; y < area.Max.Y; y++ {
		if gradient {
			R, G, B, A = gradientRow(full, y, c1, c2)
			if A == 0 {
				continue
			}
		}
		j := y - box.Min.Y
		if flipV {
			j = dim - 1 - j
		}
		nzLo, nzHi := int(cm.nzLo[j]), int(cm.nzHi[j])
		if nzHi <= nzLo {
			continue // empty row
		}
		row := cm.pix[j*dim:]
		base := y * r.fb.Stride

		dLo, dHi := mapSpan(bx, dim, nzLo, nzHi, flipH)
		if dLo < area.Min.X {
			dLo = area.Min.X
		}
		if dHi > area.Max.X {
			dHi = area.Max.X
		}
		if dLo >= dHi {
			continue
		}

		if cmask != nil {
			// Clip coverage varies per pixel: bounded per-pixel loop over nonzero span.
			ii, step := canonIndex(bx, dim, dLo, flipH)
			ci := (y-cr.Min.Y)*cstride + (dLo - cr.Min.X)
			i := base + dLo*4
			for x := dLo; x < dHi; x++ {
				cov := uint32(row[ii]) * uint32(cmask[ci]) / 255
				if effA := A * cov / 255 * ga / 255; effA > 0 {
					s0, s1, s2 := orderPremul(R, G, B, effA)
					blendPixel(r.fb.Pix[i:i+4:i+4], s0, s1, s2, effA)
				}
				ii += step
				ci++
				i += 4
			}
			continue
		}

		// Full-coverage run [dfLo,dfHi) within the nonzero span: constant color.
		dfLo, dfHi := dHi, dHi
		if fLo, fHi := int(cm.fLo[j]), int(cm.fHi[j]); fHi > fLo {
			dfLo, dfHi = mapSpan(bx, dim, fLo, fHi, flipH)
			if dfLo < dLo {
				dfLo = dLo
			}
			if dfHi > dHi {
				dfHi = dHi
			}
			if dfHi < dfLo {
				dfLo, dfHi = dHi, dHi
			}
		}

		if dfLo > dLo { // left antialiased edge
			ii, step := canonIndex(bx, dim, dLo, flipH)
			r.cornerAARun(base, dLo, dfLo, ii, step, row, R, G, B, A, ga)
		}
		if dfHi > dfLo { // fully covered run
			fullA := A * ga / 255
			i := base + dfLo*4
			if fullA == 255 {
				s0, s1, s2 := orderPremul(R, G, B, 255)
				c0, c1, c2 := byte(s0), byte(s1), byte(s2)
				for x := dfLo; x < dfHi; x++ {
					r.fb.Pix[i] = c0
					r.fb.Pix[i+1] = c1
					r.fb.Pix[i+2] = c2
					r.fb.Pix[i+3] = 0xff
					i += 4
				}
			} else {
				s0, s1, s2 := orderPremul(R, G, B, fullA)
				for x := dfLo; x < dfHi; x++ {
					blendPixel(r.fb.Pix[i:i+4:i+4], s0, s1, s2, fullA)
					i += 4
				}
			}
		}
		if dHi > dfHi { // right antialiased edge
			ii, step := canonIndex(bx, dim, dfHi, flipH)
			r.cornerAARun(base, dfHi, dHi, ii, step, row, R, G, B, A, ga)
		}
	}
}

// cornerAARun blends one antialiased run of a corner row: device columns [xLo,xHi),
// reading coverage from row starting at canonical index ii0 and stepping by step
// (+1 normal, -1 when the corner is horizontally flipped) — no per-pixel flip branch.
func (r *SoftRenderer) cornerAARun(base, xLo, xHi, ii0, step int, row []byte, R, G, B, A, ga uint32) {
	ii := ii0
	i := base + xLo*4
	for x := xLo; x < xHi; x++ {
		if cov := uint32(row[ii]); cov != 0 {
			if effA := A * cov / 255 * ga / 255; effA > 0 {
				s0, s1, s2 := orderPremul(R, G, B, effA)
				blendPixel(r.fb.Pix[i:i+4:i+4], s0, s1, s2, effA)
			}
		}
		ii += step
		i += 4
	}
}

// mapSpan maps a canonical x-range [lo,hi) to device columns, accounting for a
// horizontal flip; canonIndex gives the canonical index and step for device column x.
func mapSpan(bx, dim, lo, hi int, flipH bool) (int, int) {
	if flipH {
		return bx + dim - hi, bx + dim - lo
	}
	return bx + lo, bx + hi
}

func canonIndex(bx, dim, x int, flipH bool) (ii, step int) {
	if flipH {
		return dim - 1 - (x - bx), -1
	}
	return x - bx, 1
}

// blitPremul composites a premultiplied source already in destination channel
// order (from scaledImage) into the framebuffer over dest, honoring clip and group alpha.
func (r *SoftRenderer) blitPremul(dest image.Rectangle, src *image.RGBA, opaque bool) {
	area := dest.Intersect(r.clip.rect)
	if area.Empty() {
		return
	}
	cr := r.clip.rect
	cmask := r.clipMaskFor(area)
	cstride := cr.Dx()
	ga := r.galpha()
	sb := src.Bounds().Min

	// Opaque screenshots and photos need no compositing when the active clip is
	// rectangular and group alpha is full. Copy complete row spans instead of
	// doing four integer blends per pixel.
	if opaque && cmask == nil && ga == 255 {
		n := area.Dx() * 4
		for y := area.Min.Y; y < area.Max.Y; y++ {
			di := y*r.fb.Stride + area.Min.X*4
			si := src.PixOffset(sb.X+area.Min.X-dest.Min.X, sb.Y+y-dest.Min.Y)
			copy(r.fb.Pix[di:di+n], src.Pix[si:si+n])
		}
		return
	}

	for y := area.Min.Y; y < area.Max.Y; y++ {
		i := y*r.fb.Stride + area.Min.X*4
		sp := src.PixOffset(sb.X+area.Min.X-dest.Min.X, sb.Y+y-dest.Min.Y)
		ci := 0
		if cmask != nil {
			ci = (y-cr.Min.Y)*cstride + (area.Min.X - cr.Min.X)
		}
		for x := area.Min.X; x < area.Max.X; x++ {
			// src is already in destination channel order (see scaledImage).
			s0 := uint32(src.Pix[sp])
			s1 := uint32(src.Pix[sp+1])
			s2 := uint32(src.Pix[sp+2])
			sa := uint32(src.Pix[sp+3])
			f := ga
			if cmask != nil {
				f = f * uint32(cmask[ci]) / 255
				ci++
			}
			if f != 255 {
				s0 = s0 * f / 255
				s1 = s1 * f / 255
				s2 = s2 * f / 255
				sa = sa * f / 255
			}
			if sa > 0 {
				blendPixel(r.fb.Pix[i:i+4:i+4], s0, s1, s2, sa)
			}
			sp += 4
			i += 4
		}
	}
}

func lerp8(a, b uint8, t float32) uint32 {
	return uint32(float32(a) + (float32(b)-float32(a))*t + 0.5)
}

// -----------------------------------------------------------------------------
//  Clip stack
// -----------------------------------------------------------------------------

// pushClip intersects the current clip with the surface's rect. The fast path is
// a scissor-rect intersection (no mask) for a square clip with a square parent;
// a rounded clip (or any rounded clip nested inside another) maintains a per-pixel
// coverage mask so content does not bleed into the corners.
func (r *SoftRenderer) pushClip(s *Surface) {
	r.clipStack = append(r.clipStack, r.clip)

	dr := r.devRect(s.Rect)
	newRect := r.clip.rect.Intersect(dr) // r.clip.rect is already within the buffer
	parent := r.clip

	if newRect.Empty() {
		r.clip = clipState{rect: newRect}
		return
	}

	if s.Corners == (Vec4{}) {
		if parent.mask == nil {
			r.clip = clipState{rect: newRect} // pure scissor rect
			return
		}
		// Square clip inside a coverage clip. If the parent is corner-only and the
		// new rect avoids every parent corner, the result is a plain rect — the
		// common case of square scroll content inside a rounded scroll view.
		var corners [4]image.Rectangle
		parentCornerOnly := parent.corners != nil && parent.corners.cornerOnly
		if parentCornerOnly {
			any := false
			for i := range parent.corners.squares {
				sq := parent.corners.squares[i].Intersect(newRect)
				corners[i] = sq
				if !sq.Empty() {
					any = true
				}
			}
			if !any {
				r.clip = clipState{rect: newRect} // pure rect: no corner survives
				return
			}
		}
		// Otherwise crop the parent coverage to newRect.
		w, h := newRect.Dx(), newRect.Dy()
		m := r.clipBuf(w * h)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				m[y*w+x] = clipCoverage(&parent, newRect.Min.X+x, newRect.Min.Y+y)
			}
		}
		r.clip = clipState{rect: newRect, mask: m, corners: &clipCorners{squares: corners, cornerOnly: parentCornerOnly}}
		return
	}

	// Rounded clip: build the per-pixel coverage mask over newRect from the cached
	// corner masks instead of rasterizing the whole path every frame. The interior
	// is fully visible (255); only the four corner squares carry the antialiased
	// quarter-disk coverage (0 in the cut, 255 inside). This is the same corner
	// cache used by fills, so a scroll container's rounded clip costs four small
	// stamps + a memset, not a full-window vector rasterization. We also record the
	// corner squares so draws that avoid them skip the mask entirely (clipMaskFor).
	w, h := newRect.Dx(), newRect.Dy()
	m := r.clipBuf(w * h)
	fillByte(m, 255) // fully-visible interior; corners stamped below
	var corners [4]image.Rectangle
	_, nc := r.decompose(dr, s.Corners) // corner squares in device coords (dr-relative)
	for k := 0; k < nc; k++ {
		cp := r.cornerBuf[k]
		cm := fillCornerMask(cp.rad)
		if cm == nil {
			continue
		}
		sq := cp.rect.Intersect(newRect)
		corners[k] = sq
		for y := sq.Min.Y; y < sq.Max.Y; y++ {
			jj := y - cp.rect.Min.Y
			if cp.flipV {
				jj = cp.rad - 1 - jj
			}
			row := jj * cm.dim
			for x := sq.Min.X; x < sq.Max.X; x++ {
				ii := x - cp.rect.Min.X
				if cp.flipH {
					ii = cp.rad - 1 - ii
				}
				m[(y-newRect.Min.Y)*w+(x-newRect.Min.X)] = cm.pix[row+ii]
			}
		}
	}
	// A rounded clip alone is corner-only. Nesting inside another coverage clip
	// reduces the interior too, so the result is no longer corner-only (rare).
	cornerOnly := parent.mask == nil
	if parent.mask != nil {
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				idx := y*w + x
				m[idx] = byte(uint32(m[idx]) * uint32(clipCoverage(&parent, newRect.Min.X+x, newRect.Min.Y+y)) / 255)
			}
		}
	}
	r.clip = clipState{rect: newRect, mask: m, corners: &clipCorners{squares: corners, cornerOnly: cornerOnly}}
}

// clipMaskFor returns the per-pixel clip coverage that applies to a draw confined
// to area, or nil if the clip is a plain rectangle there. A corner-only clip (a
// rounded clip whose coverage is 255 except in its corner squares) returns nil for
// any draw that avoids those corners — so interior content takes the fast,
// mask-free path even while a rounded clip is active. area must already be clamped
// to r.clip.rect by the caller.
func (r *SoftRenderer) clipMaskFor(area image.Rectangle) []byte {
	cs := &r.clip
	if cs.mask == nil {
		return nil
	}
	if cs.corners != nil && cs.corners.cornerOnly {
		for i := range cs.corners.squares {
			if cs.corners.squares[i].Overlaps(area) {
				return cs.mask
			}
		}
		return nil
	}
	return cs.mask
}

// clipBuf returns a reusable coverage buffer of length n for the current clip
// depth. One buffer per depth is enough because at most one clip mask is live per
// depth at any time; reusing them keeps rounded clips allocation-free across frames.
func (r *SoftRenderer) clipBuf(n int) []byte {
	d := len(r.clipStack) // parent already pushed; index by the new clip's depth
	for len(r.clipMaskArena) <= d {
		r.clipMaskArena = append(r.clipMaskArena, nil)
	}
	b := r.clipMaskArena[d]
	if cap(b) < n {
		b = make([]byte, n)
		r.clipMaskArena[d] = b
	}
	return b[:n]
}

func clipCoverage(cs *clipState, x, y int) byte {
	if x < cs.rect.Min.X || x >= cs.rect.Max.X || y < cs.rect.Min.Y || y >= cs.rect.Max.Y {
		return 0
	}
	if cs.mask == nil {
		return 255
	}
	return cs.mask[(y-cs.rect.Min.Y)*cs.rect.Dx()+(x-cs.rect.Min.X)]
}
