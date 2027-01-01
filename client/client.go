// Package client is a connection to the server and the copy it keeps of each
// session's screen, drawn through package view on the terminal.Terminal a front
// end opened: the terminal alterm was started from, or a window. A frame goes
// only when the terminal takes it at once, and an update is acknowledged once
// the frame showing it is flushed: a slow terminal is sent fewer, whole frames.
package client

import (
	"errors"
	"fmt"
	"io"
	"math"
	"math/bits"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
	"unsafe"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/edit"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// Ask is what a client asks of the server as it starts: to show session Session, or Group by its
// name, or with neither the group shown last; or New, a tab running Argv, the server's shell with
// none, in Group, made where there is none, or with "" in the group shown last. Where the server
// has no group it is New.
type Ask struct {
	Session uint32
	Group   string
	New     bool
	Argv    []string
	Again   *Again      // what this client was as another binary, nil for one that begins: its group goes before those
	First   func() bool // whether the user is to be told how alterm is controlled, asked once it can be shown, nil for not
}

// The bounds a client keeps to: the server's answers as it starts, a write the
// server must take, a frame tried again while the terminal would hold it, the
// terminal's bell from one ring to the next, a paste's part, a title, a screen's
// cells (what one update can hold)
const (
	answerWait = 5 * time.Second
	writeWait  = 10 * time.Second
	retryAfter = 4 * time.Millisecond
	bellEvery  = 200 * time.Millisecond
	pasteBytes = 1 << 20
	titleBytes = 256
	maxCells   = wire.MaxFrame / int(unsafe.Sizeof(core.Cell{}))
)

// newsFor is how long before a client came what the server has to tell may have come to be, for the strip
// to say it: a client that comes later had another before it that did
const newsFor = 10 * time.Second

// lookingMost is how long a client waits at most for another that looks for a group of its own, as it does
const lookingMost = time.Second

// guardsMost bounds the guards a client asks for past its first, one as each before it
// ends: what ended that may end every one
const guardsMost = 3

// Run is a client from start to end: it reaches the server, starting one where
// none runs, shows what ask names on the screen open makes, sends its keys,
// pointer, pastes and focus there, and ends as the last group does, as it is told to
// or the screen closes: what it showed goes on. The screen is left as it was found. An
// error beside the screen open makes is said on the strip until a key.
func Run(open func() (terminal.Terminal, error), cfg config.Config, ask Ask) error {
	came := time.Now()
	conn, r, err := connect(true, cfg)
	for n := 0; n < 5 && ask.Again != nil && errors.Is(err, os.ErrDeadlineExceeded); n++ { // the server becomes that binary too
		conn, r, err = connect(true, cfg)
	}
	if err != nil {
		return err
	}
	defer conn.Close()
	first, err := request(conn, r, wire.TypeTree, watch(cfg))
	if err != nil {
		return err
	}
	tree := first.(*wire.Tree)
	if ask.Again != nil {
		if ask.Group = ask.Again.Group; ask.within(tree) != nil { // it ended meanwhile
			ask.Group = ""
		}
	}
	if err := ask.within(tree); err != nil {
		return err
	}
	if err := ask.lacks(&cfg, tree); err != nil {
		return err
	}
	term, lacks := open()
	if term == nil {
		return lacks
	}
	if err := term.Init(); err != nil {
		return err
	}
	defer term.Fini()
	c := newClient(term, conn, cfg)
	if c.came = came; lacks != nil {
		c.message = lacks.Error()
	}
	if ask.Again != nil {
		c.again(ask.Again)
	}
	if cfg.Refused != nil {
		c.adds(refusedAs(cfg.Refused, "settings") + map[bool]string{true: restUsed, false: "; the defaults are used"}[cfg.Rest])
	}
	if cfg.Says != "" {
		c.adds(cfg.Says)
	} else if cfg.Here && cfg.Refused == nil {
		c.adds("using the settings of this directory, ./" + filepath.Base(cfg.File))
	}
	c.warn()
	c.serves(r.alterm)
	if cfg.Off&config.FeatureGroups != 0 && ask.Session == 0 && ask.Group == "" { // looked at now, as a window took its time to open
		c.looking = locked(filepath.Join(filepath.Dir(config.Socket()), "window.lock"), lookingMost)
		defer c.looking.Close()
		ask.Group = ownGroup(cfg, ask.New)
	}
	if err := c.enlist(tree, ask); err != nil {
		return err
	}
	if ask.First != nil && ask.First() {
		c.welcomes()
	}
	defer c.strip.rest()
	defer c.script.end()
	if err := c.run(r); err != nil || c.becomes == nil {
		return err
	}
	return c.becomes
}

// watch is what a client asks to be told of
func watch(cfg config.Config) *wire.Watch {
	return &wire.Watch{Reports: true, Answers: cfg.ProgramPaste, Hellos: true, Lines: cfg.Line.Vi, Follows: follows, Pins: true}
}

// within is why a tree has not what is asked for, nil where it has
func (a Ask) within(t *wire.Tree) error {
	var all wire.Tree
	t.Apply(&all)
	g, _ := placeOf(&all, a.Session)
	switch {
	case a.New:
	case a.Session != 0 && g == nil:
		return fmt.Errorf("no session %d", a.Session)
	case a.Group != "" && !slices.ContainsFunc(all.Groups, func(g wire.Group) bool { return g.Name == a.Group }):
		return fmt.Errorf("no group %s", a.Group)
	}
	return nil
}

// enlist takes the first tree and shows what is asked for there
func (c *client) enlist(t *wire.Tree, a Ask) error {
	if err := c.keep(t); err != nil {
		return err
	}
	if c.group = c.tree.Last; c.groupOf(c.group) == nil && len(c.tree.Order) > 0 {
		c.group = c.tree.Order[0]
	}
	if i := slices.IndexFunc(c.tree.Groups, func(g wire.Group) bool { return g.Name == a.Group }); i >= 0 && a.Group != "" {
		c.group = c.tree.Groups[i].ID
	} else if a.Group != "" {
		c.group = 0
	}
	switch g := c.groupOf(c.group); {
	case a.New || g == nil:
		at := wire.Place{Name: a.Group}
		if g != nil {
			at = wire.Place{To: g.ID}
		}
		c.start(a.Argv, at, "", (*client).showStarted)
	case a.Session != 0:
		of, tab := placeOf(&c.tree, a.Session)
		c.goTo(of.ID, tab.ID, a.Session)
	default:
		c.lead(g)
		c.heed()
	}
	c.retold()
	return nil
}

// session is what a client has of a pane, by its session: that one's screen as its last update left
// it, how the frame shows that, and the history its view asks for scrolled back. Those shown are
// attached; one hidden is kept for its view alone.
type session struct {
	id       uint32
	of       *record
	screen   view.Screen
	pane     view.Pane
	grounds  [2]function // what gives its ground, without the focus and with it
	ends     int64       // when its last command ended, as far as what is run for that was told, 1 for none and 0 for not yet
	shown    bool
	attached bool
	joined   time.Time // when that was asked for
	title    string    // as its program set it since
	titled   bool
	seq      uint32 // the last update applied
	ink      uint32 // the color its program set for its cursor, as State.CursorColor has one, 0 for none
	owes     bool   // which is not acknowledged yet
	applied  bool   // one was, since it was attached
	asking   bool   // a History is out
	asked    bool   // and no other goes until s changes or an answer brings lines
	past     bool   // the last one's answer is of an update still to come
	ahead    int64  // the lines sent to history that one counted past the update before it
	since    time.Time
	sought   sought // what its view scrolled back showed, to be found again
	told     size   // the size this client told it last

	sel  *selection // the cells selected
	mode *mode      // the mode that selects by keys, nil where it is off
	line *line      // the line at its shell's prompt, nil where none is known to be edited here

	fails *fails // the commands that failed among its lines, nil where the settings show none
	began int64  // when its last command did, as an update that said so came, in nanoseconds since 1970
	there *there // the command that its view stands at, nil live and where none is known yet,
	finds *there // and the one that is asked for

	// Its links: whether any cell sent held an extra, and each link's URI once asked for, ""
	// until it is here
	linked bool
	uris   map[uint32]string

	// The colors its program set: the State's Colors its screen's Palette was read
	// at, whether a Fetch of a newer one is out, and when that went
	colors   uint32
	coloring bool
	colored  time.Time

	// Its clusters, in its screen's Names: whether a Fetch of those made since is
	// out, and when that went
	naming bool
	named  time.Time
}

// client is a client's state between a message and a frame
type client struct {
	term terminal.Terminal
	w    io.Writer // to the server
	out  []byte    // what the next write sends it
	cfg  config.Config
	dir  string // where a tab's session starts: where alterm was started

	windows bool // the system is Windows

	sessions []*session // those attached, and those hidden whose view is kept
	panes    []*session // those shown, in the order of the tab's parts
	focus    *session   // of them the one with the focus, nil before any is shown
	alone    bool       // it is shown alone, of several
	synced   bool       // what is typed in one of the tab's panes is typed in each
	view     view.View
	frame    view.Frame
	strip    strip
	owed     bool        // something shown changed since the last frame,
	frames   int         // of which so many were flushed
	retry    *time.Timer // a frame tried again, while the terminal would hold it

	// The tree as the server told it last, and what the client knows of each pane beside; the
	// group it shows, by its number, the one before that, 0 for none, and the place it had among
	// them; the tab of that shown and how many there are; and what it asked for and has no answer
	// to, by the numbers it gives
	tree          wire.Tree
	begun         bool // a tree came
	records       map[uint32]*record
	uses          uint64 // how often the focus came to a pane
	group, before uint32
	looking       *os.File // held while it has a group of its own to find, until it is attached there: one at a time, for no two to take the same
	order         int
	tab           wire.Tab
	tabs          int
	edges         []edge // the borders of that as it is shown
	asks          []ask
	numbers       uint32
	untold        bool // what the tabs tell changed since the last frame

	// What the settings have turned off: what of that there is more than one of yet, and what the server is to read
	// again first, as features have both; every key they have, and the prefix, of which cfg has those that count; and
	// whether the prefix, and what is behind it, is the program's. And what has the server start anew, while it does,
	// and why it did not
	remains, unread config.Features
	given           [config.Places]config.Keys
	leads           config.Chord
	plain           bool
	restart         func(config.Config) (string, error)
	restarting      bool
	restarted       chan error
	rebegun         bool          // it did by this client, which is to hear yet what it goes by
	served          config.Served // what it read of its settings as it started, no file until it said so

	chorded bool      // the settings' chords count here: in the window, or nested as they ask
	older   bool      // the server is a newer alterm than this
	differs string    // and what the strip says of a server that is another
	becomes *Becomes  // it ends for that binary to go on as it, nil else
	folded  bool      // the terminal alterm is nested in, asked for its keys in full, sends them as bytes
	warned  bool      // and the strip said which of the chords do not arrive so
	shut    bool      // no key opens the keys, and the strip said so
	leading bool      // the prefix was pressed: a command's key is next
	passing bool      // the next key is the program's, whatever it is here
	repeats bool      // one whose key repeats came behind it: it leads those alone, until tires goes off
	prefix  string    // its name, shown while it leads
	message string    // the server's refusal, shown until a key
	came    time.Time // when the client was started
	list    *listing  // the tree, or the copies kept, listed for one to be chosen
	mouse   terminal.MouseMode
	hovered bool               // whether a menu is shown, which follows the pointer
	hears   bool               // and whether one that a key is pressed for, whatever that is
	echo    echo               // the key that was pressed for that, or chose to be asked for one, while it is held
	stamp   string             // what the settings files were as they were read, whatever came of that
	unseen  bool               // the focus came since they were looked at
	asked   terminal.KeyReport // what the terminal was asked to report of each key
	reports terminal.KeyReport // what it answered that it does
	release bool               // the program shown asks for releases, or one that is typed to with it may; else those there are the client's own
	taken   []heldKey          // while it reports releases, the keys down that are the client's
	tapped  terminal.Modifier  // the modifiers that tapped twice are a key of the settings'
	tap     tap
	focused bool
	done    bool     // the last group ended, the client was told to end or the screen closed
	acked   wire.Ack // the ack put last, kept so putting one allocates nothing

	// What the terminal has beside a frame's cells, as given it last: its title and its
	// bell; rang is that of a pane shown since the last frame
	named string
	rung  time.Time
	rang  bool

	// The selections: what programs put on each, for the terminal behind the next
	// frame, where offers is set, and the session whose program's copy each holds as
	// the terminal took it last, 0 for the user's; and whether a pane set one not asked for yet
	offered [core.Selections]offered
	offers  bool
	setBy   [core.Selections]uint32
	sets    bool
	kept    []string // and the last texts that the clipboard was given, as many as the settings have, the newest last

	// What the terminal has named, by number: the clusters of the session whose numbers are as they
	// are, and nested its links; those of the other panes shown, by the numbers they have here; and
	// the plane of the frame flushed last. Renames is that a pane shown has names it has not.
	clusters  []string
	clustered *session
	others    map[string]rune
	links     map[uint32]string
	linkNext  uint32
	renames   bool
	extras    [][]core.Extra

	// The pointer: what the window has beside, none nested; whether alterm takes it, in the window or
	// nested as the settings ask; whose a button held is; the last press; and a drag held at an edge
	desktop   Desktop
	pointing  bool
	grab      int
	held      *session // the pane that press was on
	border    border   // or the line
	haul      haul     // or the tab
	laid      []uint32 // the tabs that the strip was drawn with last,
	laidShown uint32   // and of them the one shown
	lit       *session // the pane whose link the last frame shows
	pressed   press
	edge      *time.Timer
	at        [2]int     // the cell it is at, nowhere from a key or its leave on until it moves
	failed    chan error // why a program run with no terminal did

	// A text as it is typed on the strip, nil while none is; the events that wait for what one
	// before asked; and the searches: how many were asked for, and the last text
	typing   *typing
	queue    []terminal.Event
	catching bool // they are being done
	searches uint32
	last     searched

	// What was asked of the shells' marks: each question not answered yet, in the order asked, and the
	// command that asks for now, nil for none
	questions []question
	look      *look

	// What edits a shell's line: vi's commands, with the registers; and when a line waits for something next
	vi    edit.Editor
	lines *time.Timer

	tires   *time.Timer
	script  scripted         // the functions of the settings' script
	grounds [2]*view.Palette // the colors of a pane without the focus and of the one with it, nil for the view's own
	fails   bool             // the prompt of a command that failed has a ground

	guards int // those asked for past the first
	caret  caret
	pulls  []*pull   // the selections asked for by themselves, in their order
	rim    color.RGB // the window's pixels past its last cell, as it was told that last
	owned  []uint32  // the colors that the server was told the client draws in, nil for not yet
}

// heldKey is a key as its press, repeats and release name it
type heldKey struct {
	key  terminal.Key
	char rune
}

// tap is a modifier as it is tapped: the one, whether it is down, and when it went down the last
// two times, zero for not yet
type tap struct {
	mod   terminal.Modifier
	down  bool
	downs [2]time.Time
}

// offered is a selection a session's program set, no text for none
type offered struct {
	text *string
	by   uint32
}

func newClient(term terminal.Terminal, w io.Writer, cfg config.Config) *client {
	c := &client{term: term, w: w, retry: time.NewTimer(time.Hour), focused: true, strip: newStrip(), records: make(map[uint32]*record),
		edge: time.NewTimer(time.Hour), at: nowhere, failed: make(chan error, 1), caret: caret{due: time.NewTimer(time.Hour)}}
	c.lines, c.tires = time.NewTimer(time.Hour), time.NewTimer(time.Hour)
	c.restart, c.restarted = UpdateServer, make(chan error, 1)
	c.lines.Stop()
	c.tires.Stop()
	c.script.due = time.NewTimer(time.Hour)
	c.script.due.Stop()
	c.vi.Registers.Tell = c.tellsSystem
	c.caret.due.Stop()
	c.retry.Stop()
	c.edge.Stop()
	c.dir, _ = os.Getwd()
	c.desktop, _ = term.(Desktop)
	c.rim = cfg.Colors.Background // as the window opened
	c.windows = runtime.GOOS == "windows"
	c.view.Resize(term.Size())
	c.view.Name = func(n rune, runes string) { term.SetCluster(n, runes) }
	term.SetPasteMode(true)
	term.SetFocusMode(true)
	c.stamp = cfg.Stamp()
	c.use(cfg)
	return c
}

// use has the client be as cfg has it, in all that may change while it runs: as it starts, and
// as its settings are read again, when every cell is drawn anew
func (c *client) use(cfg config.Config) {
	if c.vi.Registers.System = cfg.Line.Clipboard; c.begun { // the server tells what of them it has not read
		c.put(watch(cfg))
	}
	if !cfg.Line.Vi {
		for _, s := range c.sessions {
			c.leavesLine(s)
			s.line, s.pane.Edited = nil, nil
		}
	}
	c.cfg, c.chorded, c.warned, c.shut = cfg, c.desktop != nil || cfg.Nested, false, false
	c.given, c.leads = cfg.Keys, cfg.Prefix
	c.counts()
	if c.pointing = c.desktop != nil || cfg.Pointer == config.PointerAlterm; !c.pointing { // it is the terminal's
		c.at, c.grab, c.held = nowhere, grabNone, nil
		for _, s := range c.panes {
			if s.sel != nil && s.sel.drag {
				c.made(s)
			}
		}
	}
	if c.desktop != nil { // nested, the terminal has colors of its own
		c.view.Own = view.Own(cfg.Colors.Foreground, cfg.Colors.Background, cfg.Colors.Palette[:])
	}
	c.strip.set(&c.cfg, &c.view)
	line := view.Over(cfg.Panes.Line, config.Plain)
	focused := view.Over(cfg.Panes.Focused, line)
	c.view.Line, c.view.Focused, c.view.Dim = &line, &focused, cfg.Panes.Dim
	kind, whole := cfg.Panes.FocusedKind, false
	if c.desktop == nil {
		if kind = cfg.Panes.NestedKind; kind == config.LineBand {
			mode := c.term.ColorMode()
			whole = mode != terminal.ColorModeTrueColor && mode != terminal.ColorMode256
		}
	}
	c.view.Lines = view.Lines{Kind: view.Kind(cfg.Panes.LineKind), Focused: view.Kind(kind), Mark: view.Mark(cfg.Panes.Mark),
		Arrows: cfg.Panes.Arrows, Drawn: c.desktop != nil && cfg.Panes.Drawn, Whole: whole}
	c.view.Theme, c.view.Marked = overlaid(&cfg, c.term.ColorMode(), c.desktop == nil && os.Getenv("TERM") == "linux"), nil
	if cfg.Panes.Selection != config.Plain && c.term.ColorMode() == terminal.ColorModeTrueColor { // which else may read as another's
		c.view.Marked = &c.cfg.Panes.Selection
	}
	c.grounded()
	c.scripts(cfg.Script)
	c.caret.set = c.styles() || c.caret.color.Set || slices.ContainsFunc(c.sessions, func(s *session) bool { return s.ink != 0 }) // which the next frame gives back
	if c.desktop == nil {
		c.term.AskColors(nesting[:]...)
	}
	c.tellColors()
	c.view.Idle, c.view.Found = idle(cfg.Cursor.Pane), [2]color.RGB{cfg.Cursor.Find.Pane, cfg.Cursor.Find.Lines}
	for _, s := range c.sessions {
		s.fails, s.pane.Failed, s.there, s.finds = nil, nil, nil, nil
	}
	c.forgets()
	c.retell(time.Now())
	c.lay()
	c.untold = true
	c.view.Resize(c.view.W, c.view.H)
	c.follow()
	c.arrange()
}

// reload reads the settings again and has the client be as they have it by now, but in what waits
// for a start, which the strip names. A file refused changes nothing; but of one written for a newer alterm, as the server
// is by then, this one takes what it knows.
func (c *client) reload() { c.rereads() }

// rereads is reload, and reports whether the settings are read whole
func (c *client) rereads() bool {
	c.owed, c.stamp = true, c.cfg.Stamp()
	cfg, err := c.cfg.Again()
	if err != nil {
		if c.message = refusedAs(err, refused); !c.older {
			return false
		}
		c.message = c.differs + "; " + c.message
		rest, ok := c.cfg.Known(err)
		if cfg = rest; !ok {
			return false
		}
	}
	size := c.cfg.TextSize
	drawn := cfg.Panes.Drawn
	c.unread = (cfg.Off ^ c.cfg.Off) & config.FeatureSessions
	own := cfg.Keep(&c.cfg)
	if c.desktop != nil && drawn && !cfg.Panes.Drawn { // characters until then
		if cfg.Panes.Mark == config.MarkWedge {
			own = append(own, "panes.mark")
		}
		if cfg.Panes.FocusedKind == config.LineBand {
			own = append(own, "panes.focused.kind")
		}
	}
	if c.message = readAs(own); err != nil {
		c.message = c.differs + "; " + refusedAs(err, "settings") + restUsed
	}
	if c.use(cfg); c.desktop != nil && cfg.TextSize != size { // a zoom stays else
		c.desktop.SetCell(float64(cfg.TextSize))
	}
	if c.warn(); c.list != nil && c.list.sheet != nil {
		c.resheet(c.list)
	}
	return err == nil
}

// warn has the strip say once, beside what it says, that no key opens the keys here; and of another command that
// the settings bind to chords none of which arrives, where the terminal is known to send its keys as bytes
func (c *client) warn() {
	bytes := c.desktop == nil && (c.cfg.KeyForm == config.KeysLegacy || c.folded)
	if !c.shut && !c.cfg.Opens(c.chorded, bytes) {
		c.shut = true
		c.adds(noKeyOpens)
	}
	if c.warned || !bytes || !c.chorded || c.cfg.Off&config.FeaturePassthrough == 0 {
		return
	}
	if c.warned = true; c.cfg.Unsent != "" {
		c.adds(c.cfg.Unsent)
	}
}

const noKeyOpens = "no key opens the keys window here: see keys.prefix, keys.alterm in alterm.toml"

// adds has the strip say text behind what it says already
func (c *client) adds(text string) {
	if c.message != "" {
		c.message += "; "
	}
	c.message, c.owed = c.message+text, c.owed || c.focus != nil
}

// differs is what the strip says while the server is an older alterm than this, or a newer, "" for neither: which they are,
// and the command that has the two be one
func differs(server string) string {
	by := ""
	switch {
	case wire.Older(server, core.Build):
		by = "alterm update"
	case wire.Older(core.Build, server):
		by = "alterm update client"
	default:
		return ""
	}
	are, is := core.Spoken(server), core.Spoken(core.Build)
	if a, _, _ := strings.Cut(are, " ("); !strings.HasPrefix(is, a+" (") && a != is { // else the commits tell
		are = a
		is, _, _ = strings.Cut(is, " (")
	}
	return fmt.Sprintf("the server is %s, this alterm %s: `%s`", are, is, by)
}

// serves takes which alterm the server is: where that is another the strip says so, until a key or until it is not that any
// more
func (c *client) serves(alterm string) {
	if said := strings.Split(c.message, "; "); c.differs != "" && slices.Contains(said, c.differs) {
		c.message = strings.Join(slices.DeleteFunc(said, func(s string) bool { return s == c.differs }), "; ")
		c.owed = c.owed || c.focus != nil
	}
	c.older = wire.Older(core.Build, alterm)
	if c.differs = differs(alterm); c.differs != "" {
		c.adds(c.differs)
	}
}

// greeted takes the Hello of an alterm that took the server's place, and has it know all that this one watches, as the
// one before may not have
func (c *client) greeted(m wire.Message) error {
	c.serves(m.(*wire.Hello).Alterm)
	c.put(watch(c.cfg))
	return nil
}

// news has the strip say what the server tells of no one session, as what a start brought back, but where
// that is from before this client came: alterm ls tells of the rest, and a pane its own part itself
func (c *client) news(m wire.Message) error {
	if r := m.(*wire.Report); r.At == 0 {
		c.goesBy(r.Text)
	} else if r.Session == 0 && time.Unix(0, r.At).After(c.came.Add(-newsFor)) {
		c.adds(r.Text)
	}
	return nil
}

// refusedAs is what the strip says of settings refused: the first line at fault, and why. Load's
// own words name the file ahead of that, for which there is no room, and those of a script name that.
func refusedAs(err error, as string) string {
	if why, ok := errors.AsType[*config.ScriptError](err); ok {
		return as + ": " + why.Error()
	}
	at, why := "", errors.Unwrap(err).Error()
	if r, ok := errors.AsType[config.Refusal](err); ok {
		if why = r[0].Why; r[0].Line > 0 {
			at = fmt.Sprintf(", line %d", r[0].Line)
		}
	}
	return as + at + ": " + why
}

// refused leads what the strip says where nothing of the settings is read, and restUsed is behind what is not where the rest is
const refused, restUsed = "settings refused", "; the rest is used"

// readAs is what the strip says of settings read, of which these wait for alterm's own next start: the server says which
// wait for its
func readAs(own []string) string {
	if len(own) == 0 {
		return settingsRead
	}
	return settingsRead + "; after a restart of alterm: " + strings.Join(own, ", ")
}

const settingsRead = "settings read"

// run takes the server's messages and the terminal's events in turn, each
// message handled before the next is read, until the client is done
func (c *client) run(r *reader) error {
	msgs, handled, quit := make(chan wire.Message), make(chan struct{}), make(chan struct{})
	var readErr error
	go func() {
		defer close(msgs)
		for {
			m, err := r.next()
			if err != nil {
				readErr = err
				return
			}
			select {
			case msgs <- m:
			case <-quit:
				return
			}
			select {
			case <-handled:
			case <-quit:
				return
			}
		}
	}()
	events := make(chan terminal.Event, 1)
	go func() {
		for {
			ev := c.term.PollEvent()
			select {
			case events <- ev:
			case <-quit:
				return
			}
		}
	}()
	defer c.term.PostEvent(terminal.Event{Type: terminal.EventClosed}) // for the poll, if Fini leaves it waiting
	defer close(quit)
	// Terminal ends the client by SIGTERM and SIGHUP alone, and a window by none; dead by a
	// signal it would leave its terminal to the guard, raw where it has none
	interrupt := make(chan os.Signal, 1)
	defer signal.Stop(interrupt)
	for _, sig := range []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP} {
		if (sig == os.Interrupt || c.desktop != nil) && !signal.Ignored(sig) {
			signal.Notify(interrupt, sig)
		}
	}
	if err := c.write(); err != nil {
		return err
	}
	for {
		var err error
		select {
		case m, ok := <-msgs:
			if !ok {
				return gone(readErr)
			}
			err = c.handle(m)
			handled <- struct{}{}
		case ev := <-events:
			err = c.event(ev)
		case <-c.retry.C:
		case <-c.edge.C:
			c.creep()
		case <-c.caret.due.C:
			c.flip()
		case <-c.strip.due.C:
			c.tick()
		case text := <-c.pulled():
			c.pulledIs(text)
		case <-c.lines.C:
			c.dues()
		case <-c.script.due.C:
		case took := <-c.script.gives:
			took()
		case <-c.tires.C:
			c.tired()
		case m := <-c.strip.prints:
			c.takes(m)
		case err := <-c.failed:
			c.message, c.owed = err.Error(), true
		case err := <-c.restarted:
			c.anew(err)
		case <-interrupt:
			c.done = true
		}
		if err != nil {
			return err
		}
		if !c.done {
			c.tend()
			c.consult()
			c.draw()
		} else {
			c.leavesLines()
		}
		if err := c.write(); err != nil || c.done {
			return err
		}
	}
}

