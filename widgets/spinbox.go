package widgets

import (
	"math"
	"strconv"
	"strings"
	"time"
	"unsafe"

	. "go.hasen.dev/shirei"
)

// SpinNumber constrains numeric types supported by SpinBox.
type SpinNumber interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 |
		~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 |
		~float32 | ~float64
}

// SpinBoxAttrs configures SpinBoxExt and SpinBoxStyled.
type SpinBoxAttrs[T SpinNumber] struct {
	Min        T
	Max        T      // Max > Min enables [Min, Max] clamping; 0,0 = unbounded (uints still floor at 0)
	Step       T      // 0 -> auto (1 for ints; 0.1 for bounded floats with span <= 2, else 1)
	Decimals   int    // for floats: <= 0 auto-formats cleanly (up to step precision / trimmed); > 0 fixed decimals
	Prefix     string // optional muted leading label inside the field (e.g. "X:")
	Unit       string // optional muted trailing unit inside the field (e.g. "px", "%")
	MinWidth   f32    // 0 -> comfort(120)
	MaxWidth   f32    // 0 -> unconstrained
	FixedWidth bool   // pin width to MinWidth instead of Grow(1)/Expand
	FontSize   f32    // 0 -> DefaultTextSize (or ButtonCtrlSize when Compact)
	Compact    bool   // compact CtrlTextInput-matched height & padding
	AutoFocus  bool   // false by default so multi-field inspector forms do not steal focus on mount
	Disabled   bool
	ReadOnly   bool
	Accent     Vec4 // focused border color override
}

// SpinBoxStyle supplies literal input, stepper button, divider, unit, and focus
// colors for SpinBoxStyled.
type SpinBoxStyle struct {
	Input          TextInputStyle
	ButtonHovered  Vec4
	ButtonPressed  Vec4
	ButtonText     Vec4
	ButtonDisabled Vec4
	Divider        Vec4
	UnitText       Vec4
	FocusRing      Vec4
}

// SpinBoxStyleForScheme derives SpinBoxStyle from an explicit ColorScheme.
func SpinBoxStyleForScheme(s ColorScheme) SpinBoxStyle {
	btnHover := s.Buttons.Subtle.Hovered.Background
	if btnHover == (Vec4{}) {
		btnHover = s.Table.Hovered
	}
	btnPress := s.Buttons.Subtle.Pressed.Background
	if btnPress == (Vec4{}) {
		btnPress = btnHover
	}
	btnDisabled := s.TextInput.DisabledText
	if btnDisabled == (Vec4{}) {
		btnDisabled = s.MutedText
	}
	divider := s.Divider
	if divider == (Vec4{}) {
		divider = s.TextInput.Border
	}
	unitText := s.MutedText
	if unitText == (Vec4{}) {
		unitText = s.TextInput.Placeholder
	}
	return SpinBoxStyle{
		Input:          s.TextInput,
		ButtonHovered:  btnHover,
		ButtonPressed:  btnPress,
		ButtonText:     s.TextInput.Text,
		ButtonDisabled: btnDisabled,
		Divider:        divider,
		UnitText:       unitText,
		FocusRing:      s.FocusRing,
	}
}

// SpinBox renders a numeric spin box bound to *value clamped to [minVal, maxVal]
// (when maxVal > minVal). Returns true on frames where *value changes.
func SpinBox[T SpinNumber](value *T, minVal, maxVal T) bool {
	return SpinBoxExt(value, SpinBoxAttrs[T]{Min: minVal, Max: maxVal})
}

// SpinBoxExt renders a numeric spin box with explicit attributes resolved
// against CurrentColorScheme. Returns true on frames where *value changes.
func SpinBoxExt[T SpinNumber](value *T, attrs SpinBoxAttrs[T]) bool {
	style := SpinBoxStyleForScheme(CurrentColorScheme)
	if attrs.Accent != (Vec4{}) {
		style.FocusRing = attrs.Accent
	}
	return SpinBoxStyled(value, attrs, style)
}

type spinBoxState[T SpinNumber] struct {
	draft        string
	dirty        bool
	invalid      bool
	lastValue    T
	hasLastValue bool
	lastFocus    bool
	wheelAccum   f32
	inputId      ContainerId
	repeatDir    int
	repeatStart  time.Time
	repeatLast   time.Time
}

