package widgets

import (
	"log"
	"math"
	"sync/atomic"
	"time"
	"unsafe"

	. "go.hasen.dev/shirei"
)

// SCROLLBAR_WIDTH is the default track width of the floating vertical
// scrollbar (also the gutter VirtualList reserves for content width).
// The modern default paints a thinner pill inside this hit area.
const SCROLLBAR_WIDTH = 12

// defaultThumbMinHeight is the shortest thumb default bars will shrink to.
const defaultThumbMinHeight float32 = 24

// defaultTrackPad is the default ScrollBarAttrs.TrackPad (zero means this).
const defaultTrackPad float32 = 2

// scrollOverflowEps ignores subpixel float32 rounding (e.g. Grow division
// chatter) when deciding whether content overflows a scroll axis.
const scrollOverflowEps float32 = 0.5

// ScrollAxisState holds per-axis scrollbar visibility and thumb geometry in
// track coordinates (padding and any opposite-bar corner gap already removed).
type ScrollAxisState struct {
	Needed         bool
	TrackLength    float32
	ThumbLength    float32
	ThumbOffset    float32 // along the track: 0 = left (X) or top (Y)
	ThumbMinLength float32 // min length used for ThumbLength
}

// ScrollBarState is a snapshot of the current container's scroll geometry and
// activity. Call GetScrollingState inside the scrollable container, typically
// right after ScrollOnInput (same timing as ScrollBarExt / default ScrollBars).
//
// Sizes (Viewport, Available, Content, thumb metrics) come from the last
// committed layout of this container — content built later this frame is not
// visible yet. Offset and Wheel are live for this frame.
type ScrollBarState struct {
	// Per-axis bar metrics: 0 = horizontal (X), 1 = vertical (Y).
	Axes [2]ScrollAxisState

	// Legacy vertical (Axes[1]) mirrors for existing callers.
	Needed         bool
	TrackLength    float32
	ThumbLength    float32
	ThumbOffset    float32 // along the track, 0 = top
	ThumbMinLength float32 // min length used for ThumbLength

	// Offset is the live scroll offset (after ScrollOnInput / SetScrollOffset
	// so far this frame), clamped to [0, MaxOffset].
	Offset Vec2
	// MaxOffset is max(0, Content - Available) per axis from last layout.
	MaxOffset Vec2

	// Viewport (outer ResolvedSize), Available (Viewport minus Padding), and
	// Content sizes from last layout (see package comment timing).
	Viewport  Vec2
	Available Vec2
	Content   Vec2

	// Wheel is this frame's FrameInput.Scroll when this container is hovered
	// (same gating as ScrollOnInput); zero otherwise so other scrollables
	// do not see global wheel traffic.
	Wheel Vec2
	// OffsetDelta is Offset - previous frame's Offset (captures wheel on this
	// box, thumb drag, track jump, and programmatic SetScrollOffset).
	OffsetDelta Vec2
	// Hovered is IsHovered() on the scrollable container.
	Hovered bool

	// LastScrollTime is the last time scroll activity was observed on THIS
	// container (local wheel, local offset change, or its bar interaction).
	// Zero if never.
	LastScrollTime time.Time
	// IdleFor is now - LastScrollTime (0 if never scrolled).
	IdleFor time.Duration
	// ActiveThisFrame is true if this container's Wheel or OffsetDelta is
	// non-zero this frame (not other containers' scrolling).
	ActiveThisFrame bool
	// RecentlyActive is true if IdleFor < ScrollRecentWindow (default 400ms).
	// Useful for auto-hide chrome without one-frame flicker.
	RecentlyActive bool
}

// ScrollRecentWindow is how long RecentlyActive stays true after activity.
// Customizers can ignore it and use IdleFor with their own threshold.
var ScrollRecentWindow = 400 * time.Millisecond

// scrollActivity is per-container hook state for GetScrollingState and
// per-axis scrollbar coordination (duplicate guard + auto corner gap).
type scrollActivity struct {
	prevOffset Vec2
	lastActive time.Time
	frame      int64
	cached     ScrollBarState
	havePrev   bool
	haveCache  bool

	barBuiltFrame     [2]int64
	barTrackW         [2]float32
	barReservedCorner [2]bool
	barAutoCorner     [2]bool
	barId             [2]ContainerId
}

// resolveAxisThumbMetrics computes track length, thumb length, and thumb offset
// along one axis in track-inner coordinates (padding and cornerGap removed).
func resolveAxisThumbMetrics(viewportLen, availLen, contentLen, offset, cornerGap, pad, thumbMin float32) (trackExtent, trackLen, thumbLen, thumbOff, maxScroll, maxThumb float32) {
	maxScroll = max(float32(0), contentLen-availLen)
	clampedOff := max(float32(0), min(offset, maxScroll))
	trackExtent = max(float32(0), viewportLen-cornerGap)
	trackLen = float32(int(trackExtent)) - pad*2
	if trackLen <= 0 {
		return trackExtent, 0, 0, 0, maxScroll, 0
	}
	thumbLen = thumbMin
	if contentLen > 0 {
		thumbLen = trackLen * (availLen / contentLen)
	}
	thumbLen = max(thumbMin, thumbLen)
	if thumbLen > trackLen {
		thumbLen = trackLen
	}
	maxThumb = max(float32(0), trackLen-thumbLen)
	if maxScroll > 0 && maxThumb > 0 {
		thumbOff = maxThumb * (clampedOff / maxScroll)
	}
	return trackExtent, trackLen, thumbLen, thumbOff, maxScroll, maxThumb
}

// GetScrollingState returns scroll geometry and activity for the current
// container. Safe to call more than once per frame (cached). Call after
// ScrollOnInput when the wheel should count toward Offset/OffsetDelta.
//
// Wheel and ActiveThisFrame are scoped to THIS container (hovered for wheel),
// so scrolling one pane does not mark sibling panes as active.
func GetScrollingState() ScrollBarState {
	h := Use[scrollActivity]("scroll-activity")
	fn := GetFrameNumber()
	if h.haveCache && h.frame == fn {
		return h.cached
	}

	rd := GetRenderData()
	live := GetScrollOffset()
	hovered := IsHovered()

	// Wheel only counts on the hovered scrollable — same idea as ScrollOnInput.
	var wheel Vec2
	if hovered {
		wheel = GetFrameInput().Scroll
	}

	var offsetDelta Vec2
	if h.havePrev {
		offsetDelta = Vec2Sub(live, h.prevOffset)
	}

	active := wheel != (Vec2{}) || offsetDelta != (Vec2{})
	if active {
		h.lastActive = time.Now()
	}

	viewport := rd.ResolvedSize
	padSize := PadSize(rd.Padding)
	avail := Vec2{
		max(float32(0), viewport[0]-padSize[0]),
		max(float32(0), viewport[1]-padSize[1]),
	}
	content := rd.ContentSize
	maxOff := Vec2{
		max(float32(0), content[0]-avail[0]),
		max(float32(0), content[1]-avail[1]),
	}
	// Live offset may exceed max until layout reclamps; report clamped for metrics.
	clampedOff := Vec2{
		max(float32(0), min(live[0], maxOff[0])),
		max(float32(0), min(live[1], maxOff[1])),
	}

	needed := [2]bool{
		maxOff[0] > scrollOverflowEps && avail[0] > 0 && viewport[0] > 0,
		maxOff[1] > scrollOverflowEps && avail[1] > 0 && viewport[1] > 0,
	}
	var cornerGap float32
	if needed[0] && needed[1] {
		cornerGap = SCROLLBAR_WIDTH
	}

	var axes [2]ScrollAxisState
	for axis := range 2 {
		_, trackLen, thumbLen, thumbOff, _, _ := resolveAxisThumbMetrics(
			viewport[axis], avail[axis], content[axis], clampedOff[axis],
			cornerGap, defaultTrackPad, defaultThumbMinHeight,
		)
		axes[axis] = ScrollAxisState{
			Needed:         needed[axis],
			TrackLength:    trackLen,
			ThumbLength:    thumbLen,
			ThumbOffset:    thumbOff,
			ThumbMinLength: defaultThumbMinHeight,
		}
	}

	var idle time.Duration
	recent := false
	if !h.lastActive.IsZero() {
		idle = time.Since(h.lastActive)
		recent = idle < ScrollRecentWindow
	}

	st := ScrollBarState{
		Axes:            axes,
		Needed:          axes[1].Needed,
		TrackLength:     axes[1].TrackLength,
		ThumbLength:     axes[1].ThumbLength,
		ThumbOffset:     axes[1].ThumbOffset,
		ThumbMinLength:  axes[1].ThumbMinLength,
		Offset:          clampedOff,
		MaxOffset:       maxOff,
		Viewport:        viewport,
		Available:       avail,
		Content:         content,
		Wheel:           wheel,
		OffsetDelta:     offsetDelta,
		Hovered:         hovered,
		LastScrollTime:  h.lastActive,
		IdleFor:         idle,
		ActiveThisFrame: active,
		RecentlyActive:  recent || active,
	}

	h.prevOffset = live
	h.havePrev = true
	h.frame = fn
	h.haveCache = true
	h.cached = st
	return st
}

// markScrollActivity records bar-driven scrolling (thumb drag / track jump)
// so IdleFor / RecentlyActive stay honest when OffsetDelta was already
// consumed by a same-frame GetScrollingState cache.
func markScrollActivity() {
	h := Use[scrollActivity]("scroll-activity")
	h.lastActive = time.Now()
	h.cached.LastScrollTime = h.lastActive
	h.cached.IdleFor = 0
	h.cached.RecentlyActive = true
	h.cached.ActiveThisFrame = true
}

