package widgets

import (
	"testing"
	"time"

	"go.hasen.dev/shirei"
	. "go.hasen.dev/shirei"
)

func TestCalendarNavigationMonthYearModesAndMinMax(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	ResetInputSession()
	defer ResetInputSession()

	// MinDate has time-of-day 14:30: today's 00:00 cell MUST stay enabled!
	now := time.Now()
	minDate := time.Date(now.Year(), now.Month(), now.Day(), 14, 30, 0, 0, time.Local)
	maxDate := time.Date(now.Year(), now.Month(), now.Day()+10, 0, 0, 0, 0, time.Local)
	yesterday := time.Date(now.Year(), now.Month(), now.Day()-1, 0, 0, 0, 0, time.Local)
	todayStr := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local).Format("2006-01-02")
	yesterdayStr := yesterday.Format("2006-01-02")

	var selected time.Time
	changes := 0

	view := func() {
		Container(Attrs(Viewport, Pad(16)), func() {
			if CalendarExt(&selected, CalendarAttrs{
				MinDate:      minDate,
				MaxDate:      maxDate,
				FirstWeekday: time.Monday,
			}) {
				changes++
			}
		})
	}

	win := Vec2{360, 380}
	var out FrameOutputData
	for range 3 {
		out = runTableFrame(win, nil, view)
	}

	findBtn := func(access []AccessNode, label string) (AccessNode, bool) {
		for _, n := range access {
			if n.Role == "button" && n.Label == label {
				return n, true
			}
		}
		return AccessNode{}, false
	}

	// Verify today is enabled even though MinDate is today at 14:30.
	todayBtn, ok := findBtn(out.Access, todayStr)
	if !ok || todayBtn.Disabled {
		t.Fatalf("today (%s) should be enabled when MinDate has time 14:30: ok=%v node=%+v", todayStr, ok, todayBtn)
	}
	// Verify yesterday is disabled and clicking it does nothing.
	if yBtn, ok := findBtn(out.Access, yesterdayStr); ok {
		if !yBtn.Disabled {
			t.Fatalf("yesterday (%s) should be disabled", yesterdayStr)
		}
		pt := Vec2{yBtn.Bounds.Origin[0] + yBtn.Bounds.Size[0]/2, yBtn.Bounds.Origin[1] + yBtn.Bounds.Size[1]/2}
		runTableFrame(win, func(_ *FrameInputData, in *InputStateData) { in.MousePoint = pt }, view)
		runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
			in.MousePoint = pt
			in.MouseButton = MousePrimary
			fi.Mouse = MouseClick | MouseRelease
		}, view)
		if !selected.IsZero() {
			t.Fatalf("clicking disabled date selected %v", selected)
		}
	}

	// Switch to Month mode -> pick January -> returns to Days.
	monthBtn, ok := findBtn(out.Access, "Select month")
	if !ok {
		t.Fatal("missing Select month button")
	}
	pt := Vec2{monthBtn.Bounds.Origin[0] + monthBtn.Bounds.Size[0]/2, monthBtn.Bounds.Origin[1] + monthBtn.Bounds.Size[1]/2}
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) { in.MousePoint = pt }, view)
	out = runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = pt
		in.MouseButton = MousePrimary
		fi.Mouse = MouseClick | MouseRelease
	}, view)
	out = runTableFrame(win, nil, view)
	janBtn, ok := findBtn(out.Access, "January")
	if !ok {
		t.Fatal("Month picker mode did not display January button")
	}
	pt = Vec2{janBtn.Bounds.Origin[0] + janBtn.Bounds.Size[0]/2, janBtn.Bounds.Origin[1] + janBtn.Bounds.Size[1]/2}
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) { in.MousePoint = pt }, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = pt
		in.MouseButton = MousePrimary
		fi.Mouse = MouseClick | MouseRelease
	}, view)
	out = runTableFrame(win, nil, view)

	// Switch to Year mode -> Escape returns cleanly to Days mode.
	yearBtn, ok := findBtn(out.Access, "Select year")
	if !ok {
		t.Fatal("missing Select year button after returning from Month mode")
	}
	pt = Vec2{yearBtn.Bounds.Origin[0] + yearBtn.Bounds.Size[0]/2, yearBtn.Bounds.Origin[1] + yearBtn.Bounds.Size[1]/2}
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) { in.MousePoint = pt }, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = pt
		in.MouseButton = MousePrimary
		fi.Mouse = MouseClick | MouseRelease
	}, view)
	out = runTableFrame(win, nil, view)
	if _, ok := findBtn(out.Access, "Year range"); !ok {
		t.Fatal("Year picker mode did not activate")
	}
	runTableFrame(win, func(fi *FrameInputData, _ *InputStateData) { fi.Key = KeyEscape }, view)
	out = runTableFrame(win, nil, view)
	if _, ok := findBtn(out.Access, "Today"); !ok {
		t.Fatal("Escape from Year mode did not return cleanly")
	}

	// Click "Today" button -> selects today.
	todayFooter, _ := findBtn(out.Access, "Today")
	pt = Vec2{todayFooter.Bounds.Origin[0] + todayFooter.Bounds.Size[0]/2, todayFooter.Bounds.Origin[1] + todayFooter.Bounds.Size[1]/2}
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) { in.MousePoint = pt }, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = pt
		in.MouseButton = MousePrimary
		fi.Mouse = MouseClick | MouseRelease
	}, view)
	if selected.Format("2006-01-02") != todayStr || changes != 1 {
		t.Fatalf("Today click: selected=%v changes=%d, want %s / 1", selected, changes, todayStr)
	}
}

