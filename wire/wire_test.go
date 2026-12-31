package wire

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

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

// tree is one of every field: a tab split in three, the last of those in two
var tree = &Tree{N: 1 << 31, Last: 2, Order: []uint32{2, 1},
	Groups: []Group{{ID: 2, Shown: 3, Before: 1, Name: "dév", Tabs: []uint32{1, 3}}, {ID: 1, Shown: 2, Name: "main", Tabs: []uint32{2}}},
	Tabs: []Tab{{ID: 1, Focus: 8, Fill: true, Name: "logs", Parts: []Part{{ID: 1, Of: 3}, {ID: 7, Share: 1}, {ID: 8, Share: Whole / 2},
		{ID: 2, Share: Whole/2 - 1, Of: 2, Down: true}, {ID: 5, Share: 9}, {ID: 6, Share: Whole - 9}}}, {ID: 3, Focus: 9, Parts: []Part{{ID: 9}}}, {ID: 2, Focus: 4, Parts: []Part{{ID: 4}}}},
	Panes: []Pane{{ID: 7, Copies: 3, Wrote: true, Program: "vim", Title: "é", Dir: "/a\n\xff", Host: "far.lan",
		Command: Command{Mark: core.MarkEnd, Status: 255, Began: 1<<62 + 1, Took: 1<<40 + 3}}, {ID: 8, Rang: true, Ended: true, Command: Command{Status: -1}}, {ID: 5, Failed: true}, {ID: 6}, {ID: 9}, {ID: 4}}}

