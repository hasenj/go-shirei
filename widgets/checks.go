package widgets

// checkboxes, radios, and toggle switches.
//
// Interaction: ProcessToggleEvents (a thin ProcessButtonEvents + flip *bool)
// on the outer row/track for CheckBox and ToggleSwitch. OptionButton uses
// ProcessButtonEvents and assigns a discrete value. Default chrome is separate.

import (
	. "go.hasen.dev/shirei"
)

// CheckBoxAttrs configures CheckBoxExt.
type CheckBoxAttrs struct {
	Accent   Vec4 // zero value: use CurrentColorScheme.CheckBox
	Size     f32  // box side length; zero value: CurrentWidgetLook.CheckSize (16)
	Disabled bool
}

func resolveSelectionPaint(stateStyle SelectionStateStyle, disabled, active, hovered bool) (SelectionPaint, bool) {
	if disabled {
		if stateStyle.Disabled != (SelectionPaint{}) {
			return stateStyle.Disabled, false
		}
		return stateStyle.Normal, true
	}
	if active {
		return stateStyle.Pressed, false
	}
	if hovered {
		return stateStyle.Hovered, false
	}
	return stateStyle.Normal, false
}

type groupNavItem[T comparable] struct {
	id       ContainerId
	value    T
	disabled bool
}

// handleGroupArrowNav cycles focus and *target on Up/Down/Left/Right across
// enabled items in a radio/segmented group when no modifier keys are held.
func handleGroupArrowNav[T comparable](items []groupNavItem[T], target *T) bool {
	if GetInputState().Modifiers != 0 || len(items) == 0 {
		return false
	}
	idx := -1
	for i, item := range items {
		if IdHasFocus(item.id) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}
	delta := 0
	switch GetFrameInput().Key {
	case KeyLeft, KeyUp:
		delta = -1
	case KeyRight, KeyDown:
		delta = 1
	default:
		return false
	}
	ShowFocusIndicator()
	n := len(items)
	for step := 1; step < n; step++ {
		next := (idx + step*delta + n) % n
		if items[next].disabled {
			continue
		}
		*target = items[next].value
		FocusImmediateOn(items[next].id)
		ShowFocusIndicator()
		GetFrameInput().Key = KeyCodeNone
		RequestNextFrame()
		return true
	}
	GetFrameInput().Key = KeyCodeNone
	return false
}

// CheckBox is an independent on/off toggle: a completed click flips *target.
func CheckBox(target *bool, label string) {
	CheckBoxExt(target, label, CheckBoxAttrs{})
}

// CheckBoxExt renders a checkbox with a per-instance accent and size, flipping
// *target on click. See CheckBox for the plain form.
func CheckBoxExt(target *bool, label string, attrs CheckBoxAttrs) {
	style := CurrentColorScheme.CheckBox
	if attrs.Accent != (Vec4{}) {
		style = SelectionStyleWithAccent(style, attrs.Accent)
	}
	CheckBoxStyled(target, label, attrs, style, CurrentColorScheme.FocusRing)
}

// CheckBoxStyled renders a checkbox using explicit face, indicator, and focus
// colors. Colors are literal, including transparent zeros; Accent is ignored.
// The label inherits the surrounding text style. Size and interaction match
// CheckBoxExt. This renderer does not consult the active color scheme.
func CheckBoxStyled(target *bool, label string, attrs CheckBoxAttrs, style SelectionStyle, focusRing Vec4) {
	wlook := activeWidgetLook()
	if attrs.Size == 0 {
		attrs.Size = wlook.CheckSize
	}
	attrs.Size = comfort(attrs.Size)
	corners := attrs.Size * wlook.CheckCornerScale
	gap := comfort(6)
	labelSize := comfort(12)

	Container(Attrs(Row, Gap(gap), CrossMid), func() {
		st := ProcessToggleEvents(target, attrs.Disabled)
		NextAccessRole("checkbox")
		NextAccessChecked(*target)
		NextAccessDisabled(attrs.Disabled)
		AssignAccess()

		stateStyle := style.Unselected
		if *target {
			stateStyle = style.Selected
		}
		paint, fallbackTrans := resolveSelectionPaint(stateStyle, st.Disabled, st.Active, st.Hovered)

		// FixSize, not MinSize: keep the outer box pinned to attrs.Size.
		Container(Attrs(Pad(2)), func() {
			if fallbackTrans {
				ModAttrs(Trans(0.55))
			}
			Container(Attrs(FixSize(attrs.Size, attrs.Size), NoClip), func() {
				Container(Attrs(FixSize(attrs.Size, attrs.Size), Corners(corners), BackgroundVec(paint.Background), GradVec(paint.Gradient), BorderColorVec(paint.Border), BorderWidth(1), Clip, Center), func() {
					if *target {
						Icon(IcoCheck, FontSize(attrs.Size*0.74), TextColorVec(paint.Indicator))
					}
				})
				if st.FocusVisible && !st.Disabled {
					widgetFocusOutline(Vec2{attrs.Size, attrs.Size}, corners, focusRing)
				}
			})
		})

		if label != "" {
			if st.Disabled {
				c := TextStyle().TextColor
				c[3] *= 0.45
				Label(label, FontSize(labelSize), TextColorVec(c))
			} else {
				Label(label, FontSize(labelSize))
			}
		}
	})
}

