package jsbackend

import (
	"math"
	"time"

	"go.hasen.dev/shirei"
)

const (
	touchSlop         = 10.0
	clickHoldDuration = 100 * time.Millisecond
	flingMinSpeed     = 70.0
	flingStopSpeed    = 18.0
	flingMaxSpeed     = 6000.0
	flingFriction     = 2.0
	flingBoost        = 1.25
	flingVelAlpha     = 0.45
	flingStaleAfter   = 80 * time.Millisecond
)

type touchSynthState uint8

const (
	touchIdle touchSynthState = iota
	touchPending
	touchScroll
	touchFling
)

// inputAccum is the browser-independent input state machine for jsbackend.
// DOM (or tests) only feed events; sample() writes Host once per frame.
//
// Pointer capture is a DOM concern: once the shell delivers primaryUp after a
// drag outside the canvas, this accumulator always emits MouseRelease —
// release is not gated on coordinates.
type inputAccum struct {
	appleHost bool

	x, y           float64
	lastX, lastY   float64
	haveLastSample bool
	offscreen      bool

	pendingClick   bool
	clickButton    shirei.MouseButton
	pendingRelease bool
	releaseButton  shirei.MouseButton
	heldMask       uint8
	lastHeldButton shirei.MouseButton

	scrollX, scrollY float64

	pendingText         string
	pendingDroppedFiles []string
	pendingKey          shirei.KeyCode
	downKeys            map[shirei.KeyCode]bool
	mods                shirei.Modifiers
	composing           bool
	composition         string

	touches      [shirei.MaxTouches]shirei.TouchInfo
	touchOSKey   [shirei.MaxTouches]uint64
	nextTouchID  uint32
	pendingBegan []uint32
	pendingEnded []uint32

	touchState     touchSynthState
	synthOSKey     uint64
	touchOrigin    shirei.Vec2
	touchLast      shirei.Vec2
	touchLastT     time.Time
	touchVel       shirei.Vec2
	flingVel       shirei.Vec2
	flingLastT     time.Time
	clickHeld      bool
	clickReleaseAt time.Time
	mouseFromTouch bool
	pendingPark    bool
}

func newInputAccum(appleHost bool) *inputAccum {
	return &inputAccum{
		appleHost: appleHost,
		downKeys:  make(map[shirei.KeyCode]bool),
	}
}

func (a *inputAccum) setPoint(x, y float64) {
	a.x, a.y = x, y
	a.offscreen = false
	a.pendingPark = false
}

func (a *inputAccum) setPointNoJump(x, y float64) {
	a.x, a.y = x, y
	a.offscreen = false
	a.pendingPark = false
	a.haveLastSample = false
}

func (a *inputAccum) leave() {
	if a.anyHeld() {
		return
	}
	a.offscreen = true
	a.haveLastSample = false
	a.x, a.y = -1, -1
}

func (a *inputAccum) dropFiles(paths []string) {
	for _, p := range paths {
		if p != "" {
			a.pendingDroppedFiles = append(a.pendingDroppedFiles, p)
		}
	}
}

// mapDOMButton maps PointerEvent/MouseEvent.button to shirei.MouseButton:
// 0 = primary (left), 2 = secondary (right), 1 = tertiary (middle).
func mapDOMButton(domButton int) (shirei.MouseButton, bool) {
	switch domButton {
	case 0:
		return shirei.MousePrimary, true
	case 2:
		return shirei.MouseSecondary, true
	case 1:
		return shirei.MouseTertiary, true
	default:
		return 0, false
	}
}

func (a *inputAccum) buttonDown(btn shirei.MouseButton) {
	a.heldMask |= 1 << uint(btn)
	a.lastHeldButton = btn
	a.pendingClick = true
	a.clickButton = btn
}

func (a *inputAccum) buttonUp(btn shirei.MouseButton) {
	a.heldMask &^= 1 << uint(btn)
	a.pendingRelease = true
	a.releaseButton = btn
}

func (a *inputAccum) isHeld(btn shirei.MouseButton) bool {
	return a.heldMask&(1<<uint(btn)) != 0
}