// ScrollBarAttrs configures ScrollBarExt: track chrome and optional custom thumb.
// Interaction (track click, thumb drag) stays inside ScrollBarExt.
type ScrollBarAttrs struct {
	// Horizontal selects the x axis when Both is false; the default is a vertical bar.
	Horizontal bool
	// Both draws both vertical and horizontal bars as needed with an automatic corner gap.
	Both bool
	// CornerGap reserves space at the far end of the track:
	// 0 = auto when a perpendicular bar is present; >0 = explicit reserve; <0 = none.
	CornerGap float32

	// Accent is reserved for custom Thumb painters that want a brand color.
	// The package default modern thumb ignores it (neutral gray only).
	Accent Vec4

	// TrackWidth is the floating bar width (hit target). Zero: SCROLLBAR_WIDTH.
	TrackWidth float32
	// TrackBG is the track background. The zero value is transparent (alpha 0).
	// The package default uses a transparent track (modern overlay).
	TrackBG Vec4
	// TrackPad is inner padding of the track. Zero: defaultTrackPad (2).
	TrackPad float32

	// ThumbMinHeight is the minimum thumb length along the selected axis.
	// Zero: defaultThumbMinHeight.
	ThumbMinHeight float32
	// Thumb draws the thumb face for the given size. Nil: modern overlay pill
	// (neutral gray; darker on hover/drag). Interaction is handled by
	// ScrollBarExt; only paint here.
	Thumb func(size Vec2)
}

// ScrollBarsAttrs is the legacy accent-only config. Prefer ScrollBarAttrs.
type ScrollBarsAttrs struct {
	Accent Vec4 // zero value: use the package-level Accent
}

// ScrollBarFn draws floating scrollbars for the current container (call after
// ScrollOnInput). Returns the vertical track id if drawn, else the horizontal
// track id if drawn, else nil. Same contract as ScrollBars / ScrollBarExt.
type ScrollBarFn func() ContainerId

// DefaultScrollBarStyle is the built-in modern overlay 2D scrollbar: transparent
// tracks, thin rounded neutral-gray thumbs (darker on hover/drag) on any
// overflowing axis with automatic corner-gap reservation. Use this when you need
// the package look even if DefaultScrollBar was overridden. ScrollBars() uses
// DefaultScrollBar instead.
func DefaultScrollBarStyle() ContainerId {
	// TrackBG zero = transparent. Thumb nil → modern paint in ScrollBarExt.
	return ScrollBarExt(ScrollBarAttrs{Both: true})
}

// DefaultScrollBar is the app-wide scrollbar drawer used by ScrollBars() and by
// widgets that embed a bar (VirtualList, menus, …). Assign at startup to skin
// every standard scrollbar without threading attrs through each call site:
//
//	widgets.DefaultScrollBar = myDarkBar
//
// or SetDefaultScrollBar(myDarkBar). Per-site skins still call ScrollBarExt
// (or DefaultScrollBarStyle) directly. Styled composites use their explicit
// scrollbar paint instead of this callback.
//
// Nil is treated as DefaultScrollBarStyle (SetDefaultScrollBar(nil) restores
// the package default style).
var DefaultScrollBar ScrollBarFn = DefaultScrollBarStyle

// SetDefaultScrollBar sets DefaultScrollBar. A nil fn restores DefaultScrollBarStyle.
func SetDefaultScrollBar(fn ScrollBarFn) {
	if fn == nil {
		DefaultScrollBar = DefaultScrollBarStyle
		return
	}
	DefaultScrollBar = fn
}

// ScrollBars draws the app default floating scrollbars (vertical and horizontal
// as needed) over the current container when content overflows (see
// DefaultScrollBar). Call inside a scrolling container after ScrollOnInput.
func ScrollBars() ContainerId {
	fn := DefaultScrollBar
	if fn == nil {
		fn = DefaultScrollBarStyle
	}
	return fn()
}

// ScrollBarsStyled draws floating vertical and horizontal scrollbars as needed
// using literal supplied colors, with automatic corner-gap reservation.
func ScrollBarsStyled(style ScrollBarStyle) ContainerId {
	return ScrollBarStyled(ScrollBarAttrs{Both: true}, style)
}

// ScrollBarsExt is the legacy accent-only entry point (always package default
// chrome, not DefaultScrollBar). Prefer ScrollBarExt or SetDefaultScrollBar.
func ScrollBarsExt(attrs ScrollBarsAttrs) ContainerId {
	return ScrollBarExt(ScrollBarAttrs{Both: true, Accent: attrs.Accent})
}

// ScrollBarExt draws a floating scrollbar for the current container.
// Returns the track container id, or nil when no bar is needed.
//
// Call after ScrollOnInput on the scrollable container (same timing as before).
func ScrollBarExt(attrs ScrollBarAttrs) ContainerId {
	style := CurrentColorScheme.ScrollBar
	if attrs.TrackBG != (Vec4{}) {
		style.Track = attrs.TrackBG
	}
	return ScrollBarStyled(attrs, style)
}

// ScrollBarStyled uses literal track and thumb colors. A custom Thumb still owns its paint.
// TrackBG and Accent do not alter the supplied style.
func ScrollBarStyled(attrs ScrollBarAttrs, style ScrollBarStyle) ContainerId {
	st := GetScrollingState()
	if attrs.Both {
		needY := st.Axes[1].Needed
		needX := st.Axes[0].Needed
		if !needY && !needX {
			Void()
			return nil
		}
		trackW := attrs.TrackWidth
		if trackW <= 0 {
			trackW = SCROLLBAR_WIDTH
		}
		cornerGap := attrs.CornerGap
		if cornerGap < 0 {
			cornerGap = 0
		} else if cornerGap == 0 && needY && needX {
			cornerGap = trackW
		}
		var yId, xId ContainerId
		if needY {
			yId = scrollBarAxisOnCurrent(1, st, cornerGap, attrs.CornerGap == 0, attrs, style)
		}
		if needX {
			xId = scrollBarAxisOnCurrent(0, st, cornerGap, attrs.CornerGap == 0, attrs, style)
		}
		if yId != nil {
			return yId
		}
		return xId
	}

	axis, cross := 1, 0
	if attrs.Horizontal {
		axis, cross = 0, 1
	}
	if !st.Axes[axis].Needed {
		Void()
		return nil
	}

	h := Use[scrollActivity]("scroll-activity")
	fn := GetFrameNumber()
	if h.barBuiltFrame[axis] == fn {
		return h.barId[axis]
	}

	cornerGap := attrs.CornerGap
	if cornerGap < 0 {
		cornerGap = 0
	} else if cornerGap == 0 {
		if st.Axes[cross].Needed && h.barBuiltFrame[cross] > 0 &&
			(h.barBuiltFrame[cross] == fn || h.barBuiltFrame[cross] == fn-1) {
			cornerGap = h.barTrackW[cross]
			if cornerGap <= 0 {
				cornerGap = SCROLLBAR_WIDTH
			}
		}
	}

	trackId := scrollBarAxisOnCurrent(axis, st, cornerGap, attrs.CornerGap == 0, attrs, style)
	if h.barBuiltFrame[cross] == fn && h.barAutoCorner[cross] && !h.barReservedCorner[cross] {
		RequestStabilize()
	}
	return trackId
}

func scrollBarAxisOnCurrent(axis int, st ScrollBarState, cornerGap float32, autoCorner bool, attrs ScrollBarAttrs, style ScrollBarStyle) ContainerId {
	h := Use[scrollActivity]("scroll-activity")
	fn := GetFrameNumber()
	if h.barBuiltFrame[axis] == fn {
		return h.barId[axis]
	}

	trackW := attrs.TrackWidth
	if trackW <= 0 {
		trackW = SCROLLBAR_WIDTH
	}

	offsetChangeTo := GetScrollOffset()
	trackId, changed := drawScrollBarAxis(
		axis,
		st.Viewport,
		st.Available[axis],
		st.Content[axis],
		cornerGap,
		&offsetChangeTo[axis],
		attrs,
		style,
	)
	if changed {
		SetScrollOffset(offsetChangeTo)
		markScrollActivity()
	}

	h.barBuiltFrame[axis] = fn
	h.barTrackW[axis] = trackW
	h.barReservedCorner[axis] = cornerGap > 0
	h.barAutoCorner[axis] = autoCorner
	h.barId[axis] = trackId
	return trackId
}

