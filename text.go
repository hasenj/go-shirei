package shirei

import (
	"math"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/text/unicode/bidi"

	g "go.hasen.dev/generic"

	"github.com/cespare/xxhash/v2"
	"github.com/go-text/typesetting/harfbuzz"
	"github.com/go-text/typesetting/language"
)

// TextOverflow controls how text behaves when it exceeds MaxLines or maxWidth.
type TextOverflow uint8

const (
	TextOverflowClip     TextOverflow = iota // cap lines; clip horizontal overflow
	TextOverflowEllipsis                     // append "…" (fallback "...") when truncated
)

type TextStyleAttrs struct {
	// fontFamilies is the interned font family preference list, in priority
	// order. Nil and emptyFamilyList are the empty list. Mutation goes
	// through SetFontFamilies / Fonts, which intern, so copies and cascade
	// share the pointer. Unexported so callers cannot store a non-interned list.
	fontFamilies *internedFamilies
	FontAspect

	TextColor Vec4
	FontSize  f32

	// Background is a highlight painted behind glyphs (zero = none).
	// Distinct from layout AttrSet.Background.
	Background         Vec4
	Underline          bool
	UnderlineColor     Vec4    // HSLA; zero falls back to TextColor
	UnderlineOffset    float32 // extra downward offset in pt from default underline Y
	UnderlineThickness float32 // stroke thickness in pt; <= 0 uses default 1pt
	Strike             bool

	// Paragraph-level line spacing (zero = default natural font metrics).
	LineHeight float32 // multiplier on natural line height (e.g. 1.5; 0 = 1.0)
	LineGap    float32 // extra vertical leading in pt between wrapped lines

	// Paragraph-level wrapping and truncation policy (zero = unlimited, soft-wrap, clip).
	MaxLines int
	Overflow TextOverflow
	NoWrap   bool
}

// SetFontFamilies replaces the style's font family preference list (priority
// order; per-rune fallback walks it first to last). The list is interned
// (lowercase, canonical pointer) so equal name lists share one identity.
func (s *TextStyleAttrs) SetFontFamilies(families ...string) {
	s.fontFamilies = internFamilyList(families)
}

// StyleSpan is one half-open rune range [From, To) with a COMPLETE style
// for that range. Produced by resolving TextSpan requests against a paragraph
// base (copy(base)+mods). The pipeline only consumes these fully resolved
// ranges after flattenStyleSpans.
//
// Overlapping spans are composed internally before shaping/layout: fields that
// differ from the paragraph base are treated as deltas and stacked in list
// order (so bold then highlight keeps both on the intersection). A later span
// cannot clear an earlier override back to the base value (delta-vs-base
// limitation).
type StyleSpan struct {
	From, To int
	Style    TextStyleAttrs
	Tag      any // comparable user tag (nil = non-interactive)
}

// TextSpan is a deferred range style for Text / ShapeText: mods are applied to
// the call's paragraph base when the call runs (never field-wise inherit).
// Build with Span(from, to, mods...) or TaggedSpan(from, to, tag, mods...).
type TextSpan struct {
	From, To  int
	Tag       any
	mods      []TextStyleFn
	hoverMods []TextStyleFn
}

func DefaultFontAspect() FontAspect {
	return FontAspect{
		Weight:  WeightNormal,
		Style:   StyleNormal,
		Stretch: StretchNormal,
	}
}

const DefaultTextSize = 12

func DefaultTextStyle() TextStyleAttrs {
	return TextStyleAttrs{
		fontFamilies: emptyFamilyList,
		TextColor:    Vec4{0, 0, 0, 1},
		FontSize:     DefaultTextSize,
		FontAspect:   DefaultFontAspect(),
	}
}

// TextStyleWith returns a copy of base with mods applied in order. A plain
// struct copy is a full clone: interned family lists are shared by pointer.
func TextStyleWith(base TextStyleAttrs, mods ...TextStyleFn) TextStyleAttrs {
	s := base
	p := (*TextStyleAttrs)(noescape(unsafe.Pointer(&s)))
	for _, m := range mods {
		m(p)
	}
	return s
}

// ResolveTextSpans applies each TextSpan's mods to base, producing StyleSpans.
// When hoveredTag is non-nil, spans whose Tag equals hoveredTag also apply
// their WithHover modifiers.
func ResolveTextSpans(base TextStyleAttrs, spans []TextSpan, hoveredTag any) []StyleSpan {
	if len(spans) == 0 {
		return nil
	}
	out := make([]StyleSpan, len(spans))
	for i, sp := range spans {
		st := TextStyleWith(base, sp.mods...)
		if hoveredTag != nil && sp.Tag != nil && sp.Tag == hoveredTag && len(sp.hoverMods) > 0 {
			st = TextStyleWith(st, sp.hoverMods...)
		}
		out[i] = StyleSpan{
			From:  sp.From,
			To:    sp.To,
			Style: st,
			Tag:   sp.Tag,
		}
	}
	return out
}

// resolveTextSpans applies each TextSpan's mods to base, producing StyleSpans.
func resolveTextSpans(base TextStyleAttrs, spans []TextSpan) []StyleSpan {
	return ResolveTextSpans(base, spans, nil)
}

// the background color of selected text
var SelectionColor = Vec4{220, 50, 70, 0.5}

// styleAt returns the full style covering rune index i: last StyleSpan in
// spans whose [From, To) contains i, otherwise base. After flattenStyleSpans,
// at most one span covers each index.
func styleAt(base TextStyleAttrs, spans []StyleSpan, i int) TextStyleAttrs {
	style := base
	for _, sp := range spans {
		if i >= sp.From && i < sp.To {
			style = sp.Style
		}
	}
	return style
}

// overlayStyle copies into dst every field of spanStyle that differs from base
// (delta-vs-base). Fields equal to base are left as in dst so earlier stacked
// overrides are preserved.
func overlayStyle(dst, spanStyle, base TextStyleAttrs) TextStyleAttrs {
	if spanStyle.TextColor != base.TextColor {
		dst.TextColor = spanStyle.TextColor
	}
	if spanStyle.FontSize != base.FontSize {
		dst.FontSize = spanStyle.FontSize
	}
	if spanStyle.Background != base.Background {
		dst.Background = spanStyle.Background
	}
	if spanStyle.Underline != base.Underline {
		dst.Underline = spanStyle.Underline
	}
	if spanStyle.UnderlineColor != base.UnderlineColor {
		dst.UnderlineColor = spanStyle.UnderlineColor
	}
	if spanStyle.UnderlineOffset != base.UnderlineOffset {
		dst.UnderlineOffset = spanStyle.UnderlineOffset
	}
	if spanStyle.UnderlineThickness != base.UnderlineThickness {
		dst.UnderlineThickness = spanStyle.UnderlineThickness
	}
	if spanStyle.Strike != base.Strike {
		dst.Strike = spanStyle.Strike
	}
	if spanStyle.FontAspect != base.FontAspect {
		dst.FontAspect = spanStyle.FontAspect
	}
	if !familyListEq(spanStyle.fontFamilies, base.fontFamilies) {
		dst.fontFamilies = spanStyle.fontFamilies
	}
	return dst
}

// spanBreakpoints returns sorted unique From/To endpoints of spans, clamped
// to [0, textLen]. Empty/inverted ranges contribute nothing.
func spanBreakpoints(spans []StyleSpan, textLen int) []int {
	if textLen < 0 {
		textLen = 0
	}
	out := make([]int, 0, len(spans)*2)
	for _, sp := range spans {
		from, to := sp.From, sp.To
		if from < 0 {
			from = 0
		}
		if to > textLen {
			to = textLen
		}
		if from >= to {
			continue
		}
		out = append(out, from, to)
	}
	if len(out) == 0 {
		return nil
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// flattenStyleSpans composes overlapping spans into disjoint fully-resolved
// StyleSpans. Each input span's Style is interpreted as deltas relative to
// base (fields equal to base do not clobber). List order is stack order.
// textLen clamps ranges (rune count of the string being shaped/laid out).
func flattenStyleSpans(base TextStyleAttrs, spans []StyleSpan, textLen int) []StyleSpan {
	if len(spans) == 0 || textLen <= 0 {
		return nil
	}
	bps := spanBreakpoints(spans, textLen)
	if len(bps) < 2 {
		return nil
	}
	var out []StyleSpan
	for i := 0; i < len(bps)-1; i++ {
		a, b := bps[i], bps[i+1]
		if a >= b {
			continue
		}
		// Is this atom covered by any span?
		covered := false
		st := base
		var tag any
		for _, sp := range spans {
			from, to := sp.From, sp.To
			if from < 0 {
				from = 0
			}
			if to > textLen {
				to = textLen
			}
			if from >= to {
				continue
			}
			// atom wholly inside span (breakpoints guarantee no partial cover)
			if a >= from && b <= to {
				covered = true
				st = overlayStyle(st, sp.Style, base)
				if sp.Tag != nil {
					tag = sp.Tag
				}
			}
		}
		if !covered || (textStylesEqual(st, base) && tag == nil) {
			continue
		}
		// coalesce with previous if same style, same tag, and adjacent
		if n := len(out); n > 0 && out[n-1].To == a && textStylesEqual(out[n-1].Style, st) && out[n-1].Tag == tag {
			out[n-1].To = b
			continue
		}
		out = append(out, StyleSpan{From: a, To: b, Style: st, Tag: tag})
	}
	return out
}

// effectiveSpans returns the spans used by shaping/layout: flattened composition
// of spans against the paragraph base style.
func effectiveSpans(base TextStyleAttrs, spans []StyleSpan, textLen int) []StyleSpan {
	if len(spans) == 0 {
		return nil
	}
	return flattenStyleSpans(base, spans, textLen)
}

// styleRun is a disjoint resolved range after last-wins evaluation.
type styleRun struct {
	From, To int
	Style    TextStyleAttrs
}

// resolveStyleRuns covers [0, textLen) with disjoint runs of constant
// resolved style. spans must be flattened (effectiveSpans output: sorted,
// disjoint, clamped) — the runs are built straight from the span boundaries,
// with base filling the gaps. No per-rune walk.
func resolveStyleRuns(base TextStyleAttrs, spans []StyleSpan, textLen int) []styleRun {
	if textLen <= 0 {
		return nil
	}
	runs := make([]styleRun, 0, len(spans)*2+1)
	pos := 0
	for _, sp := range spans {
		from, to := sp.From, sp.To
		if from < pos {
			from = pos
		}
		if to > textLen {
			to = textLen
		}
		if from >= to {
			continue
		}
		if from > pos {
			runs = append(runs, styleRun{From: pos, To: from, Style: base})
		}
		runs = append(runs, styleRun{From: from, To: to, Style: sp.Style})
		pos = to
	}
	if pos < textLen {
		runs = append(runs, styleRun{From: pos, To: textLen, Style: base})
	}
	return runs
}

func textStylesEqual(a, b TextStyleAttrs) bool {
	return a.TextColor == b.TextColor &&
		a.FontSize == b.FontSize &&
		a.Background == b.Background &&
		a.Underline == b.Underline &&
		a.UnderlineColor == b.UnderlineColor &&
		a.UnderlineOffset == b.UnderlineOffset &&
		a.UnderlineThickness == b.UnderlineThickness &&
		a.Strike == b.Strike &&
		a.FontAspect == b.FontAspect &&
		familyListEq(a.fontFamilies, b.fontFamilies)
}

func fontShapeEqual(a, b TextStyleAttrs) bool {
	return a.FontSize == b.FontSize &&
		a.FontAspect == b.FontAspect &&
		familyListEq(a.fontFamilies, b.fontFamilies)
}

// SameFontShape reports whether a and b share shaping-tier font properties
// (size, aspect, and interned family list). Render-tier properties (color,
// background, underline, strike) do not affect shaping.
func SameFontShape(a, b TextStyleAttrs) bool {
	return fontShapeEqual(a, b)
}

func spansShapeEqual(base TextStyleAttrs, a, b []StyleSpan) bool {
	ia, ib := 0, 0
	for {
		for ia < len(a) && fontShapeEqual(a[ia].Style, base) {
			ia++
		}
		for ib < len(b) && fontShapeEqual(b[ib].Style, base) {
			ib++
		}
		if ia == len(a) && ib == len(b) {
			return true
		}
		if ia == len(a) || ib == len(b) {
			return false
		}
		if a[ia].From != b[ib].From || a[ia].To != b[ib].To || !fontShapeEqual(a[ia].Style, b[ib].Style) {
			return false
		}
		ia++
		ib++
	}
}

func familyListEq(a, b *internedFamilies) bool {
	if a == b {
		return true
	}
	// nil and emptyFamilyList are the same empty list.
	return familyListId(a) == 0 && familyListId(b) == 0
}

func familyListId(f *internedFamilies) uint32 {
	if f == nil {
		return 0
	}
	return f.id
}

func fontIdsForStyle(style TextStyleAttrs) []FontId {
	ids, _ := style.fontFamilies.resolve(style.FontAspect)
	return ids
}

// hashFontFamilies writes the interned list id. Same names intern to the
// same pointer/id, so Fonts() clones hash equal without walking strings.
func hashFontFamilies(h *xxhash.Digest, f *internedFamilies) {
	id := familyListId(f)
	Hash(h, &id)
}

// internedFamilies is one canonical family-preference list. Equal name
// lists (case-insensitive) share one of these for the process lifetime.
type internedFamilies struct {
	id    uint32
	names []string // lowercase, immutable
	next  *internedFamilies

	resolvedEpoch uint64
	resolved      []familyListResolved
}

type familyListResolved struct {
	aspect  FontAspect
	ids     []FontId
	primary FontId
}

// emptyFamilyList is the interned empty preference list (id 0). Fallback
// faces cover shaping when the style has no named families.
var emptyFamilyList = &internedFamilies{id: 0}

var familyIntern struct {
	mu     sync.Mutex
	nextId uint32
	byHash map[uint64]*internedFamilies
}

// internFamilyList returns the canonical list for the concatenation of
// name groups. Empty groups yield emptyFamilyList. Lookup hashes lowercase
// names without allocating; the interned slice is built only on a miss.
func internFamilyList(groups ...[]string) *internedFamilies {
	n := 0
	for _, g := range groups {
		n += len(g)
	}
	if n == 0 {
		return emptyFamilyList
	}

	var d xxhash.Digest
	d.Reset()
	Hash(&d, &n)
	for _, g := range groups {
		for _, name := range g {
			writeLowerFamilyName(&d, name)
		}
	}
	sum := d.Sum64()

	familyIntern.mu.Lock()
	defer familyIntern.mu.Unlock()
	if familyIntern.byHash == nil {
		familyIntern.byHash = make(map[uint64]*internedFamilies)
	}
	for f := familyIntern.byHash[sum]; f != nil; f = f.next {
		if familyListMatches(f, groups) {
			return f
		}
	}

	names := make([]string, 0, n)
	for _, g := range groups {
		for _, name := range g {
			names = append(names, strings.ToLower(name))
		}
	}
	familyIntern.nextId++
	f := &internedFamilies{
		id:    familyIntern.nextId,
		names: names,
		next:  familyIntern.byHash[sum],
	}
	familyIntern.byHash[sum] = f
	return f
}

func familyListMatches(f *internedFamilies, groups [][]string) bool {
	i := 0
	for _, g := range groups {
		for _, name := range g {
			if i >= len(f.names) || !strings.EqualFold(f.names[i], name) {
				return false
			}
			i++
		}
	}
	return i == len(f.names)
}

// writeLowerFamilyName hashes length + lowercase bytes. ASCII case folding
// uses a stack buffer so Fonts(Monospace...) intern hits stay allocation-free.
func writeLowerFamilyName(h *xxhash.Digest, s string) {
	ascii, hasUpper := true, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= utf8.RuneSelf {
			ascii = false
			break
		}
		if c >= 'A' && c <= 'Z' {
			hasUpper = true
		}
	}
	if !ascii {
		lower := strings.ToLower(s)
		ln := len(lower)
		Hash(h, &ln)
		h.WriteString(lower)
		return
	}
	ln := len(s)
	Hash(h, &ln)
	if !hasUpper {
		h.WriteString(s)
		return
	}
	var buf [128]byte
	b := buf[:]
	if ln > len(buf) {
		b = make([]byte, ln)
	}
	for i := 0; i < ln; i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 32
		}
		b[i] = c
	}
	h.Write(b[:ln])
}

