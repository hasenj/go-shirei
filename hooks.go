package shirei

var frameCleanups []func()
var frameStarts []func()
var sessionResets []func()

// RegisterFrameStart registers a callback on the active window's UI thread,
// before frame construction and its settling passes. Register during setup.
// Callbacks may apply native window state but must not build UI or nest frames.
func RegisterFrameStart(fn func()) {
	frameStarts = append(frameStarts, fn)
}

// RegisterFrameCleanup registers a callback after UI construction and queued
// popups on every frame pass, including settling passes. Register during setup.
// Callbacks clear transient builder state; they must not build UI.
func RegisterFrameCleanup(fn func()) {
	frameCleanups = append(frameCleanups, fn)
}

// RegisterSessionReset registers a callback run by ResetInputSession to clear
// ephemeral per-UI interaction state (e.g. tooltip hover timers, open context menus).
func RegisterSessionReset(fn func()) {
	sessionResets = append(sessionResets, fn)
}

// hooks allow UI builders to associate custom (arbitrary) state with the current view

// HookEntryKey identifies a piece of hooked side data by the object it is
// attached to and a caller-supplied item key.
type HookEntryKey struct {
	Data    any // container id
	ItemKey any
}

// Use returns a pointer to per-container state of type T, keyed by itemKey and
// retained across frames on the current container's identity node. It is
// zero-valued on first use (and re-initialized after any frame in which it went
// untouched). This is Shirei's React-like local component state; use
// UseWithInit to supply a custom initializer.
func Use[T any](itemKey any) *T {
	return UseWithInit[T](itemKey, nil)
}

func UseWithDefault[T any](itemKey any, initial T) *T {
	var initFn = func() *T {
		v := new(T)
		*v = initial
		return v
	}
	return UseWithInit(itemKey, initFn)
}

// UI hook state lives on the container's identity node (stage 3; see
// identity.go). Retention is prune-per-frame, preserving the old double-
// buffered map's semantics: a slot is live if it was used last frame (or
// created this frame); one full unused frame and it reads as absent, so
// the next use re-initializes it.
func UseWithInit[T any](itemKey any, initFn func() *T) *T {
	n := ui.current.node
	slot, found := n.hooks[itemKey] // nil-map read is safe
	if found && slot.frame >= ui.FrameNumber-1 {
		slot.frame = ui.FrameNumber
		n.hooks[itemKey] = slot
		return slot.value.(*T)
	}

	var newValue any
	if initFn != nil {
		newValue = initFn()
	} else {
		newValue = new(T)
	}
	if n.hooks == nil {
		n.hooks = make(map[any]hookSlot)
	}
	n.hooks[itemKey] = hookSlot{value: newValue, frame: ui.FrameNumber}
	return newValue.(*T)
}

// data hooks, unlike ui hooks, do not disappear when you don't use them in a frame
var dataHooks = make(map[HookEntryKey]any)

// UseData attaches side state of type T to an arbitrary object, keyed by the
// (data, itemKey) pair. Unlike Use, data hooks persist whether or not they are
// touched each frame; call DeleteHookedData to release one.
func UseData[T any](data any, itemKey any) *T {
	var key = HookEntryKey{Data: data, ItemKey: itemKey}
	value, found := dataHooks[key]
	if !found {
		newValue := new(T)
		value = newValue
		dataHooks[key] = value
	}
	return value.(*T)
}

// DeleteHookedData releases the data-hook state that UseData created for the
// given (data, itemKey) pair.
func DeleteHookedData(data any, itemKey any) {
	var key = HookEntryKey{Data: data, ItemKey: itemKey}
	delete(dataHooks, key)
}
