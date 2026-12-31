package motion

import (
	"slices"
	"strings"
	"unicode"
)

// DefaultShiftWidth is the default indentation width used by OpIndent/OpDedent.
const DefaultShiftWidth = 2

// ApplyResult describes the result of applying an operator.
type ApplyResult struct {
	Text   []rune   // modified text
	Cursor int      // new cursor position
	Insert bool     // true if caller should enter insert mode
	Yanked Register // yanked or deleted text (for OpYank, OpDelete, OpChange)
	Empty  bool     // true if the operation was a no-op (empty range)
}

// ApplyOp applies operator op over range r in text, starting from cursor position pos.
func ApplyOp(op Op, text []rune, pos int, r Range) ApplyResult {
	return Apply(Result{Kind: ResultExecute, Op: op, Range: r}, text, pos)
}

// Apply executes res against text and cursor using DefaultShiftWidth.
func Apply(res Result, text []rune, cursor int) ApplyResult {
	return ApplyWithShiftWidth(res, text, cursor, DefaultShiftWidth)
}

// ApplyWithShiftWidth executes res against text and cursor using shiftWidth
// spaces per indent level (falling back to DefaultShiftWidth if <= 0).
func ApplyWithShiftWidth(res Result, text []rune, cursor int, shiftWidth int) ApplyResult {
	if shiftWidth <= 0 {
		shiftWidth = DefaultShiftWidth
	}
	n := len(text)
	cursor = max(0, min(cursor, n))

	switch res.Op {
	case OpDelete, OpChange, OpYank:
		var ar ApplyResult
		if res.Range.Linewise {
			yankPos := cursor
			if res.Visual {
				yankPos = res.Cursor
			}
			ar = applyLinewiseOp(res.Op, text, yankPos, res.Range)
		} else {
			ar = applyCharwiseOp(res.Op, text, cursor, res.Range)
		}
		if res.Op == OpChange && res.InsertText != "" {
			return replayInsert(ar, res.InsertText)
		}
		return ar

	case OpOpenBelow:
		ls, le := lineBounds(text, cursor)
		indent := lineIndent(text, ls)
		ins := make([]rune, 0, 1+len(indent))
		ins = append(ins, '\n')
		ins = append(ins, indent...)
		newText := insertSpan(text, le, ins)
		ar := ApplyResult{Text: newText, Cursor: le + len(ins), Insert: true}
		if res.InsertText != "" {
			return replayInsert(ar, res.InsertText)
		}
		return ar

	case OpOpenAbove:
		ls, _ := lineBounds(text, cursor)
		indent := lineIndent(text, ls)
		ins := make([]rune, 0, len(indent)+1)
		ins = append(ins, indent...)
		ins = append(ins, '\n')
		newText := insertSpan(text, ls, ins)
		ar := ApplyResult{Text: newText, Cursor: ls + len(indent), Insert: true}
		if res.InsertText != "" {
			return replayInsert(ar, res.InsertText)
		}
		return ar

	case OpInsertText:
		pos := max(0, min(res.Range.Start, n))
		ins := []rune(res.InsertText)
		newText := insertSpan(text, pos, ins)
		cur := pos
		if len(ins) > 0 {
			cur = ClampNormal(newText, pos+len(ins)-1)
		}
		return ApplyResult{Text: newText, Cursor: cur}

	case OpReplace:
		start, end := clampOrderedRange(res.Range, n)
		if start == end {
			return ApplyResult{Text: text, Cursor: cursor, Empty: true}
		}
		newText := slices.Clone(text)
		changed := false
		for i := start; i < end; i++ {
			if newText[i] != '\n' {
				newText[i] = res.Char
				changed = true
			}
		}
		if !changed {
			return ApplyResult{Text: text, Cursor: cursor, Empty: true}
		}
		return ApplyResult{Text: newText, Cursor: ClampNormal(newText, res.Cursor)}

	case OpJoin:
		return applyJoin(text, cursor, res.Range)

	case OpJoinRaw:
		return applyJoinRaw(text, cursor, res.Range)

	case OpToggleCase, OpLowerCase, OpUpperCase:
		return applyCase(res, text, cursor)

	case OpIndent, OpDedent:
		return applyShift(res, text, cursor, shiftWidth)

	default:
		return ApplyResult{Text: text, Cursor: cursor, Empty: true}
	}
}

