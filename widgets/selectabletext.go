package widgets

import (
	"sort"

	. "go.hasen.dev/shirei"
)

// SpanURL is the comparable Tag type produced by LinkSpan / LinkSpanStyled.
// RichText and SelectableText automatically call OpenURL(string(u)) on click
// unless ManualLinks is set.
type SpanURL string

// LinkSpan creates an interactive, hover-underlined URL span styled from
// CurrentColorScheme. Caller mods apply after the default link color so custom
// weights or colors still win.
func LinkSpan(from, to int, url string, mods ...TextStyleFn) TextSpan {
	ls := LinkStyleForScheme(CurrentColorScheme)
	return LinkSpanStyled(from, to, url, ls.Normal, ls.Hovered, mods...)
}

// LinkSpanStyled creates an interactive URL span with explicit literal normal
// and hover HSLA colors (never reads CurrentColorScheme).
func LinkSpanStyled(from, to int, url string, normal, hover Vec4, mods ...TextStyleFn) TextSpan {
	allMods := make([]TextStyleFn, 0, 1+len(mods))
	allMods = append(allMods, TextColorVec(normal))
	allMods = append(allMods, mods...)
	hoverMods := []TextStyleFn{TextUnderline(true)}
	if hover != (Vec4{}) {
		hoverMods = append(hoverMods, TextColorVec(hover))
	}
	return TaggedSpan(from, to, SpanURL(url), allMods...).WithHover(hoverMods...)
}

// SelectableTextStyle supplies literal HSLA selection and focus-ring colors for
// SelectableTextStyled and RichTextStyled. Zero values are transparent; *Styled
// variants never read CurrentColorScheme.
type SelectableTextStyle struct {
	Selection Vec4 // literal HSLA selection highlight; zero = transparent
	FocusRing Vec4 // literal HSLA focus border (drawn only when Focusable && HasVisibleFocus())
}

// SelectableTextStyleForScheme derives read-only selection colors from s.
func SelectableTextStyleForScheme(s ColorScheme) SelectableTextStyle {
	return SelectableTextStyle{
		Selection: s.TextInput.Selection,
		FocusRing: s.FocusRing,
	}
}

// SelectableTextAttrs configures SelectableTextExt / SelectableTextStyled.
type SelectableTextAttrs struct {
	Style       TextStyleAttrs // zero = inherit current container TextStyle()
	Spans       []TextSpan     // optional inline styles / TaggedSpan / LinkSpan
	Focusable   bool           // opt into Tab ring (default false so Tab skips static paragraphs)
	ManualLinks bool           // true = report ClickedTag without auto-calling OpenURL for SpanURL
	MaxWidth    float32        // optional wrap/truncation budget; 0 uses container MaxSize[0] - pad
}

// SelectableTextConfig configures the child-free ProcessSelectableText primitive.
type SelectableTextConfig struct {
	Focusable   bool
	ManualLinks bool
	NoClickSlop float32 // 0 uses default 4pt drag-vs-link threshold
}

// SelectableTextState is one frame's interaction and selection snapshot for
// SelectableText / RichText / ProcessSelectableText.
type SelectableTextState struct {
	HasFocus     bool
	FocusVisible bool
	Hovered      bool
	Active       bool
	Selecting    bool
	HasSelection bool
	SelFrom      int
	SelTo        int
	SelectedText string
	HoveredTag   any
	ClickedTag   any
	Truncated    bool
	Local        Vec2
}

// RichTextAttrs configures RichTextExt / RichTextStyled.
type RichTextAttrs struct {
	Style       TextStyleAttrs // zero = current container TextStyle()
	Selectable  bool           // false = label-like (CursorDefault on plain text); true = SelectableText
	Focusable   bool
	ManualLinks bool // true = return ClickedTag without auto-calling OpenURL for SpanURL
	MaxWidth    float32
}

// Single active read-only text selection per UI world.
type _SelectableTextOwnerKey struct{}

type _SelectableTextState struct {
	owner       ContainerId
	anchor      int
	cursor      int
	selecting   bool
	clickStreak int
	baseFrom    int
	baseTo      int
	pressPt     Vec2
	pressTag    any
	dragMoved   bool
}

func (s *_SelectableTextState) reset() {
	*s = _SelectableTextState{}
}

