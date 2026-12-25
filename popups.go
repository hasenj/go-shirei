package shirei

import g "go.hasen.dev/generic"

type popupEntry struct {
	fn          func()
	dismissable bool
}

// Popup registers fn to render at the end of the current frame, on top of the
// rest of the UI. Call it from anywhere while building the frame; it renders
// where the frame loop drains the queue (ui.popups), not where Popup is called.
//
// A popup is not special: once PopupsHost runs its callback, the containers it
// builds are ordinary containers. Layout, hover, and the settle/second-pass
// mechanism all apply without special casing, because the queue is drained
// inside the frame build and re-populated on every pass.
//
// While a popup callback runs, outermost floating containers with unset Z
// (0) pick up ui.popupZ so later drains paint above earlier ones. Nested
// floats under an already-floating ancestor keep Z=0 so decoration fills
// still paint under labels (menu hover, text selection, …).
func Popup(fn func()) {
	ui.popups = append(ui.popups, popupEntry{
		fn:          fn,
		dismissable: !ui.inFramePopupSource,
	})
}

// framePopupSources run at the start of every PopupsHost drain. They may call
// Popup to enqueue UI for that frame. Used by package-level retained chrome
// (e.g. widgets.Toast) so apps need not re-arm it each frame.
var framePopupSources []func()

// overlayPopupSources run at the end of PopupsHost, after framePopupSources
// and normal ui.popups (Modal, MenuButton, PopupPanel) have drained. Each
// source's enqueued popups drain immediately with continuing popupZ so overlay
// chrome (ContextMenu, Tooltip) paints above modals and menus.
var overlayPopupSources []func()

// RegisterFramePopup adds fn to run at the start of every PopupsHost drain.
// Typical use: retain a message or flag in package state, and from fn call
// Popup while that state is live.
func RegisterFramePopup(fn func()) {
	framePopupSources = append(framePopupSources, fn)
}

// RegisterOverlayPopup adds fn to run at the end of PopupsHost, after normal
// popups have drained, so overlays (such as ContextMenu and Tooltip) work
// inside Modal, MenuButton, and PopupPanel and paint at the highest popupZ.
func RegisterOverlayPopup(fn func()) {
	overlayPopupSources = append(overlayPopupSources, fn)
}

// PopupsHost drains the popup queue until empty. The frame loop calls this
// automatically after the app's frame function, in the same container scope
// the frame ran in — applications do not call it.
//
// Frame popup sources run first (they may append to the queue), then normal
// popups drain until empty, then overlay popup sources run and drain in order
// with monotonically increasing ui.popupZ (1-based).
func PopupsHost() {
	ui.inFramePopupSource = true
	for _, fn := range framePopupSources {
		fn()
	}
	ui.inFramePopupSource = false

	cursor := 0
	drain := func() {
		for ; cursor < len(ui.popups); cursor++ {
			entry := ui.popups[cursor]
			ui.popupZ = f32(cursor + 1)
			ui.inDismissablePopup = entry.dismissable
			entry.fn()
		}
		ui.inDismissablePopup = false
	}

	drain()
	for _, fn := range overlayPopupSources {
		fn()
		drain()
	}
	ui.popupZ = 0
	g.ResetSlice(&ui.popups)
}

// ModalStyle supplies literal card, border, foreground, and scrim colors.
type ModalStyle struct{ Background, Text, Border, Scrim Vec4 }

// DefaultModalStyle resolves the current modal paint. Widget libraries can supply
// a resolver without introducing a dependency from core to their scheme types.
var DefaultModalStyle = func() ModalStyle {
	return ModalStyle{
		Background: Vec4{0, 0, 100, 1},
		Text:       Vec4{0, 0, 0, 1},
		Border:     Vec4{220, 16, 83, 1},
		Scrim:      Vec4{220, 25, 12, 0.45},
	}
}

// Modal renders fn as a centered card over a dimmed scrim that blocks
// the UI behind it, drawn on top of everything via the popup layer.
// dismiss wires the universal close gestures: Escape, and a click on the
// scrim (outside the card). Pass nil for a modal that must be answered
// through its own buttons (e.g. a conflict that has no neutral outcome).
// Anything beyond that — Enter-to-submit, multiple choices — belongs in fn,
// next to the buttons it duplicates.
//
// Modal is immediate: call it every frame while the dialog should stay open
// (typically `if open { Modal(...) }`).
func Modal(width f32, dismiss func(), fn func()) {
	ModalStyled(width, dismiss, DefaultModalStyle(), fn)
}

