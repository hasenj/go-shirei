package shirei

import (
	"bytes"
	"fmt"
	"image/color"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
	"github.com/go-text/typesetting/fontscan"
	"github.com/go-text/typesetting/harfbuzz"
	"go.hasen.dev/generic"
)

var Monospace = []string{"Noto Sans Mono", "SF Mono", "Menlo", "Monaco", "Terminus", "Consolas", "Lucida Console"}

var initFontsOnce sync.Once

// InitFontSubsystem loads a small critical face set synchronously (hard-coded
// likely paths per GOOS), then walks the rest of the system font dirs on a
// background goroutine. Package init runs it when shirei is imported.
// Safe to call explicitly; later calls are no-ops.
func InitFontSubsystem() {
	initFontsOnce.Do(startFontSubsystem)
}

func init() {
	InitFontSubsystem()
}

// systemFontScanDone is set when the background directory walk finishes
// (including the empty-dir case). Tests that measure idle CPU wait on this
// so the startup scan is not charged against the budget.
var systemFontScanDone atomic.Bool

// SystemFontScanDone reports whether the background system-font walk has
// finished. Critical UI faces are already available before this is true.
func SystemFontScanDone() bool {
	return systemFontScanDone.Load()
}

// WaitForSystemFontScan is a test helper that tries to wait until all system font metadata
// is loaded. It should not be called from regular application code, as it would introduce
// startup delay. The critical face set is already available from InitFontSubsystem, and
// live apps shape with that while the rest of the system fonts register in the background.
//
// Waits at most 1 seconds, because system font loading should not take that long anyway,
// and if it does, then let the tests fail.
func WaitForSystemFontScan() bool {
	InitFontSubsystem()
	if SystemFontScanDone() {
		return true
	}
	deadline := time.Now().Add(time.Second)
	for !SystemFontScanDone() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	return SystemFontScanDone()
}

type Color = color.NRGBA
type Font = font.Face

type Style = font.Style
type Weight = font.Weight

const StyleNormal = font.StyleNormal
const StyleItalic = font.StyleItalic

const WeightThin = font.WeightThin
const WeightExtraLight = font.WeightExtraLight
const WeightLight = font.WeightLight
const WeightNormal = font.WeightNormal
const WeightMedium = font.WeightMedium
const WeightSemibold = font.WeightSemibold
const WeightBold = font.WeightBold
const WeightExtraBold = font.WeightExtraBold
const WeightBlack = font.WeightBlack

type Stretch = font.Stretch

const StretchUltraCondensed = font.StretchUltraCondensed
const StretchExtraCondensed = font.StretchExtraCondensed
const StretchCondensed = font.StretchCondensed
const StretchSemiCondensed = font.StretchSemiCondensed
const StretchNormal = font.StretchNormal
const StretchSemiExpanded = font.StretchSemiExpanded
const StretchExpanded = font.StretchExpanded
const StretchExtraExpanded = font.StretchExtraExpanded
const StretchUltraExpanded = font.StretchUltraExpanded

type FontAspect = font.Aspect

type FontId int32
type GlyphId = opentype.GID

type FaceLookupKey struct {
	Family string
	Aspect FontAspect
}

func GetFace(f FontId) FontFace {
	faceRegistryMu.RLock()
	defer faceRegistryMu.RUnlock()
	var idx = int(f)
	if idx < 0 || idx >= len(res.faces) {
		idx = 0
	}
	return res.faces[idx]
}

// FontFaceInfo is a read-only snapshot of one registered font face: a single
// (family, aspect) entry backed by a file on disk. A family with several
// weights or styles contributes several entries.
type FontFaceInfo struct {
	FontId   FontId
	Family   string
	Aspect   FontAspect
	Filepath string
}

// AllFontFaces returns a snapshot of every registered font face, in
// registration order. Ensures the system font scan has run. Intended for
// tools that enumerate the available fonts — see examples/fontviewer.
func AllFontFaces() []FontFaceInfo {
	InitFontSubsystem()
	faceRegistryMu.RLock()
	defer faceRegistryMu.RUnlock()

	out := make([]FontFaceInfo, 0, len(res.faces)-1)
	for i := 1; i < len(res.faces); i++ { // element 0 is the nil-like sentinel
		f := &res.faces[i]
		out = append(out, FontFaceInfo{
			FontId:   f.FontId,
			Family:   f.Family,
			Aspect:   f.Aspect,
			Filepath: f.Filepath,
		})
	}
	return out
}

