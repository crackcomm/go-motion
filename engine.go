package motion

import (
	"math"
	"slices"
	"strconv"
)

// record appends a key to the pending status buffer.
func (e *Engine) record(r rune) {
	e.pending = append(e.pending, r)
}

//
// Composition engine
//
// The engine is a state machine that processes vim normal-mode key
// sequences and produces results. It handles:
//
//   - Simple motions: w, b, e, ge, 0, $, ^, g_, {, }, gg, G, %, f, t, F, T
//   - Operators: d, c, y — composed with motions and text objects
//   - Double-key operators: dd, cc, yy (linewise)
//   - Text objects: iw, aw, iW, aW, i", a", i(, a(, i[, a[, i{, a{, i<, a<,
//                   it, at, ip, ap
//   - Counts: 3w, 5dw, 2di"
//   - G-prefixed: gg, g_, gE, ge
//   - Char search: f, t, F, T, ;, ,
//   - Esc to cancel pending operations
//
// The engine evaluates motions against the text buffer immediately,
// so Process() always returns a complete result or ResultNone.
//
// Usage:
//
//	var e motion.Engine
//	for each keypress {
//	    result := e.Process(text, cursor, key)
//	    switch result.Kind {
//	    case motion.ResultNavigate:
//	        cursor = result.Cursor
//	    case motion.ResultExecute:
//	        ar := motion.ApplyOp(result.Op, text, cursor, result.Range)
//	        text, cursor = ar.Text, ar.Cursor
//	        if result.Insert { enter insert mode }
//	    case motion.ResultCancel:
//	        // clear pending state
//	    }
//	}
//

// motionType identifies a specific vim motion for the engine to resolve.
type motionType int

const (
	motionH       motionType = iota // h — left
	motionJ                         // j — down
	motionK                         // k — up
	motionL                         // l — right
	motionW                         // w — next word start
	motionB                         // b — prev word start
	motionE                         // e — next word end
	motionGe                        // ge — prev word end
	motionBigW                      // W — next WORD start
	motionBigB                      // B — prev WORD start
	motionBigE                      // E — next WORD end
	motionBigGe                     // gE — prev WORD end
	motionZero                      // 0 — line start
	motionDollar                    // $ — line end
	motionCaret                     // ^ — first non-blank
	motionG_                        // g_ — last non-blank
	motionOBrace                    // { — paragraph backward
	motionCBrace                    // } — paragraph forward
	motionGG                        // gg — line 1
	motionG                         // G — last line or line N
	motionPercent                   // % — matching bracket
	motionF                         // f — find char forward
	motionT                         // t — till char forward
	motionBwdF                      // F — find char backward
	motionBwdT                      // T — till char backward
	motionX                         // x — delete char at cursor
	motionXBack                     // X — delete char before cursor
	motionGJ                        // gj — down (charwise with operators)
	motionGK                        // gk — up (charwise with operators)
)

// engineState tracks the current position in a key sequence.
type engineState int

const (
	stIdle    engineState = iota // waiting for first key
	stOp                         // operator (d/c/y/>/</gu/gU) pending, waiting for motion/textobj
	stG                          // g prefix pending
	stTextObj                    // i or a pressed after operator, waiting for delimiter
	stChar                       // f/t/F/T pressed, waiting for target character
	stReplace                    // r pressed, waiting for replacement character
)

// Engine is a vim key sequence composition state machine.
//
// It is stateful across calls: call Process() for each keypress.
// The zero value is ready to use.
type Engine struct {
	state   engineState
	op      Op
	count   int // pre-operator count (e.g. 2 in 2d3w)
	opCount int // post-operator count (e.g. 3 in 2d3w)
	kind    TextObjKind

	// Char search repeat state.
	lastChar rune
	lastDir  int // 1 or -1
	lastTill bool

	// Sticky column for vertical motions (j, k, gg, G).
	hasDesiredCol bool
	desiredCol    int

	// Visual mode state and previous selection for gv.
	visual     VisualMode
	anchor     int
	lastVisual VisualMode
	lastAnchor int
	lastCursor int

	// Dot repeat state.
	cmdKeys    []Key
	replaying  bool
	lastChange recordedChange

	// Pending key buffer for Status() display.
	pending []rune
}

type recordedChange struct {
	valid         bool
	isVisual      bool
	visual        VisualMode
	lineDelta     int
	colDelta      int
	opKey         Key
	extraKey      Key
	origCount     int
	keys          []Key
	isInsertEntry bool
	expectsInsert bool
	insertText    string
}

// FinishInsert records the text typed during the insert session started by
// the most recent change (i, a, I, A, o, O, c, s, S, visual c) for dot repeat.
func (e *Engine) FinishInsert(inserted string) {
	if e.lastChange.valid && e.lastChange.expectsInsert {
		e.lastChange.insertText = inserted
		e.lastChange.expectsInsert = false
	}
}

// Visual returns the current visual mode (VisualNone, VisualChar, or VisualLine).
func (e *Engine) Visual() VisualMode {
	return e.visual
}

// ExitVisual leaves visual mode (if active) without saving it as the last selection.
func (e *Engine) ExitVisual() {
	e.visual = VisualNone
}

// ResetAll clears both pending command state and visual mode state.
func (e *Engine) ResetAll() {
	e.Reset()
	e.visual = VisualNone
	e.ClearDesiredCol()
}

// Selection returns the active visual selection range [Start, End) (or linewise
// bounds when in VisualLine mode). Returns ok=false when not in visual mode.
func (e *Engine) Selection(text []rune, cursor int) (Range, bool) {
	if e.visual == VisualNone {
		return Range{}, false
	}
	n := len(text)
	if n == 0 {
		return Range{Linewise: e.visual == VisualLine}, true
	}
	a := ClampNormal(text, e.anchor)
	c := ClampNormal(text, cursor)
	lo, hi := min(a, c), max(a, c)
	if e.visual == VisualLine {
		ls, _ := lineBounds(text, lo)
		_, le := lineBounds(text, hi)
		return Range{Start: ls, End: le, Linewise: true}, true
	}
	end := hi
	if end < n {
		end++
	}
	return Range{Start: lo, End: end, Linewise: false}, true
}

func (e *Engine) saveAndExitVisual(cursor int) {
	e.lastVisual = e.visual
	e.lastAnchor = e.anchor
	e.lastCursor = cursor
	e.visual = VisualNone
}

// ClearDesiredCol resets the remembered column used by j/k/gg/G.
// Callers should invoke this after external cursor edits (such as leaving insert mode or undo).
func (e *Engine) ClearDesiredCol() {
	e.hasDesiredCol = false
	e.desiredCol = 0
}

func (e *Engine) effectiveCount() int {
	return max(e.count, 1) * max(e.opCount, 1)
}

func (e *Engine) hasExplicitCount() bool {
	return e.count > 0 || e.opCount > 0
}

// Pending returns true if the engine is in the middle of a key sequence
// (count, operator pending, g-prefix, text object, or char search).
// Applications can check this to decide whether to route the next key
// to the engine or handle it directly.
func (e *Engine) Pending() bool {
	return e.state != stIdle || e.count > 0 || e.opCount > 0
}

// Status returns the pending key sequence as typed, for status-line display
// (like neovim's showcmd). Returns empty string when idle.
// Buffer is reused across calls — result is invalidated on next Process call.
func (e *Engine) Status() string {
	return string(e.pending)
}

// Reset clears all pending state, returning the engine to idle.
// Call this when the application handles a non-motion key (like i, a, /).
func (e *Engine) Reset() {
	e.state = stIdle
	e.op = OpNone
	e.count = 0
	e.opCount = 0
	e.kind = TextObjInner
	e.pending = e.pending[:0]
	e.cmdKeys = e.cmdKeys[:0]
}

