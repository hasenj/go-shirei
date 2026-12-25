package widgets

import (
	"math"

	. "go.hasen.dev/shirei"
)

// Accent presets are HSLA colors for per-widget overrides and scheme data.
var (
	AccentLightSteel = Vec4{218, 22, 92, 1}
	AccentNylon      = Vec4{220, 80, 95, 0.5}

	AccentBlue      = Vec4{221, 83, 52, 1}
	AccentSlateBlue = Vec4{215, 28, 46, 1}
	AccentMeadow    = Vec4{150, 60, 35, 1}
	AccentSunshine  = Vec4{42, 90, 56, 1}
	AccentRed       = Vec4{358, 74, 49, 1}
	AccentPlastic   = Vec4{196, 24, 84, 0.92}
	AccentViolet    = Vec4{258, 76, 55, 1}
	AccentTeal      = Vec4{192, 78, 36, 1}
	AccentClay      = Vec4{15, 70, 45, 1}
)

// DefaultAccent is an accent preset for explicit overrides.
// Deprecated: set widget colors through CurrentColorScheme.
var DefaultAccent = AccentBlue

// ButtonPaint holds the HSLA paint for one interaction state. Gradient is an
// HSLA delta from Background at the top of the face to its bottom. Elevation
// paints the lip beneath the face. Zero colors are valid, including transparency.
type ButtonPaint struct {
	Background Vec4
	Gradient   Vec4
	Text       Vec4
	Border     Vec4
	Elevation  Vec4
}

// ButtonStyle supplies a complete set of interaction-state paints.
// The renderer takes a separate focus color; themed callers supply ColorScheme.FocusRing.
type ButtonStyle struct {
	Normal   ButtonPaint
	Hovered  ButtonPaint
	Pressed  ButtonPaint
	Disabled ButtonPaint
}

// ButtonStyles maps semantic roles to paint independently of button geometry.
type ButtonStyles struct {
	Default     ButtonStyle
	Primary     ButtonStyle
	Destructive ButtonStyle
	Subtle      ButtonStyle
	Ghost       ButtonStyle
}

// SelectionPaint holds HSLA colors for a selection control's face and indicator.
// Gradient is a background delta. Indicator colors the checkmark or other mark;
// the label inherits its container's text style. Zero colors are transparent.
type SelectionPaint struct {
	Background        Vec4
	Gradient          Vec4
	Border            Vec4
	Indicator         Vec4
	IndicatorGradient Vec4
	// Shadow supplies segmented-cell depth; dimensions use design units.
	Shadow Shadow
}

// SelectionStateStyle supplies interaction paint for one selection state.
type SelectionStateStyle struct {
	Normal   SelectionPaint
	Hovered  SelectionPaint
	Pressed  SelectionPaint
	Disabled SelectionPaint
}

// SelectionStyle separates the bound selection value from interaction state.
// Focus is supplied separately to the renderer.
type SelectionStyle struct {
	Unselected SelectionStateStyle
	Selected   SelectionStateStyle
}

// SurfaceRole describes the purpose of an application container.
type SurfaceRole uint8

const (
	SurfaceCanvas SurfaceRole = iota
	SurfacePanel
	SurfaceToolbar
	SurfaceSidebar
	SurfaceSubtle
	SurfaceElevated
)

// SurfaceColors pairs a surface's HSLA background with its text and border.
// Zero colors are valid transparent values.
type SurfaceColors struct {
	Background Vec4
	Text       Vec4
	Border     Vec4
}

type SurfaceStyles struct {
	Canvas   SurfaceColors
	Panel    SurfaceColors
	Toolbar  SurfaceColors
	Sidebar  SurfaceColors
	Subtle   SurfaceColors
	Elevated SurfaceColors
}

// ToneRole identifies a semantic status or callout tone.
type ToneRole uint8

const (
	ToneNeutral ToneRole = iota
	ToneAccent
	ToneSuccess
	ToneWarning
	ToneDanger
)

