package config

import (
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

// zones are places whose clocks go otherwise: by an hour twice a year in either half of the
// world, by half of one, by none, and by quarters of an hour from UTC
var zones = []string{"UTC", "America/New_York", "Australia/Lord_Howe", "Europe/London", "Asia/Kathmandu", "America/Sao_Paulo"}

// within runs what a clock of the machine's own does in a zone
func inZone(t *testing.T, name string, does func()) {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Skip(err)
	}
	defer func(was *time.Location) { time.Local = was }(time.Local)
	time.Local = loc
	does()
}

// Each letter writes the time as the system's date does, in any zone and in UTC
func TestAClocksLettersAreStrftimes(t *testing.T) {
	at := func(unix int64) []string { return []string{"-d", fmt.Sprint("@", unix)} }
	if exec.Command("date", append(at(0), "+%s")...).Run() != nil { // on FreeBSD
		at = func(unix int64) []string { return []string{"-r", fmt.Sprint(unix)} }
	}
	var format []string
	for l := range letters {
		format = append(format, "%"+string(l))
	}
	slices.Sort(format)
	all := Clock{Format: "|" + strings.Join(format, "|") + "| %%Y"}
	if err := parseClock(all.Format); err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for i := range 60 {
		unix, name := rng.Int64N(4e9), zones[i%len(zones)]
		cmd := exec.Command("date", append(at(unix), "+"+all.Format)...)
		cmd.Env = append(os.Environ(), "TZ="+name, "LC_ALL=C")
		out, err := cmd.Output()
		if err != nil {
			t.Skipf("no date to ask: %v", err)
		}
		want := strings.TrimSuffix(string(out), "\n")
		inZone(t, name, func() {
			if got := all.At(time.Unix(unix, 5e8)); got != want {
				t.Errorf("%d in %s is written %q; date writes %q", unix, name, got, want)
			}
		})
	}
	utc := Clock{all.Format, true}
	inZone(t, "Asia/Kathmandu", func() {
		if got, want := utc.At(time.Unix(1e9, 0)), Clock.At(Clock{Format: "%F %T%z"}, time.Unix(1e9, 0)); !strings.Contains(got, "|2001-09-09|") || !strings.Contains(got, "|01:46:40|") || !strings.Contains(got, "|UTC|") || want != "2001-09-09 07:31:40+0545" {
			t.Errorf("in UTC it is written %q, and there %q", got, want)
		}
	})
}

// A clock's text is next another at the first moment it is, whatever its letters go by, over a
// zone's shifts too, and never where nothing in it changes
func TestAClockTellsWhenItsTextIsNextAnother(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	some := []string{"%Y", "%m", "%B", "%d", "%a", "%j", "%V", "%G", "%F", "%H", "%I", "%p", "%M", "%R", "%S", "%T", "%s", "%z", "%Z", "%%", "x"}
	seen := map[unit]int{}
	for i := range 3000 {
		inZone(t, zones[i%len(zones)], func() {
			c := Clock{UTC: rng.IntN(4) == 0}
			by := never
			for range 1 + rng.IntN(2) {
				f := some[rng.IntN(len(some))]
				if c.Format += f; f[0] == '%' {
					by = min(by, letters[f[1]].by)
				}
			}
			now := time.Unix(1.7e9+rng.Int64N(1e8), rng.Int64N(1e9))
			if _, ends := now.Local().ZoneBounds(); !ends.IsZero() && rng.IntN(2) == 0 { // an hour or two from a shift
				now = ends.Add(time.Duration(rng.Int64N(int64(4*time.Hour))) - 2*time.Hour)
			}
			next, text := c.Next(now), c.At(now)
			if next.IsZero() {
				if later := now.AddDate(3, 0, 0); by != never && c.At(later) != text {
					t.Fatalf("%q at %v never changes, and is %q", c.Format, now, c.At(later))
				}
				return
			}
			seen[by]++
			if !next.After(now) || c.At(next) == text || c.At(next.Add(-1)) != text {
				t.Fatalf("%q of %v is %q, just before %v %q and then %q", c.Format, now, text, next, c.At(next.Add(-1)), c.At(next))
			}
			if by == never {
				t.Fatalf("%q changes at %v", c.Format, next)
			}
			for range 50 { // and nowhere between
				if at := now.Add(time.Duration(rng.Int64N(int64(next.Sub(now))))); c.At(at) != text {
					t.Fatalf("%q of %v is %q, and at %v %q, sooner than %v", c.Format, now, text, at, c.At(at), next)
				}
			}
			for at := now.Truncate(time.Hour).Add(time.Hour); at.Before(next) && at.Sub(now) < 100*time.Hour; at = at.Add(15 * time.Minute) {
				if c.At(at) != text {
					t.Fatalf("%q of %v is %q, and at %v %q, sooner than %v", c.Format, now, text, at, c.At(at), next)
				}
			}
		})
	}
	for by := second; by < never; by++ {
		if seen[by] < 50 {
			t.Errorf("of unit %d there were %d clocks, too few to tell", by, seen[by])
		}
	}
}