// Process handles a single keypress and returns the result.
//
// The text buffer and cursor position are needed so the engine can
// evaluate motion ranges immediately. If the sequence is incomplete,
// Result.Kind is ResultNone.
//
// If the engine doesn't understand the key (e.g., 'i' for insert mode),
// it returns ResultNone with no state change. Callers should ignore
// the result and handle the key themselves, or call Reset() first.
//
// Consecutive calls without intermediate Reset() form a single key
// sequence (e.g., "d" + "i" + "\"").
func (e *Engine) Process(text []rune, cursor int, key Key) Result {
	r := rune(key)

	// Handle escape: cancel pending sequence first, otherwise exit visual mode.
	if key == KeyEsc {
		if e.Pending() {
			return e.cancel()
		}
		if e.visual != VisualNone {
			e.saveAndExitVisual(cursor)
			e.Reset()
			return Result{Kind: ResultCancel}
		}
		return e.cancel()
	}

	if !e.replaying && e.visual == VisualNone && !(e.state == stIdle && key == '.') {
		e.cmdKeys = append(e.cmdKeys, key)
	}
	recordedKeys := slices.Clone(e.cmdKeys)

	// Count digits are parsed only in stIdle and stOp (never in stChar,
	// stTextObj, or stG so f0-f9 and d20/2d0 work properly).
	if r >= '0' && r <= '9' {
		switch e.state {
		case stIdle:
			if r != '0' || e.count > 0 {
				e.count = e.count*10 + int(r-'0')
				e.record(r)
				return Result{Kind: ResultNone}
			}
		case stOp:
			if r != '0' || e.opCount > 0 {
				e.opCount = e.opCount*10 + int(r-'0')
				e.record(r)
				return Result{Kind: ResultNone}
			}
		}
	}

	cnt := e.effectiveCount()

	var res Result
	switch e.state {
	case stIdle:
		res = e.handleIdle(text, cursor, r, cnt)

	case stOp:
		res = e.handleOp(text, cursor, r, cnt)

	case stG:
		res = e.handleG(text, cursor, r, cnt)

	case stTextObj:
		res = e.handleTextObj(text, cursor, r)

	case stChar:
		res = e.handleChar(text, cursor, r, cnt)

	case stReplace:
		res = e.handleReplace(text, cursor, r, cnt)
	}

	if !e.replaying && len(recordedKeys) > 0 && !res.Visual {
		if res.Kind == ResultInsert {
			e.lastChange = recordedChange{
				valid:         true,
				keys:          recordedKeys,
				isInsertEntry: true,
				expectsInsert: true,
			}
		} else if res.Kind == ResultExecute && res.Op != OpYank && res.Op != OpNone && res.Op != OpInsertText {
			e.lastChange = recordedChange{
				valid:         true,
				keys:          recordedKeys,
				expectsInsert: res.Insert,
			}
		}
	}

	return res
}

// cancel clears state and returns a Cancel result.
func (e *Engine) cancel() Result {
	e.Reset()
	return Result{Kind: ResultCancel}
}

// ---------------------------------------------------------------------------
// State: idle — waiting for the first key of a sequence
// ---------------------------------------------------------------------------

func (e *Engine) handleIdle(text []rune, cursor int, r rune, cnt int) Result {
	if e.visual != VisualNone {
		return e.handleVisual(text, cursor, r, cnt)
	}
	switch r {
	case 'v':
		e.Reset()
		e.ClearDesiredCol()
		e.visual = VisualChar
		e.anchor = ClampNormal(text, cursor)
		return Result{Kind: ResultNavigate, Cursor: e.anchor}
	case 'V':
		e.Reset()
		e.ClearDesiredCol()
		e.visual = VisualLine
		e.anchor = ClampNormal(text, cursor)
		return Result{Kind: ResultNavigate, Cursor: e.anchor}

	case 'h':
		return e.navigateMotion(text, cursor, motionH, cnt)
	case 'j':
		return e.navigateMotion(text, cursor, motionJ, cnt)
	case 'k':
		return e.navigateMotion(text, cursor, motionK, cnt)
	case 'l':
		return e.navigateMotion(text, cursor, motionL, cnt)

	case 'w':
		return e.navigateMotion(text, cursor, motionW, cnt)
	case 'b':
		return e.navigateMotion(text, cursor, motionB, cnt)
	case 'e':
		return e.navigateMotion(text, cursor, motionE, cnt)
	case 'W':
		return e.navigateMotion(text, cursor, motionBigW, cnt)
	case 'B':
		return e.navigateMotion(text, cursor, motionBigB, cnt)
	case 'E':
		return e.navigateMotion(text, cursor, motionBigE, cnt)

	case '0':
		return e.navigateMotion(text, cursor, motionZero, 0)
	case '$':
		return e.navigateMotion(text, cursor, motionDollar, cnt)
	case '^':
		return e.navigateMotion(text, cursor, motionCaret, cnt)
	case '{':
		return e.navigateMotion(text, cursor, motionOBrace, cnt)
	case '}':
		return e.navigateMotion(text, cursor, motionCBrace, cnt)
	case '%':
		return e.navigateMotion(text, cursor, motionPercent, cnt)

	case 'f':
		e.record('f')
		e.state = stChar
		e.lastDir = 1
		e.lastTill = false
		return Result{Kind: ResultNone}
	case 't':
		e.record('t')
		e.state = stChar
		e.lastDir = 1
		e.lastTill = true
		return Result{Kind: ResultNone}
	case 'F':
		e.record('F')
		e.state = stChar
		e.lastDir = -1
		e.lastTill = false
		return Result{Kind: ResultNone}
	case 'T':
		e.record('T')
		e.state = stChar
		e.lastDir = -1
		e.lastTill = true
		return Result{Kind: ResultNone}

	case ';':
		if e.lastChar == 0 {
			return Result{Kind: ResultNone}
		}
		return e.navigateChar(text, cursor, e.lastChar, e.lastDir, e.lastTill, cnt)

	case ',':
		if e.lastChar == 0 {
			return Result{Kind: ResultNone}
		}
		return e.navigateChar(text, cursor, e.lastChar, -e.lastDir, e.lastTill, cnt)

		// Operators.
	case 'd':
		e.record('d')
		e.state = stOp
		e.op = OpDelete
		return Result{Kind: ResultNone}
	case 'D':
		e.record('D')
		e.op = OpDelete
		return e.execute(text, cursor, motionDollar, cnt)
	case 'c':
		e.record('c')
		e.state = stOp
		e.op = OpChange
		return Result{Kind: ResultNone}
	case 'C':
		e.record('C')
		e.op = OpChange
		return e.execute(text, cursor, motionDollar, cnt)
	case 'y':
		e.record('y')
		e.state = stOp
		e.op = OpYank
		return Result{Kind: ResultNone}
	case 'Y':
		e.record('Y')
		e.op = OpYank
		return e.execute(text, cursor, motionDollar, cnt)

	case 'G':
		// G without count: go to last line.
		// With count: go to that line number.
		if !e.hasExplicitCount() {
			return e.navigateMotion(text, cursor, motionG, 0)
		}
		return e.navigateMotion(text, cursor, motionGG, cnt)

	// G prefix.
	case 'g':
		e.record('g')
		e.state = stG
		return Result{Kind: ResultNone}

	case 'i':
		e.Reset()
		e.ClearDesiredCol()
		return Result{Kind: ResultInsert, Cursor: cursor, Insert: true}
	case 'I':
		e.Reset()
		e.ClearDesiredCol()
		ls, _ := lineBounds(text, cursor)
		return Result{Kind: ResultInsert, Cursor: ls + len(lineIndent(text, ls)), Insert: true}
	case 'a':
		e.Reset()
		e.ClearDesiredCol()
		c := cursor
		if c < len(text) && text[c] != '\n' {
			c++
		}
		return Result{Kind: ResultInsert, Cursor: c, Insert: true}
	case 'A':
		e.Reset()
		e.ClearDesiredCol()
		_, le := lineBounds(text, cursor)
		return Result{Kind: ResultInsert, Cursor: le, Insert: true}
	case 'o':
		e.Reset()
		e.ClearDesiredCol()
		return Result{Kind: ResultExecute, Op: OpOpenBelow, Cursor: cursor, Insert: true}
	case 'O':
		e.Reset()
		e.ClearDesiredCol()
		return Result{Kind: ResultExecute, Op: OpOpenAbove, Cursor: cursor, Insert: true}
	case 's':
		e.Reset()
		e.ClearDesiredCol()
		ls, le := lineBounds(text, cursor)
		if ls == le || cursor >= le {
			return Result{Kind: ResultExecute, Op: OpChange, Range: Range{Start: cursor, End: cursor}, Insert: true}
		}
		return Result{Kind: ResultExecute, Op: OpChange, Range: Range{Start: cursor, End: min(cursor+cnt, le)}, Insert: true}
	case 'S':
		e.ClearDesiredCol()
		return e.lineOp(text, cursor, OpChange, cnt)
	case 'r':
		e.record('r')
		e.state = stReplace
		return Result{Kind: ResultNone}
	case 'J':
		e.Reset()
		e.ClearDesiredCol()
		srcLine := LineStart(text, cursor)
		destLine := moveLineStart(text, cursor, max(cnt-1, 1))
		if destLine == srcLine {
			return Result{Kind: ResultNone}
		}
		_, le := lineBounds(text, destLine)
		return Result{Kind: ResultExecute, Op: OpJoin, Range: Range{Start: srcLine, End: le, Linewise: true}}
	case '~':
		e.Reset()
		e.ClearDesiredCol()
		ls, le := lineBounds(text, cursor)
		if ls == le || cursor >= le {
			return Result{Kind: ResultNone}
		}
		end := min(cursor+cnt, le)
		return Result{Kind: ResultExecute, Op: OpToggleCase, Range: Range{Start: cursor, End: end}, Cursor: min(end, le-1)}
	case '>':
		e.record('>')
		e.state = stOp
		e.op = OpIndent
		return Result{Kind: ResultNone}
	case '<':
		e.record('<')
		e.state = stOp
		e.op = OpDedent
		return Result{Kind: ResultNone}

	case '.':
		overrideCnt := e.count
		e.Reset()
		e.ClearDesiredCol()
		return e.replayLastChange(text, cursor, overrideCnt)
	case 'u':
		e.Reset()
		e.ClearDesiredCol()
		return Result{Kind: ResultUndo, Count: cnt}
	case rune(KeyCtrlR):
		e.Reset()
		e.ClearDesiredCol()
		return Result{Kind: ResultRedo, Count: cnt}
	case 'p':
		e.Reset()
		e.ClearDesiredCol()
		return Result{Kind: ResultExecute, Op: OpPasteAfter, Cursor: cursor, Count: cnt}
	case 'P':
		e.Reset()
		e.ClearDesiredCol()
		return Result{Kind: ResultExecute, Op: OpPasteBefore, Cursor: cursor, Count: cnt}
	case 'x':
		e.Reset()
		e.ClearDesiredCol()
		start, end := lineBounds(text, cursor)
		if start == end || cursor >= end {
			return Result{Kind: ResultNone}
		}
		return Result{Kind: ResultExecute, Op: OpDelete, Range: Range{Start: cursor, End: min(cursor+cnt, end)}}

	case 'X':
		e.Reset()
		e.ClearDesiredCol()
		start, _ := lineBounds(text, cursor)
		if cursor <= start {
			return Result{Kind: ResultNone}
		}
		return Result{Kind: ResultExecute, Op: OpDelete, Range: Range{Start: max(cursor-cnt, start), End: cursor}}
	}
	if e.hasExplicitCount() {
		e.Reset()
	}
	return Result{Kind: ResultNone}
}

