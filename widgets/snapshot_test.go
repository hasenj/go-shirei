package widgets

// Full-UI snapshot tests for widget compositions; see shirei.Snapshot for
// the harness and conventions (UPDATE_SNAPSHOTS=1, .actual.png on mismatch).

import (
	"fmt"
	"testing"

	. "go.hasen.dev/shirei"
)

func checkSnap(t *testing.T, r SnapResult) {
	t.Helper()
	switch {
	case r.Status == SnapSkip:
		t.Skip(r.Reason)
	case r.Err != nil:
		t.Fatal(r.Err)
	case r.Status == SnapMismatch:
		t.Errorf("render does not match snapshot %s; wrote %s", SnapAbsPath(r.Golden), SnapAbsPath(r.Actual))
	case r.Status == SnapCreated:
		t.Logf("created snapshot %s; review it and commit it", SnapAbsPath(r.Golden))
	}
}

// --- the widget gallery ---

type galleryRow struct {
	Name string
	Size int64
	Hits int
}

// deterministic pseudo-data: enough rows to overflow the viewport so the
// table's virtualization and scrollbar render
var galleryRows = func() []*galleryRow {
	words := []string{"alpha", "bravo", "charlie", "delta", "echo", "foxtrot", "golf", "hotel"}
	pkgs := []string{"runtime", "widgets", "shirei", "main"}
	out := make([]*galleryRow, 0, 40)
	for i := 0; i < 40; i++ {
		out = append(out, &galleryRow{
			Name: fmt.Sprintf("%s.%s%02d", pkgs[i%len(pkgs)], words[i%len(words)], i),
			Size: int64(i*i*137 + 42),
			Hits: (i * 31) % 97,
		})
	}
	return out
}()

func galleryColumns() []TableColumn[*galleryRow] {
	return []TableColumn[*galleryRow]{
		{
			Label: "Name",
			Cell:  func(r *galleryRow) { Label(r.Name) },
			Less:  func(a, b *galleryRow) bool { return a.Name < b.Name },
		},
		{
			Label: "Size", Width: 90, DefaultDesc: true,
			Cell: func(r *galleryRow) { Label(fmt.Sprintf("%d", r.Size)) },
			Less: func(a, b *galleryRow) bool { return a.Size < b.Size },
		},
		{
			Label: "Hits", Width: 70, DefaultDesc: true,
			Cell: func(r *galleryRow) { Label(fmt.Sprintf("%d", r.Hits)) },
			Less: func(a, b *galleryRow) bool { return a.Hits < b.Hits },
		},
	}
}

var (
	galleryCheckOn  = true
	galleryCheckOff = false
	galleryOption   = "b"
	gallerySlider   = float32(0.6)
	galleryInput    = "hello 世界"
)

// widgetGallery is a static composition exercising the widget set: buttons
// (incl. disabled), checkboxes, option buttons, a slider, a text input
// (auto-focused: focused styling + caret render), labels in several styles
// and scripts, and a sortable virtualized Table with a scrollbar.
func widgetGallery() {
	Container(Attrs(Row, Viewport, Background(0, 0, 98, 1)), func() {
		Container(Attrs(FixWidth(300), Expand, Clip, Pad(14), Gap(10), Background(0, 0, 94, 1)), func() {
			Label("Widget Gallery", FontWeight(WeightBold), FontSize(16))
			Label("mixed 日本語 and English 123", FontSize(12))
			Label("subtle italic caption", FontStyle(StyleItalic), FontSize(11), TextColor(0, 0, 45, 1))

			NextButtonType(ButtonPrimary)
			Button(NoIcon, "Primary Button")
			Container(Attrs(Row, Gap(8)), func() {
				CtrlButton(NoIcon, "Ctrl Button", true)
				CtrlButton(NoIcon, "Disabled", false)
			})

			CheckBox(&galleryCheckOn, "Enabled option")
			CheckBox(&galleryCheckOff, "Disabled option")
			OptionGroup(&galleryOption, func() {
				ModAttrs(Gap(10))
				OptionButton("Choice A", "a")
				OptionButton("Choice B", "b")
			})

			Slider(&gallerySlider, SliderAttrs{Min: 0, Max: 1, Width: 200})
			TextInput(&galleryInput)
		})

		Container(Attrs(Grow(1), Expand, Clip), func() {
			Table(nil, 28, galleryColumns(), galleryRows, func(r *galleryRow) any { return r }, 2)
		})
	})
}