func (f *internedFamilies) resolve(aspect FontAspect) (ids []FontId, primary FontId) {
	if f == nil {
		f = emptyFamilyList
	}
	epoch := fontLookupEpoch()
	if f.resolvedEpoch != epoch {
		f.resolved = f.resolved[:0]
		f.resolvedEpoch = epoch
	}
	for i := range f.resolved {
		if f.resolved[i].aspect == aspect {
			return f.resolved[i].ids, f.resolved[i].primary
		}
	}
	ids = make([]FontId, len(f.names))
	for i, name := range f.names {
		ids[i] = LookupFace(FaceLookupKey{name, aspect})
	}
	// Primary is a face on THIS list that covers space. Do not call
	// FallbackFontFor here: fallbackScan resolves interned lists, and
	// that would recurse.
	for _, fid := range ids {
		if fid == 0 {
			continue
		}
		gid := LookupGlyph(fid, ' ')
		if gid == 0 || GetFace(fid).colorPaintOnly {
			continue
		}
		primary = fid
		break
	}
	f.resolved = append(f.resolved, familyListResolved{
		aspect:  aspect,
		ids:     ids,
		primary: primary,
	})
	return ids, primary
}

// lineFirstCluster is the smallest rune index on the line, or -1 if the line
// has no glyphs. Computed at shape time into ShapedTextLine.firstCluster.
func lineFirstCluster(line *ShapedTextLine) int {
	first := -1
	for _, s := range line.Segments {
		for _, g := range s.Glyphs {
			if first < 0 || int(g.Cluster) < first {
				first = int(g.Cluster)
			}
		}
	}
	return first
}

func ShapedTextLineLayout(line *ShapedTextLine, style TextStyleAttrs, spans []StyleSpan, baseDir Direction, selectionFrom int, selectionTo int, nextLinePaddingTop *f32) {
	shapedTextLineLayoutColor(line, style, spans, baseDir, selectionFrom, selectionTo, nextLinePaddingTop, SelectionColor, 0)
}

func shapedTextLineLayoutColor(line *ShapedTextLine, style TextStyleAttrs, spans []StyleSpan, baseDir Direction, selectionFrom int, selectionTo int, nextLinePaddingTop *f32, selectionColor Vec4, rowHeight float32) {
	// the line box is lineEm tall (max em on the line); the rest of the line
	// height (the leading) is applied as top padding, spacing this line from
	// the previous one. Glyph bitmaps are keyed by container height
	// (GlyphKeyForSurface uses Rect.Size[1]), so each glyph box MUST use its
	// resolved style Size — not always style.Size — or size spans shape at one
	// scale (wide advances) and draw at another (letter-spaced normal glyphs).
	leading := *nextLinePaddingTop
	hasSpans := len(spans) > 0

	lineEm := line.lineEm
	if lineEm <= 0 {
		lineEm = style.FontSize
	}

	// expand-across is necessary for the alignment to work.
	// Wrap width comes from the parent via MaxSize cascade (see Text /
	// ShapedTextLayout block); do not set MaxSize here.
	var lineAttrs AttrSet
	lineAttrs.Row = true
	lineAttrs.Animations = 0
	lineAttrs.ExpandAcross = true
	// MinSize is the outer box (padding is applied before the min clamp), so
	// include leading here. With no in-flow children, content height is 0 and
	// MinSize[1]=lineEm alone would drop the leading.
	lineAttrs.MinSize[1] = leading + lineEm
	lineAttrs.Padding[PAD_TOP] = leading
	*nextLinePaddingTop = line.Height - lineEm

	// TODO: allow text attribute to control alignment
	if baseDir == RTL {
		lineAttrs.MainAlign = AlignEnd
	}

	// selection highlight geometry: floats anchor at the container origin,
	// above the top padding, so the em box sits at y=leading. When the
	// selection comes in from an earlier line, the highlight grows upward to
	// also cover the leading, so consecutive selected lines form one
	// continuous block. firstCluster is filled at shape time.
	selOrigin := Vec2{0, leading}
	selHeight := lineEm
	hasSelection := selectionFrom != selectionTo
	if hasSelection && leading > 0 && line.firstCluster >= 0 && selectionFrom < line.firstCluster {
		selOrigin[1] = 0
		selHeight += leading
	}
	if rowHeight > 0 {
		rowHeight = max(rowHeight, lineEm+2*line.descenderPad)
		leading = (rowHeight - lineEm) / 2
		lineAttrs.MinSize[1] = rowHeight
		lineAttrs.Padding[PAD_TOP] = leading
		*nextLinePaddingTop = 0
		selOrigin[1], selHeight = 0, rowHeight
	}
	lineAttrs.MinSize[0] = line.Width

	// Cloning the shared cache stamps is only needed when some span actually
	// recolors glyphs. Background/underline/strike-only spans paint bands
	// below and keep the shared stamps with the uniform tint.
	spanRecolors := false
	for i := range spans {
		if spans[i].Style.TextColor != style.TextColor {
			spanRecolors = true
			break
		}
	}

	Container(lineAttrs, func() {
		ui.current.textRunWidth = line.Width
		ui.current.textRunEm = line.maxEm
		stamps := line.stamps
		if spanRecolors {
			var hash xxhash.Digest
			Hash(&hash, &style.TextColor)
			for i := range spans {
				Hash(&hash, &spans[i].From)
				Hash(&hash, &spans[i].To)
				Hash(&hash, &spans[i].Style.TextColor)
			}
			key := coloredGlyphKey{line.runData, hash.Sum64()}
			data, ok := res.coloredGlyphCache.Get(key)
			if !ok {
				colored := slices.Clone(line.runs)
				for i := range colored {
					colored[i].Color = styleAt(style, spans, int(stamps[i].Cluster)).TextColor
				}
				data = &GlyphRunData{glyphs: colored, hash: xxhash.Sum64(g.UnsafeSliceBytes(colored)), dependencies: line.runData.dependencies}
				res.coloredGlyphCache.Set(key, data)
			}
			ui.current.glyphData = data
		} else {
			ui.current.glyphData = line.runData
			ui.current.glyphRunColor = style.TextColor
		}

		hasBaseDecor := style.Underline || style.Strike || style.Background != (Vec4{})
		if !hasSpans && !hasBaseDecor && !hasSelection {
			return
		}

		var rects []paintRect
		if hasSpans || hasBaseDecor {
			appendAdvanceBands(&rects, stamps, leading, lineEm, func(g *glyphStamp) Vec4 {
				return styleAt(style, spans, int(g.Cluster)).Background
			})
			appendUnderlineBands(&rects, stamps, leading+lineEm+1, style, spans)
			appendAdvanceBands(&rects, stamps, leading+lineEm*0.55, 1, func(g *glyphStamp) Vec4 {
				st := styleAt(style, spans, int(g.Cluster))
				if st.Strike {
					return st.TextColor
				}
				return Vec4{}
			})
		}
		if hasSelection {
			appendAdvanceBands(&rects, stamps, selOrigin[1], selHeight, func(g *glyphStamp) Vec4 {
				i := int(g.Cluster)
				if i >= selectionFrom && i < selectionTo {
					return selectionColor
				}
				return Vec4{}
			})
		}
		ui.current.paintRects = rects
	})
}

type underlineSpec struct {
	color Vec4
	y     float32
	h     float32
}

func appendUnderlineBands(dst *[]paintRect, stamps []glyphStamp, baseY float32, style TextStyleAttrs, spans []StyleSpan) {
	var x, runX, runW float32
	var runSpec underlineSpec
	var have bool
	flush := func() {
		if have && runSpec.color != (Vec4{}) && runW > 0 {
			*dst = append(*dst, paintRect{Origin: Vec2{runX, runSpec.y}, Size: Vec2{runW, runSpec.h}, Color: runSpec.color})
		}
		have = false
		runW = 0
	}
	for i := range stamps {
		g := &stamps[i]
		if g.Advance <= 0 {
			continue
		}
		st := styleAt(style, spans, int(g.Cluster))
		var spec underlineSpec
		if st.Underline {
			c := st.UnderlineColor
			if c == (Vec4{}) {
				c = st.TextColor
			}
			h := st.UnderlineThickness
			if h <= 0 {
				h = 1
			}
			spec = underlineSpec{
				color: c,
				y:     baseY + st.UnderlineOffset,
				h:     h,
			}
		}
		if have && spec == runSpec {
			runW += g.Advance
		} else {
			flush()
			runX, runW, runSpec, have = x, g.Advance, spec, true
		}
		x += g.Advance
	}
	flush()
}

func underlineBottomExtent(st TextStyleAttrs) float32 {
	if !st.Underline {
		return 0
	}
	h := st.UnderlineThickness
	if h <= 0 {
		h = 1
	}
	ext := 1 + st.UnderlineOffset + h
	if ext < 0 {
		return 0
	}
	return ext
}

func maxUnderlineBottomExtent(base TextStyleAttrs, spans []StyleSpan) float32 {
	ext := underlineBottomExtent(base)
	for i := range spans {
		if e := underlineBottomExtent(spans[i].Style); e > ext {
			ext = e
		}
	}
	return ext
}

func maxTextSpanUnderlineBottomExtent(base TextStyleAttrs, spans []TextSpan) float32 {
	ext := underlineBottomExtent(base)
	for i := range spans {
		st := TextStyleWith(base, spans[i].mods...)
		if e := underlineBottomExtent(st); e > ext {
			ext = e
		}
		if len(spans[i].hoverMods) > 0 {
			stH := TextStyleWith(st, spans[i].hoverMods...)
			if e := underlineBottomExtent(stH); e > ext {
				ext = e
			}
		}
	}
	return ext
}