// ---------------------------------------------------------------------------
// State: operator pending — waiting for motion or text object
// ---------------------------------------------------------------------------

func (e *Engine) handleOp(text []rune, cursor int, r rune, cnt int) Result {
	switch {
	// Double-key: dd, cc, yy — linewise operation.
	case r == 'd' && e.op == OpDelete:
		return e.lineOp(text, cursor, OpDelete, cnt)

	case r == 'c' && e.op == OpChange:
		return e.lineOp(text, cursor, OpChange, cnt)

	case r == 'y' && e.op == OpYank:
		return e.lineOp(text, cursor, OpYank, cnt)

	case r == '>' && e.op == OpIndent:
		return e.lineOp(text, cursor, OpIndent, cnt)

	case r == '<' && e.op == OpDedent:
		return e.lineOp(text, cursor, OpDedent, cnt)

	case r == '~' && e.op == OpToggleCase:
		return e.lineOp(text, cursor, OpToggleCase, cnt)

	case r == 'u' && e.op == OpLowerCase:
		return e.lineOp(text, cursor, OpLowerCase, cnt)

	case r == 'U' && e.op == OpUpperCase:
		return e.lineOp(text, cursor, OpUpperCase, cnt)

		// Text objects: i/a after operator.
	case r == 'i':
		e.record('i')
		e.state = stTextObj
		e.kind = TextObjInner
		return Result{Kind: ResultNone}
	case r == 'a':
		e.record('a')
		e.state = stTextObj
		e.kind = TextObjA
		return Result{Kind: ResultNone}

		// Motions.
	case r == 'h':
		return e.execute(text, cursor, motionH, cnt)
	case r == 'j':
		return e.execute(text, cursor, motionJ, cnt)
	case r == 'k':
		return e.execute(text, cursor, motionK, cnt)
	case r == 'l':
		return e.execute(text, cursor, motionL, cnt)
	case r == 'w':
		return e.execute(text, cursor, motionW, cnt)
	case r == 'b':
		return e.execute(text, cursor, motionB, cnt)
	case r == 'e':
		return e.execute(text, cursor, motionE, cnt)
	case r == 'W':
		return e.execute(text, cursor, motionBigW, cnt)
	case r == 'B':
		return e.execute(text, cursor, motionBigB, cnt)
	case r == 'E':
		return e.execute(text, cursor, motionBigE, cnt)

	case r == '0':
		return e.execute(text, cursor, motionZero, 0)
	case r == '$':
		return e.execute(text, cursor, motionDollar, cnt)
	case r == '^':
		return e.execute(text, cursor, motionCaret, cnt)
	case r == '{':
		return e.execute(text, cursor, motionOBrace, cnt)
	case r == '}':
		return e.execute(text, cursor, motionCBrace, cnt)
	case r == '%':
		return e.execute(text, cursor, motionPercent, cnt)

	case r == 'G':
		if !e.hasExplicitCount() {
			return e.execute(text, cursor, motionG, 0)
		}
		return e.execute(text, cursor, motionGG, cnt)

		// Char search with operator.
	case r == 'f':
		e.record('f')
		e.state = stChar
		e.lastDir = 1
		e.lastTill = false
		return Result{Kind: ResultNone}
	case r == 't':
		e.record('t')
		e.state = stChar
		e.lastDir = 1
		e.lastTill = true
		return Result{Kind: ResultNone}
	case r == 'F':
		e.record('F')
		e.state = stChar
		e.lastDir = -1
		e.lastTill = false
		return Result{Kind: ResultNone}
	case r == 'T':
		e.record('T')
		e.state = stChar
		e.lastDir = -1
		e.lastTill = true
		return Result{Kind: ResultNone}

	case r == ';':
		if e.lastChar == 0 {
			return Result{Kind: ResultNone}
		}
		return e.executeChar(text, cursor, e.lastChar, e.lastDir, e.lastTill, cnt)

	case r == ',':
		if e.lastChar == 0 {
			return Result{Kind: ResultNone}
		}
		return e.executeChar(text, cursor, e.lastChar, -e.lastDir, e.lastTill, cnt)

	case r == 'g':
		e.record('g')
		e.state = stG
		return Result{Kind: ResultNone}
	}

	return e.cancel()
}

