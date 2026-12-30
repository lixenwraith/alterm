package view

import (
	"unicode/utf8"

	"github.com/lixenwraith/terminal"
)

// Kind is how a line between panes is drawn
type Kind uint8

const (
	Light Kind = iota
	Heavy
	Double
	Block // the whole of a cell
	Half  // the half of it at the pane with the focus, for whose lines alone this is
	Band  // for those alone too: a line of one thickness, the whole of a cell upright and the half of one across
	Kinds
)

// Mark is what points into the pane with the focus from the middle of each of its lines
type Mark uint8

const (
	NoMark Mark = iota
	Tee         // a tee of the line's own kind, its stem at the pane
	Arrow       // characters
	Wedge       // drawn by a window on the line, and elsewhere a tee whose stem is light
	Marks
)

// Lines is how the lines between panes are drawn: their kind and that of those at the pane with the
// focus, and the mark on these
type Lines struct {
	Kind, Focused Kind
	Mark          Mark
	Arrows        [4]string // an Arrow's characters, a column each, along the line, by the Way it points; "" for this package's own
	Drawn         bool      // the terminal draws the runes of DrawnWedge and DrawnBand
	Whole         bool      // a band across is all of a cell too, for a terminal that may lack half blocks and colors
}

// Way is where a mark points
type Way uint8

const (
	PointsUp Way = iota
	PointsDown
	PointsLeft
	PointsRight
)

// joints are the runes of lines, by what goes on from the cell each way: up, down, left and right, two
// bits each from the lowest on, 0 for none, or its kind and one; a blank where Unicode has none
var joints = []rune("" +
	" ╵╹ ╷│╿ ╻╽┃    ║" +
	"╴┘┚╜┐┤┦ ┒┧┨ ╖  ╢" +
	"╸┙┛ ┑┥┩ ┓┪┫     " +
	" ╛ ╝╕╡      ╗  ╣" +
	"╶└┖╙┌├┞ ┎┟┠ ╓  ╟" +
	"─┴┸╨┬┼╀ ┰╁╂ ╥  ╫" +
	"╾┵┹ ┭┽╃ ┱╅╉     " +
	"                " +
	"╺┕┗ ┍┝┡ ┏┢┣     " +
	"╼┶┺ ┮┾╄ ┲╆╊     " +
	"━┷┻ ┯┿╇ ┳╈╋     " +
	"                " +
	" ╘ ╚╒╞      ╔  ╠" +
	"                " +
	"                " +
	"═╧ ╩╤╪      ╦  ╬")

// The runes of a line that has no joints: the half of a cell at the pane with the focus, by where that
// is of the line, and at the corner of its lines by both, up or down and left or right
var (
	halves  = [...]rune{PointsUp: '▀', PointsDown: '▄', PointsLeft: '▌', PointsRight: '▐'}
	corners = [...][2]rune{PointsUp: {'▘', '▝'}, PointsDown: {'▖', '▗'}}
	// what a band leaves of a cell that it turns a corner in, or a line goes on from: with the band as its ground
	// there is no seam in that, whatever a font has a half end short of
	beyond = [...]rune{PointsUp: '▄', PointsDown: '▀'}
)

// The marks: a block's tee is a stem cut out of it, and a half's a notch; an arrow is a small one, clear of
// the cell's edges, to which a heavy line thins
var (
	stems   = [...]string{PointsUp: "╹", PointsDown: "╻", PointsLeft: "╸", PointsRight: "╺"}
	notches = [...]string{PointsUp: "▘", PointsDown: "▖", PointsLeft: "▘", PointsRight: "▝"}
	arrows  = [Kinds][4]string{Light: small, Heavy: {PointsUp: "╾▴╼", PointsDown: "╾▾╼", PointsLeft: "╿◂╽", PointsRight: "╿▸╽"}, Double: small, Block: small, Half: small}
	small   = [4]string{PointsUp: "▴", PointsDown: "▾", PointsLeft: "◂", PointsRight: "▸"}
)

