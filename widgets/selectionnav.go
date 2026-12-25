package widgets

import . "go.hasen.dev/shirei"

// findSelectionRowIndex locates key k in a 0..count-1 row sequence, checking
// the O(1) cached *hint index first before falling back to a linear scan.
func findSelectionRowIndex(k any, count int, keyAt func(int) any, hint *int) int {
	if k == nil || count <= 0 {
		return -1
	}
	if hint != nil && *hint >= 0 && *hint < count && keyAt(*hint) == k {
		return *hint
	}
	for i := range count {
		if keyAt(i) == k {
			if hint != nil {
				*hint = i
			}
			return i
		}
	}
	return -1
}

func selectSelectionRange(sel *TableSelection, anchorIdx, targetIdx, count int, keyAt func(int) any, lastActiveIdx, lastAnchorIdx *int, keepExisting bool) {
	if sel == nil || count <= 0 {
		return
	}
	if anchorIdx < 0 {
		anchorIdx = 0
	} else if anchorIdx >= count {
		anchorIdx = count - 1
	}
	if targetIdx < 0 {
		targetIdx = 0
	} else if targetIdx >= count {
		targetIdx = count - 1
	}
	if !keepExisting {
		clear(sel.Selected)
	}
	if sel.Selected == nil {
		sel.Selected = make(map[any]bool)
	}
	lo, hi := anchorIdx, targetIdx
	if lo > hi {
		lo, hi = hi, lo
	}
	for idx := lo; idx <= hi; idx++ {
		sel.Selected[keyAt(idx)] = true
	}
	sel.Active = keyAt(targetIdx)
	if lastActiveIdx != nil {
		*lastActiveIdx = targetIdx
	}
	if sel.Anchor == nil {
		sel.Anchor = keyAt(anchorIdx)
		if lastAnchorIdx != nil {
			*lastAnchorIdx = anchorIdx
		}
	}
}

// handleSelectionNavKeys handles shared virtualized row keyboard navigation
// (Up/Down/Home/End/PageUp/PageDown + Shift range extend, PrimaryMod+A, and
// Enter/Space activation) and scrolls the target index into view.
func handleSelectionNavKeys(sel *TableSelection, count, pageRows int, keyAt func(int) any, lastActiveIdx, lastAnchorIdx *int, bodyKey any) (activatedIdx int, handled bool) {
	activatedIdx = -1
	if sel == nil || count <= 0 {
		return -1, false
	}
	k := GetFrameInput().Key
	mods := GetInputState().Modifiers
	if pageRows < 1 {
		pageRows = 1
	}

	navMove := func(computeNext func(cur int) int) {
		curIdx := findSelectionRowIndex(sel.Active, count, keyAt, lastActiveIdx)
		nextIdx := computeNext(curIdx)
		if nextIdx < 0 {
			nextIdx = 0
		}
		if nextIdx >= count {
			nextIdx = count - 1
		}
		if sel.Multi && mods&ModShift != 0 {
			anchorIdx := findSelectionRowIndex(sel.Anchor, count, keyAt, lastAnchorIdx)
			if anchorIdx < 0 {
				if curIdx >= 0 {
					anchorIdx = curIdx
				} else {
					anchorIdx = nextIdx
				}
				sel.Anchor = keyAt(anchorIdx)
				if lastAnchorIdx != nil {
					*lastAnchorIdx = anchorIdx
				}
			}
			selectSelectionRange(sel, anchorIdx, nextIdx, count, keyAt, lastActiveIdx, lastAnchorIdx, false)
		} else {
			rk := keyAt(nextIdx)
			sel.Select(rk)
			if lastActiveIdx != nil {
				*lastActiveIdx = nextIdx
			}
			if lastAnchorIdx != nil {
				*lastAnchorIdx = nextIdx
			}
		}
		sel.Changed = true
		ShowFocusIndicator()
		GetFrameInput().Key = 0
		VirtualListScrollIntoViewIndex(bodyKey, nextIdx)
		handled = true
	}

	switch {
	case k == KeyDown && mods&^ModShift == 0:
		navMove(func(cur int) int {
			if cur < 0 {
				return 0
			}
			return cur + 1
		})
	case k == KeyUp && mods&^ModShift == 0:
		navMove(func(cur int) int {
			if cur < 0 {
				return count - 1
			}
			return cur - 1
		})
	case k == KeyHome && mods&^ModShift == 0:
		navMove(func(_ int) int { return 0 })
	case k == KeyEnd && mods&^ModShift == 0:
		navMove(func(_ int) int { return count - 1 })
	case k == KeyPageDown && mods&^ModShift == 0:
		navMove(func(cur int) int {
			if cur < 0 {
				return 0
			}
			return cur + pageRows
		})
	case k == KeyPageUp && mods&^ModShift == 0:
		navMove(func(cur int) int {
			if cur < 0 {
				return count - 1
			}
			return cur - pageRows
		})
	case k == KeyA && mods == PrimaryMod() && sel.Multi:
		if sel.Selected == nil {
			sel.Selected = make(map[any]bool, count)
		}
		for idx := range count {
			sel.Selected[keyAt(idx)] = true
		}
		if sel.Active == nil {
			sel.Active = keyAt(0)
			if lastActiveIdx != nil {
				*lastActiveIdx = 0
			}
		}
		if sel.Anchor == nil {
			sel.Anchor = sel.Active
			if lastAnchorIdx != nil && lastActiveIdx != nil {
				*lastAnchorIdx = *lastActiveIdx
			}
		}
		sel.Changed = true
		GetFrameInput().Key = 0
		handled = true
	case (k == KeyEnter || k == KeySpace) && mods == 0:
		activeIdx := findSelectionRowIndex(sel.Active, count, keyAt, lastActiveIdx)
		if activeIdx >= 0 {
			sel.Activated = true
			activatedIdx = activeIdx
			GetFrameInput().Key = 0
			handled = true
		}
	}
	return activatedIdx, handled
}