// lineOp executes a linewise operator (dd, cc, yy).
func (e *Engine) lineOp(text []rune, cursor int, op Op, count int) Result {
	n := len(text)
	e.Reset()
	e.ClearDesiredCol()
	if n == 0 {
		if op == OpChange {
			return Result{
				Kind:   ResultExecute,
				Op:     op,
				Range:  Range{Start: 0, End: 0, Linewise: true},
				Insert: true,
			}
		}
		return Result{Kind: ResultNone}
	}

	cursor = max(0, min(cursor, n))
	ls, _ := lineBounds(text, cursor)
	endLine := moveLineStart(text, cursor, max(count, 1)-1)
	_, le := lineBounds(text, endLine)

	return Result{
		Kind:   ResultExecute,
		Op:     op,
		Range:  Range{Start: ls, End: le, Linewise: true},
		Insert: op == OpChange,
	}
}

// ---------------------------------------------------------------------------
// State: g prefix — waiting for the second key of a g-sequence
// ---------------------------------------------------------------------------

func (e *Engine) handleG(text []rune, cursor int, r rune, cnt int) Result {
	switch r {
	case 'g':
		// gg: go to line N (or line 1 if no count), preserving sticky column.
		line := 1
		if e.hasExplicitCount() {
			line = cnt
		}
		if e.op != OpNone {
			return e.execute(text, cursor, motionGG, line)
		}
		pos := e.moveToLineSticky(text, cursor, line)
		e.Reset()
		return Result{Kind: ResultNavigate, Cursor: pos}

	case '_':
		if e.op != OpNone {
			return e.execute(text, cursor, motionG_, cnt)
		}
		return e.navigateMotion(text, cursor, motionG_, cnt)
	case 'E':
		if e.op != OpNone {
			return e.execute(text, cursor, motionBigGe, cnt)
		}
		return e.navigateMotion(text, cursor, motionBigGe, cnt)
	case 'e':
		if e.op != OpNone {
			return e.execute(text, cursor, motionGe, cnt)
		}
		return e.navigateMotion(text, cursor, motionGe, cnt)

	case 'j':
		if e.op != OpNone {
			return e.execute(text, cursor, motionGJ, cnt)
		}
		return e.navigateMotion(text, cursor, motionGJ, cnt)
	case 'k':
		if e.op != OpNone {
			return e.execute(text, cursor, motionGK, cnt)
		}
		return e.navigateMotion(text, cursor, motionGK, cnt)
	case '0':
		if e.op != OpNone {
			return e.execute(text, cursor, motionZero, 0)
		}
		return e.navigateMotion(text, cursor, motionZero, 0)
	case '$':
		if e.op != OpNone {
			return e.execute(text, cursor, motionDollar, cnt)
		}
		return e.navigateMotion(text, cursor, motionDollar, cnt)
	case '^':
		if e.op != OpNone {
			return e.execute(text, cursor, motionCaret, cnt)
		}
		return e.navigateMotion(text, cursor, motionCaret, cnt)
	case 'I':
		if e.op == OpNone && e.visual == VisualNone {
			e.Reset()
			e.ClearDesiredCol()
			return Result{Kind: ResultInsert, Cursor: LineStart(text, cursor), Insert: true}
		}
		return e.cancel()
	case 'J':
		if e.visual != VisualNone {
			lr := visualLineRange(text, e.selectionOrEmpty(text, cursor))
			if LineStart(text, lr.Start) == LineStart(text, lr.End) {
				nextLine := moveLineStart(text, lr.Start, 1)
				if nextLine == LineStart(text, lr.Start) {
					e.saveAndExitVisual(cursor)
					e.Reset()
					e.ClearDesiredCol()
					return Result{Kind: ResultNone}
				}
				_, lr.End = lineBounds(text, nextLine)
			}
			return e.execVisual(text, cursor, 'g', 'J', OpJoinRaw, lr, false, 0)
		}
		if e.op == OpNone {
			e.Reset()
			e.ClearDesiredCol()
			srcLine := LineStart(text, cursor)
			destLine := moveLineStart(text, cursor, max(cnt-1, 1))
			if destLine == srcLine {
				return Result{Kind: ResultNone}
			}
			_, le := lineBounds(text, destLine)
			return Result{Kind: ResultExecute, Op: OpJoinRaw, Range: Range{Start: srcLine, End: le, Linewise: true}}
		}
		return e.cancel()
	case '~':
		if e.visual != VisualNone {
			return e.execVisual(text, cursor, '~', 0, OpToggleCase, e.selectionOrEmpty(text, cursor), false, 0)
		}
		if e.op == OpNone {
			e.record('~')
			e.state = stOp
			e.op = OpToggleCase
			return Result{Kind: ResultNone}
		}
		return e.cancel()
	case 'u':
		if e.visual != VisualNone {
			return e.execVisual(text, cursor, 'g', 'u', OpLowerCase, e.selectionOrEmpty(text, cursor), false, 0)
		}
		if e.op == OpNone {
			e.record('u')
			e.state = stOp
			e.op = OpLowerCase
			return Result{Kind: ResultNone}
		}
		return e.cancel()
	case 'U':
		if e.visual != VisualNone {
			return e.execVisual(text, cursor, 'g', 'U', OpUpperCase, e.selectionOrEmpty(text, cursor), false, 0)
		}
		if e.op == OpNone {
			e.record('U')
			e.state = stOp
			e.op = OpUpperCase
			return Result{Kind: ResultNone}
		}
		return e.cancel()
	case 'p':
		if e.visual != VisualNone {
			return e.execVisual(text, cursor, 'g', 'p', OpPasteAfter, e.selectionOrEmpty(text, cursor), false, cnt)
		}
		if e.op == OpNone {
			e.Reset()
			e.ClearDesiredCol()
			return Result{Kind: ResultExecute, Op: OpPasteAfter, Cursor: cursor, Count: cnt, CursorAfter: true}
		}
		return e.cancel()
	case 'P':
		if e.visual != VisualNone {
			return e.execVisual(text, cursor, 'g', 'P', OpPasteBefore, e.selectionOrEmpty(text, cursor), false, cnt)
		}
		if e.op == OpNone {
			e.Reset()
			e.ClearDesiredCol()
			return Result{Kind: ResultExecute, Op: OpPasteBefore, Cursor: cursor, Count: cnt, CursorAfter: true}
		}
		return e.cancel()
	case 'v':
		if e.op == OpNone && e.visual == VisualNone && e.lastVisual != VisualNone {
			e.visual = e.lastVisual
			e.anchor = ClampNormal(text, e.lastAnchor)
			cur := ClampNormal(text, e.lastCursor)
			e.Reset()
			e.ClearDesiredCol()
			return Result{Kind: ResultNavigate, Cursor: cur}
		}
		return e.cancel()
	}

	return e.cancel()
}

// ---------------------------------------------------------------------------
// State: text object — waiting for delimiter after i/a
// ---------------------------------------------------------------------------

var textObjDelims = map[rune]TextObjDelim{
	'w':  TextObjWord,
	'W':  TextObjBigWord,
	'p':  TextObjParagraph,
	'"':  TextObjDoubleQuote,
	'\'': TextObjSingleQuote,
	'`':  TextObjBacktick,
	'(':  TextObjParen,
	')':  TextObjParen,
	'[':  TextObjBracket,
	']':  TextObjBracket,
	'{':  TextObjBrace,
	'}':  TextObjBrace,
	'<':  TextObjAngle,
	'>':  TextObjAngle,
	't':  TextObjTag,
	'b':  TextObjParen, // ib = inner paren block
	'B':  TextObjBrace, // iB = inner brace block
}

