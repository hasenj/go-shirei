package widgets

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"unicode/utf8"
)

// Exercise piece splitting, line-index updates, reversed multi-line selections,
// Unicode offsets, and both history directions against an independent string.
func TestTextDocumentEditSequences(t *testing.T) {
	for _, ending := range []string{"\n", "\r\n"} {
		t.Run(fmt.Sprintf("ending-%q", ending), func(t *testing.T) {
			var d TextDocument
			reference := "日本語" + ending + "ab🙂cd" + ending + ending + "tail" + ending
			d.SetText(reference)
			rng := rand.New(rand.NewSource(7))
			check := func(want string) {
				t.Helper()
				if got := d.Text(); got != want {
					t.Fatalf("text=%q want %q", got, want)
				}
				lines := strings.Split(want, "\n")
				if d.LineCount() != len(lines) {
					t.Fatalf("line count %d != %d", d.LineCount(), len(lines))
				}
				for i, line := range lines {
					if i < len(lines)-1 {
						line = strings.TrimSuffix(line, "\r")
					}
					if d.Line(i) != line {
						t.Fatalf("line %d: %q != %q", i, d.Line(i), line)
					}
				}
				var b strings.Builder
				if n, err := d.WriteTo(&b); err != nil || n != int64(len(want)) || b.String() != want {
					t.Fatal("streamed export differs")
				}
			}
			for step := 0; step < 1500; step++ {
				lines := strings.Split(reference, "\n")
				position := func() (LinePos, int) {
					li := rng.Intn(len(lines))
					line := lines[li]
					if li < len(lines)-1 {
						line = strings.TrimSuffix(line, "\r")
					}
					r := rng.Intn(utf8.RuneCountInString(line) + 1)
					offset := len(string([]rune(line)[:r]))
					for i := 0; i < li; i++ {
						offset += len(lines[i]) + 1
					}
					return LinePos{li, r}, offset
				}
				a, ai := position()
				b, bi := position()
				insert := []string{"x", "日本", "🙂", "\n", "\n\n", "", "a\nb"}[rng.Intn(7)]
				if ai == bi && insert == "" {
					continue
				}
				d.SetSelection(a, b)
				previous := reference
				reference = reference[:min(ai, bi)] + strings.ReplaceAll(insert, "\n", ending) + reference[max(ai, bi):]
				d.ReplaceSelection(insert)
				check(reference)
				if !d.Undo() {
					t.Fatal("missing undo")
				}
				check(previous)
				anchor, cursor := d.Selection()
				if anchor != a || cursor != b {
					t.Fatal("undo selection differs")
				}
				if !d.Redo() {
					t.Fatal("missing redo")
				}
				check(reference)
			}
		})
	}
}

func TestTextDocumentTypingHistoryAndSavedState(t *testing.T) {
	var d TextDocument
	d.SetText("abc\r\n日本語\r\n")
	d.SetSelection(LinePos{1, 3}, LinePos{1, 3})
	for _, s := range []string{"x", "y", "z"} {
		d.apply(_EditCommand{Op: _EditInsert, Text: s}, nil, nil)
	}
	d.MarkSaved()
	d.apply(_EditCommand{Op: _EditInsert, Text: "!"}, nil, nil)
	if !d.Modified() {
		t.Fatal("edit is clean")
	}
	d.Undo()
	if d.Modified() {
		t.Fatal("undo to saved state is dirty")
	}
	d.Undo()
	if !d.Modified() || d.Text() != "abc\r\n日本語\r\n" {
		t.Fatal("typing is not a single undo group")
	}
	d.Redo()
	if d.Modified() {
		t.Fatal("redo to saved state is dirty")
	}
	for range 3 {
		d.apply(_EditCommand{Op: _EditDeleteBackward}, nil, nil)
	}
	if d.Line(1) != "日本語" {
		t.Fatal(d.Text())
	}
	d.Undo()
	if d.Line(1) != "日本語xyz" || d.Modified() {
		t.Fatal("delete undo does not restore save")
	}
	d.SetSelection(LinePos{1, 0}, LinePos{1, 0})
	d.apply(_EditCommand{Op: _EditDeleteBackward}, nil, nil)
	if d.Text() != "abc日本語xyz\r\n" {
		t.Fatal("CRLF join", d.Text())
	}
	d.Undo()
	if d.LineCount() != 3 {
		t.Fatal("join undo")
	}
	d.SetSelection(LinePos{}, LinePos{})
	d.apply(_EditCommand{Op: _EditInsert, Text: "branch"}, nil, nil)
	if d.Redo() {
		t.Fatal("redo survives branched edit")
	}
}