// wedgeFirst is the first of the runes for wedges, which a window draws itself: of a plane that no font it is
// given has any in; and bandFirst that of those for a band that lies across
const wedgeFirst, bandFirst = 0xf0000, 0xf0100

// DrawnWedge is what r is of the wedges that a window draws, and whether it is any: on a line of a kind, and
// where it points
func DrawnWedge(r rune) (kind Kind, way Way, ok bool) {
	n := r - wedgeFirst
	return Kind(n / 4), Way(n & 3), n >= 0 && n < rune(Kinds)*4
}

// DrawnBand is what r is of a band that lies across, as a window draws it, and whether it is any: the pane is where
// it points, up or down, and a line of a kind goes on from it the other way, or with Kinds none does
func DrawnBand(r rune) (way Way, on Kind, ok bool) {
	n := r - bandFirst
	if on = Kind(n >> 1); on == Block {
		on = Kinds
	}
	return Way(n & 1), on, n >= 0 && n <= rune(Block)<<1|1
}

// text is the mark that points a way on a line of a kind, and whether it is cut out of that. A wedge that
// no window draws is a light stem.
func (l *Lines) text(kind Kind, way Way) (text string, cut bool) {
	if l.Mark == Wedge && l.Drawn {
		return string(wedgeFirst + rune(kind)*4 + rune(way)), false
	}
	if kind == Band { // which is a block upright, and else a half
		if kind = Block; way < PointsLeft && !l.Whole {
			kind = Half
		}
	}
	stem := int(kind) + 1
	switch {
	case l.Mark == NoMark:
		return "", false
	case l.Mark == Arrow && l.Arrows[way] != "":
		return l.Arrows[way], kind == Block
	case l.Mark == Arrow:
		return arrows[kind][way], kind == Block
	case kind == Block:
		return stems[way], true
	case kind == Half:
		return notches[way], false
	case l.Mark == Wedge:
		stem = int(Light) + 1
	}
	along := 0b0101 // the line itself, as joints has it
	if way < PointsLeft {
		along <<= 4
	}
	return string(joints[along*(int(kind)+1)|stem<<(2*way)]), false
}

// What a cell of a frame is of the lines there
const (
	onLine  = 1 << iota
	upright // of a line that is
	atFocus // at the pane with that
)

