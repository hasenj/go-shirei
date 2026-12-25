package widgets

import (
	"io"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// TextSearchOptions configures plain-text and regex search/replace on TextDocument.
type TextSearchOptions struct {
	CaseSensitive bool
	WholeWord     bool
	Regex         bool
}

// TextMatch is a half-open byte range [Start, End) in TextDocument.
type TextMatch struct {
	Start, End int
}

type documentLineDelta struct {
	version                  uint64 // post-mutation d.version
	line, oldLines, newLines int
}

type textSplice struct {
	start             int // byte offset in the pre-edit document
	removed, inserted string
}

// TextDocument is editable UTF-8 text, selection, and replacement-based undo
// history. Its zero value is an empty document. Keep it in application state;
// TextEditor renders it without exporting or shaping the entire document.
// Like other widget state, access it on the UI thread or under the frame lock.
type TextDocument struct {
	pieces                  []textPiece
	starts                  []int // byte offsets of logical lines, including the final empty line
	size                    int
	anchor, cursor          LinePos
	undo, redo              []documentEdit
	serial, revision, saved uint64
	generation              uint64
	version                 uint64
	selectionVersion        uint64
	lastOp                  _EditOp
	newline                 string
	deltas                  [32]documentLineDelta
	deltaHead               int
	deltaLen                int
}

// Pieces view the original string or inserted fragments. End is cumulative,
// so a line lookup starts with a binary search instead of scanning all edits.
type textPiece struct {
	text string
	end  int
}

type documentEdit struct {
	start                         int
	removed, inserted             string
	splices                       []textSplice // non-empty for multi-match ReplaceAll
	before, after                 [2]LinePos
	beforeRevision, afterRevision uint64
}

// Version returns a strictly monotonic counter incremented on every content
// mutation (SetText, edits, Undo, Redo, ReplaceRange, ReplaceAll).
func (d *TextDocument) Version() uint64 { return d.version }

// SetText replaces the document and clears selection, undo, and modified state.
// Existing LF and CRLF line endings are preserved. New lines use the first
// newline's convention (LF for an empty document).
func (d *TextDocument) SetText(text string) {
	generation, version, selectionVersion := d.generation+1, d.version+1, d.selectionVersion+1
	*d = TextDocument{generation: generation, version: version, selectionVersion: selectionVersion, newline: "\n"}
	if text != "" {
		d.pieces = []textPiece{{text, len(text)}}
	}
	d.size = len(text)
	d.starts = []int{0}
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			if len(d.starts) == 1 && i > 0 && text[i-1] == '\r' {
				d.newline = "\r\n"
			}
			d.starts = append(d.starts, i+1)
		}
	}
}

// Text materializes the document. Use it for export, not on every frame.
func (d *TextDocument) Text() string { return d.slice(0, d.size) }

// WriteTo writes the document's pieces without allocating a joined copy.
func (d *TextDocument) WriteTo(w io.Writer) (int64, error) {
	var total int64
	for _, p := range d.pieces {
		n, err := io.WriteString(w, p.text)
		total += int64(n)
		if err != nil {
			return total, err
		}
		if n != len(p.text) {
			return total, io.ErrShortWrite
		}
	}
	return total, nil
}

func (d *TextDocument) slice(from, to int) string {
	if from >= to {
		return ""
	}
	i := sort.Search(len(d.pieces), func(i int) bool { return d.pieces[i].end > from })
	p := d.pieces[i]
	start := p.end - len(p.text)
	if to <= p.end {
		return p.text[from-start : to-start]
	}
	var b strings.Builder
	b.Grow(to - from)
	for ; i < len(d.pieces) && from < to; i++ {
		p = d.pieces[i]
		start = p.end - len(p.text)
		end := min(to, p.end)
		b.WriteString(p.text[from-start : end-start])
		from = end
	}
	return b.String()
}

// LineCount includes the empty line after a trailing newline.
func (d *TextDocument) LineCount() int { return max(1, len(d.starts)) }

// Line returns one logical line without its LF or CRLF terminator.
// An out-of-range index returns an empty string.
func (d *TextDocument) Line(index int) string {
	if index < 0 || index >= len(d.starts) {
		return ""
	}
	start, end := d.starts[index], d.size
	if index+1 < len(d.starts) {
		end = d.starts[index+1] - 1
		if end > start && d.slice(end-1, end) == "\r" {
			end--
		}
	}
	return d.slice(start, end)
}

