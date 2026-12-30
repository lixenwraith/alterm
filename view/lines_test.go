package view

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
	"github.com/lixenwraith/terminal/atlas"
	font "github.com/lixenwraith/terminal/glyph"
)

// Each rune of joints goes on each way as its place there says, by the ink that the window's font draws it
// with at the cell's edges: none, a stroke, a thicker one, or two
func TestAJointGoesOnAsItsPlaceSays(t *testing.T) {
	const w, h = 24, 48
	hack, runes := font.NewTextures(atlas.Hack()), 0
	strokes := func(share func(i int) byte, n int) (count, thick int) {
		for i := range n {
			if share(i) > 127 {
				if thick++; i == 0 || share(i-1) <= 127 {
					count++
				}
			}
		}
		return count, thick
	}
	edge := func(r rune, way int) (count, thick int) {
		ink := hack.Cover(r, 0, w, h)
		if way < 2 {
			return strokes(func(x int) byte { return ink[way*(h-1)*w+x] }, w)
		}
		return strokes(func(y int) byte { return ink[y*w+(way-2)*(w-1)] }, h)
	}
	_, light := edge('│', 0)
	_, across := edge('─', 2)
	for arms, r := range joints {
		if r == ' ' {
			continue
		}
		runes++
		for way := range 4 {
			count, thick := edge(r, way)
			one, kind := []int{light, light, across, across}[way], 0
			switch {
			case count == 2:
				kind = int(Double) + 1
			case count == 1 && thick > one:
				kind = int(Heavy) + 1
			case count == 1:
				kind = int(Light) + 1
			}
			if want := arms >> (2 * way) & 3; kind != want {
				t.Errorf("%c goes on as %d on side %d, and stands as %d", r, kind, way, want)
			}
		}
	}
	if runes != 109 || len(joints) != 256 {
		t.Errorf("there are %d of 109 runes, in %d places", runes, len(joints))
	}
}

