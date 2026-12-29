//go:build linux || freebsd

package server

import (
	"slices"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/wire"
)

// asking is a program's question for a selection that waits for a client's answer: its number and
// the selection, as core has them, the process group that was in the terminal's foreground, and
// whether the client was sent it
type asking struct {
	N     uint32
	Sel   uint8
	Group int
	Sent  bool
}

// asksHeld is how many questions a core holds
const asksHeld = 8

// asksFor hands the questions that the program asked since the last on to the client that typed last,
// where it says that it answers any, and else has them answered at once by nothing. The core counts
// none where the settings let no program ask. Under the lock.
func (ss *session) asksFor(st core.State) {
	n := st.Asks - ss.asks
	ss.asks = st.Asks
	v := ss.typist.Load()
	hands := v != nil && !v.gone && v.c.answers.Load()
	for i := int(min(n, asksHeld)) - 1; i >= 0; i-- {
		a := asking{N: st.Asks - uint32(i), Sel: st.Asked >> i & 1, Group: ss.prog.Group()}
		if hands {
			v.asked = append(v.asked, a)
		} else {
			ss.core.Answer(a.N, nil)
		}
	}
	if hands {
		v.asked = v.asked[max(len(v.asked)-asksHeld, 0):]
		v.c.wake()
	}
}

// answer gives the program what v's client says it was asked for
func (ss *session) answer(v *view, m *wire.Answer) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if i := slices.IndexFunc(v.asked, func(a asking) bool { return a.N == m.N }); i >= 0 {
		a := v.asked[i]
		v.asked = slices.Delete(v.asked, i, i+1)
		ss.reply(a, []byte(m.Data))
	}
}

// reply answers a by p, unless another program reads the terminal by now, which would take it as
// typed; under the lock
func (ss *session) reply(a asking, p []byte) {
	if ss.ended || ss.prog.Group() != a.Group {
		return
	}
	ss.core.Answer(a.N, p)
	ss.queue(ss.core.Replies(nil))
}

// own has the core answer a program that asks for a color by those that c, the client that typed
// last, says it draws in, or the settings' where it says nothing or there is none. Under the lock.
func (ss *session) own(c *conn) {
	ss.colors = c.drawn()
	ss.owns()
}

// drawn is the colors that the client told it draws in, nil where it told none or there is none
func (c *conn) drawn() *wire.Colors {
	if c == nil {
		return nil
	}
	return c.colors.Load()
}

// owns tells the core of the terminal the session is shown in, and the program that its colors
// changed where it asked to be told
func (ss *session) owns() {
	colors := ss.srv.colors
	if ss.colors != nil {
		colors = ss.colors.Colors
	}
	if ss.core.Own(colors, ss.srv.may); ss.prog != nil { // else a core just made, told for the first time
		if says := ss.core.Replies(nil); len(says) > 0 {
			ss.queue(says)
		}
	}
}
