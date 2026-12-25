package shirei

import (
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"math"

	"github.com/cespare/xxhash/v2"
	"golang.org/x/image/vector"
)

// PathOpKind identifies a single command in a 2D vector Path.
type PathOpKind uint8

const (
	PathMoveTo PathOpKind = iota
	PathLineTo
	PathQuadTo
	PathCubicTo
	PathClose
)

// Path is a reusable, allocation-free-on-Reset 2D vector path builder in
// logical coordinates.
type Path struct {
	verbs          []PathOpKind
	coords         []float32
	curX, curY     float32
	startX, startY float32
	hasCur         bool
}

// Reset clears the path while retaining its backing buffers for reuse.
func (p *Path) Reset() {
	p.verbs = p.verbs[:0]
	p.coords = p.coords[:0]
	p.curX, p.curY = 0, 0
	p.startX, p.startY = 0, 0
	p.hasCur = false
}

// MoveTo starts a new subpath at (x, y).
func (p *Path) MoveTo(x, y float32) {
	p.verbs = append(p.verbs, PathMoveTo)
	p.coords = append(p.coords, x, y)
	p.curX, p.curY = x, y
	p.startX, p.startY = x, y
	p.hasCur = true
}

// LineTo appends a line segment to (x, y). If no subpath is active, starts at (x, y).
func (p *Path) LineTo(x, y float32) {
	if !p.hasCur {
		p.MoveTo(x, y)
		return
	}
	p.verbs = append(p.verbs, PathLineTo)
	p.coords = append(p.coords, x, y)
	p.curX, p.curY = x, y
}

// QuadTo appends a quadratic Bezier curve with control point (cx, cy) ending at (x, y).
func (p *Path) QuadTo(cx, cy, x, y float32) {
	if !p.hasCur {
		p.MoveTo(cx, cy)
	}
	p.verbs = append(p.verbs, PathQuadTo)
	p.coords = append(p.coords, cx, cy, x, y)
	p.curX, p.curY = x, y
}

// CubicTo appends a cubic Bezier curve with control points (c1x, c1y), (c2x, c2y) ending at (x, y).
func (p *Path) CubicTo(c1x, c1y, c2x, c2y, x, y float32) {
	if !p.hasCur {
		p.MoveTo(c1x, c1y)
	}
	p.verbs = append(p.verbs, PathCubicTo)
	p.coords = append(p.coords, c1x, c1y, c2x, c2y, x, y)
	p.curX, p.curY = x, y
}

// Close closes the current subpath back to its starting point.
func (p *Path) Close() {
	if !p.hasCur {
		return
	}
	p.verbs = append(p.verbs, PathClose)
	p.curX, p.curY = p.startX, p.startY
}

// Rect appends a closed axis-aligned rectangle subpath.
func (p *Path) Rect(x, y, w, h float32) {
	if w <= 0 || h <= 0 {
		return
	}
	p.MoveTo(x, y)
	p.LineTo(x+w, y)
	p.LineTo(x+w, y+h)
	p.LineTo(x, y+h)
	p.Close()
}

// RoundRect appends a closed rounded rectangle subpath with uniform corner radius r.
func (p *Path) RoundRect(x, y, w, h, r float32) {
	p.RoundRect4(x, y, w, h, N4(r))
}

// RoundRect4 appends a closed rounded rectangle subpath with per-corner radii
// (top-left, top-right, bottom-right, bottom-left).
func (p *Path) RoundRect4(x, y, w, h float32, corners Vec4) {
	if w <= 0 || h <= 0 {
		return
	}
	maxR := min(w, h) * 0.5
	clampR := func(r float32) float32 {
		if r < 0 {
			return 0
		}
		if r > maxR {
			return maxR
		}
		return r
	}
	tl, tr, br, bl := clampR(corners[0]), clampR(corners[1]), clampR(corners[2]), clampR(corners[3])
	if tl == 0 && tr == 0 && br == 0 && bl == 0 {
		p.Rect(x, y, w, h)
		return
	}
	const k = 0.5522847498307936
	const ik = 1 - k
	e, s := x+w, y+h
	p.MoveTo(x+tl, y)
	p.LineTo(e-tr, y)
	if tr > 0 {
		p.CubicTo(e-tr*ik, y, e, y+tr*ik, e, y+tr)
	}
	p.LineTo(e, s-br)
	if br > 0 {
		p.CubicTo(e, s-br*ik, e-br*ik, s, e-br, s)
	}
	p.LineTo(x+bl, s)
	if bl > 0 {
		p.CubicTo(x+bl*ik, s, x, s-bl*ik, x, s-bl)
	}
	p.LineTo(x, y+tl)
	if tl > 0 {
		p.CubicTo(x, y+tl*ik, x+tl*ik, y, x+tl, y)
	}
	p.Close()
}

// Circle appends a closed circle subpath centered at (cx, cy) with radius r.
func (p *Path) Circle(cx, cy, r float32) {
	p.Ellipse(cx, cy, r, r)
}

// Ellipse appends a closed ellipse subpath centered at (cx, cy) with semi-axes (rx, ry).
func (p *Path) Ellipse(cx, cy, rx, ry float32) {
	if rx <= 0 || ry <= 0 {
		return
	}
	const k = 0.5522847498307936
	krx, kry := k*rx, k*ry
	p.MoveTo(cx, cy-ry)
	p.CubicTo(cx+krx, cy-ry, cx+rx, cy-kry, cx+rx, cy)
	p.CubicTo(cx+rx, cy+kry, cx+krx, cy+ry, cx, cy+ry)
	p.CubicTo(cx-krx, cy+ry, cx-rx, cy+kry, cx-rx, cy)
	p.CubicTo(cx-rx, cy-kry, cx-krx, cy-ry, cx, cy-ry)
	p.Close()
}