func (e *Engine) handleTextObj(text []rune, cursor int, r rune) Result {
	delim, ok := textObjDelims[r]
	if !ok {
		return e.cancel()
	}

	rng := resolveTextObjRange(text, cursor, e.kind, delim)
	op := e.op
	e.Reset()
	e.ClearDesiredCol()
	if e.visual != VisualNone {
		if rng.Start == rng.End && !rng.Linewise {
			return Result{Kind: ResultNone}
		}
		if rng.Linewise {
			e.visual = VisualLine
		}
		e.anchor = ClampNormal(text, rng.Start)
		return Result{Kind: ResultNavigate, Cursor: ClampNormal(text, max(rng.Start, rng.End-1))}
	}
	if rng.Start == rng.End && !rng.Linewise {
		// Empty range — no-op.
		return Result{Kind: ResultNone}
	}
	return Result{
		Kind:   ResultExecute,
		Op:     op,
		Range:  rng,
		Cursor: rng.Start,
		Insert: op == OpChange,
	}
}

// resolveTextObjRange computes the Range for a text object.
func resolveTextObjRange(text []rune, cursor int, kind TextObjKind, delim TextObjDelim) Range {
	switch delim {
	case TextObjWord:
		if kind == TextObjInner {
			return WordInner(text, cursor)
		}
		return WordA(text, cursor)

	case TextObjBigWord:
		if kind == TextObjInner {
			return BigWordInner(text, cursor)
		}
		return BigWordA(text, cursor)

	case TextObjParagraph:
		if kind == TextObjInner {
			return ParagraphInner(text, cursor)
		}
		return ParagraphA(text, cursor)

	case TextObjDoubleQuote:
		if kind == TextObjInner {
			return QuoteInner(text, cursor, '"')
		}
		return QuoteA(text, cursor, '"')

	case TextObjSingleQuote:
		if kind == TextObjInner {
			return QuoteInner(text, cursor, '\'')
		}
		return QuoteA(text, cursor, '\'')

	case TextObjBacktick:
		if kind == TextObjInner {
			return QuoteInner(text, cursor, '`')
		}
		return QuoteA(text, cursor, '`')

	case TextObjParen:
		if kind == TextObjInner {
			return PairInner(text, cursor, '(', ')')
		}
		return PairA(text, cursor, '(', ')')

	case TextObjBrace:
		if kind == TextObjInner {
			return PairInner(text, cursor, '{', '}')
		}
		return PairA(text, cursor, '{', '}')

	case TextObjBracket:
		if kind == TextObjInner {
			return PairInner(text, cursor, '[', ']')
		}
		return PairA(text, cursor, '[', ']')

	case TextObjAngle:
		if kind == TextObjInner {
			return PairInner(text, cursor, '<', '>')
		}
		return PairA(text, cursor, '<', '>')

	case TextObjTag:
		if kind == TextObjInner {
			return TagInner(text, cursor)
		}
		return TagA(text, cursor)
	}

	return Range{Start: cursor, End: cursor}
}

// ---------------------------------------------------------------------------
// State: char search — waiting for target character
// ---------------------------------------------------------------------------

func (e *Engine) handleChar(text []rune, cursor int, r rune, cnt int) Result {
	ch := r
	e.lastChar = ch

	hasOp := e.op != OpNone

	if hasOp {
		op := e.op
		e.op = OpNone
		rng := resolveCharRange(text, cursor, ch, e.lastDir, e.lastTill, cnt)
		e.Reset()
		return Result{
			Kind:   ResultExecute,
			Op:     op,
			Range:  rng,
			Insert: op == OpChange,
		}
	}

	e.state = stIdle
	return e.navigateChar(text, cursor, ch, e.lastDir, e.lastTill, cnt)
}

func (e *Engine) handleVisual(text []rune, cursor int, r rune, cnt int) Result {
	switch r {
	case 'v':
		if e.visual == VisualChar {
			e.saveAndExitVisual(cursor)
			e.Reset()
			return Result{Kind: ResultCancel}
		}
		e.visual = VisualChar
		e.Reset()
		return Result{Kind: ResultNavigate, Cursor: ClampNormal(text, cursor)}
	case 'V':
		if e.visual == VisualLine {
			e.saveAndExitVisual(cursor)
			e.Reset()
			return Result{Kind: ResultCancel}
		}
		e.visual = VisualLine
		e.Reset()
		return Result{Kind: ResultNavigate, Cursor: ClampNormal(text, cursor)}
	case 'o':
		newAnchor := ClampNormal(text, cursor)
		newCur := ClampNormal(text, e.anchor)
		e.anchor = newAnchor
		e.Reset()
		e.ClearDesiredCol()
		return Result{Kind: ResultNavigate, Cursor: newCur}
	case 'i':
		e.record('i')
		e.state = stTextObj
		e.kind = TextObjInner
		return Result{Kind: ResultNone}
	case 'a':
		e.record('a')
		e.state = stTextObj
		e.kind = TextObjA
		return Result{Kind: ResultNone}

	// Motions keep visual mode active.
	case 'h':
		return e.navigateMotion(text, cursor, motionH, cnt)
	case 'j':
		return e.navigateMotion(text, cursor, motionJ, cnt)
	case 'k':
		return e.navigateMotion(text, cursor, motionK, cnt)
	case 'l':
		return e.navigateMotion(text, cursor, motionL, cnt)
	case 'w':
		return e.navigateMotion(text, cursor, motionW, cnt)
	case 'b':
		return e.navigateMotion(text, cursor, motionB, cnt)
	case 'e':
		return e.navigateMotion(text, cursor, motionE, cnt)
	case 'W':
		return e.navigateMotion(text, cursor, motionBigW, cnt)
	case 'B':
		return e.navigateMotion(text, cursor, motionBigB, cnt)
	case 'E':
		return e.navigateMotion(text, cursor, motionBigE, cnt)
	case '0':
		return e.navigateMotion(text, cursor, motionZero, 0)
	case '$':
		return e.navigateMotion(text, cursor, motionDollar, cnt)
	case '^':
		return e.navigateMotion(text, cursor, motionCaret, cnt)
	case '{':
		return e.navigateMotion(text, cursor, motionOBrace, cnt)
	case '}':
		return e.navigateMotion(text, cursor, motionCBrace, cnt)
	case '%':
		return e.navigateMotion(text, cursor, motionPercent, cnt)
	case 'G':
		if !e.hasExplicitCount() {
			return e.navigateMotion(text, cursor, motionG, 0)
		}
		return e.navigateMotion(text, cursor, motionGG, cnt)
	case 'g':
		e.record('g')
		e.state = stG
		return Result{Kind: ResultNone}
	case 'f':
		e.record('f')
		e.state = stChar
		e.lastDir = 1
		e.lastTill = false
		return Result{Kind: ResultNone}
	case 't':
		e.record('t')
		e.state = stChar
		e.lastDir = 1
		e.lastTill = true
		return Result{Kind: ResultNone}
	case 'F':
		e.record('F')
		e.state = stChar
		e.lastDir = -1
		e.lastTill = false
		return Result{Kind: ResultNone}
	case 'T':
		e.record('T')
		e.state = stChar
		e.lastDir = -1
		e.lastTill = true
		return Result{Kind: ResultNone}
	case ';':
		if e.lastChar == 0 {
			return Result{Kind: ResultNone}
		}
		return e.navigateChar(text, cursor, e.lastChar, e.lastDir, e.lastTill, cnt)
	case ',':
		if e.lastChar == 0 {
			return Result{Kind: ResultNone}
		}
		return e.navigateChar(text, cursor, e.lastChar, -e.lastDir, e.lastTill, cnt)

	// Visual operators.
	case 'd', 'x':
		return e.execVisual(text, cursor, r, 0, OpDelete, e.selectionOrEmpty(text, cursor), false, 0)
	case 'c', 's':
		return e.execVisual(text, cursor, r, 0, OpChange, e.selectionOrEmpty(text, cursor), true, 0)
	case 'y':
		return e.execVisual(text, cursor, r, 0, OpYank, e.selectionOrEmpty(text, cursor), false, 0)
	case 'D', 'X':
		return e.execVisual(text, cursor, r, 0, OpDelete, visualLineRange(text, e.selectionOrEmpty(text, cursor)), false, 0)
	case 'C', 'S':
		return e.execVisual(text, cursor, r, 0, OpChange, visualLineRange(text, e.selectionOrEmpty(text, cursor)), true, 0)
	case 'Y':
		return e.execVisual(text, cursor, r, 0, OpYank, visualLineRange(text, e.selectionOrEmpty(text, cursor)), false, 0)
	case '~':
		return e.execVisual(text, cursor, r, 0, OpToggleCase, e.selectionOrEmpty(text, cursor), false, 0)
	case 'u':
		return e.execVisual(text, cursor, r, 0, OpLowerCase, e.selectionOrEmpty(text, cursor), false, 0)
	case 'U':
		return e.execVisual(text, cursor, r, 0, OpUpperCase, e.selectionOrEmpty(text, cursor), false, 0)
	case '>':
		return e.execVisual(text, cursor, r, 0, OpIndent, visualLineRange(text, e.selectionOrEmpty(text, cursor)), false, cnt)
	case '<':
		return e.execVisual(text, cursor, r, 0, OpDedent, visualLineRange(text, e.selectionOrEmpty(text, cursor)), false, cnt)
	case 'J':
		lr := visualLineRange(text, e.selectionOrEmpty(text, cursor))
		if LineStart(text, lr.Start) == LineStart(text, lr.End) {
			nextLine := moveLineStart(text, lr.Start, 1)
			if nextLine == LineStart(text, lr.Start) {
				e.saveAndExitVisual(cursor)
				e.Reset()
				e.ClearDesiredCol()
				return Result{Kind: ResultNone}
			}
			_, lr.End = lineBounds(text, nextLine)
		}
		return e.execVisual(text, cursor, r, 0, OpJoin, lr, false, 0)
	case 'p':
		rng := e.selectionOrEmpty(text, cursor)
		return e.execVisual(text, cursor, r, 0, OpPasteAfter, rng, false, cnt)
	case 'P':
		rng := e.selectionOrEmpty(text, cursor)
		res := e.execVisual(text, cursor, r, 0, OpPasteBefore, rng, false, cnt)
		return res
	case 'r':
		e.record('r')
		e.state = stReplace
		return Result{Kind: ResultNone}
	}

	if e.hasExplicitCount() {
		e.Reset()
	}
	return Result{Kind: ResultNone}
}