func appendAdvanceBands(dst *[]paintRect, stamps []glyphStamp, y, h float32, color func(*glyphStamp) Vec4) {
	var x, runX, runW float32
	var runC Vec4
	var have bool
	flush := func() {
		if have && runC != (Vec4{}) && runW > 0 {
			*dst = append(*dst, paintRect{Origin: Vec2{runX, y}, Size: Vec2{runW, h}, Color: runC})
		}
		have = false
		runW = 0
	}
	for i := range stamps {
		g := &stamps[i]
		c := color(g)
		if have && c == runC {
			runW += g.Advance
		} else {
			flush()
			runX, runW, runC, have = x, g.Advance, c, true
		}
		x += g.Advance
	}
	flush()
}

// glyphEmSize is the layout/raster em for a resolved style. Glyph bitmaps are
// keyed by this height; it must match the size used when shaping advances.
func glyphEmSize(st TextStyleAttrs, fallback f32) f32 {
	if st.FontSize > 0 {
		return st.FontSize
	}
	return fallback
}

// glyphBaselineFrac is the pen baseline as a fraction of the glyph box height.
// Must match softrender/cocoa drawGlyph (Origin.Y + Size[1]*frac + GlyphOffset.Y).
const glyphBaselineFrac = 0.82

// baselineShiftY returns the extra GlyphOffset.Y so a top-aligned glyph box of
// height glyphEm shares a baseline with a line whose em is lineEm:
//
//	penY = top + frac*glyphEm + shift  ==  top + frac*lineEm
func baselineShiftY(lineEm, glyphEm f32) f32 {
	if glyphEm <= 0 || lineEm <= glyphEm {
		return 0
	}
	return glyphBaselineFrac * (lineEm - glyphEm)
}

// faceDescenderDepth is ink below the baseline in logical pixels at em size,
// from already-loaded HHEA/OS2 extents (font units × InvUPM × size). Zero
// when the face is unknown or unparsed.
func faceDescenderDepth(invUPM, descender, size f32) f32 {
	if invUPM <= 0 || size <= 0 {
		return 0
	}
	// OpenType descender is typically negative (below baseline).
	d := descender
	if d > 0 {
		d = -d
	}
	return -d * invUPM * size
}

// fontDescenderDepth looks up a face and returns faceDescenderDepth.
func fontDescenderDepth(fontId FontId, size f32) f32 {
	if fontId == 0 || size <= 0 {
		return 0
	}
	face := GetFace(fontId)
	return faceDescenderDepth(face.InvUPM, face.Descender, size)
}

// CaretHeightForStyle is the caret bar height for a uniform run of style:
// pen baseline (glyphBaselineFrac × em) plus the face's descender depth.
// Falls back to the em when the face has no descender metrics.
func CaretHeightForStyle(style TextStyleAttrs) f32 {
	em := style.FontSize
	if em <= 0 {
		return 0
	}
	fid, _ := findMatchingFontAndGlyph(' ', fontIdsForStyle(style), style.FontAspect)
	d := fontDescenderDepth(fid, em)
	if d <= 0 {
		return em
	}
	return glyphBaselineFrac*em + d
}

// descenderPadForLine is bottom pad for a text line so glyph ink stays inside
// a clipped ancestor. The line box is lineEm tall with the pen at
// glyphBaselineFrac×lineEm; only (1−glyphBaselineFrac)×lineEm is reserved
// below the baseline. Real faces can need more — taken from each segment's
// stored descenderDepth (primary face at that size, inline sizes included).
// Fallback coverage faces do not contribute. Line-to-line spacing is unchanged.
func descenderPadForLine(line *ShapedTextLine, style TextStyleAttrs) f32 {
	if line == nil {
		return 0
	}
	lineEm := style.FontSize
	var maxDepth f32
	for _, s := range line.Segments {
		if s.size > lineEm {
			lineEm = s.size
		}
		if s.descenderDepth > maxDepth {
			maxDepth = s.descenderDepth
		}
	}
	if lineEm <= 0 {
		return 0
	}
	// Empty / trailing-newline line: no segment extents — paragraph primary
	// face at the base size so a blank last line still has a sensible box.
	if maxDepth == 0 {
		em := glyphEmSize(style, lineEm)
		fid, _ := findMatchingFontAndGlyph(' ', fontIdsForStyle(style), style.FontAspect)
		maxDepth = fontDescenderDepth(fid, em)
	}

	reserved := (1 - glyphBaselineFrac) * lineEm
	pad := maxDepth - reserved
	if pad < 0 {
		return 0
	}
	return pad
}

func ShapedTextLayout(shaped ShapedText, style TextStyleAttrs, selectionFrom int, selectionTo int, spans ...StyleSpan) {
	// Compose overlapping spans once; layout only sees disjoint full styles.
	flat := effectiveSpans(style, spans, len(shaped.Runes))
	shapedTextLayoutFlat(shaped, style, selectionFrom, selectionTo, flat, string(shaped.Runes), SelectionColor, 0)
}

// ShapedTextLayoutStyled draws a shaped paragraph with an explicit selection color.
// Transparent zero is literal; the package SelectionColor is not consulted.
func ShapedTextLayoutStyled(shaped ShapedText, style TextStyleAttrs, selectionFrom, selectionTo int, selectionColor Vec4, spans ...StyleSpan) {
	ShapedTextLayoutExt(shaped, style, ShapedTextLayoutAttrs{
		SelectionFrom: selectionFrom, SelectionTo: selectionTo, SelectionColor: selectionColor,
	}, spans...)
}

// ShapedTextLayoutAttrs controls selection paint and line boxes without
// changing shaping, wrapping, or document rune coordinates.
type ShapedTextLayoutAttrs struct {
	SelectionFrom, SelectionTo int
	SelectionColor             Vec4 // literal; zero is transparent
	// RowHeight centers glyphs in rows at least this tall and fills the row
	// height with selection paint. Zero uses the font's natural line spacing.
	RowHeight float32
}

// ShapedTextLayoutExt draws shaped text with explicit selection and row geometry.
func ShapedTextLayoutExt(shaped ShapedText, style TextStyleAttrs, attrs ShapedTextLayoutAttrs, spans ...StyleSpan) {
	flat := effectiveSpans(style, spans, len(shaped.Runes))
	shapedTextLayoutFlat(shaped, style, attrs.SelectionFrom, attrs.SelectionTo, flat, string(shaped.Runes), attrs.SelectionColor, attrs.RowHeight)
}

// shapedTextLayoutFlat is ShapedTextLayout after span flattening: spans must
// be effectiveSpans output. Text calls it directly with the spans it already
// resolved for shaping.
func shapedTextLayoutFlat(shaped ShapedText, style TextStyleAttrs, selectionFrom int, selectionTo int, spans []StyleSpan, source string, selectionColor Vec4, rowHeight float32) {
	ui.anyAccess = true
	// Block size is content-driven; wrap constraint is the parent's cascaded
	// MaxSize (set by Text under a max-width container, or by an explicit
	// MaxWidth host). Soft-wrap line breaks were already applied at shape time.
	var blockAttrs AttrSet
	// TODO: allow text attribute to control alignment
	if shaped.BaseDir == RTL {
		blockAttrs.SelfAlign = AlignEnd
	}
	if n := len(shaped.Lines); n > 0 && rowHeight <= 0 {
		padTop := shaped.Lines[n-1].descenderPad
		padBottom := padTop
		if ext := maxUnderlineBottomExtent(style, spans); ext > padBottom {
			padBottom = ext
		}
		blockAttrs.Padding[PAD_TOP] = padTop
		blockAttrs.Padding[PAD_BOTTOM] = padBottom
	}
	if len(shaped.Lines) > 0 && style.Overflow == TextOverflowClip && (style.MaxLines > 0 || style.NoWrap) {
		blockAttrs.Clip = true
	}

	// A single line with no spans, no base decorations, and no selection — the
	// overwhelmingly common label — folds the line onto the block: one
	// container instead of two. The line container otherwise only contributes
	// its min box (the first line has zero leading) plus decoration bands,
	// absent here. Same outer geometry: glyphs at y = descender pad via the
	// block's top pad.
	hasBaseDecor := style.Underline || style.Strike || style.Background != (Vec4{})
	if len(shaped.Lines) == 1 && len(spans) == 0 && !hasBaseDecor && selectionFrom == selectionTo && rowHeight <= 0 {
		line := &shaped.Lines[0]
		lineEm := line.lineEm
		if lineEm <= 0 {
			lineEm = style.FontSize
		}
		blockAttrs.Row = true
		if shaped.BaseDir == RTL {
			blockAttrs.MainAlign = AlignEnd
		}
		blockAttrs.MinSize[0] = line.Width
		// MinSize is the outer box: em plus the symmetric descender pads.
		blockAttrs.MinSize[1] = lineEm + 2*blockAttrs.Padding[PAD_TOP]
		Container(blockAttrs, func() {
			ui.current.accessText = source
			ui.current.textRunWidth = line.Width
			ui.current.textRunEm = line.maxEm
			ui.current.glyphData = line.runData
			ui.current.glyphRunColor = style.TextColor
		})
		return
	}

	var nextLinePaddingTop float32 // to manage spaces between lines

	Container(blockAttrs, func() {
		ui.current.accessText = source
		for idx := range shaped.Lines {
			line := &shaped.Lines[idx]
			shapedTextLineLayoutColor(line, style, spans, shaped.BaseDir, selectionFrom, selectionTo, &nextLinePaddingTop, selectionColor, rowHeight)
		}
	})
}

func isRegionalIndicator(r rune) bool {
	return r >= 0x1F1E6 && r <= 0x1F1FF
}

func isGraphemeExtender(r rune) bool {
	return unicode.IsMark(r) ||
		(r >= 0xFE00 && r <= 0xFE0F) ||
		(r >= 0xE0100 && r <= 0xE01EF) ||
		(r >= 0x1F3FB && r <= 0x1F3FF) ||
		(r >= 0xE0020 && r <= 0xE007F)
}

// NextGraphemeEnd returns the exclusive end rune index of the grapheme cluster
// starting at runes[i], keeping combining marks, variation selectors, skin-tone
// modifiers, ZWJ emoji sequences, regional indicator pairs, and CRLF intact.
func NextGraphemeEnd(runes []rune, i int) int {
	n := len(runes)
	if i >= n {
		return n
	}
	if runes[i] == '\r' && i+1 < n && runes[i+1] == '\n' {
		return i + 2
	}
	end := i + 1
	if isRegionalIndicator(runes[i]) && end < n && isRegionalIndicator(runes[end]) {
		end++
	}
	for {
		for end < n && isGraphemeExtender(runes[end]) {
			end++
		}
		if end < n && runes[end] == '\u200D' {
			end++
			if end < n {
				end++
				continue
			}
		}
		break
	}
	return end
}

// TruncateGraphemeSafe returns the longest prefix of s containing at most
// maxRunes runes without splitting a grapheme cluster.
func TruncateGraphemeSafe(s string, maxRunes int) string {
	if maxRunes <= 0 || s == "" {
		return ""
	}
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	cut := 0
	for cut < len(runes) {
		next := NextGraphemeEnd(runes, cut)
		if next > maxRunes {
			break
		}
		cut = next
	}
	if cut == 0 {
		return ""
	}
	return string(runes[:cut])
}

// HitSpan tests pt against the visual glyph boxes of shaped inside contentRect
// (shifted by scroll), returning the matching StyleSpan's Tag, rune index, and
// whether a tagged span was hit. Works with wrapping, bidi, RTL alignment,
// ellipsis, and ruby annotations with zero heap allocations.
func HitSpan(shaped ShapedText, contentRect Rect, scroll Vec2, pt Vec2, spans []StyleSpan) (tag any, runeIdx int, ok bool) {
	if len(shaped.Lines) == 0 || len(spans) == 0 {
		return nil, -1, false
	}
	lineY := contentRect.Origin[1] - scroll[1]
	lastLine := len(shaped.Lines) - 1
	for li := range shaped.Lines {
		line := &shaped.Lines[li]
		lineEm := line.lineEm
		if lineEm <= 0 {
			lineEm = line.Height
		}
		hitH := max(line.Height, lineEm)
		if li == lastLine {
			hitH = max(lineEm+2, line.Height)
		}
		if pt[1] >= lineY && pt[1] < lineY+hitH {
			lineX := contentRect.Origin[0] - scroll[0]
			if shaped.BaseDir == RTL && contentRect.Size[0] > line.Width {
				lineX += contentRect.Size[0] - line.Width
			}
			x := lineX
			for si := range line.stamps {
				st := &line.stamps[si]
				if st.Advance <= 0 {
					continue
				}
				if pt[0] >= x && pt[0] < x+st.Advance {
					if st.Cluster < 0 {
						return nil, -1, false
					}
					rIdx := int(st.Cluster)
					for j := len(spans) - 1; j >= 0; j-- {
						sp := &spans[j]
						if sp.Tag != nil && rIdx >= sp.From && rIdx < sp.To {
							return sp.Tag, rIdx, true
						}
					}
					return nil, rIdx, false
				}
				x += st.Advance
			}
			return nil, -1, false
		}
		lineY += line.Height
	}
	return nil, -1, false
}

