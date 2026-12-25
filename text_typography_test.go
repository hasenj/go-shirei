package shirei

import (
	"math"
	"strings"
	"testing"
)

func TestLineHeightAndLineGapSpacingCacheAndHitSpan(t *testing.T) {
	base := requireTextShaping(t)
	base.FontSize = 14
	ResetInputSession()
	defer ResetInputSession()

	sample := "The quick brown fox jumps over the lazy dog and visits Shirei documentation today"
	linkWord := "Shirei documentation"
	from := strings.Index(sample, linkWord)
	to := from + len(linkWord)
	const maxW float32 = 160

	nat := ShapeTextMax(sample, base, maxW)
	if len(nat.Lines) < 3 {
		t.Fatalf("expected >= 3 wrapped lines at width %.0f, got %d", maxW, len(nat.Lines))
	}

	// Changing LineHeight / LineGap must hit unwrappedCache (zero HarfBuzz re-shaping)
	// and produce distinct shapeCache entries (including LineHeight(2) vs LineGap(2)).
	stMult := TextStyleWith(base, LineHeight(1.6))
	stGap := TextStyleWith(base, LineGap(10))
	stBoth := TextStyleWith(base, LineHeight(1.5), LineGap(6))
	stMult2 := TextStyleWith(base, LineHeight(2))
	stGap2 := TextStyleWith(base, LineGap(2))

	shapeHitsBefore := ShapeStats.ShapeHits
	shMult := ShapeTextMax(sample, stMult, maxW)
	shGap := ShapeTextMax(sample, stGap, maxW)
	shBoth := ShapeTextMax(sample, stBoth, maxW)
	shMult2 := ShapeTextMax(sample, stMult2, maxW)
	shGap2 := ShapeTextMax(sample, stGap2, maxW)
	if got := ShapeStats.ShapeHits - shapeHitsBefore; got != 5 {
		t.Fatalf("LineHeight/LineGap changes caused HarfBuzz re-shaping: ShapeHits=+%d, want +5", got)
	}

	if math.Abs(float64(shMult.Lines[0].Height-nat.Lines[0].Height*1.6)) > 0.05 {
		t.Fatalf("LineHeight(1.6) height = %.2f, want %.2f", shMult.Lines[0].Height, nat.Lines[0].Height*1.6)
	}
	if math.Abs(float64(shGap.Lines[0].Height-(nat.Lines[0].Height+10))) > 0.05 {
		t.Fatalf("LineGap(10) height = %.2f, want %.2f", shGap.Lines[0].Height, nat.Lines[0].Height+10)
	}
	if math.Abs(float64(shBoth.Lines[0].Height-(nat.Lines[0].Height*1.5+6))) > 0.05 {
		t.Fatalf("LineHeight(1.5)+LineGap(6) height = %.2f, want %.2f", shBoth.Lines[0].Height, nat.Lines[0].Height*1.5+6)
	}
	if math.Abs(float64(shMult2.Lines[0].Height-shGap2.Lines[0].Height)) < 1.0 {
		t.Fatalf("LineHeight(2) and LineGap(2) collided in shapeCache: %.2f vs %.2f",
			shMult2.Lines[0].Height, shGap2.Lines[0].Height)
	}

	// Sub-1.0 LineHeight must clamp >= lineEm so leading never goes negative.
	stTiny := TextStyleWith(base, LineHeight(0.2))
	shTiny := ShapeTextMax(sample, stTiny, maxW)
	for i, line := range shTiny.Lines {
		if line.Height < line.lineEm-0.01 {
			t.Fatalf("tiny LineHeight line %d: height %.2f < lineEm %.2f", i, line.Height, line.lineEm)
		}
	}

	// HitSpan and rendered block height must agree under LineHeight(1.6) + LineGap(8).
	stSpaced := TextStyleWith(base, LineHeight(1.6), LineGap(8))
	span := TaggedSpan(from, to, "docs", TextColor(210, 80, 45, 1))
	var blockId ContainerId
	var hoveredTag any
	scope := new(int)
	view := func() {
		ModAttrs(NoAnimate)
		ContainerWithKey(scope, Attrs(MaxWidth(maxW), Pad(8)), func() {
			Text(sample, stSpaced, span)
			blockId = GetLastId()
			hoveredTag = HoveredSpan()
		})
	}
	ui.Host.WindowSize = Vec2{300, 400}
	RunFrameFn(view)
	RunFrameFn(view)

	// Block height with spacing must exceed natural height by (lines-1)*delta.
	natSize := Measure(Vec2{maxW, 400}, func() {
		Container(Attrs(MaxWidth(maxW), Pad(8)), func() {
			Text(sample, base)
		})
	})
	spacedRect := GetScreenRectOf(blockId)
	if spacedRect.Size[1] <= natSize[1]+20 {
		t.Fatalf("spaced block height %.1f did not grow over natural %.1f", spacedRect.Size[1], natSize[1])
	}

	// Probe the wrapped link span on a later line via HitSpan + live hover.
	shapedSpaced := ShapeTextMax(sample, stSpaced, maxW-16)
	flat := ResolveTextSpans(stSpaced, []TextSpan{span}, nil)
	contentRect := GetContentRectOf(blockId)
	var hitPt Vec2
	found := false
	// Walk every line to locate a point inside the tagged span on line >= 1.
	var lineY = contentRect.Origin[1]
	for li, line := range shapedSpaced.Lines {
		if li > 0 {
			var x = contentRect.Origin[0]
			for _, st := range line.stamps {
				if int(st.Cluster) >= from && int(st.Cluster) < to && st.Advance > 0 {
					hitPt = Vec2{x + st.Advance*0.5, lineY + line.lineEm*0.5}
					found = true
					break
				}
				x += st.Advance
			}
			if found {
				break
			}
		}
		lineY += line.Height
	}
	if !found {
		t.Fatal("could not locate tagged span glyph on wrapped line >= 1")
	}
	if tag, _, ok := HitSpan(shapedSpaced, contentRect, Vec2{}, hitPt, flat); !ok || tag != "docs" {
		t.Fatalf("HitSpan at %v = (%v, %v), want (docs, true)", hitPt, tag, ok)
	}
	ui.Host.Input.MousePoint = hitPt
	RunFrameFn(view)
	if hoveredTag != "docs" {
		t.Fatalf("HoveredSpan() on spaced multi-line text = %v, want docs", hoveredTag)
	}

	// Ruby + LineHeight must never drop below lineEm (base + rubyTop).
	rubySample := Ruby("勉強", "べんきょう") + "します。"
	shRuby := ShapeText(rubySample, TextStyleWith(base, LineHeight(1.5), LineGap(4)))
	if len(shRuby.Lines) == 0 || shRuby.Lines[0].Height < shRuby.Lines[0].lineEm {
		t.Fatalf("ruby LineHeight invalid: %+v", shRuby.Lines)
	}
}

