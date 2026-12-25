package shirei

import "slices"

// CursorShape identifies a standard platform mouse cursor.
// Zero value (CursorDefault) is the standard arrow pointer.
type CursorShape uint8

const (
	CursorDefault    CursorShape = iota // standard arrow
	CursorPointer                       // pointing hand (links, buttons, controls)
	CursorText                          // I-beam (editable/selectable text)
	CursorCrosshair                     // precision crosshair
	CursorMove                          // 4-way move / pan
	CursorGrab                          // open hand (draggable item hover)
	CursorGrabbing                      // closed hand (active drag)
	CursorNotAllowed                    // crossed circle (forbidden action / drop)
	CursorEWResize                      // horizontal resize / column divider (↔)
	CursorNSResize                      // vertical resize / row divider (↕)
	CursorNESWResize                    // diagonal resize (↗↙)
	CursorNWSEResize                    // diagonal resize (↖↘)
	CursorWait                          // blocking busy cursor
	CursorProgress                      // background-busy arrow + spinner

	CursorCount // sentinel for backend lookup tables
)

// SetCursor overrides the resolved cursor shape for the current frame pass
// (last call wins; cleared on each pass). Prefer Attrs(Cursor(...)) /
// ModAttrs(Cursor(...)) for containers so z-order, popups, and active
// capture resolve automatically; use SetCursor for cross-container drags
// (e.g. DragAndDrop), global busy states, or post-child callbacks.
func SetCursor(c CursorShape) {
	ui.cursorOverride = c
	ui.hasCursorOverride = true
}

func resolveFrameCursor() CursorShape {
	if ui.hasCursorOverride {
		return ui.cursorOverride
	}
	if ui.active[MousePrimary] != nil && ui.activeContainer[MousePrimary] != nil {
		return containerCursorChain(ui.activeContainer[MousePrimary])
	}
	mouse := ui.Host.Input.MousePoint
	for _, hoverable := range slices.Backward(ui.hoverables) {
		if RectContainsPoint(hoverable.Rect, mouse) {
			return containerCursorChain(hoverable.Container)
		}
	}
	return CursorDefault
}

func containerCursorChain(c *_Container) CursorShape {
	for ; c != nil; c = c.parent {
		if !c.ClickThrough && (c.cursorSet || c.Cursor != CursorDefault) {
			return c.Cursor
		}
	}
	return CursorDefault
}