func (a *inputAccum) anyHeld() bool {
	return a.heldMask != 0
}

func (a *inputAccum) primaryDown() { a.buttonDown(shirei.MousePrimary) }
func (a *inputAccum) primaryUp()   { a.buttonUp(shirei.MousePrimary) }

// wheel accumulates browser wheel deltas. mode is WheelEvent.deltaMode:
// 0 = pixel, 1 = line, 2 = page. shift mirrors WheelEvent.shiftKey (without
// Ctrl/Alt/Meta) so Firefox and unfocused canvas wheel events translate
// Shift+vertical wheel into horizontal scroll without mutating persistent
// modifier state.
func (a *inputAccum) wheel(dx, dy float64, mode int, shift bool) {
	if shift && a.mods&(shirei.ModCtrl|shirei.ModCmd|shirei.ModAlt|shirei.ModSuper) == 0 && dx == 0 && dy != 0 {
		dx, dy = dy, 0
	}
	switch mode {
	case 1:
		dx *= 16
		dy *= 16
	case 2:
		dx *= 400
		dy *= 400
	}
	a.scrollX += dx
	a.scrollY += dy
}

func (a *inputAccum) setMods(shift, ctrl, alt, meta bool) {
	var m shirei.Modifiers
	if shift {
		m |= shirei.ModShift
	}
	if ctrl {
		m |= shirei.ModCtrl
	}
	if alt {
		m |= shirei.ModAlt
	}
	// metaKey is ⌘ on Apple hosts and the Windows key elsewhere. Match native
	// backends: Command → ModCmd only (not also Super), so exact-combo checks
	// like mods == PrimaryMod() succeed for Cmd+A.
	if meta {
		if a.appleHost {
			m |= shirei.ModCmd
		} else {
			m |= shirei.ModSuper
		}
	}
	a.mods = m
}

// keyDown records a physical key press. Returns whether the browser should
// preventDefault (so Tab/Enter/edit chords and navigation keys do not hit the
// page). While an IME composition is active, editing/navigation keys belong
// to the IME — FrameInput.Key is not set (same gate as Wayland/Cocoa).
func (a *inputAccum) keyDown(code string) (preventDefault bool) {
	k := mapCode(code, a.appleHost)
	if k == 0 {
		return false
	}
	a.downKeys[k] = true
	if a.composing {
		return false
	}
	if !deliversAsFrameKey(k, a.mods) {
		return false
	}
	a.pendingKey = k
	return shouldPreventBrowserDefault(k, a.mods)
}

func (a *inputAccum) keyUp(code string) {
	k := mapCode(code, a.appleHost)
	if k != 0 {
		delete(a.downKeys, k)
	}
}

func (a *inputAccum) compositionStart() {
	a.composing = true
	a.composition = ""
}

func (a *inputAccum) compositionUpdate(s string) {
	a.composition = s
}

func (a *inputAccum) compositionEnd(s string) {
	a.composing = false
	if s != "" {
		a.pendingText += s
	}
	a.composition = ""
}

// textInsert is beforeinput / committed characters outside composition.
func (a *inputAccum) textInsert(s string) {
	if a.composing || s == "" {
		return
	}
	a.pendingText += s
}

func (a *inputAccum) clearKeyboard() {
	for k := range a.downKeys {
		delete(a.downKeys, k)
	}
	a.pendingKey = 0
	a.pendingText = ""
	a.mods = 0
	a.composing = false
	a.composition = ""
}

// ---- touch & single-finger mouse/scroll/fling synthesizer ------------------

func (a *inputAccum) allocTouchID() uint32 {
	a.nextTouchID++
	if a.nextTouchID == 0 {
		a.nextTouchID = 1
	}
	return a.nextTouchID
}

func (a *inputAccum) findTouchSlot(key uint64) int {
	for i := 0; i < shirei.MaxTouches; i++ {
		if a.touchOSKey[i] == key {
			return i
		}
	}
	return -1
}

func (a *inputAccum) findFreeTouchSlot() int {
	for i := 0; i < shirei.MaxTouches; i++ {
		if !a.touches[i].Active {
			return i
		}
	}
	return -1
}