func BenchmarkTextDocumentEditLarge(b *testing.B) {
	for _, lines := range []int{1000, 100000} {
		b.Run(fmt.Sprint(lines), func(b *testing.B) {
			var d TextDocument
			d.SetText(strings.Repeat("a line of Japanese 日本語 and source text\n", lines))
			d.SetSelection(LinePos{lines / 2, 5}, LinePos{lines / 2, 5})
			b.ResetTimer()
			b.ReportAllocs()
			for range b.N {
				d.ReplaceSelection("x")
				d.Undo()
			}
		})
	}
}

func TestTextDocumentFindAllUnicodeWholeWordRegexAndMultiPiece(t *testing.T) {
	var d TextDocument
	// Includes 'İ' (U+0130, whose strings.ToLower expands byte length), 'É'/'é',
	// Kelvin sign 'K' (U+212A folding to 'k'), CJK, and CRLF endings.
	d.SetText("İSTANBUL foo Café CAFÉ 300K k\r\nfoobar _foo (foo) foo() 日本語 a日本語b\r\nend line")

	// Split pieces via an edit + undo/redo cycle to exercise multi-piece FindAll.
	v0 := d.Version()
	d.SetSelection(LinePos{2, 0}, LinePos{2, 0})
	d.ReplaceSelection("START ")
	if d.Version() <= v0 {
		t.Fatalf("Version did not advance on edit: %d -> %d", v0, d.Version())
	}

	// Case-insensitive plain search must return exact byte offsets even after 'İ'.
	text := d.Text()
	matches, err := d.FindAll("foo", TextSearchOptions{})
	if err != nil {
		t.Fatalf("FindAll plain fold error: %v", err)
	}
	if len(matches) != 5 {
		t.Fatalf("expected 5 'foo' matches, got %d: %+v", len(matches), matches)
	}
	for _, m := range matches {
		if got := text[m.Start:m.End]; !strings.EqualFold(got, "foo") {
			t.Fatalf("shifted byte offset for match %+v: text[%d:%d] = %q", m, m.Start, m.End, got)
		}
	}

	// Whole-word filtering: excludes "foobar" and "_foo", includes "foo", "(foo)", "foo()".
	ww, err := d.FindAll("foo", TextSearchOptions{WholeWord: true})
	if err != nil {
		t.Fatalf("FindAll whole-word error: %v", err)
	}
	if len(ww) != 3 {
		t.Fatalf("whole-word 'foo' count = %d, want 3: %+v", len(ww), ww)
	}

	// Non-ASCII case folding: 'É' <-> 'é' and Kelvin 'K' <-> 'k'.
	cafe, err := d.FindAll("café", TextSearchOptions{})
	if err != nil || len(cafe) != 2 {
		t.Fatalf("case-fold 'café': len=%d err=%v", len(cafe), err)
	}
	if text[cafe[0].Start:cafe[0].End] != "Café" || text[cafe[1].Start:cafe[1].End] != "CAFÉ" {
		t.Fatalf("unexpected café slices: %q, %q", text[cafe[0].Start:cafe[0].End], text[cafe[1].Start:cafe[1].End])
	}
	kelvin, err := d.FindAll("k", TextSearchOptions{})
	if err != nil || len(kelvin) != 2 {
		t.Fatalf("Kelvin fold 'k': len=%d err=%v", len(kelvin), err)
	}
	if text[kelvin[0].Start:kelvin[0].End] != "K" || text[kelvin[1].Start:kelvin[1].End] != "k" {
		t.Fatalf("Kelvin byte offsets wrong: %q, %q", text[kelvin[0].Start:kelvin[0].End], text[kelvin[1].Start:kelvin[1].End])
	}

	// Whole-word CJK.
	jp, err := d.FindAll("日本語", TextSearchOptions{WholeWord: true})
	if err != nil || len(jp) != 1 {
		t.Fatalf("whole-word CJK: len=%d err=%v", len(jp), err)
	}

	// Regex (?m) multi-line anchors + invalid regex error.
	reM, err := d.FindAll(`^START\s+\w+`, TextSearchOptions{Regex: true, CaseSensitive: true})
	if err != nil || len(reM) != 1 || text[reM[0].Start:reM[0].End] != "START end" {
		t.Fatalf("regex ^START: matches=%+v err=%v", reM, err)
	}
	if _, err := d.FindAll("[unclosed", TextSearchOptions{Regex: true}); err == nil {
		t.Fatal("expected compile error for invalid regex")
	}
	if m, err := d.FindAll("", TextSearchOptions{}); err != nil || len(m) != 0 {
		t.Fatalf("empty query should return (nil, nil), got %v, %v", m, err)
	}
}