// ToneColors pairs a solid semantic accent with a soft tinted surface, border, and readable ink.
type ToneColors struct {
	Solid      Vec4
	OnSolid    Vec4
	SoftBg     Vec4
	SoftBorder Vec4
	Text       Vec4
}

type ToneStyles struct {
	Neutral ToneColors
	Accent  ToneColors
	Success ToneColors
	Warning ToneColors
	Danger  ToneColors
}

// ColorScheme contains application surfaces, semantic tones, widget styles, and the focus color.
// Start from a preset and edit complete values; zero fields do not inherit.
type ColorScheme struct {
	Surfaces   SurfaceStyles
	Tones      ToneStyles
	Divider    Vec4
	MutedText  Vec4
	SubtleText Vec4
	Buttons    ButtonStyles
	Radio      SelectionStyle
	Switch     SelectionStyle
	Segmented  SelectionStyle
	Slider     SliderStyle
	Progress   ProgressStyle
	TextInput  TextInputStyle
	Menu       MenuStyle
	ScrollBar  ScrollBarStyle
	Table      TableStyle
	List       ListStyle
	Toast      ToastStyle
	Log        LogStyle
	ImageWipe  ImageWipeStyle
	Overlay    SurfaceColors
	Scrim      Vec4
	CheckBox   SelectionStyle
	FocusRing  Vec4
}

// CurrentColorScheme is the active application-wide scheme. Assign on the UI
// thread before building widgets. RequestNextFrame after changes made outside
// a frame callback. Widgets read the scheme on every build, including popups.
var CurrentColorScheme = preferredLightColorScheme

var (
	preferredLightColorScheme = LightColorScheme()
	preferredDarkColorScheme  = DarkColorScheme()
	darkMode                  bool
)

// SetLightColorScheme stores the preferred light scheme, initially LightColorScheme().
// If light mode is active, it also applies the scheme and requests a frame when
// the effective colors change. Call on the UI thread or under the frame lock.
func SetLightColorScheme(scheme ColorScheme) {
	preferredLightColorScheme = scheme
	if !darkMode {
		SetDarkMode(false)
	}
}

// SetDarkColorScheme stores the preferred dark scheme, initially DarkColorScheme().
// If dark mode is active, it also applies the scheme and requests a frame when
// the effective colors change. Call on the UI thread or under the frame lock.
func SetDarkColorScheme(scheme ColorScheme) {
	preferredDarkColorScheme = scheme
	if darkMode {
		SetDarkMode(true)
	}
}

// SetDarkMode selects the preferred light or dark scheme immediately. Light is
// initially active. Repeating the call with unchanged colors requests no frame.
// Call before building the UI, on the UI thread or under the frame lock.
// Applications can pass darkmode.OSDarkMode() to follow the system preference.
// A direct CurrentColorScheme assignment is replaced by the selected preference.
func SetDarkMode(dark bool) {
	darkMode = dark
	scheme := preferredLightColorScheme
	if dark {
		scheme = preferredDarkColorScheme
	}
	if CurrentColorScheme != scheme {
		CurrentColorScheme = scheme
		RequestNextFrame()
	}
}

// SurfaceFor resolves the active scheme's SurfaceColors for role.
func SurfaceFor(role SurfaceRole) SurfaceColors {
	s := CurrentColorScheme.Surfaces
	switch role {
	case SurfacePanel:
		return s.Panel
	case SurfaceToolbar:
		return s.Toolbar
	case SurfaceSidebar:
		if s.Sidebar != (SurfaceColors{}) {
			return s.Sidebar
		}
		return s.Canvas
	case SurfaceSubtle:
		if s.Subtle != (SurfaceColors{}) {
			return s.Subtle
		}
		return s.Canvas
	case SurfaceElevated:
		if s.Elevated != (SurfaceColors{}) {
			return s.Elevated
		}
		return s.Panel
	default:
		return s.Canvas
	}
}

