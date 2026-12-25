package widgets

import (
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"

	"go.hasen.dev/generic"
	. "go.hasen.dev/shirei"
)

// ColorPadState is one frame's interaction snapshot from ProcessColorPad.
type ColorPadState struct {
	Hovered      bool
	Active       bool
	Disabled     bool
	HasFocus     bool
	FocusVisible bool
	Changed      bool
	X            f32 // normalized [0, 1] left-to-right
	Y            f32 // normalized [0, 1] top-to-bottom
	Local        Vec2
}

// ProcessColorPad runs 2D pointer, touch, and keyboard interaction on the
// current container, mapping local coordinates to normalized (x, y) in [0, 1].
// Strictly child-free so callers can ModAttrs and paint custom pads/markers.
func ProcessColorPad(x, y *f32, disabled bool) ColorPadState {
	var st ColorPadState
	st.Disabled = disabled
	ProcessAccessAction(AccessFocus, disabled)
	st.Hovered = IsHovered()
	rect := GetScreenRect()
	st.Local = Vec2Sub(GetInputState().MousePoint, rect.Origin)
	if disabled {
		ModAttrs(func(a *AttrSet) { a.Focusable = false }, DefaultCursor(CursorDefault))
	} else {
		ModAttrs(Focusable, DefaultCursor(CursorCrosshair))
		FocusOnClick()
	}
	st.HasFocus = HasFocus()
	st.FocusVisible = HasVisibleFocus()

	if x == nil || y == nil {
		return st
	}
	generic.Clamp(f32(0), x, f32(1))
	generic.Clamp(f32(0), y, f32(1))
	st.X, st.Y = *x, *y

	size := GetResolvedSize()
	if size[0] < 1 {
		size[0] = rect.Size[0]
	}
	if size[1] < 1 {
		size[1] = rect.Size[1]
	}

	type padTouch struct {
		id uint32
	}
	tp := Use[padTouch]("colorpad-touch")

	if !disabled {
		var applyPointer bool
		if tp.id != 0 {
			if ti, ok := TouchById(tp.id); ok {
				st.Local = Vec2Sub(ti.Pos, rect.Origin)
				st.Active = true
				applyPointer = true
			} else {
				tp.id = 0
			}
		}
		if tp.id == 0 && IsTouched() {
			if ids := TouchingIds(nil); len(ids) > 0 {
				if ti, ok := TouchById(ids[0]); ok {
					tp.id = ids[0]
					st.Local = Vec2Sub(ti.Pos, rect.Origin)
					st.Active = true
					applyPointer = true
				}
			}
		}

		if tp.id == 0 && !GetInputState().MouseFromTouch {
			var clicked bool
			if GetInputState().MouseButton == MousePrimary || IsActive() {
				clicked = PressAction()
			}
			if IsActive() || clicked {
				st.Local = Vec2Sub(GetInputState().MousePoint, rect.Origin)
				st.Active = IsActive()
				applyPointer = true
			}
		}

		if applyPointer && size[0] > 0 && size[1] > 0 {
			nx := st.Local[0] / size[0]
			ny := st.Local[1] / size[1]
			generic.Clamp(f32(0), &nx, f32(1))
			generic.Clamp(f32(0), &ny, f32(1))
			if nx != *x || ny != *y {
				*x = nx
				*y = ny
				st.Changed = true
			}
		} else if st.HasFocus {
			fi := GetFrameInput()
			mods := GetInputState().Modifiers
			if mods&^ModShift == 0 {
				step := f32(0.02)
				if mods&ModShift != 0 {
					step = 0.10
				}
				nx, ny := *x, *y
				consumed := false
				switch fi.Key {
				case KeyLeft:
					nx -= step
					consumed = true
				case KeyRight:
					nx += step
					consumed = true
				case KeyUp:
					ny -= step
					consumed = true
				case KeyDown:
					ny += step
					consumed = true
				}
				if consumed {
					generic.Clamp(f32(0), &nx, f32(1))
					generic.Clamp(f32(0), &ny, f32(1))
					if nx != *x || ny != *y {
						*x = nx
						*y = ny
						st.Changed = true
					}
					ShowFocusIndicator()
					st.FocusVisible = true
					fi.Key = KeyCodeNone
					RequestNextFrame()
				}
			}
		}
	} else {
		tp.id = 0
	}

	st.X, st.Y = *x, *y
	return st
}

// ColorPickerAttrs configures ColorPickerExt and ColorPickerStyled.
type ColorPickerAttrs struct {
	Width       f32    // 0 -> comfort(224)
	PadHeight   f32    // 0 -> comfort(148)
	NoAlpha     bool   // hide Alpha slider & omit AA from displayed hex when opaque
	Presets     []Vec4 // optional preset swatch row; nil + ShowPresets -> DefaultColorPresets()
	ShowPresets bool   // show built-in palette swatches when Presets is nil
	Disabled    bool
	Accent      Vec4 // focus ring override
}

// ColorPickerButtonAttrs configures ColorPickerButtonExt and ColorPickerButtonStyled.
type ColorPickerButtonAttrs struct {
	ColorPickerAttrs
	Label      string // optional button text; "" + !SwatchOnly displays formatted hex
	SwatchOnly bool   // compact square swatch + chevron trigger
	Expand     bool
	Width      f32
	ButtonType ButtonType
	Look       ButtonLook
}

// ColorPickerStyle supplies literal paint colors for ColorPickerStyled and
// ColorPickerButtonStyled.
type ColorPickerStyle struct {
	Trigger   ButtonStyle
	Popup     SurfaceColors
	Input     TextInputStyle
	Border    Vec4
	MutedText Vec4
	FocusRing Vec4
}