// Selection returns the anchor and moving caret in zero-based line/rune units.
func (d *TextDocument) Selection() (anchor, cursor LinePos) { return d.anchor, d.cursor }

// SetSelection clamps both endpoints and requests caret reveal in the view.
// It does not change focus. Equal endpoints place a caret.
func (d *TextDocument) SetSelection(anchor, cursor LinePos) {
	d.anchor, d.cursor = d.clamp(anchor), d.clamp(cursor)
	d.selectionVersion++
	d.lastOp = _EditNone
}

func (d *TextDocument) clamp(p LinePos) LinePos {
	p.Line = min(max(0, p.Line), d.LineCount()-1)
	p.Rune = min(max(0, p.Rune), utf8.RuneCountInString(d.Line(p.Line)))
	return p
}

func (d *TextDocument) offset(p LinePos) int {
	p = d.clamp(p)
	start := 0
	if len(d.starts) > 0 {
		start = d.starts[p.Line]
	}
	line, n := d.Line(p.Line), 0
	for i := range line {
		if n == p.Rune {
			return start + i
		}
		n++
	}
	return start + len(line)
}

func (d *TextDocument) position(offset int) LinePos {
	offset = min(max(offset, 0), d.size)
	if len(d.starts) == 0 {
		return LinePos{}
	}
	line := sort.Search(len(d.starts), func(i int) bool { return d.starts[i] > offset }) - 1
	end := min(offset, d.starts[line]+len(d.Line(line)))
	return LinePos{line, utf8.RuneCountInString(d.slice(d.starts[line], end))}
}

// Modified reports whether the current undo state differs from the saved state.
func (d *TextDocument) Modified() bool { return d.revision != d.saved }

// MarkSaved marks the current state clean and ends a typing undo group.
func (d *TextDocument) MarkSaved() { d.saved = d.revision; d.lastOp = _EditNone }

// SelectedText returns the exact selected bytes, including line terminators.
func (d *TextDocument) SelectedText() string {
	a, b := d.offset(d.anchor), d.offset(d.cursor)
	return d.slice(min(a, b), max(a, b))
}

// ReplaceSelection replaces the selection and leaves the caret after text.
// Incoming line endings follow this document's convention. Each call is one
// undo step; the widget groups consecutive single-rune typing and deletion.
func (d *TextDocument) ReplaceSelection(text string) {
	d.lastOp = _EditNone
	d.replaceSelection(text, _EditNone)
}