// PendingPopupCount returns the number of popups queued so far in the current
// frame pass. Callers (such as modals and dialog bodies) can compare counts
// before and after building child content to detect whether a nested popup
// (e.g. Select or MenuButton) was enqueued on this pass.
func PendingPopupCount() int {
	return len(ui.popups)
}

// ModalStyled renders the standard modal interaction with explicit paint.
func ModalStyled(width f32, dismiss func(), style ModalStyle, fn func()) {
	ModalStyledWithKey(nil, width, dismiss, style, fn)
}

// ModalStyledWithKey renders a modal whose outer scrim container uses key for
// distinct identity (e.g. passing a dialog's *bool state pointer so consecutive
// dialogs do not reuse each other's identNode).
func ModalStyledWithKey(key any, width f32, dismiss func(), style ModalStyle, fn func()) {
	Popup(func() {
		var cardFirst bool
		ContainerWithKey(key, Attrs(Float(0, 0), FixSizeVec(GetHost().WindowSize), FocusTrap, Center, BackgroundVec(style.Scrim), NoAnimate), func() {
			popupsBefore := len(ui.popups)
			cardAttrs := Attrs(FixWidth(width), Gap(12), Pad(20), BackgroundVec(style.Background), AmendTextStyle(TextColorVec(style.Text)), Corners(12), BoxShadow(24))
			if style.Border[3] > 0 {
				cardAttrs = AttrsWith(cardAttrs, BorderWidth(1), BorderColorVec(style.Border))
			}
			Container(cardAttrs, func() {
				// Hover is last-frame geometry; a brand-new card is never
				// "hovered" on the open frame, so the opening click would
				// look like a scrim click without this guard.
				cardFirst = FirstRender()
				fn()
			})
			hasChildPopup := len(ui.popups) > popupsBefore
			// Escape after content so fn can consume it (e.g. clear a
			// list selection) by zeroing GetFrameInput().Key. Skip when
			// fn enqueued a child popup (e.g. Select / MenuButton inside
			// the modal) so the innermost popup handles Escape first.
			if dismiss != nil && !hasChildPopup && GetFrameInput().Key == KeyEscape {
				GetFrameInput().Key = KeyCodeNone
				dismiss()
			}
			// After the card is laid out so scrim hit-testing is meaningful.
			// Skip the first frame so open-on-click / double-click callers
			// are not dismissed by the same MouseClick that opened them.
			// Use IsHoveredDirectly on the scrim so clicking a higher-Z popup
			// (MenuButton, ContextMenu, SubMenu, nested Modal) never dismisses
			// this modal, and skip while a child popup is open so clicking the
			// scrim dismisses the child popup first.
			if dismiss != nil && !cardFirst && !hasChildPopup && GetFrameInput().Mouse.Has(MouseClick) && IsHoveredDirectly() {
				dismiss()
			}
		})
	})
}

// applyPopupZ stamps ui.popupZ onto an outermost floating container that left
// Z at 0. Nested floats inside an already-floating ancestor are left alone —
// their Z is sibling-local (menu highlight under text, selection carets, …).
//
// Ancestor walk (not a build-depth counter) is required because menus often
// set Float via ModAttrs after Container opens; a depth counter would miss
// that and still stamp interior decoration floats.
//
// Used when Float is set via Attrs or via ModAttrs (menus/panels). Call with
// ui.current still pointing at the *parent* (ContainerWithKey) or at the
// container being modified (ModAttrs). When a is the current container's
// AttrSet, the walk starts at the parent so the candidate's own Float does
// not look like an already-floating ancestor.
func applyPopupZ(a *AttrSet) {
	if ui.popupZ == 0 || !a.Floats || a.Z != 0 {
		return
	}
	p := ui.current
	if p != nil && &p.AttrSet == a {
		p = p.parent
	}
	for ; p != nil; p = p.parent {
		if p.Floats {
			return
		}
	}
	a.Z = ui.popupZ
}
