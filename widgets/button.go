package widgets

import (
	"fmt"
	"os"
	"slices"

	. "go.hasen.dev/shirei"
)

// ButtonDefaultSize is the default font size for a button's label and icon.
const ButtonDefaultSize = DefaultTextSize
const ButtonCtrlSize = ButtonDefaultSize * 0.8

type f32 = float32

// ButtonState is one frame's interaction snapshot for the current container.
// Call ProcessButtonEvents inside a Container body; it binds to that container.
//
// The default Button / CtrlButton widgets are thin combinations of this analysis
// plus ButtonExt chrome. Custom buttons should call ProcessButtonEvents and
// paint whatever they want from the returned state — no skin interface, no
// inverted view callback.
type ButtonState struct {
	Hovered      bool
	Active       bool // pointer captured on mouse-down, held until release
	Clicked      bool // completed click this frame (pointer or Space/Enter released while still engaged)
	Disabled     bool
	HasFocus     bool // this container holds keyboard focus
	FocusVisible bool // paint the keyboard focus indicator
	// Local is the pointer position relative to the container's screen
	// top-left. Meaningful while Hovered or Active; otherwise whatever the
	// pointer last reported relative to this box.
	Local Vec2
}

// ProcessButtonEvents analyzes pointer and keyboard interaction with the
// current container and returns a snapshot. Call it before any child is
// added (it may ModAttrs). When disabled, no press capture runs, Clicked
// is always false, and the container is kept out of the tab ring.
//
// Interaction:
//   - Focus: the container is Focusable; a pointer press on it takes
//     keyboard focus. Space or Enter while focused: Active while held,
//     Clicked on release (cancelled if focus is lost before release).
//   - Touch: Active while a latched contact is down; Clicked on lift if the
//     contact was still over this container on the last active frame
//   - Mouse: PressAction (down while hovered → Active; release while hovered
//     → Clicked); ignored while MouseFromTouch so a delayed synthetic
//     mouse-up cannot re-engage after a finger lifts
//
// Typical custom button:
//
//	Container(Attrs(...), func() {
//	    st := ProcessButtonEvents(false)
//	    if st.Hovered { ModAttrs(...) }
//	    if st.Active  { ModAttrs(...) }
//	    if st.FocusVisible { ModAttrs(...) }
//	    Label("Go")
//	    clicked = st.Clicked
//	})
func ProcessButtonEvents(disabled bool) ButtonState {
	var st ButtonState
	st.Disabled = disabled
	action, requested := ProcessAccessAction(AccessPress|AccessFocus, disabled)
	st.Clicked = requested && action.Kind == AccessPress
	st.Hovered = IsHovered()
	origin := GetScreenRect().Origin
	st.Local = Vec2Sub(GetInputState().MousePoint, origin)
	if disabled {
		// Still report Hovered/Local so skins can dim or show a forbid
		// cue; never capture the pointer or report a click. Drop out of
		// the tab ring even if the caller passed Attrs(Focusable).
		ModAttrs(func(a *AttrSet) { a.Focusable = false }, DefaultCursor(CursorDefault))
		st.HasFocus = HasFocus()
		st.FocusVisible = HasVisibleFocus()
		return st
	}

	ModAttrs(Focusable, DefaultCursor(CursorPointer))
	FocusOnClick()
	st.HasFocus = HasFocus()
	st.FocusVisible = HasVisibleFocus()

	type keyPress struct {
		key   KeyCode // 0 = none
		epoch int64
	}
	kp := Use[keyPress]("btn-key")
	if !st.HasFocus {
		kp.key = 0
	} else if kp.key == 0 {
		switch GetFrameInput().Key {
		case KeySpace, KeyEnter:
			ShowFocusIndicator()
			st.FocusVisible = true
			kp.key = GetFrameInput().Key
			kp.epoch = InputEpoch()
			st.Active = true
			RequestNextFrame()
		}
	} else {
		held := kp.epoch == InputEpoch() ||
			GetFrameInput().Key == kp.key ||
			slices.Contains(GetInputState().DownKeys, kp.key)
		if held {
			st.Active = true
		} else {
			st.Clicked = true
			kp.key = 0
			RequestNextFrame()
		}
	}

	// Latched contact while a finger presses this control (0 = none).
	// over is whether that contact still hit us as of the last frame it
	// was active — used on lift so Clicked matches press-release-while-over.
	type touchPress struct {
		id   uint32
		over bool
	}
	tp := Use[touchPress]("btn-touch")

	if tp.id != 0 {
		if ti, ok := TouchById(tp.id); ok {
			if !IsTouchTapCandidate(tp.id) {
				tp.id = 0
				tp.over = false
			} else {
				st.Local = Vec2Sub(ti.Pos, origin)
				st.Active = true
				over := false
				for _, id := range TouchingIds(nil) {
					if id == tp.id {
						over = true
						break
					}
				}
				tp.over = over
			}
		} else {
			// Contact ended this frame.
			et, ok := EndedTouchById(tp.id)
			if tp.over && (!ok || (!et.Cancelled && !et.Claimed && et.MaxTravel < TouchTapSlop)) {
				st.Clicked = true
				RequestNextFrame()
			}
			tp.id = 0
			tp.over = false
		}
	}
	if tp.id == 0 && IsTouched() {
		ids := TouchingIds(nil)
		if len(ids) > 0 && IsTouchTapCandidate(ids[0]) {
			if ti, ok := TouchById(ids[0]); ok {
				tp.id = ids[0]
				tp.over = true
				st.Local = Vec2Sub(ti.Pos, origin)
				st.Active = true
			}
		}
	}

	// Mouse path only when not driven by a finger (and not already on a touch).
	if tp.id == 0 && !GetInputState().MouseFromTouch {
		if PressAction() {
			st.Clicked = true
		}
		if IsActive() {
			st.Active = true
			st.Local = Vec2Sub(GetInputState().MousePoint, origin)
		}
	}

	return st
}

