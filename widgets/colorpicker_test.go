package widgets

import (
	"testing"

	"go.hasen.dev/shirei"
	. "go.hasen.dev/shirei"
)

func TestColorPickerHSVStabilityHexAndImageCache(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	ResetInputSession()
	defer ResetInputSession()

	col := Vec4{210, 80, 50, 1}
	changes := 0

	view := func() {
		Container(Attrs(Viewport, Pad(16)), func() {
			if ColorPickerExt(&col, ColorPickerAttrs{Width: 220, PadHeight: 140, ShowPresets: true}) {
				changes++
			}
		})
	}

	win := Vec2{320, 420}
	var out FrameOutputData
	for range 3 {
		out = runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
			in.MousePoint = Vec2{-10, -10}
		}, view)
	}

	// Verify idle stability: zero NextFrameRequested, identical ImageData.Generation and SurfacesHash.
	var padImageID ImageId
	for _, s := range out.Surfaces {
		if s.ImageId != 0 && s.Rect.Size[0] >= 200 && s.Rect.Size[1] >= 120 {
			padImageID = s.ImageId
			break
		}
	}
	if padImageID == 0 {
		t.Fatal("could not find 2D color pad surface image")
	}
	genIdle1 := LookupImage(padImageID).Generation
	hashIdle1 := out.SurfacesHash

	out2 := runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
		in.MousePoint = Vec2{-10, -10}
	}, view)
	if out2.NextFrameRequested {
		t.Fatal("idle ColorPicker requested a next frame")
	}
	if LookupImage(padImageID).Generation != genIdle1 {
		t.Fatalf("idle frame bumped pad ImageData.Generation: %d -> %d", genIdle1, LookupImage(padImageID).Generation)
	}
	if out2.SurfacesHash != hashIdle1 {
		t.Fatal("idle frame changed SurfacesHash")
	}

	// SoftRenderer sanity check: renders non-empty pixels without panic.
	fb := RenderToBuffer(out2.Surfaces, 1)
	if fb == nil || fb.W <= 0 || fb.H <= 0 {
		t.Fatalf("SoftRenderer returned empty framebuffer: %+v", fb)
	}

	// Locate 2D pad, Hue slider, and Hex input via access tree.
	var padNode, hueNode, hexNode AccessNode
	for _, n := range out2.Access {
		switch n.Label {
		case "Color saturation and brightness":
			padNode = n
		case "Hue":
			hueNode = n
		case "Hex color":
			hexNode = n
		}
	}
	if padNode.ID == 0 || hueNode.ID == 0 || hexNode.ID == 0 {
		t.Fatalf("missing ColorPicker access nodes: pad=%d hue=%d hex=%d", padNode.ID, hueNode.ID, hexNode.ID)
	}

	// Drag 2D pad to top-left (pure white: sv=0, v=1) and bottom-left (pure black: sv=0, v=0).
	// Hue MUST remain 210° and never snap to 0°!
	topLeft := Vec2{padNode.Bounds.Origin[0] + 1, padNode.Bounds.Origin[1] + 1}
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) { in.MousePoint = topLeft }, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = topLeft
		in.MouseButton = MousePrimary
		fi.Mouse = MouseClick
	}, view)
	bottomLeft := Vec2{padNode.Bounds.Origin[0] + 1, padNode.Bounds.Origin[1] + padNode.Bounds.Size[1] - 1}
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = bottomLeft
		in.MouseButton = MousePrimary
		fi.Mouse = MouseRelease
	}, view)
	if Absf32(col[HUE]-210) > 1 {
		t.Fatalf("dragging pad to black snapped Hue to %.1f, want 210", col[HUE])
	}
	if col[LIGHT] > 2 {
		t.Fatalf("dragging pad to bottom-left should yield near-black L, got %.1f", col[LIGHT])
	}

	// Drag Hue slider to ~120° (press then release across frames like a real pointer drag)
	// and verify pad ImageData.Generation bumps!
	hueMid := Vec2{hueNode.Bounds.Origin[0] + hueNode.Bounds.Size[0]*0.33, hueNode.Bounds.Origin[1] + hueNode.Bounds.Size[1]/2}
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) { in.MousePoint = hueMid }, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = hueMid
		in.MouseButton = MousePrimary
		fi.Mouse = MouseClick
	}, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = hueMid
		in.MouseButton = MousePrimary
		fi.Mouse = MouseRelease
	}, view)
	runTableFrame(win, nil, view)
	if Absf32(col[HUE]-210) < 20 {
		t.Fatalf("dragging Hue slider did not move hue: got %.1f", col[HUE])
	}
	if LookupImage(padImageID).Generation == genIdle1 {
		t.Fatal("Hue change did not bump 2D pad ImageData.Generation")
	}

	// Hex input round-trip: enter "#FF804080" -> exact RGB + half alpha.
	FocusImmediateOn(hexNode.Container)
	runTableFrame(win, nil, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		fi.Key = KeyA
		in.Modifiers = PrimaryMod()
	}, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.Modifiers = 0
		fi.Text = "#FF804080"
	}, view)
	runTableFrame(win, func(fi *FrameInputData, _ *InputStateData) { fi.Key = KeyEnter }, view)
	gotHex := cpFormatHex(col, true)
	if gotHex != "#FF804080" {
		t.Fatalf("hex round-trip got %s, want #FF804080 (col=%v)", gotHex, col)
	}
}