// StampSpanInteraction records the hovered and clicked span tags for the
// current container so HoveredSpan / ClickedSpan / *Of can read them back.
func StampSpanInteraction(hovered, clicked any) {
	if ui.current == nil {
		return
	}
	ui.current.spanHovered = hovered
	ui.current.spanClicked = clicked
	ui.current.spanStamped = true
}

// HoveredSpan returns the hovered span Tag stamped on the current container, or
// on its last child (e.g. immediately after Text() or RichText()).
func HoveredSpan() any {
	if ui.current == nil {
		return nil
	}
	if ui.current.spanStamped {
		return ui.current.spanHovered
	}
	if n := len(ui.current.children); n > 0 {
		return ui.current.children[n-1].spanHovered
	}
	return nil
}

// ClickedSpan returns the clicked span Tag stamped on the current container, or
// on its last child (e.g. immediately after Text() or RichText()).
func ClickedSpan() any {
	if ui.current == nil {
		return nil
	}
	if ui.current.spanStamped {
		return ui.current.spanClicked
	}
	if n := len(ui.current.children); n > 0 {
		return ui.current.children[n-1].spanClicked
	}
	return nil
}

// HoveredSpanOf returns the hovered span Tag stamped on id during this frame.
func HoveredSpanOf(id ContainerId) any {
	n := resolveIdent(id)
	if n == nil || n.frameContainer == nil || n.frameContainerNum != ui.FrameNumber {
		return nil
	}
	return n.frameContainer.spanHovered
}

// ClickedSpanOf returns the clicked span Tag stamped on id during this frame.
func ClickedSpanOf(id ContainerId) any {
	n := resolveIdent(id)
	if n == nil || n.frameContainer == nil || n.frameContainerNum != ui.FrameNumber {
		return nil
	}
	return n.frameContainer.spanClicked
}

func anySpanHasTag(spans []TextSpan) bool {
	for i := range spans {
		if spans[i].Tag != nil {
			return true
		}
	}
	return false
}

// Generated by ChatGPT (initially)
func SafeTruncateUTF8(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	cut := limit
	backstop := max(0, limit-4)

	// step back while in continuation bytes (10xxxxxx)
	for cut > backstop && (s[cut]&0xC0) == 0x80 {
		cut--
	}
	return s[:cut]
}

// Text renders a run of text as a leaf of the current container.
// style is a fully resolved paragraph base — usually TextStyle(mods...) so the
// current container text style is the starting point. spans are optional range
// styles resolved against that same base (see Span).
//
// Soft-wrap width is the current container's content-box max width: MaxSize[0]
// minus horizontal padding (including a MaxSize cascaded from an ancestor).
// Zero MaxSize means unconstrained (no soft wrap). Matches TextInput and the
// MaxSize cascade peel for children.
//
// Label is the convenience for current text style + call-local mods with no spans.
func Text(label string, style TextStyleAttrs, spans ...TextSpan) {
	text(label, style, false, spans...)
}

// DecorativeText draws text without exposing its characters to assistive
// technology. Icon fonts use this; the surrounding control supplies a label.
func DecorativeText(label string, style TextStyleAttrs) {
	text(label, style, true)
}

type iconRunKey struct {
	FontId   FontId
	GlyphId  GlyphId
	BoxEm    f32
	RasterEm f32
}

type iconRunEntry struct {
	Width f32
	Data  *GlyphRunData
}

// DecorativeIcon draws a single icon glyph rasterized at style.FontSize × scale
// and centered vertically on the face's ascender/descender midpoint inside a
// layout box whose height remains style.FontSize. Like DecorativeText, the
// character is not exposed to assistive technology.
func DecorativeIcon(r rune, style TextStyleAttrs, scale f32) {
	if r == 0 {
		return
	}
	res.syncShapeCachesToEpoch()
	boxEm := style.FontSize
	if boxEm <= 0 {
		boxEm = DefaultTextSize
	}
	if scale <= 0 {
		scale = 1
	}
	rasterEm := boxEm * scale

	var fontId FontId
	var glyphId GlyphId
	for _, fid := range fontIdsForStyle(style) {
		gid := LookupGlyph(fid, r)
		if gid != 0 && !GetFace(fid).colorPaintOnly {
			fontId, glyphId = fid, gid
			break
		}
	}
	if fontId == 0 && style.FontAspect != DefaultFontAspect() {
		norm := style
		norm.FontAspect = DefaultFontAspect()
		for _, fid := range fontIdsForStyle(norm) {
			gid := LookupGlyph(fid, r)
			if gid != 0 && !GetFace(fid).colorPaintOnly {
				fontId, glyphId = fid, gid
				break
			}
		}
	}
	if (fontId == 0 || glyphId == 0) && (style.fontFamilies == nil || style.fontFamilies == emptyFamilyList) {
		fontId, glyphId = FallbackFontFor(r, style.FontAspect)
	}
	if fontId == 0 || glyphId == 0 {
		return
	}

	key := iconRunKey{FontId: fontId, GlyphId: glyphId, BoxEm: boxEm, RasterEm: rasterEm}
	entry, ok := res.iconRunCache.Get(key)
	if !ok {
		advUnits := XAdvance(fontId, glyphId)
		face := GetFace(fontId)
		width := rasterEm
		fontMidEm := f32(0.5)
		if face.InvUPM > 0 {
			if advUnits > 0 {
				width = advUnits * face.InvUPM * rasterEm
			}
			fontMidEm = (face.Ascender + face.Descender) * 0.5 * face.InvUPM
		}
		offsetY := 0.5*boxEm + (fontMidEm-glyphBaselineFrac)*rasterEm
		run := GlyphRun{
			Rect:        Rect{Size: Vec2{width, rasterEm}},
			FontId:      fontId,
			GlyphId:     glyphId,
			GlyphOffset: Vec2{0, offsetY},
		}
		entry = iconRunEntry{
			Width: width,
			Data:  ownGlyphRunData([]GlyphRun{run}),
		}
		res.iconRunCache.Set(key, entry)
	}

	var blockAttrs AttrSet
	blockAttrs.Row = true
	blockAttrs.MinSize = Vec2{entry.Width, boxEm}
	Container(blockAttrs, func() {
		ui.current.textRunWidth = entry.Width
		ui.current.textRunEm = rasterEm
		ui.current.glyphData = entry.Data
		ui.current.glyphRunColor = style.TextColor
	})
}

func text(label string, style TextStyleAttrs, decorative bool, spans ...TextSpan) {
	// For performance reasons, do not accept text larger than 16kb
	// We will add a segmented text view in the future to handle large text blobs
	label = SafeTruncateUTF8(label, 16*1024)

	var maxWidth float32
	if ui.current != nil && ui.current.MaxSize[0] > 0 {
		maxWidth = ui.current.MaxSize[0] - PadSize(ui.current.Padding)[0]
		if maxWidth < 0 {
			maxWidth = 0
		}
	}
	source := label
	if decorative {
		source = ""
	}
	// Fast path: non-tagged text keeps exact zero-hook layout & 1-container folding.
	if !anySpanHasTag(spans) {
		var flat []StyleSpan
		if len(spans) > 0 {
			flat = effectiveSpans(style, resolveTextSpans(style, spans), utf8.RuneCountInString(label))
		}
		shaped := shapeTextMaxFlat(label, style, maxWidth, flat)
		shapedTextLayoutFlat(shaped, style, 0, 0, flat, source, SelectionColor, 0)
		return
	}

	// Tagged-span interactive path: single block container with per-span hit-testing,
	// hover style resolution, drag-slop click guard, and touch tap support.
	runeCount := utf8.RuneCountInString(label)
	baseFlat := effectiveSpans(style, ResolveTextSpans(style, spans, nil), runeCount)
	shaped := shapeTextMaxFlat(label, style, maxWidth, baseFlat)

	ui.anyAccess = true
	var blockAttrs AttrSet
	if shaped.BaseDir == RTL {
		blockAttrs.SelfAlign = AlignEnd
	}
	if n := len(shaped.Lines); n > 0 {
		padTop := shaped.Lines[n-1].descenderPad
		padBottom := padTop
		if ext := maxTextSpanUnderlineBottomExtent(style, spans); ext > padBottom {
			padBottom = ext
		}
		blockAttrs.Padding[PAD_TOP] = padTop
		blockAttrs.Padding[PAD_BOTTOM] = padBottom
	}
	if len(shaped.Lines) > 0 && style.Overflow == TextOverflowClip && (style.MaxLines > 0 || style.NoWrap) {
		blockAttrs.Clip = true
	}

	Container(blockAttrs, func() {
		ui.current.accessText = source

		type spanInteractState struct {
			pressTag  any
			pressPt   Vec2
			dragMoved bool
			touchId   uint32
			touchTag  any
			touchPt   Vec2
			touchOver bool
		}
		st := Use[spanInteractState]("span-interact")

		const clickSlop float32 = 4
		const slopSq = clickSlop * clickSlop

		screenRect := GetScreenRect()
		contentRect := GetContentRect()
		var hoveredTag, clickedTag any

		// Touch tap tracking for tagged spans.
		if st.touchId != 0 {
			if ti, ok := TouchById(st.touchId); ok {
				dx, dy := ti.Pos[0]-st.touchPt[0], ti.Pos[1]-st.touchPt[1]
				if dx*dx+dy*dy >= slopSq {
					st.touchOver = false
				} else if st.touchOver {
					if !RectContainsPoint(screenRect, ti.Pos) {
						st.touchOver = false
					} else if tag, _, hit := HitSpan(shaped, contentRect, Vec2{}, ti.Pos, baseFlat); !hit || tag != st.touchTag {
						st.touchOver = false
					}
				}
				if st.touchOver {
					hoveredTag = st.touchTag
				}
			} else {
				if st.touchOver && st.touchTag != nil {
					clickedTag = st.touchTag
					RequestNextFrame()
				}
				st.touchId, st.touchTag, st.touchOver = 0, nil, false
			}
		}
		if st.touchId == 0 && IsTouched() {
			for _, id := range TouchingIds(nil) {
				if ti, ok := TouchById(id); ok && RectContainsPoint(screenRect, ti.Pos) {
					if tag, _, hit := HitSpan(shaped, contentRect, Vec2{}, ti.Pos, baseFlat); hit {
						st.touchId = id
						st.touchTag = tag
						st.touchPt = ti.Pos
						st.touchOver = true
						hoveredTag = tag
						break
					}
				}
			}
		}

		// Mouse hover and click-with-slop tracking (only engage PressAction on tagged spans).
		if !GetInputState().MouseFromTouch {
			pt := GetInputState().MousePoint
			if IsHovered() && RectContainsPoint(screenRect, pt) {
				if tag, _, hit := HitSpan(shaped, contentRect, Vec2{}, pt, baseFlat); hit {
					hoveredTag = tag
				}
			}
			if hoveredTag != nil && !st.dragMoved {
				ModAttrs(DefaultCursor(CursorPointer))
			}
			if hoveredTag != nil || IsActive() {
				mouse := GetFrameInput().Mouse
				isPrimary := GetInputState().MouseButton == MousePrimary
				if mouse.Has(MouseClick) && isPrimary && hoveredTag != nil {
					st.pressTag = hoveredTag
					st.pressPt = pt
					st.dragMoved = false
				}
				released := PressAction()
				if IsActive() && st.pressTag != nil && !st.dragMoved {
					dx, dy := pt[0]-st.pressPt[0], pt[1]-st.pressPt[1]
					if dx*dx+dy*dy >= slopSq {
						st.dragMoved = true
						st.pressTag = nil
					}
				}
				if released {
					if st.pressTag != nil && !st.dragMoved && hoveredTag == st.pressTag {
						dx, dy := pt[0]-st.pressPt[0], pt[1]-st.pressPt[1]
						if dx*dx+dy*dy < slopSq {
							clickedTag = st.pressTag
						}
					}
					st.pressTag = nil
					st.dragMoved = false
				} else if !IsActive() {
					st.pressTag = nil
					st.dragMoved = false
				}
			} else {
				st.pressTag = nil
				st.dragMoved = false
			}
		}

		StampSpanInteraction(hoveredTag, clickedTag)

		paintFlat := baseFlat
		paintShaped := shaped
		if hoveredTag != nil {
			hoverFlat := effectiveSpans(style, ResolveTextSpans(style, spans, hoveredTag), runeCount)
			paintFlat = hoverFlat
			if !spansShapeEqual(style, baseFlat, hoverFlat) {
				paintShaped = shapeTextMaxFlat(label, style, maxWidth, hoverFlat)
			}
		}

		var nextLinePaddingTop float32
		for idx := range paintShaped.Lines {
			line := &paintShaped.Lines[idx]
			shapedTextLineLayoutColor(line, style, paintFlat, paintShaped.BaseDir, 0, 0, &nextLinePaddingTop, SelectionColor, 0)
		}
	})
}

