package motion

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// flatPos returns the flat buffer position for (line, col) in the joined text.
func flatPos(lines []string, line, col int) int {
	p := 0
	for i := range line {
		p += len([]rune(lines[i])) + 1 // +1 for \n
	}
	return p + col
}

// cursorLine returns which line index pos falls on, based on the lines array.
func cursorLine(text []rune, lines []string, pos int) int {
	if len(lines) == 0 {
		return 0
	}
	n := len(text)
	if n > 0 && text[n-1] == '\n' && pos == n {
		return len(lines) - 1
	}
	if pos >= n {
		pos = n - 1
	}
	if pos < 0 {
		return 0
	}
	line := 0
	for i := range pos {
		if text[i] == '\n' {
			line++
		}
	}
	return line
}

// deleteLine returns the text produced by deleting the line at lineIdx.
func deleteLine(lines []string, lineIdx int) string {
	if lineIdx < 0 || lineIdx >= len(lines) {
		return strings.Join(lines, "\n")
	}
	dst := make([]string, 0, len(lines)-1)
	dst = append(dst, lines[:lineIdx]...)
	dst = append(dst, lines[lineIdx+1:]...)
	return strings.Join(dst, "\n")
}

func fuzzSeeds() []string {
	return []string{
		"",
		"a",
		"a\n",
		"\n",
		"a\nb",
		"a\n\n",
		"a\nb\n",
		"a\n\nb",
		"\n\n",
		"\na",
		"   ",
		"ab\n\nxy",
		"line1\n\nline3",
		`foo "bar" (baz) <div>x</div>`,
		"a \"b\\\"c\" <div><div>y</div></div>",
	}
}

func validNormalPositions(text []rune) []int {
	if len(text) == 0 {
		return []int{0}
	}
	lines := strings.Split(string(text), "\n")
	var out []int
	for lineIdx, lineStr := range lines {
		lr := []rune(lineStr)
		if len(lr) == 0 {
			out = append(out, flatPos(lines, lineIdx, 0))
			continue
		}
		for col := range lr {
			out = append(out, flatPos(lines, lineIdx, col))
		}
	}
	return out
}

