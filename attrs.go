package shirei

import (
	"math"
	"unsafe"
)

// AttrsFn is a single attribute setter. The Attrs and AttrsWith builders take a
// list of these (Row, Pad(8), Gap(6), ...) and apply them in order; this is the
// blessed way to specify container attributes.
type AttrsFn func(*AttrSet)

// AnimFlags selects which property channels ease between frames. Bits are
// enable flags: 1 = animate that channel, 0 = snap. Attrs() seeds AnimAll
// without marking the mask set, so open-time cascade still intersects with a
// NoAnimate/Viewport parent. Explicit NoAnimate / YesAnimate / AnimateOnly
// set animationsSet and block that cascade.
type AnimFlags uint16

const (
	AnimSize    AnimFlags = 1 << iota // resolved size
	AnimPos                           // relative origin (layout / float position)
	AnimPad                           // padding
	AnimCorners                       // corner radii
	AnimBorder                        // border width
	AnimAlpha                         // Transparency (not Background alpha)
	// leave room for AnimColor etc.

	// AnimAll enables every channel. Named bits cover the channels the apply
	// site knows about; the rest of the 0xFFFF mask is reserved so YesAnimate
	// stays "everything" when new channels are added.
	AnimAll AnimFlags = 0xFFFF

	// AnimLayout is size + position + pad + corners + border (not alpha).
	AnimLayout = AnimSize | AnimPos | AnimPad | AnimCorners | AnimBorder
)

// Attrs builds an AttrSet by applying the given setters in order.
// Defaults: Clip = true, Animations = AnimAll, animationsSet = false (may
// inherit parent mask via cascade). Call NoAnimate / YesAnimate / AnimateOnly
// to pin the mask; call NoClip to opt out of clipping.
func Attrs(fns ...AttrsFn) AttrSet {
	a := AttrSet{Clip: true, Animations: AnimAll} // unset: cascade may still &= parent
	p := (*AttrSet)(noescape(unsafe.Pointer(&a))) // keep a on the stack; setters must not retain p
	for _, f := range fns {
		f(p)
	}
	return a
}

// AttrsWith builds an AttrSet starting from a base, then applies the setters.
// Does not re-apply defaults — base is used as-is (so a zero Animations on
// base stays "animate nothing").
func AttrsWith(a AttrSet, fns ...AttrsFn) AttrSet {
	p := (*AttrSet)(noescape(unsafe.Pointer(&a)))
	for _, f := range fns {
		f(p)
	}
	return a
}

// ComposeAttrs bundles several setters into a single AttrsFn, so a reusable
// group of attributes can be passed around and applied as one.
func ComposeAttrs(fns ...AttrsFn) AttrsFn {
	return func(a *AttrSet) {
		for _, f := range fns {
			f(a)
		}
	}
}

// Row arranges children horizontally (left to right) instead of the default
// vertical column.
func Row(a *AttrSet) {
	a.Row = true
}

// Wrap lets children flow onto additional lines when they don't all fit along
// the main axis.
func Wrap(a *AttrSet) {
	a.Wrap = true
}

// Clip constrains children — both their drawing and their pointer events — to
// this container's bounds. Attrs() enables this by default; Clip is kept as an
// explicit no-op setter for call sites and for Viewport.
func Clip(a *AttrSet) {
	a.Clip = true
}

// NoClip lets children draw and receive pointer events outside this container's
// bounds. Prefer padding (for shadows) or Popup (for overlays) when possible.
func NoClip(a *AttrSet) {
	a.Clip = false
}

// NoAnimate disables all animation channels on this container (Animations = 0).
// Marks the mask set so open-time cascade does not rewrite it. Unset children
// still inherit zero via cascade (&= parent).
func NoAnimate(a *AttrSet) {
	a.Animations = 0
	a.animationsSet = true
}

// YesAnimate enables all animation channels (Animations = AnimAll).
// Marks the mask set so it wins under a NoAnimate/Viewport parent without
// needing ModAttrs after open.
func YesAnimate(a *AttrSet) {
	a.Animations = AnimAll
	a.animationsSet = true
}

// AnimateOnly enables exactly the given channels (others snap).
// Example: AnimateOnly(AnimPos) eases movement but snaps size changes.
// Marks the mask set (same as YesAnimate) so Attrs(AnimateOnly(...)) works
// under Viewport / NoAnimate parents.
func AnimateOnly(flags AnimFlags) AttrsFn {
	return func(a *AttrSet) {
		a.Animations = flags
		a.animationsSet = true
	}
}

// Animate enables the given channels without clearing others (bitwise OR).
// Marks the mask set. Compose with NoAnimate to start from none under a
// Viewport, e.g. Attrs(NoAnimate, Animate(AnimSize), Animate(AnimAlpha)).
// Alone after Attrs' default AnimAll it only pins the full mask (no-op on bits).
func Animate(flags AnimFlags) AttrsFn {
	return func(a *AttrSet) {
		a.Animations |= flags
		a.animationsSet = true
	}
}

