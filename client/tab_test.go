package client

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
)

// tabOf is a tab's parts, panes numbered from 1 on split at random, their shares even or not
func tabOf(rng *rand.Rand, depth int, panes, splits *uint32) []wire.Part {
	if depth == 0 || rng.IntN(3) == 0 {
		*panes++
		return []wire.Part{{ID: *panes}}
	}
	*splits++
	parts := []wire.Part{{ID: *splits, Of: uint16(2 + rng.IntN(3)), Down: rng.IntN(2) == 0}}
	left := wire.Whole
	for n := int(parts[0].Of); n > 0; n-- {
		of := tabOf(rng, depth-1, panes, splits)
		share := left
		if n > 1 {
			if share = 1 + rng.IntN(left-n+1); rng.IntN(3) > 0 {
				share = max(min(left/n+rng.IntN(5)-2, left-n+1), 1)
			}
		}
		of[0].Share, left = uint16(share), left-share
		parts = append(parts, of...)
	}
	return parts
}

// covers reports whether each cell of at is one pane's, or one border's between two, and no more
func covers(l layout, at view.Rect) bool {
	of := make([]int, at.W*at.H)
	take := func(r view.Rect) (whole bool) {
		for y := r.Y; y < r.Y+r.H; y++ {
			for x := r.X; x < r.X+r.W; x++ {
				if x < at.X || y < at.Y || x >= at.X+at.W || y >= at.Y+at.H {
					return false
				}
				of[(y-at.Y)*at.W+x-at.X]++
			}
		}
		return r.W > 0 && r.H > 0
	}
	for _, p := range l.panes {
		if !take(p.at) {
			return false
		}
	}
	for _, b := range l.borders {
		if !take(b.Rect) || b.Upright && b.W != 1 || !b.Upright && b.H != 1 {
			return false
		}
	}
	return !slices.ContainsFunc(of, func(n int) bool { return n != 1 })
}

// The panes of any tab lie over its cells exactly, none over another and a border between each two
// that touch, at every size from the smallest that has a cell for each; and as doc/wire.md has the
// shares wherever those give each pane one. At any less there is no such layout.
func TestATabsPanesLieOverItsCells(t *testing.T) {
	rng := rand.New(rand.NewPCG(41, 42))
	byShares, given := 0, 0
	for range 3000 {
		var panes, splits uint32
		parts := tabOf(rng, 3, &panes, &splits)
		need := least(parts, 0)
		for range 12 {
			at := view.Rect{X: rng.IntN(3), Y: rng.IntN(3), W: need[0] + rng.IntN(1+rng.IntN(150)), H: need[1] + rng.IntN(1+rng.IntN(60))}
			l, fits := lay(parts, at)
			if !fits || len(l.panes) != int(panes) || !covers(l, at) {
				t.Fatalf("%v in %v is laid as %v", parts, at, l)
			}
			exact := true
			for i, p := range parts { // each split along its cells, by the shares alone
				if p.Of == 0 {
					continue
				}
				cells, sum, last, all := rng.IntN(200)+least(parts, i).along(p.Down)-int(p.Of)+1, 0, 0, true
				want := []int{}
				for _, j := range within(parts, i) {
					sum += int(parts[j].Share)
					end := (sum*cells + wire.Whole/2) / wire.Whole
					all, last = all && end-last >= least(parts, j).along(p.Down), end
					want = append(want, end)
				}
				if got := ends(parts, i, cells); all && !slices.Equal(got, want) {
					t.Fatalf("the parts of split %d in %v end at %v of %d cells, by their shares at %v", i, parts, got, cells, want)
				}
				exact = exact && all
			}
			if exact {
				byShares++
			} else {
				given++
			}
		}
		for _, less := range []view.Rect{{W: need[0] - 1, H: need[1] + 9}, {W: need[0] + 9, H: need[1] - 1}} {
			if l, fits := lay(parts, less); fits {
				t.Fatalf("%v is laid in %v as %v", parts, less, l)
			}
		}
	}
	if byShares < 1000 || given < 1000 {
		t.Errorf("%d tabs were laid by their shares alone and %d not: too few to tell", byShares, given)
	}
}

