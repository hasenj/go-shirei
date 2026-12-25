package widgets

import (
	"testing"

	"go.hasen.dev/shirei"
	. "go.hasen.dev/shirei"
)

func TestSpinBoxDraftBufferClampingAndEscapeRevert(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	ResetInputSession()
	defer ResetInputSession()

	val := 20
	changes := 0
	var outsideId ContainerId

	view := func() {
		Container(Attrs(Viewport, Pad(16), Gap(12)), func() {
			NextAccessName("qty")
			NextAccessLabel("Quantity")
			if SpinBoxExt(&val, SpinBoxAttrs[int]{Min: 10, Max: 50, Step: 5, FixedWidth: true, MinWidth: 160}) {
				changes++
			}
			Button(NoIcon, "Outside")
			outsideId = GetLastId()
		})
	}

	win := Vec2{400, 200}
	for range 3 {
		runTableFrame(win, nil, view)
	}

	sb, ok := QueryContainer("qty")
	if !ok || sb.Role != "spinbutton" || sb.Value != "20" || !sb.Numeric || sb.Min != 10 || sb.Max != 50 || sb.Step != 5 {
		t.Fatalf("unexpected initial spinbutton access: ok=%v node=%+v", ok, sb)
	}

	// Focus input and replace text with partial out-of-range prefix "1".
	FocusImmediateOn(sb.Container)
	runTableFrame(win, nil, view)
	// Select all + type "1".
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		fi.Key = KeyA
		in.Modifiers = PrimaryMod()
	}, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.Modifiers = 0
		fi.Text = "1"
	}, view)

	sb, _ = QueryContainer("qty")
	if sb.Value != "1" {
		t.Fatalf("partial typing '1' was clobbered: draft=%q", sb.Value)
	}
	if val != 20 {
		t.Fatalf("out-of-range partial '1' should not mutate *value yet, got %d", val)
	}

	// Continue typing "5" -> "15" (valid in [10, 50]): updates *value live!
	runTableFrame(win, func(fi *FrameInputData, _ *InputStateData) {
		fi.Text = "5"
	}, view)
	if val != 15 || changes != 1 {
		t.Fatalf("typing '15': val=%d changes=%d, want 15 / 1", val, changes)
	}

	// Select all, type "999", press Enter -> clamps to Max=50.
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		fi.Key = KeyA
		in.Modifiers = PrimaryMod()
	}, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.Modifiers = 0
		fi.Text = "999"
	}, view)
	runTableFrame(win, func(fi *FrameInputData, _ *InputStateData) {
		fi.Key = KeyEnter
	}, view)
	sb, _ = QueryContainer("qty")
	if val != 50 || sb.Value != "50" {
		t.Fatalf("Enter clamp: val=%d draft=%q, want 50 / '50'", val, sb.Value)
	}

	// Type invalid "abc" then Escape -> reverts draft to "50" and consumes Escape.
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		fi.Key = KeyA
		in.Modifiers = PrimaryMod()
	}, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.Modifiers = 0
		fi.Text = "abc"
	}, view)
	runTableFrame(win, func(fi *FrameInputData, _ *InputStateData) {
		fi.Key = KeyEscape
	}, view)
	sb, _ = QueryContainer("qty")
	if val != 50 || sb.Value != "50" {
		t.Fatalf("Escape revert: val=%d draft=%q, want 50 / '50'", val, sb.Value)
	}

	// Type "2" then blur by focusing Outside -> commits and clamps to Min=10!
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		fi.Key = KeyA
		in.Modifiers = PrimaryMod()
	}, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.Modifiers = 0
		fi.Text = "2"
	}, view)
	FocusImmediateOn(outsideId)
	runTableFrame(win, nil, view)
	sb, _ = QueryContainer("qty")
	if val != 10 || sb.Value != "10" {
		t.Fatalf("blur commit clamp: val=%d draft=%q, want 10 / '10'", val, sb.Value)
	}
}