// ProcessToggleEvents is ProcessButtonEvents plus flipping *on on a completed
// click. CheckBox and ToggleSwitch share this interaction model — they differ
// only in chrome. OptionButton / SegmentedControl are different (they assign a
// discrete value, not a bool flip).
//
//	Container(Attrs(...), func() {
//	    st := ProcessToggleEvents(&enabled, false)
//	    // paint from st and *enabled (or st after flip: *enabled is already updated)
//	})
func ProcessToggleEvents(on *bool, disabled bool) ButtonState {
	st := ProcessButtonEvents(disabled)
	if st.Clicked {
		*on = !*on
	}
	return st
}

// ButtonLook controls button geometry. Regular vs compact geometry differs only by these numbers
// (see DefaultButtonLook / DefaultCtrlButtonLook).
type ButtonLook struct {
	// TextSize is used when ButtonAttrs.TextSize is zero.
	TextSize f32
	// PushDown is the resting elevation lip (bottom) / press inset (top).
	// Regular uses 0.5; flat ctrl uses 0.
	PushDown f32
	// PadScale multiplies horizontal and vertical padding (1 regular, 0.8 ctrl).
	// Zero is treated as 1.
	PadScale f32
}

// DefaultButtonLook returns the regular button chrome using CurrentWidgetLook's push depth and density.
func DefaultButtonLook() ButtonLook {
	w := activeWidgetLook()
	return ButtonLook{
		TextSize: ButtonDefaultSize,
		PushDown: w.ButtonPushDown,
		PadScale: w.PadScale,
	}
}

// DefaultCtrlButtonLook returns the compact flat "control" button chrome.
func DefaultCtrlButtonLook() ButtonLook {
	return ButtonLook{
		TextSize: ButtonCtrlSize,
		PushDown: 0,
		PadScale: 0.8,
	}
}

// ButtonType identifies a button's semantic role, independently of its size.
type ButtonType uint8

const (
	ButtonDefault ButtonType = iota
	ButtonPrimary
	ButtonDestructive
	ButtonSubtle
	ButtonGhost
)