func (e *Engine) selectionOrEmpty(text []rune, cursor int) Range {
	rng, _ := e.Selection(text, cursor)
	return rng
}

func visualLineRange(text []rune, rng Range) Range {
	if len(text) == 0 {
		return Range{Linewise: true}
	}
	if rng.Linewise {
		return rng
	}
	ls := LineStart(text, rng.Start)
	endPos := rng.Start
	if rng.End > rng.Start {
		endPos = rng.End - 1
	}
	_, le := lineBounds(text, endPos)
	return Range{Start: ls, End: le, Linewise: true}
}

func (e *Engine) execVisual(text []rune, cursor int, opKey rune, extraKey rune, op Op, rng Range, insert bool, count int) Result {
	if !e.replaying && op != OpYank && op != OpNone {
		a := ClampNormal(text, e.anchor)
		c := ClampNormal(text, cursor)
		lo, hi := min(a, c), max(a, c)
		loLine, loCol := posLineCol(text, lo)
		hiLine, hiCol := posLineCol(text, hi)
		colDelta := hiCol
		if hiLine == loLine {
			colDelta = hiCol - loCol
		}
		e.lastChange = recordedChange{
			valid:         true,
			isVisual:      true,
			visual:        e.visual,
			lineDelta:     hiLine - loLine,
			colDelta:      colDelta,
			opKey:         Key(opKey),
			extraKey:      Key(extraKey),
			origCount:     count,
			expectsInsert: insert,
		}
	}
	e.saveAndExitVisual(cursor)
	e.Reset()
	e.ClearDesiredCol()
	return Result{
		Kind:         ResultExecute,
		Op:           op,
		Range:        rng,
		Cursor:       rng.Start,
		Insert:       insert,
		Count:        count,
		Char:         extraKey,
		Visual:       true,
		KeepRegister: op == OpPasteBefore,
		CursorAfter:  opKey == 'g' && (op == OpPasteAfter || op == OpPasteBefore),
	}
}

func (e *Engine) handleReplace(text []rune, cursor int, r rune, cnt int) Result {
	if e.visual != VisualNone {
		rng := e.selectionOrEmpty(text, cursor)
		return e.execVisual(text, cursor, 'r', r, OpReplace, rng, false, 0)
	}
	e.Reset()
	e.ClearDesiredCol()
	ls, le := lineBounds(text, cursor)
	if ls == le || cursor+cnt > le {
		return Result{Kind: ResultNone}
	}
	return Result{
		Kind:   ResultExecute,
		Op:     OpReplace,
		Range:  Range{Start: cursor, End: cursor + cnt},
		Char:   r,
		Cursor: cursor + cnt - 1,
	}
}

func posLineCol(text []rune, pos int) (line, col int) {
	p := max(0, min(pos, len(text)))
	for i := range p {
		if text[i] == '\n' {
			line++
			col = 0
		} else {
			col++
		}
	}
	return line, col
}

func (e *Engine) replayLastChange(text []rune, cursor int, overrideCnt int) Result {
	if !e.lastChange.valid {
		return Result{Kind: ResultNone}
	}
	e.replaying = true
	defer func() { e.replaying = false }()

	lc := e.lastChange
	if lc.isVisual {
		cur := ClampNormal(text, cursor)
		_, srcCol := posLineCol(text, cur)
		var endPos int
		if lc.visual == VisualLine {
			delta := lc.lineDelta
			if overrideCnt > 0 {
				delta = overrideCnt - 1
			}
			endPos = moveLineStart(text, cur, delta)
		} else {
			targetLineStart := moveLineStart(text, cur, lc.lineDelta)
			_, targetLineEnd := lineBounds(text, targetLineStart)
			targetCol := lc.colDelta
			if lc.lineDelta == 0 {
				targetCol = srcCol + lc.colDelta
			}
			endPos = ClampNormal(text, min(targetLineStart+targetCol, max(targetLineStart, targetLineEnd-1)))
		}

		e.visual = lc.visual
		e.anchor = cur
		cnt := lc.origCount
		if overrideCnt > 0 {
			cnt = overrideCnt
		}
		if cnt <= 0 {
			cnt = 1
		}
		var res Result
		if lc.opKey == 'r' {
			res = e.handleReplace(text, endPos, rune(lc.extraKey), cnt)
		} else if lc.opKey == 'g' {
			res = e.handleG(text, endPos, rune(lc.extraKey), cnt)
		} else {
			res = e.handleVisual(text, endPos, rune(lc.opKey), cnt)
		}
		if res.Kind == ResultExecute && res.Op == OpChange {
			res.InsertText = lc.insertText
			res.Insert = false
		}
		return res
	}

	if lc.isInsertEntry {
		var res Result
		for _, k := range lc.keys {
			res = e.Process(text, cursor, k)
		}
		if res.Kind != ResultInsert {
			return Result{Kind: ResultNone}
		}
		return Result{
			Kind:       ResultExecute,
			Op:         OpInsertText,
			Range:      Range{Start: res.Cursor, End: res.Cursor},
			Cursor:     res.Cursor,
			InsertText: lc.insertText,
			Insert:     false,
		}
	}

	keys := lc.keys
	if overrideCnt > 0 {
		start := 0
		if len(keys) > 0 && keys[0] >= '1' && keys[0] <= '9' {
			for start < len(keys) && keys[start] >= '0' && keys[start] <= '9' {
				start++
			}
		}
		cntStr := strconv.Itoa(overrideCnt)
		replaced := make([]Key, 0, len(cntStr)+len(keys)-start)
		for _, d := range cntStr {
			replaced = append(replaced, Key(d))
		}
		replaced = append(replaced, keys[start:]...)
		keys = replaced
	}

	var res Result
	for _, k := range keys {
		res = e.Process(text, cursor, k)
	}
	if res.Kind == ResultExecute && res.Insert {
		res.InsertText = lc.insertText
		res.Insert = false
	}
	return res
}

