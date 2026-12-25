//go:build linux || (darwin && x11darwin)

package x11backend

import (
	"github.com/jezek/xgb/xproto"
	"go.hasen.dev/shirei"
)

// Standard X11 cursorfont.h glyph indices (mask glyph is glyph+1).
var x11CursorGlyph = [shirei.CursorCount]uint16{
	shirei.CursorDefault:    68,  // XC_left_ptr
	shirei.CursorPointer:    60,  // XC_hand2
	shirei.CursorText:       152, // XC_xterm
	shirei.CursorCrosshair:  34,  // XC_crosshair
	shirei.CursorMove:       52,  // XC_fleur
	shirei.CursorGrab:       58,  // XC_hand1
	shirei.CursorGrabbing:   58,  // XC_hand1
	shirei.CursorNotAllowed: 0,   // XC_X_cursor
	shirei.CursorEWResize:   108, // XC_sb_h_double_arrow
	shirei.CursorNSResize:   116, // XC_sb_v_double_arrow
	shirei.CursorNESWResize: 136, // XC_top_right_corner
	shirei.CursorNWSEResize: 134, // XC_top_left_corner
	shirei.CursorWait:       150, // XC_watch
	shirei.CursorProgress:   150, // XC_watch
}

var (
	cursorFont       xproto.Font
	cursorFontOpen   bool
	cursorFontFailed bool
	cursorIDs        [shirei.CursorCount]xproto.Cursor
)

func ensureX11Cursor(shape shirei.CursorShape) xproto.Cursor {
	if X == nil {
		return 0
	}
	if shape >= shirei.CursorCount {
		shape = shirei.CursorDefault
	}
	if cid := cursorIDs[shape]; cid != 0 {
		return cid
	}
	if cursorFontFailed {
		return 0
	}
	if !cursorFontOpen {
		fid, err := xproto.NewFontId(X)
		if err != nil {
			cursorFontFailed = true
			return 0
		}
		if err := xproto.OpenFontChecked(X, fid, 6, "cursor").Check(); err != nil {
			cursorFontFailed = true
			return 0
		}
		cursorFont = fid
		cursorFontOpen = true
	}
	cid, err := xproto.NewCursorId(X)
	if err != nil {
		return 0
	}
	glyph := x11CursorGlyph[shape]
	xproto.CreateGlyphCursor(X, cid, cursorFont, cursorFont, glyph, glyph+1,
		0, 0, 0, 0xffff, 0xffff, 0xffff)
	cursorIDs[shape] = cid
	return cid
}

func applyWindowCursor(w *windowState, shape shirei.CursorShape) {
	if w == nil || w.win == 0 {
		return
	}
	if w.haveLastCursor && shape == w.lastCursor {
		return
	}
	if cid := ensureX11Cursor(shape); cid != 0 {
		xproto.ChangeWindowAttributes(X, w.win, xproto.CwCursor, []uint32{uint32(cid)})
	}
	w.lastCursor = shape
	w.haveLastCursor = true
}

func releaseCursors() {
	if X == nil {
		return
	}
	for i, cid := range cursorIDs {
		if cid != 0 {
			xproto.FreeCursor(X, cid)
			cursorIDs[i] = 0
		}
	}
	if cursorFontOpen {
		xproto.CloseFont(X, cursorFont)
		cursorFont = 0
		cursorFontOpen = false
	}
	cursorFontFailed = false
}
