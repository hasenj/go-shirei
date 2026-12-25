package shirei

import (
	"os"
	"strings"
	"testing"
)

func TestScriptBucketRouting(t *testing.T) {
	cases := []struct {
		ch   rune
		want scriptBucket
	}{
		{'A', bucketLatin},
		{'é', bucketLatin},
		{'α', bucketGreek},
		{'Я', bucketCyrillic},
		{'ع', bucketArabic},
		{'א', bucketHebrew},
		{'क', bucketDevanagari},
		{'ก', bucketThai},
		{'あ', bucketKana},
		{'ア', bucketKana},
		{'가', bucketHangul},
		{'汉', bucketHan},
		{'字', bucketHan},
		{'。', bucketHan},
		{'「', bucketHan},
		{'（', bucketHan},
		{'😀', bucketEmoji},
		{'🎉', bucketEmoji},
		{0x1F300, bucketEmoji},
		{0x10000, bucketOther}, // Linear B
	}
	for _, c := range cases {
		if got := scriptBucketFor(c.ch); got != c.want {
			t.Errorf("%U (%c): got %d want %d", c.ch, c.ch, got, c.want)
		}
	}
}

func TestFallbackFamiliesSkipCJKForEmoji(t *testing.T) {
	names := fallbackFamiliesFor('😀')
	joined := strings.ToLower(strings.Join(names, "\n"))
	if !strings.Contains(joined, "apple color emoji") &&
		!strings.Contains(joined, "noto color emoji") &&
		!strings.Contains(joined, "segoe ui emoji") {
		t.Fatalf("emoji bucket missing color emoji families: %v", names)
	}
	if !strings.Contains(joined, "apple symbols") && !strings.Contains(joined, "noto emoji") {
		t.Fatalf("emoji bucket missing outline symbol fonts: %v", names)
	}
	for _, n := range names {
		l := strings.ToLower(n)
		if strings.Contains(l, "cjk") || strings.Contains(l, "hiragino") || strings.HasSuffix(l, " jp") {
			t.Fatalf("emoji fallback walked CJK face %q in %v", n, names)
		}
	}
}

func TestFallbackFamiliesSkipArabicForHan(t *testing.T) {
	for _, n := range fallbackFamiliesFor('漢') {
		l := strings.ToLower(n)
		if strings.Contains(l, "arabic") || strings.Contains(l, "naskh") {
			t.Fatalf("han fallback walked Arabic face %q", n)
		}
	}
}

func TestFallbackMemoStoresMiss(t *testing.T) {
	// U+10FFFF is not a character; should miss and be memoized.
	const miss = rune(0x10FFFF)
	fid, gid := FallbackFontFor(miss, DefaultFontAspect())
	if fid != 0 || gid != 0 {
		// some last-resort font might theoretically map it; skip memo check
		return
	}
	key := fallbackMemoKey{miss, DefaultFontAspect()}
	fallbackMemoMu.Lock()
	hit, ok := fallbackMemo.Get(key)
	fallbackMemoMu.Unlock()
	if !ok {
		t.Fatal("expected miss to be memoized")
	}
	if hit.fid != 0 || hit.gid != 0 {
		t.Fatalf("memoized hit %+v", hit)
	}
}

func TestLookupGlyphMissDoesNotKeepParse(t *testing.T) {
	InitFontSubsystem()
	var fid FontId
	for _, f := range AllFontFaces() {
		if f.Filepath == "" || FontParsed(f.FontId) {
			continue
		}
		fid = f.FontId
		break
	}
	if fid == 0 {
		t.Skip("no unparsed face")
	}
	const miss = rune(0x10FFFF)
	if gid := LookupGlyph(fid, miss); gid != 0 {
		t.Skip("unexpected hit for U+10FFFF")
	}
	if FontParsed(fid) {
		t.Fatalf("miss on %d published a full parse", fid)
	}
}

func TestParseFaceFileSingleIndex(t *testing.T) {
	path := "/System/Library/Fonts/Helvetica.ttc"
	if _, err := os.Stat(path); err != nil {
		t.Skip(err)
	}
	a, err := parseFaceFile(path, 0)
	if err != nil || a == nil {
		t.Fatalf("index 0: %v", err)
	}
	gid, ok := a.NominalGlyph('A')
	if !ok || gid == 0 {
		t.Fatal("Helvetica index 0 has no 'A'")
	}
	b, err := parseFaceFile(path, 1)
	if err != nil || b == nil {
		t.Fatalf("index 1: %v", err)
	}
	if a.Describe() == b.Describe() {
		t.Logf("index 0 and 1 describe the same (%v) — collection may share family", a.Describe())
	}
}

