// Package wire is the messages a client and the server pass over their socket,
// and their bytes: a frame is a length, a type and a payload. Both ends are one
// user's processes on one machine, so cells and their extras cross as they lie
// in memory; every number beside them is little-endian. doc/wire.md lists the
// messages.
package wire

import (
	"cmp"
	"encoding/binary"
	"errors"
	"math/bits"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// Version is the protocol's, which a Hello carries: the two ends must agree
const Version = 10

// MaxFrame bounds a frame's type and payload, so no peer can ask for more memory, and
// MaxText the bytes of the text a Search looks for. A Tree is held to a frame by the rest: the
// bytes of a name, a program's and a title, those of a directory, and the sessions of a server.
// MaxReport bounds a Report's text, and why an expression is refused.
const (
	MaxFrame    = 16 << 20
	MaxText     = 1 << 10
	MaxReport   = 4 << 10
	MaxName     = 256
	MaxDir      = 1 << 10
	MaxSessions = 1 << 12
	MaxPanes    = 256 // a tab's
	MaxPins     = 10  // the places at which panes are pinned
	MaxAlterm   = 64  // an alterm's version, as its build names it
)

// treeMost is the longest Tree there can be, each session in a tab and a group of its own and
// every text at its most, which a frame holds: this does not compile where one would not
const treeMost = 17 + 2 + 4*MaxPins + MaxSessions*(4+22+MaxName+24+MaxName+46+3*MaxName+MaxDir)
const _ = uint(MaxFrame - treeMost)

// Type is a message's kind, the byte after a frame's length
type Type uint8

const (
	TypeHello  Type = iota + 1 // both ways, first
	TypeAttach                 // to the server, as are those down to List
	TypeDetach
	TypeKill
	TypeResize
	TypeInput
	TypeAck
	TypeHistory
	TypeList
	TypeAttached // to the client, as are the rest
	TypeUpdate
	TypeRows
	TypeTitle
	TypeSessions
	TypeExited
	TypeError
	TypeFetch   // to the server
	TypeFetched // to the client, only in answer to a Fetch
	TypeSearch  // to the server
	TypeFound   // to the client, only in answer to a Search
	TypeWatch   // to the server, as is the next
	TypeChange
	TypeTree // to the client, once it sent a Watch
	TypeMark // to the server, as is the next
	TypeLook
	TypeFacts  // to the client, only in answer to a Look
	TypeColors // to the server
	TypeReport // to the client, as is the next, each only once a Watch asked for it
	TypeAsked
	TypeAnswer // to the server, only in answer to an Asked
	TypeStart  // to the server, as is the next, each of one that shows nothing
	TypeTyped
	TypeWhere // to the server
	TypeLine  // to the client, as is the next, each only once a Watch asked for it
	TypeBecome
)

// Errors a frame or a payload is refused with
var (
	ErrFrame   = errors.New("wire: a frame of no length or no type, or past MaxFrame")
	ErrPayload = errors.New("wire: a payload cut short or of the wrong shape")
	ErrPeer    = errors.New("wire: the peer is no alterm of this version and cell layout")
)

// PeerError is ErrPeer of a Hello that names a version, 0 where it is no alterm's
type PeerError struct{ Version int }

func (PeerError) Error() string        { return ErrPeer.Error() }
func (PeerError) Is(target error) bool { return target == ErrPeer }

// TypeWord is the type of a frame that is no message, whatever the version of those: a
// server is asked by one, in the place of a Hello, to become another binary, and answers by
// one. The two may be of any versions, so its bytes hold still: a word and a text.
const TypeWord Type = 0xff

// Word is what a frame of TypeWord says. One that a peer does not know it refuses.
type Word uint8

const (
	WordBecome  Word = iota + 1 // to a server: become the binary at this path
	WordRefused                 // why it did not
	WordDone                    // what it did

	// Between a server and its stand-in, the new binary run beside it
	WordHere    // the stand-in is there, and speaks this version of the messages
	WordTry     // the cores are saved, for it to load
	WordYours   // it has all that the server hands on, and serves should the new server not
	WordServing // the new server has it all too, and is to serve
	WordServe   // it may: the stand-in leaves

	WordReport  // to a server: what it has to tell of the sessions kept across a start, once; a WordDone answers
	WordClients // to a server: have its clients become the binary at this path; a WordDone says how many do
)

// AppendWord appends to dst the frame that says w and text
func AppendWord(dst []byte, w Word, text string) []byte {
	dst = binary.LittleEndian.AppendUint32(dst, uint32(2+len(mark)+len(text)))
	return append(append(append(append(dst, byte(TypeWord)), mark...), byte(w)), text...)
}

// ParseWord is what a payload of TypeWord says
func ParseWord(payload []byte) (Word, string, error) {
	if len(payload) <= len(mark) || string(payload[:len(mark)]) != mark {
		return 0, "", ErrPayload
	}
	return Word(payload[len(mark)]), string(payload[len(mark)+1:]), nil
}

// mark is what an alterm's Hello and its words start with
const mark = "altm"

// Message is one of the messages below
type Message interface {
	Type() Type
	put(b []byte) []byte
	get(d *dec)
}

// Hello opens a connection each way. Its payload carries a known cell as it lies
// in memory beside the version: a peer that lays cells out otherwise is refused. Alterm
// is the version of the alterm that says it, as Older reads one, "" where its build names
// none; one sent with none says this one's. Behind the first a server says it again as it
// takes another's place, to a client whose Watch asked for that.
type Hello struct{ Alterm string }

// Attach joins this connection to a session, or with Session 0 starts one at its
// Place: Argv in Dir, the user's shell with no Argv. Cols and Rows are the client's
// screen, and N its number for what it asks, 0 for none. Over is the session that a key was
// pressed over by which Argv is run, for that to be told, 0 for none.
type Attach struct {
	Session    uint32
	Cols, Rows int
	Dir        string
	Argv       []string
	N          uint32
	Place
	Over uint32
}

// Place is where a session's pane goes. With a Side it is there of pane To, and takes
// half its room. With none it has a tab of its own, the At-th from 1 of its group's, or
// with 0 the last: group To, or with 0 the one Name names, MainGroup with none, which is
// made where there is none.
type Place struct {
	Side uint8
	To   uint32
	At   int
	Name string
}

// The sides of a pane
const (
	SideLeft uint8 = iota + 1
	SideRight
	SideAbove
	SideBelow
)

// MainGroup names the group of a session started at no Place
const MainGroup = "main"

// Detach takes this connection off a session, which goes on; Kill ends it, and its pane,
// N the client's number for that
type (
	Detach struct{ Session uint32 }
	Kill   struct{ Session, N uint32 }
)

// Resize is the client's screen for a session, which the session takes once that
// client types
type Resize struct {
	Session    uint32
	Cols, Rows int
}

// Start starts a session as its Attach does, of session 0, and joins no one to it: Cols and Rows are
// what it has until a client shows it. With Stay the tab keeps its focus, and the group shows the
// tab it did, where it had one. An Attached answers, or an Error by its N.
type Start struct {
	Attach
	Stay bool
}

// Typed is what a script types in a session, attached to it or not: Text, its bytes as they are,
// and behind it Event, where that is a key or a paste, as an Input's. The session keeps its size,
// and who typed last. It waits a while for a program that has taken nothing, and is then refused.
type Typed struct {
	Session uint32
	Text    string
	Event   terminal.Event
}

// Input is a key, a pointer event, a paste or a focus change for a session's
// program. The server sends it as the modes that program set ask.
type Input struct {
	Session uint32
	Event   terminal.Event
}

// Ack says the client has drawn update Seq: the server sends a session's next
// update only once the one before is acknowledged
type Ack struct{ Session, Seq uint32 }

// History asks for N rows from Row on, as a core numbers them; a Rows answers
type History struct {
	Session uint32
	Row, N  int
}

// List asks for the Sessions
type List struct{}

// Attached answers an Attach with the session joined and its screen's size
type Attached struct {
	Session    uint32
	Cols, Rows int
}

// ModeNoEcho is a bit of an Update's State.Modes that no core has and the server sets: the session's
// terminal reads by the line and shows nothing of what is typed, as where a password is read
const ModeNoEcho core.Mode = 1 << 31

// Update is what changed on a session's screen: the lines it scrolled by, then the rows Dirty marks, with its state and
// the rows that wrap. Row and Extra give a sender each marked row's cells and extras; a receiver calls Apply, and
// ApplyExtras to keep the extras.
type Update struct {
	Session, Seq  uint32
	Scrolled      int
	State         core.State
	Recolored     bool // State's CursorColor is told, else it is the one told last, none yet behind an Attached
	Edited        bool // so are its Edits, to a client that asked for each Line
	Wraps, Dirty  []uint64
	Planes        []uint64 // rows of Dirty that may hold an extra
	Row           func(y int) []core.Cell
	Extra         func(y int) []core.Extra
	cells, extras []byte
}

// Rows is N rows from Row on, Cols cells each, with those that wrap and the
// extras of those Planes marks: History's answer, numbered as the core numbered
// them with Lines sent to history. Cells and Extras, Cols a row, hold them for a
// sender; Copy and CopyExtras hand them to a receiver.
type Rows struct {
	Session       uint32
	Row, Cols     int
	Lines         uint64
	Wraps, Planes []uint64
	Cells         []core.Cell
	Extras        []core.Extra
	cells, extras []byte
}

// Title is the title of the program in front in a session, or of the nearest above it that set one, "" for none
type Title struct {
	Session uint32
	Text    string
}

// Sessions lists the server's sessions
type Sessions struct{ List []Session }

// Session is one entry of Sessions
type Session struct {
	ID         uint32
	Cols, Rows int
	Clients    int
	Title      string
}

// Exited says a session's program ended, with its exit status
type Exited struct {
	Session uint32
	Status  int
}

// Error is why the server refused what a client asked, N the client's number for that, 0
// where it had none
type Error struct {
	Text string
	N    uint32
}

// What a Fetch asks for, and its Fetched holds, by kind
const (
	FetchLink      uint8 = iota + 1 // N a link's number; Data its URI, none where the session holds no such link
	FetchSelection                  // N a selection, as core numbers them; Set the Copies it was put at; Data its text
	FetchColors                     // Set the State's Colors read; Data Palette's 258 colors, four bytes each
	FetchClusters                   // N the first wanted, less core.ClusterFirst; Set the State's Clusters; Data their runes
	FetchLine                       // N a command's number; Data its line as core.Core.Line has it, a program's bytes and no text to draw as it is
)

// MaxClusters bounds a Fetched's clusters in bytes: one holds those from N on that
// fit, each a byte of its length and then its runes, and a client asks on from there
const MaxClusters = 32 << 10

// Fetch asks for one of a session's links, selections, colors, clusters or commands' lines, as
// Kind says
type Fetch struct {
	Session uint32
	Kind    uint8
	N       uint32
}

// Fetched is what a Fetch asked for, and comes only so: N as asked, Set the
// count it was set at where its kind counts, Data its bytes
type Fetched struct {
	Session uint32
	Kind    uint8
	N, Set  uint32
	Data    string
}

// Spot is a cell of a session's, its row as a core numbers it: X its column, or -1 for
// before the row's first cell, and from the session's width on for past its last
type Spot struct{ Row, X int }

// Search asks for the match of Text nearest From: the last that begins before it, Back,
// else the first that begins after it. From's row is numbered as with Lines sent to
// history, and N is the client's number for the search. A client has one at most: a later
// one ends it, and one of no text does that alone, unanswered. With Expr Text is an expression
// of Go's regexp, matched in whole lines.
type Search struct {
	Session, N uint32
	Back, Expr bool
	Lines      uint64
	From       Spot
	Text       string
}

// Found answers the Search N that no later one ended, a Where, and a Mark: where Found is set, with the first cell and the
// last of the match, or a mark's as both, their rows numbered as with Lines sent to history. Where that numbers the lines
// anew since the Search, none was looked for to the end.
type Found struct {
	Session, N  uint32
	Found       bool
	Expr        bool // the text was read as an expression, which a server that knows of none never says
	Cut         bool // a line too long to be read as one was read in parts: a match over a cut in it is not found
	Lines       uint64
	First, Last Spot
	Status      int    // that a core.MarkEnd gave, -1 for any other
	Began, Took int64  // of the command that a mark began or ended, as Command has them, 0 where the server knows of none
	Command     uint32 // and its number, as FetchLine takes it, 0 for none
	Why         string // why the expression was refused, "" for none
}

// Mark asks for the mark of Kind, as core numbers them, that a shell printed nearest to From: the
// last that stands ahead of it, Back, else the first behind it. With core.MarkFailed that is the
// end of a command that failed. From and N are as a Search has them, which this ends none of.
type Mark struct {
	Session, N uint32
	Kind       uint8
	Back       bool
	Lines      uint64
	From       Spot
}

// Where asks where the cell At of a session's main screen and history is, its row numbered as with
// Lines sent to history: a new width may have taken its text to another. A Found answers, by the
// client's number N, with that cell as its first and last; or with none, where history let go of it or
// the session knows of it no more.
type Where struct {
	Session, N uint32
	Lines      uint64
	At         Spot
}

// Look asks for the Facts of a session's pane as they are then, where a Tree tells them once a
// second at most; and with them the color its program set for the cursor, as core has one, and
// its last command's line, a program's bytes as FetchLine has them
type (
	Look  struct{ Session uint32 }
	Facts struct {
		Pane
		CursorColor uint32
		Line        string
	}
)

// Watch asks for the tree whole, and for each change of it from then on, and says what else the client takes
type Watch struct {
	Reports bool // each thing the server has to tell, by a Report
	Answers bool // an Asked, which it answers
	Script  bool // it shows nothing: what it changes makes it no client that typed last, whose sizes a tab takes
	Hellos  bool // a Hello of the server that takes this one's place, which may be another alterm
	Lines   bool // each Line of the sessions it is attached to
	Follows bool // a Become
	Pins    bool // those of the Trees
}

// Become asks a client to become the binary at Path, a whole one, which begins as the client was. The server
// goes on, or is becoming that itself, of which the client's next Hello waits for the end.
type Become struct{ Path string }

// Line is a line that a shell's editor said it holds, as core.Core.Edit has it: the question N, 0 to 9,
// that it answers, -1 where a line begins, its cursor X in runes and its text. Each goes once, in order,
// ahead of the Update whose State counts it, but those that a client is too slow for; and the last one
// behind an attach's first Update, where no command began since. Any program may say one, with any
// control characters in its text but NUL.
type Line struct {
	Session uint32
	N, X    int
	Text    string
}

// Colors are those the client draws in, as core.Core.Own takes them: with them a program that
// asks is answered while this client is the one that typed last
type Colors struct{ Colors []uint32 }

// Report is a thing the server has to tell, of a session or of none, 0, and when it came to be
// so, in nanoseconds since 1970: what a start brought back and what it could not, and since when
// nothing is kept. A client is told each once. One of no time, 0, answers each Watch that asks for
// any with what the server read of its settings (config.Served), and is for no strip to show.
type Report struct {
	Session uint32
	At      int64
	Text    string
}

// Asked is a program's question for the system's selection Sel, as core numbers them, to the
// client that typed last in its session; and Answer, by the question's N, what that selection
// holds, nothing where the client does not say
type (
	Asked struct {
		Session, N uint32
		Sel        uint8
	}
	Answer struct {
		Session, N uint32
		Data       string
	}
)

// Change asks for a change of the tree: what Do says, done to the group, the tab, the pane
// or the split that ID numbers, with what of the rest that takes. N is the client's number
// for it.
type Change struct {
	N, ID uint32
	Do    uint8
	Place
	Shares []uint16
}

// What a Change does, and what it takes beside its ID
const (
	GroupName uint8 = iota + 1 // Name
	GroupMove                  // At, its place among them from 1, or with 0 the last
	GroupEnd
	TabName // Name, "" for none
	TabMove // To and At, as a Place has them
	TabShow
	TabClose
	TabRotate // At, 0 for each pane to the next one's place, or 1 back
	PaneFocus
	PaneFill   // At, 1 for the focus and all its tab's room, or 0 for that no more
	PaneSwap   // To, the pane whose place it takes, and which has its
	PaneSend   // a Place
	SplitShare // Shares, one for each of its parts, which come to Whole
	TabLay     // At, one of the layouts below, and To the pane that LayMain gives its half
	TabSync    // At, 1 for what is typed in one of its panes typed in each, or 0 for that no more
	PanePin    // At, the place from 1 to MaxPins that it is pinned at, no other's from then on, or 0 for none
)

// The layouts of a tab: its panes side by side, or one below another, each of a like share; in rows
// of as many, the last of what is left; and one in the left half, the rest below one another beside it
const (
	LayBeside = iota + 1
	LayBelow
	LayTiled
	LayMain
)

// Whole is what the shares of a split's parts come to
const Whole = 1 << 16

// Tree is the groups, the tabs and the panes, as they are: in answer to a Watch all there
// are, and after it those that changed since the last. One that nothing names any more is
// gone. Apply brings a receiver's copy up to date. Pins is the pane pinned at each of MaxPins places, 0 for
// none, and nil where the client did not ask for them.
type Tree struct {
	N      uint32   // the last of the client's own numbers that is done
	Last   uint32   // the group a client showed last, 0 for none
	Order  []uint32 // every group, in order
	Groups []Group
	Tabs   []Tab
	Panes  []Pane
	Pins   []uint32
}

// Group is a group: its tabs in order, of them the one it shows and the one it showed
// before that, 0 for none
type Group struct {
	ID, Shown, Before uint32
	Name              string
	Tabs              []uint32
}

// Tab is a tab: its name where it was given one, its parts, and of its panes the one with
// the focus, which with Fill has all its room
type Tab struct {
	ID, Focus uint32
	Fill      bool
	Name      string
	Parts     []Part
}

// Part is a part of a tab: a pane by its session's number, or a split by its own with Of
// parts, which follow it, side by side or, Down, one above another. Share is what it has of
// the split it is in, 0 for a tab's first, which is all of it.
type Part struct {
	ID        uint32
	Share, Of uint16
	Down      bool
}

// Past is where the parts of a tab go on behind the one at i and all that is in it
func Past(parts []Part, i int) int {
	for left := 1; left > 0; i++ {
		left += int(parts[i].Of) - 1
	}
	return i
}

// Above is where the split is that the part at i is one of, below 0 for a tab's first
func Above(parts []Part, i int) int {
	up := i - 1
	for up >= 0 && Past(parts, up) <= i {
		up--
	}
	return up
}

// Pane is what the server knows of a session: the program in its foreground, the title that set, the directory it is in,
// and the machine that is on where a shell says that it is another than the server's
type Pane struct {
	ID, Copies                uint32 // and how many selections were set
	Wrote, Rang               bool   // with no client attached it changed a row, or rang
	Ended, Failed             bool   // or its shell's command ended, or did with a status but 0
	Synced                    bool   // what is typed in its tab's other panes is typed there
	Reads, NoEcho             bool   // in Facts alone: a shell reads a line there, and the terminal shows nothing of it (ModeNoEcho)
	Program, Title, Dir, Host string
	Command
}

// Command is what a pane's shell said by its marks: the last of them, as core numbers those, so
// that with core.MarkPrompt or core.MarkLine it is at a prompt, and of the command it began last
// the status, -1 while that runs and where none was told, when it began, in nanoseconds since
// 1970, 0 for none yet, and the nanoseconds it took, 0 while it runs
type Command struct {
	Mark        uint8
	Status      int
	Began, Took int64
}

func (*Hello) Type() Type    { return TypeHello }
func (*Attach) Type() Type   { return TypeAttach }
func (*Detach) Type() Type   { return TypeDetach }
func (*Kill) Type() Type     { return TypeKill }
func (*Resize) Type() Type   { return TypeResize }
func (*Input) Type() Type    { return TypeInput }
func (*Ack) Type() Type      { return TypeAck }
func (*History) Type() Type  { return TypeHistory }
func (*List) Type() Type     { return TypeList }
func (*Attached) Type() Type { return TypeAttached }
func (*Update) Type() Type   { return TypeUpdate }

// Parse reads an update's payload into m, as the package's Parse does, in the
// storage of m's marks: an update parsed into one kept allocates nothing
func (m *Update) Parse(payload []byte) error {
	d := dec{p: payload}
	if m.get(&d); d.err == nil && len(d.p) != 0 {
		d.err = ErrPayload
	}
	return d.err
}
func (*Rows) Type() Type     { return TypeRows }
func (*Title) Type() Type    { return TypeTitle }
func (*Sessions) Type() Type { return TypeSessions }
func (*Exited) Type() Type   { return TypeExited }
func (*Error) Type() Type    { return TypeError }
func (*Fetch) Type() Type    { return TypeFetch }
func (*Fetched) Type() Type  { return TypeFetched }
func (*Search) Type() Type   { return TypeSearch }
func (*Found) Type() Type    { return TypeFound }
func (*Watch) Type() Type    { return TypeWatch }
func (*Change) Type() Type   { return TypeChange }
func (*Tree) Type() Type     { return TypeTree }
func (*Mark) Type() Type     { return TypeMark }
func (*Look) Type() Type     { return TypeLook }
func (*Facts) Type() Type    { return TypeFacts }
func (*Colors) Type() Type   { return TypeColors }
func (*Report) Type() Type   { return TypeReport }
func (*Asked) Type() Type    { return TypeAsked }
func (*Answer) Type() Type   { return TypeAnswer }
func (*Start) Type() Type    { return TypeStart }
func (*Typed) Type() Type    { return TypeTyped }
func (*Where) Type() Type    { return TypeWhere }
func (*Line) Type() Type     { return TypeLine }
func (*Become) Type() Type   { return TypeBecome }

// news makes an empty message of each type
var news = [...]func() Message{
	TypeHello: func() Message { return new(Hello) }, TypeAttach: func() Message { return new(Attach) },
	TypeDetach: func() Message { return new(Detach) }, TypeKill: func() Message { return new(Kill) },
	TypeResize: func() Message { return new(Resize) }, TypeInput: func() Message { return new(Input) },
	TypeAck: func() Message { return new(Ack) }, TypeHistory: func() Message { return new(History) },
	TypeList: func() Message { return new(List) }, TypeAttached: func() Message { return new(Attached) },
	TypeUpdate: func() Message { return new(Update) }, TypeRows: func() Message { return new(Rows) },
	TypeTitle: func() Message { return new(Title) }, TypeSessions: func() Message { return new(Sessions) },
	TypeExited: func() Message { return new(Exited) }, TypeError: func() Message { return new(Error) },
	TypeFetch: func() Message { return new(Fetch) }, TypeFetched: func() Message { return new(Fetched) },
	TypeSearch: func() Message { return new(Search) }, TypeFound: func() Message { return new(Found) },
	TypeWatch: func() Message { return new(Watch) }, TypeChange: func() Message { return new(Change) },
	TypeTree: func() Message { return new(Tree) }, TypeMark: func() Message { return new(Mark) },
	TypeLook: func() Message { return new(Look) }, TypeFacts: func() Message { return new(Facts) },
	TypeColors: func() Message { return new(Colors) }, TypeReport: func() Message { return new(Report) },
	TypeAsked: func() Message { return new(Asked) }, TypeAnswer: func() Message { return new(Answer) },
	TypeStart: func() Message { return new(Start) }, TypeTyped: func() Message { return new(Typed) },
	TypeWhere: func() Message { return new(Where) }, TypeLine: func() Message { return new(Line) },
	TypeBecome: func() Message { return new(Become) },
}

// Append appends m's frame to dst
func Append(dst []byte, m Message) []byte {
	at := len(dst)
	dst = m.put(append(dst, 0, 0, 0, 0, byte(m.Type())))
	binary.LittleEndian.PutUint32(dst[at:], uint32(len(dst)-at-4))
	return dst
}

// Next splits the first frame off buf: its type and payload, and what follows
// it. A type of 0 means buf holds no whole frame yet, a frame of type 0 being
// refused. The payload lies in buf.
func Next(buf []byte) (t Type, payload, rest []byte, err error) {
	if len(buf) < 4 {
		return 0, nil, buf, nil
	}
	n := int(binary.LittleEndian.Uint32(buf))
	if n < 1 || n > MaxFrame || len(buf) > 4 && buf[4] == 0 {
		return 0, nil, buf, ErrFrame
	}
	if len(buf) < 4+n {
		return 0, nil, buf, nil
	}
	return Type(buf[4]), buf[5 : 4+n], buf[4+n:], nil
}

// Parse is the message of type t that payload holds. An Update's and a Rows'
// cells and extras stay in payload, to be copied out while it is valid.
func Parse(t Type, payload []byte) (Message, error) {
	if int(t) >= len(news) || news[t] == nil {
		return nil, ErrPayload
	}
	m, d := news[t](), dec{p: payload}
	if m.get(&d); d.err != nil || len(d.p) != 0 {
		if d.err == nil {
			d.err = ErrPayload
		}
		return nil, d.err
	}
	return m, nil
}

// cellSize and extraSize are a cell's bytes and an extra's, and probe and
// probeExtra one whose every byte differs
const cellSize, extraSize = int(unsafe.Sizeof(core.Cell{})), int(unsafe.Sizeof(core.Extra{}))

var (
	probe      = [1]core.Cell{{Rune: 0x01020304, Fg: color.RGB{R: 5, G: 6, B: 7}, Bg: color.RGB{R: 8, G: 9, B: 10}, Attrs: 0x0b0c}}
	probeExtra = [1]core.Extra{{Link: 0x0d0e0f10, Under: color.RGB{R: 0x11, G: 0x12, B: 0x13}, Kind: 0x14}}
)

// cellBytes is cells as the bytes they lie in
func cellBytes(cells []core.Cell) []byte {
	return unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(cells))), len(cells)*cellSize)
}