// gone words why the server's connection ended, in the server's own words where it said
func gone(err error) error {
	switch {
	case errors.As(err, new(told)):
		return err
	case errors.Is(err, io.EOF):
		return errors.New("the server went away")
	case errors.Is(err, wire.ErrFrame), errors.Is(err, wire.ErrPayload), errors.Is(err, wire.ErrPeer):
		return fmt.Errorf("alterm's server sent something wrong: %w", err)
	}
	return fmt.Errorf("the server's connection failed: %w", err)
}

// draw flushes the frame owed where the terminal takes it at once, its cursor
// ahead of it and a title, a bell or a copy, which a frame waits for, behind it;
// then it acknowledges every update it shows. While the terminal would hold it, or
// the first rows of a pane just shown, the history rows or the colors it shows are on
// their way, it is tried again shortly, and the server gathers what changes meanwhile.
func (c *client) draw() {
	if len(c.queue) > 0 {
		c.catchUp()
	}
	if !c.owed {
		return
	}
	for again := true; again; {
		waits := c.term.Waits()
		if !waits {
			for _, s := range c.panes { // each asks for what it lacks, tested here for a frame that lacks nothing
				if st := &s.screen.State; !s.applied || s.colors != st.Colors || int(st.Clusters) != len(s.screen.Names) ||
					s.screen.Back > 0 || s.sel != nil || s.mode != nil || s.line != nil && s.line.asks != 0 {
					waits = c.awaits(s) || waits
				}
			}
		}
		if waits {
			c.retry.Reset(retryAfter)
			return
		}
		again = len(c.queue) > 0 && c.catchUp()
	}
	if c.done {
		return
	}
	f := &c.frame
	if c.leading != c.strip.leading {
		c.untold = c.untold || c.strip.tab.When != config.Always || c.strip.shown.When != config.Always
		c.lay()
	}
	if c.untold {
		c.retab()
	}
	if menu := c.list != nil && c.list.menu != nil; menu != c.hovered {
		c.hovered = menu
		c.follow()
	}
	if c.hears && (c.list == nil || c.list.asks == nil) {
		c.listens(false)
	}
	if c.strip.told && c.focus != nil {
		c.asksThere(c.focus)
	}
	if c.strip.lines {
		c.relines()
	}
	f.Bare, f.Prefix, f.Message, f.List, f.Asks = c.bared(), "", c.message, nil, ""
	if t := c.typing; t != nil {
		if f.Asks, f.Text, f.Fits = t.asks, t.text, ""; t.fits != nil {
			f.Fits = t.fits(c, t.text)
		}
	}
	linked := false
	for _, s := range c.panes {
		if linked = linked || s.linked; s.sel != nil || s.pane.Selected != nil {
			sel := s.sel
			if sel != nil && sel.under != nil {
				sel = sel.under.was
			}
			if s.pane.Selected = nil; sel != nil && sel.some {
				s.pane.Selected = &sel.cells
			}
		}
		if s.line != nil {
			c.overlays(s)
		}
		if s.mode != nil {
			s.pane.Mode = s.mode.shown(c, s)
		} else if s.pane.Mode != nil {
			s.pane.Mode = nil
		}
	}
	if linked || c.lit != nil {
		c.showLink()
	}
	if f.Leads = c.leading; c.leading && !c.strip.marked {
		f.Prefix = c.prefix
	}
	if c.list != nil {
		f.List = &c.list.view
	}
	if c.renames {
		c.rename()
	}
	f.Finds = !c.caret.found.IsZero() && c.finds()
	cursor := c.view.Draw(f)
	if c.caret.set || f.Finds {
		cursor = c.styled(cursor)
	}
	if c.desktop != nil {
		if is, told := c.view.Rim(); told && is != c.rim {
			c.rim = is
			c.desktop.SetBackdrop(is)
		}
	}
	if cursor.Visible {
		if cursor.Shape != c.caret.shape {
			c.caret.shape = cursor.Shape
			c.term.SetCursorShape(cursor.Shape)
		}
		c.term.MoveCursor(cursor.X, cursor.Y)
	}
	c.term.SetCursorVisible(cursor.Visible)
	if linked || c.view.Inked() {
		c.extras = c.view.Extras(c.extras)
		c.term.FlushExtras(c.view.Cells, c.extras, c.view.W, c.view.H)
	} else {
		c.term.Flush(c.view.Cells, c.view.W, c.view.H)
	}
	c.owed, c.frames, c.laid, c.laidShown = false, c.frames+1, c.strip.ids, 0
	if f.Current >= 0 && f.Current < len(c.laid) {
		c.laidShown = c.laid[f.Current]
	}
	if c.grab == grabTab && !c.haul.known {
		c.hauls()
	}
	for _, s := range c.panes {
		if s.line != nil {
			s.line.saw(c.frames)
		}
	}
	c.entitle()
	c.ring()
	if c.offers {
		c.offer()
	}
	for _, s := range c.panes {
		if s.owes {
			c.ack(s)
		}
	}
	if c.sets {
		c.askCopies()
	}
	if c.look != nil {
		c.looksAgain()
	}
	if c.fails {
		for _, s := range c.panes {
			c.asksFailed(s)
		}
	}
}