func GetParsedFont(f FontId) *Font {
	if f == 0 {
		return nil
	}
	faceRegistryMu.RLock()
	if int(f) <= 0 || int(f) >= len(res.faces) {
		faceRegistryMu.RUnlock()
		return nil
	}
	face := res.faces[f]
	if face.parsed != nil || face.parseError != nil {
		p := face.parsed
		if p != nil {
			touchFontLocked(f)
		}
		faceRegistryMu.RUnlock()
		return p
	}
	fpath := face.Filepath
	index := face.index
	family := face.Family
	faceRegistryMu.RUnlock()

	// Parse off-lock (file I/O). One face in a collection, not the whole TTC.
	var ttf *Font
	var perr error
	func() {
		defer func() {
			if err := recover(); err != nil {
				fmt.Println("Error parsing font file", f, fpath)
				perr = fmt.Errorf("panic parsing font")
			}
		}()
		if fpath == "" {
			perr = fmt.Errorf("no filepath")
			return
		}
		ttf, perr = parseFaceFile(fpath, index)
		if perr != nil {
			fmt.Printf("Font file for %s not parsed: %s: %v\n", family, fpath, perr)
		}
	}()

	faceRegistryMu.Lock()
	defer faceRegistryMu.Unlock()
	if int(f) <= 0 || int(f) >= len(res.faces) {
		return nil
	}
	// Another goroutine may have published while we parsed.
	if res.faces[f].parsed != nil {
		touchFontLocked(f)
		return res.faces[f].parsed
	}
	if perr != nil {
		face := res.faces[f]
		face.parseError = perr
		res.faces[f] = face
		return nil
	}
	applyParsedFaceLocked(f, ttf)
	return res.faces[f].parsed
}

// parseFaceFile loads one face from a font file (index within a .ttc/.otc).
func parseFaceFile(fpath string, index int) (*Font, error) {
	osFile, err := os.Open(fpath)
	if err != nil {
		return nil, err
	}
	defer osFile.Close()
	loaders, err := opentype.NewLoaders(osFile)
	if err != nil {
		return nil, err
	}
	if len(loaders) == 0 {
		return nil, fmt.Errorf("no faces in %s", fpath)
	}
	if index < 0 || index >= len(loaders) {
		index = 0
	}
	ft, err := font.NewFont(loaders[index])
	if err != nil {
		return nil, err
	}
	return font.NewFace(ft), nil
}

func applyParsedFaceLocked(fid FontId, ttf *Font) {
	if ttf == nil || int(fid) <= 0 || int(fid) >= len(res.faces) {
		return
	}
	face := res.faces[fid]
	if face.parsed != nil {
		return
	}
	fexts, _ := ttf.FontHExtents()
	face.InvUPM = 1 / float32(ttf.Upem())
	face.Ascender = fexts.Ascender
	face.Descender = fexts.Descender
	face.LineGap = fexts.LineGap
	face.parsed = ttf
	face.warmed = true
	res.faces[fid] = face
	touchFontLocked(fid)
}

// FontParsed reports whether this face's parsed tables are currently resident.
// File-backed faces drop after parsedFontIdleFrames unused FrameNumber steps
// (shape and glyph caches keep drawing); a later GetParsedFont re-reads the file.
func FontParsed(id FontId) bool {
	faceRegistryMu.RLock()
	defer faceRegistryMu.RUnlock()
	return id > 0 && int(id) < len(res.faces) && res.faces[id].parsed != nil
}

// FontWarmed reports whether this face has been parsed at least once.
// Fontviewer uses this so a card that already shaped does not fall back to
// a skeleton after an idle unload.
func FontWarmed(id FontId) bool {
	faceRegistryMu.RLock()
	defer faceRegistryMu.RUnlock()
	return id > 0 && int(id) < len(res.faces) && res.faces[id].warmed
}

// parsedFontIdleFrames is how many unused FrameNumber steps a file-backed
// face stays parsed after last use. 0 keeps a face only if it was touched
// this frame. Tests may lower it.
var parsedFontIdleFrames int64 = 600

