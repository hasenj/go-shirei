// Theme roles and looks exercises semantic surfaces, tones, badges, subtle/ghost
// buttons, icon-only square buttons, named scheme presets, and live WidgetLook switching.
//
// go -C shirei/behavior_test run ./theme-roles-and-looks
// go -C shirei/behavior_test run ./theme-roles-and-looks --close
// go -C shirei/behavior_test run ./theme-roles-and-looks --manual
package main

import (
	"flag"
	"fmt"
	"math"
	"os"

	. "go.hasen.dev/shirei"
	"go.hasen.dev/shirei/app"
	"go.hasen.dev/shirei/behavior_test/btmode"
	. "go.hasen.dev/shirei/widgets"
)

var (
	ghostClicks  int
	subtleClicks int
	iconClicks   int
	segVal       = 1
	fieldText    = "theme studio"
	probeMouse   = Vec2{-100, -100}
)

func view() {
	ModAttrs(NoAnimate, UseSurface(SurfaceCanvas), Pad(20), Gap(14))

	Container(Attrs(Row, Expand, CrossMid, Gap(10)), func() {
		Label("Theme roles & geometry looks", FontSize(18), FontWeight(WeightBold))
		Badge(NoIcon, "Healthy", ToneSuccess)
		NextAccessName("warn_badge")
		Badge(NoIcon, "Degraded", ToneWarning)
	})

	Container(Attrs(Row, Expand, Gap(12)), func() {
		NextAccessName("sidebar_box")
		Container(Attrs(UseSurface(SurfaceSidebar), Pad(10), Gap(4), BorderWidth(1), Corners(8)), func() {
			AssignAccess()
			Label("Sidebar", FontWeight(WeightSemibold))
			NextAccessName("muted_lbl")
			Container(Attrs(), func() {
				AssignAccess()
				Label("Secondary note", MutedText)
			})
		})

		NextAccessName("subtle_box")
		Container(Attrs(UseSurface(SurfaceSubtle), Pad(10), Gap(4), BorderWidth(1), Corners(8)), func() {
			AssignAccess()
			Label("Subtle chip")
			Label("Hint", SubtleText)
		})

		NextAccessName("tone_banner")
		Container(Attrs(UseTone(ToneDanger), Grow(1), Pad(10), Gap(4), BorderWidth(1), Corners(8)), func() {
			AssignAccess()
			Label("Alert callout")
		})
	})

	HDivider()

	Container(Attrs(Row, CrossMid, Gap(10)), func() {
		NextAccessName("btn_subtle")
		NextButtonType(ButtonSubtle)
		if Button(IcoCopy, "Subtle") {
			subtleClicks++
		}

		NextAccessName("btn_ghost")
		NextButtonType(ButtonGhost)
		if Button(IcoRefreshCw, "Ghost") {
			ghostClicks++
		}

		NextAccessName("btn_icon")
		NextButtonType(ButtonSubtle)
		if Button(IcoSearch, "") {
			iconClicks++
		}

		NextAccessName("seg")
		SegmentedControl(&segVal, func() {
			SegmentedCell("Alpha", 1)
			SegmentedCell("Beta", 2)
		})
	})

	in := DefaultTextInputAttrs()
	in.FixedWidth = true
	in.MinWidth = 260
	NextAccessName("field")
	TextInputExt(&fieldText, in)
}

func hasFill(rect Rect, want Vec4) bool {
	for _, s := range LastFrameSurfaces() {
		if s.Clip == ClipPop || s.Stroke > 0 || s.GlyphRunCount > 0 {
			continue
		}
		c := Vec2Add(s.Rect.Origin, Vec2Mul(s.Rect.Size, 0.5))
		if RectContainsPoint(rect, c) && s.Color1 == want {
			return true
		}
	}
	return false
}

func hasGlyphColor(rect Rect, want Vec4) bool {
	for _, s := range LastFrameSurfaces() {
		if s.GlyphRunCount == 0 {
			continue
		}
		c := Vec2Add(s.Rect.Origin, Vec2Mul(s.Rect.Size, 0.5))
		if RectContainsPoint(rect, c) && s.Color1 == want {
			return true
		}
	}
	return false
}

func checkSurfacesAndTones() error {
	s := CurrentColorScheme
	sidebar, ok := QueryContainer("sidebar_box")
	if !ok || !hasFill(sidebar.Bounds, s.Surfaces.Sidebar.Background) || !hasGlyphColor(sidebar.Bounds, s.Surfaces.Sidebar.Text) {
		return fmt.Errorf("sidebar surface does not paint expected background/text")
	}
	mutedNode, ok := QueryContainer("muted_lbl")
	if !ok || !hasGlyphColor(mutedNode.Bounds, s.MutedText) {
		return fmt.Errorf("MutedText does not resolve CurrentColorScheme.MutedText")
	}
	subtleBox, ok := QueryContainer("subtle_box")
	if !ok || !hasFill(subtleBox.Bounds, s.Surfaces.Subtle.Background) {
		return fmt.Errorf("subtle surface does not paint expected background")
	}
	banner, ok := QueryContainer("tone_banner")
	if !ok || !hasFill(banner.Bounds, s.Tones.Danger.SoftBg) || !hasGlyphColor(banner.Bounds, s.Tones.Danger.Text) {
		return fmt.Errorf("UseTone(ToneDanger) does not paint SoftBg and Text")
	}
	iconBtn, ok := QueryContainer("btn_icon")
	if !ok || math.Abs(float64(iconBtn.Bounds.Size[0]-iconBtn.Bounds.Size[1])) > 1.5 {
		return fmt.Errorf("icon-only button is not square: %v", iconBtn.Bounds.Size)
	}
	return nil
}

