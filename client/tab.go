package client

import (
	"math"
	"slices"

	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
)

// placed is a pane of a tab, by its session's number, and its cells
type placed struct {
	id uint32
	at view.Rect
}

// layout is a tab in cells: its panes, in the order of its parts, and the borders between them
type layout struct {
	panes   []placed
	borders []view.Border
	edges   []edge // which those are
}

// edge is a border by the split it is in, that part's place among the tab's, the one of its parts it is
// behind, and the cells of them all
type edge struct{ split, behind, cells int }

// size is cells, wide and high
type size [2]int

// along is the cells of s in the direction a split goes
func (s size) along(down bool) int {
	if down {
		return s[1]
	}
	return s[0]
}

// past is where the parts go on behind the one at i and all that is in it
func past(parts []wire.Part, i int) int {
	for left := 1; left > 0; i++ {
		left += int(parts[i].Of) - 1
	}
	return i
}

// within is where each part of the split at i is
func within(parts []wire.Part, i int) (at []int) {
	for j, n := i+1, parts[i].Of; n > 0; n-- {
		at = append(at, j)
		j = past(parts, j)
	}
	return at
}

// least is the cells that the part at i takes for each pane in it to have one, and the borders
// between them
func least(parts []wire.Part, i int) (need size) {
	if parts[i].Of == 0 {
		return size{1, 1}
	}
	with, down := 0, parts[i].Down
	if down {
		with = 1
	}
	need[with] = int(parts[i].Of) - 1
	for _, j := range within(parts, i) {
		of := least(parts, j)
		need[with] += of[with]
		need[1-with] = max(need[1-with], of[1-with])
	}
	return need
}

// ends is where each part of the split at i ends, of so many cells for all of them: by its share
// and those before it (doc/wire.md), but that each has the least it takes, which those beside it
// give up
func ends(parts []wire.Part, i, cells int) []int {
	at, sum := within(parts, i), 0
	ends, need := make([]int, len(at)+1), make([]int, len(at))
	for k, j := range at {
		sum += int(parts[j].Share)
		need[k] = least(parts, j).along(parts[i].Down)
		ends[k+1] = max((sum*cells+wire.Whole/2)/wire.Whole, ends[k]+need[k])
	}
	ends[len(at)] = cells
	for k := len(at) - 1; k > 0; k-- {
		ends[k] = min(ends[k], ends[k+1]-need[k])
	}
	return ends[1:]
}

// lay is a tab's parts in the cells of at, and whether each pane has one there
func lay(parts []wire.Part, at view.Rect) (l layout, fits bool) {
	if need := least(parts, 0); need[0] > at.W || need[1] > at.H {
		return l, false
	}
	l.part(parts, 0, at)
	return l, true
}

// part lays the part at i in the cells of at
func (l *layout) part(parts []wire.Part, i int, at view.Rect) {
	if parts[i].Of == 0 {
		l.panes = append(l.panes, placed{parts[i].ID, at})
		return
	}
	down := parts[i].Down
	cells := size{at.W, at.H}.along(down) - int(parts[i].Of) + 1
	from, ends := 0, ends(parts, i, cells)
	for k, j := range within(parts, i) {
		of, border := at, view.Border{Rect: at, Upright: !down}
		if down {
			of.Y, of.H = at.Y+from+k, ends[k]-from
			border.Y, border.H = of.Y+of.H, 1
		} else {
			of.X, of.W = at.X+from+k, ends[k]-from
			border.X, border.W = of.X+of.W, 1
		}
		if l.part(parts, j, of); k < len(ends)-1 {
			l.borders, l.edges = append(l.borders, border), append(l.edges, edge{i, k, cells})
		}
		from = ends[k]
	}
}

// whole is a tab's parts laid in at, or where that has no cell for each pane in as many as do
func whole(parts []wire.Part, at view.Rect) layout {
	need := least(parts, 0)
	at.W, at.H = max(at.W, need[0]), max(at.H, need[1])
	l, _ := lay(parts, at)
	return l
}

// find is the pane of l that is id's
func (l *layout) find(id uint32) int {
	return slices.IndexFunc(l.panes, func(p placed) bool { return p.id == id })
}

// The sides of a pane, and the ways a border goes
const (
	toLeft = iota
	toRight
	toUp
	toDown
)