func (e *Engine) moveToLineSticky(text []rune, cursor int, line int) int {
	if len(text) == 0 {
		return 0
	}
	if !e.hasDesiredCol {
		e.desiredCol = max(cursor-LineStart(text, cursor), 0)
		e.hasDesiredCol = true
	}
	var lineStart int
	if line <= 0 {
		lineStart = MoveToEndOfBuffer(text)
	} else {
		lineStart = MoveToLine(text, line)
	}
	return applyDesiredCol(text, lineStart, e.desiredCol)
}

func applyDesiredCol(text []rune, lineStart int, desired int) int {
	if lineStart >= len(text) {
		return len(text)
	}
	lineEnd := LineEnd(text, lineStart)
	maxCol := max(lineEnd-lineStart, 0)
	return ClampNormal(text, lineStart+min(desired, maxCol))
}

// ---------------------------------------------------------------------------
// Navigation result constructors
// ---------------------------------------------------------------------------

func (e *Engine) navigateMotion(text []rune, cursor int, mt motionType, cnt int) Result {
	var pos int
	switch mt {
	case motionJ, motionGJ:
		if !e.hasDesiredCol {
			e.desiredCol = max(cursor-LineStart(text, cursor), 0)
			e.hasDesiredCol = true
		}
		pos = applyDesiredCol(text, moveLineStart(text, cursor, cnt), e.desiredCol)
	case motionK, motionGK:
		if !e.hasDesiredCol {
			e.desiredCol = max(cursor-LineStart(text, cursor), 0)
			e.hasDesiredCol = true
		}
		pos = applyDesiredCol(text, moveLineStart(text, cursor, -cnt), e.desiredCol)
	case motionG:
		pos = e.moveToLineSticky(text, cursor, 0)
	case motionGG:
		pos = e.moveToLineSticky(text, cursor, cnt)
	case motionDollar:
		e.hasDesiredCol = true
		e.desiredCol = math.MaxInt
		pos = resolveMotionPos(text, cursor, mt, cnt)
	default:
		e.ClearDesiredCol()
		pos = resolveMotionPos(text, cursor, mt, cnt)
	}
	pos = ClampNormal(text, pos)
	e.Reset()
	return Result{
		Kind:   ResultNavigate,
		Cursor: pos,
	}
}

func (e *Engine) navigateChar(text []rune, cursor int, ch rune, dir int, till bool, count int) Result {
	pos := resolveCharPos(text, cursor, ch, dir, till, count)
	e.Reset()
	if pos < 0 {
		return Result{Kind: ResultNone}
	}
	e.ClearDesiredCol()
	return Result{
		Kind:   ResultNavigate,
		Cursor: pos,
	}
}

// ---------------------------------------------------------------------------
// Execute result constructors
// ---------------------------------------------------------------------------

func (e *Engine) execute(text []rune, cursor int, mt motionType, count int) Result {
	op := e.op
	rng := resolveMotionRange(text, cursor, op, mt, count)
	e.Reset()
	e.ClearDesiredCol()
	if op == OpIndent || op == OpDedent {
		if !rng.Linewise && rng.Start == rng.End {
			return Result{Kind: ResultNone}
		}
		if !rng.Linewise {
			ls := LineStart(text, rng.Start)
			_, le := lineBounds(text, max(rng.Start, rng.End-1))
			rng = Range{Start: ls, End: le, Linewise: true}
		}
		return Result{Kind: ResultExecute, Op: op, Range: rng, Count: 1}
	}
	if rng.Start == rng.End && !rng.Linewise {
		if op == OpChange && (mt == motionDollar || mt == motionG_) {
			return Result{
				Kind:   ResultExecute,
				Op:     op,
				Range:  rng,
				Insert: true,
			}
		}
		return Result{Kind: ResultNone}
	}
	return Result{
		Kind:   ResultExecute,
		Op:     op,
		Range:  rng,
		Cursor: rng.Start,
		Insert: op == OpChange,
	}
}

func (e *Engine) executeChar(text []rune, cursor int, ch rune, dir int, till bool, count int) Result {
	rng := resolveCharRange(text, cursor, ch, dir, till, count)
	op := e.op
	e.Reset()
	e.ClearDesiredCol()
	if rng.Start == rng.End {
		return Result{Kind: ResultNone}
	}
	return Result{
		Kind:   ResultExecute,
		Op:     op,
		Range:  rng,
		Cursor: rng.Start,
		Insert: op == OpChange,
	}
}

// ---------------------------------------------------------------------------
// Motion position resolution (for navigation)
// ---------------------------------------------------------------------------

func resolveMotionPos(text []rune, cursor int, mt motionType, count int) int {
	switch mt {
	case motionH:
		pos := cursor - count
		start := LineStart(text, cursor)
		return max(pos, start)
	case motionL:
		// If cursor is past the line end (e.g. on a trailing \n
		// that terminates the previous content line), don't move.
		end := LineEnd(text, cursor)
		if cursor > end {
			return cursor
		}
		return min(cursor+count, end)
	case motionJ, motionGJ:
		return moveVertical(text, cursor, count)
	case motionK, motionGK:
		return moveVertical(text, cursor, -count)
	case motionW:
		return NextWordStart(text, cursor, count)
	case motionB:
		return PrevWordStart(text, cursor, count)
	case motionE:
		return NextWordEnd(text, cursor, count)
	case motionGe:
		return PrevWordEnd(text, cursor, count)
	case motionBigW:
		return NextBigwordStart(text, cursor, count)
	case motionBigB:
		return PrevBigwordStart(text, cursor, count)
	case motionBigE:
		return NextBigwordEnd(text, cursor, count)
	case motionBigGe:
		return PrevBigwordEnd(text, cursor, count)
	case motionZero:
		return LineStart(text, cursor)
	case motionDollar:
		if count > 1 {
			pos := moveVertical(text, cursor, count-1)
			if pos == cursor {
				return cursor
			}
			return LineEnd(text, pos)
		}
		return LineEnd(text, cursor)
	case motionCaret:
		return FirstNonBlank(text, cursor)
	case motionG_:
		return LastNonBlank(text, cursor)
	case motionGG:
		return MoveToLine(text, count)
	case motionG:
		return MoveToEndOfBuffer(text)
	case motionOBrace:
		return MoveParagraphBackward(text, cursor, count)
	case motionCBrace:
		return MoveParagraphForward(text, cursor, count)
	case motionPercent:
		pos := MatchBracket(text, cursor)
		if pos < 0 {
			return cursor
		}
		return pos
	}
	return cursor
}

// moveVertical moves the cursor up (negative) or down (positive) by count
// lines, preserving horizontal column as best as possible (same as neovim's
// curs_up/curs_down behavior).
//
// In our flat buffer, lines are separated by \n. Moving up/down means:
//   - Down: find the \n after the current line start, move past it
//   - Up:   find the \n before the current line start, move past it
//
// Column is preserved but clamped to the target line's length.
func moveVertical(text []rune, cursor int, count int) int {
	n := len(text)
	if n == 0 {
		return 0
	}
	if count == 0 {
		return cursor
	}

	lineStart := LineStart(text, cursor)
	col := max(cursor-lineStart, 0)

	if count > 0 {
		for range count {
			// Find the terminator for the current line
			term := lineStart
			for term < n && text[term] != '\n' {
				term++
			}
			// If we're past the end of the buffer, no further lines.
			if term >= n {
				break
			}
			// Next line starts immediately after the terminator.
			// If the buffer ends with \n (term == n-1), this still
			// advances to the trailing empty line.
			lineStart = term + 1
		}
	} else {
		for range -count {
			if lineStart == 0 {
				break // already at first line
			}
			// lineStart-1 is the terminator of the previous line.
			// The start of the previous line is LineStart of its terminator!
			lineStart = LineStart(text, lineStart-1)
		}
	}

	// If we advanced past the buffer end, we're on the trailing empty
	// line. Return n to represent it; callers must handle n as valid
	// when buffer[n-1] == '\n'.
	if lineStart >= n {
		return n
	}

	lineEnd := LineEnd(text, lineStart)

	// maxCol is the length of the line - 1
	// If the line is empty, lineEnd == lineStart, so maxCol = 0.
	// If the line is non-empty, maxCol = lineEnd - lineStart.
	maxCol := lineEnd - lineStart
	targetCol := min(col, maxCol)

	pos := lineStart + targetCol
	if pos >= n {
		pos = n - 1
	}

	return pos
}

