package widgets

import . "go.hasen.dev/shirei"

// DarkColorScheme returns a deep graphite-slate scheme with luminous cobalt-indigo actions.
func DarkColorScheme() ColorScheme {
	return DarkSchemeFromSeed(SchemeSeed{
		NeutralHue: 222,
		NeutralSat: 22,
		Accent:     Vec4{217, 86, 51, 1},
		Focus:      Vec4{215, 90, 66, 1},
		Success:    Vec4{150, 60, 38, 1},
		Warning:    Vec4{36, 86, 52, 1},
		Danger:     Vec4{358, 70, 50, 1},
	})
}

// WarmDarkColorScheme returns warm obsidian-espresso surfaces with botanical spruce primary actions.
func WarmDarkColorScheme() ColorScheme {
	return DarkSchemeFromSeed(SchemeSeed{
		NeutralHue: 34,
		NeutralSat: 8,
		Accent:     Vec4{168, 58, 33, 1},
		Focus:      Vec4{166, 66, 58, 1},
		Success:    Vec4{142, 58, 40, 1},
		Warning:    Vec4{36, 84, 54, 1},
		Danger:     Vec4{10, 68, 50, 1},
	})
}

// DarkSchemeFromSeed derives a complete, low-glare dark ColorScheme from seed.
func DarkSchemeFromSeed(seed SchemeSeed) ColorScheme {
	seed = normalizeSeed(seed, true)
	h, sat := seed.NeutralHue, seed.NeutralSat
	accent, focus, danger := seed.Accent, seed.Focus, seed.Danger

	neutral := func(light float32) Vec4 { return Vec4{h, sat, light, 1} }
	neutralSoft := func(light float32) Vec4 { return Vec4{h, sat * 0.82, light, 1} }

	text := Vec4{h, min(18, sat*0.7+4), 93, 1}
	muted := Vec4{h, min(14, sat*0.55+3), 65, 1}
	subtleText := Vec4{h, min(12, sat*0.45+2), 52, 1}

	border := neutralSoft(21.5)
	divider := neutralSoft(18.5)
	controlBorder := neutralSoft(29)

	surf := func(bg, bdr Vec4) SurfaceColors {
		return SurfaceColors{Background: bg, Text: text, Border: bdr}
	}
	canvas := surf(neutral(8.5), neutralSoft(20))
	sidebar := surf(neutral(11), neutralSoft(19.5))
	toolbar := surf(neutral(11.5), neutralSoft(20))
	panel := surf(neutral(13.5), border)
	subtle := surf(neutral(17.5), neutralSoft(24))
	elevated := surf(neutral(16), neutralSoft(25))

	disabledBtn := ButtonPaint{
		Background: neutral(15),
		Text:       neutralSoft(44),
		Border:     neutralSoft(21),
		Elevation:  neutral(10),
	}

	solidButton := func(face Vec4) ButtonStyle {
		fg := ContrastingTextColor(face)
		rim := Vec4{0, 0, 100, 0.14}
		paint := ButtonPaint{
			Background: face,
			Text:       fg,
			Border:     rim,
			Elevation:  Vec4{face[0], face[1], max(0, face[2]-11), face[3]},
		}
		st := ButtonStyle{Normal: paint, Hovered: paint, Pressed: paint, Disabled: disabledBtn}
		st.Hovered.Background[2] = min(100, face[2]+6)
		st.Pressed.Background[2] = max(0, face[2]-10)
		st.Pressed.Border = Vec4{0, 0, 0, 0.28}
		st.Hovered.Text = ContrastingTextColor(st.Hovered.Background)
		st.Pressed.Text = ContrastingTextColor(st.Pressed.Background)
		return st
	}

	defaultPaint := ButtonPaint{
		Background: neutral(20.5),
		Text:       text,
		Border:     neutralSoft(29),
		Elevation:  neutral(6.5),
	}
	defaultBtn := ButtonStyle{Normal: defaultPaint, Hovered: defaultPaint, Pressed: defaultPaint, Disabled: disabledBtn}
	defaultBtn.Hovered.Background = neutral(27)
	defaultBtn.Hovered.Border = neutralSoft(38)
	defaultBtn.Pressed.Background = neutral(13.5)
	defaultBtn.Pressed.Border = neutralSoft(24)

	wash := Vec4{text[0], text[1], 92, 1}
	subtleBtn := ButtonStyle{
		Normal: ButtonPaint{
			Background: Vec4{wash[0], wash[1], wash[2], 0.075},
			Text:       text,
			Border:     Vec4{wash[0], wash[1], wash[2], 0.12},
		},
		Hovered: ButtonPaint{
			Background: Vec4{wash[0], wash[1], wash[2], 0.15},
			Text:       text,
			Border:     Vec4{wash[0], wash[1], wash[2], 0.20},
		},
		Pressed: ButtonPaint{
			Background: Vec4{wash[0], wash[1], wash[2], 0.24},
			Text:       text,
			Border:     Vec4{wash[0], wash[1], wash[2], 0.28},
		},
		Disabled: disabledBtn,
	}

	ghostBtn := ButtonStyle{
		Normal:   ButtonPaint{Text: muted},
		Hovered:  ButtonPaint{Background: Vec4{wash[0], wash[1], wash[2], 0.09}, Text: text},
		Pressed:  ButtonPaint{Background: Vec4{wash[0], wash[1], wash[2], 0.19}, Text: text},
		Disabled: ButtonPaint{Text: Vec4{muted[0], muted[1], muted[2], 0.42}},
	}

	mark := ContrastingTextColor(accent)
	checkUnselected := SelectionPaint{Background: neutral(11), Border: controlBorder, Indicator: mark}
	checkSelected := SelectionPaint{Background: accent, Border: focus, Indicator: mark}
	checkStyle := SelectionStyle{
		Unselected: SelectionStateStyle{
			Normal:   checkUnselected,
			Hovered:  SelectionPaint{Background: neutral(17), Border: neutralSoft(44), Indicator: mark},
			Pressed:  SelectionPaint{Background: neutral(7), Border: focus, Indicator: mark},
			Disabled: SelectionPaint{Background: neutral(13), Border: neutralSoft(21), Indicator: neutralSoft(44)},
		},
		Selected: SelectionStateStyle{
			Normal:   checkSelected,
			Hovered:  SelectionPaint{Background: Vec4{accent[0], accent[1], min(100, accent[2]+6), 1}, Border: focus, Indicator: mark},
			Pressed:  SelectionPaint{Background: Vec4{accent[0], accent[1], max(0, accent[2]-9), 1}, Border: focus, Indicator: mark},
			Disabled: SelectionPaint{Background: neutral(28), Border: neutralSoft(32), Indicator: neutralSoft(62)},
		},
	}

	knob := Vec4{h, min(10, sat*0.4), 95, 1}
	switchOff := SelectionPaint{Background: neutral(22), Border: neutralSoft(30), Indicator: knob}
	switchOn := SelectionPaint{Background: accent, Border: focus, Indicator: Vec4{0, 0, 100, 1}}
	switchStyle := SelectionStyle{
		Unselected: SelectionStateStyle{
			Normal:   switchOff,
			Hovered:  SelectionPaint{Background: neutral(28), Border: neutralSoft(40), Indicator: knob},
			Pressed:  SelectionPaint{Background: neutral(16), Border: neutralSoft(26), Indicator: knob},
			Disabled: SelectionPaint{Background: neutral(16), Border: neutralSoft(22), Indicator: neutralSoft(46)},
		},
		Selected: SelectionStateStyle{
			Normal:   switchOn,
			Hovered:  SelectionPaint{Background: Vec4{accent[0], accent[1], min(100, accent[2]+6), 1}, Border: focus, Indicator: Vec4{0, 0, 100, 1}},
			Pressed:  SelectionPaint{Background: Vec4{accent[0], accent[1], max(0, accent[2]-9), 1}, Border: focus, Indicator: Vec4{0, 0, 100, 1}},
			Disabled: SelectionPaint{Background: neutral(28), Border: neutralSoft(32), Indicator: neutralSoft(62)},
		},
	}

	segEmpty := SelectionPaint{Background: neutral(10), Border: neutralSoft(20), Indicator: muted}
	segSelected := SelectionPaint{
		Background: neutral(23),
		Border:     Vec4{0, 0, 100, 0.10},
		Indicator:  text,
		Shadow:     Shadow{Offset: Vec2{0, 1}, Blur: 2, Alpha: 0.32},
	}
	segStyle := SelectionStyle{
		Unselected: SelectionStateStyle{
			Normal:   segEmpty,
			Hovered:  SelectionPaint{Background: neutral(15.5), Border: segEmpty.Border, Indicator: text},
			Pressed:  SelectionPaint{Background: neutral(20.5), Border: segEmpty.Border, Indicator: text},
			Disabled: SelectionPaint{Background: neutral(10), Border: segEmpty.Border, Indicator: disabledBtn.Text},
		},
		Selected: SelectionStateStyle{
			Normal:   segSelected,
			Hovered:  SelectionPaint{Background: neutral(28), Border: Vec4{0, 0, 100, 0.14}, Indicator: text, Shadow: segSelected.Shadow},
			Pressed:  SelectionPaint{Background: neutral(17), Border: Vec4{0, 0, 100, 0.08}, Indicator: text, Shadow: segSelected.Shadow},
			Disabled: SelectionPaint{Background: neutral(18), Border: neutralSoft(23), Indicator: disabledBtn.Text},
		},
	}

	accentTone := makeDarkTone(accent)
	tones := ToneStyles{
		Neutral: ToneColors{
			Solid:      neutral(58),
			OnSolid:    neutral(10),
			SoftBg:     subtle.Background,
			SoftBorder: neutralSoft(26),
			Text:       muted,
		},
		Accent:  accentTone,
		Success: makeDarkTone(seed.Success),
		Warning: makeDarkTone(seed.Warning),
		Danger:  makeDarkTone(danger),
	}

	selectedBg := Vec4{accent[0], min(64, accent[1]*0.72), 24, 1}
	selectedRow := SurfaceColors{Background: selectedBg, Text: accentTone.Text, Border: accentTone.SoftBorder}
	selection := Vec4{focus[0], focus[1], focus[2], 0.34}
	thumb := Vec4{text[0], text[1], text[2], 0.28}
	thumbHover := Vec4{text[0], text[1], text[2], 0.48}
	thumbPress := Vec4{text[0], text[1], text[2], 0.66}
	scrollBar := ScrollBarStyle{Normal: thumb, Hovered: thumbHover, Pressed: thumbPress}

	return ColorScheme{
		Surfaces: SurfaceStyles{
			Canvas:   canvas,
			Panel:    panel,
			Toolbar:  toolbar,
			Sidebar:  sidebar,
			Subtle:   subtle,
			Elevated: elevated,
		},
		Tones:      tones,
		Divider:    divider,
		MutedText:  muted,
		SubtleText: subtleText,
		Buttons: ButtonStyles{
			Default:     defaultBtn,
			Primary:     solidButton(accent),
			Destructive: solidButton(danger),
			Subtle:      subtleBtn,
			Ghost:       ghostBtn,
		},
		CheckBox:  checkStyle,
		Radio:     checkStyle,
		Switch:    switchStyle,
		Segmented: segStyle,
		Slider: SliderStyle{
			Track:                focus,
			Remainder:            neutral(22),
			Handle:               knob,
			HandleBorder:         neutralSoft(46),
			HoveredHandle:        Vec4{0, 0, 100, 1},
			HoveredHandleBorder:  focus,
			PressedHandle:        Vec4{focus[0], min(50, focus[1]*0.5), 88, 1},
			PressedHandleBorder:  focus,
			DisabledTrack:        neutral(32),
			DisabledRemainder:    neutral(17),
			DisabledHandle:       neutral(38),
			DisabledHandleBorder: neutralSoft(28),
		},
		Progress: ProgressStyle{
			Fill:  focus,
			Track: neutral(21),
		},
		TextInput: TextInputStyle{
			Background:         neutral(7.5),
			Border:             neutralSoft(22),
			HoveredBorder:      neutralSoft(32),
			Text:               text,
			Placeholder:        subtleText,
			Caret:              focus,
			Selection:          selection,
			Inset:              Vec4{0, 0, 0, 0.14},
			DisabledBackground: disabledBtn.Background,
			DisabledBorder:     disabledBtn.Border,
			DisabledText:       disabledBtn.Text,
			ReadOnlyBackground: neutral(11.5),
			ErrorBorder:        danger,
			ErrorText:          tones.Danger.Text,
			ScrollBar:          scrollBar,
		},
		Menu: MenuStyle{
			Surface:   elevated,
			Normal:    SurfaceColors{Text: text},
			Hovered:   SurfaceColors{Background: selectedBg, Text: accentTone.Text},
			Pressed:   SurfaceColors{Background: accent, Text: mark},
			Disabled:  SurfaceColors{Text: subtleText},
			Separator: divider,
		},
		ScrollBar: scrollBar,
		Table: TableStyle{
			ScrollBar:    scrollBar,
			Body:         panel,
			Header:       SurfaceColors{Background: neutral(16), Text: Vec4{text[0], text[1], 80, 1}, Border: divider},
			Selected:     selectedRow,
			Hovered:      neutral(20),
			Sorted:       selectedBg,
			Separator:    divider,
			ResizeHandle: Vec4{focus[0], focus[1], focus[2], 0.6},
		},
		List: ListStyle{
			Surface:  panel,
			Hovered:  SurfaceColors{Background: neutral(19.5), Text: text},
			Selected: selectedRow,
			Muted:    muted,
			Disabled: subtleText,
			Folder:   Vec4{40, 70, 66, 1},
			File:     Vec4{focus[0], min(70, focus[1]), 72, 1},
			Error:    Vec4{danger[0], 76, 70, 1},
		},
		Toast: ToastStyle{
			Background:     Vec4{h, sat * 0.9, 17, 0.97},
			Border:         neutralSoft(27),
			Title:          Vec4{h, 14, 96, 1},
			Body:           Vec4{h, 12, 80, 1},
			Accent:          focus,
			Track:          Vec4{0, 0, 100, 0.10},
			DismissHovered: Vec4{0, 0, 100, 0.14},
		},
		Log: LogStyle{
			ScrollBar:      scrollBar,
			Hovered:        neutral(17.5),
			CopyBackground: neutral(21),
			CopyHovered:    neutral(27),
			CopyText:       text,
			Selection:      selection,
		},
		ImageWipe: ImageWipeStyle{
			Background:    canvas.Background,
			DividerShadow: Vec4{0, 0, 0, 0.28},
			Divider:       neutral(86),
			DividerBorder: neutralSoft(34),
			Handle:        neutral(22),
			HandleBorder:  neutralSoft(52),
			Grip:          text,
			Left:          ImageWipeLeftAccent,
			Right:         ImageWipeRightAccent,
			LeftText:      Vec4{0, 0, 100, 1},
			RightText:     Vec4{0, 0, 100, 1},
		},
		Overlay: SurfaceColors{
			Background: Vec4{h, sat, 11, 0.94},
			Text:       text,
			Border:     neutralSoft(26),
		},
		Scrim:     Vec4{0, 0, 0, 0.62},
		FocusRing: focus,
	}
}