// ColorPickerStyleForScheme derives ColorPickerStyle from an explicit ColorScheme.
func ColorPickerStyleForScheme(s ColorScheme) ColorPickerStyle {
	border := s.TextInput.Border
	if border == (Vec4{}) {
		border = s.Surfaces.Panel.Border
	}
	muted := s.MutedText
	if muted == (Vec4{}) {
		muted = s.TextInput.Placeholder
	}
	return ColorPickerStyle{
		Trigger:   s.Buttons.Default,
		Popup:     s.Menu.Surface,
		Input:     s.TextInput,
		Border:    border,
		MutedText: muted,
		FocusRing: s.FocusRing,
	}
}

// DefaultColorPresets returns a balanced 16-color HSLA preset palette.
func DefaultColorPresets() []Vec4 {
	return []Vec4{
		{0, 0, 12, 1},    // charcoal
		{0, 0, 45, 1},    // slate gray
		{0, 0, 78, 1},    // silver
		{0, 0, 100, 1},   // white
		{358, 74, 49, 1}, // crimson
		{18, 86, 52, 1},  // orange
		{42, 92, 54, 1},  // amber
		{142, 64, 40, 1}, // emerald
		{174, 72, 38, 1}, // teal
		{198, 86, 48, 1}, // sky
		{221, 83, 52, 1}, // cobalt
		{248, 74, 58, 1}, // indigo
		{276, 72, 56, 1}, // violet
		{316, 72, 54, 1}, // magenta
		{340, 78, 56, 1}, // rose
		{28, 46, 42, 1},  // warm brown
	}
}

// ---- HSLA <-> HSV <-> RGB <-> Hex math ----

func cpHSVToHSL(h, sv, v f32) (hh, sPct, lPct f32) {
	generic.Clamp(f32(0), &h, f32(360))
	generic.Clamp(f32(0), &sv, f32(1))
	generic.Clamp(f32(0), &v, f32(1))
	l := v * (1 - sv/2)
	var s f32
	if l > 0 && l < 1 {
		denom := min(l, 1-l)
		if denom > 0 {
			s = (v - l) / denom
		}
	}
	generic.Clamp(f32(0), &s, f32(1))
	generic.Clamp(f32(0), &l, f32(1))
	return h, s * 100, l * 100
}

func cpHSLToHSV(h, sPct, lPct f32) (hh, sv, v f32) {
	s := sPct / 100
	l := lPct / 100
	generic.Clamp(f32(0), &s, f32(1))
	generic.Clamp(f32(0), &l, f32(1))
	v = l + s*min(l, 1-l)
	if v > 0 {
		sv = 2 * (1 - l/v)
	}
	generic.Clamp(f32(0), &sv, f32(1))
	generic.Clamp(f32(0), &v, f32(1))
	return h, sv, v
}

func cpHSVToRGB8(h, sv, v f32) (r, g, b uint8) {
	c := v * sv
	hp := math.Mod(float64(h), 360) / 60
	if hp < 0 {
		hp += 6
	}
	x := c * f32(1-math.Abs(math.Mod(hp, 2)-1))
	m := v - c
	var r1, g1, b1 f32
	switch int(hp) % 6 {
	case 0:
		r1, g1, b1 = c, x, 0
	case 1:
		r1, g1, b1 = x, c, 0
	case 2:
		r1, g1, b1 = 0, c, x
	case 3:
		r1, g1, b1 = 0, x, c
	case 4:
		r1, g1, b1 = x, 0, c
	default:
		r1, g1, b1 = c, 0, x
	}
	return cpFloatToByte(r1 + m), cpFloatToByte(g1 + m), cpFloatToByte(b1 + m)
}

func cpFloatToByte(v f32) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(Roundf32(v * 255))
}

func cpHSLAToRGB8(c Vec4) (r, g, b, a uint8) {
	h := float32(math.Mod(float64(c[HUE]), 360))
	if h < 0 {
		h += 360
	}
	s := c[SATURATION] / 100
	l := c[LIGHT] / 100
	generic.Clamp(f32(0), &s, f32(1))
	generic.Clamp(f32(0), &l, f32(1))
	rf, gf, bf := FloatHSLToRGB(h/360, s, l)
	return cpFloatToByte(rf), cpFloatToByte(gf), cpFloatToByte(bf), cpFloatToByte(c[ALPHA])
}

func cpRGBToHSVAndHSLA(r, g, b, a uint8, fallbackHue f32) (h, sv, v f32, hsla Vec4) {
	rf, gf, bf := f32(r)/255, f32(g)/255, f32(b)/255
	maxC := max(rf, max(gf, bf))
	minC := min(rf, min(gf, bf))
	d := maxC - minC
	v = maxC
	if maxC > 0 {
		sv = d / maxC
	}
	if d == 0 {
		h = fallbackHue
	} else {
		switch maxC {
		case rf:
			h = 60 * float32(math.Mod(float64((gf-bf)/d), 6))
		case gf:
			h = 60 * ((bf-rf)/d + 2)
		default:
			h = 60 * ((rf-gf)/d + 4)
		}
		if h < 0 {
			h += 360
		}
	}
	hh, sPct, lPct := cpHSVToHSL(h, sv, v)
	return h, sv, v, Vec4{hh, sPct, lPct, f32(a) / 255}
}