// ---------------------------------------------------------------------------
// Char search position resolution (for navigation)
// ---------------------------------------------------------------------------

func moveLineStart(text []rune, cursor int, delta int) int {
	n := len(text)
	if n == 0 {
		return 0
	}
	lineStart := LineStart(text, cursor)
	if delta > 0 {
		for range delta {
			_, term := lineBounds(text, lineStart)
			if term >= n {
				break
			}
			lineStart = term + 1
		}
	} else if delta < 0 {
		for range -delta {
			if lineStart == 0 {
				break
			}
			lineStart = LineStart(text, lineStart-1)
		}
	}
	return lineStart
}

func resolveCharPos(text []rune, cursor int, ch rune, dir int, till bool, count int) int {
	pos := cursor
	for range count {
		var next int
		if dir > 0 {
			if till {
				next = TillNext(text, pos, ch)
			} else {
				next = FindNext(text, pos, ch)
			}
		} else {
			if till {
				next = TillPrev(text, pos, ch)
			} else {
				next = FindPrev(text, pos, ch)
			}
		}
		if next < 0 {
			return -1
		}
		pos = next
	}
	return pos
}

// ---------------------------------------------------------------------------
// Motion range resolution (for operator + motion)
// ---------------------------------------------------------------------------

func resolveMotionRange(text []rune, cursor int, op Op, mt motionType, count int) Range {
	dest := resolveMotionPos(text, cursor, mt, count)

	switch mt {
	case motionGJ, motionGK:
		if LineStart(text, dest) == LineStart(text, cursor) {
			return Range{Start: cursor, End: cursor}
		}
		return rangeFromCursor(text, cursor, dest, false)

	case motionJ:
		srcLine := LineStart(text, cursor)
		destLine := moveLineStart(text, cursor, count)
		if destLine == srcLine {
			return Range{Start: cursor, End: cursor}
		}
		_, le := lineBounds(text, destLine)
		return Range{Start: srcLine, End: le, Linewise: true}

	case motionK:
		srcLine := LineStart(text, cursor)
		destLine := moveLineStart(text, cursor, -count)
		if destLine == srcLine {
			return Range{Start: cursor, End: cursor}
		}
		_, le := lineBounds(text, srcLine)
		return Range{Start: destLine, End: le, Linewise: true}

	case motionGG, motionG:
		srcLine := LineStart(text, cursor)
		destLine := LineStart(text, dest)
		lo, hi := min(srcLine, destLine), max(srcLine, destLine)
		_, le := lineBounds(text, hi)
		return Range{Start: lo, End: le, Linewise: true}

	case motionH, motionL:
		return rangeFromCursor(text, cursor, dest, false)

	case motionW:
		if op == OpChange {
			d, incl := changeWordEnd(text, cursor, count, Classify)
			if incl && d == cursor && cursor < len(text) && text[cursor] != '\n' {
				return Range{Start: cursor, End: cursor + 1}
			}
			return rangeFromCursor(text, cursor, d, incl)
		}
		return rangeFromCursor(text, cursor, nextWordStartOp(text, cursor, count), false)

	case motionBigW:
		if op == OpChange {
			d, incl := changeWordEnd(text, cursor, count, ClassifyBigword)
			if incl && d == cursor && cursor < len(text) && text[cursor] != '\n' {
				return Range{Start: cursor, End: cursor + 1}
			}
			return rangeFromCursor(text, cursor, d, incl)
		}
		return rangeFromCursor(text, cursor, nextBigwordStartOp(text, cursor, count), false)

	case motionB, motionBigB:
		return rangeFromCursor(text, cursor, dest, false)

	case motionE, motionBigE:
		if cursor < len(text) && text[cursor] != '\n' && dest == cursor {
			return Range{Start: cursor, End: cursor + 1}
		}
		return rangeFromCursor(text, cursor, dest, true)

	case motionGe, motionBigGe:
		if dest <= cursor && cursor < len(text) && text[cursor] != '\n' {
			return Range{Start: dest, End: cursor + 1}
		}
		return rangeFromCursor(text, cursor, dest, false)

	case motionZero:
		start := LineStart(text, cursor)
		return Range{Start: start, End: max(start, cursor)}

	case motionCaret:
		target := FirstNonBlank(text, cursor)
		return rangeFromCursor(text, cursor, target, false)

	case motionDollar:
		end := LineEnd(text, cursor)
		if count > 1 {
			srcLine := LineStart(text, cursor)
			destLine := moveLineStart(text, cursor, count-1)
			if destLine == srcLine {
				return Range{Start: cursor, End: cursor}
			}
			end = LineEnd(text, destLine)
		}
		if end < len(text) && text[end] != '\n' {
			end++
		}
		if cursor >= end {
			return Range{Start: cursor, End: cursor}
		}
		return Range{Start: cursor, End: end}

	case motionG_:
		end := LastNonBlank(text, cursor)
		if end == cursor && cursor < len(text) && text[cursor] != '\n' {
			return Range{Start: cursor, End: cursor + 1}
		}
		return rangeFromCursor(text, cursor, end, true)

	case motionOBrace, motionCBrace:
		return rangeFromCursor(text, cursor, dest, false)

	case motionPercent:
		return rangeFromCursor(text, cursor, dest, true)

	case motionF, motionBwdF:
		return rangeFromCursor(text, cursor, dest, true)

	case motionT, motionBwdT:
		return rangeFromCursor(text, cursor, dest, false)

	case motionX:
		return Range{Start: cursor, End: min(cursor+count, len(text))}

	case motionXBack:
		return Range{Start: max(cursor-count, 0), End: cursor}
	}

	return rangeFromCursor(text, cursor, dest, false)
}

// rangeFromCursor returns the operator range for a motion from cursor to dest.
// If inclusive, the range extends one past dest to include it.
func rangeFromCursor(text []rune, cursor int, dest int, inclusive bool) Range {
	if dest == cursor {
		return Range{Start: cursor, End: cursor}
	}

	start, end := min(cursor, dest), max(cursor, dest)
	if inclusive && end < len(text) {
		end++
	}

	return Range{Start: start, End: end}
}

// ---------------------------------------------------------------------------
// Char search range resolution (for operator + f/t/F/T)
// ---------------------------------------------------------------------------

func resolveCharRange(text []rune, cursor int, ch rune, dir int, till bool, count int) Range {
	dest := resolveCharPos(text, cursor, ch, dir, till, count)
	if dest < 0 {
		return Range{Start: cursor, End: cursor}
	}
	// Forward searches (f, t) are inclusive. Backward searches (F, T) are exclusive.
	inclusive := dir > 0
	return rangeFromCursor(text, cursor, dest, inclusive)
}

// ---------------------------------------------------------------------------
// Exported helpers for vim up/down motion (approximate)
// ---------------------------------------------------------------------------

// MoveDown moves the cursor down count lines while preserving column.
func MoveDown(text []rune, cursor, count int) int {
	return moveVertical(text, cursor, count)
}

// MoveUp moves the cursor up count lines while preserving column.
func MoveUp(text []rune, cursor, count int) int {
	return moveVertical(text, cursor, -count)
}
