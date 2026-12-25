package widgets

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	. "go.hasen.dev/shirei"
)

// TextEditorFindState holds Find & Replace UI state. Keep an instance in app
// state and pass &state via TextEditorAttrs.Find to control or inspect Find
// from menus/toolbars; when nil, TextEditor keeps per-view state internally.
type TextEditorFindState struct {
	Open        bool
	ReplaceOpen bool
	Query       string
	Replacement string
	Options     TextSearchOptions
	ActiveMatch int // 0-based index into current matches; clamped automatically
}

// TextEditorAttrs configures a document viewport. TextStyle's zero value
// inherits the current style with monospace fonts. By default lines scroll
// horizontally and each logical line occupies one row; set Wrap to soft-wrap
// logical lines to the viewport text width. File I/O and toolbars belong to
// the app.
type TextEditorAttrs struct {
	TextStyle   TextStyleAttrs
	LineNumbers bool
	// ReadOnly blocks user edits, including undo, Replace, and IME commits,
	// while keeping selection, copy, Find, and navigation. It does not restrict
	// document methods.
	ReadOnly    bool
	NoAutoFocus bool
	// Wrap soft-wraps logical lines to the viewport text width and suppresses
	// horizontal scrolling.
	Wrap bool
	// DisableFind opts out of the built-in Cmd/Ctrl+F and Cmd/Ctrl+H overlay.
	DisableFind bool
	// Find supplies caller-owned Find & Replace state. Nil uses per-view state.
	Find *TextEditorFindState
	// GutterView builds a fixed-width slot before the line numbers for each
	// visible line. Its ordinary UI input is independent of text selection.
	GutterWidth float32
	GutterView  func(line int)
	// LineBackground paints the visible row behind its gutter and text.
	LineBackground func(line int) Vec4
	// LineSpans supplies paint-only spans in document rune coordinates. Only
	// color, background, underline and strike apply; font metrics stay fixed.
	LineSpans func(line int, base TextStyleAttrs) []StyleSpan
	// OnPointer runs over the text with a document position, including hover.
	// Returning true consumes that frame's mouse selection input. The callback
	// must not mutate the document or build UI.
	OnPointer func(pos LinePos) bool
}

type textEditorScroll struct {
	line      int
	frac      float32
	subOffset float32
}

type textEditorOpenFind struct {
	replace bool
}

// TextEditorScrollToLine reveals a zero-based line without changing selection
// or focus. viewportFrac places it within the viewport (0 = top, .5 = middle);
// a negative value scrolls only enough to make the line visible. Post before
// rendering the editor. The last request wins, keyed by the document pointer.
func TextEditorScrollToLine(document *TextDocument, line int, viewportFrac float32) {
	if document != nil {
		PostCommand("widgets.TextEditor", document, "scroll-to-line", textEditorScroll{line: line, frac: viewportFrac})
	}
}

// TextEditorOpenFind opens and focuses the built-in Find bar on the next frame.
// If replace is true and the editor is not ReadOnly, Replace controls also open.
func TextEditorOpenFind(document *TextDocument, replace bool) {
	if document != nil {
		PostCommand("widgets.TextEditor", document, "open-find", textEditorOpenFind{replace: replace})
	}
}

// TextEditorState describes this frame's view without exporting the document.
// FirstVisible and LastVisible are inclusive logical line indexes.
type TextEditorState struct {
	HasFocus                  bool
	Changed                   bool
	Scroll                    Vec2
	FirstVisible, LastVisible int
	Caret                     Rect // screen coordinates; may be outside the clipped viewport
}

type textEditorWrapCache struct {
	generation  uint64
	version     uint64
	wrapWidthPx int
	fontSize    float32
	rowCounts   []int32 // 0 = unmeasured; >= 1 = cached visual row count for logical line
}

type textEditorVisRow struct {
	line   int
	topY   float32
	height float32
}

type textEditorFindCache struct {
	valid   bool
	version uint64
	query   string
	opts    TextSearchOptions
	matches []TextMatch
	err     error
}

type textEditorView struct {
	generation, selectionVersion uint64
	started                      bool
	wasWrapped                   bool
	goalX                        float32
	hasGoal                      bool
	preferPrevLineCaret          bool
	maxWidth                     float32
	fontSize                     float32
	blink                        time.Time
	clickCount                   int
	composition                  string
	compositionSel               [2]int
	revealPending                bool
	scrollRequest                *textEditorScroll

	wrapCache textEditorWrapCache
	visRows   []textEditorVisRow

	internalFind    TextEditorFindState
	findCache       textEditorFindCache
	findOrigin      int
	findBarId       ContainerId
	findInputId     ContainerId
	replaceInputId  ContainerId
	focusFindReq    bool
	selectFindReq   bool
	focusReplaceReq bool
}

type textEditorPalette struct {
	input           TextInputStyle
	focusRing       Vec4
	barBg           Vec4
	barBorder       Vec4
	barText         Vec4
	barMuted        Vec4
	dangerText      Vec4
	toggleActiveBg  Vec4
	toggleActiveTxt Vec4
	toggleActiveBdr Vec4
	btnDefault      ButtonStyle
	btnGhost        ButtonStyle
	matchBg         Vec4
	activeMatchBg   Vec4
	activeMatchText Vec4
}

func textEditorSchemePalette() textEditorPalette {
	s := CurrentColorScheme
	elev := SurfaceFor(SurfaceElevated)
	w := s.Tones.Warning.Solid
	return textEditorPalette{
		input:           s.TextInput,
		focusRing:       s.FocusRing,
		barBg:           elev.Background,
		barBorder:       elev.Border,
		barText:         elev.Text,
		barMuted:        s.MutedText,
		dangerText:      s.Tones.Danger.Text,
		toggleActiveBg:  s.Tones.Accent.SoftBg,
		toggleActiveTxt: s.Tones.Accent.Text,
		toggleActiveBdr: s.Tones.Accent.SoftBorder,
		btnDefault:      s.Buttons.Default,
		btnGhost:        s.Buttons.Ghost,
		matchBg:         Vec4{w[0], w[1], w[2], 0.28},
		activeMatchBg:   w,
		activeMatchText: s.Tones.Warning.OnSolid,
	}
}

func textEditorLiteralPalette(style TextInputStyle) textEditorPalette {
	muted := style.Text
	muted[3] *= 0.6
	hoverBg := style.Selection
	if hoverBg[3] > 0.35 {
		hoverBg[3] = 0.35
	}
	pressedBg := style.Selection
	if pressedBg[3] > 0.55 {
		pressedBg[3] = 0.55
	}
	disabledTxt := style.Text
	disabledTxt[3] *= 0.4
	btnDefault := ButtonStyle{
		Normal:   ButtonPaint{Background: style.Background, Text: style.Text, Border: style.Border},
		Hovered:  ButtonPaint{Background: hoverBg, Text: style.Text, Border: style.Border},
		Pressed:  ButtonPaint{Background: pressedBg, Text: style.Text, Border: style.Border},
		Disabled: ButtonPaint{Background: style.Background, Text: disabledTxt, Border: style.Border},
	}
	btnGhost := ButtonStyle{
		Normal:   ButtonPaint{Text: style.Text},
		Hovered:  ButtonPaint{Background: hoverBg, Text: style.Text},
		Pressed:  ButtonPaint{Background: pressedBg, Text: style.Text},
		Disabled: ButtonPaint{Text: disabledTxt},
	}
	activeBg := Vec4{43, 88, 52, 1}
	return textEditorPalette{
		input:           style,
		focusRing:       style.Caret,
		barBg:           style.Background,
		barBorder:       style.Border,
		barText:         style.Text,
		barMuted:        muted,
		dangerText:      Vec4{358, 74, 49, 1},
		toggleActiveBg:  style.Selection,
		toggleActiveTxt: style.Text,
		toggleActiveBdr: style.Caret,
		btnDefault:      btnDefault,
		btnGhost:        btnGhost,
		matchBg:         Vec4{43, 82, 54, 0.28},
		activeMatchBg:   activeBg,
		activeMatchText: ContrastingTextColor(activeBg),
	}
}

func editorWrapWidthPx(w float32) int {
	if w <= 0 {
		return 0
	}
	scale := GetHost().WindowScale
	if scale <= 0 {
		scale = 1
	}
	px := int(w*scale + 0.5)
	if px < 1 {
		px = 1
	}
	return px
}

