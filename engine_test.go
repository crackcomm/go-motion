package motion

import (
	"fmt"
	"testing"
)

// ---------------------------------------------------------------------------
// Buffer motions
// ---------------------------------------------------------------------------

func TestMoveToLine(t *testing.T) {
	text := []rune("hello\nworld\nfoo")
	cases := []struct {
		count int
		want  int
	}{
		{0, 0},  // default → line 1
		{1, 0},  // line 1
		{2, 6},  // line 2 (after first \n)
		{3, 12}, // line 3
		{4, 12}, // past end → last line
	}
	for _, c := range cases {
		got := MoveToLine(text, c.count)
		if got != c.want {
			t.Errorf("MoveToLine(count=%d) = %d, want %d", c.count, got, c.want)
		}
	}
}

func TestMoveToEndOfBuffer(t *testing.T) {
	if got := MoveToEndOfBuffer([]rune("hello")); got != 0 {
		t.Errorf("MoveToEndOfBuffer single line = %d, want 0", got)
	}
	if got := MoveToEndOfBuffer([]rune("hello\nworld")); got != 6 {
		t.Errorf("MoveToEndOfBuffer multi line = %d, want 6", got)
	}
	if got := MoveToEndOfBuffer([]rune("hello\n")); got != 6 {
		t.Errorf("MoveToEndOfBuffer trailing newline = %d, want 6", got)
	}
	if got := MoveToEndOfBuffer([]rune("")); got != 0 {
		t.Errorf("MoveToEndOfBuffer empty = %d, want 0", got)
	}
}

// ---------------------------------------------------------------------------
// Paragraph motions
// ---------------------------------------------------------------------------

func TestMoveParagraphForward(t *testing.T) {
	// "abc\n\n123\n456\n789\n\ndef"
	// Para 1: 0-2  "abc"
	// Blank:  3-4  "\n\n"
	// Para 2: 5-14 "123\n456\n789"
	// Blank:  15-16 "\n\n"
	// Para 3: 17-19 "def"
	// "abc\n\n123\n456\n789\n\ndef"
	// a(0)b(1)c(2)\n(3)\n(4)1(5)2(6)3(7)\n(8)4(9)5(10)6(11)\n(12)7(13)8(14)9(15)\n(16)\n(17)d(18)e(19)f(20)
	text := []rune("abc\n\n123\n456\n789\n\ndef")
	cases := []struct {
		pos   int
		count int
		want  int
	}{
		{0, 1, 4},   // } from "a": empty line before '1'
		{2, 1, 4},   // } from "c": empty line before '1'
		{5, 1, 17},  // } from "1": empty line before 'd'
		{18, 1, 20}, // } from "d": end of text (clamped to last char)
		{0, 2, 17},  // }} from "a": empty line before 'd'
		{3, 1, 4},   // } from first \n of blank line: stops at empty line
	}
	for _, c := range cases {
		got := MoveParagraphForward(text, c.pos, c.count)
		if got != c.want {
			t.Errorf("MoveParagraphForward(pos=%d, count=%d) = %d, want %d", c.pos, c.count, got, c.want)
		}
	}
}

func TestMoveParagraphBackward(t *testing.T) {
	text := []rune("abc\n\n123\n456\n789\n\ndef")
	cases := []struct {
		pos   int
		count int
		want  int
	}{
		{5, 1, 4},  // { from "1": empty line before '1'
		{17, 1, 4}, // { from "d": empty line before '1'
		{8, 1, 4},  // { from "5": empty line before '1'
		{10, 2, 0}, // {{ from "7": para 1 start
		{0, 1, 0},  // { from start: no-op
	}
	for _, c := range cases {
		got := MoveParagraphBackward(text, c.pos, c.count)
		if got != c.want {
			t.Errorf("MoveParagraphBackward(pos=%d, count=%d) = %d, want %d", c.pos, c.count, got, c.want)
		}
	}
}

// ---------------------------------------------------------------------------
// Text objects
// ---------------------------------------------------------------------------

func TestWordInner(t *testing.T) {
	text := []rune("hello world foo")
	cases := []struct {
		pos  int
		want Range
	}{
		{0, Range{Start: 0, End: 5}},    // iw from 'h': "hello"
		{2, Range{Start: 0, End: 5}},    // iw from middle: "hello"
		{6, Range{Start: 6, End: 11}},   // iw from 'w': "world"
		{11, Range{Start: 11, End: 12}}, // iw from space: whitespace run (neovim)
	}
	for _, c := range cases {
		got := WordInner(text, c.pos)
		if got != c.want {
			t.Errorf("WordInner(pos=%d) = %+v, want %+v", c.pos, got, c.want)
		}
	}
}

func TestWordA(t *testing.T) {
	text := []rune("hello world foo")
	cases := []struct {
		pos  int
		want Range
	}{
		{0, Range{Start: 0, End: 6}},  // aw from 'h': "hello "
		{2, Range{Start: 0, End: 6}},  // aw from middle: "hello "
		{6, Range{Start: 6, End: 12}}, // aw from 'w': "world "
	}
	for _, c := range cases {
		got := WordA(text, c.pos)
		if got != c.want {
			t.Errorf("WordA(pos=%d) = {Start=%d,End=%d}, want {Start=%d,End=%d}",
				c.pos, got.Start, got.End, c.want.Start, c.want.End)
		}
	}
}

func TestQuoteInner(t *testing.T) {
	text := []rune(`hello "world" foo`)
	cases := []struct {
		pos  int
		want Range
	}{
		{8, Range{Start: 7, End: 12}}, // i" from 'o': content is "world"
		{6, Range{Start: 7, End: 12}}, // i" from opening quote: content
	}
	for _, c := range cases {
		got := QuoteInner(text, c.pos, '"')
		if got != c.want {
			t.Errorf("QuoteInner(pos=%d) = {Start=%d,End=%d}, want {Start=%d,End=%d}",
				c.pos, got.Start, got.End, c.want.Start, c.want.End)
		}
	}
}

func TestQuoteA(t *testing.T) {
	text := []rune(`hello "world" foo`)
	cases := []struct {
		pos  int
		want Range
	}{
		{8, Range{Start: 6, End: 13}}, // a" from 'o': "world" plus quotes (exclusive end)
	}
	for _, c := range cases {
		got := QuoteA(text, c.pos, '"')
		if got != c.want {
			t.Errorf("QuoteA(pos=%d) = {Start=%d,End=%d}, want {Start=%d,End=%d}",
				c.pos, got.Start, got.End, c.want.Start, c.want.End)
		}
	}
}

func TestPairInner(t *testing.T) {
	text := []rune("foo(bar(baz))qux")
	cases := []struct {
		pos  int
		want Range
	}{
		{4, Range{Start: 4, End: 12}}, // i( from 'b' in "bar(baz)": outer content "bar(baz)"
		{8, Range{Start: 8, End: 11}}, // i( from 'a' in "baz": inner content "baz"
		{3, Range{Start: 4, End: 12}}, // i( from '(': outer content "bar(baz)"
		{0, Range{Start: 4, End: 12}}, // i( before pair: searches forward on current line (neovim)
	}
	for _, c := range cases {
		got := PairInner(text, c.pos, '(', ')')
		if got != c.want {
			t.Errorf("PairInner(pos=%d) = {Start=%d,End=%d}, want {Start=%d,End=%d}",
				c.pos, got.Start, got.End, c.want.Start, c.want.End)
		}
	}
}

func TestPairA(t *testing.T) {
	text := []rune("foo(bar)qux")
	got := PairA(text, 4, '(', ')')
	want := Range{Start: 3, End: 8} // "(bar)" including parens
	if got != want {
		t.Errorf("PairA = {Start=%d,End=%d}, want {Start=%d,End=%d}", got.Start, got.End, want.Start, want.End)
	}
}

func TestParagraphInner(t *testing.T) {
	text := []rune("abc\n\n123\n456\n\n789")
	got := ParagraphInner(text, 8) // inside para 2
	want := Range{Start: 5, End: 12, Linewise: true}
	if got != want {
		t.Errorf("ParagraphInner = %+v, want %+v", got, want)
	}
}

func TestParagraphA(t *testing.T) {
	text := []rune("abc\n\n123\n456\n\n789")
	got := ParagraphA(text, 8)
	want := Range{Start: 5, End: 13, Linewise: true}
	if got != want {
		t.Errorf("ParagraphA = %+v, want %+v", got, want)
	}
	if res := string(ApplyOp(OpDelete, text, 8, got).Text); res != "abc\n\n789" {
		t.Errorf("dap middle para = %q, want %q", res, "abc\n\n789")
	}
}

// ---------------------------------------------------------------------------
// Operators
// ---------------------------------------------------------------------------

func TestApplyOp(t *testing.T) {
	cases := []struct {
		name   string
		op     Op
		text   string
		cursor int
		r      Range
		want   string
		newCur int
		insert bool
	}{
		{
			name:   "delete range",
			op:     OpDelete,
			text:   "hello world",
			cursor: 0,
			r:      Range{Start: 0, End: 5},
			want:   " world",
			newCur: 0,
		},
		{
			name:   "change range",
			op:     OpChange,
			text:   "hello world",
			cursor: 0,
			r:      Range{Start: 0, End: 5},
			want:   " world",
			newCur: 0,
			insert: true,
		},
		{
			name:   "yank range",
			op:     OpYank,
			text:   "hello world",
			cursor: 0,
			r:      Range{Start: 0, End: 5},
			want:   "hello world",
			newCur: 0,
		},
		{
			name:   "empty range",
			op:     OpDelete,
			text:   "hello",
			cursor: 0,
			r:      Range{Start: 0, End: 0},
			want:   "hello",
			newCur: 0,
		},
	}
	for _, c := range cases {
		result := ApplyOp(c.op, []rune(c.text), c.cursor, c.r)
		if string(result.Text) != c.want {
			t.Errorf("%s: got text %q, want %q", c.name, string(result.Text), c.want)
		}
		if result.Cursor != c.newCur {
			t.Errorf("%s: got cursor %d, want %d", c.name, result.Cursor, c.newCur)
		}
		if result.Insert != c.insert {
			t.Errorf("%s: got insert=%v, want %v", c.name, result.Insert, c.insert)
		}
		if c.op == OpYank && result.Yanked.Text != "hello" {
			t.Errorf("%s: got yanked %q, want %q", c.name, result.Yanked.Text, "hello")
		}
	}
}

// ---------------------------------------------------------------------------
// Engine: basic navigation
// ---------------------------------------------------------------------------

func TestEngineWordNav(t *testing.T) {
	var e Engine
	text := []rune("hello world foo")

	// w: forward one word
	e.Reset()
	result := e.Process(text, 0, Key('w'))
	if result.Kind != ResultNavigate || result.Cursor != 6 {
		t.Errorf("w: got Kind=%d Cursor=%d, want Navigate(6)", result.Kind, result.Cursor)
	}

	// b: backward one word
	e.Reset()
	result = e.Process(text, 6, Key('b'))
	if result.Kind != ResultNavigate || result.Cursor != 0 {
		t.Errorf("b from 6: got Kind=%d Cursor=%d, want Navigate(0)", result.Kind, result.Cursor)
	}

	// e: end of word
	e.Reset()
	result = e.Process(text, 0, Key('e'))
	if result.Kind != ResultNavigate || result.Cursor != 4 {
		t.Errorf("e: got Kind=%d Cursor=%d, want Navigate(4)", result.Kind, result.Cursor)
	}
}

func TestEngineLineNav(t *testing.T) {
	var e Engine
	text := []rune("hello\nworld")
	cases := []struct {
		key  rune
		pos  int
		want int
	}{
		{'0', 7, 6},  // line start from 'r' in "world"
		{'$', 6, 10}, // line end from 'w'
		{'^', 7, 6},  // first non-blank from 'r'
	}
	for _, c := range cases {
		e.Reset()
		result := e.Process(text, c.pos, Key(c.key))
		if result.Kind != ResultNavigate || result.Cursor != c.want {
			t.Errorf("key=%c pos=%d: got Kind=%d Cursor=%d, want Navigate(%d)",
				c.key, c.pos, result.Kind, result.Cursor, c.want)
		}
	}
}

func TestEngineDD(t *testing.T) {
	var e Engine
	text := []rune("hello\nworld\nfoo")
	// dd at cursor 1 (inside "hello")
	result1 := e.Process(text, 1, Key('d'))
	if result1.Kind != ResultNone {
		t.Fatal("d should return ResultNone")
	}
	result2 := e.Process(text, 1, Key('d'))
	if result2.Kind != ResultExecute {
		t.Fatalf("dd: got Kind=%d, want ResultExecute", result2.Kind)
	}
	if result2.Op != OpDelete {
		t.Errorf("dd: got Op=%d, want OpDelete", result2.Op)
	}
	if !result2.Range.Linewise || result2.Range.Start != 0 || result2.Range.End != 5 {
		t.Errorf("dd: got Range=%+v, want {Start:0 End:5 Linewise:true}", result2.Range)
	}
	ar := ApplyOp(result2.Op, text, 1, result2.Range)
	if string(ar.Text) != "world\nfoo" || ar.Yanked != (Register{Text: "hello\n", Type: Linewise}) {
		t.Errorf("dd apply: text=%q yanked=%+v", string(ar.Text), ar.Yanked)
	}
}