// UnsetMaxCross clears MaxSize on the parent's cross axis — the axis that
// MaxSize cascade writes (width under a column parent, height under a row) —
// and marks maxCrossUnset so open-time cascade does not write it back.
// Safe in Attrs(...) (same idea as YesAnimate under Viewport) or ModAttrs.
func UnsetMaxCross(a *AttrSet) {
	// Orientation of the parent that cascades into this container:
	//   Attrs(...): ui.current is still that parent.
	//   ModAttrs(...): ui.current is this container; parent is ui.current.parent.
	row := false
	if ui.current != nil {
		if a == &ui.current.AttrSet && ui.current.parent != nil {
			row = ui.current.parent.Row
		} else {
			row = ui.current.Row
		}
	}
	_, cross := MainCrossAxes(row)
	a.MaxSize[cross] = 0
	a.maxCrossUnset = true
}

// RowF sets horizontal (row) layout when row is true, and vertical (column)
// when false — the parameterized form of Row.
func RowF(row bool) AttrsFn {
	return func(a *AttrSet) {
		a.Row = row
	}
}

// Pad sets equal padding on all four sides.
func Pad(v float32) AttrsFn {
	return func(a *AttrSet) {
		a.Padding = N4(v)
	}
}

// Pad2 sets vertical (top and bottom) and horizontal (left and right) padding.
func Pad2(v, h float32) AttrsFn {
	return func(a *AttrSet) {
		a.Padding = PaddingVH(v, h)
	}
}

// Pad4 sets per-side padding in top, right, bottom, left order.
func Pad4(t, r, b, l float32) AttrsFn {
	return func(a *AttrSet) {
		a.Padding = Vec4{t, r, b, l}
	}
}

// PadVec sets padding from a Vec4 in top, right, bottom, left order.
func PadVec(v Vec4) AttrsFn {
	return func(a *AttrSet) {
		a.Padding = v
	}
}

// Gap sets the spacing inserted between children along the main axis.
func Gap(v float32) AttrsFn {
	return func(a *AttrSet) {
		a.Gap = v
	}
}

// CrossGap sets the spacing inserted between wrapped lines (or grid rows)
// along the cross axis. When unset, the cross-axis gap falls back to Gap.
func CrossGap(g float32) AttrsFn {
	return func(a *AttrSet) {
		a.CrossGap = g
		a.crossGapSet = true
	}
}

// Gap2 sets the main-axis gap and cross-axis gap independently.
func Gap2(main, cross float32) AttrsFn {
	return func(a *AttrSet) {
		a.Gap = main
		a.CrossGap = cross
		a.crossGapSet = true
	}
}

// Spacing is a shorthand that sets both the gap between children and equal
// padding around them to the same value.
func Spacing(v float32) AttrsFn {
	return func(a *AttrSet) {
		a.Gap = v
		a.Padding = N4(v)
	}
}

// MinSize sets the minimum width and height.
func MinSize(w, h float32) AttrsFn {
	return func(a *AttrSet) {
		a.MinSize = Vec2{w, h}
	}
}

// MinSizeVec sets the minimum size from a Vec2.
func MinSizeVec(v Vec2) AttrsFn {
	return func(a *AttrSet) {
		a.MinSize = v
	}
}

// MinWidth sets the minimum width, leaving the minimum height unchanged.
func MinWidth(w float32) AttrsFn {
	return func(a *AttrSet) {
		a.MinSize[0] = w
	}
}

// MinHeight sets the minimum height, leaving the minimum width unchanged.
func MinHeight(h float32) AttrsFn {
	return func(a *AttrSet) {
		a.MinSize[1] = h
	}
}

// MaxWidth sets the maximum width, leaving the maximum height unchanged.
func MaxWidth(w float32) AttrsFn {
	return func(a *AttrSet) {
		a.MaxSize[0] = w
	}
}

// MaxHeight sets the maximum height, leaving the maximum width unchanged.
func MaxHeight(h float32) AttrsFn {
	return func(a *AttrSet) {
		a.MaxSize[1] = h
	}
}

// MaxSizeVec sets the maximum size from a Vec2.
func MaxSizeVec(v Vec2) AttrsFn {
	return func(a *AttrSet) {
		a.MaxSize = v
	}
}

// FixSizeVec fixes the size to an exact Vec2 by setting min and max equal.
func FixSizeVec(v Vec2) AttrsFn {
	return func(a *AttrSet) {
		a.MaxSize = v
		a.MinSize = v
	}
}

// FixSize fixes the width and height to exact values (min equals max).
func FixSize(w, h float32) AttrsFn {
	return func(a *AttrSet) {
		a.MaxSize = Vec2{w, h}
		a.MinSize = Vec2{w, h}
	}
}

// FixWidth fixes the width to an exact value (min equals max), leaving height
// free.
func FixWidth(w float32) AttrsFn {
	return func(a *AttrSet) {
		a.MinSize[0] = w
		a.MaxSize[0] = w
	}
}

// FixHeight fixes the height to an exact value (min equals max), leaving width
// free.
func FixHeight(w float32) AttrsFn {
	return func(a *AttrSet) {
		a.MinSize[1] = w
		a.MaxSize[1] = w
	}
}

// CrossAlign sets how children are aligned along the cross axis.
func CrossAlign(a Alignment) AttrsFn {
	return func(at *AttrSet) {
		at.CrossAlign = a
	}
}

// MainAlign sets how children are aligned (and any extra space distributed)
// along the main axis.
func MainAlign(a Alignment) AttrsFn {
	return func(at *AttrSet) {
		at.MainAlign = a
	}
}