func TestUnderlineColorOffsetThicknessHoverAndClipClearance(t *testing.T) {
	base := requireTextShaping(t)
	base.FontSize = 18
	ResetInputSession()
	defer ResetInputSession()

	vermilion := Vec4{8, 85, 52, 1}
	blue := Vec4{215, 80, 50, 1}
	scope := new(int)

	// 1. Base-style custom underline inside a tight default-Clip parent:
	//    surface must have exact vermilion color, 2.5pt thickness, +5pt offset,
	//    AND pixels must render unclipped in RenderToImage!
	var boxId ContainerId
	baseView := func() {
		ModAttrs(NoAnimate)
		ContainerWithKey(scope, Attrs(Background(0, 0, 100, 1), Pad(4)), func() {
			// Tight clipped parent around the label (Attrs() has Clip: true by default).
			boxId = Container(Attrs(), func() {
				Label("Hello World",
					FontSize(18),
					TextColor(0, 0, 10, 1),
					TextUnderline(true),
					UnderlineColorVec(vermilion),
					UnderlineOffset(5),
					UnderlineThickness(2.5),
				)
			})
		})
	}

	ui.Host.WindowSize = Vec2{240, 80}
	out := RunFrameFn(baseView)

	var ulSurf Surface
	foundUL := false
	for i := range out.Surfaces {
		s := out.Surfaces[i]
		if s.Color1 == vermilion && s.GlyphRunCount == 0 && s.Rect.Size[0] > 10 {
			ulSurf = s
			foundUL = true
			break
		}
	}
	if !foundUL {
		t.Fatal("vermilion underline surface not emitted for base-style Label")
	}
	if math.Abs(float64(ulSurf.Rect.Size[1]-2.5)) > 0.01 {
		t.Fatalf("underline thickness = %.2f, want 2.5", ulSurf.Rect.Size[1])
	}
	boxRect := GetScreenRectOf(boxId)
	ulBottom := ulSurf.Rect.Origin[1] + ulSurf.Rect.Size[1]
	boxBottom := boxRect.Origin[1] + boxRect.Size[1]
	if ulBottom > boxBottom+0.01 {
		t.Fatalf("offset underline bottom %.2f exceeds clipped parent bottom %.2f (would be shaved!)", ulBottom, boxBottom)
	}

	// Compare offset Y against a default-offset underline at the same position.
	var defULY float32
	defOut := RunFrameFn(func() {
		ModAttrs(NoAnimate)
		ContainerWithKey(scope, Attrs(Background(0, 0, 100, 1), Pad(4)), func() {
			Container(Attrs(), func() {
				Label("Hello World", FontSize(18), TextColor(0, 0, 10, 1), TextUnderline(true), UnderlineColorVec(vermilion))
			})
		})
	})
	for i := range defOut.Surfaces {
		s := &defOut.Surfaces[i]
		if s.Color1 == vermilion && s.GlyphRunCount == 0 && s.Rect.Size[0] > 10 {
			defULY = s.Rect.Origin[1]
			break
		}
	}
	if math.Abs(float64((ulSurf.Rect.Origin[1]-defULY)-5.0)) > 0.05 {
		t.Fatalf("UnderlineOffset(5) delta Y = %.2f, want 5.0", ulSurf.Rect.Origin[1]-defULY)
	}

	// Render with SoftRenderer via RenderToImage and confirm vermilion pixels are actually visible (not clipped)!
	img := RenderToImage(240, 80, baseView)
	ui.Host.WindowScale = 1
	redPixels := 0
	yMin := int(math.Floor(float64(ulSurf.Rect.Origin[1] * HeadlessScale)))
	yMax := int(math.Ceil(float64(ulBottom * HeadlessScale)))
	for y := max(0, yMin); y < min(img.Bounds().Dy(), yMax+1); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			c := img.RGBAAt(x, y)
			if c.R > 180 && c.G < 100 && c.B < 100 {
				redPixels++
			}
		}
	}
	if redPixels < 100 {
		t.Fatalf("expected vermilion underline pixels rendered unclipped, found only %d", redPixels)
	}

	// 2. Per-span hover override of UnderlineColor/Offset/Thickness:
	//    must hit shapeCache (zero HarfBuzz re-shaping) AND keep container height stable!
	hoverScope := new(int)
	var textId ContainerId
	hoverSpan := TaggedSpan(0, 5, "word", TextColor(0, 0, 10, 1)).
		WithHover(TextUnderline(true), UnderlineColorVec(blue), UnderlineOffset(4), UnderlineThickness(2))
	hoverView := func() {
		ModAttrs(NoAnimate)
		ContainerWithKey(hoverScope, Attrs(Pad(8)), func() {
			Text("Hello world", TextStyle(FontSize(18)), hoverSpan)
			textId = GetLastId()
		})
	}
	ui.Host.Input.MousePoint = Vec2{230, 70}
	RunFrameFn(hoverView)
	idleOut := RunFrameFn(hoverView)
	idleRect := GetScreenRectOf(textId)

	// Hover over "Hello" and verify shapeCache hits == calls, height unchanged, blue 2pt underline painted.
	ui.Host.Input.MousePoint = Vec2{idleRect.Origin[0] + 10, idleRect.Origin[1] + 9}
	callsBefore, hitsBefore := ShapeStats.Calls, ShapeStats.Hits
	hoverOut := RunFrameFn(hoverView)
	hoverRect := GetScreenRectOf(textId)

	if dCalls, dHits := ShapeStats.Calls-callsBefore, ShapeStats.Hits-hitsBefore; dCalls == 0 || dHits != dCalls {
		t.Fatalf("underline hover override caused re-shape: Calls=+%d Hits=+%d", dCalls, dHits)
	}
	if math.Abs(float64(hoverRect.Size[1]-idleRect.Size[1])) > 0.01 {
		t.Fatalf("hover underline caused vertical layout shift: idle=%.2f hover=%.2f", idleRect.Size[1], hoverRect.Size[1])
	}
	if hoverOut.SurfacesHash == idleOut.SurfacesHash {
		t.Fatal("hovering span did not paint hover underline")
	}
	foundBlue := false
	for i := range hoverOut.Surfaces {
		s := &hoverOut.Surfaces[i]
		if s.Color1 == blue && s.GlyphRunCount == 0 && math.Abs(float64(s.Rect.Size[1]-2.0)) < 0.01 {
			foundBlue = true
			break
		}
	}
	if !foundBlue {
		t.Fatal("expected 2pt blue hover underline surface on hovered TaggedSpan")
	}
}

