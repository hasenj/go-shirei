package widgets

import (
	. "go.hasen.dev/shirei"
)

// WidgetLook controls the shared geometry, density, and label weight of stock widgets.
// Start from DefaultWidgetLook() and edit fields; zero corner radii produce square (0pt) corners.
// Assign CurrentWidgetLook or call SetWidgetLook on the UI thread before building widgets.
// ColorScheme controls paint independently; switching ColorScheme does not alter WidgetLook.
type WidgetLook struct {
	// PadScale multiplies control padding across regular buttons, text inputs,
	// segmented controls, menus, and tabs (default 1.0; CompactWidgetLook uses 0.84).
	PadScale f32

	// ButtonCornerScale multiplies a button's TextSize to compute its corner radius
	// (default 0.5 → 6pt at 12pt text; 0 produces square corners).
	ButtonCornerScale f32

	// ButtonPushDown is the resting bottom lip / press travel for DefaultButtonLook.
	// Zero renders modern flat faces; positive values (e.g. 1.0) render tactile raised faces.
	ButtonPushDown f32

	// ButtonWeight is the font weight for button labels when unset by callers (default WeightMedium).
	ButtonWeight Weight

	// InputCorners is the corner radius for TextInput and TextArea fields in design units
	// (default 6; 0 produces square corners).
	InputCorners f32

	// InputFocusHalo draws a soft translucent inner glow ring inside focused text fields.
	InputFocusHalo bool

	// CheckSize is the default CheckBox square side length in design units (default 16).
	CheckSize f32

	// CheckCornerScale multiplies CheckBox size for its corner radius (default 0.28; 0 is square).
	CheckCornerScale f32

	// RadioSize is the default OptionButton circle diameter in design units (default 16).
	RadioSize f32

	// SwitchHeight is the default ToggleSwitch track height in design units (default 20).
	SwitchHeight f32

	// SegmentedCorners is the default outer corner radius for SegmentedControl in design units
	// (default 7; 0 produces square corners).
	SegmentedCorners f32

	// MenuCorners is the outer corner radius of dropdown menus and PopupPanels in design units
	// (default 8; 0 produces square corners).
	MenuCorners f32

	// MenuItemCorners is the corner radius of inset MenuItem rows in design units
	// (default 5; 0 produces square corners).
	MenuItemCorners f32

	// SliderBarHeight and SliderHandleRadius set default Slider track and thumb metrics (defaults 5 and 8).
	SliderBarHeight    f32
	SliderHandleRadius f32

	// ProgressHeight is the default ProgressBar track height in design units (default 7).
	ProgressHeight f32
}

// DefaultWidgetLook returns the crisp modern desktop and mobile geometry preset.
func DefaultWidgetLook() WidgetLook {
	return WidgetLook{
		PadScale:           1.0,
		ButtonCornerScale:  0.5,
		ButtonPushDown:     0,
		ButtonWeight:       WeightMedium,
		InputCorners:       6,
		InputFocusHalo:     true,
		CheckSize:          16,
		CheckCornerScale:   0.28,
		RadioSize:          16,
		SwitchHeight:       20,
		SegmentedCorners:   7,
		MenuCorners:        8,
		MenuItemCorners:    5,
		SliderBarHeight:    5,
		SliderHandleRadius: 8,
		ProgressHeight:     7,
	}
}

// PillWidgetLook returns a soft, rounded stadium-pill geometry preset.
func PillWidgetLook() WidgetLook {
	look := DefaultWidgetLook()
	look.ButtonCornerScale = 1.5
	look.InputCorners = 999
	look.CheckCornerScale = 0.36
	look.SegmentedCorners = 999
	look.MenuCorners = 12
	look.MenuItemCorners = 8
	look.ProgressHeight = 8
	return look
}

// TactileWidgetLook returns a physical keycap-inspired preset with raised button lips.
func TactileWidgetLook() WidgetLook {
	look := DefaultWidgetLook()
	look.ButtonCornerScale = 0.45
	look.ButtonPushDown = 1.0
	look.ButtonWeight = WeightSemibold
	look.InputCorners = 5
	look.SegmentedCorners = 6
	return look
}

// CompactWidgetLook returns a tighter, high-density geometry preset for inspector and studio tools.
func CompactWidgetLook() WidgetLook {
	look := DefaultWidgetLook()
	look.PadScale = 0.84
	look.ButtonCornerScale = 0.38
	look.InputCorners = 4
	look.CheckSize = 14
	look.CheckCornerScale = 0.25
	look.RadioSize = 14
	look.SwitchHeight = 18
	look.SegmentedCorners = 5
	look.MenuCorners = 6
	look.MenuItemCorners = 4
	look.SliderBarHeight = 4
	look.SliderHandleRadius = 7
	look.ProgressHeight = 6
	return look
}

// CurrentWidgetLook is the active application-wide geometry preset.
var CurrentWidgetLook = DefaultWidgetLook()

// SetWidgetLook applies look immediately and requests a frame when metrics change.
// Call on the UI thread or under the frame lock.
func SetWidgetLook(look WidgetLook) {
	if CurrentWidgetLook != look {
		CurrentWidgetLook = look
		RequestNextFrame()
	}
}

func activeWidgetLook() WidgetLook {
	if CurrentWidgetLook == (WidgetLook{}) {
		return DefaultWidgetLook()
	}
	d := DefaultWidgetLook()
	l := CurrentWidgetLook
	if l.PadScale <= 0 {
		l.PadScale = d.PadScale
	}
	if l.ButtonCornerScale < 0 {
		l.ButtonCornerScale = 0
	}
	if l.ButtonWeight == 0 {
		l.ButtonWeight = d.ButtonWeight
	}
	if l.InputCorners < 0 {
		l.InputCorners = 0
	}
	if l.CheckSize <= 0 {
		l.CheckSize = d.CheckSize
	}
	if l.CheckCornerScale < 0 {
		l.CheckCornerScale = 0
	}
	if l.RadioSize <= 0 {
		l.RadioSize = d.RadioSize
	}
	if l.SwitchHeight <= 0 {
		l.SwitchHeight = d.SwitchHeight
	}
	if l.SegmentedCorners < 0 {
		l.SegmentedCorners = 0
	}
	if l.MenuCorners < 0 {
		l.MenuCorners = 0
	}
	if l.MenuItemCorners < 0 {
		l.MenuItemCorners = 0
	}
	if l.SliderBarHeight <= 0 {
		l.SliderBarHeight = d.SliderBarHeight
	}
	if l.SliderHandleRadius <= 0 {
		l.SliderHandleRadius = d.SliderHandleRadius
	}
	if l.ProgressHeight <= 0 {
		l.ProgressHeight = d.ProgressHeight
	}
	return l
}