func touchVecLen(v shirei.Vec2) float32 {
	return float32(math.Hypot(float64(v[0]), float64(v[1])))
}

func clampTouchVecLen(v shirei.Vec2, maxLen float32) shirei.Vec2 {
	n := touchVecLen(v)
	if n <= maxLen || n <= 0 {
		return v
	}
	s := maxLen / n
	return shirei.Vec2{v[0] * s, v[1] * s}
}

func (a *inputAccum) stopFling() {
	if a.touchState == touchFling {
		a.touchState = touchIdle
	}
	a.flingVel = shirei.Vec2{}
	a.flingLastT = time.Time{}
}

func (a *inputAccum) endFling() {
	a.stopFling()
	a.synthOSKey = 0
	a.mouseFromTouch = false
	a.pendingPark = true
}

func (a *inputAccum) clearTouchSynth() {
	a.stopFling()
	a.touchState = touchIdle
	a.synthOSKey = 0
	if a.clickHeld {
		a.clickHeld = false
		a.clickReleaseAt = time.Time{}
		if a.isHeld(shirei.MousePrimary) {
			a.buttonUp(shirei.MousePrimary)
		}
	}
	a.touchVel = shirei.Vec2{}
	a.mouseFromTouch = false
	a.pendingPark = false
}

func (a *inputAccum) clearTouches(now time.Time) {
	_ = now
	for i := 0; i < shirei.MaxTouches; i++ {
		if a.touches[i].Active {
			a.pendingEnded = append(a.pendingEnded, a.touches[i].Id)
			a.touches[i] = shirei.TouchInfo{}
			a.touchOSKey[i] = 0
		}
	}
	hadSynth := a.touchState != touchIdle || a.clickHeld || a.mouseFromTouch
	a.clearTouchSynth()
	if hadSynth {
		a.pendingPark = true
	}
}

func (a *inputAccum) wantsTick() bool {
	return a.clickHeld || a.touchState == touchFling || a.pendingPark
}

func (a *inputAccum) touchBegin(key uint64, x, y float64) {
	a.touchBeginAt(key, x, y, time.Now())
}

func (a *inputAccum) touchMove(key uint64, x, y float64) {
	a.touchMoveAt(key, x, y, time.Now())
}

func (a *inputAccum) touchEnd(key uint64, x, y float64) {
	a.touchEndAt(key, x, y, time.Now())
}

func (a *inputAccum) touchCancel(key uint64, x, y float64) {
	a.touchCancelAt(key, x, y, time.Now())
}

func (a *inputAccum) touchBeginAt(key uint64, x, y float64, now time.Time) {
	if key == 0 {
		return
	}
	slot := a.findTouchSlot(key)
	if slot < 0 {
		slot = a.findFreeTouchSlot()
		if slot < 0 {
			return
		}
		id := a.allocTouchID()
		a.touchOSKey[slot] = key
		a.touches[slot] = shirei.TouchInfo{
			Active: true,
			Id:     id,
			Pos:    shirei.Vec2{float32(x), float32(y)},
		}
		a.pendingBegan = append(a.pendingBegan, id)
	} else {
		a.touches[slot].Pos = shirei.Vec2{float32(x), float32(y)}
	}

	if a.synthOSKey == 0 && !a.clickHeld && (a.touchState == touchIdle || a.touchState == touchFling) {
		a.synthOSKey = key
		a.stopFling()
		a.clickHeld = false
		a.clickReleaseAt = time.Time{}
		a.pendingPark = false
		a.touchState = touchPending
		pt := shirei.Vec2{float32(x), float32(y)}
		a.touchOrigin = pt
		a.touchLast = pt
		a.touchLastT = now
		a.touchVel = shirei.Vec2{}
		a.mouseFromTouch = true
		a.setPointNoJump(x, y)
	}
}