func FuzzMotionConsistency(f *testing.F) {
	for _, s := range fuzzSeeds() {
		f.Add(s)
	}

	simpleMotions := []Key{'h', 'j', 'k', 'l', 'w', 'b', 'e', 'W', 'B', 'E', '0', '$', '^', '{', '}', '%', 'G'}
	gMotions := []Key{'g', '_', 'e', 'E', 'j', 'k', '0', '$', '^'}
	searchOps := []Key{'f', 'F', 't', 'T'}

	f.Fuzz(func(t *testing.T, s string) {
		if !utf8.ValidString(s) {
			return
		}
		lines := strings.Split(s, "\n")
		if len(lines) > 6 || len(lines) == 0 {
			return
		}
		for _, l := range lines {
			if len([]rune(l)) > 16 {
				return
			}
		}

		text := []rune(s)

		for lineIdx, lineStr := range lines {
			line := []rune(lineStr)
			for col := 0; col <= len(line); col++ {
				pos := flatPos(lines, lineIdx, col)
				if pos > len(text) {
					continue
				}

				if lineIdx+1 < len(lines) {
					next := []rune(lines[lineIdx+1])
					maxTargetCol := max(len(next)-1, 0)
					want := flatPos(lines, lineIdx+1, min(col, maxTargetCol))
					if got := MoveDown(text, pos, 1); got != want {
						t.Errorf("j: lines=%q from=(%d,%d) pos=%d got=%d want=%d", lines, lineIdx, col, pos, got, want)
					}
				}
				if lineIdx > 0 {
					prev := []rune(lines[lineIdx-1])
					maxTargetCol := max(len(prev)-1, 0)
					want := flatPos(lines, lineIdx-1, min(col, maxTargetCol))
					if got := MoveUp(text, pos, 1); got != want {
						t.Errorf("k: lines=%q from=(%d,%d) pos=%d got=%d want=%d", lines, lineIdx, col, pos, got, want)
					}
				}

				if pos >= len(text) {
					continue
				}

				if col > 0 {
					want := flatPos(lines, lineIdx, col-1)
					var e Engine
					if got := e.Process(text, pos, Key('h')); got.Kind != ResultNavigate || got.Cursor != want {
						t.Errorf("h: lines=%q from=(%d,%d) pos=%d got=%d want=%d", lines, lineIdx, col, pos, got.Cursor, want)
					}
				} else {
					var e Engine
					if got := e.Process(text, pos, Key('h')); got.Kind != ResultNavigate || got.Cursor != pos {
						t.Errorf("h at start: lines=%q from=(%d,%d) pos=%d got=%d want=%d", lines, lineIdx, col, pos, got.Cursor, pos)
					}
				}

				if col < len(line)-1 {
					want := flatPos(lines, lineIdx, col+1)
					var e Engine
					if got := e.Process(text, pos, Key('l')); got.Kind != ResultNavigate || got.Cursor != want {
						t.Errorf("l: lines=%q from=(%d,%d) pos=%d got=%d want=%d", lines, lineIdx, col, pos, got.Cursor, want)
					}
				} else if len(line) == 0 || col == len(line)-1 {
					var e Engine
					if got := e.Process(text, pos, Key('l')); got.Kind != ResultNavigate || got.Cursor != pos {
						t.Errorf("l at end: lines=%q from=(%d,%d) pos=%d got=%d want=%d", lines, lineIdx, col, pos, got.Cursor, pos)
					}
				}

				lineIdxOp := cursorLine(text, lines, pos)
				wantText := deleteLine(lines, lineIdxOp)
				var e2 Engine
				if r1 := e2.Process(text, pos, Key('d')); r1.Kind != ResultNone {
					t.Errorf("dd first d: lines=%q pos=%d kind=%v", lines, pos, r1.Kind)
					continue
				}
				r2 := e2.Process(text, pos, Key('d'))
				if r2.Kind != ResultExecute || r2.Op != OpDelete {
					t.Errorf("dd second d: lines=%q pos=%d res=%+v", lines, pos, r2)
					continue
				}
				ar := ApplyOp(r2.Op, text, pos, r2.Range)
				if string(ar.Text) != wantText {
					t.Errorf("dd: input=%q pos=%d got=%q want=%q", s, pos, string(ar.Text), wantText)
				}
			}
		}

		for _, pos := range validNormalPositions(text) {
			for _, k := range simpleMotions {
				var e Engine
				r := e.Process(text, pos, k)
				if r.Kind == ResultNavigate && r.Cursor != ClampNormal(text, r.Cursor) {
					t.Errorf("motion %q on %q pos=%d produced unclamped cursor %d (want %d)", k, s, pos, r.Cursor, ClampNormal(text, r.Cursor))
				}
			}
			for _, k := range gMotions {
				var e Engine
				e.Process(text, pos, 'g')
				r := e.Process(text, pos, k)
				if r.Kind == ResultNavigate && r.Cursor != ClampNormal(text, r.Cursor) {
					t.Errorf("g%q on %q pos=%d produced unclamped cursor %d", k, s, pos, r.Cursor)
				}
			}
			for _, sk := range searchOps {
				var e Engine
				e.Process(text, pos, sk)
				r := e.Process(text, pos, 'a')
				if r.Kind == ResultNavigate && r.Cursor != ClampNormal(text, r.Cursor) {
					t.Errorf("%qa on %q pos=%d produced unclamped cursor %d", sk, s, pos, r.Cursor)
				}
			}
		}
	})
}

