package widgets

import (
	"fmt"
	"strings"
	"testing"

	"go.hasen.dev/shirei"
	. "go.hasen.dev/shirei"
)

func TestWidgetCursorsControlsAndOverrides(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	ResetInputSession()
	defer ResetInputSession()

	var enabledBtn, disabledBtn, linkBox, cursorOnlyBox, customBtn, sliderBox ContainerId
	var sliderVal float32 = 0.5

	view := func() {
		ModAttrs(NoAnimate)
		Container(Attrs(Gap(8), Pad(10)), func() {
			Container(Attrs(), func() {
				enabledBtn = CurrentId()
				Button(NoIcon, "Save")
			})
			Container(Attrs(), func() {
				disabledBtn = CurrentId()
				NextButtonDisabled(true)
				Button(NoIcon, "Disabled")
			})
			Container(Attrs(), func() {
				linkBox = CurrentId()
				Link("Docs", "https://example.com")
			})
			cursorOnlyBox = Container(Attrs(FixSize(80, 20), Cursor(CursorPointer)), func() {})
			// Custom button skin with explicit Cursor(CursorGrab) must NOT be
			// overwritten by ProcessButtonEvents' DefaultCursor(CursorPointer).
			customBtn = Container(Attrs(FixSize(80, 28), Cursor(CursorGrab)), func() {
				ProcessButtonEvents(false)
			})
			Container(Attrs(), func() {
				sliderBox = CurrentId()
				Slider(&sliderVal, SliderAttrs{Min: 0, Max: 1, Width: 160})
			})
		})
	}

	step := func(pt Vec2, act MouseAction) FrameOutputData {
		GetHost().WindowSize = Vec2{400, 300}
		GetInputState().MousePoint = pt
		GetFrameInput().Mouse = act
		return RunFrameFn(view)
	}
	center := func(id ContainerId) Vec2 {
		r := GetScreenRectOf(id)
		return Vec2{r.Origin[0] + r.Size[0]/2, r.Origin[1] + r.Size[1]/2}
	}

	// Settle layout geometry.
	step(Vec2{380, 280}, 0)
	step(Vec2{380, 280}, 0)

	if got := step(center(enabledBtn), 0).Cursor; got != CursorPointer {
		t.Errorf("enabled Button: got %v, want CursorPointer", got)
	}
	if got := step(center(disabledBtn), 0).Cursor; got != CursorDefault {
		t.Errorf("disabled Button: got %v, want CursorDefault", got)
	}

	// Hovering a Link sets CursorPointer; hovering a cursor-only container
	// changes Cursor without mutating SurfacesHash.
	outside := step(Vec2{380, 280}, 0)
	overLink := step(center(linkBox), 0)
	if overLink.Cursor != CursorPointer {
		t.Errorf("Link: got %v, want CursorPointer", overLink.Cursor)
	}
	overCursorOnly := step(center(cursorOnlyBox), 0)
	if overCursorOnly.Cursor != CursorPointer {
		t.Errorf("cursor-only box: got %v, want CursorPointer", overCursorOnly.Cursor)
	}
	if overCursorOnly.SurfacesHash != outside.SurfacesHash {
		t.Errorf("cursor-only hover mutated SurfacesHash: %x != %x", overCursorOnly.SurfacesHash, outside.SurfacesHash)
	}

	if got := step(center(customBtn), 0).Cursor; got != CursorGrab {
		t.Errorf("custom ProcessButtonEvents with explicit Cursor(CursorGrab): got %v, want CursorGrab", got)
	}

	// Slider: hover + drag far off-track keeps CursorPointer until release.
	sc := center(sliderBox)
	if got := step(sc, 0).Cursor; got != CursorPointer {
		t.Errorf("Slider hover: got %v, want CursorPointer", got)
	}
	if got := step(sc, MouseClick).Cursor; got != CursorPointer {
		t.Errorf("Slider press: got %v, want CursorPointer", got)
	}
	if got := step(Vec2{380, 280}, 0).Cursor; got != CursorPointer {
		t.Errorf("Slider off-track drag: got %v, want CursorPointer", got)
	}
	if got := step(Vec2{380, 280}, MouseRelease).Cursor; got != CursorDefault {
		t.Errorf("Slider release outside: got %v, want CursorDefault", got)
	}
}