// Arc appends a circular arc centered at (cx, cy) with radius r starting at
// startAngle (radians, 0 = +X, clockwise in Y-down screen coordinates) sweeping
// by sweepAngle radians, decomposed into <= pi/2 cubic Bezier segments.
func (p *Path) Arc(cx, cy, r, startAngle, sweepAngle float32) {
	if r <= 0 || sweepAngle == 0 {
		return
	}
	const maxSweep = math.Pi * 0.5
	absSweep := math.Abs(float64(sweepAngle))
	if absSweep > 2*math.Pi {
		absSweep = 2 * math.Pi
		if sweepAngle < 0 {
			sweepAngle = -2 * math.Pi
		} else {
			sweepAngle = 2 * math.Pi
		}
	}
	segs := int(math.Ceil(absSweep / maxSweep))
	if segs < 1 {
		segs = 1
	}
	dTheta := float64(sweepAngle) / float64(segs)
	alpha := float64(4.0/3.0) * math.Tan(dTheta*0.25)

	a0 := float64(startAngle)
	x0 := cx + r*float32(math.Cos(a0))
	y0 := cy + r*float32(math.Sin(a0))
	if !p.hasCur {
		p.MoveTo(x0, y0)
	} else {
		p.LineTo(x0, y0)
	}
	for i := 0; i < segs; i++ {
		a1 := a0 + dTheta
		cos0, sin0 := math.Cos(a0), math.Sin(a0)
		cos1, sin1 := math.Cos(a1), math.Sin(a1)
		c1x := cx + r*float32(cos0-alpha*sin0)
		c1y := cy + r*float32(sin0+alpha*cos0)
		c2x := cx + r*float32(cos1+alpha*sin1)
		c2y := cy + r*float32(sin1-alpha*cos1)
		x1 := cx + r*float32(cos1)
		y1 := cy + r*float32(sin1)
		p.CubicTo(c1x, c1y, c2x, c2y, x1, y1)
		a0 = a1
	}
}

// LineCap controls how open stroke endpoints are terminated.
type LineCap uint8

const (
	CapButt LineCap = iota
	CapRound
	CapSquare
)

// LineJoin controls how consecutive stroke segments meet at a corner.
type LineJoin uint8

const (
	JoinMiter LineJoin = iota
	JoinRound
	JoinBevel
)

// StrokeStyle configures stroke width, color, caps, joins, and dash pattern.
type StrokeStyle struct {
	Width      float32
	Color      Vec4 // HSLA
	Cap        LineCap
	Join       LineJoin
	MiterLimit float32   // 0 -> default 4
	Dash       []float32 // alternating dash, gap lengths in logical px
	DashOffset float32
}

type vectorCmdKind uint8

const (
	vecCmdClear vectorCmdKind = iota
	vecCmdFill
	vecCmdStroke
)

type vectorCmd struct {
	kind       vectorCmdKind
	color      color.NRGBA
	verbStart  int
	verbEnd    int
	coordStart int
	coordEnd   int
	width      float32
	cap        LineCap
	join       LineJoin
	miterLimit float32
	dashStart  int
	dashEnd    int
	dashOffset float32
}

// VectorCanvas records immediate-mode 2D vector drawing commands inside
// DrawCanvas / DrawCanvasExt and hashes them live for automatic bitmap caching.
type VectorCanvas struct {
	size        Vec2
	scale       float32
	devW, devH  int
	digest      *xxhash.Digest
	cmds        []vectorCmd
	verbs       []PathOpKind
	coords      []float32
	dashes      []float32
	scratchPath Path
	hashBuf     [32]byte
}

func (c *VectorCanvas) reset(size Vec2, devW, devH int, scale float32) {
	c.size = size
	c.devW = devW
	c.devH = devH
	c.scale = scale
	c.cmds = c.cmds[:0]
	c.verbs = c.verbs[:0]
	c.coords = c.coords[:0]
	c.dashes = c.dashes[:0]
	if c.digest == nil {
		c.digest = xxhash.New()
	} else {
		c.digest.Reset()
	}
	binary.LittleEndian.PutUint32(c.hashBuf[0:4], uint32(devW))
	binary.LittleEndian.PutUint32(c.hashBuf[4:8], uint32(devH))
	binary.LittleEndian.PutUint32(c.hashBuf[8:12], math.Float32bits(scale))
	_, _ = c.digest.Write(c.hashBuf[:12])
}

func (c *VectorCanvas) hashU32(v uint32) {
	binary.LittleEndian.PutUint32(c.hashBuf[:4], v)
	_, _ = c.digest.Write(c.hashBuf[:4])
}

func (c *VectorCanvas) hashF32Slice(fs []float32) {
	c.hashU32(uint32(len(fs)))
	for _, f := range fs {
		c.hashU32(math.Float32bits(f))
	}
}

func (c *VectorCanvas) hashPath(p *Path) {
	c.hashU32(uint32(len(p.verbs)))
	for _, v := range p.verbs {
		c.hashBuf[0] = byte(v)
		_, _ = c.digest.Write(c.hashBuf[:1])
	}
	c.hashF32Slice(p.coords)
}

// Size returns the logical size of the canvas.
func (c *VectorCanvas) Size() Vec2 {
	return c.size
}

// Clear fills the entire canvas with col (HSLA), replacing prior pixels.
func (c *VectorCanvas) Clear(col Vec4) {
	nrgba := HSLAColor(col)
	c.cmds = append(c.cmds, vectorCmd{
		kind:  vecCmdClear,
		color: nrgba,
	})
	c.hashBuf[0] = byte(vecCmdClear)
	c.hashBuf[1] = nrgba.R
	c.hashBuf[2] = nrgba.G
	c.hashBuf[3] = nrgba.B
	c.hashBuf[4] = nrgba.A
	_, _ = c.digest.Write(c.hashBuf[:5])
}