// OptionButtonAttrs configures OptionButtonExt.
type OptionButtonAttrs struct {
	Accent   Vec4 // zero value: use the active scheme
	Size     f32  // circle diameter; zero value: CurrentWidgetLook.RadioSize (16)
	Disabled bool
}

var currentOptionGroup any

type optionGroupRun[T comparable] struct {
	target    *T
	nextItems []groupNavItem[T]
}

// OptionGroup is a mutually exclusive set of OptionButton calls bound to
// *target. The group container is the access parent (role radiogroup).
//
//	NextAccessName("mood")
//	OptionGroup(&mood, func() {
//	    NextAccessName("great")
//	    OptionButton("Great", "great")
//	})
func OptionGroup[T comparable](target *T, body func()) {
	run := &optionGroupRun[T]{target: target}
	prev := currentOptionGroup
	currentOptionGroup = run
	defer func() { currentOptionGroup = prev }()
	Container(Attrs(), func() {
		NextAccessRole("radiogroup")
		AssignAccess()
		items := Use[[]groupNavItem[T]]("opt-items")
		handleGroupArrowNav(*items, target)
		if body != nil {
			body()
		}
		*items = append((*items)[:0], run.nextItems...)
	})
}

func optionGroupTarget[T comparable]() *T {
	run, ok := currentOptionGroup.(*optionGroupRun[T])
	if !ok || run == nil || run.target == nil {
		panic("widgets: OptionButton must be called from OptionGroup")
	}
	return run.target
}

// OptionButton is a radio button inside OptionGroup: a completed click sets
// the group's target to this button's value.
func OptionButton[T comparable](label string, value T) {
	OptionButtonExt(optionGroupTarget[T](), label, value, OptionButtonAttrs{})
}

// OptionButtonExt resolves radio paint with an optional accent and size override.
func OptionButtonExt[T comparable](target *T, label string, value T, attrs OptionButtonAttrs) {
	style := CurrentColorScheme.Radio
	if attrs.Accent != (Vec4{}) {
		style = SelectionStyleWithAccent(style, attrs.Accent)
	}
	OptionButtonStyled(target, label, value, attrs, style, CurrentColorScheme.FocusRing)
}

// OptionButtonStyled renders a radio with literal paint and focus colors. Accent is ignored.
func OptionButtonStyled[T comparable](target *T, label string, value T, attrs OptionButtonAttrs, style SelectionStyle, focusRing Vec4) {
	wlook := activeWidgetLook()
	if attrs.Size == 0 {
		attrs.Size = wlook.RadioSize
	}
	attrs.Size = comfort(attrs.Size)
	gap := comfort(6)
	labelSize := comfort(12)

	Container(Attrs(Row, Gap(gap), CrossMid), func() {
		if run, ok := currentOptionGroup.(*optionGroupRun[T]); ok && run != nil && run.target == target {
			run.nextItems = append(run.nextItems, groupNavItem[T]{id: CurrentId(), value: value, disabled: attrs.Disabled})
		}
		st := ProcessButtonEvents(attrs.Disabled)
		if st.Clicked {
			*target = value
		}
		selected := *target == value
		NextAccessRole("radio")
		NextAccessChecked(selected)
		NextAccessDisabled(attrs.Disabled)
		AssignAccess()

		stateStyle := style.Unselected
		if selected {
			stateStyle = style.Selected
		}
		paint, fallbackTrans := resolveSelectionPaint(stateStyle, st.Disabled, st.Active, st.Hovered)

		Container(Attrs(Pad(2)), func() {
			if fallbackTrans {
				ModAttrs(Trans(0.55))
			}
			Container(Attrs(FixSize(attrs.Size, attrs.Size), NoClip), func() {
				Container(Attrs(FixSize(attrs.Size, attrs.Size), Corners(attrs.Size/2), BackgroundVec(paint.Background), GradVec(paint.Gradient), BorderColorVec(paint.Border), BorderWidth(1.25), Center), func() {
					if selected {
						dot := attrs.Size * 0.44
						Element(Attrs(FixSize(dot, dot), Corners(dot/2), BackgroundVec(paint.Indicator)))
					}
				})
				if st.FocusVisible && !st.Disabled {
					widgetFocusOutline(Vec2{attrs.Size, attrs.Size}, attrs.Size/2, focusRing)
				}
			})
		})

		if label != "" {
			if st.Disabled {
				c := TextStyle().TextColor
				c[3] *= 0.45
				Label(label, FontSize(labelSize), TextColorVec(c))
			} else {
				Label(label, FontSize(labelSize))
			}
		}
	})
}

