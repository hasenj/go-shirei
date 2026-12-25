package widgets

import (
	"fmt"
	"math"
	"time"

	"go.hasen.dev/generic"

	. "go.hasen.dev/shirei"
)

// ProgressBarAttrs configures ProgressBarExt and ProgressBarStyled.
type ProgressBarAttrs struct {
	Width         f32  // track width; zero → 140
	Height        f32  // track height; zero → 8
	Fill          Vec4 // completed portion; zero → scheme fill
	Track         Vec4 // remaining portion; zero → muted surface
	Label         string
	Indeterminate bool // true → sliding pill animation; also activated when frac < 0
}

// ProgressBar paints a horizontal bar for frac in [0, 1], or an animated
// indeterminate bar when frac < 0.
func ProgressBar(frac f32) {
	ProgressBarExt(frac, ProgressBarAttrs{})
}

// ProgressBarExt paints a progress bar with size/color/label/indeterminate
// overrides resolved against CurrentColorScheme.
func ProgressBarExt(frac f32, attrs ProgressBarAttrs) {
	style := CurrentColorScheme.Progress
	if attrs.Fill != (Vec4{}) {
		style.Fill = attrs.Fill
	}
	if attrs.Track != (Vec4{}) {
		style.Track = attrs.Track
	}
	ProgressBarStyled(frac, attrs, style)
}

// ProgressBarStyled uses literal paint; Fill and Track overrides in attrs are ignored.
// The optional label inherits its container's text color.
func ProgressBarStyled(frac f32, attrs ProgressBarAttrs, style ProgressStyle) {
	indeterminate := attrs.Indeterminate || frac < 0

	w := attrs.Width
	if w == 0 {
		w = 140
	}
	h := attrs.Height
	if h == 0 {
		h = activeWidgetLook().ProgressHeight
	}
	// Height × comfort (bar thickness); width stays layout.
	h = comfort(h)
	corners := h * 0.5

	Container(Attrs(Row, CrossMid, Gap(8)), func() {
		NextAccessRole("progressbar")
		if indeterminate {
			NextAccessValue("indeterminate")
		} else {
			generic.Clamp(0, &frac, 1)
			NextAccessValue(fmt.Sprintf("%g", frac))
		}
		AssignAccess()

		Container(Attrs(FixWidth(w), FixHeight(h), Corners(corners), BackgroundVec(style.Track), NoAnimate, Clip), func() {
			if indeterminate {
				RequestNextFrame()
				start := UseWithInit[time.Time]("progress-start", func() *time.Time {
					t := FrameTime()
					return &t
				})
				elapsed := FrameTime().Sub(*start).Seconds()
				if elapsed < 0 {
					elapsed = 0
				}
				const cycle = 1.4
				t := math.Mod(elapsed/cycle, 1.0)
				u := f32(t * t * (3 - 2*t))
				pillW := max(h*2, w*f32(0.28+0.12*math.Sin(math.Pi*t)))
				if pillW > w {
					pillW = w
				}
				x := -pillW + (w+pillW)*u
				Element(Attrs(Float(x, 0), FixSize(pillW, h), Corners(corners), BackgroundVec(style.Fill), NoAnimate))
			} else {
				Element(Attrs(FixWidth(w*frac), FixHeight(h), Corners(corners), BackgroundVec(style.Fill), NoAnimate))
			}
		})
		if attrs.Label != "" {
			Label(attrs.Label, FontSize(11), FontWeight(WeightMedium))
		}
	})
}
