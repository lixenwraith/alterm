package core

import (
	"fmt"
	"runtime/debug"
	"strings"
	"time"
)

// Version is that of this alterm, the one that its commit's subject begins with: each change makes the next
const Version = "v0.60.1"

// Build is Version and, behind a +, what Go tells of the commit it is built from: its time, the first of its hash and, where
// files changed since, dirty, a point between each. A build that Go knows no commit of has Version alone.
var Build = built(debug.ReadBuildInfo())

func built(bi *debug.BuildInfo, ok bool) string {
	if !ok || bi.Main.Path != "github.com/lixenwraith/alterm" {
		return Version
	}
	of := map[string]string{}
	for _, s := range bi.Settings {
		of[s.Key] = s.Value
	}
	at, err := time.Parse(time.RFC3339, of["vcs.time"])
	hash := of["vcs.revision"]
	if err != nil || len(hash) < 12 {
		return Version
	}
	name := Version + "+" + at.UTC().Format(stamp) + "." + hash[:12]
	if of["vcs.modified"] == "true" {
		name += ".dirty"
	}
	return name
}

const stamp = "20060102150405"

// Spoken is a Build as a user reads it: the version, and the commit and its day where it names those. One of before v0.55.0
// has them as Go names a commit without a tag.
func Spoken(build string) string {
	version, commit, _ := strings.Cut(build, "+")
	if old, ok := strings.CutPrefix(version, "v0.0.0-"); ok {
		version, commit = "before v0.55.0", strings.Replace(old, "-", ".", 1)+"."+commit
	}
	parts := strings.Split(commit, ".")
	at, err := time.Parse(stamp, parts[0])
	if version == "" {
		return "of no version"
	} else if err != nil || len(parts) < 2 || len(parts[1]) < 7 {
		return version
	}
	changed := ""
	if parts[len(parts)-1] == "dirty" {
		changed = " with changes"
	}
	return fmt.Sprintf("%s (%s%s, %s)", version, parts[1][:7], changed, at.Format(time.DateOnly))
}
