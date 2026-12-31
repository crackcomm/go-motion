package motion

//
// Operator application
//
// ApplyOp modifies the text buffer by applying an operator over a range.
// It returns the new text, new cursor position, and whether to enter
// insert mode (for OpChange).
//
// The range is always [Start, End) where Start ≤ End.
//
// After deletion, the cursor is placed at the range Start.
// After change, the cursor is placed at the range Start and insert mode
// is requested.
// After yank, the text is returned in the YankText field of the result,
// and cursor stays at its original position.
//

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
	n := len(text)
	if r.Linewise {
		return applyLinewiseOp(op, text, pos, r)
	}

	// Clamp range to valid bounds.
	start := max(0, min(r.Start, n))
	end := max(0, min(r.End, n))
	if start > end {
		start, end = end, start
	}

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

	rStart, rEnd := r.Start, r.End
	if rStart > rEnd {
		rStart, rEnd = rEnd, rStart
	}
	ls, _ := lineBounds(text, rStart)
	_, le := lineBounds(text, rEnd)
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

func deleteSpan(text []rune, start, end int) []rune {
	newText := make([]rune, 0, len(text)-(end-start))
	newText = append(newText, text[:start]...)
	newText = append(newText, text[end:]...)
	return newText
}