type TextLayout struct {
	Segments []GlyphsSegment
}

type GlyphsSegment struct {
	GlyphSegmentProps
	Width           float32
	Height          float32
	EndsWithNewline bool
	Glyphs          []Glyph
	runeStart       int // inclusive start rune index in ShapedText.Runes
	runeEnd         int // exclusive end rune index in ShapedText.Runes
	tabWidth        float32 // four space advances; placement resolves the next stop
	// descenderDepth is ink below the baseline at this segment's em, from
	// the style's primary face (not the coverage/fallback face). Line pad
	// uses the max over the last line instead of GetFace per glyph.
	descenderDepth           float32
	ruby                     []GlyphsSegment
	rubyTop, rubyX           float32
	rubyBaseWidth, rubyWidth float32
	// Natural shape data stays immutable; wrap copies carry final placement.
	rubyEm                     float32
	rubyOverhang               bool
	rubyHeadRoom, rubyTailRoom float32
}

type Glyph struct {
	FontId       FontId
	GlyphId      GlyphId
	Cluster      int32
	Offset       Vec2
	XAdvance     float32
	Width        float32
	em           float32
	styleCluster int32
}

// sharedShapeBuffer is the one HarfBuzz buffer all shaping goes through.
// HarfBuzz's shape-plan cache (the compiled OpenType feature map for a
// face+script+direction+language combination) lives ON the buffer, so a
// fresh buffer per segment recompiles the plan every time — measured at
// ~35% of the entire shaping cost. Shaping is already single-threaded
// (res.hbfonts is accessed unsynchronized under the same assumption).
var sharedShapeBuffer = harfbuzz.NewBuffer()

func shapeSegment(props GlyphSegmentProps, text []rune, start, length int) (s GlyphsSegment) {
	s.GlyphSegmentProps = props
	s.runeStart = start
	s.runeEnd = start + length
	s.EndsWithNewline = length > 0 && text[start+length-1] == '\n'
	s.Glyphs = make([]Glyph, 0, length)

	fontId := props.font

	if fontId == 0 {
		// FIXME should we fill in some values??
		return s
	}

	face := GetFace(fontId)
	// Line box from the style's primary face. Coverage/fallback faces
	// (Arabic, emoji, CJK, …) keep their own advances and outlines; their
	// hhea extents must not inflate pad or inter-line height.
	metricsFace := face
	if props.metrics != 0 && props.metrics != fontId {
		if mf := GetFace(props.metrics); mf.InvUPM > 0 {
			metricsFace = mf
		}
	}
	s.descenderDepth = faceDescenderDepth(metricsFace.InvUPM, metricsFace.Descender, props.size)

	buf := sharedShapeBuffer
	buf.Clear()

	buf.AddRunes(text, start, length)
	buf.Props.Script = props.sc
	buf.Props.Direction = harfbuzz.LeftToRight + harfbuzz.Direction(props.Dir)
	buf.Props.Language = "en-EN"

	// this could set language to utf-8 which would *crash* the language parser!!
	// buf.GuessSegmentProperties() // this seems to just set the default locale language; regardless of content!

	font := res.hbfonts[fontId]
	if font == nil {
		ttf := GetParsedFont(fontId)
		if ttf == nil {
			return s
		}
		font = harfbuzz.NewFont(ttf)
		res.hbfonts[fontId] = font
		// TODO use lru cache instead of map?
	} else {
		touchFont(fontId)
	}

	buf.Shape(font, nil)

	scaleFactor := face.InvUPM * props.size

	s.Height = metricsFace.InvUPM * (metricsFace.Ascender - metricsFace.Descender) * props.size

	for i := range buf.Info {
		inf := buf.Info[i]
		pos := buf.Pos[i]
		r := text[inf.Cluster]

		xAdvance := float32(pos.XAdvance) * scaleFactor
		width := max(xAdvance, GlyphWidth(fontId, inf.Glyph)*scaleFactor)

		// Tabs retain one document cluster and use the requested face's space.
		// Their final advance depends on their position within the line.
		if r == '\t' {
			inf.Glyph = LookupGlyph(fontId, ' ')
			s.tabWidth = XAdvance(fontId, inf.Glyph) * scaleFactor * 4
			width = s.tabWidth
			xAdvance = width
		}
		// Newlines force line breaks at the segment layer; they should
		// still occupy an index for editing, but they must not render as
		// the phantom advance that indents the following hard line.
		if r == '\n' {
			width = 0
			xAdvance = 0
		}

		g.Append(&s.Glyphs, Glyph{
			FontId:       fontId,
			GlyphId:      inf.Glyph,
			Cluster:      int32(inf.Cluster),
			styleCluster: int32(inf.Cluster),
			Offset:       Vec2{float32(pos.XOffset) * scaleFactor, float32(pos.YOffset) * scaleFactor},
			XAdvance:     xAdvance,
			Width:        width,
		})
		// width is accumulated xadvances
		// only the last item we should take the max of width and xadvance but
		// for now we don't bother. we'll look into this if it proves to be a
		// real problem
		s.Width += xAdvance
	}

	return s
}

func produceShapedSegments(runes []rune, dirs []Direction, base TextStyleAttrs, spans []StyleSpan) []GlyphsSegment {
	var allSegments = make([]GlyphsSegment, 0, len(runes)/2)

	var lineNo int

	getSegmentProps := func(i int) GlyphSegmentProps {
		ch := runes[i]
		st := styleAt(base, spans, i)
		ids, primary := st.fontFamilies.resolve(st.FontAspect)
		if primary == 0 {
			primary, _ = findMatchingFontAndGlyph(' ', ids, st.FontAspect)
		}
		fontChar := ch
		if ch == '\n' || ch == '\t' {
			// Structural whitespace uses the same face as ordinary spaces.
			fontChar = ' '
		}
		font, _ := findMatchingFontAndGlyph(fontChar, ids, st.FontAspect)
		return GlyphSegmentProps{
			font:    font,
			metrics: primary,
			size:    st.FontSize,
			sc:      language.LookupScript(ch),
			Dir:     dirs[i],
			isSpace: isSpace(ch),
			isTab:   ch == '\t',
			lineNo:  lineNo,
		}
	}

	var segment = getSegmentProps(0)
	if runes[0] == '\n' {
		lineNo++
	}
	var start = 0
	for i := 1; i < len(runes); i++ {
		segmentNext := getSegmentProps(i)
		if runes[i] == '\n' {
			lineNo++
		}

		// special case!!
		if segmentNext.sc == language.Inherited {
			segmentNext.sc = segment.sc
		}

		if segmentNext != segment {
			length := i - start
			allSegments = append(allSegments, shapeSegment(segment, runes, start, length))
			segment = segmentNext
			start = i
		}
	}
	// last segment!
	length := len(runes) - start
	allSegments = append(allSegments, shapeSegment(segment, runes, start, length))

	return allSegments
}

func isKinsokuNoLineStart(r rune) bool {
	if r < 0x2000 {
		return false
	}
	switch r {
	case '」', '』', '）', '】', '〕', '〉', '》', '］', '｝', '”', '’',
		'〙', '〛', '〟', '｠', '｣',
		'。', '、', '，', '．', '！', '？', '：', '；', '・', 'ー', '〜', '～',
		'…', '‥', '｡', '､', '･', 'ｰ', '‼', '⁇', '⁈', '⁉', '‐', '–', '—',
		'々', 'ゝ', 'ゞ', 'ヽ', 'ヾ', '〻', '〵',
		'ぁ', 'ぃ', 'ぅ', 'ぇ', 'ぉ', 'っ', 'ゃ', 'ゅ', 'ょ', 'ゎ', 'ゕ', 'ゖ',
		'ァ', 'ィ', 'ゥ', 'ェ', 'ォ', 'ッ', 'ャ', 'ュ', 'ョ', 'ヮ', 'ヵ', 'ヶ':
		return true
	}
	return r >= 0x31F0 && r <= 0x31FF
}

func isKinsokuNoLineEnd(r rune) bool {
	if r < 0x2000 {
		return false
	}
	switch r {
	case '「', '『', '（', '【', '〔', '〈', '《', '［', '｛', '“', '‘',
		'〘', '〚', '〝', '｟', '｢':
		return true
	}
	return false
}

func kinsokuProhibitsBreak(prev, next rune) bool {
	return isKinsokuNoLineEnd(prev) || isKinsokuNoLineStart(next)
}

func isCJKBreakScript(sc language.Script) bool {
	return sc == language.Han || sc == language.Hiragana || sc == language.Katakana || sc == language.Bopomofo
}

func segmentFirstRune(seg *GlyphsSegment, runes []rune) rune {
	if seg.runeStart >= 0 && seg.runeStart < len(runes) {
		return runes[seg.runeStart]
	}
	if len(seg.Glyphs) > 0 {
		idx := 0
		if seg.Dir == RTL {
			idx = len(seg.Glyphs) - 1
		}
		if c := int(seg.Glyphs[idx].Cluster); c >= 0 && c < len(runes) {
			return runes[c]
		}
	}
	return 0
}

func segmentLastRune(seg *GlyphsSegment, runes []rune) rune {
	if seg.runeEnd > seg.runeStart && seg.runeEnd <= len(runes) {
		r := runes[seg.runeEnd-1]
		if r == '\n' && seg.runeEnd-2 >= seg.runeStart {
			return runes[seg.runeEnd-2]
		}
		return r
	}
	if len(seg.Glyphs) > 0 {
		idx := len(seg.Glyphs) - 1
		if seg.Dir == RTL {
			idx = 0
		}
		if c := int(seg.Glyphs[idx].Cluster); c >= 0 && c < len(runes) {
			return runes[c]
		}
	}
	return 0
}

func canSplitMidLine(seg *GlyphsSegment, runes []rune) bool {
	if len(seg.ruby) > 0 || seg.isTab || seg.Dir != LTR || len(seg.Glyphs) <= 1 {
		return false
	}
	if isCJKBreakScript(seg.sc) {
		return true
	}
	if seg.sc == language.Common {
		r := segmentFirstRune(seg, runes)
		return r >= 0x2000 && (isKinsokuNoLineStart(r) || isKinsokuNoLineEnd(r))
	}
	return false
}

func undoRubyRightOverhang(seg *GlyphsSegment, orig *GlyphsSegment) {
	if len(seg.ruby) == 0 || !orig.rubyOverhang || len(seg.Glyphs) == 0 {
		return
	}
	readingX := (orig.Width - orig.rubyWidth) * 0.5
	noRightW := orig.Width + (seg.rubyX - readingX)
	if restored := noRightW - seg.Width; restored > 0 {
		seg.Width = noRightW
		seg.Glyphs[len(seg.Glyphs)-1].XAdvance += restored
	}
}