// SelfAlign overrides the parent's cross-axis alignment for this one child.
func SelfAlign(a Alignment) AttrsFn {
	return func(at *AttrSet) {
		at.SelfAlign = a
	}
}

// CrossMid centers children on the cross axis — shorthand for
// CrossAlign(AlignMiddle).
func CrossMid(a *AttrSet) {
	a.CrossAlign = AlignMiddle
}

// Center centers children on both the main and cross axes.
func Center(a *AttrSet) {
	a.MainAlign = AlignMiddle
	a.CrossAlign = AlignMiddle
}

// MainSpaceBetween distributes leftover main-axis space evenly between items,
// with the first and last items flush against the edges.
func MainSpaceBetween(a *AttrSet) {
	a.MainAlign = AlignSpaceBetween
}

// MainSpaceAround distributes leftover main-axis space with equal space around
// each item (half-size gaps at the leading and trailing edges).
func MainSpaceAround(a *AttrSet) {
	a.MainAlign = AlignSpaceAround
}

// MainSpaceEvenly distributes leftover main-axis space equally between all
// items and both edges.
func MainSpaceEvenly(a *AttrSet) {
	a.MainAlign = AlignSpaceEvenly
}

// Background sets the fill color as HSLA (hue, saturation, lightness, alpha).
func Background(h, s, l, a float32) AttrsFn {
	return func(attrs *AttrSet) {
		attrs.Background = Vec4{h, s, l, a}
	}
}

// BorderWidth sets a uniform border thickness on all four sides.
func BorderWidth(f float32) AttrsFn {
	return func(attrs *AttrSet) {
		attrs.BorderWidth = f
		attrs.BorderWidths = Vec4{}
	}
}

// BorderWidth4 sets per-side border thicknesses in top, right, bottom, left order.
func BorderWidth4(t, r, b, l float32) AttrsFn {
	return func(attrs *AttrSet) {
		if t == r && r == b && b == l {
			attrs.BorderWidth = t
			attrs.BorderWidths = Vec4{}
			return
		}
		attrs.BorderWidths = Vec4{t, r, b, l}
		attrs.BorderWidth = 0
	}
}

func setBorderSide(attrs *AttrSet, side int, w float32) {
	ws := resolveBorderWidths(attrs.Border)
	ws[side] = w
	if ws[0] == ws[1] && ws[1] == ws[2] && ws[2] == ws[3] {
		attrs.BorderWidth = ws[0]
		attrs.BorderWidths = Vec4{}
		return
	}
	attrs.BorderWidths = ws
	attrs.BorderWidth = 0
}

// BorderTop sets the top border thickness while preserving other sides.
func BorderTop(w float32) AttrsFn {
	return func(attrs *AttrSet) { setBorderSide(attrs, PAD_TOP, w) }
}

// BorderRight sets the right border thickness while preserving other sides.
func BorderRight(w float32) AttrsFn {
	return func(attrs *AttrSet) { setBorderSide(attrs, PAD_RIGHT, w) }
}

// BorderBottom sets the bottom border thickness while preserving other sides.
func BorderBottom(w float32) AttrsFn {
	return func(attrs *AttrSet) { setBorderSide(attrs, PAD_BOTTOM, w) }
}

// BorderLeft sets the left border thickness while preserving other sides.
func BorderLeft(w float32) AttrsFn {
	return func(attrs *AttrSet) { setBorderSide(attrs, PAD_LEFT, w) }
}

// SetBorderStyle selects how the border stroke is drawn (solid, dashed, or dotted).
func SetBorderStyle(s BorderStyle) AttrsFn {
	return func(attrs *AttrSet) {
		attrs.BorderStyle = s
	}
}

// SolidBorder sets the border style to BorderSolid.
func SolidBorder(a *AttrSet) {
	a.BorderStyle = BorderSolid
}

// DashedBorder sets the border style to BorderDashed.
func DashedBorder(a *AttrSet) {
	a.BorderStyle = BorderDashed
}

// DottedBorder sets the border style to BorderDotted.
func DottedBorder(a *AttrSet) {
	a.BorderStyle = BorderDotted
}

// BorderColor sets the border color as HSLA (hue, saturation, lightness, alpha).
func BorderColor(h, s, l, a float32) AttrsFn {
	return func(attrs *AttrSet) {
		attrs.BorderColor = Vec4{h, s, l, a}
	}
}

// BorderColorVec sets the border color color from an HSLA Vec4.
func BorderColorVec(v Vec4) AttrsFn {
	return func(attrs *AttrSet) {
		attrs.BorderColor = v
	}
}

// BackgroundVec sets the fill color from an HSLA Vec4.
func BackgroundVec(v Vec4) AttrsFn {
	return func(attrs *AttrSet) {
		attrs.Background = v
	}
}

// GradVec sets a background gradient from an HSLA Vec4 of per-channel deltas
// added to the background color across the fill.
func GradVec(g Vec4) AttrsFn {
	return func(attrs *AttrSet) {
		attrs.Gradient = g
	}
}

// Grad sets a background gradient expressed as per-channel HSLA deltas (delta
// hue, saturation, lightness, alpha) from the background color.
func Grad(dh, ds, dl, da f32) AttrsFn {
	return func(attrs *AttrSet) {
		attrs.Gradient = Vec4{dh, ds, dl, da}
	}
}