// drawScrollBarAxis paints one floating scrollbar axis (0 = X, 1 = Y) on the
// current container and updates *offset when the user clicks the track or drags
// the thumb. Shared by ScrollBarStyled and widgets driving explicit offsets.
func drawScrollBarAxis(axis int, viewport Vec2, availLen, contentLen, cornerGap float32, offset *f32, attrs ScrollBarAttrs, style ScrollBarStyle) (trackId ContainerId, changed bool) {
	cross := 1 - axis
	trackW := attrs.TrackWidth
	if trackW <= 0 {
		trackW = SCROLLBAR_WIDTH
	}
	pad := attrs.TrackPad
	if pad <= 0 {
		pad = defaultTrackPad
	}
	thumbMin := attrs.ThumbMinHeight
	if thumbMin <= 0 {
		thumbMin = defaultThumbMinHeight
	}

	trackExtent, _, thumbLength, thumbOffset, maxScroll, maxThumb := resolveAxisThumbMetrics(
		viewport[axis], availLen, contentLen, *offset, cornerGap, pad, thumbMin,
	)

	// Track + thumb always NoAnimate: scroll chrome snaps with the offset
	// (easing the bar against wheel/drag feels laggy).
	var trackOrigin, trackSize Vec2
	trackOrigin[cross] = max(float32(0), viewport[cross]-trackW)
	trackSize[axis], trackSize[cross] = float32(int(trackExtent)), trackW
	trackFns := []AttrsFn{
		NoAnimate,
		FloatVec(trackOrigin),
		InFront,
		Pad(pad),
		FixSizeVec(trackSize),
		BackgroundVec(style.Track),
		Cursor(CursorDefault),
	}

	trackKey := "scroll-bar-track"
	if axis == 0 {
		trackKey = "scroll-bar-track-x"
		trackFns = append(trackFns, Row)
	}
	ContainerWithKey(trackKey, Attrs(trackFns...), func() {
		trackId = CurrentId()
		desiredThumb := thumbOffset

		if IsHoveredDirectly() && IsClicked() {
			// Jump the thumb so its center meets the click.
			local := Vec2Sub(GetInputState().MousePoint, GetScreenRect().Origin)
			desiredThumb = (local[axis] - pad) - (thumbLength / 2)
			changed = true
		}

		var spacer Vec2
		spacer[axis] = float32(int(thumbOffset))
		Element(Attrs(FixSizeVec(spacer), ClickThrough))

		thumbThickness := trackW - pad*2
		if thumbThickness < 1 {
			thumbThickness = 1
		}
		// Children inherit NoAnimate from the track (cascade).
		var sz Vec2
		sz[axis], sz[cross] = float32(int(thumbLength)), thumbThickness
		Container(Attrs(FixSizeVec(sz)), func() {
			PressAction()
			dragging := IsActive()
			if dragging {
				changed = true
				desiredThumb = thumbOffset + GetFrameInput().Motion[axis]
			}
			if attrs.Thumb != nil {
				attrs.Thumb(sz)
			} else {
				// Modern overlay: neutral gray only (no accent — same idea as
				// text fields). Darker / more opaque on hover and drag.
				// No grip icon — the pill silhouette is the affordance.
				bg := style.Normal
				if dragging {
					bg = style.Pressed
				} else if IsHovered() {
					bg = style.Hovered
				}
				r := sz[cross] / 2
				if r < 1 {
					r = 1
				}
				Element(Attrs(
					FixSizeVec(sz),
					Corners(r),
					BackgroundVec(bg),
				))
			}
		})

		if changed && maxThumb > 0 {
			v := maxScroll * (desiredThumb / maxThumb)
			v = max(float32(0), min(v, maxScroll))
			*offset = v
		}
	})

	return trackId, changed
}

// StringHeadersEqual reports whether a and b are the same string by identity —
// same backing pointer and length — without comparing their contents. It's a
// fast "is this literally the same string value" check for stable/interned
// strings; distinct allocations of equal content are not equal.
func StringHeadersEqual(a, b string) bool {
	return unsafe.StringData(a) == unsafe.StringData(b) && len(a) == len(b)
}

// LargeTextListKey is the VirtualListView key used by LargeText. Call
// VirtualListView_ScrollToIndex(LargeTextListKey, 0) when the user explicitly
// opens a different file — not when content merely finishes loading.
const LargeTextListKey = "large-text-list"

// LargeTextAttrs configures LargeTextExt / LargeTextStyledExt.
type LargeTextAttrs struct {
	NoSelect bool // false (default) enables LineSelection + CursorText + Copy/SelectAll
}

// LargeTextStyle supplies literal scrollbar, selection, and focus-ring paint
// for LargeTextStyledExt. Zero values are transparent; *Styled variants never
// read CurrentColorScheme.
type LargeTextStyle struct {
	ScrollBar ScrollBarStyle
	Selection Vec4
	FocusRing Vec4
}

// LargeTextStyleForScheme derives LargeText colors from s.
func LargeTextStyleForScheme(s ColorScheme) LargeTextStyle {
	return LargeTextStyle{
		ScrollBar: s.ScrollBar,
		Selection: s.TextInput.Selection,
		FocusRing: s.FocusRing,
	}
}

// LargeText renders a large read-only text blob in a scrolling viewport with
// multi-line drag, word/line selection, and clipboard copy enabled by default.
// Lines are addressed as offsets into the source string (not a []string of
// per-line headers), so only visible rows allocate string views. The full
// newline scan runs in the background; the first ~500 lines are available
// immediately. Switching corpora is cheap: the old []int index is dropped
// without freeing millions of string headers on the frame path.
//
// Text identity uses StringHeadersEqual: callers must keep a stable string
// (same backing pointer across frames). Scroll is preserved across the
// tip→full update; reset it yourself on explicit open via
// VirtualListView_ScrollToIndex(LargeTextListKey, 0).
func LargeText(text string, styleFn ...TextStyleFn) {
	LargeTextExt(text, LargeTextAttrs{}, styleFn...)
}

// LargeTextExt renders a themed large read-only text blob with explicit attrs
// (e.g. NoSelect to opt out of text selection).
func LargeTextExt(text string, attrs LargeTextAttrs, styleFn ...TextStyleFn) {
	largeText(text, attrs, LargeTextStyleForScheme(CurrentColorScheme), ScrollBars, styleFn...)
}

// LargeTextStyled supplies scrollbar paint; text colors inherit or use styleFn.
func LargeTextStyled(text string, scrollStyle ScrollBarStyle, styleFn ...TextStyleFn) {
	LargeTextStyledExt(text, LargeTextAttrs{}, LargeTextStyle{
		ScrollBar: scrollStyle,
		Selection: SelectionColor,
	}, styleFn...)
}

// LargeTextStyledExt supplies literal scrollbar, selection, and focus-ring
// colors (never reads CurrentColorScheme).
func LargeTextStyledExt(text string, attrs LargeTextAttrs, style LargeTextStyle, styleFn ...TextStyleFn) {
	largeText(text, attrs, style, scrollBarWithStyle(style.ScrollBar), styleFn...)
}

func largeText(text string, attrs LargeTextAttrs, style LargeTextStyle, scrollBar ScrollBarFn, styleFn ...TextStyleFn) {
	Container(Attrs(Viewport, NoAnimate), func() {
		type _LargeText struct {
			gen     atomic.Uint64 // bumped on each new text; stale scanners bail
			text    string
			starts  []int // byte offset of each line start in text
			lastEnd int   // exclusive end of last tip line; -1 → len(text)
			sel     LineSelection
		}

		data := Use[_LargeText]("large-text")

		if !StringHeadersEqual(data.text, text) {
			data.text = text
			data.sel.Clear()
			gen := data.gen.Add(1)
			data.starts, data.lastEnd = scanLineStarts(text, 500)
			RequestNextFrame()
			go func(text string, gen uint64) {
				t0 := time.Now()
				starts, lastEnd := scanLineStarts(text, 0)
				log.Printf("%d lines indexed in %v", len(starts), time.Since(t0))
				Post(func() {
					if data.gen.Load() != gen {
						return
					}
					data.starts = starts
					data.lastEnd = lastEnd
				})
			}(text, gen)
		}

		textStyle := TextStyle(styleFn...)
		vpad := textStyle.FontSize / 4
		n := len(data.starts)
		lineText := func(idx int) string {
			return lineAt(data.text, data.starts, data.lastEnd, idx)
		}

		type LineNo int

		itemKey := func(idx int) any {
			return LineNo(idx)
		}

		itemView := func(idx int, width f32) {
			shaped := ShapeTextMax(lineText(idx), textStyle, width)
			if attrs.NoSelect {
				Container(Attrs(Pad2(vpad, 0), Expand, MaxWidth(width)), func() {
					ShapedTextLayoutStyled(shaped, textStyle, 0, 0, Vec4{})
				})
				return
			}
			Container(Attrs(Pad2(vpad, 0), Expand, MaxWidth(width), Cursor(CursorText)), func() {
				if IsHovered() {
					data.sel.Hit(idx, shaped)
				}
				drawLineSelectionRow(idx, shaped, &data.sel, textStyle, vpad, style.Selection)
			})
		}

		itemHeight := func(idx int, width f32) f32 {
			shaped := ShapeTextMax(lineText(idx), textStyle, width)
			var height f32
			for _, shapedLine := range shaped.Lines {
				height += shapedLine.Height
			}
			return height + (vpad * 2)
		}

		hooks := vlistHooks{focusRing: style.FocusRing}
		if !attrs.NoSelect {
			hooks.onViewport = func() {
				ProcessAccessAction(AccessFocus, false)
				scrollAct := Use[scrollActivity]("scroll-activity")
				onScrollBar := (scrollAct.barId[0] != nil && IdIsHovered(scrollAct.barId[0])) ||
					(scrollAct.barId[1] != nil && IdIsHovered(scrollAct.barId[1]))
				LineSelectionFrameFocused(&data.sel, IsHovered() && !onScrollBar, HasFocus(), n, lineText)
			}
		}

		virtualListViewWithHooks(LargeTextListKey, VirtualListAttrs{
			ItemCount:      n,
			ItemKey:        itemKey,
			ItemHeight:     itemHeight,
			ItemView:       itemView,
			KeyboardScroll: true,
		}, scrollBar, hooks)
	})
}