func (d *TextDocument) normalizeNewlines(text string) string {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	if d.newline == "\r\n" {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	return text
}

func (d *TextDocument) replaceSelection(text string, op _EditOp) {
	text = d.normalizeNewlines(text)
	a, b := d.offset(d.anchor), d.offset(d.cursor)
	from, to := min(a, b), max(a, b)
	d.replace(from, to, text, op)
}

func (d *TextDocument) replace(from, to int, text string, op _EditOp) {
	if from == to && text == "" {
		return
	}
	e := documentEdit{start: from, removed: d.slice(from, to), inserted: text,
		before: [2]LinePos{d.anchor, d.cursor}, beforeRevision: d.revision}
	d.splice(from, to, text)
	d.cursor = d.position(from + len(text))
	d.anchor = d.cursor
	d.selectionVersion++
	d.serial++
	d.revision = d.serial
	e.after, e.afterRevision = [2]LinePos{d.anchor, d.cursor}, d.revision
	d.redo = nil
	merged := false
	if len(d.undo) > 0 && op == d.lastOp && op != _EditNone {
		prev := &d.undo[len(d.undo)-1]
		// Bound typing groups so concatenating their small payloads stays cheap.
		if len(prev.inserted)+len(prev.removed) < 4096 {
			switch {
			case op == _EditInsert && e.removed == "" && prev.removed == "" && utf8.RuneCountInString(text) == 1 && e.start == prev.start+len(prev.inserted):
				prev.inserted += text
				merged = true
			case op == _EditDeleteBackward && text == "" && prev.inserted == "" && e.start+len(e.removed) == prev.start:
				prev.start = e.start
				prev.removed = e.removed + prev.removed
				merged = true
			case op == _EditDeleteForward && text == "" && prev.inserted == "" && e.start == prev.start:
				prev.removed += e.removed
				merged = true
			}
		}
		if merged {
			prev.after, prev.afterRevision = e.after, e.afterRevision
		}
	}
	if !merged {
		d.undo = append(d.undo, e)
		if len(d.undo) > editHistoryCap {
			copy(d.undo, d.undo[1:])
			d.undo[len(d.undo)-1] = documentEdit{}
			d.undo = d.undo[:len(d.undo)-1]
		}
	}
	d.lastOp = op
	if e.before[0] != e.before[1] || (op == _EditInsert && utf8.RuneCountInString(text) != 1) {
		d.lastOp = _EditNone
	}
}

// splice replaces bytes and updates the piece/line indexes. Callers supply
// UTF-8 boundaries and own selection, history, and newline policy.
func (d *TextDocument) splice(from, to int, text string) {
	pieces := make([]textPiece, 0, len(d.pieces)+2)
	end := 0
	add := func(s string) {
		if s != "" {
			end += len(s)
			// Keep sustained typing from producing one retained piece per key.
			// Large original spans stay shared; only small neighbors are joined.
			if n := len(pieces); n > 0 && len(pieces[n-1].text)+len(s) <= 2048 {
				pieces[n-1].text += s
				pieces[n-1].end = end
				return
			}
			pieces = append(pieces, textPiece{s, end})
		}
	}
	inserted := false
	for _, p := range d.pieces {
		start := p.end - len(p.text)
		if p.end <= from {
			add(p.text)
			continue
		}
		if !inserted {
			if from > start {
				add(p.text[:from-start])
			}
			add(text)
			inserted = true
		}
		if start >= to {
			add(p.text)
		} else if p.end > to {
			add(p.text[to-start:])
		}
	}
	if !inserted {
		add(text)
	}
	d.pieces = pieces
	if len(d.starts) == 0 {
		d.starts = []int{0}
	}
	lo := sort.Search(len(d.starts), func(i int) bool { return d.starts[i] > from })
	hi := sort.Search(len(d.starts), func(i int) bool { return d.starts[i] > to })
	added := strings.Count(text, "\n")
	firstLine := max(0, lo-1)
	oldLines := (hi - lo) + 1
	newLines := added + 1
	n := len(d.starts)
	delta := added - (hi - lo)
	if delta > 0 {
		d.starts = append(d.starts, make([]int, delta)...)
	}
	copy(d.starts[lo+added:], d.starts[hi:n])
	d.starts = d.starts[:n+delta]
	shift := len(text) - (to - from)
	for i := lo + added; i < len(d.starts); i++ {
		d.starts[i] += shift
	}
	for i := range text {
		if text[i] == '\n' {
			d.starts[lo] = from + i + 1
			lo++
		}
	}
	d.size += shift
	d.version++
	d.deltas[d.deltaHead] = documentLineDelta{
		version:  d.version,
		line:     firstLine,
		oldLines: oldLines,
		newLines: newLines,
	}
	d.deltaHead = (d.deltaHead + 1) % len(d.deltas)
	if d.deltaLen < len(d.deltas) {
		d.deltaLen++
	}
}

func (d *TextDocument) setReplacedPieces(newText string) {
	if newText == "" {
		d.pieces = nil
	} else {
		d.pieces = []textPiece{{newText, len(newText)}}
	}
	d.size = len(newText)
	d.starts = d.starts[:0]
	d.starts = append(d.starts, 0)
	for i := 0; i < len(newText); i++ {
		if newText[i] == '\n' {
			d.starts = append(d.starts, i+1)
		}
	}
	d.version++
	d.deltaHead = 0
	d.deltaLen = 0
}

func (d *TextDocument) applySplices(splices []textSplice, reverse bool) {
	cur := d.searchText()
	var b strings.Builder
	b.Grow(len(cur))
	pos := 0
	if !reverse {
		for _, sp := range splices {
			b.WriteString(cur[pos:sp.start])
			b.WriteString(sp.inserted)
			pos = sp.start + len(sp.removed)
		}
	} else {
		delta := 0
		for _, sp := range splices {
			postStart := sp.start + delta
			b.WriteString(cur[pos:postStart])
			b.WriteString(sp.removed)
			pos = postStart + len(sp.inserted)
			delta += len(sp.inserted) - len(sp.removed)
		}
	}
	b.WriteString(cur[pos:])
	d.setReplacedPieces(b.String())
}

// Undo restores one edit group and its selection. It reports whether it acts.
func (d *TextDocument) Undo() bool {
	if len(d.undo) == 0 {
		return false
	}
	e := d.undo[len(d.undo)-1]
	d.undo[len(d.undo)-1] = documentEdit{}
	d.undo = d.undo[:len(d.undo)-1]
	if len(e.splices) > 0 {
		d.applySplices(e.splices, true)
	} else {
		d.splice(e.start, e.start+len(e.inserted), e.removed)
	}
	d.anchor, d.cursor = e.before[0], e.before[1]
	d.revision = e.beforeRevision
	d.redo = append(d.redo, e)
	d.selectionVersion++
	d.lastOp = _EditNone
	return true
}

// Redo reapplies one undone edit group and its selection.
func (d *TextDocument) Redo() bool {
	if len(d.redo) == 0 {
		return false
	}
	e := d.redo[len(d.redo)-1]
	d.redo[len(d.redo)-1] = documentEdit{}
	d.redo = d.redo[:len(d.redo)-1]
	if len(e.splices) > 0 {
		d.applySplices(e.splices, false)
	} else {
		d.splice(e.start, e.start+len(e.removed), e.inserted)
	}
	d.anchor, d.cursor = e.after[0], e.after[1]
	d.revision = e.afterRevision
	d.undo = append(d.undo, e)
	d.selectionVersion++
	d.lastOp = _EditNone
	return true
}

func (d *TextDocument) searchText() string {
	switch len(d.pieces) {
	case 0:
		return ""
	case 1:
		return d.pieces[0].text
	default:
		return d.Text()
	}
}

func (d *TextDocument) byteAt(offset int) byte {
	i := sort.Search(len(d.pieces), func(i int) bool { return d.pieces[i].end > offset })
	p := d.pieces[i]
	return p.text[offset-(p.end-len(p.text))]
}

func (d *TextDocument) snapRuneBoundary(offset int) int {
	if offset <= 0 {
		return 0
	}
	if offset >= d.size {
		return d.size
	}
	for offset > 0 && (d.byteAt(offset)&0xC0) == 0x80 {
		offset--
	}
	return offset
}

func isSearchWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}

