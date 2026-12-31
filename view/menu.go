package view

import "github.com/lixenwraith/terminal/tui"

// Item is a line of a List that is a menu: what it does and its key, that what leads it and the key itself; with nothing
// said it parts those over it from those under it
type Item struct {
	Says  string
	Key   [2]string
	More  bool // it opens another menu
	Off   bool // it does nothing by now
	Warns bool // and says what is to be minded
}

// menu draws l's items in a frame whose corner is at the cell that it opens at, or as near as there is room
func (v *View) menu(l *List, th tui.Theme) {
	says, key := 0, 0
	for i := range l.Items {
		it := &l.Items[i]
		says, key = max(says, columns(it.Says)), max(key, columns(it.Key[0]+it.Key[1]))
	}
	in, box := v.raise(&l.Opens, max(2+says+spaced+key, columns(l.Title)+2), len(l.Items), l.Title, l.Hint)
	l.lines = l.lines[:0]
	for i := range l.Items {
		if l.Items[i].Says == "" {
			i = blank
		}
		l.lines = append(l.lines, i)
	}
	l.lay(in, box, th)
	for y := range min(in.H, len(l.Items)-l.from) {
		it, surface := &l.Items[l.from+y], on(l.from+y == l.Selected, th)
		text, lead, keyed := th.On(surface), th.Faint(th.Muted, surface), th.Ink(v.Theme.Key, surface)
		if it.Off {
			text, keyed = lead, lead
		}
		if it.Warns {
			text = th.Ink(th.Warning, surface)
			in.CellStyled(0, y, th.Glyphs.Warning, text)
		}
		if it.Says == "" {
			in.Rule(y, "", "", th)
			continue
		}
		end := in.W - columns(it.Key[0]+it.Key[1])
		v.text(in, 2, y, v.cut(it.Says, end-3), text)
		if it.More {
			in.CellStyled(in.W-1, y, th.Glyphs.Folded, keyed)
		} else if end > 4 {
			v.text(in, v.text(in, end, y, it.Key[0], lead), y, it.Key[1], keyed)
		}
	}
}
