package widgets

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	. "go.hasen.dev/shirei"
)

func absf32(v f32) f32 {
	if v < 0 {
		return -v
	}
	return v
}

func TestThemeInteractiveContrastInvariants(t *testing.T) {
	presets := []struct {
		name   string
		scheme ColorScheme
	}{
		{"Light", LightColorScheme()},
		{"Dark", DarkColorScheme()},
		{"Warm", WarmColorScheme()},
		{"WarmDark", WarmDarkColorScheme()},
		{"Nordic", NordicColorScheme()},
		{"NordicDark", NordicDarkColorScheme()},
		{"Terracotta", TerracottaColorScheme()},
		{"TerracottaDark", TerracottaDarkColorScheme()},
		{"Violet", VioletColorScheme()},
		{"VioletDark", VioletDarkColorScheme()},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.scheme

			// 1. ButtonDefault: clear Idle->Hover->Pressed steps; Pressed border must not revert to Idle.
			def := s.Buttons.Default
			if d := absf32(def.Hovered.Background[2] - def.Normal.Background[2]); d < 4.5 {
				t.Errorf("ButtonDefault Idle->Hover ΔL=%.2f < 4.5", d)
			}
			if d := absf32(def.Pressed.Background[2] - def.Hovered.Background[2]); d < 6.5 {
				t.Errorf("ButtonDefault Hover->Pressed ΔL=%.2f < 6.5", d)
			}
			if d := absf32(def.Pressed.Background[2] - def.Normal.Background[2]); d < 6.5 {
				t.Errorf("ButtonDefault Idle->Pressed ΔL=%.2f < 6.5", d)
			}
			if def.Pressed.Border == def.Normal.Border {
				t.Errorf("ButtonDefault Pressed.Border reverted to Normal.Border (%v)", def.Normal.Border)
			}

			// 2. ButtonPrimary & ButtonDestructive: +6% hover, -10% press vs idle (-16% hover->press).
			for _, role := range []struct {
				label string
				st    ButtonStyle
			}{
				{"Primary", s.Buttons.Primary},
				{"Destructive", s.Buttons.Destructive},
			} {
				if d := role.st.Hovered.Background[2] - role.st.Normal.Background[2]; d < 5.5 {
					t.Errorf("Button%s Idle->Hover ΔL=%.2f < 5.5", role.label, d)
				}
				if d := role.st.Normal.Background[2] - role.st.Pressed.Background[2]; d < 9.5 {
					t.Errorf("Button%s Idle->Pressed ΔL=%.2f < 9.5", role.label, d)
				}
				if d := role.st.Hovered.Background[2] - role.st.Pressed.Background[2]; d < 15.5 {
					t.Errorf("Button%s Hover->Pressed ΔL=%.2f < 15.5", role.label, d)
				}
				if role.st.Pressed.Border == role.st.Normal.Border {
					t.Errorf("Button%s Pressed.Border should strengthen vs Normal.Border", role.label)
				}
			}

			// 3. ButtonSubtle & ButtonGhost: widened alpha steps.
			sub := s.Buttons.Subtle
			if d := sub.Hovered.Background[3] - sub.Normal.Background[3]; d < 0.07 {
				t.Errorf("ButtonSubtle Idle->Hover ΔA=%.3f < 0.07", d)
			}
			if d := sub.Pressed.Background[3] - sub.Hovered.Background[3]; d < 0.08 {
				t.Errorf("ButtonSubtle Hover->Pressed ΔA=%.3f < 0.08", d)
			}
			gh := s.Buttons.Ghost
			if d := gh.Hovered.Background[3] - gh.Normal.Background[3]; d < 0.075 {
				t.Errorf("ButtonGhost Idle->Hover ΔA=%.3f < 0.075", d)
			}
			if d := gh.Pressed.Background[3] - gh.Hovered.Background[3]; d < 0.09 {
				t.Errorf("ButtonGhost Hover->Pressed ΔA=%.3f < 0.09", d)
			}

			// 4. Link: clear Idle->Hover and Hover->Pressed; Pressed strictly darker than Hover.
			ls := LinkStyleForScheme(s)
			if d := absf32(ls.Hovered[2] - ls.Normal[2]); d < 8 {
				t.Errorf("Link Idle->Hover ΔL=%.2f < 8", d)
			}
			if d := ls.Hovered[2] - ls.Pressed[2]; d < 18 {
				t.Errorf("Link Hover->Pressed ΔL=%.2f < 18 (Normal=%.1f Hovered=%.1f Pressed=%.1f)",
					d, ls.Normal[2], ls.Hovered[2], ls.Pressed[2])
			}
			if d := absf32(ls.Normal[2] - ls.Pressed[2]); d < 8 {
				t.Errorf("Link Idle->Pressed ΔL=%.2f < 8", d)
			}

			// 5. menuStyleWithAccent: Pressed must stay clearly distinct from Hovered.
			accentMenu := menuStyleWithAccent(s.Menu, AccentRed)
			if accentMenu.Hovered.Background == accentMenu.Pressed.Background {
				t.Errorf("menuStyleWithAccent Hovered.Background == Pressed.Background (%v)", accentMenu.Hovered.Background)
			}
			if accentMenu.Pressed.Background != AccentRed {
				t.Errorf("menuStyleWithAccent Pressed.Background=%v, want %v", accentMenu.Pressed.Background, AccentRed)
			}
			if cr := hslaContrastRatio(accentMenu.Pressed.Text, accentMenu.Pressed.Background); cr < 4.5 {
				t.Errorf("menuStyleWithAccent Pressed text contrast=%.2f < 4.5", cr)
			}

			// 6. Zero-collision surface/highlight guards.
			if d := absf32(s.Menu.Hovered.Background[2] - s.Menu.Surface.Background[2]); d < 5 {
				t.Errorf("Menu.Hovered vs Menu.Surface ΔL=%.2f < 5 (hovered=%.1f surface=%.1f)",
					d, s.Menu.Hovered.Background[2], s.Menu.Surface.Background[2])
			}
			if d := absf32(s.Table.Sorted[2] - s.Table.Header.Background[2]); d < 5 {
				t.Errorf("Table.Sorted vs Table.Header ΔL=%.2f < 5 (sorted=%.1f header=%.1f)",
					d, s.Table.Sorted[2], s.Table.Header.Background[2])
			}
			if d := absf32(s.Table.Hovered[2] - s.Table.Header.Background[2]); d < 3.5 {
				t.Errorf("Table.Hovered vs Table.Header ΔL=%.2f < 3.5 (hovered=%.1f header=%.1f)",
					d, s.Table.Hovered[2], s.Table.Header.Background[2])
			}
			if d := absf32(s.Table.Selected.Background[2] - s.Table.Body.Background[2]); d < 5 {
				t.Errorf("Table.Selected vs Table.Body ΔL=%.2f < 5 (selected=%.1f body=%.1f)",
					d, s.Table.Selected.Background[2], s.Table.Body.Background[2])
			}
			if cr := hslaContrastRatio(s.Table.Selected.Text, s.Table.Selected.Background); cr < 4.5 {
				t.Errorf("Table.Selected text WCAG contrast=%.2f < 4.5", cr)
			}
			if cr := hslaContrastRatio(s.Menu.Hovered.Text, s.Menu.Hovered.Background); cr < 4.5 {
				t.Errorf("Menu.Hovered text WCAG contrast=%.2f < 4.5", cr)
			}
			if d := absf32(s.List.Selected.Background[2] - s.Surfaces.Elevated.Background[2]); d < 5 {
				t.Errorf("List.Selected vs Elevated ΔL=%.2f < 5 (selected=%.1f elevated=%.1f)",
					d, s.List.Selected.Background[2], s.Surfaces.Elevated.Background[2])
			}
			// Dark selected rows must be brighter than hovered rows (not darker).
			if s.Surfaces.Panel.Background[2] < 50 {
				if s.Table.Selected.Background[2] <= s.Table.Hovered[2] {
					t.Errorf("Dark Table.Selected L=%.1f <= Table.Hovered L=%.1f",
						s.Table.Selected.Background[2], s.Table.Hovered[2])
				}
				if s.List.Selected.Background[2] <= s.List.Hovered.Background[2] {
					t.Errorf("Dark List.Selected L=%.1f <= List.Hovered L=%.1f",
						s.List.Selected.Background[2], s.List.Hovered.Background[2])
				}
			}

			// 7. Selection controls (CheckBox, Radio, Switch, Segmented).
			for _, ctl := range []struct {
				label string
				st    SelectionStyle
			}{
				{"CheckBox", s.CheckBox},
				{"Radio", s.Radio},
				{"Switch", s.Switch},
			} {
				if d := ctl.st.Selected.Hovered.Background[2] - ctl.st.Selected.Normal.Background[2]; d < 5.5 {
					t.Errorf("%s Selected Idle->Hover ΔL=%.2f < 5.5", ctl.label, d)
				}
				if d := ctl.st.Selected.Normal.Background[2] - ctl.st.Selected.Pressed.Background[2]; d < 8.5 {
					t.Errorf("%s Selected Idle->Pressed ΔL=%.2f < 8.5", ctl.label, d)
				}
				if d := absf32(ctl.st.Unselected.Hovered.Background[2] - ctl.st.Unselected.Normal.Background[2]); d < 5 {
					t.Errorf("%s Unselected Idle->Hover ΔL=%.2f < 5", ctl.label, d)
				}
				if d := absf32(ctl.st.Unselected.Pressed.Background[2] - ctl.st.Unselected.Hovered.Background[2]); d < 6 {
					t.Errorf("%s Unselected Hover->Pressed ΔL=%.2f < 6", ctl.label, d)
				}
			}
			seg := s.Segmented
			if d := absf32(seg.Selected.Hovered.Background[2] - seg.Selected.Normal.Background[2]); d < 3 {
				t.Errorf("Segmented Selected Idle->Hover ΔL=%.2f < 3", d)
			}
			if d := absf32(seg.Selected.Pressed.Background[2] - seg.Selected.Hovered.Background[2]); d < 5.5 {
				t.Errorf("Segmented Selected Hover->Pressed ΔL=%.2f < 5.5", d)
			}
			if d := absf32(seg.Unselected.Hovered.Background[2] - seg.Unselected.Normal.Background[2]); d < 4 {
				t.Errorf("Segmented Unselected Idle->Hover ΔL=%.2f < 4", d)
			}
			if d := absf32(seg.Unselected.Pressed.Background[2] - seg.Unselected.Hovered.Background[2]); d < 4.5 {
				t.Errorf("Segmented Unselected Hover->Pressed ΔL=%.2f < 4.5", d)
			}

			// 8. Tab & NavList hover/pressed overlays read cleanly over Sidebar.
			ts := TabStyleForScheme(s)
			tabHover := compositeOverHSLA(ts.Surface.Background, ts.Hovered.Background)
			tabPress := compositeOverHSLA(ts.Surface.Background, ts.Pressed.Background)
			if d := absf32(tabHover[2] - ts.Surface.Background[2]); d < 4.5 {
				t.Errorf("Tab Hover vs Surface ΔL=%.2f < 4.5", d)
			}
			if d := absf32(tabPress[2] - tabHover[2]); d < 5.5 {
				t.Errorf("Tab Press vs Hover ΔL=%.2f < 5.5", d)
			}

			ns := NavListStyleForScheme(s)
			navHover := compositeOverHSLA(ns.Surface.Background, ns.Hovered.Background)
			navPress := compositeOverHSLA(ns.Surface.Background, ns.Pressed.Background)
			if d := absf32(navHover[2] - ns.Surface.Background[2]); d < 4.5 {
				t.Errorf("NavItem Hover vs Surface ΔL=%.2f < 4.5", d)
			}
			if d := absf32(navPress[2] - navHover[2]); d < 5.5 {
				t.Errorf("NavItem Press vs Hover ΔL=%.2f < 5.5", d)
			}
		})
	}
}