// scanLineStarts returns byte offsets of each line start in text.
// maxLines <= 0 indexes the whole string; otherwise stops after that many
// complete lines. lastEnd is the exclusive end of the final returned line
// when the scan is truncated mid-file (-1 means use len(text)).
func scanLineStarts(text string, maxLines int) (starts []int, lastEnd int) {
	lastEnd = -1
	if text == "" {
		return []int{0}, -1
	}
	capHint := 64
	if maxLines > 0 {
		capHint = maxLines
	} else if len(text) > 64 {
		capHint = len(text)/32 + 1
	}
	starts = make([]int, 0, capHint)
	starts = append(starts, 0)
	for i := 0; i < len(text); i++ {
		if text[i] != '\n' {
			continue
		}
		if maxLines > 0 && len(starts) >= maxLines {
			lastEnd = i
			return starts, lastEnd
		}
		if i+1 < len(text) {
			starts = append(starts, i+1)
		} else {
			starts = append(starts, len(text))
		}
	}
	return starts, -1
}

// lineAt returns the idx-th line as a slice of text (no trailing newline).
// lastEnd < 0 means the last line runs to len(text); otherwise it bounds the
// last tip line when the index was truncated.
func lineAt(text string, starts []int, lastEnd, idx int) string {
	if idx < 0 || idx >= len(starts) {
		return ""
	}
	lo := starts[idx]
	if lo > len(text) {
		return ""
	}
	hi := len(text)
	if idx+1 < len(starts) {
		hi = starts[idx+1]
		if hi > 0 && hi <= len(text) && text[hi-1] == '\n' {
			hi--
		}
	} else if lastEnd >= 0 {
		hi = lastEnd
	} else if hi > lo && text[hi-1] == '\n' {
		hi--
	}
	if lo > hi {
		return ""
	}
	return text[lo:hi]
}

// ZeroIfNaN returns a, or 0 when a is NaN.
func ZeroIfNaN(a f32) f32 {
	if math.IsNaN(float64(a)) {
		return 0
	} else {
		return a
	}
}

// ItemKeyFn returns a stable, unique key for the item at index (see
// VirtualListAttrs.ItemKey).
type ItemKeyFn = func(index int) any

// ItemHeightFn returns the height of the item at index for the given content
// width (see VirtualListAttrs.ItemHeight).
type ItemHeightFn = func(index int, width f32) f32

// ItemViewFn renders the item at index for the given content width (see
// VirtualListAttrs.ItemView).
type ItemViewFn = func(index int, width f32)

// VirtualListAttrs is the full configuration for VirtualListViewExt.
type VirtualListAttrs struct {
	// ItemCount is the number of items in the list.
	ItemCount int

	// ItemKey returns a stable, unique identity for the item at index — used
	// for its per-row ContainerWithKey identity and scroll/animation bookkeeping.
	ItemKey ItemKeyFn

	// ItemHeight returns the height of the item at index for the given
	// content width. Optional: if nil, VirtualList measures ItemView with
	// shirei.Measure under the row width (same builder as paint). Prefer a
	// custom fn only for cheap fixed/heuristic heights.
	ItemHeight ItemHeightFn

	// ItemView renders the item at index for the given content width.
	// Also used for auto-height when ItemHeight is nil.
	ItemView ItemViewFn

	// ContentWidth, when > 0, sets the minimum horizontal width of each row
	// slot (enabling 2D horizontal scrolling when ContentWidth > viewport width).
	// Zero preserves the default (viewport width minus SCROLLBAR_WIDTH).
	ContentWidth f32

	// OutScrollOffset, if non-nil, is written at the end of this call with the
	// settled vertical scroll offset (after clamps and any ScrollTo/
	// ScrollToEnd/ScrollIntoView applied this frame). Read-only from the
	// caller's perspective — the list never reads it back.
	OutScrollOffset *f32

	// OutScrollOffsetX, if non-nil, is written at the end of this call with the
	// settled horizontal scroll offset (same timing as OutScrollOffset).
	OutScrollOffsetX *f32

	// OutMaxScrollOffset, if non-nil, is written at the end of this call with
	// the settled maximum scroll offset (content height − viewport). Same
	// timing as OutScrollOffset.
	OutMaxScrollOffset *f32

	// OutFirstVisible / OutLastVisible, if non-nil, are written with the
	// inclusive index range of rows the list actually built this frame
	// (the painted window). Empty list → both -1. Same timing as OutScrollOffset.
	// This is the list's own truth — do not re-derive from scrollY + guessed heights.
	OutFirstVisible *int
	OutLastVisible  *int

	// AvgSampleTop / AvgSampleBottom are how many items from each end feed the
	// average-height TotalHeight estimate (TotalHeight ≈ avg × ItemCount).
	// Both zero → defaults (top N=50, bottom 0). Overlap is not double-counted:
	// if top+bottom ≥ ItemCount, every row is sampled once and the mean is
	// exact. Cheap ItemHeight callers can pass (n+1)/2 and n/2 to cover the
	// whole list. See docs/virtual-list.md §5 when the default sample mis-
	// estimates the scrollbar range (region-skewed heights).
	AvgSampleTop    int
	AvgSampleBottom int

	// KeyboardScroll makes the list viewport Focusable and enables Up/Down/
	// PageUp/PageDown/Home/End (and horizontal Left/Right when ContentWidth
	// overflows) while focused. Opt-in so composite widgets (e.g. FileSelector
	// or selection Tables) retain their own Tab order and key handling.
	KeyboardScroll bool
}

// command wiring: one-line wrappers over shirei's PostCommand/TakeCommand
// so call sites read as widget verbs.
const vlistWidget = "widgets.VirtualList"
const vlistScrollIntoView = "scroll-into-view"

// VirtualListScrollIntoView asks the list whose key (VirtualListView's/
// VirtualListViewExt's key argument) is listKey to bring the item with itemKey
// into view on its next render — minimally: no scroll if fully visible, else
// aligned to the nearest edge. Last request wins; unconsumed requests expire
// after one frame.
func VirtualListScrollIntoView(listKey any, itemKey any) {
	PostCommand(vlistWidget, listKey, vlistScrollIntoView, itemKey)
}

func _VirtualListTakeScrollIntoView(listKey any) (any, bool) {
	if listKey == nil {
		return nil, false
	}
	return TakeCommand[any](vlistWidget, listKey, vlistScrollIntoView)
}

const vlistScrollIntoViewIndex = "scroll-into-view-index"

// vlistToReveal is the payload for VirtualListScrollIntoViewIndex and sub-rect reveal.
// When SubHeight == 0, the entire item [0, itemHeight] is revealed.
type vlistToReveal struct {
	Index     int
	SubOffset f32
	SubHeight f32
}

// VirtualListScrollIntoViewIndex asks the list to minimally bring the item at
// index into view on its next render — O(1) even in large lists without
// scanning itemKeyFn. Last request wins; unconsumed requests expire after one frame.
func VirtualListScrollIntoViewIndex(listKey any, index int) {
	if listKey == nil {
		return
	}
	PostCommand(vlistWidget, listKey, vlistScrollIntoViewIndex, vlistToReveal{Index: index})
}

// vlistScrollIntoViewSubRect reveals [subOffset, subOffset+subHeight] inside
// item index minimally within the viewport (used by wrapped TextEditor for
// sub-row caret reveal inside tall wrapped paragraphs).
func vlistScrollIntoViewSubRect(listKey any, index int, subOffset, subHeight f32) {
	if listKey == nil {
		return
	}
	PostCommand(vlistWidget, listKey, vlistScrollIntoViewIndex, vlistToReveal{
		Index:     index,
		SubOffset: max(f32(0), subOffset),
		SubHeight: max(f32(0), subHeight),
	})
}

func _VirtualListTakeScrollIntoViewIndex(listKey any) (vlistToReveal, bool) {
	if listKey == nil {
		return vlistToReveal{}, false
	}
	return TakeCommand[vlistToReveal](vlistWidget, listKey, vlistScrollIntoViewIndex)
}

const vlistScrollToX = "scroll-to-x"

// VirtualListView_ScrollToX asks the list to set its horizontal scroll to
// offset pixels (clamped) on its next render.
func VirtualListView_ScrollToX(listKey any, offset f32) {
	if listKey == nil {
		return
	}
	PostCommand(vlistWidget, listKey, vlistScrollToX, offset)
}

func _VirtualListTakeScrollToX(listKey any) (f32, bool) {
	if listKey == nil {
		return 0, false
	}
	return TakeCommand[f32](vlistWidget, listKey, vlistScrollToX)
}

const vlistScrollByX = "scroll-by-x"

// VirtualListView_ScrollByX asks the list to adjust its horizontal scroll by
// delta pixels (clamped) on its next render.
func VirtualListView_ScrollByX(listKey any, delta f32) {
	if listKey == nil {
		return
	}
	PostCommand(vlistWidget, listKey, vlistScrollByX, delta)
}

func _VirtualListTakeScrollByX(listKey any) (f32, bool) {
	if listKey == nil {
		return 0, false
	}
	return TakeCommand[f32](vlistWidget, listKey, vlistScrollByX)
}

const vlistScrollToEnd = "scroll-to-end"

// VirtualListView_ScrollToEnd asks the list to set its vertical scroll so the
// content end sits margin pixels below the bottom of the viewport (margin 0 =
// flush with the last row). The list measures a real tail rather than trusting
// the average-height TotalHeight estimate, and seeds the anchor near the end so
// large lists do not walk from a stale top anchor.
//
// Use this for pin-to-bottom (e.g. LogView): re-post each frame while pinned.
// Prefer ScrollToIndex for “show this item” restores — do not program in raw
// pixel offsets (variable row heights make them unstable).
func VirtualListView_ScrollToEnd(listKey any, margin f32) {
	PostCommand(vlistWidget, listKey, vlistScrollToEnd, max(f32(0), margin))
}

