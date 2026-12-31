# go-motion

A Vim-style motion, command-composition, and editing library for Go, operating on caller-owned `[]rune` buffers.

## Usage

```go
import "github.com/crackcomm/go-motion"

// Use individual motions directly:
pos := motion.MoveParagraphForward(text, cursor, 1)
pos := motion.NextWordStart(text, cursor, 2)
rng := motion.WordInner(text, cursor)

// Or use the Engine for key sequence composition:
var eng motion.Engine
var result motion.Result
for _, key := range "d2w" {
    result = eng.Process(text, cursor, motion.Key(key))
}
// result.Kind == motion.ResultExecute
// result.Op == motion.OpDelete
// result.Range covers the next 2 words
applied := motion.Apply(result, text, cursor)
text, cursor = applied.Text, applied.Cursor
```

## Package Structure

| File                  | Contents                                                                                            |
| --------------------- | --------------------------------------------------------------------------------------------------- |
| `types.go`            | Core types: `Range`, `Register`, `Op`, `Result`, `Key`, `VisualMode`, `TextObjKind`, `TextObjDelim` |
| `classify.go`         | Character classification (Keyword/NonKeyword/Space/Emoji)                                           |
| `motion_word.go`      | Word motions: `w`, `b`, `e`, `ge` and bigword `W`, `B`, `E`, `gE`                                   |
| `motion_line.go`      | Line motions: `0`, `$`, `^`, `g_`                                                                   |
| `motion_search.go`    | Char search: `f`, `F`, `t`, `T`                                                                     |
| `motion_bracket.go`   | Bracket matching `%`                                                                                |
| `motion_paragraph.go` | Paragraph motions `{`, `}`                                                                          |
| `motion_buffer.go`    | Buffer motions: `gg`, `G`                                                                           |
| `textobj.go`          | Text objects: `iw`/`aw`, `iW`/`aW`, `i"`/`a"`, `i(`/`a(`, `it`/`at`, `ip`/`ap`                      |
| `operators.go`        | Edit operations and helpers: `Apply`, `ApplyOp`, `ApplyPaste`                                       |
| `history.go`          | Undo/redo history using text and cursor snapshots                                                   |
| `engine.go`           | Stateful key-sequence, visual-selection, and repeat engine                                          |

## Motion Functions

All motions follow: `func(text []rune, pos int, count ...int) int`

| Function                | Key             | Description                                  |
| ----------------------- | --------------- | -------------------------------------------- |
| `NextWordStart`         | `w`             | Forward to start of next word                |
| `PrevWordStart`         | `b`             | Backward to start of word                    |
| `NextWordEnd`           | `e`             | Forward to end of word                       |
| `PrevWordEnd`           | `ge`            | Backward to end of previous word             |
| `NextBigwordStart`      | `W`             | Forward to next bigword                      |
| `PrevBigwordStart`      | `B`             | Backward to bigword start                    |
| `NextBigwordEnd`        | `E`             | Forward to bigword end                       |
| `PrevBigwordEnd`        | `gE`            | Backward to bigword end                      |
| `LineStart`             | `0`             | First column of current line                 |
| `LineEnd`               | `$`             | Last column of current line                  |
| `FirstNonBlank`         | `^`             | First non-whitespace of current line         |
| `LastNonBlank`          | `g_`            | Last non-whitespace of current line          |
| `FindNext`              | `f`             | Next char forward on current line            |
| `FindPrev`              | `F`             | Previous char backward on current line       |
| `TillNext`              | `t`             | Before next char forward on current line     |
| `TillPrev`              | `T`             | After previous char backward on current line |
| `MatchBracket`          | `%`             | Matching bracket under cursor                |
| `MoveParagraphForward`  | `}`             | Forward to next paragraph                    |
| `MoveParagraphBackward` | `{`             | Backward to paragraph start                  |
| `MoveToLine`            | `gg`/`{count}G` | Go to line (1-indexed)                       |
| `MoveToEndOfBuffer`     | `G`             | Go to end of buffer                          |

