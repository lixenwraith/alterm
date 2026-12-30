// Package core is the boundary an emulator core is driven through: the bytes a
// program writes go in, and the screen's cells, the rows that changed and the
// bytes that answer the program come out. Nothing crosses it but numbers, cells
// and bytes in the caller's slices, so a core in another language sits behind
// the same calls, altcore.h's in C. doc/core.md is its contract.
package core

import (
	"runtime/debug"

	"github.com/lixenwraith/terminal"
)

// Build is the version of the alterm that this is part of, as its build names it: a tag, or what Go
// makes of the commit's time where that has none. "" is a build that names none.
var Build = func() string {
	const module = "github.com/lixenwraith/alterm"
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	version := ""
	if bi.Main.Path == module {
		version = bi.Main.Version
	}
	for _, d := range bi.Deps {
		if d.Path == module {
			version = d.Version
		}
	}
	if version == "(devel)" {
		return ""
	}
	return version
}()

// Cell is a screen cell, terminal's own: twelve bytes, a rune, two colors and
// the attributes that say how to read them
type Cell = terminal.Cell

// Extra is what a cell holds past its twelve bytes, in a plane beside its row,
// terminal's own: the link it is part of, whose URI Core.Link gives, and its
// underline's color. Zero is nothing.
type Extra = terminal.Extra

// How an Extra's Under is read, by its Kind
const (
	UnderText  = terminal.UnderText  // the underline takes the text's color
	UnderRGB   = terminal.UnderRGB   // Under is the color
	UnderIndex = terminal.UnderIndex // Under.R is a palette index
)

// Concealed is a bit of an Extra's Kind that is the core's and not terminal's: the cell's rune is there and is
// not to be drawn, nor any underline (SGR 8). Whoever hands an Extra on to a terminal takes it out.
const Concealed uint8 = 1 << 2

// A cell's Rune from ClusterFirst on is the number of a grapheme cluster, a rune
// and those that joined it, whose runes Core.Cluster gives. A core numbers its
// clusters in the order it makes them, ClusterMost at most: the numbers terminal
// has past those are a client's own.
const (
	ClusterFirst = terminal.ClusterFirst
	ClusterMost  = terminal.ClusterMost - 1<<10
)

// Form is the version of the form Save gives a core in, which doc/core.md lays out,
// FormLeast the oldest that Load takes, and PartMost the bytes a part has at most. From
// PartLate down are the parts that a core of before there were any does not take, and from
// PartLines down those that came later still.
const (
	Form      = 1
	FormLeast = 1
	PartMost  = 4 << 20
	PartLate  = -1 << 16
	PartLines = -2 << 16
)

// ABI is the version of the boundary in C, which a library answers with: any change to
// altcore.h makes the next
const ABI = 5

// PaletteLen is how many colors Palette gives, and ColorsLen how many a terminal has, as Own
// numbers them: Palette's, those of OSC 12 to 19 from 258 on, the cursor's the first, and those
// of OSC 5 from 266 on
const (
	PaletteLen = 258
	ColorsLen  = 271
)

// Behind is the first row, as Rows numbers them, of the main screen's while the alternate one shows:
// row Behind+y is its row y, and is erased cells while the main one shows
const Behind = 1 << 16

// The selections a program sets, as Clipboard numbers them
const (
	SelClipboard = iota // OSC 52's c, and its selection named by none
	SelPrimary          // its p and s
	Selections
)

// What a program may do with the system's selections, a bit each, as Own tells a core
const (
	MayCopy  uint8 = 1 << iota // put its own there
	MayPaste                   // ask for what is there
)

// The marks a shell prints by OSC 133, as Core.Mark finds them and State has the last
const (
	MarkPrompt uint8 = iota + 1 // A: its prompt begins
	MarkLine                    // B: the command line begins
	MarkOutput                  // C: a command begins, and what it prints
	MarkEnd                     // D: the command ended
	MarkFailed                  // to Core.Mark alone, a MarkEnd that ended a command with a status but 0
)

// MarkMost is how many marks a row holds: one more is dropped
const MarkMost = 255