// ButtonAttrs configures content and theming through NextButtonAttrs or ButtonExt. Look (push,
// elevation, pad scale) is a separate ButtonLook argument — not a flag here.
type ButtonAttrs struct {
	Disabled     bool       // draw greyed-out and ignore clicks
	Type         ButtonType // zero value: ordinary button
	Accent       Vec4       // zero value: use the theme color for Type
	TextSize     f32        // label and icon size; zero uses the look's TextSize
	TextStyle    Style      // label font style (e.g. italic)
	TextWeight   Weight     // label font weight; zero uses CurrentWidgetLook.ButtonWeight
	Icon         IconGlyph  // optional leading icon (Ico* or custom); zero = none
	TrailingIcon IconGlyph  // optional trailing icon (e.g. MenuIcon chevron); zero = none
}

var nextButtonAttrs ButtonAttrs

func init() {
	RegisterFrameCleanup(func() {
		if nextButtonAttrs != (ButtonAttrs{}) {
			fmt.Fprintln(os.Stderr, "shirei/widgets: leftover NextButton properties without a button")
			nextButtonAttrs = ButtonAttrs{}
		}
	})
}

// NextButtonAttrs replaces all pending button properties. The next Button,
// CtrlButton, or MenuButton family call consumes them and resets the defaults.
// Set properties inside any conditional that controls whether the button is built.
// Explicit Ext configurations replace pending properties in full.
func NextButtonAttrs(attrs ButtonAttrs) { nextButtonAttrs = attrs }

// NextButtonType sets the semantic role of the next button.
func NextButtonType(kind ButtonType) { nextButtonAttrs.Type = kind }

// NextButtonDisabled sets both interaction and accessibility disabled state.
func NextButtonDisabled(disabled bool) { nextButtonAttrs.Disabled = disabled }

// NextButtonAccent overrides the next button's role color. Zero uses the role.
func NextButtonAccent(accent Vec4) { nextButtonAttrs.Accent = accent }

// NextButtonTextSize sets the next button's text size. Zero uses its look's size.
func NextButtonTextSize(size float32) { nextButtonAttrs.TextSize = size }

// NextButtonTextStyle sets the next button's label font style.
func NextButtonTextStyle(style Style) { nextButtonAttrs.TextStyle = style }

// NextButtonTextWeight sets the next button's label font weight.
func NextButtonTextWeight(weight Weight) { nextButtonAttrs.TextWeight = weight }

// NextButtonTrailingIcon sets an optional trailing icon (such as MenuIcon) on the next button.
func NextButtonTrailingIcon(icon IconGlyph) { nextButtonAttrs.TrailingIcon = icon }

func takeButtonAttrs() ButtonAttrs {
	attrs := nextButtonAttrs
	nextButtonAttrs = ButtonAttrs{}
	return attrs
}

// Button renders a labeled button with an optional leading icon (pass NoIcon
// for none) and returns true on the frame it is clicked. It consumes NextButton
// properties; the icon argument supplies the content independently of them.
func Button(icon IconGlyph, label string) bool {
	attrs := takeButtonAttrs()
	attrs.Icon = icon
	return buttonExt(label, attrs, DefaultButtonLook())
}

// ButtonWithAccent consumes NextButton properties, with accent taking precedence.
func ButtonWithAccent(icon IconGlyph, label string, accent Vec4) bool {
	attrs := takeButtonAttrs()
	attrs.Icon, attrs.Accent = icon, accent
	return buttonExt(label, attrs, DefaultButtonLook())
}

// CtrlButton renders a compact flat control button (smaller padding, no push
// lip). Its role colors come from CurrentColorScheme, like a regular Button.
// It consumes NextButton properties.
// Either enabled=false or NextButtonDisabled(true) disables the button.
func CtrlButton(icon IconGlyph, label string, enabled bool) bool {
	attrs := takeButtonAttrs()
	attrs.Icon = icon
	attrs.Disabled = attrs.Disabled || !enabled
	return buttonExt(label, attrs, DefaultCtrlButtonLook())
}

// CtrlButtonWithAccent is CtrlButton with an explicit accent color.
func CtrlButtonWithAccent(icon IconGlyph, label string, accent Vec4, enabled bool) bool {
	attrs := takeButtonAttrs()
	attrs.Icon, attrs.Accent = icon, accent
	attrs.Disabled = attrs.Disabled || !enabled
	return buttonExt(label, attrs, DefaultCtrlButtonLook())
}

