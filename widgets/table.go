package widgets

import (
	"math"
	"slices"

	. "go.hasen.dev/shirei"
)

// TableColumn describes one column of a Table: how wide it is, how to
// draw a body cell, and (optionally) how to compare two rows for sorting by
// this column. A nil Less means the column can't be clicked to sort.
type TableColumn[T any] struct {
	Label       string
	AccessName  string      // header query name (lowercase); empty means the header is not assigned
	Alignment   Alignment   // horizontal alignment of header and cell content; zero starts left
	Width       f32         // 0 = flexible (Grow); otherwise a fixed pixel width
	MinWidth    f32         // 0 = default (120 unresized flex, min(48, Width) fixed, 48 resized flex)
	MaxWidth    f32         // 0 = unbounded
	Resizable   bool        // true adds a draggable header divider handle with double-click auto-fit
	Cell        func(row T) // body cell; runs inside the cell container
	Less        func(a, b T) bool
	DefaultDesc bool // sort direction the first time this column is clicked
}

// TableSortState is the table's sort state: which column it's currently
// sorted by, and in which direction. By default it lives as the table's
// own hooked state (self-contained via UseWithInit, scoped to the table's
// ContainerWithKey); a caller that needs to read or drive the sort threads its
// own instance in through TableAttrs.SortState.
type TableSortState struct {
	Column int
	Desc   bool
}

// TableSelection holds plain-data row selection state keyed by rowKey(row).
// The zero value is valid single-selection with no selected row.
type TableSelection struct {
	Multi     bool         // false: single-select via Active; true: multi-select via Selected
	Active    any          // active/focused row key (also the sole selected row when !Multi); nil = none
	Anchor    any          // Shift-range anchor row key in displayed order; nil falls back to Active
	Selected  map[any]bool // selected row keys when Multi is true (lazy-allocated on write)
	Changed   bool         // reset each frame; true on frames selection changed
	Activated bool         // reset each frame; true on frames Enter/Space/double-click activated Active
}

// IsSelected reports whether key is currently selected.
func (s *TableSelection) IsSelected(key any) bool {
	if s == nil || key == nil {
		return false
	}
	if !s.Multi {
		return s.Active == key
	}
	return s.Selected[key]
}

// Count returns the number of currently selected rows.
func (s *TableSelection) Count() int {
	if s == nil {
		return 0
	}
	if !s.Multi {
		if s.Active != nil {
			return 1
		}
		return 0
	}
	n := 0
	for _, on := range s.Selected {
		if on {
			n++
		}
	}
	return n
}

// Clear deselects all rows and clears Active and Anchor.
func (s *TableSelection) Clear() {
	if s == nil {
		return
	}
	s.Active = nil
	s.Anchor = nil
	clear(s.Selected)
}

// Select selects a single row key (setting Active = Anchor = key and, in Multi
// mode, replacing Selected with {key}).
func (s *TableSelection) Select(key any) {
	if s == nil {
		return
	}
	s.Active = key
	s.Anchor = key
	if s.Multi {
		clear(s.Selected)
		if key != nil {
			if s.Selected == nil {
				s.Selected = make(map[any]bool)
			}
			s.Selected[key] = true
		}
	}
}

// TableAttrs is the extended configuration for TableExt. The zero value
// plus RowHeight reproduces plain Table behavior.
type TableAttrs[T any] struct {
	RowHeight f32

	// DefaultSortColumn picks the starting sort column (and, via its
	// DefaultDesc, the direction) when the table owns its sort state.
	// Ignored when SortState is provided — the caller initialized it.
	DefaultSortColumn int

	// SortState, when non-nil, is the caller's sort state instead of
	// table-private hooked state — for callers that need to read or drive
	// the sort from outside (e.g. ordering tree siblings by the sorted
	// column).
	SortState *TableSortState

	// OrderRows, when set, replaces the built-in flat sort: it receives the
	// rows plus the active sort column and direction and returns them in
	// display order. A tree view returns its depth-first flattening; a
	// caller that already ordered the rows returns them as-is.
	OrderRows func(rows []T, column int, desc bool) []T

	// OnRow, when set, runs inside each row's container before its cells —
	// the hook for row-level styling and interactivity (zebra striping,
	// custom hover/selection, right-click ContextMenu) via ModAttrs /
	// IsHovered / PressAction. When Selection is non-nil, built-in selection
	// (including secondary-click selection) runs before OnRow.
	OnRow func(index int, row T)

	// ScrollOffset, when non-nil, is the caller's vertical scroll in pixels.
	// Written with the settled offset each frame. When the pointer identity
	// changes (a different owner's slot) or the table remounts, the list is
	// restored to *ScrollOffset.
	ScrollOffset *f32

	// ScrollOffsetX, when non-nil, is the caller's horizontal scroll in pixels
	// (same pointer-owner restore semantics as ScrollOffset).
	ScrollOffsetX *f32

	// ColumnWidths, when non-nil, stores caller-owned column width overrides
	// in column order (0 = use declared column Width / flex). When nil,
	// resized widths live in table-private hook state.
	ColumnWidths *[]f32

	// Selection, when non-nil, enables built-in single or multi-row selection,
	// keyboard row navigation, and Enter/Space/double-click activation. When
	// nil, legacy OnRow-only behavior is preserved.
	Selection *TableSelection
}

