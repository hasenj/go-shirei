// Theme demo: switch color palettes, dark mode, widget geometry looks, semantic tones, and popups.
//
//	go run .                              # GUI
//	go run . --png out.png                # headless frame
//	go run . --warm --png warm.png
//	go run . --dark                       # cool dark
//	go run . --dark --warm                # warm dark
//	go run . --preset nordic --dark       # nordic dark
//	go run . --preset terracotta --look pill
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	app "go.hasen.dev/shirei/app"

	. "go.hasen.dev/shirei"
	. "go.hasen.dev/shirei/widgets"
)

func scrollDemoRows() {
	for i := 0; i < 30; i++ {
		Container(Attrs(Pad2(4, 6)), func() {
			Label(fmt.Sprintf("Row %d", i))
		})
	}
}

var filterableMenuItems = []string{
	"piano",
	"shirei/examples/piano",
	"git_history",
	"fontviewer",
	"ferry",
	"theme",
	"layout",
	"kanban",
	"color-picker",
	"text-fields",
	"image-viewer",
	"split-panes",
	"toast",
	"synthpad",
}

var idleText = "Text, caret, and selection follow the scheme"
var focusedText = "focused, per-input meadow accent"
var pathText = "."
var modalName = ""
var modalEmail = ""
var showModal = false
var checkedAqua = true
var checkedMeadow = true
var uncheckedA = false
var uncheckedB = false
var toggleOff = false
var toggleOn = true
var radioOpt = "A"
var segOpt = 10
var presetName = "slate"
var lookName = "crisp"
var warmScheme bool
var darkScheme bool
var sliderValue float32 = .65
var areaText = "A multiline field follows the same input style.\nSelect text, then switch schemes or widget looks."
var logRing = NewTextRing(4096)

func init() {
	for i := range 20 {
		logRing.AppendLine(fmt.Sprintf("Log entry %02d — select text or hover to copy", i+1))
	}
}

var toolbarChecked = true
var customCheckStyle = SelectionStyleWithAccent(LightColorScheme().CheckBox, Vec4{280, 50, 45, 1})
var customButtonStyle = ButtonStyle{
	Normal: ButtonPaint{
		Background: Vec4{280, 35, 92, 1}, Text: Vec4{280, 45, 24, 1},
		Border: Vec4{280, 30, 72, 1}, Elevation: Vec4{280, 30, 82, 1},
	},
	Hovered: ButtonPaint{
		Background: Vec4{280, 40, 96, 1}, Text: Vec4{280, 45, 22, 1},
		Border: Vec4{280, 35, 65, 1}, Elevation: Vec4{280, 30, 82, 1},
	},
	Pressed: ButtonPaint{
		Background: Vec4{280, 35, 86, 1}, Text: Vec4{280, 45, 22, 1},
		Border: Vec4{280, 35, 62, 1}, Elevation: Vec4{280, 30, 82, 1},
	},
	Disabled: ButtonPaint{
		Background: Vec4{280, 10, 92, 1}, Text: Vec4{280, 10, 55, 1},
		Border: Vec4{280, 10, 82, 1}, Elevation: Vec4{280, 10, 88, 1},
	},
}

func applySelectedTheme() {
	switch presetName {
	case "warm":
		SetLightColorScheme(WarmColorScheme())
		SetDarkColorScheme(WarmDarkColorScheme())
	case "nordic":
		SetLightColorScheme(NordicColorScheme())
		SetDarkColorScheme(NordicDarkColorScheme())
	case "terracotta":
		SetLightColorScheme(TerracottaColorScheme())
		SetDarkColorScheme(TerracottaDarkColorScheme())
	case "violet":
		SetLightColorScheme(VioletColorScheme())
		SetDarkColorScheme(VioletDarkColorScheme())
	default:
		SetLightColorScheme(LightColorScheme())
		SetDarkColorScheme(DarkColorScheme())
	}
	SetDarkMode(darkScheme)

	switch lookName {
	case "pill":
		SetWidgetLook(PillWidgetLook())
	case "tactile":
		SetWidgetLook(TactileWidgetLook())
	case "compact":
		SetWidgetLook(CompactWidgetLook())
	default:
		SetWidgetLook(DefaultWidgetLook())
	}
}