// beside are the panes of l on a side of id's, or at the tab's edge those at the other: each that
// lies along it, or where a border's end does alone those that the border is between
func (l *layout) beside(id uint32, side int) (ids []uint32) {
	type span struct{ lo, hi int }
	spans := func(r view.Rect) (across, along span) {
		across, along = span{r.X, r.X + r.W}, span{r.Y, r.Y + r.H}
		if side >= toUp {
			across, along = along, across
		}
		return across, along
	}
	of, along := spans(l.panes[l.find(id)].at)
	edge := span{math.MaxInt, 0} // the tab's own
	for _, p := range l.panes {
		at, _ := spans(p.at)
		edge = span{min(edge.lo, at.lo), max(edge.hi, at.hi)}
	}
	for by := range 2 {
		for _, p := range l.panes {
			at, lies := spans(p.at)
			meets := at.hi == of.lo-1 || of.lo == edge.lo && at.hi == edge.hi
			if side == toRight || side == toDown {
				meets = at.lo == of.hi+1 || of.hi == edge.hi && at.lo == edge.lo
			}
			if p.id != id && meets && lies.lo < along.hi+by && along.lo < lies.hi+by {
				ids = append(ids, p.id)
			}
		}
		if ids != nil {
			break
		}
	}
	return ids
}

// moved is the split whose border pane id has, laid in at, and the shares of its parts once that
// has gone by cells to a side, as far as the panes there each keep one: nil where it goes nowhere. The
// border is the pane's right one or lower, or of the last part there the left one or upper.
func moved(parts []wire.Part, at view.Rect, id uint32, side, by int) (split uint32, shares []uint16) {
	e := edge{split: -1}
	for j, in := 0, (size{at.W, at.H}); parts[j].Of > 0; {
		of, along := within(parts, j), 0
		if parts[j].Down {
			along = 1
		}
		n := slices.IndexFunc(of, func(p int) bool {
			return slices.ContainsFunc(parts[p:past(parts, p)], func(p wire.Part) bool { return p.Of == 0 && p.ID == id })
		})
		if n < 0 {
			return 0, nil
		}
		in[along] -= len(of) - 1
		if parts[j].Down == (side >= toUp) {
			e = edge{j, min(n, len(of)-2), in[along]}
		}
		ends := ends(parts, j, in[along])
		if in[along] = ends[n]; n > 0 {
			in[along] -= ends[n-1]
		}
		j = of[n]
	}
	if e.split < 0 {
		return 0, nil
	}
	if side == toLeft || side == toUp {
		by = -by
	}
	return e.shifted(parts, by)
}

// shifted is the split a border is in, and the shares of its parts once that has gone by cells down or
// to the right, or up or to the left: as far as the panes there each keep one, and nil where it goes nowhere
func (e edge) shifted(parts []wire.Part, by int) (split uint32, shares []uint16) {
	i, k, cells, down := e.split, e.behind, e.cells, parts[e.split].Down
	of, ends := within(parts, i), ends(parts, i, cells)
	sums, sum := make([]int, len(of)+1), 0
	for n, p := range of { // each border's shares, or those that have it where it is
		sum += int(parts[p].Share)
		if sums[n+1] = sum; (sum*cells+wire.Whole/2)/wire.Whole != ends[n] {
			sums[n+1] = (ends[n]*wire.Whole + cells/2) / cells
		}
	}
	lo, hi := least(parts, of[k]).along(down), ends[k+1]-least(parts, of[k+1]).along(down)
	if k > 0 {
		lo += ends[k-1]
	}
	to := min(max(ends[k]+by, lo), hi)
	if to == ends[k] {
		return 0, nil
	}
	sums[k+1] = (to*wire.Whole + cells/2) / cells
	for n := range of {
		if sums[n+1] <= sums[n] {
			return 0, nil // parts of less than a share each
		}
		shares = append(shares, uint16(sums[n+1]-sums[n]))
	}
	return parts[i].ID, shares
}

// split is parts with a pane, numbered 0, at the right of id's or below it, as the server puts one
// there (doc/server.md): with half that one's share, as one more part of the split it is in where
// that goes the same way, or else in one of the two
func split(parts []wire.Part, id uint32, below bool) []wire.Part {
	i := slices.IndexFunc(parts, func(p wire.Part) bool { return p.Of == 0 && p.ID == id })
	if i < 0 {
		return parts
	}
	parts = slices.Clone(parts)
	in := i - 1
	for in >= 0 && past(parts, in) <= i {
		in--
	}
	if in >= 0 && parts[in].Down == below {
		half := parts[i].Share / 2
		parts[in].Of++
		parts[i].Share -= half
		return slices.Insert(parts, i+1, wire.Part{Share: half})
	}
	return slices.Replace(parts, i, i+1, wire.Part{Share: parts[i].Share, Of: 2, Down: below},
		wire.Part{ID: id, Share: wire.Whole / 2}, wire.Part{Share: wire.Whole / 2})
}