func TestTextDocumentReplaceRangeAndReplaceAllSingleUndo(t *testing.T) {
	var d TextDocument
	d.SetText("alpha=10\r\nbeta=20\r\ngamma=30\r\n日本語")
	d.MarkSaved()
	orig := d.Text()
	origAnchor, origCursor := LinePos{1, 2}, LinePos{1, 5}
	d.SetSelection(origAnchor, origCursor)

	// Regex ReplaceAll with $1/$2 capture expansion and newline normalization.
	vBefore := d.Version()
	n, err := d.ReplaceAll(`(\w+)=(\d+)`, "$1:$2", TextSearchOptions{Regex: true})
	if err != nil || n != 3 {
		t.Fatalf("ReplaceAll regex: count=%d err=%v", n, err)
	}
	wantAfter := "alpha:10\r\nbeta:20\r\ngamma:30\r\n日本語"
	if d.Text() != wantAfter {
		t.Fatalf("after ReplaceAll: %q != %q", d.Text(), wantAfter)
	}
	if !d.Modified() {
		t.Fatal("ReplaceAll should mark document modified")
	}
	vAfterReplace := d.Version()
	if vAfterReplace <= vBefore {
		t.Fatalf("Version did not advance: %d -> %d", vBefore, vAfterReplace)
	}

	// Single Undo must restore exact text, selection, and Modified() == false,
	// while still incrementing Version() monotonically.
	if !d.Undo() {
		t.Fatal("Undo returned false after ReplaceAll")
	}
	if d.Text() != orig || d.Modified() {
		t.Fatalf("single Undo did not restore document/clean state: text=%q modified=%v", d.Text(), d.Modified())
	}
	if a, c := d.Selection(); a != origAnchor || c != origCursor {
		t.Fatalf("Undo selection = (%v, %v), want (%v, %v)", a, c, origAnchor, origCursor)
	}
	vAfterUndo := d.Version()
	if vAfterUndo <= vAfterReplace {
		t.Fatalf("Version must be strictly monotonic on Undo: %d -> %d", vAfterReplace, vAfterUndo)
	}

	// Single Redo reapplies all replacements cleanly.
	if !d.Redo() {
		t.Fatal("Redo returned false")
	}
	if d.Text() != wantAfter || !d.Modified() {
		t.Fatalf("Redo mismatch: %q modified=%v", d.Text(), d.Modified())
	}
	if d.Version() <= vAfterUndo {
		t.Fatalf("Version must advance on Redo: %d -> %d", vAfterUndo, d.Version())
	}

	// ReplaceRange clamps mid-UTF-8 byte offsets safely and normalizes CRLF.
	jpStart := strings.Index(d.Text(), "日本語")
	d.ReplaceRange(jpStart+1, jpStart+4, "X\nY") // mid-rune start/end snap to boundaries
	if !utf8.ValidString(d.Text()) {
		t.Fatalf("ReplaceRange produced invalid UTF-8: %q", d.Text())
	}
	if !strings.Contains(d.Text(), "X\r\nY") {
		t.Fatalf("ReplaceRange did not normalize CRLF: %q", d.Text())
	}
	d.Undo()
	if d.Text() != wantAfter {
		t.Fatalf("ReplaceRange Undo mismatch: %q", d.Text())
	}
}