// A border goes by the cells it is asked to and no other does: the pane's right one or lower, or in
// the last part there the left one or upper, as far as each pane at it keeps a cell
func TestABorderGoesAStepAsFarAsThePanesHaveCells(t *testing.T) {
	rng := rand.New(rand.NewPCG(43, 44))
	went, stopped := 0, 0
	for range 6000 {
		var panes, splits uint32
		parts := tabOf(rng, 3, &panes, &splits)
		need := least(parts, 0)
		at := view.Rect{W: need[0] + rng.IntN(120), H: need[1] + rng.IntN(60)}
		id, side, by := 1+rng.Uint32N(panes), rng.IntN(4), 1+rng.IntN(9)
		was, _ := lay(parts, at)
		of, shares := moved(parts, at, id, side, by)
		if shares == nil {
			stopped++
			continue
		}
		i := slices.IndexFunc(parts, func(p wire.Part) bool { return p.Of > 0 && p.ID == of })
		now, sum := slices.Clone(parts), 0
		for k, j := range within(parts, i) {
			now[j].Share = shares[k]
			if sum += int(shares[k]); shares[k] == 0 {
				t.Fatalf("a part of split %d is left no share: %v", of, shares)
			}
		}
		l, fits := lay(now, at)
		if sum != wire.Whole || !fits || !covers(l, at) || parts[i].Down != (side >= toUp) {
			t.Fatalf("%v, its split %d of shares %v, is laid in %v as %v", now, of, shares, at, l)
		}
		// Of the split's own borders one went, by as many cells as asked or as there were
		cells := size{at.W, at.H}
		for j := 0; j != i; { // down to the split, whose cells are the same
			for k, p := range within(parts, j) {
				if p <= i && i < wire.Past(parts, p) {
					e, along := ends(parts, j, cells.along(parts[j].Down)-int(parts[j].Of)+1), 0
					if parts[j].Down {
						along = 1
					}
					if cells[along] = e[k]; k > 0 {
						cells[along] -= e[k-1]
					}
					j = p
					break
				}
			}
		}
		room := cells.along(parts[i].Down) - int(parts[i].Of) + 1
		before, after, gone := ends(parts, i, room), ends(now, i, room), 0
		for k := range before {
			if d := after[k] - before[k]; d != 0 {
				gone++
				in := slices.IndexFunc(within(parts, i), func(p int) bool {
					return slices.ContainsFunc(parts[p:wire.Past(parts, p)], func(p wire.Part) bool { return p.Of == 0 && p.ID == id })
				})
				toward := side == toRight || side == toDown
				if k != min(in, len(before)-2) || (d > 0) != toward || max(d, -d) > by {
					t.Fatalf("pane %d of %v: border %d went by %d, asked %d to side %d", id, parts, k, d, by, side)
				}
				if max(d, -d) == by {
					went++
				}
			}
		}
		if gone != 1 {
			t.Fatalf("%d borders of split %d went in %v: from %v to %v, of %v", gone, of, parts, before, after, was)
		}
	}
	if went < 1000 || stopped < 1000 {
		t.Errorf("%d borders went the whole way and %d nowhere: too few to tell", went, stopped)
	}
}

// Beside a pane are those that lie along it across its border there, and at the tab's edge those
// at the other
func TestThePanesBesideAPane(t *testing.T) {
	// 1 | 2 over (3 | 4) over 5
	parts := []wire.Part{{ID: 1, Of: 2}, {ID: 1, Share: 1 << 15}, {ID: 2, Share: 1 << 15, Of: 3, Down: true}, {ID: 2, Share: 20000}, {ID: 3, Share: 20000, Of: 2},
		{ID: 3, Share: 1 << 15}, {ID: 4, Share: 1 << 15}, {ID: 5, Share: wire.Whole - 40000}}
	for _, at := range []view.Rect{{W: 81, H: 24}, {W: 5, H: 5}, {W: 1, H: 1}} { // the last too small for them
		l := whole(parts, at)
		for id, want := range map[uint32][4][]uint32{1: {{2, 4, 5}, {2, 3, 5}, nil, nil}, 2: {{1}, {1}, {5}, {3, 4}}, 3: {{1}, {4}, {2}, {5}}, 4: {{3}, {1}, {2}, {5}}, 5: {{1}, {1}, {3, 4}, {2}}} {
			for side, ids := range want {
				if got := l.beside(id, side); !slices.Equal(got, ids) {
					t.Errorf("in %v beside pane %d, on side %d, are %v, want %v", at, id, side, got, ids)
				}
			}
		}
	}
	rng := rand.New(rand.NewPCG(45, 46))
	for range 3000 {
		var panes, splits uint32
		parts := tabOf(rng, 3, &panes, &splits)
		l := whole(parts, view.Rect{W: rng.IntN(100), H: rng.IntN(40)})
		for id := uint32(1); id <= panes; id++ {
			for side := range 4 { // but round the edge each is beside those that are beside it
				for _, p := range l.beside(id, side) {
					if !slices.Contains(l.beside(p, side^1), id) && l.panes[l.find(id)].at.W > 1 && l.panes[l.find(id)].at.H > 1 && l.panes[l.find(p)].at.W > 1 && l.panes[l.find(p)].at.H > 1 {
						t.Fatalf("%v: pane %d is on side %d of %d, which is not on its other", l.panes, p, side, id)
					}
				}
			}
			if panes > 1 && slices.Concat(l.beside(id, toLeft), l.beside(id, toUp)) == nil {
				t.Fatalf("%v: nothing is beside pane %d", l.panes, id)
			}
		}
	}
}