// rule draws the lines between f's panes, joined where they meet, those at the pane with the focus in their
// own kind and style, with the marks that point into it, and what f says of that one on its line. The one
// line between two is at both: its first half is the first's, but where a mark or its own side tells whose
// it is, and a band is whole. Synced, every line is as that pane's are, but for what is at its side alone.
func (v *View) rule(f *Frame) {
	if v.label = f.Label; len(f.Borders) == 0 {
		return
	}
	lines := make([]uint8, len(v.Cells))
	each := func(l Border, do func(x, y, i int)) {
		for y := max(l.Y, 0); y < min(l.Y+l.H, v.H); y++ {
			for x := max(l.X, 0); x < min(l.X+l.W, v.W); x++ {
				do(x, y, y*v.W+x)
			}
		}
	}
	of, bar, kinds := f.focused(), -1, [2]Kind{v.Lines.Kind, v.Lines.Focused}
	if v.room < v.H {
		bar = v.barred()
	}
	q := Rect{X: -2, Y: -2}
	if of != nil {
		q = of.Place
	}
	halved := len(f.Panes) == 2 && v.Lines.Mark == NoMark && kinds[1] < Half
	for _, l := range f.Borders {
		each(l, func(x, y, i int) {
			lines[i] = onLine
			if l.Upright {
				lines[i] |= upright
			}
			if of != nil && (halved && (2*(x-l.X+y-l.Y) < l.W*l.H) == (f.Focus == 0) || !halved && x >= q.X-1 && x <= q.X+q.W && y >= q.Y-1 && y <= q.Y+q.H) {
				lines[i] |= atFocus
			}
		})
	}
	styles := [2]terminal.Cell{{Attrs: plain}, {Attrs: plain}}
	for i, style := range [...]*terminal.Cell{v.Line, v.Focused} {
		if style != nil {
			styles[i] = *style
		}
	}
	v.inOwn(styles[:])
	if f.Synced {
		if styles[0] = styles[1]; kinds[1] < Half {
			kinds[0] = kinds[1]
		}
	}
	for _, l := range f.Borders {
		each(l, func(x, y, i int) {
			if y == bar {
				return
			}
			of := lines[i] / atFocus
			c := &v.Cells[i]
			switch *c = styles[of]; kinds[of] {
			case Block:
				c.Rune, c.Attrs = ' ', c.Attrs^terminal.AttrReverse
			case Half:
				c.Rune = half(q, x, y)
			case Band:
				v.band(lines, styles, q, x, y)
			default:
				c.Rune = v.joint(lines, kinds, x, y)
			}
		})
	}
	if of == nil || f.Label == "" && v.Lines.Mark == NoMark {
		return
	}
	labeled, cols := -1, 0
	if f.Label != "" && q.W > 2 {
		for _, y := range [...]int{q.Y - 1, q.Y + q.H} { // the line above it, or else below
			if labeled < 0 && y >= 0 && y < v.H && lines[y*v.W+q.X] != 0 {
				style := styles[1]
				style.Attrs = (style.Attrs | terminal.AttrBold) ^ terminal.AttrReverse
				labeled, cols = y, v.put(v.Cells[y*v.W+q.X+1:][:q.W-2], 0, f.Label, style)
			}
		}
	}
	for way, s := range [...]struct{ x, y, n, dx, dy int }{PointsUp: {q.X, q.Y + q.H, q.W, 1, 0}, PointsDown: {q.X, q.Y - 1, q.W, 1, 0},
		PointsLeft: {q.X + q.W, q.Y, q.H, 0, 1}, PointsRight: {q.X - 1, q.Y, q.H, 0, 1}} { // from the line it stands on
		text, cut := v.Lines.text(kinds[1], Way(way))
		n := utf8.RuneCountInString(text)
		if n == 0 {
			break
		}
		free := func(k int) bool { // the side's cell k is of the line alone, no other joins it there, nor is any label on it
			x, y := s.x+k*s.dx, s.y+k*s.dy
			if k < 0 || k >= s.n || x < 0 || x >= v.W || y < 0 || y >= v.H || y == bar || y == labeled && k < cols+2 {
				return false
			}
			away := [...]struct{ x, y int }{PointsUp: {x, y + 1}, PointsDown: {x, y - 1}, PointsLeft: {x + 1, y}, PointsRight: {x - 1, y}}[way]
			return lines[y*v.W+x] != 0 && (away.x < 0 || away.x >= v.W || away.y < 0 || away.y >= v.H || lines[away.y*v.W+away.x] == 0)
		}
		at := middle(s.n, n, free)
		if at < 0 {
			continue
		}
		for _, r := range text {
			c := &v.Cells[(s.y+at*s.dy)*v.W+s.x+at*s.dx]
			if *c = styles[1]; cut {
				c.Attrs ^= terminal.AttrReverse
			}
			c.Rune = r
			at++
		}
	}
}

// middle is where n cells of a side of so many begin that are free, the nearest to its middle, so that a mark
// steps aside for a joint alone and by no more than that takes; below 0 where there is none
func middle(cells, n int, free func(k int) bool) int {
	for off := range cells {
		for _, at := range [...]int{(cells-n)/2 - off, (cells-n)/2 + off} {
			k := at
			for k < at+n && free(k) {
				k++
			}
			if k == at+n {
				return at
			}
		}
	}
	return -1
}