func TestCalendarKeyboardNavAndMonthEndClamping(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	ResetInputSession()
	defer ResetInputSession()

	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		loc = time.UTC
	}
	selected := time.Date(2026, time.January, 31, 0, 0, 0, 0, loc)

	view := func() {
		Container(Attrs(Viewport, Pad(16)), func() {
			CalendarExt(&selected, CalendarAttrs{})
		})
	}

	win := Vec2{320, 360}
	var out FrameOutputData
	for range 3 {
		out = runTableFrame(win, nil, view)
	}

	var gridNode AccessNode
	for _, n := range out.Access {
		if n.Role == "grid" {
			gridNode = n
			break
		}
	}
	if gridNode.ID == 0 {
		t.Fatal("missing role=grid on Calendar")
	}

	FocusImmediateOn(gridNode.Container)
	runTableFrame(win, nil, view)

	sendKey := func(k KeyCode, mods Modifiers) {
		runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
			fi.Key = k
			in.Modifiers = mods
		}, view)
	}

	// PageDown from Jan 31, 2026 must clamp to Feb 28, 2026 (not overflow to March!).
	sendKey(KeyPageDown, 0)
	sendKey(KeyEnter, 0)
	if selected.Format("2006-01-02") != "2026-02-28" {
		t.Fatalf("Jan 31 PageDown clamp got %s, want 2026-02-28", selected.Format("2006-01-02"))
	}

	// Step across 2026-03-08 US DST spring-forward boundary (+7 days = Mar 7, +1 day = Mar 8, +1 day = Mar 9).
	sendKey(KeyDown, 0)  // 2026-03-07
	sendKey(KeyRight, 0) // 2026-03-08 (23h DST day)
	sendKey(KeyRight, 0) // 2026-03-09
	sendKey(KeyEnter, 0)
	if selected.Format("2006-01-02") != "2026-03-09" || selected.Hour() != 0 {
		t.Fatalf("DST keyboard step got %v, want 2026-03-09 00:00", selected)
	}

	// Shift+PageDown jumps +1 year -> 2027-03-09.
	sendKey(KeyPageDown, ModShift)
	sendKey(KeyEnter, 0)
	if selected.Format("2006-01-02") != "2027-03-09" {
		t.Fatalf("Shift+PageDown got %s, want 2027-03-09", selected.Format("2006-01-02"))
	}
}