func runFeedbackFrame(winSize Vec2, pt Vec2, mouse MouseAction, btn MouseButton, key KeyCode, view func()) FrameOutputData {
	host := GetHost()
	host.WindowSize = winSize
	host.WindowScale = 1
	in := GetInputState()
	in.MousePoint = pt
	in.MouseButton = btn
	fi := GetFrameInput()
	fi.Mouse = mouse
	fi.Key = key
	return RunFrameFn(func() {
		ModAttrs(NoAnimate)
		view()
	})
}

func countImageSurfacesInRect(surfaces []Surface, r Rect) int {
	n := 0
	for _, s := range surfaces {
		if s.ImageId != 0 && rectsOverlap(s.Rect, r) {
			n++
		}
	}
	return n
}

func rectsOverlap(a, b Rect) bool {
	return a.Origin[0] < b.Origin[0]+b.Size[0] &&
		a.Origin[0]+a.Size[0] > b.Origin[0] &&
		a.Origin[1] < b.Origin[1]+b.Size[1] &&
		a.Origin[1]+a.Size[1] > b.Origin[1]
}

// assertIdleHoverActiveDiffs drives a widget through Idle -> Hovered -> MouseDown (Active)
// at targetRect's center and verifies that the emitted SurfacesHash differs between all 3 states.
func assertIdleHoverActiveDiffs(t *testing.T, name string, winSize Vec2, view func(), targetRect func(FrameOutputData) Rect) (idleOut, hoverOut, activeOut FrameOutputData) {
	t.Helper()
	offscreen := Vec2{-1000, -1000}
	for range 3 {
		idleOut = runFeedbackFrame(winSize, offscreen, 0, MousePrimary, 0, view)
	}
	idleOut.Surfaces = slices.Clone(idleOut.Surfaces)
	r := targetRect(idleOut)
	if r.Size[0] <= 0 || r.Size[1] <= 0 {
		t.Fatalf("%s: empty target rect %+v", name, r)
	}
	center := Vec2{r.Origin[0] + r.Size[0]*0.5, r.Origin[1] + r.Size[1]*0.5}

	// Hover settles in 2 frames (first records hoverables, second applies IsHovered).
	runFeedbackFrame(winSize, center, 0, MousePrimary, 0, view)
	hoverOut = runFeedbackFrame(winSize, center, 0, MousePrimary, 0, view)
	hoverOut.Surfaces = slices.Clone(hoverOut.Surfaces)

	// Mouse down (without release) -> Active state.
	activeOut = runFeedbackFrame(winSize, center, MouseClick, MousePrimary, 0, view)
	activeOut.Surfaces = slices.Clone(activeOut.Surfaces)

	idleHash := idleOut.SurfacesHash
	hoverHash := hoverOut.SurfacesHash
	activeHash := activeOut.SurfacesHash

	if idleHash == hoverHash {
		t.Errorf("%s: Hovered surfaces identical to Idle (missing hover feedback)", name)
	}
	if hoverHash == activeHash {
		t.Errorf("%s: Active surfaces identical to Hovered (missing active/pressed feedback)", name)
	}
	if idleHash == activeHash {
		t.Errorf("%s: Active surfaces identical to Idle", name)
	}
	// Release mouse cleanly so state doesn't leak.
	runFeedbackFrame(winSize, center, MouseRelease, MousePrimary, 0, view)
	return idleOut, hoverOut, activeOut
}