func TestSnapshotWidgetGallery(t *testing.T) {
	checkSnap(t, Snapshot(t.Name(), "widget_gallery", 900, 640, widgetGallery))
}

// Pins that the bundled Lucide icon font is registered for headless renders:
// a regression turns every glyph below into a missing-glyph box.
func TestSnapshotIconGlyphs(t *testing.T) {
	checkSnap(t, Snapshot(t.Name(), "icon_glyphs", 340, 90, func() {
		Container(Attrs(Row, Viewport, CrossMid, Pad(16), Gap(14), Background(0, 0, 98, 1)), func() {
			Icon(IcoArrowUp, FontSize(24))
			Icon(IcoRefreshCw, FontSize(24))
			Button(IcoCopy, "Copy")
		})
	}))
}

func TestSnapshotWrappedTextSelection(t *testing.T) {
	checkSnap(t, Snapshot(t.Name(), "wrapped_text_selection", 260, 110, func() {
		Container(Attrs(Pad(12), Background(0, 0, 98, 1)), func() {
			attrs := DefaultTextStyle()
			attrs.FontSize = 14
			shaped := ShapeTextMax("alpha beta gamma delta epsilon", attrs, 150)
			Container(Attrs(MaxWidth(150)), func() {
				ShapedTextLayout(shaped, attrs, 6, 24)
			})
		})
	}))
}

func TestSnapshotTextEditorSelectionAndTabs(t *testing.T) {
	var doc TextDocument
	doc.SetText("//\tdive\t\thome screen\n//\tdive --open\tbrowse and edit\n\n" +
		"a\tvalue\nabc\tvalue\nabcd\t\tvalue\nabאבcd\tvalue\n\t日本語\tvalue")
	doc.SetSelection(LinePos{0, 2}, LinePos{6, 3})
	checkSnap(t, Snapshot(t.Name(), "text_editor_selection_tabs", 680, 260, func() {
		TextEditor(&doc, FontSize(16))
	}))
}

func snapshotTextInputIMEState(t *testing.T, name string, committed string, composition string) {
	t.Helper()
	checkSnap(t, Snapshot(t.Name(), name, 320, 70, func() {
		Container(Attrs(Pad(14), Background(0, 0, 98, 1)), func() {
			buf := committed
			GetInputState().Composition = composition
			GetInputState().CompositionSel = [2]int{0, len([]rune(composition))}
			activeTextInput().cursor = len([]rune(committed))
			activeTextInput().anchor = activeTextInput().cursor

			attrs := DefaultTextInputAttrs()
			attrs.MinWidth = 260
			TextInputExt(&buf, attrs)
		})
	}))
}

func TestSnapshotTextInputIMEState1(t *testing.T) {
	snapshotTextInputIMEState(t, "textinput_ime_state1_hiragana", "日本語での", "にゅうりょ")
}

func TestSnapshotTextInputIMEState2(t *testing.T) {
	snapshotTextInputIMEState(t, "textinput_ime_state2_converted", "日本語での", "入力")
}

func TestSnapshotTextInputIMEState3(t *testing.T) {
	snapshotTextInputIMEState(t, "textinput_ime_state3_committed", "日本語での入力", "")
}

func TestIconButtonHeightParityAndBoldContainer(t *testing.T) {
	scope := new(int)
	var plainH, iconH, boldIconW f32
	for range 3 {
		GetHost().WindowSize = Vec2{400, 120}
		GetHost().WindowScale = 1
		RunFrameFn(func() {
			ModAttrs(NoAnimate)
			ContainerWithKey(scope, Attrs(Row, CrossAlign(AlignStart), Gap(8)), func() {
				Container(Attrs(), func() {
					Button(NoIcon, "Deploy")
					plainH = GetResolvedHeight()
				})
				Container(Attrs(), func() {
					Button(IcoRocket, "Deploy")
					iconH = GetResolvedHeight()
				})
				Container(Attrs(AmendTextStyle(FontWeight(WeightBold))), func() {
					Icon(IcoSearch, FontSize(14))
					boldIconW = GetResolvedWidth()
				})
			})
		})
	}
	if plainH <= 0 || plainH != iconH {
		t.Fatalf("icon button height %.2f != plain button height %.2f", iconH, plainH)
	}
	if boldIconW <= 0 {
		t.Fatalf("icon inside bold container resolved width %.2f; expected > 0", boldIconW)
	}
}