func TestCJKKinsokuWrappingEllipsisSpansAndRuby(t *testing.T) {
	waitForFontScan(t)
	base := requireTextShaping(t)
	base.FontSize = 16
	ui.Host.WindowScale = 1

	lineRunes := func(line *ShapedTextLine, runes []rune) []rune {
		var out []rune
		for _, seg := range line.Segments {
			for _, gl := range seg.Glyphs {
				if c := int(gl.Cluster); c >= 0 && c < len(runes) {
					out = append(out, runes[c])
				}
			}
		}
		return out
	}

	samples := []struct {
		name string
		text string
	}{
		{"periods_commas_quotes", "これは「テスト」です。次の文章、続きます。さらに「日本語」の例です。"},
		{"small_kana_prolonged_iter", "ちょっと待ってください。コーヒーを飲みながら日々々ゆっくり話しましょう。"},
		{"chained_brackets", "彼女は（「すごい」と言った）。そして「次」「最後」へ進んだ。"},
		{"kanji_hiragana_mix", "今日はとても良い天気ですね。公園を散歩して、美味しいパンを買いました。"},
	}

	for _, tc := range samples {
		t.Run(tc.name, func(t *testing.T) {
			unwrapped := ShapeText(tc.text, base)
			if len(unwrapped.Lines) == 0 || unwrapped.Lines[0].Width <= 0 {
				t.Skip("no CJK glyph metrics available")
			}
			fullW := unwrapped.Lines[0].Width
			origGlyphs := 0
			for _, seg := range unwrapped.Lines[0].Segments {
				origGlyphs += len(seg.Glyphs)
			}
			// Sweep many wrap widths (from ~4 chars up to ~16 chars) so every
			// punctuation/bracket/small-kana lands right on a wrap boundary.
			for w := float32(72); w < fullW; w += 7 {
				wrapped := ShapeTextMax(tc.text, base, w)
				totalGlyphs := 0
				prevFirst := -1
				for li := range wrapped.Lines {
					line := &wrapped.Lines[li]
					if line.Width > w+0.5 {
						t.Fatalf("w=%.0f line %d: width %.2f exceeds budget %.2f", w, li, line.Width, w)
					}
					if line.firstCluster <= prevFirst {
						t.Fatalf("w=%.0f line %d: firstCluster %d <= prev %d", w, li, line.firstCluster, prevFirst)
					}
					prevFirst = line.firstCluster
					for _, seg := range line.Segments {
						totalGlyphs += len(seg.Glyphs)
					}
					lr := lineRunes(line, wrapped.Runes)
					if len(lr) == 0 {
						continue
					}
					if li > 0 && isKinsokuNoLineStart(lr[0]) {
						t.Fatalf("w=%.0f line %d started with gyoto kinsoku %q: line=%q", w, li, lr[0], string(lr))
					}
					if li < len(wrapped.Lines)-1 && isKinsokuNoLineEnd(lr[len(lr)-1]) {
						t.Fatalf("w=%.0f line %d ended with gyomatsu kinsoku %q: line=%q", w, li, lr[len(lr)-1], string(lr))
					}
				}
				if totalGlyphs != origGlyphs {
					t.Fatalf("w=%.0f totalGlyphs=%d != origGlyphs=%d", w, totalGlyphs, origGlyphs)
				}
			}
		})
	}

	// Targeted exact-boundary checks where greedy wrapping WOULD violate kinsoku.
	exactWidth := func(s string) float32 {
		sh := ShapeText(s, base)
		if len(sh.Lines) == 0 {
			return 0
		}
		return sh.Lines[0].Width
	}
	if w := exactWidth("今日は天気です"); w > 0 {
		sh := ShapeTextMax("今日は天気です。", base, w+2)
		if len(sh.Lines) != 2 {
			t.Fatalf("period wrap: got %d lines, want 2", len(sh.Lines))
		}
		if got := string(lineRunes(&sh.Lines[1], sh.Runes)); got != "す。" {
			t.Fatalf("period wrap line 1 = %q, want %q", got, "す。")
		}
	}
	if w := exactWidth("これは「"); w > 0 {
		sh := ShapeTextMax("これは「テスト」", base, w+2)
		if len(sh.Lines) < 2 {
			t.Fatalf("open-quote wrap: got %d lines, want >= 2", len(sh.Lines))
		}
		if got0 := string(lineRunes(&sh.Lines[0], sh.Runes)); got0 != "これは" {
			t.Fatalf("open-quote wrap line 0 = %q, want %q (「 must not orphan at line end)", got0, "これは")
		}
		if got1 := lineRunes(&sh.Lines[1], sh.Runes); len(got1) == 0 || got1[0] != '「' {
			t.Fatalf("open-quote wrap line 1 = %q, want prefix 「", string(got1))
		}
	}
	if w := exactWidth("あいうえお"); w > 0 {
		sh := ShapeTextMax("あいうえおっかきく", base, w+2)
		if len(sh.Lines) < 2 {
			t.Fatalf("small-kana wrap: got %d lines, want >= 2", len(sh.Lines))
		}
		if got0 := string(lineRunes(&sh.Lines[0], sh.Runes)); got0 != "あいうえ" {
			t.Fatalf("small-kana wrap line 0 = %q, want %q", got0, "あいうえ")
		}
		if got1 := string(lineRunes(&sh.Lines[1], sh.Runes)); !strings.HasPrefix(got1, "おっ") {
			t.Fatalf("small-kana wrap line 1 = %q, want prefix おっ", got1)
		}
	}
	if w := exactWidth("「テスト」"); w > 0 {
		sh := ShapeTextMax("「テスト」。", base, w+2)
		if len(sh.Lines) != 2 {
			t.Fatalf("chained close-quote+period wrap: got %d lines, want 2", len(sh.Lines))
		}
		if got1 := string(lineRunes(&sh.Lines[1], sh.Runes)); got1 != "ト」。" {
			t.Fatalf("chained close-quote+period line 1 = %q, want %q", got1, "ト」。")
		}
	}

	// Pathological all-kinsoku runs wider than maxWidth must terminate cleanly and fit budget.
	for _, patho := range []string{"。。。。。。。。。。", "「「「「「「「「「「"} {
		sh := ShapeTextMax(patho, base, 60)
		if len(sh.Lines) < 2 {
			t.Fatalf("pathological %q expected >= 2 lines, got %d (w=%.2f segs=%d)", patho, len(sh.Lines), sh.Lines[0].Width, len(sh.Lines[0].Segments))
		}
		for li, line := range sh.Lines {
			if line.Width > 60.5 {
				t.Fatalf("pathological %q line %d width %.2f > 60", patho, li, line.Width)
			}
		}
	}

	// Kinsoku + MaxLines(2) + TextEllipsis: line 0 respects kinsoku, line 1 ellipsizes cleanly.
	ellText := "これは「テスト」です。次の文章も長く続きますので省略されます。"
	ellStyle := TextStyleWith(base, MaxLines(2), TextEllipsis())
	ellShaped := ShapeTextMax(ellText, ellStyle, 110)
	if len(ellShaped.Lines) != 2 || !ellShaped.Truncated {
		t.Fatalf("kinsoku+ellipsis lines=%d truncated=%v, want 2 / true", len(ellShaped.Lines), ellShaped.Truncated)
	}
	l0 := lineRunes(&ellShaped.Lines[0], ellShaped.Runes)
	if len(l0) > 0 && isKinsokuNoLineEnd(l0[len(l0)-1]) {
		t.Fatalf("kinsoku+ellipsis line 0 ended with %q", l0[len(l0)-1])
	}
	l1 := lineRunes(&ellShaped.Lines[1], ellShaped.Runes)
	if len(l1) > 0 && isKinsokuNoLineStart(l1[0]) {
		t.Fatalf("kinsoku+ellipsis line 1 started with %q", l1[0])
	}

	// Kinsoku across StyleSpan boundary (bold word + regular period) and Ruby + period.
	spanText := "今日は天気です。"
	boldSpan := Span(3, 7, FontWeight(WeightBold), TextColor(10, 80, 45, 1))
	unwSpan := ShapeText(spanText, base, boldSpan)
	if len(unwSpan.Lines) > 0 && unwSpan.Lines[0].Width > 0 {
		// Pick a width just short of full line so "。" overflows and pulls "す" with it.
		budget := unwSpan.Lines[0].Width - 6
		shSpan := ShapeTextMax(spanText, base, budget, boldSpan)
		if len(shSpan.Lines) < 2 {
			t.Fatalf("expected styled Japanese sentence to wrap at %.1f, got %d lines", budget, len(shSpan.Lines))
		}
		lr1 := lineRunes(&shSpan.Lines[1], shSpan.Runes)
		if len(lr1) > 0 && isKinsokuNoLineStart(lr1[0]) {
			t.Fatalf("styled span wrap started line 1 with %q: %q", lr1[0], string(lr1))
		}
	}

	// Ruby + trailing period: "。" must pull the atomic Ruby segment onto line 1 rather than starting line 1 alone.
	rubyText := "これは" + Ruby("勉強", "べんきょう") + "。"
	unwRuby := ShapeText(rubyText, base)
	if len(unwRuby.Lines) > 0 && unwRuby.Lines[0].Width > 0 {
		budget := unwRuby.Lines[0].Width - 4
		shRuby := ShapeTextMax(rubyText, base, budget)
		if len(shRuby.Lines) >= 2 {
			if first := segmentFirstRune(&shRuby.Lines[1].Segments[0], shRuby.Runes); isKinsokuNoLineStart(first) {
				t.Fatalf("ruby wrap started line 1 with kinsoku %q", first)
			}
		}
	}
}