// What a line between panes is drawn as says whose it is: those at the pane with the focus, all of them
// that one's with a mark or a half, are in their kind and style and the rest in theirs, light and heavy
// joined whatever meets; and on each side of that pane is one mark, that points into it, on the line alone,
// where no other joins it nor a label stands, no nearer to the middle one that is free
func TestTheLinesTellThePaneWithTheFocus(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 8))
	line, focused := terminal.Cell{Fg: color.RGB{R: 1}}, terminal.Cell{Fg: color.RGB{R: 2}}
	own := [4]string{"^", "v-", "<", ">>>"}
	marked, without, joined := 0, 0, 0
	for range 3000 {
		v := &View{Line: &line, Focused: &focused, Top: rng.IntN(2) == 0}
		v.Lines = Lines{Kind: Kind(rng.IntN(int(Half))), Focused: Kind(rng.IntN(int(Kinds))), Mark: Mark(rng.IntN(int(Marks))), Drawn: rng.IntN(2) == 0}
		if rng.IntN(2) == 0 {
			v.Lines.Arrows = own
		}
		v.Resize(1+rng.IntN(40), 2+rng.IntN(16))
		area, f := Rect{W: v.W, H: v.H - 1}, &Frame{}
		if v.Top {
			area.Y = 1
		}
		var places []Rect
		places, f.Borders = carved(rng, area, 3)
		for _, place := range places {
			f.Panes = append(f.Panes, &Pane{Screen: screen(place.W, make([]string, place.H)...), Place: place})
		}
		f.Focus = rng.IntN(len(places))
		if rng.IntN(3) == 0 {
			f.Label = " sh ~ "
		}
		v.Draw(f)
		q, isLine := places[f.Focus], func(x, y int) bool {
			return x >= 0 && x < v.W && y >= area.Y && y < area.Y+area.H && !slices.ContainsFunc(places, func(p Rect) bool { return x >= p.X && x < p.X+p.W && y >= p.Y && y < p.Y+p.H })
		}
		halved := len(places) == 2 && v.Lines.Mark == NoMark && v.Lines.Focused < Half
		at := func(x, y int) terminal.Cell { return v.Cells[y*v.W+x] }
		near := func(x, y int) bool { return x >= q.X-1 && x <= q.X+q.W && y >= q.Y-1 && y <= q.Y+q.H }
		labeled := -1 // the row the label is on
		for _, y := range []int{q.Y + q.H, q.Y - 1} {
			if f.Label != "" && q.W > 2 && isLine(q.X, y) {
				labeled = y
			}
		}
		marks := map[[2]int]bool{}
		for way, s := range [...]struct{ x, y, n, dx, dy int }{{q.X, q.Y + q.H, q.W, 1, 0}, {q.X, q.Y - 1, q.W, 1, 0}, {q.X + q.W, q.Y, q.H, 0, 1}, {q.X - 1, q.Y, q.H, 0, 1}} {
			if !isLine(s.x, s.y) || v.Lines.Mark == NoMark {
				continue
			}
			text, cut := v.Lines.text(v.Lines.Focused, Way(way))
			runes := []rune(text)
			free := func(k int) bool {
				x, y := s.x+k*s.dx, s.y+k*s.dy
				out := [4][2]int{{0, 1}, {0, -1}, {1, 0}, {-1, 0}}[way]
				return k >= 0 && k < s.n && !isLine(x+out[0], y+out[1]) && (y != labeled || k > min(utf8.RuneCountInString(f.Label), q.W-2)+1)
			}
			fits := func(k int) bool {
				for i := k; i < k+len(runes); i++ {
					if !free(i) {
						return false
					}
				}
				return true
			}
			best, far := -1, func(k int) int { return max(k-(s.n-len(runes))/2, (s.n-len(runes))/2-k) }
			for k := range s.n {
				if fits(k) && (best < 0 || far(k) < far(best)) {
					best = k
				}
			}
			if best < 0 {
				without++
				continue
			}
			marked++
			for i, r := range runes {
				x, y := s.x+(best+i)*s.dx, s.y+(best+i)*s.dy
				marks[[2]int{x, y}] = true
				if c := at(x, y); c.Rune != r || c.Fg != focused.Fg || (c.Attrs&terminal.AttrReverse != 0) != cut {
					t.Fatalf("%+v, pane %d of %v, label %q: the mark that points %d is %q at %d,%d, want %q", v.Lines, f.Focus, places, f.Label, way, c.Rune, x, y, r)
				}
			}
		}
		for y := area.Y; y < area.Y+area.H; y++ {
			for x := range v.W {
				if !isLine(x, y) || marks[[2]int{x, y}] || y == labeled && x > q.X && x <= q.X+min(utf8.RuneCountInString(f.Label), q.W-2) {
					continue
				}
				c, of := at(x, y), 0
				if c.Fg == focused.Fg || c.Bg == focused.Fg {
					of = 1
				}
				if _, _, drawn := DrawnWedge(c.Rune); drawn || strings.ContainsRune("^<>▴▾◂▸", c.Rune) {
					t.Fatalf("%+v, pane %d of %v: a second mark, %q, is at %d,%d", v.Lines, f.Focus, places, c.Rune, x, y)
				}
				if !halved && (of == 1) != near(x, y) {
					t.Fatalf("%+v, pane %d of %v: the line's cell %d,%d is at the focus %v", v.Lines, f.Focus, places, x, y, of == 1)
				}
				kinds := [2]Kind{v.Lines.Kind, v.Lines.Focused}
				if kinds[of] == Block && (c.Rune != ' ' || c.Attrs&terminal.AttrReverse == 0) || kinds[of] == Half && c.Rune != half(q, x, y) {
					t.Fatalf("%+v: the cell %d,%d is %+v", v.Lines, x, y, c)
				}
				if kinds[0] > Heavy || kinds[1] > Heavy {
					continue
				}
				arms := slices.Index(joints, c.Rune)
				for way, d := range [][2]int{{0, -1}, {0, 1}, {-1, 0}, {1, 0}} {
					if to := [2]int{x + d[0], y + d[1]}; isLine(to[0], to[1]) && !marks[to] && to[1] != labeled {
						want := kinds[0] // at the focus as the one that joins it there
						if at(to[0], to[1]).Fg == c.Fg || of == 0 {
							want = kinds[of]
						}
						if joined++; arms>>(2*way)&3 != int(want)+1 {
							t.Fatalf("%+v, pane %d of %v: %c at %d,%d goes on to side %d as %d, want %d", v.Lines, f.Focus, places, c.Rune, x, y, way, arms>>(2*way)&3, want+1)
						}
					}
				}
			}
		}
	}
	if marked < 2000 || without < 50 || joined < 5000 {
		t.Errorf("%d sides had a mark and %d no room for one, and %d cells were joined: too few to tell", marked, without, joined)
	}
}