func cpFormatHex(c Vec4, includeAlpha bool) string {
	r, g, b, a := cpHSLAToRGB8(c)
	if includeAlpha && a < 255 {
		return fmt.Sprintf("#%02X%02X%02X%02X", r, g, b, a)
	}
	return fmt.Sprintf("#%02X%02X%02X", r, g, b)
}

func cpParseHex(s string, currentAlpha f32, allowAlpha, acceptShort bool) (r, g, b, a uint8, ok bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "#")
	defA := cpFloatToByte(currentAlpha)
	switch len(s) {
	case 3:
		if !acceptShort {
			return 0, 0, 0, 0, false
		}
		v, err := strconv.ParseUint(s, 16, 16)
		if err != nil {
			return 0, 0, 0, 0, false
		}
		r = uint8((v>>8)&0xf) * 17
		g = uint8((v>>4)&0xf) * 17
		b = uint8(v&0xf) * 17
		return r, g, b, defA, true
	case 4:
		if !acceptShort || !allowAlpha {
			return 0, 0, 0, 0, false
		}
		v, err := strconv.ParseUint(s, 16, 16)
		if err != nil {
			return 0, 0, 0, 0, false
		}
		r = uint8((v>>12)&0xf) * 17
		g = uint8((v>>8)&0xf) * 17
		b = uint8((v>>4)&0xf) * 17
		a = uint8(v&0xf) * 17
		return r, g, b, a, true
	case 6:
		v, err := strconv.ParseUint(s, 16, 32)
		if err != nil {
			return 0, 0, 0, 0, false
		}
		return uint8(v >> 16), uint8(v >> 8), uint8(v), defA, true
	case 8:
		if !allowAlpha {
			return 0, 0, 0, 0, false
		}
		v, err := strconv.ParseUint(s, 16, 32)
		if err != nil {
			return 0, 0, 0, 0, false
		}
		return uint8(v >> 24), uint8(v >> 16), uint8(v >> 8), uint8(v), true
	default:
		return 0, 0, 0, 0, false
	}
}

// ---- Cached gradient images ----

func cpImageScale() int {
	s := int(Roundf32(GetHost().WindowScale))
	if s < 1 {
		return 1
	}
	if s > 2 {
		return 2
	}
	return s
}

func cpCheckerShade(x, y, cell int) uint8 {
	if ((x/cell)+(y/cell))%2 == 0 {
		return 228
	}
	return 184
}

func cpMix8(bg, fg uint8, alpha f32) uint8 {
	return uint8(Roundf32(f32(bg)*(1-alpha) + f32(fg)*alpha))
}

func cpStaticHueStripImage(barW, trackH, handleInset f32, scale int) ImageId {
	w := max(1, int(Roundf32(barW))*scale)
	h := max(1, int(Roundf32(trackH))*scale)
	inset := int(Roundf32(handleInset)) * scale
	key := fmt.Sprintf("widgets.colorpicker/hue/%dx%d-%d@%d", w, h, inset, scale)
	if id := GetImageId(key); id != 0 {
		return id
	}
	track := max(f32(1), f32(w-2*inset))
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		t := (f32(x) + 0.5 - f32(inset)) / track
		generic.Clamp(f32(0), &t, f32(1))
		r, g, b := cpHSVToRGB8(t*360, 1, 1)
		for y := range h {
			i := img.PixOffset(x, y)
			img.Pix[i+0] = r
			img.Pix[i+1] = g
			img.Pix[i+2] = b
			img.Pix[i+3] = 255
		}
	}
	return UseImage(key, img)
}

func cpStaticCheckerImage(wLog, hLog f32, scale int) ImageId {
	w := max(1, int(Roundf32(wLog))*scale)
	h := max(1, int(Roundf32(hLog))*scale)
	key := fmt.Sprintf("widgets.colorpicker/checker/%dx%d@%d", w, h, scale)
	if id := GetImageId(key); id != 0 {
		return id
	}
	cell := max(2, 4*scale)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			sh := cpCheckerShade(x, y, cell)
			i := img.PixOffset(x, y)
			img.Pix[i+0] = sh
			img.Pix[i+1] = sh
			img.Pix[i+2] = sh
			img.Pix[i+3] = 255
		}
	}
	return UseImage(key, img)
}

type colorPickerState struct {
	initialized bool
	h           f32 // 0..360 (preserved at white/black/gray!)
	sv          f32 // 0..1
	v           f32 // 0..1
	lastSynced  Vec4

	hexDraft     string
	hexDirty     bool
	hexInvalid   bool
	hexLastFocus bool
	hexInputId   ContainerId

	padKey  string
	padHueQ int
	padW    int
	padH    int
	padImg  *image.RGBA

	alphaKey   string
	alphaRGB   [3]uint8
	alphaW     int
	alphaH     int
	alphaInset int
	alphaImg   *image.RGBA
}

func (st *colorPickerState) syncFromColor(c Vec4, includeAlpha bool) {
	hh, sv, v := cpHSLToHSV(c[HUE], c[SATURATION], c[LIGHT])
	// Preserve existing Hue if external color is achromatic (S==0) and has H==0 while we had a hue.
	if st.initialized && c[SATURATION] == 0 && c[HUE] == 0 && st.h != 0 {
		hh = st.h
	}
	st.h = hh
	st.sv = sv
	st.v = v
	st.lastSynced = c
	st.initialized = true
	if !st.hexDirty {
		st.hexDraft = cpFormatHex(c, includeAlpha)
		st.hexInvalid = false
	}
}