// ButtonExt renders the elevated-accent button face: ProcessButtonEvents plus
// the continuous look axes. Button and CtrlButton are the common defaults over
// this; pass DefaultButtonLook or DefaultCtrlButtonLook, or a custom ButtonLook.
// attrs is the complete configuration: it replaces and clears pending NextButton
// properties, including fields whose explicit value is zero.
func ButtonExt(label string, attrs ButtonAttrs, look ButtonLook) bool {
	nextButtonAttrs = ButtonAttrs{}
	return buttonExt(label, attrs, look)
}

func buttonExt(label string, attrs ButtonAttrs, look ButtonLook) bool {
	if attrs.Type == ButtonGhost || attrs.Type == ButtonSubtle {
		look.PushDown = 0
	}
	return ButtonStyled(label, attrs, look, resolveButtonStyle(attrs), CurrentColorScheme.FocusRing)
}

func resolveButtonStyle(attrs ButtonAttrs) ButtonStyle {
	style := CurrentColorScheme.Buttons.Default
	switch attrs.Type {
	case ButtonPrimary:
		style = CurrentColorScheme.Buttons.Primary
	case ButtonDestructive:
		style = CurrentColorScheme.Buttons.Destructive
	case ButtonSubtle:
		style = CurrentColorScheme.Buttons.Subtle
	case ButtonGhost:
		style = CurrentColorScheme.Buttons.Ghost
	}
	if attrs.Accent != (Vec4{}) {
		style = ButtonStyleWithAccent(style, attrs.Accent)
	}
	return style
}

// applyPressedInsetShadow adds a subtle top inset shadow on pressed flat
// bordered/solid buttons (when pushDown == 0). Borderless ghost buttons
// (transparent normal face and no border) are skipped.
func applyPressedInsetShadow(face *AttrSet, style ButtonStyle, paint ButtonPaint, pushDown f32, active, disabled bool) {
	if !active || disabled || pushDown > 0 {
		return
	}
	if paint.Border[3] <= 0 && style.Normal.Background[3] <= 0 {
		return
	}
	faceL := paint.Background[2]
	if paint.Background[3] < 0.5 {
		faceL = 100 - paint.Text[2]
	}
	t := (85 - faceL) / 70
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	face.Shadow = Shadow{
		Offset: Vec2{0, 1.5},
		Blur:   3,
		Alpha:  0.16 + t*0.20,
		Inset:  true,
	}
}

