package widgets

import (
	"time"

	. "go.hasen.dev/shirei"
)

var (
	// SubMenuHoverDelay is the hover wait before opening a SubMenu when no
	// sibling submenu is open at the same level.
	SubMenuHoverDelay time.Duration = 120 * time.Millisecond
	// SubMenuCloseDelay is the grace wait before closing or switching an open
	// SubMenu when the pointer grazes a sibling item on its way to the popup.
	SubMenuCloseDelay time.Duration = 180 * time.Millisecond
)

func _popupShadow(a *AttrSet) {
	a.Shadow.Blur = 14
	a.Shadow.Alpha = 0.14
	a.Shadow.Offset[1] = 4
}

func init() {
	RegisterFrameStart(contextMenuFrameStart)
	RegisterFrameCleanup(contextMenuFrameCleanup)
	// Deterministic overlay drain order: ContextMenu runs first (so MenuItems
	// inside it may declare tooltips), Tooltip runs last at the highest popupZ.
	RegisterOverlayPopup(contextMenuFrame)
	RegisterOverlayPopup(tooltipFrame)
	RegisterSessionReset(func() {
		*contextMenuStateForUI() = contextMenuState{}
		*tooltipStateForUI() = tooltipState{}
	})
}

var MenuIcon = IcoChevronDown

// MenuButton renders a button that opens a dropdown menu, built by fn, when
// clicked or when Space/Enter is pressed while the trigger is focused. The
// menu closes when one of its items is chosen, the user clicks away, Escape
// is pressed, or Tab moves to the next control.
// NextButton properties configure its trigger. A disabled trigger closes its menu.
//
// Typeahead filtering is opt-in: call MenuFilterQuery (or MenuFilterMatches)
// inside fn. Menus that never call it have no filter field and do not capture
// typing. See MenuFilterQuery.
//
// Up/Down move a keyboard selection (nothing is selected until Down, or
// until Down opens the menu). Enter or Space activates the selection.
// Escape clears the query (filterable) then closes. Tab walks Focusable
// contents (spliced after the trigger); leaving the popup closes it.
func MenuButton(icon IconGlyph, label string, fn func()) {
	attrs := takeButtonAttrs()
	attrs.Icon = icon
	menuButtonExt(label, attrs, DefaultButtonLook(), fn)
}

// CtrlMenuButton renders a menu with compact control-button chrome.
func CtrlMenuButton(icon IconGlyph, label string, fn func()) {
	attrs := takeButtonAttrs()
	attrs.Icon = icon
	menuButtonExt(label, attrs, DefaultCtrlButtonLook(), fn)
}

// ClosePopupPanel closes the popup or menu currently being built, from inside
// its own builder — e.g. from a menu item's handler that should dismiss the menu.
func ClosePopupPanel() {
	if menuStateForUI().trigger != nil {
		*menuStateForUI().trigger = false
	}
}

// menuFilterSession is live only while an open menu popup is building its
// item list. MenuFilterQuery / MenuItem / SubMenu write through it.
type menuFilterSession struct {
	session        *menuSession
	query          *string
	wants          *bool
	selected       *int // keyboard highlight among visible MenuItems this frame
	itemCount      *int // incremented by each MenuItem / SubMenu while the session is live
	disabledItems    *[]bool
	composing        bool // filter field IME active — suppress Enter-to-activate
	filterActive     bool // filter strip visible — Space types into filter instead of activating
	scrollToSelected *bool
	hasSub           bool // true while a child submenu is open at this level
	hasLeading     bool // previous-frame leading-slot alignment
	nextHasLeading *bool
	hoveredSubRow  *ContainerId
	hoveredItemRow *ContainerId
	minW, maxW     f32
	inputStyle     TextInputStyle
	tabAfter       ContainerId
}

// MenuFilterQuery returns the typeahead query for the open menu and opts that
// menu into filtering. Call inside a MenuButton builder when the list is long
// enough to search. If the builder never calls it, the menu has no filter UI
// and typing is not captured.
//
// Empty query means "show everything". Pair with fuzzyMatch or
// MenuFilterMatches to hide non-matching MenuItems.
//
// The filter strip is shown when the committed query is non-empty or when
// ProcessTextInput reports IME composition (TextInputState.Composing) —
// so Japanese preedit reveals the field before the first commit.
func MenuFilterQuery() string {
	if menuStateForUI().filter == nil || menuStateForUI().filter.query == nil {
		return ""
	}
	if menuStateForUI().filter.wants != nil {
		*menuStateForUI().filter.wants = true
	}
	return *menuStateForUI().filter.query
}

// MenuFilterMatches reports whether label matches the current menu filter
// (empty query matches all). Opts the menu into filtering like MenuFilterQuery.
func MenuFilterMatches(label string) bool {
	q := MenuFilterQuery()
	if q == "" {
		return true
	}
	return fuzzyMatch(q, label) >= 0
}

// MenuButtonExt renders a menu whose trigger uses the supplied button
// look. The menu behavior and contents are otherwise identical to MenuButton.
// attrs replaces and clears pending NextButton properties in full.
func MenuButtonExt(label string, attrs ButtonAttrs, look ButtonLook, fn func()) {
	nextButtonAttrs = ButtonAttrs{}
	menuButtonExt(label, attrs, look, fn)
}

func menuButtonExt(label string, attrs ButtonAttrs, look ButtonLook, fn func()) {
	MenuButtonStyled(label, attrs, look, resolveButtonStyle(attrs), CurrentColorScheme.FocusRing, fn)
}

type menuSession struct {
	open   bool
	menuId ContainerId
	// wantsFilter is sticky for this open session once MenuFilterQuery runs.
	wantsFilter bool
	filterQuery string
	// composing is set by the filter field after ProcessTextInput.
	composing bool
	// Keyboard selection among visible MenuItems.
	// -1 means no keyboard selection (default until the user presses Down).
	selected            int
	lastFilterQuery     string
	itemCount           int // last frame's count; for clamp
	disabledItems       []bool
	hasLeading          bool
	selectFirstOnFilter bool
	scrollToSelected    bool
	filterPlaceholder   string

	// Child submenu coordination (arbitrary nesting depth via recursion).
	activeSubKey    ContainerId
	subMenu         *menuSession
	subItems        func()
	subStyle        MenuStyle
	subInput        TextInputStyle
	subMinW         f32
	subMaxW         f32
	subSeenFrame    int64
	hoverSubKey     ContainerId
	hoverSubSince   time.Time
	hoverClosing    bool
	hoverCloseSince time.Time
}

func (s *menuSession) resetSession() {
	s.filterQuery = ""
	s.composing = false
	s.selected = -1
	s.lastFilterQuery = ""
	s.itemCount = 0
	s.disabledItems = s.disabledItems[:0]
	s.scrollToSelected = false
	s.activeSubKey = nil
	s.subItems = nil
	s.subSeenFrame = 0
	s.hoverSubKey = nil
	s.hoverSubSince = time.Time{}
	s.hoverClosing = false
	s.hoverCloseSince = time.Time{}
	if s.subMenu != nil {
		s.subMenu.closeAll()
	}
}