func lineBreakShapedSegments(allSegments, origSegments []GlyphsSegment, runes []rune, style TextStyleAttrs, maxWidth float32) ([]ShapedTextLine, bool) {
	lineHeight := func(height float32) float32 {
		if height <= 0 {
			return style.FontSize
		}
		return height
	}

	maxLines := style.MaxLines
	noSoftWrap := style.NoWrap || maxLines == 1
	ellipsis := style.Overflow == TextOverflowEllipsis
	var hasMoreAfter bool
	var truncated bool

	// break segments into lines
	var lines []ShapedTextLine
	{
		var prevLineNo int
		var widthAcc, height, readingEnd, previousRubyEm float32
		var start int
		var stoppedEarly bool
		for i := 0; i < len(allSegments); i++ {
			natural := allSegments[i]
			var segment GlyphsSegment
			var stopAfterAppend bool
			var rewound bool
			// A candidate is evaluated once here and, if it wraps, once at
			// the new line start. Committed line prefixes are only revisited
			// when CJK kinsoku pulls trailing punctuation/brackets onto the
			// next line.
			for {
				segment = natural
				if natural.tabWidth > 0 {
					segment.Glyphs = slices.Clone(natural.Glyphs)
					segment.Width = 0
					for j := range segment.Glyphs {
						x := widthAcc + segment.Width
						// Tolerate rounding at an exact stop so a tab always
						// advances to the following column, not a tiny sliver.
						stop := (float32(math.Floor(float64(x/natural.tabWidth)+1e-5)) + 1) * natural.tabWidth
						advance := stop - x
						segment.Glyphs[j].XAdvance = advance
						segment.Glyphs[j].Width = advance
						segment.Width += advance
					}
				}
				var borrowLeft, borrowRight, extraBefore float32
				excess := natural.Width - natural.rubyBaseWidth
				baseX := excess * .5
				readingX := (natural.Width - natural.rubyWidth) * .5
				if len(natural.ruby) > 0 && natural.rubyOverhang {
					// At the line start the base stays flush with the margin;
					// a longer reading extends toward the following text.
					if i == start {
						baseX = 0
					}
					readingLimit := float32(0)
					if previousRubyEm > 0 {
						readingLimit = readingEnd
						// Directly adjacent annotations can touch. Intervening
						// plain text reserves clearance even when it has no width.
						if i > start && len(allSegments[i-1].ruby) == 0 {
							readingLimit += .5 * max(previousRubyEm, natural.rubyEm)
						}
					}
					if i > start {
						prev := &allSegments[i-1]
						if prev.Dir == LTR && prev.lineNo == natural.lineNo && prev.size <= natural.size {
							room := max(float32(0), widthAcc+readingX-readingLimit)
							borrowLeft = min(baseX, natural.rubyEm, prev.rubyTailRoom, room)
						}
					}
					// Keep the minimum reading gap even when no neighboring
					// kana remains available for overhang.
					extraBefore = max(float32(0), readingLimit-(widthAcc+readingX-borrowLeft))
					if i+1 < len(allSegments) {
						next := &allSegments[i+1]
						if next.Dir == LTR && next.lineNo == natural.lineNo && next.size <= natural.size {
							borrowRight = min(excess-baseX, natural.rubyEm, next.rubyHeadRoom)
							// Reserve the following kana only if its whole shaped
							// segment fits. Its width cannot change during placement.
							if maxWidth > 0 && widthAcc+(natural.Width-(borrowLeft+borrowRight)+extraBefore)+next.Width > maxWidth {
								borrowRight = 0
							}
						}
					}
					segment.Width = natural.Width - (borrowLeft + borrowRight) + extraBefore
				}
				isLastAllowed := maxLines > 0 && len(lines) == maxLines-1
				forceLineBreak := i > start && segment.lineNo > prevLineNo
				widthOverflow := !noSoftWrap && i > start && maxWidth > 0 && segment.Width+widthAcc > maxWidth
				if forceLineBreak {
					lines = append(lines, ShapedTextLine{
						Segments: allSegments[start:i], Width: widthAcc, Height: lineHeight(height),
					})
					if isLastAllowed {
						hasMoreAfter = true
						truncated = true
						stoppedEarly = true
						break
					}
					start = i
					widthAcc, height, readingEnd, previousRubyEm = 0, 0, 0, 0
					continue
				}
				if widthOverflow {
					if isLastAllowed && ellipsis {
						// Accumulate the overflowing segment onto the last allowed
						// line so truncateLineWithEllipsis can cut inside it rather
						// than leaving a half-empty line before a long word.
						stopAfterAppend = true
					} else {
						// Phase A: for CJK/kinsoku segments, fit a kinsoku-legal
						// prefix onto the current line before wrapping the tail.
						if rem := maxWidth - widthAcc; rem > 0 && canSplitMidLine(&segment, runes) {
							if head, tail, ok := splitSegmentAtWidthEx(segment, runes, rem, false); ok {
								lineSegs := make([]GlyphsSegment, i-start+1)
								copy(lineSegs, allSegments[start:i])
								lineSegs[i-start] = head
								lines = append(lines, ShapedTextLine{
									Segments: lineSegs,
									Width:    widthAcc + head.Width,
									Height:   lineHeight(max(height, head.Height)),
								})
								if isLastAllowed {
									hasMoreAfter = true
									truncated = true
									stoppedEarly = true
									break
								}
								allSegments[i] = tail
								natural = tail
								start = i
								widthAcc, height, readingEnd, previousRubyEm = 0, 0, 0, 0
								continue
							}
						}

						// Phase B: check UAX #14 / JIS X 4051 kinsoku rules across
						// the segment boundary. ASCII/Latin bypasses via r < 0x2000.
						prevR := segmentLastRune(&allSegments[i-1], runes)
						nextR := segmentFirstRune(&segment, runes)
						if kinsokuProhibitsBreak(prevR, nextR) {
							pulledBack := false
							for k := i - 1; k >= start; k-- {
								if head, tail, ok := splitSegmentFromEndKinsoku(allSegments[k], runes); ok {
									lineSegs := make([]GlyphsSegment, k-start+1)
									copy(lineSegs, allSegments[start:k])
									lineSegs[k-start] = head
									var lineW, lineH float32
									for j := range lineSegs {
										lineW += lineSegs[j].Width
										lineH = max(lineH, lineSegs[j].Height)
									}
									lines = append(lines, ShapedTextLine{
										Segments: lineSegs,
										Width:    lineW,
										Height:   lineHeight(lineH),
									})
									if isLastAllowed {
										hasMoreAfter = true
										truncated = true
										stoppedEarly = true
										pulledBack = true
										break
									}
									allSegments[k] = tail
									for j := k + 1; j < i; j++ {
										if origSegments[j].tabWidth > 0 || len(origSegments[j].ruby) > 0 {
											allSegments[j] = origSegments[j]
										}
									}
									start = k
									widthAcc, height, readingEnd, previousRubyEm = 0, 0, 0, 0
									i = k - 1
									rewound = true
									pulledBack = true
									break
								}
								if k > start {
									prevBefore := segmentLastRune(&allSegments[k-1], runes)
									firstOfK := segmentFirstRune(&allSegments[k], runes)
									if !kinsokuProhibitsBreak(prevBefore, firstOfK) {
										undoRubyRightOverhang(&allSegments[k-1], &origSegments[k-1])
										var lineW, lineH float32
										for j := start; j < k; j++ {
											lineW += allSegments[j].Width
											lineH = max(lineH, allSegments[j].Height)
										}
										lines = append(lines, ShapedTextLine{
											Segments: allSegments[start:k],
											Width:    lineW,
											Height:   lineHeight(lineH),
										})
										if isLastAllowed {
											hasMoreAfter = true
											truncated = true
											stoppedEarly = true
											pulledBack = true
											break
										}
										for j := k; j < i; j++ {
											if origSegments[j].tabWidth > 0 || len(origSegments[j].ruby) > 0 {
												allSegments[j] = origSegments[j]
											}
										}
										start = k
										widthAcc, height, readingEnd, previousRubyEm = 0, 0, 0, 0
										i = k - 1
										rewound = true
										pulledBack = true
										break
									}
								}
							}
							if pulledBack {
								break
							}
						}

						lines = append(lines, ShapedTextLine{
							Segments: allSegments[start:i], Width: widthAcc, Height: lineHeight(height),
						})
						if isLastAllowed {
							hasMoreAfter = true
							truncated = true
							stoppedEarly = true
							break
						}
						start = i
						widthAcc, height, readingEnd, previousRubyEm = 0, 0, 0, 0
						continue
					}
				}
				// Emergency cluster-boundary wrap for a single non-ruby segment
				// wider than maxWidth at the start of a fresh line (e.g. long
				// identifiers, URLs, or unbroken CJK/RTL runs).
				if i == start && !noSoftWrap && maxWidth > 0 && !(isLastAllowed && ellipsis) &&
					len(segment.ruby) == 0 && !segment.isTab && len(segment.Glyphs) > 1 && segment.Width > maxWidth {
					for !(isLastAllowed && ellipsis) && len(segment.Glyphs) > 1 && segment.Width > maxWidth {
						head, tail, ok := splitSegmentAtWidthEx(segment, runes, maxWidth, true)
						if !ok {
							break
						}
						lines = append(lines, ShapedTextLine{
							Segments: []GlyphsSegment{head},
							Width:    head.Width,
							Height:   lineHeight(head.Height),
						})
						if isLastAllowed {
							hasMoreAfter = true
							truncated = true
							stoppedEarly = true
							break
						}
						segment = tail
						isLastAllowed = maxLines > 0 && len(lines) == maxLines-1
					}
					if stoppedEarly {
						break
					}
				}
				if len(segment.ruby) > 0 {
					segment.rubyX = readingX - borrowLeft + extraBefore
					segment.Glyphs = slices.Clone(natural.Glyphs)
					for j := range segment.Glyphs {
						segment.Glyphs[j].Offset[0] += baseX - borrowLeft + extraBefore
					}
					if n := len(segment.Glyphs); n > 0 {
						segment.Glyphs[n-1].XAdvance += segment.Width - natural.rubyBaseWidth
					}
					readingEnd = widthAcc + segment.rubyX + segment.rubyWidth
					previousRubyEm = natural.rubyEm
				}
				break
			}
			if stoppedEarly {
				break
			}
			if rewound {
				continue
			}
			allSegments[i] = segment
			widthAcc += segment.Width
			height = max(height, segment.Height)
			prevLineNo = segment.lineNo
			if stopAfterAppend {
				if i+1 < len(allSegments) {
					hasMoreAfter = true
				}
				lines = append(lines, ShapedTextLine{
					Segments: allSegments[start : i+1],
					Width:    widthAcc,
					Height:   lineHeight(height),
				})
				stoppedEarly = true
				break
			}
		}
		if !stoppedEarly {
			lines = append(lines, ShapedTextLine{
				Segments: allSegments[start:],
				Width:    widthAcc,
				Height:   lineHeight(height),
			})
			if allSegments[len(allSegments)-1].EndsWithNewline && (maxLines <= 0 || len(lines) < maxLines) {
				lines = append(lines, ShapedTextLine{
					Height: lineHeight(height),
				})
			}
		}
	}

	var baseDir = allSegments[0].Dir

	// Truncate overflowing or line-capped lines in logical order before bidi
	// reversal so ellipsis placement automatically mirrors for RTL paragraphs.
	for i := range lines {
		line := &lines[i]
		isLast := i == len(lines)-1
		overflowsWidth := maxWidth > 0 && line.Width > maxWidth
		if ellipsis && (overflowsWidth || (isLast && hasMoreAfter)) {
			truncateLineWithEllipsis(line, runes, style, baseDir, maxWidth)
			truncated = true
		} else if overflowsWidth {
			truncated = true
		}
	}

	var reverseDir = baseDir ^ 1 // flips the lower bit, and we only have two values, so

	// reverse continuous reverse runs
	for i := range lines {
		line := &lines[i]

		// if RTL, flip the entire thing first, then flip LTR runs
		// if LTR, just flip RTL runs
		if baseDir == RTL {
			slices.Reverse(line.Segments)
		}

		var dir = baseDir
		var start = 0
		for i := range line.Segments {
			dir1 := line.Segments[i].Dir
			if dir == baseDir && dir1 == reverseDir {
				// start of a new reverse run
				start = i
				dir = dir1
			} else if dir == reverseDir && dir1 == baseDir {
				// end of revers run
				slices.Reverse(line.Segments[start:i])
				start = -1
				dir = dir1
			}
		}
		// last reverse run!
		if dir == reverseDir {
			slices.Reverse(line.Segments[start:])
		}
	}

	for i := range lines {
		line := &lines[i]
		line.descenderPad = descenderPadForLine(line, style)
		line.firstCluster = lineFirstCluster(line)

		lineEm := style.FontSize
		var baseHeight float32
		n := 0
		for _, s := range line.Segments {
			if s.size > lineEm {
				lineEm = s.size
			}
			n += len(s.Glyphs)
			line.rubyTop = max(line.rubyTop, s.rubyTop)
			baseHeight = max(baseHeight, s.Height-s.rubyTop)
			for _, reading := range s.ruby {
				n += len(reading.Glyphs)
			}
		}
		if lineEm <= 0 {
			lineEm = style.FontSize
		}
		line.lineEm = lineEm + line.rubyTop
		if line.rubyTop > 0 {
			line.Height = max(line.Height, baseHeight+line.rubyTop)
		}
		if style.LineHeight > 0 && !math.IsNaN(float64(style.LineHeight)) && !math.IsInf(float64(style.LineHeight), 0) {
			line.Height *= style.LineHeight
		}
		if style.LineGap != 0 && !math.IsNaN(float64(style.LineGap)) && !math.IsInf(float64(style.LineGap), 0) {
			line.Height += style.LineGap
		}
		if (style.LineHeight > 0 || style.LineGap != 0) && line.Height < line.lineEm {
			line.Height = line.lineEm
		}

		stamps := make([]glyphStamp, 0, n)
		runs := make([]GlyphRun, 0, n)
		var x float32
		var maxEm float32
		for _, s := range line.Segments {
			em := s.size
			if em <= 0 {
				em = lineEm
			}
			shift := baselineShiftY(lineEm, em)
			groupX := x
			for j := range s.Glyphs {
				g := &s.Glyphs[j]
				glyphEm := em
				glyphShift := shift
				if g.em > 0 {
					glyphEm = g.em
					glyphShift = baselineShiftY(lineEm, glyphEm)
				}
				paintCluster := g.styleCluster
				stamps = append(stamps, glyphStamp{Advance: g.XAdvance, Cluster: paintCluster})
				runs = append(runs, GlyphRun{
					Rect:        Rect{Origin: Vec2{x, line.rubyTop}, Size: Vec2{g.XAdvance, glyphEm}},
					FontId:      g.FontId,
					GlyphId:     g.GlyphId,
					GlyphOffset: Vec2{g.Offset[0], g.Offset[1] + glyphShift},
				})
				x += g.XAdvance
				if em > maxEm {
					maxEm = em
				}
			}
			readingX := groupX + s.rubyX
			var readingEm float32
			for _, reading := range s.ruby {
				readingEm = max(readingEm, reading.size)
			}
			for _, reading := range s.ruby {
				for _, g := range reading.Glyphs {
					stamps = append(stamps, glyphStamp{Cluster: g.styleCluster})
					runs = append(runs, GlyphRun{
						Rect:   Rect{Origin: Vec2{readingX, line.rubyTop - s.rubyTop}, Size: Vec2{g.XAdvance, reading.size}},
						FontId: g.FontId, GlyphId: g.GlyphId, GlyphOffset: Vec2{g.Offset[0], g.Offset[1] + baselineShiftY(readingEm, reading.size)},
					})
					readingX += g.XAdvance
				}
			}
		}
		line.stamps = stamps
		line.runs = runs
		line.runData = ownGlyphRunData(runs)
		line.maxEm = maxEm + line.rubyTop
	}

	return lines, truncated
}