// UseSurface applies the active scheme's background, text, and border colors.
// Use it in Attrs or in ModAttrs before adding children. Text inherits through
// plain nested containers. Fonts, border width, and layout stay caller-controlled.
// The scheme is read when the setter runs, so a retained setter follows changes.
func UseSurface(role SurfaceRole) AttrsFn {
	return func(a *AttrSet) {
		colors := SurfaceFor(role)
		a.Background = colors.Background
		a.BorderColor = colors.Border
		AmendTextStyle(TextColorVec(colors.Text))(a)
	}
}

// ToneFor resolves the active scheme's ToneColors for role.
func ToneFor(role ToneRole) ToneColors {
	t := CurrentColorScheme.Tones
	switch role {
	case ToneAccent:
		return t.Accent
	case ToneSuccess:
		return t.Success
	case ToneWarning:
		return t.Warning
	case ToneDanger:
		return t.Danger
	default:
		return t.Neutral
	}
}

// UseTone applies a semantic tone's soft background, soft border, and readable ink
// to a container — ideal for status pills, callout banners, and diff rows.
func UseTone(role ToneRole) AttrsFn {
	return func(a *AttrSet) {
		t := ToneFor(role)
		a.Background = t.SoftBg
		a.BorderColor = t.SoftBorder
		AmendTextStyle(TextColorVec(t.Text))(a)
	}
}

// UseSolidTone applies a semantic tone's solid fill, border, and contrasting foreground.
func UseSolidTone(role ToneRole) AttrsFn {
	return func(a *AttrSet) {
		t := ToneFor(role)
		a.Background = t.Solid
		a.BorderColor = t.Solid
		AmendTextStyle(TextColorVec(t.OnSolid))(a)
	}
}

// MutedText sets the text color to CurrentColorScheme.MutedText.
// Pass directly to Label("...", MutedText) or AmendTextStyle(MutedText).
func MutedText(s *TextStyleAttrs) {
	s.TextColor = CurrentColorScheme.MutedText
}

// SubtleText sets the text color to CurrentColorScheme.SubtleText.
// Pass directly to Label("...", SubtleText) or AmendTextStyle(SubtleText).
func SubtleText(s *TextStyleAttrs) {
	s.TextColor = CurrentColorScheme.SubtleText
}

// ToneText returns a TextStyleFn that colors text with the semantic tone's readable ink.
func ToneText(role ToneRole) TextStyleFn {
	return func(s *TextStyleAttrs) {
		s.TextColor = ToneFor(role).Text
	}
}

// HDivider draws a 1-point horizontal hairline using CurrentColorScheme.Divider.
func HDivider() {
	Element(Attrs(Expand, FixHeight(1), BackgroundVec(CurrentColorScheme.Divider)))
}

// VDivider draws a 1-point vertical hairline using CurrentColorScheme.Divider.
func VDivider() {
	Element(Attrs(Expand, FixWidth(1), BackgroundVec(CurrentColorScheme.Divider)))
}

// LightColorScheme returns a crisp cool-slate light scheme with cobalt-indigo primary actions.
func LightColorScheme() ColorScheme {
	return LightSchemeFromSeed(SchemeSeed{
		NeutralHue: 220,
		NeutralSat: 18,
		Accent:     Vec4{221, 83, 52, 1},
		Success:    Vec4{150, 64, 35, 1},
		Warning:    Vec4{36, 90, 46, 1},
		Danger:     Vec4{358, 74, 49, 1},
	})
}

// WarmColorScheme returns a warm archival-paper scheme with botanical spruce primary actions.
func WarmColorScheme() ColorScheme {
	return LightSchemeFromSeed(SchemeSeed{
		NeutralHue: 38,
		NeutralSat: 26,
		PaperWarm:  true,
		Accent:     Vec4{168, 58, 31, 1},
		Success:    Vec4{142, 62, 34, 1},
		Warning:    Vec4{34, 86, 45, 1},
		Danger:     Vec4{10, 68, 46, 1},
	})
}