func (st *colorPickerState) padImage(padW, padH f32, scale int) ImageId {
	pw := max(1, int(Roundf32(padW))*scale)
	ph := max(1, int(Roundf32(padH))*scale)
	hueQ := int(Roundf32(st.h * 2))
	if st.padKey == "" {
		st.padKey = fmt.Sprintf("widgets.colorpicker/pad/%p", st)
	}
	if st.padImg == nil || st.padHueQ != hueQ || st.padW != pw || st.padH != ph {
		img := image.NewRGBA(image.Rect(0, 0, pw, ph))
		hue := f32(hueQ) * 0.5
		for y := range ph {
			v := 1 - (f32(y)+0.5)/f32(ph)
			generic.Clamp(f32(0), &v, f32(1))
			for x := range pw {
				sv := (f32(x) + 0.5) / f32(pw)
				generic.Clamp(f32(0), &sv, f32(1))
				r, g, b := cpHSVToRGB8(hue, sv, v)
				i := img.PixOffset(x, y)
				img.Pix[i+0] = r
				img.Pix[i+1] = g
				img.Pix[i+2] = b
				img.Pix[i+3] = 255
			}
		}
		st.padImg = img
		st.padHueQ = hueQ
		st.padW = pw
		st.padH = ph
	}
	return UseImage(st.padKey, st.padImg)
}

func (st *colorPickerState) alphaImage(barW, trackH, handleInset f32, scale int, rgb [3]uint8) ImageId {
	pw := max(1, int(Roundf32(barW))*scale)
	ph := max(1, int(Roundf32(trackH))*scale)
	inset := int(Roundf32(handleInset)) * scale
	if st.alphaKey == "" {
		st.alphaKey = fmt.Sprintf("widgets.colorpicker/alpha/%p", st)
	}
	if st.alphaImg == nil || st.alphaRGB != rgb || st.alphaW != pw || st.alphaH != ph || st.alphaInset != inset {
		img := image.NewRGBA(image.Rect(0, 0, pw, ph))
		track := max(f32(1), f32(pw-2*inset))
		cell := max(2, 4*scale)
		for x := range pw {
			t := (f32(x) + 0.5 - f32(inset)) / track
			generic.Clamp(f32(0), &t, f32(1))
			for y := range ph {
				bg := cpCheckerShade(x, y, cell)
				i := img.PixOffset(x, y)
				img.Pix[i+0] = cpMix8(bg, rgb[0], t)
				img.Pix[i+1] = cpMix8(bg, rgb[1], t)
				img.Pix[i+2] = cpMix8(bg, rgb[2], t)
				img.Pix[i+3] = 255
			}
		}
		st.alphaImg = img
		st.alphaRGB = rgb
		st.alphaW = pw
		st.alphaH = ph
		st.alphaInset = inset
	}
	return UseImage(st.alphaKey, st.alphaImg)
}

func cpSameColorRGB8(a, b Vec4, checkAlpha bool) bool {
	ar, ag, ab, aa := cpHSLAToRGB8(a)
	br, bg, bb, ba := cpHSLAToRGB8(b)
	if ar != br || ag != bg || ab != bb {
		return false
	}
	return !checkAlpha || aa == ba
}

func drawColorRingHandle(cx, cy, diameter f32, hovered, active, disabled, focusVisible bool, focusRing Vec4) {
	d := diameter
	outerBorder := Vec4{0, 0, 0, 0.55}
	outerW := f32(1)
	if !disabled {
		if active {
			d = diameter + 2
			outerBorder = focusRing
			if outerBorder[3] <= 0 {
				outerBorder = Vec4{0, 0, 0, 0.85}
			}
			outerW = 1.5
		} else if hovered {
			d = diameter + 1
			outerBorder = Vec4{0, 0, 0, 0.78}
			outerW = 1.25
		}
	}
	r := d / 2
	// Outer dark/accent hairline + crisp white ring so the handle reads on both dark and light stops.
	hostAttrs := Attrs(Float(cx-r, cy-r), FixSize(d, d), NoClip, ClickThrough, NoAnimate)
	if disabled {
		hostAttrs = AttrsWith(hostAttrs, Trans(0.50))
	}
	Container(hostAttrs, func() {
		outerAttrs := Attrs(FixSize(d, d), Corners(r),
			BorderWidth(outerW), BorderColorVec(outerBorder), ClickThrough, NoAnimate)
		if !disabled && active {
			outerAttrs = AttrsWith(outerAttrs, BoxShadow(3))
		} else if !disabled && hovered {
			outerAttrs = AttrsWith(outerAttrs, BoxShadow(2))
		}
		Element(outerAttrs)
		inset := outerW
		innerD := max(f32(2), d-2*inset)
		Element(Attrs(Float(inset, inset), FixSize(innerD, innerD), Corners(innerD/2),
			BorderWidth(2), BorderColor(0, 0, 100, 1), ClickThrough, NoAnimate))
		if focusVisible && !disabled && focusRing[3] > 0 {
			widgetFocusOutline(Vec2{d, d}, r, focusRing)
		}
	})
}

// ColorPicker renders an inline HSLA color picker bound to *color using
// CurrentColorScheme. Returns true on frames where *color changes.
func ColorPicker(color *Vec4) bool {
	return ColorPickerExt(color, ColorPickerAttrs{})
}

// ColorPickerExt renders an inline HSLA color picker with explicit attributes
// resolved against CurrentColorScheme.
func ColorPickerExt(color *Vec4, attrs ColorPickerAttrs) bool {
	style := ColorPickerStyleForScheme(CurrentColorScheme)
	if attrs.Accent != (Vec4{}) {
		style.FocusRing = attrs.Accent
	}
	return ColorPickerStyled(color, attrs, style)
}