func frameNumber() int64 {
	if ui == nil {
		return 0
	}
	return ui.FrameNumber
}

// touchFontLocked stamps lastUsed. Caller holds faceRegistryMu (R or W).
func touchFontLocked(id FontId) {
	if id > 0 && int(id) < len(res.faces) {
		atomic.StoreInt64(&res.faces[id].lastUsed, frameNumber())
	}
}

func touchFont(id FontId) {
	if id == 0 {
		return
	}
	faceRegistryMu.RLock()
	touchFontLocked(id)
	faceRegistryMu.RUnlock()
}

// unloadFileBackedParsedFonts drops parsed tables (and the HarfBuzz wrapper)
// for file-backed faces that have not been used for more than
// parsedFontIdleFrames FrameNumber steps. UseFontBytes faces stay. Called
// after this frame's shape + glyph raster. Returns how many faces were dropped.
func unloadFileBackedParsedFonts() int {
	var dropped []FontId
	faceRegistryMu.Lock()
	fn := frameNumber()
	idle := parsedFontIdleFrames
	for i := 1; i < len(res.faces); i++ {
		f := &res.faces[i]
		if f.parsed == nil || f.Filepath == "" {
			continue
		}
		if fn-atomic.LoadInt64(&f.lastUsed) <= idle {
			continue
		}
		f.parsed = nil
		delete(res.hbfonts, f.FontId)
		dropped = append(dropped, f.FontId)
	}
	n := len(dropped)
	if n > 0 {
		// The shared buffer's shape-plan cache is keyed by face; dropping
		// fonts would leave stale plans pinned. A fresh buffer starts empty.
		sharedShapeBuffer = harfbuzz.NewBuffer()
	}
	faceRegistryMu.Unlock()
	for _, id := range dropped {
		forgetGlyphOutlinesForFont(id)
	}
	return n
}

// PrewarmFont parses one face ahead of time so a later shape/render finds it
// ready. The file read and parse run OFF the registry lock; only the publish
// is done under it. A collection (.ttc) sibling is not parsed until asked for.
//
// Call it from a background goroutine. No-op if the font is already parsed or
// the id is invalid.
func PrewarmFont(id FontId) {
	var fpath string
	var index int
	var need bool
	faceRegistryMu.RLock()
	if id > 0 && int(id) < len(res.faces) {
		f := res.faces[id]
		need = f.parsed == nil && f.parseError == nil
		fpath = f.Filepath
		index = f.index
	}
	faceRegistryMu.RUnlock()
	if !need {
		return
	}

	ttf, perr := func() (face *Font, e error) {
		defer func() {
			if r := recover(); r != nil {
				e = fmt.Errorf("panic parsing %s: %v", fpath, r)
			}
		}()
		return parseFaceFile(fpath, index)
	}()
	faceRegistryMu.Lock()
	if id > 0 && int(id) < len(res.faces) {
		if perr != nil {
			res.faces[id].parseError = perr
		} else {
			applyParsedFaceLocked(id, ttf)
		}
	}
	faceRegistryMu.Unlock()
	if ActiveUI() != nil {
		RequestNextFrame()
	}
}

