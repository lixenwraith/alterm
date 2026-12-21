package wire

import (
	"encoding/binary"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// parsed is the message a whole frame holds
func parsed(t *testing.T, frame []byte) Message {
	t.Helper()
	kind, payload, rest, err := Next(frame)
	if err != nil || kind == 0 || len(rest) != 0 {
		t.Fatalf("a frame of %d bytes splits into type %d, %d bytes left, %v", len(frame), kind, len(rest), err)
	}
	m, err := Parse(kind, payload)
	if err != nil {
		t.Fatalf("type %d: %v", kind, err)
	}
	return m
}

// A message parses back as it was sent, and no part of its frame is a frame
func TestAMessageParsesBackAsItWasSent(t *testing.T) {
	for _, m := range []Message{
		&Hello{},
		&Attach{Session: 7, Cols: 120, Rows: 40, Dir: "/tmp/é", Argv: []string{"sh", "-c", "echo 'a b'"}},
		&Attach{Cols: 1, Rows: 1},
		&Detach{Session: 3}, &Kill{Session: 4},
		&Resize{Session: 3, Cols: 80, Rows: 24},
		&Input{Session: 1, Event: terminal.Event{Type: terminal.EventKey, Key: terminal.KeyRune, Rune: '€', Modifiers: terminal.ModAlt, Action: terminal.KeyRepeat}},
		&Input{Session: 1, Event: terminal.Event{Type: terminal.EventMouse, MouseX: 300, MouseY: 2, MouseBtn: terminal.MouseBtnWheelUp,
			MouseAction: terminal.MouseActionPress, Modifiers: terminal.ModCtrl}},
		&Input{Session: 1, Event: terminal.Event{Type: terminal.EventPaste, Text: "ls\n\x1b[201~"}},
		&Input{Session: 1, Event: terminal.Event{Type: terminal.EventFocus, Focused: true}},
		&Ack{Session: 2, Seq: 1 << 31},
		&History{Session: 2, Row: -500, N: 50},
		&List{},
		&Attached{Session: 9, Cols: 80, Rows: 24},
		&Title{Session: 9, Text: "vim é"},
		&Sessions{List: []Session{{ID: 1, Cols: 80, Rows: 24, Clients: 2, Title: "a"}, {ID: 2, Cols: 1, Rows: 1}}},
		&Exited{Session: 9, Status: -1},
		&Error{Text: "no such session"},
	} {
		frame := Append(nil, m)
		if got := parsed(t, frame); !reflect.DeepEqual(got, m) {
			t.Errorf("sent %#v, parsed %#v", m, got)
		}
		for cut := range len(frame) {
			if kind, _, rest, err := Next(frame[:cut]); kind != 0 || err != nil || len(rest) != cut {
				t.Errorf("%T: its first %d bytes split off type %d, %v", m, cut, kind, err)
			}
		}
	}
}

// A frame of no length, of no type or past MaxFrame is refused, and so is a
// peer of another version or one that lays a cell out otherwise
func TestAFrameOrAPeerOfAnotherKindIsRefused(t *testing.T) {
	for _, n := range []uint32{0, MaxFrame + 1} {
		if _, _, _, err := Next(binary.LittleEndian.AppendUint32(nil, n)); err != ErrFrame {
			t.Errorf("a frame of length %d: %v, want %v", n, err, ErrFrame)
		}
	}
	for _, frame := range [][]byte{{1, 0, 0, 0, 0}, {5, 0, 0, 0, 0, 1}} { // whole, and cut short
		if _, _, _, err := Next(frame); err != ErrFrame {
			t.Errorf("a frame of type 0, %d bytes: %v, want %v", len(frame), err, ErrFrame)
		}
	}
	hello := Append(nil, &Hello{})
	for _, at := range []int{5, 9, len(hello) - 1} { // its mark, its version, its cell
		frame := slices.Clone(hello)
		frame[at]++
		if _, err := Parse(TypeHello, frame[5:]); err != ErrPeer {
			t.Errorf("a hello changed at byte %d: %v, want %v", at, err, ErrPeer)
		}
	}
}

// An update applied is the sender's screen: whatever rows change and however far
// the screen scrolls between two updates, the receiver's copy ends equal
func TestAnUpdateAppliedIsTheSendersScreen(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	cell := func() core.Cell {
		return core.Cell{Rune: rune('a' + rng.IntN(26)), Fg: color.RGB{R: uint8(rng.IntN(256))}, Attrs: terminal.Attr(rng.IntN(1 << 10))}
	}
	for _, size := range [][2]int{{1, 1}, {7, 3}, {80, 24}, {33, 130}} {
		cols, rows := size[0], size[1]
		sender, receiver := make([]core.Cell, cols*rows), make([]core.Cell, cols*rows)
		for seq := range uint32(50) {
			dirty := make([]uint64, (rows+63)>>6)
			scrolled := 0
			if seq == 0 { // an attach: every row
				for y := range rows {
					dirty[y>>6] |= 1 << (y & 63)
				}
			}
			for range rng.IntN(3) { // lines scroll off, and the rows that come in are new
				copy(sender, sender[cols:])
				copy(dirty, shifted(dirty, rows))
				for x := range cols {
					sender[(rows-1)*cols+x] = cell()
				}
				dirty[(rows-1)>>6] |= 1 << ((rows - 1) & 63)
				scrolled++
			}
			for range rng.IntN(rows + 1) {
				y := rng.IntN(rows)
				sender[y*cols+rng.IntN(cols)] = cell()
				dirty[y>>6] |= 1 << (y & 63)
			}
			st := core.State{Cols: int32(cols), Rows: int32(rows), CursorX: int32(rng.IntN(cols)), Lines: uint64(seq), Keys: 5}
			frame := Append(nil, &Update{Session: 1, Seq: seq, Scrolled: scrolled, State: st, Dirty: dirty, Wraps: dirty,
				Row: func(y int) []core.Cell { return sender[y*cols:] }})
			u := parsed(t, frame).(*Update)
			if u.Seq != seq || u.Scrolled != scrolled || u.State != st || !slices.Equal(u.Dirty, dirty) || !slices.Equal(u.Wraps, dirty) {
				t.Fatalf("%dx%d: update %d parsed as %+v", cols, rows, seq, u)
			}
			u.Apply(receiver)
			if !slices.Equal(sender, receiver) {
				t.Fatalf("%dx%d: after update %d, scrolled %d, the receiver's screen is not the sender's", cols, rows, seq, scrolled)
			}
		}
	}
}

// An update is refused where applying it would read or write past a screen: a
// mark on no row of it, cells that are not the marked rows', a screen of no cells
func TestAnUpdateOfNoScreenIsRefused(t *testing.T) {
	cells := make([]core.Cell, 3)
	row := func(int) []core.Cell { return cells }
	whole := Append(nil, &Update{State: core.State{Cols: 3, Rows: 2}, Dirty: []uint64{3}, Row: row})[5:]
	for name, payload := range map[string][]byte{
		"a mark past the last row": Append(nil, &Update{State: core.State{Cols: 3, Rows: 2}, Dirty: []uint64{4}, Row: row})[5:],
		"a row's cells cut short":  whole[:len(whole)-1],
		"a row too many":           append(slices.Clone(whole), make([]byte, 3*cellSize)...),
		"a screen of no columns":   Append(nil, &Update{State: core.State{Rows: 2}, Dirty: []uint64{1}, Row: row})[5:],
	} {
		if _, err := Parse(TypeUpdate, payload); err != ErrPayload {
			t.Errorf("%s: %v, want %v", name, err, ErrPayload)
		}
	}
	if _, err := Parse(TypeUpdate, whole); err != nil {
		t.Errorf("the update they are cut from: %v", err)
	}
}

// shifted is the marks of rows moved up one
func shifted(dirty []uint64, rows int) []uint64 {
	out := make([]uint64, len(dirty))
	for y := 1; y < rows; y++ {
		if dirty[y>>6]>>(y&63)&1 != 0 {
			out[(y-1)>>6] |= 1 << ((y - 1) & 63)
		}
	}
	return out
}

// An update parsed into one kept is the update Parse makes, in the storage of
// the one kept: it allocates nothing
func TestAnUpdateParsedIntoOneKeptAllocatesNothing(t *testing.T) {
	cells := make([]core.Cell, 4*70)
	frames := [][]byte{
		Append(nil, &Update{Session: 1, State: core.State{Cols: 4, Rows: 70}, Dirty: []uint64{1 << 3, 1 << 5}, Wraps: []uint64{8},
			Row: func(y int) []core.Cell { return cells[y*4:] }}),
		Append(nil, &Update{Session: 2, Seq: 9, Scrolled: 2, State: core.State{Cols: 4, Rows: 3, Bells: 1}, Dirty: []uint64{2},
			Row: func(y int) []core.Cell { return cells[y*4:] }}),
	}
	var kept Update
	for _, frame := range frames {
		err, u := kept.Parse(frame[5:]), parsed(t, frame).(*Update)
		if err != nil || kept.Session != u.Session || kept.Seq != u.Seq || kept.Scrolled != u.Scrolled || kept.State != u.State ||
			!slices.Equal(kept.Wraps, u.Wraps) || !slices.Equal(kept.Dirty, u.Dirty) || !slices.Equal(kept.cells, u.cells) {
			t.Errorf("parsed into one kept as %+v, %v; Parse makes %+v", kept, err, u)
		}
	}
	if n := testing.AllocsPerRun(100, func() { kept.Parse(frames[0][5:]) }); n != 0 {
		t.Errorf("an update parsed into one kept: %v allocations", n)
	}
}

// History's rows are copied out as they were sent, with the lines they are
// numbered against
func TestRowsAreCopiedOutAsSent(t *testing.T) {
	cells := make([]core.Cell, 3*5)
	for i := range cells {
		cells[i] = core.Cell{Rune: rune('a' + i), Bg: color.RGB{B: uint8(i)}}
	}
	r := parsed(t, Append(nil, &Rows{Session: 4, Row: -9, Cols: 5, Lines: 1<<40 + 3, Wraps: []uint64{2}, Cells: cells})).(*Rows)
	got := make([]core.Cell, len(cells))
	if r.Copy(got); r.Session != 4 || r.Row != -9 || r.Lines != 1<<40+3 || r.N() != 3 || !slices.Equal(r.Wraps, []uint64{2}) || !slices.Equal(got, cells) {
		t.Errorf("parsed %+v holding %d rows, its cells %v", r, r.N(), got)
	}
}

// Whatever bytes arrive are frames of messages or refused, and an update or
// rows among them is applied without reading past what arrived
func FuzzAnyBytesAreMessagesOrRefused(f *testing.F) {
	cells := make([]core.Cell, 6)
	for _, m := range []Message{&Hello{}, &Attach{Argv: []string{"a"}}, &Sessions{List: []Session{{Title: "t"}}}, &Rows{Cols: 3, Cells: cells},
		&Input{Event: terminal.Event{Type: terminal.EventPaste, Text: "x"}},
		&Update{State: core.State{Cols: 3, Rows: 2}, Dirty: []uint64{3}, Row: func(int) []core.Cell { return cells }}} {
		f.Add(Append(nil, m))
	}
	f.Fuzz(func(t *testing.T, buf []byte) {
		for {
			kind, payload, rest, err := Next(buf)
			if err != nil || kind == 0 {
				return
			}
			buf = rest
			switch m, _ := Parse(kind, payload); m := m.(type) {
			case *Update:
				m.Apply(make([]core.Cell, int(m.State.Cols)*int(m.State.Rows)))
			case *Rows:
				m.Copy(make([]core.Cell, m.N()*m.Cols))
			}
		}
	})
}