// ColorPickerStyled renders an inline HSLA color picker using only literal
// supplied colors (never reads CurrentColorScheme). Accent in attrs is ignored.
func ColorPickerStyled(color *Vec4, attrs ColorPickerAttrs, style ColorPickerStyle) bool {
	if color == nil {
		var fallback Vec4
		color = &fallback
	}
	w := attrs.Width
	if w <= 0 {
		w = comfort(224)
	}
	padH := attrs.PadHeight
	if padH <= 0 {
		padH = comfort(148)
	}
	allowAlpha := !attrs.NoAlpha
	scale := cpImageScale()
	sliderBoxH := comfort(20)
	sliderTrackH := comfort(12)
	handleD := comfort(16)

	var changed bool
	Container(Attrs(FixWidth(w), Gap(10)), func() {
		st := Use[colorPickerState]("colorpicker-state")

		if !st.initialized || *color != st.lastSynced {
			st.syncFromColor(*color, allowAlpha)
		}

		writeHSV := func(h, sv, v, a f32, refreshHex bool) {
			generic.Clamp(f32(0), &h, f32(360))
			generic.Clamp(f32(0), &sv, f32(1))
			generic.Clamp(f32(0), &v, f32(1))
			generic.Clamp(f32(0), &a, f32(1))
			st.h, st.sv, st.v = h, sv, v
			hh, sPct, lPct := cpHSVToHSL(h, sv, v)
			next := Vec4{hh, sPct, lPct, a}
			if next != *color {
				*color = next
				changed = true
			}
			st.lastSynced = *color
			if refreshHex {
				st.hexDraft = cpFormatHex(*color, allowAlpha)
				st.hexDirty = false
				st.hexInvalid = false
			}
		}

		hoveredBorder := style.Input.HoveredBorder
		if hoveredBorder[3] <= 0 {
			hoveredBorder = style.FocusRing
		}
		if hoveredBorder[3] <= 0 {
			hoveredBorder = style.Border
		}
		activeBorder := style.FocusRing
		if activeBorder[3] <= 0 {
			activeBorder = hoveredBorder
		}

		// 1. 2D HSV Saturation x Value Pad
		Container(Attrs(FixSize(w, padH), Corners(6), Clip, NoAnimate, BorderWidth(1), BorderColorVec(style.Border)), func() {
			padX := st.sv
			padY := 1 - st.v
			padSt := ProcessColorPad(&padX, &padY, attrs.Disabled)
			NextAccessRole("group")
			NextAccessLabel("Color saturation and brightness")
			NextAccessDisabled(attrs.Disabled)
			AssignAccess()
			if attrs.Disabled {
				ModAttrs(Trans(0.55))
			} else if padSt.Active {
				ModAttrs(BorderWidth(1.5), BorderColorVec(activeBorder))
			} else if padSt.Hovered {
				ModAttrs(BorderColorVec(hoveredBorder))
			}
			if padSt.Changed {
				writeHSV(st.h, padX, 1-padY, (*color)[ALPHA], true)
			}
			ImageViewAt(st.padImage(w, padH, scale), Vec2{w, padH})
			drawColorRingHandle(st.sv*w, (1-st.v)*padH, comfort(12), padSt.Hovered, padSt.Active, attrs.Disabled, padSt.FocusVisible, style.FocusRing)
		})

		// 2. Hue & optional Alpha Sliders
		Container(Attrs(Expand, Gap(6)), func() {
			// Hue slider
			Container(Attrs(FixSize(w, sliderBoxH), NoClip), func() {
				hueVal := st.h
				sSt := ProcessSlider(&hueVal, SliderConfig{
					Min: 0, Max: 360, Width: w, HandleInset: handleD / 2, Disabled: attrs.Disabled,
				})
				NextAccessRole("slider")
				NextAccessLabel("Hue")
				NextAccessDisabled(attrs.Disabled)
				NextAccessValue(fmt.Sprintf("%.0f", hueVal))
				NextAccessRange(hueVal, 0, 360, 1)
				AssignAccess()
				if attrs.Disabled {
					ModAttrs(Trans(0.55))
				}
				if hueVal != st.h {
					writeHSV(hueVal, st.sv, st.v, (*color)[ALPHA], true)
				}
				trackY := (sliderBoxH - sliderTrackH) / 2
				trackBdr := style.Border
				trackBdrW := f32(1)
				if !attrs.Disabled {
					if sSt.Active {
						trackBdr = activeBorder
						trackBdrW = 1.5
					} else if sSt.Hovered {
						trackBdr = hoveredBorder
					}
				}
				Container(Attrs(Float(0, trackY), FixSize(w, sliderTrackH), Corners(sliderTrackH/2), Clip, ClickThrough, NoAnimate, BorderWidth(trackBdrW), BorderColorVec(trackBdr)), func() {
					ImageViewAt(cpStaticHueStripImage(w, sliderTrackH, handleD/2, scale), Vec2{w, sliderTrackH})
				})
				drawColorRingHandle(sSt.HandleX+handleD/2, sliderBoxH/2, handleD, sSt.Hovered, sSt.Active, attrs.Disabled, sSt.FocusVisible, style.FocusRing)
			})

			// Alpha slider
			if allowAlpha {
				Container(Attrs(FixSize(w, sliderBoxH), NoClip), func() {
					alphaVal := (*color)[ALPHA]
					sSt := ProcessSlider(&alphaVal, SliderConfig{
						Min: 0, Max: 1, Width: w, HandleInset: handleD / 2, Disabled: attrs.Disabled,
					})
					NextAccessRole("slider")
					NextAccessLabel("Alpha")
					NextAccessDisabled(attrs.Disabled)
					NextAccessValue(fmt.Sprintf("%.2f", alphaVal))
					NextAccessRange(alphaVal, 0, 1, 0.05)
					AssignAccess()
					if attrs.Disabled {
						ModAttrs(Trans(0.55))
					}
					if alphaVal != (*color)[ALPHA] {
						writeHSV(st.h, st.sv, st.v, alphaVal, true)
					}
					r, g, b, _ := cpHSLAToRGB8(*color)
					trackY := (sliderBoxH - sliderTrackH) / 2
					trackBdr := style.Border
					trackBdrW := f32(1)
					if !attrs.Disabled {
						if sSt.Active {
							trackBdr = activeBorder
							trackBdrW = 1.5
						} else if sSt.Hovered {
							trackBdr = hoveredBorder
						}
					}
					Container(Attrs(Float(0, trackY), FixSize(w, sliderTrackH), Corners(sliderTrackH/2), Clip, ClickThrough, NoAnimate, BorderWidth(trackBdrW), BorderColorVec(trackBdr)), func() {
						ImageViewAt(st.alphaImage(w, sliderTrackH, handleD/2, scale, [3]uint8{r, g, b}), Vec2{w, sliderTrackH})
					})
					drawColorRingHandle(sSt.HandleX+handleD/2, sliderBoxH/2, handleD, sSt.Hovered, sSt.Active, attrs.Disabled, sSt.FocusVisible, style.FocusRing)
				})
			}
		})

		// 3. Preview Swatch + Hex Input Row
		baseTI := CtrlTextInputAttrs()
		baseTI.MaxLines = 1
		baseTI.NoAutoFocus = true
		baseTI.Disabled = attrs.Disabled
		raw := TextInputConfigWithStyle(TextInputConfigFromAttrs(baseTI), style.Input)
		if attrs.Disabled && style.Input.DisabledText != (Vec4{}) {
			raw.TextColor = style.Input.DisabledText
		}
		cfg := raw.withComfort()
		boxH := cfg.FontSize + PadSize(cfg.Padding)[1]
		cornerR := comfort(activeWidgetLook().InputCorners)

		Container(Attrs(Row, Expand, CrossMid, Gap(8)), func() {
			// Preview swatch over checkerboard
			Container(Attrs(FixSize(boxH, boxH), Corners(cornerR), Clip, BorderWidth(1), BorderColorVec(style.Border)), func() {
				ImageViewAt(cpStaticCheckerImage(boxH, boxH, scale), Vec2{boxH, boxH})
				Element(Attrs(Float(0, 0), FixSize(boxH, boxH), BackgroundVec(*color), ClickThrough, NoAnimate))
			})

			// Hex TextInput shell
			bg := style.Input.Background
			if attrs.Disabled && style.Input.DisabledBackground != (Vec4{}) {
				bg = style.Input.DisabledBackground
			}
			bdr := style.Input.Border
			var bdrW f32 = 1
			hexFocused := !attrs.Disabled && st.hexInputId != nil && IdHasFocus(st.hexInputId)
			hexHovered := !attrs.Disabled && st.hexInputId != nil && IdIsHovered(st.hexInputId)
			if attrs.Disabled {
				if style.Input.DisabledBorder != (Vec4{}) {
					bdr = style.Input.DisabledBorder
				}
			} else if st.hexInvalid {
				bdr = style.Input.ErrorBorder
				if bdr == (Vec4{}) {
					bdr = style.Input.Border
				}
				if hexFocused {
					bdrW = 1.5
				}
			} else if hexFocused {
				bdr = style.FocusRing
				bdrW = 1.5
			} else if hexHovered && style.Input.HoveredBorder[3] > 0 {
				bdr = style.Input.HoveredBorder
			}

			Container(Attrs(Focusable, Grow(1), Expand, MinHeight(boxH), MaxHeight(boxH), Corners(cornerR),
				BackgroundVec(bg), BorderWidth(bdrW), BorderColorVec(bdr), PadVec(cfg.Padding), Clip), func() {
				st.hexInputId = CurrentId()

				commitHex := func() {
					if !st.hexDirty {
						return
					}
					if r, g, b, a, ok := cpParseHex(st.hexDraft, (*color)[ALPHA], allowAlpha, true); ok {
						h, sv, v, hsla := cpRGBToHSVAndHSLA(r, g, b, a, st.h)
						st.h, st.sv, st.v = h, sv, v
						if hsla != *color {
							*color = hsla
							changed = true
						}
						st.lastSynced = *color
					}
					st.hexDraft = cpFormatHex(*color, allowAlpha)
					st.hexDirty = false
					st.hexInvalid = false
				}

				if !attrs.Disabled && HasFocus() {
					fi := GetFrameInput()
					mods := GetInputState().Modifiers
					switch fi.Key {
					case KeyEnter:
						if mods == 0 {
							commitHex()
							fi.Key = KeyCodeNone
							RequestNextFrame()
						}
					case KeyEscape:
						if st.hexDirty && mods == 0 {
							st.hexDraft = cpFormatHex(*color, allowAlpha)
							st.hexDirty = false
							st.hexInvalid = false
							fi.Key = KeyCodeNone
							RequestNextFrame()
						}
					}
				} else if st.hexLastFocus && !HasFocus() {
					commitHex()
				}

				prevDraft := st.hexDraft
				tiSt := ProcessTextInput(&st.hexDraft, raw)
				if st.hexDraft != prevDraft {
					st.hexDirty = true
					if r, g, b, a, ok := cpParseHex(st.hexDraft, (*color)[ALPHA], allowAlpha, false); ok {
						h, sv, v, hsla := cpRGBToHSVAndHSLA(r, g, b, a, st.h)
						st.h, st.sv, st.v = h, sv, v
						if hsla != *color {
							*color = hsla
							changed = true
						}
						st.lastSynced = *color
						st.hexInvalid = false
					} else {
						trim := strings.TrimPrefix(strings.TrimSpace(st.hexDraft), "#")
						// Flag invalid only if non-hex characters or overlong.
						maxHexLen := 6
						if allowAlpha {
							maxHexLen = 8
						}
						bad := len(trim) > maxHexLen
						if !bad {
							for i := range len(trim) {
								ch := trim[i]
								if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
									bad = true
									break
								}
							}
						}
						st.hexInvalid = bad
					}
				}
				st.hexLastFocus = tiSt.HasFocus

				NextAccessRole("text")
				NextAccessLabel("Hex color")
				NextAccessEditable(true, false)
				NextAccessDisabled(attrs.Disabled)
				NextAccessValue(st.hexDraft)
				AssignAccess()

				DrawTextInputPlain(tiSt, cfg)
			})
		})

		// 4. Optional Preset Swatches
		presets := attrs.Presets
		if len(presets) == 0 && attrs.ShowPresets {
			presets = DefaultColorPresets()
		}
		if len(presets) > 0 {
			const cols = 8
			const swGap f32 = 6
			swSize := max(comfort(16), (w-swGap*f32(cols-1))/f32(cols))
			Container(Attrs(Expand, Gap(swGap)), func() {
				for rowStart := 0; rowStart < len(presets); rowStart += cols {
					rowEnd := min(rowStart+cols, len(presets))
					Container(Attrs(Row, Gap(swGap)), func() {
						for i := rowStart; i < rowEnd; i++ {
							p := presets[i]
							if attrs.NoAlpha {
								p[ALPHA] = 1
							}
							isSelected := cpSameColorRGB8(p, *color, allowAlpha)
							Container(Attrs(FixSize(swSize, swSize), Corners(4), Clip, BorderWidth(1), BorderColorVec(style.Border)), func() {
								btnSt := ProcessButtonEvents(attrs.Disabled)
								NextAccessRole("button")
								NextAccessLabel(cpFormatHex(p, allowAlpha))
								NextAccessSelected(isSelected)
								NextAccessDisabled(attrs.Disabled)
								AssignAccess()
								if attrs.Disabled {
									ModAttrs(Trans(0.45))
								} else if btnSt.Active || btnSt.Hovered || isSelected {
									ModAttrs(BorderWidth(1.5), BorderColorVec(activeBorder))
								}
								if p[ALPHA] < 1 {
									ImageViewAt(cpStaticCheckerImage(swSize, swSize, scale), Vec2{swSize, swSize})
								}
								fillAttrs := Attrs(Float(0, 0), FixSize(swSize, swSize), Corners(4), BackgroundVec(p), ClickThrough, NoAnimate)
								if !attrs.Disabled && btnSt.Active {
									fillAttrs.Shadow = Shadow{Offset: Vec2{0, 1.5}, Blur: 3, Alpha: 0.30, Inset: true}
								}
								Element(fillAttrs)
								if !attrs.Disabled && (isSelected || btnSt.Hovered || btnSt.Active) {
									ringCol := ContrastingTextColor(p)
									if isSelected {
										ringCol[3] = 0.90
									} else if btnSt.Active {
										ringCol[3] = 0.80
									} else {
										ringCol[3] = 0.70
									}
									inset := f32(1.5)
									Element(Attrs(Float(inset, inset), FixSize(swSize-2*inset, swSize-2*inset), Corners(2.5),
										BorderWidth(1.5), BorderColorVec(ringCol), ClickThrough, NoAnimate))
								}
								if btnSt.FocusVisible && !attrs.Disabled {
									widgetFocusBorderOnFill(Vec2{swSize, swSize}, 4, style.FocusRing, p)
								}
								if btnSt.Clicked {
									hh, sv, v := cpHSLToHSV(p[HUE], p[SATURATION], p[LIGHT])
									writeHSV(hh, sv, v, p[ALPHA], true)
									RequestNextFrame()
								}
							})
						}
					})
				}
			})
		}
	})

	return changed
}