// GradAngle sets a linear gradient direction in radians clockwise from +Y
// (0 = top-to-bottom, math.Pi/2 = left-to-right, math.Pi = bottom-to-top).
func GradAngle(rad float32) AttrsFn {
	return func(attrs *AttrSet) {
		attrs.GradType = GradLinear
		attrs.GradAngle = rad
	}
}

// GradHorizontal sets a left-to-right linear background gradient (angle = pi/2).
func GradHorizontal(a *AttrSet) {
	a.GradType = GradLinear
	a.GradAngle = math.Pi / 2
}

// GradVertical sets a top-to-bottom linear background gradient (angle = 0).
func GradVertical(a *AttrSet) {
	a.GradType = GradLinear
	a.GradAngle = 0
}

// RadialGrad sets an elliptical radial gradient centered in the container.
func RadialGrad(a *AttrSet) {
	a.GradType = GradRadial
	a.GradOffset = Vec2{}
}

// RadialGradAt sets an elliptical radial gradient centered at normalized box
// coordinates (cx, cy) in [0..1] (where 0.5, 0.5 is centered).
func RadialGradAt(cx, cy float32) AttrsFn {
	return func(attrs *AttrSet) {
		attrs.GradType = GradRadial
		attrs.GradOffset = Vec2{cx - 0.5, cy - 0.5}
	}
}

// BackgroundImage attaches a registered image to the container. It can combine
// with Background/Gradient, Corners, SetImageFit, ImageCrop, and Image9SliceInsets.
func BackgroundImage(id ImageId) AttrsFn {
	return func(attrs *AttrSet) {
		attrs.Image = id
	}
}

// SetImageFit selects how the container's image scales within its bounds.
func SetImageFit(fit ImageFit) AttrsFn {
	return func(attrs *AttrSet) {
		attrs.ImageFit = fit
	}
}

func imageAlignOffset(a Alignment) float32 {
	switch a {
	case AlignStart:
		return -0.5
	case AlignEnd:
		return 0.5
	default:
		return 0
	}
}

// ImageAlign sets horizontal and vertical placement inside the container for
// ImageFitContain and ImageFitCover (default: centered).
func ImageAlign(ax, ay Alignment) AttrsFn {
	return func(attrs *AttrSet) {
		attrs.ImageAlign = Vec2{imageAlignOffset(ax), imageAlignOffset(ay)}
	}
}

// ImageCrop sets a normalized [0..1] source UV rectangle on the container image.
func ImageCrop(u, v, w, h f32) AttrsFn {
	return func(attrs *AttrSet) {
		attrs.ImageUV = Rect{Origin: Vec2{u, v}, Size: Vec2{w, h}}
	}
}

// Image9SliceInsets enables 9-slice rendering using insets (top, right, bottom,
// left) in source pixels.
func Image9SliceInsets(t, r, b, l f32) AttrsFn {
	return func(attrs *AttrSet) {
		attrs.ImageSlice = Vec4{t, r, b, l}
	}
}

// ImageSliceScale sets the source pixels per logical point for 9-slice insets
// (e.g. 2 for @2x artwork; 0 defaults to 1).
func ImageSliceScale(s f32) AttrsFn {
	return func(attrs *AttrSet) {
		attrs.ImageSliceScale = s
	}
}

// Expand stretches this container to fill the parent's cross axis.
func Expand(a *AttrSet) {
	a.ExpandAcross = true
}

// Grow sets the flex-grow factor: how much of the leftover main-axis space this
// container claims relative to its growing siblings.
func Grow(f float32) AttrsFn {
	return func(attrs *AttrSet) {
		attrs.Grow = f
	}
}

// Shrink sets the opt-in flex-shrink weight (default 0: never shrink). When
// siblings overflow the parent's available main-axis size, deficit is absorbed
// proportionally to Shrink * baseSize, respecting MinSize.
func Shrink(f float32) AttrsFn {
	return func(attrs *AttrSet) {
		attrs.Shrink = max(0, f)
	}
}

// AspectRatio enforces a width / height ratio (> 0) on the container's outer
// box. Non-positive or non-finite values are ignored.
func AspectRatio(ratio float32) AttrsFn {
	return func(attrs *AttrSet) {
		attrs.AspectRatio = ratio
	}
}

// TrackAuto returns a grid column track that sizes to the widest content in
// the column.
func TrackAuto() Track {
	return Track{Kind: TrackKindAuto}
}

// TrackFixed returns a grid column track with an exact logical pixel width.
func TrackFixed(px float32) Track {
	return Track{Kind: TrackKindFixed, Value: max(0, px)}
}

// TrackFr returns a fractional grid column track sharing remaining width
// proportionally to w.
func TrackFr(w float32) Track {
	return Track{Kind: TrackKindFr, Value: max(0, w)}
}

// Grid arranges children in a 2D grid with cols equal 1fr columns.
func Grid(cols int) AttrsFn {
	return func(a *AttrSet) {
		a.GridCols = max(0, cols)
		a.GridTracks = nil
	}
}

