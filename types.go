package motion

// Range represents an interval [Start, End) for operator application.
// Start ≤ End always holds. For forward motions, Start is the cursor
// and End is the motion destination. For backward motions, Start is
// the motion destination and End is the cursor. When Linewise is true,
// operators expand [Start, End] to cover complete lines.
type Range struct {
	Start, End int
	Linewise   bool
}

// RegisterType indicates whether register text is characterwise or linewise.
type RegisterType int

const (
	Charwise RegisterType = iota
	Linewise
)

// Register stores yanked or deleted text alongside its motion type.
type Register struct {
	Text string
	Type RegisterType
}

// Op represents a text operation that can be composed with a motion.
type Op int

const (
	OpNone        Op = iota // no operation (navigation only)
	OpDelete                // d — delete range
	OpChange                // c — delete range and enter insert mode
	OpYank                  // y — yank range to register
	OpOpenBelow             // o — open line below preserving indent
	OpOpenAbove             // O — open line above preserving indent
	OpReplace               // r — replace characters in range with Char
	OpJoin                  // J — join lines in range
	OpJoinRaw               // gJ — join lines without adding or removing spaces
	OpToggleCase            // ~ — toggle case in range
	OpLowerCase             // gu — lowercase range
	OpUpperCase             // gU — uppercase range
	OpIndent                // > — indent lines in range
	OpDedent                // < — dedent lines in range
	OpPasteAfter            // p — paste register after cursor / replace visual selection
	OpPasteBefore           // P — paste register before cursor / replace visual selection keeping register
	OpInsertText            // internal replay op for dot-repeated i/I/a/A
)

// TextObjKind distinguishes inner ("i") from a ("a") text objects.
type TextObjKind int

const (
	TextObjInner TextObjKind = iota
	TextObjA
)

// TextObjDelim identifies a text object by the character used to
// select it after i/a.
type TextObjDelim int

const (
	TextObjWord        TextObjDelim = iota // iw / aw
	TextObjBigWord                         // iW / aW
	TextObjParen                           // i( / a(  or  i) / a)
	TextObjBrace                           // i{ / a{  or  i} / a}
	TextObjBracket                         // i[ / a[  or  i] / a]
	TextObjAngle                           // i< / a<
	TextObjDoubleQuote                     // i" / a"
	TextObjSingleQuote                     // i' / a'
	TextObjBacktick                        // i` / a`
	TextObjTag                             // it / at
	TextObjParagraph                       // ip / ap
)

// ResultKind indicates what action the engine produced.
type ResultKind int

const (
	ResultNone     ResultKind = iota // no-op (digit, unknown key, empty range)
	ResultNavigate                   // just move cursor to new position
	ResultExecute                    // execute operator over range
	ResultCancel                     // cancel pending operation
	ResultInsert                     // enter insert mode at Cursor without mutating text
	ResultUndo                       // undo last Count edits
	ResultRedo                       // redo next Count edits
)

// VisualMode indicates whether the engine is in a visual selection mode.
type VisualMode int

const (
	VisualNone VisualMode = iota // normal mode
	VisualChar                   // v — characterwise visual selection
	VisualLine                   // V — linewise visual selection
)

// Result is the output of the engine after processing a key.
// When Kind is ResultNavigate or ResultInsert, Cursor holds the new position.
// When Kind is ResultExecute, Op, Range, and op-specific fields are set.
type Result struct {
	Kind         ResultKind
	Op           Op
	Range        Range
	Cursor       int
	Insert       bool
	Count        int
	Char         rune
	InsertText   string
	KeepRegister bool
	Visual       bool
	CursorAfter  bool
}

// Key represents a single key press for the composition engine.
// It's a rune but we use a separate type for clarity and to distinguish
// from raw runes in the engine's API.
type Key rune

// Standard keys used in vim composition.
const (
	KeyEnter Key = 13
	KeyCtrlR Key = 18
	KeyEsc   Key = 27
)