// ButtonStyled renders standard button geometry and interaction using only the
// supplied style and focus color. All colors, including zero/transparent values,
// are literal. Type and Accent are scheme-resolution hints and are ignored here.
// attrs replaces and clears pending NextButton properties in full.
// Use DefaultCtrlButtonLook for a compact button.
func ButtonStyled(label string, attrs ButtonAttrs, look ButtonLook, style ButtonStyle, focusRing Vec4) bool {
	nextButtonAttrs = ButtonAttrs{}
	wlook := activeWidgetLook()
	if attrs.TextSize == 0 {
		attrs.TextSize = look.TextSize
		if attrs.TextSize == 0 {
			attrs.TextSize = ButtonDefaultSize
		}
	}
	// Design units × Host.ComfortScale (default and caller-supplied text size).
	attrs.TextSize = comfort(attrs.TextSize)
	padScale := look.PadScale
	if padScale == 0 {
		padScale = 1
	}
	pushDown := look.PushDown

	// Vertical padding totals one line height, minus the push lip the press
	// mechanic adds (top padding when active, elevation lip when idle):
	// this keeps a default button's height matched to a default TextInput's.
	var padv = max(0, (attrs.TextSize-pushDown)/2*padScale)
	var padh = attrs.TextSize * 0.9 * padScale
	iconOnly := label == "" && (attrs.Icon.Rune != 0 || attrs.TrailingIcon.Rune != 0)
	var gap = max(4, attrs.TextSize*0.42*padScale)
	var br = attrs.TextSize * wlook.ButtonCornerScale
	outerR := br
	if pushDown > 0 {
		outerR = br + min(1, pushDown)
	}
	weight := attrs.TextWeight
	if weight == 0 {
		weight = wlook.ButtonWeight
	}

	var action bool
	Container(Attrs(), func() {
		st := ProcessButtonEvents(attrs.Disabled)
		NextAccessRole("button")
		NextAccessDisabled(attrs.Disabled)
		AssignAccess()
		action = st.Clicked

		paint := style.Normal
		switch {
		case st.Disabled:
			paint = style.Disabled
		case st.Active:
			paint = style.Pressed
		case st.Hovered:
			paint = style.Hovered
		}
		borderWidth := f32(1)
		if st.FocusVisible && !st.Disabled {
			borderWidth = 0
		}
		shadowPadding := Vec4{0}

		if st.Active {
			ModAttrs(func(a *AttrSet) {
				a.Padding[PAD_TOP] = pushDown
			})
		} else {
			shadowPadding[PAD_BOTTOM] = pushDown
		}

		Container(Attrs(BackgroundVec(paint.Elevation), PadVec(shadowPadding), Corners(outerR)), func() {
			var face AttrSet
			if iconOnly {
				faceH := attrs.TextSize + 2*padv
				side := faceH + pushDown
				face = Attrs(Row, CrossMid, Center, FixSize(side, faceH), Corners(br),
					BackgroundVec(paint.Background), GradVec(paint.Gradient),
					BorderColorVec(paint.Border), BorderWidth(borderWidth))
			} else {
				face = Attrs(Row, CrossMid, Center, Corners(br), Pad2(padv, padh), Gap(gap),
					BackgroundVec(paint.Background), GradVec(paint.Gradient),
					BorderColorVec(paint.Border), BorderWidth(borderWidth))
			}
			applyPressedInsetShadow(&face, style, paint, pushDown, st.Active, st.Disabled)
			Container(face, func() {
				iconSz := attrs.TextSize
				if iconOnly {
					iconSz = attrs.TextSize * 1.08
				}
				if attrs.Icon.Rune != 0 {
					Icon(attrs.Icon, FontSize(iconSz), TextColorVec(paint.Text))
				}
				if label != "" {
					Label(label, FontSize(attrs.TextSize), FontWeight(weight), FontStyle(attrs.TextStyle), TextColorVec(paint.Text))
				}
				if attrs.TrailingIcon.Rune != 0 {
					Icon(attrs.TrailingIcon, FontSize(iconSz), TextColorVec(paint.Text))
				}
				if st.FocusVisible && !st.Disabled {
					widgetFocusBorderOnFill(GetResolvedSize(), br, focusRing, paint.Background)
				}
			})
		})
	})
	return action
}

// LinkUnderline controls when a standalone Link displays an underline.
type LinkUnderline uint8

const (
	LinkUnderlineHover  LinkUnderline = iota // underline on hover, press, or visible focus (default)
	LinkUnderlineAlways                      // always underlined
	LinkUnderlineNever                       // never underlined
)

// LinkAttrs configures LinkExt / LinkStyled.
type LinkAttrs struct {
	Disabled  bool
	Underline LinkUnderline
	TextSize  f32
	Weight    Weight
	Style     Style
	Accent    Vec4 // zero = style.Normal
	Manual    bool // true = return clicked without calling OpenURL
}

// LinkStyle supplies literal HSLA colors for LinkStyled. Zero values are
// transparent; LinkStyled never reads CurrentColorScheme.
type LinkStyle struct {
	Normal    Vec4
	Hovered   Vec4
	Pressed   Vec4
	Disabled  Vec4
	FocusRing Vec4
}

func blendHSLA(a, b Vec4, t f32) Vec4 {
	if b == (Vec4{}) {
		return a
	}
	if a == (Vec4{}) {
		return b
	}
	// Shortest-arc hue interpolation when both colors have saturation.
	h := a[0]
	if a[1] > 0 && b[1] > 0 {
		dh := b[0] - a[0]
		if dh > 180 {
			dh -= 360
		} else if dh < -180 {
			dh += 360
		}
		h = a[0] + dh*t
		if h < 0 {
			h += 360
		} else if h >= 360 {
			h -= 360
		}
	}
	out := Vec4{
		h,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
		a[3] + (b[3]-a[3])*t,
	}
	ClampColorVec(&out)
	return out
}