// GridTracks arranges children in a 2D grid with explicit column track
// definitions (TrackFixed, TrackAuto, TrackFr).
func GridTracks(tracks ...Track) AttrsFn {
	return func(a *AttrSet) {
		a.GridTracks = tracks
		a.GridCols = 0
	}
}

// GridGap sets the horizontal column gap and vertical row gap for a grid
// container (alias for Gap2).
func GridGap(colGap, rowGap float32) AttrsFn {
	return Gap2(colGap, rowGap)
}

// ColSpan sets how many grid columns this child spans (<= 1 means 1; clamped
// to the grid's column count).
func ColSpan(n int) AttrsFn {
	return func(a *AttrSet) {
		a.ColSpan = n
	}
}

// Offset shifts this container's visual and hit-test origin by (x, y) after
// flow packing, without affecting sibling layout or parent ContentSize.
func Offset(x, y float32) AttrsFn {
	return func(a *AttrSet) {
		a.Offset = Vec2{x, y}
	}
}

// OffsetVec shifts this container's visual and hit-test origin by v — the Vec2
// form of Offset.
func OffsetVec(v Vec2) AttrsFn {
	return func(a *AttrSet) {
		a.Offset = v
	}
}

// Sticky pins this container to the top edge (inset 0) of its nearest
// scrollable ancestor while staying clamped inside its parent's bounds.
// Defaults Z to 1 unless Z / Behind / InFront was explicitly set.
func Sticky(a *AttrSet) {
	a.StickyMask |= 1 << PAD_TOP
	a.StickyInset[PAD_TOP] = 0
}

// StickyTop pins this container at inset logical pixels below the top edge of
// its nearest vertical scrollport, clamped inside its parent's bounds.
func StickyTop(inset float32) AttrsFn {
	return func(a *AttrSet) {
		a.StickyMask |= 1 << PAD_TOP
		a.StickyInset[PAD_TOP] = inset
	}
}

// StickyLeft pins this container at inset logical pixels right of the left edge
// of its nearest horizontal scrollport, clamped inside its parent's bounds.
func StickyLeft(inset float32) AttrsFn {
	return func(a *AttrSet) {
		a.StickyMask |= 1 << PAD_LEFT
		a.StickyInset[PAD_LEFT] = inset
	}
}

// StickyBottom pins this container at inset logical pixels above the bottom
// edge of its nearest vertical scrollport, clamped inside its parent's bounds.
func StickyBottom(inset float32) AttrsFn {
	return func(a *AttrSet) {
		a.StickyMask |= 1 << PAD_BOTTOM
		a.StickyInset[PAD_BOTTOM] = inset
	}
}

// StickyRight pins this container at inset logical pixels left of the right
// edge of its nearest horizontal scrollport, clamped inside its parent's bounds.
func StickyRight(inset float32) AttrsFn {
	return func(a *AttrSet) {
		a.StickyMask |= 1 << PAD_RIGHT
		a.StickyInset[PAD_RIGHT] = inset
	}
}

// BoxShadow adds a drop shadow with the given blur radius and a slight downward
// offset.
func BoxShadow(r float32) AttrsFn {
	return func(a *AttrSet) {
		a.Shadow.Alpha = 0.5
		a.Shadow.Blur = r
		a.Shadow.Offset[1] = 1
	}
}

// Glow adds a soft, faint shadow with the given blur radius and no offset,
// producing a glow rather than a drop shadow.
func Glow(r float32) AttrsFn {
	return func(a *AttrSet) {
		a.Shadow.Alpha = 0.1
		a.Shadow.Blur = r
	}
}

// ShadowColor sets the shadow color as HSLA. Sets Shadow.Alpha to a so it
// cleanly overrides BoxShadow/Glow default alpha.
func ShadowColor(h, s, l, a f32) AttrsFn {
	return func(attrs *AttrSet) {
		attrs.Shadow.Color = Vec4{h, s, l, 1}
		attrs.Shadow.Alpha = a
	}
}

// ShadowColorVec sets the shadow color from an HSLA Vec4.
func ShadowColorVec(v Vec4) AttrsFn {
	return func(attrs *AttrSet) {
		attrs.Shadow.Color = Vec4{v[0], v[1], v[2], 1}
		attrs.Shadow.Alpha = v[3]
	}
}

// ShadowBlur sets the shadow blur radius in logical points.
func ShadowBlur(r f32) AttrsFn {
	return func(attrs *AttrSet) {
		attrs.Shadow.Blur = r
	}
}

// ShadowOffset sets the shadow offset in logical points.
func ShadowOffset(x, y f32) AttrsFn {
	return func(attrs *AttrSet) {
		attrs.Shadow.Offset = Vec2{x, y}
	}
}

// ShadowInset switches the shadow between outer drop shadow (false) and inner
// shadow masked inside the container's bounds (true).
func ShadowInset(on bool) AttrsFn {
	return func(attrs *AttrSet) {
		attrs.Shadow.Inset = on
	}
}

// InsetShadow adds an inner shadow with the given blur radius and slight downward offset.
func InsetShadow(r f32) AttrsFn {
	return func(a *AttrSet) {
		a.Shadow.Alpha = 0.35
		a.Shadow.Blur = r
		a.Shadow.Offset = Vec2{0, 1}
		a.Shadow.Inset = true
	}
}