// ApplyPaste pastes reg into text at cursor (or replaces res.Range when res.Visual is true).
// For visual paste, ApplyResult.Yanked holds the replaced text; callers should ignore it
// when res.KeepRegister is true (neovim visual P).
func ApplyPaste(res Result, text []rune, cursor int, reg Register) ApplyResult {
	if reg.Text == "" {
		return ApplyResult{Text: text, Cursor: ClampNormal(text, cursor), Empty: true}
	}
	cnt := max(res.Count, 1)
	if res.Visual {
		return applyVisualPaste(res, text, reg, cnt)
	}
	if reg.Type == Linewise {
		body := []rune(repeatLinewiseBody(reg.Text, cnt))
		ls, le := lineBounds(text, cursor)
		if res.Op == OpPasteAfter {
			ins := make([]rune, 0, 1+len(body))
			ins = append(ins, '\n')
			ins = append(ins, body...)
			newText := insertSpan(text, le, ins)
			cur := FirstNonBlank(newText, le+1)
			if res.CursorAfter {
				cur = afterPastedLine(newText, le+1+len(body))
			}
			return ApplyResult{Text: newText, Cursor: ClampNormal(newText, cur)}
		}
		ins := make([]rune, 0, len(body)+1)
		ins = append(ins, body...)
		ins = append(ins, '\n')
		newText := insertSpan(text, ls, ins)
		cur := FirstNonBlank(newText, ls)
		if res.CursorAfter {
			cur = afterPastedLine(newText, ls+len(body))
		}
		return ApplyResult{Text: newText, Cursor: ClampNormal(newText, cur)}
	}

	payload := []rune(strings.Repeat(reg.Text, cnt))
	ls, le := lineBounds(text, cursor)
	insertAt := ClampNormal(text, cursor)
	if res.Op == OpPasteAfter && ls < le {
		insertAt = min(cursor+1, le)
	}
	newText := insertSpan(text, insertAt, payload)
	cur := insertAt
	if res.CursorAfter {
		cur = insertAt + len(payload)
	} else if len(payload) > 0 && !slices.Contains(payload, '\n') {
		cur = insertAt + len(payload) - 1
	}
	return ApplyResult{Text: newText, Cursor: ClampNormal(newText, cur)}
}

func applyVisualPaste(res Result, text []rune, reg Register, cnt int) ApplyResult {
	if res.Range.Linewise {
		var replaced Register
		ls, le := expandLinewiseBounds(text, res.Range)
		if len(text) == 0 {
			replaced = Register{Text: "\n", Type: Linewise}
		} else {
			replaced = Register{Text: string(text[ls:le]) + "\n", Type: Linewise}
		}
		body := []rune(repeatLinewiseBody(reg.Text, cnt))
		newText := replaceSpan(text, ls, le, body)
		cur := FirstNonBlank(newText, ls)
		if res.CursorAfter {
			cur = afterPastedLine(newText, ls+len(body))
		}
		return ApplyResult{
			Text:   newText,
			Cursor: ClampNormal(newText, cur),
			Yanked: replaced,
		}
	}

	start, end := clampOrderedRange(res.Range, len(text))
	var replaced Register
	if start < end {
		replaced = Register{Text: string(text[start:end]), Type: Charwise}
	}
	if reg.Type == Linewise {
		body := repeatLinewiseBody(reg.Text, cnt)
		payload := []rune("\n" + body + "\n")
		newText := replaceSpan(text, start, end, payload)
		cur := FirstNonBlank(newText, start+1)
		if res.CursorAfter {
			cur = afterPastedLine(newText, start+len(payload)-1)
		}
		return ApplyResult{
			Text:   newText,
			Cursor: ClampNormal(newText, cur),
			Yanked: replaced,
		}
	}
	payload := []rune(strings.Repeat(reg.Text, cnt))
	newText := replaceSpan(text, start, end, payload)
	cur := start
	if res.CursorAfter {
		cur = start + len(payload)
	} else if len(payload) > 0 && !slices.Contains(payload, '\n') {
		cur = start + len(payload) - 1
	}
	return ApplyResult{
		Text:   newText,
		Cursor: ClampNormal(newText, cur),
		Yanked: replaced,
	}
}

func afterPastedLine(text []rune, pastedEnd int) int {
	if pastedEnd < len(text) {
		return pastedEnd + 1
	}
	return LineStart(text, pastedEnd)
}

func repeatLinewiseBody(raw string, cnt int) string {
	item := strings.TrimSuffix(raw, "\n")
	return strings.TrimSuffix(strings.Repeat(item+"\n", cnt), "\n")
}

func replaceSpan(text []rune, start, end int, ins []rune) []rune {
	newText := make([]rune, 0, len(text)-(end-start)+len(ins))
	newText = append(newText, text[:start]...)
	newText = append(newText, ins...)
	newText = append(newText, text[end:]...)
	return newText
}

