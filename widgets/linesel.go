package widgets

import (
	"strings"
	"unicode/utf8"

	. "go.hasen.dev/shirei"
)

// LinePos is a caret position in a line-addressed text surface: rune Rune
// within line Line. Products map Line to their own storage (TextRing index,
// DiffRow index, …); this type does not know that mapping.
type LinePos struct {
	Line int
	Rune int
}

func linePosLess(a, b LinePos) bool {
	return a.Line < b.Line || (a.Line == b.Line && a.Rune < b.Rune)
}

// LineSelection is a multi-line text range over an abstract line list.
// Pure model: no product identity (not LogView-specific, not Diff-specific).
//
// Callers own layout/virtualization. Typical frame:
//
//  1. LineSelectionFrame(sel, viewHovered, n, lineText) — release, clear, copy
//  2. per visible row: shape text, LineSelection.Hit, paint with LineRange
type LineSelection struct {
	Selecting   bool // mouse is down and dragging
	Anchor      LinePos
	Head        LinePos
	clickStreak int
	baseFrom    LinePos
	baseTo      LinePos
}

// Clear collapses the selection and ends a drag.
func (s *LineSelection) Clear() {
	s.Anchor, s.Head = LinePos{}, LinePos{}
	s.baseFrom, s.baseTo = LinePos{}, LinePos{}
	s.Selecting = false
	s.clickStreak = 0
}

// Empty reports a collapsed (zero-length) selection.
func (s *LineSelection) Empty() bool {
	return s.Anchor == s.Head
}

// Ordered returns the selection endpoints with from ≤ to in document order.
func (s *LineSelection) Ordered() (from, to LinePos) {
	from, to = s.Anchor, s.Head
	if linePosLess(to, from) {
		from, to = to, from
	}
	return
}

// LineRange is the [lo, hi) rune range of line idx covered by the selection.
// runeCount is len([]rune(lineText)) for that line.
func (s *LineSelection) LineRange(idx int, runeCount int) (lo, hi int) {
	from, to := s.Ordered()
	if from == to || idx < from.Line || idx > to.Line {
		return 0, 0
	}
	lo, hi = 0, runeCount
	if idx == from.Line {
		lo = min(from.Rune, runeCount)
	}
	if idx == to.Line {
		hi = min(to.Rune, runeCount)
	}
	return lo, hi
}

// Copy extracts the selected text. line(i) returns the full text of line i;
// n is the line count. Empty selection returns ("", false).
func (s *LineSelection) Copy(n int, line func(i int) string) (string, bool) {
	from, to := s.Ordered()
	if from == to || from.Line >= n {
		return "", false
	}
	to.Line = min(to.Line, n-1)
	var b strings.Builder
	for i := from.Line; i <= to.Line; i++ {
		runes := []rune(line(i))
		lo, hi := s.LineRange(i, len(runes))
		if i > from.Line {
			b.WriteByte('\n')
		}
		if lo < hi {
			b.WriteString(string(runes[lo:hi]))
		}
	}
	return b.String(), true
}

// LineSelectionFrame handles once-per-view input that is independent of rows:
// mouse-up ends a drag; click outside the view clears; Cmd/Ctrl+C copies;
// Escape clears a non-empty selection.
// viewHovered is IsHovered() on the selection's outer container.
func LineSelectionFrame(sel *LineSelection, viewHovered bool, n int, line func(i int) string) {
	LineSelectionFrameFocused(sel, viewHovered, false, n, line)
}

// LineSelectionFrameFocused extends LineSelectionFrame with focus-gated
// PrimaryMod+A (select all) and Escape clearing. Call on the focused viewport
// container (e.g. LargeText's vlistHooks.onViewport).
func LineSelectionFrameFocused(sel *LineSelection, viewHovered, viewFocused bool, n int, line func(i int) string) {
	mouse := GetFrameInput().Mouse
	isPrimary := GetInputState().MouseButton == MousePrimary
	if mouse.Has(MouseRelease) {
		sel.Selecting = false
	}
	if sel.Selecting {
		SetCursor(CursorText)
	}
	if mouse.Has(MouseClick) && isPrimary && !viewHovered {
		hadSel := !sel.Empty()
		sel.Clear()
		if hadSel {
			RequestNextFrame()
		}
	}

	combo := ActiveCombo()
	key := GetFrameInput().Key
	mods := GetInputState().Modifiers

	if combo == Combo(KeyC, PrimaryMod()) || (PrimaryMod() == ModCtrl && key == KeyInsert && mods == ModCtrl) {
		if text, ok := sel.Copy(n, line); ok {
			RequestTextCopy(text)
		}
	} else if viewFocused && combo == Combo(KeyA, PrimaryMod()) && n > 0 {
		lastLen := utf8.RuneCountInString(line(n - 1))
		sel.Anchor = LinePos{0, 0}
		sel.Head = LinePos{n - 1, lastLen}
		sel.Selecting = false
		sel.clickStreak = 0
		RequestNextFrame()
	} else if key == KeyEscape && mods == 0 && !sel.Empty() && (viewFocused || viewHovered) {
		sel.Clear()
		GetFrameInput().Key = KeyCodeNone
		RequestNextFrame()
	}
}