// extraBytes is extras as the bytes they lie in
func extraBytes(extras []core.Extra) []byte {
	return unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(extras))), len(extras)*extraSize)
}

func u16(b []byte, v int) []byte    { return binary.LittleEndian.AppendUint16(b, uint16(v)) }
func u32(b []byte, v uint32) []byte { return binary.LittleEndian.AppendUint32(b, v) }
func i32(b []byte, v int) []byte    { return binary.LittleEndian.AppendUint32(b, uint32(int32(v))) }

func u64(b []byte, v uint64) []byte { return binary.LittleEndian.AppendUint64(b, v) }
func spot(b []byte, s Spot) []byte  { return i32(i32(b, s.Row), s.X) }

func flag(b []byte, set bool) []byte {
	if set {
		return append(b, 1)
	}
	return append(b, 0)
}

func str(b []byte, s string) []byte { return append(u32(b, uint32(len(s))), s...) }

func words(b []byte, w []uint64) []byte {
	b = u16(b, len(w))
	for _, v := range w {
		b = binary.LittleEndian.AppendUint64(b, v)
	}
	return b
}

// dec reads a payload's fields in order; past its end every read is zero and
// err is set
type dec struct {
	p   []byte
	err error
}

func (d *dec) take(n int) []byte {
	if n < 0 || n > len(d.p) {
		d.err, d.p = ErrPayload, nil
		return nil
	}
	b := d.p[:n]
	d.p = d.p[n:]
	return b
}