func applyCharwiseOp(op Op, text []rune, pos int, r Range) ApplyResult {
	start, end := clampOrderedRange(r, len(text))
	if start == end {
		if op == OpChange {
			return ApplyResult{Text: text, Cursor: start, Insert: true}
		}
		return ApplyResult{Text: text, Cursor: pos, Empty: true}
	}

	yanked := Register{Text: string(text[start:end]), Type: Charwise}
	switch op {
	case OpDelete:
		newText := deleteSpan(text, start, end)
		return ApplyResult{
			Text:   newText,
			Cursor: ClampNormal(newText, start),
			Yanked: yanked,
		}
	case OpChange:
		newText := deleteSpan(text, start, end)
		return ApplyResult{
			Text:   newText,
			Cursor: min(start, len(newText)),
			Insert: true,
			Yanked: yanked,
		}
	case OpYank:
		return ApplyResult{
			Text:   text,
			Cursor: ClampNormal(text, start),
			Yanked: yanked,
		}
	default:
		return ApplyResult{Text: text, Cursor: pos, Empty: true}
	}
}

func applyLinewiseOp(op Op, text []rune, pos int, r Range) ApplyResult {
	n := len(text)
	if n == 0 {
		if op == OpChange {
			return ApplyResult{
				Text:   text,
				Cursor: 0,
				Insert: true,
				Yanked: Register{Text: "\n", Type: Linewise},
			}
		}
		return ApplyResult{Text: text, Cursor: 0, Empty: true}
	}

	ls, le := expandLinewiseBounds(text, r)
	yanked := Register{Text: string(text[ls:le]) + "\n", Type: Linewise}

	switch op {
	case OpYank:
		return ApplyResult{
			Text:   text,
			Cursor: ClampNormal(text, pos),
			Yanked: yanked,
		}

	case OpDelete:
		if le < n {
			newText := deleteSpan(text, ls, le+1)
			return ApplyResult{
				Text:   newText,
				Cursor: ClampNormal(newText, FirstNonBlank(newText, ls)),
				Yanked: yanked,
			}
		}
		if ls > 0 {
			newText := deleteSpan(text, ls-1, le)
			prevStart := LineStart(newText, ls-1)
			return ApplyResult{
				Text:   newText,
				Cursor: ClampNormal(newText, FirstNonBlank(newText, prevStart)),
				Yanked: yanked,
			}
		}
		return ApplyResult{
			Text:   []rune{},
			Cursor: 0,
			Yanked: yanked,
		}

	case OpChange:
		fnb := ls + len(lineIndent(text, ls))
		newText := deleteSpan(text, fnb, le)
		return ApplyResult{
			Text:   newText,
			Cursor: fnb,
			Insert: true,
			Yanked: yanked,
		}

	default:
		return ApplyResult{Text: text, Cursor: pos, Empty: true}
	}
}

func applyJoin(text []rune, cursor int, r Range) ApplyResult {
	if len(text) == 0 {
		return ApplyResult{Text: text, Cursor: 0, Empty: true}
	}
	ls, le := expandLinewiseBounds(text, r)
	lines := splitRuneLines(text[ls:le])
	if len(lines) <= 1 {
		return ApplyResult{Text: text, Cursor: cursor, Empty: true}
	}

	joined := slices.Clone(lines[0])
	lastJoinPos := ls + len(joined)
	for _, next := range lines[1:] {
		i := 0
		for i < len(next) && isHorizSpace(next[i]) {
			i++
		}
		trimmed := next[i:]
		lastJoinPos = ls + len(joined)
		if len(joined) > 0 && !isHorizSpace(joined[len(joined)-1]) && len(trimmed) > 0 {
			joined = append(joined, ' ')
		}
		joined = append(joined, trimmed...)
	}

	newText := make([]rune, 0, ls+len(joined)+(len(text)-le))
	newText = append(newText, text[:ls]...)
	newText = append(newText, joined...)
	newText = append(newText, text[le:]...)
	return ApplyResult{Text: newText, Cursor: ClampNormal(newText, lastJoinPos)}
}

func applyJoinRaw(text []rune, cursor int, r Range) ApplyResult {
	if len(text) == 0 {
		return ApplyResult{Text: text, Cursor: 0, Empty: true}
	}
	ls, le := expandLinewiseBounds(text, r)
	lines := splitRuneLines(text[ls:le])
	if len(lines) <= 1 {
		return ApplyResult{Text: text, Cursor: cursor, Empty: true}
	}

	joined := slices.Clone(lines[0])
	lastJoinPos := ls + len(joined)
	for _, next := range lines[1:] {
		lastJoinPos = ls + len(joined)
		joined = append(joined, next...)
	}

	newText := make([]rune, 0, ls+len(joined)+(len(text)-le))
	newText = append(newText, text[:ls]...)
	newText = append(newText, joined...)
	newText = append(newText, text[le:]...)
	return ApplyResult{Text: newText, Cursor: ClampNormal(newText, lastJoinPos)}
}