func TestSpinBoxFloatStepShiftWheelButtonsTabAndAccess(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	ResetInputSession()
	defer ResetInputSession()

	opacity := f32(0.1)
	locked := 42
	readOnly := 10
	var nextBtnId ContainerId

	view := func() {
		Container(Attrs(Viewport, Pad(16), Gap(10)), func() {
			NextAccessName("opacity")
			SpinBoxExt(&opacity, SpinBoxAttrs[f32]{Min: 0, Max: 1, Step: 0.1, FixedWidth: true, MinWidth: 160})

			NextAccessName("next-btn")
			Button(NoIcon, "Next")
			nextBtnId = GetLastId()

			NextAccessName("disabled-spin")
			SpinBoxExt(&locked, SpinBoxAttrs[int]{Min: 0, Max: 100, Disabled: true, FixedWidth: true, MinWidth: 120})

			NextAccessName("ro-spin")
			SpinBoxExt(&readOnly, SpinBoxAttrs[int]{Min: 0, Max: 100, ReadOnly: true, FixedWidth: true, MinWidth: 120})
		})
	}

	win := Vec2{420, 260}
	for range 3 {
		runTableFrame(win, nil, view)
	}

	opNode, ok := QueryContainer("opacity")
	if !ok {
		t.Fatal("missing opacity spinbutton")
	}

	// Wheel over UNFOCUSED SpinBox must be ignored.
	opCenter := Vec2{opNode.Bounds.Origin[0] + opNode.Bounds.Size[0]/2, opNode.Bounds.Origin[1] + opNode.Bounds.Size[1]/2}
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) { in.MousePoint = opCenter }, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = opCenter
		fi.Scroll = Vec2{0, -24}
	}, view)
	if opacity != 0.1 {
		t.Fatalf("unfocused wheel mutated opacity to %v", opacity)
	}

	// Focus SpinBox: Up twice -> 0.1 + 0.1 + 0.1 = 0.3 (exact, no IEEE-754 noise!).
	FocusImmediateOn(opNode.Container)
	runTableFrame(win, nil, view)
	runTableFrame(win, func(fi *FrameInputData, _ *InputStateData) { fi.Key = KeyUp }, view)
	runTableFrame(win, func(fi *FrameInputData, _ *InputStateData) { fi.Key = KeyUp }, view)
	opNode, _ = QueryContainer("opacity")
	if Absf32(opacity-0.3) > 1e-6 || opNode.Value != "0.3" {
		t.Fatalf("float step 0.1+0.2: opacity=%v draft=%q, want 0.3 / '0.3'", opacity, opNode.Value)
	}

	// Focused + hovered wheel increments by one step -> 0.4.
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = opCenter
		fi.Scroll = Vec2{0, -24}
	}, view)
	if Absf32(opacity-0.4) > 1e-6 {
		t.Fatalf("focused wheel increment: opacity=%v, want 0.4", opacity)
	}

	// Shift+Up -> 10x step (clamped to Max=1.0).
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		fi.Key = KeyUp
		in.Modifiers = ModShift
	}, view)
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
		in.Modifiers = 0
	}, view)
	if Absf32(opacity-1.0) > 1e-6 {
		t.Fatalf("Shift+Up clamp: opacity=%v, want 1.0", opacity)
	}

	// Click '-' stepper button: steps down to 0.9 and keeps focus on the input.
	var decNode AccessNode
	out := runTableFrame(win, nil, view)
	for _, n := range out.Access {
		if n.Role == "button" && n.Label == "Decrement" {
			decNode = n
			break
		}
	}
	if decNode.ID == 0 {
		t.Fatal("missing Decrement button")
	}
	decPt := Vec2{decNode.Bounds.Origin[0] + decNode.Bounds.Size[0]/2, decNode.Bounds.Origin[1] + decNode.Bounds.Size[1]/2}
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) { in.MousePoint = decPt }, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = decPt
		in.MouseButton = MousePrimary
		fi.Mouse = MouseClick | MouseRelease
	}, view)
	if Absf32(opacity-0.9) > 1e-6 {
		t.Fatalf("Decrement button click: opacity=%v, want 0.9", opacity)
	}
	if !IdHasFocus(opNode.Container) {
		t.Fatal("Decrement button click should keep focus on SpinBox input")
	}

	// Single Tab stop: Tab from SpinBox moves directly to Next button (skips -/+).
	runTableFrame(win, func(fi *FrameInputData, _ *InputStateData) { fi.Key = KeyTab }, view)
	runTableFrame(win, nil, view)
	if !IdHasFocus(nextBtnId) {
		t.Fatalf("Tab from SpinBox should focus Next button directly, got %v", FocusedId())
	}

	// AccessDecrement & AccessSetValue actions on spinbutton.
	runTableFrame(win, func(fi *FrameInputData, _ *InputStateData) {
		fi.AccessAction = AccessAction{ID: opNode.ID, Kind: AccessDecrement}
	}, view)
	if Absf32(opacity-0.8) > 1e-6 {
		t.Fatalf("AccessDecrement: opacity=%v, want 0.8", opacity)
	}
	runTableFrame(win, func(fi *FrameInputData, _ *InputStateData) {
		fi.AccessAction = AccessAction{ID: opNode.ID, Kind: AccessSetValue, Value: 0.25}
	}, view)
	if Absf32(opacity-0.25) > 1e-6 {
		t.Fatalf("AccessSetValue: opacity=%v, want 0.25", opacity)
	}

	// ReadOnly spinbutton ignores Up/Down & typing.
	roNode, _ := QueryContainer("ro-spin")
	FocusImmediateOn(roNode.Container)
	runTableFrame(win, nil, view)
	runTableFrame(win, func(fi *FrameInputData, _ *InputStateData) { fi.Key = KeyUp }, view)
	runTableFrame(win, func(fi *FrameInputData, _ *InputStateData) { fi.Text = "99" }, view)
	if readOnly != 10 {
		t.Fatalf("ReadOnly SpinBox mutated to %d", readOnly)
	}
	// Disabled spinbutton is marked Disabled and non-focusable.
	disNode, _ := QueryContainer("disabled-spin")
	if !disNode.Disabled || disNode.Focusable {
		t.Fatalf("Disabled SpinBox access = %+v, want Disabled=true Focusable=false", disNode)
	}
}