type selectionRowPressState struct {
	pressed       bool
	pressedDouble bool
}

// processSelectionRowEvents handles AccessPress, primary mouse click /
// double-click / Shift / PrimaryMod selection, and secondary right-click
// pre-selection for one visible row. When suppressPrimary is true (e.g.
// pointer hovering a tree disclosure chevron), primary press capture is
// skipped so clicking the child control neither alters selection nor activates.
func processSelectionRowEvents(sel *TableSelection, idx, count int, rk any, keyAt func(int) any, lastActiveIdx, lastAnchorIdx *int, bodyId ContainerId, suppressPrimary bool) (doubleClicked bool) {
	if sel == nil {
		return false
	}

	if act, ok := ProcessAccessAction(AccessPress, false); ok && act.Kind == AccessPress {
		sel.Select(rk)
		if lastActiveIdx != nil {
			*lastActiveIdx = idx
		}
		if lastAnchorIdx != nil {
			*lastAnchorIdx = idx
		}
		sel.Changed = true
		FocusImmediateOn(bodyId)
	}

	ps := Use[selectionRowPressState]("sel-row-press")
	mouse := GetFrameInput().Mouse
	btn := GetInputState().MouseButton

	if suppressPrimary {
		ps.pressed = false
		ps.pressedDouble = false
	} else if btn == MousePrimary || IsActive() {
		wasActive := IsActive()
		if !wasActive && mouse.Has(MouseClick) && IsHovered() && btn == MousePrimary {
			FocusImmediateOn(bodyId)
			ps.pressed = true
			ps.pressedDouble = GetFrameInput().ClickCount >= 2 && GetInputState().Modifiers == 0
		}
		clicked := PressAction()
		nowActive := IsActive()
		if clicked && ps.pressed {
			ps.pressed = false
			mods := GetInputState().Modifiers
			if ps.pressedDouble {
				ps.pressedDouble = false
				if !sel.IsSelected(rk) {
					sel.Select(rk)
					sel.Changed = true
				}
				sel.Active = rk
				if lastActiveIdx != nil {
					*lastActiveIdx = idx
				}
				sel.Activated = true
				doubleClicked = true
			} else if !sel.Multi {
				if mods&PrimaryMod() != 0 && sel.Active == rk {
					sel.Clear()
					if lastActiveIdx != nil {
						*lastActiveIdx = -1
					}
					if lastAnchorIdx != nil {
						*lastAnchorIdx = -1
					}
				} else {
					sel.Select(rk)
					if lastActiveIdx != nil {
						*lastActiveIdx = idx
					}
					if lastAnchorIdx != nil {
						*lastAnchorIdx = idx
					}
				}
				sel.Changed = true
			} else {
				switch {
				case mods&ModShift != 0:
					anchorIdx := findSelectionRowIndex(sel.Anchor, count, keyAt, lastAnchorIdx)
					if anchorIdx < 0 {
						anchorIdx = findSelectionRowIndex(sel.Active, count, keyAt, lastActiveIdx)
					}
					if anchorIdx < 0 {
						anchorIdx = idx
					}
					if sel.Anchor == nil {
						sel.Anchor = keyAt(anchorIdx)
						if lastAnchorIdx != nil {
							*lastAnchorIdx = anchorIdx
						}
					}
					selectSelectionRange(sel, anchorIdx, idx, count, keyAt, lastActiveIdx, lastAnchorIdx, mods&PrimaryMod() != 0)
				case mods&PrimaryMod() != 0:
					if sel.Selected[rk] {
						delete(sel.Selected, rk)
					} else {
						if sel.Selected == nil {
							sel.Selected = make(map[any]bool)
						}
						sel.Selected[rk] = true
					}
					sel.Active = rk
					sel.Anchor = rk
					if lastActiveIdx != nil {
						*lastActiveIdx = idx
					}
					if lastAnchorIdx != nil {
						*lastAnchorIdx = idx
					}
				default:
					sel.Select(rk)
					if lastActiveIdx != nil {
						*lastActiveIdx = idx
					}
					if lastAnchorIdx != nil {
						*lastAnchorIdx = idx
					}
				}
				sel.Changed = true
			}
		} else if !nowActive {
			ps.pressed = false
			ps.pressedDouble = false
		}
	}

	// Secondary mouse click selects an unselected row or preserves an existing
	// multi-selection without capturing ui.active, running before OnRow/OnNode
	// so ContextMenu composes cleanly.
	if IsHovered() && mouse.Has(MouseClick) && btn == MouseSecondary {
		if !sel.IsSelected(rk) {
			sel.Select(rk)
			if lastActiveIdx != nil {
				*lastActiveIdx = idx
			}
			if lastAnchorIdx != nil {
				*lastAnchorIdx = idx
			}
			sel.Changed = true
			FocusImmediateOn(bodyId)
			RequestNextFrame()
		}
	}

	return doubleClicked
}