// snapWordBounds snaps WordRunAt(runes, pos) outward to cluster boundaries so
// multi-rune clusters (ligatures, combining marks, ZWJ emoji) are never split.
func snapWordBounds(runes []rune, bounds []int, pos int) (from, to int) {
	if len(runes) == 0 {
		return 0, 0
	}
	wFrom, wTo := WordRunAt(runes, pos)
	if len(bounds) == 0 {
		return wFrom, wTo
	}
	prevStop := func(p int) int {
		i := sort.SearchInts(bounds, p) - 1
		if i < 0 {
			return 0
		}
		return bounds[i]
	}
	nextStop := func(p int) int {
		i := sort.SearchInts(bounds, p+1)
		if i >= len(bounds) {
			return len(runes)
		}
		return bounds[i]
	}
	if wFrom < wTo {
		wFrom = prevStop(wFrom + 1)
		wTo = nextStop(wTo - 1)
	}
	return wFrom, wTo
}

// paragraphRange returns the [from, to) rune range of the '\n'-delimited
// paragraph containing pos (full text when single-paragraph).
func paragraphRange(runes []rune, pos int) (from, to int) {
	n := len(runes)
	if n == 0 {
		return 0, 0
	}
	p := min(max(pos, 0), n)
	if p == n && n > 0 {
		p = n - 1
	}
	from = p
	for from > 0 && runes[from-1] != '\n' {
		from--
	}
	to = p
	for to < n && runes[to] != '\n' {
		to++
	}
	return from, to
}