func matchesWholeWord(text string, start, end int) bool {
	if start == end {
		if start > 0 {
			if prev, _ := utf8.DecodeLastRuneInString(text[:start]); isSearchWordRune(prev) {
				return false
			}
		}
		if end < len(text) {
			if next, _ := utf8.DecodeRuneInString(text[end:]); isSearchWordRune(next) {
				return false
			}
		}
		return true
	}
	firstR, _ := utf8.DecodeRuneInString(text[start:end])
	if start > 0 && isSearchWordRune(firstR) {
		if prev, _ := utf8.DecodeLastRuneInString(text[:start]); isSearchWordRune(prev) {
			return false
		}
	}
	lastR, _ := utf8.DecodeLastRuneInString(text[start:end])
	if end < len(text) && isSearchWordRune(lastR) {
		if next, _ := utf8.DecodeRuneInString(text[end:]); isSearchWordRune(next) {
			return false
		}
	}
	return true
}

func lowerASCIIByte(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + ('a' - 'A')
	}
	return b
}

func runesEqualFold(a, b rune) bool {
	if a == b {
		return true
	}
	if a < 0x80 && b < 0x80 {
		if a >= 'A' && a <= 'Z' {
			a += 'a' - 'A'
		}
		if b >= 'A' && b <= 'Z' {
			b += 'a' - 'A'
		}
		return a == b
	}
	for f := unicode.SimpleFold(a); f != a; f = unicode.SimpleFold(f) {
		if f == b {
			return true
		}
	}
	return false
}

func matchFoldAt(text string, offset int, qRunes []rune) (int, bool) {
	pos := offset
	for _, qr := range qRunes {
		if pos >= len(text) {
			return 0, false
		}
		if b := text[pos]; b < 0x80 && qr < 0x80 {
			if lowerASCIIByte(b) != lowerASCIIByte(byte(qr)) {
				return 0, false
			}
			pos++
			continue
		}
		tr, sz := utf8.DecodeRuneInString(text[pos:])
		if !runesEqualFold(tr, qr) {
			return 0, false
		}
		pos += sz
	}
	return pos, true
}