func (a *inputAccum) touchMoveAt(key uint64, x, y float64, now time.Time) {
	slot := a.findTouchSlot(key)
	if slot < 0 {
		return
	}
	pt := shirei.Vec2{float32(x), float32(y)}
	a.touches[slot].Pos = pt
	if key != a.synthOSKey || a.clickHeld || a.touchState == touchFling {
		return
	}
	if a.touchState == touchPending {
		dx := pt[0] - a.touchOrigin[0]
		dy := pt[1] - a.touchOrigin[1]
		if dx*dx+dy*dy > touchSlop*touchSlop {
			a.touchState = touchScroll
			// Keep MousePoint anchored at touchOrigin so ScrollOnInput targets
			// the container under the finger throughout the drag.
			a.setPointNoJump(float64(a.touchOrigin[0]), float64(a.touchOrigin[1]))
		} else {
			a.setPointNoJump(x, y)
			a.touchLast = pt
			a.touchLastT = now
			return
		}
	}
	if a.touchState == touchScroll {
		a.sampleFingerVel(pt, now)
		d := shirei.Vec2Sub(pt, a.touchLast)
		a.scrollX += float64(-d[0])
		a.scrollY += float64(-d[1])
		a.touchLast = pt
	}
}

func (a *inputAccum) touchEndAt(key uint64, x, y float64, now time.Time) {
	slot := a.findTouchSlot(key)
	if slot < 0 {
		return
	}
	id := a.touches[slot].Id
	a.touches[slot] = shirei.TouchInfo{}
	a.touchOSKey[slot] = 0
	a.pendingEnded = append(a.pendingEnded, id)
	if key != a.synthOSKey {
		return
	}

	switch a.touchState {
	case touchPending:
		a.setPointNoJump(x, y)
		a.buttonDown(shirei.MousePrimary)
		a.clickHeld = true
		a.clickReleaseAt = now.Add(clickHoldDuration)
		a.touchState = touchIdle
		a.synthOSKey = 0
		a.touchVel = shirei.Vec2{}
		a.mouseFromTouch = true
	case touchScroll:
		a.synthOSKey = 0
		if !a.tryStartFling(now) {
			a.touchState = touchIdle
			a.touchVel = shirei.Vec2{}
			a.mouseFromTouch = false
			a.pendingPark = true
		}
	case touchFling:
		a.endFling()
	default:
		a.synthOSKey = 0
		a.mouseFromTouch = false
		a.pendingPark = true
	}
}

func (a *inputAccum) touchCancelAt(key uint64, x, y float64, now time.Time) {
	_ = x
	_ = y
	_ = now
	slot := a.findTouchSlot(key)
	if slot < 0 {
		return
	}
	id := a.touches[slot].Id
	a.touches[slot] = shirei.TouchInfo{}
	a.touchOSKey[slot] = 0
	a.pendingEnded = append(a.pendingEnded, id)
	if key == a.synthOSKey {
		a.clearTouchSynth()
		a.pendingPark = true
	}
}

func (a *inputAccum) sampleFingerVel(pt shirei.Vec2, now time.Time) {
	if a.touchLastT.IsZero() {
		a.touchLastT = now
		return
	}
	dt := float32(now.Sub(a.touchLastT).Seconds())
	if dt <= 0 || dt > 0.1 {
		a.touchLastT = now
		return
	}
	inst := shirei.Vec2{
		(pt[0] - a.touchLast[0]) / dt,
		(pt[1] - a.touchLast[1]) / dt,
	}
	alpha := float32(flingVelAlpha)
	a.touchVel[0] = a.touchVel[0]*(1-alpha) + inst[0]*alpha
	a.touchVel[1] = a.touchVel[1]*(1-alpha) + inst[1]*alpha
	a.touchVel = clampTouchVecLen(a.touchVel, flingMaxSpeed)
	a.touchLastT = now
}

func (a *inputAccum) tryStartFling(now time.Time) bool {
	if !a.touchLastT.IsZero() && now.Sub(a.touchLastT) > flingStaleAfter {
		return false
	}
	v := shirei.Vec2{-a.touchVel[0] * flingBoost, -a.touchVel[1] * flingBoost}
	v = clampTouchVecLen(v, flingMaxSpeed)
	if touchVecLen(v) < flingMinSpeed {
		return false
	}
	a.flingVel = v
	a.flingLastT = now
	a.touchState = touchFling
	a.mouseFromTouch = true
	return true
}

