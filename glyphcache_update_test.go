package shirei

import (
	"container/list"
	"testing"
)

// UI frame numbers may coincide while sharing a bitmap cache. An entry used
// by an earlier update must not prevent eviction during a different UI's update.
func TestGlyphCacheEvictionAcrossUIs(t *testing.T) {
	style := requireTextShaping(t)
	shaped := ShapeText("AB", style)
	line := shaped.Lines[0]
	if len(line.runs) != 2 {
		t.Fatal("expected two shaped glyphs")
	}
	prevUI := ui
	prevMap, prevList, prevBytes := res.glyphMap, res.glyphList, res.glyphBytes
	prevAdded, prevEvicted := res.glyphsAddedBuf, res.glyphsEvictedBuf
	res.glyphMap, res.glyphList, res.glyphBytes = make(map[GlyphKey]*list.Element), list.New(), 0
	defer func() {
		bindUI(prevUI)
		res.glyphMap, res.glyphList, res.glyphBytes = prevMap, prevList, prevBytes
		res.glyphsAddedBuf, res.glyphsEvictedBuf = prevAdded, prevEvicted
	}()
	first, second := NewUI(), NewUI()
	first.FrameNumber, second.FrameNumber = 42, 42
	first.Host.WindowScale, second.Host.WindowScale = 1, 1
	first.Host.GlyphCacheBudgetBytes, second.Host.GlyphCacheBudgetBytes = 1, 1
	bindUI(first)
	keyA, _ := GlyphKeyForRun(&line.runs[0])
	keyB, _ := GlyphKeyForRun(&line.runs[1])
	surfaces := []Surface{{GlyphRunCount: 2}}
	added, _ := updateGlyphCache(surfaces, []GlyphRun{line.runs[0], line.runs[0]})
	if len(added) != 1 {
		t.Fatalf("repeated glyph adds %d bitmaps", len(added))
	}
	bindUI(second)
	added, evicted := updateGlyphCache(surfaces, []GlyphRun{line.runs[1], line.runs[1]})
	if len(added) != 1 || added[0] != keyB || len(evicted) != 1 || evicted[0] != keyA {
		t.Fatalf("second UI: added=%v evicted=%v", added, evicted)
	}
	bindUI(first)
	added, evicted = updateGlyphCache(surfaces, []GlyphRun{line.runs[0], line.runs[0]})
	if len(added) != 1 || added[0] != keyA || len(evicted) != 1 || evicted[0] != keyB {
		t.Fatalf("returning UI: added=%v evicted=%v", added, evicted)
	}
}

func TestOffscreenClippedSubtreePrewarmsGlyphCache(t *testing.T) {
	requireTextShaping(t)
	prevUI := ui
	prevMap, prevList, prevBytes := res.glyphMap, res.glyphList, res.glyphBytes
	prevAdded, prevEvicted := res.glyphsAddedBuf, res.glyphsEvictedBuf
	res.glyphMap, res.glyphList, res.glyphBytes = make(map[GlyphKey]*list.Element), list.New(), 0
	defer func() {
		bindUI(prevUI)
		res.glyphMap, res.glyphList, res.glyphBytes = prevMap, prevList, prevBytes
		res.glyphsAddedBuf, res.glyphsEvictedBuf = prevAdded, prevEvicted
	}()

	u := NewUI()
	u.Host.WindowSize = Vec2{360, 400}
	u.Host.WindowScale = 3
	u.Host.GlyphCacheBudgetBytes = 16 << 20
	bindUI(u)

	offsetY := float32(0)
	frame := func() {
		Container(Attrs(Viewport, FixSize(360, 400)), func() {
			ContainerWithKey("slot-0", Attrs(Float(0, offsetY), FixSize(360, 400), Clip), func() {
				Text("Visible Card A", TextStyle(FontSize(22)))
			})
			ContainerWithKey("slot-1", Attrs(Float(0, offsetY+400), FixSize(360, 400), Clip), func() {
				Text("Offscreen Prewarmed XYZQ", TextStyle(FontSize(26)))
			})
		})
	}

	out1 := RunFrameFn(frame)
	if len(out1.GlyphsAdded) == 0 {
		t.Fatal("expected initial frame to rasterize visible + off-screen pre-mounted glyphs")
	}

	// Run 6 idle frames so retention windows pass, then slide slot-1 into view:
	// zero cold glyph rasterizations must occur on the first visible swipe frame.
	for range 6 {
		RunFrameFn(frame)
	}
	offsetY = -24
	outSwipe := RunFrameFn(frame)
	if len(outSwipe.GlyphsAdded) != 0 {
		t.Fatalf("expected 0 GlyphsAdded when pre-mounted off-screen slot enters viewport, got %d", len(outSwipe.GlyphsAdded))
	}
}