// ProcessSelectableText analyzes pointer, touch, and keyboard selection plus
// inline tagged-span clicks on the current container. Strictly child-free:
// callers can ModAttrs before calling ShapedTextLayoutExt.
//
// Never calls WantKeyboard() (no virtual keyboard popup on mobile) and never
// runs an idle caret-blink RequestNextFrame() loop.
func ProcessSelectableText(text string, shaped ShapedText, flat []StyleSpan, cfg SelectableTextConfig) SelectableTextState {
	var st SelectableTextState
	st.Truncated = shaped.Truncated

	id := CurrentId()
	sel := LocalState[_SelectableTextState](_SelectableTextOwnerKey{})
	isOwner := sel.owner == id

	screenRect := GetScreenRect()
	textRect := GetContentRect()
	textRect.Origin[1] += shaped.BlockPadTop()
	hovered := IsHovered()
	pt := GetInputState().MousePoint

	st.Hovered = hovered
	st.Local = Vec2Sub(pt, screenRect.Origin)

	ModAttrs(DefaultCursor(CursorText))
	if cfg.Focusable {
		ModAttrs(Focusable)
		ProcessAccessAction(AccessFocus, false)
	}
	FocusOnClick()
	st.HasFocus = HasFocus()
	st.FocusVisible = HasVisibleFocus()

	slop := cfg.NoClickSlop
	if slop <= 0 {
		slop = 4
	}
	slopSq := slop * slop

	runeLen := len(shaped.Runes)
	mouse := GetFrameInput().Mouse
	isPrimary := GetInputState().MouseButton == MousePrimary

	// Clear ownership when clicking outside or losing focus.
	if isOwner {
		sel.anchor = min(max(sel.anchor, 0), runeLen)
		sel.cursor = min(max(sel.cursor, 0), runeLen)
		sel.baseFrom = min(max(sel.baseFrom, 0), runeLen)
		sel.baseTo = min(max(sel.baseTo, 0), runeLen)
		if (mouse.Has(MouseClick) && isPrimary && !hovered) || (!st.HasFocus && !sel.selecting) {
			hadSel := sel.anchor != sel.cursor
			sel.reset()
			isOwner = false
			if hadSel {
				RequestNextFrame()
			}
		}
	}

	// Hover detection for tagged spans (mouse).
	if hovered && RectContainsPoint(screenRect, pt) && !GetInputState().MouseFromTouch && len(flat) > 0 {
		if tag, _, hit := HitSpan(shaped, textRect, Vec2{}, pt, flat); hit {
			st.HoveredTag = tag
		}
	}

	// Touch tap tracking for tagged spans (without engaging virtual keyboard or mouse drag).
	type touchSpanState struct {
		id   uint32
		tag  any
		pt   Vec2
		over bool
	}
	tp := Use[touchSpanState]("seltext-touch")
	if tp.id != 0 {
		if ti, ok := TouchById(tp.id); ok {
			dx, dy := ti.Pos[0]-tp.pt[0], ti.Pos[1]-tp.pt[1]
			if dx*dx+dy*dy >= slopSq {
				tp.over = false
			} else if tp.over {
				if !RectContainsPoint(screenRect, ti.Pos) {
					tp.over = false
				} else if tag, _, hit := HitSpan(shaped, textRect, Vec2{}, ti.Pos, flat); !hit || tag != tp.tag {
					tp.over = false
				}
			}
			if tp.over {
				st.HoveredTag = tp.tag
			}
		} else {
			if tp.over && tp.tag != nil {
				st.ClickedTag = tp.tag
				RequestNextFrame()
			}
			tp.id, tp.tag, tp.over = 0, nil, false
		}
	}
	if tp.id == 0 && IsTouched() && len(flat) > 0 {
		for _, tid := range TouchingIds(nil) {
			if ti, ok := TouchById(tid); ok && RectContainsPoint(screenRect, ti.Pos) {
				if tag, _, hit := HitSpan(shaped, textRect, Vec2{}, ti.Pos, flat); hit {
					tp.id = tid
					tp.tag = tag
					tp.pt = ti.Pos
					tp.over = true
					st.HoveredTag = tag
					break
				}
			}
		}
	}

	// Desktop mouse gestures: click+drag, double-click word (+drag), triple-click
	// paragraph (+drag), Shift+click extend, and click-vs-drag slop for tagged spans.
	if tp.id == 0 && !GetInputState().MouseFromTouch {
		clickedDown := IsClicked()
		released := PressAction()

		if clickedDown {
			pos := ComputeCursorIndex(textRect, pt, Vec2{}, shaped)
			clickCount := GetFrameInput().ClickCount
			shift := GetInputState().Modifiers&ModShift != 0
			wasOwner := isOwner

			sel.owner = id
			isOwner = true
			sel.pressPt = pt
			sel.dragMoved = false
			sel.clickStreak = clickCount

			switch {
			case clickCount >= 3:
				pFrom, pTo := paragraphRange(shaped.Runes, pos)
				sel.anchor, sel.cursor = pFrom, pTo
				sel.baseFrom, sel.baseTo = pFrom, pTo
				sel.pressTag = nil
			case clickCount == 2:
				bounds := clusterBounds(shaped)
				wFrom, wTo := snapWordBounds(shaped.Runes, bounds, pos)
				sel.anchor, sel.cursor = wFrom, wTo
				sel.baseFrom, sel.baseTo = wFrom, wTo
				sel.pressTag = nil
			default:
				if shift && wasOwner && !ReceivedFocusNow() {
					sel.cursor = pos
					sel.baseFrom, sel.baseTo = sel.anchor, sel.anchor
					sel.pressTag = nil
				} else {
					sel.anchor, sel.cursor = pos, pos
					sel.baseFrom, sel.baseTo = pos, pos
					sel.pressTag = st.HoveredTag
				}
			}
			sel.selecting = !released
			if sel.selecting {
				RequestNextFrame()
			}
		} else if isOwner && IsActive() {
			pos := ComputeCursorIndex(textRect, pt, Vec2{}, shaped)
			if !sel.dragMoved {
				dx, dy := pt[0]-sel.pressPt[0], pt[1]-sel.pressPt[1]
				if dx*dx+dy*dy >= slopSq || (sel.clickStreak <= 1 && pos != sel.baseFrom) {
					sel.dragMoved = true
					sel.pressTag = nil
				}
			}
			switch {
			case sel.clickStreak >= 3:
				pFrom, pTo := paragraphRange(shaped.Runes, pos)
				if pFrom < sel.baseFrom {
					sel.anchor, sel.cursor = sel.baseTo, pFrom
				} else if pTo > sel.baseTo {
					sel.anchor, sel.cursor = sel.baseFrom, pTo
				} else {
					sel.anchor, sel.cursor = sel.baseFrom, sel.baseTo
				}
			case sel.clickStreak == 2:
				bounds := clusterBounds(shaped)
				wFrom, wTo := snapWordBounds(shaped.Runes, bounds, pos)
				if wFrom < sel.baseFrom {
					sel.anchor, sel.cursor = sel.baseTo, wFrom
				} else if wTo > sel.baseTo {
					sel.anchor, sel.cursor = sel.baseFrom, wTo
				} else {
					sel.anchor, sel.cursor = sel.baseFrom, sel.baseTo
				}
			default:
				sel.cursor = pos
			}
			sel.selecting = true
			RequestNextFrame()
		}

		if released && isOwner {
			if sel.pressTag != nil && !sel.dragMoved {
				dx, dy := pt[0]-sel.pressPt[0], pt[1]-sel.pressPt[1]
				if dx*dx+dy*dy < slopSq && st.HoveredTag == sel.pressTag {
					st.ClickedTag = sel.pressTag
					sel.anchor, sel.cursor = sel.baseFrom, sel.baseFrom
				}
			}
			sel.selecting = false
			sel.pressTag = nil
			sel.dragMoved = false
		} else if isOwner && sel.selecting && !IsActive() {
			sel.selecting = false
			sel.pressTag = nil
			sel.dragMoved = false
		}
	}

	// Keyboard shortcuts while focused: Copy, Select All, Escape clear.
	if st.HasFocus {
		combo := ActiveCombo()
		key := GetFrameInput().Key
		mods := GetInputState().Modifiers

		if combo == Combo(KeyC, PrimaryMod()) || (PrimaryMod() == ModCtrl && key == KeyInsert && mods == ModCtrl) {
			if isOwner && sel.anchor != sel.cursor {
				from, to := min(sel.anchor, sel.cursor), max(sel.anchor, sel.cursor)
				RequestTextCopy(string(shaped.Runes[from:to]))
			}
		} else if combo == Combo(KeyA, PrimaryMod()) {
			sel.owner = id
			isOwner = true
			sel.anchor = 0
			sel.cursor = runeLen
			sel.selecting = false
			RequestNextFrame()
		} else if key == KeyEscape && mods == 0 && isOwner && sel.anchor != sel.cursor {
			sel.anchor, sel.cursor = 0, 0
			sel.selecting = false
			GetFrameInput().Key = KeyCodeNone
			RequestNextFrame()
		}
	}

	// Auto-open SpanURL clicks unless ManualLinks is requested.
	if st.ClickedTag != nil && !cfg.ManualLinks {
		if u, ok := st.ClickedTag.(SpanURL); ok && u != "" {
			OpenURL(string(u))
		}
	}

	// Override I-beam with pointer hand when hovering a tagged span without dragging.
	if st.HoveredTag != nil && (!isOwner || !sel.dragMoved) {
		SetCursor(CursorPointer)
	}

	st.Active = IsActive()
	st.Selecting = isOwner && sel.selecting
	if isOwner && sel.anchor != sel.cursor {
		st.SelFrom = min(sel.anchor, sel.cursor)
		st.SelTo = max(sel.anchor, sel.cursor)
		st.HasSelection = true
		st.SelectedText = string(shaped.Runes[st.SelFrom:st.SelTo])
	}

	StampSpanInteraction(st.HoveredTag, st.ClickedTag)
	return st
}