func (c *textEditorWrapCache) sync(d *TextDocument, wPx int, fontSize float32) {
	n := d.LineCount()
	reset := func() {
		if cap(c.rowCounts) >= n {
			c.rowCounts = c.rowCounts[:n]
			clear(c.rowCounts)
		} else {
			c.rowCounts = make([]int32, n)
		}
		c.generation = d.generation
		c.version = d.version
		c.wrapWidthPx = wPx
		c.fontSize = fontSize
	}
	if len(c.rowCounts) == 0 || c.generation != d.generation || c.wrapWidthPx != wPx || c.fontSize != fontSize {
		reset()
		return
	}
	if c.version == d.version {
		if len(c.rowCounts) != n {
			reset()
		}
		return
	}
	diff := d.version - c.version
	if diff == 0 || diff > uint64(d.deltaLen) || d.deltaLen == 0 {
		reset()
		return
	}
	ringLen := len(d.deltas)
	oldestIdx := (d.deltaHead - d.deltaLen + ringLen) % ringLen
	skip := d.deltaLen - int(diff)
	firstDelta := d.deltas[(oldestIdx+skip)%ringLen]
	if firstDelta.version != c.version+1 {
		reset()
		return
	}
	for k := skip; k < d.deltaLen; k++ {
		dl := d.deltas[(oldestIdx+k)%ringLen]
		if dl.line < 0 || dl.oldLines < 0 || dl.newLines < 0 || dl.line+dl.oldLines > len(c.rowCounts) {
			reset()
			return
		}
		if dl.newLines == dl.oldLines {
			clear(c.rowCounts[dl.line : dl.line+dl.newLines])
			continue
		}
		tailStart := dl.line + dl.oldLines
		tailLen := len(c.rowCounts) - tailStart
		newLen := len(c.rowCounts) + dl.newLines - dl.oldLines
		if newLen > cap(c.rowCounts) {
			next := make([]int32, newLen, max(newLen, cap(c.rowCounts)*2))
			copy(next, c.rowCounts[:dl.line])
			copy(next[dl.line+dl.newLines:], c.rowCounts[tailStart:])
			c.rowCounts = next
		} else {
			old := c.rowCounts
			c.rowCounts = c.rowCounts[:newLen]
			if tailLen > 0 {
				copy(c.rowCounts[dl.line+dl.newLines:], old[tailStart:tailStart+tailLen])
			}
			clear(c.rowCounts[dl.line : dl.line+dl.newLines])
		}
	}
	if len(c.rowCounts) != n {
		reset()
		return
	}
	c.version = d.version
}

// TextEditor edits a persistent document in the available space, with line
// numbers and monospace text. Place it under a parent with a height budget.
func TextEditor(document *TextDocument, style ...TextStyleFn) TextEditorState {
	return TextEditorExt(document, TextEditorAttrs{
		TextStyle: TextStyleWith(TextStyle(Fonts(Monospace...)), style...), LineNumbers: true,
	})
}

// TextEditorExt renders a virtualized document surface. It shares keyboard
// commands, cluster-aware geometry, selection paint, and clipboard operations
// with TextInput; only visible lines and navigation targets are shaped.
// Tab inserts a tab character, displayed at four-space stops; Shift+Tab moves
// focus out of the editor.
func TextEditorExt(d *TextDocument, attrs TextEditorAttrs) (out TextEditorState) {
	return textEditor(d, attrs, textEditorSchemePalette(), ScrollBars)
}

// TextEditorStyled supplies literal document, selection, caret, and scrollbar
// colors. TextStyle controls fonts and size; style.Text supplies the text ink.
func TextEditorStyled(d *TextDocument, attrs TextEditorAttrs, style TextInputStyle, scrollStyle ScrollBarStyle) TextEditorState {
	if attrs.TextStyle.FontSize == 0 {
		attrs.TextStyle = TextStyle(Fonts(Monospace...))
	}
	attrs.TextStyle.TextColor = style.Text
	return textEditor(d, attrs, textEditorLiteralPalette(style), scrollBarWithStyle(scrollStyle))
}

