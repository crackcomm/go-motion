package motion

//
// Line motions (0, $, ^, g_)
//
// These operate within the current line of the text buffer. In neovim,
// lines are delimited by \n. We treat the text as a flat []rune where
// each \n separates lines.
//
// Reference: nv_beginline() in normal.c:6053, nv_dollar() in normal.c:3933,
// nv_g_underscore_cmd() in normal.c:5309
//

// lineBounds returns the [start, end) byte-free rune bounds of the line
// containing pos, where end is the index of the terminating '\n' or len(text).
// For a trailing empty line (pos == len(text) && text[len(text)-1] == '\n'),
// both start and end equal len(text). For an empty buffer, returns (0, 0).
func lineBounds(text []rune, pos int) (start, end int) {
	n := len(text)
	if n == 0 {
		return 0, 0
	}
	pos = max(0, min(pos, n))
	if pos == n {
		if text[n-1] == '\n' {
			return n, n
		}
		pos = n - 1
	}

	start = pos
	for start > 0 && text[start-1] != '\n' {
		start--
	}

	end = start
	for end < n && text[end] != '\n' {
		end++
	}
	return start, end
}

// ClampNormal clamps pos to a valid normal-mode cursor position in text.
// A position at len(text) is valid only when text ends with '\n' (representing
// the trailing empty line). A position on the terminating '\n' of a non-empty
// line is pulled back to the last character of that line.
func ClampNormal(text []rune, pos int) int {
	n := len(text)
	if n == 0 {
		return 0
	}
	pos = max(0, pos)
	if pos >= n {
		if text[n-1] == '\n' {
			return n
		}
		return n - 1
	}
	if text[pos] == '\n' && pos > 0 && text[pos-1] != '\n' {
		return pos - 1
	}
	return pos
}

func isHorizSpace(r rune) bool {
	return r == ' ' || r == '\t'
}

// lineIndent returns the leading spaces and tabs of the line starting at lineStart.
func lineIndent(text []rune, lineStart int) []rune {
	n := len(text)
	i := max(0, lineStart)
	start := i
	for i < n && text[i] != '\n' && isHorizSpace(text[i]) {
		i++
	}
	return text[start:i]
}

// LineStart returns the start (column 0) of the line containing pos.
// Implements neovim's "0" motion (beginline(0) in edit.c:2389).
func LineStart(text []rune, pos int) int {
	start, _ := lineBounds(text, pos)
	return start
}

// LineEnd returns the position of the last character on the line containing pos.
// On an empty line, returns the line start (the '\n' or len(text) for a trailing
// empty line).
//
// Implements neovim's "$" motion (nv_dollar() in normal.c:3933).
func LineEnd(text []rune, pos int) int {
	start, end := lineBounds(text, pos)
	if start == end {
		return start
	}
	return end - 1
}

// FirstNonBlank returns the first non-whitespace character on the line
// containing pos. Implements neovim's "^" motion (beginline(BL_WHITE | BL_FIX)).
//
// On an empty line, returns the line start. On a whitespace-only line, returns
// the last character on that line (matching neovim's BL_FIX behavior).
func FirstNonBlank(text []rune, pos int) int {
	start, end := lineBounds(text, pos)
	if start == end {
		return start
	}
	i := start
	for i < end && isHorizSpace(text[i]) {
		i++
	}
	if i == end {
		return end - 1
	}
	return i
}

// LastNonBlank returns the last non-whitespace character on the line
// containing pos. Implements neovim's "g_" motion.
//
// On an empty or whitespace-only line, returns the line start.
func LastNonBlank(text []rune, pos int) int {
	start, end := lineBounds(text, pos)
	if start == end {
		return start
	}
	i := end - 1
	for i > start && isHorizSpace(text[i]) {
		i--
	}
	return i
}

// lineEndExclusive returns the position AFTER the last character on the line
// (i.e., the '\n' position or len(text)).
func lineEndExclusive(text []rune, pos int) int {
	_, end := lineBounds(text, pos)
	return end
}