// A message parses back as it was sent, and no part of its frame is a frame
func TestAMessageParsesBackAsItWasSent(t *testing.T) {
	for _, m := range []Message{
		&Hello{Alterm: "v0.41.1-0.20270102030405-0123456789ab+dirty"},
		&Attach{Session: 7, Cols: 120, Rows: 40, Dir: "/tmp/é", Argv: []string{"sh", "-c", "echo 'a b'"}},
		&Attach{Cols: 1, Rows: 1},
		&Attach{Cols: 1, Rows: 1, N: 1 << 31, Place: Place{Side: SideBelow, To: 9, At: 3, Name: "dév"}, Over: 1<<31 + 1},
		&Detach{Session: 3}, &Kill{Session: 4, N: 5},
		&Resize{Session: 3, Cols: 80, Rows: 24},
		&Input{Session: 1, Event: terminal.Event{Type: terminal.EventKey, Key: terminal.KeyRune, Rune: '€', Modifiers: terminal.ModAlt, Action: terminal.KeyRepeat}},
		&Input{Session: 1, Event: terminal.Event{Type: terminal.EventKey, Key: terminal.KeyRune, Rune: 'с', Shifted: 'С', Base: 'c', Text: "С",
			Modifiers: terminal.ModShift | terminal.ModNumLock, Report: terminal.KeyReportFull}},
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
		&Error{Text: "no such session", N: 7},
		&Fetch{Session: 9, Kind: FetchLink, N: 1 << 31},
		&Fetched{Session: 9, Kind: FetchSelection, N: 1, Set: 7, Data: "héllo\x00"},
		&Search{Session: 9, N: 1 << 31, Back: true, Lines: 1<<32 + 5, From: Spot{-7, -1}, Text: strings.Repeat("ё ", MaxText/3) + "x"},
		&Search{Session: 9}, &Search{Session: 9, Expr: true, Text: "^a+$"}, &Search{Session: 9, Back: true, Expr: true, Text: "x"},
		&Found{Session: 9, N: 3, Expr: true, Cut: true, Status: -1}, &Found{Session: 9, Found: true, Expr: true}, &Found{N: 1, Expr: true, Why: "missing closing ): `a(`"},
		&Found{Session: 9, N: 3, Found: true, Lines: 1<<40 + 5, First: Spot{-1 << 31, 0}, Last: Spot{23, 1<<31 - 1}, Status: -1, Began: 1<<62 + 1, Took: 1<<40 + 3, Command: 1<<31 + 1},
		&Where{Session: 9, N: 1 << 31, Lines: 1<<40 + 5, At: Spot{-1 << 31, 1<<31 - 1}},
		&Fetch{Session: 9, Kind: FetchLine, N: 1 << 31}, &Fetched{Session: 9, Kind: FetchLine, N: 1, Data: "ls\x1b[m\xff"},
		&Mark{Session: 9, N: 4, Kind: core.MarkLine, Back: true, Lines: 1<<40 + 5, From: Spot{-7, 1<<31 - 1}}, &Look{Session: 9},
		&Facts{Pane: Pane{ID: 9, Copies: 2, Rang: true, Program: "sh", Title: "t", Dir: "/", Host: "h", Command: Command{Mark: 3, Status: -1, Began: 5}},
			CursorColor: 1<<24 | 0x102030, Line: strings.Repeat("\x1b", core.LineMost)},
		&Facts{Pane: Pane{ID: 9, Synced: true, Reads: true}}, &Facts{Pane: Pane{ID: 9, Reads: true}}, &Facts{Pane: Pane{ID: 9, NoEcho: true}},
		&Watch{}, &Watch{Reports: true}, &Watch{Answers: true}, &Watch{Script: true}, &Watch{Hellos: true}, &Watch{Lines: true}, &Watch{Follows: true}, &Watch{Pins: true}, &Watch{Reports: true, Script: true, Hellos: true, Lines: true, Follows: true, Pins: true}, &Become{}, &Become{Path: "/a b/é"}, &Line{Session: 1 << 31, N: -1}, &Line{Session: 2, N: 9, X: 1 << 16, Text: "a\x1b字"},
		&Start{Attach: Attach{Cols: 1, Rows: 1, Dir: "/", Argv: []string{"sh"}, N: 3, Place: Place{Side: SideLeft, To: 9}}, Stay: true}, &Start{},
		&Typed{Session: 9, Text: "a\x00\xff\n", Event: terminal.Event{Type: terminal.EventKey, Key: terminal.KeyEnter}}, &Typed{Session: 9},
		&Typed{Session: 9, Event: terminal.Event{Type: terminal.EventPaste, Text: "a\nb"}},
		&Colors{}, &Colors{Colors: []uint32{0, 1<<24 | 0x010203, core.ColorsLen - 1: 1<<25 - 1}},
		&Report{Session: 1 << 31, At: 1<<62 + 1, Text: "é"}, &Asked{Session: 9, N: 1 << 31, Sel: core.SelPrimary}, &Answer{Session: 9, N: 2, Data: "a\x00\xff"},
		&Change{N: 1, Do: SplitShare, ID: 1 << 31, Shares: []uint16{Whole - 9, 9}},
		&Change{N: 2, Do: PaneSend, ID: 4, Place: Place{Name: "new"}},
		&Tree{}, tree, &Tree{N: 1, Pins: make([]uint32, MaxPins)}, &Tree{Order: []uint32{1}, Pins: []uint32{9, 0, 1 << 31, 0, 0, 0, 0, 0, 0, 7}},
		&Change{N: 3, Do: PanePin, ID: 4, Place: Place{At: MaxPins}},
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
	hello := Append(nil, &Hello{Alterm: "v0.41.0"})
	for at, version := range map[int]int{5: 0, 9: Version + 1, len(hello) - 12: Version} { // its mark, its version, its extra
		frame := slices.Clone(hello)
		frame[at]++
		if _, err := Parse(TypeHello, frame[5:]); !errors.Is(err, ErrPeer) || err != error(PeerError{version}) {
			t.Errorf("a hello changed at byte %d: %v of version %v, want %v of %d", at, err, err, ErrPeer, version)
		}
	}
}

// The words of a hand-over are no message, and their bytes are those every version reads
func TestTheWordsOfAHandOverHoldStill(t *testing.T) {
	frame := AppendWord(nil, WordBecome, "/bin/alterm")
	if want := "\x11\x00\x00\x00\xffaltm\x01/bin/alterm"; string(frame) != want {
		t.Errorf("the ask is %q, want %q", frame, want)
	}
	kind, payload, rest, err := Next(frame)
	if _, perr := Parse(kind, payload); kind != TypeWord || err != nil || len(rest) != 0 || perr == nil {
		t.Errorf("it splits into type %d, %v, %d bytes left, a message: %v", kind, err, len(rest), perr == nil)
	}
	if w, text, err := ParseWord(payload); w != WordBecome || text != "/bin/alterm" || err != nil {
		t.Errorf("it says %d and %q, %v", w, text, err)
	}
	for _, payload := range []string{"", "alt", "altm", "blah\x01x"} {
		if _, _, err := ParseWord([]byte(payload)); err != ErrPayload {
			t.Errorf("%q: %v, want %v", payload, err, ErrPayload)
		}
	}
}

// A text to search for, a name a client gives and those a Tree has are refused where one is
// longer than its bound, no UTF-8, or no text of a line, for its control characters
func TestATextNoLineHoldsIsRefused(t *testing.T) {
	for most, with := range map[int][]func(string) Message{
		MaxText:   {func(s string) Message { return &Search{Text: s} }},
		MaxReport: {func(s string) Message { return &Report{Text: s} }, func(s string) Message { return &Found{Why: s} }},
		MaxAlterm: {func(s string) Message { return &Hello{Alterm: s} }},
		MaxName: {
			func(s string) Message { return &Attach{Place: Place{Name: s}} },
			func(s string) Message { return &Change{Do: TabName, Place: Place{Name: s}} },
			func(s string) Message { return &Tree{Groups: []Group{{Name: s}}} },
			func(s string) Message { return &Tree{Tabs: []Tab{{Name: s, Focus: 1, Parts: []Part{{ID: 1}}}}} },
			func(s string) Message { return &Tree{Panes: []Pane{{Program: s}}} },
			func(s string) Message { return &Tree{Panes: []Pane{{Title: s}}} },
			func(s string) Message { return &Tree{Panes: []Pane{{Host: s}}} },
		},
	} {
		for _, message := range with {
			for _, text := range []string{strings.Repeat("a", most+1), "a\xff", "a\nb", "a\x00", "\x1b[m", "\u009b", strings.Repeat("a", most), "é"} {
				m, want := message(text), error(ErrPayload)
				if text[0] != '\x1b' && len(text) <= most && strings.Trim(text, "aé") == "" {
					want = nil
				}
				if _, err := Parse(m.Type(), Append(nil, m)[5:]); err != want {
					t.Errorf("%T of %.20q, %d bytes: %v, want %v", m, text, len(text), err, want)
				}
			}
		}
	}
}

// A Tree is refused whose tab is not one whole: parts too few or too many, a split of one,
// shares that do not come to all of it, a pane twice or too many, or a focus on none of them
func TestATabThatIsNoWholeIsRefused(t *testing.T) {
	const half = Whole / 2
	many := []Part{{ID: 1, Of: MaxPanes + 1}}
	for i := range uint32(MaxPanes) {
		many = append(many, Part{ID: 1 + i, Share: 1})
	}
	many = append(many, Part{ID: MaxPanes + 1, Share: Whole - MaxPanes})
	for name, parts := range map[string][]Part{
		"no part":                 nil,
		"a part past the whole":   {{ID: 1}, {ID: 2, Share: half}},
		"a split cut short":       {{ID: 1, Of: 2}, {ID: 1, Share: half}},
		"a split of one":          {{ID: 1, Of: 1}, {ID: 1, Share: half}},
		"a split of one below":    {{ID: 1, Of: 2}, {ID: 1, Share: half}, {ID: 2, Share: half, Of: 1}, {ID: 2, Share: half}},
		"shares short of a whole": {{ID: 1, Of: 2}, {ID: 1, Share: half}, {ID: 2, Share: half - 1}},
		"shares past it below":    {{ID: 1, Of: 2}, {ID: 1, Share: half}, {ID: 2, Share: half, Of: 2}, {ID: 2, Share: half}, {ID: 3, Share: half + 1}},
		"a part of no share":      {{ID: 1, Of: 3}, {ID: 1, Share: half}, {ID: 2, Share: half}, {ID: 3}},
		"a share of the whole's":  {{ID: 1, Share: half}},
		"a pane twice":            {{ID: 1, Of: 2}, {ID: 1, Share: half}, {ID: 1, Share: half}},
		"a focus on none":         {{ID: 2, Of: 2}, {ID: 2, Share: half}, {ID: 3, Share: half}},
		"too many panes":          many,
	} {
		if _, err := Parse(TypeTree, Append(nil, &Tree{Tabs: []Tab{{Focus: 1, Parts: parts}}})[5:]); err != ErrPayload {
			t.Errorf("%s: %v, want %v", name, err, ErrPayload)
		}
	}
	if _, err := Parse(TypeTree, Append(nil, &Tree{Panes: []Pane{{Dir: strings.Repeat("d", MaxDir+1)}}})[5:]); err != ErrPayload {
		t.Errorf("a directory past its bound: %v, want %v", err, ErrPayload)
	}
}

// Which of two alterms is the older is told by what Go names their builds: of commits that no tag is
// ahead of by their time, of those behind a tag, or at one, and of one changed since as of its commit.
// One whose build names none is neither.
func TestAnAltermIsOlderAsItsBuildWasMade(t *testing.T) {
	for _, of := range []struct {
		a, b string
		same bool
	}{{"v0.55.0+20270102030405.abcdefabcdef", "v0.55.0+20270102030405.abcdefabcdef", true}, {"v0.55.0+20270102030405.abcdefabcdef", "v0.55.0+20270102030406.abcdefabcdef", false},
		{"v0.55.0", "v0.55.0", false}, {"", "", false}, {"v0.55.0+20270102030405.abcdefabcdef.dirty", "v0.55.0+20270102030405.abcdefabcdef.dirty", false}} {
		if Same(of.a, of.b) != of.same {
			t.Errorf("%q and %q are the same: %v", of.a, of.b, !of.same)
		}
	}
	named := []string{"v0.0.0-20261231054105-fd7b45465b7f+dirty", "v0.55.0+20270102030405.fbcdefabcdef", "v0.55.0+20270102030406.0bcdefabcdef.dirty", "v0.55.1+20260102030406.0bcdefabcdef"}
	for i, a := range named {
		for j, b := range named {
			if got := Older(a, b); got != (i < j) {
				t.Errorf("%s is older than %s: %v", a, b, got)
			}
		}
		if i > 0 && (Older(a, "v0.55.0") || Older("v0.55.0", a) != (i == 3)) {
			t.Errorf("%s is older or newer than its version alone", a)
		}
	}
	for _, tool := range []string{"go", "git"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(err)
		}
	}
	dir := t.TempDir()
	at := 0
	run := func(argv ...string) string {
		t.Helper()
		cmd := exec.Command(argv[0], argv[1:]...)
		when := fmt.Sprintf("2027-01-02T03:04:%02dZ", at)
		cmd.Dir, cmd.Env = dir, append(os.Environ(), "GIT_AUTHOR_DATE="+when, "GIT_COMMITTER_DATE="+when, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull,
			"GOPROXY=off", "GOFLAGS=", "GOWORK=off")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%q: %v: %s", argv, err, out)
		}
		return string(out)
	}
	write := func(text string) {
		if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"+text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	built := func(flags ...string) string {
		run(append([]string{"go", "build", "-o", "it"}, flags...)...)
		_, mod, _ := strings.Cut(run("go", "version", "-m", "it"), "\tmod\t")
		line, _, _ := strings.Cut(mod, "\n")
		if fields := strings.Fields(line); len(fields) > 1 && fields[1] != "(devel)" {
			return fields[1]
		}
		return ""
	}
	commit := func() {
		at++
		write(fmt.Sprintf("\n// %d\n", at))
		run("git", "add", "-A")
		run("git", "-c", "user.name=a", "-c", "user.email=a", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "a")
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.org/it\n\ngo 1.27\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("it\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run("git", "init", "-q")
	var all []string // in the order they were made
	for _, tag := range []string{"", "", "v0.41.0", "", "", "v0.41.1", "", "v0.100.0"} {
		if commit(); tag != "" {
			run("git", "tag", tag)
		}
		all = append(all, built())
	}
	none := built("-buildvcs=false")
	if want := "v0.0.0-20270102030401-"; !strings.HasPrefix(all[0], want) || all[2] != "v0.41.0" || !strings.HasPrefix(all[3], "v0.41.1-0.20270102030404-") || none != "" {
		t.Fatalf("the builds are named %q, and one of no version %q", all, none)
	}
	for i, a := range all {
		for j, b := range all {
			if got := Older(a, b); got != (i < j) {
				t.Errorf("%s is older than %s: %v", a, b, got)
			}
		}
		if Older(a, none) || Older(none, a) || Older(a, "(devel)") || Older("v0.41", a) {
			t.Errorf("%s is older or newer than one that names none", a)
		}
	}
	write("\n// changed since\n")
	if a, last := built(), all[len(all)-1]; a == last || Older(a, last) || Older(last, a) || !Older(all[0], a) {
		t.Errorf("%s, of a commit's files changed, is older or newer than %s", a, last)
	}
}

// The color that a program set for the cursor and how many lines an editor said go with an update as they
// change, and with no other: an update with neither is what it was
func TestAColorAndACountGoAsTheyChange(t *testing.T) {
	st := core.State{Cols: 1, Rows: 1, Cursor: 6, Keys: 3}
	none := Append(nil, &Update{Seq: 1, State: st})
	st.CursorColor = 1<<24 | 0x102030
	if unsaid := Append(nil, &Update{Seq: 1, State: st}); !slices.Equal(none, unsaid) {
		t.Errorf("an update that does not say the color is %q, and with none set %q", unsaid, none)
	}
	said := Append(nil, &Update{Seq: 1, State: st, Recolored: true})
	if u := parsed(t, said).(*Update); !u.Recolored || u.State != st || len(said) != len(none)+4 {
		t.Errorf("one that says it is of %d bytes, for %d, and parses as %+v", len(said), len(none), u)
	}
	st.Edits = 1 << 31 // and how many lines an editor said alike
	if b := Append(nil, &Update{Seq: 1, State: st}); !slices.Equal(b, none) {
		t.Errorf("an update that does not say how many lines there were is %q, and with none %q", b, none)
	}
	said = Append(nil, &Update{Seq: 1, State: st, Recolored: true, Edited: true})
	if u := parsed(t, said).(*Update); !u.Recolored || !u.Edited || u.State != st || len(said) != len(none)+8 {
		t.Errorf("one that says both is of %d bytes, for %d, and parses as %+v", len(said), len(none), u)
	}
	st.CursorColor = 1
	if _, err := Parse(TypeUpdate, Append(nil, &Update{State: st, Recolored: true})[5:]); err != ErrPayload {
		t.Errorf("a color that is none: %v, want %v", err, ErrPayload)
	}
}

// A line that no core keeps is refused: of a question or a cursor there is none of, one that begins and
// holds something, and a text too long, with a NUL or that is no UTF-8
func TestALineNoEditorSaidIsRefused(t *testing.T) {
	whole := strings.Repeat("a", core.LineMost)
	for _, m := range []Line{{N: 9, X: core.LineMost, Text: whole}, {N: -1}, {Text: "é\x1b\n"}} {
		if got := parsed(t, Append(nil, &m)).(*Line); *got != m {
			t.Errorf("%.80q parses as %.80q", fmt.Sprint(m), fmt.Sprint(*got))
		}
	}
	for _, m := range []Line{{N: 10}, {N: -2}, {X: core.LineMost + 1}, {X: -1}, {N: -1, X: 1}, {N: -1, Text: "a"}, {Text: whole + "a"}, {Text: "a\x00"}, {Text: "\xff"}} {
		if _, err := Parse(TypeLine, Append(nil, &m)[5:]); err != ErrPayload {
			t.Errorf("%.80q: %v, want %v", fmt.Sprint(m), err, ErrPayload)
		}
	}
}

// Colors past the last there is, or a word that is none, are refused
func TestColorsThereAreNoneOfAreRefused(t *testing.T) {
	for _, colors := range [][]uint32{make([]uint32, core.ColorsLen+1), {0, 1}, {0, 1 << 25}} {
		if _, err := Parse(TypeColors, Append(nil, &Colors{Colors: colors})[5:]); err != ErrPayload {
			t.Errorf("%d colors, %#x: %v, want %v", len(colors), colors[:2], err, ErrPayload)
		}
	}
}

// What a peer of before the mode of no echo, and of before a search by an expression, does not know of is told in
// bits that it passes over: no message that it may be sent is longer for them, and what an expression alone has
// behind the rest is there only where one was asked for and refused
func TestAPeerOfBeforeMeetsNoLongerMessage(t *testing.T) {
	for _, m := range [][2]Message{{&Search{Back: true, Text: "a"}, &Search{Back: true, Expr: true, Text: "a"}}, {&Found{N: 1}, &Found{N: 1, Expr: true, Cut: true}},
		{&Facts{}, &Facts{Pane: Pane{NoEcho: true}}}, {&Update{State: core.State{Cols: 1, Rows: 1}}, &Update{State: core.State{Cols: 1, Rows: 1, Modes: ModeNoEcho}}}} {
		if was, is := Append(nil, m[0]), Append(nil, m[1]); len(was) != len(is) || slices.Equal(was, is) {
			t.Errorf("%T is of %d bytes, and with the new told %d", m[0], len(was), len(is))
		}
	}
	whole := Append(nil, &Found{N: 1, Expr: true})[5:]
	for _, more := range []string{"\x00", "\x00\x00\x00\x00", "\x01\x00\x00\x00", "\x01\x00\x00\x00a\x00"} {
		if _, err := Parse(TypeFound, append(slices.Clone(whole), more...)); err != ErrPayload {
			t.Errorf("a Found with %q behind it: %v, want %v", more, err, ErrPayload)
		}
	}
}

// The pins lie behind all else of a Tree, for a client that asked, and are the places there are or none
func TestATreeHasItsPinsWholeOrNone(t *testing.T) {
	bare, pinned := &Tree{N: 1, Order: []uint32{}}, &Tree{N: 1, Order: []uint32{}, Pins: make([]uint32, MaxPins)}
	b, all := Append(nil, bare)[5:], Append(nil, pinned)[5:]
	if !bytes.HasPrefix(all, b) || len(all) != len(b)+2+4*MaxPins {
		t.Errorf("with pins a tree of %d bytes is of %d", len(b), len(all))
	}
	for n := len(b) + 1; n < len(all); n++ {
		if _, err := Parse(TypeTree, all[:n]); err != ErrPayload {
			t.Errorf("with %d bytes of its pins it is taken, %v", n-len(b), err)
		}
	}
	for _, n := range []int{0, 1, MaxPins - 1, MaxPins + 1} {
		if _, err := Parse(TypeTree, ids(slices.Clone(b), make([]uint32, n))); err != ErrPayload {
			t.Errorf("with %d pins it is taken, %v", n, err)
		}
	}
	held := Tree{Pins: []uint32{5}}
	if bare.Apply(&held); !slices.Equal(held.Pins, []uint32{5}) {
		t.Errorf("one with none has a copy's be %v", held.Pins)
	}
	if pinned.Apply(&held); !slices.Equal(held.Pins, pinned.Pins) {
		t.Errorf("one with pins has a copy's be %v", held.Pins)
	}
}

// The longest Tree there can be is as long as treeMost says, which a frame holds
func TestTheLongestTreeIsAFrame(t *testing.T) {
	name, all := strings.Repeat("n", MaxName), &Tree{Pins: make([]uint32, MaxPins)}
	for id := range uint32(MaxSessions) {
		all.Order = append(all.Order, id)
		all.Groups = append(all.Groups, Group{ID: id, Name: name, Tabs: []uint32{id}})
		all.Tabs = append(all.Tabs, Tab{ID: id, Focus: id, Name: name, Parts: []Part{{ID: id}}})
		all.Panes = append(all.Panes, Pane{ID: id, Program: name, Title: name, Host: name, Dir: strings.Repeat("d", MaxDir)})
	}
	frame := Append(nil, all)
	if len(frame)-4 != treeMost {
		t.Errorf("a Tree of all there can be is %d bytes, and treeMost says %d", len(frame)-4, treeMost)
	}
	if got := parsed(t, frame); !reflect.DeepEqual(got, all) {
		t.Error("it parses back as another")
	}
}

// An update applied is the sender's screen: whatever rows change and however far
// the screen scrolls between two updates, the receiver's copy of its cells and
// of their extras ends equal
func TestAnUpdateAppliedIsTheSendersScreen(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	cell := func() core.Cell {
		return core.Cell{Rune: rune('a' + rng.IntN(26)), Fg: color.RGB{R: uint8(rng.IntN(256))}, Attrs: terminal.Attr(rng.IntN(1 << 10))}
	}
	extra := func() core.Extra {
		if rng.IntN(3) == 0 {
			return core.Extra{}
		}
		return core.Extra{Link: rng.Uint32(), Under: color.RGB{G: uint8(rng.IntN(256))}, Kind: uint8(rng.IntN(3))}
	}
	for _, size := range [][2]int{{1, 1}, {7, 3}, {80, 24}, {33, 130}} {
		cols, rows := size[0], size[1]
		sender, receiver := make([]core.Cell, cols*rows), make([]core.Cell, cols*rows)
		inks, received := make([]core.Extra, cols*rows), make([]core.Extra, cols*rows)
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
				copy(inks, inks[cols:])
				copy(dirty, shifted(dirty, rows))
				for x := range cols {
					sender[(rows-1)*cols+x], inks[(rows-1)*cols+x] = cell(), core.Extra{}
				}
				dirty[(rows-1)>>6] |= 1 << ((rows - 1) & 63)
				scrolled++
			}
			for range rng.IntN(rows + 1) {
				y, x := rng.IntN(rows), rng.IntN(cols)
				sender[y*cols+x], inks[y*cols+x] = cell(), extra()
				dirty[y>>6] |= 1 << (y & 63)
			}
			planes := make([]uint64, len(dirty))
			for y := range rows {
				if slices.ContainsFunc(inks[y*cols:(y+1)*cols], func(e core.Extra) bool { return e != core.Extra{} }) {
					planes[y>>6] |= dirty[y>>6] & (1 << (y & 63))
				}
			}
			st := core.State{Cols: int32(cols), Rows: int32(rows), CursorX: int32(rng.IntN(cols)), Lines: uint64(seq), Keys: 5, Copies: seq, Commands: seq, Dirs: 2, Status: -1, Mark: 3}
			frame := Append(nil, &Update{Session: 1, Seq: seq, Scrolled: scrolled, State: st, Dirty: dirty, Wraps: dirty, Planes: planes,
				Row: func(y int) []core.Cell { return sender[y*cols:] }, Extra: func(y int) []core.Extra { return inks[y*cols:] }})
			u := parsed(t, frame).(*Update)
			if u.Seq != seq || u.Scrolled != scrolled || u.State != st || !slices.Equal(u.Dirty, dirty) || !slices.Equal(u.Wraps, dirty) ||
				!slices.Equal(u.Planes, planes) {
				t.Fatalf("%dx%d: update %d parsed as %+v", cols, rows, seq, u)
			}
			u.Apply(receiver)
			u.ApplyExtras(received)
			if !slices.Equal(sender, receiver) || !slices.Equal(inks, received) {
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
		"extras of a row not marked": Append(nil, &Update{State: core.State{Cols: 3, Rows: 2}, Dirty: []uint64{1}, Planes: []uint64{2},
			Row: row, Extra: func(int) []core.Extra { return make([]core.Extra, 3) }})[5:],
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
			Planes: []uint64{1 << 3}, Row: func(y int) []core.Cell { return cells[y*4:] },
			Extra: func(y int) []core.Extra { return make([]core.Extra, 4) }}),
		Append(nil, &Update{Session: 2, Seq: 9, Scrolled: 2, State: core.State{Cols: 4, Rows: 3, Bells: 1}, Dirty: []uint64{2},
			Row: func(y int) []core.Cell { return cells[y*4:] }}),
	}
	var kept Update
	for _, frame := range frames {
		err, u := kept.Parse(frame[5:]), parsed(t, frame).(*Update)
		if err != nil || kept.Session != u.Session || kept.Seq != u.Seq || kept.Scrolled != u.Scrolled || kept.State != u.State ||
			!slices.Equal(kept.Wraps, u.Wraps) || !slices.Equal(kept.Dirty, u.Dirty) || !slices.Equal(kept.Planes, u.Planes) ||
			!slices.Equal(kept.cells, u.cells) || !slices.Equal(kept.extras, u.extras) {
			t.Errorf("parsed into one kept as %+v, %v; Parse makes %+v", kept, err, u)
		}
	}
	if n := testing.AllocsPerRun(100, func() { kept.Parse(frames[0][5:]) }); n != 0 {
		t.Errorf("an update parsed into one kept: %v allocations", n)
	}
}