// Extrinsic makes the container's size independent of its content, so it takes
// its size from its constraints rather than growing to fit what's inside.
func Extrinsic(a *AttrSet) {
	a.ExtrinsicSize = true
	a.ExtrinsicAxis = [2]bool{true, true}
}

// ExtrinsicWidth makes the container's width independent of its content, while
// height continues to size from children (unless ExtrinsicHeight is also set).
func ExtrinsicWidth(a *AttrSet) {
	a.ExtrinsicAxis[0] = true
}

// ExtrinsicHeight makes the container's height independent of its content, while
// width continues to size from children (unless ExtrinsicWidth is also set).
func ExtrinsicHeight(a *AttrSet) {
	a.ExtrinsicAxis[1] = true
}

// Viewport is a convenience preset for a scrolling/clipping region: it clips its
// content, sizes extrinsically, expands across, grows to fill the available
// space, and disables animation (NoAnimate — unset descendants inherit zero
// so scroll does not ease every child's relativeOrigin).
func Viewport(a *AttrSet) {
	a.Clip = true
	a.ExtrinsicSize = true
	a.ExtrinsicAxis = [2]bool{true, true}
	a.ExpandAcross = true
	a.Grow = 1
	NoAnimate(a)
}

// Float takes this container out of the normal layout flow and positions it at
// an explicit (x, y) offset from the parent's top-left corner.
func Float(x, y float32) AttrsFn {
	return func(a *AttrSet) {
		a.Floats = true
		a.FloatAnchor = FloatAnchorTopLeft
		a.Float = Vec2{x, y}
	}
}

// Z sets the draw order (z-index); higher values draw on top of lower ones.
func Z(z f32) AttrsFn {
	return func(a *AttrSet) {
		a.Z = z
		a.zSet = true
	}
}

// Behind draws this container behind its siblings (z = -1).
func Behind(a *AttrSet) {
	a.Z = -1
	a.zSet = true
}

// InFront draws this container in front of its siblings (z = 1).
func InFront(a *AttrSet) {
	a.Z = 1
	a.zSet = true
}

// FloatVec takes this container out of the normal flow and positions it at the
// given offset from the parent's top-left corner — the Vec2 form of Float.
func FloatVec(v Vec2) AttrsFn {
	return func(a *AttrSet) {
		a.Floats = true
		a.FloatAnchor = FloatAnchorTopLeft
		a.Float = v
	}
}

// FloatAt takes this container out of the normal layout flow and positions it
// relative to anchor on the parent container. Positive insets move inward from
// the anchored edge (or offset from center on centered axes).
func FloatAt(anchor FloatAnchor, x, y float32) AttrsFn {
	return func(a *AttrSet) {
		a.Floats = true
		a.FloatAnchor = anchor
		a.Float = Vec2{x, y}
	}
}

// FloatAtVec is the Vec2 form of FloatAt.
func FloatAtVec(anchor FloatAnchor, inset Vec2) AttrsFn {
	return func(a *AttrSet) {
		a.Floats = true
		a.FloatAnchor = anchor
		a.Float = inset
	}
}

// FloatTopRight positions this floating container rightInset inside the parent's
// right edge and topInset inside its top edge.
func FloatTopRight(rightInset, topInset float32) AttrsFn {
	return FloatAt(FloatAnchorTopRight, rightInset, topInset)
}

// FloatBottomLeft positions this floating container leftInset inside the
// parent's left edge and bottomInset inside its bottom edge.
func FloatBottomLeft(leftInset, bottomInset float32) AttrsFn {
	return FloatAt(FloatAnchorBottomLeft, leftInset, bottomInset)
}

// FloatBottomRight positions this floating container rightInset inside the
// parent's right edge and bottomInset inside its bottom edge.
func FloatBottomRight(rightInset, bottomInset float32) AttrsFn {
	return FloatAt(FloatAnchorBottomRight, rightInset, bottomInset)
}

// Focusable allows this container to receive keyboard focus.
func Focusable(a *AttrSet) {
	a.Focusable = true
}

// AcceptTab delivers plain Tab to this focused container. Shift+Tab remains
// available to leave it through the focus ring.
func AcceptTab(a *AttrSet) { a.AcceptTab = true }

func FocusTrap(a *AttrSet) {
	a.FocusTrap = true
}

// TabAfter orders this container's focusable subtree immediately after id
// in the tab ring. Layout parentage is unchanged. Nil id is a no-op.
func TabAfter(id ContainerId) AttrsFn {
	return func(a *AttrSet) {
		a.TabAfter = id
	}
}

// Corners sets a uniform border radius on all four corners.
func Corners(v float32) AttrsFn {
	return func(a *AttrSet) {
		a.Corners = N4(v)
	}
}

// Corners4 sets a per-corner border radius in top-left, top-right,
// bottom-right, bottom-left order.
func Corners4(tl, tr, br, bl f32) AttrsFn {
	return func(a *AttrSet) {
		a.Corners = Vec4{tl, tr, br, bl}
	}
}

// Trans sets transparency, from 0 (fully opaque) to 1 (fully transparent),
// applied to this container and inherited by its children.
func Trans(v float32) AttrsFn {
	return func(a *AttrSet) {
		a.Transparency = v
	}
}