// awaits asks for what a pane shows and the client has not, and reports whether the frame waits for
// that: its first rows, its colors, its clusters or its history's
func (c *client) awaits(s *session) bool {
	return !s.applied && time.Since(s.joined) < rowsWait || s.colors != s.screen.State.Colors && c.recolor(s) ||
		int(s.screen.State.Clusters) != len(s.screen.Names) && c.learn(s) ||
		s.line != nil && s.line.asks != 0 && s.pane.Edited != nil && time.Since(s.line.since) < rowsWait ||
		(s.screen.Back > 0 || s.sel != nil || s.mode != nil) && c.waits(s)
}

// ack acknowledges s's last update
func (c *client) ack(s *session) {
	s.owes, c.acked = false, wire.Ack{Session: s.id, Seq: s.seq}
	c.put(&c.acked)
}

// put queues m for the next write
func (c *client) put(m wire.Message) { c.out = wire.Append(c.out, m) }

// write sends the server what was queued, which it must take in writeWait
func (c *client) write() error {
	if len(c.out) == 0 {
		return nil
	}
	if d, ok := c.w.(interface{ SetWriteDeadline(time.Time) error }); ok {
		d.SetWriteDeadline(time.Now().Add(writeWait))
	}
	_, err := c.w.Write(c.out)
	c.out = c.out[:0]
	if err != nil {
		return fmt.Errorf("the server took nothing more: %w", err)
	}
	return nil
}

