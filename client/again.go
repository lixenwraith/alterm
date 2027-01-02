package client

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/toml"
)

// Again is what a client that becomes another binary hands on to itself: the group it shows, its size, the zoom of a
// window with what the settings had for that, whether it is in full screen and whether maximized, which a binary from
// before v0.61.1 does not say, and the last copies, each quoted as Go does. It is TOML, of which a binary takes the keys
// it knows, in a file of memory: a copy may be a password.
type Again struct {
	Group      string   `toml:"group"`
	Cols       int      `toml:"cols"`
	Rows       int      `toml:"rows"`
	Cell       float64  `toml:"cell"`
	TextSize   int      `toml:"text_size"`
	Fullscreen bool     `toml:"fullscreen"`
	Maximized  *bool    `toml:"maximized"`
	Kept       []string `toml:"kept"`
}

// Becomes is why Run returns of a client that is to become the binary at Path, as Again
type Becomes struct {
	Path   string
	Window bool // it is one, and not nested
	Again  Again
}

func (b *Becomes) Error() string { return "this alterm is to become " + b.Path }

// Windowless is behind the version that `alterm -version` says of a build with no window
const Windowless = ", with no window"

// saysWait bounds how long a binary takes to say its version
const saysWait = 2 * time.Second

// version is the line that the binary at path says its version in, or why it cannot be run. Which server runs it would say
// next, and that may be one which waits for this client to end.
func version(path string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), saysWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "-version")
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		return "", err
	}
	line, _ := bufio.NewReader(out).ReadString('\n')
	cancel()
	cmd.Wait()
	return strings.TrimSuffix(line, "\n"), nil
}

// become has the client end for the binary at a path to begin as it is, where that can be run and, for a window, has one
func (c *client) become(m wire.Message) error {
	path, lacks := m.(*wire.Become).Path, ""
	if is, err := version(path); err != nil {
		lacks = " is no alterm that can be run"
	} else if c.desktop != nil && strings.HasSuffix(is, Windowless) {
		lacks = " has no window"
	}
	if lacks != "" {
		c.message, c.owed = path+lacks+"; this window goes on as it is", true
		return nil
	}
	again := Again{Cols: c.view.W, Rows: c.view.H, TextSize: c.cfg.TextSize}
	if g := c.groupOf(c.group); g != nil {
		again.Group = g.Name
	}
	if c.desktop != nil {
		again.Cell, again.Fullscreen, again.Maximized = c.desktop.Cell(), c.desktop.Fullscreen(), new(c.desktop.Maximized())
	}
	for _, text := range c.kept {
		again.Kept = append(again.Kept, strconv.Quote(text))
	}
	c.becomes, c.done = &Becomes{Path: path, Window: c.desktop != nil, Again: again}, true
	return nil
}

// ReadAgain is the Again of a file that Exec wrote, which it closes, and nil with what is wrong of any other
func ReadAgain(f *os.File) (*Again, error) {
	defer f.Close()
	b, err := io.ReadAll(io.NewSectionReader(f, 0, 1<<30))
	a := new(Again)
	if err == nil {
		err = toml.Unmarshal(b, a)
	}
	for i, quoted := range a.Kept {
		if err == nil {
			a.Kept[i], err = strconv.Unquote(quoted)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("what alterm was before: %w", err)
	}
	return a, nil
}

// again takes what the client was before it became this binary
func (c *client) again(a *Again) {
	c.kept = a.Kept
	c.forgets()
}
