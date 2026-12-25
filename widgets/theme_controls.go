package widgets

import . "go.hasen.dev/shirei"

// SliderStyle colors the filled track, remaining track, and handle independently.
// Track is the filled portion up to the handle; Remainder is the unfilled portion.
type SliderStyle struct {
	Track, Handle, HandleGradient, HandleBorder         Vec4
	Remainder                                           Vec4
	HoveredHandle, HoveredHandleBorder                  Vec4
	PressedHandle, PressedHandleBorder                  Vec4
	DisabledTrack, DisabledHandle, DisabledHandleBorder Vec4
	DisabledRemainder                                   Vec4
}

type ProgressStyle struct{ Fill, Track Vec4 }

// TextInputStyle supplies field, text, selection, caret, and inset paint.
// Focus is a separate renderer argument; zero colors are literal.
type TextInputStyle struct {
	Background, Border, HoveredBorder                Vec4
	Text, Placeholder, Caret, Selection, Inset       Vec4
	DisabledBackground, DisabledBorder, DisabledText Vec4
	ReadOnlyBackground                               Vec4
	ErrorBorder, ErrorText                           Vec4
	ScrollBar                                        ScrollBarStyle
}

// MenuStyle supplies the popup surface, separators, and item states.
type MenuStyle struct {
	Surface                            SurfaceColors
	Normal, Hovered, Pressed, Disabled SurfaceColors
	Separator                          Vec4
}

type ScrollBarStyle struct{ Track, Normal, Hovered, Pressed Vec4 }

type TableStyle struct {
	ScrollBar                                ScrollBarStyle
	Body, Header, Selected                   SurfaceColors
	Hovered, Sorted, Separator, ResizeHandle Vec4
}

// ListStyle supplies file and path list surfaces and semantic text colors.
type ListStyle struct {
	Surface, Hovered, Selected           SurfaceColors
	Muted, Disabled, Folder, File, Error Vec4
}

type ToastStyle struct {
	Background, Border, Title, Body, Accent, Track, DismissHovered Vec4
}

type LogStyle struct {
	ScrollBar                                                 ScrollBarStyle
	Hovered, CopyBackground, CopyHovered, CopyText, Selection Vec4
}

type ImageWipeStyle struct {
	Background, DividerShadow, Divider, DividerBorder Vec4
	Handle, HandleBorder, Grip, Left, Right           Vec4
	LeftText, RightText                               Vec4
}

// SchemeSeed configures LightSchemeFromSeed and DarkSchemeFromSeed.
// Zero semantic colors fall back to balanced defaults.
type SchemeSeed struct {
	NeutralHue float32
	NeutralSat float32
	PaperWarm  bool // warmer archival-ivory surfaces in light mode
	Accent     Vec4
	Focus      Vec4 // optional explicit FocusRing; zero derives from Accent
	Success    Vec4
	Warning    Vec4
	Danger     Vec4
}

func normalizeSeed(seed SchemeSeed, dark bool) SchemeSeed {
	seed.NeutralHue = wrapHue(seed.NeutralHue)
	seed.NeutralSat = clampPct(seed.NeutralSat)
	if seed.Accent == (Vec4{}) {
		if dark {
			seed.Accent = Vec4{217, 86, 51, 1}
		} else {
			seed.Accent = Vec4{221, 83, 52, 1}
		}
	}
	if seed.Success == (Vec4{}) {
		if dark {
			seed.Success = Vec4{150, 60, 38, 1}
		} else {
			seed.Success = Vec4{150, 64, 35, 1}
		}
	}
	if seed.Warning == (Vec4{}) {
		if dark {
			seed.Warning = Vec4{36, 86, 52, 1}
		} else {
			seed.Warning = Vec4{36, 90, 46, 1}
		}
	}
	if seed.Danger == (Vec4{}) {
		if dark {
			seed.Danger = Vec4{358, 70, 50, 1}
		} else {
			seed.Danger = Vec4{358, 74, 49, 1}
		}
	}
	if seed.Focus == (Vec4{}) {
		if dark {
			seed.Focus = Vec4{seed.Accent[0], min(92, seed.Accent[1]+8), min(70, max(58, seed.Accent[2]+14)), 1}
		} else {
			seed.Focus = Vec4{seed.Accent[0], min(90, seed.Accent[1]+4), min(58, max(44, seed.Accent[2]+3)), 1}
		}
	}
	return seed
}