// SelectableText renders read-only flow-sized text that supports mouse drag,
// word/paragraph multi-click selection, and clipboard copy without editing or
// virtual keyboard popups.
func SelectableText(text string, mods ...TextStyleFn) {
	SelectableTextExt(text, SelectableTextAttrs{Style: TextStyle(mods...)})
}

// SelectableTextExt renders themed read-only selectable text with full
// configuration (spans, focusability, truncation budget) and returns its state.
func SelectableTextExt(text string, attrs SelectableTextAttrs) SelectableTextState {
	return SelectableTextStyled(text, attrs, SelectableTextStyleForScheme(CurrentColorScheme))
}

// SelectableTextStyled renders read-only selectable text with explicit literal
// HSLA colors (never reads CurrentColorScheme).
func SelectableTextStyled(text string, attrs SelectableTextAttrs, style SelectableTextStyle) SelectableTextState {
	return richTextStyled(text, RichTextAttrs{
		Style:       attrs.Style,
		Selectable:  true,
		Focusable:   attrs.Focusable,
		ManualLinks: attrs.ManualLinks,
		MaxWidth:    attrs.MaxWidth,
	}, style, attrs.Spans...)
}

// RichText renders inline-styled text with optional clickable TaggedSpan /
// LinkSpan ranges. Clicking a LinkSpan opens its URL automatically.
func RichText(text string, spans ...TextSpan) {
	RichTextExt(text, RichTextAttrs{}, spans...)
}