func (s *menuSession) closeAll() {
	s.open = false
	s.resetSession()
}

func (s *menuSession) hasOpenSubMenu() bool {
	return s.subMenu != nil && s.subMenu.open
}

func (s *menuSession) isAnyHovered() bool {
	if s.menuId != nil && IdIsHovered(s.menuId) {
		return true
	}
	return s.hasOpenSubMenu() && s.subMenu.isAnyHovered()
}

func (s *menuSession) anyHasFocusWithin() bool {
	if s.menuId != nil && IdHasFocusWithin(s.menuId) {
		return true
	}
	return s.hasOpenSubMenu() && s.subMenu.anyHasFocusWithin()
}

func (s *menuSession) openSubMenu(rowId ContainerId, style MenuStyle, input TextInputStyle, minW, maxW f32, items func(), selected int) {
	if s.subMenu == nil {
		s.subMenu = &menuSession{}
	}
	if s.activeSubKey != rowId || !s.subMenu.open {
		s.subMenu.resetSession()
		s.subMenu.wantsFilter = false
		s.subMenu.hasLeading = false
	}
	s.activeSubKey = rowId
	s.subMenu.open = true
	s.subMenu.selected = selected
	s.subItems = items
	s.subStyle = style
	s.subInput = input
	s.subMinW = minW
	s.subMaxW = maxW
	s.subSeenFrame = GetFrameNumber()
	s.hoverSubKey = nil
	s.hoverSubSince = time.Time{}
	s.hoverClosing = false
	s.hoverCloseSince = time.Time{}
}

func nextEnabledMenuItem(disabled []bool, from, dir int) int {
	if dir > 0 {
		for i := from + 1; i < len(disabled); i++ {
			if !disabled[i] {
				return i
			}
		}
		return -1
	}
	for i := from - 1; i >= 0; i-- {
		if !disabled[i] {
			return i
		}
	}
	return -1
}

func menuFilterInputStyle(style MenuStyle, focusRing Vec4) TextInputStyle {
	thumb := style.Disabled.Text
	if thumb[3] == 0 {
		thumb = Vec4{0, 0, 50, 0.28}
	}
	return TextInputStyle{
		Background:         style.Surface.Background,
		Border:             style.Surface.Border,
		HoveredBorder:      focusRing,
		Text:               style.Surface.Text,
		Placeholder:        style.Disabled.Text,
		Caret:              style.Surface.Text,
		Selection:          style.Hovered.Background,
		DisabledBackground: style.Surface.Background,
		DisabledBorder:     style.Surface.Border,
		DisabledText:       style.Disabled.Text,
		ReadOnlyBackground: style.Surface.Background,
		ErrorBorder:        style.Surface.Border,
		ErrorText:          style.Surface.Text,
		ScrollBar: ScrollBarStyle{
			Normal:  Vec4{thumb[0], thumb[1], thumb[2], 0.28},
			Hovered: Vec4{thumb[0], thumb[1], thumb[2], 0.46},
			Pressed: Vec4{thumb[0], thumb[1], thumb[2], 0.62},
		},
	}
}