type ltrGlyphUnit struct {
	glyphStart int
	glyphEnd   int
	firstRune  rune
	lastRune   rune
	width      float32
}

func collectLTRGlyphUnits(seg *GlyphsSegment, runes []rune, buf []ltrGlyphUnit) []ltrGlyphUnit {
	units := buf[:0]
	gn := len(seg.Glyphs)
	for gi := 0; gi < gn; {
		c0 := int(seg.Glyphs[gi].Cluster)
		gEnd := c0 + 1
		if c0 >= 0 && c0 < len(runes) {
			gEnd = NextGraphemeEnd(runes, c0)
		}
		uStart := gi
		var unitW float32
		for gi < gn {
			c := int(seg.Glyphs[gi].Cluster)
			if c != c0 && (c < c0 || c >= gEnd) {
				break
			}
			unitW += seg.Glyphs[gi].XAdvance
			gi++
		}
		var firstR, lastR rune
		if c0 >= 0 && c0 < len(runes) {
			firstR = runes[c0]
			lastIdx := min(gEnd, len(runes)) - 1
			if lastIdx >= c0 {
				lastR = runes[lastIdx]
			} else {
				lastR = firstR
			}
		}
		units = append(units, ltrGlyphUnit{
			glyphStart: uStart,
			glyphEnd:   gi,
			firstRune:  firstR,
			lastRune:   lastR,
			width:      unitW,
		})
	}
	return units
}

func splitLTRSegmentAtGlyph(seg GlyphsSegment, split int, headW float32) (head, tail GlyphsSegment) {
	splitRune := int(seg.Glyphs[split].Cluster)
	head = seg
	head.Glyphs = seg.Glyphs[:split]
	head.Width = headW
	head.EndsWithNewline = false
	head.runeStart = seg.runeStart
	head.runeEnd = splitRune
	head.rubyTailRoom = 0

	tail = seg
	tail.Glyphs = seg.Glyphs[split:]
	tail.Width = 0
	for j := range tail.Glyphs {
		tail.Width += tail.Glyphs[j].XAdvance
	}
	tail.EndsWithNewline = seg.EndsWithNewline
	tail.runeStart = splitRune
	tail.runeEnd = seg.runeEnd
	tail.rubyHeadRoom = 0
	return head, tail
}

// splitSegmentAtWidthEx splits a single non-ruby, non-tab segment at a
// HarfBuzz/Unicode grapheme cluster boundary that respects CJK kinsoku rules.
// When forceProgress is true (line-start emergency wrap), at least one cluster
// is kept in head even if no kinsoku-legal split fits in maxWidth.
func splitSegmentAtWidthEx(seg GlyphsSegment, runes []rune, maxWidth float32, forceProgress bool) (head, tail GlyphsSegment, didSplit bool) {
	gn := len(seg.Glyphs)
	if gn <= 1 {
		return seg, GlyphsSegment{}, false
	}
	if seg.Dir == RTL {
		gi := gn - 1
		var headW float32
		split := gn
		for gi >= 0 {
			c0 := int(seg.Glyphs[gi].Cluster)
			gEnd := c0 + 1
			if c0 >= 0 && c0 < len(runes) {
				gEnd = NextGraphemeEnd(runes, c0)
			}
			var unitW float32
			for gi >= 0 {
				c := int(seg.Glyphs[gi].Cluster)
				if c != c0 && (c < c0 || c >= gEnd) {
					break
				}
				unitW += seg.Glyphs[gi].XAdvance
				gi--
			}
			unitStart := gi + 1
			if (split == gn && forceProgress) || headW+unitW <= maxWidth {
				split = unitStart
				headW += unitW
			} else {
				break
			}
		}
		if split <= 0 || split >= gn {
			return seg, GlyphsSegment{}, false
		}
		// Never split off a solitary zero-width trailing '\n' onto its own line.
		if split == 1 {
			if c := int(seg.Glyphs[0].Cluster); c >= 0 && c < len(runes) && runes[c] == '\n' {
				return seg, GlyphsSegment{}, false
			}
		}
		splitRune := int(seg.Glyphs[split-1].Cluster)
		head = seg
		head.Glyphs = seg.Glyphs[split:]
		head.Width = headW
		head.EndsWithNewline = false
		head.runeStart = seg.runeStart
		head.runeEnd = splitRune

		tail = seg
		tail.Glyphs = seg.Glyphs[:split]
		tail.Width = 0
		for j := range tail.Glyphs {
			tail.Width += tail.Glyphs[j].XAdvance
		}
		tail.EndsWithNewline = seg.EndsWithNewline
		tail.runeStart = splitRune
		tail.runeEnd = seg.runeEnd
		return head, tail, true
	}

	// LTR: glyphs are in logical left-to-right order.
	var unitBuf [64]ltrGlyphUnit
	units := collectLTRGlyphUnits(&seg, runes, unitBuf[:0])
	if len(units) <= 1 {
		return seg, GlyphsSegment{}, false
	}

	var headW float32
	splitIdx := 0
	for k := range units {
		if (splitIdx == 0 && forceProgress) || headW+units[k].width <= maxWidth {
			splitIdx = k + 1
			headW += units[k].width
		} else {
			break
		}
	}
	if splitIdx <= 0 || splitIdx >= len(units) {
		return seg, GlyphsSegment{}, false
	}
	// Never split off a solitary zero-width trailing '\n' onto its own line.
	if splitIdx == len(units)-1 && units[splitIdx].firstRune == '\n' {
		return seg, GlyphsSegment{}, false
	}

	// Respect CJK kinsoku prohibition at the candidate split point.
	cand := splitIdx
	candW := headW
	for cand > 0 && kinsokuProhibitsBreak(units[cand-1].lastRune, units[cand].firstRune) {
		cand--
		candW -= units[cand].width
	}
	if cand > 0 {
		splitIdx = cand
		headW = candW
	} else if !forceProgress {
		return seg, GlyphsSegment{}, false
	}

	head, tail = splitLTRSegmentAtGlyph(seg, units[splitIdx].glyphStart, headW)
	return head, tail, true
}

// splitSegmentFromEndKinsoku finds the rightmost kinsoku-legal split inside a
// CJK/kinsoku segment so trailing punctuation or an opening bracket can pull
// the minimal preceding grapheme(s) onto the next line.
func splitSegmentFromEndKinsoku(seg GlyphsSegment, runes []rune) (head, tail GlyphsSegment, didSplit bool) {
	if !canSplitMidLine(&seg, runes) {
		return seg, GlyphsSegment{}, false
	}
	var unitBuf [64]ltrGlyphUnit
	units := collectLTRGlyphUnits(&seg, runes, unitBuf[:0])
	if len(units) <= 1 {
		return seg, GlyphsSegment{}, false
	}
	for cand := len(units) - 1; cand > 0; cand-- {
		if !kinsokuProhibitsBreak(units[cand-1].lastRune, units[cand].firstRune) {
			var headW float32
			for k := 0; k < cand; k++ {
				headW += units[k].width
			}
			head, tail = splitLTRSegmentAtGlyph(seg, units[cand].glyphStart, headW)
			return head, tail, true
		}
	}
	return seg, GlyphsSegment{}, false
}

func makeEllipsisSegment(style TextStyleAttrs, baseDir Direction) GlyphsSegment {
	ids, primary := style.fontFamilies.resolve(style.FontAspect)
	if primary == 0 {
		primary, _ = findMatchingFontAndGlyph(' ', ids, style.FontAspect)
	}
	ellFont, ellGid := findMatchingFontAndGlyph('\u2026', ids, style.FontAspect)
	return shapeEllipsisSegment(style, baseDir, ellFont, ellGid, primary)
}

func shapeEllipsisSegment(style TextStyleAttrs, baseDir Direction, ellFont FontId, ellGid GlyphId, primary FontId) GlyphsSegment {
	if ellFont != 0 && ellGid != 0 {
		props := GlyphSegmentProps{
			font:    ellFont,
			metrics: primary,
			size:    style.FontSize,
			sc:      language.Common,
			Dir:     baseDir,
		}
		seg := shapeSegment(props, []rune{'\u2026'}, 0, 1)
		seg.Dir = baseDir
		return seg
	}
	dots := []rune("...")
	segs := produceShapedSegments(dots, []Direction{baseDir, baseDir, baseDir}, style, nil)
	if len(segs) == 0 {
		return GlyphsSegment{GlyphSegmentProps: GlyphSegmentProps{size: style.FontSize, Dir: baseDir}}
	}
	seg := segs[0]
	for k := 1; k < len(segs); k++ {
		seg.Glyphs = append(seg.Glyphs, segs[k].Glyphs...)
		seg.Width += segs[k].Width
		seg.Height = max(seg.Height, segs[k].Height)
	}
	seg.Dir = baseDir
	return seg
}

func prevGraphemeStart(runes []rune, lo, cur int) int {
	p := lo
	for p < cur {
		next := NextGraphemeEnd(runes, p)
		if next >= cur {
			return p
		}
		p = next
	}
	return lo
}

func truncateLineWithEllipsis(line *ShapedTextLine, runes []rune, style TextStyleAttrs, baseDir Direction, maxWidth float32) {
	ellSeg := makeEllipsisSegment(style, baseDir)
	if maxWidth > 0 && ellSeg.Width > maxWidth {
		line.Segments = nil
		line.Width = 0
		return
	}

	// Copy segment slice without mutating the unwrapped cache and strip any
	// trailing '\n' glyph (zero advance) before computing kept content.
	src := line.Segments
	if n := len(src); n > 0 && src[n-1].EndsWithNewline {
		last := src[n-1]
		if gn := len(last.Glyphs); gn > 0 {
			// Logical last glyph is last for LTR, first for RTL.
			dropIdx := gn - 1
			if last.Dir == RTL {
				dropIdx = 0
			}
			if c := int(last.Glyphs[dropIdx].Cluster); c >= 0 && c < len(runes) && runes[c] == '\n' {
				trimmed := slices.Clone(last.Glyphs)
				trimmed = slices.Delete(trimmed, dropIdx, dropIdx+1)
				last.Glyphs = trimmed
				last.EndsWithNewline = false
				if last.runeEnd > last.runeStart && runes[last.runeEnd-1] == '\n' {
					last.runeEnd--
				}
				srcCopy := slices.Clone(src)
				if len(last.Glyphs) == 0 {
					srcCopy = srcCopy[:n-1]
				} else {
					srcCopy[n-1] = last
				}
				src = srcCopy
			}
		}
	}

	budget := float32(math.MaxFloat32)
	if maxWidth > 0 {
		budget = maxWidth - ellSeg.Width
	}

	kept := make([]GlyphsSegment, 0, len(src)+1)
	var accW float32

	for _, seg := range src {
		if accW+seg.Width <= budget {
			kept = append(kept, seg)
			accW += seg.Width
			continue
		}
		rem := budget - accW
		// Ruby annotations are atomic; tabs are trimmed before ellipsis anyway.
		if rem <= 0 || len(seg.ruby) > 0 || seg.isTab || len(seg.Glyphs) == 0 {
			break
		}

		// Group glyphs in logical cluster order (0..n-1 for LTR, n-1..0 for RTL).
		type clusterRun struct {
			start, end int
			width      float32
		}
		var clusters []clusterRun
		gn := len(seg.Glyphs)
		step := 1
		gi := 0
		if seg.Dir == RTL {
			gi = gn - 1
			step = -1
		}
		for k := 0; k < gn; k++ {
			gl := &seg.Glyphs[gi]
			c := int(gl.Cluster)
			if len(clusters) > 0 && clusters[len(clusters)-1].start == c {
				clusters[len(clusters)-1].width += gl.XAdvance
			} else {
				clusters = append(clusters, clusterRun{start: c, width: gl.XAdvance})
			}
			gi += step
		}
		segEnd := seg.runeEnd
		if segEnd <= seg.runeStart {
			segEnd = len(runes)
		}
		for k := range clusters {
			if k+1 < len(clusters) {
				clusters[k].end = clusters[k+1].start
			} else {
				clusters[k].end = segEnd
			}
		}
		// Merge adjacent clusters that belong to the same Unicode grapheme cluster
		// (e.g. combining marks, ZWJ emoji, regional indicators).
		merged := clusters[:0]
		for _, cl := range clusters {
			if len(merged) > 0 && cl.start < NextGraphemeEnd(runes, merged[len(merged)-1].start) {
				merged[len(merged)-1].end = max(merged[len(merged)-1].end, cl.end)
				merged[len(merged)-1].width += cl.width
			} else {
				merged = append(merged, cl)
			}
		}
		clusters = merged

		segStart := seg.runeStart
		cutCluster := segStart
		var cutW float32
		for _, cl := range clusters {
			if cutW+cl.width <= rem {
				cutW += cl.width
				cutCluster = cl.end
				continue
			}
			// If a multi-grapheme ligature (e.g. "fi") overflows, probe
			// grapheme boundaries inside it to allow clean un-ligation.
			gEnd := NextGraphemeEnd(runes, cl.start)
			if gEnd < cl.end {
				for cand := gEnd; cand < cl.end; cand = NextGraphemeEnd(runes, cand) {
					trial := shapeSegment(seg.GlyphSegmentProps, runes, segStart, cand-segStart)
					if trial.Width <= rem {
						cutCluster = cand
					} else {
						break
					}
				}
			}
			break
		}

		if cutCluster > segStart {
			tail := shapeSegment(seg.GlyphSegmentProps, runes, segStart, cutCluster-segStart)
			for tail.Width > rem && cutCluster > segStart {
				cutCluster = prevGraphemeStart(runes, segStart, cutCluster)
				if cutCluster <= segStart {
					break
				}
				tail = shapeSegment(seg.GlyphSegmentProps, runes, segStart, cutCluster-segStart)
			}
			if cutCluster > segStart && tail.Width <= rem {
				kept = append(kept, tail)
				accW += tail.Width
			}
		}
		break
	}

	// Trim trailing whitespace before ellipsis unless the line is whitespace-only.
	hasNonSpace := false
	for i := range kept {
		if !kept[i].isSpace && !kept[i].isTab {
			hasNonSpace = true
			break
		}
	}
	if hasNonSpace {
		for len(kept) > 0 && (kept[len(kept)-1].isSpace || kept[len(kept)-1].isTab) {
			accW -= kept[len(kept)-1].Width
			kept = kept[:len(kept)-1]
		}
	}

	cutRune := 0
	if n := len(kept); n > 0 {
		cutRune = kept[n-1].runeEnd
	}
	ellSeg.runeStart = cutRune
	ellSeg.runeEnd = cutRune
	for j := range ellSeg.Glyphs {
		ellSeg.Glyphs[j].Cluster = int32(cutRune)
		ellSeg.Glyphs[j].styleCluster = -1
	}

	kept = append(kept, ellSeg)
	accW += ellSeg.Width
	line.Segments = kept
	line.Width = accW
	line.Height = max(line.Height, ellSeg.Height)
}

