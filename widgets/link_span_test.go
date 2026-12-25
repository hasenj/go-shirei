package widgets

import (
	"strings"
	"testing"

	"go.hasen.dev/shirei"
	. "go.hasen.dev/shirei"
)

func TestInlineLinkSpanHitTestHoverCacheAndDragVsClick(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	ResetInputSession()
	defer ResetInputSession()

	win := Vec2{420, 300}
	sample := "Visit the Shirei documentation page for full details on widgets"
	linkWord := "Shirei documentation"
	from := strings.Index(sample, linkWord)
	to := from + len(linkWord)
	const linkURL = "https://go.hasen.dev/shirei"

	var richId, selId, cardId ContainerId
	var richSt, selSt SelectableTextState
	cardClicks := 0

	view := func() {
		ModAttrs(NoAnimate)
		Container(Attrs(Pad(16), Gap(14), MaxWidth(240)), func() {
			// 1. Non-selectable RichText inside a clickable card: clicking plain text
			// must NOT steal click from card, while clicking the LinkSpan opens URL.
			cardId = Container(Attrs(Pad(6)), func() {
				if PressAction() {
					cardClicks++
				}
				richSt = RichTextExt(sample, RichTextAttrs{
					Style: TextStyle(FontSize(14)),
				}, LinkSpan(from, to, linkURL))
				richId = GetLastId()
			})

			// 2. Selectable RichText with wrapped LinkSpan: click opens URL, drag selects text.
			selSt = RichTextExt(sample, RichTextAttrs{
				Style:      TextStyle(FontSize(14)),
				Selectable: true,
			}, LinkSpan(from, to, linkURL))
			selId = GetLastId()
		})
	}

	step := func(pt Vec2, act MouseAction) FrameOutputData {
		GetHost().WindowSize = win
		GetInputState().MousePoint = pt
		GetInputState().MouseButton = MousePrimary
		GetFrameInput().Mouse = act
		GetFrameInput().ClickCount = 1
		return RunFrameFn(view)
	}

	// Settle geometry.
	step(Vec2{400, 280}, 0)
	step(Vec2{400, 280}, 0)

	richRect := GetScreenRectOf(richId)
	selRect := GetScreenRectOf(selId)
	if richRect.Size[0] <= 0 || selRect.Size[0] <= 0 {
		t.Fatalf("empty rects: rich=%+v sel=%+v", richRect, selRect)
	}

	// Find exact pixel coordinates of a glyph inside the LinkSpan and a glyph in plain "Visit".
	style := DefaultTextStyle()
	style.FontSize = 14
	shaped := ShapeTextMax(sample, style, richRect.Size[0])
	if len(shaped.Lines) < 2 {
		t.Fatalf("expected wrapped multi-line layout, got %d lines (width=%.1f)", len(shaped.Lines), richRect.Size[0])
	}
	flat := ResolveTextSpans(style, []TextSpan{LinkSpan(from, to, linkURL)}, nil)

	// Locate a point on plain text ("Visit") and a point inside the link span.
	var plainPt, linkPt, marginPt Vec2
	foundPlain, foundLink := false, false
	contentRich := GetContentRectOf(richId)
	for dy := float32(4); dy < contentRich.Size[1]; dy += 4 {
		for dx := float32(2); dx < contentRich.Size[0]; dx += 4 {
			p := Vec2{contentRich.Origin[0] + dx, contentRich.Origin[1] + dy}
			tag, rIdx, ok := HitSpan(shaped, contentRich, Vec2{}, p, flat)
			if !foundPlain && !ok && rIdx >= 0 && rIdx < from {
				plainPt = p
				foundPlain = true
			}
			if !foundLink && ok && tag == SpanURL(linkURL) {
				linkPt = p
				foundLink = true
			}
		}
	}
	if !foundPlain || !foundLink {
		t.Fatalf("failed to probe points: foundPlain=%v foundLink=%v", foundPlain, foundLink)
	}

	// HitSpan must NOT hit blank margin past line end.
	marginPt = Vec2{contentRich.Origin[0] + shaped.Lines[0].Width + 12, contentRich.Origin[1] + 6}
	if tag, _, ok := HitSpan(shaped, contentRich, Vec2{}, marginPt, flat); ok || tag != nil {
		t.Fatalf("HitSpan falsely matched blank margin past line end: tag=%v", tag)
	}

	// Hovering plain text keeps CursorDefault and leaves HoveredTag nil.
	plainOut := step(plainPt, 0)
	if plainOut.Cursor != CursorDefault || richSt.HoveredTag != nil {
		t.Fatalf("plain text hover: cursor=%v tag=%v, want CursorDefault / nil", plainOut.Cursor, richSt.HoveredTag)
	}

	// Clicking plain text passes through to the enclosing card!
	step(plainPt, MouseClick)
	step(plainPt, MouseRelease)
	if cardClicks != 1 {
		t.Fatalf("clicking plain text inside RichText stole click from card: cardClicks=%d, want 1", cardClicks)
	}
	_ = cardId

	// Hovering LinkSpan sets CursorPointer, paints hover underline/color, AND hits shapeCache (zero re-shaping)!
	hitsBefore := ShapeStats.Hits
	callsBefore := ShapeStats.Calls
	linkOut := step(linkPt, 0)
	if linkOut.Cursor != CursorPointer {
		t.Fatalf("LinkSpan hover cursor = %v, want CursorPointer", linkOut.Cursor)
	}
	if richSt.HoveredTag != SpanURL(linkURL) {
		t.Fatalf("LinkSpan HoveredTag = %v, want %v", richSt.HoveredTag, SpanURL(linkURL))
	}
	if linkOut.SurfacesHash == plainOut.SurfacesHash {
		t.Fatal("hovering LinkSpan should paint hover underline/color (SurfacesHash unchanged)")
	}
	deltaCalls := ShapeStats.Calls - callsBefore
	deltaHits := ShapeStats.Hits - hitsBefore
	if deltaCalls == 0 || deltaHits != deltaCalls {
		t.Fatalf("render-tier hover on LinkSpan caused shapeCache miss: Calls=+%d Hits=+%d", deltaCalls, deltaHits)
	}

	// Clicking LinkSpan opens URL!
	step(linkPt, MouseClick)
	clickOut := step(linkPt, MouseRelease)
	if clickOut.OpenURL != linkURL {
		t.Fatalf("clicking LinkSpan OpenURL = %q, want %q", clickOut.OpenURL, linkURL)
	}

	// Selectable RichText: locate link point inside selId.
	contentSel := GetContentRectOf(selId)
	contentSel.Origin[1] += shaped.BlockPadTop()
	var selLinkPt Vec2
	foundSelLink := false
	for dy := float32(4); dy < selRect.Size[1]; dy += 4 {
		for dx := float32(2); dx < selRect.Size[0]; dx += 4 {
			p := Vec2{contentSel.Origin[0] + dx, contentSel.Origin[1] + dy}
			if tag, _, ok := HitSpan(shaped, contentSel, Vec2{}, p, flat); ok && tag == SpanURL(linkURL) {
				selLinkPt = p
				foundSelLink = true
				break
			}
		}
		if foundSelLink {
			break
		}
	}
	if !foundSelLink {
		t.Fatal("could not locate LinkSpan point inside selectable RichText")
	}

	// Click on LinkSpan inside Selectable RichText opens URL.
	step(selLinkPt, MouseClick)
	selClickOut := step(selLinkPt, MouseRelease)
	if selClickOut.OpenURL != linkURL {
		t.Fatalf("selectable RichText link click OpenURL = %q, want %q", selClickOut.OpenURL, linkURL)
	}

	// Drag starting on LinkSpan inside Selectable RichText selects text and does NOT open URL!
	step(selLinkPt, MouseClick)
	dragEnd := Vec2{selLinkPt[0] + 45, selLinkPt[1]}
	step(dragEnd, 0)
	dragOut := step(dragEnd, MouseRelease)
	if dragOut.OpenURL != "" {
		t.Fatalf("dragging from LinkSpan must NOT open URL, got %q", dragOut.OpenURL)
	}
	if !selSt.HasSelection || selSt.SelectedText == "" {
		t.Fatalf("dragging from LinkSpan should select text, got selSt=%+v", selSt)
	}

	// Touch tap on LinkSpan inside Selectable RichText opens URL on lift without opening soft keyboard.
	GetInputState().MouseFromTouch = true
	GetInputState().Touches[0] = TouchInfo{Active: true, Id: 42, Pos: selLinkPt}
	step(Vec2{400, 280}, 0)
	if GetHost().WantsKeyboard {
		t.Fatal("touch tap on selectable RichText must not call WantKeyboard()")
	}
	GetInputState().Touches[0] = TouchInfo{}
	touchOut := step(Vec2{400, 280}, 0)
	GetInputState().MouseFromTouch = false
	if touchOut.OpenURL != linkURL {
		t.Fatalf("touch tap lift on LinkSpan OpenURL = %q, want %q", touchOut.OpenURL, linkURL)
	}
}