// Of a synced tab every line is as those at the pane with the focus are, in their style and their kind, but for one
// that is at that pane's own side: a half or a band, from which the others go on in that style and their own kind
func TestTheLinesOfASyncedTabAreAllLit(t *testing.T) {
	rng := rand.New(rand.NewPCG(9, 10))
	line, focused, lit := terminal.Cell{Fg: color.RGB{R: 1}}, terminal.Cell{Fg: color.RGB{R: 2}, Attrs: terminal.AttrBold}, 0
	for range 2000 {
		synced := &View{Line: &line, Focused: &focused, Lines: Lines{Kind: Kind(rng.IntN(int(Half))), Focused: Kind(rng.IntN(int(Kinds))), Mark: Mark(rng.IntN(int(Marks))), Drawn: rng.IntN(2) == 0}}
		one := &View{Line: &focused, Focused: &focused, Lines: synced.Lines} // of one style, and of one kind where that has any side
		if one.Lines.Focused < Half {
			one.Lines.Kind = one.Lines.Focused
		}
		w, h := 1+rng.IntN(40), 1+rng.IntN(16)
		synced.Resize(w, h)
		one.Resize(w, h)
		places, borders := carved(rng, Rect{W: w, H: h}, 3)
		f := Frame{Bare: true, Borders: borders, Focus: rng.IntN(len(places))}
		for _, place := range places {
			f.Panes = append(f.Panes, &Pane{Screen: screen(place.W, make([]string, place.H)...), Place: place})
		}
		one.Draw(&f)
		f.Synced = true
		if synced.Draw(&f); !slices.Equal(synced.Cells, one.Cells) {
			t.Fatalf("%+v, pane %d of %v: the lines are not all lit as that one's", synced.Lines, f.Focus, places)
		}
		lit += len(borders)
	}
	if lit < 3000 {
		t.Errorf("%d lines were lit: too few to tell", lit)
	}
}

// Where the lines at the pane with the focus meet the others in a kind that Unicode has no rune for with
// theirs, that pane's corner closes and the other line ends beside it; where it has, all are joined
func TestACornerClosesWhereNoRuneHasBothKinds(t *testing.T) {
	for _, c := range []struct {
		line, focused Kind
		crossing      string // of four panes, the first with the focus and so on
	}{{Light, Light, "┼┼┼┼"}, {Light, Heavy, "╃╄╅╆"}, {Heavy, Light, "╆╅╄╃"}, {Light, Double, "╝╚╗╔"}, {Double, Light, "┘└┐┌"}, {Heavy, Double, "╝╚╗╔"}, {Block, Double, "╬╬╬╬"}, {Double, Half, "▘▝▖▗"}} {
		for focus, want := range []rune(c.crossing) {
			v := &View{Lines: Lines{Kind: c.line, Focused: c.focused}}
			v.Resize(7, 7)
			f := &Frame{Bare: true, Focus: focus, Borders: []Border{{Rect{Y: 3, W: 7, H: 1}, false}, {Rect{X: 3, W: 1, H: 3}, true}, {Rect{X: 3, Y: 4, W: 1, H: 3}, true}}}
			for i := range 4 {
				f.Panes = append(f.Panes, &Pane{Screen: screen(3, "", "", ""), Place: Rect{X: i % 2 * 4, Y: i / 2 * 4, W: 3, H: 3}})
			}
			v.Draw(f)
			if got := v.Cells[3*7+3].Rune; got != want {
				t.Errorf("a line of kind %d at pane %d, among those of kind %d, crosses them as %c, want %c", c.focused, focus, c.line, got, want)
			}
		}
	}
}