func TestWidgetCursorsTextInputAndTextEditor(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	ResetInputSession()
	defer ResetInputSession()

	var textVal = "hello world"
	var inputBox, editorBox ContainerId
	var lines []string
	for i := range 60 {
		lines = append(lines, fmt.Sprintf("line %02d: some sample text for cursor testing", i+1))
	}
	var doc TextDocument
	doc.SetText(strings.Join(lines, "\n"))

	view := func() {
		ModAttrs(NoAnimate)
		Container(Attrs(Gap(10), Pad(10)), func() {
			Container(Attrs(FixWidth(240)), func() {
				inputBox = CurrentId()
				TextInput(&textVal)
			})
			Container(Attrs(FixSize(320, 160)), func() {
				editorBox = CurrentId()
				TextEditor(&doc)
			})
		})
	}

	step := func(pt Vec2, act MouseAction, motion Vec2) CursorShape {
		GetHost().WindowSize = Vec2{400, 300}
		GetInputState().MousePoint = pt
		GetFrameInput().Mouse = act
		GetFrameInput().Motion = motion
		return RunFrameFn(view).Cursor
	}

	// Settle geometry.
	step(Vec2{390, 290}, 0, Vec2{})
	step(Vec2{390, 290}, 0, Vec2{})

	ir := GetScreenRectOf(inputBox)
	inCenter := Vec2{ir.Origin[0] + ir.Size[0]/2, ir.Origin[1] + ir.Size[1]/2}
	if got := step(inCenter, 0, Vec2{}); got != CursorText {
		t.Fatalf("TextInput hover: got %v, want CursorText", got)
	}
	if got := step(inCenter, MouseClick, Vec2{}); got != CursorText {
		t.Fatalf("TextInput press: got %v, want CursorText", got)
	}
	if got := step(Vec2{390, 290}, 0, Vec2{}); got != CursorText {
		t.Fatalf("TextInput drag outside box: got %v, want CursorText", got)
	}
	if got := step(Vec2{390, 290}, MouseRelease, Vec2{}); got != CursorDefault {
		t.Fatalf("TextInput release outside: got %v, want CursorDefault", got)
	}

	er := GetScreenRectOf(editorBox)
	// Text body (middle of editor) -> CursorText.
	bodyPt := Vec2{er.Origin[0] + 140, er.Origin[1] + 50}
	if got := step(bodyPt, 0, Vec2{}); got != CursorText {
		t.Fatalf("TextEditor body: got %v, want CursorText", got)
	}
	// Line-number gutter (left strip) -> CursorDefault.
	gutterPt := Vec2{er.Origin[0] + 10, er.Origin[1] + 50}
	if got := step(gutterPt, 0, Vec2{}); got != CursorDefault {
		t.Fatalf("TextEditor gutter: got %v, want CursorDefault", got)
	}
	// Right vertical scrollbar track -> CursorDefault (not inheriting CursorText).
	sbPt := Vec2{er.Origin[0] + er.Size[0] - 4, er.Origin[1] + 15}
	if got := step(sbPt, 0, Vec2{}); got != CursorDefault {
		t.Fatalf("TextEditor scrollbar hover: got %v, want CursorDefault", got)
	}
	// Dragging scrollbar thumb over text body keeps CursorDefault locked.
	if got := step(sbPt, MouseClick, Vec2{}); got != CursorDefault {
		t.Fatalf("TextEditor scrollbar press: got %v, want CursorDefault", got)
	}
	if got := step(bodyPt, 0, Vec2{0, 20}); got != CursorDefault {
		t.Fatalf("TextEditor scrollbar drag over text body: got %v, want CursorDefault", got)
	}
	step(bodyPt, MouseRelease, Vec2{})

	// Drag-selecting text from body across gutter keeps CursorText locked.
	step(bodyPt, 0, Vec2{})
	step(bodyPt, MouseClick, Vec2{})
	if got := step(gutterPt, 0, Vec2{}); got != CursorText {
		t.Fatalf("TextEditor drag-select over gutter: got %v, want CursorText", got)
	}
	if got := step(gutterPt, MouseRelease, Vec2{}); got != CursorDefault {
		t.Fatalf("TextEditor release over gutter: got %v, want CursorDefault", got)
	}
}

func TestWidgetCursorsDragAndDrop(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	ResetInputSession()
	defer ResetInputSession()

	var cardA, cardB ContainerId
	view := func() {
		ModAttrs(NoAnimate)
		Container(Attrs(Row, Gap(16), Pad(10)), func() {
			cardA = Container(Attrs(FixSize(80, 40), Cursor(CursorGrab)), func() {
				DragAndDrop("item-a")
			})
			cardB = Container(Attrs(FixSize(80, 40), Cursor(CursorText)), func() {
				CanDropHere[string]("slot-b")
			})
		})
	}

	step := func(pt Vec2, act MouseAction, motion Vec2) CursorShape {
		GetHost().WindowSize = Vec2{300, 120}
		GetInputState().MousePoint = pt
		GetFrameInput().Mouse = act
		GetFrameInput().Motion = motion
		return RunFrameFn(view).Cursor
	}

	step(Vec2{280, 100}, 0, Vec2{})
	step(Vec2{280, 100}, 0, Vec2{})

	ra := GetScreenRectOf(cardA)
	rb := GetScreenRectOf(cardB)
	ptA := Vec2{ra.Origin[0] + 20, ra.Origin[1] + 20}
	ptB := Vec2{rb.Origin[0] + 20, rb.Origin[1] + 20}

	if got := step(ptA, 0, Vec2{}); got != CursorGrab {
		t.Fatalf("hover draggable card: got %v, want CursorGrab", got)
	}
	// Press arms drag (still under threshold -> CursorGrab).
	if got := step(ptA, MouseClick, Vec2{}); got != CursorGrab {
		t.Fatalf("arm drag: got %v, want CursorGrab", got)
	}
	// Move past threshold onto sibling CursorText box -> SetCursor(CursorGrabbing) wins.
	if got := step(ptB, 0, Vec2Sub(ptB, ptA)); got != CursorGrabbing {
		t.Fatalf("active drag past threshold: got %v, want CursorGrabbing", got)
	}
	// Releasing over cardB immediately restores cardB's CursorText.
	if got := step(ptB, MouseRelease, Vec2{}); got != CursorText {
		t.Fatalf("release over cardB: got %v, want CursorText", got)
	}
}
