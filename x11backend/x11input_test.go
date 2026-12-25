//go:build linux || (darwin && x11darwin)

package x11backend

import (
	"testing"

	"github.com/jezek/xgb/xproto"
	"go.hasen.dev/shirei"
	"go.hasen.dev/shirei/internal/deadkey"
)

func resetMouseSample() {
	shirei.ResetInputSession()
	shirei.GetHost().WindowScale = 1
	shirei.GetInputState().MousePoint = shirei.Vec2{8, 9}
}

func TestPressAndReleaseInOneDrainKeepBothBits(t *testing.T) {
	resetMouseSample()

	mouseButton(shirei.MousePrimary, shirei.MouseClick, 8, 9)
	mouseButton(shirei.MousePrimary, shirei.MouseRelease, 18, 9)

	got := shirei.GetFrameInput().Mouse
	if got != shirei.MouseClick|shirei.MouseRelease {
		t.Fatalf("primary sample = %v, want click|release", got)
	}
	if p := shirei.GetInputState().MousePoint; p != (shirei.Vec2{18, 9}) {
		t.Fatalf("MousePoint = %v, want release position", p)
	}
	if m := shirei.GetFrameInput().Motion; m != (shirei.Vec2{10, 0}) {
		t.Fatalf("Motion = %v, want {10, 0}", m)
	}
	if shirei.GetInputState().MouseButton != shirei.MousePrimary {
		t.Fatalf("MouseButton = %v", shirei.GetInputState().MouseButton)
	}

	// The press was already sampled. The later release is only a release.
	*shirei.GetFrameInput() = shirei.FrameInputData{}
	mouseButton(shirei.MousePrimary, shirei.MouseRelease, 18, 14)
	if shirei.GetFrameInput().Mouse != shirei.MouseRelease {
		t.Fatalf("held release = %v, want MouseRelease", shirei.GetFrameInput().Mouse)
	}

	for _, btn := range []shirei.MouseButton{shirei.MouseSecondary, shirei.MouseTertiary} {
		*shirei.GetFrameInput() = shirei.FrameInputData{}
		mouseButton(btn, shirei.MouseClick, 4, 5)
		mouseButton(btn, shirei.MouseRelease, 4, 5)
		if shirei.GetFrameInput().Mouse != shirei.MouseClick|shirei.MouseRelease {
			t.Fatalf("button %v sample = %v", btn, shirei.GetFrameInput().Mouse)
		}
		if shirei.GetInputState().MouseButton != btn {
			t.Fatalf("MouseButton = %v, want %v", shirei.GetInputState().MouseButton, btn)
		}
	}

	// A second click in the same sample collapses onto the same two bits.
	*shirei.GetFrameInput() = shirei.FrameInputData{}
	mouseButton(shirei.MousePrimary, shirei.MouseClick, 1, 1)
	mouseButton(shirei.MousePrimary, shirei.MouseRelease, 1, 1)
	mouseButton(shirei.MousePrimary, shirei.MouseClick, 1, 1)
	mouseButton(shirei.MousePrimary, shirei.MouseRelease, 1, 1)
	if shirei.GetFrameInput().Mouse != shirei.MouseClick|shirei.MouseRelease {
		t.Fatalf("collapsed sample = %v", shirei.GetFrameInput().Mouse)
	}

	// A different button replaces the sample.
	*shirei.GetFrameInput() = shirei.FrameInputData{}
	mouseButton(shirei.MousePrimary, shirei.MouseClick, 1, 1)
	mouseButton(shirei.MouseTertiary, shirei.MouseClick, 2, 2)
	if shirei.GetFrameInput().Mouse != shirei.MouseClick || shirei.GetInputState().MouseButton != shirei.MouseTertiary {
		t.Fatalf("replaced mouse=%v button=%v", shirei.GetFrameInput().Mouse, shirei.GetInputState().MouseButton)
	}

	// Wheel deltas still accumulate and do not touch the button sample.
	*shirei.GetFrameInput() = shirei.FrameInputData{}
	scroll(0, wheelNotchPts)
	scroll(-wheelNotchPts, 0)
	if got := shirei.GetFrameInput().Scroll; got != (shirei.Vec2{-wheelNotchPts, wheelNotchPts}) {
		t.Fatalf("Scroll = %v", got)
	}
	if shirei.GetFrameInput().Mouse != 0 {
		t.Fatalf("wheel set Mouse = %v", shirei.GetFrameInput().Mouse)
	}
}