// A band is of one thickness: whichever pane of any has the focus, it fills the cells beside that pane and the half at
// its side of those above and below it, its corners among them, and no other half of any; and each line that meets it
// goes on from it, in the cell's other half where that is in its way. So it is of any two colors, the terminal's own
// among them, and where a window draws it, whose cells say all of that; and Whole it is all of each of those cells.
func TestABandHasNeitherGapNorStep(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 6))
	red, blue := terminal.Cell{Fg: color.RGB{R: 200}, Attrs: terminal.AttrBgDefault}, terminal.Cell{Fg: color.RGB{B: 200}, Attrs: terminal.AttrBgDefault}
	const own = 1 << 31 // the terminal's own foreground
	inkOf := func(c color.RGB, isOwn bool) int {
		if isOwn {
			return own
		}
		return int(c.R)<<16 | int(c.G)<<8 | int(c.B)
	}
	metOn, met, corners := 0, 0, 0
	for range 6000 {
		styles := [...][2]terminal.Cell{{red, blue}, {{Attrs: plain}, blue}, {red, {Attrs: plain | terminal.AttrBold}}, {{Attrs: plain}, {Attrs: plain}}}[rng.IntN(4)]
		v := &View{Line: &styles[0], Focused: &styles[1], Lines: Lines{Kind: Kind(rng.IntN(int(Half))), Focused: Band, Drawn: rng.IntN(2) == 0}}
		if v.Lines.Whole = rng.IntN(4) == 0; v.Lines.Whole {
			v.Lines.Drawn = false
		}
		v.Resize(1+rng.IntN(30), 1+rng.IntN(16))
		places, borders := carved(rng, Rect{W: v.W, H: v.H}, 3)
		if len(places) < 2 {
			continue
		}
		f := &Frame{Bare: true, Borders: borders, Focus: rng.IntN(len(places))}
		for _, place := range places {
			f.Panes = append(f.Panes, &Pane{Screen: screen(place.W, make([]string, place.H)...), Place: place})
		}
		v.Draw(f)
		q, isLine := places[f.Focus], func(x, y int) bool {
			return x >= 0 && x < v.W && y >= 0 && y < v.H && !slices.ContainsFunc(places, func(p Rect) bool { return x >= p.X && x < p.X+p.W && y >= p.Y && y < p.Y+p.H })
		}
		line, band := inkOf(styles[0].Fg, styles[0].Attrs&terminal.AttrFgDefault != 0), inkOf(styles[1].Fg, styles[1].Attrs&terminal.AttrFgDefault != 0)
		for i, c := range v.Cells {
			x, y := i%v.W, i/v.W
			near := x >= q.X-1 && x <= q.X+q.W && y >= q.Y-1 && y <= q.Y+q.H
			if !isLine(x, y) || !near {
				continue
			}
			ink, ground := inkOf(c.Fg, c.Attrs&terminal.AttrFgDefault != 0), inkOf(c.Bg, false)
			if c.Attrs&terminal.AttrBgDefault != 0 {
				ground = 0 // that of the panes
			}
			if c.Attrs&terminal.AttrReverse != 0 {
				ink, ground = ground, ink
			}
			halves, want := [2]int{ground, ground}, [2]int{band, band}
			way, goes, drawn := DrawnBand(c.Rune)
			switch {
			case drawn:
				halves[way] = ink
			case c.Rune == '▀':
				halves[0] = ink
			case c.Rune == '▄':
				halves[1] = ink
			case c.Rune != ' ':
				t.Fatalf("%+v: a band's cell is %+v", v.Lines, c)
			}
			if (y < q.Y || y >= q.Y+q.H) && !v.Lines.Whole {
				far, on := 1, y+1 // the half that is not the band's
				if y < q.Y {
					far, on = 0, y-1
				}
				isOther := func(x, y int) bool {
					return isLine(x, y) && (x < q.X-1 || x > q.X+q.W || y < q.Y-1 || y > q.Y+q.H)
				}
				is := Kinds
				if want[far] = 0; isOther(x, on) {
					if metOn++; v.Lines.Drawn && v.Lines.Kind != Block {
						met, is = met+1, v.Lines.Kind
					} else {
						want[far] = line
					}
				}
				if x < q.X || x >= q.X+q.W {
					if corners++; !drawn && ground != band {
						t.Fatalf("%+v: the corner %d,%d is %+v, whose ground is not the band", v.Lines, x, y, c)
					}
				}
				if blank := c.Rune == ' ' && line == band; drawn != v.Lines.Drawn && !blank || drawn && goes != is { // two of one color
					t.Fatalf("%+v, pane %d of %v: from the cell %d,%d, %+v, a line goes on of kind %d, want %d", v.Lines, f.Focus, places, x, y, c, goes, is)
				}
			}
			if halves != want {
				t.Fatalf("%+v, pane %d of %v: the cell %d,%d, %+v, is %x and %x, want %x and %x", v.Lines, f.Focus, places, x, y, c, halves[0], halves[1], want[0], want[1])
			}
		}
	}
	if metOn < 1000 || met < 500 || corners < 1000 {
		t.Errorf("%d lines went on from a band, %d where a window draws it, and it had %d corners: too few to tell", metOn, met, corners)
	}
}

