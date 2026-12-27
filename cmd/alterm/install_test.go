package main

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Each command and each flag is in the manual and in the completions of every shell
func TestWhatIsInstalledNamesEveryCommand(t *testing.T) {
	out, _ := exec.Command(os.Args[0], "-h").CombinedOutput()
	var named []string
	for _, f := range regexp.MustCompile(`(?m)^  -(\w+)(?:\s|$)`).FindAllStringSubmatch(string(out), -1) {
		named = append(named, f[1])
	}
	if len(named) < 4 {
		t.Fatalf("-h names the flags %q", named)
	}
	for _, v := range verbs[1:] {
		named = append(named, v.name)
	}
	for _, file := range []string{"alterm.1", "alterm.bash", "_alterm", "alterm.fish"} {
		text, err := os.ReadFile("../../package/" + file)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range named {
			if !regexp.MustCompile(`\b` + name + `\b`).Match(text) {
				t.Errorf("%s does not name %s", file, name)
			}
		}
	}
}

// An install, by GNU make and by the BSDs', puts its files under PREFIX for the machine or for a
// user, who has a settings file made too, and an uninstall leaves nothing of it but that file
func TestAnInstallIsTakenAwayWhole(t *testing.T) {
	self, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	built := t.TempDir()
	for name, data := range map[string][]byte{"alterm": self, "LICENSE.font": nil} {
		if err := os.WriteFile(filepath.Join(built, name), data, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := []string{"-rw-r--r-- share/applications/alterm.desktop", "-rw-r--r-- share/bash-completion/completions/alterm", "-rw-r--r-- share/fish/vendor_completions.d/alterm.fish",
		"-rw-r--r-- share/icons/hicolor/scalable/apps/alterm.svg", "-rw-r--r-- share/licenses/alterm/LICENSE", "-rw-r--r-- share/licenses/alterm/LICENSE.font", "-rw-r--r-- share/man/man1/alterm.1",
		"-rw-r--r-- share/zsh/site-functions/_alterm", "-rwxr-xr-x bin/alterm"}
	for _, by := range []string{"make", "bmake", "gmake"} {
		if _, err := exec.LookPath(by); err != nil {
			continue
		}
		for _, user := range []bool{false, true} {
			home := t.TempDir()
			under, args := filepath.Join(home, "usr"), []string{"BIN_DIR=" + built, "DESTDIR=" + home, "PREFIX=/usr"}
			if user {
				under, args = filepath.Join(home, ".local"), []string{"BIN_DIR=" + built, "FOR_USER=yes"}
			}
			run := func(target string) string {
				cmd := exec.Command(by, append([]string{"-C", "../..", target}, args...)...)
				cmd.Env = append(slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, "MAKE") }), "HOME="+home, "XDG_CONFIG_HOME="+home+"/settings")
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("%s %s: %v\n%s", by, target, err, out)
				}
				return string(out)
			}
			said := run("install")
			if there := within(t, under); !slices.Equal(there, files) {
				t.Errorf("%s, for a user %v: it put\n%s", by, user, strings.Join(there, "\n"))
			}
			prefix := map[bool]string{false: "/usr", true: under}[user]
			if entry, _ := os.ReadFile(filepath.Join(under, "share/applications/alterm.desktop")); !strings.Contains(string(entry), "\nExec="+prefix+"/bin/alterm -window\n") || !strings.Contains(string(entry), "\nStartupWMClass=alterm\n") {
				t.Errorf("%s, for a user %v: the entry is\n%s", by, user, entry)
			}
			settings := filepath.Join(home, "settings/alterm/alterm.toml")
			if _, err := os.Stat(settings); (err == nil) != user || user != strings.Contains(said, settings+": made") {
				t.Errorf("%s, for a user %v: the settings file: %v\n%s", by, user, err, said)
			}
			run("uninstall")
			if _, err := os.Stat(under); user != (err == nil) || len(within(t, under)) > 0 {
				t.Errorf("%s, for a user %v: an uninstall leaves %v, %v", by, user, within(t, under), err)
			}
			if _, err := os.Stat(settings); (err == nil) != user {
				t.Errorf("%s, for a user %v: the settings file after it: %v", by, user, err)
			}
		}
	}
}

// within is what is under dir, each file by its mode and its path, and a directory of none by its path
func within(t *testing.T, dir string) (all []string) {
	t.Helper()
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == dir {
			return nil
		}
		at, _ := filepath.Rel(dir, path)
		if !d.IsDir() {
			info, err := d.Info()
			if err != nil {
				t.Fatal(err)
			}
			all = append(all, fmt.Sprint(info.Mode(), " ", at))
		} else if in, _ := os.ReadDir(path); len(in) == 0 {
			all = append(all, at)
		}
		return nil
	})
	slices.Sort(all)
	return all
}