func (d *dec) u8() uint8 {
	if b := d.take(1); b != nil {
		return b[0]
	}
	return 0
}

func (d *dec) u16() int {
	if b := d.take(2); b != nil {
		return int(binary.LittleEndian.Uint16(b))
	}
	return 0
}

func (d *dec) u32() uint32 {
	if b := d.take(4); b != nil {
		return binary.LittleEndian.Uint32(b)
	}
	return 0
}

func (d *dec) u64() uint64 {
	if b := d.take(8); b != nil {
		return binary.LittleEndian.Uint64(b)
	}
	return 0
}

func (d *dec) i32() int    { return int(int32(d.u32())) }
func (d *dec) flag() bool  { return d.u8() != 0 }
func (d *dec) spot() Spot  { return Spot{Row: d.i32(), X: d.i32()} }
func (d *dec) str() string { return string(d.take(int(d.u32()))) }

// words reads n words into dst's storage
func (d *dec) words(dst []uint64) []uint64 {
	n := d.u16()
	if 8*n > len(d.p) {
		d.take(8 * n)
		return nil
	}
	w := slices.Grow(dst[:0], n)[:n]
	for i := range w {
		w[i] = d.u64()
	}
	return w
}

// ids puts numbers behind their count
func ids(b []byte, v []uint32) []byte {
	b = u16(b, len(v))
	for _, n := range v {
		b = u32(b, n)
	}
	return b
}