// A mark points its way on a line of each kind: a tee by a stem of that kind, and a wedge that no window
// draws by a light one, but for a block and a half, which have one cut out; an arrow by the settings'
// characters, or a small one of its own
func TestAMarkIsOfItsLine(t *testing.T) {
	for _, c := range []struct {
		lines Lines
		want  [Kinds]string // up, down, left and right
	}{
		{Lines{Mark: Tee}, [Kinds]string{"┴┬┤├", "┻┳┫┣", "╩╦╣╠", "╹╻╸╺", "▘▖▘▝", "▘▖╸╺"}},
		{Lines{Mark: Wedge, Arrows: [4]string{"^", "v", "<", ">"}}, [Kinds]string{"┴┬┤├", "┷┯┨┠", "╧╤╢╟", "╹╻╸╺", "▘▖▘▝", "▘▖╸╺"}},
		{Lines{Mark: Arrow, Arrows: [4]string{"^", "v", "<", ">"}}, [Kinds]string{"^v<>", "^v<>", "^v<>", "^v<>", "^v<>", "^v<>"}},
		{Lines{Mark: Arrow}, [Kinds]string{"▴▾◂▸", "╾▴╼╾▾╼╿◂╽╿▸╽", "▴▾◂▸", "▴▾◂▸", "▴▾◂▸", "▴▾◂▸"}},
		{Lines{Mark: Wedge, Drawn: true}, [Kinds]string{"\U000f0000\U000f0001\U000f0002\U000f0003", "\U000f0004\U000f0005\U000f0006\U000f0007", "\U000f0008\U000f0009\U000f000a\U000f000b",
			"\U000f000c\U000f000d\U000f000e\U000f000f", "\U000f0010\U000f0011\U000f0012\U000f0013", "\U000f0014\U000f0015\U000f0016\U000f0017"}},
	} {
		for kind, want := range c.want {
			got := ""
			for way := range Way(4) {
				text, cut := c.lines.text(Kind(kind), way)
				if got += text; cut != ((Kind(kind) == Block || Kind(kind) == Band && way >= PointsLeft) && !c.lines.Drawn) {
					t.Errorf("%+v on a line of kind %d: cut out is %v", c.lines, kind, cut)
				}
			}
			if got != want {
				t.Errorf("%+v on a line of kind %d is %q, want %q", c.lines, kind, got, want)
			}
		}
	}
}