func TestDatePickerTriggerEditableClearableAndPopupFlip(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	ResetInputSession()
	defer ResetInputSession()

	d1 := time.Date(2026, time.May, 15, 0, 0, 0, 0, time.UTC)
	d2 := time.Time{}
	c1, c2 := 0, 0
	var dp1Id ContainerId

	view := func() {
		Container(Attrs(Viewport, FixSize(460, 420), Pad(12)), func() {
			// Editable DatePicker at top
			NextAccessName("dp-edit")
			if DatePickerExt(&d2, DatePickerAttrs{
				Editable:  true,
				Clearable: true,
				Width:     220,
			}) {
				c2++
			}

			Filler(1)

			// Trigger-mode DatePicker pinned near bottom edge to verify auto-flip ABOVE trigger!
			NextAccessName("dp-bottom")
			if DatePickerExt(&d1, DatePickerAttrs{
				Clearable: true,
				Width:     200,
			}) {
				c1++
			}
			dp1Id = GetLastId()
		})
	}

	win := Vec2{460, 420}
	for range 3 {
		runTableFrame(win, nil, view)
	}

	// 1. Editable mode: type "2026-07-04" + Enter -> parses and updates d2!
	editNode, ok := QueryContainer("dp-edit")
	if !ok {
		t.Fatal("missing dp-edit")
	}
	FocusImmediateOn(editNode.Container)
	runTableFrame(win, nil, view)
	runTableFrame(win, func(fi *FrameInputData, _ *InputStateData) { fi.Text = "2026-07-04" }, view)
	runTableFrame(win, func(fi *FrameInputData, _ *InputStateData) { fi.Key = KeyEnter }, view)
	if d2.Format("2006-01-02") != "2026-07-04" || c2 != 1 {
		t.Fatalf("Editable DatePicker Enter: d2=%v c2=%d, want 2026-07-04 / 1", d2, c2)
	}

	// 2. Bottom trigger-mode DatePicker: open popup, verify flip ABOVE trigger, pick 2026-05-20.
	trigRect := GetScreenRectOf(dp1Id)
	// Click left side of trigger (away from 'x' clear button).
	trigPt := Vec2{trigRect.Origin[0] + 40, trigRect.Origin[1] + trigRect.Size[1]/2}
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) { in.MousePoint = trigPt }, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = trigPt
		in.MouseButton = MousePrimary
		fi.Mouse = MouseClick | MouseRelease
	}, view)
	out := runTableFrame(win, nil, view)

	var day20 AccessNode
	for _, n := range out.Access {
		if n.Role == "button" && n.Label == "2026-05-20" {
			day20 = n
			break
		}
	}
	if day20.ID == 0 {
		t.Fatal("DatePicker popup did not open or missing 2026-05-20")
	}
	if day20.Bounds.Origin[1] >= trigRect.Origin[1] {
		t.Fatalf("bottom-edge DatePicker popup did not flip above trigger: dayY=%.1f triggerY=%.1f", day20.Bounds.Origin[1], trigRect.Origin[1])
	}

	// Click 2026-05-20 -> synchronous return true + closes popup!
	pt20 := Vec2{day20.Bounds.Origin[0] + day20.Bounds.Size[0]/2, day20.Bounds.Origin[1] + day20.Bounds.Size[1]/2}
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) { in.MousePoint = pt20 }, view)
	out = runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = pt20
		in.MouseButton = MousePrimary
		fi.Mouse = MouseClick | MouseRelease
	}, view)
	if d1.Format("2006-01-02") != "2026-05-20" || c1 != 1 {
		t.Fatalf("DatePicker popup pick: d1=%v c1=%d, want 2026-05-20 / 1", d1, c1)
	}
	for _, n := range out.Access {
		if n.Role == "grid" {
			t.Fatal("DatePicker popup should close after picking a date")
		}
	}

	// 3. Click 'x' Clear button on dp-bottom -> clears d1 WITHOUT opening popup!
	var clearBtn AccessNode
	for _, n := range out.Access {
		if n.Role == "button" && n.Label == "Clear date" && n.Bounds.Origin[1] > 300 {
			clearBtn = n
			break
		}
	}
	if clearBtn.ID == 0 {
		t.Fatal("missing Clear date button on bottom DatePicker")
	}
	cPt := Vec2{clearBtn.Bounds.Origin[0] + clearBtn.Bounds.Size[0]/2, clearBtn.Bounds.Origin[1] + clearBtn.Bounds.Size[1]/2}
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) { in.MousePoint = cPt }, view)
	out = runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = cPt
		in.MouseButton = MousePrimary
		fi.Mouse = MouseClick | MouseRelease
	}, view)
	if !d1.IsZero() || c1 != 2 {
		t.Fatalf("Clear date click: d1=%v c1=%d, want zero / 2", d1, c1)
	}
	for _, n := range out.Access {
		if n.Role == "grid" {
			t.Fatal("clicking Clear date button should not open popup")
		}
	}
}