func renderMenuPopup(
	key any,
	session *menuSession,
	menuStyle MenuStyle,
	inputStyle TextInputStyle,
	minW, maxW f32,
	tabAfter ContainerId,
	isSubmenu bool,
	place func(selfSize Vec2) Vec2,
	onEscapeClose func(),
	items func(),
) {
	if !isSubmenu {
		prevTrigger := menuStateForUI().trigger
		menuStateForUI().trigger = &session.open
		defer func() {
			menuStateForUI().trigger = prevTrigger
		}()
	}

	// A long menu must never extend past the window: cap its height to the
	// viewport (small margin for the drop shadow) and scroll the items inside.
	// Short menus size intrinsically as before — the cap only engages on overflow.
	maxH := GetHost().WindowSize[1] - 8
	menuR := comfort(activeWidgetLook().MenuCorners)
	a := Attrs(
		MinWidth(minW), MaxWidth(maxW), MaxHeight(maxH),
		Corners(menuR), Pad(4), Gap(2), Clip, NoAnimate,
		BackgroundVec(menuStyle.Surface.Background),
		AmendTextStyle(TextColorVec(menuStyle.Surface.Text)),
		_popupShadow,
	)
	if menuStyle.Surface.Border[3] > 0 {
		a = AttrsWith(a, BorderWidth(1), BorderColorVec(menuStyle.Surface.Border))
	}
	if tabAfter != nil {
		a = AttrsWith(a, TabAfter(tabAfter))
	}
	ContainerWithKey(key, a, func() {
		ModAttrs(FloatVec(place(GetResolvedSize())))
		session.menuId = CurrentId()
		hasSub := session.hasOpenSubMenu()

		// Filter field first when this open session has opted in (sticky
		// wantsFilter). First frame before any MenuFilterQuery: no field —
		// appears next frame.
		if session.wantsFilter {
			const fs f32 = 12
			pad := N4(fs / 2)
			// Show strip when there is committed text or IME preedit.
			// ProcessTextInput runs first so same-frame typing can show.
			show := session.filterQuery != "" || session.composing
			var fieldAttrs AttrSet
			if show {
				fieldAttrs = Attrs(Expand, Clip, Corners(2),
					PadVec(pad),
					BackgroundVec(inputStyle.Background),
					MinHeight(fs+pad[PAD_TOP]+pad[PAD_BOTTOM]))
				if tabAfter != nil {
					fieldAttrs = AttrsWith(fieldAttrs, Focusable)
				}
				if inputStyle.Border[3] > 0 {
					fieldAttrs = AttrsWith(fieldAttrs, BorderWidth(1), BorderColorVec(inputStyle.Border))
				}
			} else {
				// Invisible sink: zero height, not a tab stop.
				fieldAttrs = Attrs(Expand, Clip, MaxHeight(0), MinHeight(0))
			}
			ContainerWithKey("menu-filter", fieldAttrs, func() {
				// AutoFocus only runs on FirstRender; after the menu has been
				// opened once the filter identity often still has prev data, so
				// AutoFocus never re-fires and typing/arrows do nothing. Steal
				// focus every frame while this filterable menu is open (same
				// idea as keeping the filter box focused in FileSelector). Skip
				// on Tab so prologue cycling is not overwritten, and skip while
				// a child submenu owns keyboard focus.
				if !hasSub && GetFrameInput().Key != KeyTab {
					Focus()
				}

				cfg := TextInputConfig{
					FontSize:          fs,
					Padding:           pad,
					Placeholder:       session.filterPlaceholder,
					MaxLines:          1,
					NoAutoFocus:       true, // Focus() above owns it
					NoUpDownLineEdges: true, // Up/Down navigate the list
				}.withDefaults()
				if !show {
					cfg.Padding = N4(0)
				}
				cfg = TextInputConfigWithStyle(cfg, inputStyle)
				// When the filter strip is hidden, plain Space activates the
				// highlighted menu/select row rather than inserting " " into
				// the filter query.
				fi := GetFrameInput()
				var stashedSpaceKey KeyCode
				var stashedSpaceText string
				if !show && fi.Key == KeySpace && GetInputState().Modifiers == 0 {
					stashedSpaceKey = fi.Key
					stashedSpaceText = fi.Text
					fi.Key = KeyCodeNone
					fi.Text = ""
				}
				st := ProcessTextInput(&session.filterQuery, cfg)
				if stashedSpaceKey != KeyCodeNone {
					fi.Key = stashedSpaceKey
					fi.Text = stashedSpaceText
				}
				session.composing = st.Composing
				showNow := session.filterQuery != "" || st.Composing
				if showNow {
					DrawTextInputPlain(st, cfg)
				}
			})
			if session.filterQuery != "" || session.composing {
				Element(Attrs(Expand, FixHeight(1), BackgroundVec(menuStyle.Separator)))
			}

			// Update keyboard selection when the query changes: MenuButton
			// leaves selection cleared (-1); Select highlights the first
			// enabled match (snapped after items() if index 0 is disabled).
			if session.filterQuery != session.lastFilterQuery {
				if session.selectFirstOnFilter {
					session.selected = 0
					session.scrollToSelected = true
				} else {
					session.selected = -1
				}
				session.lastFilterQuery = session.filterQuery
			}
		}

		ScrollOnInput()
		ScrollBars()

		itemCount := 0
		nextHasLeading := false
		var hoveredSubRow, hoveredItemRow ContainerId
		session.disabledItems = session.disabledItems[:0]
		prev := menuStateForUI().filter
		menuStateForUI().filter = &menuFilterSession{
			session:          session,
			query:            &session.filterQuery,
			wants:            &session.wantsFilter,
			selected:         &session.selected,
			itemCount:        &itemCount,
			disabledItems:    &session.disabledItems,
			composing:        session.composing,
			filterActive:     session.filterQuery != "" || session.composing,
			scrollToSelected: &session.scrollToSelected,
			hasSub:           hasSub,
			hasLeading:       session.hasLeading,
			nextHasLeading:   &nextHasLeading,
			hoveredSubRow:    &hoveredSubRow,
			hoveredItemRow:   &hoveredItemRow,
			minW:             minW,
			maxW:             maxW,
			inputStyle:       inputStyle,
			tabAfter:         tabAfter,
		}
		if items != nil {
			items()
		}
		menuStateForUI().filter = prev
		session.itemCount = itemCount

		if !session.hasLeading && nextHasLeading {
			session.hasLeading = true
			RequestStabilize()
		} else {
			session.hasLeading = nextHasLeading
		}

		if session.hoverSubKey != nil && hoveredSubRow != session.hoverSubKey {
			session.hoverSubKey = nil
			session.hoverSubSince = time.Time{}
		}

		if session.hasOpenSubMenu() {
			if session.subSeenFrame != GetFrameNumber() {
				session.subMenu.closeAll()
				session.activeSubKey = nil
				session.hoverClosing = false
				session.hoverCloseSince = time.Time{}
			} else if hoveredItemRow != nil && !session.subMenu.isAnyHovered() {
				now := FrameTime()
				if !session.hoverClosing {
					session.hoverClosing = true
					session.hoverCloseSince = now
					if SubMenuCloseDelay <= 0 {
						session.subMenu.closeAll()
						session.activeSubKey = nil
						session.hoverClosing = false
						RequestNextFrame()
					} else {
						RequestNextFrameAfter(SubMenuCloseDelay)
					}
				} else {
					rem := SubMenuCloseDelay - now.Sub(session.hoverCloseSince)
					if rem <= 0 {
						session.subMenu.closeAll()
						session.activeSubKey = nil
						session.hoverClosing = false
						session.hoverCloseSince = time.Time{}
						RequestNextFrame()
					} else {
						RequestNextFrameAfter(rem)
					}
				}
			} else {
				session.hoverClosing = false
				session.hoverCloseSince = time.Time{}
			}
		} else {
			session.hoverClosing = false
			session.hoverCloseSince = time.Time{}
		}

		if itemCount == 0 {
			session.selected = -1
		} else if session.selected >= itemCount {
			session.selected = nextEnabledMenuItem(session.disabledItems, itemCount, -1)
		} else if session.selected < -1 {
			session.selected = -1
		} else if session.selected >= 0 && session.disabledItems[session.selected] {
			snapped := nextEnabledMenuItem(session.disabledItems, session.selected, +1)
			if snapped < 0 {
				snapped = nextEnabledMenuItem(session.disabledItems, session.selected, -1)
			}
			if snapped != session.selected {
				session.selected = snapped
				RequestStabilize()
			}
		}

		// Re-read hasSub (a SubMenu row may have opened via keyboard this frame).
		hasSub = session.hasOpenSubMenu()

		// Leaf-only keyboard routing: skip list keys when a child submenu owns
		// input or while IME is composing (Enter commits composition).
		if !hasSub && !session.composing {
			switch GetFrameInput().Key {
			case KeyDown:
				if next := nextEnabledMenuItem(session.disabledItems, session.selected, +1); next >= 0 {
					session.selected = next
					session.scrollToSelected = true
					RequestStabilize()
				}
				GetFrameInput().Key = KeyCodeNone
			case KeyUp:
				if session.selected >= 0 {
					next := nextEnabledMenuItem(session.disabledItems, session.selected, -1)
					if next >= 0 || !session.selectFirstOnFilter {
						if next != session.selected {
							session.selected = next
							session.scrollToSelected = next >= 0
							RequestStabilize()
						}
					}
				}
				GetFrameInput().Key = KeyCodeNone
			case KeyLeft:
				if isSubmenu && session.filterQuery == "" {
					session.closeAll()
					GetFrameInput().Key = KeyCodeNone
					RequestNextFrame()
				}
			case KeyEscape:
				if session.filterQuery != "" || session.composing {
					session.resetSession()
					RequestStabilize()
				} else {
					session.closeAll()
					if isSubmenu {
						RequestNextFrame()
					} else if onEscapeClose != nil {
						onEscapeClose()
					}
				}
				GetFrameInput().Key = KeyCodeNone
			}
			// Enter/Space: handled in MenuItem / SubMenu while building (selected match).
		}

		// Spawn active child submenu popup when its anchor row is visible.
		if session.hasOpenSubMenu() && session.subSeenFrame == GetFrameNumber() &&
			session.activeSubKey != nil && GetScreenRectOf(session.activeSubKey).Size[1] > 0 {
			parentMenuId := session.menuId
			rowId := session.activeSubKey
			sub := session.subMenu
			subStyle := session.subStyle
			subInput := session.subInput
			subMinW := session.subMinW
			subMaxW := session.subMaxW
			subItems := session.subItems
			Popup(func() {
				type subMenuPopupKey struct{ rowId ContainerId }
				renderMenuPopup(
					subMenuPopupKey{rowId: rowId},
					sub,
					subStyle,
					subInput,
					subMinW, subMaxW,
					tabAfter,
					true,
					func(selfSize Vec2) Vec2 {
						menuRect := GetResolvedRectOf(parentMenuId)
						rowRect := GetResolvedRectOf(rowId)
						anchor := Rect{
							Origin: Vec2{menuRect.Origin[0], rowRect.Origin[1]},
							Size:   Vec2{menuRect.Size[0], rowRect.Size[1]},
						}
						return placePopupRect(popupPlaceOpts{
							Anchor:   anchor,
							SelfSize: selfSize,
							WinSize:  GetHost().WindowSize,
							Gap:      Vec2{2, 0},
							Margin:   4,
							Axis:     popupAxisHorizontal,
						})
					},
					nil,
					subItems,
				)
				if menuStateForUI().pressed || (menuStateForUI().trigger != nil && !*menuStateForUI().trigger) {
					RequestNextFrame()
				}
			})
		}
	})
}