// Fill fills p with col (HSLA) using the non-zero winding rule.
func (c *VectorCanvas) Fill(p *Path, col Vec4) {
	if p == nil || len(p.verbs) == 0 {
		return
	}
	nrgba := HSLAColor(col)
	if nrgba.A == 0 {
		return
	}
	v0 := len(c.verbs)
	c.verbs = append(c.verbs, p.verbs...)
	c0 := len(c.coords)
	c.coords = append(c.coords, p.coords...)
	c.cmds = append(c.cmds, vectorCmd{
		kind:       vecCmdFill,
		color:      nrgba,
		verbStart:  v0,
		verbEnd:    len(c.verbs),
		coordStart: c0,
		coordEnd:   len(c.coords),
	})
	c.hashBuf[0] = byte(vecCmdFill)
	c.hashBuf[1] = nrgba.R
	c.hashBuf[2] = nrgba.G
	c.hashBuf[3] = nrgba.B
	c.hashBuf[4] = nrgba.A
	_, _ = c.digest.Write(c.hashBuf[:5])
	c.hashPath(p)
}

// Stroke strokes p with width (logical px) and col (HSLA).
func (c *VectorCanvas) Stroke(p *Path, width float32, col Vec4) {
	c.StrokeExt(p, StrokeStyle{Width: width, Color: col})
}

// StrokeExt strokes p with full StrokeStyle options (caps, joins, miter limit, dashes).
func (c *VectorCanvas) StrokeExt(p *Path, style StrokeStyle) {
	if p == nil || len(p.verbs) == 0 || style.Width <= 0 {
		return
	}
	nrgba := HSLAColor(style.Color)
	if nrgba.A == 0 {
		return
	}
	v0 := len(c.verbs)
	c.verbs = append(c.verbs, p.verbs...)
	c0 := len(c.coords)
	c.coords = append(c.coords, p.coords...)
	d0 := len(c.dashes)
	if len(style.Dash) > 0 {
		c.dashes = append(c.dashes, style.Dash...)
	}
	c.cmds = append(c.cmds, vectorCmd{
		kind:       vecCmdStroke,
		color:      nrgba,
		verbStart:  v0,
		verbEnd:    len(c.verbs),
		coordStart: c0,
		coordEnd:   len(c.coords),
		width:      style.Width,
		cap:        style.Cap,
		join:       style.Join,
		miterLimit: style.MiterLimit,
		dashStart:  d0,
		dashEnd:    len(c.dashes),
		dashOffset: style.DashOffset,
	})
	c.hashBuf[0] = byte(vecCmdStroke)
	c.hashBuf[1] = nrgba.R
	c.hashBuf[2] = nrgba.G
	c.hashBuf[3] = nrgba.B
	c.hashBuf[4] = nrgba.A
	c.hashBuf[5] = byte(style.Cap)
	c.hashBuf[6] = byte(style.Join)
	binary.LittleEndian.PutUint32(c.hashBuf[8:12], math.Float32bits(style.Width))
	binary.LittleEndian.PutUint32(c.hashBuf[12:16], math.Float32bits(style.MiterLimit))
	binary.LittleEndian.PutUint32(c.hashBuf[16:20], math.Float32bits(style.DashOffset))
	_, _ = c.digest.Write(c.hashBuf[:20])
	c.hashF32Slice(style.Dash)
	c.hashPath(p)
}

// Line draws a straight stroked line segment from (x1, y1) to (x2, y2).
func (c *VectorCanvas) Line(x1, y1, x2, y2, width float32, col Vec4) {
	c.scratchPath.Reset()
	c.scratchPath.MoveTo(x1, y1)
	c.scratchPath.LineTo(x2, y2)
	c.Stroke(&c.scratchPath, width, col)
}

// FillRect fills an axis-aligned rectangle.
func (c *VectorCanvas) FillRect(x, y, w, h float32, col Vec4) {
	c.scratchPath.Reset()
	c.scratchPath.Rect(x, y, w, h)
	c.Fill(&c.scratchPath, col)
}

// FillRoundRect fills a rounded rectangle with uniform radius r.
func (c *VectorCanvas) FillRoundRect(x, y, w, h, r float32, col Vec4) {
	c.scratchPath.Reset()
	c.scratchPath.RoundRect(x, y, w, h, r)
	c.Fill(&c.scratchPath, col)
}

// FillCircle fills a circle centered at (cx, cy) with radius r.
func (c *VectorCanvas) FillCircle(cx, cy, r float32, col Vec4) {
	c.scratchPath.Reset()
	c.scratchPath.Circle(cx, cy, r)
	c.Fill(&c.scratchPath, col)
}

// StrokeCircle strokes a circle centered at (cx, cy) with radius r.
func (c *VectorCanvas) StrokeCircle(cx, cy, r, width float32, col Vec4) {
	c.scratchPath.Reset()
	c.scratchPath.Circle(cx, cy, r)
	c.Stroke(&c.scratchPath, width, col)
}

type canvasImageKey struct {
	node *identNode
}

type sharedCanvasImageKey struct {
	assetKey string
	devW     int
	devH     int
	scale    float32
}

type canvasCache struct {
	id       ImageId
	assetKey string
	hash     uint64
	devW     int
	devH     int
	scale    float32
}

// DrawCanvas renders immediate-mode 2D vector art inside a fixed-size container.
//
// key is a sibling container identity key (passed to ContainerWithKey), NOT a
// shared asset cache key: each mounted container instance owns its own bitmap
// slot in the image registry. For identical vector art reused across multiple
// containers or cards, use DrawSharedCanvas / DrawSharedCanvasExt instead.
//
// Rasterization is HiDPI-aware and automatically cached by content hash + device
// size; steady frames incur zero re-rasterization and zero heap allocations.
func DrawCanvas(key any, size Vec2, fn func(*VectorCanvas)) {
	DrawCanvasExt(key, Attrs(FixSizeVec(size)), fn)
}

