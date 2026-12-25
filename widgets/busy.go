package widgets

import (
	"math"
	"time"

	. "go.hasen.dev/shirei"
)

// Busy helpers draw lightweight activity indicators. Each call keeps the
// frame loop alive with RequestNextFrame while the indicator is painted so
// the phase advances even when nothing else is dirty.

// busyPhase returns a cycling index in [0, n) based on the current frame time.
func busyPhase(n int, period time.Duration) int {
	if n <= 0 {
		return 0
	}
	if period <= 0 {
		period = 200 * time.Millisecond
	}
	return int(FrameTime().UnixMilli()/int64(period/time.Millisecond)) % n
}

// BusyDots paints a fixed-width sliding ellipsis: the dots walk through a
// 5-cell mono field so layout width stays stable.
//
//	"..   " → "...  " → " ... " → "  ..." → " . .." (then wraps)
//
// Optional TextStyleFns style the glyph (font size, color).
func BusyDots(style ...TextStyleFn) {
	RequestNextFrame()
	const cells = 5
	frames := []string{
		"..   ",
		"...  ",
		" ... ",
		"  ...",
		"   ..",
		".   .",
	}
	_ = cells
	s := frames[busyPhase(len(frames), 180*time.Millisecond)]
	fns := append([]TextStyleFn{
		Fonts(Monospace...),
		FontSize(12),
	}, style...)
	Label(s, fns...)
}

// BusyBraille paints a classic braille spinner (⠋⠙⠹…). Mono, fixed width.
func BusyBraille(style ...TextStyleFn) {
	RequestNextFrame()
	frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	s := frames[busyPhase(len(frames), 90*time.Millisecond)]
	fns := append([]TextStyleFn{
		Fonts(Monospace...),
		FontSize(12),
	}, style...)
	Label(s, fns...)
}

// BusySlash paints a rotating ASCII spinner: | / - \.
func BusySlash(style ...TextStyleFn) {
	RequestNextFrame()
	frames := []string{"|", "/", "-", "\\"}
	s := frames[busyPhase(len(frames), 120*time.Millisecond)]
	fns := append([]TextStyleFn{
		Fonts(Monospace...),
		FontSize(12),
	}, style...)
	Label(s, fns...)
}

// BusyPulse paints a three-dot pulse that grows and shrinks: . → .. → ... → ..
func BusyPulse(style ...TextStyleFn) {
	RequestNextFrame()
	frames := []string{".  ", ".. ", "...", ".. ", ".  ", "   "}
	s := frames[busyPhase(len(frames), 200*time.Millisecond)]
	fns := append([]TextStyleFn{
		Fonts(Monospace...),
		FontSize(12),
	}, style...)
	Label(s, fns...)
}

// SpinnerAttrs configures SpinnerExt and SpinnerStyled.
type SpinnerAttrs struct {
	Size  f32    // outer diameter in design units (× comfort); zero → 16
	Color Vec4   // active color; zero → CurrentColorScheme.Progress.Fill
	Track Vec4   // background dot color; zero in Ext → subtle 18% alpha tint of Color (literal in Styled)
	Label string // optional trailing status text (inherits surrounding text style)
}

// Spinner renders a graphical 8-dot orbital activity indicator using the active
// color scheme's progress fill color.
func Spinner() {
	SpinnerExt(SpinnerAttrs{})
}

// SpinnerWithTone renders a Spinner tinted with the semantic tone's solid color.
func SpinnerWithTone(role ToneRole) {
	SpinnerExt(SpinnerAttrs{Color: ToneFor(role).Solid})
}

// SpinnerExt renders a Spinner with explicit attributes resolved against
// CurrentColorScheme.
func SpinnerExt(attrs SpinnerAttrs) {
	color := attrs.Color
	if color == (Vec4{}) {
		color = CurrentColorScheme.Progress.Fill
	}
	track := attrs.Track
	if track == (Vec4{}) {
		track = Vec4{color[0], color[1], color[2], color[3] * 0.18}
	}
	SpinnerStyled(attrs, color, track)
}

func blendSpinnerDot(track, color Vec4, weight f32) Vec4 {
	if weight <= 0 {
		return track
	}
	if weight >= 1 {
		return color
	}
	if track[3] <= 0 {
		return Vec4{color[0], color[1], color[2], color[3] * weight}
	}
	if track[0] == color[0] && track[1] == color[1] && track[2] == color[2] {
		return Vec4{color[0], color[1], color[2], track[3] + (color[3]-track[3])*weight}
	}
	h0, h1 := track[0], color[0]
	if track[1] < 2 {
		h0 = h1
	} else if color[1] < 2 {
		h1 = h0
	}
	dh := h1 - h0
	if dh > 180 {
		dh -= 360
	} else if dh < -180 {
		dh += 360
	}
	h := h0 + dh*weight
	if h < 0 {
		h += 360
	} else if h >= 360 {
		h -= 360
	}
	return Vec4{
		h,
		track[1] + (color[1]-track[1])*weight,
		track[2] + (color[2]-track[2])*weight,
		track[3] + (color[3]-track[3])*weight,
	}
}

// SpinnerStyled renders a graphical 8-dot orbital spinner using only literal
// supplied colors. Color and Track overrides in attrs are ignored.
func SpinnerStyled(attrs SpinnerAttrs, color, track Vec4) {
	RequestNextFrame()

	sz := attrs.Size
	if sz <= 0 {
		sz = 16
	}
	sz = comfort(sz)
	dotD := max(f32(2), Roundf32(sz*0.22))
	radius := max(f32(0), (sz-dotD)*0.5)
	center := (sz - dotD) * 0.5
	dotCorner := dotD * 0.5

	Container(Attrs(Row, CrossMid, Gap(8), NoAnimate), func() {
		NextAccessRole("progressbar")
		if attrs.Label != "" {
			NextAccessValue(attrs.Label)
		} else {
			NextAccessValue("busy")
		}
		AssignAccess()

		Container(Attrs(FixSize(sz, sz), NoAnimate), func() {
			start := UseWithInit[time.Time]("spinner-start", func() *time.Time {
				t := FrameTime()
				return &t
			})
			elapsed := FrameTime().Sub(*start).Seconds()
			if elapsed < 0 {
				elapsed = 0
			}
			const period = 0.85
			head := f32(math.Mod(elapsed/period, 1.0) * 8.0)

			const dots = 8
			for i := 0; i < dots; i++ {
				theta := float64(i)*(2*math.Pi/dots) - math.Pi/2
				x := Roundf32(center + radius*f32(math.Cos(theta)))
				y := Roundf32(center + radius*f32(math.Sin(theta)))
				dist := f32(math.Mod(float64(head-f32(i)+dots), dots))
				w := max(f32(0), 1.0-dist/5.5)
				dotColor := blendSpinnerDot(track, color, w*w)
				Element(Attrs(Float(x, y), FixSize(dotD, dotD), Corners(dotCorner), BackgroundVec(dotColor), NoAnimate))
			}
		})

		if attrs.Label != "" {
			Label(attrs.Label, FontSize(comfort(12)), FontWeight(WeightMedium))
		}
	})
}