// SelectionStyleWithAccent tints selected fills and all borders. Selected fills
// preserve their lightness offsets and get contrasting indicator colors.
// Unselected fills and all gradients remain as supplied by the style.
func SelectionStyleWithAccent(style SelectionStyle, accent Vec4) SelectionStyle {
	normalLight := style.Selected.Normal.Background[2]
	for _, paint := range []*SelectionPaint{&style.Selected.Normal, &style.Selected.Hovered, &style.Selected.Pressed} {
		paint.Background = Vec4{accent[0], accent[1], accent[2] + paint.Background[2] - normalLight, accent[3]}
		ClampColorVec(&paint.Background)
		paint.Border = accent
		paint.Indicator = ContrastingTextColor(paint.Background)
	}
	for _, paint := range []*SelectionPaint{&style.Unselected.Normal, &style.Unselected.Hovered, &style.Unselected.Pressed} {
		paint.Border = accent
	}
	return style
}

// ButtonStyleWithAccent tints the enabled faces and elevation of style.
// For Ghost buttons (transparent normal background), it tints the foreground to
// accent and applies soft translucent accent washes on hover and press.
// For filled buttons, the accent becomes the normal face color, enabled states
// adapt their lightness, opaque neutral borders harmonize with the accent, and
// foregrounds are derived via ContrastingTextColor. Disabled paint is unchanged.
func ButtonStyleWithAccent(style ButtonStyle, accent Vec4) ButtonStyle {
	if style.Normal.Background[3] == 0 {
		fg := accent
		fg[3] = 1
		hoverBg := Vec4{accent[0], accent[1], accent[2], 0.12 * accent[3]}
		pressBg := Vec4{accent[0], accent[1], accent[2], 0.20 * accent[3]}
		style.Normal.Text = fg
		style.Hovered.Text = fg
		style.Hovered.Background = hoverBg
		style.Hovered.Elevation = hoverBg
		style.Pressed.Text = fg
		style.Pressed.Background = pressBg
		style.Pressed.Elevation = pressBg
		return style
	}
	normalLight := style.Normal.Background[2]
	hoverDelta := style.Hovered.Background[2] - normalLight
	pressDelta := style.Pressed.Background[2] - normalLight
	// Very bright accents (e.g. LightSteel L=92) darken slightly on hover rather than blowing out to white.
	if accent[2] > 84 && hoverDelta > 0 {
		hoverDelta = -4
		pressDelta = -10
	}
	deltas := [3]float32{0, hoverDelta, pressDelta}
	paints := [3]*ButtonPaint{&style.Normal, &style.Hovered, &style.Pressed}
	for i, paint := range paints {
		light := accent[2] + deltas[i]
		elevation := accent[2] + paint.Elevation[2] - normalLight
		paint.Background = Vec4{accent[0], accent[1], light, accent[3]}
		paint.Elevation = Vec4{accent[0], accent[1], elevation, accent[3]}
		ClampColorVec(&paint.Background)
		ClampColorVec(&paint.Elevation)
		if paint.Border[3] >= 0.99 {
			bdrL := max(0, min(88, paint.Background[2]-14))
			paint.Border = Vec4{accent[0], min(60, accent[1]), bdrL, accent[3]}
		}
		paint.Text = ContrastingTextColor(paint.Background)
	}
	return style
}

func wrapHue(h float32) float32 {
	m := float32(math.Mod(float64(h), 360))
	if m < 0 {
		m += 360
	}
	return m
}