// DrawCanvasExt renders immediate-mode 2D vector art inside a container with
// custom layout/visual attributes (such as Grow, Expand, Corners, Border, or Background).
//
// key is a sibling container identity key (passed to ContainerWithKey), NOT a
// shared asset cache key: each mounted container instance owns its own bitmap
// slot. Use DrawSharedCanvasExt to share one bitmap across multiple containers.
func DrawCanvasExt(key any, attrs AttrSet, fn func(*VectorCanvas)) {
	drawCanvas(key, "", attrs, fn)
}

// DrawSharedCanvas renders immediate-mode 2D vector art inside a fixed-size
// container backed by a shared bitmap cache keyed by (assetKey, device size,
// scale). Multiple containers using the same assetKey and drawing identical art
// share one RGBA bitmap and one GPU texture. When fn's recorded commands change,
// the shared bitmap re-rasterizes cleanly; when all referencing containers
// unmount, the shared entry is reclaimed automatically by the image sweep.
//
// Distinct artwork must use distinct assetKeys. Multiple DrawSharedCanvas calls
// with the same assetKey may appear as direct siblings under the same parent.
func DrawSharedCanvas(assetKey string, size Vec2, fn func(*VectorCanvas)) {
	DrawSharedCanvasExt(nil, assetKey, Attrs(FixSizeVec(size)), fn)
}

// DrawSharedCanvasExt renders immediate-mode 2D vector art inside a container
// with explicit sibling identity containerKey (nil for positional identity) and
// custom layout/visual attrs, sharing its rasterized bitmap across all
// containers that pass the same assetKey at the same device size and scale.
func DrawSharedCanvasExt(containerKey any, assetKey string, attrs AttrSet, fn func(*VectorCanvas)) {
	drawCanvas(containerKey, assetKey, attrs, fn)
}

func drawCanvas(containerKey any, assetKey string, attrs AttrSet, fn func(*VectorCanvas)) {
	ContainerWithKey(containerKey, attrs, func() {
		if ui.inMeasure || fn == nil {
			return
		}
		var size Vec2
		c := ui.current
		if c.MinSize[0] > 0 && c.MinSize[0] == c.MaxSize[0] &&
			c.MinSize[1] > 0 && c.MinSize[1] == c.MaxSize[1] {
			size = c.MinSize
		} else {
			size = GetResolvedSize()
		}
		if size[0] < 1 || size[1] < 1 {
			return
		}
		scale := ui.Host.WindowScale
		if scale <= 0 {
			scale = 1
		}
		devW := max(1, int(Roundf32(size[0]*scale)))
		devH := max(1, int(Roundf32(size[1]*scale)))

		if ui.vectorScratch == nil {
			ui.vectorScratch = &VectorCanvas{}
		}
		vc := ui.vectorScratch
		vc.reset(size, devW, devH, scale)
		fn(vc)
		contentHash := vc.digest.Sum64()
		if contentHash == 0 {
			contentHash = 1
		}

		cache := Use[canvasCache]("vector-canvas")
		if cache.id != 0 && cache.assetKey == assetKey && cache.hash == contentHash &&
			cache.devW == devW && cache.devH == devH && cache.scale == scale {
			if existing := LookupImage(cache.id); existing != nil &&
				existing.vectorHash == contentHash &&
				existing.vectorAssetKey == assetKey &&
				existing.Config.Width == devW &&
				existing.Config.Height == devH {
				touchImage(cache.id)
				ui.current.Image = cache.id
				ui.current.ImageFit = ImageFitStretch
				return
			}
		}

		var imgKey any
		if assetKey != "" {
			imgKey = sharedCanvasImageKey{
				assetKey: assetKey,
				devW:     devW,
				devH:     devH,
				scale:    scale,
			}
			if id := imageIdForKey(imgKey); id != 0 {
				if existing := LookupImage(id); existing != nil &&
					existing.vectorHash == contentHash &&
					existing.vectorAssetKey == assetKey &&
					existing.Config.Width == devW &&
					existing.Config.Height == devH {
					touchImage(id)
					cache.id = id
					cache.assetKey = assetKey
					cache.hash = contentHash
					cache.devW = devW
					cache.devH = devH
					cache.scale = scale
					ui.current.Image = id
					ui.current.ImageFit = ImageFitStretch
					return
				}
			}
		} else {
			imgKey = canvasImageKey{node: ui.current.node}
		}

		rgba := vc.rasterize()
		data := &ImageData{
			Config: image.Config{
				ColorModel: rgba.ColorModel(),
				Width:      devW,
				Height:     devH,
			},
			RGBA:           *rgba,
			Generation:     nextImageGeneration(),
			vectorHash:     contentHash,
			vectorAssetKey: assetKey,
		}
		id, old := putImage(imgKey, data)
		releaseExternalFrame(old)
		touchImage(id)
		cache.id = id
		cache.assetKey = assetKey
		cache.hash = contentHash
		cache.devW = devW
		cache.devH = devH
		cache.scale = scale
		ui.current.Image = id
		ui.current.ImageFit = ImageFitStretch
	})
}

func clampFloor(v float64, lo, hi int) int {
	f := math.Floor(v)
	if f <= float64(lo) {
		return lo
	}
	if f >= float64(hi) {
		return hi
	}
	return int(f)
}

func clampCeil(v float64, lo, hi int) int {
	c := math.Ceil(v)
	if c <= float64(lo) {
		return lo
	}
	if c >= float64(hi) {
		return hi
	}
	return int(c)
}

