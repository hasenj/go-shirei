package widgets

import (
	"fmt"
	"strings"
	"time"

	. "go.hasen.dev/shirei"
)

// CalendarAttrs configures CalendarExt and CalendarStyled.
type CalendarAttrs struct {
	MinDate        time.Time    // zero = unbounded
	MaxDate        time.Time    // zero = unbounded
	FirstWeekday   time.Weekday // time.Sunday (0) default; time.Monday (1), etc.
	HideOutOfMonth bool         // true = leave leading/trailing cells blank
	Disabled       bool
	Accent         Vec4 // selected day & today-ring accent override
}

// DatePickerAttrs configures DatePickerExt and DatePickerStyled.
type DatePickerAttrs struct {
	CalendarAttrs
	Format      string // Go time layout; "" -> "2006-01-02"
	Placeholder string // "" -> "Select date..."
	Clearable   bool   // show '×' clear button when !selected.IsZero() && !Disabled
	Editable    bool   // true = typed TextInput + calendar trigger icon; false = Select-style button trigger
	Expand      bool
	Width       f32
	MinWidth    f32 // 0 -> comfort(140)
	ButtonType  ButtonType
	Look        ButtonLook
}

// DatePickerStyle supplies literal colors for CalendarStyled and DatePickerStyled.
type DatePickerStyle struct {
	Trigger     ButtonStyle
	Input       TextInputStyle
	Placeholder Vec4
	Popup       SurfaceColors
	HeaderText  Vec4
	WeekdayText Vec4
	DayText     Vec4
	OutOfMonth  Vec4
	Disabled    Vec4
	Hovered     Vec4
	Pressed     Vec4
	Selected    SurfaceColors // solid fill + contrasting OnSolid text
	TodayBorder Vec4
	TodayText   Vec4
	Divider     Vec4
	FocusRing   Vec4
}

// DatePickerStyleForScheme derives DatePickerStyle from an explicit ColorScheme.
func DatePickerStyleForScheme(s ColorScheme) DatePickerStyle {
	placeholder := s.MutedText
	if placeholder == (Vec4{}) {
		placeholder = s.TextInput.Placeholder
	}
	headerText := s.Menu.Surface.Text
	if headerText == (Vec4{}) {
		headerText = s.Surfaces.Panel.Text
	}
	weekdayText := s.MutedText
	if weekdayText == (Vec4{}) {
		weekdayText = headerText
		weekdayText[3] *= 0.65
	}
	outOfMonth := s.SubtleText
	if outOfMonth == (Vec4{}) {
		outOfMonth = weekdayText
	}
	disabledText := s.Menu.Disabled.Text
	if disabledText == (Vec4{}) {
		disabledText = s.TextInput.DisabledText
	}
	hovered := s.Buttons.Subtle.Hovered.Background
	if hovered == (Vec4{}) {
		hovered = s.Table.Hovered
	}
	pressed := s.Buttons.Subtle.Pressed.Background
	if pressed == (Vec4{}) {
		pressed = pressedFillFromHover(s.Menu.Surface.Background, hovered, headerText)
	}
	selectedBg := s.Tones.Accent.Solid
	selectedText := s.Tones.Accent.OnSolid
	if selectedBg == (Vec4{}) {
		selectedBg = s.FocusRing
		selectedText = ContrastingTextColor(selectedBg)
	}
	todayText := s.Tones.Accent.Text
	if todayText == (Vec4{}) {
		todayText = selectedBg
	}
	divider := s.Divider
	if divider == (Vec4{}) {
		divider = s.Menu.Separator
	}
	return DatePickerStyle{
		Trigger:     s.Buttons.Default,
		Input:       s.TextInput,
		Placeholder: placeholder,
		Popup:       s.Menu.Surface,
		HeaderText:  headerText,
		WeekdayText: weekdayText,
		DayText:     headerText,
		OutOfMonth:  outOfMonth,
		Disabled:    disabledText,
		Hovered:     hovered,
		Pressed:     pressed,
		Selected: SurfaceColors{
			Background: selectedBg,
			Text:       selectedText,
			Border:     selectedBg,
		},
		TodayBorder: selectedBg,
		TodayText:   todayText,
		Divider:     divider,
		FocusRing:   s.FocusRing,
	}
}

func datePickerStyleWithAccent(style DatePickerStyle, accent Vec4) DatePickerStyle {
	if accent == (Vec4{}) {
		return style
	}
	style.Selected.Background = accent
	style.Selected.Border = accent
	style.Selected.Text = ContrastingTextColor(accent)
	style.TodayBorder = accent
	style.TodayText = accent
	style.FocusRing = accent
	return style
}

func calPressedBg(style DatePickerStyle) Vec4 {
	if style.Pressed != (Vec4{}) {
		return style.Pressed
	}
	return pressedFillFromHover(style.Popup.Background, style.Hovered, style.HeaderText)
}

// ---- Pure-Go DST-safe calendar date helpers ----

var (
	calWeekdayShort = [7]string{"Su", "Mo", "Tu", "We", "Th", "Fr", "Sa"}
	calMonthShort   = [12]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
)

func calLocOf(t time.Time) *time.Location {
	if !t.IsZero() && t.Location() != nil {
		return t.Location()
	}
	return time.Local
}