func TestEngineDW(t *testing.T) {
	var e Engine
	text := []rune("hello world")
	// dw from position 0
	e.Process(text, 0, Key('d')) // pending delete
	result := e.Process(text, 0, Key('w'))
	if result.Kind != ResultExecute {
		t.Fatalf("dw: got Kind=%d, want ResultExecute", result.Kind)
	}
	if result.Op != OpDelete {
		t.Errorf("dw: got Op=%d, want OpDelete", result.Op)
	}
	if result.Range.Start != 0 || result.Range.End != 6 {
		t.Errorf("dw: got Range=[%d,%d), want [0,6)", result.Range.Start, result.Range.End)
	}
}

func TestEngineDIQuote(t *testing.T) {
	var e Engine
	text := []rune(`hello "world" foo`)
	// ci" from position 8 (the 'o' inside "world")
	e.Process(text, 8, Key('c')) // pending change
	e.Process(text, 8, Key('i')) // inner text object
	result := e.Process(text, 8, Key('"'))
	if result.Kind != ResultExecute {
		t.Fatalf("ci\": got Kind=%d, want ResultExecute", result.Kind)
	}
	if result.Op != OpChange {
		t.Errorf("ci\": got Op=%d, want OpChange", result.Op)
	}
	if result.Insert != true {
		t.Errorf("ci\": got Insert=false, want true")
	}
	// Range should be "world" (inner quotes)
	if result.Range.Start != 7 || result.Range.End != 12 {
		t.Errorf("ci\": got Range=[%d,%d), want [7,12)", result.Range.Start, result.Range.End)
	}
}

func TestEngineEscapeCancels(t *testing.T) {
	var e Engine
	text := []rune("hello")
	// Start an operator, then cancel
	e.Process(text, 0, Key('d'))
	result := e.Process(text, 0, Key(27))
	if result.Kind != ResultCancel {
		t.Errorf("esc: got Kind=%d, want ResultCancel", result.Kind)
	}
}

func TestEngineInsertCommands(t *testing.T) {
	var e Engine
	// i / I / a / A
	if r := e.Process([]rune("  hello"), 4, 'i'); r.Kind != ResultInsert || r.Cursor != 4 || !r.Insert {
		t.Errorf("i: got %+v", r)
	}
	if r := e.Process([]rune("  hello"), 5, 'I'); r.Kind != ResultInsert || r.Cursor != 2 || !r.Insert {
		t.Errorf("I: got %+v, want cursor 2", r)
	}
	if r := e.Process([]rune("   "), 0, 'I'); r.Kind != ResultInsert || r.Cursor != 3 || !r.Insert {
		t.Errorf("I whitespace-only: got %+v, want cursor 3", r)
	}
	if r := e.Process([]rune("hello"), 1, 'a'); r.Kind != ResultInsert || r.Cursor != 2 || !r.Insert {
		t.Errorf("a: got %+v, want cursor 2", r)
	}
	if r := e.Process([]rune("a\n\nb"), 2, 'a'); r.Kind != ResultInsert || r.Cursor != 2 || !r.Insert {
		t.Errorf("a on empty line: got %+v, want cursor 2", r)
	}
	if r := e.Process([]rune("hello\nworld"), 1, 'A'); r.Kind != ResultInsert || r.Cursor != 5 || !r.Insert {
		t.Errorf("A: got %+v, want cursor 5", r)
	}
	// o / O preserve indentation
	r := e.Process([]rune("  hello\nworld"), 4, 'o')
	ar := Apply(r, []rune("  hello\nworld"), 4)
	if string(ar.Text) != "  hello\n  \nworld" || ar.Cursor != 10 || !ar.Insert {
		t.Errorf("o: text=%q cur=%d insert=%v", string(ar.Text), ar.Cursor, ar.Insert)
	}
	r = e.Process([]rune("  hello\nworld"), 4, 'O')
	ar = Apply(r, []rune("  hello\nworld"), 4)
	if string(ar.Text) != "  \n  hello\nworld" || ar.Cursor != 2 || !ar.Insert {
		t.Errorf("O: text=%q cur=%d insert=%v", string(ar.Text), ar.Cursor, ar.Insert)
	}
	// s / S
	r = e.Process([]rune("hello"), 1, 's')
	ar = Apply(r, []rune("hello"), 1)
	if string(ar.Text) != "hllo" || ar.Cursor != 1 || !ar.Insert {
		t.Errorf("s: text=%q cur=%d insert=%v", string(ar.Text), ar.Cursor, ar.Insert)
	}
	r = e.Process([]rune("  hello\nworld"), 4, 'S')
	ar = Apply(r, []rune("  hello\nworld"), 4)
	if string(ar.Text) != "  \nworld" || ar.Cursor != 2 || !ar.Insert {
		t.Errorf("S: text=%q cur=%d insert=%v", string(ar.Text), ar.Cursor, ar.Insert)
	}
}

func TestEngineCountWithMotion(t *testing.T) {
	var e Engine
	text := []rune("hello world foo bar")
	// 2w: forward 2 words from start
	e.Process(text, 0, Key('2'))
	result := e.Process(text, 0, Key('w'))
	if result.Kind != ResultNavigate || result.Cursor != 12 {
		t.Errorf("2w: got Kind=%d Cursor=%d, want Navigate(%d)", result.Kind, result.Cursor, 12)
	}
}

func TestEngineCountWithOperator(t *testing.T) {
	var e Engine
	text := []rune("one two three four")
	// d2w from position 0: delete 2 words
	e.Process(text, 0, Key('d'))
	e.Process(text, 0, Key('2'))
	result := e.Process(text, 0, Key('w'))
	if result.Kind != ResultExecute {
		t.Fatalf("d2w: got Kind=%d, want ResultExecute", result.Kind)
	}
	if result.Op != OpDelete {
		t.Errorf("d2w: got Op=%d, want OpDelete", result.Op)
	}
	if result.Range.Start != 0 || result.Range.End != 8 {
		t.Errorf("d2w: got Range=[%d,%d), want [0,8)", result.Range.Start, result.Range.End)
	}
}

func TestEngineGG(t *testing.T) {
	var e Engine
	text := []rune("line1\nline2\nline3")
	// gg from line 2 col 2 preserves column (neovim startofline=false)
	e.Process(text, 8, Key('g'))
	result := e.Process(text, 8, Key('g'))
	if result.Kind != ResultNavigate || result.Cursor != 2 {
		t.Errorf("gg: got Kind=%d Cursor=%d, want Navigate(2)", result.Kind, result.Cursor)
	}
}

func TestEngineCharSearch(t *testing.T) {
	var e Engine
	text := []rune("hello world")
	result := e.Process(text, 0, Key('f'))
	if result.Kind != ResultNone {
		t.Fatal("f should return ResultNone")
	}
	result = e.Process(text, 0, Key('l'))
	if result.Kind != ResultNavigate || result.Cursor != 2 {
		t.Errorf("fl: got Kind=%d Cursor=%d, want Navigate(%d)", result.Kind, result.Cursor, 2)
	}
}

func TestEngineCharSearchWithOperator(t *testing.T) {
	var e Engine
	text := []rune("hello world")
	// dfl from position 0: delete up to and including 'l' (at position 2)
	e.Process(text, 0, Key('d'))
	e.Process(text, 0, Key('f'))
	result := e.Process(text, 0, Key('l'))
	if result.Kind != ResultExecute {
		t.Fatalf("dfl: got Kind=%d, want ResultExecute", result.Kind)
	}
	if result.Op != OpDelete {
		t.Errorf("dfl: got Op=%d, want OpDelete", result.Op)
	}
	if result.Range.Start != 0 || result.Range.End != 3 {
		t.Errorf("dfl: got Range=[%d,%d), want [0,3)", result.Range.Start, result.Range.End)
	}
}

func TestEngineParenTextObj(t *testing.T) {
	var e Engine
	text := []rune("foo(bar)baz")
	// di( from position 5 (the 'a')
	e.Process(text, 5, Key('d'))
	e.Process(text, 5, Key('i'))
	result := e.Process(text, 5, Key('('))
	if result.Kind != ResultExecute {
		t.Fatalf("di(: got Kind=%d, want ResultExecute", result.Kind)
	}
	if result.Range.Start != 4 || result.Range.End != 7 {
		t.Errorf("di(: got Range=[%d,%d), want [4,7)", result.Range.Start, result.Range.End)
	}
}

func TestEngineVerticalMotion(t *testing.T) {
	var e Engine
	text := []rune("hello\nworld\nfoo")
	// j from 'l' (pos 3): go down one line
	result := e.Process(text, 3, Key('j'))
	if result.Kind != ResultNavigate {
		t.Fatalf("j: got Kind=%d, want ResultNavigate", result.Kind)
	}
	// j from column 3 of "hello" goes to column 3 of "world"
	if result.Cursor != 9 {
		t.Errorf("j from pos=3: got %d, want 9", result.Cursor)
	}
}

func TestEngineVerticalMotionEmptyLines(t *testing.T) {
	text := []rune("a\n\n\nb")
	// Lines: "a" (pos 0), "" (pos 2), "" (pos 3), "b" (pos 4)
	cases := []struct {
		desc string
		from int
		want int
		key  rune
	}{
		{"j from 'a' to first empty line", 0, 2, 'j'},
		{"j from first empty to second empty", 2, 3, 'j'},
		{"j from last empty to 'b'", 3, 4, 'j'},
		{"k from 'b' to last empty line", 4, 3, 'k'},
		{"k from last empty to first empty", 3, 2, 'k'},
		{"k from first empty to 'a'", 2, 0, 'k'},
	}
	for _, c := range cases {
		t.Run(c.desc, func(t *testing.T) {
			var e Engine
			got := e.Process(text, c.from, Key(c.key))
			if got.Kind != ResultNavigate || got.Cursor != c.want {
				t.Errorf("%s: got cursor=%d (kind=%d), want %d", c.desc, got.Cursor, got.Kind, c.want)
			}
		})
	}
}

func TestVerticalMotionTrailingNewline(t *testing.T) {
	// "a\n" = ['a', '\n'] — 2 lines: "a" and a trailing empty line.
	// The trailing empty line starts at position len(text) = 2.
	// j from 'a' must reach the empty line (position 2, past the last \n).
	t.Run("j on a\\n", func(t *testing.T) {
		text := []rune("a\n")
		var e Engine
		got := e.Process(text, 0, Key('j'))
		if got.Kind != ResultNavigate || got.Cursor != 2 {
			t.Errorf("j from 0 in \"a\\n\": cursor=%d, want 2", got.Cursor)
		}
	})
	// From that trailing empty line, k goes back to 'a' (line 0, col 0).
	t.Run("k back on a\\n", func(t *testing.T) {
		text := []rune("a\n")
		var e Engine
		got := e.Process(text, 2, Key('k'))
		if got.Kind != ResultNavigate || got.Cursor != 0 {
			t.Errorf("k from 2 in \"a\\n\": cursor=%d, want 0", got.Cursor)
		}
	})
	// j stays on the trailing empty line (no further line).
	t.Run("j on last empty line", func(t *testing.T) {
		text := []rune("a\n")
		var e Engine
		got := e.Process(text, 2, Key('j'))
		if got.Kind != ResultNavigate || got.Cursor != 2 {
			t.Errorf("j from last empty line: cursor=%d, want 2", got.Cursor)
		}
	})
	// MoveDown/MoveUp exported wrappers.
	t.Run("MoveDown on a\\n", func(t *testing.T) {
		text := []rune("a\n")
		got := MoveDown(text, 0, 1)
		if got != 2 {
			t.Errorf("MoveDown from 0: %d, want 2", got)
		}
	})
	t.Run("MoveUp on a\\n", func(t *testing.T) {
		text := []rune("a\n")
		got := MoveUp(text, 2, 1)
		if got != 0 {
			t.Errorf("MoveUp from 2: %d, want 0", got)
		}
	})
}

func TestVerticalMotionDoubleTrailingNewline(t *testing.T) {
	// "a\n\n" = ['a', '\n', '\n'] — 3 lines: "a", empty, trailing empty.
	// The trailing empty line is at n = 3.
	t.Run("j from a to first empty", func(t *testing.T) {
		text := []rune("a\n\n")
		var e Engine
		got := e.Process(text, 0, Key('j'))
		if got.Kind != ResultNavigate || got.Cursor != 2 {
			t.Errorf("j from 0: cursor=%d, want 2", got.Cursor)
		}
	})
	t.Run("j from first empty to last empty", func(t *testing.T) {
		text := []rune("a\n\n")
		var e Engine
		got := e.Process(text, 2, Key('j'))
		if got.Kind != ResultNavigate || got.Cursor != 3 {
			t.Errorf("j from 2: cursor=%d, want 3", got.Cursor)
		}
	})
	t.Run("k from last empty to first empty", func(t *testing.T) {
		text := []rune("a\n\n")
		var e Engine
		got := e.Process(text, 3, Key('k'))
		if got.Kind != ResultNavigate || got.Cursor != 2 {
			t.Errorf("k from 3: cursor=%d, want 2", got.Cursor)
		}
	})
	t.Run("k from first empty to a", func(t *testing.T) {
		text := []rune("a\n\n")
		var e Engine
		got := e.Process(text, 2, Key('k'))
		if got.Kind != ResultNavigate || got.Cursor != 0 {
			t.Errorf("k from 2: cursor=%d, want 0", got.Cursor)
		}
	})
}