// ToggleSwitchAttrs configures ToggleSwitchExt.
type ToggleSwitchAttrs struct {
	Accent   Vec4 // zero value: use the active scheme
	Height   f32  // track height; zero value: CurrentWidgetLook.SwitchHeight (20)
	Disabled bool
}

// ToggleSwitch draws an on/off track with a sliding knob using the active scheme.
func ToggleSwitch(on *bool) {
	ToggleSwitchExt(on, ToggleSwitchAttrs{})
}

// ToggleSwitchExt renders a toggle switch with a per-instance accent and height,
// flipping *on on a completed click (ProcessToggleEvents — same model as CheckBox).
func ToggleSwitchExt(on *bool, attrs ToggleSwitchAttrs) {
	style := CurrentColorScheme.Switch
	if attrs.Accent != (Vec4{}) {
		knob := style.Selected.Normal.Indicator
		knobGrad := style.Selected.Normal.IndicatorGradient
		unselected := style.Unselected
		style = SelectionStyleWithAccent(style, attrs.Accent)
		style.Unselected = unselected
		for _, paint := range []*SelectionPaint{&style.Selected.Normal, &style.Selected.Hovered, &style.Selected.Pressed} {
			paint.Indicator = knob
			paint.IndicatorGradient = knobGrad
		}
	}
	ToggleSwitchStyled(on, attrs, style, CurrentColorScheme.FocusRing)
}

// ToggleSwitchStyled renders a switch with literal track, knob, and focus paint. Accent is ignored.
func ToggleSwitchStyled(on *bool, attrs ToggleSwitchAttrs, style SelectionStyle, focusRing Vec4) {
	wlook := activeWidgetLook()
	if attrs.Height == 0 {
		attrs.Height = wlook.SwitchHeight
	}
	attrs.Height = comfort(attrs.Height)
	width := attrs.Height * 1.8
	margin := max(2, attrs.Height*0.1)
	knobSize := attrs.Height - margin*2

	Container(Attrs(Row, FixSize(width, attrs.Height), Corners(attrs.Height/2), Pad(margin), CrossAlign(AlignMiddle)), func() {
		st := ProcessToggleEvents(on, attrs.Disabled)
		NextAccessRole("switch")
		NextAccessChecked(*on)
		NextAccessDisabled(attrs.Disabled)
		AssignAccess()

		stateStyle := style.Unselected
		if *on {
			stateStyle = style.Selected
		}
		paint, fallbackTrans := resolveSelectionPaint(stateStyle, st.Disabled, st.Active, st.Hovered)
		border, bdrW := paint.Border, float32(1)
		if st.FocusVisible && !st.Disabled {
			border, bdrW = focusRing, 2
		}
		ModAttrs(BackgroundVec(paint.Background), GradVec(paint.Gradient), BorderColorVec(border), BorderWidth(bdrW))
		if fallbackTrans {
			ModAttrs(Trans(0.55))
		}

		if *on {
			// spacer to push the knob to the right
			Element(Attrs(Grow(1)))
		} else {
			Nil()
		}

		// the knob
		knobAttrs := Attrs(FixSize(knobSize, knobSize), Corners(knobSize/2), BackgroundVec(paint.Indicator), GradVec(paint.IndicatorGradient))
		if !st.Disabled {
			knobAttrs = AttrsWith(knobAttrs, BoxShadow(2))
		}
		Container(knobAttrs, func() {})
	})
}