func TestParseXftDpiAndScale(t *testing.T) {
	if got := parseXftDpi("  Xft.dpi:\t192\n"); got != 192 {
		t.Fatalf("parseXftDpi with leading whitespace = %v, want 192", got)
	}
	if got := scaleFromXftDpi(parseXftDpi("Xft.dpi:\t144\n")); got != 1.5 {
		t.Fatalf("scaleFromXftDpi(144) = %v, want 1.5", got)
	}
	if got := scaleFromXftDpi(10); got != 1 {
		t.Fatalf("scaleFromXftDpi(10) = %v, want 1 (clamped low)", got)
	}
	if got := scaleFromXftDpi(2000); got != 1 {
		t.Fatalf("scaleFromXftDpi(2000) = %v, want 1 (clamped high)", got)
	}
}

func TestLeaveNotifyGuardsAndNoMotionJump(t *testing.T) {
	resetMouseSample()
	currentWindow.curW, currentWindow.curH = 400, 300

	// Grab, inferior, button held, and inside-bounds ungrab must NOT clear hover.
	blocked := []xproto.LeaveNotifyEvent{
		{Mode: xproto.NotifyModeGrab, EventX: 50, EventY: 50},
		{Mode: xproto.NotifyModeNormal, Detail: xproto.NotifyDetailInferior, EventX: 50, EventY: 50},
		{Mode: xproto.NotifyModeNormal, State: xproto.ButtonMask1, EventX: -10, EventY: 50},
		{Mode: xproto.NotifyModeUngrab, EventX: 100, EventY: 100},
	}
	for i, ev := range blocked {
		if shouldClearHoverOnLeave(ev, 400, 300) {
			t.Fatalf("case %d: expected LeaveNotify to be ignored", i)
		}
	}

	// Normal leave and outside-bounds ungrab MUST clear hover.
	if !shouldClearHoverOnLeave(xproto.LeaveNotifyEvent{Mode: xproto.NotifyModeNormal, EventX: -2, EventY: 50}, 400, 300) {
		t.Fatal("expected normal LeaveNotify to clear hover")
	}
	if !shouldClearHoverOnLeave(xproto.LeaveNotifyEvent{Mode: xproto.NotifyModeUngrab, EventX: 450, EventY: 50}, 400, 300) {
		t.Fatal("expected outside-bounds ungrab LeaveNotify to clear hover")
	}

	// Handling normal LeaveNotify parks at (-1, -1) with zero Motion, and next motion has zero jump.
	handleEvent(xproto.LeaveNotifyEvent{Mode: xproto.NotifyModeNormal, EventX: -2, EventY: 50})
	if got := shirei.GetInputState().MousePoint; got != (shirei.Vec2{-1, -1}) {
		t.Fatalf("MousePoint after leave = %v, want {-1 -1}", got)
	}
	if got := shirei.GetFrameInput().Motion; got != (shirei.Vec2{}) {
		t.Fatalf("Motion after leave = %v, want {0 0}", got)
	}
	setMouse(120, 80)
	if got := shirei.GetInputState().MousePoint; got != (shirei.Vec2{120, 80}) {
		t.Fatalf("MousePoint after re-entry = %v, want {120 80}", got)
	}
	if got := shirei.GetFrameInput().Motion; got != (shirei.Vec2{}) {
		t.Fatalf("Motion after re-entry = %v, want {0 0}", got)
	}
}

func TestResolveKeysymAndDeadKeyComposition(t *testing.T) {
	resetMouseSample()
	currentWindow.pendingText = ""
	currentWindow.deadComposer.Reset()

	// Synthetic 4-level keymap for keycodes 10..12:
	// kc 10: 'a', 'A', dead_tilde, dead_circumflex
	// kc 11: 'n', 'N', 0, 0
	// kc 12: 'e', 0, dead_acute, 0 (column 1 omitted -> uppercase via CapsLock/Shift)
	origSyms, origPer, origMin, origReady := keysyms, perKeycode, minKeycode, keymapReady
	defer func() {
		keysyms, perKeycode, minKeycode, keymapReady = origSyms, origPer, origMin, origReady
	}()
	minKeycode = 10
	perKeycode = 4
	keymapReady = true
	keysyms = []xproto.Keysym{
		'a', 'A', xproto.Keysym(deadkey.KeyDeadTilde), xproto.Keysym(deadkey.KeyDeadCircumflex),
		'n', 'N', 0, 0,
		'e', 0, xproto.Keysym(deadkey.KeyDeadAcute), 0,
	}

	if got := resolveKeysym(12, x11Caps); got != 'E' {
		t.Fatalf("CapsLock on level-0-only letter = %#x, want 'E'", got)
	}
	if got := resolveKeysym(12, x11Caps|x11Shift); got != 'e' {
		t.Fatalf("CapsLock+Shift = %#x, want 'e'", got)
	}
	if got := resolveKeysym(10, x11AltGr); got != xproto.Keysym(deadkey.KeyDeadTilde) {
		t.Fatalf("AltGr level 2 = %#x, want dead_tilde", got)
	}
	if got := resolveKeysym(10, x11AltGr|x11Shift); got != xproto.Keysym(deadkey.KeyDeadCircumflex) {
		t.Fatalf("AltGr+Shift level 3 = %#x, want dead_circumflex", got)
	}

	// AltGr+kc10 (dead_tilde) followed by kc11 ('n') -> "ñ"
	onKey(10, x11AltGr, true)
	onKey(11, 0, true)
	// AltGr+kc12 (dead_acute) followed by Shift+kc12 ('E') -> "É"
	onKey(12, x11AltGr, true)
	onKey(12, x11Shift, true)
	flushPendingText()
	if got := shirei.GetFrameInput().Text; got != "ñÉ" {
		t.Fatalf("composed text = %q, want %q", got, "ñÉ")
	}
}