func TestStandaloneLinkKeyboardDisabledAndAccess(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	ResetInputSession()
	defer ResetInputSession()

	win := Vec2{400, 220}
	const docsURL = "https://go.hasen.dev/shirei"
	var linkId, disabledId, manualId ContainerId
	manualClicks := 0

	view := func() {
		ModAttrs(NoAnimate)
		Container(Attrs(Pad(16), Gap(10)), func() {
			NextAccessName("docs-link")
			Link("Shirei Docs", docsURL)
			linkId = GetLastId()

			NextAccessName("disabled-link")
			LinkExt("Disabled Docs", docsURL, LinkAttrs{Disabled: true})
			disabledId = GetLastId()

			NextAccessName("manual-link")
			if LinkExt("Manual Link", docsURL, LinkAttrs{Manual: true, Underline: LinkUnderlineAlways}) {
				manualClicks++
			}
			manualId = GetLastId()
		})
	}

	step := func(pt Vec2, act MouseAction, key KeyCode) FrameOutputData {
		GetHost().WindowSize = win
		GetInputState().MousePoint = pt
		GetInputState().MouseButton = MousePrimary
		GetFrameInput().Mouse = act
		GetFrameInput().Key = key
		return RunFrameFn(view)
	}

	step(Vec2{380, 200}, 0, 0)
	out := step(Vec2{380, 200}, 0, 0)

	// Verify "link" access role, label, URL value, and disabled state.
	docsNode, ok := QueryContainer("docs-link")
	if !ok {
		t.Fatal("docs-link access node not found")
	}
	if docsNode.Role != "link" || docsNode.Label != "Shirei Docs" || docsNode.Value != docsURL || docsNode.Disabled {
		t.Fatalf("docs-link access = %+v, want role=link label='Shirei Docs' value=%q disabled=false", docsNode, docsURL)
	}
	if docsNode.Actions&(AccessPress|AccessFocus) != (AccessPress | AccessFocus) {
		t.Fatalf("docs-link actions = %v, want AccessPress|AccessFocus", docsNode.Actions)
	}
	disNode, ok := QueryContainer("disabled-link")
	if !ok || disNode.Role != "link" || !disNode.Disabled {
		t.Fatalf("disabled-link access = %+v, want role=link disabled=true", disNode)
	}

	// Hovering disabled link keeps CursorDefault and clicking does not open URL.
	disRect := GetScreenRectOf(disabledId)
	disCenter := Vec2{disRect.Origin[0] + disRect.Size[0]/2, disRect.Origin[1] + disRect.Size[1]/2}
	disHover := step(disCenter, 0, 0)
	if disHover.Cursor != CursorDefault {
		t.Fatalf("disabled Link cursor = %v, want CursorDefault", disHover.Cursor)
	}
	step(disCenter, MouseClick, 0)
	disClick := step(disCenter, MouseRelease, 0)
	if disClick.OpenURL != "" {
		t.Fatalf("disabled Link opened URL %q", disClick.OpenURL)
	}

	// Keyboard Tab -> Enter activates Link and opens URL!
	step(Vec2{380, 200}, 0, KeyTab)
	step(Vec2{380, 200}, 0, 0)
	if !IdHasFocus(linkId) {
		t.Fatal("first Tab should focus docs-link")
	}
	// ProcessButtonEvents activates on key release after key down.
	GetInputState().DownKeys = []KeyCode{KeyEnter}
	step(Vec2{380, 200}, 0, KeyEnter)
	GetInputState().DownKeys = nil
	keyOut := step(Vec2{380, 200}, 0, 0)
	if keyOut.OpenURL != docsURL {
		t.Fatalf("keyboard Enter on Link OpenURL = %q, want %q", keyOut.OpenURL, docsURL)
	}

	// Manual link reports click without calling OpenURL.
	manRect := GetScreenRectOf(manualId)
	manCenter := Vec2{manRect.Origin[0] + manRect.Size[0]/2, manRect.Origin[1] + manRect.Size[1]/2}
	step(manCenter, MouseClick, 0)
	manOut := step(manCenter, MouseRelease, 0)
	if manualClicks != 1 {
		t.Fatalf("manual Link clicks = %d, want 1", manualClicks)
	}
	if manOut.OpenURL != "" {
		t.Fatalf("manual Link must not call OpenURL, got %q", manOut.OpenURL)
	}
	_ = out
}