// MenuButtonStyled uses explicit paint and focus colors for the menu trigger.
// It follows ButtonStyled's attribute and pending-property rules. Popup surfaces
// and the widgets built by fn use their own styling.
func MenuButtonStyled(label string, attrs ButtonAttrs, look ButtonLook, style ButtonStyle, focusRing Vec4, fn func()) {
	nextButtonAttrs = ButtonAttrs{}
	Container(Attrs(), func() {
		NextAccessRole("menu")
		NextAccessDisabled(attrs.Disabled)
		AssignAccess()
		type MenuState struct {
			menuSession
			btnId ContainerId
		}
		var state = Use[MenuState]("menu-state")
		var stashedTriggerKey KeyCode
		if state.open {
			if k := GetFrameInput().Key; k == KeyEnter || k == KeySpace {
				stashedTriggerKey = k
				GetFrameInput().Key = KeyCodeNone
			}
		}
		triggerClicked := ButtonStyled(label, attrs, look, style, focusRing)
		if stashedTriggerKey != KeyCodeNone {
			GetFrameInput().Key = stashedTriggerKey
		}
		if triggerClicked {
			state.open = !state.open
			if state.open {
				// Fresh query/selection each open. Keep wantsFilter sticky so a
				// menu that already opted in still has its filter field on the
				// first frame (no one-frame lag before typing works).
				state.resetSession()
			}
		}

		state.btnId = GetLastId()
		if attrs.Disabled {
			state.closeAll()
		}
		if !attrs.Disabled && !state.open && IdHasFocus(state.btnId) && GetFrameInput().Key == KeyDown {
			ShowFocusIndicator()
			state.open = true
			state.resetSession()
			state.selected = 0
			GetFrameInput().Key = KeyCodeNone
		}

		if state.open && menuStateForUI().pressed {
			menuStateForUI().pressed = false
			state.closeAll()
			FocusImmediateOn(state.btnId)
			if menuStateForUI().keyboard {
				ShowFocusIndicator()
			}
			menuStateForUI().keyboard = false
		}

		if !state.open {
			state.resetSession()
			// wantsFilter stays true once this MenuButton has ever filtered.
		}

		if state.open {
			Popup(func() {
				renderMenuPopup(
					"action-menu",
					&state.menuSession,
					CurrentColorScheme.Menu,
					CurrentColorScheme.TextInput,
					136, 600,
					state.btnId,
					false,
					func(selfSize Vec2) Vec2 {
						return placePopupRect(popupPlaceOpts{
							Anchor:   GetResolvedRectOf(state.btnId),
							SelfSize: selfSize,
							WinSize:  GetHost().WindowSize,
							Gap:      Vec2{0, 4},
							Margin:   4,
						})
					},
					func() {
						FocusImmediateOn(state.btnId)
						ShowFocusIndicator()
					},
					fn,
				)
			})
		}

		// do this after handling the open menu so that clicks inside the menu can still register!
		if !IdIsHovered(state.btnId) && !state.isAnyHovered() && GetFrameInput().Mouse.Has(MouseClick) { // click outside!
			state.closeAll()
		}
		if state.open && state.menuId != nil && FocusedId() != nil &&
			!IdHasFocus(state.btnId) && !state.anyHasFocusWithin() {
			state.closeAll()
		}
	})
}

type popupAxis uint8

const (
	popupAxisVertical popupAxis = iota
	popupAxisHorizontal
)

type popupPlaceOpts struct {
	Anchor       Rect
	SelfSize     Vec2
	WinSize      Vec2
	Gap          Vec2
	Margin       f32
	CrossAlign   f32
	Axis         popupAxis
	PreferBefore bool
	FlipCross    bool
}

func placeAlongAxis(anchorStart, anchorEnd, selfLen, winLen, gap, margin f32, preferBefore bool) f32 {
	afterPos := anchorEnd + gap
	beforePos := anchorStart - gap - selfLen
	fitsAfter := afterPos+selfLen <= winLen-margin
	fitsBefore := beforePos >= margin
	availAfter := (winLen - margin) - afterPos
	availBefore := (anchorStart - gap) - margin

	var pos f32
	if preferBefore {
		if fitsBefore || (!fitsAfter && availBefore >= availAfter) {
			pos = beforePos
		} else {
			pos = afterPos
		}
	} else {
		if fitsAfter || (!fitsBefore && availAfter >= availBefore) {
			pos = afterPos
		} else {
			pos = beforePos
		}
	}
	maxPos := max(margin, winLen-selfLen-margin)
	return max(margin, min(pos, maxPos))
}

// placePopupRect computes a viewport-clamped floating position for a popup
// relative to opts.Anchor, flipping to the opposite side when clipped.
func placePopupRect(opts popupPlaceOpts) Vec2 {
	mainAxis, crossAxis := 1, 0
	if opts.Axis == popupAxisHorizontal {
		mainAxis, crossAxis = 0, 1
	}

	var pos Vec2
	pos[mainAxis] = placeAlongAxis(
		opts.Anchor.Origin[mainAxis],
		opts.Anchor.Origin[mainAxis]+opts.Anchor.Size[mainAxis],
		opts.SelfSize[mainAxis],
		opts.WinSize[mainAxis],
		opts.Gap[mainAxis],
		opts.Margin,
		opts.PreferBefore,
	)

	if opts.FlipCross {
		pos[crossAxis] = placeAlongAxis(
			opts.Anchor.Origin[crossAxis],
			opts.Anchor.Origin[crossAxis]+opts.Anchor.Size[crossAxis],
			opts.SelfSize[crossAxis],
			opts.WinSize[crossAxis],
			opts.Gap[crossAxis],
			opts.Margin,
			false,
		)
	} else {
		raw := opts.Anchor.Origin[crossAxis] + (opts.Anchor.Size[crossAxis]-opts.SelfSize[crossAxis])*opts.CrossAlign
		maxPos := max(opts.Margin, opts.WinSize[crossAxis]-opts.SelfSize[crossAxis]-opts.Margin)
		pos[crossAxis] = max(opts.Margin, min(raw, maxPos))
	}
	return pos
}