// coordsDeviceBBox computes the device-pixel bounding box of all coordinate
// pairs in coords (endpoints and Bezier control points), expanded by pad on
// each side and clamped to [0, devW] x [0, devH].
func coordsDeviceBBox(coords []float32, sc, pad float32, devW, devH int) image.Rectangle {
	if len(coords) < 2 {
		return image.Rectangle{}
	}
	minX, maxX := coords[0], coords[0]
	minY, maxY := coords[1], coords[1]
	for i := 2; i+1 < len(coords); i += 2 {
		x, y := coords[i], coords[i+1]
		if x < minX {
			minX = x
		}
		if x > maxX {
			maxX = x
		}
		if y < minY {
			minY = y
		}
		if y > maxY {
			maxY = y
		}
	}
	if math.IsNaN(float64(minX)) || math.IsNaN(float64(maxX)) ||
		math.IsNaN(float64(minY)) || math.IsNaN(float64(maxY)) {
		return image.Rectangle{}
	}
	x0 := clampFloor(float64(minX*sc)-float64(pad), 0, devW)
	y0 := clampFloor(float64(minY*sc)-float64(pad), 0, devH)
	x1 := clampCeil(float64(maxX*sc)+float64(pad), 0, devW)
	y1 := clampCeil(float64(maxY*sc)+float64(pad), 0, devH)
	if x0 >= x1 || y0 >= y1 {
		return image.Rectangle{}
	}
	return image.Rectangle{Min: image.Point{X: x0, Y: y0}, Max: image.Point{X: x1, Y: y1}}
}

func strokeBBoxPad(cmd *vectorCmd, sc float32) float32 {
	halfW := cmd.width * sc * 0.5
	expand := float32(1.0)
	if cmd.cap == CapSquare {
		expand = math.Sqrt2
	}
	if cmd.join == JoinMiter {
		ml := cmd.miterLimit
		if ml <= 0 {
			ml = 4
		}
		if ml > expand {
			expand = ml
		}
	}
	return float32(math.Ceil(float64(halfW*expand))) + 2
}

func (c *VectorCanvas) rasterize() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, c.devW, c.devH))
	var ras vector.Rasterizer
	var uniform image.Uniform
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
				pix := img.Pix
				for off := 0; off < len(pix); off += 4 {
					pix[off+0] = pr
					pix[off+1] = pg
					pix[off+2] = pb
					pix[off+3] = pa
				}
			}

		case vecCmdFill:
			verbs := c.verbs[cmd.verbStart:cmd.verbEnd]
			coords := c.coords[cmd.coordStart:cmd.coordEnd]
			bbox := coordsDeviceBBox(coords, sc, 2, c.devW, c.devH)
			if bbox.Empty() {
				continue
			}
			ras.Reset(bbox.Dx(), bbox.Dy())
			ras.DrawOp = draw.Over
			traceFillToRasterizer(&ras, verbs, coords, sc, float32(bbox.Min.X), float32(bbox.Min.Y))
			uniform.C = cmd.color
			ras.Draw(img, bbox, &uniform, image.Point{})

		case vecCmdStroke:
			verbs := c.verbs[cmd.verbStart:cmd.verbEnd]
			coords := c.coords[cmd.coordStart:cmd.coordEnd]
			bbox := coordsDeviceBBox(coords, sc, strokeBBoxPad(cmd, sc), c.devW, c.devH)
			if bbox.Empty() {
				continue
			}
			ras.Reset(bbox.Dx(), bbox.Dy())
			ras.DrawOp = draw.Over
			dashes := c.dashes[cmd.dashStart:cmd.dashEnd]
			expandStrokeToRasterizer(&ras, verbs, coords, sc, float32(bbox.Min.X), float32(bbox.Min.Y), cmd.width, cmd.cap, cmd.join, cmd.miterLimit, dashes, cmd.dashOffset)
			uniform.C = cmd.color
			ras.Draw(img, bbox, &uniform, image.Point{})
		}
	}
	return img
}

func traceFillToRasterizer(ras *vector.Rasterizer, verbs []PathOpKind, coords []float32, sc, ox, oy float32) {
	ci := 0
	for _, v := range verbs {
		switch v {
		case PathMoveTo:
			ras.MoveTo(coords[ci]*sc-ox, coords[ci+1]*sc-oy)
			ci += 2
		case PathLineTo:
			ras.LineTo(coords[ci]*sc-ox, coords[ci+1]*sc-oy)
			ci += 2
		case PathQuadTo:
			ras.QuadTo(coords[ci]*sc-ox, coords[ci+1]*sc-oy, coords[ci+2]*sc-ox, coords[ci+3]*sc-oy)
			ci += 4
		case PathCubicTo:
			ras.CubeTo(coords[ci]*sc-ox, coords[ci+1]*sc-oy, coords[ci+2]*sc-ox, coords[ci+3]*sc-oy, coords[ci+4]*sc-ox, coords[ci+5]*sc-oy)
			ci += 6
		case PathClose:
			ras.ClosePath()
		}
	}
}

// -----------------------------------------------------------------------------
//  Pure-Go Stroke Expansion (flatten -> dash -> offset contours + caps/joins)
// -----------------------------------------------------------------------------

type vecSubpath struct {
	pts    []Vec2
	closed bool
}

const strokeFlatTol = float32(0.25) // device px

func appendPointDedup(pts []Vec2, p Vec2) []Vec2 {
	if n := len(pts); n > 0 {
		dx := p[0] - pts[n-1][0]
		dy := p[1] - pts[n-1][1]
		if dx*dx+dy*dy < 1e-6 {
			return pts
		}
	}
	return append(pts, p)
}

func flattenQuad(pts []Vec2, p0, p1, p2 Vec2, depth int) []Vec2 {
	mx := 0.5*(p0[0]+p2[0]) - p1[0]
	my := 0.5*(p0[1]+p2[1]) - p1[1]
	if depth >= 10 || mx*mx+my*my <= strokeFlatTol*strokeFlatTol {
		return appendPointDedup(pts, p2)
	}
	q0 := Vec2{0.5 * (p0[0] + p1[0]), 0.5 * (p0[1] + p1[1])}
	q1 := Vec2{0.5 * (p1[0] + p2[0]), 0.5 * (p1[1] + p2[1])}
	mid := Vec2{0.5 * (q0[0] + q1[0]), 0.5 * (q0[1] + q1[1])}
	pts = flattenQuad(pts, p0, q0, mid, depth+1)
	return flattenQuad(pts, mid, q1, p2, depth+1)
}