func (d *dec) ids() (v []uint32) {
	for n := d.u16(); n > 0 && d.err == nil; n-- {
		v = append(v, d.u32())
	}
	return v
}

func place(b []byte, p Place) []byte { return str(u16(u32(append(b, p.Side), p.To), p.At), p.Name) }

func (d *dec) place() Place {
	return Place{Side: d.u8(), To: d.u32(), At: d.u16(), Name: d.line(MaxName)}
}

// line is a text that a line can hold, most bytes at most: any other is refused
func (d *dec) line(most int) string {
	s := d.str()
	if len(s) > most || !utf8.ValidString(s) || strings.ContainsFunc(s, unicode.IsControl) {
		d.err = ErrPayload
	}
	return s
}

func (m *Hello) put(b []byte) []byte {
	return str(append(append(u16(append(b, mark...), Version), cellBytes(probe[:])...), extraBytes(probeExtra[:])...), cmp.Or(m.Alterm, alterm))
}

func (m *Hello) get(d *dec) {
	version := 0
	if string(d.take(len(mark))) == mark {
		version = d.u16()
	}
	if version != Version || string(d.take(cellSize)) != string(cellBytes(probe[:])) || string(d.take(extraSize)) != string(extraBytes(probeExtra[:])) {
		d.p, d.err = nil, PeerError{version}
		return
	}
	m.Alterm = d.line(MaxAlterm)
}