func (c *client) find(id uint32) *session {
	for _, s := range c.sessions {
		if s.id == id {
			return s
		}
	}
	return nil
}

// bare reports whether the strip has no row of its own over so many tabs: the settings give it
// one for two or more alone, or none
func (c *client) bare(tabs int) bool {
	return c.cfg.Off&config.FeatureStrip != 0 || c.cfg.Strip.Row == config.RowTabs && tabs < 2
}

// bared is that of the tab shown, over which it has one while that is synced too: a pane that fills it
// tells of it in no other way
func (c *client) bared() bool { return !c.synced && c.bare(c.tabs) }

// under reports whether the strip, with no row of its own, is over a row of s's while it is there
func (c *client) under(s *session) bool {
	if !c.bared() {
		return false
	}
	at := &s.pane.Place
	if c.cfg.Strip.Top {
		return at.Y == 0
	}
	return at.Y+at.H == c.view.H
}

// room is how many rows of the frame show s's lines: all it has but the strip's, which with no row
// of its own is over one of them scrolled back, in the mode, and while it says anything else. But the
// URI of the link the pointer is over takes none, or one in that row would be shown no more. Of a
// pane without the focus the strip says nothing, and where it is over that no line moves.
func (c *client) room(s *session) int {
	if s != c.focus || !c.under(s) || !c.covers() {
		return s.pane.Place.H
	}
	return s.pane.Place.H - 1
}

// covers reports whether the strip, with no row of its own, is over one, but for a link's URI
func (c *client) covers() bool {
	return c.says() || c.focus != nil && (c.focus.mode != nil || c.focus.screen.Back > 0)
}

// onStrip reports whether the frame's row y is the strip's
func (c *client) onStrip(y int) bool {
	at := c.view.H - 1
	if c.cfg.Strip.Top {
		at = 0
	}
	return y == at && (!c.bared() || c.covers())
}

// says reports whether the strip says anything over a live screen, for which alone it is there
// with no row of its own
func (c *client) says() bool { return c.leading || c.message != "" || c.typing != nil }

// above is the frame's row that the first of those is: beneath the strip at the top
func (c *client) above(s *session) int {
	if c.cfg.Strip.Top && c.room(s) < s.pane.Place.H {
		return s.pane.Place.Y + 1
	}
	return s.pane.Place.Y
}

// line is the line of s's in the frame's row y, and whether one is: none is in the strip's
func (c *client) line(s *session, y int) (line int64, on bool) {
	y -= c.above(s)
	return c.first(s) + int64(y), y >= 0 && y < c.room(s)
}

// entitle names the terminal for the pane with the focus: the title its program set,
// or alterm where it set none
func (c *client) entitle() {
	title := "alterm"
	if s := c.focus; s != nil && s.title != "" {
		title = s.title
	}
	if title != c.named {
		c.named = title
		c.term.SetTitle(title)
	}
}

