package motion

//
// Text objects (iw, aw, iW, aW, i", a", i', a', i`, a`, i(, a(, i[, a[,
//                i{, a{, i<, a<, it, at, ip, ap)
//
// Reference: nv_object() in normal.c:5757, textobject.c
//

// WordInner returns the range of the word (or horizontal whitespace run) under
// the cursor (iw).
func WordInner(text []rune, pos int) Range {
	return wordTextObj(text, pos, Classify, false)
}

// WordA returns the range of the word under or adjacent to the cursor (aw),
// including trailing horizontal whitespace (or leading if at end of line).
func WordA(text []rune, pos int) Range {
	return wordTextObj(text, pos, Classify, true)
}

// BigWordInner returns the range of the WORD (or whitespace run) under the cursor (iW).
func BigWordInner(text []rune, pos int) Range {
	return wordTextObj(text, pos, ClassifyBigword, false)
}

// BigWordA returns the range of the WORD under or adjacent to the cursor (aW).
func BigWordA(text []rune, pos int) Range {
	return wordTextObj(text, pos, ClassifyBigword, true)
}

func wordTextObj(text []rune, pos int, cf func(rune) Class, aWord bool) Range {
	n := len(text)
	if n == 0 || pos < 0 || pos >= n || text[pos] == '\n' {
		pos = max(0, min(pos, n))
		return Range{Start: pos, End: pos}
	}

	lineStart, lineEnd := lineBounds(text, pos)

	if isHorizSpace(text[pos]) {
		start, end := pos, pos
		for start > lineStart && isHorizSpace(text[start-1]) {
			start--
		}
		for end < lineEnd && isHorizSpace(text[end]) {
			end++
		}
		if !aWord {
			return Range{Start: start, End: end}
		}
		if end < lineEnd {
			cc := cf(text[end])
			for end < lineEnd && cf(text[end]) == cc {
				end++
			}
		} else if start > lineStart {
			cc := cf(text[start-1])
			for start > lineStart && cf(text[start-1]) == cc {
				start--
			}
		}
		return Range{Start: start, End: end}
	}

	cc := cf(text[pos])
	start, end := pos, pos
	for start > lineStart && cf(text[start-1]) == cc {
		start--
	}
	for end < lineEnd && cf(text[end]) == cc {
		end++
	}

	if aWord {
		end2 := end
		for end2 < lineEnd && isHorizSpace(text[end2]) {
			end2++
		}
		if end2 > end {
			return Range{Start: start, End: end2}
		}
		start2 := start
		for start2 > lineStart && isHorizSpace(text[start2-1]) {
			start2--
		}
		return Range{Start: start2, End: end}
	}

	return Range{Start: start, End: end}
}

// QuoteInner returns the range inside the nearest quote pair on the current line.
func QuoteInner(text []rune, pos int, quote rune) Range {
	return quoteTextObj(text, pos, quote, false)
}

// QuoteA returns the range including the nearest quote pair on the current line.
func QuoteA(text []rune, pos int, quote rune) Range {
	return quoteTextObj(text, pos, quote, true)
}

func quoteTextObj(text []rune, pos int, quote rune, aQuote bool) Range {
	n := len(text)
	if n == 0 || pos < 0 || pos >= n {
		return Range{Start: 0, End: 0}
	}

	ls, le := lineBounds(text, pos)
	if ls == le {
		return Range{Start: pos, End: pos}
	}

	var quotes []int
	for i := ls; i < le; i++ {
		if text[i] != quote {
			continue
		}
		bs := 0
		for j := i - 1; j >= ls && text[j] == '\\'; j-- {
			bs++
		}
		if bs%2 == 1 {
			continue
		}
		quotes = append(quotes, i)
	}
	if len(quotes) < 2 {
		return Range{Start: pos, End: pos}
	}

	open, closeIdx := -1, -1
	// Prefer even-indexed (real) pairs enclosing or touching pos.
	for i := 0; i+1 < len(quotes); i += 2 {
		if quotes[i] <= pos && pos <= quotes[i+1] {
			open, closeIdx = quotes[i], quotes[i+1]
			break
		}
	}
	// If cursor is strictly between two paired quotes, neovim selects the gap.
	if open < 0 {
		for i := 1; i+1 < len(quotes); i += 2 {
			if quotes[i] < pos && pos < quotes[i+1] {
				open, closeIdx = quotes[i], quotes[i+1]
				break
			}
		}
	}
	// Otherwise search forward on the current line for the next quote pair.
	if open < 0 {
		for i := 0; i+1 < len(quotes); i += 2 {
			if quotes[i] > pos {
				open, closeIdx = quotes[i], quotes[i+1]
				break
			}
		}
	}
	if open < 0 {
		return Range{Start: pos, End: pos}
	}

	if aQuote {
		return Range{Start: open, End: closeIdx + 1}
	}
	return Range{Start: open + 1, End: closeIdx}
}

// PairInner returns the range inside the nearest matching bracket pair.
func PairInner(text []rune, pos int, open, close rune) Range {
	return pairTextObj(text, pos, open, close, false)
}

// PairA returns the range including the nearest matching bracket pair.
func PairA(text []rune, pos int, open, close rune) Range {
	return pairTextObj(text, pos, open, close, true)
}