// alterm is this one's version, less one that no Hello holds
var alterm = func() string {
	if len(core.Build) > MaxAlterm {
		return ""
	}
	return core.Build
}()

// Same is whether alterms a and b are one, as far as their builds' names tell: one that names no commit, or of files
// changed since, may be another whatever that is
func Same(a, b string) bool {
	return a == b && strings.Contains(a, "+") && !strings.HasSuffix(a, "dirty")
}

// Older is whether alterm a was made before b, each by the version its build names, in semantic versioning's order: one
// of before v0.55.0 has that which Go gives a commit without a tag, by its time. Of one version the commits' times
// tell. One that names none is neither older nor newer than any.
func Older(a, b string) bool {
	x, preA, okA := release(a)
	y, preB, okB := release(b)
	if okA && okB && x == y && preA == preB {
		_, a, _ = strings.Cut(a, "+")
		_, b, _ = strings.Cut(b, "+")
		a, _, _ = strings.Cut(a, ".")
		b, _, _ = strings.Cut(b, ".")
		return len(a) == len(b) && a < b
	}
	if c := slices.Compare(x[:], y[:]); !okA || !okB || c != 0 {
		return okA && okB && c < 0
	}
	if preA == "" || preB == "" { // a release comes behind all that lead to it
		return preA != "" && preB == ""
	}
	return slices.CompareFunc(strings.Split(preA, "."), strings.Split(preB, "."), func(a, b string) int {
		n, aerr := strconv.ParseUint(a, 10, 64)
		m, berr := strconv.ParseUint(b, 10, 64)
		switch {
		case aerr == nil && berr == nil:
			return cmp.Compare(n, m)
		case aerr == nil:
			return -1
		case berr == nil:
			return 1
		}
		return strings.Compare(a, b)
	}) < 0
}

// release is the three numbers of version v, what stands behind them but for a build's own mark, and
// whether v is one
func release(v string) (of [3]uint64, pre string, ok bool) {
	v, _, _ = strings.Cut(strings.TrimPrefix(v, "v"), "+")
	v, pre, _ = strings.Cut(v, "-")
	parts := strings.Split(v, ".")
	if len(parts) != len(of) {
		return of, "", false
	}
	for i, p := range parts {
		n, err := strconv.ParseUint(p, 10, 64)
		if err != nil {
			return of, "", false
		}
		of[i] = n
	}
	return of, pre, true
}

func (m *Attach) put(b []byte) []byte {
	b = u16(str(u16(u16(u32(b, m.Session), m.Cols), m.Rows), m.Dir), len(m.Argv))
	for _, a := range m.Argv {
		b = str(b, a)
	}
	return u32(place(u32(b, m.N), m.Place), m.Over)
}

func (m *Attach) get(d *dec) {
	m.Session, m.Cols, m.Rows, m.Dir = d.u32(), d.u16(), d.u16(), d.str()
	for n := d.u16(); n > 0 && d.err == nil; n-- {
		m.Argv = append(m.Argv, d.str())
	}
	m.N, m.Place, m.Over = d.u32(), d.place(), d.u32()
}

func (m *Start) put(b []byte) []byte { return m.Attach.put(flag(b, m.Stay)) }
func (m *Start) get(d *dec)          { m.Stay = d.flag(); m.Attach.get(d) }

func (m *Detach) put(b []byte) []byte { return u32(b, m.Session) }
func (m *Detach) get(d *dec)          { m.Session = d.u32() }
func (m *Kill) put(b []byte) []byte   { return u32(u32(b, m.Session), m.N) }
func (m *Kill) get(d *dec)            { m.Session, m.N = d.u32(), d.u32() }

func (m *Resize) put(b []byte) []byte { return u16(u16(u32(b, m.Session), m.Cols), m.Rows) }
func (m *Resize) get(d *dec)          { m.Session, m.Cols, m.Rows = d.u32(), d.u16(), d.u16() }

func (m *Attached) put(b []byte) []byte { return u16(u16(u32(b, m.Session), m.Cols), m.Rows) }
func (m *Attached) get(d *dec)          { m.Session, m.Cols, m.Rows = d.u32(), d.u16(), d.u16() }

// An Input carries the fields of its event's type alone: a key's, in full where
// its Report says so, a pointer's, a paste's text or a focus
func (m *Input) put(b []byte) []byte { return event(u32(b, m.Session), &m.Event) }
func (m *Input) get(d *dec)          { m.Session = d.u32(); d.event(&m.Event) }

func (m *Typed) put(b []byte) []byte { return event(str(u32(b, m.Session), m.Text), &m.Event) }
func (m *Typed) get(d *dec)          { m.Session, m.Text = d.u32(), d.str(); d.event(&m.Event) }

func event(b []byte, ev *terminal.Event) []byte {
	b = append(b, byte(ev.Type), byte(ev.Modifiers))
	switch ev.Type {
	case terminal.EventKey:
		b = append(i32(u16(b, int(ev.Key)), int(ev.Rune)), byte(ev.Action), byte(ev.Report))
		b = str(i32(i32(b, int(ev.Shifted)), int(ev.Base)), ev.Text)
	case terminal.EventMouse:
		b = append(i32(i32(b, ev.MouseX), ev.MouseY), byte(ev.MouseBtn), byte(ev.MouseAction))
	case terminal.EventPaste:
		b = str(b, ev.Text)
	case terminal.EventFocus:
		b = flag(b, ev.Focused)
	}
	return b
}

func (d *dec) event(ev *terminal.Event) {
	ev.Type, ev.Modifiers = terminal.EventType(d.u8()), terminal.Modifier(d.u8())
	switch ev.Type {
	case terminal.EventKey:
		ev.Key, ev.Rune, ev.Action = terminal.Key(d.u16()), rune(d.i32()), terminal.KeyAction(d.u8())
		ev.Report, ev.Shifted, ev.Base, ev.Text = terminal.KeyReport(d.u8()), rune(d.i32()), rune(d.i32()), d.str()
	case terminal.EventMouse:
		ev.MouseX, ev.MouseY = d.i32(), d.i32()
		ev.MouseBtn, ev.MouseAction = terminal.MouseButton(d.u8()), terminal.MouseAction(d.u8())
	case terminal.EventPaste:
		ev.Text = d.str()
	case terminal.EventFocus:
		ev.Focused = d.flag()
	default:
		d.err = ErrPayload
	}
}

func (m *Ack) put(b []byte) []byte { return u32(u32(b, m.Session), m.Seq) }
func (m *Ack) get(d *dec)          { m.Session, m.Seq = d.u32(), d.u32() }

func (m *History) put(b []byte) []byte { return u16(i32(u32(b, m.Session), m.Row), m.N) }
func (m *History) get(d *dec)          { m.Session, m.Row, m.N = d.u32(), d.i32(), d.u16() }

func (*List) put(b []byte) []byte { return b }
func (*List) get(*dec)            {}