// ContextMenuAttrs configures a right-click context menu.
type ContextMenuAttrs struct {
	Target   ContainerId // zero → CurrentId(); pass GetLastId() for a preceding widget
	Disabled bool
	MinWidth f32 // zero → 136 (matches MenuButton)
	MaxWidth f32 // zero → 600 (matches MenuButton)
}

// ContextMenu attaches a right-click context menu to the current container.
// Strictly child-free: never calls ModAttrs or adds child containers, so it
// composes before or after children and inside TableAttrs.OnRow.
// Use MenuItem, MenuSeparator, MenuFilterQuery, and ClosePopupPanel inside items.
func ContextMenu(items func()) {
	ContextMenuExt(ContextMenuAttrs{}, items)
}

// ContextMenuFor attaches a right-click context menu to target (typically
// GetLastId() immediately after Button or another leaf widget).
func ContextMenuFor(target ContainerId, items func()) {
	ContextMenuExt(ContextMenuAttrs{Target: target}, items)
}

// ContextMenuExt attaches a right-click context menu with explicit attributes
// using CurrentColorScheme.Menu.
func ContextMenuExt(attrs ContextMenuAttrs, items func()) {
	contextMenuImpl(attrs, CurrentColorScheme.Menu, CurrentColorScheme.TextInput, CurrentColorScheme.FocusRing, items)
}

// ContextMenuStyled attaches a right-click context menu with literal menu and
// focus-ring colors (never reads CurrentColorScheme).
func ContextMenuStyled(attrs ContextMenuAttrs, style MenuStyle, focusRing Vec4, items func()) {
	contextMenuImpl(attrs, style, menuFilterInputStyle(style, focusRing), focusRing, items)
}

type contextMenuCandidate struct {
	target    ContainerId
	depth     int // IdHoverDepth(target); -1 when opened via keyboard
	anchorPos Vec2
	attrs     ContextMenuAttrs
	style     MenuStyle
	input     TextInputStyle
	focusRing Vec4
	items     func()
}

type contextMenuState struct {
	session     menuSession
	owner       ContainerId
	anchorPos   Vec2
	attrs       ContextMenuAttrs
	style       MenuStyle
	input       TextInputStyle
	focusRing   Vec4
	items       func()
	openedFrame int64
	seenFrame   int64

	candFrame int64
	hasCand   bool
	cand      contextMenuCandidate

	stashed    bool
	stashedKey KeyCode
	stashedTxt string
}

func contextMenuStateForUI() *contextMenuState {
	return LocalState[contextMenuState]("widgets.contextmenu")
}

func contextMenuImpl(attrs ContextMenuAttrs, style MenuStyle, inputStyle TextInputStyle, focusRing Vec4, items func()) {
	if attrs.Disabled || items == nil {
		return
	}
	target := attrs.Target
	if target == nil {
		target = CurrentId()
	}
	if target == nil {
		return
	}
	MarkSecondaryTarget(target)

	st := contextMenuStateForUI()
	frame := GetFrameNumber()

	// Refresh live closure/styling while this target owns the open menu so
	// closures over live data (e.g. Table rows) always stay up to date.
	if st.session.open && st.owner == target {
		st.attrs = attrs
		st.style = style
		st.input = inputStyle
		st.focusRing = focusRing
		st.items = items
		st.seenFrame = frame
	}

	fi := GetFrameInput()
	in := GetInputState()

	var triggered bool
	var depth int
	var anchorPos Vec2

	if fi.Mouse.Has(MouseClick) && in.MouseButton == MouseSecondary && !in.MouseFromTouch {
		if d := IdHoverDepth(target); d >= 0 {
			triggered = true
			depth = d
			anchorPos = in.MousePoint
		}
	} else if fi.Key == KeyF10 && in.Modifiers == ModShift && IdHasFocus(target) {
		triggered = true
		depth = -1
		r := GetScreenRectOf(target)
		anchorPos = Vec2{r.Origin[0], r.Origin[1] + r.Size[1]}
		fi.Key = KeyCodeNone
	}

	if !triggered {
		return
	}
	if st.candFrame != frame {
		st.candFrame = frame
		st.hasCand = false
	}
	// Smaller hover depth = deeper/innermost hovered container wins regardless
	// of parent/child call order.
	if !st.hasCand || (depth >= 0 && (st.cand.depth < 0 || depth < st.cand.depth)) {
		st.hasCand = true
		st.cand = contextMenuCandidate{
			target:    target,
			depth:     depth,
			anchorPos: anchorPos,
			attrs:     attrs,
			style:     style,
			input:     inputStyle,
			focusRing: focusRing,
			items:     items,
		}
	}
}

// contextMenuFrameStart stashes keyboard input while a ContextMenu is open so
// underlying TextInput/Table/Modal widgets do not receive keys or lose focus
// (preserving TextInput selection and scroll).
func contextMenuFrameStart() {
	st := contextMenuStateForUI()
	st.stashed = false
	st.stashedKey = KeyCodeNone
	st.stashedTxt = ""
	if !st.session.open {
		return
	}
	fi := GetFrameInput()
	if fi.Key != KeyCodeNone || fi.Text != "" {
		st.stashed = true
		st.stashedKey = fi.Key
		st.stashedTxt = fi.Text
		fi.Key = KeyCodeNone
		fi.Text = ""
	}
}

func contextMenuFrameCleanup() {
	st := contextMenuStateForUI()
	st.stashed = false
	st.stashedKey = KeyCodeNone
	st.stashedTxt = ""
}