## Text Objects

Text object functions return `Range{start, end}` (exclusive end).

| Function         | Keys                             | Description                                 |
| ---------------- | -------------------------------- | ------------------------------------------- |
| `WordInner`      | `iw`                             | Inner word                                  |
| `WordA`          | `aw`                             | A word (includes trailing whitespace)       |
| `BigWordInner`   | `iW`                             | Inner bigword                               |
| `BigWordA`       | `aW`                             | A bigword                                   |
| `QuoteInner`     | `i"`, `i'`, `` i` ``             | Inside quotes                               |
| `QuoteA`         | `a"`, `a'`, `` a` ``             | Including quotes                            |
| `PairInner`      | `i(`/`ib`, `i[`, `i{`/`iB`, `i<` | Inside pair                                 |
| `PairA`          | `a(`/`ab`, `a[`, `a{`/`aB`, `a<` | Including delimiters                        |
| `TagInner`       | `it`                             | Inside HTML/XML tag                         |
| `TagA`           | `at`                             | Including tag                               |
| `ParagraphInner` | `ip`                             | Current paragraph (no blank lines)          |
| `ParagraphA`     | `ap`                             | Current paragraph (with surrounding blanks) |

## Operators

```go
func ApplyOp(op Op, text []rune, cursor int, r Range) ApplyResult
```

| Op         | Behavior                   | Cursor After   |
| ---------- | -------------------------- | -------------- |
| `OpDelete` | Remove range from text     | At range start |
| `OpChange` | Remove range, enter insert | At range start |
| `OpYank`   | Copy range to Yanked field | Unchanged      |

`ApplyResult` fields: `Text []rune`, `Cursor int`, `Insert bool`, `Yanked Register`, `Empty bool`. `Yanked` includes the text and whether it is characterwise or linewise. The caller handles mode transitions and stores returned registers.

`Apply` also handles opening lines, replacement, joining, case conversion, and indentation. Use `ApplyWithShiftWidth` to choose the indentation width and `ApplyPaste` to apply register-based paste.

## Engine

The `Engine` type composes Vim key sequences against the supplied buffer and cursor, then returns a `Result`. `Apply` and `ApplyPaste` perform edits separately. The engine returns undo/redo requests; `History` stores snapshots for the caller to restore.

- **Idle** — waiting for a command
- **Operator pending** — an operator such as `d`, `c`, `y`, `>`, or `<` is waiting for a motion or text object
- **Text object pending** — received `i` or `a`, waiting for delimiter
- **Char search pending** — received `f`, `F`, `t`, `T`, waiting for target char
- **Replace pending** — received `r`, waiting for the replacement character
- **G prefix** — received `g`, waiting for next key

### Core Composition States

| Input           | Idle                     | Op Pending                   | G Pending             | TextObj Pending  | Char Pending     |
| --------------- | ------------------------ | ---------------------------- | --------------------- | ---------------- | ---------------- |
| `d`,`c`,`y`     | → Op                     | execute double‑op (dd/cc/yy) | → mark                | → mark           | → mark           |
| `i`,`a`         | pass‑through             | → TextObj                    | → TextObj             | —                | —                |
| `G`             | Navigate/Execute         | Execute                      | Navigate/Execute      | —                | —                |
| `f`,`F`,`t`,`T` | → Char                   | → Char                       | → Char                | —                | —                |
| `g`             | → G                      | → G                          | —                     | —                | —                |
| `gg`            | execute gg               | execute gg                   | —                     | —                | —                |
| motion key      | Navigate                 | Execute(op+motion)           | Execute(op+ge/g\_/gE) | —                | —                |
| text obj delim  | —                        | Execute(op+textobj)          | —                     | Navigate/Execute | —                |
| char            | Navigate                 | Execute(op+char)             | —                     | —                | Navigate/Execute |
| `1-9`           | start count              | append count                 | —                     | —                | —                |
| `0`             | LineStart / append count | append count                 | —                     | —                | —                |
| Esc             | Cancel                   | Cancel                       | Cancel                | Cancel           | Cancel           |