// sample writes one frame of accumulated input into Host and clears edges.
// Call once per rAF tick before RunFrameFn. FrameInput must already be zero
// (core clears it at end of each pass).
func (a *inputAccum) sample() {
	a.sampleAt(time.Now())
}

func (a *inputAccum) sampleAt(now time.Time) {
	// Synthetic tap release after clickHoldDuration. Keep MousePoint inside
	// target for this release frame so widgets see IsHovered() && MouseRelease;
	// afterFrame() parks MousePoint right after RunFrameFn.
	if a.clickHeld && !now.Before(a.clickReleaseAt) {
		a.clickHeld = false
		a.clickReleaseAt = time.Time{}
		a.buttonUp(shirei.MousePrimary)
		a.mouseFromTouch = false
		a.pendingPark = true
	}

	if a.touchState == touchFling {
		dt := float32(now.Sub(a.flingLastT).Seconds())
		if dt < 0 {
			dt = 0
		}
		if dt > 1.0/30.0 {
			dt = 1.0 / 30.0
		}
		a.flingLastT = now
		decay := float32(math.Exp(float64(-flingFriction * dt)))
		a.flingVel[0] *= decay
		a.flingVel[1] *= decay
		a.scrollX += float64(a.flingVel[0] * dt)
		a.scrollY += float64(a.flingVel[1] * dt)
		if touchVecLen(a.flingVel) < flingStopSpeed {
			a.endFling()
		}
	}

	in := shirei.GetInputState()
	fi := shirei.GetFrameInput()

	if a.offscreen {
		in.MousePoint = shirei.Vec2{-1, -1}
	} else {
		np := shirei.Vec2{float32(a.x), float32(a.y)}
		if a.haveLastSample {
			prev := shirei.Vec2{float32(a.lastX), float32(a.lastY)}
			fi.Motion = shirei.Vec2Add(fi.Motion, shirei.Vec2Sub(np, prev))
		}
		a.lastX, a.lastY = a.x, a.y
		a.haveLastSample = true
		in.MousePoint = np
	}
	in.MouseFromTouch = a.mouseFromTouch
	in.Touches = a.touches

	if len(a.pendingBegan) > 0 {
		n := min(len(a.pendingBegan), shirei.MaxTouches)
		copy(fi.TouchesBegan[:n], a.pendingBegan[:n])
		fi.TouchesBeganCount = n
		a.pendingBegan = a.pendingBegan[:0]
	}
	if len(a.pendingEnded) > 0 {
		n := min(len(a.pendingEnded), shirei.MaxTouches)
		copy(fi.TouchesEnded[:n], a.pendingEnded[:n])
		fi.TouchesEndedCount = n
		a.pendingEnded = a.pendingEnded[:0]
	}

	in.Modifiers = a.mods
	in.DownKeys = in.DownKeys[:0]
	for k := range a.downKeys {
		in.DownKeys = append(in.DownKeys, k)
	}
	if a.composing {
		in.Composition = a.composition
		n := len([]rune(a.composition))
		in.CompositionSel = [2]int{n, n}
	} else {
		in.Composition = ""
		in.CompositionSel = [2]int{}
	}

	// Coalesce same-button click+release when both arrive in one tick; when
	// buttons differ, deliver click first and release on the next sample.
	if a.pendingClick && a.pendingRelease && a.clickButton == a.releaseButton {
		fi.Mouse = shirei.MouseClick | shirei.MouseRelease
		in.MouseButton = a.clickButton
		a.pendingClick = false
		a.pendingRelease = false
	} else if a.pendingClick {
		fi.Mouse = shirei.MouseClick
		in.MouseButton = a.clickButton
		a.pendingClick = false
	} else if a.pendingRelease {
		fi.Mouse = shirei.MouseRelease
		in.MouseButton = a.releaseButton
		a.pendingRelease = false
	} else if a.heldMask != 0 {
		switch {
		case a.isHeld(a.lastHeldButton):
			in.MouseButton = a.lastHeldButton
		case a.isHeld(shirei.MousePrimary):
			in.MouseButton = shirei.MousePrimary
		case a.isHeld(shirei.MouseSecondary):
			in.MouseButton = shirei.MouseSecondary
		case a.isHeld(shirei.MouseTertiary):
			in.MouseButton = shirei.MouseTertiary
		}
	}

	if a.scrollX != 0 || a.scrollY != 0 {
		// WheelEvent is already shirei-space: positive deltaY = scroll down
		// (increase ScrollOffset). Do not negate — Cocoa negates AppKit deltas
		// because their sign differs from the web event.
		fi.Scroll = shirei.Vec2{float32(a.scrollX), float32(a.scrollY)}
		a.scrollX, a.scrollY = 0, 0
	}
	if a.pendingKey != 0 {
		fi.Key = a.pendingKey
		a.pendingKey = 0
	}
	if a.pendingText != "" {
		fi.Text = a.pendingText
		a.pendingText = ""
	}
	if len(a.pendingDroppedFiles) > 0 {
		fi.DroppedFiles = append(fi.DroppedFiles, a.pendingDroppedFiles...)
		a.pendingDroppedFiles = nil
	}
}

