package widgets

import . "go.hasen.dev/shirei"

// TabStyle supplies literal colors for flat tabs and their strip.
type TabStyle struct {
	Surface, Hovered, Pressed, Selected SurfaceColors
	DisabledText                        Vec4
	FocusRing                           Vec4
	ScrollBar                           ScrollBarStyle
}

// TabStyleForScheme resolves flat tab strip, hover, and active indicator colors.
func TabStyleForScheme(s ColorScheme) TabStyle {
	strip := s.Surfaces.Sidebar
	if strip == (SurfaceColors{}) {
		strip = s.Surfaces.Canvas
	}
	idleText := s.MutedText
	if idleText == (Vec4{}) {
		idleText = strip.Text
	}
	disabledText := s.List.Disabled
	if disabledText == (Vec4{}) {
		disabledText = s.SubtleText
	}
	if disabledText == (Vec4{}) {
		disabledText = Vec4{idleText[0], idleText[1], idleText[2], idleText[3] * 0.5}
	}
	divider := s.Divider
	if divider == (Vec4{}) {
		divider = s.Surfaces.Panel.Border
	}
	hoveredBg := s.Buttons.Ghost.Hovered.Background
	if hoveredBg == (Vec4{}) {
		hoveredBg = s.Surfaces.Subtle.Background
	}
	if hoveredBg == (Vec4{}) {
		hoveredBg = s.List.Hovered.Background
	}
	pressedBg := s.Buttons.Ghost.Pressed.Background
	if pressedBg == (Vec4{}) {
		pressedBg = s.Buttons.Subtle.Pressed.Background
	}
	if pressedBg == (Vec4{}) {
		pressedBg = pressedFillFromHover(strip.Background, hoveredBg, s.Surfaces.Panel.Text)
	}
	return TabStyle{
		Surface:      SurfaceColors{Background: strip.Background, Text: idleText, Border: divider},
		Hovered:      SurfaceColors{Background: hoveredBg, Text: s.Surfaces.Panel.Text},
		Pressed:      SurfaceColors{Background: pressedBg, Text: s.Surfaces.Panel.Text},
		Selected:     SurfaceColors{Background: strip.Background, Text: s.Surfaces.Panel.Text, Border: divider},
		DisabledText: disabledText,
		FocusRing:    s.FocusRing,
		ScrollBar:    s.ScrollBar,
	}
}

// TabStripAttrs configures TabStripExt and TabStripStyledExt.
type TabStripAttrs struct {
	Vertical bool // lay out tabs in a vertical column with a right divider and left active bar
	Width    f32  // vertical strip width in logical px; <=0 defaults to comfort(180) in a Row or Expand in a Column
}

// TabItemAttrs configures TabItemExt and TabItemStyledExt.
type TabItemAttrs struct {
	Icon     IconGlyph
	Disabled bool
}

type focusStripRun struct {
	nextIDs []ContainerId
}

var (
	currentFocusStrip       *focusStripRun
	currentTabStripVertical bool
)

// registerFocusStripItem registers the current container in the active roving-focus
// strip (horizontal/vertical TabStrip or NavList) when enabled.
func registerFocusStripItem(disabled bool) {
	if !disabled && currentFocusStrip != nil {
		currentFocusStrip.nextIDs = append(currentFocusStrip.nextIDs, CurrentId())
	}
}

// runFocusStrip handles arrow/Home/End roving focus for a strip of items and
// collects enabled item IDs registered via registerFocusStripItem during body.
// Must be called inside the strip's scrollable container.
func runFocusStrip(stateKey string, vertical bool, body func()) {
	ids := Use[[]ContainerId](stateKey)
	if GetInputState().Modifiers == 0 && len(*ids) > 0 {
		idx := -1
		for i, id := range *ids {
			if IdHasFocus(id) {
				idx = i
				break
			}
		}
		if idx >= 0 {
			n := len(*ids)
			next := -1
			var prevKey, nextKey KeyCode = KeyLeft, KeyRight
			if vertical {
				prevKey, nextKey = KeyUp, KeyDown
			}
			switch GetFrameInput().Key {
			case prevKey:
				next = (idx - 1 + n) % n
			case nextKey:
				next = (idx + 1) % n
			case KeyHome:
				next = 0
			case KeyEnd:
				next = n - 1
			}
			if next >= 0 {
				FocusImmediateOn((*ids)[next])
				ShowFocusIndicator()
				ScrollIntoView((*ids)[next])
				GetFrameInput().Key = KeyCodeNone
				RequestNextFrame()
			}
		}
	}

	run := &focusStripRun{}
	prev := currentFocusStrip
	currentFocusStrip = run
	defer func() { currentFocusStrip = prev }()
	if body != nil {
		body()
	}
	*ids = append((*ids)[:0], run.nextIDs...)
}