func (m *Title) put(b []byte) []byte { return str(u32(b, m.Session), m.Text) }
func (m *Title) get(d *dec)          { m.Session, m.Text = d.u32(), d.str() }

func (m *Exited) put(b []byte) []byte { return i32(u32(b, m.Session), m.Status) }
func (m *Exited) get(d *dec)          { m.Session, m.Status = d.u32(), d.i32() }

func (m *Error) put(b []byte) []byte { return u32(str(b, m.Text), m.N) }
func (m *Error) get(d *dec)          { m.Text, m.N = d.str(), d.u32() }

func (m *Fetch) put(b []byte) []byte { return u32(append(u32(b, m.Session), m.Kind), m.N) }
func (m *Fetch) get(d *dec)          { m.Session, m.Kind, m.N = d.u32(), d.u8(), d.u32() }

func (m *Fetched) put(b []byte) []byte {
	return str(u32(u32(append(u32(b, m.Session), m.Kind), m.N), m.Set), m.Data)
}

func (m *Fetched) get(d *dec) {
	m.Session, m.Kind, m.N, m.Set, m.Data = d.u32(), d.u8(), d.u32(), d.u32(), d.str()
}

func (m *Search) put(b []byte) []byte {
	b = append(u32(u32(b, m.Session), m.N), bitsOf(m.Back, m.Expr))
	return str(spot(u64(b, m.Lines), m.From), m.Text)
}

func (m *Search) get(d *dec) {
	var is uint8
	m.Session, m.N, is, m.Lines, m.From, m.Text = d.u32(), d.u32(), d.u8(), d.u64(), d.spot(), d.line(MaxText)
	m.Back, m.Expr = is&1 != 0, is&2 != 0
}

// A Found has bytes behind the rest where it says why alone: so a client that asked for no expression meets none
func (m *Found) put(b []byte) []byte {
	b = append(u32(u32(b, m.Session), m.N), bitsOf(m.Found, m.Expr, m.Cut))
	b = i32(spot(spot(u64(b, m.Lines), m.First), m.Last), m.Status)
	if b = u32(u64(u64(b, uint64(m.Began)), uint64(m.Took)), m.Command); m.Why != "" {
		b = str(b, m.Why)
	}
	return b
}

func (m *Found) get(d *dec) {
	var is uint8
	m.Session, m.N, is, m.Lines, m.First, m.Last, m.Status = d.u32(), d.u32(), d.u8(), d.u64(), d.spot(), d.spot(), d.i32()
	m.Found, m.Expr, m.Cut = is&1 != 0, is&2 != 0, is&4 != 0
	if m.Began, m.Took, m.Command = int64(d.u64()), int64(d.u64()), d.u32(); len(d.p) > 0 {
		if m.Why = d.line(MaxReport); m.Why == "" {
			d.err = ErrPayload
		}
	}
}

func (m *Mark) put(b []byte) []byte {
	return spot(u64(flag(append(u32(u32(b, m.Session), m.N), m.Kind), m.Back), m.Lines), m.From)
}

func (m *Mark) get(d *dec) {
	m.Session, m.N, m.Kind, m.Back, m.Lines, m.From = d.u32(), d.u32(), d.u8(), d.flag(), d.u64(), d.spot()
}

func (m *Where) put(b []byte) []byte { return spot(u64(u32(u32(b, m.Session), m.N), m.Lines), m.At) }
func (m *Where) get(d *dec)          { m.Session, m.N, m.Lines, m.At = d.u32(), d.u32(), d.u64(), d.spot() }

func (m *Look) put(b []byte) []byte  { return u32(b, m.Session) }
func (m *Look) get(d *dec)           { m.Session = d.u32() }
func (m *Facts) put(b []byte) []byte { return str(u32(pane(b, &m.Pane), m.CursorColor), m.Line) }
func (m *Facts) get(d *dec) {
	if m.Pane, m.CursorColor, m.Line = d.pane(), d.color(), d.str(); len(m.Line) > core.LineMost {
		d.err = ErrPayload
	}
}

// color is a color as core's Palette has one, refused where it is none
func (d *dec) color() uint32 {
	w := d.u32()
	if w != 0 && w>>24 != 1 {
		d.err = ErrPayload
	}
	return w
}

func (m *Watch) put(b []byte) []byte {
	return append(b, bitsOf(m.Reports, m.Script, m.Hellos, m.Lines, m.Follows, m.Pins), bitsOf(m.Answers))
}
func (m *Watch) get(d *dec) {
	asks := d.u8()
	m.Reports, m.Script, m.Hellos, m.Lines, m.Follows, m.Pins, m.Answers = asks&1 != 0, asks&2 != 0, asks&4 != 0, asks&8 != 0, asks&16 != 0, asks&32 != 0, d.flag()
}

func (m *Become) put(b []byte) []byte { return str(b, m.Path) }
func (m *Become) get(d *dec)          { m.Path = d.str() }

func (m *Line) put(b []byte) []byte {
	return str(u32(append(u32(b, m.Session), byte(m.N)), uint32(m.X)), m.Text)
}

// A Line is refused where no editor's is so: a core drops such
func (m *Line) get(d *dec) {
	m.Session, m.N, m.X, m.Text = d.u32(), int(int8(d.u8())), int(d.u32()), d.str()
	if m.N < -1 || m.N > 9 || m.X > core.LineMost || len(m.Text) > core.LineMost || !utf8.ValidString(m.Text) || strings.IndexByte(m.Text, 0) >= 0 ||
		m.N < 0 && (m.X > 0 || m.Text != "") {
		d.err = ErrPayload
	}
}

// bitsOf is a byte of flags, the first its lowest bit. A peer passes over one it does not know.
func bitsOf(flags ...bool) (b uint8) {
	for i, set := range flags {
		if set {
			b |= 1 << i
		}
	}
	return b
}

func (m *Colors) put(b []byte) []byte { return ids(b, m.Colors) }

// A Colors is refused past the last there is, or with one that is no color
func (m *Colors) get(d *dec) {
	m.Colors = d.ids()
	if len(m.Colors) > core.ColorsLen || slices.ContainsFunc(m.Colors, func(w uint32) bool { return w != 0 && w>>24 != 1 }) {
		d.err = ErrPayload
	}
}

func (m *Report) put(b []byte) []byte { return str(u64(u32(b, m.Session), uint64(m.At)), m.Text) }
func (m *Report) get(d *dec) {
	m.Session, m.At, m.Text = d.u32(), int64(d.u64()), d.line(MaxReport)
}

func (m *Asked) put(b []byte) []byte  { return append(u32(u32(b, m.Session), m.N), m.Sel) }
func (m *Asked) get(d *dec)           { m.Session, m.N, m.Sel = d.u32(), d.u32(), d.u8() }
func (m *Answer) put(b []byte) []byte { return str(u32(u32(b, m.Session), m.N), m.Data) }
func (m *Answer) get(d *dec)          { m.Session, m.N, m.Data = d.u32(), d.u32(), d.str() }

func (m *Change) put(b []byte) []byte {
	b = u16(place(u32(append(u32(b, m.N), m.Do), m.ID), m.Place), len(m.Shares))
	for _, s := range m.Shares {
		b = u16(b, int(s))
	}
	return b
}

func (m *Change) get(d *dec) {
	m.N, m.Do, m.ID, m.Place = d.u32(), d.u8(), d.u32(), d.place()
	for n := d.u16(); n > 0 && d.err == nil; n-- {
		m.Shares = append(m.Shares, uint16(d.u16()))
	}
}