func UseFontBytes(data []byte) error {
	rdr := bytes.NewReader(data)
	fonts, err := font.ParseTTC(rdr)
	if err != nil {
		return err
	}

	type parsedFace struct {
		desc  font.Description
		ttf   *Font
		asc   float32
		descH float32
		gap   float32
		inv   float32
	}
	pending := make([]parsedFace, 0, len(fonts))
	for _, ttf := range fonts {
		desc := ttf.Describe()
		fexts, _ := ttf.FontHExtents()
		pending = append(pending, parsedFace{
			desc:  desc,
			ttf:   ttf,
			asc:   fexts.Ascender,
			descH: fexts.Descender,
			gap:   fexts.LineGap,
			inv:   1 / float32(ttf.Upem()),
		})
	}

	faceRegistryMu.Lock()
	defer faceRegistryMu.Unlock()
	changed := false
	for _, p := range pending {
		key := FaceLookupKey(p.desc)
		key.Family = strings.ToLower(key.Family)
		if res.faceMap[key] != 0 {
			// Already registered (e.g. same family from system scan); still
			// attach parsed data if that face has none.
			fid := res.faceMap[key]
			if fid > 0 && int(fid) < len(res.faces) && res.faces[fid].parsed == nil {
				face := res.faces[fid]
				face.InvUPM = p.inv
				face.Ascender = p.asc
				face.Descender = p.descH
				face.LineGap = p.gap
				face.parsed = p.ttf
				face.warmed = true
				face.colorPaintOnly = parsedColorPaintOnly(p.ttf)
				res.faces[fid] = face
				changed = true
			}
			continue
		}
		face := _nextFaceLocked()
		face.Family = p.desc.Family
		face.Aspect = p.desc.Aspect
		face.InvUPM = p.inv
		face.Ascender = p.asc
		face.Descender = p.descH
		face.LineGap = p.gap
		face.parsed = p.ttf
		face.warmed = true
		face.colorPaintOnly = parsedColorPaintOnly(p.ttf)
		_mapFaceLocked(face.FaceLookupKey, face.FontId)
		changed = true
	}
	if changed {
		// these bytes change what the chain covers; the frame thread drops
		// shape LRUs when it next observes the epoch
		res.fontLookupEpoch++
	}
	return nil
}

// LookupFace returns the registered FontId for key.Family matching key.Aspect.
// An exact (family, aspect) match is returned directly; when the family exists
// but lacks the exact aspect, CSS Fonts Level 4 matching selects the nearest
// registered face within that family (stretch, then style, then weight) rather
// than abandoning the family for a fallback font.
func LookupFace(key FaceLookupKey) FontId {
	key.Family = strings.ToLower(key.Family)
	key.Aspect = normalizeFontAspect(key.Aspect)
	faceRegistryMu.RLock()
	fid := res.faceMap[key]
	if fid == 0 {
		if candidates := res.familyFaces[key.Family]; len(candidates) > 0 {
			fid = matchFaceInFamilyLocked(candidates, key.Aspect)
		}
	}
	faceRegistryMu.RUnlock()
	return fid
}

func normalizeFontAspect(a FontAspect) FontAspect {
	if a.Style == 0 {
		a.Style = StyleNormal
	}
	if a.Weight == 0 {
		a.Weight = WeightNormal
	}
	if a.Stretch == 0 {
		a.Stretch = StretchNormal
	}
	return a
}

// stretchRank implements CSS Fonts Level 4 §5.2 stretch preference:
// exact match first; for desired <= normal, narrower closest then wider closest;
// for desired > normal, wider closest then narrower closest.
func stretchRank(got, want Stretch) (tier int, dist float32) {
	if got == want {
		return 0, 0
	}
	if want <= StretchNormal {
		if got < want {
			return 1, float32(want - got)
		}
		return 2, float32(got - want)
	}
	if got > want {
		return 1, float32(got - want)
	}
	return 2, float32(want - got)
}

func styleRank(got, want Style) int {
	if got == want {
		return 0
	}
	return 1
}

// weightRank implements CSS Fonts Level 4 §5.2 weight preference:
//   - [400, 500]: ascending up to 500, then descending < want, then ascending > 500
//   - < 400: descending <= want, then ascending > want
//   - > 500: ascending >= want, then descending < want
func weightRank(got, want Weight) (tier int, dist float32) {
	if got == want {
		return 0, 0
	}
	switch {
	case want >= WeightNormal && want <= WeightMedium:
		if got > want && got <= WeightMedium {
			return 1, float32(got - want)
		}
		if got < want {
			return 2, float32(want - got)
		}
		return 3, float32(got - WeightMedium)
	case want < WeightNormal:
		if got < want {
			return 1, float32(want - got)
		}
		return 2, float32(got - want)
	default: // want > WeightMedium
		if got > want {
			return 1, float32(got - want)
		}
		return 2, float32(want - got)
	}
}