// History's rows are copied out as they were sent, with the lines they are
// numbered against and their extras, and rows whose extras are marked but not
// among them are refused
func TestRowsAreCopiedOutAsSent(t *testing.T) {
	cells, extras := make([]core.Cell, 3*5), make([]core.Extra, 3*5)
	for i := range cells {
		cells[i] = core.Cell{Rune: rune('a' + i), Bg: color.RGB{B: uint8(i)}}
	}
	extras[2*5+1] = core.Extra{Link: 9, Kind: core.UnderIndex}
	sent := &Rows{Session: 4, Row: -9, Cols: 5, Lines: 1<<40 + 3, Wraps: []uint64{2}, Planes: []uint64{4}, Cells: cells, Extras: extras}
	r := parsed(t, Append(nil, sent)).(*Rows)
	got, gotExtras := make([]core.Cell, len(cells)), slices.Repeat([]core.Extra{{Link: 1}}, len(cells))
	r.Copy(got)
	if r.CopyExtras(gotExtras); r.Session != 4 || r.Row != -9 || r.Lines != 1<<40+3 || r.N() != 3 || !slices.Equal(r.Wraps, []uint64{2}) ||
		!slices.Equal(got, cells) || !slices.Equal(gotExtras, extras) {
		t.Errorf("parsed %+v holding %d rows, its cells %v and extras %v", r, r.N(), got, gotExtras)
	}
	past := Append(nil, &Rows{Cols: 5, Planes: []uint64{8}, Cells: cells, Extras: slices.Repeat(extras, 2)})
	if _, err := Parse(TypeRows, past[5:]); err != ErrPayload {
		t.Errorf("rows whose extras are marked past them: %v, want %v", err, ErrPayload)
	}
}