// ClickThrough lets pointer events pass through this container to whatever is
// beneath it. Cascades to unset descendants; use NoClickThrough on a child to
// opt back into hit-testing (e.g. a toast card inside a ClickThrough overlay).
func ClickThrough(a *AttrSet) {
	a.ClickThrough = true
	a.clickThroughSet = true
}

// NoClickThrough opts this container into hit-testing under a ClickThrough
// parent. Marks the flag set so open-time cascade does not rewrite it.
func NoClickThrough(a *AttrSet) {
	a.ClickThrough = false
	a.clickThroughSet = true
}

// SecondaryTarget marks this container as handling secondary (right-click)
// pointer events so web backends suppress the browser's native context menu
// over it. Does not cascade to children.
func SecondaryTarget(a *AttrSet) {
	a.SecondaryTarget = true
}

// Cursor sets the mouse cursor shape when the pointer hovers this container
// or while it holds active pointer capture. Descendants without an explicit
// Cursor inherit their hovered ancestor's cursor; pass Cursor(CursorDefault)
// to reset back to the standard arrow inside a parent that set another shape.
func Cursor(c CursorShape) AttrsFn {
	return func(a *AttrSet) {
		a.Cursor = c
		a.cursorSet = true
	}
}

// DefaultCursor sets the container's cursor only when no explicit Cursor was
// already applied. Intended for Process* helpers so caller Attrs(Cursor(...))
// is preserved.
func DefaultCursor(c CursorShape) AttrsFn {
	return func(a *AttrSet) {
		if !a.cursorSet && a.Cursor == CursorDefault {
			a.Cursor = c
			a.cursorSet = true
		}
	}
}

// text

// TextStyleFn amends a fully resolved TextStyle (copy+mods). Same mods work
// for container AmendTextStyle, call-local Styles, and Span ranges.
type TextStyleFn func(*TextStyleAttrs)

// TextStyle returns the current container text style with mods applied. Pass the
// result as Text's second argument. Does not mutate the current style for siblings.
// Offline code with no open container gets DefaultTextStyle() as the base.
func TextStyle(mods ...TextStyleFn) TextStyleAttrs {
	return TextStyleWith(ui.current.TextStyle, mods...)
}

// AmendTextStyle modifies the pending text style, inheriting the current
// container's style when unset. Setters compose in order in Attrs, AttrsWith,
// and ModAttrs; font-only changes preserve earlier color choices.
//
//	Container(Attrs(AmendTextStyle(FontSize(20))), func() {
//		// content
//	})
func AmendTextStyle(mods ...TextStyleFn) AttrsFn {
	return func(a *AttrSet) {
		base := a.TextStyle
		if base == (TextStyleAttrs{}) {
			base = ui.current.TextStyle
		}
		a.TextStyle = TextStyleWith(base, mods...)
	}
}

// SetTextStyle sets the text style for the container (without inherting anything from parent)
func SetTextStyle(base TextStyleAttrs, mods ...TextStyleFn) AttrsFn {
	return func(a *AttrSet) {
		a.TextStyle = TextStyleWith(base, mods...)
	}
}

// Span builds a deferred range style for Text / ShapeText: when the call runs,
// mods are applied to that call's paragraph base for [from, to).
func Span(from, to int, mods ...TextStyleFn) TextSpan {
	return TextSpan{From: from, To: to, mods: mods}
}

// TaggedSpan builds an interactive deferred range style carrying a comparable
// user Tag (e.g. SpanURL, mention ID, citation key) for HitSpan / HoveredSpan /
// ClickedSpan.
func TaggedSpan(from, to int, tag any, mods ...TextStyleFn) TextSpan {
	return TextSpan{From: from, To: to, Tag: tag, mods: mods}
}

// WithTag returns a copy of s carrying tag for hit-testing and interaction.
func (s TextSpan) WithTag(tag any) TextSpan {
	s.Tag = tag
	return s
}

// WithHover returns a copy of s that also applies mods while its Tag is hovered.
// Render-tier modifiers (TextColorVec, TextUnderline, TextBackgroundVec) hit the
// shape cache with zero HarfBuzz re-shaping.
func (s TextSpan) WithHover(mods ...TextStyleFn) TextSpan {
	if len(mods) == 0 {
		return s
	}
	joined := make([]TextStyleFn, 0, len(s.hoverMods)+len(mods))
	joined = append(joined, s.hoverMods...)
	joined = append(joined, mods...)
	s.hoverMods = joined
	return s
}

// ResolveSpan builds a fully resolved StyleSpan: copy base, apply mods.
// Prefer Span + Text/ShapeText for UI; use this when a StyleSpan value is
// needed directly (tests, flatten helpers).
func ResolveSpan(from, to int, base TextStyleAttrs, mods ...TextStyleFn) StyleSpan {
	return StyleSpan{From: from, To: to, Style: TextStyleWith(base, mods...)}
}

// Label renders text with the current text style plus optional call-local mods —
// sugar for Text(text, TextStyle(mods...)).
func Label(text string, mods ...TextStyleFn) {
	Text(text, TextStyle(mods...))
}

// TextColor sets the text color as HSLA (hue, saturation, lightness, alpha).
func TextColor(h, s, l, a float32) TextStyleFn {
	return func(st *TextStyleAttrs) {
		st.TextColor = Vec4{h, s, l, a}
	}
}