func flattenCubic(pts []Vec2, p0, p1, p2, p3 Vec2, depth int) []Vec2 {
	dx, dy := p3[0]-p0[0], p3[1]-p0[1]
	d2 := Absf32((p1[0]-p3[0])*dy - (p1[1]-p3[1])*dx)
	d3 := Absf32((p2[0]-p3[0])*dy - (p2[1]-p3[1])*dx)
	d := d2 + d3
	if depth >= 10 || d*d <= strokeFlatTol*strokeFlatTol*(dx*dx+dy*dy+1e-4) {
		return appendPointDedup(pts, p3)
	}
	p01 := Vec2{0.5 * (p0[0] + p1[0]), 0.5 * (p0[1] + p1[1])}
	p12 := Vec2{0.5 * (p1[0] + p2[0]), 0.5 * (p1[1] + p2[1])}
	p23 := Vec2{0.5 * (p2[0] + p3[0]), 0.5 * (p2[1] + p3[1])}
	p012 := Vec2{0.5 * (p01[0] + p12[0]), 0.5 * (p01[1] + p12[1])}
	p123 := Vec2{0.5 * (p12[0] + p23[0]), 0.5 * (p12[1] + p23[1])}
	mid := Vec2{0.5 * (p012[0] + p123[0]), 0.5 * (p012[1] + p123[1])}
	pts = flattenCubic(pts, p0, p01, p012, mid, depth+1)
	return flattenCubic(pts, mid, p123, p23, p3, depth+1)
}

func flattenPath(verbs []PathOpKind, coords []float32, sc, ox, oy float32) []vecSubpath {
	var subs []vecSubpath
	var cur vecSubpath
	hasCur := false
	flush := func() {
		if hasCur && len(cur.pts) > 0 {
			if cur.closed && len(cur.pts) > 1 {
				first, last := cur.pts[0], cur.pts[len(cur.pts)-1]
				if (last[0]-first[0])*(last[0]-first[0])+(last[1]-first[1])*(last[1]-first[1]) < 1e-6 {
					cur.pts = cur.pts[:len(cur.pts)-1]
				}
			}
			subs = append(subs, cur)
		}
		cur = vecSubpath{}
		hasCur = false
	}

	ci := 0
	for _, v := range verbs {
		switch v {
		case PathMoveTo:
			flush()
			p := Vec2{coords[ci]*sc - ox, coords[ci+1]*sc - oy}
			ci += 2
			cur = vecSubpath{pts: []Vec2{p}}
			hasCur = true
		case PathLineTo:
			p := Vec2{coords[ci]*sc - ox, coords[ci+1]*sc - oy}
			ci += 2
			if !hasCur {
				cur = vecSubpath{pts: []Vec2{p}}
				hasCur = true
			} else {
				cur.pts = appendPointDedup(cur.pts, p)
			}
		case PathQuadTo:
			p1 := Vec2{coords[ci]*sc - ox, coords[ci+1]*sc - oy}
			p2 := Vec2{coords[ci+2]*sc - ox, coords[ci+3]*sc - oy}
			ci += 4
			if hasCur && len(cur.pts) > 0 {
				cur.pts = flattenQuad(cur.pts, cur.pts[len(cur.pts)-1], p1, p2, 0)
			}
		case PathCubicTo:
			p1 := Vec2{coords[ci]*sc - ox, coords[ci+1]*sc - oy}
			p2 := Vec2{coords[ci+2]*sc - ox, coords[ci+3]*sc - oy}
			p3 := Vec2{coords[ci+4]*sc - ox, coords[ci+5]*sc - oy}
			ci += 6
			if hasCur && len(cur.pts) > 0 {
				cur.pts = flattenCubic(cur.pts, cur.pts[len(cur.pts)-1], p1, p2, p3, 0)
			}
		case PathClose:
			if hasCur {
				cur.closed = true
				flush()
			}
		}
	}
	flush()
	return subs
}

func dashSubpaths(subs []vecSubpath, rawDash []float32, offset, sc float32) []vecSubpath {
	pat := make([]float32, 0, len(rawDash)*2)
	var sum float32
	for _, d := range rawDash {
		if d < 0 {
			return subs
		}
		v := d * sc
		pat = append(pat, v)
		sum += v
	}
	if len(pat) == 0 || sum <= 0 {
		return subs
	}
	if len(pat)%2 == 1 {
		pat = append(pat, pat...)
		sum *= 2
	}

	var out []vecSubpath
	for _, sp := range subs {
		n := len(sp.pts)
		if n < 2 {
			continue
		}
		segCount := n - 1
		if sp.closed {
			segCount = n
		}
		off := float32(math.Mod(float64(offset*sc), float64(sum)))
		if off < 0 {
			off += sum
		}
		patIdx := 0
		rem := pat[0]
		for off >= rem && sum > 0 {
			off -= rem
			patIdx = (patIdx + 1) % len(pat)
			rem = pat[patIdx]
		}
		rem -= off
		drawing := patIdx%2 == 0
		var cur []Vec2
		if drawing {
			cur = append(cur, sp.pts[0])
		}

		for si := 0; si < segCount; si++ {
			a := sp.pts[si]
			b := sp.pts[(si+1)%n]
			dx, dy := b[0]-a[0], b[1]-a[1]
			segLen := float32(math.Sqrt(float64(dx*dx + dy*dy)))
			if segLen < 1e-5 {
				continue
			}
			pos := float32(0)
			for pos < segLen {
				avail := segLen - pos
				if avail < rem {
					rem -= avail
					pos = segLen
					if drawing {
						cur = appendPointDedup(cur, b)
					}
					break
				}
				pos += rem
				t := pos / segLen
				pt := Vec2{a[0] + dx*t, a[1] + dy*t}
				if drawing {
					cur = appendPointDedup(cur, pt)
					if len(cur) >= 2 {
						out = append(out, vecSubpath{pts: cur})
					}
					cur = nil
				} else {
					cur = []Vec2{pt}
				}
				patIdx = (patIdx + 1) % len(pat)
				rem = pat[patIdx]
				drawing = patIdx%2 == 0
				if rem <= 1e-6 {
					// Zero-length entry: advance once to avoid infinite loop.
					patIdx = (patIdx + 1) % len(pat)
					rem = pat[patIdx]
					drawing = patIdx%2 == 0
				}
			}
		}
		if drawing && len(cur) >= 2 {
			out = append(out, vecSubpath{pts: cur})
		}
	}
	return out
}

