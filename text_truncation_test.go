package shirei

import (
	"testing"
	"unicode/utf8"
)

func lineHasSyntheticEllipsis(line *ShapedTextLine) bool {
	for _, st := range line.stamps {
		if st.Cluster == -1 {
			return true
		}
	}
	return false
}

func TestTextTruncationSingleLineAndClusters(t *testing.T) {
	base := requireTextShaping(t)
	base.FontSize = 14

	// Single-line Latin with ellipsis.
	full := ShapeText("The quick brown fox jumps over the lazy dog", base)
	fullW := full.Lines[0].Width
	maxW := fullW * 0.45

	ellStyle := TextStyleWith(base, MaxLines(1), TextEllipsis())
	tr := ShapeTextMax("The quick brown fox jumps over the lazy dog", ellStyle, maxW)
	if !tr.Truncated {
		t.Fatal("expected Truncated=true on overflowing single-line Latin")
	}
	if len(tr.Lines) != 1 {
		t.Fatalf("len(Lines) = %d, want 1", len(tr.Lines))
	}
	if tr.Lines[0].Width > maxW+0.5 {
		t.Fatalf("truncated width %.2f exceeds maxWidth %.2f", tr.Lines[0].Width, maxW)
	}
	if !lineHasSyntheticEllipsis(&tr.Lines[0]) {
		t.Fatal("expected synthetic ellipsis glyph stamp (Cluster == -1)")
	}
	// Ellipsis must sit at the visual right end for LTR.
	stamps := tr.Lines[0].stamps
	if stamps[len(stamps)-1].Cluster != -1 {
		t.Fatalf("LTR ellipsis not at visual right end: last stamp Cluster=%d", stamps[len(stamps)-1].Cluster)
	}

	// Fits comfortably -> no truncation, no ellipsis.
	fit := ShapeTextMax("Short", ellStyle, maxW)
	if fit.Truncated {
		t.Fatal("short text should not be marked Truncated")
	}
	if lineHasSyntheticEllipsis(&fit.Lines[0]) {
		t.Fatal("short text should not append ellipsis")
	}

	// Ultra-narrow budget narrower than "…" itself -> empty line, Width <= maxWidth, Truncated=true.
	tiny := ShapeTextMax("Hello world", ellStyle, 2)
	if !tiny.Truncated {
		t.Fatal("ultra-narrow budget should set Truncated=true")
	}
	if len(tiny.Lines) != 1 || tiny.Lines[0].Width > 2 {
		t.Fatalf("ultra-narrow width = %.2f (lines=%d), want <= 2", tiny.Lines[0].Width, len(tiny.Lines))
	}

	// Combining mark ("Cafe\u0301"), ZWJ emoji ("Hi 👨‍👩‍👧 family"), CJK, ligature ("office workflow"), Ruby.
	cases := []struct {
		name string
		text string
		frac float32
	}{
		{"combining", "Cafe\u0301 au lait every morning", 0.30},
		{"zwj_emoji", "Hi 👨‍👩‍👧 family reunion", 0.45},
		{"cjk", "日本語の長いテキストを一行で省略表示します", 0.50},
		{"ligature", "office waffle shuffle baffle", 0.35},
		{"ruby", Ruby("日本語", "にほんご") + "の文章を途中で省略します", 0.40},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			un := ShapeText(tc.text, base)
			if len(un.Lines) == 0 || un.Lines[0].Width <= 0 {
				t.Skip("no glyph width for sample")
			}
			budget := un.Lines[0].Width * tc.frac
			got := ShapeTextMax(tc.text, ellStyle, budget)
			if !got.Truncated {
				t.Fatalf("%s: expected Truncated=true at budget %.2f (full %.2f)", tc.name, budget, un.Lines[0].Width)
			}
			if len(got.Lines) != 1 {
				t.Fatalf("%s: len(Lines) = %d, want 1", tc.name, len(got.Lines))
			}
			if got.Lines[0].Width > budget+0.5 {
				t.Fatalf("%s: width %.2f exceeds budget %.2f", tc.name, got.Lines[0].Width, budget)
			}
			// Verify no combining mark or ZWJ cluster was split: the cutRune
			// recorded on the ellipsis glyph must land on a grapheme boundary.
			line := &got.Lines[0]
			var cutRune int
			foundEll := false
			for _, seg := range line.Segments {
				for _, g := range seg.Glyphs {
					if g.styleCluster == -1 {
						cutRune = int(g.Cluster)
						foundEll = true
					}
				}
			}
			if foundEll && cutRune > 0 && cutRune < len(got.Runes) {
				// Walk grapheme boundaries from 0; cutRune must match one (or a ruby boundary).
				if tc.name != "ruby" {
					pos := 0
					for pos < cutRune {
						pos = NextGraphemeEnd(got.Runes, pos)
					}
					if pos != cutRune {
						t.Fatalf("%s: cutRune=%d split a grapheme cluster (next boundary=%d)", tc.name, cutRune, pos)
					}
				}
			}
		})
	}

	// Ruby atomicity: budget smaller than the first ruby annotation drops the ruby cleanly
	// instead of leaving partial base/furigana.
	rubyOnly := Ruby("日本語", "にほんご") + "追加"
	rubyFull := ShapeText(rubyOnly, base)
	rubySegW := rubyFull.Lines[0].Segments[0].Width
	tightRuby := ShapeTextMax(rubyOnly, ellStyle, rubySegW*0.8)
	if !tightRuby.Truncated {
		t.Fatal("tight ruby should be truncated")
	}
	for _, seg := range tightRuby.Lines[0].Segments {
		if len(seg.ruby) > 0 {
			t.Fatalf("oversized ruby segment should have been dropped atomically, got width %.2f > budget %.2f", seg.Width, rubySegW*0.8)
		}
	}

	// U+2026 -> "..." fallback when U+2026 glyph is unavailable.
	ids, primary := base.fontFamilies.resolve(base.FontAspect)
	if primary == 0 {
		primary, _ = findMatchingFontAndGlyph(' ', ids, base.FontAspect)
	}
	fallbackSeg := shapeEllipsisSegment(base, LTR, 0, 0, primary)
	if len(fallbackSeg.Glyphs) != 3 || fallbackSeg.Width <= 0 {
		t.Fatalf("fallback ellipsis = %d glyphs, width %.2f; want 3 glyphs with positive width", len(fallbackSeg.Glyphs), fallbackSeg.Width)
	}
}

