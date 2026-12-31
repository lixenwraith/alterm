package view

import (
	"slices"
	"strings"

	"github.com/lixenwraith/terminal/tui"
)

// Row is a row of a List that is a tree: how many rows it is below, one of another, what it says in columns, each as wide
// as the widest there of those as deep, and what is said at its end
type Row struct {
	Depth       int
	Cells, Ends []Field
}

// Field is a text in a role of the theme. Of a Path the last name says most: what is ahead of it is muted, and is cut first
// where all is too wide.
type Field struct {
	Text string
	As   Role
	Path bool
}

// Role is what a field is drawn as
type Role uint8

const (
	RoleText   Role = iota
	RoleMuted       // said beside
	RoleAccent      // a title
	RoleKey         // what is told spaced from a text, as a key is
	RoleGood        // what goes on
	RoleAlert       // what is to be seen to
	RoleWrong       // what failed
)

func (th *Theme) role(as Role) tui.Style {
	return [...]tui.Style{RoleText: th.Text, RoleMuted: th.Muted, RoleAccent: th.Accent, RoleKey: th.Key, RoleGood: th.Success, RoleAlert: th.Warning, RoleWrong: th.Error}[as]
}

// spaced is the columns between two fields, indent those that a row begins further in than the one it is of, and pathLeast
// what a path keeps where all is too wide
const spaced, indent, pathLeast = 2, 2, 8

// begins is where the text of a row begins, behind the mark of the one chosen and the lines of the tree
func (r *Row) begins() int { return 2 + r.Depth*indent + min(r.Depth, 1) }

// widths is how wide the columns are of the rows of one depth, those from the left and those at the end
type widths struct{ cells, ends []int }

func sum(wide []int) (n int) {
	for _, w := range wide {
		if w > 0 {
			n += spaced + w
		}
	}
	return n
}

// widthsOf is that of each depth, and the columns that all of it takes
func widthsOf(rows []Row) (wide []widths, needs int) {
	widest := func(of []int, fields []Field) []int {
		for i := range fields {
			if len(of) == i {
				of = append(of, 0)
			}
			of[i] = max(of[i], columns(fields[i].Text))
		}
		return of
	}
	for i := range rows {
		r := &rows[i]
		for len(wide) <= r.Depth {
			wide = append(wide, widths{})
		}
		of := &wide[r.Depth]
		of.cells, of.ends = widest(of.cells, r.Cells), widest(of.ends, r.Ends)
		needs = max(needs, r.begins())
	}
	for depth, of := range wide {
		needs = max(needs, (&Row{Depth: depth}).begins()+sum(of.cells)+sum(of.ends))
	}
	return wide, needs
}

// rows draws those of l in view, whose columns are so wide, with as many less to a path as lacks: the tree's lines are
// tui's, whose text has a column a rune, and what is said v's own
func (v *View) rows(l *List, in tui.Region, wide []widths, lacks int, th tui.Theme) {
	nodes := make([]tui.TreeNode, len(l.Rows))
	for i := range l.Rows {
		nodes[i] = tui.TreeNode{Depth: l.Rows[i].Depth, Icon: ' '}
	}
	lines := th
	lines.Border = th.Track
	tree := in.Sub(2, 0, in.W-2, in.H)
	tree.Tree(nodes, l.Selected, l.from, tui.TreeOpts{IndentWidth: indent, IconWidth: 1, LineMode: tui.TreeLinesSimple, Theme: lines})
	for y := range min(in.H, len(l.Rows)-l.from) {
		r, surface := &l.Rows[l.from+y], on(l.from+y == l.Selected, th)
		v.ends(tree, l.Rows, l.from+y, y, th.Ink(th.Track, surface))
		of, end := wide[r.Depth], in.W
		if n := sum(of.ends); n > 0 && r.begins()+n < in.W/2 {
			end -= n - spaced
			x := end
			for i, f := range r.Ends {
				if w := of.ends[i]; w > 0 {
					at := x
					if i == len(of.ends)-1 { // which ends where the frame does
						at += w - columns(f.Text)
					}
					v.text(in, at, y, f.Text, th.Ink(v.Theme.role(f.As), surface))
					x += w + spaced
				}
			}
			end -= spaced
		}
		x := r.begins()
		for i, f := range r.Cells {
			w := of.cells[i]
			if f.Path {
				w = max(w-lacks, min(w, pathLeast))
			}
			if x+w > end {
				w = end - x
			}
			if w < 1 {
				continue
			}
			if f.Path {
				v.path(in, x, y, w, f.Text, th.Ink(th.Muted, surface), th.Ink(v.Theme.role(f.As), surface))
			} else {
				v.text(in, x, y, v.cut(f.Text, w), th.Ink(v.Theme.role(f.As), surface))
			}
			x += w + spaced
		}
	}
}

// ends has the lines of the rows that row i is below go on past it only where another of theirs comes, which tui's Tree up
// to terminal v0.50.0 has by the row above those
func (v *View) ends(tree tui.Region, rows []Row, i, y int, line tui.Style) {
	for depth := 1; depth < rows[i].Depth; depth++ {
		x := (depth - 1) * indent
		tree.CellStyled(x, y, ' ', line)
		if next := slices.IndexFunc(rows[i+1:], func(r Row) bool { return r.Depth <= depth }); next >= 0 && rows[i+1+next].Depth == depth {
			tree.Sub(0, y, tree.W, 1).VLine(x, v.Theme.Full().Glyphs.Line, line)
		}
	}
}

// path writes a path in w columns, its last name in one style and what is ahead of that in another, cut at its beginning
func (v *View) path(in tui.Region, x, y, w int, path string, ahead, last tui.Style) {
	at := strings.LastIndexByte(strings.TrimRight(path, "/"), '/') + 1
	lead, name := path[:at], path[at:]
	if columns(name) >= w {
		lead, name = "", v.cut(name, w)
	}
	if room := w - columns(name); columns(lead) > room {
		for lead != "" && columns(lead) > room-1 {
			_, lead = first(lead)
		}
		lead = string(v.Theme.Full().Glyphs.Cut) + lead
	}
	v.text(in, v.text(in, x, y, lead, ahead), y, name, last)
}