func _VirtualListTakeScrollToEnd(listKey any) (f32, bool) {
	if listKey == nil {
		return 0, false
	}
	return TakeCommand[f32](vlistWidget, listKey, vlistScrollToEnd)
}

const vlistScrollToIndex = "scroll-to-index"

// vlistToIndex is the payload for ScrollToIndex / ScrollToIndexAt.
type vlistToIndex struct {
	Index int
	// Frac places the item's top (plus SubOffset) at this fraction of the
	// viewport height (0 = top of view, 0.5 = middle, 1 = bottom). Clamped to [0, 1].
	Frac      f32
	SubOffset f32
}

// VirtualListView_ScrollToIndex asks the list to put item index at the top of
// the viewport on its next render (clamped if the tail is shorter than the
// viewport). Uses the list's own height walk, not a caller-supplied Y.
// Last request wins among scroll commands that frame.
func VirtualListView_ScrollToIndex(listKey any, index int) {
	VirtualListView_ScrollToIndexAt(listKey, index, 0)
}

// VirtualListView_ScrollToIndexAt is like ScrollToIndex, but places the item's
// top at viewportFrac of the viewport height (0 = top, ~0.5 = middle, 1 =
// bottom). Useful for find-next/prev so hits land mid-view rather than flush
// to the top edge. The list still owns height walking and clamping.
func VirtualListView_ScrollToIndexAt(listKey any, index int, viewportFrac f32) {
	if listKey == nil {
		return
	}
	PostCommand(vlistWidget, listKey, vlistScrollToIndex, vlistToIndex{Index: index, Frac: viewportFrac})
}

// vlistScrollToIndexSubAt positions itemTop + subOffset at viewportFrac of the
// viewport height (used by wrapped TextEditor for Find match jumping).
func vlistScrollToIndexSubAt(listKey any, index int, subOffset, viewportFrac f32) {
	if listKey == nil {
		return
	}
	PostCommand(vlistWidget, listKey, vlistScrollToIndex, vlistToIndex{
		Index:     index,
		Frac:      viewportFrac,
		SubOffset: max(f32(0), subOffset),
	})
}

func _VirtualListTakeScrollToIndex(listKey any) (vlistToIndex, bool) {
	if listKey == nil {
		return vlistToIndex{}, false
	}
	return TakeCommand[vlistToIndex](vlistWidget, listKey, vlistScrollToIndex)
}

const vlistScrollTo = "scroll-to"

// VirtualListView_ScrollTo asks the list to set its vertical scroll to offset
// pixels (clamped) on its next render. Pair with OutScrollOffset to
// save/restore a fixed-height list (Table). Prefer ScrollToIndex when row
// heights vary. Last request wins among scroll commands that frame.
func VirtualListView_ScrollTo(listKey any, offset f32) {
	if listKey == nil {
		return
	}
	PostCommand(vlistWidget, listKey, vlistScrollTo, offset)
}

func _VirtualListTakeScrollTo(listKey any) (f32, bool) {
	if listKey == nil {
		return 0, false
	}
	return TakeCommand[f32](vlistWidget, listKey, vlistScrollTo)
}

// VirtualListView renders a scrolling list whose items may have different
// heights, laying out only the visible rows. key is forwarded to
// ContainerWithKey (nil = anonymous positional identity) and is the address that
// VirtualListScrollIntoView and the other command helpers post to — use a typed
// pointer to app-owned data, unique among live widgets.
//
// itemHeightFn may be nil: heights are then measured from itemViewFn via Measure.
func VirtualListView(key any, itemCount int, itemKeyFn ItemKeyFn, itemHeightFn ItemHeightFn, itemViewFn ItemViewFn) {
	VirtualListViewExt(key, VirtualListAttrs{
		ItemCount:  itemCount,
		ItemKey:    itemKeyFn,
		ItemHeight: itemHeightFn,
		ItemView:   itemViewFn,
	})
}

// VirtualListViewExt is VirtualListView with the full configuration surface;
// see VirtualListAttrs.
func VirtualListViewExt(key any, attrs VirtualListAttrs) {
	virtualListViewWithHooks(key, attrs, ScrollBars, vlistHooks{focusRing: CurrentColorScheme.FocusRing})
}

// VirtualListViewStyled supplies explicit scrollbar paint; item content owns its colors.
func VirtualListViewStyled(key any, attrs VirtualListAttrs, style ScrollBarStyle) {
	virtualListView(key, attrs, scrollBarWithStyle(style))
}

func scrollBarWithStyle(style ScrollBarStyle) ScrollBarFn {
	return func() ContainerId { return ScrollBarsStyled(style) }
}

type vlistHooks struct {
	suppressScroll func() bool
	onViewport     func()
	onRow          func(index int, topY, height f32)
	afterViewport  func(size Vec2)
	focusRing      Vec4
}

func virtualListView(key any, attrs VirtualListAttrs, scrollBar ScrollBarFn) {
	virtualListViewWithHooks(key, attrs, scrollBar, vlistHooks{})
}

func virtualListViewWithHooks(key any, attrs VirtualListAttrs, scrollBar ScrollBarFn, hooks vlistHooks) {
	ContainerWithKey(key, Attrs(Viewport), func() {
		virtualListBody(key, attrs, scrollBar, hooks)
	})
}

