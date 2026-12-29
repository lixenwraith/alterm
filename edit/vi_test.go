package edit

import (
	"bytes"
	"encoding/json"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// viKeys are vi's own keys for each command, by where they are pressed, one behind another with a blank between
var viKeys = map[Place]map[Command]string{
	AtText: {Leave: "<Esc>", Erase: "<BS>|<C-H>", EraseWord: "<C-W>", EraseLine: "<C-U>", DeleteNext: "<Del>", Left: "<Left>", Right: "<Right>",
		RowUp: "<Up>", RowDown: "<Down>", WordForth: "<C-Right>", WordBack: "<C-Left>", LineStart: "<Home>", LineEnd: "<End>", Literal: "<C-V>", RegisterPut: "<C-R>"},
	AtCommand: {Left: "h", Right: "l", RowUp: "k", RowDown: "j", WordForth: "w", WordBack: "b", WordEnd: "e", WordEndBack: "g e",
		BlankWordForth: "W", BlankWordBack: "B", BlankWordEnd: "E", BlankWordEndBack: "g E", LineFirst: "^", LineEnd: "$", Column: "|",
		Top: "g g", Bottom: "G", FindForth: "f", FindBack: "F", TillForth: "t", TillBack: "T", FindAgain: ";", FindOther: ",", Pair: "%",
		Delete: "d", Change: "c", Copy: "y", Lower: "g u", Upper: "g U", SwapCase: "g ~", DeleteOne: "x", DeleteOneBack: "X", DeleteToEnd: "D",
		ChangeToEnd: "C", CopyToEnd: "Y", ChangeOne: "s", ChangeRow: "S", SwapCaseOne: "~", ReplaceOne: "r", PutBehind: "p", PutAhead: "P",
		Join: "J", Again: ".", Undo: "u", Redo: "<C-R>", Insert: "i", InsertFirst: "I", Append: "a", AppendEnd: "A", OpenBelow: "o", OpenAbove: "O",
		Replace: "R", Visual: "v", VisualRows: "V", VisualAgain: "g v", Register: "\"", Leave: "<Esc>"},
	AtSelection: {OtherEnd: "o", Delete: "d|x", DeleteRows: "D|X", Change: "c|s", ChangeRows: "C|S|R", CopyRows: "Y", Lower: "u", Upper: "U", SwapCase: "~", Leave: "<Esc>"},
	AtMotion: {InnerWord: "i w", AroundWord: "a w", InnerBlankWord: "i W", AroundBlankWord: "a W", InnerDoubleQuotes: "i \"", AroundDoubleQuotes: "a \"",
		InnerSingleQuotes: "i '", AroundSingleQuotes: "a '", InnerBackQuotes: "i `", AroundBackQuotes: "a `", InnerParens: "i (|i )|i b", AroundParens: "a (|a )|a b",
		InnerBrackets: "i [|i ]", AroundBrackets: "a [|a ]", InnerBraces: "i {|i }|i B", AroundBraces: "a {|a }|a B", InnerAngles: "i <|i >", AroundAngles: "a <|a >"},
}

// keyed is viKeys the other way: what each key, or keys with a blank between, does where it is pressed
var keyed = func() map[Place]map[string]Command {
	all := map[Place]map[string]Command{}
	for at, keys := range viKeys {
		all[at] = map[string]Command{}
		for c, list := range keys {
			for _, k := range split(list) {
				all[at][k] = c
			}
		}
	}
	return all
}()

// split is the keys of a list, of which the one that parts them may be one
func split(list string) []string {
	if list == "|" {
		return []string{list}
	}
	return strings.Split(list, "|")
}

// pressed are the keys of a text in vi's notation, <lt> for <
func pressed(text string) (keys []string) {
	for text != "" {
		if i := strings.IndexByte(text, '>'); text[0] == '<' && i > 0 && strings.Trim(strings.ToLower(text[1:i]), "abcdefghijklmnopqrstuvwxyz-") == "" {
			keys, text = append(keys, text[:i+1]), text[i+1:]
			continue
		}
		runes, _ := Char(text)
		keys, text = append(keys, runes), text[len(runes):]
	}
	return keys
}

// texts are the keys that type what their name does not say
var texts = map[string]string{"<CR>": "\n", "<lt>": "<", "<Space>": " ", "<Tab>": "\t", "<Bar>": "|"}

// player presses keys
type player struct {
	e    *Editor
	v    *View
	held string // the first of a command's keys
	op   string // the last key of the operator that waits, which behind it is that again
}

func plays(text string, at Pos) *player {
	b := NewBuffer(text, 1<<16)
	v := NewView(b)
	v.SetCursor(at)
	return &player{e: new(Editor), v: v}
}

func (p *player) press(keys string) {
	for _, k := range pressed(keys) {
		at, text := p.v.Place(), k
		if t, ok := texts[k]; ok {
			text = t
		}
		if at == AtCharacter {
			if len(k) > 1 && k == text && k[0] == '<' {
				p.e.Do(p.v, Leave)
			} else {
				p.e.Type(p.v, text)
			}
			continue
		}
		if at == AtText {
			if c, ok := keyed[at][k]; ok {
				p.e.Do(p.v, c)
			} else {
				p.e.Type(p.v, text)
			}
			continue
		}
		if len(k) == 1 && k[0] >= '0' && k[0] <= '9' && p.held == "" {
			p.e.Digit(p.v, int(k[0]-'0'))
			continue
		}
		all := strings.TrimPrefix(p.held+" "+text, " ")
		p.held = ""
		c, ok := None, false
		for _, of := range map[Place][]Place{AtCommand: {AtCommand}, AtMotion: {AtMotion, AtCommand}, AtSelection: {AtSelection, AtMotion, AtCommand}}[at] {
			if c, ok = keyed[of][all]; ok {
				break
			}
		}
		switch {
		case all == "g" || (all == "i" || all == "a") && at != AtCommand:
			p.held = all
		case at == AtMotion && k == p.op:
			p.e.Do(p.v, p.v.op)
		case ok:
			p.op = k
			p.e.Do(p.v, c)
		default:
			p.e.Do(p.v, Leave)
		}
	}
}

// vis are what vi makes of a text and keys: the text with ‸ where the cursor is, ahead and after
var vis = []struct{ from, keys, to string }{
	// Motions
	{"‸echo foo-bar  baz", "2w", "echo foo‸-bar  baz"},
	{"‸echo foo-bar  baz", "2W", "echo foo-bar  ‸baz"},
	{"echo foo-bar  ‸baz", "b", "echo foo-‸bar  baz"},
	{"echo foo-bar  ‸baz", "B", "echo ‸foo-bar  baz"},
	{"‸echo foo-bar  baz", "3e", "echo foo‸-bar  baz"},
	{"‸echo foo-bar  baz", "2E", "echo foo-ba‸r  baz"},
	{"echo foo-bar  ‸baz", "ge", "echo foo-ba‸r  baz"},
	{"echo foo-bar  ‸baz", "2gE", "ech‸o foo-bar  baz"},
	{"  echo f‸oo", "^", "  ‸echo foo"},
	{"  echo f‸oo", "0", "‸  echo foo"},
	{"  ‸echo foo", "$", "  echo fo‸o"},
	{"‸echo foo", "4|", "ech‸o foo"},
	{"‸a.b.c.d", "2f.", "a.b‸.c.d"},
	{"‸a.b.c.d", "t.;;", "a.b.‸c.d"},
	{"‸a.b.c.d", "2f.,", "a‸.b.c.d"},
	{"a.b.c.‸d", "2F.", "a.b‸.c.d"},
	{"a.b.c.‸d", "T.;", "a.b.‸c.d"},
	{"‸f(a, (b)) c", "%", "f(a, (b)‸) c"},
	{"f(a, (b)‸) c", "%", "f‸(a, (b)) c"},
	{"echo ‸ひらカナ漢字", "w", "echo ひら‸カナ漢字"},
	{"caf‸e\u0301 x", "l", "cafe\u0301‸ x"},
	{"for x\n  l‸ong one\nb", "jk", "for x\n  l‸ong one\nb"},
	{"for x\n  long o‸ne\nb", "jkk", "for ‸x\n  long one\nb"},
	{"‸a\nb\nc", "G", "a\nb\n‸c"},
	{"a\nb\n‸c", "2gg", "a\n‸b\nc"},

	// Operators with motions
	{"git ‸commit -m x", "dw", "git ‸-m x"},
	{"git ‸commit -m x", "d2w", "git ‸m x"},
	{"git ‸commit -m x", "2dw", "git ‸m x"},
	{"git commit -m ‸x", "dw", "git commit -m‸ "},
	{"git com‸mit -m x", "db", "git ‸mit -m x"},
	{"git com‸mit -m x", "de", "git com‸ -m x"},
	{"git ‸commit -m x", "cwadd<Esc>", "git ad‸d -m x"},
	{"git ‸  commit", "cw-<Esc>", "git ‸-commit"},
	{"git ‸commit -m x", "dt-", "git ‸-m x"},
	{"git commit‸ -m x", "dF ", "git‸ -m x"},
	{"f‸(a, b) c", "d%", "f‸ c"},
	{"git com‸mit", "d$", "git co‸m"},
	{"git com‸mit", "d0", "‸mit"},
	{"git com‸mit", "dd", "‸"},
	{"a\nb‸b\nc", "dd", "a\n‸c"},
	{"a\nb‸b\nc", "dj", "‸a"},
	{"a\nb‸b\nc", "ccx<Esc>", "a\n‸x\nc"},
	{"a‸ b c", "yyp", "a b c\n‸a b c"},
	{"‸foo bar", "gUw", "‸FOO bar"},
	{"FOO ‸BAR", "guu", "‸foo bar"},
	{"FOO ‸BAR", "gugu", "‸foo bar"},
	{"‸foo Bar", "g~2w", "‸FOO bAR"},

	// Objects
	{"echo \"a b‸ c\" d", "ci\"x<Esc>", "echo \"‸x\" d"},
	{"echo ‸\"a b c\" d", "di\"", "echo \"‸\" d"},
	{"ec‸ho \"a b c\" d", "di\"", "echo \"‸\" d"},
	{"echo \"a ‸b c\" d", "da\"", "echo ‸d"},
	{"echo \"a \\\" ‸b\" d", "di\"", "echo \"‸\" d"},
	{"echo 'a ‸b' `c`", "ci'x<Esc>f`di`", "echo 'x' `‸`"},
	{"f(a, (b‸)) c", "di(", "f(a, (‸)) c"},
	{"f(a, (b‸)) c", "2di(", "f(‸) c"},
	{"f(a, (b‸)) c", "da(", "f(a, ‸) c"},
	{"x[a‸b] {c}", "di]f{di}", "x[] {‸}"},
	{"<a‸b>", "di<", "<‸>"},
	{"one tw‸o three", "diw", "one ‸ three"},
	{"one tw‸o three", "daw", "one ‸three"},
	{"one two thr‸ee", "daw", "one tw‸o"},
	{"one --t‸wo three", "diW", "one ‸ three"},
	{"one tw‸o three", "2daw", "on‸e"},
	{"if x; {\n  a‸b\n}", "di{", "if x; {\n‸}"},

	// Edits
	{"ab‸cd", "x", "ab‸d"},
	{"ab‸cd", "2X", "‸cd"},
	{"ab‸cd", "9x", "a‸b"},
	{"ab‸cd", "D", "a‸b"},
	{"ab‸cd", "Cx<Esc>", "ab‸x"},
	{"ab‸cd", "sxy<Esc>", "abx‸yd"},
	{"ab‸cd", "Sx<Esc>", "‸x"},
	{"ab‸cd", "3~", "abC‸D"},
	{"ab‸cd", "2rx", "abx‸x"},
	{"ab‸cd", "3rx", "ab‸cd"},
	{"ab‸cd", "Rxyz<Esc>", "abxy‸z"},
	{"ab‸cd", "Rxyz<BS><BS><Esc>", "ab‸xd"},
	{"a‸b\n  c\n)", "3J", "ab c‸)"},
	{"‸one two", "dwP", "one‸ two"},
	{"‸one two", "dwp", "tone‸ wo"},
	{"‸ab", "yl3p", "aaa‸ab"},
	{"‸one two", "\"ayw\"bdw\"ap\"bP", "toneone‸  wo"},
	{"‸one two", "\"aywW\"Ayw\"ap", "one tone tw‸owo"},
	{"‸a b", "yw\"_dwP", "a‸ b"},
	{"‸a\nb\nc", "dddd\"2p", "c\n‸a"},

	// Modes that type
	{"a‸b", "ixy<Esc>", "ax‸yb"},
	{"a‸b", "axy<Esc>", "abx‸y"},
	{"  a‸b", "Ix<Esc>", "  ‸xab"},
	{"‸ab", "Ax<Esc>", "ab‸x"},
	{"‸ab", "ox<Esc>", "ab\n‸x"},
	{"‸ab", "Ox<Esc>", "‸x\nab"},
	{"‸ab", "3ix<Esc>", "xx‸xab"},
	{"‸ab", "2ox<Esc>", "ab\nx\n‸x"},
	{"‸", "ione two<C-W>x<Esc>", "one ‸x"},
	{"‸", "ione two<C-U>x<Esc>", "‸x"},
	{"‸ab", "A<Left><Del>x<Esc>", "a‸x"},
	{"‸ab", "ix<CR>y<Esc>", "x\n‸yab"},
	{"‸ab cd", "yeA <C-R>\"<Esc>", "ab cd a‸b"},

	// Undo, redo and the dot
	{"‸one two three", "dwdwuu", "‸one two three"},
	{"‸one two three", "dwdw2u<C-R>", "‸two three"},
	{"‸one two three", "dw..", "‸"},
	{"‸one two three", "cwx<Esc>w.", "x ‸x three"},
	{"‸one two three", "dw2.", "‸"},
	{"‸a b c d e", "2dw.", "‸e"},
	{"‸a, b, c", "f,x;.", "a b‸ c"},
	{"‸a\nb\nc", "ddp.", "b\na\n‸a\nc"},
	{"‸one two", "A x<C-W>y<Esc>u", "one two ‸x"},

	// Visual mode
	{"one ‸two three", "ved", "one ‸ three"},
	{"one tw‸o three", "vbd", "one ‸ three"},
	{"one ‸two three", "vey$p", "one two threetw‸o"},
	{"one tw‸o three", "viwcx<Esc>", "one ‸x three"},
	{"f(a, b‸ c)", "vi(y0P", "a, b ‸cf(a, b c)"},
	{"one ‸two three", "veU", "one ‸TWO three"},
	{"one ‸two three", "verx", "one ‸xxx three"},
	{"one ‸two three", "vohd", "one‸wo three"},
	{"‸one two", "ywwvep", "one one‸ "},
	{"a\nb‸b\nc", "Vd", "a\n‸c"},
	{"‸a\nb\nc", "vjJ", "a‸ b\nc"},
	{"‸one two three", "vedw.", " ‸ three"},
	{"‸one two three", "ve<Esc>$gvd", "‸ two three"},
}

// marked is a text without the sign that says where its cursor is, and that place
func marked(text string) (string, Pos) {
	ahead, after, _ := strings.Cut(text, "‸")
	return ahead + after, past(Pos{}, ahead)
}

// shows is what p shows, its cursor as marked reads it
func (p *player) shows() string {
	lines := strings.Split(p.v.Buffer.String(), "\n")
	at := p.v.Cursor()
	lines[at.Line] = lines[at.Line][:at.At] + "‸" + lines[at.Line][at.At:]
	return strings.Join(lines, "\n")
}

func TestKeysDoWhatViDoes(t *testing.T) {
	for _, c := range vis {
		p := plays(marked(c.from))
		if p.press(c.keys); p.shows() != c.to {
			t.Errorf("%q, %s: %q, not %q", c.from, c.keys, p.shows(), c.to)
		}
	}
}

// neovim has Neovim play each line of $VI_IN, keys over a text from a place on, and write what is there after to
// $VI_OUT: a command at a time, as one that fails has it drop the keys behind it. Its options are those that this
// package is as: no indent of its own, and erasing as far as there is text.
const neovim = `
vim.o.autoindent, vim.o.backspace, vim.o.smarttab, vim.o.more = false, "indent,eol,nostop", false, false
vim.o.timeoutlen, vim.o.ttimeoutlen, vim.o.hidden, vim.o.swapfile, vim.o.report = 0, 0, true, false, 99999
local out = io.open(vim.env.VI_OUT, "w")
for line in io.lines(vim.env.VI_IN) do
  local c = vim.json.decode(line)
  vim.cmd("enew!")
  vim.fn.setcharsearch({ char = "", forward = 1, ["until"] = 0 })
  for r in ("abz0123456789-"):gmatch(".") do vim.fn.setreg(r, {}) end
  vim.bo.undolevels = -1
  vim.api.nvim_buf_set_lines(0, 0, -1, false, vim.split(c.text, "\n", { plain = true }))
  vim.bo.undolevels = 1000
  vim.api.nvim_win_set_cursor(0, { c.line + 1, c.at })
  for _, k in ipairs(c.keys) do
    vim.g.k = vim.api.nvim_replace_termcodes(k, true, false, true)
    vim.cmd("silent! call feedkeys(g:k, 'tx')")
  end
  local at = vim.api.nvim_win_get_cursor(0)
  out:write(vim.json.encode({ text = table.concat(vim.api.nvim_buf_get_lines(0, 0, -1, false), "\n"), line = at[1] - 1, at = at[2] }), "\n")
end
out:close()
vim.cmd("qa!")
`

// played is a text, a cursor in it and the keys pressed there, a command each
type played struct {
	Text string   `json:"text"`
	Line int      `json:"line"`
	At   int      `json:"at"`
	Keys []string `json:"keys"`
}

// asNeovim is what Neovim makes of each of all, or the test skipped where there is none
func asNeovim(t *testing.T, all []played) (shows []string) {
	bin, err := exec.LookPath("nvim")
	if err != nil {
		t.Skip("no Neovim here")
	}
	dir := t.TempDir()
	var in bytes.Buffer
	enc := json.NewEncoder(&in)
	for _, c := range all {
		if err := enc.Encode(c); err != nil {
			t.Fatal(err)
		}
	}
	path := func(name string) string { return filepath.Join(dir, name) }
	for name, data := range map[string][]byte{"in": in.Bytes(), "play.lua": []byte(neovim)} {
		if err := os.WriteFile(path(name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.CommandContext(t.Context(), bin, "--clean", "--headless", "--noplugin", "-u", "NONE", "-S", path("play.lua"))
	cmd.Env = append(os.Environ(), "VI_IN="+path("in"), "VI_OUT="+path("out"), "HOME="+dir, "XDG_STATE_HOME="+dir)
	if says, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Neovim: %v: %s", err, says)
	}
	data, err := os.ReadFile(path("out"))
	if err != nil {
		t.Fatal(err)
	}
	for dec := json.NewDecoder(bytes.NewReader(data)); dec.More(); {
		var c played
		if err := dec.Decode(&c); err != nil {
			t.Fatal(err)
		}
		shows = append(shows, plays(c.Text, Pos{c.Line, c.At}).past(c.At))
	}
	if len(shows) != len(all) {
		t.Fatalf("Neovim played %d of %d", len(shows), len(all))
	}
	return shows
}

// past is what p shows with its cursor before byte at of its line, though that be past the last character
func (p *player) past(at int) string {
	p.v.at.At = at
	return p.shows()
}

func TestNeovimDoesAsTheTableSays(t *testing.T) {
	var all []played
	for _, c := range vis {
		text, at := marked(c.from)
		all = append(all, played{text, at.Line, at.At, []string{c.keys}})
	}
	for i, shows := range asNeovim(t, all) {
		if c := vis[i]; shows != c.to {
			t.Errorf("%q, %s: Neovim has %q, not %q", c.from, c.keys, shows, c.to)
		}
	}
}

// anyOf is one of a list
func anyOf[T any](r *rand.Rand, of []T) T { return of[r.IntN(len(of))] }

// anyLine is a line of what a shell's hold, and of letters that take two columns, or more bytes than one
func anyLine(r *rand.Rand) string {
	var b strings.Builder
	b.WriteString(anyOf(r, []string{"", "", "", "  "}))
	for range r.IntN(7) {
		b.WriteString(anyOf(r, []string{"foo", "bar", "a", "x1", "_b", "--opt", "'q r'", "\"s t\"", "(u v)", "[w]", "{y z}", "<p>", "=", ";", "|",
			"é", "漢字", "ひら", "e\u0301", ".", "a.b/c", "((n) m)", `\n`}))
		b.WriteString(anyOf(r, []string{"", " ", " ", " ", "  "}))
	}
	return b.String()
}

// anyMotion is one, with a count or none
func anyMotion(r *rand.Rand) string {
	m := anyOf(r, []string{"h", "l", "w", "b", "e", "ge", "W", "B", "E", "gE", "^", "$", "j", "k", "gg", "G", "%", "|", ";", ",", "f", "F", "t", "T"})
	if strings.Contains("fFtT", m) {
		m += anyOf(r, []string{"a", "o", " ", "b", "漢", "é", "\"", ")"})
	}
	if r.IntN(4) == 0 {
		return strconv.Itoa(1+r.IntN(4)) + m
	}
	return m
}

func TestAMotionGoesWhereNeovimGoes(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	var all []played
	var ours []string
	for range 3000 {
		lines := []string{anyLine(r)}
		for range r.IntN(3) {
			lines = append(lines, anyLine(r))
		}
		c, y := played{Text: strings.Join(lines, "\n")}, r.IntN(len(lines))
		p := plays(c.Text, Pos{y, r.IntN(len(lines[y]) + 1)})
		c.Line, c.At = p.v.at.Line, p.v.at.At
		for range 1 + r.IntN(3) {
			c.Keys = append(c.Keys, anyMotion(r))
			p.press(c.Keys[len(c.Keys)-1])
		}
		all, ours = append(all, c), append(ours, p.shows())
	}
	for i, shows := range asNeovim(t, all) {
		if c := all[i]; shows != ours[i] {
			t.Errorf("%q at %d:%d, %q: %q, and Neovim %q", c.Text, c.Line, c.At, c.Keys, ours[i], shows)
		}
	}
}