func spinIsFloat[T SpinNumber]() bool {
	return T(1)/T(2) != 0
}

func spinIsSigned[T SpinNumber]() bool {
	var z T
	return z-1 < z
}

func spinIntBounds[T SpinNumber]() (minS, maxS int64, maxU uint64) {
	bits := uint(unsafe.Sizeof(T(0)) * 8)
	if bits >= 64 {
		return math.MinInt64, math.MaxInt64, math.MaxUint64
	}
	mask := (uint64(1) << bits) - 1
	maxS = int64(mask >> 1)
	minS = -maxS - 1
	return minS, maxS, mask
}

func spinStepF64[T SpinNumber](attrs SpinBoxAttrs[T], hasBounds bool) float64 {
	if attrs.Step > 0 {
		return float64(attrs.Step)
	}
	if spinIsFloat[T]() {
		if hasBounds && float64(attrs.Max)-float64(attrs.Min) <= 2.0 {
			return 0.1
		}
		return 1.0
	}
	return 1.0
}

func spinStepDecimals(step float64) int {
	if step <= 0 || math.IsNaN(step) || math.IsInf(step, 0) {
		return 0
	}
	s := strconv.FormatFloat(step, 'f', -1, 64)
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		dec := len(s) - dot - 1
		if dec > 6 {
			dec = 6
		}
		return dec
	}
	return 0
}

func formatSpinNumber[T SpinNumber](v T, decimals int) string {
	if spinIsFloat[T]() {
		fv := float64(v)
		if fv == 0 {
			fv = 0 // avoid "-0"
		}
		bitSize := 64
		if unsafe.Sizeof(T(0)) == 4 {
			bitSize = 32
		}
		if decimals > 0 {
			return strconv.FormatFloat(fv, 'f', decimals, bitSize)
		}
		return strconv.FormatFloat(fv, 'f', -1, bitSize)
	}
	if spinIsSigned[T]() {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatUint(uint64(v), 10)
}

func parseSpinNumber[T SpinNumber](s string, clampToBounds bool, hasBounds bool, minVal, maxVal T) (val T, inRange bool, ok bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false, false
	}
	if spinIsFloat[T]() {
		bitSize := 64
		if unsafe.Sizeof(T(0)) == 4 {
			bitSize = 32
		}
		f, err := strconv.ParseFloat(s, bitSize)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false, false
		}
		if f == 0 {
			f = 0
		}
		inRange = !hasBounds || (f >= float64(minVal) && f <= float64(maxVal))
		if clampToBounds && hasBounds {
			if f < float64(minVal) {
				f = float64(minVal)
			}
			if f > float64(maxVal) {
				f = float64(maxVal)
			}
		}
		return T(f), inRange, true
	}

	minS, maxS, maxU := spinIntBounds[T]()
	if spinIsSigned[T]() {
		v, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return 0, false, false
		}
		lo, hi := minS, maxS
		if hasBounds {
			if int64(minVal) > lo {
				lo = int64(minVal)
			}
			if int64(maxVal) < hi {
				hi = int64(maxVal)
			}
		}
		inRange = v >= lo && v <= hi
		if clampToBounds {
			if v < lo {
				v = lo
			}
			if v > hi {
				v = hi
			}
		} else if !inRange {
			return 0, false, true
		}
		return T(v), inRange, true
	}

	// Unsigned integer: accept negative input on commit so clamping floors cleanly at Min/0.
	if strings.HasPrefix(s, "-") {
		if _, err := strconv.ParseInt(s, 10, 64); err != nil {
			return 0, false, false
		}
		if clampToBounds {
			if hasBounds {
				return minVal, false, true
			}
			return 0, false, true
		}
		return 0, false, true
	}
	u, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return 0, false, false
	}
	lo, hi := uint64(0), maxU
	if hasBounds {
		if uint64(minVal) > lo {
			lo = uint64(minVal)
		}
		if uint64(maxVal) < hi {
			hi = uint64(maxVal)
		}
	}
	inRange = u >= lo && u <= hi
	if clampToBounds {
		if u < lo {
			u = lo
		}
		if u > hi {
			u = hi
		}
	} else if !inRange {
		return 0, false, true
	}
	return T(u), inRange, true
}