func TestLookupFaceNearestWeightAndStyle(t *testing.T) {
	register := func(family string, style Style, weight Weight, stretch Stretch) FontId {
		t.Helper()
		key := FaceLookupKey{
			Family: family,
			Aspect: FontAspect{Style: style, Weight: weight, Stretch: stretch},
		}
		publishDescribedFaces([]describedFace{{key: key}})
		faceRegistryMu.Lock()
		res.fontLookupEpoch++
		faceRegistryMu.Unlock()
		fid := LookupFace(key)
		if fid == 0 {
			t.Fatalf("failed to register synthetic face %+v", key)
		}
		return fid
	}

	// 1. Hiragino Mincho ProN scenario: family 0 has {300, 600}, family 1 has {400, 700}.
	// Requesting WeightBold (700) must pick 600 from family 0, not fall through to family 1.
	const mincho = "__test_hiragino_mincho_pron"
	const songti = "__test_songti_sc"
	minchoW3 := register(mincho, StyleNormal, WeightLight, StretchNormal)
	minchoW6 := register(mincho, StyleNormal, WeightSemibold, StretchNormal)
	_ = register(songti, StyleNormal, WeightNormal, StretchNormal)
	songtiBold := register(songti, StyleNormal, WeightBold, StretchNormal)

	boldAspect := FontAspect{Style: StyleNormal, Weight: WeightBold, Stretch: StretchNormal}
	ids, _ := internFamilyList([]string{mincho, songti}).resolve(boldAspect)
	if len(ids) != 2 || ids[0] != minchoW6 {
		t.Fatalf("family[0] at 700: got %v want minchoW6=%d (songtiBold=%d)", ids, minchoW6, songtiBold)
	}
	// Requesting 400 on {300, 600}: CSS Fonts 4 prefers < 400 descending (300) over > 500 (600).
	if got := LookupFace(FaceLookupKey{Family: mincho, Aspect: DefaultFontAspect()}); got != minchoW3 {
		t.Fatalf("mincho {300,600} at 400: got %d want W3=%d", got, minchoW3)
	}
	// Exact matches unchanged.
	if got := LookupFace(FaceLookupKey{Family: mincho, Aspect: FontAspect{Style: StyleNormal, Weight: WeightLight, Stretch: StretchNormal}}); got != minchoW3 {
		t.Fatalf("exact 300: got %d want %d", got, minchoW3)
	}
	if got := LookupFace(FaceLookupKey{Family: mincho, Aspect: FontAspect{Style: StyleNormal, Weight: WeightSemibold, Stretch: StretchNormal}}); got != minchoW6 {
		t.Fatalf("exact 600: got %d want %d", got, minchoW6)
	}

	// 2. CSS Fonts Level 4 weight tie-breaks.
	// {300, 500}: 400 -> 500 ([400..500] ascending beats <400); 200 -> 300.
	const fam300_500 = "__test_w_300_500"
	f300 := register(fam300_500, StyleNormal, WeightLight, StretchNormal)
	f500 := register(fam300_500, StyleNormal, WeightMedium, StretchNormal)
	if got := LookupFace(FaceLookupKey{Family: fam300_500, Aspect: FontAspect{Style: StyleNormal, Weight: WeightNormal, Stretch: StretchNormal}}); got != f500 {
		t.Fatalf("{300,500} at 400: got %d want 500=%d", got, f500)
	}
	if got := LookupFace(FaceLookupKey{Family: fam300_500, Aspect: FontAspect{Style: StyleNormal, Weight: WeightExtraLight, Stretch: StretchNormal}}); got != f300 {
		t.Fatalf("{300,500} at 200: got %d want 300=%d", got, f300)
	}

	// {100, 300}: 200 -> 100 (<= want descending beats > want).
	const fam100_300 = "__test_w_100_300"
	f100 := register(fam100_300, StyleNormal, WeightThin, StretchNormal)
	_ = register(fam100_300, StyleNormal, WeightLight, StretchNormal)
	if got := LookupFace(FaceLookupKey{Family: fam100_300, Aspect: FontAspect{Style: StyleNormal, Weight: WeightExtraLight, Stretch: StretchNormal}}); got != f100 {
		t.Fatalf("{100,300} at 200: got %d want 100=%d", got, f100)
	}

	// {400, 600}: 500 -> 400 (< 500 descending beats > 500 ascending).
	const fam400_600 = "__test_w_400_600"
	f400 := register(fam400_600, StyleNormal, WeightNormal, StretchNormal)
	_ = register(fam400_600, StyleNormal, WeightSemibold, StretchNormal)
	if got := LookupFace(FaceLookupKey{Family: fam400_600, Aspect: FontAspect{Style: StyleNormal, Weight: WeightMedium, Stretch: StretchNormal}}); got != f400 {
		t.Fatalf("{400,600} at 500: got %d want 400=%d", got, f400)
	}

	// {600, 800}: 700 -> 800 (>= 700 ascending beats < 700 descending).
	const fam600_800 = "__test_w_600_800"
	_ = register(fam600_800, StyleNormal, WeightSemibold, StretchNormal)
	f800 := register(fam600_800, StyleNormal, WeightExtraBold, StretchNormal)
	if got := LookupFace(FaceLookupKey{Family: fam600_800, Aspect: FontAspect{Style: StyleNormal, Weight: WeightBold, Stretch: StretchNormal}}); got != f800 {
		t.Fatalf("{600,800} at 700: got %d want 800=%d", got, f800)
	}

	// {700, 900}: 800 -> 900 (>= 800 ascending beats < 800 descending).
	const fam700_900 = "__test_w_700_900"
	_ = register(fam700_900, StyleNormal, WeightBold, StretchNormal)
	f900 := register(fam700_900, StyleNormal, WeightBlack, StretchNormal)
	if got := LookupFace(FaceLookupKey{Family: fam700_900, Aspect: FontAspect{Style: StyleNormal, Weight: WeightExtraBold, Stretch: StretchNormal}}); got != f900 {
		t.Fatalf("{700,900} at 800: got %d want 900=%d", got, f900)
	}

	// 3. Style handling within family: italic request stays in family when only normal exists,
	// and prefers italic face over exact-weight normal face when italic does exist.
	italicBold := FontAspect{Style: StyleItalic, Weight: WeightBold, Stretch: StretchNormal}
	if got := LookupFace(FaceLookupKey{Family: mincho, Aspect: italicBold}); got != minchoW6 {
		t.Fatalf("mincho (normal-only) at italic 700: got %d want W6=%d", got, minchoW6)
	}
	const famStyle = "__test_style_prio"
	_ = register(famStyle, StyleNormal, WeightBold, StretchNormal)
	fItalic400 := register(famStyle, StyleItalic, WeightNormal, StretchNormal)
	if got := LookupFace(FaceLookupKey{Family: famStyle, Aspect: italicBold}); got != fItalic400 {
		t.Fatalf("italic priority: got %d want italic400=%d", got, fItalic400)
	}

	// 4. Stretch priority: stretch beats weight; <= normal prefers narrower over wider.
	const famStretch = "__test_stretch_prio"
	fCond := register(famStretch, StyleNormal, WeightNormal, StretchCondensed)
	_ = register(famStretch, StyleNormal, WeightNormal, StretchExpanded)
	if got := LookupFace(FaceLookupKey{Family: famStretch, Aspect: DefaultFontAspect()}); got != fCond {
		t.Fatalf("stretch {condensed,expanded} at normal: got %d want condensed=%d", got, fCond)
	}

	// 5. Unregistered family still returns 0.
	if got := LookupFace(FaceLookupKey{Family: "__test_no_such_family_zzz", Aspect: boldAspect}); got != 0 {
		t.Fatalf("unregistered family: got %d want 0", got)
	}

	// 6. Zero allocations on lowercased LookupFace (both exact hit and nearest-weight fallback).
	exactKey := FaceLookupKey{Family: mincho, Aspect: FontAspect{Style: StyleNormal, Weight: WeightSemibold, Stretch: StretchNormal}}
	fallbackKey := FaceLookupKey{Family: mincho, Aspect: boldAspect}
	if allocs := testing.AllocsPerRun(100, func() { _ = LookupFace(exactKey) }); allocs != 0 {
		t.Fatalf("LookupFace exact hit allocated %v times/op, want 0", allocs)
	}
	if allocs := testing.AllocsPerRun(100, func() { _ = LookupFace(fallbackKey) }); allocs != 0 {
		t.Fatalf("LookupFace nearest-weight fallback allocated %v times/op, want 0", allocs)
	}
}