func drive(step int) error {
	switch step {
	case 0:
		if err := checkSurfacesAndTones(); err != nil {
			return err
		}
		ghost, ok := QueryContainer("btn_ghost")
		if !ok {
			return fmt.Errorf("missing btn_ghost")
		}
		// At rest, Ghost button has transparent face (alpha 0) and MutedText label.
		if !hasGlyphColor(ghost.Bounds, CurrentColorScheme.Buttons.Ghost.Normal.Text) {
			return fmt.Errorf("ghost button idle text does not match scheme")
		}
		probeMouse = Vec2Add(ghost.Bounds.Origin, Vec2Mul(ghost.Bounds.Size, 0.5))
	case 1:
		ghost, _ := QueryContainer("btn_ghost")
		if !hasFill(ghost.Bounds, CurrentColorScheme.Buttons.Ghost.Hovered.Background) {
			return fmt.Errorf("ghost button hover does not paint hovered background")
		}
		GetFrameInput().Mouse = MouseClick
	case 2:
		GetFrameInput().Mouse = MouseRelease
	case 3:
		if ghostClicks != 1 {
			return fmt.Errorf("ghost button click count=%d, want 1", ghostClicks)
		}
		probeMouse = Vec2{-100, -100}
		SetLightColorScheme(TerracottaColorScheme())
		SetDarkColorScheme(TerracottaDarkColorScheme())
		SetDarkMode(true)
		SetWidgetLook(PillWidgetLook())
	case 4:
		if err := checkSurfacesAndTones(); err != nil {
			return fmt.Errorf("terracotta dark + pill look: %w", err)
		}
		SetLightColorScheme(NordicColorScheme())
		SetDarkColorScheme(NordicDarkColorScheme())
		SetDarkMode(false)
		SetWidgetLook(TactileWidgetLook())
	case 5:
		if err := checkSurfacesAndTones(); err != nil {
			return fmt.Errorf("nordic light + tactile look: %w", err)
		}
		// Tactile look adds a positive PushDown lip to regular buttons.
		sub, _ := QueryContainer("btn_subtle")
		if sub.Bounds.Size[1] < 24 {
			return fmt.Errorf("unexpected tactile button height: %v", sub.Bounds.Size)
		}
		SetLightColorScheme(VioletColorScheme())
		SetDarkColorScheme(VioletDarkColorScheme())
		SetDarkMode(true)
		SetWidgetLook(CompactWidgetLook())
	case 6:
		if err := checkSurfacesAndTones(); err != nil {
			return fmt.Errorf("violet dark + compact look: %w", err)
		}
		SetLightColorScheme(LightColorScheme())
		SetDarkColorScheme(DarkColorScheme())
		SetDarkMode(false)
		SetWidgetLook(DefaultWidgetLook())
	case 7:
		if err := checkSurfacesAndTones(); err != nil {
			return fmt.Errorf("restored default scheme + look: %w", err)
		}
	}
	return nil
}

func main() {
	mode := btmode.RegisterFlags(nil)
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: go -C shirei/behavior_test run ./theme-roles-and-looks [flags]\n\n%s", btmode.FlagHelp())
	}
	flag.Parse()
	mode.AfterParse()
	if err := mode.Validate(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	fmt.Println("=== behavior_test: theme-roles-and-looks ===")
	app.SetupWindow("behavior_test: theme-roles-and-looks", 680, 380)
	app.SetupDrive()
	step, hold := 0, 8
	done, ok, detail := false, false, ""

	app.Run(func() {
		if mode.Drive && !done {
			GetInputState().MousePoint = probeMouse
			if hold > 0 {
				hold--
			} else if err := drive(step); err != nil {
				done, detail = true, err.Error()
				fmt.Printf("FAIL: step %d: %s\n", step, detail)
			} else {
				fmt.Printf("PASS: step %d\n", step)
				step++
				hold = 8
				if step == 8 {
					done, ok, detail = true, true, "Surfaces, tones, ghost/subtle buttons, presets, and WidgetLook"
					fmt.Println("PASS: all cases")
				}
			}
			RequestNextFrame()
		}
		view()
		if mode.Drive {
			btmode.VerdictBanner(done, ok, detail)
			mode.TickClose(done, ok)
		}
	})
}