func RootView() {
	applySelectedTheme()

	ModAttrs(UseSurface(SurfaceCanvas))
	Container(Attrs(Viewport, Pad(26), Gap(18)), func() {
		ScrollOnInput()
		ScrollBars()
		width := GetContentWidth()

		// Palette & Geometry switcher bar
		Container(Attrs(UseSurface(SurfacePanel), Expand, Pad(14), Gap(10), Corners(10), BorderWidth(1)), func() {
			Container(Attrs(Row, Wrap, CrossMid, Gap(12)), func() {
				Label("Palette", FontSize(11), FontWeight(WeightSemibold), MutedText)
				seg := DefaultSegmentedControlAttrs()
				seg.MinCellWidth = 64
				seg.CellPadH = 10
				SegmentedControlExt(&presetName, seg, func() {
					SegmentedCell("Slate", "slate")
					SegmentedCell("Warm", "warm")
					SegmentedCell("Nordic", "nordic")
					SegmentedCell("Clay", "terracotta")
					SegmentedCell("Violet", "violet")
				})
				Filler(1)
				NextAccessName("dark_scheme")
				wasDark := darkScheme
				CheckBox(&darkScheme, "Dark mode")
				if darkScheme != wasDark {
					RequestNextFrame()
				}
			})
			HDivider()
			Container(Attrs(Row, Wrap, CrossMid, Gap(12)), func() {
				Label("Geometry", FontSize(11), FontWeight(WeightSemibold), MutedText)
				seg := DefaultSegmentedControlAttrs()
				seg.MinCellWidth = 62
				seg.CellPadH = 10
				SegmentedControlExt(&lookName, seg, func() {
					SegmentedCell("Crisp", "crisp")
					SegmentedCell("Pill", "pill")
					SegmentedCell("Tactile", "tactile")
					SegmentedCell("Compact", "compact")
				})
				Filler(1)
				Label("Switch palettes and geometry live", FontSize(11), SubtleText)
			})
		})

		// Toolbar + semantic button roles
		Container(Attrs(UseSurface(SurfaceToolbar), Expand, Pad(14), Gap(10), Corners(10), BorderWidth(1)), func() {
			Container(Attrs(Row, CrossMid, Gap(8)), func() {
				Icon(IcoLayoutGrid, FontSize(15))
				Label("Documents", FontSize(13), FontWeight(WeightSemibold))
				Badge(NoIcon, "14 synced", ToneSuccess)
				Badge(NoIcon, "2 pending", ToneWarning)
				Filler(1)
				CheckBox(&toolbarChecked, "Show archived")
			})
			Container(Attrs(Row, Wrap, CrossMid, Gap(8)), func() {
				NextButtonType(ButtonPrimary)
				Button(IcoCircleCheck, "Save")
				Button(NoIcon, "Default")
				NextButtonType(ButtonSubtle)
				Button(IcoCopy, "Subtle")
				NextButtonType(ButtonGhost)
				Button(IcoRefreshCw, "Ghost")
				NextButtonType(ButtonDestructive)
				Button(NoIcon, "Delete")
				NextButtonType(ButtonGhost)
				Button(IcoSearch, "")
				NextButtonType(ButtonPrimary)
				NextButtonDisabled(true)
				Button(NoIcon, "Unavailable")
			})
		})

		// Semantic tone callout banner & badges
		Container(Attrs(UseTone(ToneAccent), Row, Wrap, CrossMid, Expand, Pad2(10, 14), Gap(8), Corners(8), BorderWidth(1)), func() {
			Icon(IcoInfo, FontSize(14))
			Label("Semantic tones pair soft tinted surfaces with readable ink.", FontSize(12))
			Filler(1)
			Badge(NoIcon, "Neutral", ToneNeutral)
			Badge(NoIcon, "Danger", ToneDanger)
		})

		Container(Attrs(AmendTextStyle(FontWeight(WeightMedium)), UseSurface(SurfacePanel),
			AmendTextStyle(FontSize(13)), Expand, Pad(16), Gap(8), Corners(10), BorderWidth(1)), func() {
			Label("Panel text inherits its surface color")
			Container(Attrs(Gap(4)), func() {
				Label("Muted secondary text and subtle hints adapt automatically.", FontSize(11), MutedText)
				Label("This line uses an explicit text color.", FontSize(11), TextColor(285, 45, 45, 1))
			})
			Container(Attrs(Row, CrossMid, Gap(10)), func() {
				ButtonStyled("Explicit purple style", ButtonAttrs{}, DefaultButtonLook(), customButtonStyle, Vec4{280, 70, 45, 1})
				Label("Keeps its colors across schemes", FontSize(11), SubtleText)
			})
		})

		Container(Attrs(Row, Wrap, CrossMid, Gap(10), MaxWidth(width)), func() {
			NextAccessName("btn_lightsteel")
			ButtonWithAccent(NoIcon, "LightSteel", AccentLightSteel)
			NextAccessName("btn_slateblue")
			ButtonWithAccent(NoIcon, "SlateBlue", AccentSlateBlue)
			NextAccessName("btn_blue")
			ButtonWithAccent(NoIcon, "Blue", AccentBlue)
			NextAccessName("btn_meadow")
			ButtonWithAccent(NoIcon, "Meadow", AccentMeadow)
			NextAccessName("btn_sunshine")
			ButtonWithAccent(NoIcon, "Sunshine", AccentSunshine)
			NextAccessName("btn_plastic")
			ButtonWithAccent(NoIcon, "Plastic", AccentPlastic)

			NextAccessName("btn_disabled")
			NextButtonDisabled(true)
			Button(NoIcon, "Disabled")
		})

		Container(Attrs(Row, Wrap, CrossMid, Gap(12)), func() {
			NextAccessName("menu")
			MenuButton(MenuIcon, "Menu", func() {
				MenuItem(IcoRefreshCw, "Refresh")
				MenuItem(IcoCopy, "Copy")
				MenuSeparator()
				MenuItem(IcoSearch, "Search")
			})
			NextAccessName("menu_list")
			MenuButtonExt("List", ButtonAttrs{Accent: AccentBlue, Icon: IcoMenu}, DefaultButtonLook(), func() {
				MenuItemExt("Refresh", ButtonAttrs{Icon: IcoRefreshCw, Accent: AccentMeadow})
				MenuItemExt("Copy", ButtonAttrs{Icon: IcoCopy, Accent: AccentMeadow})
			})
			NextAccessName("menu_filter")
			MenuButton(MenuIcon, "Filterable", func() {
				_ = MenuFilterQuery()
				for _, name := range filterableMenuItems {
					if !MenuFilterMatches(name) {
						continue
					}
					MenuItem(NoIcon, name)
				}
			})

			NextAccessName("btn_data")
			CtrlButton(IcoLayoutGrid, "Data", true)
			NextAccessName("btn_info")
			CtrlButton(IcoInfo, "Info", true)
			NextAccessName("btn_enable")
			CtrlButton(NoIcon, "Enable", true)
		})

		idleAttrs := DefaultTextInputAttrs()
		idleAttrs.NoAutoFocus = true
		NextAccessName("field_idle")
		TextInputExt(&idleText, idleAttrs)

		focusedAttrs := DefaultTextInputAttrs()
		focusedAttrs.Accent = AccentMeadow
		NextAccessName("field_focused")
		TextInputExt(&focusedText, focusedAttrs)

		Container(Attrs(Row, CrossMid, Gap(10)), func() {
			NextAccessName("field_path")
			TextInput(&pathText)
			NextAccessName("open_modal")
			if Button(NoIcon, "Open modal") {
				modalName = ""
				modalEmail = ""
				showModal = true
			}
		})

		if showModal {
			const modalInner = 320
			Modal(360, func() { showModal = false }, func() {
				Label("Focus trap", FontSize(14), FontWeight(WeightBold))
				Container(Attrs(MaxWidth(modalInner)), func() {
					Label("Tab stays in this card; Escape or outside click dismisses.", FontSize(12), MutedText)
				})
				attrs := DefaultTextInputAttrs()
				attrs.MinWidth = modalInner
				Label("Your name", FontSize(11), MutedText)
				NextAccessName("modal_name")
				TextInputExt(&modalName, attrs)
				Label("Email address", FontSize(11), MutedText)
				NextAccessName("modal_email")
				TextInputExt(&modalEmail, attrs)
				Container(Attrs(Row, CrossMid, Gap(8)), func() {
					Filler(1)
					NextAccessName("modal_cancel")
					if Button(NoIcon, "Cancel") {
						showModal = false
					}
					NextAccessName("modal_ok")
					NextButtonType(ButtonPrimary)
					if Button(NoIcon, "Confirm") {
						showModal = false
					}
				})
			})
		}

		Container(Attrs(Row, Wrap, CrossMid, Gap(20)), func() {
			NextAccessName("check_aqua")
			CheckBox(&checkedAqua, "Checked")
			NextAccessName("check_meadow")
			CheckBoxExt(&checkedMeadow, "Accent", CheckBoxAttrs{Accent: AccentMeadow})
			NextAccessName("check_a")
			CheckBox(&uncheckedA, "Unchecked")
			NextAccessName("check_b")
			CheckBoxStyled(&uncheckedB, "Styled", CheckBoxAttrs{}, customCheckStyle, Vec4{280, 70, 40, 1})
		})

		Container(Attrs(Row, CrossMid, Gap(20)), func() {
			NextAccessName("toggle_off")
			ToggleSwitch(&toggleOff)
			NextAccessName("toggle_on")
			ToggleSwitchExt(&toggleOn, ToggleSwitchAttrs{Accent: AccentMeadow})
		})

		Container(Attrs(Row, CrossMid, Gap(30)), func() {
			OptionGroup(&radioOpt, func() {
				ModAttrs(Spacing(8))
				NextAccessName("radio_a")
				OptionButton("First", "A")
				NextAccessName("radio_b")
				OptionButton("Second", "B")
			})
			NextAccessName("seg")
			SegmentedControl(&segOpt, func() {
				NextAccessName("seg_x")
				SegmentedCell("X", 10)
				NextAccessName("seg_y")
				SegmentedCell("Y", 20)
				NextAccessName("seg_z")
				SegmentedCell("Z", 30)
			})
		})

		Container(Attrs(Row, CrossMid, Gap(20)), func() {
			Slider(&sliderValue, SliderAttrs{Max: 1, Step: .05, Width: 230})
			ProgressBarExt(sliderValue, ProgressBarAttrs{Width: 180, Label: fmt.Sprintf("%.0f%%", sliderValue*100)})
		})
		Container(Attrs(Row, CrossMid, Gap(12)), func() {
			if Button(NoIcon, "Show toast") {
				ToastExt(ToastAttrs{Title: "Scheme-aware notification", Body: "Change the scheme while this toast is visible.", Duration: 20 * time.Second})
			}
			Label("Working", MutedText)
			BusyDots(MutedText)
		})
		TextArea(&areaText)
		DirectoryBrowse(&pathText)
		Container(Attrs(UseSurface(SurfacePanel), FixHeight(170), Expand, Clip, Corners(8), BorderWidth(1)), func() {
			Table("theme-table", 28, []TableColumn[string]{
				{Label: "Name", Cell: func(row string) { Label(row) }, Less: func(a, b string) bool { return a < b }},
			}, filterableMenuItems, func(row string) any { return row }, 0)
		})
		Container(Attrs(UseSurface(SurfacePanel), FixHeight(130), Expand, Clip, Corners(8), BorderWidth(1)), func() {
			LogView(logRing, TextStyle(FontSize(11)))
		})
		Container(Attrs(UseSurface(SurfacePanel), FixHeight(120), Expand, Clip, Corners(8), BorderWidth(1)), func() {
			ScrollOnInput()
			ScrollBars()
			scrollDemoRows()
		})
	})
}

func main() {
	pngPath := flag.String("png", "", "write one settled frame to PATH and exit")
	flag.BoolVar(&warmScheme, "warm", false, "start with warm colors")
	flag.BoolVar(&darkScheme, "dark", false, "start with a dark color scheme")
	presetFlag := flag.String("preset", "", "palette preset: slate, warm, nordic, terracotta, violet")
	lookFlag := flag.String("look", "crisp", "geometry look: crisp, pill, tactile, compact")
	flag.Parse()

	if *presetFlag != "" {
		presetName = strings.ToLower(*presetFlag)
	} else if warmScheme {
		presetName = "warm"
	}
	lookName = strings.ToLower(*lookFlag)

	if *pngPath != "" {
		if err := RenderToPNG(*pngPath, 680, 1020, RootView); err != nil {
			fmt.Println("render failed:", err)
			os.Exit(1)
		}
		return
	}

	app.SetupWindow("Theme demo", 680, 1020)
	app.SetupDrive()
	app.Run(RootView)
}