// aspectBetter reports whether candidate a beats candidate b for desired aspect
// want under CSS Fonts Level 4 priority (stretch, then style, then weight).
func aspectBetter(a, b, want FontAspect) bool {
	a = normalizeFontAspect(a)
	b = normalizeFontAspect(b)

	ast, asd := stretchRank(a.Stretch, want.Stretch)
	bst, bsd := stretchRank(b.Stretch, want.Stretch)
	if ast != bst {
		return ast < bst
	}
	if asd != bsd {
		return asd < bsd
	}

	ar, br := styleRank(a.Style, want.Style), styleRank(b.Style, want.Style)
	if ar != br {
		return ar < br
	}

	awt, awd := weightRank(a.Weight, want.Weight)
	bwt, bwd := weightRank(b.Weight, want.Weight)
	if awt != bwt {
		return awt < bwt
	}
	return awd < bwd
}

func matchFaceInFamilyLocked(candidates []FontId, want FontAspect) FontId {
	want = normalizeFontAspect(want)
	best := candidates[0]
	bestAspect := res.faces[best].Aspect
	for _, fid := range candidates[1:] {
		candAspect := res.faces[fid].Aspect
		if aspectBetter(candAspect, bestAspect, want) {
			best = fid
			bestAspect = candAspect
		}
	}
	return best
}

func LookupGlyph(fontId FontId, ch rune) GlyphId {
	if fontId == 0 {
		return 0
	}
	if FontParsed(fontId) {
		ttf := GetParsedFont(fontId)
		if ttf == nil {
			return 0
		}
		gid, _ := ttf.NominalGlyph(ch)
		return gid
	}
	// Do not pin a full parse on a miss. Probe cmap first; if we do parse
	// (fail-open cmap, or a hit), keep the face only when ch is present.
	if !cmapMayCover(fontId, ch) {
		return 0
	}
	ttf := parseFaceUnpublished(fontId)
	if ttf == nil {
		return 0
	}
	gid, ok := ttf.NominalGlyph(ch)
	if !ok || gid == 0 {
		return 0
	}
	faceRegistryMu.Lock()
	applyParsedFaceLocked(fontId, ttf)
	faceRegistryMu.Unlock()
	forgetFaceCmap(fontId)
	return gid
}

// parseFaceUnpublished reads one face from disk and does not publish it.
func parseFaceUnpublished(fid FontId) *Font {
	faceRegistryMu.RLock()
	if int(fid) <= 0 || int(fid) >= len(res.faces) {
		faceRegistryMu.RUnlock()
		return nil
	}
	face := res.faces[fid]
	if face.parsed != nil {
		p := face.parsed
		faceRegistryMu.RUnlock()
		return p
	}
	if face.parseError != nil || face.Filepath == "" {
		faceRegistryMu.RUnlock()
		return nil
	}
	fpath, index := face.Filepath, face.index
	faceRegistryMu.RUnlock()

	ttf, err := parseFaceFile(fpath, index)
	if err != nil || ttf == nil {
		return nil
	}
	return ttf
}

// faceCmaps memoizes one 'cmap' per face; nil marks an unreadable one.
var (
	faceCmapMu sync.Mutex
	faceCmaps  = map[FontId]font.Cmap{}
)

// cmapMayCover reports whether the face's 'cmap' maps ch. A face whose cmap
// cannot be read answers true, so it is parsed the old way instead of skipped.
func cmapMayCover(f FontId, ch rune) bool {
	cmap, ok := faceCmap(f)
	if !ok {
		return true
	}
	gid, found := cmap.Lookup(ch)
	return found && gid != 0
}

// forgetFaceCmap drops a memo that a now-parsed face duplicates.
func forgetFaceCmap(f FontId) {
	faceCmapMu.Lock()
	delete(faceCmaps, f)
	faceCmapMu.Unlock()
}

// faceCmap returns the face's memoized cmap, reading it on first use.
func faceCmap(f FontId) (font.Cmap, bool) {
	faceCmapMu.Lock()
	cmap, known := faceCmaps[f]
	faceCmapMu.Unlock()
	if known {
		return cmap, cmap != nil
	}

	faceRegistryMu.RLock()
	if int(f) <= 0 || int(f) >= len(res.faces) {
		faceRegistryMu.RUnlock()
		return nil, false
	}
	fpath, index := res.faces[f].Filepath, res.faces[f].index
	faceRegistryMu.RUnlock()

	cmap = readFaceCmap(fpath, index) // nil on any failure

	faceCmapMu.Lock()
	faceCmaps[f] = cmap
	faceCmapMu.Unlock()
	return cmap, cmap != nil
}

