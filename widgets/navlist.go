package widgets

import (
	"strings"

	. "go.hasen.dev/shirei"
)

// NavListStyle supplies literal colors for NavList, NavSection, and NavItem.
// Zero Vec4 fields are treated literally as transparent.
type NavListStyle struct {
	Surface, Hovered, Pressed, Selected SurfaceColors
	DisabledText                        Vec4
	SectionText                         Vec4
	Icon, SelectedIcon                  Vec4
	FocusRing, Border                   Vec4
	ScrollBar                           ScrollBarStyle
}

// NavListStyleForScheme resolves sidebar navigation paint from an explicit ColorScheme.
func NavListStyleForScheme(s ColorScheme) NavListStyle {
	sidebar := s.Surfaces.Sidebar
	if sidebar == (SurfaceColors{}) {
		sidebar = s.Surfaces.Canvas
	}
	text := sidebar.Text
	if text == (Vec4{}) {
		text = s.Surfaces.Panel.Text
	}
	muted := s.MutedText
	if muted == (Vec4{}) {
		muted = text
	}
	sectionText := s.SubtleText
	if sectionText == (Vec4{}) {
		sectionText = muted
	}
	disabledText := s.List.Disabled
	if disabledText == (Vec4{}) {
		disabledText = s.SubtleText
	}
	if disabledText == (Vec4{}) {
		disabledText = Vec4{muted[0], muted[1], muted[2], muted[3] * 0.5}
	}
	border := s.Divider
	if border == (Vec4{}) {
		border = sidebar.Border
	}
	if border == (Vec4{}) {
		border = s.Surfaces.Panel.Border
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
		pressedBg = pressedFillFromHover(sidebar.Background, hoveredBg, text)
	}
	hovered := SurfaceColors{Background: hoveredBg, Text: text}
	pressed := SurfaceColors{Background: pressedBg, Text: text}
	selected := s.List.Selected
	if selected == (SurfaceColors{}) {
		selected = SurfaceColors{
			Background: s.Tones.Accent.SoftBg,
			Text:       s.Tones.Accent.Text,
			Border:     s.Tones.Accent.SoftBorder,
		}
	}
	selectedIcon := selected.Text
	if selectedIcon == (Vec4{}) {
		selectedIcon = text
	}
	return NavListStyle{
		Surface:      SurfaceColors{Background: sidebar.Background, Text: text, Border: border},
		Hovered:      hovered,
		Pressed:      pressed,
		Selected:     selected,
		DisabledText: disabledText,
		SectionText:  sectionText,
		Icon:         muted,
		SelectedIcon: selectedIcon,
		FocusRing:    s.FocusRing,
		Border:       border,
		ScrollBar:    s.ScrollBar,
	}
}

// NavListAttrs configures NavListExt and NavListStyled.
type NavListAttrs struct {
	Width     f32    // logical px width; <=0 defaults to comfort(210) in a Row or Expand in a Column/SplitPane
	NoDivider bool   // omit the 1px right-side divider (useful inside SplitPane)
	Header    func() // optional fixed header pinned above the scrollable list
	Footer    func() // optional fixed footer pinned below the scrollable list
}

// NavList renders an application-level vertical sidebar navigation list using
// CurrentColorScheme. Call NavSection and NavItem inside fn.
func NavList(fn func()) {
	NavListExt(NavListAttrs{}, fn)
}

// NavListExt renders a sidebar navigation list with explicit attributes resolved
// against CurrentColorScheme.
func NavListExt(attrs NavListAttrs, fn func()) {
	NavListStyled(attrs, NavListStyleForScheme(CurrentColorScheme), fn)
}

// NavListStyled renders a sidebar navigation list using only literal supplied colors.
func NavListStyled(attrs NavListAttrs, style NavListStyle, fn func()) {
	ps := activeWidgetLook().PadScale
	defaultW := comfort(210)
	parentRow := GetAttrs().Row

	outer := Attrs(
		Row, Extrinsic, Clip,
		BackgroundVec(style.Surface.Background),
		AmendTextStyle(TextColorVec(style.Surface.Text)),
	)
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
			if attrs.Header != nil {
				Container(Attrs(Expand, Pad2(comfort(8*ps), comfort(10*ps))), attrs.Header)
				Element(Attrs(Expand, FixHeight(1), BackgroundVec(style.Border)))
			}
			Container(Attrs(Grow(1), Expand, Extrinsic, Clip), func() {
				ScrollOnInput()
				ScrollBarStyled(ScrollBarAttrs{TrackWidth: 8, TrackPad: 2}, style.ScrollBar)
				runFocusStrip("nav-ids", true, func() {
					Container(Attrs(Expand, Pad2(comfort(6*ps), comfort(8*ps)), Gap(comfort(2*ps))), fn)
				})
			})
			if attrs.Footer != nil {
				Element(Attrs(Expand, FixHeight(1), BackgroundVec(style.Border)))
				Container(Attrs(Expand, Pad2(comfort(8*ps), comfort(10*ps))), attrs.Footer)
			}
		})
		if !attrs.NoDivider {
			Element(Attrs(Expand, FixWidth(1), BackgroundVec(style.Border)))
		}
	})
}