func unitTangent(a, b Vec2) (Vec2, bool) {
	dx, dy := b[0]-a[0], b[1]-a[1]
	l := float32(math.Sqrt(float64(dx*dx + dy*dy)))
	if l < 1e-5 {
		return Vec2{}, false
	}
	return Vec2{dx / l, dy / l}, true
}

// leftNormal returns the unit normal rotated -90 deg in Y-down screen coords
// (outward for clockwise polygons).
func leftNormal(t Vec2) Vec2 {
	return Vec2{t[1], -t[0]}
}

func rasCircle(ras *vector.Rasterizer, cx, cy, r float32) {
	const k = 0.5522847498307936
	kr := k * r
	ras.MoveTo(cx, cy-r)
	ras.CubeTo(cx+kr, cy-r, cx+r, cy-kr, cx+r, cy)
	ras.CubeTo(cx+r, cy+kr, cx+kr, cy+r, cx, cy+r)
	ras.CubeTo(cx-kr, cy+r, cx-r, cy+kr, cx-r, cy)
	ras.CubeTo(cx-r, cy-kr, cx-kr, cy-r, cx, cy-r)
	ras.ClosePath()
}

func emitArcTo(ras *vector.Rasterizer, center Vec2, r float32, n0, n1 Vec2, cw bool) {
	a0 := math.Atan2(float64(n0[1]), float64(n0[0]))
	a1 := math.Atan2(float64(n1[1]), float64(n1[0]))
	sweep := a1 - a0
	if cw {
		for sweep <= 0 {
			sweep += 2 * math.Pi
		}
	} else {
		for sweep >= 0 {
			sweep -= 2 * math.Pi
		}
	}
	segs := int(math.Ceil(math.Abs(sweep) / (math.Pi * 0.5)))
	if segs < 1 {
		segs = 1
	}
	dTheta := sweep / float64(segs)
	alpha := (4.0 / 3.0) * math.Tan(dTheta*0.25)
	a := a0
	for i := 0; i < segs; i++ {
		na := a + dTheta
		c0, s0 := math.Cos(a), math.Sin(a)
		c1, s1 := math.Cos(na), math.Sin(na)
		ras.CubeTo(
			center[0]+r*float32(c0-alpha*s0), center[1]+r*float32(s0+alpha*c0),
			center[0]+r*float32(c1+alpha*s1), center[1]+r*float32(s1-alpha*c1),
			center[0]+r*float32(c1), center[1]+r*float32(s1),
		)
		a = na
	}
}

func emitJoin(ras *vector.Rasterizer, v Vec2, t0, t1, n0, n1 Vec2, halfW float32, join LineJoin, miterLimit float32, isLeft bool) {
	cross := t0[0]*t1[1] - t0[1]*t1[0]
	outer := (isLeft && cross > 1e-4) || (!isLeft && cross < -1e-4)
	p1 := Vec2{v[0] + n1[0]*halfW, v[1] + n1[1]*halfW}
	if !outer {
		ras.LineTo(p1[0], p1[1])
		return
	}
	switch join {
	case JoinBevel:
		ras.LineTo(p1[0], p1[1])
	case JoinRound:
		emitArcTo(ras, v, halfW, n0, n1, isLeft)
	default: // JoinMiter
		dot := n0[0]*n1[0] + n0[1]*n1[1]
		denom := 1 + dot
		if denom > 1e-5 && 2/denom <= miterLimit*miterLimit {
			k := halfW / denom
			mx := v[0] + (n0[0]+n1[0])*k
			my := v[1] + (n0[1]+n1[1])*k
			ras.LineTo(mx, my)
		}
		ras.LineTo(p1[0], p1[1])
	}
}

func emitCap(ras *vector.Rasterizer, v Vec2, tangent, fromN, toN Vec2, halfW float32, capStyle LineCap) {
	switch capStyle {
	case CapSquare:
		ex, ey := tangent[0]*halfW, tangent[1]*halfW
		ras.LineTo(v[0]+fromN[0]*halfW+ex, v[1]+fromN[1]*halfW+ey)
		ras.LineTo(v[0]+toN[0]*halfW+ex, v[1]+toN[1]*halfW+ey)
		ras.LineTo(v[0]+toN[0]*halfW, v[1]+toN[1]*halfW)
	case CapRound:
		// Half-circle via 2 quarter-circle cubics going CW in screen space from fromN through +tangent to toN.
		const k = 0.5522847498307936
		p0 := Vec2{v[0] + fromN[0]*halfW, v[1] + fromN[1]*halfW}
		pm := Vec2{v[0] + tangent[0]*halfW, v[1] + tangent[1]*halfW}
		p1 := Vec2{v[0] + toN[0]*halfW, v[1] + toN[1]*halfW}
		ras.CubeTo(
			p0[0]+tangent[0]*halfW*k, p0[1]+tangent[1]*halfW*k,
			pm[0]+fromN[0]*halfW*k, pm[1]+fromN[1]*halfW*k,
			pm[0], pm[1],
		)
		ras.CubeTo(
			pm[0]+toN[0]*halfW*k, pm[1]+toN[1]*halfW*k,
			p1[0]+tangent[0]*halfW*k, p1[1]+tangent[1]*halfW*k,
			p1[0], p1[1],
		)
	default: // CapButt
		ras.LineTo(v[0]+toN[0]*halfW, v[1]+toN[1]*halfW)
	}
}