// afterFrame parks MousePoint after a touch tap release or scroll lift so hover
// does not stick, and requests another frame while touch hold/fling/unhover is active.
func (a *inputAccum) afterFrame() {
	if a.pendingPark && !a.clickHeld && !a.anyHeld() {
		a.pendingPark = false
		a.leave()
		shirei.GetInputState().MousePoint = shirei.Vec2{-1, -1}
		shirei.GetInputState().MouseButton = 0
		shirei.RequestNextFrame()
	}
	if a.wantsTick() {
		shirei.RequestNextFrame()
	}
}

// deliversAsFrameKey reports keys that must appear on FrameInput.Key (not only
// as typed text). Includes Space so hotkeys see KeySpace; printable letters
// without modifiers stay on the text path via beforeinput.
func deliversAsFrameKey(k shirei.KeyCode, mods shirei.Modifiers) bool {
	switch k {
	case shirei.KeyLeft, shirei.KeyRight, shirei.KeyUp, shirei.KeyDown,
		shirei.KeyEnter, shirei.KeyEscape, shirei.KeyHome, shirei.KeyEnd,
		shirei.KeyDeleteBackward, shirei.KeyDeleteForward,
		shirei.KeyPageUp, shirei.KeyPageDown, shirei.KeyTab,
		shirei.KeySpace,
		shirei.KeyF1, shirei.KeyF2, shirei.KeyF3, shirei.KeyF4,
		shirei.KeyF5, shirei.KeyF6, shirei.KeyF7, shirei.KeyF8,
		shirei.KeyF9, shirei.KeyF10, shirei.KeyF11, shirei.KeyF12:
		return true
	}
	// Modifier chords (shortcuts) deliver the letter key.
	if mods&(shirei.ModCtrl|shirei.ModCmd|shirei.ModSuper|shirei.ModAlt) != 0 {
		return k != 0
	}
	return false
}

func shouldPreventBrowserDefault(k shirei.KeyCode, mods shirei.Modifiers) bool {
	// Space is intentionally omitted: preventDefault on keydown suppresses
	// beforeinput " " into the hidden field, so typing a space would fail.
	// Page-scroll on Space when no text field is focused is acceptable.
	switch k {
	case shirei.KeyTab, shirei.KeyEnter,
		shirei.KeyLeft, shirei.KeyRight, shirei.KeyUp, shirei.KeyDown,
		shirei.KeyPageUp, shirei.KeyPageDown, shirei.KeyHome, shirei.KeyEnd:
		return true
	}
	if mods&(shirei.ModCtrl|shirei.ModCmd|shirei.ModSuper) != 0 && isEditShortcutKey(k) {
		return true
	}
	return false
}

func isEditShortcutKey(k shirei.KeyCode) bool {
	switch k {
	case shirei.KeyA, shirei.KeyC, shirei.KeyV, shirei.KeyX, shirei.KeyZ, shirei.KeyY:
		return true
	}
	return false
}