func clampPct(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

// DefaultBackground is an off-white preset for explicit surface overrides.
// Deprecated: set surface colors through CurrentColorScheme.
var DefaultBackground = Vec4{220, 20, 97, 1}

// AccentOrFallback returns a default fallback when the accent is the zero value.
func AccentOrFallback(accent Vec4, fallback Vec4) Vec4 {
	if accent == (Vec4{}) {
		return fallback
	}
	return accent
}

// hslaLuminance returns the WCAG 2.0 relative luminance [0, 1] of an HSLA color.
func hslaLuminance(c Vec4) float64 {
	h := wrapHue(c[0]) / 360
	s := clampPct(c[1]) / 100
	l := clampPct(c[2]) / 100
	r, g, b := FloatHSLToRGB(h, s, l)
	linear := func(v f32) float64 {
		fv := float64(v)
		if fv <= 0.03928 {
			return fv / 12.92
		}
		return math.Pow((fv+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(r) + 0.7152*linear(g) + 0.0722*linear(b)
}

// hslaContrastRatio returns the WCAG contrast ratio [1, 21] between two HSLA colors.
func hslaContrastRatio(a, b Vec4) float64 {
	la := hslaLuminance(a)
	lb := hslaLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func shiftLightness(c Vec4, delta f32) Vec4 {
	c[2] = clampPct(c[2] + delta)
	return c
}

// compositeOverHSLA alpha-composites fg over bg in sRGB and converts back to HSLA.
func compositeOverHSLA(bg, fg Vec4) Vec4 {
	if fg[3] <= 0 {
		return bg
	}
	if fg[3] >= 0.99 || bg[3] <= 0 {
		return fg
	}
	br, bgc, bb := FloatHSLToRGB(wrapHue(bg[0])/360, clampPct(bg[1])/100, clampPct(bg[2])/100)
	fr, fgc, fb := FloatHSLToRGB(wrapHue(fg[0])/360, clampPct(fg[1])/100, clampPct(fg[2])/100)
	a := fg[3]
	r := br*(1-a) + fr*a
	g := bgc*(1-a) + fgc*a
	b := bb*(1-a) + fb*a

	maxC := max(r, max(g, b))
	minC := min(r, min(g, b))
	l := (maxC + minC) * 0.5
	var h, s f32
	if d := maxC - minC; d > 1e-6 {
		if l < 0.5 {
			s = d / (maxC + minC)
		} else {
			s = d / (2 - maxC - minC)
		}
		switch maxC {
		case r:
			h = 60 * float32(math.Mod(float64((g-b)/d), 6))
		case g:
			h = 60 * ((b-r)/d + 2)
		default:
			h = 60 * ((r-g)/d + 4)
		}
		h = wrapHue(h)
	} else {
		h = bg[0]
	}
	outA := bg[3] + a*(1-bg[3])
	out := Vec4{h, clampPct(s * 100), clampPct(l * 100), min(1, outA)}
	ClampColorVec(&out)
	return out
}

// pressedFillFromHover derives a crisp pressed background from a control's base,
// hover, and ink colors without reading CurrentColorScheme or branching on dark mode.
func pressedFillFromHover(base, hovered, ink Vec4) Vec4 {
	if hovered[3] > 0 && hovered[3] < 0.99 {
		out := hovered
		out[3] = min(1, max(hovered[3]*1.9, hovered[3]+0.08))
		return out
	}
	if hovered[3] > 0 {
		ov := ink
		if ov[3] <= 0 {
			ov = ContrastingTextColor(hovered)
		}
		ov[3] = 0.14
		return compositeOverHSLA(hovered, ov)
	}
	if base[3] > 0 {
		ov := ink
		if ov[3] <= 0 {
			ov = ContrastingTextColor(base)
		}
		ov[3] = 0.18
		return compositeOverHSLA(base, ov)
	}
	ov := ink
	if ov[3] <= 0 {
		ov = Vec4{0, 0, 50, 1}
	}
	ov[3] = 0.18
	return ov
}

// compositeStateOverlay layers a hover or pressed state paint over a base surface
// (such as a selected pill or tab) while keeping the base's tint recognizable.
func compositeStateOverlay(base, overlay Vec4, scale f32) Vec4 {
	if overlay[3] <= 0 {
		return base
	}
	if overlay[3] < 0.99 {
		o := overlay
		o[3] = min(1, o[3]*scale)
		return compositeOverHSLA(base, o)
	}
	if overlay != base {
		return blendHSLA(base, overlay, min(1, 0.45*scale))
	}
	ink := ContrastingTextColor(base)
	ink[3] = min(1, 0.12*scale)
	return compositeOverHSLA(base, ink)
}