// ---- ColorPickerButton ----

type colorPickerButtonState struct {
	open           bool
	triggerId      ContainerId
	pendingChanged bool
}

// ColorPickerButton renders a compact swatch trigger that opens a ColorPicker
// inside a PopupPanel, returning true synchronously on frames *color changes.
func ColorPickerButton(color *Vec4) bool {
	return ColorPickerButtonExt(color, ColorPickerButtonAttrs{})
}

// ColorPickerButtonExt renders a ColorPickerButton with explicit attributes
// resolved against CurrentColorScheme.
func ColorPickerButtonExt(color *Vec4, attrs ColorPickerButtonAttrs) bool {
	style := ColorPickerStyleForScheme(CurrentColorScheme)
	if attrs.ButtonType != ButtonDefault {
		style.Trigger = resolveButtonStyle(ButtonAttrs{Type: attrs.ButtonType})
	}
	if attrs.Accent != (Vec4{}) {
		style.FocusRing = attrs.Accent
	}
	look := attrs.Look
	if look == (ButtonLook{}) {
		look = DefaultButtonLook()
	}
	if attrs.ButtonType == ButtonGhost || attrs.ButtonType == ButtonSubtle {
		look.PushDown = 0
	}
	attrs.Look = look
	return ColorPickerButtonStyled(color, attrs, style)
}