// The marks of a Pane, as a Tree has them in a byte
const (
	markWrote = 1 << iota
	markRang
	markEnded
	markFailed
	markSynced
	markReads
	markNoEcho
)

func pane(b []byte, p *Pane) []byte {
	marks := bitsOf(p.Wrote, p.Rang, p.Ended, p.Failed, p.Synced, p.Reads, p.NoEcho)
	b = str(str(str(append(u32(u32(b, p.ID), p.Copies), marks), p.Program), p.Title), p.Dir)
	return u64(u64(i32(append(str(b, p.Host), p.Mark), p.Status), uint64(p.Began)), uint64(p.Took))
}

func (d *dec) pane() Pane {
	p := Pane{ID: d.u32(), Copies: d.u32()}
	marks := d.u8()
	p.Wrote, p.Rang, p.Ended, p.Failed = marks&markWrote != 0, marks&markRang != 0, marks&markEnded != 0, marks&markFailed != 0
	p.Synced, p.Reads, p.NoEcho = marks&markSynced != 0, marks&markReads != 0, marks&markNoEcho != 0
	if p.Program, p.Title, p.Dir, p.Host = d.line(MaxName), d.line(MaxName), d.str(), d.line(MaxName); len(p.Dir) > MaxDir {
		d.err = ErrPayload
	}
	p.Mark, p.Status, p.Began, p.Took = d.u8(), d.i32(), int64(d.u64()), int64(d.u64())
	return p
}

func (m *Tree) put(b []byte) []byte {
	b = u16(ids(u32(u32(b, m.N), m.Last), m.Order), len(m.Groups))
	for _, g := range m.Groups {
		b = ids(str(u32(u32(u32(b, g.ID), g.Shown), g.Before), g.Name), g.Tabs)
	}
	b = u16(b, len(m.Tabs))
	for _, t := range m.Tabs {
		b = u16(str(flag(u32(u32(b, t.ID), t.Focus), t.Fill), t.Name), len(t.Parts))
		for _, p := range t.Parts {
			b = flag(u16(u16(u32(b, p.ID), int(p.Share)), int(p.Of)), p.Down)
		}
	}
	b = u16(b, len(m.Panes))
	for i := range m.Panes {
		b = pane(b, &m.Panes[i])
	}
	if m.Pins != nil { // last, as a client that did not ask knows of none
		b = ids(b, m.Pins)
	}
	return b
}

// A Tree is refused where a tab's parts are not one whole or its focus is no pane of it, or with pins but not MaxPins
func (m *Tree) get(d *dec) {
	m.N, m.Last, m.Order = d.u32(), d.u32(), d.ids()
	for n := d.u16(); n > 0 && d.err == nil; n-- {
		m.Groups = append(m.Groups, Group{ID: d.u32(), Shown: d.u32(), Before: d.u32(), Name: d.line(MaxName), Tabs: d.ids()})
	}
	for n := d.u16(); n > 0 && d.err == nil; n-- {
		t := Tab{ID: d.u32(), Focus: d.u32(), Fill: d.flag(), Name: d.line(MaxName)}
		for n := d.u16(); n > 0 && d.err == nil; n-- {
			t.Parts = append(t.Parts, Part{ID: d.u32(), Share: uint16(d.u16()), Of: uint16(d.u16()), Down: d.flag()})
		}
		if m.Tabs = append(m.Tabs, t); !t.sound() {
			d.err = ErrPayload
		}
	}
	for n := d.u16(); n > 0 && d.err == nil; n-- {
		m.Panes = append(m.Panes, d.pane())
	}
	if d.err == nil && len(d.p) > 0 {
		if m.Pins = d.ids(); len(m.Pins) != MaxPins {
			d.err = ErrPayload
		}
	}
}

// sound is whether t's parts are one whole, no split of fewer than two and the shares of each
// come to Whole, with each pane once among them, MaxPanes at most, and the focus one of those
func (t *Tab) sound() bool {
	type split struct{ left, sum int }
	var in []split // those not at their end yet, the innermost last
	var panes []uint32
	for i, p := range t.Parts {
		if first := i == 0; first != (p.Share == 0) || first != (len(in) == 0) || p.Of == 1 {
			return false
		} else if !first {
			in[len(in)-1].left--
			in[len(in)-1].sum += int(p.Share)
		}
		if p.Of > 0 {
			in = append(in, split{left: int(p.Of)})
		} else {
			panes = append(panes, p.ID)
		}
		for n := len(in); n > 0 && in[n-1].left == 0; n = len(in) {
			if in[n-1].sum != Whole {
				return false
			}
			in = in[:n-1]
		}
	}
	if len(in) > 0 || len(panes) > MaxPanes || !slices.Contains(panes, t.Focus) {
		return false
	}
	slices.Sort(panes)
	return len(slices.Compact(panes)) == len(panes)
}

// Apply brings t, a receiver's copy of the tree, up to date: what m has takes the place of
// what t had of its number, and what is not named any more goes: so does a pane whose program
// ended with a selection just set, which m alone tells of. A copy has its groups in their
// order, the tabs of each in theirs and the panes as those have them.
func (m *Tree) Apply(t *Tree) {
	if m.Pins != nil {
		t.Pins = m.Pins
	}
	t.N, t.Last, t.Order = m.N, m.Last, m.Order
	t.Groups = renewed(t.Order, t.Groups, m.Groups, func(g *Group) uint32 { return g.ID })
	var named []uint32
	for _, g := range t.Groups {
		named = append(named, g.Tabs...)
	}
	t.Tabs, named = renewed(named, t.Tabs, m.Tabs, func(t *Tab) uint32 { return t.ID }), nil
	for _, tab := range t.Tabs {
		for _, p := range tab.Parts {
			if p.Of == 0 {
				named = append(named, p.ID)
			}
		}
	}
	t.Panes = renewed(named, t.Panes, m.Panes, func(p *Pane) uint32 { return p.ID })
}

// renewed is the entry of each number named, as now has it, or else was
func renewed[T any](named []uint32, was, now []T, id func(*T) uint32) []T {
	by := make(map[uint32]*T, len(named))
	for _, all := range [][]T{was, now} {
		for i := range all {
			by[id(&all[i])] = &all[i]
		}
	}
	out := make([]T, 0, len(named))
	for _, n := range named {
		if e := by[n]; e != nil {
			out = append(out, *e)
			delete(by, n)
		}
	}
	return out
}

func (m *Sessions) put(b []byte) []byte {
	b = u16(b, len(m.List))
	for _, s := range m.List {
		b = str(u16(u16(u16(u32(b, s.ID), s.Cols), s.Rows), s.Clients), s.Title)
	}
	return b
}

func (m *Sessions) get(d *dec) {
	for n := d.u16(); n > 0 && d.err == nil; n-- {
		m.List = append(m.List, Session{ID: d.u32(), Cols: d.u16(), Rows: d.u16(), Clients: d.u16(), Title: d.str()})
	}
}

func putState(b []byte, s core.State) []byte {
	b = i32(i32(i32(i32(i32(b, int(s.Cols)), int(s.Rows)), int(s.CursorX)), int(s.CursorY)), int(s.History))
	b = u32(u32(u64(u32(b, uint32(s.Modes)), s.Lines), s.Titles), s.Bells)
	b = i32(u32(u32(u32(u32(u32(b, s.Colors), s.Copies), s.Clusters), s.Commands), s.Dirs), int(s.Status))
	return append(b, s.Mark, s.Keys, s.Cursor)
}