func TestColorPickerButtonPopupEscapeAndSameFrameReturn(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	ResetInputSession()
	defer ResetInputSession()

	col := Vec4{221, 83, 52, 1}
	changeCount := 0
	var btnId ContainerId

	view := func() {
		Container(Attrs(Viewport, Pad(20)), func() {
			NextAccessName("accent-picker")
			if ColorPickerButtonExt(&col, ColorPickerButtonAttrs{
				ColorPickerAttrs: ColorPickerAttrs{ShowPresets: true},
				Width:            150,
			}) {
				changeCount++
			}
			btnId = GetLastId()
		})
	}

	win := Vec2{480, 420}
	for range 3 {
		runTableFrame(win, nil, view)
	}

	// Open popup by clicking trigger.
	out := clickCenterOf(win, btnId, view)
	var hexNode AccessNode
	var presetNode AccessNode
	for _, n := range out.Access {
		if n.Label == "Hex color" {
			hexNode = n
		}
		if n.Role == "button" && n.Label == "#1F1F1F" {
			presetNode = n
		}
	}
	if hexNode.ID == 0 {
		t.Fatal("ColorPickerButton popup did not open")
	}

	// Type dirty invalid text into Hex input: first Escape reverts hex and keeps popup OPEN; second Escape closes popup.
	FocusImmediateOn(hexNode.Container)
	runTableFrame(win, nil, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		fi.Key = KeyA
		in.Modifiers = PrimaryMod()
	}, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.Modifiers = 0
		fi.Text = "zzzz"
	}, view)

	out = runTableFrame(win, func(fi *FrameInputData, _ *InputStateData) { fi.Key = KeyEscape }, view)
	stillOpen := false
	for _, n := range out.Access {
		if n.Label == "Hex color" {
			stillOpen = true
			break
		}
	}
	if !stillOpen {
		t.Fatal("first Escape with dirty hex should revert hex and keep popup open")
	}

	runTableFrame(win, func(fi *FrameInputData, _ *InputStateData) { fi.Key = KeyEscape }, view)
	out = runTableFrame(win, nil, view)
	for _, n := range out.Access {
		if n.Label == "Hex color" {
			t.Fatal("second Escape should close ColorPickerButton popup")
		}
	}

	// Re-open popup and click a preset swatch -> ColorPickerButton returns true synchronously!
	out = clickCenterOf(win, btnId, view)
	presetNode = AccessNode{}
	for _, n := range out.Access {
		if n.Role == "button" && len(n.Label) == 7 && n.Label[0] == '#' && n.Label != cpFormatHex(col, false) {
			presetNode = n
			break
		}
	}
	if presetNode.ID == 0 {
		t.Fatal("no preset swatch found inside open popup")
	}
	beforeCount := changeCount
	pt := Vec2{presetNode.Bounds.Origin[0] + presetNode.Bounds.Size[0]/2, presetNode.Bounds.Origin[1] + presetNode.Bounds.Size[1]/2}
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) { in.MousePoint = pt }, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = pt
		in.MouseButton = MousePrimary
		fi.Mouse = MouseClick | MouseRelease
	}, view)
	if changeCount != beforeCount+1 {
		t.Fatalf("preset click inside popup did not return true synchronously: changeCount=%d, want %d", changeCount, beforeCount+1)
	}
}