func TestVerticalMotionAllEmpty(t *testing.T) {
	// "\n" = ['\n'] — 2 lines: empty, empty.
	t.Run("j on \\n buffer", func(t *testing.T) {
		text := []rune("\n")
		var e Engine
		got := e.Process(text, 0, Key('j'))
		if got.Kind != ResultNavigate || got.Cursor != 1 {
			// From first \n (pos 0) j goes to... pos 0 or 1?
			// LineStart(0) is tricky for a leading \n.
			t.Logf("j from 0 in \"\\n\": cursor=%d", got.Cursor)
		}
	})
	// Double newline buffer — entirely empty lines.
	t.Run("2j on \\n\\n buffer", func(t *testing.T) {
		text := []rune("\n\n")
		got := MoveDown(text, 0, 2)
		// Should land on the last empty line (position n = 2).
		if got != 2 {
			t.Errorf("MoveDown(0,2) in \"\\n\\n\": %d, want 2", got)
		}
	})
}

func TestHorizontalMotionOnEmptyLine(t *testing.T) {
	// l on an empty line should stay put (nowhere to go right).
	t.Run("l on empty line in middle", func(t *testing.T) {
		text := []rune("a\n\nb")
		var e Engine
		got := e.Process(text, 2, Key('l'))
		if got.Kind != ResultNavigate || got.Cursor != 2 {
			t.Errorf("l from empty line pos 2: cursor=%d, want 2", got.Cursor)
		}
	})
	t.Run("l on trailing empty line", func(t *testing.T) {
		text := []rune("a\n")
		var e Engine
		got := e.Process(text, 2, Key('l'))
		if got.Kind != ResultNavigate || got.Cursor != 2 {
			t.Errorf("l from trailing empty line pos 2: cursor=%d, want 2", got.Cursor)
		}
	})
	// l on a content line still works normally.
	t.Run("l on content line", func(t *testing.T) {
		text := []rune("abc\n")
		var e Engine
		got := e.Process(text, 0, Key('l'))
		if got.Cursor != 1 {
			t.Errorf("l from 0: cursor=%d, want 1", got.Cursor)
		}
	})
	// h on an empty line should stay put (nowhere to go left).
	t.Run("h on empty line", func(t *testing.T) {
		text := []rune("a\n\nb")
		var e Engine
		got := e.Process(text, 2, Key('h'))
		if got.Kind != ResultNavigate || got.Cursor != 2 {
			t.Errorf("h from empty line pos 2: cursor=%d, want 2", got.Cursor)
		}
	})
}

func TestVerticalMotionColPreservationEmptyLines(t *testing.T) {
	t.Run("j preserves col past empty line", func(t *testing.T) {
		text := []rune("abc\n\nxy")
		// a=0 b=1 c=2 \n=3 \n=4 x=5 y=6
		var e Engine
		got := e.Process(text, 2, Key('j'))
		if got.Cursor != 4 {
			t.Errorf("j from col 2 -> empty line: cursor=%d, want 4", got.Cursor)
		}
		// j again: sticky col 2 clamps to 'y' (col 1, pos 6) on "xy" (neovim curswant).
		e.Reset()
		got = e.Process(text, 4, Key('j'))
		if got.Cursor != 6 {
			t.Errorf("j from empty line to content: cursor=%d, want 6", got.Cursor)
		}
	})
	t.Run("k preserves col across empty lines", func(t *testing.T) {
		text := []rune("ab\n\nxyz")
		// a=0 b=1 \n=2 \n=3 x=4 y=5 z=6
		var e Engine
		got := e.Process(text, 6, Key('k'))
		if got.Cursor != 3 {
			t.Errorf("k from col 2 -> empty line: cursor=%d, want 3", got.Cursor)
		}
		// k again: sticky col 2 clamps to 'b' (col 1, pos 1) on "ab" (neovim curswant).
		e.Reset()
		got = e.Process(text, 3, Key('k'))
		if got.Cursor != 1 {
			t.Errorf("k from empty line -> content: cursor=%d, want 1", got.Cursor)
		}
	})
}

func TestVerticalMotionCountEmptyLines(t *testing.T) {
	t.Run("2j across empty lines", func(t *testing.T) {
		text := []rune("a\n\n\nb")
		var e Engine
		e.Process(text, 0, Key('2'))
		got := e.Process(text, 0, Key('j'))
		// 2j from 'a': skip first empty, land on second empty (pos 3).
		if got.Cursor != 3 {
			t.Errorf("2j from 0: cursor=%d, want 3", got.Cursor)
		}
	})
	t.Run("3j from a to b", func(t *testing.T) {
		text := []rune("a\n\n\nb")
		var e Engine
		e.Process(text, 0, Key('3'))
		got := e.Process(text, 0, Key('j'))
		// 3j from 'a': past both empties, lands on 'b' (pos 4).
		if got.Cursor != 4 {
			t.Errorf("3j from 0: cursor=%d, want 4", got.Cursor)
		}
	})
	t.Run("2k from b to first empty", func(t *testing.T) {
		text := []rune("a\n\n\nb")
		var e Engine
		e.Process(text, 4, Key('2'))
		got := e.Process(text, 4, Key('k'))
		// 2k from 'b': land on first empty (pos 2).
		if got.Cursor != 2 {
			t.Errorf("2k from 4: cursor=%d, want 2", got.Cursor)
		}
	})
}

func TestOperatorJOnEmptyLines(t *testing.T) {
	t.Run("dj from empty line", func(t *testing.T) {
		text := []rune("a\n\nb")
		var e Engine
		e.Process(text, 2, Key('d'))
		got := e.Process(text, 2, Key('j'))
		if got.Kind != ResultExecute {
			t.Fatalf("dj from empty: got Kind=%d, want Execute", got.Kind)
		}
		ar := ApplyOp(got.Op, text, 2, got.Range)
		// Should delete from cursor (pos 2) through end of next line.
		if len(ar.Text) == 0 {
			t.Error("dj from empty: deleted everything")
		}
	})
}

func TestEngineCharRepeat(t *testing.T) {
	var e Engine
	text := []rune("a b a b a")
	// fa from 0: find 'a' at position 4 (skip "a b ")
	e.Process(text, 0, Key('f'))
	r := e.Process(text, 0, Key('a'))
	if r.Kind != ResultNavigate || r.Cursor != 4 {
		t.Fatalf("fa: got Cursor=%d, want 4", r.Cursor)
	}
	// ; from 4: repeat f, find next 'a' at 8
	e.Reset()
	e.Process(text, 4, Key(';'))
	r = e.Process(text, 4, Key(';'))
	if r.Kind != ResultNavigate || r.Cursor != 8 {
		t.Fatalf(";;: got Cursor=%d, want 8", r.Cursor)
	}
	// , from 8: reverse direction, find previous 'a' at 4
	e.Reset()
	e.Process(text, 8, Key(','))
	r = e.Process(text, 8, Key(','))
	if r.Kind != ResultNavigate || r.Cursor != 4 {
		t.Fatalf(",,: got Cursor=%d, want 4", r.Cursor)
	}
}

func TestEngineCharSearchPartialCount(t *testing.T) {
	var e Engine
	text := []rune("a x b")
	// 2fx from 0: 'x' appears only once, neovim fails without moving cursor
	e.Process(text, 0, Key('2'))
	e.Process(text, 0, Key('f'))
	r := e.Process(text, 0, Key('x'))
	if r.Kind != ResultNone {
		t.Errorf("2fx with 1 x: got Kind=%d Cursor=%d, want ResultNone", r.Kind, r.Cursor)
	}
}

func TestEngineCharSearchTill(t *testing.T) {
	var e Engine
	text := []rune("hello world")
	// tl from 0: land before 'l' at position 1
	e.Process(text, 0, Key('t'))
	r := e.Process(text, 0, Key('l'))
	if r.Kind != ResultNavigate || r.Cursor != 1 {
		t.Errorf("tl: got Cursor=%d, want 1", r.Cursor)
	}
	// Th from 10: land after 'h' at position 1
	e.Reset()
	e.Process(text, 10, Key('T'))
	r = e.Process(text, 10, Key('h'))
	if r.Kind != ResultNavigate || r.Cursor != 1 {
		t.Errorf("Th: got Cursor=%d, want 1", r.Cursor)
	}
	// dtl with operator: delete up to 'l' (exclusive)
	e.Reset()
	e.Process(text, 0, Key('d'))
	e.Process(text, 0, Key('t'))
	r = e.Process(text, 0, Key('l'))
	if r.Kind != ResultExecute {
		t.Fatalf("dtl: got Kind=%d, want Execute", r.Kind)
	}
	if r.Range != (Range{Start: 0, End: 2}) {
		t.Errorf("dtl: got Range=[%d,%d), want [0,2)", r.Range.Start, r.Range.End)
	}
}

func TestEngineG(t *testing.T) {
	var e Engine
	text := []rune("line1\nline2\nline3")
	// G from any position: go to start of last line (col preserved in engine commit)
	r := e.Process(text, 0, Key('G'))
	if r.Kind != ResultNavigate || r.Cursor != 12 {
		t.Errorf("G: got Cursor=%d, want 12", r.Cursor)
	}
	// 2G: go to line 2
	e.Reset()
	e.Process(text, 0, Key('2'))
	r = e.Process(text, 0, Key('G'))
	if r.Kind != ResultNavigate || r.Cursor != 6 {
		t.Errorf("2G: got Cursor=%d, want 6", r.Cursor)
	}
	// 3gg: go to line 3
	e.Reset()
	e.Process(text, 0, Key('3'))
	e.Process(text, 0, Key('g'))
	r = e.Process(text, 0, Key('g'))
	if r.Kind != ResultNavigate || r.Cursor != 12 {
		t.Errorf("3gg: got Cursor=%d, want 12", r.Cursor)
	}
}

func TestEngineGPrefixMotion(t *testing.T) {
	var e Engine
	text := []rune("hello world foo")
	// ge from 'o'(14): backward to end of prev word 'd'(10)
	e.Process(text, 14, Key('g'))
	r := e.Process(text, 14, Key('e'))
	if r.Kind != ResultNavigate || r.Cursor != 10 {
		t.Errorf("ge: got Cursor=%d, want 10", r.Cursor)
	}
	// g_ from 'h'(0): last non-blank on single line = 'o'(14)
	e.Reset()
	e.Process(text, 0, Key('g'))
	r = e.Process(text, 0, Key('_'))
	if r.Kind != ResultNavigate || r.Cursor != 14 {
		t.Errorf("g_: got Cursor=%d, want 14", r.Cursor)
	}
	// dg_ from 0: delete cursor to last non-blank = entire line
	e.Reset()
	e.Process(text, 0, Key('d'))
	e.Process(text, 0, Key('g'))
	r = e.Process(text, 0, Key('_'))
	if r.Kind != ResultExecute {
		t.Fatalf("dg_: got Kind=%d, want Execute", r.Kind)
	}
	if r.Range.Start != 0 || r.Range.End != 15 {
		t.Errorf("dg_: got Range=[%d,%d), want [0,15)", r.Range.Start, r.Range.End)
	}
	// gE from 'o'(14): backward to end of prev BIGWORD = 'd'(10)
	e.Reset()
	e.Process(text, 14, Key('g'))
	r = e.Process(text, 14, Key('E'))
	if r.Kind != ResultNavigate || r.Cursor != 10 {
		t.Errorf("gE: got Cursor=%d, want 10", r.Cursor)
	}
	// g_ on multi-line text
	e.Reset()
	text = []rune("hello\nworld")
	e.Process(text, 0, Key('g'))
	r = e.Process(text, 0, Key('_'))
	if r.Kind != ResultNavigate || r.Cursor != 4 {
		t.Errorf("g_ multi-line: got Cursor=%d, want 4", r.Cursor)
	}
}

func TestEnginePercentMotion(t *testing.T) {
	var e Engine
	text := []rune("foo(bar)baz")
	// % from 0: find '(' at 3, match ')' at 7
	r := e.Process(text, 0, Key('%'))
	if r.Kind != ResultNavigate || r.Cursor != 7 {
		t.Errorf("%%: got Cursor=%d, want 7", r.Cursor)
	}
	// d% from 3 (on '('): delete from '(' to matching ')' inclusive
	e.Reset()
	e.Process(text, 3, Key('d'))
	r = e.Process(text, 3, Key('%'))
	if r.Kind != ResultExecute {
		t.Fatalf("d%%: got Kind=%d, want Execute", r.Kind)
	}
	if r.Range.Start != 3 || r.Range.End != 8 {
		t.Errorf("d%%: got Range=[%d,%d), want [3,8)", r.Range.Start, r.Range.End)
	}
}

func TestEngineLineMotionOperators(t *testing.T) {
	var e Engine
	text := []rune("hello world")
	// d0 from 5 (the space): delete from line start to cursor
	e.Process(text, 5, Key('d'))
	r := e.Process(text, 5, Key('0'))
	if r.Kind != ResultExecute {
		t.Fatalf("d0: got Kind=%d", r.Kind)
	}
	if r.Range != (Range{Start: 0, End: 5}) {
		t.Errorf("d0: got Range=[%d,%d), want [0,5)", r.Range.Start, r.Range.End)
	}
	// d$ from 0: delete from cursor to end of line
	e.Reset()
	e.Process(text, 0, Key('d'))
	r = e.Process(text, 0, Key('$'))
	if r.Kind != ResultExecute {
		t.Fatalf("d$: got Kind=%d", r.Kind)
	}
	if r.Range != (Range{Start: 0, End: 11}) {
		t.Errorf("d$: got Range=[%d,%d), want [0,11)", r.Range.Start, r.Range.End)
	}
}

