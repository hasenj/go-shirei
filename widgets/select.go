package widgets

import . "go.hasen.dev/shirei"

// SelectOption describes one selectable item in a Select dropdown.
type SelectOption[T comparable] struct {
	Value    T
	Label    string
	Icon     IconGlyph // optional leading icon on row (and trigger when selected)
	Disabled bool
}

// SelectAttrs configures SelectExt and SelectStyled.
type SelectAttrs struct {
	Placeholder string     // shown in Placeholder color when no option matches *selected
	Disabled    bool       // disables interaction and closes any open popup
	Filterable  bool       // opts popup into MenuFilterQuery typeahead search
	FilterHint  string     // optional placeholder inside filter box when visible
	Expand      bool       // stretch trigger to parent cross-axis / available width
	Width       f32        // >0 fixes trigger width; 0 sizes to content (>= MinWidth)
	MinWidth    f32        // logical px floor for trigger & popup; zero → 120
	MaxWidth    f32        // popup/trigger max width; zero → 600 for popup
	ButtonType  ButtonType // ButtonDefault (elevated) or ButtonSubtle / ButtonGhost
	Accent      Vec4       // optional highlight accent override for popup selection
	Look        ButtonLook // zero → DefaultButtonLook()
}

// SelectStyle supplies literal trigger, popup menu, placeholder, and focus colors.
type SelectStyle struct {
	Trigger     ButtonStyle
	Menu        MenuStyle
	Placeholder Vec4
	FocusRing   Vec4
}

// SelectStyleForScheme resolves Select paint from an explicit ColorScheme.
func SelectStyleForScheme(s ColorScheme) SelectStyle {
	placeholder := s.MutedText
	if placeholder == (Vec4{}) {
		placeholder = s.TextInput.Placeholder
	}
	return SelectStyle{
		Trigger:     s.Buttons.Default,
		Menu:        s.Menu,
		Placeholder: placeholder,
		FocusRing:   s.FocusRing,
	}
}

type selectState struct {
	menuSession
	triggerId       ContainerId
	openedFrame     int64
	prevFilterQuery string
	pendingChanged  bool
}

// Select renders a dropdown selector bound to *selected and returns true on the
// frame the selected value changes.
func Select[T comparable](selected *T, options []SelectOption[T]) bool {
	return SelectExt(selected, options, SelectAttrs{})
}

// SelectExt renders a dropdown selector with explicit attributes resolved
// against CurrentColorScheme.
func SelectExt[T comparable](selected *T, options []SelectOption[T], attrs SelectAttrs) bool {
	style := SelectStyleForScheme(CurrentColorScheme)
	if attrs.ButtonType != ButtonDefault {
		style.Trigger = resolveButtonStyle(ButtonAttrs{Type: attrs.ButtonType})
	}
	if attrs.Accent != (Vec4{}) {
		style.Menu = menuStyleWithAccent(style.Menu, attrs.Accent)
	}
	look := attrs.Look
	if look == (ButtonLook{}) {
		look = DefaultButtonLook()
	}
	if attrs.ButtonType == ButtonGhost || attrs.ButtonType == ButtonSubtle {
		look.PushDown = 0
	}
	attrs.Look = look
	return SelectStyled(selected, options, attrs, style)
}

