package widgets

import (
	"time"

	. "go.hasen.dev/shirei"
)

// TooltipPlacement controls which side of its target (or cursor) a Tooltip
// prefers. Every placement auto-flips to the opposite side when clipped by the
// window edge.
type TooltipPlacement uint8

const (
	TooltipAuto   TooltipPlacement = iota // below anchor, auto-flip above
	TooltipTop                            // above anchor, auto-flip below
	TooltipBottom                         // below anchor, auto-flip above
	TooltipLeft                           // left of anchor, auto-flip right
	TooltipRight                          // right of anchor, auto-flip left
	TooltipCursor                         // cursor-following (+12,+16 offset, flip above/left)
)

// TooltipAttrs configures a hover/focus tooltip.
type TooltipAttrs struct {
	Target    ContainerId      // zero → CurrentId(); pass GetLastId() for a preceding Button/widget
	Content   func()           // optional rich body replacing plain text when non-nil
	Delay     time.Duration    // zero → TooltipDelay (450ms); negative → immediate
	MaxWidth  f32              // zero → DefaultTooltipMaxWidth (320)
	Placement TooltipPlacement // zero → TooltipAuto
	Disabled  bool
}

var (
	// TooltipDelay is the default hover wait before a tooltip appears.
	TooltipDelay = 450 * time.Millisecond
	// TooltipWarmDuration is the grace window after hiding a tooltip during
	// which moving to another tooltipped target reveals immediately.
	TooltipWarmDuration = 300 * time.Millisecond
	// DefaultTooltipMaxWidth caps tooltip width before wrapping.
	DefaultTooltipMaxWidth f32 = 320
)

// Tooltip attaches a plain-text hover/focus tooltip to the current container.
// Strictly child-free: never calls ModAttrs or adds child containers, so it
// composes before or after children and inside TableAttrs.OnRow.
func Tooltip(text string) {
	TooltipExt(text, TooltipAttrs{})
}

// TooltipFor attaches a plain-text tooltip to target (typically GetLastId()
// immediately after Button, CheckBox, or another leaf widget).
func TooltipFor(target ContainerId, text string) {
	TooltipExt(text, TooltipAttrs{Target: target})
}

// TooltipContent attaches a rich-content tooltip built by fn to the current
// container.
func TooltipContent(fn func()) {
	TooltipExt("", TooltipAttrs{Content: fn})
}

// TooltipExt attaches a tooltip configured by attrs using CurrentColorScheme.Overlay.
func TooltipExt(text string, attrs TooltipAttrs) {
	TooltipStyled(text, attrs, CurrentColorScheme.Overlay)
}

// TooltipStyled attaches a tooltip using literal surface colors (never reads
// CurrentColorScheme; zero Vec4 values are transparent).
func TooltipStyled(text string, attrs TooltipAttrs, style SurfaceColors) {
	if attrs.Disabled || (text == "" && attrs.Content == nil) {
		return
	}
	target := attrs.Target
	if target == nil {
		target = CurrentId()
	}
	if target == nil {
		return
	}

	depth := IdHoverDepth(target)
	hasVisFocus := IdHasVisibleFocus(target)
	if depth < 0 && !hasVisFocus {
		return
	}

	st := tooltipStateForUI()
	frame := GetFrameNumber()
	if st.candFrame != frame {
		st.candFrame = frame
		st.hasHoverCand = false
		st.hasFocusCand = false
	}

	if depth >= 0 {
		// Innermost hovered container wins regardless of parent/child build order.
		if !st.hasHoverCand || depth < st.hoverCand.depth {
			st.hasHoverCand = true
			st.hoverCand = tooltipCandidate{
				target: target,
				depth:  depth,
				text:   text,
				attrs:  attrs,
				style:  style,
			}
		}
	}
	if hasVisFocus {
		st.hasFocusCand = true
		st.focusCand = tooltipCandidate{
			target:    target,
			depth:     -1,
			text:      text,
			attrs:     attrs,
			style:     style,
			fromFocus: true,
		}
	}
}

type tooltipCandidate struct {
	target    ContainerId
	depth     int
	text      string
	attrs     TooltipAttrs
	style     SurfaceColors
	fromFocus bool
}

type tooltipState struct {
	candFrame    int64
	hasHoverCand bool
	hoverCand    tooltipCandidate
	hasFocusCand bool
	focusCand    tooltipCandidate

	target         ContainerId
	fromFocus      bool
	hoverSince     time.Time
	visible        bool
	dismissed      bool
	lastHideAt     time.Time
	lastMousePoint Vec2
	haveLastMouse  bool
	lastFocusId    ContainerId
	lastFocusVis   bool
}

func tooltipStateForUI() *tooltipState {
	return LocalState[tooltipState]("widgets.tooltip")
}