// RichTextExt renders themed rich text with optional selectability and full
// interaction readback.
func RichTextExt(text string, attrs RichTextAttrs, spans ...TextSpan) SelectableTextState {
	return RichTextStyled(text, attrs, SelectableTextStyleForScheme(CurrentColorScheme), spans...)
}

// RichTextStyled renders rich text with explicit literal selection/focus colors
// (never reads CurrentColorScheme).
func RichTextStyled(text string, attrs RichTextAttrs, style SelectableTextStyle, spans ...TextSpan) SelectableTextState {
	return richTextStyled(text, attrs, style, spans...)
}

func richTextStyled(text string, attrs RichTextAttrs, style SelectableTextStyle, spans ...TextSpan) SelectableTextState {
	textStyle := attrs.Style
	if textStyle == (TextStyleAttrs{}) {
		textStyle = TextStyle()
	}

	if !attrs.Selectable {
		var st SelectableTextState
		run := func() {
			Text(text, textStyle, spans...)
			st.HoveredTag = HoveredSpan()
			st.ClickedTag = ClickedSpan()
			st.Hovered = IdIsHovered(GetLastId())
			if !attrs.ManualLinks {
				if u, ok := st.ClickedTag.(SpanURL); ok && u != "" {
					OpenURL(string(u))
				}
			}
			if textStyle.MaxLines > 0 || textStyle.Overflow != TextOverflowClip || textStyle.NoWrap {
				var maxW float32
				if a := GetAttrs(); a.MaxSize[0] > 0 {
					maxW = max(0, a.MaxSize[0]-PadSize(a.Padding)[0])
				}
				st.Truncated = ShapeTextMax(text, textStyle, maxW, spans...).Truncated
			}
		}
		if attrs.MaxWidth > 0 {
			Container(Attrs(MaxWidth(attrs.MaxWidth)), func() {
				run()
				StampSpanInteraction(st.HoveredTag, st.ClickedTag)
			})
		} else {
			run()
		}
		return st
	}

	var st SelectableTextState
	var boxAttrs AttrSet
	if attrs.MaxWidth > 0 {
		boxAttrs = Attrs(MaxWidth(attrs.MaxWidth))
	} else {
		boxAttrs = Attrs()
	}
	Container(boxAttrs, func() {
		maxW := attrs.MaxWidth
		if maxW <= 0 {
			if a := GetAttrs(); a.MaxSize[0] > 0 {
				maxW = max(0, a.MaxSize[0]-PadSize(a.Padding)[0])
			}
		}

		baseSpans := ResolveTextSpans(textStyle, spans, nil)
		shaped := ShapeTextMaxResolved(text, textStyle, maxW, baseSpans...)
		st = ProcessSelectableText(text, shaped, baseSpans, SelectableTextConfig{
			Focusable:   attrs.Focusable,
			ManualLinks: attrs.ManualLinks,
		})

		paintSpans := baseSpans
		if st.HoveredTag != nil && len(spans) > 0 {
			hoverSpans := ResolveTextSpans(textStyle, spans, st.HoveredTag)
			paintSpans = hoverSpans
			shapeChanged := len(hoverSpans) != len(baseSpans)
			if !shapeChanged {
				for i := range hoverSpans {
					if !SameFontShape(baseSpans[i].Style, hoverSpans[i].Style) {
						shapeChanged = true
						break
					}
				}
			}
			if shapeChanged {
				shaped = ShapeTextMaxResolved(text, textStyle, maxW, hoverSpans...)
			}
		}

		if attrs.Focusable {
			NextAccessRole("text")
			NextAccessEditable(false, len(shaped.Lines) > 1)
			NextAccessLabelDefault(text)
			NextAccessValue(text)
			AssignAccessDefault()
		}

		ShapedTextLayoutExt(shaped, textStyle, ShapedTextLayoutAttrs{
			SelectionFrom:  st.SelFrom,
			SelectionTo:    st.SelTo,
			SelectionColor: style.Selection,
		}, paintSpans...)

		if attrs.Focusable && st.FocusVisible {
			widgetFocusBorder(GetResolvedSize(), 2, style.FocusRing)
		}
	})
	return st
}
