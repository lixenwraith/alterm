package vt

import (
	"testing"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/coretest"
)

func newCore(cols, rows, history int) core.Core { return New(cols, rows, history) }

// The core passes the conformance suite's first tier
func TestTheCoreConforms(t *testing.T) { coretest.Run(t, coretest.Tier0, newCore) }

// Whatever bytes arrive, however they are cut, the core holds to what the
// suite checks of any input
func FuzzAnyBytesLeaveASoundScreen(f *testing.F) {
	for _, s := range []string{"ab\r\ncd", "\x1b[2;3r\x1b[3;1H\n\n\n", "\x1b[?1049h\x1b[31mx\x1b[?1049l", "\x1b[6n\x1b[c\x1b[?u",
		"a\x1b[999b", "\xe2\x82", "\x1b]0;t\x1b\\\x1b_x\x1b\\", "\x1b[38:2::1:2:3;4:3m\x1b[K"} {
		f.Add([]byte(s), len(s)/2)
	}
	f.Fuzz(func(t *testing.T, in []byte, cut int) { coretest.Check(t, newCore, in, cut) })
}