func pairTextObj(text []rune, pos int, open, close rune, aPair bool) Range {
	n := len(text)
	if n == 0 || pos < 0 || pos >= n {
		return Range{Start: 0, End: 0}
	}

	type span struct{ open, close int }
	var stack []int
	var pairs []span
	for i, ch := range text {
		switch ch {
		case open:
			stack = append(stack, i)
		case close:
			if len(stack) > 0 {
				op := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				pairs = append(pairs, span{open: op, close: i})
			}
		}
	}

	best := span{open: -1, close: -1}
	for _, p := range pairs {
		if p.open <= pos && pos <= p.close {
			if best.open < 0 || p.close-p.open < best.close-best.open {
				best = p
			}
		}
	}
	if best.open < 0 {
		_, lineEnd := lineBounds(text, pos)
		for _, p := range pairs {
			if p.open > pos && p.open < lineEnd {
				if best.open < 0 || p.open < best.open {
					best = p
				}
			}
		}
	}
	if best.open < 0 {
		return Range{Start: pos, End: pos}
	}

	if aPair {
		return Range{Start: best.open, End: best.close + 1}
	}
	return Range{Start: best.open + 1, End: best.close}
}

// TagInner returns the range inside the nearest HTML/XML tag pair (it).
func TagInner(text []rune, pos int) Range {
	return tagTextObj(text, pos, false)
}

// TagA returns the range including the tag pair and its content (at).
func TagA(text []rune, pos int) Range {
	return tagTextObj(text, pos, true)
}

type parsedTag struct {
	name        string
	start, end  int
	closing     bool
	selfClosing bool
}

func isTagNameDelim(r rune) bool {
	return r == '>' || r == '/' || r == ' ' || r == '\t' || r == '\n' || r == '\r'
}

func parseTag(text []rune, start int) (parsedTag, bool) {
	n := len(text)
	if start >= n || text[start] != '<' || start+1 >= n {
		return parsedTag{}, false
	}

	i := start + 1
	closing := false
	if text[i] == '/' {
		closing = true
		i++
	}
	nameStart := i
	for i < n && !isTagNameDelim(text[i]) {
		i++
	}
	if i == nameStart || i >= n {
		return parsedTag{}, false
	}
	name := string(text[nameStart:i])

	var quote rune
	gt := -1
	for j := i; j < n; j++ {
		ch := text[j]
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			quote = ch
			continue
		}
		if ch == '>' {
			gt = j
			break
		}
	}
	if gt < 0 {
		return parsedTag{}, false
	}

	selfClosing := false
	if !closing {
		k := gt - 1
		for k > i && isHorizSpace(text[k]) {
			k--
		}
		selfClosing = text[k] == '/'
	}
	return parsedTag{
		name:        name,
		start:       start,
		end:         gt + 1,
		closing:     closing,
		selfClosing: selfClosing,
	}, true
}

func tagTextObj(text []rune, pos int, aTag bool) Range {
	n := len(text)
	if n == 0 || pos < 0 || pos >= n {
		return Range{Start: 0, End: 0}
	}

	type tagPair struct{ open, close parsedTag }
	var stack []parsedTag
	var pairs []tagPair

	for i := 0; i < n; {
		if text[i] != '<' {
			i++
			continue
		}
		tag, ok := parseTag(text, i)
		if !ok {
			i++
			continue
		}
		i = tag.end
		if tag.selfClosing {
			continue
		}
		if !tag.closing {
			stack = append(stack, tag)
			continue
		}
		for s := len(stack) - 1; s >= 0; s-- {
			if stack[s].name == tag.name {
				pairs = append(pairs, tagPair{open: stack[s], close: tag})
				stack = stack[:s]
				break
			}
		}
	}

	bestIdx := -1
	for idx, p := range pairs {
		if p.open.start <= pos && pos < p.close.end {
			if bestIdx < 0 || p.close.end-p.open.start < pairs[bestIdx].close.end-pairs[bestIdx].open.start {
				bestIdx = idx
			}
		}
	}
	if bestIdx < 0 {
		return Range{Start: pos, End: pos}
	}

	best := pairs[bestIdx]
	if aTag {
		return Range{Start: best.open.start, End: best.close.end}
	}
	return Range{Start: best.open.end, End: best.close.start}
}

// ParagraphInner returns the linewise range of the current paragraph (ip).
func ParagraphInner(text []rune, pos int) Range {
	return paragraphTextObj(text, pos, false)
}

// ParagraphA returns the linewise range including trailing blank lines (or
// leading blank lines when at the end of the buffer) (ap).
func ParagraphA(text []rune, pos int) Range {
	return paragraphTextObj(text, pos, true)
}

func paragraphTextObj(text []rune, pos int, aParagraph bool) Range {
	n := len(text)
	if n == 0 {
		return Range{Start: 0, End: 0}
	}

	type lineSpan struct{ start, end int }
	var lines []lineSpan
	lineStart := 0
	for i, r := range text {
		if r == '\n' {
			lines = append(lines, lineSpan{start: lineStart, end: i})
			lineStart = i + 1
		}
	}
	lines = append(lines, lineSpan{start: lineStart, end: n})

	ls, _ := lineBounds(text, pos)
	idx := 0
	for i, sp := range lines {
		if sp.start == ls {
			idx = i
			break
		}
	}

	isEmpty := func(i int) bool { return lines[i].start == lines[i].end }
	curEmpty := isEmpty(idx)
	bStart, bEnd := idx, idx
	for bStart > 0 && isEmpty(bStart-1) == curEmpty {
		bStart--
	}
	for bEnd+1 < len(lines) && isEmpty(bEnd+1) == curEmpty {
		bEnd++
	}

	if aParagraph {
		if bEnd+1 < len(lines) {
			for bEnd+1 < len(lines) && isEmpty(bEnd+1) != curEmpty {
				bEnd++
			}
		} else if bStart > 0 {
			for bStart > 0 && isEmpty(bStart-1) != curEmpty {
				bStart--
			}
		}
	}

	return Range{Start: lines[bStart].start, End: lines[bEnd].end, Linewise: true}
}