func calDateOnly(t time.Time, loc *time.Location) time.Time {
	if t.IsZero() {
		return time.Time{}
	}
	if loc == nil {
		loc = calLocOf(t)
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
}

func calToday(loc *time.Location) time.Time {
	now := FrameTime()
	if now.IsZero() {
		now = time.Now()
	}
	if loc == nil {
		loc = time.Local
	}
	now = now.In(loc)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
}

// calDateCompare compares two dates by (Year, Month, Day) only, ignoring time of day.
func calDateCompare(a, b time.Time) int {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	if ay != by {
		if ay < by {
			return -1
		}
		return 1
	}
	if am != bm {
		if am < bm {
			return -1
		}
		return 1
	}
	if ad != bd {
		if ad < bd {
			return -1
		}
		return 1
	}
	return 0
}

func calSameSelection(a, b time.Time) bool {
	if a.IsZero() || b.IsZero() {
		return a.IsZero() == b.IsZero()
	}
	return calDateCompare(a, b) == 0
}

func calInRange(d, minD, maxD time.Time) bool {
	if !minD.IsZero() && calDateCompare(d, minD) < 0 {
		return false
	}
	if !maxD.IsZero() && calDateCompare(d, maxD) > 0 {
		return false
	}
	return true
}

func calClampDate(d, minD, maxD time.Time) time.Time {
	loc := calLocOf(d)
	if !minD.IsZero() && calDateCompare(d, minD) < 0 {
		return calDateOnly(minD, loc)
	}
	if !maxD.IsZero() && calDateCompare(d, maxD) > 0 {
		return calDateOnly(maxD, loc)
	}
	return d
}

func calDaysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func calAddDays(d time.Time, delta int) time.Time {
	return time.Date(d.Year(), d.Month(), d.Day()+delta, 0, 0, 0, 0, calLocOf(d))
}

func calAddMonthsClamped(d time.Time, deltaMonths int) time.Time {
	total := (d.Year()*12 + int(d.Month()-1)) + deltaMonths
	year := total / 12
	rem := total % 12
	if rem < 0 {
		rem += 12
		year--
	}
	month := time.Month(rem + 1)
	day := min(d.Day(), calDaysInMonth(year, month))
	return time.Date(year, month, day, 0, 0, 0, 0, calLocOf(d))
}

func calStepMonth(year int, month time.Month, delta int) (int, time.Month) {
	total := (year*12 + int(month-1)) + delta
	y := total / 12
	rem := total % 12
	if rem < 0 {
		rem += 12
		y--
	}
	return y, time.Month(rem + 1)
}

func calParseDateInput(s, format string, loc *time.Location) (time.Time, bool) {
	trim := strings.TrimSpace(s)
	if trim == "" {
		return time.Time{}, false
	}
	if loc == nil {
		loc = time.Local
	}
	if format == "" {
		format = "2006-01-02"
	}
	if t, err := time.ParseInLocation(format, trim, loc); err == nil {
		return calDateOnly(t, loc), true
	}
	if format != "2006-01-02" {
		if t, err := time.ParseInLocation("2006-01-02", trim, loc); err == nil {
			return calDateOnly(t, loc), true
		}
	}
	return time.Time{}, false
}

// ---- Calendar widget ----

type calendarMode uint8

const (
	calendarModeDays calendarMode = iota
	calendarModeMonths
	calendarModeYears
)

type calendarState struct {
	initialized   bool
	viewYear      int
	viewMonth     time.Month
	yearPageStart int
	focusedDate   time.Time
	lastSelected  time.Time
	mode          calendarMode
	gridId        ContainerId
}

// Calendar renders an inline month calendar bound to *selected using
// CurrentColorScheme. Returns true on frames where a date is chosen.
func Calendar(selected *time.Time) bool {
	return CalendarExt(selected, CalendarAttrs{})
}

// CalendarExt renders an inline month calendar with explicit attributes
// resolved against CurrentColorScheme.
func CalendarExt(selected *time.Time, attrs CalendarAttrs) bool {
	style := datePickerStyleWithAccent(DatePickerStyleForScheme(CurrentColorScheme), attrs.Accent)
	return CalendarStyled(selected, attrs, style)
}

// CalendarStyled renders an inline month calendar using only literal supplied
// colors (never reads CurrentColorScheme). Accent in attrs is ignored.
func CalendarStyled(selected *time.Time, attrs CalendarAttrs, style DatePickerStyle) bool {
	return calendarStyledImpl(selected, attrs, style, false)
}

func calendarStyledImpl(selected *time.Time, attrs CalendarAttrs, style DatePickerStyle, autoFocusGrid bool) bool {
	if selected == nil {
		var zero time.Time
		selected = &zero
	}
	loc := calLocOf(*selected)
	today := calToday(loc)

	cellSize := comfort(30)
	const cellGap f32 = 2
	calW := cellSize*7 + cellGap*6
	weekdayH := comfort(20)
	gridH := cellSize*6 + cellGap*5
	bodyH := weekdayH + 4 + gridH

	var changed bool
	Container(Attrs(FixWidth(calW), Gap(8)), func() {
		st := Use[calendarState]("calendar-state")

		if !st.initialized {
			anchor := today
			if !selected.IsZero() {
				anchor = calDateOnly(*selected, loc)
			}
			st.viewYear, st.viewMonth = anchor.Year(), anchor.Month()
			st.yearPageStart = st.viewYear - (st.viewYear % 12)
			st.focusedDate = calClampDate(anchor, attrs.MinDate, attrs.MaxDate)
			st.lastSelected = *selected
			st.initialized = true
		} else if !calSameSelection(*selected, st.lastSelected) {
			st.lastSelected = *selected
			if !selected.IsZero() {
				d := calDateOnly(*selected, loc)
				st.viewYear, st.viewMonth = d.Year(), d.Month()
				st.focusedDate = d
			}
		}

		// Consume Escape in Month/Year sub-modes to return to Days without closing an enclosing PopupPanel.
		if !attrs.Disabled && st.mode != calendarModeDays && GetFrameInput().Key == KeyEscape && GetInputState().Modifiers == 0 {
			st.mode = calendarModeDays
			GetFrameInput().Key = KeyCodeNone
			RequestNextFrame()
		}

		selectDate := func(d time.Time) {
			if attrs.Disabled || !calInRange(d, attrs.MinDate, attrs.MaxDate) {
				return
			}
			d = calDateOnly(d, loc)
			*selected = d
			st.lastSelected = d
			st.focusedDate = d
			st.viewYear, st.viewMonth = d.Year(), d.Month()
			st.mode = calendarModeDays
			changed = true
			RequestNextFrame()
		}

		pressedBg := calPressedBg(style)

		headerBtn := func(label string, ico IconGlyph, accessLabel string, active bool, onClick func()) {
			cursor := CursorPointer
			if attrs.Disabled {
				cursor = CursorDefault
			}
			btnAttrs := Attrs(Row, CrossMid, Center, Corners(4), Pad2(comfort(4), comfort(6)), MinHeight(comfort(24)), Cursor(cursor))
			if ico.Rune != 0 && label == "" {
				btnAttrs = AttrsWith(btnAttrs, FixSize(comfort(26), comfort(26)), Pad(0))
			}
			Container(btnAttrs, func() {
				bSt := ProcessButtonEvents(attrs.Disabled)
				NextAccessRole("button")
				NextAccessLabelDefault(accessLabel)
				NextAccessDisabled(attrs.Disabled)
				AssignAccess()
				var fillBg Vec4
				if !attrs.Disabled {
					if active {
						fillBg = style.Selected.Background
						if bSt.Active {
							fillBg = shiftLightness(fillBg, -10)
						} else if bSt.Hovered {
							fillBg = shiftLightness(fillBg, +6)
						}
						ModAttrs(BackgroundVec(fillBg))
					} else if bSt.Active {
						fillBg = pressedBg
						ModAttrs(BackgroundVec(fillBg))
					} else if bSt.Hovered {
						fillBg = style.Hovered
						ModAttrs(BackgroundVec(fillBg))
					}
					if bSt.FocusVisible {
						widgetFocusBorderOnFill(GetResolvedSize(), 4, style.FocusRing, fillBg)
					}
					if bSt.Clicked && onClick != nil {
						onClick()
					}
				}
				fg := style.HeaderText
				if attrs.Disabled {
					fg = style.Disabled
				} else if active {
					fg = style.Selected.Text
				}
				if ico.Rune != 0 {
					Icon(ico, FontSize(comfort(13)), TextColorVec(fg))
				}
				if label != "" {
					Label(label, FontSize(comfort(13)), FontWeight(WeightSemibold), TextColorVec(fg))
				}
			})
		}

		// 1. Header Row: [<]  [Month] [Year]  [>]
		Container(Attrs(Row, Expand, CrossMid, Gap(4)), func() {
			prevLabel := "Previous month"
			nextLabel := "Next month"
			switch st.mode {
			case calendarModeMonths:
				prevLabel, nextLabel = "Previous year", "Next year"
			case calendarModeYears:
				prevLabel, nextLabel = "Previous 12 years", "Next 12 years"
			}
			headerBtn("", IcoChevronLeft, prevLabel, false, func() {
				switch st.mode {
				case calendarModeDays:
					st.viewYear, st.viewMonth = calStepMonth(st.viewYear, st.viewMonth, -1)
				case calendarModeMonths:
					st.viewYear--
				case calendarModeYears:
					st.yearPageStart -= 12
				}
				RequestNextFrame()
			})

			Container(Attrs(Row, Grow(1), Center, Gap(4)), func() {
				if st.mode == calendarModeYears {
					rangeTxt := fmt.Sprintf("%d – %d", st.yearPageStart, st.yearPageStart+11)
					headerBtn(rangeTxt, NoIcon, "Year range", true, func() {
						st.mode = calendarModeDays
						RequestNextFrame()
					})
				} else {
					headerBtn(st.viewMonth.String(), NoIcon, "Select month", st.mode == calendarModeMonths, func() {
						if st.mode == calendarModeMonths {
							st.mode = calendarModeDays
						} else {
							st.mode = calendarModeMonths
						}
						RequestNextFrame()
					})
					headerBtn(fmt.Sprintf("%d", st.viewYear), NoIcon, "Select year", st.mode == calendarModeYears, func() {
						st.yearPageStart = st.viewYear - 4
						st.mode = calendarModeYears
						RequestNextFrame()
					})
				}
			})

			headerBtn("", IcoChevronRight, nextLabel, false, func() {
				switch st.mode {
				case calendarModeDays:
					st.viewYear, st.viewMonth = calStepMonth(st.viewYear, st.viewMonth, 1)
				case calendarModeMonths:
					st.viewYear++
				case calendarModeYears:
					st.yearPageStart += 12
				}
				RequestNextFrame()
			})
		})

		// 2. Constant-height Body Area (Days / Months / Years)
		Container(Attrs(FixSize(calW, bodyH), Gap(4)), func() {
			switch st.mode {
			case calendarModeDays:
				// Weekday header row
				Container(Attrs(Row, FixSize(calW, weekdayH), CrossMid, Gap(cellGap)), func() {
					first := int(attrs.FirstWeekday) % 7
					if first < 0 {
						first += 7
					}
					for c := range 7 {
						wd := (first + c) % 7
						Container(Attrs(FixSize(cellSize, weekdayH), Center), func() {
							Label(calWeekdayShort[wd], FontSize(comfort(11)), FontWeight(WeightMedium), TextColorVec(style.WeekdayText))
						})
					}
				})

				// Single-Tab-stop focusable 6x7 day grid
				gridAttrs := Attrs(FixSize(calW, gridH), Gap(cellGap))
				if !attrs.Disabled {
					gridAttrs = AttrsWith(gridAttrs, Focusable)
				}
				Container(gridAttrs, func() {
					st.gridId = CurrentId()
					ProcessAccessAction(AccessFocus, attrs.Disabled)
					if autoFocusGrid && !attrs.Disabled {
						FocusImmediateOn(st.gridId)
						ShowFocusIndicator()
					}
					NextAccessRole("grid")
					NextAccessLabelDefault(fmt.Sprintf("%s %d", st.viewMonth, st.viewYear))
					NextAccessDisabled(attrs.Disabled)
					AssignAccessDefault()

					gridFocused := !attrs.Disabled && HasFocus()
					gridFocusVisible := !attrs.Disabled && HasVisibleFocus()

					if gridFocused {
						fi := GetFrameInput()
						mods := GetInputState().Modifiers
						moveTo := func(next time.Time) {
							next = calClampDate(next, attrs.MinDate, attrs.MaxDate)
							st.focusedDate = next
							st.viewYear, st.viewMonth = next.Year(), next.Month()
							ShowFocusIndicator()
							gridFocusVisible = true
							fi.Key = KeyCodeNone
							RequestNextFrame()
						}
						switch {
						case fi.Key == KeyLeft && mods == 0:
							moveTo(calAddDays(st.focusedDate, -1))
						case fi.Key == KeyRight && mods == 0:
							moveTo(calAddDays(st.focusedDate, 1))
						case fi.Key == KeyUp && mods == 0:
							moveTo(calAddDays(st.focusedDate, -7))
						case fi.Key == KeyDown && mods == 0:
							moveTo(calAddDays(st.focusedDate, 7))
						case fi.Key == KeyPageUp && mods&^ModShift == 0:
							delta := -1
							if mods&ModShift != 0 {
								delta = -12
							}
							moveTo(calAddMonthsClamped(st.focusedDate, delta))
						case fi.Key == KeyPageDown && mods&^ModShift == 0:
							delta := 1
							if mods&ModShift != 0 {
								delta = 12
							}
							moveTo(calAddMonthsClamped(st.focusedDate, delta))
						case fi.Key == KeyHome && mods == 0:
							first := int(attrs.FirstWeekday) % 7
							if first < 0 {
								first += 7
							}
							off := (int(st.focusedDate.Weekday()) - first + 7) % 7
							moveTo(calAddDays(st.focusedDate, -off))
						case fi.Key == KeyEnd && mods == 0:
							first := int(attrs.FirstWeekday) % 7
							if first < 0 {
								first += 7
							}
							off := (int(st.focusedDate.Weekday()) - first + 7) % 7
							moveTo(calAddDays(st.focusedDate, 6-off))
						case (fi.Key == KeyEnter || fi.Key == KeySpace) && mods == 0:
							if calInRange(st.focusedDate, attrs.MinDate, attrs.MaxDate) {
								selectDate(st.focusedDate)
								if fi.Key == KeySpace {
									fi.Text = ""
								}
								fi.Key = KeyCodeNone
							}
						}
					}

					firstOfMonth := time.Date(st.viewYear, st.viewMonth, 1, 0, 0, 0, 0, loc)
					first := int(attrs.FirstWeekday) % 7
					if first < 0 {
						first += 7
					}
					lead := (int(firstOfMonth.Weekday()) - first + 7) % 7
					gridStart := calAddDays(firstOfMonth, -lead)

					for r := range 6 {
						Container(Attrs(Row, FixSize(calW, cellSize), Gap(cellGap)), func() {
							for c := range 7 {
								cellDate := calAddDays(gridStart, r*7+c)
								inMonth := cellDate.Month() == st.viewMonth && cellDate.Year() == st.viewYear
								if !inMonth && attrs.HideOutOfMonth {
									Element(Attrs(FixSize(cellSize, cellSize)))
									continue
								}
								inRange := calInRange(cellDate, attrs.MinDate, attrs.MaxDate)
								cellDisabled := attrs.Disabled || !inRange
								isSelected := !selected.IsZero() && calDateCompare(cellDate, *selected) == 0
								isToday := calDateCompare(cellDate, today) == 0
								isRoving := gridFocusVisible && calDateCompare(cellDate, st.focusedDate) == 0

								cursor := CursorPointer
								if cellDisabled {
									cursor = CursorDefault
								}
								Container(Attrs(FixSize(cellSize, cellSize), Corners(6), Center, Cursor(cursor)), func() {
									act, req := ProcessAccessAction(AccessPress, cellDisabled)
									NextAccessRole("button")
									NextAccessLabel(cellDate.Format("2006-01-02"))
									NextAccessSelected(isSelected)
									NextAccessDisabled(cellDisabled)
									AssignAccess()

									clicked := req && act.Kind == AccessPress
									if !cellDisabled {
										if !GetInputState().MouseFromTouch && (GetInputState().MouseButton == MousePrimary || IsActive()) {
											if PressAction() {
												clicked = true
											}
										} else if IsTouched() {
											clicked = true
										}
									}
									cellActive := !cellDisabled && IsActive()
									if clicked {
										FocusImmediateOn(st.gridId)
										selectDate(cellDate)
									}

									fg := style.DayText
									var cellBg Vec4
									if cellDisabled {
										fg = style.Disabled
									} else if isSelected {
										cellBg = style.Selected.Background
										if cellActive {
											cellBg = shiftLightness(cellBg, -10)
										} else if IsHovered() {
											cellBg = shiftLightness(cellBg, +6)
										}
										ModAttrs(BackgroundVec(cellBg))
										fg = style.Selected.Text
									} else {
										if cellActive {
											cellBg = pressedBg
											ModAttrs(BackgroundVec(cellBg))
										} else if IsHovered() {
											cellBg = style.Hovered
											ModAttrs(BackgroundVec(cellBg))
										}
										if !inMonth {
											fg = style.OutOfMonth
										} else if isToday && style.TodayText[3] > 0 {
											fg = style.TodayText
										}
									}
									if isToday && !isSelected && style.TodayBorder[3] > 0 {
										ModAttrs(BorderWidth(1), BorderColorVec(style.TodayBorder))
									}
									weight := WeightNormal
									if isSelected || isToday {
										weight = WeightSemibold
									}
									Label(fmt.Sprintf("%d", cellDate.Day()), FontSize(comfort(12)), FontWeight(weight), TextColorVec(fg))
									if isRoving {
										widgetFocusBorderOnFill(Vec2{cellSize, cellSize}, 6, style.FocusRing, cellBg)
									}
								})
							}
						})
					}
				})

			case calendarModeMonths:
				cellW := (calW - 2*6) / 3
				cellH := (bodyH - 3*6) / 4
				Container(Attrs(FixSize(calW, bodyH), Gap(6)), func() {
					for r := range 4 {
						Container(Attrs(Row, Expand, Gap(6)), func() {
							for c := range 3 {
								m := time.Month(r*3 + c + 1)
								isCur := m == st.viewMonth
								Container(Attrs(FixSize(cellW, cellH), Corners(6), Center, Cursor(CursorPointer)), func() {
									bSt := ProcessButtonEvents(attrs.Disabled)
									NextAccessRole("button")
									NextAccessLabel(m.String())
									NextAccessSelected(isCur)
									NextAccessDisabled(attrs.Disabled)
									AssignAccess()
									fg := style.DayText
									var cellBg Vec4
									if attrs.Disabled {
										fg = style.Disabled
									} else if isCur {
										cellBg = style.Selected.Background
										if bSt.Active {
											cellBg = shiftLightness(cellBg, -10)
										} else if bSt.Hovered {
											cellBg = shiftLightness(cellBg, +6)
										}
										ModAttrs(BackgroundVec(cellBg))
										fg = style.Selected.Text
									} else if bSt.Active {
										cellBg = pressedBg
										ModAttrs(BackgroundVec(cellBg))
									} else if bSt.Hovered {
										cellBg = style.Hovered
										ModAttrs(BackgroundVec(cellBg))
									}
									if bSt.FocusVisible && !attrs.Disabled {
										widgetFocusBorderOnFill(Vec2{cellW, cellH}, 6, style.FocusRing, cellBg)
									}
									Label(calMonthShort[m-1], FontSize(comfort(13)), FontWeight(WeightMedium), TextColorVec(fg))
									if bSt.Clicked {
										st.viewMonth = m
										day := min(st.focusedDate.Day(), calDaysInMonth(st.viewYear, m))
										if day < 1 {
											day = 1
										}
										st.focusedDate = calClampDate(time.Date(st.viewYear, m, day, 0, 0, 0, 0, loc), attrs.MinDate, attrs.MaxDate)
										st.mode = calendarModeDays
										RequestNextFrame()
									}
								})
							}
						})
					}
				})

			case calendarModeYears:
				cellW := (calW - 2*6) / 3
				cellH := (bodyH - 3*6) / 4
				Container(Attrs(FixSize(calW, bodyH), Gap(6)), func() {
					for r := range 4 {
						Container(Attrs(Row, Expand, Gap(6)), func() {
							for c := range 3 {
								y := st.yearPageStart + r*3 + c
								isCur := y == st.viewYear
								Container(Attrs(FixSize(cellW, cellH), Corners(6), Center, Cursor(CursorPointer)), func() {
									bSt := ProcessButtonEvents(attrs.Disabled)
									NextAccessRole("button")
									NextAccessLabel(fmt.Sprintf("%d", y))
									NextAccessSelected(isCur)
									NextAccessDisabled(attrs.Disabled)
									AssignAccess()
									fg := style.DayText
									var cellBg Vec4
									if attrs.Disabled {
										fg = style.Disabled
									} else if isCur {
										cellBg = style.Selected.Background
										if bSt.Active {
											cellBg = shiftLightness(cellBg, -10)
										} else if bSt.Hovered {
											cellBg = shiftLightness(cellBg, +6)
										}
										ModAttrs(BackgroundVec(cellBg))
										fg = style.Selected.Text
									} else if bSt.Active {
										cellBg = pressedBg
										ModAttrs(BackgroundVec(cellBg))
									} else if bSt.Hovered {
										cellBg = style.Hovered
										ModAttrs(BackgroundVec(cellBg))
									}
									if bSt.FocusVisible && !attrs.Disabled {
										widgetFocusBorderOnFill(Vec2{cellW, cellH}, 6, style.FocusRing, cellBg)
									}
									Label(fmt.Sprintf("%d", y), FontSize(comfort(13)), FontWeight(WeightMedium), TextColorVec(fg))
									if bSt.Clicked {
										st.viewYear = y
										day := min(st.focusedDate.Day(), calDaysInMonth(y, st.viewMonth))
										if day < 1 {
											day = 1
										}
										st.focusedDate = calClampDate(time.Date(y, st.viewMonth, day, 0, 0, 0, 0, loc), attrs.MinDate, attrs.MaxDate)
										st.mode = calendarModeDays
										RequestNextFrame()
									}
								})
							}
						})
					}
				})
			}
		})

		// 3. Footer Row: Today button
		if style.Divider[3] > 0 {
			Element(Attrs(Expand, FixHeight(1), BackgroundVec(style.Divider)))
		}
		todayDisabled := attrs.Disabled || !calInRange(today, attrs.MinDate, attrs.MaxDate)
		Container(Attrs(Row, Expand, CrossMid, MainAlign(AlignMiddle)), func() {
			cursor := CursorPointer
			if todayDisabled {
				cursor = CursorDefault
			}
			Container(Attrs(Row, Center, Corners(4), Pad2(comfort(4), comfort(10)), Cursor(cursor)), func() {
				bSt := ProcessButtonEvents(todayDisabled)
				NextAccessRole("button")
				NextAccessLabel("Today")
				NextAccessDisabled(todayDisabled)
				AssignAccess()
				fg := style.TodayText
				if fg[3] == 0 {
					fg = style.HeaderText
				}
				if todayDisabled {
					fg = style.Disabled
				} else if bSt.Active {
					ModAttrs(BackgroundVec(pressedBg))
				} else if bSt.Hovered {
					ModAttrs(BackgroundVec(style.Hovered))
				}
				if bSt.FocusVisible && !todayDisabled {
					widgetFocusBorder(GetResolvedSize(), 4, style.FocusRing)
				}
				Label("Today", FontSize(comfort(12)), FontWeight(WeightMedium), TextColorVec(fg))
				if bSt.Clicked {
					selectDate(today)
				}
			})
		})
	})

	return changed
}

// ---- DatePicker widget ----

type datePickerState struct {
	open            bool
	triggerId       ContainerId
	pendingChanged  bool
	focusGridOnOpen bool

	draft           string
	dirty           bool
	invalid         bool
	lastSelected    time.Time
	hasLastSelected bool
	lastFocus       bool
	inputId         ContainerId
}

// DatePicker renders a date picker bound to *selected using CurrentColorScheme.
// Returns true synchronously on frames where *selected changes.
func DatePicker(selected *time.Time) bool {
	return DatePickerExt(selected, DatePickerAttrs{})
}

// DatePickerExt renders a date picker with explicit attributes resolved
// against CurrentColorScheme.
func DatePickerExt(selected *time.Time, attrs DatePickerAttrs) bool {
	style := datePickerStyleWithAccent(DatePickerStyleForScheme(CurrentColorScheme), attrs.Accent)
	if attrs.ButtonType != ButtonDefault {
		style.Trigger = resolveButtonStyle(ButtonAttrs{Type: attrs.ButtonType})
	}
	look := attrs.Look
	if look == (ButtonLook{}) {
		look = DefaultButtonLook()
	}
	if attrs.ButtonType == ButtonGhost || attrs.ButtonType == ButtonSubtle {
		look.PushDown = 0
	}
	attrs.Look = look
	return DatePickerStyled(selected, attrs, style)
}

// DatePickerStyled renders a date picker using only literal supplied colors
// (never reads CurrentColorScheme). ButtonType and Accent in attrs are ignored.
func DatePickerStyled(selected *time.Time, attrs DatePickerAttrs, style DatePickerStyle) bool {
	if selected == nil {
		var zero time.Time
		selected = &zero
	}
	format := attrs.Format
	if format == "" {
		format = "2006-01-02"
	}
	placeholder := attrs.Placeholder
	if placeholder == "" {
		placeholder = "Select date..."
	}
	minW := attrs.MinWidth
	if minW <= 0 {
		minW = comfort(140)
	}
	loc := calLocOf(*selected)

	parentRow := GetAttrs().Row
	outer := Attrs()
	if attrs.Width > 0 {
		outer = AttrsWith(outer, FixWidth(attrs.Width))
	} else {
		outer = AttrsWith(outer, MinWidth(minW))
		if attrs.Expand {
			if parentRow {
				outer = AttrsWith(outer, Grow(1))
			} else {
				outer = AttrsWith(outer, Expand)
			}
		}
	}

	var changed bool
	Container(outer, func() {
		dp := Use[datePickerState]("datepicker-state")
		dp.triggerId = CurrentId()

		if dp.pendingChanged {
			changed = true
			dp.pendingChanged = false
		}
		if attrs.Disabled {
			dp.open = false
		}

		formatted := ""
		if !selected.IsZero() {
			formatted = selected.Format(format)
		}

		if attrs.Editable {
			// Editable TextInput-style shell + optional Clear 'x' + Calendar trigger icon.
			if !dp.hasLastSelected || !calSameSelection(*selected, dp.lastSelected) {
				dp.draft = formatted
				dp.dirty = false
				dp.invalid = false
				dp.lastSelected = *selected
				dp.hasLastSelected = true
			}

			baseTI := DefaultTextInputAttrs()
			baseTI.MaxLines = 1
			baseTI.NoAutoFocus = true
			baseTI.Placeholder = placeholder
			baseTI.Disabled = attrs.Disabled
			raw := TextInputConfigWithStyle(TextInputConfigFromAttrs(baseTI), style.Input)
			fallbackDisabledTrans := false
			if attrs.Disabled {
				if style.Input.DisabledText != (Vec4{}) {
					raw.TextColor = style.Input.DisabledText
				} else {
					fallbackDisabledTrans = true
				}
			}
			cfg := raw.withComfort()
			padSize := PadSize(cfg.Padding)
			boxH := cfg.FontSize + padSize[1]
			cornerR := comfort(activeWidgetLook().InputCorners)

			bg := style.Input.Background
			if attrs.Disabled && style.Input.DisabledBackground != (Vec4{}) {
				bg = style.Input.DisabledBackground
			}
			shellFocused := !attrs.Disabled && dp.inputId != nil && IdHasFocus(dp.inputId)
			shellHovered := !attrs.Disabled && IsHovered()
			bdr := style.Input.Border
			var bdrW f32 = 1
			if attrs.Disabled {
				if style.Input.DisabledBorder != (Vec4{}) {
					bdr = style.Input.DisabledBorder
				}
			} else if dp.invalid {
				bdr = style.Input.ErrorBorder
				if bdr == (Vec4{}) {
					bdr = style.Input.Border
				}
				if shellFocused {
					bdrW = 1.5
				}
			} else if shellFocused || dp.open {
				bdr = style.FocusRing
				bdrW = 1.5
			} else if shellHovered {
				bdr = style.Input.HoveredBorder
			}

			shellAttrs := Attrs(Row, Expand, CrossMid, Corners(cornerR), BackgroundVec(bg),
				MinHeight(boxH), MaxHeight(boxH), BorderWidth(bdrW), BorderColorVec(bdr), Clip)
			if fallbackDisabledTrans {
				shellAttrs = AttrsWith(shellAttrs, Trans(0.55))
			}

			Container(shellAttrs, func() {
				innerRaw := raw
				if innerRaw.Padding == (Vec4{}) {
					innerRaw.Padding = innerRaw.withDefaults().Padding
				}
				innerRaw.Padding[PAD_RIGHT] *= 0.45
				innerCfg := innerRaw.withComfort()

				commitDraft := func() {
					if !dp.dirty {
						return
					}
					trim := strings.TrimSpace(dp.draft)
					if trim == "" {
						if attrs.Clearable {
							if !selected.IsZero() {
								*selected = time.Time{}
								dp.lastSelected = *selected
								changed = true
							}
							dp.draft = ""
							dp.dirty = false
							dp.invalid = false
							return
						}
						dp.draft = formatted
						dp.dirty = false
						dp.invalid = false
						return
					}
					if parsed, ok := calParseDateInput(trim, format, loc); ok && calInRange(parsed, attrs.MinDate, attrs.MaxDate) {
						if !calSameSelection(*selected, parsed) {
							*selected = parsed
							changed = true
						}
						dp.lastSelected = *selected
						dp.draft = selected.Format(format)
						dp.dirty = false
						dp.invalid = false
					} else {
						dp.draft = formatted
						dp.dirty = false
						dp.invalid = false
					}
				}

				Container(Attrs(Focusable, Grow(1), Expand, MinHeight(boxH), MaxHeight(boxH), PadVec(innerCfg.Padding), Clip), func() {
					dp.inputId = CurrentId()

					if !attrs.Disabled && HasFocus() {
						fi := GetFrameInput()
						mods := GetInputState().Modifiers
						switch fi.Key {
						case KeyEnter:
							if mods == 0 {
								commitDraft()
								fi.Key = KeyCodeNone
								RequestNextFrame()
							}
						case KeyEscape:
							if dp.dirty && mods == 0 {
								dp.draft = formatted
								dp.dirty = false
								dp.invalid = false
								fi.Key = KeyCodeNone
								RequestNextFrame()
							}
						case KeyDown:
							if !dp.open && mods == 0 {
								dp.open = true
								dp.focusGridOnOpen = true
								fi.Key = KeyCodeNone
								RequestNextFrame()
							}
						}
					} else if dp.lastFocus && !HasFocus() {
						commitDraft()
					}

					prevDraft := dp.draft
					tiSt := ProcessTextInput(&dp.draft, innerRaw)
					if dp.draft != prevDraft {
						dp.dirty = true
						trim := strings.TrimSpace(dp.draft)
						if trim == "" {
							dp.invalid = false
						} else if parsed, ok := calParseDateInput(trim, format, loc); ok && calInRange(parsed, attrs.MinDate, attrs.MaxDate) {
							dp.invalid = false
						} else {
							dp.invalid = true
						}
					}
					dp.lastFocus = tiSt.HasFocus

					NextAccessRole("combobox")
					NextAccessEditable(true, false)
					NextAccessDisabled(attrs.Disabled)
					NextAccessChecked(dp.open)
					NextAccessValue(dp.draft)
					AssignAccessDefault()

					DrawTextInputPlain(tiSt, innerCfg)
				})

				iconColor := style.Placeholder
				if attrs.Disabled {
					iconColor = raw.TextColor
				} else if iconColor[3] == 0 {
					iconColor = style.Input.Text
					iconColor[3] *= 0.65
				}

				pressedBg := calPressedBg(style)

				if attrs.Clearable && !attrs.Disabled && (!selected.IsZero() || dp.draft != "") {
					clearSz := max(comfort(18), cfg.FontSize*1.2)
					Container(Attrs(FixSize(clearSz, clearSz), Corners(clearSz/2), Center, Cursor(CursorPointer)), func() {
						act, req := ProcessAccessAction(AccessPress, false)
						NextAccessRole("button")
						NextAccessLabel("Clear date")
						AssignAccess()
						clicked := PressAction() || (req && act.Kind == AccessPress)
						if IsActive() {
							ModAttrs(BackgroundVec(pressedBg))
						} else if IsHovered() {
							ModAttrs(BackgroundVec(style.Hovered))
						}
						Icon(IcoX, FontSize(cfg.FontSize*0.85), TextColorVec(iconColor))
						if clicked {
							if !selected.IsZero() {
								*selected = time.Time{}
								dp.lastSelected = *selected
								changed = true
							}
							dp.draft = ""
							dp.dirty = false
							dp.invalid = false
							RequestNextFrame()
						}
					})
				}

				btnW := max(comfort(26), boxH*0.9)
				calCursor := CursorPointer
				if attrs.Disabled {
					calCursor = CursorDefault
				}
				Container(Attrs(FixSize(btnW, boxH), Center, Cursor(calCursor)), func() {
					act, req := ProcessAccessAction(AccessPress, attrs.Disabled)
					NextAccessRole("button")
					NextAccessLabel("Open calendar")
					NextAccessDisabled(attrs.Disabled)
					AssignAccess()
					clicked := !attrs.Disabled && (PressAction() || (req && act.Kind == AccessPress))
					if !attrs.Disabled {
						if IsActive() {
							ModAttrs(BackgroundVec(pressedBg))
						} else if IsHovered() || dp.open {
							ModAttrs(BackgroundVec(style.Hovered))
						}
					}
					Icon(IcoCalendar, FontSize(cfg.FontSize*0.95), TextColorVec(iconColor))
					if clicked {
						dp.open = !dp.open
						dp.focusGridOnOpen = false
						RequestNextFrame()
					}
				})
			})
		} else {
			// Default Select-style button trigger
			look := attrs.Look
			if look == (ButtonLook{}) {
				look = DefaultButtonLook()
			}
			wlook := activeWidgetLook()
			textSize := look.TextSize
			if textSize == 0 {
				textSize = ButtonDefaultSize
			}
			textSize = comfort(textSize)
			padScale := look.PadScale
			if padScale == 0 {
				padScale = 1
			}
			pushDown := look.PushDown
			padv := max(f32(0), (textSize-pushDown)/2*padScale)
			padh := textSize * 0.8 * padScale
			gap := max(f32(5), textSize*0.42*padScale)
			br := textSize * wlook.ButtonCornerScale
			outerR := br
			if pushDown > 0 {
				outerR = br + min(f32(1), pushDown)
			}
			weight := wlook.ButtonWeight

			clearId := Use[ContainerId]("dp-clear")
			showClear := attrs.Clearable && !attrs.Disabled && !selected.IsZero()
			onClear := showClear && *clearId != nil && IdIsHovered(*clearId)

			if !attrs.Disabled && !dp.open && HasFocus() {
				fi := GetFrameInput()
				switch fi.Key {
				case KeyDown, KeyUp, KeyEnter, KeySpace:
					ShowFocusIndicator()
					if fi.Key == KeySpace {
						fi.Text = ""
					}
					fi.Key = KeyCodeNone
					dp.open = true
					dp.focusGridOnOpen = true
					RequestNextFrame()
				}
			}

			var st ButtonState
			if onClear {
				st.Disabled = attrs.Disabled
				st.Hovered = IsHovered()
				st.HasFocus = HasFocus()
				st.FocusVisible = HasVisibleFocus()
			} else {
				var stashedKey KeyCode
				if dp.open {
					if k := GetFrameInput().Key; k == KeyEnter || k == KeySpace {
						stashedKey = k
						GetFrameInput().Key = KeyCodeNone
					}
				}
				st = ProcessButtonEvents(attrs.Disabled)
				if stashedKey != KeyCodeNone {
					GetFrameInput().Key = stashedKey
				}
			}

			if st.Clicked {
				dp.open = !dp.open
				dp.focusGridOnOpen = st.FocusVisible && dp.open
				RequestNextFrame()
			}

			NextAccessRole("combobox")
			NextAccessDisabled(attrs.Disabled)
			NextAccessChecked(dp.open)
			if formatted != "" {
				NextAccessValue(formatted)
			}
			AssignAccessDefault()

			paint := style.Trigger.Normal
			switch {
			case st.Disabled:
				paint = style.Trigger.Disabled
			case st.Active:
				paint = style.Trigger.Pressed
			case st.Hovered || dp.open:
				paint = style.Trigger.Hovered
			}
			borderWidth := f32(1)
			if st.FocusVisible && !st.Disabled {
				borderWidth = 0
			}
			shadowPadding := Vec4{}
			if st.Active {
				ModAttrs(func(a *AttrSet) { a.Padding[PAD_TOP] = pushDown })
			} else {
				shadowPadding[PAD_BOTTOM] = pushDown
			}

			Container(Attrs(Expand, BackgroundVec(paint.Elevation), PadVec(shadowPadding), Corners(outerR)), func() {
				face := Attrs(Row, Expand, CrossMid, Corners(br), Pad2(padv, padh), Gap(gap),
					BackgroundVec(paint.Background), GradVec(paint.Gradient),
					BorderColorVec(paint.Border), BorderWidth(borderWidth))
				applyPressedInsetShadow(&face, style.Trigger, paint, pushDown, st.Active, st.Disabled)
				pressedBg := calPressedBg(style)
				Container(face, func() {
					icoColor := paint.Text
					if !st.Disabled {
						icoColor[3] *= 0.78
					}
					Icon(IcoCalendar, FontSize(textSize*0.95), TextColorVec(icoColor))
					Container(Attrs(Row, Grow(1), Clip, CrossMid, MinHeight(textSize)), func() {
						if formatted != "" {
							Label(formatted, FontSize(textSize), FontWeight(weight), TextColorVec(paint.Text))
						} else {
							phColor := style.Placeholder
							if st.Disabled || phColor[3] == 0 {
								phColor = paint.Text
							}
							Label(placeholder, FontSize(textSize), FontWeight(weight), TextColorVec(phColor))
						}
					})
					if showClear {
						clearSz := max(comfort(16), textSize*1.1)
						Container(Attrs(FixSize(clearSz, clearSz), Corners(clearSz/2), Center, Cursor(CursorPointer)), func() {
							*clearId = CurrentId()
							act, req := ProcessAccessAction(AccessPress, false)
							NextAccessRole("button")
							NextAccessLabel("Clear date")
							AssignAccess()
							clicked := PressAction() || (req && act.Kind == AccessPress)
							if IsActive() {
								ModAttrs(BackgroundVec(pressedBg))
							} else if IsHovered() {
								ModAttrs(BackgroundVec(style.Hovered))
							}
							Icon(IcoX, FontSize(textSize*0.82), TextColorVec(icoColor))
							if clicked {
								*selected = time.Time{}
								dp.lastSelected = *selected
								changed = true
								RequestNextFrame()
							}
						})
					} else {
						*clearId = nil
					}
					chevron := IcoChevronDown
					if dp.open {
						chevron = IcoChevronUp
					}
					Icon(chevron, FontSize(textSize*0.92), TextColorVec(icoColor))
					if st.FocusVisible && !st.Disabled {
						widgetFocusBorderOnFill(GetResolvedSize(), br, style.FocusRing, paint.Background)
					}
				})
			})
		}

		if dp.open {
			triggerId := dp.triggerId
			returnFocusId := triggerId
			if attrs.Editable && dp.inputId != nil {
				returnFocusId = dp.inputId
			}
			focusGrid := dp.focusGridOnOpen
			dp.focusGridOnOpen = false
			PopupPanelStyled(&dp.open, triggerId, Attrs(Pad(10)), style.Popup, func() {
				if calendarStyledImpl(selected, attrs.CalendarAttrs, style, focusGrid) {
					dp.pendingChanged = true
					dp.open = false
					dp.dirty = false
					dp.invalid = false
					if !selected.IsZero() {
						dp.draft = selected.Format(format)
					} else {
						dp.draft = ""
					}
					dp.lastSelected = *selected
					FocusImmediateOn(returnFocusId)
					RequestStabilize()
				}
			})
		}
	})

	return changed
}