func stepSpinNumber[T SpinNumber](base T, mult int, attrs SpinBoxAttrs[T], hasBounds bool) T {
	stepF := spinStepF64(attrs, hasBounds)
	if spinIsFloat[T]() {
		next := float64(base) + stepF*float64(mult)
		roundDec := attrs.Decimals
		if roundDec <= 0 {
			roundDec = spinStepDecimals(stepF)
		}
		if roundDec >= 0 && roundDec <= 9 {
			pow := math.Pow10(roundDec)
			next = math.Round(next*pow) / pow
		}
		if next == 0 {
			next = 0
		}
		if hasBounds {
			if next < float64(attrs.Min) {
				next = float64(attrs.Min)
			}
			if next > float64(attrs.Max) {
				next = float64(attrs.Max)
			}
		}
		if unsafe.Sizeof(T(0)) == 4 {
			if next > math.MaxFloat32 {
				next = math.MaxFloat32
			}
			if next < -math.MaxFloat32 {
				next = -math.MaxFloat32
			}
		}
		return T(next)
	}

	minS, maxS, maxU := spinIntBounds[T]()
	if spinIsSigned[T]() {
		lo, hi := minS, maxS
		if hasBounds {
			if int64(attrs.Min) > lo {
				lo = int64(attrs.Min)
			}
			if int64(attrs.Max) < hi {
				hi = int64(attrs.Max)
			}
		}
		stepI := int64(1)
		if attrs.Step > 0 {
			stepI = int64(attrs.Step)
		}
		cur := int64(base)
		var next int64
		if mult > 0 {
			m := int64(mult)
			if stepI > 0 && m > math.MaxInt64/stepI {
				next = hi
			} else {
				delta := stepI * m
				if cur > hi-delta {
					next = hi
				} else {
					next = cur + delta
				}
			}
		} else if mult < 0 {
			m := int64(-mult)
			if stepI > 0 && m > math.MaxInt64/stepI {
				next = lo
			} else {
				delta := stepI * m
				if cur < lo+delta {
					next = lo
				} else {
					next = cur - delta
				}
			}
		} else {
			next = cur
		}
		if next < lo {
			next = lo
		}
		if next > hi {
			next = hi
		}
		return T(next)
	}

	// Unsigned saturation.
	lo, hi := uint64(0), maxU
	if hasBounds {
		if uint64(attrs.Min) > lo {
			lo = uint64(attrs.Min)
		}
		if uint64(attrs.Max) < hi {
			hi = uint64(attrs.Max)
		}
	}
	stepU := uint64(1)
	if attrs.Step > 0 {
		stepU = uint64(attrs.Step)
	}
	cur := uint64(base)
	var next uint64
	if mult > 0 {
		m := uint64(mult)
		if stepU > 0 && m > math.MaxUint64/stepU {
			next = hi
		} else {
			delta := stepU * m
			if cur > hi-delta {
				next = hi
			} else {
				next = cur + delta
			}
		}
	} else if mult < 0 {
		m := uint64(-mult)
		if stepU > 0 && m > math.MaxUint64/stepU {
			next = lo
		} else {
			delta := stepU * m
			if delta >= cur || cur-delta < lo {
				next = lo
			} else {
				next = cur - delta
			}
		}
	} else {
		next = cur
	}
	if next < lo {
		next = lo
	}
	if next > hi {
		next = hi
	}
	return T(next)
}