// TextColorVec sets the text color from an HSLA Vec4.
func TextColorVec(v Vec4) TextStyleFn {
	return func(st *TextStyleAttrs) {
		st.TextColor = v
	}
}

// FontSize sets the font size.
func FontSize(h float32) TextStyleFn {
	return func(st *TextStyleAttrs) {
		st.FontSize = h
	}
}

// Fonts sets preferred font families, tried in order ahead of the defaults.
// The combined list is interned; repeating Fonts(Monospace...) shares one
// canonical list rather than allocating a fresh slice each call.
func Fonts(fs ...string) TextStyleFn {
	return func(st *TextStyleAttrs) {
		var rest []string
		if st.fontFamilies != nil {
			rest = st.fontFamilies.names
		}
		st.fontFamilies = internFamilyList(fs, rest)
	}
}

// FontWeight sets the font weight (e.g. regular, bold).
func FontWeight(w Weight) TextStyleFn {
	return func(st *TextStyleAttrs) {
		st.Weight = w
	}
}

// FontStyle sets the font style (e.g. normal, italic).
func FontStyle(w Style) TextStyleFn {
	return func(st *TextStyleAttrs) {
		st.Style = w
	}
}

// TextBackground sets a highlight color painted behind glyphs (HSLA).
func TextBackground(h, s, l, a float32) TextStyleFn {
	return func(st *TextStyleAttrs) {
		st.Background = Vec4{h, s, l, a}
	}
}

// TextBackgroundVec sets a highlight color painted behind glyphs.
func TextBackgroundVec(v Vec4) TextStyleFn {
	return func(st *TextStyleAttrs) {
		st.Background = v
	}
}

// TextUnderline enables or disables underline on the text style.
func TextUnderline(on bool) TextStyleFn {
	return func(st *TextStyleAttrs) {
		st.Underline = on
	}
}

// UnderlineColor sets the underline stroke color as HSLA. Zero falls back to
// TextColor.
func UnderlineColor(h, s, l, a float32) TextStyleFn {
	return func(st *TextStyleAttrs) {
		st.UnderlineColor = Vec4{h, s, l, a}
	}
}

// UnderlineColorVec sets the underline stroke color from an HSLA Vec4. Zero
// falls back to TextColor.
func UnderlineColorVec(c Vec4) TextStyleFn {
	return func(st *TextStyleAttrs) {
		st.UnderlineColor = c
	}
}

// UnderlineOffset shifts the underline vertically in logical points relative to
// its default position (positive moves further below the baseline).
func UnderlineOffset(pt float32) TextStyleFn {
	return func(st *TextStyleAttrs) {
		st.UnderlineOffset = pt
	}
}

// UnderlineThickness sets the underline stroke thickness in logical points
// (<= 0 uses the default 1pt stroke).
func UnderlineThickness(pt float32) TextStyleFn {
	if pt < 0 {
		pt = 0
	}
	return func(st *TextStyleAttrs) {
		st.UnderlineThickness = pt
	}
}

// TextStrike enables or disables strikethrough on the text style.
func TextStrike(on bool) TextStyleFn {
	return func(st *TextStyleAttrs) {
		st.Strike = on
	}
}

// LineHeight sets a multiplier on the font's natural line height (e.g. 1.5 for
// 150% line spacing). Values <= 0 or non-finite reset to the natural line height.
func LineHeight(mult float32) TextStyleFn {
	if mult <= 0 || math.IsNaN(float64(mult)) || math.IsInf(float64(mult), 0) {
		mult = 0
	}
	return func(st *TextStyleAttrs) {
		st.LineHeight = mult
	}
}

// LineGap adds extra vertical leading in logical points between wrapped lines.
func LineGap(pt float32) TextStyleFn {
	if math.IsNaN(float64(pt)) || math.IsInf(float64(pt), 0) {
		pt = 0
	}
	return func(st *TextStyleAttrs) {
		st.LineGap = pt
	}
}

// MaxLines caps the number of visual lines emitted by shaping. Values <= 0 mean
// unlimited lines. MaxLines(1) also disables soft wrapping.
func MaxLines(n int) TextStyleFn {
	if n < 0 {
		n = 0
	}
	return func(st *TextStyleAttrs) {
		st.MaxLines = n
	}
}

// TextEllipsis sets the text overflow mode to TextOverflowEllipsis ("…").
func TextEllipsis() TextStyleFn {
	return func(st *TextStyleAttrs) {
		st.Overflow = TextOverflowEllipsis
	}
}

// SetTextOverflow sets the text overflow policy (clip or ellipsis).
func SetTextOverflow(m TextOverflow) TextStyleFn {
	return func(st *TextStyleAttrs) {
		st.Overflow = m
	}
}

// TextNoWrap controls whether text breaks only on hard newlines ('\n') instead
// of soft-wrapping at maxWidth.
func TextNoWrap(on bool) TextStyleFn {
	return func(st *TextStyleAttrs) {
		st.NoWrap = on
	}
}

// ComposeTextStyles bundles several text style setters into one TextStyleFn.
func ComposeTextStyles(fns ...TextStyleFn) TextStyleFn {
	return func(st *TextStyleAttrs) {
		for _, f := range fns {
			f(st)
		}
	}
}