### Pending State

```go
eng.Process(text, cursor, motion.Key('d')) // starts an operator
if eng.Pending() {
    // Engine is waiting for the rest of a key sequence.
    // Route subsequent keys to the engine.
}
```

Applications should check `Pending()` before routing a key to the engine — if the engine is idle, the key might be an insert/navigation command that the application should handle directly.

For status-line display (like neovim's `showcmd`), call `Status()`:

```go
eng.Process(text, cursor, motion.Key('d'))
eng.Process(text, cursor, motion.Key('4'))
fmt.Print(eng.Status()) // prints "d4"
```

### Repeat (;, ,)

`;` repeats the last `f`/`F`/`t`/`T` in the same direction. `,` repeats in the opposite direction.

## Character Classification

| Class | Constant     | Examples                              |
| ----- | ------------ | ------------------------------------- |
| 0     | `Space`      | space, tab, newline                   |
| 1     | `NonKeyword` | `.,!?()[]{}` etc.                     |
| 2     | `Keyword`    | letters, digits, `_`, Unicode letters |
| 3     | `Emoji`      | Emoji codepoints                      |

## Unimplemented / Partial

These are tracked as known limitations. Contributions welcome.

| Feature                 | Expected Keys                               | Status          |
| ----------------------- | ------------------------------------------- | --------------- |
| Text object count       | `d2iw`, `c3aw`                              | Not implemented |
| Visual block mode       | `Ctrl-V`                                    | Not implemented |
| Format / filter         | `=`, `!`                                    | Not implemented |
| Replace mode            | `R`                                         | Not implemented |
| Search                  | `/`, `?`, `n`, `N`, `*`, `#`                | Not implemented |
| Screen-position motions | `H`, `M`, `L`                               | Not implemented |
| Scroll                  | `Ctrl-D`, `Ctrl-U`, `Ctrl-F`, `Ctrl-B`, `z` | Not implemented |
| Sentence motions        | `(`, `)`                                    | Not implemented |
| Marks                   | `m`, `'`, `` ` ``                           | Not implemented |
| Named registers         | `"`, `0-9`, `a-z`                           | Not implemented |
| Macros                  | `q`, `@`                                    | Not implemented |

Implemented beyond core motions: `h`/`j`/`k`/`l`, `gj`/`gk`/`g0`/`g$`/`g^`/`gI`, `i`/`I`/`a`/`A`/`o`/`O`/`s`/`S`, `x`/`X`/`D`/`C`/`Y`, `r`, `J`/`gJ`, `~`/`g~`, `gu`/`gU`, `>`/`<`, visual char/line (`v`/`V`/`o`/`gv`, including visual `gu`/`gU`/`g~`/`gJ`/`gp`/`gP`), `p`/`P`/`gp`/`gP` paste with `Register{Text, Type}`, history snapshots and undo/redo (`u`/`Ctrl-r`), sticky column (`curswant`), and dot repeat (`.`).

## Design Notes

- All functions operate on `[]rune` for correct multi-byte handling.
- No global state. `Engine` and `History` hold caller-owned state; keep them per editor/buffer.
- Line motions on `\n`: `LineStart` skips to the next line, `LineEnd` stays on the previous line.
- Paragraphs are separated by blank lines, matching neovim's `findpar()`.
- Bracket matching `%` supports `()`, `[]`, `{}` with nesting tracking.
- `g`-prefixed motions (`ge`, `gE`, `g_`) compose with operators in both Idle and G-pending states.
- `G` in Idle and Op-pending states navigates/executes directly (no `g` prefix needed).