// ColorPickerButtonStyled renders a ColorPickerButton using only literal
// supplied colors (never reads CurrentColorScheme). ButtonType and Accent are ignored.
func ColorPickerButtonStyled(color *Vec4, attrs ColorPickerButtonAttrs, style ColorPickerStyle) bool {
	if color == nil {
		var fallback Vec4
		color = &fallback
	}
	look := attrs.Look
	if look == (ButtonLook{}) {
		look = DefaultButtonLook()
	}
	wlook := activeWidgetLook()
	textSize := look.TextSize
	if textSize == 0 {
		textSize = ButtonDefaultSize
	}
	textSize = comfort(textSize)
	padScale := look.PadScale
	if padScale == 0 {
		padScale = 1
	}
	pushDown := look.PushDown
	padv := max(f32(0), (textSize-pushDown)/2*padScale)
	padh := textSize * 0.75 * padScale
	gap := max(f32(6), textSize*0.45*padScale)
	br := textSize * wlook.ButtonCornerScale
	outerR := br
	if pushDown > 0 {
		outerR = br + min(f32(1), pushDown)
	}
	weight := wlook.ButtonWeight
	swatchSize := max(comfort(14), textSize*1.05)
	scale := cpImageScale()

	parentRow := GetAttrs().Row
	outer := Attrs()
	if attrs.Width > 0 {
		outer = AttrsWith(outer, FixWidth(attrs.Width))
	} else if attrs.Expand {
		if parentRow {
			outer = AttrsWith(outer, Grow(1))
		} else {
			outer = AttrsWith(outer, Expand)
		}
	}

	var changed bool
	Container(outer, func() {
		bst := Use[colorPickerButtonState]("colorpicker-btn")
		bst.triggerId = CurrentId()

		if bst.pendingChanged {
			changed = true
			bst.pendingChanged = false
		}

		if attrs.Disabled {
			bst.open = false
		}

		st := ProcessButtonEvents(attrs.Disabled)

		if st.Clicked {
			bst.open = !bst.open
			RequestNextFrame()
		}

		hexText := cpFormatHex(*color, !attrs.NoAlpha)
		displayLabel := attrs.Label
		if displayLabel == "" && !attrs.SwatchOnly {
			displayLabel = hexText
		}

		NextAccessRole("button")
		NextAccessDisabled(attrs.Disabled)
		if displayLabel != "" {
			NextAccessLabelDefault(displayLabel)
		} else {
			NextAccessLabelDefault(hexText)
		}
		NextAccessValue(hexText)
		AssignAccessDefault()

		paint := style.Trigger.Normal
		switch {
		case st.Disabled:
			paint = style.Trigger.Disabled
		case st.Active:
			paint = style.Trigger.Pressed
		case st.Hovered || bst.open:
			paint = style.Trigger.Hovered
		}
		borderWidth := f32(1)
		if st.FocusVisible && !st.Disabled {
			borderWidth = 0
		}
		shadowPadding := Vec4{}
		if st.Active {
			ModAttrs(func(a *AttrSet) { a.Padding[PAD_TOP] = pushDown })
		} else {
			shadowPadding[PAD_BOTTOM] = pushDown
		}

		Container(Attrs(Expand, BackgroundVec(paint.Elevation), PadVec(shadowPadding), Corners(outerR)), func() {
			face := Attrs(Row, Expand, CrossMid, Corners(br), Pad2(padv, padh), Gap(gap),
				BackgroundVec(paint.Background), GradVec(paint.Gradient),
				BorderColorVec(paint.Border), BorderWidth(borderWidth))
			applyPressedInsetShadow(&face, style.Trigger, paint, pushDown, st.Active, st.Disabled)
			Container(face, func() {
				Container(Attrs(FixSize(swatchSize, swatchSize), Corners(3), Clip, BorderWidth(1), BorderColorVec(style.Border)), func() {
					if (*color)[ALPHA] < 1 {
						ImageViewAt(cpStaticCheckerImage(swatchSize, swatchSize, scale), Vec2{swatchSize, swatchSize})
					}
					Element(Attrs(Float(0, 0), FixSize(swatchSize, swatchSize), BackgroundVec(*color), ClickThrough, NoAnimate))
				})
				if !attrs.SwatchOnly && displayLabel != "" {
					Container(Attrs(Row, Grow(1), Clip, CrossMid, MinHeight(textSize)), func() {
						Label(displayLabel, FontSize(textSize), FontWeight(weight), TextColorVec(paint.Text))
					})
				}
				chevron := IcoChevronDown
				if bst.open {
					chevron = IcoChevronUp
				}
				chevronColor := paint.Text
				if !st.Disabled {
					chevronColor[3] *= 0.75
				}
				Icon(chevron, FontSize(textSize*0.92), TextColorVec(chevronColor))
				if st.FocusVisible && !st.Disabled {
					widgetFocusBorderOnFill(GetResolvedSize(), br, style.FocusRing, paint.Background)
				}
			})
		})

		if bst.open {
			triggerId := bst.triggerId
			PopupPanelStyled(&bst.open, triggerId, Attrs(Pad(12)), style.Popup, func() {
				if ColorPickerStyled(color, attrs.ColorPickerAttrs, style) {
					bst.pendingChanged = true
					RequestStabilize()
				}
			})
		}
	})
	return changed
}