func contextMenuFrame() {
	st := contextMenuStateForUI()
	frame := GetFrameNumber()

	// Restore stashed keyboard input for the overlay phase (after frameFn and
	// normal ui.popups such as Modal have already run). Request the standard
	// one-frame follow-up because contextMenuFrameStart cleared FrameInput
	// before core's hadInput check ran.
	if st.stashed {
		fi := GetFrameInput()
		if fi.Key == KeyCodeNone {
			fi.Key = st.stashedKey
		}
		if fi.Text == "" {
			fi.Text = st.stashedTxt
		}
		st.stashed = false
		st.stashedKey = KeyCodeNone
		st.stashedTxt = ""
		RequestNextFrame()
	}

	// Open (or replace) when a right-click / Shift+F10 candidate won this frame.
	if st.hasCand && st.candFrame == frame {
		c := st.cand
		st.hasCand = false
		st.owner = c.target
		st.anchorPos = c.anchorPos
		st.attrs = c.attrs
		st.style = c.style
		st.input = c.input
		st.focusRing = c.focusRing
		st.items = c.items
		st.session.open = true
		st.session.wantsFilter = false
		st.session.menuId = nil
		st.session.resetSession()
		st.openedFrame = frame
		st.seenFrame = frame
		menuStateForUI().pressed = false
		menuStateForUI().keyboard = false
	}

	if !st.session.open {
		return
	}

	// Close entire cascade immediately when a submenu leaf item activated last frame.
	if menuStateForUI().pressed {
		menuStateForUI().pressed = false
		menuStateForUI().keyboard = false
		st.session.closeAll()
		RequestNextFrame()
		return
	}

	// Auto-close if anchor unmounted/scrolled out or disabled.
	if st.seenFrame != frame {
		st.session.closeAll()
		return
	}

	// Tab dismisses the context menu without shifting focus away from the
	// underlying widget (e.g. TextInput).
	if GetFrameInput().Key == KeyTab {
		st.session.closeAll()
		GetFrameInput().Key = KeyCodeNone
		RequestNextFrame()
		return
	}

	// Outside click on any frame after opening dismisses the context menu.
	if frame > st.openedFrame && st.session.menuId != nil &&
		!st.session.isAnyHovered() && GetFrameInput().Mouse.Has(MouseClick) {
		st.session.closeAll()
		RequestNextFrame()
		return
	}

	minW := st.attrs.MinWidth
	if minW <= 0 {
		minW = 136
	}
	maxW := st.attrs.MaxWidth
	if maxW <= 0 {
		maxW = 600
	}

	Popup(func() {
		type contextMenuPopupKey struct{ owner ContainerId }
		renderMenuPopup(
			contextMenuPopupKey{owner: st.owner},
			&st.session,
			st.style,
			st.input,
			minW, maxW,
			nil,
			false,
			func(selfSize Vec2) Vec2 {
				return placePopupRect(popupPlaceOpts{
					Anchor:    Rect{Origin: st.anchorPos},
					SelfSize:  selfSize,
					WinSize:   GetHost().WindowSize,
					Margin:    4,
					FlipCross: true,
				})
			},
			nil,
			st.items,
		)
		if menuStateForUI().pressed {
			menuStateForUI().pressed = false
			menuStateForUI().keyboard = false
			st.session.closeAll()
			RequestNextFrame()
		} else if !st.session.open {
			st.session.resetSession()
			RequestNextFrame()
		}
	})
}

// MenuSeparator draws a thin horizontal divider between menu items.
func MenuSeparator() { MenuSeparatorStyled(CurrentColorScheme.Menu.Separator) }

// MenuSeparatorStyled draws a separator with a literal color.
func MenuSeparatorStyled(color Vec4) {
	Container(Attrs(Expand, Pad2(4, 6)), func() {
		Element(Attrs(BackgroundVec(color), MinSize(1, 1), Expand))
	})
}

// MenuItemKind selects the leading indicator semantics of a MenuItem.
type MenuItemKind uint8

const (
	MenuItemNormal MenuItemKind = iota
	MenuItemCheck
	MenuItemRadio
)

// MenuItemAttrs configures MenuItemWith and MenuItemWithStyled.
type MenuItemAttrs struct {
	Icon     IconGlyph
	Disabled bool
	Accent   Vec4
	Shortcut string
	Kind     MenuItemKind
	Checked  bool
}

// MenuItem renders a clickable menu row with an optional leading icon (pass
// NoIcon for none) and returns true on the frame it is chosen.
func MenuItem(icon IconGlyph, label string) bool {
	return MenuItemWith(label, MenuItemAttrs{Icon: icon})
}

// MenuItemExt is MenuItem configured by ButtonAttrs (icon, disabled state,
// accent). Interaction uses ProcessButtonEvents — same building block as
// custom buttons and ButtonExt, with menu-row chrome instead of the
// elevated face.
//
// Each MenuItem takes part in keyboard selection while the parent menu is
// open: the selected row is highlighted, and Enter or Space activates it
// (unless IME composition is active on the filter field). Menu rows are
// not tab stops — arrows move the selection; Tab dismisses the menu.
func MenuItemExt(label string, attrs ButtonAttrs) bool {
	return MenuItemWith(label, MenuItemAttrs{
		Icon:     attrs.Icon,
		Disabled: attrs.Disabled,
		Accent:   attrs.Accent,
	})
}

// MenuItemStyled supplies literal item states. Accent and Type are ignored.
func MenuItemStyled(label string, attrs ButtonAttrs, style MenuStyle) bool {
	return MenuItemWithStyled(label, MenuItemAttrs{
		Icon:     attrs.Icon,
		Disabled: attrs.Disabled,
		Accent:   attrs.Accent,
	}, style)
}

// MenuItemWith renders a menu item configured by MenuItemAttrs (check/radio
// indicator, icon, disabled state, accent, and right-aligned shortcut hint).
func MenuItemWith(label string, attrs MenuItemAttrs) bool {
	return MenuItemWithStyled(label, attrs, menuStyleWithAccent(CurrentColorScheme.Menu, attrs.Accent))
}

// MenuCheckItem renders a checkable menu item with a leading check mark when
// checked and returns true on the frame it is chosen.
func MenuCheckItem(label string, checked bool) bool {
	return MenuItemWith(label, MenuItemAttrs{Kind: MenuItemCheck, Checked: checked})
}

// MenuRadioItem renders a radio menu item with a leading dot when checked and
// returns true on the frame it is chosen.
func MenuRadioItem(label string, checked bool) bool {
	return MenuItemWith(label, MenuItemAttrs{Kind: MenuItemRadio, Checked: checked})
}

func menuStyleWithAccent(style MenuStyle, accent Vec4) MenuStyle {
	if accent != (Vec4{}) {
		hoverText := style.Normal.Text
		if hoverText[3] == 0 {
			hoverText = style.Surface.Text
		}
		style.Hovered.Background = Vec4{accent[0], accent[1], accent[2], 0.20 * accent[3]}
		style.Hovered.Text = hoverText
		style.Pressed.Background = accent
		if accent[3] >= 0.6 {
			style.Pressed.Text = ContrastingTextColor(accent)
		} else {
			style.Pressed.Text = hoverText
		}
	}
	return style
}

func drawMenuLeadingSlot(hasLeading bool, kind MenuItemKind, checked bool, icon IconGlyph, fontSize f32, textColor Vec4) {
	if !hasLeading && icon.Rune == 0 && kind == MenuItemNormal {
		return
	}
	if kind != MenuItemNormal {
		slotW := max(fontSize, comfort(14))
		Container(Attrs(FixSize(slotW, fontSize), Center), func() {
			switch {
			case kind == MenuItemCheck && checked:
				Icon(IcoCheck, FontSize(fontSize*0.92), TextColorVec(textColor))
			case kind == MenuItemRadio && checked:
				dot := fontSize * 0.45
				Element(Attrs(FixSize(dot, dot), Corners(dot/2), BackgroundVec(textColor)))
			}
		})
		if icon.Rune != 0 {
			Container(Attrs(FixSize(fontSize, fontSize), Center), func() {
				Icon(icon, FontSize(fontSize), TextColorVec(textColor))
			})
		}
		return
	}
	Container(Attrs(FixSize(fontSize, fontSize), Center), func() {
		if icon.Rune != 0 {
			Icon(icon, FontSize(fontSize), TextColorVec(textColor))
		}
	})
}