// ring rings the terminal where the program of a pane shown rang and the settings have that heard, but
// within bellEvery of its last ring: a program can ring without end
func (c *client) ring() {
	if !c.rang {
		return
	}
	c.rang = false
	if now := time.Now(); c.cfg.Bell && now.Sub(c.rung) >= bellEvery {
		c.rung = now
		c.term.Bell()
	}
}

// pointerModes are the pointer reports each mode a program set asks of the
// terminal
var pointerModes = [...]struct {
	mode  core.Mode
	mouse terminal.MouseMode
}{
	{core.ModeMouseMotion, terminal.MouseModeClick | terminal.MouseModeDrag | terminal.MouseModeMotion},
	{core.ModeMouseDrag, terminal.MouseModeClick | terminal.MouseModeDrag},
	{core.ModeMouseClick, terminal.MouseModeClick},
}

// keyReleases is the key protocol's flag by which a program asks for its keys'
// repeats and releases
const keyReleases = 1 << 1

// keySources are where keys in full and their releases may come from: whatever
// the terminal has
const keySources = terminal.KeySourceConsole | terminal.KeySourceProtocol | terminal.KeySourceHost

// follow has the terminal report the pointer and key releases as the program of the pane with
// the focus asks, the pointer but in the mode, and where alterm takes that as any pane's does, and
// its buttons and drags as well; else the terminal's own selection and wheel are left to it.
// Keys are asked for in full whatever the program asks, and their releases in a synced tab, as another pane's
// may; but nested in the legacy form nothing is asked, and each comes as a legacy terminal sends it.
func (c *client) follow() {
	mode, keys := terminal.MouseModeNone, terminal.KeyReportFull
	for _, s := range c.panes {
		if s != c.focus && !c.pointing {
			continue
		}
		for _, p := range pointerModes {
			if s.mode == nil && s.screen.State.Modes&p.mode != 0 {
				mode |= p.mouse
			}
		}
		if c.pointing && s.linked {
			mode |= terminal.MouseModeMotion
		}
	}
	if c.pointing {
		if mode |= terminal.MouseModeClick | terminal.MouseModeDrag; c.hovered {
			mode |= terminal.MouseModeMotion
		}
	}
	c.release = c.synced || c.focus != nil && c.focus.screen.State.Keys&keyReleases != 0
	if c.release || c.tapped != 0 { // a tap is a key that comes up
		keys |= terminal.KeyReportReleases
	}
	if mode != c.mouse {
		c.mouse = mode
		c.term.SetMouseMode(mode)
	}
	if c.desktop == nil && c.cfg.KeyForm == config.KeysLegacy {
		keys = terminal.KeyReportPresses
	}
	if keys != c.asked {
		c.asked = keys
		c.term.SetKeyReport(keys, keySources)
	}
}

// reported takes what the terminal answers it reports of each key, and from where; with no
// releases to come, no key is held
func (c *client) reported(ev terminal.Event) error {
	if ev.Report&terminal.KeyReportFull != 0 { // and not asked for bytes
		c.folded = ev.Source == 0
		c.warn()
	}
	if c.reports = ev.Report; c.reports&terminal.KeyReportReleases == 0 {
		c.taken = c.taken[:0]
	}
	return nil
}

// handlers are what a client does with each message a server sends it; a type
// with none is a message no server sends
var handlers = [...]func(*client, wire.Message) error{
	wire.TypeHello:    (*client).greeted,
	wire.TypeAttached: (*client).attached, wire.TypeUpdate: (*client).update,
	wire.TypeRows:  (*client).rows,
	wire.TypeTitle: (*client).titled, wire.TypeTree: (*client).treed,
	wire.TypeExited: (*client).exited, wire.TypeError: (*client).refused,
	wire.TypeFetched: (*client).fetched, wire.TypeFound: (*client).found,
	wire.TypeFacts: (*client).facts, wire.TypeReport: (*client).news, wire.TypeAsked: (*client).questioned,
	wire.TypeLine: (*client).said, wire.TypeBecome: (*client).become,
}

func (c *client) handle(m wire.Message) error {
	if t := int(m.Type()); t < len(handlers) && handlers[t] != nil {
		return handlers[t](c, m)
	}
	return fmt.Errorf("the server sent a message no server sends, of type %d", m.Type())
}

// update brings a session's screen up to date. One shown is owed a frame, and its bell the
// terminal's; one that is not, its program ended, is acknowledged at once.
func (c *client) update(m wire.Message) error {
	u := m.(*wire.Update)
	s := c.find(u.Session)
	if s == nil || !s.attached {
		return nil // left, with this update in flight
	}
	r := s.of
	if r.joins > 0 {
		return nil // and joined again since
	}
	n := int(u.State.Cols) * int(u.State.Rows)
	if n > maxCells {
		return errors.New("the server sent a screen larger than an update holds")
	}
	if s.screen.Back > 0 || s.screen.Held {
		c.leave(s, u.State.Lines)
	}
	var was []core.Cell
	if !s.applied && s.sel != nil { // of a pane shown again every row came, changed or not
		was = slices.Clone(s.screen.Cells)
	}
	if len(s.screen.Cells) != n {
		s.screen.Cells = slices.Grow(s.screen.Cells[:0], n)[:n]
		for i := range s.screen.Cells {
			s.screen.Cells[i] = core.Cell{Attrs: terminal.AttrFgDefault | terminal.AttrBgDefault}
		}
	}
	u.Apply(s.screen.Cells)
	follows := u.State.Modes != s.screen.State.Modes || u.State.Keys != s.screen.State.Keys
	if len(u.Planes) > 0 || len(s.screen.Extras) > 0 {
		follows = follows || !s.linked
		s.plane(u)
		if c.desktop == nil { // nested, the terminal shows a link once it has its URI
			cols := int(u.State.Cols)
			for i, word := range u.Planes {
				for ; word != 0; word &= word - 1 {
					if y := i<<6 | bits.TrailingZeros64(word); (y+1)*cols <= len(s.screen.Extras) {
						c.resolve(s, s.screen.Extras[y*cols:(y+1)*cols])
					}
				}
			}
		}
	}
	if u.Recolored {
		s.ink, c.caret.set = u.State.CursorColor, true
	}
	rang := s.applied && u.State.Bells != s.screen.State.Bells
	if r.old {
		r.old, r.count, r.copies, r.copied = false, u.State.Copies, u.State.Copies, [core.Selections]uint32{u.State.Copies, u.State.Copies}
	}
	if u.State.Copies != r.count {
		c.counted(s.id, u.State.Copies)
	}
	if c.wantsLast() {
		c.looksUp(s, u)
	}
	if s.fails != nil {
		s.fails.was = s.screen.State
	}
	cols, modes, lines := s.screen.State.Cols, s.screen.State.Modes, s.screen.State.Lines
	hid := s.hidden() // which a pane that is come back to is not until its first update, whatever its modes were
	s.screen.State, s.seq, s.owes, s.applied = u.State, u.Seq, true, true
	c.untold = c.untold || s.hidden() != hid
	if len(s.screen.Wraps) != len(u.Wraps) {
		s.screen.Wraps = make([]uint64, len(u.Wraps))
	}
	for i, w := range u.Wraps { // a word or two, which a call to copy costs more than
		s.screen.Wraps[i] = w
	}
	if s.screen.Back > 0 || s.sel != nil || len(s.screen.History.Lines) > 0 {
		dirty := u.Dirty
		if was != nil {
			dirty = s.changed(was, cols, lines)
		}
		c.arrived(s, cols, modes, lines, dirty)
	}
	if c.look != nil {
		c.outrun(s, lines, (u.State.Modes^modes)&core.ModeAltScreen != 0)
	}
	if s.fails != nil {
		c.follows(s, u)
	}
	if s.line != nil {
		c.keepsUp(s)
	}
	if !s.shown {
		c.ack(s)
		return nil
	}
	if !s.screen.Held {
		s.pane.Damage(u.Dirty, u.Scrolled)
	}
	if c.owed, c.rang = true, c.rang || rang; follows {
		c.follow()
	}
	return nil
}

// changed is the rows of s's screen that are others than the lines were in cells, which had cols
// columns and lines sent to history
func (s *session) changed(was []core.Cell, cols int32, lines uint64) []uint64 {
	n, up := int(cols), int(int64(s.screen.State.Lines-lines))
	dirty := make([]uint64, (int(s.screen.State.Rows)+63)>>6)
	for y := range int(s.screen.State.Rows) {
		at := (y + up) * n
		if s.screen.State.Cols != cols || at < 0 || at+n > len(was) || !slices.Equal(was[at:at+n], s.screen.Cells[y*n:(y+1)*n]) {
			dirty[y>>6] |= 1 << (y & 63)
		}
	}
	return dirty
}

// titled takes the title a session's program set, for its tab and the terminal
func (c *client) titled(m wire.Message) error {
	t := m.(*wire.Title)
	if s := c.find(t.Session); s != nil && s.of.joins == 0 {
		text := t.Text
		if n := len(text); n > titleBytes {
			for n = titleBytes; n > 0 && !utf8.RuneStart(text[n]); n-- {
			}
			text = strings.Clone(text[:n])
		}
		s.title, s.titled, c.untold, c.owed = text, true, true, true
	}
	return nil
}