// stripItemLabel renders a single-line, ellipsis-truncating label that fills
// available row space and shrinks cleanly beside icons and trailing controls.
func stripItemLabel(label string, fontSize f32, weight Weight) {
	Container(Attrs(Grow(1), Shrink(1), Clip), func() {
		inner := Attrs()
		if w := GetResolvedWidth(); w > 0 {
			inner = AttrsWith(inner, MaxWidth(w))
		}
		Container(inner, func() {
			Label(label, FontSize(fontSize), FontWeight(weight), MaxLines(1), TextEllipsis())
		})
	})
}

// TabStrip lays out horizontally scrollable tabs and an optional fixed trailing
// control. Call TabItem in tabs; trailing can hold a new-tab button. The application
// owns tab order, selection, and close requests.
func TabStrip(tabs, trailing func()) {
	TabStripStyledExt(TabStripAttrs{}, tabs, trailing, TabStyleForScheme(CurrentColorScheme))
}

// TabStripExt lays out horizontally or vertically scrollable tabs with explicit
// attributes resolved against CurrentColorScheme.
func TabStripExt(attrs TabStripAttrs, tabs, trailing func()) {
	TabStripStyledExt(attrs, tabs, trailing, TabStyleForScheme(CurrentColorScheme))
}

// TabStripStyled renders a horizontal tab strip using literal supplied colors.
func TabStripStyled(tabs, trailing func(), style TabStyle) {
	TabStripStyledExt(TabStripAttrs{}, tabs, trailing, style)
}

// TabStripStyledExt renders a horizontal or vertical tab strip using literal supplied colors.
func TabStripStyledExt(attrs TabStripAttrs, tabs, trailing func(), style TabStyle) {
	ps := activeWidgetLook().PadScale
	if attrs.Vertical {
		defaultW := comfort(180)
		parentRow := GetAttrs().Row
		outer := Attrs(Row, Extrinsic, Clip, BackgroundVec(style.Surface.Background), AmendTextStyle(TextColorVec(style.Surface.Text)))
		if attrs.Width > 0 {
			outer = AttrsWith(outer, FixWidth(attrs.Width))
		} else if parentRow {
			outer = AttrsWith(outer, FixWidth(defaultW))
		} else {
			outer = AttrsWith(outer, Expand)
		}
		if parentRow {
			outer = AttrsWith(outer, Expand)
		} else {
			outer = AttrsWith(outer, Grow(1))
		}
		Container(outer, func() {
			Container(Attrs(Grow(1), Expand, Extrinsic, Clip), func() {
				Container(Attrs(Grow(1), Expand, Extrinsic, Clip), func() {
					ScrollOnInput()
					ScrollBarStyled(ScrollBarAttrs{TrackWidth: 8, TrackPad: 2}, style.ScrollBar)
					runFocusStrip("tab-ids", true, func() {
						prevVert := currentTabStripVertical
						currentTabStripVertical = true
						defer func() { currentTabStripVertical = prevVert }()
						Container(Attrs(Expand, Pad2(comfort(4*ps), 0)), tabs)
					})
				})
				if trailing != nil {
					Element(Attrs(Expand, FixHeight(1), BackgroundVec(style.Selected.Border)))
					Container(Attrs(Expand, Pad2(comfort(6*ps), comfort(8*ps))), trailing)
				}
			})
			Element(Attrs(Expand, FixWidth(1), BackgroundVec(style.Selected.Border)))
		})
		return
	}

	stripH := comfort(34 * ps)
	Container(Attrs(Row, Expand, FixHeight(stripH), BackgroundVec(style.Surface.Background), AmendTextStyle(TextColorVec(style.Surface.Text))), func() {
		Container(Attrs(Row, Grow(1), Extrinsic, Clip, Expand), func() {
			ScrollOnInput()
			ScrollBarStyled(ScrollBarAttrs{Horizontal: true, TrackWidth: 8, TrackPad: 2}, style.ScrollBar)
			runFocusStrip("tab-ids", false, func() {
				prevVert := currentTabStripVertical
				currentTabStripVertical = false
				defer func() { currentTabStripVertical = prevVert }()
				Container(Attrs(Row), tabs)
			})
		})
		if trailing != nil {
			Container(Attrs(Row, CrossMid, Expand, Pad2(0, comfort(10*ps))), trailing)
		}
	})
	Element(Attrs(Expand, FixHeight(1), BackgroundVec(style.Selected.Border)))
}

// TabItem renders a flat tab with an active indicator and returns true when pressed.
// content appends optional details or TabCloseButton after the label. Defer
// removing a closed tab until after the loop that renders the strip.
func TabItem(key any, label string, selected bool, content func()) bool {
	return TabItemStyledExt(key, label, selected, TabItemAttrs{}, content, TabStyleForScheme(CurrentColorScheme))
}

// TabItemExt renders a flat tab with explicit attributes resolved against CurrentColorScheme.
func TabItemExt(key any, label string, selected bool, attrs TabItemAttrs, content func()) bool {
	return TabItemStyledExt(key, label, selected, attrs, content, TabStyleForScheme(CurrentColorScheme))
}

// TabItemStyled renders a tab using literal supplied colors.
func TabItemStyled(key any, label string, selected bool, content func(), style TabStyle) bool {
	return TabItemStyledExt(key, label, selected, TabItemAttrs{}, content, style)
}