func textEditor(d *TextDocument, attrs TextEditorAttrs, pal textEditorPalette, scrollBar ScrollBarFn) (out TextEditorState) {
	if d == nil {
		return
	}
	style := attrs.TextStyle
	if style.FontSize == 0 {
		style = TextStyle(Fonts(Monospace...))
	}
	style.FontSize *= ComfortScale()
	lineHeight := float32(math.Ceil(float64(max(style.FontSize*1.6, CaretHeightForStyle(style)+4))))
	pad := float32(8)
	customGutter := max(0, attrs.GutterWidth) * ComfortScale()
	gutter := customGutter
	if attrs.LineNumbers {
		gutter += float32(len(fmt.Sprint(d.LineCount()))+2)*style.FontSize*.65 + pad
	}
	findEnabled := !attrs.DisableFind
	colors := pal.input

	// Shared helpers scoped per frame; wrapW is updated once viewport size is known.
	var (
		st          *textEditorView
		find        *TextEditorFindState
		editorId    ContainerId
		composition string
		compSel     [2]int
		wrapW       float32
		revision    uint64
		reveal      bool
	)

	edgePadTop := func(line int) float32 {
		if line == 0 {
			return pad
		}
		return 0
	}
	edgePadBot := func(line int) float32 {
		if line == d.LineCount()-1 {
			return pad
		}
		return 0
	}

	shape := func(line int) textLayout {
		caret := 0
		comp := ""
		if line == d.cursor.Line {
			caret = d.cursor.Rune
			comp = composition
		}
		mw := float32(0)
		if attrs.Wrap {
			mw = wrapW
		}
		return makeTextLayout(d.Line(line), caret, comp, compSel, style, false, mw)
	}

	visualRowCount := func(line int) int {
		if line < 0 || line >= d.LineCount() {
			return 1
		}
		if line == d.cursor.Line && composition != "" {
			return max(1, len(shape(line).displayShaped.Lines))
		}
		if line < len(st.wrapCache.rowCounts) {
			if cnt := st.wrapCache.rowCounts[line]; cnt > 0 {
				return int(cnt)
			}
		}
		shaped := ShapeTextMax(d.Line(line), style, wrapW)
		cnt := max(1, len(shaped.Lines))
		if line < len(st.wrapCache.rowCounts) {
			st.wrapCache.rowCounts[line] = int32(cnt)
		}
		return cnt
	}

	wrappedRowHeight := func(line int) float32 {
		return float32(visualRowCount(line))*lineHeight + edgePadTop(line) + edgePadBot(line)
	}

	refreshFindCache := func() {
		if find.Query == "" {
			st.findCache = textEditorFindCache{valid: true, version: d.Version(), query: "", opts: find.Options}
			return
		}
		if st.findCache.valid && st.findCache.version == d.Version() && st.findCache.query == find.Query && st.findCache.opts == find.Options {
			return
		}
		matches, err := d.FindAll(find.Query, find.Options)
		st.findCache = textEditorFindCache{
			valid:   true,
			version: d.Version(),
			query:   find.Query,
			opts:    find.Options,
			matches: matches,
			err:     err,
		}
	}

	jumpToMatch := func(idx int, size Vec2, scroll Vec2, avail Vec2) {
		matches := st.findCache.matches
		if len(matches) == 0 {
			find.ActiveMatch = 0
			return
		}
		idx = ((idx % len(matches)) + len(matches)) % len(matches)
		find.ActiveMatch = idx
		m := matches[idx]
		startPos := d.position(m.Start)
		endPos := d.position(m.End)
		d.SetSelection(startPos, endPos)
		st.preferPrevLineCaret = false
		st.hasGoal = false

		var subOff float32
		if attrs.Wrap {
			tl := shape(startPos.Line)
			visRow := visualLineIndexForCursorWithAffinity(startPos.Rune, tl.shaped, caretAffinityDefault)
			subOff = edgePadTop(startPos.Line) + float32(visRow)*lineHeight
		}
		findBarClearance := comfort(44)
		if find.ReplaceOpen && !attrs.ReadOnly {
			findBarClearance = comfort(80)
		}
		if !find.Open {
			findBarClearance = 0
		}
		needScroll := true
		if size[1] > 0 {
			if !attrs.Wrap {
				matchY := float32(startPos.Line) * lineHeight
				if matchY >= scroll[1]+findBarClearance && matchY+lineHeight <= scroll[1]+avail[1] {
					needScroll = false
				}
			} else {
				for _, vr := range st.visRows {
					if vr.line == startPos.Line {
						y := vr.topY + subOff
						if y >= scroll[1]+findBarClearance && y+lineHeight <= scroll[1]+size[1]-lineHeight {
							needScroll = false
						}
						break
					}
				}
			}
		}
		if needScroll {
			st.scrollRequest = &textEditorScroll{line: startPos.Line, frac: 0.35, subOffset: subOff}
		}
		reveal = true
		RequestNextFrame()
	}

	stepFindMatch := func(delta int, size Vec2, scroll Vec2, avail Vec2) {
		refreshFindCache()
		if len(st.findCache.matches) == 0 {
			find.ActiveMatch = 0
			return
		}
		if find.ActiveMatch < 0 || find.ActiveMatch >= len(st.findCache.matches) {
			find.ActiveMatch = 0
		}
		jumpToMatch(find.ActiveMatch+delta, size, scroll, avail)
	}

	selectMatchFromOrigin := func(size Vec2, scroll Vec2, avail Vec2) {
		refreshFindCache()
		matches := st.findCache.matches
		if len(matches) == 0 {
			find.ActiveMatch = 0
			return
		}
		idx := sort.Search(len(matches), func(i int) bool { return matches[i].Start >= st.findOrigin })
		if idx >= len(matches) {
			idx = 0
		}
		jumpToMatch(idx, size, scroll, avail)
	}

	replaceOneAction := func(size Vec2, scroll Vec2, avail Vec2) {
		if attrs.ReadOnly || find.Query == "" {
			return
		}
		refreshFindCache()
		matches := st.findCache.matches
		if len(matches) == 0 {
			return
		}
		idx := find.ActiveMatch
		if idx < 0 || idx >= len(matches) {
			idx = 0
		}
		m := matches[idx]
		actualRepl, ok := d.replaceMatch(m, find.Query, find.Replacement, find.Options)
		if !ok {
			return
		}
		d.ReplaceRange(m.Start, m.End, actualRepl)
		afterOffset := m.Start + len(actualRepl)
		st.findOrigin = afterOffset
		refreshFindCache()
		if len(st.findCache.matches) > 0 {
			nextIdx := sort.Search(len(st.findCache.matches), func(i int) bool {
				return st.findCache.matches[i].Start >= afterOffset
			})
			if nextIdx >= len(st.findCache.matches) {
				nextIdx = 0
			}
			jumpToMatch(nextIdx, size, scroll, avail)
		} else {
			find.ActiveMatch = 0
		}
		RequestNextFrame()
	}

	replaceAllAction := func() {
		if attrs.ReadOnly || find.Query == "" {
			return
		}
		count, err := d.ReplaceAll(find.Query, find.Replacement, find.Options)
		if err == nil && count > 0 {
			refreshFindCache()
			find.ActiveMatch = 0
			RequestNextFrame()
		}
	}

	buildLineSpans := func(line int, tl textLayout) []StyleSpan {
		var spans []StyleSpan
		if attrs.LineSpans != nil {
			for _, sp := range attrs.LineSpans(line, style) {
				paint := style
				paint.TextColor, paint.Background = sp.Style.TextColor, sp.Style.Background
				paint.Underline, paint.Strike = sp.Style.Underline, sp.Style.Strike
				paint.UnderlineColor = sp.Style.UnderlineColor
				paint.UnderlineOffset = sp.Style.UnderlineOffset
				paint.UnderlineThickness = sp.Style.UnderlineThickness
				spans = append(spans, StyleSpan{From: tl.DocToDisplay(sp.From), To: tl.DocToDisplay(sp.To), Style: paint})
			}
		}
		if findEnabled && find.Open && find.Query != "" && len(st.findCache.matches) > 0 && line < len(d.starts) {
			lineStart := d.starts[line]
			lineStr := d.Line(line)
			lineEnd := lineStart + len(lineStr)
			matches := st.findCache.matches
			activeIdx := find.ActiveMatch
			if activeIdx < 0 || activeIdx >= len(matches) {
				activeIdx = 0
			}
			i := sort.Search(len(matches), func(i int) bool { return matches[i].End > lineStart })
			var activeSpan *StyleSpan
			for ; i < len(matches); i++ {
				m := matches[i]
				if m.Start >= lineEnd {
					break
				}
				b0 := max(m.Start, lineStart) - lineStart
				b1 := min(m.End, lineEnd) - lineStart
				if b0 >= b1 {
					continue
				}
				r0 := utf8.RuneCountInString(lineStr[:b0])
				r1 := r0 + utf8.RuneCountInString(lineStr[b0:b1])
				dispFrom, dispTo := tl.DocToDisplay(r0), tl.DocToDisplay(r1)
				if i == activeIdx {
					activeStyle := style
					activeStyle.Background = pal.activeMatchBg
					activeStyle.TextColor = pal.activeMatchText
					sp := StyleSpan{From: dispFrom, To: dispTo, Style: activeStyle}
					activeSpan = &sp
				} else {
					matchStyle := style
					matchStyle.Background = pal.matchBg
					spans = append(spans, StyleSpan{From: dispFrom, To: dispTo, Style: matchStyle})
				}
			}
			if activeSpan != nil {
				spans = append(spans, *activeSpan)
			}
		}
		return spans
	}

	// Shared Find shortcut processing (gated on HasFocusWithin so it works from
	// both the editor body and the floating Find bar).
	processFindShortcuts := func(size, scroll, avail Vec2) {
		if !findEnabled || !HasFocusWithin() {
			return
		}
		input := GetFrameInput()
		key := input.Key
		if key == KeyCodeNone {
			return
		}
		mods := GetInputState().Modifiers
		primary := editPrimaryMod()
		switch {
		case key == KeyF && mods == primary:
			find.Open = true
			st.findOrigin = d.offset(d.cursor)
			if out.HasFocus {
				if sel := d.SelectedText(); sel != "" && !strings.ContainsAny(sel, "\r\n") {
					find.Query = sel
				}
			}
			st.focusFindReq = true
			st.selectFindReq = true
			input.Key = KeyCodeNone
			input.Text = ""
			RequestNextFrame()
		case (key == KeyH && mods == primary) || (key == KeyF && mods == primary|ModAlt):
			find.Open = true
			if !attrs.ReadOnly {
				find.ReplaceOpen = true
			}
			st.findOrigin = d.offset(d.cursor)
			if out.HasFocus {
				if sel := d.SelectedText(); sel != "" && !strings.ContainsAny(sel, "\r\n") {
					find.Query = sel
				}
			}
			if !attrs.ReadOnly && st.findInputId != nil && IdHasFocus(st.findInputId) && find.Query != "" {
				st.focusReplaceReq = true
			} else {
				st.focusFindReq = true
				st.selectFindReq = true
			}
			input.Key = KeyCodeNone
			input.Text = ""
			RequestNextFrame()
		case key == KeyEscape && mods == 0 && find.Open && GetInputState().Composition == "":
			find.Open = false
			input.Key = KeyCodeNone
			FocusImmediateOn(editorId)
			RequestNextFrame()
		case ((key == KeyF3 && mods&^ModShift == 0) || (key == KeyG && mods&^ModShift == primary)) && find.Query != "":
			dir := 1
			if mods&ModShift != 0 {
				dir = -1
			}
			stepFindMatch(dir, size, scroll, avail)
			input.Key = KeyCodeNone
			input.Text = ""
		}
	}

	// Shared keyboard command processing when the editor body has focus.
	processEditorKeyboard := func(avail Vec2) {
		if !out.HasFocus {
			return
		}
		if !attrs.ReadOnly {
			WantKeyboard()
		}
		input := GetFrameInput()
		mods := GetInputState().Modifiers
		cmds := decodeEditKeys(input.Key, mods, input.Text, editPrimaryMod(), editKeyOpts{VerticalMotion: true, Newlines: true})
		if !attrs.ReadOnly && input.Key == KeyEnter && mods == 0 {
			input.Key = KeyCodeNone
		}
		if input.Key == KeyTab && mods == 0 && !attrs.ReadOnly {
			cmds = append(cmds, _EditCommand{Op: _EditInsert, Text: "\t"})
		}
		pageSteps := 0
		if (input.Key == KeyPageUp || input.Key == KeyPageDown) && mods&^ModShift == 0 {
			pageSteps = max(1, int(avail[1]/lineHeight)-1)
			op := _EditMoveUp
			if input.Key == KeyPageDown {
				op = _EditMoveDown
			}
			if attrs.Wrap {
				// Handled as a single batched visual-row walk below to avoid
				// re-shaping tall wrapped lines on every step.
				cmds = append(cmds, _EditCommand{Op: op, Extend: mods&ModShift != 0, Pos: pageSteps})
			} else {
				for range pageSteps {
					cmds = append(cmds, _EditCommand{Op: op, Extend: mods&ModShift != 0})
				}
			}
		}
		for _, cmd := range cmds {
			if attrs.ReadOnly {
				switch cmd.Op {
				case _EditInsert, _EditDeleteBackward, _EditDeleteForward, _EditDeleteWordBackward, _EditDeleteWordForward, _EditDeleteToLineStart, _EditDeleteSelection, _EditCut, _EditPaste, _EditUndo, _EditRedo:
					continue
				}
			}
			tl := shape(d.cursor.Line)
			switch cmd.Op {
			case _EditMoveUp, _EditMoveDown:
				if !attrs.Wrap {
					if !st.hasGoal {
						st.goalX = tl.DocCaretPos(d.cursor.Rune, caretAffinityDefault)[0]
						st.hasGoal = true
					}
					line := d.cursor.Line - 1
					if cmd.Op == _EditMoveDown {
						line = d.cursor.Line + 1
					}
					line = min(max(0, line), d.LineCount()-1)
					target := shape(line)
					pos := LinePos{line, computeCursorIndexInText(Vec2{st.goalX, style.FontSize / 2}, target.shaped)}
					anchor := pos
					if cmd.Extend {
						anchor = d.anchor
					}
					d.SetSelection(anchor, pos)
				} else {
					steps := max(1, cmd.Pos)
					aff := tl.drawCaretAffinity(d.cursor.Rune, st.preferPrevLineCaret)
					if !st.hasGoal {
						st.goalX = tl.DocCaretPos(d.cursor.Rune, aff)[0]
						st.hasGoal = true
					}
					curLine := d.cursor.Line
					curTL := tl
					curVisRow := visualLineIndexForCursorWithAffinity(d.cursor.Rune, curTL.shaped, aff)
					for range steps {
						if cmd.Op == _EditMoveUp {
							if curVisRow > 0 {
								curVisRow--
							} else if curLine > 0 {
								curLine--
								curTL = shape(curLine)
								curVisRow = max(0, len(curTL.shaped.Lines)-1)
							} else {
								break
							}
						} else {
							if curVisRow+1 < len(curTL.shaped.Lines) {
								curVisRow++
							} else if curLine+1 < d.LineCount() {
								curLine++
								curTL = shape(curLine)
								curVisRow = 0
							} else {
								break
							}
						}
					}
					y := style.FontSize / 2
					if curVisRow < len(curTL.shaped.Lines) {
						y = lineTop(curVisRow, curTL.shaped) + curTL.shaped.Lines[curVisRow].Height/2
					}
					runeIdx := computeCursorIndexInText(Vec2{st.goalX, y}, curTL.shaped)
					st.preferPrevLineCaret = curVisRow+1 < len(curTL.lineStarts) &&
						runeIdx == curTL.lineStarts[curVisRow+1] && curTL.IsSoftWrapStart(runeIdx)
					pos := LinePos{curLine, runeIdx}
					anchor := pos
					if cmd.Extend {
						anchor = d.anchor
					}
					d.SetSelection(anchor, pos)
				}
			case _EditMoveTo:
				// Decoder MoveTo commands address the document edges.
				pos := LinePos{}
				if cmd.Pos > 0 {
					line := d.LineCount() - 1
					pos = LinePos{line, len([]rune(d.Line(line)))}
				}
				anchor := pos
				if cmd.Extend {
					anchor = d.anchor
				}
				d.SetSelection(anchor, pos)
				st.hasGoal = false
				st.preferPrevLineCaret = false
			default:
				var lineStartsArg []int
				if attrs.Wrap {
					lineStartsArg = tl.lineStarts
					// Honor preferPrevLineCaret for soft-wrap Home / End / DeleteToLineStart.
					if st.preferPrevLineCaret && tl.IsSoftWrapStart(d.cursor.Rune) {
						switch cmd.Op {
						case _EditMoveLineStart:
							if prevStart, ok := tl.PreviousLineStartForSoftWrapStart(d.cursor.Rune); ok {
								pos := LinePos{d.cursor.Line, prevStart}
								anchor := pos
								if cmd.Extend {
									anchor = d.anchor
								}
								d.SetSelection(anchor, pos)
								st.hasGoal = false
								st.preferPrevLineCaret = false
								reveal = true
								st.blink = time.Now()
								continue
							}
						case _EditMoveLineEnd:
							pos := d.cursor
							anchor := pos
							if cmd.Extend {
								anchor = d.anchor
							}
							d.SetSelection(anchor, pos)
							st.hasGoal = false
							reveal = true
							st.blink = time.Now()
							continue
						case _EditDeleteToLineStart:
							if d.anchor == d.cursor {
								if prevStart, ok := tl.PreviousLineStartForSoftWrapStart(d.cursor.Rune); ok {
									a := d.offset(LinePos{d.cursor.Line, prevStart})
									b := d.offset(d.cursor)
									if a < b {
										d.replace(a, b, "", _EditDeleteToLineStart)
									}
									st.hasGoal = false
									st.preferPrevLineCaret = false
									reveal = true
									st.blink = time.Now()
									continue
								}
							}
						}
					}
				}
				prePos := d.cursor
				sourceOp := cmd.Op
				r := d.apply(cmd, tl.bounds, lineStartsArg)
				if r.Copy != "" {
					RequestTextCopy(r.Copy)
				}
				if r.Paste {
					RequestPaste()
				}
				st.hasGoal = false
				st.preferPrevLineCaret = false
				if attrs.Wrap && r.Caret && !r.Edited && (sourceOp == _EditMoveRight || sourceOp == _EditMoveLineEnd) {
					if d.cursor.Line == prePos.Line && d.cursor.Rune >= prePos.Rune && tl.IsSoftWrapStart(d.cursor.Rune) {
						st.preferPrevLineCaret = true
					}
				}
			}
			if cmd.Op != _EditCopy && cmd.Op != _EditPaste {
				reveal = true
				st.blink = time.Now()
			}
		}
	}

	// Shared floating Find & Replace bar overlay drawn inside the editor viewport.
	drawFindBar := func(size, scroll, avail Vec2) {
		if !findEnabled || !find.Open || size[0] < 140 || size[1] < 48 {
			st.findBarId = nil
			st.findInputId = nil
			st.replaceInputId = nil
			return
		}
		refreshFindCache()
		if len(st.findCache.matches) > 0 && (find.ActiveMatch < 0 || find.ActiveMatch >= len(st.findCache.matches)) {
			find.ActiveMatch = 0
		}

		barW := min(comfort(380), max(comfort(200), size[0]-SCROLLBAR_WIDTH-16))
		barX := max(float32(8), size[0]-SCROLLBAR_WIDTH-8-barW)
		barY := float32(8)

		compactLook := DefaultCtrlButtonLook()
		compactLook.PadScale = 0.52
		iconLook := DefaultCtrlButtonLook()
		iconLook.PadScale = 0.45

		toggleStyle := func(active bool) ButtonStyle {
			if !active {
				return pal.btnGhost
			}
			return ButtonStyle{
				Normal:   ButtonPaint{Background: pal.toggleActiveBg, Text: pal.toggleActiveTxt, Border: pal.toggleActiveBdr},
				Hovered:  ButtonPaint{Background: pal.toggleActiveBg, Text: pal.toggleActiveTxt, Border: pal.toggleActiveBdr},
				Pressed:  ButtonPaint{Background: pal.toggleActiveBg, Text: pal.toggleActiveTxt, Border: pal.toggleActiveBdr},
				Disabled: ButtonPaint{Background: pal.toggleActiveBg, Text: pal.barMuted, Border: pal.toggleActiveBdr},
			}
		}

		ContainerWithKey("find-bar", Attrs(
			Float(barX, barY),
			InFront,
			NoAnimate,
			FixWidth(barW),
			Pad2(comfort(6), comfort(8)),
			Gap(comfort(6)),
			Corners(comfort(8)),
			BackgroundVec(pal.barBg),
			BorderWidth(1),
			BorderColorVec(pal.barBorder),
			Cursor(CursorDefault),
			_popupShadow,
		), func() {
			st.findBarId = CurrentId()
			prevQuery := find.Query
			prevOpts := find.Options
			input := GetFrameInput()
			mods := GetInputState().Modifiers
			primary := editPrimaryMod()

			// Row 1: Find controls
			Container(Attrs(Row, Expand, CrossMid, Gap(comfort(4)), NoAnimate), func() {
				if !attrs.ReadOnly {
					ico := IcoChevronRight
					if find.ReplaceOpen {
						ico = IcoChevronDown
					}
					NextAccessLabel("Toggle replace")
					if ButtonStyled("", ButtonAttrs{Icon: ico}, iconLook, pal.btnGhost, pal.focusRing) {
						find.ReplaceOpen = !find.ReplaceOpen
					}
				}

				findAttrs := CtrlTextInputAttrs()
				findAttrs.NoAutoFocus = true
				findAttrs.Placeholder = "Find"
				findAttrs.Invalid = st.findCache.err != nil
				findAttrs.MinWidth = comfort(60)
				TextInputStyled(&find.Query, findAttrs, pal.input, pal.focusRing)
				st.findInputId = GetLastId()
				if st.focusFindReq {
					FocusImmediateOn(st.findInputId)
					if st.selectFindReq && find.Query != "" {
						PostCommand("widgets.TextInput", st.findInputId, "select-all", true)
					}
					st.focusFindReq = false
					st.selectFindReq = false
				}

				NextAccessLabel("Match case")
				if ButtonStyled("Aa", ButtonAttrs{}, compactLook, toggleStyle(find.Options.CaseSensitive), pal.focusRing) {
					find.Options.CaseSensitive = !find.Options.CaseSensitive
				}
				NextAccessLabel("Whole word")
				if ButtonStyled("W", ButtonAttrs{}, compactLook, toggleStyle(find.Options.WholeWord), pal.focusRing) {
					find.Options.WholeWord = !find.Options.WholeWord
				}
				NextAccessLabel("Regular expression")
				if ButtonStyled(".*", ButtonAttrs{}, compactLook, toggleStyle(find.Options.Regex), pal.focusRing) {
					find.Options.Regex = !find.Options.Regex
				}

				if st.findCache.err != nil {
					Label("Invalid", FontSize(comfort(11)), TextColorVec(pal.dangerText), TextNoWrap(true))
				} else if find.Query != "" {
					if len(st.findCache.matches) == 0 {
						Label("0/0", FontSize(comfort(11)), TextColorVec(pal.barMuted), TextNoWrap(true))
					} else {
						Label(fmt.Sprintf("%d/%d", find.ActiveMatch+1, len(st.findCache.matches)), FontSize(comfort(11)), TextColorVec(pal.barMuted), TextNoWrap(true))
					}
				}

				hasMatches := len(st.findCache.matches) > 0
				NextAccessLabel("Previous match")
				if ButtonStyled("", ButtonAttrs{Icon: IcoChevronUp, Disabled: !hasMatches}, iconLook, pal.btnGhost, pal.focusRing) {
					stepFindMatch(-1, size, scroll, avail)
				}
				NextAccessLabel("Next match")
				if ButtonStyled("", ButtonAttrs{Icon: IcoChevronDown, Disabled: !hasMatches}, iconLook, pal.btnGhost, pal.focusRing) {
					stepFindMatch(1, size, scroll, avail)
				}
				NextAccessLabel("Close find")
				if ButtonStyled("", ButtonAttrs{Icon: IcoX}, iconLook, pal.btnGhost, pal.focusRing) {
					find.Open = false
					FocusImmediateOn(editorId)
					RequestNextFrame()
				}
			})

			if find.Query != prevQuery || find.Options != prevOpts {
				selectMatchFromOrigin(size, scroll, avail)
			}

			if st.findInputId != nil && IdHasFocus(st.findInputId) && GetInputState().Composition == "" {
				if input.Key == KeyEnter && mods&^ModShift == 0 {
					dir := 1
					if mods&ModShift != 0 {
						dir = -1
					}
					stepFindMatch(dir, size, scroll, avail)
					input.Key = KeyCodeNone
				}
			}

			// Row 2: Replace controls (hidden when ReadOnly)
			if find.ReplaceOpen && !attrs.ReadOnly {
				Container(Attrs(Row, Expand, CrossMid, Gap(comfort(4)), NoAnimate), func() {
					Element(Attrs(FixSize(comfort(20), 1), ClickThrough, NoAnimate))
					replAttrs := CtrlTextInputAttrs()
					replAttrs.NoAutoFocus = true
					replAttrs.Placeholder = "Replace"
					replAttrs.MinWidth = comfort(60)
					TextInputStyled(&find.Replacement, replAttrs, pal.input, pal.focusRing)
					st.replaceInputId = GetLastId()
					if st.focusReplaceReq {
						FocusImmediateOn(st.replaceInputId)
						st.focusReplaceReq = false
					}

					hasMatches := len(st.findCache.matches) > 0
					if ButtonStyled("Replace", ButtonAttrs{Disabled: !hasMatches}, compactLook, pal.btnDefault, pal.focusRing) {
						replaceOneAction(size, scroll, avail)
					}
					if ButtonStyled("All", ButtonAttrs{Disabled: !hasMatches}, compactLook, pal.btnDefault, pal.focusRing) {
						replaceAllAction()
					}
				})

				if st.replaceInputId != nil && IdHasFocus(st.replaceInputId) && GetInputState().Composition == "" {
					if input.Key == KeyEnter && mods == primary {
						replaceAllAction()
						input.Key = KeyCodeNone
					} else if input.Key == KeyEnter && mods == 0 {
						replaceOneAction(size, scroll, avail)
						input.Key = KeyCodeNone
					}
				}
			} else {
				st.replaceInputId = nil
			}
		})
	}

	// Common per-frame state initialization inside ContainerWithKey(d, ...).
	initViewportState := func() (onFindBar bool) {
		editorId = CurrentId()
		if !attrs.ReadOnly {
			ModAttrs(AcceptTab)
		}
		NextAccessRole("text")
		NextAccessEditable(!attrs.ReadOnly, true)
		AssignAccess()

		st = Use[textEditorView]("text-editor")
		find = attrs.Find
		if find == nil {
			find = &st.internalFind
		}
		reveal = st.revealPending || !st.started || st.generation != d.generation || st.selectionVersion != d.selectionVersion
		if !st.started || st.generation != d.generation || st.fontSize != style.FontSize {
			savedFind := st.internalFind
			*st = textEditorView{
				started:      true,
				generation:   d.generation,
				fontSize:     style.FontSize,
				blink:        time.Now(),
				wasWrapped:   attrs.Wrap,
				internalFind: savedFind,
			}
			find = attrs.Find
			if find == nil {
				find = &st.internalFind
			}
			SetScrollOffset(Vec2{})
			reveal = true
		}
		if st.wasWrapped != attrs.Wrap {
			st.wasWrapped = attrs.Wrap
			st.wrapCache = textEditorWrapCache{}
			st.visRows = st.visRows[:0]
			st.preferPrevLineCaret = false
			st.hasGoal = false
			reveal = true
		}
		if req, ok := TakeCommand[textEditorScroll]("widgets.TextEditor", d, "scroll-to-line"); ok {
			st.scrollRequest = &req
		}
		if cmd, ok := TakeCommand[textEditorOpenFind]("widgets.TextEditor", d, "open-find"); ok && findEnabled {
			find.Open = true
			if cmd.replace && !attrs.ReadOnly {
				find.ReplaceOpen = true
			}
			st.findOrigin = d.offset(d.cursor)
			if sel := d.SelectedText(); sel != "" && !strings.ContainsAny(sel, "\r\n") {
				find.Query = sel
			}
			st.focusFindReq = true
			st.selectFindReq = true
			RequestNextFrame()
		}
		if !attrs.NoAutoFocus {
			AutoFocus()
		}
		onFindBar = findEnabled && find.Open && st.findBarId != nil && IdIsHovered(st.findBarId)
		if !onFindBar {
			FocusOnClick()
		}
		out.HasFocus = HasFocus()
		if ReceivedFocusNow() {
			st.blink = time.Now()
			d.lastOp = _EditNone
		}
		if findEnabled && find.Open {
			refreshFindCache()
		}
		composition = ""
		compSel = [2]int{}
		if out.HasFocus && !attrs.ReadOnly {
			composition = GetInputState().Composition
			compSel = GetInputState().CompositionSel
		}
		if st.composition != composition || st.compositionSel != compSel {
			reveal = true
			st.blink = time.Now()
		}
		st.composition, st.compositionSel = composition, compSel
		revision = d.revision
		return onFindBar
	}

	// Single outer ContainerWithKey(d, ...) preserves ContainerId, focus, and
	// per-view state (Find bar, etc.) seamlessly even when attrs.Wrap toggles live.
	ContainerWithKey(d, Attrs(Viewport, Focusable, NoAnimate, BackgroundVec(colors.Background), Cursor(CursorText)), func() {
		// ---- Unwrapped fast path (exact O(1) arithmetic layout, 2D scroll) ----
		if !attrs.Wrap {
			onFindBar := initViewportState()
			if !onFindBar {
				ScrollOnInput()
			}
			scrollBar()
			scroll := GetScrollOffset()
			size := GetResolvedSize()
			origin := GetScreenRect().Origin
			avail := Vec2{max(1, size[0]-gutter-2*pad-SCROLLBAR_WIDTH), max(1, size[1]-2*pad-SCROLLBAR_WIDTH)}
			mouse := GetInputState().MousePoint
			inside := !onFindBar && mouse[0] >= origin[0]+customGutter && mouse[0] < origin[0]+size[0]-SCROLLBAR_WIDTH && mouse[1] < origin[1]+size[1]-SCROLLBAR_WIDTH

			processFindShortcuts(size, scroll, avail)

			pointerHandled := false
			if attrs.OnPointer != nil && IsHovered() && inside && mouse[0] >= origin[0]+gutter+pad {
				line := min(max(0, int(math.Floor(float64((mouse[1]-origin[1]-pad+scroll[1])/lineHeight)))), d.LineCount()-1)
				tl := shape(line)
				x := mouse[0] - origin[0] - gutter - pad + scroll[0]
				pointerHandled = attrs.OnPointer(LinePos{line, tl.DisplayToDoc(computeCursorIndexInText(Vec2{x, style.FontSize / 2}, tl.displayShaped))})
			}
			if !pointerHandled && (inside || IsActive()) {
				PressAction()
			}
			if !pointerHandled && ((IsClicked() && inside) || (IsActive() && st.clickCount <= 1)) {
				dragging := !IsClicked()
				if dragging {
					for axis := range 2 {
						low := origin[axis] + pad
						high := origin[axis] + size[axis] - pad - SCROLLBAR_WIDTH
						if mouse[axis] < low {
							scroll[axis] -= min(24, low-mouse[axis])
						}
						if mouse[axis] > high {
							scroll[axis] += min(24, mouse[axis]-high)
						}
						scroll[axis] = max(0, scroll[axis])
					}
					RequestNextFrame()
				}
				line := min(max(0, int(math.Floor(float64((mouse[1]-origin[1]-pad+scroll[1])/lineHeight)))), d.LineCount()-1)
				tl := shape(line)
				x := mouse[0] - origin[0] - gutter - pad + scroll[0]
				pos := LinePos{line, tl.DisplayToDoc(computeCursorIndexInText(Vec2{x, style.FontSize / 2}, tl.displayShaped))}
				if IsClicked() {
					st.clickCount = GetFrameInput().ClickCount
				}
				switch {
				case !dragging && st.clickCount >= 3:
					end := LinePos{line, len(tl.shaped.Runes)}
					if line+1 < d.LineCount() {
						end = LinePos{line + 1, 0}
					}
					d.SetSelection(LinePos{line, 0}, end)
				case !dragging && st.clickCount == 2:
					d.SetSelection(pos, pos)
					d.apply(_EditCommand{Op: _EditSelectWord, Pos: pos.Rune}, tl.bounds, nil)
				default:
					anchor := pos
					if dragging || GetInputState().Modifiers&ModShift != 0 {
						anchor = d.anchor
					}
					d.SetSelection(anchor, pos)
				}
				st.hasGoal = false
				st.blink = time.Now()
			}

			processEditorKeyboard(avail)

			if d.revision != revision {
				st.maxWidth = 0
				if findEnabled && find.Open {
					refreshFindCache()
				}
			}
			caretLayout := shape(d.cursor.Line)
			caret := caretLayout.CaretPos(caretLayout.displayCursor, caretAffinityDefault)
			caret[1] = float32(d.cursor.Line) * lineHeight
			st.maxWidth = max(st.maxWidth, caretLayout.ContentSize(style.FontSize)[0]+pad)
			if reveal && size[0] > 0 && size[1] > 0 {
				if caret[0] < scroll[0] {
					scroll[0] = caret[0]
				}
				if caret[0]+2 > scroll[0]+avail[0] {
					scroll[0] = caret[0] + 2 - avail[0]
				}
				if caret[1] < scroll[1] {
					scroll[1] = caret[1]
				}
				if caret[1]+lineHeight > scroll[1]+avail[1] {
					scroll[1] = caret[1] + lineHeight - avail[1]
				}
			}
			if req := st.scrollRequest; req != nil && size[1] > 0 {
				y := float32(min(max(0, req.line), d.LineCount()-1)) * lineHeight
				if req.frac >= 0 {
					scroll[1] = y - min(1, req.frac)*avail[1]
				} else if y < scroll[1] {
					scroll[1] = y
				} else if y+lineHeight > scroll[1]+avail[1] {
					scroll[1] = y + lineHeight - avail[1]
				}
				st.scrollRequest = nil
			}
			scroll[1] = min(max(0, scroll[1]), max(0, float32(d.LineCount())*lineHeight-avail[1]))
			scroll[0] = min(max(0, scroll[0]), max(0, st.maxWidth-avail[0]))
			first := min(d.LineCount()-1, max(0, int(scroll[1]/lineHeight)))
			last := min(d.LineCount()-1, first+int(math.Ceil(float64(size[1]/lineHeight))))
			selection := LineSelection{Anchor: d.anchor, Head: d.cursor}
			from, to := selection.Ordered()
			if gutter > 0 && size[1] > 0 {
				// Non-ClickThrough backdrop keeps IsHovered() true on TextEditor
				// while resetting the cursor over line numbers / gutter space.
				Element(Attrs(Float(0, 0), FixSize(gutter, size[1]), Cursor(CursorDefault), NoAnimate))
			}
			for line := first; line <= last; line++ {
				tl := shape(line)
				width := tl.ContentSize(style.FontSize)[0]
				st.maxWidth = max(st.maxWidth, width+pad)
				y := pad + float32(line)*lineHeight - scroll[1]
				if attrs.LineBackground != nil {
					Element(Attrs(Float(0, y), FixSize(max(0, size[0]-SCROLLBAR_WIDTH), lineHeight), BackgroundVec(attrs.LineBackground(line)), ClickThrough, NoAnimate))
				}
				if attrs.GutterView != nil && customGutter > 0 {
					ContainerWithKey(line, Attrs(Float(0, y), FixSize(customGutter, lineHeight), Cursor(CursorDefault), NoAnimate, Clip), func() {
						attrs.GutterView(line)
					})
				}
				if attrs.LineNumbers {
					muted := style.TextColor
					muted[3] *= .55
					Container(Attrs(Float(customGutter+pad, y), FixSize(gutter-customGutter-pad, lineHeight), Row, MainAlign(AlignEnd), CrossMid, ClickThrough, NoAnimate), func() {
						Label(fmt.Sprint(line+1), FontSize(style.FontSize), Fonts(Monospace...), TextColorVec(muted))
					})
				}
				// A fixed gutter clips horizontally scrolled text independently.
				Container(Attrs(Float(gutter+pad, y), FixSize(max(0, size[0]-gutter-pad-SCROLLBAR_WIDTH), lineHeight), Clip, ClickThrough, NoAnimate), func() {
					lo, hi := selection.LineRange(line, len(tl.shaped.Runes))
					if line >= from.Line && line < to.Line && from != to {
						Element(Attrs(Float(width-scroll[0], 0), FixSize(style.FontSize*.6, lineHeight), BackgroundVec(colors.Selection), ClickThrough, NoAnimate))
					}
					Container(Attrs(Float(-scroll[0], 0), UnsetMaxCross, NoAnimate, ClickThrough), func() {
						if tl.composing {
							lo, hi = tl.DocToDisplay(lo), tl.DocToDisplay(hi)
						}
						spans := buildLineSpans(line, tl)
						ShapedTextLayoutExt(tl.displayShaped, style, ShapedTextLayoutAttrs{
							SelectionFrom: lo, SelectionTo: hi, SelectionColor: colors.Selection, RowHeight: lineHeight,
						}, spans...)
						if tl.composing {
							offset := Vec2{0, -(lineHeight - style.FontSize) / 2}
							drawTextInputUnderlineRows(tl.displayShaped, style.FontSize, lineHeight, offset, tl.compositionFrom, tl.compositionTo, 1, colors.Caret)
							drawTextInputUnderlineRows(tl.displayShaped, style.FontSize, lineHeight, offset, tl.compositionSelFrom, tl.compositionSelTo, 2, colors.Caret)
						}
					})
				})
			}
			SetScrollOffset(scroll)
			Element(Attrs(FixSize(max(size[0], st.maxWidth+gutter+pad*2+SCROLLBAR_WIDTH), float32(d.LineCount())*lineHeight+pad*2+SCROLLBAR_WIDTH), ClickThrough, NoAnimate))
			pos := Vec2{pad + gutter + caret[0] - scroll[0], pad + caret[1] - scroll[1] + (lineHeight-style.FontSize)/2}
			caretH := CaretHeightForStyle(style)
			out.Caret = Rect{Origin: Vec2Add(origin, pos), Size: Vec2{1, max(style.FontSize, caretH)}}
			if out.HasFocus {
				GetHost().CaretPos = Vec2Add(out.Caret.Origin, Vec2{0, out.Caret.Size[1]})
				GetHost().CaretHeight = out.Caret.Size[1]
				GetHost().CompositionPos = GetHost().CaretPos
				if composition != "" {
					anchor := caretLayout.CaretPos(caretLayout.compositionFrom, caretAffinityDefault)
					GetHost().CompositionPos[0] = origin[0] + pad + gutter + anchor[0] - scroll[0]
				}
				alpha := float32(1)
				if !GetHost().HeadlessRender && time.Since(st.blink) < 5*time.Second {
					RequestNextFrame()
					if int(time.Since(st.blink)/(600*time.Millisecond))%2 == 1 {
						alpha = 0
					}
				}
				if GetHost().WindowFocused && pos[0] >= gutter+pad {
					color := colors.Caret
					color[3] *= alpha
					Element(Attrs(FloatVec(pos), FixSizeVec(out.Caret.Size), BackgroundVec(color), ClickThrough, NoAnimate))
				}
			}

			drawFindBar(size, scroll, avail)
			out.Changed = d.revision != revision
			st.selectionVersion = d.selectionVersion
			st.revealPending = reveal && (size[0] <= 0 || size[1] <= 0)
			out.Scroll = scroll
			out.FirstVisible = first
			out.LastVisible = last
			return
		}

		// ---- Wrapped mode: variable-height virtualization via VirtualListView ----
		var (
			caretLayout   textLayout
			caretAff      caretAffinity
			caretSubX     float32
			caretSubY     float32
			caretLineDocY float32
			caretLineSeen bool
			viewportOrig  Vec2
			viewportAvail Vec2
			scrollYOut    float32
			firstVisOut   int
			lastVisOut    int
		)

		hitLineWrapped := func(mouseY, originY, scrollY float32) (line int, localY float32) {
			n := d.LineCount()
			if n <= 0 {
				return 0, 0
			}
			docY := mouseY - originY + scrollY
			if docY <= 0 {
				return 0, docY
			}
			if len(st.visRows) > 0 {
				first := st.visRows[0]
				last := st.visRows[len(st.visRows)-1]
				if docY < first.topY {
					curLine := first.line
					curTop := first.topY
					for curLine > 0 && curTop > docY {
						curLine--
						curTop -= wrappedRowHeight(curLine)
					}
					return curLine, docY - curTop
				}
				if docY >= last.topY+last.height {
					curLine := last.line
					curTop := last.topY
					curH := last.height
					for curLine+1 < n && curTop+curH <= docY {
						curTop += curH
						curLine++
						curH = wrappedRowHeight(curLine)
					}
					return curLine, docY - curTop
				}
				idx := sort.Search(len(st.visRows), func(i int) bool {
					return st.visRows[i].topY+st.visRows[i].height > docY
				})
				if idx >= len(st.visRows) {
					idx = len(st.visRows) - 1
				}
				row := st.visRows[idx]
				return row.line, docY - row.topY
			}
			var y float32
			for i := 0; i < n; i++ {
				h := wrappedRowHeight(i)
				if y+h > docY || i == n-1 {
					return i, docY - y
				}
				y += h
			}
			return n - 1, 0
		}

		hitPointWrapped := func(mouse Vec2, origin Vec2, scrollY float32) (pos LinePos, tl textLayout, preferPrev bool) {
			line, localY := hitLineWrapped(mouse[1], origin[1], scrollY)
			tl = shape(line)
			topPad := edgePadTop(line)
			visRow := 0
			if nLines := len(tl.displayShaped.Lines); nLines > 1 {
				visRow = min(max(0, int(math.Floor(float64((localY-topPad)/lineHeight)))), nLines-1)
			}
			yInShaped := style.FontSize / 2
			if visRow < len(tl.displayShaped.Lines) {
				yInShaped = lineTop(visRow, tl.displayShaped) + tl.displayShaped.Lines[visRow].Height/2
			}
			localX := mouse[0] - origin[0] - gutter - pad
			dispIdx := computeCursorIndexInText(Vec2{localX, yInShaped}, tl.displayShaped)
			docIdx := tl.DisplayToDoc(dispIdx)
			if visRow+1 < len(tl.lineStarts) && docIdx == tl.lineStarts[visRow+1] && tl.IsSoftWrapStart(docIdx) {
				preferPrev = true
			}
			return LinePos{line, docIdx}, tl, preferPrev
		}

		hooks := vlistHooks{
			suppressScroll: func() bool {
				if !findEnabled {
					return false
				}
				v := Use[textEditorView]("text-editor")
				f := attrs.Find
				if f == nil {
					f = &v.internalFind
				}
				return f.Open && v.findBarId != nil && IdIsHovered(v.findBarId)
			},
			onViewport: func() {
				onFindBar := initViewportState()
				size := GetResolvedSize()
				viewportOrig = GetScreenRect().Origin
				usableW := max(0, size[0]-SCROLLBAR_WIDTH)
				wrapW = max(1, usableW-gutter-2*pad)
				st.wrapCache.sync(d, editorWrapWidthPx(wrapW), style.FontSize)

				scroll := GetScrollOffset()
				if scroll[0] != 0 {
					scroll[0] = 0
					SetScrollOffset(scroll)
				}
				viewportAvail = Vec2{wrapW, max(1, size[1]-2*pad)}
				mouse := GetInputState().MousePoint
				inside := !onFindBar && mouse[0] >= viewportOrig[0]+customGutter && mouse[0] < viewportOrig[0]+size[0]-SCROLLBAR_WIDTH && mouse[1] < viewportOrig[1]+size[1]

				processFindShortcuts(size, scroll, viewportAvail)

				pointerHandled := false
				if attrs.OnPointer != nil && IsHovered() && inside && mouse[0] >= viewportOrig[0]+gutter+pad {
					pos, _, _ := hitPointWrapped(mouse, viewportOrig, scroll[1])
					pointerHandled = attrs.OnPointer(pos)
				}
				if !pointerHandled && (inside || IsActive()) {
					PressAction()
				}
				if !pointerHandled && ((IsClicked() && inside) || (IsActive() && st.clickCount <= 1)) {
					dragging := !IsClicked()
					if dragging {
						low := viewportOrig[1] + pad
						high := viewportOrig[1] + size[1] - pad
						if mouse[1] < low {
							scroll[1] = max(0, scroll[1]-min(24, low-mouse[1]))
							SetScrollOffset(Vec2{0, scroll[1]})
						} else if mouse[1] > high {
							scroll[1] += min(24, mouse[1]-high)
							SetScrollOffset(Vec2{0, scroll[1]})
						}
						RequestNextFrame()
					}
					pos, tl, pref := hitPointWrapped(mouse, viewportOrig, scroll[1])
					if IsClicked() {
						st.clickCount = GetFrameInput().ClickCount
					}
					switch {
					case !dragging && st.clickCount >= 3:
						end := LinePos{pos.Line, len(tl.shaped.Runes)}
						if pos.Line+1 < d.LineCount() {
							end = LinePos{pos.Line + 1, 0}
						}
						d.SetSelection(LinePos{pos.Line, 0}, end)
						st.preferPrevLineCaret = false
					case !dragging && st.clickCount == 2:
						d.SetSelection(pos, pos)
						d.apply(_EditCommand{Op: _EditSelectWord, Pos: pos.Rune}, tl.bounds, tl.lineStarts)
						st.preferPrevLineCaret = false
					default:
						anchor := pos
						if dragging || GetInputState().Modifiers&ModShift != 0 {
							anchor = d.anchor
						}
						d.SetSelection(anchor, pos)
						st.preferPrevLineCaret = pref
					}
					st.hasGoal = false
					st.blink = time.Now()
				}

				processEditorKeyboard(viewportAvail)

				// Re-sync wrap cache after any keyboard edit or Find shortcut before
				// VirtualListView measures rows this frame.
				st.wrapCache.sync(d, editorWrapWidthPx(wrapW), style.FontSize)
				if d.revision != revision && findEnabled && find.Open {
					refreshFindCache()
				}

				caretLayout = shape(d.cursor.Line)
				caretAff = caretAffinityDefault
				if composition == "" {
					caretAff = caretLayout.drawCaretAffinity(d.cursor.Rune, st.preferPrevLineCaret)
				}
				caretVisRow := visualLineIndexForCursorWithAffinity(caretLayout.displayCursor, caretLayout.displayShaped, caretAff)
				caretSubX = caretLayout.CaretPos(caretLayout.displayCursor, caretAff)[0]
				caretSubY = edgePadTop(d.cursor.Line) + float32(caretVisRow)*lineHeight

				if req := st.scrollRequest; req != nil && size[1] > 0 {
					reqLine := min(max(0, req.line), d.LineCount()-1)
					if req.frac >= 0 {
						vlistScrollToIndexSubAt(d, reqLine, req.subOffset, req.frac)
					} else {
						vlistScrollIntoViewSubRect(d, reqLine, req.subOffset, lineHeight)
					}
					st.scrollRequest = nil
				} else if reveal && size[0] > 0 && size[1] > 0 {
					vlistScrollIntoViewSubRect(d, d.cursor.Line, caretSubY, lineHeight)
				}

				// Prepare fresh visible row map for this frame's build loop.
				st.visRows = st.visRows[:0]
				caretLineSeen = false
			},
			onRow: func(index int, topY, height f32) {
				st.visRows = append(st.visRows, textEditorVisRow{line: index, topY: topY, height: height})
				if index == d.cursor.Line {
					caretLineDocY = topY
					caretLineSeen = true
				}
			},
			afterViewport: func(size Vec2) {
				settled := GetScrollOffset()
				caretY := float32(-lineHeight)
				if caretLineSeen {
					caretY = caretLineDocY + caretSubY - settled[1]
				} else if len(st.visRows) > 0 && d.cursor.Line > st.visRows[len(st.visRows)-1].line {
					caretY = size[1] + lineHeight
				}
				pos := Vec2{pad + gutter + caretSubX, caretY + (lineHeight-style.FontSize)/2}
				caretH := CaretHeightForStyle(style)
				out.Caret = Rect{Origin: Vec2Add(viewportOrig, pos), Size: Vec2{1, max(style.FontSize, caretH)}}
				if out.HasFocus {
					GetHost().CaretPos = Vec2Add(out.Caret.Origin, Vec2{0, out.Caret.Size[1]})
					GetHost().CaretHeight = out.Caret.Size[1]
					GetHost().CompositionPos = GetHost().CaretPos
					if composition != "" {
						anchorVisRow := visualLineIndexForCursorWithAffinity(caretLayout.compositionFrom, caretLayout.displayShaped, caretAffinityDefault)
						anchorX := caretLayout.CaretPos(caretLayout.compositionFrom, caretAffinityDefault)[0]
						anchorY := caretY + float32(anchorVisRow-visualLineIndexForCursorWithAffinity(caretLayout.displayCursor, caretLayout.displayShaped, caretAff))*lineHeight
						GetHost().CompositionPos = Vec2Add(viewportOrig, Vec2{pad + gutter + anchorX, anchorY + (lineHeight-style.FontSize)/2 + out.Caret.Size[1]})
					}
					alpha := float32(1)
					if !GetHost().HeadlessRender && time.Since(st.blink) < 5*time.Second {
						RequestNextFrame()
						if int(time.Since(st.blink)/(600*time.Millisecond))%2 == 1 {
							alpha = 0
						}
					}
					if GetHost().WindowFocused && caretLineSeen && pos[1]+out.Caret.Size[1] > 0 && pos[1] < size[1] {
						color := colors.Caret
						color[3] *= alpha
						Element(Attrs(FloatVec(pos), FixSizeVec(out.Caret.Size), BackgroundVec(color), ClickThrough, NoAnimate))
					}
				}

				drawFindBar(size, settled, viewportAvail)
				out.Changed = d.revision != revision
				st.selectionVersion = d.selectionVersion
				st.revealPending = reveal && (size[0] <= 0 || size[1] <= 0)
			},
		}

		virtualListBody(d, VirtualListAttrs{
			ItemCount: d.LineCount(),
			ItemKey:   func(idx int) any { return idx },
			ItemHeight: func(idx int, width f32) f32 {
				wrapW = max(1, width-gutter-2*pad)
				st.wrapCache.sync(d, editorWrapWidthPx(wrapW), style.FontSize)
				return wrappedRowHeight(idx)
			},
			ItemView: func(line int, width f32) {
				wrapW = max(1, width-gutter-2*pad)
				tl := shape(line)
				topPad := edgePadTop(line)
				botPad := edgePadBot(line)
				visRows := max(1, len(tl.displayShaped.Lines))
				textAreaH := float32(visRows) * lineHeight
				rowH := textAreaH + topPad + botPad
				selection := LineSelection{Anchor: d.anchor, Head: d.cursor}
				from, to := selection.Ordered()

				Container(Attrs(FixSize(width, rowH), ClickThrough, NoAnimate), func() {
					if attrs.LineBackground != nil {
						Element(Attrs(Float(0, topPad), FixSize(width, textAreaH), BackgroundVec(attrs.LineBackground(line)), ClickThrough, NoAnimate))
					}
					if gutter > 0 {
						Element(Attrs(Float(0, 0), FixSize(gutter, rowH), Cursor(CursorDefault), NoAnimate))
					}
					if attrs.GutterView != nil && customGutter > 0 {
						ContainerWithKey(line, Attrs(Float(0, topPad), FixSize(customGutter, lineHeight), Cursor(CursorDefault), NoAnimate, Clip), func() {
							attrs.GutterView(line)
						})
					}
					if attrs.LineNumbers {
						muted := style.TextColor
						muted[3] *= .55
						Container(Attrs(Float(customGutter+pad, topPad), FixSize(gutter-customGutter-pad, lineHeight), Row, MainAlign(AlignEnd), CrossMid, ClickThrough, NoAnimate), func() {
							Label(fmt.Sprint(line+1), FontSize(style.FontSize), Fonts(Monospace...), TextColorVec(muted))
						})
					}
					Container(Attrs(Float(gutter+pad, topPad), FixSize(wrapW, textAreaH), Clip, ClickThrough, NoAnimate), func() {
						lo, hi := selection.LineRange(line, len(tl.shaped.Runes))
						if line >= from.Line && line < to.Line && from != to {
							lastVis := max(0, len(tl.displayShaped.Lines)-1)
							var lastW float32
							if len(tl.displayShaped.Lines) > 0 {
								lastW = tl.displayShaped.Lines[lastVis].Width
							}
							Element(Attrs(Float(lastW, float32(lastVis)*lineHeight), FixSize(style.FontSize*.6, lineHeight), BackgroundVec(colors.Selection), ClickThrough, NoAnimate))
						}
						if tl.composing {
							lo, hi = tl.DocToDisplay(lo), tl.DocToDisplay(hi)
						}
						spans := buildLineSpans(line, tl)
						ShapedTextLayoutExt(tl.displayShaped, style, ShapedTextLayoutAttrs{
							SelectionFrom: lo, SelectionTo: hi, SelectionColor: colors.Selection, RowHeight: lineHeight,
						}, spans...)
						if tl.composing {
							offset := Vec2{0, -(lineHeight - style.FontSize) / 2}
							drawTextInputUnderlineRows(tl.displayShaped, style.FontSize, lineHeight, offset, tl.compositionFrom, tl.compositionTo, 1, colors.Caret)
							drawTextInputUnderlineRows(tl.displayShaped, style.FontSize, lineHeight, offset, tl.compositionSelFrom, tl.compositionSelTo, 2, colors.Caret)
						}
					})
				})
			},
			ContentWidth:    0,
			AvgSampleTop:    32,
			AvgSampleBottom: 32,
			KeyboardScroll:  false,
			OutScrollOffset: &scrollYOut,
			OutFirstVisible: &firstVisOut,
			OutLastVisible:  &lastVisOut,
		}, scrollBar, hooks)

		out.Scroll = Vec2{0, scrollYOut}
		out.FirstVisible = firstVisOut
		out.LastVisible = lastVisOut
	})
	return
}
