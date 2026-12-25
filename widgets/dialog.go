package widgets

import (
	"slices"

	. "go.hasen.dev/shirei"
)

// DialogDefaultButton controls which footer button receives initial focus when
// a ConfirmDialog opens (unless custom Content calls AutoFocus first).
type DialogDefaultButton uint8

const (
	DialogDefaultAuto    DialogDefaultButton = iota // Confirm normally; Cancel when Tone == ToneDanger
	DialogDefaultConfirm                            // focus Confirm on open
	DialogDefaultCancel                             // focus Cancel on open
)

// DialogAttrs configures ConfirmDialogExt/Styled and AlertDialogExt/Styled.
type DialogAttrs struct {
	Width         f32                 // card width in logical px; zero → 400
	Tone          ToneRole            // ToneNeutral, ToneAccent, ToneSuccess, ToneWarning, ToneDanger
	Icon          IconGlyph           // optional override; zero picks default icon for Tone unless HideIcon
	HideIcon      bool                // suppress automatic tone badge icon
	ConfirmLabel  string              // zero → "Confirm" (ConfirmDialog) / "OK" (AlertDialog)
	CancelLabel   string              // zero → "Cancel" (ConfirmDialog only)
	Content       func()              // optional custom body UI below message
	DefaultButton DialogDefaultButton // initial focus target
	NoDismiss     bool                // disable Escape & scrim-click dismissal
}

// DialogStyle supplies literal modal, tone badge, button, and focus-ring paint.
type DialogStyle struct {
	Modal     ModalStyle
	Tone      ToneColors
	Confirm   ButtonStyle
	Cancel    ButtonStyle
	FocusRing Vec4
}

func toneColorsFromScheme(s ColorScheme, tone ToneRole) ToneColors {
	switch tone {
	case ToneAccent:
		return s.Tones.Accent
	case ToneSuccess:
		return s.Tones.Success
	case ToneWarning:
		return s.Tones.Warning
	case ToneDanger:
		return s.Tones.Danger
	default:
		return s.Tones.Neutral
	}
}

// DialogStyleForScheme resolves dialog paint for tone from an explicit ColorScheme.
func DialogStyleForScheme(s ColorScheme, tone ToneRole) DialogStyle {
	tc := toneColorsFromScheme(s, tone)
	confirm := s.Buttons.Primary
	switch tone {
	case ToneDanger:
		confirm = s.Buttons.Destructive
	case ToneWarning, ToneSuccess:
		if tc.Solid != (Vec4{}) {
			confirm = ButtonStyleWithAccent(s.Buttons.Primary, tc.Solid)
		}
	}
	return DialogStyle{
		Modal:     ModalStyleForScheme(s),
		Tone:      tc,
		Confirm:   confirm,
		Cancel:    s.Buttons.Default,
		FocusRing: s.FocusRing,
	}
}

type dialogState struct {
	confirmed []*bool
}

func dialogStateForUI() *dialogState {
	return LocalState[dialogState]("widgets.dialog")
}

func init() {
	RegisterSessionReset(func() {
		st := dialogStateForUI()
		st.confirmed = st.confirmed[:0]
	})
}

type dialogFocusState struct {
	confirmId ContainerId
	cancelId  ContainerId
}

// ConfirmDialog renders an immediate modal confirmation dialog while *open is
// true. It returns true on the frame the user confirms (setting *open = false),
// and false on cancel, Escape, scrim click, or while still open.
func ConfirmDialog(open *bool, title, message string) bool {
	return ConfirmDialogExt(open, title, message, DialogAttrs{})
}

// ConfirmDialogExt renders a ConfirmDialog with explicit attributes resolved
// against CurrentColorScheme.
func ConfirmDialogExt(open *bool, title, message string, attrs DialogAttrs) bool {
	return ConfirmDialogStyled(open, title, message, attrs, DialogStyleForScheme(CurrentColorScheme, attrs.Tone))
}

// ConfirmDialogStyled renders a ConfirmDialog using only literal supplied colors.
func ConfirmDialogStyled(open *bool, title, message string, attrs DialogAttrs, style DialogStyle) bool {
	return dialogStyled(open, title, message, attrs, style, true)
}

// AlertDialog renders an immediate single-action modal alert while *open is
// true. It returns true on the frame the user acknowledges it (setting *open = false).
func AlertDialog(open *bool, title, message string) bool {
	return AlertDialogExt(open, title, message, DialogAttrs{})
}

// AlertDialogExt renders an AlertDialog with explicit attributes resolved
// against CurrentColorScheme.
func AlertDialogExt(open *bool, title, message string, attrs DialogAttrs) bool {
	return AlertDialogStyled(open, title, message, attrs, DialogStyleForScheme(CurrentColorScheme, attrs.Tone))
}

// AlertDialogStyled renders an AlertDialog using only literal supplied colors.
func AlertDialogStyled(open *bool, title, message string, attrs DialogAttrs, style DialogStyle) bool {
	return dialogStyled(open, title, message, attrs, style, false)
}

