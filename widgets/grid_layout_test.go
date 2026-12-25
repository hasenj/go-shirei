package widgets

import (
	"testing"

	"go.hasen.dev/shirei"

	. "go.hasen.dev/shirei"
)

// Verifies stock widgets (TextInput, Select, HDivider, Button) work inside
// 2D Grid cells with zero widget changes because Grid preserves parent.Row == false.
func TestStockWidgetsInsideGridCells(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	name := "Alice"
	role := 0
	roles := []SelectOption[int]{
		{Value: 0, Label: "Admin"},
		{Value: 1, Label: "Editor"},
		{Value: 2, Label: "Viewer"},
	}
	var inputId, selectId, dividerId, saveBtnId ContainerId
	var saved bool

	view := func() {
		Container(Attrs(NoAnimate, FixWidth(410), GridTracks(TrackFixed(100), TrackFr(1)), GridGap(10, 12), CrossMid), func() {
			Label("Name")
			TextInput(&name)
			inputId = GetLastId()

			Label("Role")
			SelectExt(&role, roles, SelectAttrs{Expand: true})
			selectId = GetLastId()

			Container(Attrs(Expand, ColSpan(2)), func() {
				HDivider()
				dividerId = GetLastId()
			})

			Container(Attrs(Expand, ColSpan(2), Row, MainAlign(AlignEnd)), func() {
				if Button(IconGlyph{}, "Save") {
					saved = true
				}
				saveBtnId = GetLastId()
			})
		})
	}

	runCtrlFrame(Vec2{440, 300}, Vec2{}, 0, 0, 0, "", view)

	// TrackFixed(100) + colGap(10) + TrackFr(1) = 300px in a 410px grid.
	inRect := GetResolvedRectOf(inputId)
	if Absf32(inRect.Origin[0]-110) > 0.5 || Absf32(inRect.Size[0]-300) > 0.5 {
		t.Fatalf("TextInput in 1fr grid cell: rect=%+v, want X=110 W=300", inRect)
	}
	selRect := GetResolvedRectOf(selectId)
	if Absf32(selRect.Origin[0]-110) > 0.5 || Absf32(selRect.Size[0]-300) > 0.5 {
		t.Fatalf("Select in 1fr grid cell: rect=%+v, want X=110 W=300", selRect)
	}
	divRect := GetResolvedRectOf(dividerId)
	if Absf32(divRect.Size[0]-410) > 0.5 || divRect.Size[1] < 0.5 {
		t.Fatalf("HDivider in ColSpan(2) grid cell: rect=%+v, want W=410 H>0", divRect)
	}
	clickCenterOf(Vec2{440, 300}, saveBtnId, view)
	if !saved {
		t.Fatal("Save button inside ColSpan(2) grid row did not activate on click")
	}
}