func clampSpinFromFloat[T SpinNumber](f float64, attrs SpinBoxAttrs[T], hasBounds bool) T {
	if spinIsFloat[T]() {
		if hasBounds {
			f = max(float64(attrs.Min), min(f, float64(attrs.Max)))
		}
		if unsafe.Sizeof(T(0)) == 4 {
			f = max(-math.MaxFloat32, min(f, math.MaxFloat32))
		}
		if f == 0 {
			f = 0
		}
		return T(f)
	}
	minS, maxS, maxU := spinIntBounds[T]()
	r := math.Round(f)
	if spinIsSigned[T]() {
		lo, hi := minS, maxS
		if hasBounds {
			lo = max(lo, int64(attrs.Min))
			hi = min(hi, int64(attrs.Max))
		}
		if r <= float64(lo) {
			return T(lo)
		}
		if r >= float64(hi) {
			return T(hi)
		}
		return T(int64(r))
	}
	lo, hi := uint64(0), maxU
	if hasBounds {
		lo = max(lo, uint64(attrs.Min))
		hi = min(hi, uint64(attrs.Max))
	}
	if r <= float64(lo) {
		return T(lo)
	}
	if r >= float64(hi) {
		return T(hi)
	}
	return T(uint64(r))
}

// SpinBoxStyled renders a numeric spin box using only literal supplied colors
// (never reads CurrentColorScheme). Accent in attrs is ignored.
func SpinBoxStyled[T SpinNumber](value *T, attrs SpinBoxAttrs[T], style SpinBoxStyle) bool {
	if value == nil {
		var zero T
		value = &zero
	}
	hasBounds := attrs.Max > attrs.Min

	// Match TextInput / CtrlTextInput vertical geometry pixel-for-pixel.
	var baseTI TextInputAttrs
	if attrs.Compact {
		baseTI = CtrlTextInputAttrs()
	} else {
		baseTI = DefaultTextInputAttrs()
	}
	if attrs.FontSize > 0 {
		baseTI.FontSize = attrs.FontSize
	}
	baseTI.MaxLines = 1
	baseTI.NoAutoFocus = !attrs.AutoFocus
	baseTI.NoUpDownLineEdges = true
	baseTI.Disabled = attrs.Disabled
	baseTI.ReadOnly = attrs.ReadOnly

	raw := TextInputConfigWithStyle(TextInputConfigFromAttrs(baseTI), style.Input)
	fallbackDisabledTrans := false
	if attrs.Disabled {
		if style.Input.DisabledText != (Vec4{}) {
			raw.TextColor = style.Input.DisabledText
		} else {
			fallbackDisabledTrans = true
		}
	}
	cfg := raw.withComfort()

	padSize := PadSize(cfg.Padding)
	boxH := cfg.FontSize + padSize[1]
	btnW := max(comfort(22), boxH*0.85)
	minW := attrs.MinWidth
	if minW <= 0 {
		minW = comfort(120)
	}
	maxW := attrs.MaxWidth
	if attrs.FixedWidth {
		maxW = minW
	}
	minSize := Vec2{minW, boxH}
	parent := GetAttrs()
	wlook := activeWidgetLook()
	cornerR := comfort(wlook.InputCorners)

	bg := style.Input.Background
	if attrs.Disabled && style.Input.DisabledBackground != (Vec4{}) {
		bg = style.Input.DisabledBackground
	} else if !attrs.Disabled && attrs.ReadOnly && style.Input.ReadOnlyBackground != (Vec4{}) {
		bg = style.Input.ReadOnlyBackground
	}

	resolveBorder := func(focused, hovered, invalid bool) (Vec4, f32, Vec4) {
		if attrs.Disabled {
			if style.Input.DisabledBorder != (Vec4{}) {
				return style.Input.DisabledBorder, 1, Vec4{}
			}
			return style.Input.Border, 1, Vec4{}
		}
		if invalid {
			errBdr := style.Input.ErrorBorder
			if errBdr == (Vec4{}) {
				errBdr = style.Input.Border
			}
			if focused {
				return errBdr, 1.5, errBdr
			}
			return errBdr, 1, Vec4{}
		}
		if focused {
			return style.FocusRing, 1.5, style.FocusRing
		}
		if hovered {
			return style.Input.HoveredBorder, 1, Vec4{}
		}
		return style.Input.Border, 1, Vec4{}
	}

	var changed bool
	shellAttrs := Attrs(
		Row,
		CrossMid,
		Corners(cornerR),
		BackgroundVec(bg),
		MinSizeVec(minSize),
		MaxSizeVec(Vec2{maxW, boxH}),
		Clip,
		BorderWidth(1),
		BorderColorVec(style.Input.Border),
	)
	if !attrs.FixedWidth && maxW == 0 {
		shellAttrs = AttrsWith(shellAttrs, Expand)
		if parent.Row {
			shellAttrs = AttrsWith(shellAttrs, Grow(1))
		}
	}
	if fallbackDisabledTrans {
		shellAttrs = AttrsWith(shellAttrs, Trans(0.55))
	}

	Container(shellAttrs, func() {
		st := Use[spinBoxState[T]]("spinbox-state")

		// Sync external value mutations (or initial mount) into draft buffer.
		if !st.hasLastValue || *value != st.lastValue {
			st.draft = formatSpinNumber(*value, attrs.Decimals)
			st.dirty = false
			st.invalid = false
			st.lastValue = *value
			st.hasLastValue = true
		}

		applyValue := func(next T, updateDraft bool) {
			if next != *value {
				*value = next
				changed = true
			}
			st.lastValue = *value
			if updateDraft {
				st.draft = formatSpinNumber(*value, attrs.Decimals)
				st.dirty = false
				st.invalid = false
			}
		}

		commitDraft := func() {
			if !st.dirty {
				return
			}
			if parsed, _, ok := parseSpinNumber[T](st.draft, true, hasBounds, attrs.Min, attrs.Max); ok {
				applyValue(parsed, true)
			} else {
				st.draft = formatSpinNumber(*value, attrs.Decimals)
				st.dirty = false
				st.invalid = false
			}
		}

		stepBy := func(mult int) {
			if attrs.Disabled || attrs.ReadOnly || mult == 0 {
				return
			}
			base := *value
			if st.dirty {
				if parsed, _, ok := parseSpinNumber[T](st.draft, false, false, 0, 0); ok {
					base = parsed
				}
			}
			next := stepSpinNumber(base, mult, attrs, hasBounds)
			applyValue(next, true)
			RequestNextFrame()
		}

		shellFocused := !attrs.Disabled && st.inputId != nil && IdHasFocus(st.inputId)
		shellHovered := !attrs.Disabled && IsHovered()

		// Focused + hovered wheel nudges value without scrolling parent.
		if !attrs.Disabled && !attrs.ReadOnly && shellFocused && shellHovered {
			if dy := GetFrameInput().Scroll[1]; dy != 0 {
				GetFrameInput().Scroll[1] = 0
				if Absf32(dy) >= 12 {
					dir := 1
					if dy > 0 {
						dir = -1
					}
					stepBy(dir)
					st.wheelAccum = 0
				} else {
					st.wheelAccum += dy
					for st.wheelAccum <= -16 {
						stepBy(1)
						st.wheelAccum += 16
					}
					for st.wheelAccum >= 16 {
						stepBy(-1)
						st.wheelAccum -= 16
					}
				}
			}
		} else {
			st.wheelAccum = 0
		}

		bdr, bdrW, haloBase := resolveBorder(shellFocused, shellHovered, st.invalid)
		ModAttrs(BorderWidth(bdrW), BorderColorVec(bdr))

		size := GetResolvedSize()
		if size == (Vec2{}) {
			size = minSize
		}
		if shellFocused && !attrs.Disabled && wlook.InputFocusHalo && haloBase[3] > 0 && size[0] > 4 && size[1] > 4 {
			halo := haloBase
			halo[3] *= 0.16
			Element(Attrs(NoAnimate, ClickThrough, Float(1, 1), FixSize(size[0]-2, size[1]-2),
				Corners(max(0, cornerR-1)), BorderWidth(2), BorderColorVec(halo)))
		}
		if baseTI.Depth > 0 {
			topH := min(f32(16), f32(6)*baseTI.Depth)
			inset := style.Input.Inset
			topA := min(f32(1), inset[3]*baseTI.Depth)
			Element(Attrs(NoAnimate, ClickThrough, Float(0, 0), FixSize(size[0], topH),
				Background(inset[0], inset[1], inset[2], topA), Grad(0, 0, 0, -topA)))
		}

		unitColor := style.UnitText
		if attrs.Disabled {
			unitColor = raw.TextColor
		} else if unitColor[3] == 0 {
			unitColor = style.Input.Text
			unitColor[3] *= 0.65
		}

		if attrs.Prefix != "" {
			Container(Attrs(Row, CrossMid, Pad4(0, 0, 0, cfg.Padding[PAD_LEFT]), Cursor(CursorDefault)), func() {
				Label(attrs.Prefix, FontSize(cfg.FontSize), TextColorVec(unitColor))
			})
		}

		innerRaw := raw
		if innerRaw.Padding == (Vec4{}) {
			innerRaw.Padding = innerRaw.withDefaults().Padding
		}
		if attrs.Prefix != "" {
			innerRaw.Padding[PAD_LEFT] *= 0.45
		}
		innerRaw.Padding[PAD_RIGHT] *= 0.45
		innerCfg := innerRaw.withComfort()

		Container(Attrs(Focusable, Grow(1), Expand, MinHeight(boxH), MaxHeight(boxH), PadVec(innerCfg.Padding), Clip), func() {
			st.inputId = CurrentId()

			act, req := ProcessAccessAction(AccessFocus|AccessIncrement|AccessDecrement|AccessSetValue, attrs.Disabled || attrs.ReadOnly)
			if req {
				switch act.Kind {
				case AccessIncrement:
					stepBy(1)
				case AccessDecrement:
					stepBy(-1)
				case AccessSetValue:
					if !math.IsNaN(float64(act.Value)) && !math.IsInf(float64(act.Value), 0) {
						applyValue(clampSpinFromFloat(float64(act.Value), attrs, hasBounds), true)
					}
				}
			}

			// Handle commit on focus loss and spin-specific keys BEFORE
			// ProcessTextInput so ProcessTextInput runs exactly once per frame
			// and immediately lays out any updated st.draft.
			if !attrs.Disabled && HasFocus() {
				fi := GetFrameInput()
				mods := GetInputState().Modifiers
				switch fi.Key {
				case KeyUp:
					if !attrs.ReadOnly && mods&^ModShift == 0 {
						mult := 1
						if mods&ModShift != 0 {
							mult = 10
						}
						stepBy(mult)
						ShowFocusIndicator()
						fi.Key = KeyCodeNone
					}
				case KeyDown:
					if !attrs.ReadOnly && mods&^ModShift == 0 {
						mult := 1
						if mods&ModShift != 0 {
							mult = 10
						}
						stepBy(-mult)
						ShowFocusIndicator()
						fi.Key = KeyCodeNone
					}
				case KeyEnter:
					if mods == 0 {
						commitDraft()
						fi.Key = KeyCodeNone
						RequestNextFrame()
					}
				case KeyEscape:
					if st.dirty && mods == 0 {
						st.draft = formatSpinNumber(*value, attrs.Decimals)
						st.dirty = false
						st.invalid = false
						fi.Key = KeyCodeNone
						RequestNextFrame()
					}
				}
			} else if st.lastFocus && !HasFocus() {
				commitDraft()
			}

			prevDraft := st.draft
			tiSt := ProcessTextInput(&st.draft, innerRaw)
			if st.draft != prevDraft {
				st.dirty = true
				parsed, inRange, ok := parseSpinNumber[T](st.draft, false, hasBounds, attrs.Min, attrs.Max)
				if !ok {
					// Partial tokens like "-", ".", "-." are transiently incomplete, not hard errors until commit unless clearly non-numeric.
					trim := strings.TrimSpace(st.draft)
					st.invalid = trim != "" && trim != "-" && trim != "+" && trim != "." && trim != "-."
				} else {
					st.invalid = false
					if inRange {
						applyValue(parsed, false)
					}
				}
			}
			st.lastFocus = tiSt.HasFocus

			// Stamp semantic "spinbutton" accessibility attributes.
			stepF := float32(spinStepF64(attrs, hasBounds))
			var minF, maxF float32
			if hasBounds {
				minF, maxF = float32(attrs.Min), float32(attrs.Max)
			} else {
				if spinIsSigned[T]() {
					minF, maxF = -1e9, 1e9
				} else {
					minF, maxF = 0, 1e9
				}
			}
			NextAccessRole("spinbutton")
			NextAccessEditable(!attrs.ReadOnly, false)
			NextAccessDisabled(attrs.Disabled)
			NextAccessValue(st.draft)
			NextAccessRange(float32(*value), minF, maxF, stepF)
			AssignAccessDefault()

			DrawTextInputPlain(tiSt, innerCfg)
		})

		if attrs.Unit != "" {
			Container(Attrs(Row, CrossMid, Pad4(0, cfg.Padding[PAD_RIGHT]*0.7, 0, 2), Cursor(CursorDefault)), func() {
				Label(attrs.Unit, FontSize(cfg.FontSize*0.92), TextColorVec(unitColor))
			})
		}

		// Stepper '-' and '+' buttons (non-focusable so SpinBox is one Tab stop).
		atMin := hasBounds && *value <= attrs.Min
		if !hasBounds && !spinIsSigned[T]() && *value == 0 {
			atMin = true
		}
		atMax := hasBounds && *value >= attrs.Max

		renderStepper := func(dir int, ico IconGlyph, label string, atBound bool) {
			Element(Attrs(FixWidth(1), Expand, BackgroundVec(style.Divider)))
			disabled := attrs.Disabled || attrs.ReadOnly || atBound
			cursor := CursorPointer
			if disabled {
				cursor = CursorDefault
			}
			Container(Attrs(FixSize(btnW, boxH), Center, Cursor(cursor)), func() {
				act, req := ProcessAccessAction(AccessPress, disabled)
				NextAccessRole("button")
				NextAccessLabel(label)
				NextAccessDisabled(disabled)
				AssignAccess()

				if req && act.Kind == AccessPress && !disabled {
					stepBy(dir)
					RequestStabilize()
				}

				type stepperTouch struct {
					id uint32
				}
				tp := Use[stepperTouch]("spin-touch")

				active := false
				triggered := false
				if !disabled {
					if tp.id != 0 {
						if _, ok := TouchById(tp.id); ok {
							active = true
						} else {
							tp.id = 0
						}
					}
					if tp.id == 0 && IsTouched() {
						if ids := TouchingIds(nil); len(ids) > 0 {
							tp.id = ids[0]
							active = true
							triggered = true
						}
					}

					if tp.id == 0 && !GetInputState().MouseFromTouch {
						wasActive := IsActive()
						var clicked bool
						if GetInputState().MouseButton == MousePrimary || wasActive {
							clicked = PressAction()
						}
						nowActive := IsActive()
						active = nowActive
						if !wasActive && (nowActive || clicked) {
							triggered = true
						}
					}

					if triggered {
						if st.inputId != nil {
							FocusImmediateOn(st.inputId)
						}
						stepBy(dir)
						if active {
							st.repeatDir = dir
							st.repeatStart = FrameTime()
							st.repeatLast = st.repeatStart
							RequestNextFrameAfter(400 * time.Millisecond)
						} else {
							st.repeatDir = 0
						}
						RequestStabilize()
					} else if active && (tp.id != 0 || IsHovered()) && st.repeatDir == dir {
						now := FrameTime()
						elapsed := now.Sub(st.repeatStart)
						if elapsed >= 400*time.Millisecond {
							if now.Sub(st.repeatLast) >= 65*time.Millisecond {
								stepBy(dir)
								st.repeatLast = now
								RequestStabilize()
							}
							rem := 65*time.Millisecond - now.Sub(st.repeatLast)
							if rem < time.Millisecond {
								rem = time.Millisecond
							}
							RequestNextFrameAfter(rem)
						} else {
							RequestNextFrameAfter(400*time.Millisecond - elapsed)
						}
					} else if !active && st.repeatDir == dir {
						st.repeatDir = 0
					}
				} else {
					tp.id = 0
					if st.repeatDir == dir {
						st.repeatDir = 0
					}
				}

				if !disabled {
					if active {
						ModAttrs(BackgroundVec(style.ButtonPressed))
					} else if IsHovered() {
						ModAttrs(BackgroundVec(style.ButtonHovered))
					}
				}
				icoColor := style.ButtonText
				if disabled {
					icoColor = style.ButtonDisabled
				}
				Icon(ico, FontSize(cfg.FontSize*0.88), TextColorVec(icoColor))
			})
		}

		renderStepper(-1, IcoMinus, "Decrement", atMin)
		renderStepper(1, IcoPlus, "Increment", atMax)
	})

	return changed
}