// MenuItemWithStyled renders a menu item using literal MenuStyle colors.
// Accent is ignored.
func MenuItemWithStyled(label string, attrs MenuItemAttrs, style MenuStyle) bool {
	var action bool
	var keyboardAction bool

	// Keyboard selection index (stable order of MenuItem / SubMenu calls this frame).
	f := menuStateForUI().filter
	itemIdx := -1
	kbSelected := false
	if f != nil && f.itemCount != nil {
		itemIdx = *f.itemCount
		*f.itemCount++
		if f.disabledItems != nil {
			*f.disabledItems = append(*f.disabledItems, attrs.Disabled)
		}
		if f.nextHasLeading != nil && (attrs.Icon.Rune != 0 || attrs.Kind != MenuItemNormal) {
			*f.nextHasLeading = true
		}
		if !attrs.Disabled && f.selected != nil && *f.selected == itemIdx {
			kbSelected = true
		}
		// Enter/Space activate the keyboard-selected row on the leaf menu.
		// While the filter strip is visible, Space inserts into the filter.
		if kbSelected && !f.hasSub && !f.composing {
			switch GetFrameInput().Key {
			case KeyEnter:
				action = true
				keyboardAction = true
				GetFrameInput().Key = KeyCodeNone
			case KeySpace:
				if !f.filterActive {
					action = true
					keyboardAction = true
					GetFrameInput().Key = KeyCodeNone
				}
			}
		}
	}

	wlook := activeWidgetLook()
	itemR := comfort(wlook.MenuItemCorners)
	fontSize := comfort(12)
	padV := comfort(5 * wlook.PadScale)
	padH := comfort(9 * wlook.PadScale)
	gap := comfort(9 * wlook.PadScale)
	hasLeading := f != nil && f.hasLeading
	Container(Attrs(Row, Expand, CrossAlign(AlignMiddle), Corners(itemR), BackgroundVec(style.Normal.Background), Pad2(padV, padH), Gap(gap)), func() {
		st := ProcessButtonEvents(attrs.Disabled)
		NextAccessRole("menuitem")
		NextAccessDisabled(attrs.Disabled)
		if attrs.Kind != MenuItemNormal {
			NextAccessChecked(attrs.Checked)
		}
		NextAccessLabelDefault(label)
		if attrs.Shortcut != "" {
			NextAccessDescriptionDefault(attrs.Shortcut)
		}
		AssignAccess()
		// Rows are arrow-activated, not tab stops.
		ModAttrs(func(a *AttrSet) { a.Focusable = false })
		if kbSelected && f != nil && f.scrollToSelected != nil && *f.scrollToSelected {
			ScrollIntoView(CurrentId())
			*f.scrollToSelected = false
		}
		if st.Hovered && f != nil && f.hoveredItemRow != nil {
			*f.hoveredItemRow = CurrentId()
		}
		if st.Clicked {
			action = true
			keyboardAction = st.FocusVisible
		}

		paint := style.Normal
		highlighted := false
		switch {
		case attrs.Disabled:
			paint = style.Disabled
		case st.Active:
			paint = style.Pressed
			highlighted = true
		case st.Hovered || kbSelected:
			paint = style.Hovered
			highlighted = true
		}
		ModAttrs(BackgroundVec(paint.Background))
		textColor := paint.Text

		drawMenuLeadingSlot(hasLeading, attrs.Kind, attrs.Checked, attrs.Icon, fontSize, textColor)
		Label(label, FontSize(fontSize), FontWeight(WeightMedium), TextColorVec(textColor))
		if attrs.Shortcut != "" {
			shortcutColor := textColor
			switch {
			case attrs.Disabled:
				// already muted disabled text color
			case highlighted:
				shortcutColor[3] *= 0.72
			default:
				shortcutColor[3] *= 0.62
			}
			Filler(1)
			Spacer(comfort(18))
			Label(attrs.Shortcut, FontSize(fontSize*0.92), TextColorVec(shortcutColor))
		}
	})
	if attrs.Disabled {
		action = false
	}
	if action {
		menuStateForUI().pressed = true
		menuStateForUI().keyboard = keyboardAction
		RequestNextFrame()
	}
	return action
}

// SubMenuAttrs configures SubMenuExt and SubMenuStyled.
type SubMenuAttrs struct {
	Icon     IconGlyph
	Disabled bool
	Accent   Vec4
}

// SubMenu renders a cascading submenu row inside a MenuButton or ContextMenu.
// Hovering (after SubMenuHoverDelay), clicking, or pressing Right/Enter/Space
// opens a child menu popup built by items.
func SubMenu(label string, items func()) {
	SubMenuExt(label, SubMenuAttrs{}, items)
}

// SubMenuExt renders a SubMenu with optional icon, disabled state, and accent.
func SubMenuExt(label string, attrs SubMenuAttrs, items func()) {
	style := menuStyleWithAccent(CurrentColorScheme.Menu, attrs.Accent)
	subMenuImpl(label, attrs, style, CurrentColorScheme.TextInput, items)
}

// SubMenuStyled renders a SubMenu using literal MenuStyle colors. Accent is ignored.
func SubMenuStyled(label string, attrs SubMenuAttrs, style MenuStyle, items func()) {
	subMenuImpl(label, attrs, style, menuFilterInputStyle(style, Vec4{}), items)
}