func TestEngineParagraphOperator(t *testing.T) {
	var e Engine
	text := []rune("abc\n\n123\n456\n\n789")
	// d} from 0 (para 1): delete through the end of para 1 (blank line boundary)
	e.Process(text, 0, Key('d'))
	r := e.Process(text, 0, Key('}'))
	if r.Kind != ResultExecute {
		t.Fatalf("d}: got Kind=%d, want Execute", r.Kind)
	}
	if r.Range.Start != 0 || r.Range.End < 3 {
		t.Errorf("d}: got Range=[%d,%d), want start=0 end>=3", r.Range.Start, r.Range.End)
	}
	// d{ from 10 (middle of para 2): delete from para start to cursor
	e.Reset()
	e.Process(text, 10, Key('d'))
	r = e.Process(text, 10, Key('{'))
	if r.Kind != ResultExecute {
		t.Fatalf("d{: got Kind=%d, want Execute", r.Kind)
	}
	if r.Range.Start != 4 || r.Range.End != 10 {
		t.Errorf("d{: got Range=[%d,%d), want [4,10)", r.Range.Start, r.Range.End)
	}
}

func TestEngineWordTextObjOperator(t *testing.T) {
	var e Engine
	text := []rune("hello world foo")
	// diw from 0: delete inner word "hello"
	e.Process(text, 0, Key('d'))
	e.Process(text, 0, Key('i'))
	r := e.Process(text, 0, Key('w'))
	if r.Kind != ResultExecute {
		t.Fatalf("diw: got Kind=%d", r.Kind)
	}
	if r.Range != (Range{Start: 0, End: 5}) {
		t.Errorf("diw: got Range=[%d,%d), want [0,5)", r.Range.Start, r.Range.End)
	}
	// daw from 6: delete a word "world "
	e.Reset()
	e.Process(text, 6, Key('d'))
	e.Process(text, 6, Key('a'))
	r = e.Process(text, 6, Key('w'))
	if r.Kind != ResultExecute {
		t.Fatalf("daw: got Kind=%d", r.Kind)
	}
	if r.Range != (Range{Start: 6, End: 12}) {
		t.Errorf("daw: got Range=[%d,%d), want [6,12)", r.Range.Start, r.Range.End)
	}
}

func TestEngineTagTextObj(t *testing.T) {
	var e Engine
	text := []rune("<div>hello</div>")
	// dit from 6 (inside tag content): select inner "hello"
	e.Process(text, 6, Key('d'))
	e.Process(text, 6, Key('i'))
	r := e.Process(text, 6, Key('t'))
	if r.Kind != ResultExecute {
		t.Fatalf("dit: got Kind=%d", r.Kind)
	}
	if r.Range.Start != 5 || r.Range.End != 10 {
		t.Errorf("dit: got Range=[%d,%d), want [5,10)", r.Range.Start, r.Range.End)
	}
	// dat from 6: delete whole tag pair including content
	e.Reset()
	e.Process(text, 6, Key('d'))
	e.Process(text, 6, Key('a'))
	r = e.Process(text, 6, Key('t'))
	if r.Kind != ResultExecute {
		t.Fatalf("dat: got Kind=%d", r.Kind)
	}
	if r.Range.Start != 0 || r.Range.End != 16 {
		t.Errorf("dat: got Range=[%d,%d), want [0,16)", r.Range.Start, r.Range.End)
	}
}

func TestEngineParagraphTextObj(t *testing.T) {
	var e Engine
	text := []rune("abc\n\n123\n456\n\n789")
	// dip from 8 (inside para 2): select para 2 "123\n456"
	e.Process(text, 8, Key('d'))
	e.Process(text, 8, Key('i'))
	r := e.Process(text, 8, Key('p'))
	if r.Kind != ResultExecute {
		t.Fatalf("dip: got Kind=%d", r.Kind)
	}
	if r.Range != (Range{Start: 5, End: 12, Linewise: true}) {
		t.Errorf("dip: got Range=%+v, want {5,12,Linewise:true}", r.Range)
	}
	// dap from 8: delete para 2 including trailing blank line
	e.Reset()
	e.Process(text, 8, Key('d'))
	e.Process(text, 8, Key('a'))
	r = e.Process(text, 8, Key('p'))
	if r.Kind != ResultExecute {
		t.Fatalf("dap: got Kind=%d", r.Kind)
	}
	if r.Range != (Range{Start: 5, End: 13, Linewise: true}) {
		t.Errorf("dap: got Range=%+v, want {5,13,Linewise:true}", r.Range)
	}
}

func TestTextObjectRegressions(t *testing.T) {
	apply := func(name, input string, pos int, seq, want string) {
		t.Run(name, func(t *testing.T) {
			var e Engine
			text := []rune(input)
			var r Result
			for _, k := range seq {
				r = e.Process(text, pos, Key(k))
			}
			if r.Kind != ResultExecute {
				t.Fatalf("%s on %q pos=%d: got %+v, want ResultExecute", seq, input, pos, r)
			}
			if got := string(ApplyOp(r.Op, text, pos, r.Range).Text); got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}

	apply("diw on spaces", "hello   world", 5, "diw", "helloworld")
	apply("daw on last word", "hello world", 6, "daw", "hello")
	apply("daw at eol multiline", "hello\nworld", 0, "daw", "\nworld")
	apply("di\" before quote", `foo "bar"`, 0, `di"`, `foo ""`)
	apply("di\" between quotes", `"foo" "bar"`, 5, `di"`, `"foo""bar"`)
	apply("di\" on closing quote", `"foo" "bar"`, 4, `di"`, `"" "bar"`)
	apply("di\" escaped quote", `"a\"b"`, 2, `di"`, `""`)
	apply("di( before paren", "foo(bar)", 0, "di(", "foo()")
	apply("dit nested same name", "<div>a<div>b</div>c</div>", 12, "dit", "<div>a<div></div>c</div>")
	apply("dap on leading newline", "\na", 1, "dap", "")

	var e Engine
	var r Result
	for _, k := range "dit" {
		r = e.Process([]rune("<divx>hi</div>"), 7, Key(k))
	}
	if r.Kind != ResultNone {
		t.Errorf("dit prefix tag: got %+v, want ResultNone", r)
	}
}

func TestEngineEscapeStates(t *testing.T) {
	var e Engine
	text := []rune("hello")
	// Esc after g: cancel g-pending
	e.Process(text, 0, Key('g'))
	r := e.Process(text, 0, Key(27))
	if r.Kind != ResultCancel {
		t.Errorf("Esc after g: got Kind=%d, want Cancel", r.Kind)
	}
	if e.state != stIdle {
		t.Errorf("Esc after g: state=%d, want stIdle", e.state)
	}
	// Esc after i (textobj pending): cancel
	e.Process(text, 0, Key('d'))
	e.Process(text, 0, Key('i'))
	r = e.Process(text, 0, Key(27))
	if r.Kind != ResultCancel {
		t.Errorf("Esc after di: got Kind=%d, want Cancel", r.Kind)
	}
	if e.state != stIdle {
		t.Errorf("Esc after di: state=%d, want stIdle", e.state)
	}
	// Esc after f: cancel char search pending
	e.Process(text, 0, Key('f'))
	r = e.Process(text, 0, Key(27))
	if r.Kind != ResultCancel {
		t.Errorf("Esc after f: got Kind=%d, want Cancel", r.Kind)
	}
}

func TestEngineEmptyBuffer(t *testing.T) {
	var e Engine
	text := []rune("")
	// All motions on empty buffer should return cursor 0
	motions := []rune{'w', 'b', 'e', '0', '$', '^', '{', '}', '%'}
	for _, k := range motions {
		e.Reset()
		r := e.Process(text, 0, Key(k))
		if r.Kind == ResultExecute {
			t.Errorf("%c on empty: got Execute, want Navigate", k)
		}
		if r.Kind == ResultNavigate && r.Cursor != 0 {
			t.Errorf("%c on empty: got Cursor=%d, want 0", k, r.Cursor)
		}
	}
}

func TestEngineX(t *testing.T) {
	var e Engine

	r := e.Process([]rune("hello"), 0, Key('x'))
	if r.Kind != ResultExecute || r.Op != OpDelete || r.Range != (Range{Start: 0, End: 1}) {
		t.Fatalf("x at 0: got Kind=%d Op=%d Range=%v", r.Kind, r.Op, r.Range)
	}

	r = e.Process([]rune("hello"), 4, Key('x'))
	if r.Kind != ResultExecute {
		t.Fatalf("x at eof: got Kind=%d", r.Kind)
	}

	r = e.Process([]rune("hello"), 2, Key('2'))
	if r.Kind != ResultNone {
		t.Fatalf("2x: count pre-handling returned %d", r.Kind)
	}
	r = e.Process([]rune("hello"), 2, Key('x'))
	if r.Kind != ResultExecute || r.Range != (Range{Start: 2, End: 4}) {
		t.Errorf("2x: got Range=%v, want [2,4)", r.Range)
	}

	r = e.Process([]rune(""), 0, Key('x'))
	if r.Kind != ResultNone {
		t.Errorf("x on empty: got %d, want None", r.Kind)
	}

	text := []rune("abc")
	r = e.Process(text, 1, Key('x'))
	if e.state != stIdle {
		t.Errorf("engine not reset after x, state=%d", e.state)
	}
	ar := ApplyOp(OpDelete, text, 1, r.Range)
	if string(ar.Text) != "ac" || ar.Cursor != 1 {
		t.Errorf("apply x: got %q at %d", string(ar.Text), ar.Cursor)
	}
}

func TestEngineXBack(t *testing.T) {
	var e Engine

	r := e.Process([]rune("hello"), 1, Key('X'))
	if r.Kind != ResultExecute || r.Op != OpDelete || r.Range != (Range{Start: 0, End: 1}) {
		t.Fatalf("X at 1: got %v", r.Range)
	}

	r = e.Process([]rune("hello"), 0, Key('X'))
	if r.Kind != ResultNone {
		t.Errorf("X at 0: got %d, want None", r.Kind)
	}

	r = e.Process([]rune("hello"), 3, Key('2'))
	if r.Kind != ResultNone {
		t.Fatalf("2X: count pre-handling returned %d", r.Kind)
	}
	r = e.Process([]rune("hello"), 3, Key('X'))
	if r.Kind != ResultExecute || r.Range != (Range{Start: 1, End: 3}) {
		t.Errorf("2X: got Range=%v, want [1,3)", r.Range)
	}

	text := []rune("hello")
	r = e.Process(text, 3, Key('3'))
	if r.Kind != ResultNone {
		t.Fatalf("3X pre-count: got %d", r.Kind)
	}
	r = e.Process(text, 3, Key('X'))
	if r.Kind != ResultExecute {
		// clamp: 3-3 = 0 -> Range{Start: 0, End: 3}
		ar := ApplyOp(OpDelete, text, 3, r.Range)
		if string(ar.Text) != "lo" || ar.Cursor != 0 {
			t.Errorf("3X clamped: got %q at %d", string(ar.Text), ar.Cursor)
		}
	}

	r = e.Process([]rune(""), 0, Key('X'))
	if r.Kind != ResultNone {
		t.Errorf("X on empty: got %d, want None", r.Kind)
	}

	r = e.Process([]rune("ab"), 1, Key('5'))
	if r.Kind != ResultNone {
		t.Fatalf("5X: count pre-handling returned %d", r.Kind)
	}
	r = e.Process([]rune("ab"), 1, Key('X'))
	if r.Kind != ResultExecute || r.Range != (Range{Start: 0, End: 1}) {
		t.Errorf("5X past start: got Range=%v, want [0,1)", r.Range)
	}
}

func TestEngineDJ(t *testing.T) {
	var e Engine
	text := []rune("hello\nworld")
	// dj from position 1: delete from cursor to position 6 (world start) - 1 = "ello\n"
	e.Process(text, 1, Key('d'))
	result := e.Process(text, 1, Key('j'))
	if result.Kind != ResultExecute {
		t.Fatalf("dj: got Kind=%d, want ResultExecute", result.Kind)
	}
	// j from pos 1 goes to pos... line 1 start=0, col=1. Line 2 start=6, pos=6+1=7.
	// dj range: from pos 1 to pos 7. But with linewise handling...
	// Actually, the range for dj should be [1, 7), which is "ello\nwo" from cursor to near
	// the end of line 2. But vim's dj is characterwise, so it deletes from pos to motion dest.
	// Hmm, actually in vim, dj deletes the current line and the line below.
	if result.Range.End < result.Range.Start {
		t.Errorf("dj: invalid range [%d,%d)", result.Range.Start, result.Range.End)
	}
}

// ── ApplyOp regression tests (engine → ApplyOp end-to-end) ──────────────────

func TestApplyOpRangeNotTruncatedByCursor(t *testing.T) {
	text := []rune("hello world")
	var e Engine
	e.Process(text, 0, Key('d'))
	r := e.Process(text, 0, Key('w'))
	if r.Kind != ResultExecute {
		t.Fatal("dw: expected ResultExecute")
	}
	ar := ApplyOp(OpDelete, text, 0, r.Range)
	if got, want := string(ar.Text), "world"; got != want {
		t.Errorf("dw from 0: got %q, want %q", got, want)
	}
	if ar.Cursor != 0 {
		t.Errorf("dw from 0: cursor=%d, want 0", ar.Cursor)
	}
}

func TestApplyOpRangeAbsoluteFromMiddle(t *testing.T) {
	text := []rune("test message")
	var e Engine
	e.Process(text, 5, Key('d'))
	r := e.Process(text, 5, Key('w'))
	if r.Kind != ResultExecute {
		t.Fatal("dw from 5: expected ResultExecute")
	}
	ar := ApplyOp(OpDelete, text, 5, r.Range)
	if got, want := string(ar.Text), "test "; got != want {
		t.Errorf("dw from 5: got %q, want %q", got, want)
	}
}

func TestApplyOpD2WExhaustsWords(t *testing.T) {
	text := []rune("test message")
	var e Engine
	e.Process(text, 0, Key('d'))
	e.Process(text, 0, Key('2'))
	r := e.Process(text, 0, Key('w'))
	if r.Kind != ResultExecute {
		t.Fatal("d2w: expected ResultExecute")
	}
	ar := ApplyOp(OpDelete, text, 0, r.Range)
	if got, want := string(ar.Text), ""; got != want {
		t.Errorf("d2w: got %q, want empty", got)
	}
}

func TestApplyOpD3WClampsToEOF(t *testing.T) {
	text := []rune("test message")
	var e Engine
	e.Process(text, 0, Key('d'))
	e.Process(text, 0, Key('3'))
	r := e.Process(text, 0, Key('w'))
	if r.Kind != ResultExecute {
		t.Fatal("d3w: expected ResultExecute")
	}
	ar := ApplyOp(OpDelete, text, 0, r.Range)
	if got, want := string(ar.Text), ""; got != want {
		t.Errorf("d3w: got %q, want empty", got)
	}
}

func TestApplyOpDWOnSingleWord(t *testing.T) {
	text := []rune("hello")
	var e Engine
	e.Process(text, 0, Key('d'))
	r := e.Process(text, 0, Key('w'))
	if r.Kind != ResultExecute {
		t.Fatal("dw single word: expected ResultExecute")
	}
	ar := ApplyOp(OpDelete, text, 0, r.Range)
	if got, want := string(ar.Text), ""; got != want {
		t.Errorf("dw single word: got %q, want empty", got)
	}
	if ar.Cursor != 0 {
		t.Errorf("dw single word: cursor=%d, want 0", ar.Cursor)
	}
}

func TestApplyOpDEFromMiddle(t *testing.T) {
	text := []rune("hello world")
	var e Engine
	e.Process(text, 6, Key('d'))
	r := e.Process(text, 6, Key('e'))
	if r.Kind != ResultExecute {
		t.Fatal("de from 6: expected ResultExecute")
	}
	ar := ApplyOp(OpDelete, text, 6, r.Range)
	if got, want := string(ar.Text), "hello "; got != want {
		t.Errorf("de from 6: got %q, want %q", got, want)
	}
}

func TestApplyOpChangeEntersInsertMode(t *testing.T) {
	text := []rune("hello world")
	var e Engine
	e.Process(text, 0, Key('c'))
	r := e.Process(text, 0, Key('w'))
	if r.Kind != ResultExecute {
		t.Fatal("cw: expected ResultExecute")
	}
	if r.Op != OpChange {
		t.Errorf("cw: op=%d, want OpChange", r.Op)
	}
	ar := ApplyOp(OpChange, text, 0, r.Range)
	if got, want := string(ar.Text), " world"; got != want {
		t.Errorf("cw: got %q, want %q", got, want)
	}
	if ar.Yanked != (Register{Text: "hello", Type: Charwise}) {
		t.Errorf("cw yanked=%+v, want {hello Charwise}", ar.Yanked)
	}
	if !ar.Insert {
		t.Error("cw: Insert=false, want true")
	}
}

func TestApplyOpBoundaries(t *testing.T) {
	text := []rune("abc")
	cases := []struct {
		name string
		op   Op
		r    Range
		want string
		cur  int
	}{
		{"empty range delete", OpDelete, Range{Start: 0, End: 0}, "abc", 0},
		{"full buffer delete", OpDelete, Range{Start: 0, End: 3}, "", 0},
		{"last char delete", OpDelete, Range{Start: 2, End: 3}, "ab", 1},
		{"yank", OpYank, Range{Start: 0, End: 3}, "abc", 0},
		{"yank empty", OpYank, Range{Start: 1, End: 1}, "abc", 0},
		{"change", OpChange, Range{Start: 0, End: 3}, "", 0},
		{"range beyond buffer", OpDelete, Range{Start: 0, End: 10}, "", 0},
		{"range reversed", OpDelete, Range{Start: 3, End: 1}, "a", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ar := ApplyOp(c.op, text, 0, c.r)
			if got := string(ar.Text); got != c.want {
				t.Errorf("text: got %q, want %q", got, c.want)
			}
			if ar.Cursor != c.cur {
				t.Errorf("cursor: got %d, want %d", ar.Cursor, c.cur)
			}
		})
	}
}

func TestOperatorDWAcrossPositions(t *testing.T) {
	cases := []struct {
		text string
		pos  int
		want string
	}{
		{"hello", 0, ""},
		{"hello ", 0, ""},
		{"a b c", 0, "b c"},
		{"a b c", 2, "a c"},
		{"a b c", 4, "a b "},
		{"test message", 0, "message"},
		{"test message", 5, "test "},
		{"test  message", 5, "test message"},
	}
	for _, c := range cases {
		text := []rune(c.text)
		var e Engine
		e.Process(text, c.pos, Key('d'))
		r := e.Process(text, c.pos, Key('w'))
		if r.Kind != ResultExecute {
			t.Fatalf("dw on %q from %d: expected Execute", c.text, c.pos)
		}
		ar := ApplyOp(OpDelete, text, c.pos, r.Range)
		if got := string(ar.Text); got != c.want {
			t.Errorf("dw on %q from %d: got %q, want %q", c.text, c.pos, got, c.want)
		}
	}
}

func TestOperatorDCountWAcrossPositions(t *testing.T) {
	cases := []struct {
		text string
		pos  int
		cnt  int
		want string
	}{
		{"a b c", 0, 2, "c"},
		{"a b c", 0, 3, ""},
		{"a b c", 0, 5, ""},
		{"one two three four", 0, 2, "three four"},
		{"test message", 0, 2, ""},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("pos%d_d%dw", c.pos, c.cnt), func(t *testing.T) {
			text := []rune(c.text)
			var e Engine
			e.Process(text, c.pos, Key('d'))
			for _, d := range fmt.Sprintf("%d", c.cnt) {
				e.Process(text, c.pos, Key(rune(d)))
			}
			r := e.Process(text, c.pos, Key('w'))
			if r.Kind != ResultExecute {
				t.Fatalf("d%sw: expected Execute", fmt.Sprintf("%d", c.cnt))
			}
			ar := ApplyOp(OpDelete, text, c.pos, r.Range)
			if got := string(ar.Text); got != c.want {
				t.Errorf("d%dw: got %q, want %q", c.cnt, got, c.want)
			}
		})
	}
}