// readFaceCmap reads one face's 'cmap' (and the 'OS/2' font page its decoding
// depends on), leaving every other table on disk.
func readFaceCmap(fpath string, index int) (cmap font.Cmap) {
	if fpath == "" {
		return nil
	}
	defer func() {
		if err := recover(); err != nil {
			fmt.Println("Error probing font file", fpath)
			cmap = nil
		}
	}()

	file, err := os.Open(fpath)
	if err != nil {
		return nil
	}
	defer file.Close()

	loaders, err := opentype.NewLoaders(file)
	if err != nil || index < 0 || index >= len(loaders) {
		return nil
	}
	ld := loaders[index]

	raw, _ := ld.RawTable(opentype.MustNewTag("OS/2"))
	os2, _, _ := tables.ParseOs2(raw)

	raw, err = ld.RawTable(opentype.MustNewTag("cmap"))
	if err != nil {
		return nil
	}
	tb, _, err := tables.ParseCmap(raw)
	if err != nil {
		return nil
	}
	cmap, _, err = font.ProcessCmap(tb, os2.FontPage())
	if err != nil {
		return nil
	}
	return cmap
}

func GlyphWidth(fontId FontId, glyphId GlyphId) float32 {
	ttf := GetParsedFont(fontId)
	if ttf == nil {
		return 0
	}
	ext, ok := ttf.GlyphExtents(glyphId)
	if !ok {
		return 0
	}
	return ext.Width
}

func XAdvance(fontId FontId, glyphId GlyphId) float32 {
	ttf := GetParsedFont(fontId)
	if ttf == nil {
		return 0
	}
	return ttf.HorizontalAdvance(glyphId)
}

// glyphOutlineKey identifies a glyph for the outline memo (and the bitmap cache).
type glyphOutlineKey struct {
	FontId  FontId
	GlyphId GlyphId
}

// GlyphData re-parses the glyf/CFF/sbix tables on every call, so we memoize the
// extracted outline per (font, glyph). The result is immutable vector data, shared
// by every backend.
func GlyphOutline(fontId FontId, glyphId GlyphId) font.GlyphOutline {
	var empty font.GlyphOutline

	key := glyphOutlineKey{fontId, glyphId}
	res.glyphOutlineLock.Lock()
	if cached, ok := res.glyphOutlineMemo[key]; ok {
		res.glyphOutlineLock.Unlock()
		return cached
	}
	res.glyphOutlineLock.Unlock()

	ttf := GetParsedFont(fontId)
	if ttf == nil {
		return empty
	}

	var outline font.GlyphOutline
	data := ttf.GlyphData(glyphId)
	switch v := data.(type) {
	case font.GlyphOutline:
		outline = v
	case font.GlyphSVG:
		outline = v.Outline
	}

	res.glyphOutlineLock.Lock()
	res.glyphOutlineMemo[key] = outline
	res.glyphOutlineLock.Unlock()
	return outline
}

func forgetGlyphOutline(fontId FontId, glyphId GlyphId) {
	res.glyphOutlineLock.Lock()
	delete(res.glyphOutlineMemo, glyphOutlineKey{fontId, glyphId})
	res.glyphOutlineLock.Unlock()
}

func forgetGlyphOutlinesForFont(fontId FontId) {
	res.glyphOutlineLock.Lock()
	for k := range res.glyphOutlineMemo {
		if k.FontId == fontId {
			delete(res.glyphOutlineMemo, k)
		}
	}
	res.glyphOutlineLock.Unlock()
}

// FontFace holds some generic traits/info about the font face
type FontFace struct {
	FontId FontId

	FaceLookupKey

	Filepath string
	index    int // indiex within the file

	parseError error

	// The following information is only available after parsing head table

	// Inverted "Units Per eM"
	InvUPM float32

	// Extents
	Ascender  float32
	Descender float32
	LineGap   float32

	// should not be read directly; call GetParsedFont instead
	parsed *Font

	// lastUsed is FrameNumber of the last GetParsedFont / shape / publish.
	// File-backed parsed tables drop when FrameNumber-lastUsed exceeds
	// parsedFontIdleFrames. Written with atomic while the registry lock is held.
	lastUsed int64

	// warmed is set on the first successful parse and never cleared.
	// FontWarmed uses this; FontParsed is whether `parsed` is resident now.
	warmed bool

	// colorPaintOnly is set when the face has COLR/SVG color glyphs but no
	// sbix/CBDT/EBDT bitmap table. The outline rasterizer cannot draw those
	// glyphs; lookup skips the face so a later outline emoji font can win.
	colorPaintOnly bool
}