// Hit updates the selection from the mouse against shaped text on line idx.
// Supports single-click drag, double-click word select (+drag), triple-click
// full-line select (+drag), and Shift+click extension. Call only when the hit
// target (row / text box) is hovered. Uses the current container's content rect.
func (s *LineSelection) Hit(idx int, shaped ShapedText) {
	mouse := GetFrameInput().Mouse
	isPrimary := GetInputState().MouseButton == MousePrimary
	if mouse.Has(MouseClick) && !isPrimary {
		return
	}
	pos := LinePos{idx, ComputeCursorIndex(GetContentRect(), GetInputState().MousePoint, Vec2{}, shaped)}
	if mouse.Has(MouseClick) {
		clickCount := GetFrameInput().ClickCount
		shift := GetInputState().Modifiers&ModShift != 0
		s.clickStreak = clickCount
		switch {
		case clickCount >= 3:
			s.baseFrom = LinePos{idx, 0}
			s.baseTo = LinePos{idx, len(shaped.Runes)}
			s.Anchor, s.Head = s.baseFrom, s.baseTo
		case clickCount == 2:
			bounds := clusterBounds(shaped)
			wFrom, wTo := snapWordBounds(shaped.Runes, bounds, pos.Rune)
			s.baseFrom = LinePos{idx, wFrom}
			s.baseTo = LinePos{idx, wTo}
			s.Anchor, s.Head = s.baseFrom, s.baseTo
		default:
			if shift && !s.Empty() {
				s.Head = pos
				s.baseFrom, s.baseTo = s.Anchor, s.Anchor
			} else {
				s.Anchor, s.Head = pos, pos
				s.baseFrom, s.baseTo = pos, pos
			}
		}
		if !mouse.Has(MouseRelease) {
			s.Selecting = true
			SetCursor(CursorText)
		} else {
			s.Selecting = false
		}
	} else if s.Selecting {
		switch {
		case s.clickStreak >= 3:
			pFrom := LinePos{idx, 0}
			pTo := LinePos{idx, len(shaped.Runes)}
			if linePosLess(pFrom, s.baseFrom) {
				s.Anchor, s.Head = s.baseTo, pFrom
			} else if linePosLess(s.baseTo, pTo) {
				s.Anchor, s.Head = s.baseFrom, pTo
			} else {
				s.Anchor, s.Head = s.baseFrom, s.baseTo
			}
		case s.clickStreak == 2:
			bounds := clusterBounds(shaped)
			wFrom, wTo := snapWordBounds(shaped.Runes, bounds, pos.Rune)
			pFrom := LinePos{idx, wFrom}
			pTo := LinePos{idx, wTo}
			if linePosLess(pFrom, s.baseFrom) {
				s.Anchor, s.Head = s.baseTo, pFrom
			} else if linePosLess(s.baseTo, pTo) {
				s.Anchor, s.Head = s.baseFrom, pTo
			} else {
				s.Anchor, s.Head = s.baseFrom, s.baseTo
			}
		default:
			s.Head = pos
		}
		RequestNextFrame()
	}
}

// drawLineSelectionRow paints a single virtualized text row with continuous
// inter-row vertical padding selection glue, shared by LogView and LargeText.
func drawLineSelectionRow(idx int, shaped ShapedText, sel *LineSelection, attrs TextStyleAttrs, vpad f32, selColor Vec4) {
	var selFrom, selTo int
	if sel != nil {
		selFrom, selTo = sel.LineRange(idx, len(shaped.Runes))
		if from, to := sel.Ordered(); from != to && len(shaped.Lines) > 0 {
			lastLine := &shaped.Lines[len(shaped.Lines)-1]
			if idx > from.Line && idx <= to.Line && selTo > 0 {
				w := SelectedPrefixWidth(shaped, selTo)
				Element(Attrs(NoAnimate, FloatVec(Vec2{}), FixSize(w, vpad), BackgroundVec(selColor)))
			}
			if idx >= from.Line && idx < to.Line {
				lastLeading := lastLine.Height - attrs.FontSize
				var blockH f32
				for li := range shaped.Lines {
					blockH += shaped.Lines[li].Height
				}
				blockH = max(blockH-lastLeading, attrs.FontSize)
				Element(Attrs(NoAnimate, FloatVec(Vec2{0, vpad + blockH}),
					FixSize(lastLine.Width, vpad+lastLeading), BackgroundVec(selColor)))
			}
		}
	}
	ShapedTextLayoutStyled(shaped, attrs, selFrom, selTo, selColor)
}

// SelectedPrefixWidth is the advance width of glyphs with rune index < hi on
// the first shaped visual line (LTR). Used to paint inter-row selection gaps
// when lines wrap or have vertical padding.
func SelectedPrefixWidth(shaped ShapedText, hi int) f32 {
	if len(shaped.Lines) == 0 {
		return 0
	}
	var w f32
	for _, seg := range shaped.Lines[0].Segments {
		for _, g := range seg.Glyphs {
			if int(g.Cluster) < hi {
				w += g.XAdvance
			}
		}
	}
	return w
}