func tooltipFrame() {
	st := tooltipStateForUI()
	frame := GetFrameNumber()
	now := FrameTime()
	fi := GetFrameInput()
	in := GetInputState()

	curMouse := in.MousePoint
	mouseMoved := fi.Motion != (Vec2{}) || (st.haveLastMouse && curMouse != st.lastMousePoint)
	st.lastMousePoint = curMouse
	st.haveLastMouse = true

	curFocus := FocusedId()
	curFocusVis := curFocus != nil && IdHasVisibleFocus(curFocus)
	focusChanged := curFocus != st.lastFocusId || (curFocusVis && !st.lastFocusVis)
	st.lastFocusId = curFocus
	st.lastFocusVis = curFocusVis

	hasHover := st.candFrame == frame && st.hasHoverCand
	hasFocus := st.candFrame == frame && st.hasFocusCand

	// Suppress background hover tooltips while a ContextMenu is open (tooltips
	// on MenuItems inside the open ContextMenu still work).
	if cm := contextMenuStateForUI(); cm.session.open {
		if !cm.session.isAnyHovered() {
			hasHover = false
		}
	}

	var cand tooltipCandidate
	var hasCand bool
	switch {
	case hasHover && hasFocus:
		if focusChanged {
			cand, hasCand = st.focusCand, true
		} else if mouseMoved {
			cand, hasCand = st.hoverCand, true
		} else if st.target == st.focusCand.target && st.fromFocus {
			cand, hasCand = st.focusCand, true
		} else {
			cand, hasCand = st.hoverCand, true
		}
	case hasHover:
		cand, hasCand = st.hoverCand, true
	case hasFocus:
		cand, hasCand = st.focusCand, true
	}

	if !hasCand {
		if st.target != nil {
			if st.visible {
				st.lastHideAt = now
			}
			st.target = nil
			st.fromFocus = false
			st.visible = false
			st.dismissed = false
		}
		return
	}

	dismissEvent := fi.Mouse.Has(MouseClick) || fi.Scroll != (Vec2{}) || fi.Key != KeyCodeNone || fi.Text != ""

	delay := cand.attrs.Delay
	if delay == 0 {
		delay = TooltipDelay
	} else if delay < 0 {
		delay = 0
	}

	if cand.target != st.target {
		if st.target != nil && st.visible {
			st.lastHideAt = now
		}
		st.target = cand.target
		st.fromFocus = cand.fromFocus
		st.dismissed = false
		if dismissEvent && !(cand.fromFocus && focusChanged) {
			st.visible = false
			st.dismissed = true
		} else if delay == 0 || (!st.lastHideAt.IsZero() && now.Sub(st.lastHideAt) <= TooltipWarmDuration) {
			st.visible = true
		} else {
			st.hoverSince = now
			st.visible = false
			RequestNextFrameAfter(delay)
		}
	} else {
		st.fromFocus = cand.fromFocus
		if dismissEvent {
			if st.visible {
				st.lastHideAt = now
			}
			st.visible = false
			st.dismissed = true
		} else if !st.visible && !st.dismissed {
			rem := delay - now.Sub(st.hoverSince)
			if rem <= 0 {
				st.visible = true
			} else {
				RequestNextFrameAfter(rem)
			}
		}
	}

	if !st.visible {
		return
	}

	Popup(func() {
		renderTooltipPopup(cand)
	})
}

func renderTooltipPopup(cand tooltipCandidate) {
	maxW := cand.attrs.MaxWidth
	if maxW <= 0 {
		maxW = DefaultTooltipMaxWidth
	}
	style := cand.style
	a := Attrs(
		ClickThrough,
		NoAnimate,
		MaxWidth(maxW),
		Pad2(5, 8),
		Corners(4),
		_popupShadow,
		BackgroundVec(style.Background),
		AmendTextStyle(FontSize(comfort(11.5)), TextColorVec(style.Text)),
	)
	if style.Border[3] > 0 {
		a = AttrsWith(a, BorderWidth(1), BorderColorVec(style.Border))
	}
	ContainerWithKey("tooltip", a, func() {
		NextAccessRole("tooltip")
		if cand.text != "" {
			NextAccessValue(cand.text)
		}
		AssignAccess()

		pos := placeTooltipRect(
			cand.attrs.Placement,
			GetScreenRectOf(cand.target),
			GetInputState().MousePoint,
			GetResolvedSize(),
			GetHost().WindowSize,
		)
		ModAttrs(FloatVec(pos))

		if cand.attrs.Content != nil {
			cand.attrs.Content()
		} else {
			Label(cand.text)
		}
	})
}

func placeTooltipRect(placement TooltipPlacement, anchor Rect, mousePos, selfSize, winSize Vec2) Vec2 {
	const margin f32 = 6
	const gap f32 = 6
	switch placement {
	case TooltipTop:
		return placePopupRect(popupPlaceOpts{
			Anchor:       anchor,
			SelfSize:     selfSize,
			WinSize:      winSize,
			Gap:          Vec2{0, gap},
			Margin:       margin,
			CrossAlign:   0.5,
			Axis:         popupAxisVertical,
			PreferBefore: true,
		})
	case TooltipLeft:
		return placePopupRect(popupPlaceOpts{
			Anchor:       anchor,
			SelfSize:     selfSize,
			WinSize:      winSize,
			Gap:          Vec2{gap, 0},
			Margin:       margin,
			CrossAlign:   0.5,
			Axis:         popupAxisHorizontal,
			PreferBefore: true,
		})
	case TooltipRight:
		return placePopupRect(popupPlaceOpts{
			Anchor:     anchor,
			SelfSize:   selfSize,
			WinSize:    winSize,
			Gap:        Vec2{gap, 0},
			Margin:     margin,
			CrossAlign: 0.5,
			Axis:       popupAxisHorizontal,
		})
	case TooltipCursor:
		return placePopupRect(popupPlaceOpts{
			Anchor:    Rect{Origin: mousePos},
			SelfSize:  selfSize,
			WinSize:   winSize,
			Gap:       Vec2{12, 16},
			Margin:    margin,
			Axis:      popupAxisVertical,
			FlipCross: true,
		})
	default: // TooltipAuto, TooltipBottom
		return placePopupRect(popupPlaceOpts{
			Anchor:     anchor,
			SelfSize:   selfSize,
			WinSize:    winSize,
			Gap:        Vec2{0, gap},
			Margin:     margin,
			CrossAlign: 0.5,
			Axis:       popupAxisVertical,
		})
	}
}