const (
	tableHeaderHeight = 30
	tableRowPadLeft   = 8
	tableRowPadRight  = 8
	tableSepW         = 1
	tableFlexMinW     = 120
	tableResizeMinW   = 48
)

type tableResizeKey int

type tableRuntimeState struct {
	dragCol           int
	dragStartContentX f32
	dragStartWidth    f32
	dragMoved         bool

	firstVis int
	lastVis  int

	scrollX     f32
	scrollOwner *f32
	scrollXOwn  *f32

	lastActiveIdx int
	lastAnchorIdx int
	inputEpoch    int64
}

// Table is a generic, sortable, virtualized table. key is forwarded to
// ContainerWithKey (nil = auto id, matching the rest of shirei). rowKey must
// return a stable, unique identity per row (e.g. the row's own pointer) — it's
// used both for ContainerWithKey identity within a row and for VirtualListView's
// scroll/animation bookkeeping. defaultSortColumn picks which column (and,
// via its DefaultDesc) which direction the table starts sorted by, before
// any header has been clicked.
func Table[T any](key any, rowHeight f32, columns []TableColumn[T], rows []T, rowKey func(T) any, defaultSortColumn int) {
	TableExt(key, TableAttrs[T]{RowHeight: rowHeight, DefaultSortColumn: defaultSortColumn}, columns, rows, rowKey)
}

// TableExt is Table with the full configuration surface; see TableAttrs.
// When Selection is non-nil, returns (row, true) on frames where Enter, Space,
// or primary double-click activates the active row.
func TableExt[T any](key any, attrs TableAttrs[T], columns []TableColumn[T], rows []T, rowKey func(T) any) (activated T, ok bool) {
	return tableStyled(key, attrs, columns, rows, rowKey, CurrentColorScheme.Table, CurrentColorScheme.FocusRing, ScrollBars)
}

// TableStyled supplies literal table and scrollbar colors. Cell builders own
// their paint. Returns (row, true) on activation frames when Selection is set.
func TableStyled[T any](key any, attrs TableAttrs[T], columns []TableColumn[T], rows []T, rowKey func(T) any, style TableStyle, focusRing Vec4) (activated T, ok bool) {
	return tableStyled(key, attrs, columns, rows, rowKey, style, focusRing, scrollBarWithStyle(style.ScrollBar))
}

func tableColResizeBounds[T any](col TableColumn[T]) (minW, maxW f32) {
	if col.MinWidth > 0 {
		minW = col.MinWidth
	} else if col.Width > 0 {
		minW = min(f32(tableResizeMinW), col.Width)
	} else {
		minW = tableResizeMinW
	}
	if col.MaxWidth > 0 {
		maxW = max(minW, col.MaxWidth)
	} else {
		maxW = f32(math.Inf(1))
	}
	return minW, maxW
}