func (d *dec) state() core.State {
	return core.State{Cols: int32(d.i32()), Rows: int32(d.i32()), CursorX: int32(d.i32()), CursorY: int32(d.i32()),
		History: int32(d.i32()), Modes: core.Mode(d.u32()), Lines: d.u64(), Titles: d.u32(), Bells: d.u32(),
		Colors: d.u32(), Copies: d.u32(), Clusters: d.u32(), Commands: d.u32(), Dirs: d.u32(), Status: int32(d.i32()),
		Mark: d.u8(), Keys: d.u8(), Cursor: d.u8()}
}

// marked counts the bits set in m
func marked(m []uint64) (n int) {
	for _, w := range m {
		n += bits.OnesCount64(w)
	}
	return n
}

// What the bits of an Update's byte of the cursor's shape above that say comes behind it: its color, and
// how many lines an editor said
const recolored, edited = 1 << 7, 1 << 6

func (m *Update) put(b []byte) []byte {
	b = putState(u32(u32(u32(b, m.Session), m.Seq), uint32(m.Scrolled)), m.State)
	shape := len(b) - 1
	if m.Recolored {
		b[shape] |= recolored
		b = u32(b, m.State.CursorColor)
	}
	if m.Edited {
		b[shape] |= edited
		b = u32(b, m.State.Edits)
	}
	b = words(words(words(b, m.Wraps), m.Dirty), m.Planes)
	for w, word := range m.Dirty {
		for ; word != 0; word &= word - 1 {
			b = append(b, cellBytes(m.Row(w<<6 | bits.TrailingZeros64(word))[:m.State.Cols])...)
		}
	}
	for w, word := range m.Planes {
		for ; word != 0; word &= word - 1 {
			b = append(b, extraBytes(m.Extra(w<<6 | bits.TrailingZeros64(word))[:m.State.Cols])...)
		}
	}
	return b
}

// An Update is refused unless its screen is a screen, its marks lie on it, the
// rows whose extras it carries are rows it marks, and its cells and extras are
// those of the rows marked
func (m *Update) get(d *dec) {
	m.Session, m.Seq, m.Scrolled, m.State = d.u32(), d.u32(), int(d.u32()), d.state()
	says := m.State.Cursor
	m.State.Cursor &^= recolored | edited
	if m.Recolored = says&recolored != 0; m.Recolored {
		m.State.CursorColor = d.color()
	}
	if m.Edited = says&edited != 0; m.Edited {
		m.State.Edits = d.u32()
	}
	m.Wraps, m.Dirty, m.Planes = d.words(m.Wraps), d.words(m.Dirty), d.words(m.Planes)
	cols, rows := int(m.State.Cols), int(m.State.Rows)
	rest := d.take(len(d.p))
	if d.err != nil {
		return
	}
	for w, word := range m.Dirty {
		if word != 0 && w<<6|(63-bits.LeadingZeros64(word)) >= rows {
			d.err = ErrPayload
		}
	}
	for w, word := range m.Planes {
		if w >= len(m.Dirty) && word != 0 || w < len(m.Dirty) && word&^m.Dirty[w] != 0 {
			d.err = ErrPayload
		}
	}
	n := marked(m.Dirty) * cols * cellSize
	if cols < 1 || rows < 1 || cols > 1<<15 || rows > 1<<15 || len(rest) != n+marked(m.Planes)*cols*extraSize {
		d.err = ErrPayload
		return
	}
	m.cells, m.extras = rest[:n], rest[n:]
}

// Apply brings screen, the receiver's copy of the session's screen, State.Cols
// by State.Rows cells, up to date: its rows moved up by the lines scrolled, then
// each changed row's cells. A screen of another size is left alone.
func (m *Update) Apply(screen []core.Cell) {
	cols, rows := int(m.State.Cols), int(m.State.Rows)
	if len(screen) != cols*rows {
		return
	}
	if s := m.Scrolled; s > 0 && s < rows {
		copy(screen, screen[s*cols:])
	}
	at, size := 0, cols*cellSize
	for w, word := range m.Dirty {
		for ; word != 0; word &= word - 1 {
			y := w<<6 | bits.TrailingZeros64(word)
			copy(cellBytes(screen[y*cols:(y+1)*cols]), m.cells[at:at+size])
			at += size
		}
	}
}

// ApplyExtras brings plane, the receiver's copy of the session's extras,
// State.Cols by State.Rows, up to date as Apply does the cells: its rows moved
// up by the lines scrolled, then each changed row's extras, none where the
// update carries none. A plane of another size is left alone.
func (m *Update) ApplyExtras(plane []core.Extra) {
	cols, rows := int(m.State.Cols), int(m.State.Rows)
	if len(plane) != cols*rows {
		return
	}
	if s := m.Scrolled; s > 0 && s < rows {
		copy(plane, plane[s*cols:])
	}
	at, size := 0, cols*extraSize
	for w, word := range m.Dirty {
		for ; word != 0; word &= word - 1 {
			y := w<<6 | bits.TrailingZeros64(word)
			row := plane[y*cols : (y+1)*cols]
			if w < len(m.Planes) && m.Planes[w]>>(y&63)&1 != 0 {
				copy(extraBytes(row), m.extras[at:at+size])
				at += size
			} else {
				clear(row)
			}
		}
	}
}

func (m *Rows) put(b []byte) []byte {
	b = u64(u16(i32(u32(b, m.Session), m.Row), m.Cols), m.Lines)
	b = words(words(b, m.Wraps), m.Planes)
	b = append(b, cellBytes(m.Cells)...)
	for w, word := range m.Planes {
		for ; word != 0; word &= word - 1 {
			y := w<<6 | bits.TrailingZeros64(word)
			b = append(b, extraBytes(m.Extras[y*m.Cols:(y+1)*m.Cols])...)
		}
	}
	return b
}

// A Rows is refused unless its rows are whole, and the rows whose extras it
// carries are among them
func (m *Rows) get(d *dec) {
	m.Session, m.Row, m.Cols, m.Lines = d.u32(), d.i32(), d.u16(), d.u64()
	m.Wraps, m.Planes = d.words(m.Wraps), d.words(m.Planes)
	rest := d.take(len(d.p))
	if d.err != nil {
		return
	}
	n := len(rest) - marked(m.Planes)*m.Cols*extraSize
	if m.Cols < 1 || n < 0 || n%(m.Cols*cellSize) != 0 {
		d.err = ErrPayload
		return
	}
	for w, word := range m.Planes {
		if word != 0 && w<<6|(63-bits.LeadingZeros64(word)) >= n/(m.Cols*cellSize) {
			d.err = ErrPayload
			return
		}
	}
	m.cells, m.extras = rest[:n], rest[n:]
}

// N is the rows a received Rows holds
func (m *Rows) N() int { return len(m.cells) / (m.Cols * cellSize) }

// Copy copies a received Rows' cells into dst, as many as both hold
func (m *Rows) Copy(dst []core.Cell) { copy(cellBytes(dst), m.cells) }

// CopyExtras copies a received Rows' extras into dst, N rows of Cols, none for
// a row whose extras it does not carry
func (m *Rows) CopyExtras(dst []core.Extra) {
	at, size := 0, m.Cols*extraSize
	for y := range min(m.N(), len(dst)/m.Cols) {
		row := dst[y*m.Cols : (y+1)*m.Cols]
		if w := y >> 6; w < len(m.Planes) && m.Planes[w]>>(y&63)&1 != 0 {
			copy(extraBytes(row), m.extras[at:at+size])
			at += size
		} else {
			clear(row)
		}
	}
}