// reactions are what a client does with each event of its terminal; a type
// with none is passed over
var reactions = [...]func(*client, terminal.Event) error{
	terminal.EventKey: (*client).key, terminal.EventResize: (*client).resized,
	terminal.EventPaste: (*client).paste, terminal.EventMouse: (*client).pointed,
	terminal.EventFocus: (*client).refocused, terminal.EventClosed: (*client).closed,
	terminal.EventKeyReport: (*client).reported, terminal.EventMouseLeave: (*client).left,
	terminal.EventError: (*client).lost, terminal.EventGuardLost: (*client).guardLost,
	terminal.EventColors: (*client).colored,
}

// event takes an event of the terminal's as it comes, and behind the second tap of a modifier that is a
// key of the settings' that key: by the time of the taps, whenever either is done. With the focus the settings files are
// looked at, and then alone, as no timer does: but for one that comes over a menu or a text typed, as that is left.
func (c *client) event(ev terminal.Event) error {
	twice := c.tapped != 0 && c.taps(ev)
	back := c.isBack(ev) && c.cfg.On.Back.Set() // noted whatever the settings have, which may be read again
	err := c.react(ev)
	if err == nil && twice {
		err = c.react(config.Twice(config.ModifierOf(ev.Key)))
	}
	if err == nil && back {
		c.happens(c.cfg.On.Back, c.focus)
	}
	if c.unseen && c.typing == nil && (c.list == nil || c.list.menu == nil) {
		if c.unseen = false; c.cfg.Stamp() != c.stamp {
			c.rereads()
		}
	}
	return err
}

// react does what ev asks, or has it wait for what was asked before
func (c *client) react(ev terminal.Event) error {
	if ev.Type == eventCommand {
		cmd := config.Command(ev.Width)
		if ev.Text != "" {
			i := slices.IndexFunc(c.cfg.Programs, func(p config.Program) bool { return p.Name == ev.Text })
			if i < 0 {
				return nil
			}
			cmd = config.Commands + config.Command(i)
		}
		c.command(c.focus, cmd)
		return nil
	}
	if c.later(ev) {
		return nil
	}
	if t := int(ev.Type); t < len(reactions) && reactions[t] != nil {
		return reactions[t](c, ev)
	}
	return nil
}

// taps reports whether ev ends the second tap of a modifier within the settings' time from the first
// on: with no other key or button down since, and no modifier held with it. The left one and the right
// are one, and what is no key's nor a press's changes nothing, but the focus gone.
func (c *client) taps(ev terminal.Event) bool {
	t, mod, press := &c.tap, terminal.Modifier(0), ev.Action == terminal.KeyPress
	switch ev.Type {
	case terminal.EventKey:
		mod = config.ModifierOf(ev.Key) & c.tapped
	case terminal.EventMouse:
		press = ev.MouseAction == terminal.MouseActionPress
	case terminal.EventPaste, terminal.EventFocus:
	default:
		return false
	}
	beside := ev.Modifiers &^ (mod | terminal.ModCapsLock | terminal.ModNumLock)
	switch {
	case mod != 0 && press && beside == 0:
		if t.mod != mod || t.down {
			*t = tap{mod: mod}
		}
		t.down, t.downs = true, [2]time.Time{t.downs[1], time.Now()}
	case mod != 0 && ev.Action == terminal.KeyRelease && t.down && t.mod == mod && !ev.Lost:
		if t.down = false; !t.downs[0].IsZero() && time.Since(t.downs[0]) <= c.cfg.TapTime {
			*t = tap{}
			return true
		}
	case press:
		*t = tap{}
	}
	return false
}

// commands are what each command does, with the session of the pane that has the focus; whether its key
// needs no prefix while the view is scrolled back; what it does over the list, where none needs one, and
// the key that asked for that leaves it too; what it does in the mode that selects by keys, where that is
// another thing; and to a text typed
var commands = [config.Commands]struct {
	run  func(*client, *session)
	back bool
	list func(*client, *listing)
	mode func(*client, *session)
	text func(*client)
}{
	config.CommandNew:          {run: func(c *client, _ *session) { c.start(nil, wire.Place{To: c.group}, "", nil) }},
	config.CommandNext:         {run: func(c *client, _ *session) { c.step(1) }},
	config.CommandPrev:         {run: func(c *client, _ *session) { c.step(-1) }},
	config.CommandTabLast:      {run: func(c *client, _ *session) { c.showTab(c.groupOf(c.group).Before) }},
	config.CommandTab1:         {run: tab(1)},
	config.CommandTab2:         {run: tab(2)},
	config.CommandTab3:         {run: tab(3)},
	config.CommandTab4:         {run: tab(4)},
	config.CommandTab5:         {run: tab(5)},
	config.CommandTab6:         {run: tab(6)},
	config.CommandTab7:         {run: tab(7)},
	config.CommandTab8:         {run: tab(8)},
	config.CommandTab9:         {run: tab(9)},
	config.CommandTab10:        {run: tab(10)},
	config.CommandTabName:      {run: (*client).nameTab},
	config.CommandTabClose:     {run: (*client).closeTab},
	config.CommandMoveNext:     {run: func(c *client, _ *session) { c.moveTab(1) }},
	config.CommandMovePrev:     {run: func(c *client, _ *session) { c.moveTab(-1) }},
	config.CommandMoveGroup:    {run: (*client).moveToGroup},
	config.CommandSplitRight:   {run: splits(wire.SideRight)},
	config.CommandSplitDown:    {run: splits(wire.SideBelow)},
	config.CommandFocusLeft:    {run: focuses(toLeft)},
	config.CommandFocusRight:   {run: focuses(toRight)},
	config.CommandFocusUp:      {run: focuses(toUp)},
	config.CommandFocusDown:    {run: focuses(toDown)},
	config.CommandSwapLeft:     {run: swaps(toLeft)},
	config.CommandSwapRight:    {run: swaps(toRight)},
	config.CommandSwapUp:       {run: swaps(toUp)},
	config.CommandSwapDown:     {run: swaps(toDown)},
	config.CommandBorderLeft:   {run: borders(toLeft)},
	config.CommandBorderRight:  {run: borders(toRight)},
	config.CommandBorderUp:     {run: borders(toUp)},
	config.CommandBorderDown:   {run: borders(toDown)},
	config.CommandFill:         {run: (*client).fillTab},
	config.CommandRotate:       {run: (*client).rotate},
	config.CommandLayoutBeside: {run: lays(wire.LayBeside)},
	config.CommandLayoutBelow:  {run: lays(wire.LayBelow)},
	config.CommandLayoutTiled:  {run: lays(wire.LayTiled)},
	config.CommandLayoutMain:   {run: lays(wire.LayMain)},
	config.CommandSync:         {run: (*client).syncTab},
	config.CommandMenu:         {run: (*client).menuOf, list: (*client).unlist},
	config.CommandInterrupt:    {run: (*client).interrupt},
	config.CommandRespawn:      {run: (*client).respawn},
	config.CommandPass:         {run: (*client).passesNext},
	config.CommandPin:          {run: (*client).pin},
	config.CommandPin1:         {run: pinned(1)},
	config.CommandPin2:         {run: pinned(2)},
	config.CommandPin3:         {run: pinned(3)},
	config.CommandPin4:         {run: pinned(4)},
	config.CommandPin5:         {run: pinned(5)},
	config.CommandPin6:         {run: pinned(6)},
	config.CommandPin7:         {run: pinned(7)},
	config.CommandPin8:         {run: pinned(8)},
	config.CommandPin9:         {run: pinned(9)},
	config.CommandPin10:        {run: pinned(10)},
	config.CommandSend1:        {run: send(1)},
	config.CommandSend2:        {run: send(2)},
	config.CommandSend3:        {run: send(3)},
	config.CommandSend4:        {run: send(4)},
	config.CommandSend5:        {run: send(5)},
	config.CommandSend6:        {run: send(6)},
	config.CommandSend7:        {run: send(7)},
	config.CommandSend8:        {run: send(8)},
	config.CommandSend9:        {run: send(9)},
	config.CommandSend10:       {run: send(10)},
	config.CommandSendNext:     {run: func(c *client, s *session) { c.sendTo(s, c.around(1)) }},
	config.CommandSendPrev:     {run: func(c *client, s *session) { c.sendTo(s, c.around(-1)) }},
	config.CommandSendNew:      {run: (*client).sendNew},
	config.CommandSendGroup:    {run: (*client).sendToGroup},
	config.CommandGroupNew:     {run: (*client).newGroup},
	config.CommandGroupName:    {run: (*client).nameGroup},
	config.CommandGroupEnd:     {run: (*client).endGroup},
	config.CommandGroupNext:    {run: func(c *client, _ *session) { c.stepGroup(1) }},
	config.CommandGroupPrev:    {run: func(c *client, _ *session) { c.stepGroup(-1) }},
	config.CommandGroupLast:    {run: func(c *client, _ *session) { c.showGroup(c.before) }},
	config.CommandGroupFind:    {run: (*client).findGroup},
	config.CommandDetach:       {run: func(c *client, _ *session) { c.done = true }},
	config.CommandKill: {run: func(c *client, s *session) {
		c.untyped()
		c.numbers++
		c.asks = append(c.asks, ask{n: c.numbers})
		c.put(&wire.Kill{Session: s.id, N: c.numbers})
	}},
	config.CommandList:       {run: (*client).listed, list: (*client).unlist},
	config.CommandKeys:       {run: (*client).listKeys, list: (*client).unlist},
	config.CommandListChoose: {list: (*client).chosen},
	config.CommandListLeave:  {list: (*client).unlist},
	config.CommandCopyList:   {run: (*client).listCopies, list: (*client).unlist},
	config.CommandPageUp: {run: func(c *client, s *session) { c.scroll(s, c.page(s)) }, back: true,
		list: steps(func(l *listing) int { return -l.view.Page() }),
		mode: down(func(c *client, s *session) int { return -c.page(s) }, true)},
	config.CommandPageDown: {run: func(c *client, s *session) { c.scroll(s, -c.page(s)) }, back: true,
		list: steps(func(l *listing) int { return l.view.Page() }),
		mode: down((*client).page, true)},
	config.CommandLineUp: {run: func(c *client, s *session) { c.scroll(s, 1) }, back: true,
		list: steps(func(*listing) int { return -1 }),
		mode: down(func(*client, *session) int { return -1 }, false)},
	config.CommandLineDown: {run: func(c *client, s *session) { c.scroll(s, -1) }, back: true,
		list: steps(func(*listing) int { return 1 }),
		mode: down(func(*client, *session) int { return 1 }, false)},
	config.CommandTop: {run: func(c *client, s *session) { c.scroll(s, held(s)) }, back: true,
		list: steps(func(l *listing) int { return -l.view.Size() }),
		mode: (*client).oldest},
	config.CommandLive: {run: func(c *client, s *session) { c.scroll(s, -s.screen.Back) }, back: true,
		list: steps(func(l *listing) int { return l.view.Size() }),
		mode: (*client).newest},
	config.CommandCopy:         {run: (*client).copied, list: (*client).copiesAgain, mode: (*client).copies},
	config.CommandPaste:        {run: func(c *client, _ *session) { c.pasted(terminal.SelectionClipboard) }},
	config.CommandPastePrimary: {run: func(c *client, _ *session) { c.pasted(c.primary()) }},
	config.CommandZoomIn:       {run: func(c *client, _ *session) { c.zoom(1) }, list: func(c *client, _ *listing) { c.zoom(1) }},
	config.CommandZoomOut:      {run: func(c *client, _ *session) { c.zoom(-1) }, list: func(c *client, _ *listing) { c.zoom(-1) }},
	config.CommandZoomReset:    {run: func(c *client, _ *session) { c.zoom(0) }, list: func(c *client, _ *listing) { c.zoom(0) }},
	config.CommandFullscreen:   {run: func(c *client, _ *session) { c.fullscreen() }, list: func(c *client, _ *listing) { c.fullscreen() }},
	config.CommandSelect:       {run: (*client).enter, mode: (*client).leaveMode},
	config.CommandSearchBack:   {run: searches(true), mode: searches(true)},
	config.CommandSearchForth:  {run: searches(false), mode: searches(false)},
	config.CommandPromptPrev:   {run: prompts(true), back: true},
	config.CommandPromptNext:   {run: prompts(false), back: true},
	config.CommandFailedPrev:   {run: (*client).failedPrev},
	config.CommandOutputSelect: {run: takes(false, false)},
	config.CommandOutputCopy:   {run: takes(false, true)},
	config.CommandLineSelect:   {run: takes(true, false)},
	config.CommandLineCopy:     {run: takes(true, true)},
	config.CommandTextTake:     {text: (*client).takeText},
	config.CommandTextLeave:    {text: (*client).untyped},
	config.CommandTextErase:    {text: (*client).erase},
	config.CommandCursorFind:   {run: func(c *client, _ *session) { c.caret.found, c.owed = time.Now(), true }},
	config.CommandReload:       {run: func(c *client, _ *session) { c.reload() }},
	config.CommandLeft:         {mode: goes(view.Left)},
	config.CommandRight:        {mode: goes(view.Right)},
	config.CommandWordForth:    {mode: goes(view.WordForth)},
	config.CommandWordBack:     {mode: goes(view.WordBack)},
	config.CommandWordEnd:      {mode: goes(view.WordEnd)},
	config.CommandLineStart:    {mode: goes(view.LineStart)},
	config.CommandLineFirst:    {mode: goes(view.LineFirst)},
	config.CommandLineEnd:      {mode: goes(view.LineEnd)},
	config.CommandHalfPageUp:   {mode: down(func(c *client, s *session) int { return -max(c.height(s)/2, 1) }, true)},
	config.CommandHalfPageDown: {mode: down(func(c *client, s *session) int { return max(c.height(s)/2, 1) }, true)},
	config.CommandViewTop:      {mode: func(c *client, s *session) { c.toRow(s, 0) }},
	config.CommandViewMiddle:   {mode: func(c *client, s *session) { c.toRow(s, (c.height(s)-1)/2) }},
	config.CommandViewBottom:   {mode: func(c *client, s *session) { c.toRow(s, c.height(s)-1) }},
	config.CommandSelectCells:  {mode: selects(view.ByCell)},
	config.CommandSelectLines:  {mode: selects(view.ByLine)},
	config.CommandSearchNext:   {mode: again(true)},
	config.CommandSearchPrev:   {mode: again(false)},
	config.CommandDrop:         {mode: (*client).drops},
	config.CommandLeave:        {mode: (*client).leaveMode},
}