// LineMost is the bytes of a command's line that is kept: a longer one is not told of
const LineMost = 64 << 10

// Mark is where a shell's mark stands: before cell X of row Y, or with X the width past its
// last; the status that MarkEnd gave, -1 where it gave none; and which command it began or
// ended, by State.Commands as that one began, 0 for none or one not known any more
type Mark struct {
	Y, X, Status int32
	Command      uint32
}

// EditsHeld is how many of the lines that a shell's editor says a core keeps, the last ones
const EditsHeld = 8

// Edit is a line that a shell's editor holds, by State.Edits as it said so, 0 for one the core holds no
// more; Commands as State's was then; the question, 0 to 9, that it answers, -1 where a line begins; and
// its cursor in runes, as the shell has it: LineMost at most, past the line's end or not
type Edit struct {
	N, Commands uint32
	Asked, X    int32
}

// Place is a cell: X of row Y, as Rows numbers them
type Place struct{ Y, X int32 }

// What Where answers
const (
	WhereNone  uint8 = iota // the core knows no row that was that
	WhereFound              // its place now
	WhereMore               // not yet: asked again it goes on from as far as it came
)

// Core is one terminal's parser and screen, with the lines that scrolled off it.
// Rows are numbered from the screen's top row, 0: row -1 is the newest line of
// history, down to -State().History. A Core is not safe for concurrent use.
type Core interface {
	// Feed parses p, what the program wrote, and applies it. p is not kept, and a
	// sequence cut at its end goes on with the next call's bytes.
	Feed(p []byte)

	// Resize makes the screen cols by rows, at least one each
	Resize(cols, rows int)

	// Rows copies n rows from row y on into dst, State().Cols cells each. As in the next three,
	// a row past the screen and history, and off the main screen behind, is blank.
	Rows(dst []Cell, y, n int)

	// Wraps returns, in dst's storage, a bit for each of n rows from row y on whose
	// text goes on in the row below with no line end between: bit i&63 of word
	// i>>6 for row y+i
	Wraps(dst []uint64, y, n int) []uint64

	// Planes returns, in dst's storage, a bit for each of n rows from row y on
	// that may hold an Extra, as Wraps numbers them: a row not marked holds none
	Planes(dst []uint64, y, n int) []uint64

	// Extras copies n rows' extras from row y on into dst, State().Cols each
	Extras(dst []Extra, y, n int)

	// Link appends to dst the URI of link n, nothing where the core holds no
	// link of that number
	Link(dst []byte, n uint32) []byte

	// Cluster appends to dst the runes of cluster n, as UTF-8, nothing where the
	// core made no cluster of that number
	Cluster(dst []byte, n rune) []byte

	// Mark finds the shell's mark of kind that stands nearest to cell x of row y: the last
	// ahead of it where back, else the first behind it
	Mark(kind uint8, y, x int, back bool) (at Mark, ok bool)

	// Dir appends to dst the directory the program told last, OSC 7's URI as it came
	Dir(dst []byte) []byte

	// Line appends to dst the line of command n, a Mark's or State().Commands of the last, as its
	// shell told it: nothing where that told none, or where the core holds it no more. It is a
	// program's bytes, a control character or any other among them.
	Line(dst []byte, n uint32) []byte

	// Edit appends to dst the text of the n-th line that a shell's editor said, by State().Edits, and
	// returns what else that said of it, all 0 where it is none of the last EditsHeld. The text is
	// UTF-8 of LineMost bytes at most with no NUL, any other control character among it: whoever printed it.
	Edit(dst []byte, n uint32) ([]byte, Edit)

	// Where finds cell x of row y of the main screen's and history's, as those were numbered while
	// State().Lines was lines: where a new width has taken its text. It reads as many as rows rows at
	// most, one whose cells it goes through counted as four, and is to be asked again while it answers
	// WhereMore. Of a row that was the screen's it tells where that would be, had nothing been written there since.
	Where(lines uint64, y, x, rows int) (at Place, is uint8)

	// Damage returns, in dst's storage, a bit for each screen row that changed
	// since the last call, and the lines the main screen moved up into history
	// by since then: the bits are the rows as they lie after that move
	Damage(dst []uint64) (rows []uint64, scrolled int)

	// Replies appends to dst the bytes that answer the program, the reports it
	// asked for since the last call
	Replies(dst []byte) []byte

	// State is the screen's size, its cursor and the modes the program set
	State() State

	// Title appends to dst the title the program set
	Title(dst []byte) []byte

	// Palette returns, in dst's storage, the colors the program set: the
	// palette's 256, then the terminal's own foreground and background, each
	// 1<<24 | R<<16 | G<<8 | B where it set one and 0 where it set none
	Palette(dst []uint32) []uint32

	// Own tells the core of the terminal it is shown in, for what a program asks of that: its
	// colors as Palette has them, ColorsLen at most, 0 and those left out for ones not known;
	// and what of MayCopy and MayPaste the program may. Replies has the report of a change of
	// those colors where the program asked to be told of any: the first call is none.
	Own(p []uint32, may uint8)

	// Answer gives the program p, what its question n for a selection asked for, where that is
	// one of the last eight by State().Asks and not answered yet: with none that nothing is there
	Answer(n uint32, p []byte)

	// Clipboard appends to dst what the program last put on selection sel, and
	// returns the State().Copies it was put there at, 0 where it put nothing
	Clipboard(dst []byte, sel int) ([]byte, uint32)

	// Save appends to dst part n, from 0, of what Load makes a core of that goes on as
	// this one does, and nothing past the last part. Behind the last go those from -1 down,
	// what a shell said, behind these those from PartLate down, which commands its marks are of
	// and what the program asked, and last those from PartLines down, the lines of its commands.
	// Each of the three may be left out, with those behind it. It changes nothing.
	Save(dst []byte, n int) []byte

	// Load takes a saved core's parts into one just made, in order, and then an empty
	// one, which says that the last came. It reports whether it could: a core that
	// refused a part, or its end, is to be let go of.
	Load(p []byte) bool
}

