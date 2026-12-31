package pty

import (
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// A leader of another form of start refuses in words that name the command to give, and
// starts nothing: neither the file of a newer server nor an older one runs a program
func TestALeaderOfAnotherFormRefuses(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	cmd := exec.Command(self, "/bin/sh", "sh", "-c", "echo started")
	cmd.Env, cmd.ExtraFiles = append(os.Environ(), leaderEnv+"=1"), []*os.File{w}
	out, _ := cmd.CombinedOutput()
	w.Close()
	if said, _ := io.ReadAll(r); !strings.Contains(string(said), "`alterm update server`") || len(out) > 0 {
		t.Errorf("it reports %q, and its program writes %q", said, out)
	}
}

// A server whose file is no alterm any longer, and so says nothing of a program started,
// starts no session, in words that name the command to give
func TestAFileThatIsNoLeaderStartsNoSession(t *testing.T) {
	defer func(was string) { self = was }(self)
	self = "/usr/bin/true"
	if _, err := Start([]string{"sh"}, "/", 80, 24); err == nil || !strings.Contains(err.Error(), "`alterm update server`") {
		t.Errorf("a session under %s: %v", self, err)
	}
}