func makeLightTone(solid Vec4) ToneColors {
	return ToneColors{
		Solid:      solid,
		OnSolid:    ContrastingTextColor(solid),
		SoftBg:     Vec4{solid[0], min(82, solid[1]*0.85+12), 94, 1},
		SoftBorder: Vec4{solid[0], min(68, solid[1]*0.72+8), 80, 1},
		Text:       Vec4{solid[0], min(84, solid[1]+8), min(29, solid[2]*0.66), 1},
	}
}

func makeDarkTone(solid Vec4) ToneColors {
	return ToneColors{
		Solid:      solid,
		OnSolid:    ContrastingTextColor(solid),
		SoftBg:     Vec4{solid[0], min(58, solid[1]*0.64), 22, 1},
		SoftBorder: Vec4{solid[0], min(62, solid[1]*0.70), 33, 1},
		Text:       Vec4{solid[0], min(86, solid[1]+8), 75, 1},
	}
}

// LightSchemeFromSeed derives a complete, balanced light ColorScheme from seed.
func LightSchemeFromSeed(seed SchemeSeed) ColorScheme {
	seed = normalizeSeed(seed, false)
	h, sat := seed.NeutralHue, seed.NeutralSat
	accent, focus, danger := seed.Accent, seed.Focus, seed.Danger

	canvasL := float32(97.0)
	sidebarL := float32(94.0)
	toolbarL := float32(94.5)
	subtleL := float32(92.0)
	panelBg := Vec4{h, clampPct(sat * 0.2), 100, 1}
	defaultBtnFace := Vec4{h, clampPct(max(10, sat)), 99.5, 1}
	text := Vec4{h, min(28, sat+8), 13, 1}
	muted := Vec4{h, min(16, sat*0.75), 42, 1}
	subtleText := Vec4{h, min(14, sat*0.65), 49, 1}
	if seed.PaperWarm {
		warmH := wrapHue(h + 2)
		inkH := wrapHue(h - 8)
		canvasL = 95.5
		sidebarL = 92.5
		toolbarL = 93.0
		subtleL = 90.5
		panelBg = Vec4{warmH, clampPct(sat * 1.35), 99, 1}
		defaultBtnFace = Vec4{warmH, clampPct(max(16, sat*1.2)), 99, 1}
		text = Vec4{inkH, min(26, sat), 14, 1}
		muted = Vec4{inkH, min(14, sat*0.55), 41, 1}
		subtleText = Vec4{inkH, min(12, sat*0.45), 48, 1}
	}

	border := Vec4{h, sat * 0.85, 84, 1}
	panelBorder := Vec4{h, sat * 0.85, 86, 1}
	divider := Vec4{h, sat * 0.75, 89, 1}
	controlBorder := Vec4{h, sat * 0.85, 74, 1}

	surf := func(bg, bdr Vec4) SurfaceColors {
		return SurfaceColors{Background: bg, Text: text, Border: bdr}
	}
	canvas := surf(Vec4{h, sat, canvasL, 1}, border)
	panel := surf(panelBg, panelBorder)
	sidebar := surf(Vec4{h, sat, sidebarL, 1}, panelBorder)
	toolbar := surf(Vec4{h, sat, toolbarL, 1}, border)
	subtle := surf(Vec4{h, sat * 0.95, subtleL, 1}, border)
	elevated := surf(panelBg, Vec4{h, sat * 0.85, 83, 1})

	disabledBtn := ButtonPaint{
		Background: Vec4{h, sat * 0.6, 93, 1},
		Text:       Vec4{h, sat * 0.4, 56, 1},
		Border:     Vec4{h, sat * 0.6, 85, 1},
		Elevation:  Vec4{h, sat * 0.6, 90, 1},
	}

	solidButton := func(face Vec4) ButtonStyle {
		fg := ContrastingTextColor(face)
		edge := Vec4{0, 0, 0, 0.14}
		paint := ButtonPaint{
			Background: face,
			Text:       fg,
			Border:     edge,
			Elevation:  Vec4{face[0], face[1], max(0, face[2]-12), face[3]},
		}
		st := ButtonStyle{Normal: paint, Hovered: paint, Pressed: paint, Disabled: disabledBtn}
		st.Hovered.Background[2] = min(100, face[2]+6)
		st.Pressed.Background[2] = max(0, face[2]-10)
		st.Pressed.Border = Vec4{0, 0, 0, 0.26}
		st.Hovered.Text = ContrastingTextColor(st.Hovered.Background)
		st.Pressed.Text = ContrastingTextColor(st.Pressed.Background)
		return st
	}

	defaultPaint := ButtonPaint{
		Background: defaultBtnFace,
		Text:       text,
		Border:     Vec4{h, sat * 0.9, 80, 1},
		Elevation:  Vec4{h, sat * 0.9, 76, 1},
	}
	defaultBtn := ButtonStyle{Normal: defaultPaint, Hovered: defaultPaint, Pressed: defaultPaint, Disabled: disabledBtn}
	defaultBtn.Hovered.Background = Vec4{h, sat * 0.85, 94, 1}
	defaultBtn.Hovered.Border = Vec4{h, sat * 0.95, 68, 1}
	defaultBtn.Pressed.Background = Vec4{h, sat * 0.95, 87, 1}
	defaultBtn.Pressed.Border = Vec4{h, sat, 58, 1}

	// Translucent wash so Subtle buttons blend cleanly over panels, toolbars, and tinted callouts.
	subtleInk := Vec4{text[0], text[1], 20, 1}
	subtleBtn := ButtonStyle{
		Normal: ButtonPaint{
			Background: Vec4{subtleInk[0], subtleInk[1], subtleInk[2], 0.055},
			Text:       text,
			Border:     Vec4{subtleInk[0], subtleInk[1], subtleInk[2], 0.13},
		},
		Hovered: ButtonPaint{
			Background: Vec4{subtleInk[0], subtleInk[1], subtleInk[2], 0.13},
			Text:       text,
			Border:     Vec4{subtleInk[0], subtleInk[1], subtleInk[2], 0.22},
		},
		Pressed: ButtonPaint{
			Background: Vec4{subtleInk[0], subtleInk[1], subtleInk[2], 0.22},
			Text:       text,
			Border:     Vec4{subtleInk[0], subtleInk[1], subtleInk[2], 0.30},
		},
		Disabled: disabledBtn,
	}

	ghostBtn := ButtonStyle{
		Normal:   ButtonPaint{Text: muted},
		Hovered:  ButtonPaint{Background: Vec4{subtleInk[0], subtleInk[1], subtleInk[2], 0.08}, Text: text},
		Pressed:  ButtonPaint{Background: Vec4{subtleInk[0], subtleInk[1], subtleInk[2], 0.18}, Text: text},
		Disabled: ButtonPaint{Text: Vec4{muted[0], muted[1], muted[2], 0.45}},
	}

	mark := ContrastingTextColor(accent)
	checkUnselected := SelectionPaint{Background: panelBg, Border: controlBorder, Indicator: mark}
	checkSelected := SelectionPaint{Background: accent, Border: accent, Indicator: mark}
	checkStyle := SelectionStyle{
		Unselected: SelectionStateStyle{
			Normal:   checkUnselected,
			Hovered:  SelectionPaint{Background: Vec4{accent[0], min(42, accent[1]*0.42), 94, 1}, Border: Vec4{h, sat, 56, 1}, Indicator: mark},
			Pressed:  SelectionPaint{Background: Vec4{accent[0], min(50, accent[1]*0.50), 87, 1}, Border: accent, Indicator: mark},
			Disabled: SelectionPaint{Background: Vec4{h, sat * 0.5, 94, 1}, Border: Vec4{h, sat * 0.5, 84, 1}, Indicator: disabledBtn.Text},
		},
		Selected: SelectionStateStyle{
			Normal:   checkSelected,
			Hovered:  SelectionPaint{Background: Vec4{accent[0], accent[1], min(100, accent[2]+6), 1}, Border: Vec4{accent[0], accent[1], min(100, accent[2]+6), 1}, Indicator: mark},
			Pressed:  SelectionPaint{Background: Vec4{accent[0], accent[1], max(0, accent[2]-9), 1}, Border: Vec4{accent[0], accent[1], max(0, accent[2]-14), 1}, Indicator: mark},
			Disabled: SelectionPaint{Background: Vec4{h, sat * 0.4, 78, 1}, Border: Vec4{h, sat * 0.4, 74, 1}, Indicator: Vec4{0, 0, 100, 0.9}},
		},
	}

	switchOff := SelectionPaint{Background: Vec4{h, sat * 0.8, 84, 1}, Border: Vec4{h, sat * 0.8, 77, 1}, Indicator: Vec4{0, 0, 100, 1}}
	switchOn := SelectionPaint{Background: accent, Border: accent, Indicator: Vec4{0, 0, 100, 1}}
	switchStyle := SelectionStyle{
		Unselected: SelectionStateStyle{
			Normal:   switchOff,
			Hovered:  SelectionPaint{Background: Vec4{h, sat * 0.85, 77, 1}, Border: Vec4{h, sat * 0.85, 68, 1}, Indicator: Vec4{0, 0, 100, 1}},
			Pressed:  SelectionPaint{Background: Vec4{h, sat * 0.9, 69, 1}, Border: Vec4{h, sat * 0.9, 60, 1}, Indicator: Vec4{0, 0, 100, 1}},
			Disabled: SelectionPaint{Background: Vec4{h, sat * 0.5, 90, 1}, Border: Vec4{h, sat * 0.5, 84, 1}, Indicator: Vec4{0, 0, 98, 0.85}},
		},
		Selected: SelectionStateStyle{
			Normal:   switchOn,
			Hovered:  SelectionPaint{Background: Vec4{accent[0], accent[1], min(100, accent[2]+6), 1}, Border: Vec4{accent[0], accent[1], min(100, accent[2]+6), 1}, Indicator: Vec4{0, 0, 100, 1}},
			Pressed:  SelectionPaint{Background: Vec4{accent[0], accent[1], max(0, accent[2]-9), 1}, Border: Vec4{accent[0], accent[1], max(0, accent[2]-14), 1}, Indicator: Vec4{0, 0, 100, 1}},
			Disabled: SelectionPaint{Background: Vec4{h, sat * 0.4, 78, 1}, Border: Vec4{h, sat * 0.4, 74, 1}, Indicator: Vec4{0, 0, 98, 0.9}},
		},
	}

	segTray := Vec4{h, sat, max(0, subtleL-0.5), 1}
	segEmpty := SelectionPaint{Background: segTray, Border: Vec4{h, sat * 0.85, 84, 1}, Indicator: muted}
	segSelected := SelectionPaint{
		Background: panelBg,
		Border:     Vec4{h, sat * 0.85, 83, 1},
		Indicator:  text,
		Shadow:     Shadow{Offset: Vec2{0, 1}, Blur: 2, Alpha: 0.10},
	}
	segStyle := SelectionStyle{
		Unselected: SelectionStateStyle{
			Normal:   segEmpty,
			Hovered:  SelectionPaint{Background: Vec4{h, sat, max(0, subtleL-5), 1}, Border: segEmpty.Border, Indicator: text},
			Pressed:  SelectionPaint{Background: Vec4{h, sat, max(0, subtleL-11), 1}, Border: segEmpty.Border, Indicator: text},
			Disabled: SelectionPaint{Background: segTray, Border: segEmpty.Border, Indicator: disabledBtn.Text},
		},
		Selected: SelectionStateStyle{
			Normal:   segSelected,
			Hovered:  SelectionPaint{Background: Vec4{h, sat * 0.45, 96, 1}, Border: segSelected.Border, Indicator: text, Shadow: segSelected.Shadow},
			Pressed:  SelectionPaint{Background: Vec4{h, sat * 0.65, 90, 1}, Border: Vec4{h, sat * 0.9, 75, 1}, Indicator: text, Shadow: segSelected.Shadow},
			Disabled: SelectionPaint{Background: Vec4{h, sat * 0.4, 96, 1}, Border: Vec4{h, sat * 0.5, 86, 1}, Indicator: disabledBtn.Text},
		},
	}

	accentTone := makeLightTone(accent)
	tones := ToneStyles{
		Neutral: ToneColors{
			Solid:      Vec4{h, sat, 40, 1},
			OnSolid:    Vec4{0, 0, 100, 1},
			SoftBg:     subtle.Background,
			SoftBorder: border,
			Text:       muted,
		},
		Accent:  accentTone,
		Success: makeLightTone(seed.Success),
		Warning: makeLightTone(seed.Warning),
		Danger:  makeLightTone(danger),
	}

	selectedRow := SurfaceColors{Background: accentTone.SoftBg, Text: accentTone.Text, Border: accentTone.SoftBorder}
	selection := Vec4{accent[0], accent[1], accent[2], 0.24}
	thumb := Vec4{text[0], text[1], text[2], 0.28}
	thumbHover := Vec4{text[0], text[1], text[2], 0.46}
	thumbPress := Vec4{text[0], text[1], text[2], 0.62}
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
			Track:                accent,
			Remainder:            Vec4{h, sat * 0.85, 85, 1},
			Handle:               Vec4{0, 0, 100, 1},
			HandleBorder:         Vec4{h, sat * 0.85, 72, 1},
			HoveredHandle:        Vec4{0, 0, 100, 1},
			HoveredHandleBorder:  accent,
			PressedHandle:        Vec4{accent[0], min(60, accent[1]*0.55), 94, 1},
			PressedHandleBorder:  accent,
			DisabledTrack:        Vec4{h, sat * 0.4, 74, 1},
			DisabledRemainder:    Vec4{h, sat * 0.5, 89, 1},
			DisabledHandle:       Vec4{h, sat * 0.3, 95, 1},
			DisabledHandleBorder: Vec4{h, sat * 0.5, 82, 1},
		},
		Progress: ProgressStyle{
			Fill:  accent,
			Track: Vec4{h, sat * 0.85, 87, 1},
		},
		TextInput: TextInputStyle{
			Background:         panelBg,
			Border:             Vec4{h, sat * 0.9, 80, 1},
			HoveredBorder:      Vec4{h, sat, 66, 1},
			Text:               text,
			Placeholder:        subtleText,
			Caret:              accent,
			Selection:          selection,
			Inset:              Vec4{0, 0, 0, 0.015},
			DisabledBackground: disabledBtn.Background,
			DisabledBorder:     disabledBtn.Border,
			DisabledText:       disabledBtn.Text,
			ReadOnlyBackground: Vec4{h, sat * 0.65, 95.5, 1},
			ErrorBorder:        danger,
			ErrorText:          tones.Danger.Text,
			ScrollBar:          scrollBar,
		},
		Menu: MenuStyle{
			Surface:   elevated,
			Normal:    SurfaceColors{Text: text},
			Hovered:   SurfaceColors{Background: accentTone.SoftBg, Text: accentTone.Text},
			Pressed:   SurfaceColors{Background: accent, Text: mark},
			Disabled:  SurfaceColors{Text: subtleText},
			Separator: divider,
		},
		ScrollBar: scrollBar,
		Table: TableStyle{
			ScrollBar:    scrollBar,
			Body:         panel,
			Header:       SurfaceColors{Background: sidebar.Background, Text: Vec4{text[0], text[1], 24, 1}, Border: divider},
			Selected:     selectedRow,
			Hovered:      Vec4{h, sat * 0.95, max(0, sidebarL-6), 1},
			Sorted:       Vec4{accent[0], min(76, accent[1]*0.78+10), max(0, sidebarL-6.5), 1},
			Separator:    divider,
			ResizeHandle: Vec4{accent[0], accent[1], accent[2], 0.55},
		},
		List: ListStyle{
			Surface:  panel,
			Hovered:  SurfaceColors{Background: Vec4{h, sat * 0.95, max(0, sidebarL-5), 1}, Text: text},
			Selected: selectedRow,
			Muted:    muted,
			Disabled: subtleText,
			Folder:   Vec4{38, 72, 42, 1},
			File:     Vec4{accent[0], min(65, accent[1]), 42, 1},
			Error:    danger,
		},
		Toast: ToastStyle{
			Background:     Vec4{h, min(24, sat+4), 15, 0.96},
			Border:         Vec4{h, min(20, sat+2), 26, 1},
			Title:          Vec4{h, 14, 97, 1},
			Body:           Vec4{h, 12, 82, 1},
			Accent:          Vec4{accent[0], min(90, accent[1]+6), min(68, accent[2]+12), 1},
			Track:          Vec4{0, 0, 100, 0.12},
			DismissHovered: Vec4{0, 0, 100, 0.14},
		},
		Log: LogStyle{
			ScrollBar:      scrollBar,
			Hovered:        sidebar.Background,
			CopyBackground: subtle.Background,
			CopyHovered:    Vec4{h, sat, max(0, subtleL-5), 1},
			CopyText:       text,
			Selection:      selection,
		},
		ImageWipe: ImageWipeStyle{
			Background:    canvas.Background,
			DividerShadow: Vec4{0, 0, 0, 0.10},
			Divider:       panelBg,
			DividerBorder: border,
			Handle:        panelBg,
			HandleBorder:  controlBorder,
			Grip:          text,
			Left:          ImageWipeLeftAccent,
			Right:         ImageWipeRightAccent,
			LeftText:      Vec4{0, 0, 100, 1},
			RightText:     Vec4{0, 0, 100, 1},
		},
		Overlay: SurfaceColors{
			Background: Vec4{h, min(22, sat+4), 14, 0.92},
			Text:       Vec4{h, 14, 95, 1},
			Border:     Vec4{h, 18, 26, 1},
		},
		Scrim:     Vec4{h, min(24, sat+4), 10, 0.42},
		FocusRing: focus,
	}
}

// ModalStyleForScheme resolves core modal paint from an explicit widget scheme.
func ModalStyleForScheme(s ColorScheme) ModalStyle {
	surf := s.Surfaces.Elevated
	if surf == (SurfaceColors{}) {
		surf = s.Surfaces.Panel
	}
	return ModalStyle{
		Background: surf.Background,
		Text:       surf.Text,
		Border:     surf.Border,
		Scrim:      s.Scrim,
	}
}

func init() { DefaultModalStyle = func() ModalStyle { return ModalStyleForScheme(CurrentColorScheme) } }