func ScaleFactor(fontId FontId) float32 {
	face := GetFace(fontId)
	return face.InvUPM
}

const LOG_FONTS = false

// fontScanBatchSize is how many files one UseFontFiles publish holds the
// registry lock for. I/O stays outside the lock; only faceMap/faces append is batched.
const fontScanBatchSize = 32

// faceRegistryMu guards faces / faceMap. LookupFace and GetFace take RLock;
// batch publish takes Lock for the whole UseFontFiles batch (not per file).
// Independent of the frame mutex so background scan never races map reads and
// does not need the frameInProgress "already locked" shortcut (which was wrong
// when a background goroutine observed another thread's frame).
var faceRegistryMu sync.RWMutex

func _nextFaceLocked() *FontFace {
	id := FontId(len(res.faces))
	face := generic.AllocAppend(&res.faces)
	face.FontId = id
	return face
}

func _mapFaceLocked(key FaceLookupKey, fid FontId) {
	key.Family = strings.ToLower(key.Family)
	_, existed := res.faceMap[key]
	res.faceMap[key] = fid
	if !existed {
		res.familyFaces[key.Family] = append(res.familyFaces[key.Family], fid)
	}
}

// describedFace is one face header loaded off-lock before a batch publish.
type describedFace struct {
	path           string
	index          int
	key            FaceLookupKey
	colorPaintOnly bool
}

// describeFontFile opens path and reads face descriptors only (no registry
// mutation). Missing files and non-fonts return nil.
func describeFontFile(fpath string) []describedFace {
	ffile, err := os.Open(fpath)
	if err != nil {
		if LOG_FONTS {
			fmt.Println("Error reading", fpath, err)
		}
		return nil
	}
	defer ffile.Close()

	loaders, err := opentype.NewLoaders(ffile)
	if err != nil {
		if LOG_FONTS {
			fmt.Println("Error scanning", fpath, err)
		}
		return nil
	}
	if len(loaders) == 0 {
		return nil
	}

	out := make([]describedFace, 0, len(loaders))
	filename := filepath.Base(fpath)
	for idx := range loaders {
		ld := loaders[idx]
		desc, _ := font.Describe(ld, nil)
		if LOG_FONTS {
			fmt.Printf("%s:\n\tDesc    %#v\n", filename, desc)
		}
		out = append(out, describedFace{
			path:           fpath,
			index:          idx,
			key:            FaceLookupKey(desc),
			colorPaintOnly: loaderColorPaintOnly(ld),
		})
	}
	return out
}

func loaderColorPaintOnly(ld *opentype.Loader) bool {
	hasBitmap := ld.HasTable(opentype.MustNewTag("sbix")) ||
		ld.HasTable(opentype.MustNewTag("CBDT")) ||
		ld.HasTable(opentype.MustNewTag("EBDT")) ||
		ld.HasTable(opentype.MustNewTag("BDAT"))
	if hasBitmap {
		return false
	}
	return ld.HasTable(opentype.MustNewTag("COLR")) ||
		ld.HasTable(opentype.MustNewTag("SVG "))
}

func parsedColorPaintOnly(ttf *Font) bool {
	if ttf == nil || ttf.COLR == nil {
		return false
	}
	return len(ttf.BitmapSizes()) == 0
}

// publishDescribedFaces registers faces under faceRegistryMu for the whole
// batch (one Lock/Unlock, not per file). Callers run describeFontFile off-lock.
func publishDescribedFaces(faces []describedFace) (added int) {
	if len(faces) == 0 {
		return 0
	}
	faceRegistryMu.Lock()
	defer faceRegistryMu.Unlock()
	for _, d := range faces {
		// Skip if this exact (family, aspect) is already mapped — critical
		// load and the full walk can see the same file.
		key := d.key
		key.Family = strings.ToLower(key.Family)
		if res.faceMap[key] != 0 {
			continue
		}
		face := _nextFaceLocked()
		face.Filepath = d.path
		face.index = d.index
		face.FaceLookupKey = d.key
		face.colorPaintOnly = d.colorPaintOnly
		_mapFaceLocked(face.FaceLookupKey, face.FontId)
		added++
	}
	return added
}