func dialogStyled(open *bool, title, message string, attrs DialogAttrs, style DialogStyle, isConfirm bool) bool {
	if open == nil {
		return false
	}

	// Deliver a confirmation recorded during the previous pass's PopupsHost
	// drain (brought back into this same frame by RequestStabilize).
	ds := dialogStateForUI()
	if idx := slices.Index(ds.confirmed, open); idx >= 0 {
		ds.confirmed = slices.Delete(ds.confirmed, idx, idx+1)
		*open = false
		RequestNextFrame()
		return true
	}

	if !*open {
		return false
	}

	width := attrs.Width
	if width <= 0 {
		width = 400
	}
	confirmLabel := attrs.ConfirmLabel
	if confirmLabel == "" {
		if isConfirm {
			confirmLabel = "Confirm"
		} else {
			confirmLabel = "OK"
		}
	}
	cancelLabel := attrs.CancelLabel
	if cancelLabel == "" {
		cancelLabel = "Cancel"
	}

	icon := attrs.Icon
	if !attrs.HideIcon && icon.Rune == 0 {
		switch attrs.Tone {
		case ToneAccent:
			icon = IcoInfo
		case ToneSuccess:
			icon = IcoCheckCircle
		case ToneWarning:
			icon = IcoTriangleAlert
		case ToneDanger:
			icon = IcoOctagonAlert
		}
	}

	confirmNow := func() {
		if !slices.Contains(ds.confirmed, open) {
			ds.confirmed = append(ds.confirmed, open)
		}
		RequestStabilize()
		RequestNextFrame()
	}
	cancelNow := func() {
		*open = false
		RequestStabilize()
		RequestNextFrame()
	}

	var dismiss func()
	if !attrs.NoDismiss {
		dismiss = cancelNow
	}

	isDefaultCancel := isConfirm && (attrs.DefaultButton == DialogDefaultCancel ||
		(attrs.DefaultButton == DialogDefaultAuto && attrs.Tone == ToneDanger))

	ModalStyledWithKey(open, width, dismiss, style.Modal, func() {
		cardFirst := FirstRender()
		NextAccessRole("dialog")
		NextAccessLabelDefault(title)
		AssignAccessDefault()

		msgColor := style.Modal.Text
		msgColor[3] *= 0.78

		renderTitleAndMessage := func() {
			if title != "" {
				Label(title, FontSize(comfort(15)), FontWeight(WeightSemibold), TextColorVec(style.Modal.Text))
			}
			if message != "" {
				Label(message, FontSize(comfort(13)), TextColorVec(msgColor))
			}
		}

		if !attrs.HideIcon && icon.Rune != 0 {
			badgeSz := comfort(28)
			badgeAttrs := Attrs(FixSize(badgeSz, badgeSz), Corners(comfort(8)), Center, BackgroundVec(style.Tone.SoftBg), NoAnimate)
			if style.Tone.SoftBorder[3] > 0 {
				badgeAttrs = AttrsWith(badgeAttrs, BorderWidth(1), BorderColorVec(style.Tone.SoftBorder))
			}
			Container(Attrs(Row, Expand, Gap(12)), func() {
				Container(badgeAttrs, func() {
					Icon(icon, FontSize(comfort(16)), TextColorVec(style.Tone.Text))
				})
				Container(Attrs(Grow(1), Gap(4)), renderTitleAndMessage)
			})
		} else if title != "" || message != "" {
			Container(Attrs(Expand, Gap(4)), renderTitleAndMessage)
		}

		popupsBefore := PendingPopupCount()
		wantsKBBefore := GetHost().WantsKeyboard
		var bodyId ContainerId
		if attrs.Content != nil {
			bodyId = ContainerWithKey("dialog-body", Attrs(Expand, Gap(8)), attrs.Content)
		}
		hasChildPopup := PendingPopupCount() > popupsBefore
		singleLineInputFocused := !wantsKBBefore && GetHost().WantsKeyboard

		state := Use[dialogFocusState]("dialog-ids")

		// Handle Enter shortcut before footer buttons run ProcessButtonEvents so
		// buttons do not latch KeyEnter across frames.
		if !cardFirst && !hasChildPopup && GetFrameInput().Key == KeyEnter && GetInputState().Modifiers == 0 {
			switch {
			case state.confirmId != nil && IdHasFocus(state.confirmId):
				GetFrameInput().Key = KeyCodeNone
				confirmNow()
			case isConfirm && state.cancelId != nil && IdHasFocus(state.cancelId):
				GetFrameInput().Key = KeyCodeNone
				cancelNow()
			case !isDefaultCancel && (bodyId == nil || !IdHasFocusWithin(bodyId) || singleLineInputFocused):
				GetFrameInput().Key = KeyCodeNone
				confirmNow()
			}
		}

		var cancelId, confirmId ContainerId
		look := DefaultButtonLook()
		Container(Attrs(Row, Expand, Gap(8), CrossMid), func() {
			Filler(1)
			if isConfirm {
				if ButtonStyled(cancelLabel, ButtonAttrs{}, look, style.Cancel, style.FocusRing) {
					cancelNow()
				}
				cancelId = GetLastId()
			}
			if ButtonStyled(confirmLabel, ButtonAttrs{}, look, style.Confirm, style.FocusRing) {
				confirmNow()
			}
			confirmId = GetLastId()
		})

		state.cancelId = cancelId
		state.confirmId = confirmId

		defaultId := confirmId
		if isDefaultCancel && cancelId != nil {
			defaultId = cancelId
		}
		AutoFocusOn(defaultId)
	})

	return false
}