// Whatever bytes arrive are frames of messages or refused, and an update or
// rows among them is applied without reading past what arrived
func FuzzAnyBytesAreMessagesOrRefused(f *testing.F) {
	cells := make([]core.Cell, 6)
	extras := make([]core.Extra, 6)
	for _, m := range []Message{&Hello{}, &Attach{Argv: []string{"a"}}, &Sessions{List: []Session{{Title: "t"}}},
		&Rows{Cols: 3, Planes: []uint64{2}, Cells: cells, Extras: extras}, &Input{Event: terminal.Event{Type: terminal.EventPaste, Text: "x"}},
		&Input{Event: terminal.Event{Type: terminal.EventKey, Key: terminal.KeyRune, Rune: 'x', Text: "x", Report: terminal.KeyReportFull}},
		&Fetch{Kind: FetchClusters, N: 3}, &Fetched{Kind: FetchLink, Data: "u"},
		&Search{N: 1, Back: true, Lines: 1 << 33, From: Spot{-9, -1}, Text: "ё x"}, &Found{N: 1, Found: true, First: Spot{-9, 2}, Last: Spot{-8, 0}}, &Found{N: 1, Expr: true, Why: "é"},
		&Mark{N: 2, Kind: 4, From: Spot{-9, -1}}, &Look{Session: 1}, &Facts{Pane: Pane{ID: 1, Host: "h", Command: Command{Status: -1}}, CursorColor: 1 << 24, Line: "l\x1b"},
		&Where{Session: 1, N: 2, Lines: 1 << 33, At: Spot{-9, 2}}, &Hello{Alterm: "v0.41.0"}, &Update{State: core.State{Cols: 3, Rows: 2, CursorColor: 1<<24 | 5}, Recolored: true},
		&Line{Session: 1, N: 3, X: 2, Text: "a é"}, &Update{State: core.State{Cols: 3, Rows: 2, Edits: 7}, Edited: true},
		&Update{State: core.State{Cols: 3, Rows: 2}, Dirty: []uint64{3}, Planes: []uint64{1}, Row: func(int) []core.Cell { return cells },
			Extra: func(int) []core.Extra { return extras }},
		&Attach{N: 3, Place: Place{Side: SideRight, To: 1}}, &Kill{Session: 1, N: 4}, &Error{Text: "no pane 1", N: 4}, &Watch{Reports: true},
		&Colors{Colors: []uint32{0, 1<<24 | 0x010203}}, &Report{Session: 1, At: 5, Text: "é"}, &Asked{Session: 1, N: 2, Sel: 1}, &Answer{Session: 1, N: 2, Data: "x"},
		&Change{N: 5, Do: SplitShare, ID: 1, Shares: []uint16{1, 2}}, &Change{Do: GroupName, Place: Place{At: 2, Name: "é"}},
		&Start{Attach: Attach{Argv: []string{"a"}, N: 2, Place: Place{Side: SideRight, To: 1}}, Stay: true}, &Typed{Session: 1, Text: "a\x00", Event: terminal.Event{Type: terminal.EventKey, Key: terminal.KeyEnter}}, tree} {
		f.Add(Append(nil, m))
	}
	f.Add(Append(Append(nil, tree), &Tree{N: 2, Order: []uint32{1}, Groups: []Group{{ID: 1, Tabs: []uint32{2, 2, 5}}}}))
	f.Fuzz(func(t *testing.T, buf []byte) {
		var kept Tree
		for {
			kind, payload, rest, err := Next(buf)
			if err != nil || kind == 0 {
				return
			}
			buf = rest
			const most = MaxFrame / cellSize // past which a client takes no screen
			switch m, _ := Parse(kind, payload); m := m.(type) {
			case *Update:
				if int(m.State.Cols)*int(m.State.Rows) > most {
					continue
				}
				m.Apply(make([]core.Cell, int(m.State.Cols)*int(m.State.Rows)))
				m.ApplyExtras(make([]core.Extra, int(m.State.Cols)*int(m.State.Rows)))
			case *Rows:
				if m.N()*m.Cols > most {
					continue
				}
				m.Copy(make([]core.Cell, m.N()*m.Cols))
				m.CopyExtras(make([]core.Extra, m.N()*m.Cols))
			case *Tree:
				m.Apply(&kept)
				for _, tab := range kept.Tabs {
					if !tab.sound() {
						t.Fatalf("tab %d is kept as %+v", tab.ID, tab)
					}
				}
			case *Search:
				if len(m.Text) > MaxText || !utf8.ValidString(m.Text) || strings.ContainsAny(m.Text, "\x00\n\x1b\u0085") {
					t.Fatalf("a search for %q is taken", m.Text)
				}
			case *Found:
				if len(m.Why) > MaxReport || !utf8.ValidString(m.Why) || strings.ContainsAny(m.Why, "\x00\n\x1b\u0085") {
					t.Fatalf("an expression refused by %q is taken", m.Why)
				}
			case *Facts:
				if len(m.Line) > core.LineMost || m.CursorColor>>25 != 0 {
					t.Fatalf("facts of a line of %d bytes and the color %#x are taken", len(m.Line), m.CursorColor)
				}
			case *Colors:
				if len(m.Colors) > core.ColorsLen || slices.ContainsFunc(m.Colors, func(w uint32) bool { return w>>25 != 0 }) {
					t.Fatalf("the colors %#x are taken", m.Colors)
				}
			case *Report:
				if len(m.Text) > MaxReport || !utf8.ValidString(m.Text) || strings.ContainsAny(m.Text, "\x00\n\x1b\u0085") {
					t.Fatalf("a report of %q is taken", m.Text)
				}
			}
		}
	})
}
