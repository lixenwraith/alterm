// Command tested runs a go test command and says what that says, and behind it what was skipped and why: a run that lacks a
// shell or a window to drive passes too. With -skips it fails where a test was skipped for a reason that is none of those.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
)

func main() {
	may := flag.String("skips", "", "an `expression` of the reasons for which a test may be skipped; with none, any")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "usage: tested [-skips expression] go test [flags] [packages]")
		flag.PrintDefaults()
	}
	flag.Parse()
	args := flag.Args()
	if len(args) < 2 || args[1] != "test" {
		flag.Usage()
		os.Exit(2)
	}
	reasons, err := regexp.Compile(*may)
	if err != nil {
		fmt.Fprintln(os.Stderr, "tested:", err)
		os.Exit(2)
	}
	cmd := exec.Command(args[0], slices.Insert(args[1:], 1, "-json")...)
	cmd.Stderr = os.Stderr
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "tested:", err)
		os.Exit(1)
	}
	ok := told(out, os.Stdout, reasons)
	if err := cmd.Wait(); err != nil || !ok {
		os.Exit(1)
	}
}

// event is what go test -json tells of a test, of a package where that has no name, or of a build
type event struct{ Action, Package, Test, Output, OutputType string }

// because is what a test says as it is skipped, behind its file and its line
var because = regexp.MustCompile(`^\s+[\w.]+\.go:\d+: (.+)\n`)

// told writes to w what the events of r come to, each package as it ends and what its failed tests said, and then what was
// skipped; and reports whether that was for reasons that may be alone
func told(r io.Reader, w io.Writer, may *regexp.Regexp) (ok bool) {
	said, skips, wrong := map[[2]string][]string{}, map[string]int{}, []string(nil)
	for from := json.NewDecoder(r); ; {
		var e event
		if err := from.Decode(&e); err == io.EOF {
			break
		} else if err != nil {
			rest, _ := io.ReadAll(io.MultiReader(from.Buffered(), r))
			fmt.Fprintf(w, "no event of go test's: %v\n%s", err, rest)
			return false
		}
		of := [2]string{e.Package, e.Test}
		switch {
		case e.Action == "build-output":
			io.WriteString(w, e.Output)
		case e.Action == "output" && e.Test == "" && (e.Output == "PASS\n" || e.Output == "FAIL\n" || strings.HasSuffix(e.Output, "[no test files]\n")):
		case e.Action == "output" && (e.Test == "" || e.OutputType != "frame" || strings.HasPrefix(e.Output, "--- FAIL")):
			said[of] = append(said[of], e.Output)
		case e.Action == "fail", e.Action == "pass" && e.Test == "":
			io.WriteString(w, strings.Join(said[of], ""))
			delete(said, of)
		case e.Action == "skip" && e.Test != "" && !strings.HasPrefix(e.Test, "Fuzz"): // whose target passes a seed over
			why := "no reason given"
			for _, line := range said[of] {
				if m := because.FindStringSubmatch(line); m != nil {
					why = m[1]
				}
			}
			if skips[why]++; !may.MatchString(why) {
				wrong = append(wrong, fmt.Sprintf("%s.%s: %s", e.Package, e.Test, why))
			}
			delete(said, of)
		case e.Action == "pass":
			delete(said, of)
		}
	}
	if len(skips) == 0 {
		return true
	}
	n, reasons := 0, []string(nil)
	for why, times := range skips {
		n, reasons = n+times, append(reasons, fmt.Sprintf("%5d  %s", times, why))
	}
	slices.Sort(reasons)
	slices.Reverse(reasons)
	fmt.Fprintf(w, "%d skipped:\n%s\n", n, strings.Join(reasons, "\n"))
	if len(wrong) > 0 {
		fmt.Fprintf(w, "FAIL: skipped, and not to be:\n  %s\n", strings.Join(wrong, "\n  "))
	}
	return len(wrong) == 0
}