func TestXdndMessagesAndState(t *testing.T) {
	resetMouseSample()
	origEnter, origPos, origStatus, origLeave, origFin, origCopy, origURI :=
		atomXdndEnter, atomXdndPosition, atomXdndStatus, atomXdndLeave, atomXdndFinished, atomXdndActionCopy, atomTextURIList
	defer func() {
		atomXdndEnter, atomXdndPosition, atomXdndStatus, atomXdndLeave, atomXdndFinished, atomXdndActionCopy, atomTextURIList =
			origEnter, origPos, origStatus, origLeave, origFin, origCopy, origURI
	}()
	atomXdndEnter = 101
	atomXdndPosition = 102
	atomXdndStatus = 103
	atomXdndLeave = 104
	atomXdndFinished = 105
	atomXdndActionCopy = 106
	atomTextURIList = 107

	// Status & Finished wire encodings.
	st := xdndStatusMessage(0x10, 0x20, true, atomXdndActionCopy)
	if st.Window != 0x20 || st.Type != atomXdndStatus || st.Data.Data32[0] != 0x10 || st.Data.Data32[1] != 1 || st.Data.Data32[4] != uint32(atomXdndActionCopy) {
		t.Fatalf("unexpected XdndStatus: %+v", st)
	}
	fin := xdndFinishedMessage(0x10, 0x20, false, atomXdndActionCopy)
	if fin.Window != 0x20 || fin.Type != atomXdndFinished || fin.Data.Data32[1] != 0 || fin.Data.Data32[2] != 0 {
		t.Fatalf("unexpected failed XdndFinished: %+v", fin)
	}
	x, y := xdndPositionCoords(uint32(320)<<16 | uint32(240))
	if x != 320 || y != 240 {
		t.Fatalf("xdndPositionCoords = (%d, %d), want (320, 240)", x, y)
	}

	// XdndEnter -> XdndPosition updates MousePoint without Motion jump -> XdndLeave parks.
	shirei.GetHost().WindowPosition = shirei.Vec2{100, 50}
	shirei.GetHost().WindowPositionKnown = true
	currentWindow.windowScale = 2
	handleXdndClientMessage(xproto.ClientMessageEvent{
		Format: 32,
		Type:   atomXdndEnter,
		Data:   xproto.ClientMessageDataUnionData32New([]uint32{0x99, 5 << 24, uint32(atomTextURIList), 0, 0}),
	})
	if !currentWindow.xdnd.hasURIList || currentWindow.xdnd.source != 0x99 {
		t.Fatalf("unexpected xdnd state after enter: %+v", currentWindow.xdnd)
	}
	handleXdndClientMessage(xproto.ClientMessageEvent{
		Format: 32,
		Type:   atomXdndPosition,
		Data:   xproto.ClientMessageDataUnionData32New([]uint32{0x99, 0, uint32(300)<<16 | uint32(200), 0, 0}),
	})
	if got := shirei.GetInputState().MousePoint; got != (shirei.Vec2{50, 50}) {
		t.Fatalf("MousePoint during XdndPosition = %v, want {50 50}", got)
	}
	handleXdndClientMessage(xproto.ClientMessageEvent{
		Format: 32,
		Type:   atomXdndLeave,
		Data:   xproto.ClientMessageDataUnionData32New([]uint32{0x99, 0, 0, 0, 0}),
	})
	if got := shirei.GetInputState().MousePoint; got != (shirei.Vec2{-1, -1}) {
		t.Fatalf("MousePoint after XdndLeave = %v, want {-1 -1}", got)
	}
}