// SelectStyled renders a dropdown selector using only literal supplied colors.
// ButtonType and Accent in attrs are scheme-resolution hints and are ignored.
func SelectStyled[T comparable](selected *T, options []SelectOption[T], attrs SelectAttrs, style SelectStyle) bool {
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
	padh := textSize * 0.9 * padScale
	gap := max(f32(4), textSize*0.42*padScale)
	br := textSize * wlook.ButtonCornerScale
	outerR := br
	if pushDown > 0 {
		outerR = br + min(f32(1), pushDown)
	}
	weight := wlook.ButtonWeight

	minW := attrs.MinWidth
	if minW <= 0 {
		minW = 120
	}
	maxW := attrs.MaxWidth
	if maxW <= 0 {
		maxW = 600
	}

	matchedIdx := -1
	var matchedOpt SelectOption[T]
	if selected != nil {
		for i := range options {
			if options[i].Value == *selected {
				matchedIdx = i
				matchedOpt = options[i]
				break
			}
		}
	}
	matched := matchedIdx >= 0

	parentRow := GetAttrs().Row
	outer := Attrs()
	if attrs.Width > 0 {
		outer = AttrsWith(outer, FixWidth(attrs.Width))
	} else {
		outer = AttrsWith(outer, MinWidth(minW))
		if attrs.MaxWidth > 0 {
			outer = AttrsWith(outer, MaxWidth(attrs.MaxWidth))
		}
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
		state := Use[selectState]("select-state")
		state.triggerId = CurrentId()

		if state.pendingChanged {
			changed = true
			state.pendingChanged = false
		}

		openPopup := func(fromKeyboard bool) {
			state.open = true
			state.openedFrame = GetFrameNumber()
			state.resetSession()
			state.wantsFilter = attrs.Filterable
			state.selectFirstOnFilter = true
			state.filterPlaceholder = attrs.FilterHint
			state.hasLeading = true
			state.prevFilterQuery = ""
			if matched && !matchedOpt.Disabled {
				state.selected = matchedIdx
				state.scrollToSelected = true
			} else if fromKeyboard && len(options) > 0 {
				state.selected = 0
				state.scrollToSelected = true
			} else if matched {
				state.selected = matchedIdx
				state.scrollToSelected = true
			}
			RequestNextFrame()
		}

		if attrs.Disabled {
			state.closeAll()
		}

		// Clean Tab / Shift+Tab exit while open, even if menu-filter holds focus.
		if state.open && GetFrameInput().Key == KeyTab {
			state.closeAll()
			TabFrom(state.triggerId)
			GetFrameInput().Key = KeyCodeNone
			RequestNextFrame()
		}

		// Open closed trigger via keyboard BEFORE ProcessButtonEvents so
		// ProcessButtonEvents never latches kp.key across open/select frames
		// (avoiding ghost-reopen on Enter/Space release).
		if !attrs.Disabled && !state.open && HasFocus() {
			fi := GetFrameInput()
			switch fi.Key {
			case KeyDown, KeyUp, KeyEnter, KeySpace:
				ShowFocusIndicator()
				if fi.Key == KeySpace {
					fi.Text = ""
				}
				fi.Key = KeyCodeNone
				openPopup(true)
			}
		}

		// While open, stash Enter/Space around ProcessButtonEvents so trigger
		// button key-latching never consumes or re-triggers popup selection keys.
		var stashedKey KeyCode
		if state.open {
			if k := GetFrameInput().Key; k == KeyEnter || k == KeySpace {
				stashedKey = k
				GetFrameInput().Key = KeyCodeNone
			}
		}
		st := ProcessButtonEvents(attrs.Disabled)
		if stashedKey != KeyCodeNone {
			GetFrameInput().Key = stashedKey
		}

		if st.Clicked {
			if state.open {
				state.closeAll()
			} else {
				openPopup(st.FocusVisible)
			}
		}

		NextAccessRole("combobox")
		NextAccessDisabled(attrs.Disabled)
		NextAccessChecked(state.open)
		if matched {
			NextAccessValue(matchedOpt.Label)
		}
		AssignAccessDefault()

		paint := style.Trigger.Normal
		switch {
		case st.Disabled:
			paint = style.Trigger.Disabled
		case st.Active:
			paint = style.Trigger.Pressed
		case st.Hovered || state.open:
			paint = style.Trigger.Hovered
		}
		borderWidth := f32(1)
		if st.FocusVisible && !st.Disabled {
			borderWidth = 0
		}
		shadowPadding := Vec4{}
		if st.Active {
			ModAttrs(func(a *AttrSet) {
				a.Padding[PAD_TOP] = pushDown
			})
		} else {
			shadowPadding[PAD_BOTTOM] = pushDown
		}

		Container(Attrs(Expand, BackgroundVec(paint.Elevation), PadVec(shadowPadding), Corners(outerR)), func() {
			face := Attrs(Row, Expand, CrossMid, Corners(br), Pad2(padv, padh), Gap(gap),
				BackgroundVec(paint.Background), GradVec(paint.Gradient),
				BorderColorVec(paint.Border), BorderWidth(borderWidth))
			applyPressedInsetShadow(&face, style.Trigger, paint, pushDown, st.Active, st.Disabled)
			Container(face, func() {
				if matched && matchedOpt.Icon.Rune != 0 {
					Icon(matchedOpt.Icon, FontSize(textSize), TextColorVec(paint.Text))
				}
				Container(Attrs(Row, Grow(1), Clip, CrossMid, MinHeight(textSize)), func() {
					if matched {
						Label(matchedOpt.Label, FontSize(textSize), FontWeight(weight), TextColorVec(paint.Text))
					} else if attrs.Placeholder != "" {
						placeholderColor := style.Placeholder
						if st.Disabled || placeholderColor[3] == 0 {
							placeholderColor = paint.Text
						}
						Label(attrs.Placeholder, FontSize(textSize), FontWeight(weight), TextColorVec(placeholderColor))
					}
				})
				chevron := IcoChevronDown
				if state.open {
					chevron = IcoChevronUp
				}
				chevronColor := paint.Text
				if !st.Disabled {
					chevronColor[3] *= 0.75
				}
				Icon(chevron, FontSize(textSize*0.92), TextColorVec(chevronColor))
				if st.FocusVisible && !st.Disabled {
					widgetFocusBorderOnFill(GetResolvedSize(), br, style.FocusRing, paint.Background)
				}
			})
		})

		if !state.open {
			state.resetSession()
		}

		if state.open {
			triggerId := state.triggerId
			popupMinW := max(minW, GetResolvedRectOf(triggerId).Size[0])
			popupMaxW := max(popupMinW, maxW)
			inputStyle := menuFilterInputStyle(style.Menu, style.FocusRing)
			Popup(func() {
				type selectPopupKey struct{ trigger ContainerId }
				renderMenuPopup(
					selectPopupKey{trigger: triggerId},
					&state.menuSession,
					style.Menu,
					inputStyle,
					popupMinW, popupMaxW,
					nil,
					false,
					func(selfSize Vec2) Vec2 {
						return placePopupRect(popupPlaceOpts{
							Anchor:   GetResolvedRectOf(triggerId),
							SelfSize: selfSize,
							WinSize:  GetHost().WindowSize,
							Gap:      Vec2{0, 4},
							Margin:   4,
						})
					},
					func() {
						FocusImmediateOn(triggerId)
						ShowFocusIndicator()
						RequestStabilize()
					},
					func() {
						visible := 0
						for i := range options {
							opt := options[i]
							if attrs.Filterable && !MenuFilterMatches(opt.Label) {
								continue
							}
							visible++
							isSel := selected != nil && opt.Value == *selected
							if MenuItemWithStyled(opt.Label, MenuItemAttrs{
								Kind:     MenuItemCheck,
								Checked:  isSel,
								Icon:     opt.Icon,
								Disabled: opt.Disabled,
							}, style.Menu) {
								if selected != nil && *selected != opt.Value {
									*selected = opt.Value
									state.pendingChanged = true
								}
								fromKb := menuStateForUI().keyboard
								menuStateForUI().pressed = false
								menuStateForUI().keyboard = false
								state.closeAll()
								FocusImmediateOn(triggerId)
								if fromKb {
									ShowFocusIndicator()
								}
								RequestStabilize()
							}
						}
						if visible == 0 {
							msg := "No matches"
							if len(options) == 0 {
								msg = "No options"
							}
							Container(Attrs(Row, Expand, Pad2(comfort(6), comfort(9))), func() {
								Label(msg, FontSize(comfort(12)), TextColorVec(style.Menu.Disabled.Text))
							})
						}
					},
				)
				// When Escape (or Backspace) clears an active filter query,
				// restore keyboard highlight and scroll position to *selected.
				if state.open && state.prevFilterQuery != "" && state.filterQuery == "" {
					if matched && !matchedOpt.Disabled {
						state.selected = matchedIdx
						state.scrollToSelected = true
					} else if len(options) > 0 {
						state.selected = 0
						state.scrollToSelected = true
					}
					RequestStabilize()
				}
				state.prevFilterQuery = state.filterQuery
			})
		}

		// Dismiss on outside click or focus leaving trigger + popup.
		if state.open && !IdIsHovered(state.triggerId) && !state.isAnyHovered() && GetFrameInput().Mouse.Has(MouseClick) {
			state.closeAll()
		}
		if state.open && state.menuId != nil && FocusedId() != nil &&
			!IdHasFocus(state.triggerId) && !state.anyHasFocusWithin() {
			state.closeAll()
		}
	})
	return changed
}