func tableResolveColumnWidths[T any](columns []TableColumn[T], overrides []f32, viewW f32) (resolvedW []f32, rightEdgeX []f32, rowOuterW f32) {
	n := len(columns)
	resolvedW = make([]f32, n)
	rightEdgeX = make([]f32, n)
	pinned := make([]bool, n)
	maxW := make([]f32, n)

	for i, col := range columns {
		hasOverride := i < len(overrides) && overrides[i] > 0
		pinned[i] = hasOverride || col.Width > 0

		rMin, rMax := tableColResizeBounds(col)
		lMin := rMin
		if !pinned[i] && col.MinWidth <= 0 {
			lMin = tableFlexMinW
		}
		lMax := rMax
		if lMax < lMin {
			lMax = lMin
		}
		maxW[i] = lMax

		switch {
		case hasOverride:
			resolvedW[i] = max(lMin, min(overrides[i], lMax))
		case col.Width > 0:
			resolvedW[i] = max(lMin, min(col.Width, lMax))
		default:
			resolvedW[i] = lMin
		}
	}

	usableW := max(f32(0), viewW-SCROLLBAR_WIDTH)
	sepTotal := f32(max(0, n-1)) * tableSepW
	padTotal := f32(tableRowPadLeft + tableRowPadRight)
	fixedTotal := padTotal + sepTotal
	for i := range n {
		fixedTotal += resolvedW[i]
	}

	if extra := usableW - fixedTotal; extra > 0 {
		rem := extra
		for rem > 0.01 {
			flexCount := 0
			for i := range n {
				if !pinned[i] && resolvedW[i] < maxW[i]-0.01 {
					flexCount++
				}
			}
			if flexCount == 0 {
				break
			}
			share := rem / f32(flexCount)
			var given f32
			for i := range n {
				if !pinned[i] && resolvedW[i] < maxW[i]-0.01 {
					add := min(share, maxW[i]-resolvedW[i])
					resolvedW[i] += add
					given += add
				}
			}
			if given <= 0 {
				break
			}
			rem -= given
		}
	}

	var sumW f32
	curX := f32(tableRowPadLeft)
	for i := range n {
		if i > 0 {
			curX += tableSepW
		}
		curX += resolvedW[i]
		rightEdgeX[i] = curX
		sumW += resolvedW[i]
	}

	contentRowW := padTotal + sepTotal + sumW
	if contentRowW <= usableW {
		rowOuterW = viewW
	} else {
		rowOuterW = contentRowW + SCROLLBAR_WIDTH
	}
	return resolvedW, rightEdgeX, rowOuterW
}

