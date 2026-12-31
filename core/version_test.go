package core

import (
	"os/exec"
	"regexp"
	"runtime/debug"
	"testing"
)

// A build is named by its version and the commit that Go knows, whose name another reads
func TestABuildIsNamedByItsVersionAndItsCommit(t *testing.T) {
	of := func(settings ...string) string {
		bi := &debug.BuildInfo{Main: debug.Module{Path: "github.com/lixenwraith/alterm"}}
		for i := 0; i < len(settings); i += 2 {
			bi.Settings = append(bi.Settings, debug.BuildSetting{Key: settings[i], Value: settings[i+1]})
		}
		return built(bi, true)
	}
	const at, hash = "2027-01-02T04:04:05+01:00", "abcdefabcdef0123456789"
	for got, want := range map[string][2]string{
		of("vcs.time", at, "vcs.revision", hash, "vcs.modified", "false"): {Version + "+20270102030405.abcdefabcdef", Version + " (abcdefa, 2027-01-02)"},
		of("vcs.time", at, "vcs.revision", hash, "vcs.modified", "true"):  {Version + "+20270102030405.abcdefabcdef.dirty", Version + " (abcdefa with changes, 2027-01-02)"},
		of(): {Version, Version},
	} {
		if got != want[0] || Spoken(got) != want[1] || len(got) > 64 {
			t.Errorf("a build is %q, %q; want %q", got, Spoken(got), want)
		}
	}
	for build, want := range map[string]string{"": "of no version", "v0.0.0-20261231054105-fd7b45465b7f": "before v0.55.0 (fd7b454, 2026-12-31)",
		"v0.0.0-20261231054105-fd7b45465b7f+dirty": "before v0.55.0 (fd7b454 with changes, 2026-12-31)", "v0.41.0": "v0.41.0", "v0.41.0+x": "v0.41.0"} {
		if got := Spoken(build); got != want {
			t.Errorf("%q is spoken as %q, want %q", build, got, want)
		}
	}
}

// Version is no older than what the last commit's subject says it makes, and that itself once the change is committed
func TestTheVersionIsTheCommits(t *testing.T) {
	subject, err := exec.Command("git", "log", "-1", "--format=%s", "--", "..").Output()
	m := regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+) `).FindSubmatch(subject)
	if err != nil || m == nil {
		t.Skip("no commit here names a version")
	}
	is := regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)$`).FindStringSubmatch(Version)
	if is == nil {
		t.Fatalf("%q is no version", Version)
	}
	changed, _ := exec.Command("git", "status", "--porcelain", "--", "..").Output()
	for i := 1; i < 4; i++ {
		if a, b := len(is[i]), len(m[i]); a > b || a == b && is[i] > string(m[i]) {
			if len(changed) == 0 {
				t.Errorf("the commit %q makes another version than %s", subject, Version)
			}
			return
		} else if is[i] != string(m[i]) {
			t.Fatalf("version %s is older than what the last commit makes: %q", Version, subject)
		}
	}
}