// band draws a line's cell of that kind at the pane in q: all of one beside it, and of one above it or below it, its
// corners' too, the half at its side, as thick as the line is upright where a window draws it. Another line goes on
// from that, in the band's color where a window draws it, and else as the cell's other half in its own.
func (v *View) band(lines []uint8, styles [2]terminal.Cell, q Rect, x, y int) {
	c := &v.Cells[y*v.W+x]
	if y >= q.Y && y < q.Y+q.H || v.Lines.Whole {
		c.Rune, c.Attrs = ' ', c.Attrs^terminal.AttrReverse
		return
	}
	way, on := PointsUp, y+1
	if y < q.Y {
		way, on = PointsDown, y-1
	}
	goesOn := on >= 0 && on < v.H && lines[on*v.W+x] != 0
	switch alone := bandFirst + rune(Block)<<1 + rune(way); {
	case v.Lines.Drawn && !goesOn:
		c.Rune = alone
	case v.Lines.Drawn && v.Lines.Kind == Block:
		*c = over(alone, styles[1], styles[0])
	case v.Lines.Drawn:
		c.Rune = bandFirst + rune(v.Lines.Kind)<<1 + rune(way)
	case goesOn:
		*c = over(beyond[way], styles[0], styles[1])
	case x < q.X || x >= q.X+q.W:
		c.Rune, c.Attrs = beyond[way], c.Attrs^terminal.AttrReverse
	default:
		c.Rune = halves[way]
	}
}

// over is a rune in the color of a line's style on that of another's. The terminal's own foreground is a ground in
// reverse alone.
func over(r rune, ink, ground terminal.Cell) terminal.Cell {
	const fg, next = terminal.AttrFgColor, terminal.AttrBgColor / terminal.AttrFgColor
	if ground.Attrs&terminal.AttrFgDefault == 0 {
		return terminal.Cell{Rune: r, Fg: ink.Fg, Bg: ground.Fg, Attrs: ink.Attrs&fg | ground.Attrs&fg*next}
	}
	if ink.Attrs&terminal.AttrFgDefault != 0 { // the two are one color
		r = ' '
	}
	return terminal.Cell{Rune: r, Fg: ground.Fg, Bg: ink.Fg, Attrs: ground.Attrs&fg | ink.Attrs&fg*next | terminal.AttrReverse}
}

// half is the rune of a line's cell of that kind: the half of it at the pane in q, or the quarter
func half(q Rect, x, y int) rune {
	along, across := PointsUp, 0
	if y < q.Y {
		along = PointsDown
	}
	if x < q.X {
		across = 1
	}
	switch {
	case y >= q.Y && y < q.Y+q.H:
		return halves[int(PointsLeft)+across]
	case x >= q.X && x < q.X+q.W:
		return halves[along]
	}
	return corners[along][across]
}

// joint is the rune of a line's cell, by those beside it. One at the pane with the focus has what joins it
// there in its own kind, and else in the other's, or where no rune has both without that.
func (v *View) joint(lines []uint8, kinds [2]Kind, x, y int) rune {
	is := lines[y*v.W+x]
	kind := kinds[is/atFocus]
	all, own, along := 0, 0, 0b0101<<4
	if is&upright != 0 {
		along = 0b0101
	}
	for way, beside := range [...]struct{ x, y int }{{x, y - 1}, {x, y + 1}, {x - 1, y}, {x + 1, y}} {
		arm, one := 0, 1<<(2*way)
		if along&one != 0 {
			arm = int(kind) + 1
		}
		if beside.x >= 0 && beside.x < v.W && beside.y >= 0 && beside.y < v.H {
			if to := lines[beside.y*v.W+beside.x]; to != 0 {
				if arm = int(kind) + 1; is/atFocus > to/atFocus && kinds[0] < Block {
					arm = int(kinds[0]) + 1
				}
			}
		}
		if all |= arm * one; arm == int(kind)+1 {
			own |= arm * one
		}
	}
	for _, arms := range [...]int{all, own, along * (int(kind) + 1)} {
		if r := joints[arms]; r != ' ' {
			return r
		}
	}
	return ' '
}