// TabItemStyledExt renders a tab with explicit attributes using literal supplied colors.
func TabItemStyledExt(key any, label string, selected bool, attrs TabItemAttrs, content func(), style TabStyle) (clicked bool) {
	vertical := currentTabStripVertical
	ps := activeWidgetLook().PadScale
	stripH := comfort(34 * ps)
	padH := comfort(14 * ps)
	if vertical {
		padH = comfort(12 * ps)
	}
	fontSize := comfort(12)
	rowAttrs := Attrs(
		Row, CrossMid,
		Gap(comfort(8*ps)),
		Pad2(0, padH),
		FixHeight(stripH),
		BackgroundVec(style.Surface.Background),
		AmendTextStyle(TextColorVec(style.Surface.Text)),
	)
	if vertical {
		rowAttrs = AttrsWith(rowAttrs, Expand)
	}
	ContainerWithKey(key, rowAttrs, func() {
		registerFocusStripItem(attrs.Disabled)
		NextAccessRole("tab")
		NextAccessChecked(selected)
		NextAccessDisabled(attrs.Disabled)
		AssignAccess()
		st := ProcessButtonEvents(attrs.Disabled)
		clicked = st.Clicked
		prevSelected := Use[bool]("tab-selected")
		if selected && !*prevSelected {
			ScrollIntoView(CurrentId())
		}
		*prevSelected = selected
		if attrs.Disabled {
			ModAttrs(AmendTextStyle(TextColorVec(style.DisabledText)))
		} else {
			pressedBg := style.Pressed.Background
			if pressedBg == (Vec4{}) {
				pressedBg = pressedFillFromHover(style.Surface.Background, style.Hovered.Background, style.Hovered.Text)
			}
			pressedText := style.Pressed.Text
			if pressedText == (Vec4{}) {
				pressedText = style.Hovered.Text
				if pressedText == (Vec4{}) {
					pressedText = style.Surface.Text
				}
			}
			if st.FocusVisible {
				ModAttrs(BorderWidth(1), BorderColorVec(style.FocusRing))
			}
			if selected {
				bg := style.Selected.Background
				if st.Active {
					bg = compositeStateOverlay(bg, pressedBg, 1.0)
				} else if st.Hovered {
					bg = compositeStateOverlay(bg, style.Hovered.Background, 0.75)
				}
				ModAttrs(BackgroundVec(bg), AmendTextStyle(TextColorVec(style.Selected.Text)))
				if vertical {
					h := GetResolvedHeight()
					if h <= 0 {
						h = stripH
					}
					barH := max(f32(2), h-8)
					Element(Attrs(Float(0, (h-barH)*0.5), FixSize(2, barH), Corners(1), BackgroundVec(style.FocusRing)))
				} else {
					Element(Attrs(Float(0, stripH-2), FixSize(GetResolvedWidth(), 2), Corners(1), BackgroundVec(style.FocusRing)))
				}
			} else if st.Active {
				bg := compositeOverHSLA(style.Surface.Background, pressedBg)
				ModAttrs(BackgroundVec(bg), AmendTextStyle(TextColorVec(pressedText)))
			} else if st.Hovered {
				bg := compositeOverHSLA(style.Surface.Background, style.Hovered.Background)
				ModAttrs(BackgroundVec(bg), AmendTextStyle(TextColorVec(style.Hovered.Text)))
			}
		}
		if attrs.Icon.Rune != 0 {
			Icon(attrs.Icon, FontSize(comfort(13.5)))
		}
		weight := WeightMedium
		if selected && !attrs.Disabled {
			weight = WeightSemibold
		}
		if vertical {
			stripItemLabel(label, fontSize, weight)
		} else {
			Container(Attrs(MaxWidth(180), Clip), func() {
				Label(label, FontSize(fontSize), FontWeight(weight))
			})
		}
		if content != nil {
			content()
		}
	})
	return clicked
}

// TabCloseButton is the compact mouse- and keyboard-accessible close control
// for a tab. It consumes pending accessibility attributes like other buttons.
func TabCloseButton() bool {
	return TabCloseButtonStyled(TabStyleForScheme(CurrentColorScheme))
}

// TabCloseButtonStyled renders a close control using literal supplied colors.
func TabCloseButtonStyled(style TabStyle) (clicked bool) {
	Container(Attrs(Pad(3), Corners(3)), func() {
		NextAccessRole("button")
		NextAccessLabel("Close tab")
		AssignAccess()
		st := ProcessButtonEvents(false)
		clicked = st.Clicked
		color := style.Surface.Text
		if st.Active || st.Hovered || st.FocusVisible {
			if style.Hovered.Text[3] > 0 {
				color = style.Hovered.Text
			}
		}
		if st.Active {
			wash := color
			wash[3] = 0.20
			ModAttrs(BackgroundVec(wash))
		} else if st.Hovered || st.FocusVisible {
			wash := color
			wash[3] = 0.10
			ModAttrs(BackgroundVec(wash))
		}
		Icon(IcoX, FontSize(11), TextColorVec(color))
	})
	return clicked
}