func tableStyled[T any](key any, attrs TableAttrs[T], columns []TableColumn[T], rows []T, rowKey func(T) any, style TableStyle, focusRing Vec4, scrollBar ScrollBarFn) (activatedRow T, activatedOk bool) {
	ContainerWithKey(key, Attrs(Viewport, BackgroundVec(style.Body.Background), AmendTextStyle(TextColorVec(style.Body.Text))), func() {
		// Inherit any caller-set NextAccessName/Label before Table(...) and
		// stamp "table" on the table root container.
		NextAccessRole("table")
		AssignAccess()

		rt := UseWithInit[tableRuntimeState]("table-state", func() *tableRuntimeState {
			return &tableRuntimeState{
				dragCol:       -1,
				firstVis:      -1,
				lastVis:       -1,
				lastActiveIdx: -1,
				lastAnchorIdx: -1,
			}
		})
		bodyKey := any(rt)

		sel := attrs.Selection
		if epoch := InputEpoch(); rt.inputEpoch != epoch {
			rt.inputEpoch = epoch
			if sel != nil {
				sel.Changed = false
				sel.Activated = false
			}
		}

		state := attrs.SortState
		if state == nil {
			state = UseWithInit[TableSortState]("table-sort", func() *TableSortState {
				s := &TableSortState{Column: attrs.DefaultSortColumn}
				if s.Column >= 0 && s.Column < len(columns) {
					s.Desc = columns[s.Column].DefaultDesc
				}
				return s
			})
		}

		// Column width overrides: caller-owned slice if provided, else table-private hook.
		var overridesPtr *[]f32
		if attrs.ColumnWidths != nil {
			overridesPtr = attrs.ColumnWidths
		} else {
			overridesPtr = Use[[]f32]("table-col-widths")
		}
		if len(*overridesPtr) < len(columns) {
			grown := make([]f32, len(columns))
			copy(grown, *overridesPtr)
			*overridesPtr = grown
		}
		overrides := *overridesPtr

		viewW := GetResolvedSize()[0]
		resolvedW, rightEdgeX, rowOuterW := tableResolveColumnWidths(columns, overrides, viewW)
		tableTextStyle := TextStyle()

		// Memoized sort for this pass; invalidated if a header click changes sort state.
		var sortedCache []T
		sortedValid := false
		getSorted := func() []T {
			if sortedValid {
				return sortedCache
			}
			out := rows
			if attrs.OrderRows != nil {
				out = attrs.OrderRows(rows, state.Column, state.Desc)
			} else if state.Column >= 0 && state.Column < len(columns) && columns[state.Column].Less != nil {
				out = append([]T(nil), rows...) // copy: never mutate the caller's slice
				less := columns[state.Column].Less
				desc := state.Desc
				// One less() call per comparison: -1 when strictly less, else 1
				// (never 0). Stable sort only branches on cmp < 0, so ties keep
				// insertion order — same semantics as a bool less, without a
				// second less(b, a) probe to distinguish equality.
				slices.SortStableFunc(out, func(a, b T) int {
					if desc {
						if less(b, a) {
							return -1
						}
						return 1
					}
					if less(a, b) {
						return -1
					}
					return 1
				})
			}
			sortedCache = out
			sortedValid = true
			return out
		}

		autoFitColumn := func(colIndex int) {
			col := columns[colIndex]
			minW, maxW := tableColResizeBounds(col)
			rowsSorted := getSorted()
			start := rt.firstVis
			end := rt.lastVis
			if start < 0 || start >= len(rowsSorted) {
				start = 0
				end = min(len(rowsSorted)-1, 79)
			} else {
				if end >= len(rowsSorted) {
					end = len(rowsSorted) - 1
				}
				if end-start+1 > 80 {
					end = start + 79
				}
			}
			measured := Measure(Vec2{0, 0}, func() {
				Container(Attrs(SetTextStyle(tableTextStyle)), func() {
					// Measure header label+chip width (with matching horizontal padding).
					Container(Attrs(Row, CrossMid, Pad4(0, 6, 0, 6)), func() {
						Container(Attrs(Row, CrossMid, Gap(4), Pad2(2, 6)), func() {
							Label(col.Label, FontWeight(WeightSemibold), FontSize(11))
							if col.Less != nil && state.Column == colIndex {
								Icon(IcoArrowDown, FontSize(10))
							}
						})
					})
					// Measure visible rows (capped at 80 for O(1) cost on 100k-row tables).
					if col.Cell != nil {
						for i := start; i <= end; i++ {
							Container(Attrs(Pad4(0, 6, 0, 6)), func() {
								col.Cell(rowsSorted[i])
							})
						}
					}
				})
			})
			w := float32(math.Ceil(float64(measured[0]))) + 4
			w = max(minW, min(w, maxW))
			rt.dragCol = -1
			rt.dragMoved = false
			if w != overrides[colIndex] {
				overrides[colIndex] = w
				RequestStabilize()
			}
		}

		// Both header and body cells receive identical FixWidth(resolvedW[i])
		// computed once above so header, body, and resize handles align to the
		// exact pixel without 1-frame lag.
		columnAttrs := func(colIndex int, col TableColumn[T]) AttrSet {
			w := resolvedW[colIndex]
			if col.Width > 0 {
				return Attrs(FixWidth(w), Clip, CrossAlign(col.Alignment), Pad4(0, 6, 0, 6))
			}
			return Attrs(FixWidth(w), Extrinsic, Expand, Clip, MainAlign(AlignMiddle), CrossAlign(col.Alignment), Pad4(0, 6, 0, 6))
		}

		headerCellAttrs := func(colIndex int, col TableColumn[T]) AttrSet {
			return AttrsWith(columnAttrs(colIndex, col), Expand, Pad4(4, 0, 4, 0), MainAlign(AlignMiddle))
		}

		forEachColumn := func(separatorAttrs AttrSet, cellFn func(i int, col TableColumn[T])) {
			for i := range columns {
				if i > 0 {
					Element(separatorAttrs)
				}
				cellFn(i, columns[i])
			}
		}

		headerSeparator := Attrs(FixWidth(tableSepW), FixHeight(14), BackgroundVec(style.Separator))
		bodySeparator := Attrs(FixWidth(tableSepW), Expand)

		// HeaderViewport clips HeaderRow horizontally and is synced to the body's
		// settled horizontal scroll via SetScrollOffsetOf right after virtualListView.
		headerId := ContainerWithKey("table-header", Attrs(Expand, FixHeight(tableHeaderHeight), Clip, BackgroundVec(style.Header.Background), AmendTextStyle(TextColorVec(style.Header.Text))), func() {
			Container(Attrs(Row, FixSize(rowOuterW, tableHeaderHeight), CrossMid, Pad4(0, tableRowPadRight+SCROLLBAR_WIDTH, 0, tableRowPadLeft)), func() {
				forEachColumn(headerSeparator, func(colIndex int, col TableColumn[T]) {
					sortable := col.Less != nil

					Container(headerCellAttrs(colIndex, col), func() {
						if sortable {
							st := ProcessButtonEvents(false)
							if st.Active {
								ModAttrs(BackgroundVec(pressedFillFromHover(style.Header.Background, style.Hovered, style.Header.Text)))
							} else if st.Hovered {
								ModAttrs(BackgroundVec(style.Hovered))
							}
							if st.FocusVisible {
								ModAttrs(BorderWidth(2), BorderColorVec(focusRing))
							}
							if st.Clicked {
								if state.Column == colIndex {
									state.Desc = !state.Desc
								} else {
									state.Column = colIndex
									state.Desc = col.DefaultDesc
								}
								sortedValid = false
							}
						}
						if col.AccessName != "" {
							NextAccessName(col.AccessName)
							if sortable {
								NextAccessRole("button")
							}
							AssignAccess()
						}

						// The label sits inside a small chip that lights up on
						// the active sort column, with the direction arrow beside it.
						Container(Attrs(Row, Expand, CrossMid, MainAlign(col.Alignment)), func() {
							active := sortable && state.Column == colIndex
							Container(Attrs(Row, CrossMid, Gap(4), Pad2(2, 6), Corners(4)), func() {
								if active {
									ModAttrs(BackgroundVec(style.Sorted))
								}
								Label(col.Label, FontWeight(WeightSemibold), FontSize(11))
								if active {
									arrow := IcoArrowUp
									if state.Desc {
										arrow = IcoArrowDown
									}
									Icon(arrow, FontSize(10))
								}
							})
						})
					})
				})

				// Sibling InFront resize handles sit over each resizable column's
				// right edge, naturally blocking header sort hover/click without flags.
				for colIndex, col := range columns {
					if !col.Resizable {
						continue
					}
					handleX := rightEdgeX[colIndex] - 4
					ContainerWithKey(tableResizeKey(colIndex), Attrs(
						Float(handleX, 0),
						FixSize(9, tableHeaderHeight),
						InFront,
						NoAnimate,
						Focusable,
						Cursor(CursorEWResize),
						CrossMid,
						MainAlign(AlignMiddle),
					), func() {
						minW, maxW := tableColResizeBounds(col)
						rangeMax := maxW
						if math.IsInf(float64(rangeMax), 1) {
							rangeMax = max(resolvedW[colIndex], 2000)
						}

						if act, ok := ProcessAccessAction(AccessFocus|AccessIncrement|AccessDecrement|AccessSetValue, false); ok {
							nextW := resolvedW[colIndex]
							switch act.Kind {
							case AccessIncrement:
								nextW += 10
							case AccessDecrement:
								nextW -= 10
							case AccessSetValue:
								nextW = act.Value
							}
							if act.Kind != AccessFocus {
								nextW = max(minW, min(nextW, maxW))
								if nextW != overrides[colIndex] {
									overrides[colIndex] = nextW
									RequestStabilize()
								}
							}
						}

						btn := GetInputState().MouseButton
						if IsDoubleClicked() && btn == MousePrimary && GetInputState().Modifiers == 0 {
							autoFitColumn(colIndex)
						} else if btn == MousePrimary || IsActive() {
							wasActive := IsActive()
							PressAction()
							nowActive := IsActive()
							if !wasActive && nowActive {
								rt.dragCol = colIndex
								rt.dragStartContentX = GetInputState().MousePoint[0] + rt.scrollX
								rt.dragStartWidth = resolvedW[colIndex]
								rt.dragMoved = false
							}
							if nowActive && rt.dragCol == colIndex {
								delta := (GetInputState().MousePoint[0] + rt.scrollX) - rt.dragStartContentX
								if delta != 0 {
									rt.dragMoved = true
								}
								if rt.dragMoved {
									nextW := max(minW, min(rt.dragStartWidth+delta, maxW))
									if nextW != overrides[colIndex] {
										overrides[colIndex] = nextW
										RequestStabilize()
									}
								}
							}
							if wasActive && !nowActive && rt.dragCol == colIndex {
								rt.dragCol = -1
								rt.dragMoved = false
							}
						}

						if HasFocus() {
							k := GetFrameInput().Key
							mods := GetInputState().Modifiers
							switch k {
							case KeyLeft, KeyRight:
								step := f32(10)
								if mods&ModShift != 0 {
									step = 2
								}
								if k == KeyLeft {
									step = -step
								}
								nextW := max(minW, min(resolvedW[colIndex]+step, maxW))
								if nextW != overrides[colIndex] {
									overrides[colIndex] = nextW
									RequestStabilize()
								}
								ShowFocusIndicator()
								GetFrameInput().Key = 0
							case KeyEnter, KeySpace:
								autoFitColumn(colIndex)
								ShowFocusIndicator()
								GetFrameInput().Key = 0
							}
						}

						if col.AccessName != "" {
							NextAccessName(col.AccessName + "-resize")
						}
						NextAccessRole("slider")
						NextAccessLabel("Resize " + col.Label + " column")
						NextAccessRange(resolvedW[colIndex], minW, rangeMax, 10)
						AssignAccess()

						draggingThis := IsActive() && rt.dragCol == colIndex
						if draggingThis || HasVisibleFocus() {
							Element(Attrs(FixSize(2, tableHeaderHeight), BackgroundVec(focusRing), ClickThrough))
						} else if IsHovered() {
							Element(Attrs(FixSize(2, tableHeaderHeight), BackgroundVec(style.ResizeHandle), ClickThrough))
						}
					})
				}
			})
		})
		Element(Attrs(Expand, FixHeight(1), BackgroundVec(style.Separator)))

		// Forward horizontal wheel (including Shift+Wheel already normalized by
		// RunFrameFnLocked into FrameInput.Scroll[0]) when hovering the header.
		if IdIsHovered(headerId) {
			if dx := GetFrameInput().Scroll[0]; dx != 0 {
				VirtualListView_ScrollByX(bodyKey, dx)
			}
		}

		sorted := getSorted()
		itemId := func(i int) any { return rowKey(sorted[i]) }
		rowH := attrs.RowHeight
		if rowH < 1 {
			rowH = 1
		}
		itemHeight := func(i int, width f32) f32 { return rowH }

		var bodyId ContainerId
		var bodyVisibleFocus bool

		onViewport := func() {
			bodyId = CurrentId()
			ModAttrs(Focusable)
			ProcessAccessAction(AccessFocus, false)
			NextAccessRole("group")
			AssignAccess()

			// Clicking empty whitespace inside body focuses the table viewport.
			if IsHoveredDirectly() && GetFrameInput().Mouse.Has(MouseClick) && GetInputState().MouseButton == MousePrimary {
				FocusImmediateOn(bodyId)
			}

			bodyVisibleFocus = HasVisibleFocus()

			if HasFocus() {
				k := GetFrameInput().Key
				mods := GetInputState().Modifiers
				size := GetResolvedSize()
				maxScrollX := max(f32(0), rowOuterW-size[0])
				var bottomGutter f32
				if len(sorted) > 0 && maxScrollX > scrollOverflowEps && size[0] > 0 {
					bottomGutter = SCROLLBAR_WIDTH
				}

				if sel != nil && len(sorted) > 0 {
					pageRows := max(1, int((size[1]-bottomGutter)/rowH)-1)
					if actIdx, _ := handleSelectionNavKeys(sel, len(sorted), pageRows, itemId, &rt.lastActiveIdx, &rt.lastAnchorIdx, bodyKey); actIdx >= 0 {
						activatedRow = sorted[actIdx]
						activatedOk = true
					}
				}

				if (k == KeyLeft || k == KeyRight) && maxScrollX > scrollOverflowEps && mods&^ModShift == 0 {
					step := f32(48)
					if mods&ModShift != 0 {
						step = max(f32(48), size[0]*0.8)
					}
					if k == KeyLeft {
						step = -step
					}
					VirtualListView_ScrollByX(bodyKey, step)
					GetFrameInput().Key = 0
				}
			}
		}

		afterViewport := func(size Vec2) {
			if bodyVisibleFocus {
				Container(Attrs(Float(0, 0), FixSizeVec(size), InFront, ClickThrough, NoAnimate), func() {
					widgetFocusBorder(size, 0, focusRing)
				})
			}
		}

		itemView := func(i int, width f32) {
			row := sorted[i]
			// FixHeight matches VirtualList's slot so zebra/selection backgrounds
			// abut with no parent-colored gap. Horizontal Pad4(0, 8+SCROLLBAR_WIDTH, 0, 8)
			// matches HeaderRow so columns line up identically whether or not
			// horizontal scrolling is active.
			Container(Attrs(Row, Expand, CrossMid, FixHeight(rowH), Pad4(0, tableRowPadRight+SCROLLBAR_WIDTH, 0, tableRowPadLeft)), func() {
				if sel != nil {
					rk := rowKey(row)
					if processSelectionRowEvents(sel, i, len(sorted), rk, itemId, &rt.lastActiveIdx, &rt.lastAnchorIdx, bodyId, false) {
						activatedRow = row
						activatedOk = true
					}

					selected := sel.IsSelected(rk)
					if IsActive() {
						if selected {
							ModAttrs(BackgroundVec(pressedFillFromHover(style.Selected.Background, style.Selected.Background, style.Selected.Text)), AmendTextStyle(TextColorVec(style.Selected.Text)))
						} else {
							ModAttrs(BackgroundVec(pressedFillFromHover(style.Body.Background, style.Hovered, style.Body.Text)))
						}
					} else if selected {
						ModAttrs(BackgroundVec(style.Selected.Background), AmendTextStyle(TextColorVec(style.Selected.Text)))
					} else if IsHovered() {
						ModAttrs(BackgroundVec(style.Hovered))
					}
					if sel.Multi && bodyVisibleFocus && sel.Active == rk {
						ModAttrs(BorderWidth(1), BorderColorVec(focusRing))
					}

					NextAccessRole("row")
					NextAccessSelected(selected)
				} else {
					NextAccessRole("row")
				}

				if attrs.OnRow != nil {
					attrs.OnRow(i, row)
				}
				AssignAccessDefault()

				forEachColumn(bodySeparator, func(colIndex int, col TableColumn[T]) {
					Container(columnAttrs(colIndex, col), func() {
						col.Cell(row)
					})
				})
			})
		}

		if attrs.ScrollOffset != nil {
			if rt.scrollOwner != attrs.ScrollOffset {
				rt.scrollOwner = attrs.ScrollOffset
				VirtualListView_ScrollTo(bodyKey, *attrs.ScrollOffset)
			}
		} else {
			rt.scrollOwner = nil
		}
		if attrs.ScrollOffsetX != nil {
			if rt.scrollXOwn != attrs.ScrollOffsetX {
				rt.scrollXOwn = attrs.ScrollOffsetX
				VirtualListView_ScrollToX(bodyKey, *attrs.ScrollOffsetX)
			}
		} else {
			rt.scrollXOwn = nil
		}

		var settledScrollX f32
		virtualListViewWithHooks(bodyKey, VirtualListAttrs{
			ItemCount:        len(sorted),
			ItemKey:          itemId,
			ItemHeight:       itemHeight,
			ItemView:         itemView,
			ContentWidth:     rowOuterW,
			OutScrollOffset:  attrs.ScrollOffset,
			OutScrollOffsetX: &settledScrollX,
			OutFirstVisible:  &rt.firstVis,
			OutLastVisible:   &rt.lastVis,
			KeyboardScroll:   attrs.Selection == nil,
		}, scrollBar, vlistHooks{
			onViewport:    onViewport,
			afterViewport: afterViewport,
			focusRing:     focusRing,
		})

		rt.scrollX = settledScrollX
		if attrs.ScrollOffsetX != nil {
			*attrs.ScrollOffsetX = settledScrollX
		}
		SetScrollOffsetOf(headerId, Vec2{settledScrollX, 0})
	})
	return activatedRow, activatedOk
}