func virtualListBody(key any, attrs VirtualListAttrs, scrollBar ScrollBarFn, hooks vlistHooks) {
	// the body works in terms of these locals (also captured by the closures
	// below); attrs just carries them in
	itemCount := attrs.ItemCount
	itemKeyFn := attrs.ItemKey
	itemHeightFn := attrs.ItemHeight
	itemViewFn := attrs.ItemView
	/*

		Requirements and constraints:

		- Smooth scrolling must be smooth
		- Random access must be possible (e.g. to the middle of the screen!)
		- Scrolling near the bottom or top must look normal
		- Scrollbar thumbsize must not change radically as you scroll up and down
		- Changing width must not cause a visual scrolling of items (stablize scroll position)

		Strategy

		- When smooth scrolling, scroll relative to a known anchor
		- Keep updating the anchor to be the first item in view
		- When random scrolling, use heuristic based on average height
		- Use the top N elements to compute average height
	*/

	// N is the default sample window: average-height head sample, near-end
	// tail walks, and jump-scroll edge re-anchors all use it (or N*2).
	const N = 50

	// Resolve average sample sizes from attrs (see VirtualListAttrs).
	// Both zero → historical default: top N, bottom 0.
	avgTop := attrs.AvgSampleTop
	avgBot := attrs.AvgSampleBottom
	if avgTop == 0 && avgBot == 0 {
		avgTop = N
	}
	if avgTop < 0 {
		avgTop = 0
	}
	if avgBot < 0 {
		avgBot = 0
	}

	type ItemOffset struct {
		Index  int
		Offset f32
	}

	type VirtualListState struct {
		// the anchor is an invariant that is to be maintained in order to
		// preserve the appearance of consistent smooth continuous scrolling
		Anchor ItemOffset

		// state used to handle width resizing
		TotalHeight f32

		// known view state; used to detect changes
		ScrollOffset f32
		Width        f32

		// VirtualListView_ScrollToEnd latch: margin is distance from the
		// content bottom (0 = flush end). Survives the width-unknown first
		// frame and multi-frame settle while the tail is still learning.
		endMargin f32
		toEnd     bool

		// VirtualListView_ScrollToIndex / At: pin this item; Frac is where its
		// top (plus SubOffset) sits in the viewport (0 = top edge).
		toIndex     int
		toIndexFrac f32
		toIndexSub  f32
		hasToIndex  bool

		// VirtualListView_ScrollTo: pixel offset restore (fixed-height lists).
		toOffset    f32
		hasToOffset bool

		// VirtualListScrollIntoViewIndex: reveal item index (or sub-rect) minimally.
		toReveal         vlistToReveal
		hasToRevealIndex bool

		// Horizontal scroll commands (ScrollToX / ScrollByX).
		toOffsetX    f32
		hasToOffsetX bool
		byOffsetX    f32
		hasByOffsetX bool

		// Learned content-end floor: max of the average-height estimate and
		// extents measured while scrolling / ScrollToEnd. Average-height
		// alone undershoots when lower rows are taller than the top sample
		// (continuous wheel then clamps at a FALSE BOTTOM). Invalidated
		// when width or itemCount changes.
		endFloor      f32
		endFloorCount int
		endFloorWidth f32
	}

	// heightOf: explicit ItemHeight, or Measure(ItemView) with no cache.
	heightOf := func(index int, width f32) f32 {
		if itemHeightFn != nil {
			return max(1, itemHeightFn(index, width))
		}
		if itemViewFn == nil {
			return 1
		}
		h := Measure(Vec2{width, 0}, func() {
			itemViewFn(index, width)
		})[1]
		if h < 1 {
			return 1
		}
		return h
	}

	// computeAverageHeight samples up to avgTop items from the head and
	// avgBot from the tail. Ranges that meet or overlap are not double-counted
	// (top+bottom ≥ itemCount → every row once → exact mean).
	computeAverageHeight := func(width f32) f32 {
		if itemCount <= 0 {
			return 1
		}
		topN := min(avgTop, itemCount)
		botN := min(avgBot, itemCount)
		if topN+botN <= 0 {
			return 1
		}
		var seenHeight f32
		var seen int
		if topN+botN >= itemCount {
			for i := 0; i < itemCount; i++ {
				seenHeight += heightOf(i, width)
			}
			return seenHeight / f32(itemCount)
		}
		for i := 0; i < topN; i++ {
			seenHeight += heightOf(i, width)
			seen++
		}
		for i := itemCount - botN; i < itemCount; i++ {
			seenHeight += heightOf(i, width)
			seen++
		}
		return seenHeight / f32(seen)
	}

	// sumHeightsFrom is Σ heightOf(i) for i in [from, itemCount).
	sumHeightsFrom := func(from int, width f32) f32 {
		var s f32
		for i := from; i < itemCount; i++ {
			s += max(1, heightOf(i, width))
		}
		return s
	}

	itemOffsetFromAnchor := func(width f32, anchor ItemOffset, scrollOffset f32) ItemOffset {
		/*
			The purpose of this computation is to support smooth scrolling
			relative to an anchor

			Given an anchor defined by (index, offset), we want to find the
			(index, offset) of the first item in the visible window, given the
			scroll offset

			We iterate from the anchor offset upward or downward until we find
			the item where:

				space_before < scroll_offset && space_before + height > scroll_offset

			----- space before ------------ ┌────────────────┐
			----- scroll offset ----------- │     index      │  height
			                                └────────────────┘
			                                        •
			                                        •
			                                        •
			----- anchor offset ----------- ┌────────────────┐
			                                │  anchor_index  │
			                                └────────────────┘
		*/

		if itemCount <= 0 {
			return ItemOffset{}
		}

		var result = anchor
		if result.Index < 0 {
			result = ItemOffset{}
		}
		if result.Index >= itemCount {
			result.Index = itemCount - 1
		}

		if scrollOffset < result.Offset {
			// scrolling up
			for result.Index > 0 {
				result.Index--
				result.Offset -= heightOf(result.Index, width)
				if result.Offset <= scrollOffset {
					break
				}
			}
		} else {
			// scrolling down
			for result.Index < itemCount-1 {
				h := heightOf(result.Index, width)
				if result.Offset+h > scrollOffset {
					break
				}
				result.Offset += h
				result.Index++
			}
		}

		return result
	}

	// for handling random-access scrolling!
	anchorFromOffset := func(width f32, avgHeight f32, scrollOffset f32) ItemOffset {
		// Special case when number of items is less than N*2
		if itemCount <= N*2 {
			return itemOffsetFromAnchor(width, ItemOffset{}, scrollOffset)
		}

		// round to nearest multiple of assumedHeight
		var anchor ItemOffset
		anchor.Offset = f32(int(scrollOffset/avgHeight)) * avgHeight
		anchor.Index = int(ZeroIfNaN(anchor.Offset / avgHeight))

		// Special handling for items near the edges
		if anchor.Index <= N {
			return itemOffsetFromAnchor(width, ItemOffset{}, scrollOffset)
		} else if anchor.Index >= itemCount-N {
			// no need to call countTotalHeight because we know itemCount is not
			// smaller than N*2
			var totalHeight = avgHeight * f32(itemCount)
			var offset = totalHeight
			for i := itemCount - 1; i >= anchor.Index; i-- {
				offset -= heightOf(i, width)
			}
			anchor.Offset = offset
			return anchor
		} else {
			return anchor
		}
	}

	if hooks.suppressScroll == nil || !hooks.suppressScroll() {
		ScrollOnInput()
	}
		if attrs.KeyboardScroll {
			ModAttrs(Focusable)
			scrollAct := Use[scrollActivity]("scroll-activity")
			onScrollBar := (scrollAct.barId[0] != nil && IdIsHovered(scrollAct.barId[0])) ||
				(scrollAct.barId[1] != nil && IdIsHovered(scrollAct.barId[1]))
			if !onScrollBar {
				FocusOnClick()
			}
			if hooks.onViewport == nil {
				ProcessAccessAction(AccessFocus, false)
			}
		}
		if hooks.onViewport != nil {
			hooks.onViewport()
		}

		var state = Use[VirtualListState]("virtual-list-state")

		// consume scroll commands right away — even a pass that can't
		// lay anything out yet (width unknown, below) must latch the
		// target, or a command posted at tab-switch time would sit out the
		// early-returning first frame and expire. Last-taken wins when both
		// are posted in the same frame (callers should only use one).
		if margin, ok := _VirtualListTakeScrollToEnd(key); ok {
			state.endMargin = max(0, margin)
			state.toEnd = true
			state.hasToIndex = false
			state.hasToOffset = false
			state.hasToRevealIndex = false
		}
		if cmd, ok := _VirtualListTakeScrollToIndex(key); ok {
			state.toIndex = cmd.Index
			state.toIndexFrac = cmd.Frac
			state.toIndexSub = cmd.SubOffset
			state.hasToIndex = true
			state.toEnd = false
			state.hasToOffset = false
			state.hasToRevealIndex = false
		}
		if off, ok := _VirtualListTakeScrollTo(key); ok {
			state.toOffset = off
			state.hasToOffset = true
			state.toEnd = false
			state.hasToIndex = false
			state.hasToRevealIndex = false
		}
		if rev, ok := _VirtualListTakeScrollIntoViewIndex(key); ok {
			state.toReveal = rev
			state.hasToRevealIndex = true
		}
		if offX, ok := _VirtualListTakeScrollToX(key); ok {
			state.toOffsetX = offX
			state.hasToOffsetX = true
			state.hasByOffsetX = false
			state.byOffsetX = 0
		}
		if dx, ok := _VirtualListTakeScrollByX(key); ok {
			if state.hasToOffsetX {
				state.toOffsetX += dx
			} else {
				state.byOffsetX += dx
				state.hasByOffsetX = true
			}
		}
		// ScrollToEnd is applied after width is known (needs a real tail measure).
		if state.toEnd {
			if itemCount == 0 {
				state.toEnd = false
			} else if GetRenderData().ContentSize[1] == 0 {
				// keep the latch alive across the empty / width-unknown first frames
				RequestNextFrame()
			}
		}
		// ScrollToIndex: keep requesting frames until width is known so a
		// tab-restore command is not lost on the first empty pass.
		if state.hasToIndex && GetRenderData().ContentSize[1] == 0 && itemCount > 0 {
			RequestNextFrame()
		}
		if state.hasToOffset && GetRenderData().ContentSize[1] == 0 && itemCount > 0 {
			RequestNextFrame()
		}
		if state.hasToRevealIndex && GetRenderData().ContentSize[1] == 0 && itemCount > 0 {
			RequestNextFrame()
		}

		size := GetResolvedSize()
		usableW := max(0, size[0]-SCROLLBAR_WIDTH)
		rowW := usableW
		if attrs.ContentWidth > 0 {
			rowW = max(usableW, attrs.ContentWidth)
		}
		maxScrollX := max(f32(0), rowW-size[0])
		if size[0] > 0 && (state.hasToOffsetX || state.hasByOffsetX) {
			cur := GetScrollOffset()
			nextX := cur[0]
			if state.hasToOffsetX {
				nextX = state.toOffsetX
				state.hasToOffsetX = false
			}
			if state.hasByOffsetX {
				nextX += state.byOffsetX
				state.byOffsetX = 0
				state.hasByOffsetX = false
			}
			nextX = max(f32(0), min(nextX, maxScrollX))
			if nextX != cur[0] {
				cur[0] = nextX
				SetScrollOffset(cur)
				RequestNextFrame()
			}
		}

		// after horizontal restores, so the thumb draws from this frame's offset
		scrollBar()

		var widthChanged bool

		scroll := GetScrollOffset()
		if size[0] > 0 {
			clampedX := max(f32(0), min(scroll[0], maxScrollX))
			if clampedX != scroll[0] {
				scroll[0] = clampedX
				SetScrollOffset(scroll)
			}
		}

		width := rowW
		if usableW <= 0 {
			// we can't do anything until width is known
			if attrs.OutScrollOffset != nil {
				*attrs.OutScrollOffset = scroll[1]
			}
			if attrs.OutScrollOffsetX != nil {
				*attrs.OutScrollOffsetX = scroll[0]
			}
			if attrs.OutMaxScrollOffset != nil {
				*attrs.OutMaxScrollOffset = 0
			}
			if attrs.OutFirstVisible != nil {
				*attrs.OutFirstVisible = -1
			}
			if attrs.OutLastVisible != nil {
				*attrs.OutLastVisible = -1
			}
			RequestNextFrame()
			return
		}

		horizOverflow := rowW > size[0]+scrollOverflowEps && size[0] > 0
		var bottomGutter f32
		if itemCount > 0 && horizOverflow {
			bottomGutter = SCROLLBAR_WIDTH
		}
		effectiveViewH := max(f32(1), size[1]-bottomGutter)

		// compute average height
		avgHeight := computeAverageHeight(width)

		var totalHeight0 = state.TotalHeight
		// Base estimate: mean(sample) × count. Exact when the sample covers
		// every row; approximate otherwise (top/bottom skew).
		state.TotalHeight = avgHeight * f32(itemCount)
		// Keep extents learned from *exact* rest measures while geometry is
		// unchanged (tall-tail under-estimate). Invalidate on count/width change.
		if state.endFloorCount != itemCount || state.endFloorWidth != width {
			state.endFloor = 0
			state.endFloorCount = itemCount
			state.endFloorWidth = width
		}
		if state.endFloor > state.TotalHeight {
			state.TotalHeight = state.endFloor
		}

		// Content can shrink while a scroll position from taller content is
		// still in effect — one list instance reused for a smaller data set, or
		// a live list losing rows. A stale anchor or offset would then index
		// past the current items and panic in itemOffsetFromAnchor. Clamp both
		// back into range before any height is read. Also reject negative
		// offsets (e.g. thumb dragged past the top before ScrollBars clamped):
		// renderedHeight = -(scroll - spaceBefore) would otherwise start huge
		// and the visible-row loop would stop after one item.
		maxScroll := max(0, state.TotalHeight+bottomGutter-size[1])
		if scroll[1] < 0 || scroll[1] > maxScroll {
			scroll[1] = max(f32(0), min(scroll[1], maxScroll))
			SetScrollOffset(Vec2{scroll[0], scroll[1]})
		}
		if state.ScrollOffset < 0 || state.ScrollOffset > maxScroll {
			state.ScrollOffset = max(f32(0), min(state.ScrollOffset, maxScroll))
		}
		if state.Anchor.Index >= itemCount {
			state.Anchor = ItemOffset{}
		}

		if attrs.KeyboardScroll && HasFocus() && itemCount > 0 {
			if k := GetFrameInput().Key; k != KeyCodeNone {
				mods := GetInputState().Modifiers
				lineStep := max(f32(32), min(avgHeight, effectiveViewH*0.4))
				pageStep := max(f32(32), effectiveViewH*0.9)
				handled := false
				if mods == 0 {
					switch k {
					case KeyDown:
						targetY := min(maxScroll, scroll[1]+lineStep)
						state.toEnd = false
						scroll[1] = targetY
						SetScrollOffset(scroll)
						handled = true
					case KeyUp:
						targetY := max(f32(0), scroll[1]-lineStep)
						state.toEnd = false
						scroll[1] = targetY
						SetScrollOffset(scroll)
						handled = true
					case KeyPageDown:
						targetY := min(maxScroll, scroll[1]+pageStep)
						state.toEnd = false
						scroll[1] = targetY
						SetScrollOffset(scroll)
						handled = true
					case KeyPageUp:
						targetY := max(f32(0), scroll[1]-pageStep)
						state.toEnd = false
						scroll[1] = targetY
						SetScrollOffset(scroll)
						handled = true
					case KeyHome:
						state.toEnd = false
						scroll[1] = 0
						SetScrollOffset(scroll)
						handled = true
					case KeyEnd:
						state.toEnd = true
						state.endMargin = 0
						handled = true
					}
				}
				if !handled && (k == KeyLeft || k == KeyRight) && maxScrollX > scrollOverflowEps && mods&^ModShift == 0 {
					step := f32(48)
					if mods&ModShift != 0 {
						step = max(f32(48), size[0]*0.8)
					}
					if k == KeyLeft {
						step = -step
					}
					scroll[0] = max(f32(0), min(scroll[0]+step, maxScrollX))
					SetScrollOffset(scroll)
					handled = true
				}
				if handled {
					ShowFocusIndicator()
					GetFrameInput().Key = KeyCodeNone
					RequestNextFrame()
				}
			}
		}

		var scrollOffset0 = state.ScrollOffset

		if width != state.Width {
			widthChanged = true
			state.Width = width
		}

		// resolveIndexTop computes targetIndex's document-Y offset in O(1)
		// (walking at most N*2 rows around the anchor or ends; estimating via
		// avgHeight in the deep middle) so jumping in 100k-row lists stays fast.
		resolveIndexTop := func(targetIndex int) (top f32, reanchored bool) {
			dist := targetIndex - state.Anchor.Index
			if dist < 0 {
				dist = -dist
			}
			if dist <= N*2 {
				top = state.Anchor.Offset
				for i := state.Anchor.Index; i < targetIndex; i++ {
					top += heightOf(i, width)
				}
				for i := state.Anchor.Index; i > targetIndex; i-- {
					top -= heightOf(i-1, width)
				}
				if top < 0 {
					top = 0
				}
				return top, false
			}
			if targetIndex <= N*2 {
				for i := 0; i < targetIndex; i++ {
					top += heightOf(i, width)
				}
				state.Anchor = ItemOffset{Index: targetIndex, Offset: top}
				return top, true
			}
			if targetIndex >= itemCount-N*2 {
				tailStart := max(0, itemCount-N*2)
				tailH := sumHeightsFrom(tailStart, width)
				contentEnd := avgHeight*f32(tailStart) + tailH
				if contentEnd > state.TotalHeight {
					state.TotalHeight = contentEnd
					state.endFloor = state.TotalHeight
					state.endFloorCount = itemCount
					state.endFloorWidth = width
					maxScroll = max(0, state.TotalHeight+bottomGutter-size[1])
				}
				top = state.TotalHeight
				for i := itemCount - 1; i >= targetIndex; i-- {
					top -= heightOf(i, width)
				}
				if top < 0 {
					top = 0
				}
				state.Anchor = ItemOffset{Index: targetIndex, Offset: top}
				return top, true
			}
			top = avgHeight * f32(targetIndex)
			state.Anchor = ItemOffset{Index: targetIndex, Offset: top}
			return top, true
		}

		// ScrollToIndex / At: list-owned height walk; Frac places item top (+SubOffset) in view.
		if state.hasToIndex && itemCount > 0 {
			targetIndex := min(max(0, state.toIndex), itemCount-1)
			top, _ := resolveIndexTop(targetIndex)
			itemH := heightOf(targetIndex, width)
			if top+itemH > state.TotalHeight {
				state.TotalHeight = top + itemH
				state.endFloor = state.TotalHeight
				state.endFloorCount = itemCount
				state.endFloorWidth = width
				maxScroll = max(0, state.TotalHeight+bottomGutter-size[1])
			}
			frac := min(f32(1), max(f32(0), state.toIndexFrac))
			subOff := min(max(f32(0), state.toIndexSub), itemH)
			// itemTop + subOff - scroll = frac * viewportH  →  scroll = itemTop + subOff - frac*viewH
			target := top + subOff - frac*effectiveViewH
			maxScroll = max(0, state.TotalHeight+bottomGutter-size[1])
			target = max(f32(0), min(target, maxScroll))
			SetScrollOffset(Vec2{scroll[0], target})
			RequestNextFrame()
			scroll = GetScrollOffset()
			state.hasToIndex = false
			// Seed anchor at the target so the visible walk starts coherently.
			state.Anchor = ItemOffset{Index: targetIndex, Offset: max(0, top)}
			state.ScrollOffset = scroll[1]
		}

		if state.hasToOffset {
			if itemCount <= 0 {
				state.hasToOffset = false
				SetScrollOffset(Vec2{scroll[0], 0})
				scroll[1] = 0
				state.ScrollOffset = 0
				state.Anchor = ItemOffset{}
			} else {
				maxOff := max(0, state.TotalHeight+bottomGutter-size[1])
				target := max(f32(0), min(state.toOffset, maxOff))
				SetScrollOffset(Vec2{scroll[0], target})
				RequestNextFrame()
				scroll = GetScrollOffset()
				state.ScrollOffset = scroll[1]
				state.Anchor = anchorFromOffset(width, avgHeight, state.ScrollOffset)
				state.hasToOffset = false
			}
		}

		// revealIndex brings targetIndex (or its [subOffset, subOffset+subHeight] sub-rect)
		// minimally into [scroll[1], scroll[1]+effectiveViewH] in O(1).
		revealIndex := func(rev vlistToReveal) {
			if itemCount <= 0 {
				return
			}
			targetIndex := min(max(0, rev.Index), itemCount-1)
			top, reanchored := resolveIndexTop(targetIndex)
			height := heightOf(targetIndex, width)
			if top+height > state.TotalHeight {
				state.TotalHeight = top + height
				state.endFloor = state.TotalHeight
				state.endFloorCount = itemCount
				state.endFloorWidth = width
				maxScroll = max(0, state.TotalHeight+bottomGutter-size[1])
			}
			rectTop := top
			rectBot := top + height
			if rev.SubHeight > 0 {
				subOff := min(max(f32(0), rev.SubOffset), height)
				rectTop = top + subOff
				rectBot = min(top+height, rectTop+rev.SubHeight)
			}

			target := scroll[1]
			if rectTop < scroll[1] {
				target = rectTop // above the viewport: align top edge
			} else if rectBot > scroll[1]+effectiveViewH {
				target = rectBot - effectiveViewH // below: align bottom edge
				if target > rectTop {
					target = rectTop
				}
			}
			target = max(f32(0), min(target, maxScroll))
			if target != scroll[1] {
				SetScrollOffset(Vec2{scroll[0], target})
				RequestNextFrame()
				scroll = GetScrollOffset()
				state.Anchor = ItemOffset{Index: targetIndex, Offset: max(0, top)}
				state.ScrollOffset = scroll[1]
			} else if reanchored {
				state.ScrollOffset = scroll[1]
			}
		}

		// consume scroll-into-view commands (key-based or fast index-based)
		if revealId, ok := _VirtualListTakeScrollIntoView(key); ok {
			targetIndex := -1
			for i := 0; i < itemCount; i++ {
				if itemKeyFn(i) == revealId {
					targetIndex = i
					break
				}
			}
			if targetIndex >= 0 {
				revealIndex(vlistToReveal{Index: targetIndex})
			}
		}
		if state.hasToRevealIndex {
			state.hasToRevealIndex = false
			if itemCount > 0 {
				revealIndex(state.toReveal)
			}
		}

		// a scrolling has happened
		// we need to figure out if we need to re-anchor or not
		if scroll[1] != state.ScrollOffset {
			scrollAmount := Absf32(state.ScrollOffset - scroll[1])
			state.ScrollOffset = scroll[1]

			var jumpThreshold = size[1] * 2

			// TODO/FIXME: keep track of the seen range from continuous scrolling
			// and only re-anchor if we go outside of that range
			if scrollAmount > jumpThreshold {
				// re-anchor
				state.Anchor = anchorFromOffset(width, avgHeight, state.ScrollOffset)
			}
		}

		// totalHeight0 == 0 means there was no previous content to scale from —
		// a freshly (re)built list. Rescaling then divides by zero (→ NaN → 0)
		// and would wipe the offset, clobbering a just-restored scroll position;
		// leave the offset untouched instead. Also skip when TotalHeight is
		// unchanged (fixed-height Table resizing columns) to avoid float jitter.
		if widthChanged && totalHeight0 > 0 && state.TotalHeight != totalHeight0 {
			/*
				when width changes, heights change, and the anchor offset is now
				wrong! we would like the scroll position to remain stable
				visually AND for the scroll position on the scrollbar to also
				remain stable

					offset0 / height0 = offset / height
					offset = height * offset0 / height0

				Ideally we want to apply this to the first item on the screen,
				but we don't keep that in our state, and the anchor is usually
				set to the first item anyway, so this should be good enough.
			*/
			state.Anchor.Offset = ZeroIfNaN(state.TotalHeight * state.Anchor.Offset / totalHeight0)
			state.ScrollOffset = ZeroIfNaN(state.TotalHeight * scrollOffset0 / totalHeight0)
			SetScrollOffset(Vec2{scroll[0], state.ScrollOffset})
		}

		// ScrollToEnd: measure a real tail and seed the anchor at the last
		// item *before* picking the visible window. Walking forward from a
		// stale top anchor under-reports contentEnd when heights vary, so
		// maxScroll would stay short of the last lines.
		//
		// Target scroll and the last-item anchor MUST share the same
		// TotalHeight coordinate system.
		if state.toEnd {
			if itemCount <= 0 {
				state.toEnd = false
				state.endFloor = 0
				SetScrollOffset(Vec2{scroll[0], 0})
				state.ScrollOffset = 0
			} else {
				// Exact sum of the last min(N*2, n) rows; keep avg×count for
				// the unmeasured prefix (no measuredThrough+remaining×avg).
				tailStart := 0
				if itemCount > N*2 {
					tailStart = itemCount - N*2
				}
				tailH := sumHeightsFrom(tailStart, width)
				contentEnd := tailH
				if tailStart > 0 {
					contentEnd = avgHeight*f32(tailStart) + tailH
				}
				// Only raise from an exact tail measure (under-estimate catch-up).
				if contentEnd > state.TotalHeight {
					state.TotalHeight = contentEnd
					state.endFloor = state.TotalHeight
					state.endFloorCount = itemCount
					state.endFloorWidth = width
				}
				lastH := max(1, heightOf(itemCount-1, width))
				state.Anchor = ItemOffset{Index: itemCount - 1, Offset: state.TotalHeight - lastH}
				target := max(f32(0), state.TotalHeight-effectiveViewH-state.endMargin)
				SetScrollOffset(Vec2{scroll[0], target})
				state.ScrollOffset = target
			}
		}

		first := itemOffsetFromAnchor(width, state.Anchor, state.ScrollOffset)

		// edge case 1 (top)
		if first.Index == 0 {
			first.Offset = 0
		}
		if first.Offset < avgHeight && first.Index != 0 {
			first = itemOffsetFromAnchor(width, ItemOffset{}, state.ScrollOffset)
		}

		state.Anchor = first // always be re-anchoring!!

		spaceBefore := first.Offset

		Element(Attrs(FixHeight(spaceBefore)))

		// account for the unseeen portions of the first item (pixels above the fold)
		var renderedHeight = -(state.ScrollOffset - spaceBefore)
		var sumHeights f32

		var startIndex int = first.Index
		var endIndex int = itemCount // exclusive

		// find endIndex such that all items are in view
		for idx := startIndex; idx < itemCount; idx++ {
			endIndex = idx + 1
			height := heightOf(idx, width)
			rowTop := spaceBefore + sumHeights
			renderedHeight += height
			sumHeights += height
			if hooks.onRow != nil {
				hooks.onRow(idx, rowTop, height)
			}

			var id = itemKeyFn(idx)
			ContainerWithKey(id, Attrs(FixSize(width, height)), func() {
				itemViewFn(idx, width)
			})

			if renderedHeight > size[1] {
				break
			}
		}

		// Real content extent through the last rendered row (coordinate
		// system of the re-anchored walk). spaceBefore+renderedHeight is
		// wrong here: renderedHeight includes the partial-first-item scroll
		// adjustment and must not drive TotalHeight/spaceAfter.
		measuredThrough := spaceBefore + sumHeights
		var spaceAfter f32

		// Learn TotalHeight only from solid measurements — never from
		// measuredThrough + remaining×avg. That formula overshoots whenever
		// the painted prefix is taller than the global mean (tall head), even
		// when avg itself is exact (mean×count was already right).
		//
		// Under-estimates (tall tail, short sample) still catch up: when the
		// walk overruns the estimate or we near the reported end, sum the
		// real rest and *set* TotalHeight to that exact content end.
		if endIndex >= itemCount {
			state.TotalHeight = measuredThrough
			spaceAfter = 0
		} else {
			remaining := itemCount - endIndex
			nearReportedEnd := measuredThrough+size[1] >= state.TotalHeight-avgHeight
			measureRest := remaining <= N*2 || nearReportedEnd || measuredThrough > state.TotalHeight
			if measureRest {
				contentEnd := measuredThrough + sumHeightsFrom(endIndex, width)
				// Exact through the end: assign (corrects both under- and over-estimate).
				state.TotalHeight = contentEnd
			}
			// else: keep avg×count (and any endFloor already applied above)
			spaceAfter = max(0, state.TotalHeight-measuredThrough)
		}

		// Persist learned end for the next frame (estimate alone would wipe it).
		state.endFloor = state.TotalHeight
		state.endFloorCount = itemCount
		state.endFloorWidth = width

		// ScrollToEnd settle: if we aimed near the bottom but still did not
		// render the last row, the tail measure was short — extend TotalHeight
		// from what we walked and re-apply next frame. Large margins (pin far
		// above the end) do not require the last row and clear after one apply.
		if state.toEnd {
			nearEnd := state.endMargin < effectiveViewH
			if nearEnd && endIndex < itemCount {
				contentEnd := measuredThrough + sumHeightsFrom(endIndex, width)
				state.TotalHeight = contentEnd
				spaceAfter = max(0, state.TotalHeight-measuredThrough)
				state.endFloor = state.TotalHeight
				state.endFloorCount = itemCount
				state.endFloorWidth = width
				lastH := max(1, heightOf(itemCount-1, width))
				state.Anchor = ItemOffset{Index: itemCount - 1, Offset: state.TotalHeight - lastH}
				target := max(f32(0), state.TotalHeight-effectiveViewH-state.endMargin)
				SetScrollOffset(Vec2{scroll[0], target})
				state.ScrollOffset = target
				RequestNextFrame()
			} else {
				state.toEnd = false
			}
		}

		if itemCount == 0 && horizOverflow {
			Element(Attrs(FixSize(width, 0)))
		} else {
			Element(Attrs(FixHeight(spaceAfter + bottomGutter)))
		}

		if hooks.afterViewport != nil {
			hooks.afterViewport(size)
		} else if attrs.KeyboardScroll && HasVisibleFocus() && hooks.focusRing[3] > 0 {
			Container(Attrs(Float(0, 0), FixSizeVec(size), InFront, ClickThrough, NoAnimate), func() {
				widgetFocusBorder(size, 0, hooks.focusRing)
			})
		}

		// Settled readbacks — after every SetScrollOffset above.
		settled := GetScrollOffset()
		scrollOut := settled[1]
		maxOut := max(0, state.TotalHeight+bottomGutter-size[1])
		if attrs.OutScrollOffset != nil {
			*attrs.OutScrollOffset = scrollOut
		}
		if attrs.OutScrollOffsetX != nil {
			*attrs.OutScrollOffsetX = settled[0]
		}
		if attrs.OutMaxScrollOffset != nil {
			*attrs.OutMaxScrollOffset = maxOut
		}
		// Painted window from this frame's build loop (authoritative).
		firstVis, lastVis := -1, -1
		if itemCount > 0 && startIndex < endIndex {
			firstVis = startIndex
			lastVis = endIndex - 1
		}
		if attrs.OutFirstVisible != nil {
			*attrs.OutFirstVisible = firstVis
		}
		if attrs.OutLastVisible != nil {
			*attrs.OutLastVisible = lastVis
		}

		// DebugPanel lines (no-op unless the app calls DebugPanel this frame).
		// Multiple lists each append a block; last paint wins for eyeballing
		// the active pane if you only watch the trailing lines.
		DebugVar("vlist.n", itemCount)
		DebugVar("vlist.scrollY", scrollOut)
		DebugVar("vlist.maxScroll", maxOut)
		DebugVar("vlist.fromBottom", maxOut-scrollOut)
		DebugVar("vlist.totalH", state.TotalHeight)
		DebugVar("vlist.avgH", avgHeight)
		DebugVar("vlist.avgTop", avgTop)
		DebugVar("vlist.avgBot", avgBot)
		DebugVar("vlist.endFloor", state.endFloor)
		DebugVar("vlist.viewH", size[1])
		DebugVar("vlist.width", width)
		DebugVar("vlist.anchor.i", state.Anchor.Index)
		DebugVar("vlist.anchor.y", state.Anchor.Offset)
		DebugVar("vlist.first", firstVis)
		DebugVar("vlist.last", lastVis)
		DebugVar("vlist.spaceBefore", spaceBefore)
		DebugVar("vlist.spaceAfter", spaceAfter)
}