func findPlainFold(text, query string, wholeWord bool) []TextMatch {
	qRunes := []rune(query)
	if len(qRunes) == 0 || len(text) == 0 {
		return nil
	}
	asciiQuery := true
	for i := 0; i < len(query); i++ {
		if query[i] >= 0x80 {
			asciiQuery = false
			break
		}
	}
	firstLower := lowerASCIIByte(query[0])
	firstQR := qRunes[0]

	var matches []TextMatch
	for i := 0; i < len(text); {
		b := text[i]
		if asciiQuery && b < 0x80 {
			if lowerASCIIByte(b) != firstLower {
				i++
				continue
			}
			if end, ok := matchFoldAt(text, i, qRunes); ok {
				if !wholeWord || matchesWholeWord(text, i, end) {
					matches = append(matches, TextMatch{Start: i, End: end})
					i = end
					continue
				}
			}
			i++
			continue
		}
		r, sz := utf8.DecodeRuneInString(text[i:])
		if runesEqualFold(r, firstQR) {
			if end, ok := matchFoldAt(text, i, qRunes); ok {
				if !wholeWord || matchesWholeWord(text, i, end) {
					matches = append(matches, TextMatch{Start: i, End: end})
					i = end
					continue
				}
			}
		}
		i += sz
	}
	return matches
}

func compileSearchRegexp(query string, caseSensitive bool) (*regexp.Regexp, error) {
	prefix := "(?m)"
	if !caseSensitive {
		prefix = "(?mi)"
	}
	return regexp.Compile(prefix + query)
}

// FindAll returns all non-overlapping matches of query in document byte order.
// Returns (nil, nil) for an empty query, or an error if Regex is true and query
// fails to compile. Regex mode compiles with multi-line (^/$) semantics; in
// CRLF documents Go's regexp matches $ before '\n'.
func (d *TextDocument) FindAll(query string, opts TextSearchOptions) ([]TextMatch, error) {
	if query == "" {
		return nil, nil
	}
	text := d.searchText()
	if opts.Regex {
		re, err := compileSearchRegexp(query, opts.CaseSensitive)
		if err != nil {
			return nil, err
		}
		locs := re.FindAllStringIndex(text, -1)
		if len(locs) == 0 {
			return nil, nil
		}
		matches := make([]TextMatch, 0, len(locs))
		for _, loc := range locs {
			if opts.WholeWord && !matchesWholeWord(text, loc[0], loc[1]) {
				continue
			}
			matches = append(matches, TextMatch{Start: loc[0], End: loc[1]})
		}
		return matches, nil
	}
	if !opts.CaseSensitive {
		return findPlainFold(text, query, opts.WholeWord), nil
	}
	var matches []TextMatch
	for pos := 0; pos <= len(text)-len(query); {
		idx := strings.Index(text[pos:], query)
		if idx < 0 {
			break
		}
		start := pos + idx
		end := start + len(query)
		if !opts.WholeWord || matchesWholeWord(text, start, end) {
			matches = append(matches, TextMatch{Start: start, End: end})
			pos = end
		} else {
			_, sz := utf8.DecodeRuneInString(text[start:])
			pos = start + max(1, sz)
		}
	}
	return matches, nil
}

// ReplaceRange replaces document byte range [start, end) with replacement as a
// single undoable step. Newlines in replacement are normalized to d's convention.
// Offsets are clamped to valid UTF-8 rune boundaries.
func (d *TextDocument) ReplaceRange(start, end int, replacement string) {
	start = d.snapRuneBoundary(start)
	end = d.snapRuneBoundary(end)
	if start > end {
		start, end = end, start
	}
	d.lastOp = _EditNone
	d.replace(start, end, d.normalizeNewlines(replacement), _EditNone)
}