// UseFontFiles registers zero or more font files as a single batch: all
// open/describe work runs without locks, then one publish critical section
// updates the face registry. Prefer this over repeated UseFontFile calls.
func UseFontFiles(fpaths ...string) {
	if len(fpaths) == 0 {
		return
	}
	var pending []describedFace
	for _, fpath := range fpaths {
		pending = append(pending, describeFontFile(fpath)...)
	}
	if publishDescribedFaces(pending) > 0 {
		// Bump epoch so the frame thread drops shape LRUs. The background
		// scan publishes via publishDescribedFaces directly and bumps once
		// at the end, not per batch.
		faceRegistryMu.Lock()
		res.fontLookupEpoch++
		faceRegistryMu.Unlock()
	}
}

// UseFontFile registers one font file. Equivalent to UseFontFiles(fpath).
func UseFontFile(fpath string) {
	UseFontFiles(fpath)
}

var extensions = []string{".ttf", ".otf", ".ttc", ".otc"}

func isFontFilePath(path string) bool {
	for _, ext := range extensions {
		if strings.HasSuffix(strings.ToLower(path), ext) {
			return true
		}
	}
	return false
}

// UseFontsDirectories walks dirpaths and registers font files in batches of
// fontScanBatchSize via UseFontFiles.
func UseFontsDirectories(dirpaths ...string) {
	var batch []string
	flush := func() {
		if len(batch) == 0 {
			return
		}
		UseFontFiles(batch...)
		batch = batch[:0]
	}
	for _, dirpath := range dirpaths {
		filepath.WalkDir(dirpath, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				if LOG_FONTS {
					fmt.Println(err)
				}
				return nil
			}
			if entry.IsDir() {
				return nil
			}
			if !isFontFilePath(path) {
				return nil
			}
			batch = append(batch, path)
			if len(batch) >= fontScanBatchSize {
				flush()
			}
			return nil
		})
	}
	flush()
}

// startFontSubsystem loads critical UI faces on this goroutine, then walks the
// remaining system font directories in the background.
func startFontSubsystem() {
	// Critical paths only — no directory walk. Missing files are skipped.
	UseFontFiles(criticalFontPaths()...)
	go backgroundSystemFontScan()
}

func backgroundSystemFontScan() {
	defer systemFontScanDone.Store(true)
	start := time.Now()
	// Discard fontconfig's warnings about unresolved/missing includes — harmless
	// noise on minimal systems that otherwise spams every app's stderr at startup.
	dirs, _ := fontscan.DefaultFontDirectories(log.New(io.Discard, "", 0))
	if len(dirs) == 0 {
		return
	}

	var batch []string
	var added int
	flush := func() {
		if len(batch) == 0 {
			return
		}
		var pending []describedFace
		for _, p := range batch {
			pending = append(pending, describeFontFile(p)...)
		}
		added += publishDescribedFaces(pending)
		batch = batch[:0]
	}

	for _, dirpath := range dirs {
		filepath.WalkDir(dirpath, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				if LOG_FONTS {
					fmt.Println(err)
				}
				return nil
			}
			if entry.IsDir() {
				return nil
			}
			if !isFontFilePath(path) {
				return nil
			}
			batch = append(batch, path)
			if len(batch) >= fontScanBatchSize {
				flush()
			}
			return nil
		})
	}
	flush()

	if added > 0 {
		// One epoch bump for the whole scan. The frame thread drops shape
		// LRUs on the next ShapeText; no per-file wipe, no scan-thread LRU
		// mutation.
		faceRegistryMu.Lock()
		res.fontLookupEpoch++
		faceRegistryMu.Unlock()
		if ActiveUI() != nil {
			RequestNextFrame()
		}
	}

	dur := time.Since(start)
	if dur > time.Millisecond*500 {
		fmt.Println("System fonts scan (background):", dur)
	}
}