type Direction byte

const (
	LTR Direction = iota
	RTL
)

type GlyphSegmentProps struct {
	font    FontId
	metrics FontId // style primary face; line box (Height, descenderDepth)
	size    float32
	sc      language.Script
	Dir     Direction
	isSpace bool
	isTab   bool
	lineNo  int // hack for line breaks
}

func isSpace(ch rune) bool {
	return unicode.Is(unicode.Zs, ch)
}

type ShapedText struct {
	Runes     []rune
	BaseDir   Direction
	Lines     []ShapedTextLine
	Truncated bool // true if any line or content was omitted or ellipsized
}

// BlockPadTop returns the symmetric vertical descender padding applied by
// ShapedTextLayout's block container (0 when shaped has no lines).
func (s ShapedText) BlockPadTop() float32 {
	if n := len(s.Lines); n > 0 {
		return s.Lines[n-1].descenderPad
	}
	return 0
}

type ShapedTextLine struct {
	Segments []GlyphsSegment
	Width    float32
	Height   float32
	// descenderPad is extra block padding so last-line ink stays inside a
	// clipped ancestor. Filled at shape time from segment face extents.
	descenderPad float32
	// firstCluster is the smallest rune index on the line, or -1 if empty.
	// Filled at shape time; layout uses it for selection leading.
	firstCluster int
	// lineEm is the line box em (max shaping size on the line).
	lineEm  float32
	rubyTop float32
	// runs are the line's paint geometry precomputed at shape time:
	// line-relative GlyphRuns (origin = advance accumulation, zero Color —
	// the shape-cache key does not include render-tier color). runData owns
	// this slice and its cached hash/dependencies. stamps carry the per-glyph
	// advance + cluster for decoration bands and span/selection mapping.
	// maxEm is the tallest glyph em — the emitted run surface height.
	runs    []GlyphRun
	runData *GlyphRunData
	stamps  []glyphStamp
	maxEm   float32
}

// unwrappedShaped is HarfBuzz output before wrap: segments in logical
// order (lineBreak may reverse copies). Cached without maxWidth.
type unwrappedShaped struct {
	Runes    []rune
	BaseDir  Direction
	Segments []GlyphsSegment
}

// ShapeStats counts ShapeText invocations vs cache hits — the diagnostic
// for shape-cache effectiveness. Hits is a wrap-cache hit (no wrap, no
// HarfBuzz). ShapeHits is an unwrapped-cache hit (no HarfBuzz; wrap may
// still run). In steady state Hits should track Calls. Pinned by
// see_pprof's TestShapeCacheSteadyState.
var ShapeStats struct {
	Calls     int64
	Hits      int64
	ShapeHits int64
}

// ShapeText shapes text with no soft-wrap width (single long lines until
// hard breaks). Prefer ShapeTextMax when the wrap budget is known.
// style must be fully resolved — callers supply the base (no container cascade).
// spans are optional.
func ShapeText(text string, style TextStyleAttrs, spans ...TextSpan) ShapedText {
	return ShapeTextMax(text, style, 0, spans...)
}

// ShapeTextMax shapes text, soft-wrapping when maxWidth > 0. Use this for
// measurement outside layout (virtual-list item heights) and whenever the
// wrap budget is not the current container's MaxSize. style is explicit —
// offline measurement has no open container to read a style from.
func ShapeTextMax(text string, style TextStyleAttrs, maxWidth float32, spans ...TextSpan) ShapedText {
	// Resolve deferred span mods, then compose overlaps before cache key +
	// shaping so bold∩highlight stacks field deltas instead of last-full-style-wins.
	var flat []StyleSpan
	if len(spans) > 0 {
		flat = effectiveSpans(style, resolveTextSpans(style, spans), utf8.RuneCountInString(text))
	}
	return shapeTextMaxFlat(text, style, maxWidth, flat)
}

// ShapeTextMaxResolved shapes text using pre-resolved StyleSpans (e.g. from
// ResolveTextSpans with hover state applied).
func ShapeTextMaxResolved(text string, style TextStyleAttrs, maxWidth float32, spans ...StyleSpan) ShapedText {
	var flat []StyleSpan
	if len(spans) > 0 {
		flat = effectiveSpans(style, spans, utf8.RuneCountInString(text))
	}
	return shapeTextMaxFlat(text, style, maxWidth, flat)
}

// shapeTextMaxFlat is ShapeTextMax after span resolution: flat must be
// flattened (effectiveSpans output — sorted, disjoint, full styles). Text
// resolves spans once and shares the result between shaping and layout.
func shapeTextMaxFlat(text string, style TextStyleAttrs, maxWidth float32, flat []StyleSpan) ShapedText {
	if len(text) == 0 {
		return ShapedText{}
	}
	ShapeStats.Calls++

	res.syncShapeCachesToEpoch()

	// Unwrapped key: paragraph + font request. No wrap width — HarfBuzz
	// does not depend on the column. Registry changes drop the LRUs
	// (syncShapeCachesToEpoch) rather than salting the key. Wrap key
	// adds quantized device-px width. Text contents, not string headers.
	// Render-tier span props stay out of both keys.
	uKey := hashUnwrappedShapeKey(text, style, flat)
	wPx := wrapWidthDevicePx(maxWidth)
	wKey := hashWrapKey(uKey, wPx)
	if style.MaxLines > 0 || style.Overflow != TextOverflowClip || style.NoWrap || style.LineHeight != 0 || style.LineGap != 0 {
		wKey = hashWrapPolicyKey(wKey, style.MaxLines, style.Overflow, style.NoWrap, style.LineHeight, style.LineGap)
	}

	if cached, ok := res.shapeCache.Get(wKey); ok {
		ShapeStats.Hits++
		ShapeStats.ShapeHits++
		return cached
	}

	width := wrapWidthLogical(wPx)

	if u, ok := res.unwrappedCache.Get(uKey); ok {
		ShapeStats.ShapeHits++
		shaped := wrapUnwrapped(u, style, width)
		res.shapeCache.Set(wKey, shaped)
		return shaped
	}

	runes := []rune(text)
	segs := produceRubySegments(runes, style, flat)
	u := unwrappedShaped{
		Runes:    runes,
		BaseDir:  segs[0].Dir,
		Segments: segs,
	}
	res.unwrappedCache.Set(uKey, u)
	shaped := wrapUnwrapped(u, style, width)
	res.shapeCache.Set(wKey, shaped)
	return shaped
}

func wrapUnwrapped(u unwrappedShaped, style TextStyleAttrs, maxWidth float32) ShapedText {
	// lineBreakShapedSegments reverses RTL runs in place on the segment
	// slice. Clone so the unwrapped cache keeps logical order.
	segs := slices.Clone(u.Segments)
	lines, truncated := lineBreakShapedSegments(segs, u.Segments, u.Runes, style, maxWidth)
	return ShapedText{
		Runes:     u.Runes,
		BaseDir:   u.BaseDir,
		Lines:     lines,
		Truncated: truncated,
	}
}

func hashUnwrappedShapeKey(text string, style TextStyleAttrs, flat []StyleSpan) uint64 {
	var d xxhash.Digest
	d.Reset()
	d.WriteString(text)
	Hash(&d, &style.FontSize)
	Hash(&d, &style.FontAspect)
	hashFontFamilies(&d, style.fontFamilies)
	for _, sp := range flat {
		if fontShapeEqual(sp.Style, style) {
			continue
		}
		Hash(&d, &sp.From)
		Hash(&d, &sp.To)
		Hash(&d, &sp.Style.FontSize)
		Hash(&d, &sp.Style.FontAspect)
		hashFontFamilies(&d, sp.Style.fontFamilies)
	}
	return d.Sum64()
}

func hashWrapKey(shapeKey uint64, widthPx int) uint64 {
	var d xxhash.Digest
	d.Reset()
	Hash(&d, &shapeKey)
	Hash(&d, &widthPx)
	return d.Sum64()
}

func hashWrapPolicyKey(wrapKey uint64, maxLines int, overflow TextOverflow, noWrap bool, lineHeight, lineGap float32) uint64 {
	var d xxhash.Digest
	d.Reset()
	Hash(&d, &wrapKey)
	Hash(&d, &maxLines)
	Hash(&d, &overflow)
	Hash(&d, &noWrap)
	Hash(&d, &lineHeight)
	Hash(&d, &lineGap)
	return d.Sum64()
}

// wrapWidthDevicePx rounds a logical wrap budget onto the device-pixel
// grid. Zero/negative means no wrap (single long lines).
func wrapWidthDevicePx(maxWidth float32) int {
	if maxWidth <= 0 {
		return 0
	}
	scale := ui.Host.WindowScale
	if scale <= 0 {
		scale = 1
	}
	px := int(maxWidth*scale + 0.5)
	if px < 1 {
		px = 1
	}
	return px
}

func wrapWidthLogical(px int) float32 {
	if px <= 0 {
		return 0
	}
	scale := ui.Host.WindowScale
	if scale <= 0 {
		scale = 1
	}
	return float32(px) / scale
}

func findMatchingFontAndGlyph(ch rune, fonts []FontId, aspect FontAspect) (FontId, GlyphId) {
	var fontId FontId
	var glyphId GlyphId
	for _, fid := range fonts {
		gid := LookupGlyph(fid, ch)
		if gid == 0 || GetFace(fid).colorPaintOnly {
			continue
		}
		fontId = fid
		glyphId = gid
		break
	}

	if fontId == 0 || glyphId == 0 {
		return FallbackFontFor(ch, aspect)
	}

	return fontId, glyphId
}

// ParagraphBidi returns per-rune direction for txt. A function of the
// string only; the unwrapped shape cache is the paragraph identity, so
// this is not cached on its own.
func ParagraphBidi(txt string) []Direction {
	out := make([]Direction, 0, len(txt))

	for line := range strings.SplitSeq(txt, "\n") {
		var paragraph bidi.Paragraph
		paragraph.SetString(line)
		ordering, err := paragraph.Order()
		if err != nil {
			panic(err)
		}
		for i := range ordering.NumRuns() {
			run := ordering.Run(i)
			start, end := run.Pos() // NOTE: end is inclusive
			dir := Direction(run.Direction())
			for j := start; j <= end; j++ {
				out = append(out, dir)
			}
		}
		out = append(out, LTR) // FIXME the dir for the newline character ..
	}

	return out
}