// replaceMatch expands replacement for a single match (honoring regex capture
// groups when opts.Regex is true) and returns the normalized replacement text.
func (d *TextDocument) replaceMatch(m TextMatch, query, replacement string, opts TextSearchOptions) (string, bool) {
	if m.Start < 0 || m.End < m.Start || m.End > d.size {
		return "", false
	}
	if !opts.Regex {
		return d.normalizeNewlines(replacement), true
	}
	re, err := compileSearchRegexp(query, opts.CaseSensitive)
	if err != nil {
		return "", false
	}
	matched := d.slice(m.Start, m.End)
	sub := re.FindStringSubmatchIndex(matched)
	if sub == nil {
		return "", false
	}
	expanded := string(re.ExpandString(nil, replacement, matched, sub))
	return d.normalizeNewlines(expanded), true
}

// ReplaceAll replaces all matches of query with replacement as a single undoable
// step and returns the replacement count. When opts.Regex is true, replacement
// expands $1 / ${name} / $$ capture references. Returns (0, nil) when nothing matches.
func (d *TextDocument) ReplaceAll(query, replacement string, opts TextSearchOptions) (int, error) {
	if query == "" {
		return 0, nil
	}
	text := d.searchText()
	var matches []TextMatch
	var repls []string
	if opts.Regex {
		re, err := compileSearchRegexp(query, opts.CaseSensitive)
		if err != nil {
			return 0, err
		}
		subs := re.FindAllStringSubmatchIndex(text, -1)
		if len(subs) == 0 {
			return 0, nil
		}
		matches = make([]TextMatch, 0, len(subs))
		repls = make([]string, 0, len(subs))
		var dst []byte
		for _, sub := range subs {
			start, end := sub[0], sub[1]
			if opts.WholeWord && !matchesWholeWord(text, start, end) {
				continue
			}
			matches = append(matches, TextMatch{Start: start, End: end})
			dst = re.ExpandString(dst[:0], replacement, text, sub)
			repls = append(repls, d.normalizeNewlines(string(dst)))
		}
	} else {
		var err error
		matches, err = d.FindAll(query, opts)
		if err != nil {
			return 0, err
		}
	}
	if len(matches) == 0 {
		return 0, nil
	}
	normRepl := ""
	if !opts.Regex {
		normRepl = d.normalizeNewlines(replacement)
	}
	if len(matches) == 1 {
		r := normRepl
		if opts.Regex {
			r = repls[0]
		}
		d.lastOp = _EditNone
		d.replace(matches[0].Start, matches[0].End, r, _EditNone)
		return 1, nil
	}

	var b strings.Builder
	b.Grow(len(text))
	splices := make([]textSplice, 0, len(matches))
	cursor := 0
	lastEndInNew := 0
	anyChange := false
	for i, m := range matches {
		b.WriteString(text[cursor:m.Start])
		r := normRepl
		if opts.Regex {
			r = repls[i]
		}
		removed := text[m.Start:m.End]
		if removed != r {
			anyChange = true
		}
		b.WriteString(r)
		splices = append(splices, textSplice{
			start:    m.Start,
			removed:  removed,
			inserted: r,
		})
		cursor = m.End
		lastEndInNew = b.Len()
	}
	b.WriteString(text[cursor:])
	if !anyChange {
		return len(matches), nil
	}
	e := documentEdit{
		splices:        splices,
		before:         [2]LinePos{d.anchor, d.cursor},
		beforeRevision: d.revision,
	}
	d.setReplacedPieces(b.String())
	d.cursor = d.position(lastEndInNew)
	d.anchor = d.cursor
	d.selectionVersion++
	d.serial++
	d.revision = d.serial
	e.after, e.afterRevision = [2]LinePos{d.anchor, d.cursor}, d.revision
	d.redo = nil
	d.undo = append(d.undo, e)
	if len(d.undo) > editHistoryCap {
		copy(d.undo, d.undo[1:])
		d.undo[len(d.undo)-1] = documentEdit{}
		d.undo = d.undo[:len(d.undo)-1]
	}
	d.lastOp = _EditNone
	return len(matches), nil
}