func expandStrokeToRasterizer(
	ras *vector.Rasterizer,
	verbs []PathOpKind,
	coords []float32,
	sc, ox, oy, width float32,
	capStyle LineCap,
	joinStyle LineJoin,
	miterLimit float32,
	dashes []float32,
	dashOffset float32,
) {
	halfW := width * sc * 0.5
	if halfW <= 0 {
		return
	}
	if miterLimit <= 0 {
		miterLimit = 4
	}
	subs := flattenPath(verbs, coords, sc, ox, oy)
	if len(dashes) > 0 {
		subs = dashSubpaths(subs, dashes, dashOffset, sc)
	}

	for _, sp := range subs {
		n := len(sp.pts)
		if n == 0 {
			continue
		}
		if n == 1 {
			p := sp.pts[0]
			switch capStyle {
			case CapRound:
				rasCircle(ras, p[0], p[1], halfW)
			case CapSquare:
				ras.MoveTo(p[0]-halfW, p[1]-halfW)
				ras.LineTo(p[0]+halfW, p[1]-halfW)
				ras.LineTo(p[0]+halfW, p[1]+halfW)
				ras.LineTo(p[0]-halfW, p[1]+halfW)
				ras.ClosePath()
			}
			continue
		}

		if sp.closed {
			// Compute tangents & left normals for each edge i -> (i+1)%n.
			tans := make([]Vec2, 0, n)
			verts := make([]Vec2, 0, n)
			for i := 0; i < n; i++ {
				if t, ok := unitTangent(sp.pts[i], sp.pts[(i+1)%n]); ok {
					tans = append(tans, t)
					verts = append(verts, sp.pts[i])
				}
			}
			m := len(tans)
			if m < 2 {
				continue
			}
			// Left offset contour (forward).
			n0 := leftNormal(tans[0])
			ras.MoveTo(verts[0][0]+n0[0]*halfW, verts[0][1]+n0[1]*halfW)
			for i := 0; i < m; i++ {
				next := (i + 1) % m
				ni := leftNormal(tans[i])
				nNext := leftNormal(tans[next])
				ras.LineTo(verts[next][0]+ni[0]*halfW, verts[next][1]+ni[1]*halfW)
				emitJoin(ras, verts[next], tans[i], tans[next], ni, nNext, halfW, joinStyle, miterLimit, true)
			}
			ras.ClosePath()

			// Right offset contour (backward, opposite winding for hollow ring).
			rnLast := Vec2{-leftNormal(tans[m-1])[0], -leftNormal(tans[m-1])[1]}
			ras.MoveTo(verts[0][0]+rnLast[0]*halfW, verts[0][1]+rnLast[1]*halfW)
			for i := m - 1; i >= 0; i-- {
				prev := (i + m - 1) % m
				revT0 := Vec2{-tans[i][0], -tans[i][1]}
				revT1 := Vec2{-tans[prev][0], -tans[prev][1]}
				rn0 := leftNormal(revT0)
				rn1 := leftNormal(revT1)
				ras.LineTo(verts[i][0]+rn0[0]*halfW, verts[i][1]+rn0[1]*halfW)
				emitJoin(ras, verts[i], revT0, revT1, rn0, rn1, halfW, joinStyle, miterLimit, true)
			}
			ras.ClosePath()
			continue
		}

		// Open subpath: build one closed outline.
		tans := make([]Vec2, 0, n-1)
		segStarts := make([]Vec2, 0, n-1)
		segEnds := make([]Vec2, 0, n-1)
		for i := 0; i < n-1; i++ {
			if t, ok := unitTangent(sp.pts[i], sp.pts[i+1]); ok {
				tans = append(tans, t)
				segStarts = append(segStarts, sp.pts[i])
				segEnds = append(segEnds, sp.pts[i+1])
			}
		}
		m := len(tans)
		if m == 0 {
			continue
		}

		nStart := leftNormal(tans[0])
		ras.MoveTo(segStarts[0][0]+nStart[0]*halfW, segStarts[0][1]+nStart[1]*halfW)
		for i := 0; i < m; i++ {
			ni := leftNormal(tans[i])
			ras.LineTo(segEnds[i][0]+ni[0]*halfW, segEnds[i][1]+ni[1]*halfW)
			if i+1 < m {
				emitJoin(ras, segEnds[i], tans[i], tans[i+1], ni, leftNormal(tans[i+1]), halfW, joinStyle, miterLimit, true)
			}
		}

		// End cap from left normal to right normal along +tans[m-1].
		nEndL := leftNormal(tans[m-1])
		nEndR := Vec2{-nEndL[0], -nEndL[1]}
		emitCap(ras, segEnds[m-1], tans[m-1], nEndL, nEndR, halfW, capStyle)

		// Right side backward.
		for i := m - 1; i >= 0; i-- {
			revTi := Vec2{-tans[i][0], -tans[i][1]}
			ni := leftNormal(revTi)
			ras.LineTo(segStarts[i][0]+ni[0]*halfW, segStarts[i][1]+ni[1]*halfW)
			if i > 0 {
				revTPrev := Vec2{-tans[i-1][0], -tans[i-1][1]}
				emitJoin(ras, segStarts[i], revTi, revTPrev, ni, leftNormal(revTPrev), halfW, joinStyle, miterLimit, true)
			}
		}

		// Start cap from right normal back to left normal along -tans[0].
		revT0 := Vec2{-tans[0][0], -tans[0][1]}
		nStartR := leftNormal(revT0)
		emitCap(ras, segStarts[0], revT0, nStartR, nStart, halfW, capStyle)
		ras.ClosePath()
	}
}