func FuzzOperatorsAndVisual(f *testing.F) {
	for _, s := range fuzzSeeds() {
		f.Add(s, uint8(0), uint8(0))
	}

	seqs := []string{
		"dw", "cw", "yw", "de", "dge", "d^", "d0", "d$", "D", "C", "Y", "dd", "cc", "yy",
		"dj", "dk", "dgj", "dgk", "dG", "dgg", "x", "X", "s", "S", "rx", "J", "gJ", "~",
		"guw", "gUiw", "g~w", "g~~", "guu", "gUU",
		">>", "<<", ">j", "<j",
		"vd", "vc", "vy", "vjd", "vgjd", "vld", "v~", "vu", "vU", "v2lgu", "vrx",
		"Vd", "Vc", "Vy", "Vjd", "V>", "V<", "VJ", "VjgJ",
	}

	f.Fuzz(func(t *testing.T, s string, posSel uint8, seqSel uint8) {
		if !utf8.ValidString(s) || len([]rune(s)) > 64 {
			return
		}
		text := []rune(s)
		positions := validNormalPositions(text)
		pos := positions[int(posSel)%len(positions)]
		seq := seqs[int(seqSel)%len(seqs)]

		var e Engine
		cur := pos
		buf := slices.Clone(text)
		for _, k := range seq {
			r := e.Process(buf, cur, Key(k))
			if r.Kind == ResultNavigate {
				if r.Cursor != ClampNormal(buf, r.Cursor) {
					t.Fatalf("seq=%q text=%q pos=%d nav cur=%d unclamped", seq, s, pos, r.Cursor)
				}
				cur = r.Cursor
				continue
			}
			if r.Kind != ResultExecute {
				continue
			}
			if r.Range.Start < 0 || r.Range.End < r.Range.Start || r.Range.End > len(buf) {
				t.Fatalf("seq=%q text=%q pos=%d invalid range=%+v len=%d", seq, s, pos, r.Range, len(buf))
			}
			ar := Apply(r, buf, cur)
			if !r.Insert && ar.Cursor != ClampNormal(ar.Text, ar.Cursor) {
				t.Fatalf("seq=%q text=%q pos=%d after apply cur=%d unclamped for %q", seq, s, pos, ar.Cursor, string(ar.Text))
			}
			buf = ar.Text
			cur = ar.Cursor
		}
	})
}

func FuzzTextObjects(f *testing.F) {
	for _, s := range fuzzSeeds() {
		f.Add(s)
	}

	delims := []rune{'w', 'W', 'p', '"', '\'', '`', '(', '[', '{', '<', 't'}
	kinds := []TextObjKind{TextObjInner, TextObjA}

	f.Fuzz(func(t *testing.T, s string) {
		if !utf8.ValidString(s) || len([]rune(s)) > 64 {
			return
		}
		text := []rune(s)
		for _, pos := range validNormalPositions(text) {
			for _, kind := range kinds {
				for _, d := range delims {
					rng := resolveTextObjRange(text, pos, kind, textObjDelims[d])
					if rng.Start < 0 || rng.End < rng.Start || rng.End > len(text) {
						t.Fatalf("textobj %d/%q on %q pos=%d invalid range=%+v len=%d", kind, d, s, pos, rng, len(text))
					}
				}
			}
		}
	})
}

func FuzzUndoPasteRoundTrip(f *testing.F) {
	for _, s := range fuzzSeeds() {
		f.Add(s, "xyz\n", true, uint8(0))
		f.Add(s, "abc", false, uint8(0))
	}

	f.Fuzz(func(t *testing.T, s string, regText string, linewise bool, posSel uint8) {
		if !utf8.ValidString(s) || !utf8.ValidString(regText) || len([]rune(s)) > 64 || len([]rune(regText)) > 32 {
			return
		}
		orig := []rune(s)
		positions := validNormalPositions(orig)
		origCur := positions[int(posSel)%len(positions)]

		regType := Charwise
		if linewise {
			regType = Linewise
		}
		reg := Register{Text: regText, Type: regType}

		var h History
		var e Engine
		for _, cmd := range []Key{'p', 'P'} {
			h.Clear()
			h.Save(orig, origCur)
			r := e.Process(orig, origCur, cmd)
			ar := ApplyPaste(r, orig, origCur, reg)
			if ar.Cursor != ClampNormal(ar.Text, ar.Cursor) {
				t.Fatalf("paste %q on %q pos=%d reg=%+v cur=%d unclamped for %q", cmd, s, origCur, reg, ar.Cursor, string(ar.Text))
			}
			snap, ok := h.Undo(ar.Text, ar.Cursor, 1)
			if !ok || !slices.Equal(snap.Text, orig) || snap.Cursor != origCur {
				t.Fatalf("undo round-trip failed for %q: got (%q,%d) want (%q,%d)", cmd, string(snap.Text), snap.Cursor, s, origCur)
			}
		}
	})
}