func applyCase(res Result, text []rune, cursor int) ApplyResult {
	n := len(text)
	if n == 0 {
		return ApplyResult{Text: text, Cursor: 0, Empty: true}
	}
	var start, end int
	if res.Range.Linewise {
		start, end = expandLinewiseBounds(text, res.Range)
	} else {
		start, end = clampOrderedRange(res.Range, n)
	}
	if start == end {
		return ApplyResult{Text: text, Cursor: cursor, Empty: true}
	}

	newText := slices.Clone(text)
	for i := start; i < end; i++ {
		r := newText[i]
		switch res.Op {
		case OpToggleCase:
			if unicode.IsUpper(r) {
				newText[i] = unicode.ToLower(r)
			} else if unicode.IsLower(r) {
				newText[i] = unicode.ToUpper(r)
			}
		case OpLowerCase:
			newText[i] = unicode.ToLower(r)
		case OpUpperCase:
			newText[i] = unicode.ToUpper(r)
		}
	}
	newCursor := res.Cursor
	if res.Range.Linewise {
		newCursor = FirstNonBlank(newText, start)
	}
	return ApplyResult{Text: newText, Cursor: ClampNormal(newText, newCursor)}
}

func applyShift(res Result, text []rune, cursor int, shiftWidth int) ApplyResult {
	if len(text) == 0 {
		return ApplyResult{Text: text, Cursor: 0, Empty: true}
	}
	ls, le := expandLinewiseBounds(text, res.Range)
	cnt := max(res.Count, 1)
	lines := splitRuneLines(text[ls:le])
	indentRunes := []rune(strings.Repeat(" ", shiftWidth*cnt))

	outLines := make([][]rune, len(lines))
	for i, line := range lines {
		if res.Op == OpIndent {
			if len(line) == 0 {
				outLines[i] = line
				continue
			}
			buf := make([]rune, 0, len(indentRunes)+len(line))
			buf = append(buf, indentRunes...)
			buf = append(buf, line...)
			outLines[i] = buf
			continue
		}
		trimmed := line
		for range cnt {
			if len(trimmed) == 0 {
				break
			}
			if trimmed[0] == '\t' {
				trimmed = trimmed[1:]
				continue
			}
			removed := 0
			for removed < shiftWidth && len(trimmed) > 0 && trimmed[0] == ' ' {
				trimmed = trimmed[1:]
				removed++
			}
		}
		outLines[i] = trimmed
	}

	body := joinRuneLines(outLines)
	newText := make([]rune, 0, ls+len(body)+(len(text)-le))
	newText = append(newText, text[:ls]...)
	newText = append(newText, body...)
	newText = append(newText, text[le:]...)
	return ApplyResult{Text: newText, Cursor: ClampNormal(newText, FirstNonBlank(newText, ls))}
}

func replayInsert(ar ApplyResult, insertText string) ApplyResult {
	ins := []rune(insertText)
	newText := insertSpan(ar.Text, ar.Cursor, ins)
	cur := ar.Cursor
	if len(ins) > 0 {
		cur = ClampNormal(newText, ar.Cursor+len(ins)-1)
	}
	return ApplyResult{
		Text:   newText,
		Cursor: cur,
		Yanked: ar.Yanked,
	}
}

func expandLinewiseBounds(text []rune, r Range) (int, int) {
	rStart, rEnd := r.Start, r.End
	if rStart > rEnd {
		rStart, rEnd = rEnd, rStart
	}
	ls, _ := lineBounds(text, rStart)
	_, le := lineBounds(text, rEnd)
	return ls, le
}

func clampOrderedRange(r Range, n int) (int, int) {
	start := max(0, min(r.Start, n))
	end := max(0, min(r.End, n))
	if start > end {
		start, end = end, start
	}
	return start, end
}

func deleteSpan(text []rune, start, end int) []rune {
	newText := make([]rune, 0, len(text)-(end-start))
	newText = append(newText, text[:start]...)
	newText = append(newText, text[end:]...)
	return newText
}

func insertSpan(text []rune, pos int, ins []rune) []rune {
	newText := make([]rune, 0, len(text)+len(ins))
	newText = append(newText, text[:pos]...)
	newText = append(newText, ins...)
	newText = append(newText, text[pos:]...)
	return newText
}

func splitRuneLines(s []rune) [][]rune {
	var lines [][]rune
	start := 0
	for i, r := range s {
		if r == '\n' {
			lines = append(lines, s[start:i])
			start = i + 1
		}
	}
	lines = append(lines, s[start:])
	return lines
}

func joinRuneLines(lines [][]rune) []rune {
	total := max(len(lines)-1, 0)
	for _, l := range lines {
		total += len(l)
	}
	out := make([]rune, 0, total)
	for i, l := range lines {
		if i > 0 {
			out = append(out, '\n')
		}
		out = append(out, l...)
	}
	return out
}