func TestTextTruncationMultiLineNoWrapAndBidi(t *testing.T) {
	base := requireTextShaping(t)
	base.FontSize = 14

	// Soft-wrapped MaxLines(2) + TextEllipsis.
	para := "Alpha beta gamma delta epsilon zeta eta theta iota kappa lambda"
	oneLine := ShapeText(para, base).Lines[0].Width
	colW := oneLine * 0.30
	st2 := TextStyleWith(base, MaxLines(2), TextEllipsis())
	tr2 := ShapeTextMax(para, st2, colW)
	if !tr2.Truncated || len(tr2.Lines) != 2 {
		t.Fatalf("MaxLines(2) soft-wrap: Truncated=%v len(Lines)=%d, want true / 2", tr2.Truncated, len(tr2.Lines))
	}
	if lineHasSyntheticEllipsis(&tr2.Lines[0]) {
		t.Fatal("line 0 must not get an ellipsis")
	}
	if !lineHasSyntheticEllipsis(&tr2.Lines[1]) {
		t.Fatal("line 1 must carry an ellipsis")
	}
	if tr2.Lines[1].Width > colW+0.5 {
		t.Fatalf("line 1 width %.2f exceeds colW %.2f", tr2.Lines[1].Width, colW)
	}

	// Hard newlines with unconstrained width (maxWidth == 0).
	hard3 := ShapeTextMax("Line one\nLine two\nLine three", st2, 0)
	if !hard3.Truncated || len(hard3.Lines) != 2 {
		t.Fatalf("MaxLines(2) hard break: Truncated=%v len(Lines)=%d, want true / 2", hard3.Truncated, len(hard3.Lines))
	}
	if !lineHasSyntheticEllipsis(&hard3.Lines[1]) {
		t.Fatal("line 2 of hard-truncated text should carry ellipsis")
	}
	// Exact fit on hard newlines -> Truncated == false, no ellipsis.
	hard2 := ShapeTextMax("Line one\nLine two", st2, 0)
	if hard2.Truncated || len(hard2.Lines) != 2 || lineHasSyntheticEllipsis(&hard2.Lines[1]) {
		t.Fatalf("exact 2-line hard text should not truncate: Truncated=%v lines=%d", hard2.Truncated, len(hard2.Lines))
	}

	// TextNoWrap(true) + TextEllipsis on multi-line text: only overflowing lines truncate.
	nwStyle := TextStyleWith(base, TextNoWrap(true), TextEllipsis())
	nwText := "Very long first line that overflows\nShort\nAnother very long third line that overflows"
	nwMaxW := ShapeText("Short", base).Lines[0].Width * 2.2
	nw := ShapeTextMax(nwText, nwStyle, nwMaxW)
	if !nw.Truncated || len(nw.Lines) != 3 {
		t.Fatalf("NoWrap multi-line: Truncated=%v lines=%d, want true / 3", nw.Truncated, len(nw.Lines))
	}
	if !lineHasSyntheticEllipsis(&nw.Lines[0]) || lineHasSyntheticEllipsis(&nw.Lines[1]) || !lineHasSyntheticEllipsis(&nw.Lines[2]) {
		t.Fatalf("NoWrap ellipsis flags = [%v, %v, %v], want [true, false, true]",
			lineHasSyntheticEllipsis(&nw.Lines[0]), lineHasSyntheticEllipsis(&nw.Lines[1]), lineHasSyntheticEllipsis(&nw.Lines[2]))
	}

	// RTL paragraph: ellipsis sits at visual LEFT (index 0) after bidi reversal.
	rtlText := "مرحبا بالعالم الجميل جدا في هذا اليوم"
	rtlFull := ShapeText(rtlText, base)
	if rtlFull.BaseDir != RTL {
		t.Fatalf("expected BaseDir=RTL, got %v", rtlFull.BaseDir)
	}
	if rtlFull.Lines[0].Width > 0 {
		rtlBudget := rtlFull.Lines[0].Width * 0.50
		rtlTr := ShapeTextMax(rtlText, TextStyleWith(base, MaxLines(1), TextEllipsis()), rtlBudget)
		if !rtlTr.Truncated || len(rtlTr.Lines) != 1 {
			t.Fatalf("RTL truncation failed: Truncated=%v lines=%d", rtlTr.Truncated, len(rtlTr.Lines))
		}
		if rtlTr.Lines[0].Width > rtlBudget+0.5 {
			t.Fatalf("RTL width %.2f exceeds budget %.2f", rtlTr.Lines[0].Width, rtlBudget)
		}
		if len(rtlTr.Lines[0].stamps) == 0 || rtlTr.Lines[0].stamps[0].Cluster != -1 {
			t.Fatalf("RTL ellipsis should be at visual left (stamp 0), got stamp[0].Cluster=%d", rtlTr.Lines[0].stamps[0].Cluster)
		}
	}
}