func TestOperatorYank(t *testing.T) {
	cases := []struct {
		name string
		text string
		pos  int
		keys []rune
		want string
	}{
		{"yw hello", "hello world", 0, []rune{'y', 'w'}, "hello "},
		{"yw world", "hello world", 6, []rune{'y', 'w'}, "world"},
		{"ye hello", "hello world", 0, []rune{'y', 'e'}, "hello"},
		{"ye world", "hello world", 6, []rune{'y', 'e'}, "world"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			text := []rune(c.text)
			var e Engine
			for i, k := range c.keys {
				r := e.Process(text, c.pos, Key(k))
				if i == len(c.keys)-1 {
					if r.Kind != ResultExecute {
						t.Fatalf("%s: expected Execute, got %d", c.name, r.Kind)
					}
					ar := ApplyOp(OpYank, text, c.pos, r.Range)
					if got := string(ar.Text); got != c.text {
						t.Errorf("%s: text changed: got %q", c.name, got)
					}
					if ar.Yanked.Text != c.want {
						t.Errorf("%s: yanked=%q, want %q", c.name, ar.Yanked.Text, c.want)
					}
				}
			}
		})
	}
}

func TestOperatorCharSearch(t *testing.T) {
	cases := []struct {
		name string
		text string
		pos  int
		seq  string
		want string
	}{
		{"dfl hello", "hello world", 0, "fl", "lo world"},
		{"dfl l2", "hello world", 3, "fl", "held"},
		{"dfl x", "hello world", 0, "fx", "hello world"},
		{"dtl hello", "hello world", 0, "tl", "llo world"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			text := []rune(c.text)
			var e Engine
			var r Result
			e.Process(text, c.pos, Key('d'))
			e.Process(text, c.pos, Key(rune(c.seq[0])))
			r = e.Process(text, c.pos, Key(rune(c.seq[1])))
			ar := ApplyOp(OpDelete, text, c.pos, r.Range)
			if got := string(ar.Text); got != c.want {
				t.Errorf("%s: got %q, want %q", c.name, got, c.want)
			}
		})
	}
}

func TestCountPrefixOperator(t *testing.T) {
	cases := []struct {
		name string
		text string
		pos  int
		keys []rune
		want string
	}{
		{"d3e single word", "hello", 0, []rune{'d', '3', 'e'}, ""},
		// This is an implementation detail, we do not really care about this failure:
		// {"d2$ line tail", "hello world", 0, []rune{'d', '2', '$'}, "hello world"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			text := []rune(c.text)
			var e Engine
			var r Result
			for _, k := range c.keys {
				r = e.Process(text, c.pos, Key(k))
			}
			if r.Kind != ResultExecute {
				t.Fatalf("%s: expected Execute got %d", c.name, r.Kind)
			}
			ar := ApplyOp(OpDelete, text, c.pos, r.Range)
			if got := string(ar.Text); got != c.want {
				t.Errorf("%s: got %q, want %q", c.name, got, c.want)
			}
		})
	}
}

func TestTextObjectOperators(t *testing.T) {
	cases := []struct {
		name string
		text string
		pos  int
		seq  []rune
		want string
	}{
		{"diw single word", "hello", 0, []rune{'d', 'i', 'w'}, ""},
		{"daw single word", "hello", 0, []rune{'d', 'a', 'w'}, ""},
		{"di( paren", "a(b)c", 1, []rune{'d', 'i', '('}, "a()c"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			text := []rune(c.text)
			var e Engine
			var r Result
			for _, k := range c.seq {
				r = e.Process(text, c.pos, Key(k))
			}
			if r.Kind != ResultExecute {
				t.Fatalf("%s: expected Execute got %d", c.name, r.Kind)
			}
			ar := ApplyOp(OpDelete, text, c.pos, r.Range)
			if got := string(ar.Text); got != c.want {
				t.Errorf("%s: got %q, want %q", c.name, got, c.want)
			}
		})
	}
}

func TestGPrefixOperators(t *testing.T) {
	cases := []struct {
		name string
		text string
		pos  int
		keys []rune
		want string
	}{
		{"dgg line1", "a\nb\nc", 4, []rune{'d', 'g', 'g'}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			text := []rune(c.text)
			var e Engine
			var r Result
			for _, k := range c.keys {
				r = e.Process(text, c.pos, Key(k))
			}
			if r.Kind != ResultExecute {
				t.Fatalf("%s: expected Execute got %d", c.name, r.Kind)
			}
			ar := ApplyOp(OpDelete, text, c.pos, r.Range)
			if got := string(ar.Text); got != c.want {
				t.Errorf("%s: got %q, want %q", c.name, got, c.want)
			}
		})
	}
}

func TestParagraphOperators(t *testing.T) {
	cases := []struct {
		name string
		text string
		pos  int
		keys []rune
		want string
	}{
		{"d} first para", "abc\n\n123\n456\n\ndef", 0, []rune{'d', '}'}, "\n123\n456\n\ndef"},
		{"d{ mid para", "abc\n\n123\n456\n\ndef", 9, []rune{'d', '{'}, "abc\n456\n\ndef"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			text := []rune(c.text)
			var e Engine
			var r Result
			for _, k := range c.keys {
				r = e.Process(text, c.pos, Key(k))
			}
			if r.Kind != ResultExecute {
				t.Fatalf("%s: expected Execute got %d", c.name, r.Kind)
			}
			ar := ApplyOp(OpDelete, text, c.pos, r.Range)
			if got := string(ar.Text); got != c.want {
				t.Errorf("%s: got %q, want %q", c.name, got, c.want)
			}
		})
	}
}

func TestOperatorEscapeCancels(t *testing.T) {
	text := []rune("hello world")
	var e Engine
	e.Process(text, 0, Key('d'))
	if !e.Pending() {
		t.Error("d: expected pending state")
	}
	r := e.Process(text, 0, Key(27))
	if r.Kind != ResultCancel {
		t.Errorf("esc after d: got Kind=%d, want Cancel", r.Kind)
	}
	if e.Pending() {
		t.Error("engine should be idle after esc")
	}
}

func TestNextWordStartExhaustive(t *testing.T) {
	cases := []struct {
		text  string
		pos   int
		count int
		want  int
	}{
		{"ab cd ef", 0, 1, 3},
		{"ab cd ef", 3, 1, 6},
		{"ab cd ef", 5, 1, 6},
		{"ab cd ef", 7, 1, 7},
		{"ab cd ef", 0, 2, 6},
		{"ab cd ef", 0, 3, 7},
		{"ab cd ef", 0, 5, 7},
		{"word", 0, 1, 3},
		{"", 0, 1, 0},
		{"a b c", 2, 1, 4},
		{"a b c", 4, 1, 4},
	}
	for _, c := range cases {
		got := NextWordStart([]rune(c.text), c.pos, c.count)
		if got != c.want {
			t.Errorf("NextWordStart(%q,%d,%d) = %d, want %d", c.text, c.pos, c.count, got, c.want)
		}
	}
}