func TestFlatButtonInsetShadowAndSolidFocusRing(t *testing.T) {
	initFontsOnce.Do(InitFontSubsystem)
	oldScheme := CurrentColorScheme
	oldLook := CurrentWidgetLook
	defer func() {
		CurrentColorScheme = oldScheme
		CurrentWidgetLook = oldLook
		ResetInputSession()
	}()
	CurrentColorScheme = LightColorScheme()
	CurrentWidgetLook = DefaultWidgetLook() // PushDown == 0

	// 1. Default/Primary/Subtle emit pressed InsetShadow (extra ImageId surface); Ghost does NOT.
	for _, tc := range []struct {
		name       string
		kind       ButtonType
		wantShadow bool
	}{
		{"ButtonDefault", ButtonDefault, true},
		{"ButtonPrimary", ButtonPrimary, true},
		{"ButtonSubtle", ButtonSubtle, true},
		{"ButtonGhost", ButtonGhost, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ResetInputSession()
			scope := new(int)
			var btnId ContainerId
			view := func() {
				ContainerWithKey(scope, Attrs(Pad(16)), func() {
					NextButtonType(tc.kind)
					Button(NoIcon, "Action")
					btnId = GetLastId()
				})
			}
			_, hoverOut, activeOut := assertIdleHoverActiveDiffs(t, tc.name, Vec2{300, 120}, view, func(FrameOutputData) Rect {
				return GetScreenRectOf(btnId)
			})
			r := GetScreenRectOf(btnId)
			hoverImgs := countImageSurfacesInRect(hoverOut.Surfaces, r)
			activeImgs := countImageSurfacesInRect(activeOut.Surfaces, r)
			gotShadow := activeImgs > hoverImgs
			if gotShadow != tc.wantShadow {
				t.Errorf("%s pressed InsetShadow=%v (hoverImgs=%d activeImgs=%d), want %v",
					tc.name, gotShadow, hoverImgs, activeImgs, tc.wantShadow)
			}
		})
	}

	// 2. Select, DatePicker, and ColorPickerButton triggers also emit pressed InsetShadow when PushDown == 0.
	t.Run("TriggersInsetShadow", func(t *testing.T) {
		selOpts := []SelectOption[string]{{Value: "a", Label: "Alpha"}, {Value: "b", Label: "Beta"}}
		for _, trg := range []struct {
			name string
			draw func() ContainerId
		}{
			{"Select", func() ContainerId {
				v := "a"
				Select(&v, selOpts)
				return GetLastId()
			}},
			{"DatePicker", func() ContainerId {
				d := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
				DatePicker(&d)
				return GetLastId()
			}},
			{"ColorPickerButton", func() ContainerId {
				c := AccentBlue
				ColorPickerButton(&c)
				return GetLastId()
			}},
		} {
			t.Run(trg.name, func(t *testing.T) {
				ResetInputSession()
				scope := new(int)
				var id ContainerId
				view := func() {
					ContainerWithKey(scope, Attrs(Pad(16)), func() {
						id = trg.draw()
					})
				}
				_, hoverOut, activeOut := assertIdleHoverActiveDiffs(t, trg.name, Vec2{400, 160}, view, func(FrameOutputData) Rect {
					return GetScreenRectOf(id)
				})
				r := GetScreenRectOf(id)
				if countImageSurfacesInRect(activeOut.Surfaces, r) <= countImageSurfacesInRect(hoverOut.Surfaces, r) {
					t.Errorf("%s trigger missing pressed InsetShadow surface", trg.name)
				}
			})
		}
	})

	// 3. ButtonPrimary with FocusVisible draws an inset high-contrast inner ring in addition to FocusRing.
	t.Run("PrimaryFocusHighContrastInnerRing", func(t *testing.T) {
		ResetInputSession()
		scope := new(int)
		var btnId ContainerId
		view := func() {
			ContainerWithKey(scope, Attrs(Pad(16)), func() {
				NextButtonType(ButtonPrimary)
				Button(NoIcon, "Confirm")
				btnId = GetLastId()
			})
		}
		win := Vec2{300, 120}
		for range 3 {
			runFeedbackFrame(win, Vec2{-100, -100}, 0, MousePrimary, 0, view)
		}
		FocusImmediateOn(btnId)
		ShowFocusIndicator()
		out := runFeedbackFrame(win, Vec2{-100, -100}, 0, MousePrimary, 0, view)
		r := GetScreenRectOf(btnId)
		foundInnerWhite := false
		for _, s := range out.Surfaces {
			if s.Stroke == 1.5 && rectsOverlap(s.Rect, r) && s.Color1[2] >= 95 && s.Color1[3] >= 0.8 {
				foundInnerWhite = true
				break
			}
		}
		if !foundInnerWhite {
			t.Errorf("expected high-contrast inner focus ring on focused ButtonPrimary")
		}
	})
}