// NavSection renders a compact muted section heading inside a NavList.
// Section headings are non-interactive and skipped by keyboard navigation.
func NavSection(title string) {
	NavSectionStyled(title, NavListStyleForScheme(CurrentColorScheme).SectionText)
}

// NavSectionStyled renders a NavList section heading using a literal text color.
func NavSectionStyled(title string, color Vec4) {
	ps := activeWidgetLook().PadScale
	fontSize := comfort(10.5)
	Container(Attrs(Row, Expand, Pad4(comfort(10*ps), comfort(10*ps), comfort(3*ps), comfort(10*ps))), func() {
		Label(strings.ToUpper(title), FontSize(fontSize), FontWeight(WeightSemibold), TextColorVec(color), MaxLines(1), TextEllipsis())
	})
}

// NavItemAttrs configures NavItemExt and NavItemStyled.
type NavItemAttrs struct {
	Icon     IconGlyph
	Disabled bool
	Trailing func() // optional right-aligned slot (e.g. muted count or Badge)
}

// NavItem renders a full-width navigation pill row inside a NavList and returns
// true when activated by pointer or keyboard.
func NavItem(key any, icon IconGlyph, label string, selected bool) bool {
	return NavItemExt(key, label, selected, NavItemAttrs{Icon: icon})
}

// NavItemExt renders a navigation row with explicit attributes resolved against
// CurrentColorScheme.
func NavItemExt(key any, label string, selected bool, attrs NavItemAttrs) bool {
	return NavItemStyled(key, label, selected, attrs, NavListStyleForScheme(CurrentColorScheme))
}

// NavItemStyled renders a navigation row using only literal supplied colors.
func NavItemStyled(key any, label string, selected bool, attrs NavItemAttrs, style NavListStyle) (clicked bool) {
	ps := activeWidgetLook().PadScale
	fontSize := comfort(12.5)
	iconSize := comfort(14)
	padV := comfort(6 * ps)
	padH := comfort(10 * ps)
	gap := comfort(8 * ps)

	ContainerWithKey(key, Attrs(Row, CrossMid, Expand, Gap(gap), Pad2(padV, padH), Corners(6)), func() {
		registerFocusStripItem(attrs.Disabled)
		NextAccessRole("tab")
		NextAccessSelected(selected)
		NextAccessDisabled(attrs.Disabled)
		AssignAccess()

		st := ProcessButtonEvents(attrs.Disabled)
		clicked = st.Clicked

		prevSelected := Use[bool]("nav-selected")
		if selected && !*prevSelected {
			ScrollIntoView(CurrentId())
		}
		*prevSelected = selected

		bg := Vec4{}
		textColor := style.Surface.Text
		iconColor := style.Icon
		weight := WeightMedium
		if attrs.Disabled {
			textColor = style.DisabledText
			iconColor = style.DisabledText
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
			if selected {
				bg = style.Selected.Background
				if st.Active {
					bg = compositeStateOverlay(bg, pressedBg, 1.0)
				} else if st.Hovered {
					bg = compositeStateOverlay(bg, style.Hovered.Background, 0.75)
				}
				textColor = style.Selected.Text
				iconColor = style.SelectedIcon
				weight = WeightSemibold
			} else if st.Active {
				bg = pressedBg
				textColor = pressedText
				iconColor = pressedText
			} else if st.Hovered {
				bg = style.Hovered.Background
				textColor = style.Hovered.Text
				iconColor = style.Hovered.Text
			}
		}

		if bg[3] > 0 {
			ModAttrs(BackgroundVec(bg))
		}
		ModAttrs(AmendTextStyle(TextColorVec(textColor)))
		if st.FocusVisible {
			ModAttrs(BorderWidth(1), BorderColorVec(style.FocusRing))
		} else if !attrs.Disabled && selected && style.Selected.Border[3] > 0 {
			ModAttrs(BorderWidth(1), BorderColorVec(style.Selected.Border))
		}

		if attrs.Icon.Rune != 0 {
			Icon(attrs.Icon, FontSize(iconSize), TextColorVec(iconColor))
		}
		stripItemLabel(label, fontSize, weight)
		if attrs.Trailing != nil {
			attrs.Trailing()
		}
	})
	return clicked
}