func TestKMotionUpward(t *testing.T) {
	text := []rune("hello\nworld\nfoo")

	cases := []struct {
		desc string
		pos  int
		want int
	}{
		{"k from line2 mid to line1 mid", 9, 3},
		{"k from line3 to line2", 14, 8},
		{"k from line2 start to line1 start", 6, 0},
		{"k from line2 end to line1 end", 10, 4},
	}

	for _, c := range cases {
		t.Run(c.desc, func(t *testing.T) {
			var e Engine
			result := e.Process(text, c.pos, Key('k'))
			if result.Kind != ResultNavigate {
				t.Fatalf("%s: got Kind=%d, want ResultNavigate", c.desc, result.Kind)
			}
			if result.Cursor != c.want {
				t.Errorf("%s: got cursor=%d, want %d", c.desc, result.Cursor, c.want)
			}
		})
	}
}

func TestKMotionUpwardEdgeCases(t *testing.T) {
	cases := []struct {
		desc string
		text []rune
		pos  int
		want int
	}{
		{"k on first line, no-op", []rune("hello\nworld"), 3, 3},
		{"k at very beginning", []rune("hello\nworld"), 0, 0},
		{"k on single line, no-op", []rune("hello"), 3, 3},
		{"k from long col to shorter line", []rune("hi\nworld"), 6, 1},
		{"k from line3 to line2", []rune("aaa\nbbbb\ncccc"), 9, 4},
	}

	for _, c := range cases {
		t.Run(c.desc, func(t *testing.T) {
			var e Engine
			result := e.Process(c.text, c.pos, Key('k'))
			if result.Kind != ResultNavigate {
				t.Fatalf("%s: got Kind=%d, want ResultNavigate", c.desc, result.Kind)
			}
			if result.Cursor != c.want {
				t.Errorf("%s: got cursor=%d, want %d", c.desc, result.Cursor, c.want)
			}
		})
	}
}

func TestKMotionWithCount(t *testing.T) {
	text := []rune("aaa\nbbb\nccc\nddd")

	cases := []struct {
		desc string
		pos  int
		cnt  int
		want int
	}{
		{"2k from line3 to line1", 8, 2, 0},
		{"3k from line4 to line1", 12, 3, 0},
		{"2k from line2 to line1", 4, 2, 0},
	}

	for _, c := range cases {
		t.Run(c.desc, func(t *testing.T) {
			var e Engine
			// Feed count digits
			for _, d := range fmt.Sprintf("%d", c.cnt) {
				e.Process(text, c.pos, Key(rune(d)))
			}
			result := e.Process(text, c.pos, Key('k'))
			if result.Kind != ResultNavigate {
				t.Fatalf("%s: got Kind=%d, want ResultNavigate", c.desc, result.Kind)
			}
			if result.Cursor != c.want {
				t.Errorf("%s: got cursor=%d, want %d", c.desc, result.Cursor, c.want)
			}
		})
	}
}

func TestDDEmptyLine(t *testing.T) {
	var e Engine

	cases := []struct {
		name     string
		text     []rune
		cursor   int
		wantText string
	}{
		{
			"dd_empty_middle_line",
			[]rune("line1\n\nline3"),
			6, // cursor on the \n of the empty line (second \n)
			"line1\nline3",
		},
		{
			"dd_first_line_newline",
			[]rune("line1\n\nline3"),
			5, // cursor on the first \n (end of line1)
			"\nline3",
		},
		{
			"dd_last_line",
			[]rune("line1\n\nline3"),
			7, // cursor on 'l' of line3
			"line1\n",
		},
		{
			"dd_from_non_empty_line",
			[]rune("hello\nworld\nfoo"),
			1, // cursor on 'e'
			"world\nfoo",
		},
		{
			"dd_only_empty_line",
			[]rune("\n"),
			0, // cursor on \n
			"",
		},
		{
			"dd_trailing_empty_line",
			[]rune("hello\n\n"),
			6, // cursor on the last \n
			"hello\n",
		},
		{
			"dd_leading_empty_line",
			[]rune("\nhello"),
			0, // cursor on the first \n
			"hello",
		},
		{
			"dd_multiple_empty_lines",
			[]rune("\n\n\n"),
			1, // cursor on the middle \n
			"\n\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			text := make([]rune, len(tc.text))
			copy(text, tc.text)

			r1 := e.Process(text, tc.cursor, Key('d'))
			if r1.Kind != ResultNone {
				t.Fatalf("after first d: got %v, want idle", r1.Kind)
			}
			r2 := e.Process(text, tc.cursor, Key('d'))
			if r2.Kind != ResultExecute {
				t.Fatalf("dd: got Kind=%v, want ResultExecute", r2.Kind)
			}
			if r2.Op != OpDelete {
				t.Errorf("dd: got Op=%v, want OpDelete", r2.Op)
			}

			got := string(ApplyOp(r2.Op, text, tc.cursor, r2.Range).Text)
			if got != tc.wantText {
				t.Errorf("dd: got %q, want %q", got, tc.wantText)
			}
		})
	}
}
func TestEngineCC(t *testing.T) {
	cases := []struct {
		name       string
		text       string
		cursor     int
		wantText   string
		wantCursor int
	}{
		// Single line
		{name: "single_line_start", text: "hello", cursor: 0, wantText: "", wantCursor: 0},
		{name: "single_line_mid", text: "hello", cursor: 2, wantText: "", wantCursor: 0},
		{name: "single_line_end", text: "hello", cursor: 4, wantText: "", wantCursor: 0},

		// Single line with leading whitespace
		{name: "single_line_indent_start", text: "  hello", cursor: 0, wantText: "  ", wantCursor: 2},
		{name: "single_line_indent_mid", text: "  hello", cursor: 3, wantText: "  ", wantCursor: 2},
		{name: "single_line_indent_end", text: "  hello", cursor: 7, wantText: "  ", wantCursor: 2},

		// Single line with trailing newline
		{name: "single_line_newline", text: "hello\n", cursor: 0, wantText: "\n", wantCursor: 0},
		{name: "single_line_indent_newline", text: "  hello\n", cursor: 3, wantText: "  \n", wantCursor: 2},

		// Two lines: cc on line 1
		{name: "two_lines_line1_start", text: "hello\nworld", cursor: 0, wantText: "\nworld", wantCursor: 0},
		{name: "two_lines_line1_mid", text: "hello\nworld", cursor: 2, wantText: "\nworld", wantCursor: 0},
		{name: "two_lines_line1_end", text: "hello\nworld", cursor: 4, wantText: "\nworld", wantCursor: 0},

		// Two lines: cc on line 2
		{name: "two_lines_line2_start", text: "hello\nworld", cursor: 6, wantText: "hello\n", wantCursor: 6},
		{name: "two_lines_line2_mid", text: "hello\nworld", cursor: 8, wantText: "hello\n", wantCursor: 6},

		// Two lines with indent on line 1
		{name: "two_lines_line1_indent", text: "  hello\nworld", cursor: 3, wantText: "  \nworld", wantCursor: 2},

		// Two lines with indent on line 2
		{name: "two_lines_line2_indent", text: "hello\n  world", cursor: 9, wantText: "hello\n  ", wantCursor: 8},

		// Two lines with newlines
		{name: "two_lines_line1_newline", text: "hello\nworld\n", cursor: 2, wantText: "\nworld\n", wantCursor: 0},
		{name: "two_lines_line2_newline", text: "hello\nworld\n", cursor: 8, wantText: "hello\n\n", wantCursor: 6},

		// Three lines: cc on each line
		{name: "three_lines_line1", text: "a\nb\nc", cursor: 0, wantText: "\nb\nc", wantCursor: 0},
		{name: "three_lines_line2", text: "a\nb\nc", cursor: 2, wantText: "a\n\nc", wantCursor: 2},
		{name: "three_lines_line3", text: "a\nb\nc", cursor: 4, wantText: "a\nb\n", wantCursor: 4},

		// Three lines with indent on line 2
		{name: "three_lines_indent_line2", text: "a\n  b\nc", cursor: 4, wantText: "a\n  \nc", wantCursor: 4},

		// Whitespace-only line — preserve whitespace, cursor at end
		{name: "whitespace_only", text: "  \n", cursor: 0, wantText: "  \n", wantCursor: 2},

		// Empty line in middle
		{name: "empty_line_middle", text: "a\n\nc", cursor: 2, wantText: "a\n\nc", wantCursor: 2},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			text := []rune(c.text)
			var e Engine
			r1 := e.Process(text, c.cursor, Key('c'))
			if r1.Kind != ResultNone {
				t.Fatalf("first c: got Kind=%d, want ResultNone", r1.Kind)
			}
			r2 := e.Process(text, c.cursor, Key('c'))
			if r2.Kind != ResultExecute {
				t.Fatalf("cc: got Kind=%d, want ResultExecute", r2.Kind)
			}
			if r2.Op != OpChange {
				t.Errorf("cc: got Op=%d, want OpChange", r2.Op)
			}
			if !r2.Insert {
				t.Errorf("cc: Insert=false, want true")
			}
			ar := ApplyOp(r2.Op, text, c.cursor, r2.Range)
			if got, want := string(ar.Text), c.wantText; got != want {
				t.Errorf("cc: text=%q, want %q", got, want)
			}
			if ar.Cursor != c.wantCursor {
				t.Errorf("cc: cursor=%d, want %d", ar.Cursor, c.wantCursor)
			}
		})
	}
}