// scrolls reports whether cmd scrolls, whose key needs no prefix while the view is scrolled back
func scrolls(cmd config.Command) bool { return cmd < config.Commands && commands[cmd].back }

// command does what cmd asks of the pane with the focus: in the mode what it does there. A text
// typed for what is no search's is left for anything but its own keys. One that needs a feature that is off is not
// there, whoever asks: a key, a menu or a script.
func (c *client) command(s *session, cmd config.Command) {
	if off := c.cfg.Lacks(cmd, c.remains); off != 0 {
		c.message, c.owed = off.Lacking(), true
		return
	}
	c.look = nil
	c.unlift(s)
	if cmd >= config.Commands {
		if c.untypedName(); s != nil {
			c.launch(&c.cfg.Programs[cmd-config.Commands], s)
		}
		return
	}
	does := &commands[cmd]
	if does.text != nil {
		if c.typing != nil {
			does.text(c)
		}
		return
	}
	switch c.untypedName(); {
	case s == nil:
	case s.mode != nil && does.mode != nil:
		does.mode(c, s)
	case does.run != nil:
		does.run(c, s)
	}
}

// zoom takes the window's text to the size of config.TextSizes, in its display's pixels,
// next above its own, d 1, or below, -1, and back to the one it opened at, 0. Past either
// end, and nested, where the outer terminal has a zoom of its own, it does nothing.
func (c *client) zoom(d int) {
	if c.desktop == nil {
		return
	}
	to := float64(c.cfg.TextSize)
	if d != 0 {
		density := c.desktop.Density()
		sizes := config.TextSizes(density)
		i, on := slices.BinarySearch(sizes, int(math.Round(c.desktop.Cell()*density)))
		if d > 0 && !on {
			i-- // between two, the one above is where its own would go
		}
		if i += d; i < 0 || i == len(sizes) {
			return
		}
		to = float64(sizes[i]) / density
	}
	c.desktop.SetCell(to)
}

// fullscreen asks for full screen, or back: the state the window is not said to be in.
// Nested there is no window.
func (c *client) fullscreen() {
	if c.desktop != nil {
		c.desktop.SetFullscreen(!c.desktop.Fullscreen())
	}
}

// key hands the program a key the client does not take, and a key's repeats
// and release where its press was the program's. In the mode, and to a text typed, a key's repeats
// are presses. Where the program asks for no releases, and they come for a modifier's taps, it and the
// client's commands have each key as without them: its repeats as presses, and no release.
func (c *client) key(ev terminal.Event) error {
	if c.welcomed(ev); c.echoes(ev) || c.heard(ev) || c.passed(ev) {
		return nil
	}
	if config.IsTwice(ev) {
		c.claim(ev) // the program saw the modifier go down and up
		return nil
	}
	if !c.release {
		switch ev.Action {
		case terminal.KeyRelease:
			return nil
		case terminal.KeyRepeat:
			ev.Action = terminal.KeyPress
		}
	}
	held := heldKey{ev.Key, ev.Rune}
	at := slices.Index(c.taken, held)
	switch {
	case ev.Action != terminal.KeyPress && at >= 0:
		if ev.Action == terminal.KeyRelease {
			c.taken = slices.Delete(c.taken, at, at+1)
		} else if (c.modal() || c.leading && c.repeats) && c.list == nil {
			c.claim(ev)
		} else {
			c.edits(ev)
		}
		return nil
	case ev.Action != terminal.KeyPress:
	case c.claim(ev) || c.edits(ev):
		if c.reports&terminal.KeyReportReleases != 0 && at < 0 {
			c.taken = append(c.taken, held)
		}
		return nil
	case at >= 0:
		c.taken = slices.Delete(c.taken, at, at+1)
	}
	return c.input(ev)
}

// modal reports whether every key is alterm's: in the mode, and to a text as it is typed
func (c *client) modal() bool { return c.typing != nil || c.focus != nil && c.focus.mode != nil }

