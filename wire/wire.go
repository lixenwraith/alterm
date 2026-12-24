// Package wire is the messages a client and the server pass over their socket,
// and their bytes: a frame is a length, a type and a payload. Both ends are one
// user's processes on one machine, so cells and their extras cross as they lie
// in memory; every number beside them is little-endian. doc/wire.md lists the
// messages.
package wire

import (
	"encoding/binary"
	"errors"
	"math/bits"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// Version is the protocol's, which a Hello carries: the two ends must agree
const Version = 6

// MaxFrame bounds a frame's type and payload, so no peer can ask for more memory, and
// MaxText the bytes of the text a Search looks for
const (
	MaxFrame = 16 << 20
	MaxText  = 1 << 10
)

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

// TypeReplace is the type of a frame that is no message, whatever the version of those: a
// server is asked by one, in the place of a Hello, to become another binary, and answers by
// one. The two may be of any versions, so its bytes hold still: a word and a text.
const TypeReplace Type = 0xff

// Word is what a frame of TypeReplace says. One that a peer does not know it refuses.
type Word uint8

const (
	WordReplace Word = iota + 1 // to a server: become the binary at this path
	WordRefused                 // why it did not
	WordDone                    // what it did

	// Between a server and its stand-in, the new binary run beside it
	WordHere    // the stand-in is there, and speaks this version of the messages
	WordTry     // the cores are saved, for it to load
	WordYours   // it has all that the server hands on, and serves should the new server not
	WordServing // the new server has it all too, and is to serve
	WordServe   // it may: the stand-in leaves
)

// AppendWord appends to dst the frame that says w and text
func AppendWord(dst []byte, w Word, text string) []byte {
	dst = binary.LittleEndian.AppendUint32(dst, uint32(2+len(mark)+len(text)))
	return append(append(append(append(dst, byte(TypeReplace)), mark...), byte(w)), text...)
}

// ParseWord is what a payload of TypeReplace says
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
// in memory beside the version: a peer that lays cells out otherwise is refused.
type Hello struct{}

// Attach joins this connection to a session, or with Session 0 starts one: Argv
// in Dir, the user's shell with no Argv. Cols and Rows are the client's screen.
type Attach struct {
	Session    uint32
	Cols, Rows int
	Dir        string
	Argv       []string
}

// Detach takes this connection off a session, which goes on; Kill ends it
type (
	Detach struct{ Session uint32 }
	Kill   struct{ Session uint32 }
)

// Resize is the client's screen for a session, which the session takes once that
// client types
type Resize struct {
	Session    uint32
	Cols, Rows int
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

// Update is what changed on a session's screen: the lines it scrolled by, then
// the rows Dirty marks, with its state and the rows that wrap, and the extras
// of those of them Planes marks. Row and Extra give a sender each marked row's
// cells and extras; a receiver calls Apply, and ApplyExtras to keep the extras.
type Update struct {
	Session, Seq  uint32
	Scrolled      int
	State         core.State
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

// Title is the title a session's program set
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

// Error is why the server refused what a client asked
type Error struct{ Text string }

// What a Fetch asks for, and its Fetched holds, by kind
const (
	FetchLink      uint8 = iota + 1 // N a link's number; Data its URI, none where the session holds no such link
	FetchSelection                  // N a selection, as core numbers them; Set the Copies it was put at; Data its text
	FetchColors                     // Set the State's Colors read; Data Palette's 258 colors, four bytes each
	FetchClusters                   // N the first wanted, less core.ClusterFirst; Set the State's Clusters; Data their runes
)

// MaxClusters bounds a Fetched's clusters in bytes: one holds those from N on that
// fit, each a byte of its length and then its runes, and a client asks on from there
const MaxClusters = 32 << 10

// Fetch asks for one of a session's links, selections, colors or clusters, as Kind
// says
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
// one ends it, and one of no text does that alone, unanswered.
type Search struct {
	Session, N uint32
	Back       bool
	Lines      uint64
	From       Spot
	Text       string
}

// Found answers the Search N that no later one ended: where Found is set, with the first
// cell and the last of the match, their rows numbered as with Lines sent to history. Where
// that numbers the lines anew since the Search, none was looked for to the end.
type Found struct {
	Session, N  uint32
	Found       bool
	Lines       uint64
	First, Last Spot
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

func (*Hello) put(b []byte) []byte {
	return append(append(u16(append(b, mark...), Version), cellBytes(probe[:])...), extraBytes(probeExtra[:])...)
}

func (*Hello) get(d *dec) {
	version := 0
	if string(d.take(len(mark))) == mark {
		version = d.u16()
	}
	if version != Version || string(d.take(cellSize)) != string(cellBytes(probe[:])) || string(d.take(extraSize)) != string(extraBytes(probeExtra[:])) {
		d.p, d.err = nil, PeerError{version}
	}
}

func (m *Attach) put(b []byte) []byte {
	b = u16(str(u16(u16(u32(b, m.Session), m.Cols), m.Rows), m.Dir), len(m.Argv))
	for _, a := range m.Argv {
		b = str(b, a)
	}
	return b
}

func (m *Attach) get(d *dec) {
	m.Session, m.Cols, m.Rows, m.Dir = d.u32(), d.u16(), d.u16(), d.str()
	for n := d.u16(); n > 0 && d.err == nil; n-- {
		m.Argv = append(m.Argv, d.str())
	}
}

func (m *Detach) put(b []byte) []byte { return u32(b, m.Session) }
func (m *Detach) get(d *dec)          { m.Session = d.u32() }
func (m *Kill) put(b []byte) []byte   { return u32(b, m.Session) }
func (m *Kill) get(d *dec)            { m.Session = d.u32() }

func (m *Resize) put(b []byte) []byte { return u16(u16(u32(b, m.Session), m.Cols), m.Rows) }
func (m *Resize) get(d *dec)          { m.Session, m.Cols, m.Rows = d.u32(), d.u16(), d.u16() }

func (m *Attached) put(b []byte) []byte { return u16(u16(u32(b, m.Session), m.Cols), m.Rows) }
func (m *Attached) get(d *dec)          { m.Session, m.Cols, m.Rows = d.u32(), d.u16(), d.u16() }

// An Input carries the fields of its event's type alone: a key's, in full where
// its Report says so, a pointer's, a paste's text or a focus
func (m *Input) put(b []byte) []byte {
	ev := &m.Event
	b = append(u32(b, m.Session), byte(ev.Type), byte(ev.Modifiers))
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

func (m *Input) get(d *dec) {
	ev := &m.Event
	m.Session, ev.Type, ev.Modifiers = d.u32(), terminal.EventType(d.u8()), terminal.Modifier(d.u8())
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

func (m *Error) put(b []byte) []byte { return str(b, m.Text) }
func (m *Error) get(d *dec)          { m.Text = d.str() }

func (m *Fetch) put(b []byte) []byte { return u32(append(u32(b, m.Session), m.Kind), m.N) }
func (m *Fetch) get(d *dec)          { m.Session, m.Kind, m.N = d.u32(), d.u8(), d.u32() }

func (m *Fetched) put(b []byte) []byte {
	return str(u32(u32(append(u32(b, m.Session), m.Kind), m.N), m.Set), m.Data)
}

func (m *Fetched) get(d *dec) {
	m.Session, m.Kind, m.N, m.Set, m.Data = d.u32(), d.u8(), d.u32(), d.u32(), d.str()
}

func (m *Search) put(b []byte) []byte {
	return str(spot(u64(flag(u32(u32(b, m.Session), m.N), m.Back), m.Lines), m.From), m.Text)
}

// A Search is refused whose text is longer than MaxText, or no text a line could hold
func (m *Search) get(d *dec) {
	m.Session, m.N, m.Back, m.Lines, m.From, m.Text = d.u32(), d.u32(), d.flag(), d.u64(), d.spot(), d.str()
	if len(m.Text) > MaxText || !utf8.ValidString(m.Text) || strings.ContainsFunc(m.Text, unicode.IsControl) {
		d.err = ErrPayload
	}
}

func (m *Found) put(b []byte) []byte {
	return spot(spot(u64(flag(u32(u32(b, m.Session), m.N), m.Found), m.Lines), m.First), m.Last)
}

func (m *Found) get(d *dec) {
	m.Session, m.N, m.Found, m.Lines, m.First, m.Last = d.u32(), d.u32(), d.flag(), d.u64(), d.spot(), d.spot()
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
	return append(u32(u32(u32(b, s.Colors), s.Copies), s.Clusters), s.Keys, s.Cursor)
}

func (d *dec) state() core.State {
	return core.State{Cols: int32(d.i32()), Rows: int32(d.i32()), CursorX: int32(d.i32()), CursorY: int32(d.i32()),
		History: int32(d.i32()), Modes: core.Mode(d.u32()), Lines: d.u64(), Titles: d.u32(), Bells: d.u32(),
		Colors: d.u32(), Copies: d.u32(), Clusters: d.u32(), Keys: d.u8(), Cursor: d.u8()}
}

// marked counts the bits set in m
func marked(m []uint64) (n int) {
	for _, w := range m {
		n += bits.OnesCount64(w)
	}
	return n
}

func (m *Update) put(b []byte) []byte {
	b = words(putState(u32(u32(u32(b, m.Session), m.Seq), uint32(m.Scrolled)), m.State), m.Wraps)
	b = words(words(b, m.Dirty), m.Planes)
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
	m.Session, m.Seq, m.Scrolled, m.State, m.Wraps = d.u32(), d.u32(), int(d.u32()), d.state(), d.words(m.Wraps)
	m.Dirty, m.Planes = d.words(m.Dirty), d.words(m.Planes)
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