func subMenuImpl(label string, attrs SubMenuAttrs, style MenuStyle, inputStyle TextInputStyle, items func()) {
	f := menuStateForUI().filter
	itemIdx := -1
	kbSelected := false
	if f != nil && f.itemCount != nil {
		itemIdx = *f.itemCount
		*f.itemCount++
		if f.disabledItems != nil {
			*f.disabledItems = append(*f.disabledItems, attrs.Disabled)
		}
		if f.nextHasLeading != nil && attrs.Icon.Rune != 0 {
			*f.nextHasLeading = true
		}
		if !attrs.Disabled && f.selected != nil && *f.selected == itemIdx {
			kbSelected = true
		}
	}

	wlook := activeWidgetLook()
	itemR := comfort(wlook.MenuItemCorners)
	fontSize := comfort(12)
	padV := comfort(5 * wlook.PadScale)
	padH := comfort(9 * wlook.PadScale)
	gap := comfort(9 * wlook.PadScale)
	hasLeading := f != nil && f.hasLeading

	Container(Attrs(Row, Expand, CrossAlign(AlignMiddle), Corners(itemR), BackgroundVec(style.Normal.Background), Pad2(padV, padH), Gap(gap)), func() {
		rowId := CurrentId()
		st := ProcessButtonEvents(attrs.Disabled)
		NextAccessRole("menuitem")
		NextAccessDisabled(attrs.Disabled)
		NextAccessLabelDefault(label)
		AssignAccess()
		ModAttrs(func(a *AttrSet) { a.Focusable = false })
		if kbSelected && f != nil && f.scrollToSelected != nil && *f.scrollToSelected {
			ScrollIntoView(CurrentId())
			*f.scrollToSelected = false
		}

		var sess *menuSession
		if f != nil {
			sess = f.session
		}
		isActiveSub := sess != nil && sess.hasOpenSubMenu() && sess.activeSubKey == rowId
		if isActiveSub {
			if attrs.Disabled {
				sess.subMenu.closeAll()
				sess.activeSubKey = nil
				isActiveSub = false
			} else {
				sess.subSeenFrame = GetFrameNumber()
				sess.subItems = items
				sess.subStyle = style
				sess.subInput = inputStyle
			}
		}

		if !attrs.Disabled && sess != nil && items != nil {
			minW, maxW := f.minW, f.maxW
			if st.Hovered && f.hoveredSubRow != nil {
				*f.hoveredSubRow = rowId
			}
			// Keyboard open on leaf level.
			if kbSelected && !f.hasSub && !f.composing {
				switch GetFrameInput().Key {
				case KeyRight, KeyEnter:
					sess.openSubMenu(rowId, style, inputStyle, minW, maxW, items, 0)
					isActiveSub = true
					GetFrameInput().Key = KeyCodeNone
					RequestNextFrame()
				case KeySpace:
					if !f.filterActive {
						sess.openSubMenu(rowId, style, inputStyle, minW, maxW, items, 0)
						isActiveSub = true
						GetFrameInput().Key = KeyCodeNone
						RequestNextFrame()
					}
				}
			}
			// Pointer click opens or switches immediately.
			if st.Clicked {
				sess.openSubMenu(rowId, style, inputStyle, minW, maxW, items, -1)
				isActiveSub = true
				RequestNextFrame()
			}
			// Hover intent / diagonal switch grace timer.
			if st.Hovered && !isActiveSub {
				delay := SubMenuHoverDelay
				if sess.hasOpenSubMenu() {
					delay = SubMenuCloseDelay
				}
				now := FrameTime()
				if sess.hoverSubKey != rowId {
					sess.hoverSubKey = rowId
					sess.hoverSubSince = now
					if delay <= 0 {
						sess.openSubMenu(rowId, style, inputStyle, minW, maxW, items, -1)
						isActiveSub = true
						RequestNextFrame()
					} else {
						RequestNextFrameAfter(delay)
					}
				} else {
					rem := delay - now.Sub(sess.hoverSubSince)
					if rem <= 0 {
						sess.openSubMenu(rowId, style, inputStyle, minW, maxW, items, -1)
						isActiveSub = true
						RequestNextFrame()
					} else {
						RequestNextFrameAfter(rem)
					}
				}
			}
		}

		paint := style.Normal
		highlighted := false
		switch {
		case attrs.Disabled:
			paint = style.Disabled
		case st.Active:
			paint = style.Pressed
			highlighted = true
		case st.Hovered || kbSelected || isActiveSub:
			paint = style.Hovered
			highlighted = true
		}
		ModAttrs(BackgroundVec(paint.Background))
		textColor := paint.Text

		drawMenuLeadingSlot(hasLeading, MenuItemNormal, false, attrs.Icon, fontSize, textColor)
		Label(label, FontSize(fontSize), FontWeight(WeightMedium), TextColorVec(textColor))
		Filler(1)
		Spacer(comfort(12))
		chevronColor := textColor
		if !attrs.Disabled && !highlighted {
			chevronColor[3] *= 0.65
		}
		Icon(IcoChevronRight, FontSize(fontSize*0.92), TextColorVec(chevronColor))
	})
}

// PopupPanel shows a floating panel, built by fn and styled by a, anchored to
// anchorId while *toggle is true. It closes (setting *toggle to false) when the
// user clicks outside it or presses Escape (unless fn already consumed the
// key). anchorId is typically the ContainerId of the control that toggles it.
func PopupPanel(toggle *bool, anchorId ContainerId, a AttrSet, fn func()) {
	PopupPanelStyled(toggle, anchorId, a, CurrentColorScheme.Menu.Surface, fn)
}

// PopupPanelStyled supplies literal popup surface colors; fn owns its child styling.
func PopupPanelStyled(toggle *bool, anchorId ContainerId, a AttrSet, style SurfaceColors, fn func()) {
	if *toggle {
		var selfId ContainerId
		Popup(func() {
			prevTrigger := menuStateForUI().trigger
			menuStateForUI().trigger = toggle
			defer func() {
				menuStateForUI().trigger = prevTrigger
			}()

			base := a
			if base.Corners == (Vec4{}) {
				base = AttrsWith(base, Corners(comfort(activeWidgetLook().MenuCorners)))
			}
			panelAttrs := AttrsWith(base, BackgroundVec(style.Background), AmendTextStyle(TextColorVec(style.Text)), _popupShadow, Clip, NoAnimate, TabAfter(anchorId))
			if style.Border[3] > 0 {
				panelAttrs = AttrsWith(panelAttrs, BorderWidth(1), BorderColorVec(style.Border))
			}
			Container(panelAttrs, func() {
				ModAttrs(FloatVec(placePopupRect(popupPlaceOpts{
					Anchor:   GetResolvedRectOf(anchorId),
					SelfSize: GetResolvedSize(),
					WinSize:  GetHost().WindowSize,
					Gap:      Vec2{0, 4},
					Margin:   4,
				})))
				selfId = CurrentId()
				fn()
			})

			// After fn so inner content can consume Escape (e.g. a nested
			// field). Same idea as Modal.
			if GetFrameInput().Key == KeyEscape {
				*toggle = false
				FocusImmediateOn(anchorId)
				ShowFocusIndicator()
				GetFrameInput().Key = KeyCodeNone
			}

			// do this after handling the open menu so that clicks inside the
			// menu can still register, but inside the popup call so that the
			// selfid has been set

			if !IdIsHovered(anchorId) && !IdIsHovered(selfId) && GetFrameInput().Mouse.Has(MouseClick) { // click outside!
				*toggle = false
			}
			if *toggle && selfId != nil && FocusedId() != nil &&
				!IdHasFocus(anchorId) && !IdHasFocusWithin(selfId) {
				*toggle = false
			}
		})

	}
}

type menuState struct {
	pressed, keyboard bool
	trigger           *bool
	filter            *menuFilterSession
}

func menuStateForUI() *menuState { return LocalState[menuState]("widgets.menu") }