// claim runs the command a key is bound to: over the list, after the prefix, in the mode, or
// alone, with no prefix, with the view scrolled back and the command a scroll, or by its
// chord where those count. It reports whether the key was the client's: every key is over the
// list, in the mode and to a text typed, and else none unbound, nor the prefix pressed twice, nor a chord
// that scrolls the alternate screen, which has no history. A modifier goes with the next. Behind a command
// that repeats the prefix leads those alone, and any other key is as with none pressed.
func (c *client) claim(ev terminal.Event) bool {
	if terminal.LoneKey(ev.Key) && !config.IsTwice(ev) {
		return c.list != nil || c.modal()
	}
	if c.list != nil {
		c.choose(ev)
		return true
	}
	s := c.focus
	if c.message != "" || c.lit != nil {
		c.message, c.owed = "", true
	}
	c.at = nowhere
	lead, alone := c.leading, c.cfg.Prefix == (config.Chord{}) && !c.plain
	c.leading, c.owed = false, c.owed || lead
	cmd, bound := config.Command(0), false
	if lead || alone || c.scrolled() { // for any other key it is no matter
		cmd, bound = c.cfg.Keys[config.AfterPrefix].Command(ev)
	}
	repeats := lead && bound && slices.Contains(c.cfg.Repeats, cmd)
	if lead && c.repeats && !repeats {
		lead, bound = false, bound && c.scrolled()
	}
	c.repeats = false
	switch prefix := c.cfg.Prefix.Is(ev); {
	case lead && !prefix:
	case prefix && !lead:
		c.leading, c.owed = true, true
		return true
	case c.modal():
		c.press(s, ev)
		return true
	case prefix:
		return false
	case bound && scrolls(cmd) && c.scrolled():
	default:
		if bound = bound && alone; !bound && c.chorded {
			cmd, bound = c.cfg.Keys[config.Alone].Command(ev)
		}
		if !bound || scrolls(cmd) && s != nil && s.screen.State.Modes&core.ModeAltScreen != 0 {
			return false
		}
	}
	if bound {
		c.command(s, cmd)
	}
	if c.passing && !lead { // by a key with no prefix: pressed again at once, that is the one to pass
		c.echo.until = time.Time{}
	}
	if repeats && c.list == nil && c.typing == nil && cmd != config.CommandReload { // the two have every key, and that may have another prefix
		c.leading, c.repeats, c.owed = true, true, true
		c.tires.Reset(c.cfg.RepeatTime)
	}
	return true
}

// tired has the prefix lead no more once no key that repeats came for that long, counted from when what the
// last one asked was done
func (c *client) tired() {
	switch {
	case !c.leading || !c.repeats:
	case c.waiting() || len(c.queue) > 0:
		c.tires.Reset(c.cfg.RepeatTime)
	default:
		c.leading, c.repeats, c.owed = false, false, true
	}
}

// lists are the commands that open a list, whose keys leave one too, and ofWindow those of the window, whose chords do over
// a list what they do anywhere
var (
	lists    = [...]config.Command{config.CommandList, config.CommandCopyList, config.CommandKeys, config.CommandMenu}
	ofWindow = [...]config.Command{config.CommandZoomIn, config.CommandZoomOut, config.CommandZoomReset, config.CommandFullscreen}
)

// choose moves through the list, shows the one chosen or leaves, by the keys that are for that, or by one
// that opens a list
func (c *client) choose(ev terminal.Event) {
	if c.message != "" {
		c.message, c.owed = "", true
	}
	cmd, bound := c.cfg.Keys[config.OverList].Command(ev)
	bound = bound && (cmd != config.CommandListChange || c.list.sheet != nil) // whose alone it is
	if l := c.list; l.sheet != nil && l.sheet.pressed(c, l, ev, cmd, bound) || l.menu != nil && l.menu.pressed(c, l, ev, cmd, bound) {
		return
	}
	for _, at := range [...]config.Place{config.AfterPrefix, config.Alone} {
		if !bound && (at == config.AfterPrefix || c.chorded) {
			cmd, bound = c.cfg.Keys[at].Command(ev)
			bound = bound && (slices.Contains(lists[:], cmd) || at == config.Alone && slices.Contains(ofWindow[:], cmd))
		}
	}
	switch {
	case bound && cmd == config.CommandListChange: // which runs others, and so is none of commands
		c.changes(c.list)
	case !bound || commands[cmd].list == nil:
		return
	case cmd == config.CommandListChoose:
		if c.enters(c.list); c.list != nil && c.list.asks != nil { // held, it is no key that was meant
			c.echo.until = time.Now().Add(echoFor)
		}
	default:
		commands[cmd].list(c, c.list)
	}
	c.owed = true
}

// enters shows or pastes what is chosen of a list, or runs it
func (c *client) enters(l *listing) {
	switch {
	case l.sheet != nil:
		l.sheet.runs(c, l)
	case l.menu != nil:
		l.menu.runs(c, l)
	default:
		c.chosen(l)
	}
}

// unlist leaves the list
func (c *client) unlist(*listing) { c.list = nil }

// input hands ev to the program of the pane with the focus, over a list, in the mode and as a text
// is typed the release of a key it saw pressed and the focus alone; a key it reads and a paste take
// the view back to the live screen
func (c *client) input(ev terminal.Event) error {
	if s := c.focus; s != nil && (c.list == nil && !c.modal() || ev.Action == terminal.KeyRelease || ev.Type == terminal.EventFocus) {
		if ev.Type == terminal.EventPaste || ev.Type == terminal.EventKey && ev.Action == terminal.KeyPress && !terminal.LoneKey(ev.Key) {
			c.look = nil
			c.scroll(s, -s.screen.Back)
		}
		c.put(&wire.Input{Session: s.id, Event: ev})
	}
	return nil
}

// paste hands a paste to the program in parts no message is too long for, leaving the mode
// for it, or adds it to a text as that is typed
func (c *client) paste(ev terminal.Event) error {
	c.welcomed(ev)
	c.leading, c.passing, c.owed = false, false, c.owed || c.leading
	if s := c.focus; c.list == nil && c.typing != nil {
		c.types(ev.Text)
		return nil
	} else if c.list == nil && s != nil && s.mode != nil {
		c.leaveMode(s)
	}
	if s := c.focus; c.list == nil && s != nil && s.line != nil {
		if c.passes(s); c.pasteEdited(ev) {
			return nil
		}
	}
	c.pastesTo(ev.Text)
	return nil
}

// pastesTo hands a text to the program as a paste, in parts
func (c *client) pastesTo(text string) {
	for text != "" {
		n := min(len(text), pasteBytes)
		for n < len(text) && n > 0 && !utf8.RuneStart(text[n]) {
			n--
		}
		if n == 0 {
			n = min(len(text), pasteBytes)
		}
		c.input(terminal.Event{Type: terminal.EventPaste, Text: text[:n]})
		text = text[n:]
	}
}

// left takes the link shown away as the pointer leaves the window, until it is back
func (c *client) left(terminal.Event) error {
	c.at, c.owed = nowhere, c.owed || c.lit != nil
	return nil
}

func (c *client) refocused(ev terminal.Event) error {
	if c.focused = ev.Focused; !c.focused {
		c.left(ev)
		c.leavesLine(c.focus)
	} else if c.unseen = true; c.focus != nil {
		c.regains(c.focus)
	}
	c.owed = c.owed || c.desktop != nil && c.cfg.Cursor.Window != config.Drawn{}
	return c.input(ev)
}

// resized draws the frame at the terminal's new size and gives each pane shown its own there. The
// pointer is over another cell, which its next move tells.
func (c *client) resized(ev terminal.Event) error {
	c.view.Resize(ev.Width, ev.Height)
	c.at, c.owed = nowhere, true
	c.arrange()
	return nil
}

// closed ends the client as its screen closes: every session goes on
func (c *client) closed(terminal.Event) error {
	c.done = true
	return nil
}

// ErrGone is what a client ends with whose terminal is gone: every session goes on
var ErrGone = errors.New("the terminal is gone")

// lost ends the client whose terminal is gone, as the read or the write that failed says
func (c *client) lost(ev terminal.Event) error {
	c.leavesLines()
	c.write()
	if errors.Is(ev.Err, io.EOF) {
		return ErrGone
	}
	return fmt.Errorf("%w: %w", ErrGone, ev.Err)
}

// Guard asks for the second process that gives t back whatever ends this one. Its error is
// what the strip says where none starts, and none where the system has no guards; one that
// fails to start as t is set up comes as an event.
func Guard(t terminal.Terminal) error {
	err := terminal.Guard(t)
	if err == nil || runtime.GOOS != "linux" && runtime.GOOS != "freebsd" {
		return nil
	}
	return unguarded(err)
}

// unguarded says what it is to have no guard, and why there is none
func unguarded(why error) error {
	return errors.New("if alterm is killed this terminal needs `reset`: " + strings.TrimPrefix(why.Error(), "terminal: "))
}

// guardLost asks for another guard as one ended first or did not start, guardsMost of them
// at most, and has the strip say so where none is there from here on: the client goes on.
// A console's keys come in full under a guard alone, so they are asked for with it.
func (c *client) guardLost(ev terminal.Event) error {
	err := unguarded(ev.Err)
	if c.guards < guardsMost {
		c.guards++
		err = Guard(c.term)
	}
	if err != nil {
		c.message, c.owed = err.Error(), true
		return nil
	}
	c.asked = terminal.KeyReportPresses
	c.follow()
	return nil
}