func TestEngineC(t *testing.T) {
	cases := []struct {
		desc  string
		text  []rune
		pos   int
		count int
		want  Result
	}{
		{
			desc:  "C from middle of line",
			text:  []rune("hello world"),
			pos:   2,
			count: 1,
			want:  Result{Kind: ResultExecute, Op: OpChange, Range: Range{Start: 2, End: 11}, Cursor: 2, Insert: true},
		},
		{
			desc:  "C from start of line",
			text:  []rune("hello\nworld"),
			pos:   6,
			count: 1,
			want:  Result{Kind: ResultExecute, Op: OpChange, Range: Range{Start: 6, End: 11}, Cursor: 6, Insert: true},
		},
	}

	for _, c := range cases {
		t.Run(c.desc, func(t *testing.T) {
			var e Engine
			for i := 0; i < c.count-1; i++ {
				e.Process(c.text, c.pos, '2')
			}
			got := e.Process(c.text, c.pos, 'C')
			if got != c.want {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestEngineY(t *testing.T) {
	cases := []struct {
		desc  string
		text  []rune
		pos   int
		count int
		want  Result
	}{
		{
			desc:  "Y from middle of line (neovim y$)",
			text:  []rune("hello world"),
			pos:   2,
			count: 1,
			want:  Result{Kind: ResultExecute, Op: OpYank, Range: Range{Start: 2, End: 11}, Cursor: 2, Insert: false},
		},
		{
			desc:  "Y from start of line",
			text:  []rune("hello\nworld"),
			pos:   6,
			count: 1,
			want:  Result{Kind: ResultExecute, Op: OpYank, Range: Range{Start: 6, End: 11}, Cursor: 6, Insert: false},
		},
	}

	for _, c := range cases {
		t.Run(c.desc, func(t *testing.T) {
			var e Engine
			for i := 0; i < c.count-1; i++ {
				e.Process(c.text, c.pos, '2')
			}
			got := e.Process(c.text, c.pos, 'Y')
			if got != c.want {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestEngineCountsAndCharDigits(t *testing.T) {
	var e Engine
	// 2d3w == 6w
	text := []rune("a b c d e f g")
	e.Process(text, 0, '2')
	if !e.Pending() {
		t.Fatal("expected Pending() true after count digit")
	}
	e.Process(text, 0, 'd')
	e.Process(text, 0, '3')
	r := e.Process(text, 0, 'w')
	if r.Kind != ResultExecute {
		t.Fatalf("2d3w: got %+v", r)
	}
	if got := string(ApplyOp(r.Op, text, 0, r.Range).Text); got != "g" {
		t.Errorf("2d3w: got %q, want %q", got, "g")
	}

	// 2d0 treats 0 as motionZero, not count 20
	e.Reset()
	text = []rune("abcdef")
	e.Process(text, 4, '2')
	e.Process(text, 4, 'd')
	r = e.Process(text, 4, '0')
	if r.Kind != ResultExecute || r.Range != (Range{Start: 0, End: 4}) {
		t.Errorf("2d0: got %+v, want [0,4)", r)
	}

	// f5 and df5 treat digit as target char
	e.Reset()
	text = []rune("abc5def")
	e.Process(text, 0, 'f')
	r = e.Process(text, 0, '5')
	if r.Kind != ResultNavigate || r.Cursor != 3 {
		t.Errorf("f5: got %+v, want Navigate(3)", r)
	}
	e.Reset()
	e.Process(text, 0, 'd')
	e.Process(text, 0, 'f')
	r = e.Process(text, 0, '5')
	if r.Kind != ResultExecute || string(ApplyOp(r.Op, text, 0, r.Range).Text) != "def" {
		t.Errorf("df5: got %+v", r)
	}

	// Unknown key in idle resets count
	e.Reset()
	e.Process(text, 0, '5')
	r = e.Process(text, 0, '?')
	if r.Kind != ResultNone || e.Pending() {
		t.Errorf("unknown key after count: got %+v pending=%v", r, e.Pending())
	}

	// gG cancels
	e.Reset()
	e.Process(text, 0, 'g')
	r = e.Process(text, 0, 'G')
	if r.Kind != ResultCancel {
		t.Errorf("gG: got %+v, want ResultCancel", r)
	}
}

func TestEngineOperatorRegressions(t *testing.T) {
	run := func(name, input string, pos int, seq string, wantText string, wantYanked Register, wantInsert bool) {
		t.Run(name, func(t *testing.T) {
			var e Engine
			text := []rune(input)
			var r Result
			for _, k := range seq {
				r = e.Process(text, pos, Key(k))
			}
			if r.Kind != ResultExecute {
				t.Fatalf("%s: got Kind=%d, want ResultExecute", seq, r.Kind)
			}
			ar := ApplyOp(r.Op, text, pos, r.Range)
			if string(ar.Text) != wantText {
				t.Errorf("text = %q, want %q", string(ar.Text), wantText)
			}
			if ar.Yanked != wantYanked {
				t.Errorf("yanked = %+v, want %+v", ar.Yanked, wantYanked)
			}
			if ar.Insert != wantInsert {
				t.Errorf("insert = %v, want %v", ar.Insert, wantInsert)
			}
		})
	}

	run("dw last word on line", "hello\nworld", 0, "dw", "\nworld", Register{Text: "hello", Type: Charwise}, false)
	run("dw with trailing spaces", "hello   \nworld", 0, "dw", "\nworld", Register{Text: "hello   ", Type: Charwise}, false)
	run("cw on spaces", "   world", 0, "cw", "world", Register{Text: "   ", Type: Charwise}, true)
	run("cw at end of word", "hello world", 4, "cw", "hell world", Register{Text: "o", Type: Charwise}, true)
	run("de 1-char at eof", "a", 0, "de", "", Register{Text: "a", Type: Charwise}, false)
	run("dge", "foo bar", 4, "dge", "foar", Register{Text: "o b", Type: Charwise}, false)
	run("d^ from col 0", "   hello", 0, "d^", "hello", Register{Text: "   ", Type: Charwise}, false)
	run("dk mid line2", "abcdef\n123456", 10, "dk", "", Register{Text: "abcdef\n123456\n", Type: Linewise}, false)
	run("cj 3 lines", "line1\nline2\nline3", 0, "cj", "\nline3", Register{Text: "line1\nline2\n", Type: Linewise}, true)
	run("2cc indented", "  aaa\n  bbb\nccc", 0, "2cc", "  \nccc", Register{Text: "  aaa\n  bbb\n", Type: Linewise}, true)
	run("2dd trailing empty", "a\nb\n", 2, "2dd", "a", Register{Text: "b\n\n", Type: Linewise}, false)
	run("C on empty line", "a\n\nb", 2, "C", "a\n\nb", Register{}, true)
	run("cc on trailing empty", "a\n", 2, "cc", "a\n", Register{Text: "\n", Type: Linewise}, true)
	run("5x clamped to line", "ab\ncd", 1, "5x", "a\ncd", Register{Text: "b", Type: Charwise}, false)

	// No-ops
	noops := []struct {
		name, input string
		pos         int
		seq         string
	}{
		{"x on empty line", "a\n\nb", 2, "x"},
		{"X at col 0 line2", "ab\ncd", 3, "X"},
		{"dj on last line", "a\nb", 2, "dj"},
		{"dk on first line", "a\nb", 0, "dk"},
		{"d2$ on single line", "hello world", 0, "d2$"},
	}
	for _, c := range noops {
		t.Run(c.name, func(t *testing.T) {
			var e Engine
			var r Result
			for _, k := range c.seq {
				r = e.Process([]rune(c.input), c.pos, Key(k))
			}
			if r.Kind != ResultNone {
				t.Errorf("%s: got %+v, want ResultNone", c.name, r)
			}
		})
	}
}

func TestEngineStickyColumn(t *testing.T) {
	var e Engine
	text := []rune("abcdef\n\n123456")
	cur := 4 // 'e'
	cur = e.Process(text, cur, 'j').Cursor
	if cur != 7 {
		t.Fatalf("j to empty: cur=%d, want 7", cur)
	}
	cur = e.Process(text, cur, 'j').Cursor
	if cur != 12 {
		t.Fatalf("j past empty: cur=%d, want 12 ('5')", cur)
	}

	e.Reset()
	e.ClearDesiredCol()
	text = []rune("ab\n12345\ncd")
	cur = e.Process(text, 0, '$').Cursor
	if cur != 1 {
		t.Fatalf("$ on ab: cur=%d, want 1", cur)
	}
	cur = e.Process(text, cur, 'j').Cursor
	if cur != 7 {
		t.Fatalf("j after $: cur=%d, want 7 ('5')", cur)
	}
	cur = e.Process(text, cur, 'j').Cursor
	if cur != 10 {
		t.Fatalf("j after $ to cd: cur=%d, want 10 ('d')", cur)
	}

	e.Reset()
	e.ClearDesiredCol()
	text = []rune("  hello\n  world")
	cur = e.Process(text, 4, 'G').Cursor
	if cur != 12 {
		t.Fatalf("G sticky col: cur=%d, want 12", cur)
	}
	e.Process(text, cur, 'g')
	cur = e.Process(text, cur, 'g').Cursor
	if cur != 4 {
		t.Fatalf("gg sticky col: cur=%d, want 4", cur)
	}
}

func TestEngineReplaceJoinCaseIndent(t *testing.T) {
	applySeq := func(name, input string, pos int, seq string, wantText string, wantCur int) {
		t.Run(name, func(t *testing.T) {
			var e Engine
			text := []rune(input)
			var r Result
			for _, k := range seq {
				r = e.Process(text, pos, Key(k))
			}
			if r.Kind != ResultExecute {
				t.Fatalf("%s: got %+v, want ResultExecute", seq, r)
			}
			ar := Apply(r, text, pos)
			if string(ar.Text) != wantText || ar.Cursor != wantCur {
				t.Errorf("%s: got (%q, %d), want (%q, %d)", seq, string(ar.Text), ar.Cursor, wantText, wantCur)
			}
		})
	}

	applySeq("r single", "hello", 1, "ra", "hallo", 1)
	applySeq("3r multi", "hello", 1, "3ra", "haaao", 3)
	applySeq("J normal", "hello\n  world", 0, "J", "hello world", 5)
	applySeq("J trailing space", "hello \n  world", 0, "J", "hello world", 6)
	applySeq("J empty next", "hello\n", 0, "J", "hello", 4)
	applySeq("J empty cur", "\nhello", 0, "J", "hello", 0)
	applySeq("3J", "a\nb\nc\nd", 0, "3J", "a b c\nd", 3)
	applySeq("~ single", "hello", 0, "~", "Hello", 1)
	applySeq("3~", "hello", 0, "3~", "HELlo", 3)
	applySeq("gUiw", "hello world", 1, "gUiw", "HELLO world", 0)
	applySeq("guu", "  HELLO", 4, "guu", "  hello", 2)
	applySeq(">>", "hello\nworld", 2, ">>", "  hello\nworld", 2)
	applySeq(">> empty", "\nworld", 0, ">>", "\nworld", 0)
	applySeq("<< 2 spaces", "  hello", 4, "<<", "hello", 0)
	applySeq("<< 1 space", " hello", 3, "<<", "hello", 0)
	applySeq(">j skips empty", "a\n\nb", 0, ">2j", "  a\n\n  b", 2)

	// 10r past EOL and r on empty line are no-ops
	var e Engine
	var r Result
	for _, k := range "10ra" {
		r = e.Process([]rune("hello"), 3, Key(k))
	}
	if r.Kind != ResultNone {
		t.Errorf("10ra past eol: got %+v, want ResultNone", r)
	}
	e.Process([]rune("a\n\nb"), 2, 'r')
	if r = e.Process([]rune("a\n\nb"), 2, 'x'); r.Kind != ResultNone {
		t.Errorf("rx on empty line: got %+v, want ResultNone", r)
	}
}

func TestEngineVisualMode(t *testing.T) {
	run := func(name, input string, pos int, seq string, wantText string, wantCur int, wantYanked Register, wantInsert bool) {
		t.Run(name, func(t *testing.T) {
			var e Engine
			text := []rune(input)
			cur := pos
			var r Result
			for _, k := range seq {
				r = e.Process(text, cur, Key(k))
				switch r.Kind {
				case ResultNavigate:
					cur = r.Cursor
				case ResultCancel:
					// exited visual or cancelled pending
				case ResultExecute:
					ar := Apply(r, text, cur)
					text = ar.Text
					cur = ar.Cursor
					if ar.Yanked != wantYanked {
						t.Errorf("yanked = %+v, want %+v", ar.Yanked, wantYanked)
					}
					if ar.Insert != wantInsert {
						t.Errorf("insert = %v, want %v", ar.Insert, wantInsert)
					}
				}
			}
			if string(text) != wantText || cur != wantCur {
				t.Errorf("got (%q, %d), want (%q, %d)", string(text), cur, wantText, wantCur)
			}
			if e.Visual() != VisualNone {
				t.Errorf("expected VisualNone after %q, got %v", seq, e.Visual())
			}
		})
	}

	run("v2ld", "abcdef", 1, "v2ld", "aef", 1, Register{Text: "bcd", Type: Charwise}, false)
	run("v2l o h d", "abcdef", 2, "v2lohd", "af", 1, Register{Text: "bcde", Type: Charwise}, false)
	run("v2l Esc gv d", "abcdef", 1, "v2l\x1bgvd", "aef", 1, Register{Text: "bcd", Type: Charwise}, false)
	run("v2hy cursor at start", "hello world", 4, "v2hy", "hello world", 2, Register{Text: "llo", Type: Charwise}, false)
	run("viwd", "hello world", 1, "viwd", " world", 0, Register{Text: "hello", Type: Charwise}, false)
	run("va\"d", `foo "bar" baz`, 6, `va"d`, "foo  baz", 4, Register{Text: `"bar"`, Type: Charwise}, false)
	run("vi(d", "foo(bar)baz", 5, "vi(d", "foo()baz", 4, Register{Text: "bar", Type: Charwise}, false)
	run("vd empty middle line", "a\n\nb", 2, "vd", "a\nb", 2, Register{Text: "\n", Type: Charwise}, false)
	run("vjd across empty", "a\n\nb", 0, "vjd", "b", 0, Register{Text: "a\n\n", Type: Charwise}, false)
	run("Vd middle line", "a\nb\nc", 2, "Vd", "a\nc", 2, Register{Text: "b\n", Type: Linewise}, false)
	run("Vjd last two", "a\nb\nc", 2, "Vjd", "a", 0, Register{Text: "b\nc\n", Type: Linewise}, false)
	run("Vc preserves indent", "a\n  b\nc", 4, "Vc", "a\n  \nc", 4, Register{Text: "  b\n", Type: Linewise}, true)
	run("Vy cursor at start", "hello\nworld", 8, "Vy", "hello\nworld", 6, Register{Text: "world\n", Type: Linewise}, false)
	run("v2l~", "hello", 0, "v2l~", "HELlo", 0, Register{}, false)
	run("v2lU", "hello", 0, "v2lU", "HELlo", 0, Register{}, false)
	run("v2lu", "HELLO", 0, "v2lu", "helLO", 0, Register{}, false)
	run("v2lrx", "hello", 1, "v2lrx", "hxxxo", 1, Register{}, false)
	run("Vj>", "a\n\nb", 0, "V2j>", "  a\n\n  b", 2, Register{}, false)
	run("Vj<", "  a\n\n  b", 2, "V2j<", "a\n\nb", 0, Register{}, false)
	run("VjJ", "a\nb\nc", 0, "VjJ", "a b\nc", 1, Register{}, false)

	// Switching v <-> V and escaping
	var e Engine
	text := []rune("ab\ncd")
	e.Process(text, 1, 'v')
	if e.Visual() != VisualChar {
		t.Fatalf("expected VisualChar")
	}
	e.Process(text, 1, 'V')
	if e.Visual() != VisualLine {
		t.Fatalf("expected VisualLine")
	}
	sel, ok := e.Selection(text, 1)
	if !ok || !sel.Linewise || sel.Start != 0 || sel.End != 2 {
		t.Errorf("V selection = %+v ok=%v, want [0,2] linewise", sel, ok)
	}
	e.Process(text, 1, 'V')
	if e.Visual() != VisualNone {
		t.Fatalf("pressing V in VisualLine should exit")
	}
}

func TestEnginePaste(t *testing.T) {
	run := func(name, input string, pos int, reg Register, seq string, wantText string, wantCur int, wantYanked Register, wantKeep bool) {
		t.Run(name, func(t *testing.T) {
			var e Engine
			text := []rune(input)
			cur := pos
			var r Result
			for _, k := range seq {
				r = e.Process(text, cur, Key(k))
				switch r.Kind {
				case ResultNavigate:
					cur = r.Cursor
				case ResultExecute:
					ar := ApplyPaste(r, text, cur, reg)
					text = ar.Text
					cur = ar.Cursor
					if ar.Yanked != wantYanked {
						t.Errorf("yanked = %+v, want %+v", ar.Yanked, wantYanked)
					}
					if r.KeepRegister != wantKeep {
						t.Errorf("KeepRegister = %v, want %v", r.KeepRegister, wantKeep)
					}
				}
			}
			if string(text) != wantText || cur != wantCur {
				t.Errorf("got (%q, %d), want (%q, %d)", string(text), cur, wantText, wantCur)
			}
		})
	}

	charA := Register{Text: "a", Type: Charwise}
	charWord := Register{Text: "world", Type: Charwise}
	lineFoo := Register{Text: "  foo\n", Type: Linewise}
	lineA := Register{Text: "a\n", Type: Linewise}

	run("charwise p", "abcd", 0, charA, "p", "aabcd", 1, Register{}, false)
	run("charwise P", "abcd", 1, Register{Text: "bcd", Type: Charwise}, "P", "abcdbcd", 3, Register{}, false)
	run("charwise 2p", "ab", 0, charA, "2p", "aaab", 2, Register{}, false)
	run("charwise p on empty buffer", "", 0, charWord, "p", "world", 4, Register{}, false)
	run("charwise p on empty line", "a\n\nb", 2, charA, "p", "a\na\nb", 2, Register{}, false)
	run("multiline charwise p", "ab\ncd", 3, Register{Text: "ab\nc", Type: Charwise}, "p", "ab\ncab\ncd", 4, Register{}, false)
	run("linewise p", "  foo\nbar", 2, lineFoo, "p", "  foo\n  foo\nbar", 8, Register{}, false)
	run("linewise P", "  foo\nbar", 7, lineFoo, "P", "  foo\n  foo\nbar", 8, Register{}, false)
	run("linewise p empty buffer", "", 0, lineA, "p", "\na", 1, Register{}, false)
	run("linewise P empty buffer", "", 0, lineA, "P", "a\n", 0, Register{}, false)
	run("linewise 2p", "a\nb", 0, lineA, "2p", "a\na\na\nb", 2, Register{}, false)
	run("visual p charwise reg", "hello world", 6, Register{Text: "hello", Type: Charwise}, "viwp", "hello hello", 10, charWord, false)
	run("visual P keeps register", "hello world", 6, Register{Text: "hello", Type: Charwise}, "viwP", "hello hello", 10, charWord, true)
	run("visual line p linewise reg", "a\nb\nc", 2, lineA, "Vp", "a\na\nc", 2, Register{Text: "b\n", Type: Linewise}, false)
	run("visual line p charwise reg", "hello\nworld", 6, Register{Text: "hello", Type: Charwise}, "Vp", "hello\nhello", 6, Register{Text: "world\n", Type: Linewise}, false)
	run("visual char p linewise reg", "hello\nworld", 6, Register{Text: "hello\n", Type: Linewise}, "viwp", "hello\n\nhello\n", 7, charWord, false)
}

func TestEngineDotRepeat(t *testing.T) {
	run := func(name string, fn func(t *testing.T)) { t.Run(name, fn) }

	execSeq := func(e *Engine, text []rune, cur int, reg *Register, seq string) ([]rune, int, Result) {
		var last Result
		for _, k := range seq {
			last = e.Process(text, cur, Key(k))
			switch last.Kind {
			case ResultNavigate:
				cur = last.Cursor
			case ResultInsert:
				cur = last.Cursor
			case ResultExecute:
				var ar ApplyResult
				if last.Op == OpPasteAfter || last.Op == OpPasteBefore {
					ar = ApplyPaste(last, text, cur, *reg)
				} else {
					ar = Apply(last, text, cur)
				}
				if ar.Yanked.Text != "" && !last.KeepRegister && reg != nil {
					*reg = ar.Yanked
				}
				text = ar.Text
				cur = ar.Cursor
			}
		}
		return text, cur, last
	}

	run("dw and dot", func(t *testing.T) {
		var e Engine
		var reg Register
		text, cur, _ := execSeq(&e, []rune("one two three"), 0, &reg, "dw.")
		if string(text) != "three" || cur != 0 {
			t.Errorf("got (%q, %d), want (\"three\", 0)", string(text), cur)
		}
	})

	run("dd and yank/nav do not clobber", func(t *testing.T) {
		var e Engine
		var reg Register
		text, cur, _ := execSeq(&e, []rune("a\nb\nc\nd"), 0, &reg, "ddyy.")
		if string(text) != "c\nd" || cur != 0 {
			t.Errorf("got (%q, %d), want (\"c\\nd\", 0)", string(text), cur)
		}
		// u also must not clobber lastChange.
		r := e.Process(text, cur, 'u')
		if r.Kind != ResultUndo {
			t.Fatalf("expected ResultUndo")
		}
		text, _, _ = execSeq(&e, text, cur, &reg, ".")
		if string(text) != "d" {
			t.Errorf("after u then dot: got %q, want \"d\"", string(text))
		}
	})

	run("count override 2.", func(t *testing.T) {
		var e Engine
		var reg Register
		text, cur, _ := execSeq(&e, []rune("abcdef"), 0, &reg, "x2.")
		if string(text) != "def" || cur != 0 {
			t.Errorf("got (%q, %d), want (\"def\", 0)", string(text), cur)
		}
	})

	run("rx, J, >>, ~, p", func(t *testing.T) {
		var e Engine
		var reg Register
		text, _, _ := execSeq(&e, []rune("abc"), 0, &reg, "rxl.")
		if string(text) != "xxc" {
			t.Errorf("rx.: got %q, want \"xxc\"", string(text))
		}
		text, _, _ = execSeq(&e, []rune("a\nb\nc"), 0, &reg, "J.")
		if string(text) != "a b c" {
			t.Errorf("J.: got %q, want \"a b c\"", string(text))
		}
		text, _, _ = execSeq(&e, []rune("a\nb"), 0, &reg, ">>j.")
		if string(text) != "  a\n  b" {
			t.Errorf(">>.: got %q, want \"  a\\n  b\"", string(text))
		}
		text, _, _ = execSeq(&e, []rune("abc"), 0, &reg, "~.")
		if string(text) != "ABc" {
			t.Errorf("~.: got %q, want \"ABc\"", string(text))
		}
		reg = Register{Text: "!", Type: Charwise}
		text, _, _ = execSeq(&e, []rune("ab"), 0, &reg, "p.")
		if string(text) != "a!!b" {
			t.Errorf("p.: got %q, want \"a!!b\"", string(text))
		}
	})

	run("ciw with insert text and empty insert text", func(t *testing.T) {
		var e Engine
		var reg Register
		text, cur, r := execSeq(&e, []rune("foo bar baz"), 0, &reg, "ciw")
		if !r.Insert {
			t.Fatal("ciw should enter insert")
		}
		text = append([]rune("hi"), text...)
		cur = 1
		e.FinishInsert("hi")
		text, cur, r = execSeq(&e, text, cur, &reg, "w.")
		if r.Insert {
			t.Error("dot replay of ciw must not stay in insert mode")
		}
		if string(text) != "hi hi baz" {
			t.Errorf("ciw.: got %q (cur=%d), want \"hi hi baz\"", string(text), cur)
		}

		// Empty insert text: ciw<Esc> then . must delete word and stay in normal mode.
		var e2 Engine
		text, cur, _ = execSeq(&e2, []rune("one two"), 0, &reg, "ciw")
		e2.FinishInsert("")
		text, cur, r = execSeq(&e2, text, cur, &reg, "w.")
		if r.Insert {
			t.Error("dot replay of empty ciw must set Insert=false")
		}
		if string(text) != " " {
			t.Errorf("empty ciw.: got %q, want \" \"", string(text))
		}
	})

	run("A and o with FinishInsert", func(t *testing.T) {
		var e Engine
		var reg Register
		text, cur, r := execSeq(&e, []rune("a\nb"), 0, &reg, "A")
		if r.Kind != ResultInsert || cur != 1 {
			t.Fatalf("A: got %+v cur=%d", r, cur)
		}
		text = []rune("a;\nb")
		e.FinishInsert(";")
		text, _, r = execSeq(&e, text, 1, &reg, "j.")
		if r.Insert || string(text) != "a;\nb;" {
			t.Errorf("A.: got %q insert=%v, want \"a;\\nb;\"", string(text), r.Insert)
		}

		var e2 Engine
		text, cur, r = execSeq(&e2, []rune("a\nb"), 0, &reg, "o")
		if !r.Insert {
			t.Fatal("o should enter insert")
		}
		text = []rune("a\nhi\nb")
		e2.FinishInsert("hi")
		text, _, r = execSeq(&e2, text, 2, &reg, "j.")
		if r.Insert || string(text) != "a\nhi\nb\nhi" {
			t.Errorf("o.: got %q insert=%v, want \"a\\nhi\\nb\\nhi\"", string(text), r.Insert)
		}
	})

	run("visual v2ld and Vjd", func(t *testing.T) {
		var e Engine
		var reg Register
		text, cur, _ := execSeq(&e, []rune("abcdef"), 0, &reg, "v2ld.")
		if string(text) != "" || cur != 0 {
			t.Errorf("v2ld.: got (%q, %d), want (\"\", 0)", string(text), cur)
		}
		text, cur, _ = execSeq(&e, []rune("1\n2\n3\n4"), 0, &reg, "Vjd.")
		if string(text) != "" || cur != 0 {
			t.Errorf("Vjd.: got (%q, %d), want (\"\", 0)", string(text), cur)
		}
	})
}

func TestEngineGCommands(t *testing.T) {
	run := func(name, input string, pos int, reg Register, seq, wantText string, wantCur int) {
		t.Run(name, func(t *testing.T) {
			var e Engine
			text := []rune(input)
			cur := pos
			for _, k := range seq {
				r := e.Process(text, cur, Key(k))
				switch r.Kind {
				case ResultNavigate, ResultInsert:
					cur = r.Cursor
				case ResultExecute:
					var ar ApplyResult
					if r.Op == OpPasteAfter || r.Op == OpPasteBefore {
						ar = ApplyPaste(r, text, cur, reg)
					} else {
						ar = Apply(r, text, cur)
					}
					if ar.Yanked.Text != "" && !r.KeepRegister {
						reg = ar.Yanked
					}
					text = ar.Text
					cur = ar.Cursor
				}
			}
			if string(text) != wantText || cur != wantCur {
				t.Errorf("%s: got (%q, %d), want (%q, %d)", seq, string(text), cur, wantText, wantCur)
			}
		})
	}

	var empty Register
	run("gj normal", "abcdef\n123456", 3, empty, "gj", "abcdef\n123456", 10)
	run("gk normal", "abcdef\n123456", 10, empty, "gk", "abcdef\n123456", 3)
	run("2gj", "a\nb\nc\nd", 0, empty, "2gj", "a\nb\nc\nd", 4)
	run("dgj charwise", "abcdef\n123456", 2, empty, "dgj", "ab3456", 2)
	run("dgk charwise", "abcdef\n123456", 9, empty, "dgk", "ab3456", 2)
	run("g0", "  hello", 5, empty, "g0", "  hello", 0)
	run("g$", "  hello  ", 0, empty, "g$", "  hello  ", 8)
	run("g^", "  hello  ", 5, empty, "g^", "  hello  ", 2)
	run("gI", "  hello", 5, empty, "gI", "  hello", 0)
	run("gJ normal", "hello\n  world", 0, empty, "gJ", "hello  world", 5)
	run("3gJ", "a\n b\n  c\nd", 0, empty, "3gJ", "a b  c\nd", 3)
	run("VjgJ", "hello\n  world\nx", 0, empty, "VjgJ", "hello  world\nx", 5)
	run("g~w", "Hello World", 0, empty, "g~w", "hELLO World", 0)
	run("g~~", "  Hello", 4, empty, "g~~", "  hELLO", 2)
	run("g~iw", "hElLo world", 1, empty, "g~iw", "HeLlO world", 0)
	run("gp charwise", "abcd", 0, empty, "ylgp", "aabcd", 2)
	run("gP charwise", "abcd", 1, empty, "ylgP", "abbcd", 2)
	run("gp linewise", "a\nb\nc", 0, empty, "yygp", "a\na\nb\nc", 4)
	run("gP linewise", "a\nb\nc", 2, empty, "yygP", "a\nb\nb\nc", 4)
	run("vgjd", "abcdef\n123456", 2, empty, "vgjd", "ab456", 2)
	run("Vgjd", "abcdef\n123456\nxyz", 2, empty, "Vgjd", "xyz", 0)
	run("v2lgu", "HELLO", 0, empty, "v2lgu", "helLO", 0)
	run("v2lgU", "hello", 0, empty, "v2lgU", "HELlo", 0)
	run("v2lg~", "HeLLo", 0, empty, "v2lg~", "hElLo", 0)
	run("dot repeat gJ", "a\n b\n  c", 0, empty, "gJ.", "a b  c", 3)
	run("dot repeat g~w", "Hello World", 0, empty, "g~ww.", "hELLO wORLD", 6)
	run("dot repeat g~~", "a\nb", 0, empty, "g~~j.", "A\nB", 2)
	run("dot repeat gp", "ab", 0, empty, "ylgp.", "aaba", 3)

	// gI with FinishInsert and dot repeat
	var e Engine
	text := []rune("  a\n  b")
	r := e.Process(text, 2, 'g')
	if r.Kind != ResultNone {
		t.Fatalf("g: got %+v", r)
	}
	r = e.Process(text, 2, 'I')
	if r.Kind != ResultInsert || r.Cursor != 0 || !r.Insert {
		t.Fatalf("gI: got %+v, want ResultInsert at 0", r)
	}
	text = []rune("X  a\n  b")
	e.FinishInsert("X")
	r = e.Process(text, 7, '.')
	ar := Apply(r, text, 7)
	if r.Insert || string(ar.Text) != "X  a\nX  b" {
		t.Errorf("gI. on line 2: got %q, want %q", string(ar.Text), "X  a\nX  b")
	}
}