func TestInteractiveFeedbackStatesAcrossWidgets(t *testing.T) {
	initFontsOnce.Do(InitFontSubsystem)
	oldScheme := CurrentColorScheme
	defer func() { CurrentColorScheme = oldScheme; ResetInputSession() }()
	CurrentColorScheme = DarkColorScheme()

	t.Run("Slider", func(t *testing.T) {
		ResetInputSession()
		scope := new(int)
		v := f32(0.5)
		var id ContainerId
		view := func() {
			ContainerWithKey(scope, Attrs(Pad(16)), func() {
				Slider(&v, SliderAttrs{Min: 0, Max: 1, Width: 200})
				id = GetLastId()
			})
		}
		assertIdleHoverActiveDiffs(t, "Slider", Vec2{300, 100}, view, func(FrameOutputData) Rect { return GetScreenRectOf(id) })
	})

	t.Run("TabItemAndCloseButton", func(t *testing.T) {
		ResetInputSession()
		scope := new(int)
		selected := 0
		var tab0Id, tab1Id, closeId ContainerId
		view := func() {
			ContainerWithKey(scope, Attrs(FixWidth(400)), func() {
				TabStrip(func() {
					TabItem("t0", "First", selected == 0, func() {
						TabCloseButton()
						closeId = GetLastId()
					})
					tab0Id = GetLastId()
					TabItem("t1", "Second", selected == 1, nil)
					tab1Id = GetLastId()
				}, nil)
			})
		}
		// Unselected tab: Idle != Hovered != Active.
		assertIdleHoverActiveDiffs(t, "TabItem(unselected)", Vec2{420, 100}, view, func(FrameOutputData) Rect { return GetScreenRectOf(tab1Id) })
		// Selected tab (left side away from close button): Idle != Hovered != Active.
		assertIdleHoverActiveDiffs(t, "TabItem(selected)", Vec2{420, 100}, view, func(FrameOutputData) Rect {
			r := GetScreenRectOf(tab0Id)
			r.Size[0] = 28
			return r
		})
		// TabCloseButton on selected tab: Idle != Hovered != Active.
		assertIdleHoverActiveDiffs(t, "TabCloseButton", Vec2{420, 100}, view, func(FrameOutputData) Rect { return GetScreenRectOf(closeId) })
	})

	t.Run("NavItem", func(t *testing.T) {
		ResetInputSession()
		scope := new(int)
		var selId, unselId ContainerId
		view := func() {
			ContainerWithKey(scope, Attrs(FixSize(240, 200)), func() {
				NavList(func() {
					NavItem("n0", IcoHome, "Home", true)
					selId = GetLastId()
					NavItem("n1", IcoSettings, "Settings", false)
					unselId = GetLastId()
				})
			})
		}
		assertIdleHoverActiveDiffs(t, "NavItem(unselected)", Vec2{300, 240}, view, func(FrameOutputData) Rect { return GetScreenRectOf(unselId) })
		assertIdleHoverActiveDiffs(t, "NavItem(selected)", Vec2{300, 240}, view, func(FrameOutputData) Rect { return GetScreenRectOf(selId) })
	})

	t.Run("TableHeaderAndRow", func(t *testing.T) {
		ResetInputSession()
		scope := new(int)
		type row struct{ id, name string }
		rows := []row{{"1", "Alpha"}, {"2", "Beta"}}
		sel := TableSelection{}
		cols := []TableColumn[row]{
			{
				Label:      "Name",
				AccessName: "col-name",
				Cell:       func(r row) { Label(r.name) },
				Less:       func(a, b row) bool { return a.name < b.name },
			},
		}
		var row0Id ContainerId
		view := func() {
			ContainerWithKey(scope, Attrs(FixSize(360, 180)), func() {
				TableExt("tbl", TableAttrs[row]{
					RowHeight: 28,
					Selection: &sel,
					OnRow: func(i int, _ row) {
						if i == 0 {
							row0Id = CurrentId()
						}
					},
				}, cols, rows, func(r row) any { return r.id })
			})
		}
		assertIdleHoverActiveDiffs(t, "TableHeader", Vec2{400, 220}, view, func(FrameOutputData) Rect {
			n, _ := QueryContainer("col-name")
			return n.Bounds
		})
		assertIdleHoverActiveDiffs(t, "TableRow", Vec2{400, 220}, view, func(FrameOutputData) Rect { return GetScreenRectOf(row0Id) })
	})

	t.Run("TreeViewRowAndChevron", func(t *testing.T) {
		ResetInputSession()
		scope := new(int)
		type node struct {
			id   string
			kids []*node
		}
		root := &node{id: "root", kids: []*node{{id: "child"}}}
		sel := TreeSelection{}
		var rootRowId ContainerId
		view := func() {
			ContainerWithKey(scope, Attrs(FixSize(300, 160)), func() {
				TreeViewExt("tree", TreeAttrs[*node]{
					RowHeight: 26,
					Selection: &sel,
					OnNode: func(i int, _ *node, _ TreeNodeInfo) {
						if i == 0 {
							rootRowId = CurrentId()
						}
					},
				}, []*node{root}, func(n *node) []*node { return n.kids }, func(n *node) any { return n.id }, func(n *node) {
					Label(n.id)
				})
			})
		}
		// Unselected row body (right of chevron)
		assertIdleHoverActiveDiffs(t, "TreeViewRow", Vec2{340, 200}, view, func(FrameOutputData) Rect {
			r := GetScreenRectOf(rootRowId)
			r.Origin[0] += 40
			r.Size[0] -= 60
			return r
		})
		// Chevron on selected row (must be visible even when row is selected!)
		sel.Select("root")
		assertIdleHoverActiveDiffs(t, "TreeViewChevron(selected)", Vec2{340, 200}, view, func(FrameOutputData) Rect {
			r := GetScreenRectOf(rootRowId)
			return Rect{Origin: Vec2{r.Origin[0] + 6, r.Origin[1]}, Size: Vec2{18, r.Size[1]}}
		})
	})

	t.Run("CalendarControls", func(t *testing.T) {
		ResetInputSession()
		scope := new(int)
		d := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
		view := func() {
			ContainerWithKey(scope, Attrs(Pad(12)), func() {
				Calendar(&d)
			})
		}
		for _, target := range []string{"2026-06-15", "2026-06-10", "Previous month", "Today"} {
			assertIdleHoverActiveDiffs(t, "Calendar/"+target, Vec2{320, 360}, view, func(out FrameOutputData) Rect {
				for _, n := range out.Access {
					if n.Role == "button" && n.Label == target {
						return n.Bounds
					}
				}
				return Rect{}
			})
		}
	})

	t.Run("ColorPickerControls", func(t *testing.T) {
		ResetInputSession()
		scope := new(int)
		col := DefaultColorPresets()[0]
		view := func() {
			ContainerWithKey(scope, Attrs(Pad(12)), func() {
				ColorPickerExt(&col, ColorPickerAttrs{ShowPresets: true})
			})
		}
		findByRoleLabel := func(role, lbl string) func(FrameOutputData) Rect {
			return func(out FrameOutputData) Rect {
				for _, n := range out.Access {
					if n.Role == role && n.Label == lbl {
						return n.Bounds
					}
				}
				return Rect{}
			}
		}
		assertIdleHoverActiveDiffs(t, "ColorPicker/Pad", Vec2{300, 360}, view, findByRoleLabel("group", "Color saturation and brightness"))
		assertIdleHoverActiveDiffs(t, "ColorPicker/Hue", Vec2{300, 360}, view, findByRoleLabel("slider", "Hue"))
		// Unselected preset swatch (index 4 = crimson #DA2027)
		swatchLbl := cpFormatHex(DefaultColorPresets()[4], true)
		assertIdleHoverActiveDiffs(t, "ColorPicker/Swatch", Vec2{300, 360}, view, findByRoleLabel("button", swatchLbl))

		// Hex input hover applies HoveredBorder (differs from idle).
		off := Vec2{-1000, -1000}
		var idleHex, hoverHex FrameOutputData
		for range 3 {
			idleHex = runFeedbackFrame(Vec2{300, 360}, off, 0, MousePrimary, 0, view)
		}
		hr := findByRoleLabel("text", "Hex color")(idleHex)
		hc := Vec2{hr.Origin[0] + hr.Size[0]*0.5, hr.Origin[1] + hr.Size[1]*0.5}
		runFeedbackFrame(Vec2{300, 360}, hc, 0, MousePrimary, 0, view)
		hoverHex = runFeedbackFrame(Vec2{300, 360}, hc, 0, MousePrimary, 0, view)
		if idleHex.SurfacesHash == hoverHex.SurfacesHash {
			t.Errorf("ColorPicker Hex input missing HoveredBorder visual feedback")
		}
	})

	t.Run("TextInputClearAndToastDismiss", func(t *testing.T) {
		ResetInputSession()
		scope := new(int)
		buf := "hello"
		view := func() {
			ContainerWithKey(scope, Attrs(Pad(16)), func() {
				attrs := DefaultTextInputAttrs()
				attrs.Clearable = true
				attrs.MinWidth = 200
				TextInputExt(&buf, attrs)
			})
		}
		assertIdleHoverActiveDiffs(t, "TextInputClear", Vec2{300, 120}, view, func(out FrameOutputData) Rect {
			for _, n := range out.Access {
				if n.Role == "button" && n.Label == "Clear" {
					return n.Bounds
				}
			}
			return Rect{}
		})

		// Toast dismiss button: Idle != Hovered != Active + CursorPointer.
		ResetInputSession()
		DismissAllToasts()
		defer DismissAllToasts()
		ToastExt(ToastAttrs{Title: "Saved", Body: "Done", Duration: -1})
		emptyView := func() { Container(Attrs(Viewport), func() {}) }
		_, hoverOut, _ := assertIdleHoverActiveDiffs(t, "ToastDismiss", Vec2{500, 300}, emptyView, func(FrameOutputData) Rect {
			layouts := ActiveToastLayouts()
			if len(layouts) == 0 {
				return Rect{}
			}
			return GetScreenRectOf(layouts[0].DismissId)
		})
		if hoverOut.Cursor != CursorPointer {
			t.Errorf("Toast dismiss cursor=%v, want CursorPointer", hoverOut.Cursor)
		}
	})

	t.Run("FileBrowserAndFileSelector", func(t *testing.T) {
		ResetInputSession()
		dir := t.TempDir()
		f1 := filepath.Join(dir, "alpha.txt")
		if err := os.WriteFile(f1, []byte("abc"), 0o644); err != nil {
			t.Fatal(err)
		}
		scope := new(int)
		cwd := dir
		filter := ""
		selected := -1
		var picked string
		view := func() {
			ContainerWithKey(scope, Attrs(Viewport, Pad(12)), func() {
				FileBrowserPanel(&cwd, &filter, &selected, &picked, FileBrowserAttrs{
					Width: 520,
					Files: true,
				})
			})
		}
		// Find the first file row (".." is row 0, "alpha.txt" is row 1) via visual geometry:
		// run 3 idle frames and locate the list viewport bottom-area row.
		win := Vec2{600, 560}
		off := Vec2{-1000, -1000}
		for range 3 {
			runFeedbackFrame(win, off, 0, MousePrimary, 0, view)
		}
		// Hover + press the "Name" sort pill or file list row; use FileSelector directly for exact row check.
		ResetInputSession()
		scope2 := new(int)
		var selPath string
		fsView := func() {
			ContainerWithKey(scope2, Attrs(Pad(12)), func() {
				FileSelector(FileSelectorAttrs{
					Selection:  &selPath,
					Candidates: []string{f1, filepath.Join(dir, "beta.txt")},
					Root:       dir,
					Width:      360,
					MaxRows:    4,
				})
			})
		}
		// Row 1 ("beta.txt") sits just below Row 0 (selected) inside the list box.
		var row1Rect Rect
		for range 3 {
			out := runFeedbackFrame(Vec2{440, 300}, off, 0, MousePrimary, 0, fsView)
			for _, s := range out.Surfaces {
				if s.Rect.Size[1] == fileSelectorRowH && s.Rect.Size[0] > 200 {
					// Row 0 is highlighted (selected); row 1 sits directly below it.
					row1Rect = Rect{
						Origin: Vec2{s.Rect.Origin[0], s.Rect.Origin[1] + fileSelectorRowH},
						Size:   s.Rect.Size,
					}
					break
				}
			}
		}
		assertIdleHoverActiveDiffs(t, "FileSelectorRow", Vec2{440, 300}, fsView, func(FrameOutputData) Rect { return row1Rect })
		if selPath != filepath.Join(dir, "beta.txt") {
			t.Errorf("FileSelectorRow click after PressAction release picked %q, want %q", selPath, filepath.Join(dir, "beta.txt"))
		}
	})
}

func TestColorMathHelpersNoNaN(t *testing.T) {
	// Ensure compositeOverHSLA and hslaContrastRatio stay well-behaved across extreme inputs.
	pairs := [][2]Vec4{
		{{0, 0, 0, 1}, {0, 0, 100, 0.5}},
		{{221, 83, 52, 1}, {220, 18, 20, 0.18}},
		{{217, 64, 24, 1}, {222, 18, 92, 0.19}},
		{{0, 0, 100, 1}, {0, 0, 0, 0}},
	}
	for _, p := range pairs {
		c := compositeOverHSLA(p[0], p[1])
		for i := range 4 {
			if math.IsNaN(float64(c[i])) || math.IsInf(float64(c[i]), 0) {
				t.Fatalf("compositeOverHSLA(%v, %v) produced invalid component %v", p[0], p[1], c)
			}
		}
		cr := hslaContrastRatio(p[0], p[1])
		if math.IsNaN(cr) || cr < 1 || cr > 21.01 {
			t.Fatalf("hslaContrastRatio(%v, %v) = %v out of [1, 21]", p[0], p[1], cr)
		}
	}
}