// State is what a view and an input encoder read of a core beside its cells.
// It is laid out as its C struct: fixed-width fields and no pointers.
type State struct {
	Cols, Rows       int32
	CursorX, CursorY int32  // within the screen
	History          int32  // lines of history held
	Modes            Mode   // the modes in force
	Lines            uint64 // the screen's top row's line number: row y is line Lines+y

	// Titles set, bells rung, colors set or reset, selections set and clusters
	// made so far
	Titles, Bells, Colors, Copies, Clusters uint32

	// Of what a shell said: the commands begun and the directories told so far, the status
	// of the last command, -1 while it runs and where it was not told, and the last mark
	Commands, Dirs uint32
	Status         int32
	Mark           uint8 // MarkPrompt to MarkEnd, 0 for none yet

	Keys   uint8 // the key protocol's flags in force
	Cursor uint8 // the cursor's shape as DECSCUSR numbers it, 0 the terminal's own

	Asked uint8  // which selection each of the last eight questions was for, the last's the lowest bit: set for the primary
	Asks  uint32 // the questions for a selection so far, but those a program that may not is answered at once

	CursorColor uint32 // the color the program set for the cursor, OSC 12, as Palette has one, 0 for none
	Edits       uint32 // the lines that a shell's editor said it holds so far, which a saved core has none of
}

// Mode is the set of modes a program has turned on
type Mode uint32

const (
	ModeCursorVisible  Mode = 1 << iota // DECTCEM, 25
	ModeAltScreen                       // the alternate screen, 1049
	ModeAppCursor                       // DECCKM, 1: cursor keys as SS3
	ModeAppKeypad                       // DECKPAM
	ModeBracketedPaste                  // 2004
	ModeFocusReports                    // 1004
	ModeMouseClick                      // 1000: presses and releases
	ModeMouseDrag                       // 1002: and moves with a button held
	ModeMouseMotion                     // 1003: and every move
	ModeMouseSGR                        // 1006: reports in SGR's encoding
	ModeSynchronized                    // 2026: an update is open, its frame not yet whole
	ModeReverseScreen                   // DECSCNM, 5: the screen drawn with its colors swapped, its cells as written
)