// shiftLinkStateColors derives clearly distinct Hover and Pressed link text
// colors from base lightness without branching on light/dark schemes.
func shiftLinkStateColors(base Vec4) (hovered, pressed Vec4) {
	if base[3] <= 0 {
		return base, base
	}
	if base[2] > 88 {
		return shiftLightness(base, -10), shiftLightness(base, -22)
	}
	if base[2] >= 50 {
		return shiftLightness(base, +11), shiftLightness(base, -13)
	}
	return shiftLightness(base, +12), shiftLightness(base, -11)
}

// LinkStyleForScheme derives standalone and inline link colors from s without
// hard-coding light/dark branches.
func LinkStyleForScheme(s ColorScheme) LinkStyle {
	normal := s.Tones.Accent.Text
	hovered, pressed := shiftLinkStateColors(normal)
	disabled := s.Buttons.Ghost.Disabled.Text
	if disabled == (Vec4{}) {
		disabled = s.SubtleText
	}
	return LinkStyle{
		Normal:    normal,
		Hovered:   hovered,
		Pressed:   pressed,
		Disabled:  disabled,
		FocusRing: s.FocusRing,
	}
}

// Link renders an accessible, keyboard-activatable inline hyperlink styled from
// CurrentColorScheme that opens url in the system browser when activated. Extra
// text attributes override the default link styling.
func Link(label string, url string, fns ...TextStyleFn) {
	LinkExt(label, url, LinkAttrs{}, fns...)
}

// LinkExt renders a themed hyperlink with full configuration and returns true
// on the frame it is activated (mouse click, touch tap, Enter/Space, or access press).
func LinkExt(label string, url string, attrs LinkAttrs, fns ...TextStyleFn) bool {
	return LinkStyled(label, url, attrs, LinkStyleForScheme(CurrentColorScheme), fns...)
}

// LinkStyled renders a hyperlink with explicit literal HSLA colors (never reads
// CurrentColorScheme).
func LinkStyled(label string, url string, attrs LinkAttrs, style LinkStyle, fns ...TextStyleFn) bool {
	var st ButtonState
	Container(Attrs(Row), func() {
		st = ProcessButtonEvents(attrs.Disabled)
		NextAccessRole("link")
		NextAccessLabelDefault(label)
		if url != "" {
			NextAccessValue(url)
		}
		NextAccessDisabled(attrs.Disabled)
		AssignAccessDefault()

		normal := style.Normal
		hovered := style.Hovered
		pressed := style.Pressed
		if attrs.Accent != (Vec4{}) {
			normal = attrs.Accent
			hovered, pressed = shiftLinkStateColors(attrs.Accent)
		}

		color := normal
		switch {
		case st.Disabled:
			color = style.Disabled
		case st.Active:
			color = pressed
		case st.Hovered:
			color = hovered
		}

		var underline bool
		switch attrs.Underline {
		case LinkUnderlineAlways:
			underline = true
		case LinkUnderlineNever:
			underline = false
		default:
			underline = !st.Disabled && (st.Hovered || st.Active || st.FocusVisible)
		}

		mods := make([]TextStyleFn, 0, 5+len(fns))
		mods = append(mods, TextColorVec(color), TextUnderline(underline))
		if attrs.TextSize > 0 {
			mods = append(mods, FontSize(attrs.TextSize))
		}
		if attrs.Weight != 0 {
			mods = append(mods, FontWeight(attrs.Weight))
		}
		if attrs.Style != 0 {
			mods = append(mods, FontStyle(attrs.Style))
		}
		mods = append(mods, fns...)

		Label(label, mods...)
		if st.FocusVisible && !st.Disabled {
			widgetFocusOutline(GetResolvedSize(), 2, style.FocusRing)
		}
	})
	if st.Clicked {
		if !attrs.Manual && url != "" {
			OpenURL(url)
		}
		return true
	}
	return false
}

// Filler adds a flexible empty element with grow factor g, pushing the
// surrounding content apart — e.g. to right-align a toolbar item.
func Filler(g f32) {
	Element(Attrs(Grow(g)))
}

// Spacer adds a fixed empty element of s pixels along the current container's
// main axis: width in a row, height in a column.
func Spacer(s f32) {
	var width f32
	var height f32

	var a = GetAttrs()
	if a.Row {
		width = s
	} else {
		height = s
	}

	Element(Attrs(FixWidth(width), FixHeight(height)))
}