func TestTextTruncationSpanIsolationAndCacheReuse(t *testing.T) {
	base := requireTextShaping(t)
	base.FontSize = 14
	base.TextColor = Vec4{0, 0, 10, 1}

	sample := "Prefix highlighted link that gets truncated right here"
	nRunes := utf8.RuneCountInString(sample)
	spanColor := Vec4{210, 80, 45, 1}
	spanBg := Vec4{60, 90, 80, 1}

	// Cache reuse: unwrappedCache shared between non-truncated and truncated modes,
	// shapeCache hit on steady-state repeats.
	ShapeTextMax(sample, base, 0)
	beforeShapeHits := ShapeStats.ShapeHits
	ellStyle := TextStyleWith(base, MaxLines(1), TextEllipsis())
	fullW := ShapeText(sample, base).Lines[0].Width
	trW := fullW * 0.45

	ShapeTextMax(sample, ellStyle, trW)
	if ShapeStats.ShapeHits <= beforeShapeHits {
		t.Fatal("truncated shape should reuse unwrappedCache entry from plain shape")
	}
	hitsBefore := ShapeStats.Hits
	ShapeTextMax(sample, ellStyle, trW)
	if ShapeStats.Hits != hitsBefore+1 {
		t.Fatalf("repeat truncated shape should hit shapeCache: Hits %d -> %d", hitsBefore, ShapeStats.Hits)
	}

	// Span color/background/underline isolation: render clipped span through layout
	// and verify the synthetic ellipsis glyph receives paragraph base color, not spanColor,
	// and decoration bands do not extend over the ellipsis advance.
	ResetInputSession()
	defer ResetInputSession()
	GetHost().WindowSize = Vec2{400, 120}
	out := RunFrameFn(func() {
		Container(Attrs(MaxWidth(trW)), func() {
			Text(sample, ellStyle, Span(7, nRunes, TextColorVec(spanColor), TextBackgroundVec(spanBg), TextUnderline(true)))
		})
	})

	var glyphSurf *Surface
	var bgWidth float32
	for i := range out.Surfaces {
		s := &out.Surfaces[i]
		if s.GlyphData != nil && s.GlyphData.Len() > 0 {
			glyphSurf = s
		}
		if s.Color1 == spanBg {
			bgWidth += s.Rect.Size[0]
		}
	}
	if glyphSurf == nil {
		t.Fatal("no glyph run surface emitted for truncated styled text")
	}
	glyphs := glyphSurf.GlyphData.glyphs
	lastGlyph := glyphs[len(glyphs)-1]
	if lastGlyph.Color != base.TextColor {
		t.Fatalf("ellipsis glyph color = %v, want paragraph base %v (span color %v leaked)", lastGlyph.Color, base.TextColor, spanColor)
	}
	if bgWidth >= glyphSurf.Rect.Size[0]-0.1 {
		t.Fatalf("span background width %.2f bled across ellipsis (total line width %.2f)", bgWidth, glyphSurf.Rect.Size[0])
	}
}