// apply resolves line-local editing through the same rune/cluster vocabulary
// as TextInput. Cross-line replacements go through the document's splice.
func (d *TextDocument) apply(cmd _EditCommand, bounds, lineStarts []int) (r _EditResult) {
	switch cmd.Op {
	case _EditInsert:
		d.replaceSelection(cmd.Text, cmd.Op)
		r.Edited = true
	case _EditUndo:
		r.Edited = d.Undo()
	case _EditRedo:
		r.Edited = d.Redo()
	case _EditCopy:
		r.Copy = d.SelectedText()
	case _EditCut:
		r.Copy = d.SelectedText()
		if r.Copy != "" {
			d.replaceSelection("", _EditNone)
			r.Edited = true
		}
	case _EditPaste:
		r.Paste = true
	case _EditSelectAll:
		last := d.LineCount() - 1
		d.SetSelection(LinePos{}, LinePos{last, utf8.RuneCountInString(d.Line(last))})
		r.Caret = true
	case _EditDeleteSelection:
		if d.anchor != d.cursor {
			d.replaceSelection("", _EditNone)
			r.Edited = true
		}
	default:
		deleting := cmd.Op == _EditDeleteBackward || cmd.Op == _EditDeleteForward || cmd.Op == _EditDeleteWordBackward || cmd.Op == _EditDeleteWordForward || cmd.Op == _EditDeleteToLineStart
		if !cmd.Extend && d.anchor != d.cursor && (cmd.Op == _EditMoveLeft || cmd.Op == _EditMoveRight) {
			selection := LineSelection{Anchor: d.anchor, Head: d.cursor}
			from, to := selection.Ordered()
			if cmd.Op == _EditMoveRight {
				from = to
			}
			d.SetSelection(from, from)
			r.Caret = true
			break
		}
		if deleting && d.anchor != d.cursor {
			d.replaceSelection("", _EditNone)
			r.Edited = true
			break
		}
		original := cmd.Op
		switch cmd.Op {
		case _EditDeleteBackward:
			cmd.Op = _EditMoveLeft
		case _EditDeleteForward:
			cmd.Op = _EditMoveRight
		case _EditDeleteWordBackward:
			cmd.Op = _EditMoveWordLeft
		case _EditDeleteWordForward:
			cmd.Op = _EditMoveWordRight
		case _EditDeleteToLineStart:
			cmd.Op = _EditMoveLineStart
		}
		e := _EditState{Runes: []rune(d.Line(d.cursor.Line)), Cursor: d.cursor.Rune, Anchor: d.cursor.Rune, Bounds: bounds, LineStarts: lineStarts}
		target := d.cursor
		left := cmd.Op == _EditMoveLeft || cmd.Op == _EditMoveWordLeft
		right := cmd.Op == _EditMoveRight || cmd.Op == _EditMoveWordRight
		word := cmd.Op == _EditMoveWordLeft || cmd.Op == _EditMoveWordRight
		// Word motion treats line separators and indentation as whitespace.
		// Skip whole blank prefixes/suffixes before applying the shared word rule.
		if word {
			for {
				i := e.Cursor
				if left {
					for i > 0 && runeClass(e.Runes[i-1]) == classSpace {
						i--
					}
				} else {
					for i < len(e.Runes) && runeClass(e.Runes[i]) == classSpace {
						i++
					}
				}
				if left && i == 0 && target.Line > 0 {
					target.Line--
					target.Rune = utf8.RuneCountInString(d.Line(target.Line))
				} else if right && i == len(e.Runes) && target.Line < d.LineCount()-1 {
					target.Line++
					target.Rune = 0
				} else {
					break
				}
				e = _EditState{Runes: []rune(d.Line(target.Line)), Cursor: target.Rune, Anchor: target.Rune}
			}
		}
		if !word && ((left && e.Cursor == 0 && target.Line > 0) || (right && e.Cursor == len(e.Runes) && target.Line < d.LineCount()-1)) {
			if left {
				target.Line--
				target.Rune = utf8.RuneCountInString(d.Line(target.Line))
			} else {
				target.Line++
				target.Rune = 0
			}
			cmd.Op = _EditNone
		}
		if cmd.Op != _EditNone {
			e.Apply(cmd)
			target.Rune = e.Cursor
			if cmd.Op == _EditSelectWord {
				d.SetSelection(LinePos{target.Line, e.Anchor}, target)
				r.Caret = true
				return
			}
		}
		if deleting {
			if target != d.cursor {
				a, b := d.offset(target), d.offset(d.cursor)
				d.replace(min(a, b), max(a, b), "", original)
				r.Edited = true
			}
		} else {
			anchor := target
			if cmd.Extend {
				anchor = d.anchor
			}
			d.SetSelection(anchor, target)
			r.Caret = true
		}
	}
	r.Caret = r.Caret || r.Edited
	return
}
