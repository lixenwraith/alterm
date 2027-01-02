package main

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// A run says of each package how it ended, of a test that failed what it said and of one that passed nothing, and at last how
// many were skipped for which reason; one for a reason that may not be fails it, by its name. A seed that a fuzz target passes
// over is no test.
func TestARunSaysWhatWasSkippedAndWhy(t *testing.T) {
	event := func(action, pkg, test, output, kind string) string {
		return fmt.Sprintf(`{"Action":%q,"Package":%q,"Test":%q,"Output":%q,"OutputType":%q}`+"\n", action, pkg, test, output, kind)
	}
	skipped := func(test, says string) string {
		return event("output", "a", test, "=== RUN   "+test+"\n", "frame") + event("output", "a", test, says, "") +
			event("output", "a", test, "--- SKIP: "+test+" (0.00s)\n", "frame") + event("skip", "a", test, "", "")
	}
	passes := event("output", "a", "TestA", "    a_test.go:1: a word\n", "") + event("pass", "a", "TestA", "", "") + skipped("TestB", "    a_test.go:2: no zsh\n") +
		skipped("TestC/one", "    a_test.go:3: words before\n") + skipped("TestC/two", "    a_test.go:2: no zsh\n") + skipped("TestD", "") + skipped("FuzzE/seed#0", "    a_test.go:4: \n") +
		event("output", "a", "", "PASS\n", "frame") + event("output", "a", "", "ok  \ta\t0.1s\n", "") + event("pass", "a", "", "", "") +
		event("output", "none", "", "?   \tnone\t[no test files]\n", "") + event("skip", "none", "", "", "")
	fails := `{"ImportPath":"c","Action":"build-output","Output":"c.go:1:1: wrong\n"}` + "\n" + event("output", "b", "TestF", "=== RUN   TestF\n", "frame") +
		event("output", "b", "TestF", "    b_test.go:1: it is wrong\n", "error") +
		event("output", "b", "TestF", "--- FAIL: TestF (0.00s)\n", "frame") + event("fail", "b", "TestF", "", "") + event("output", "b", "", "FAIL\n", "frame") +
		event("output", "b", "", "FAIL\tb\t0.1s\n", "frame") + event("fail", "b", "", "", "")
	const all = "ok  \ta\t0.1s\n4 skipped:\n    2  no zsh\n    1  words before\n    1  no reason given\n"
	for _, c := range []struct {
		events, may, want string
		ok                bool
	}{
		{passes, "", all, true},
		{passes, "zsh|words|no reason", all, true},
		{passes, "zsh|words", all + "FAIL: skipped, and not to be:\n  a.TestD: no reason given\n", false},
		{fails, "", "c.go:1:1: wrong\n    b_test.go:1: it is wrong\n--- FAIL: TestF (0.00s)\nFAIL\tb\t0.1s\n", true}, // go test says itself that it failed
		{"go: no such tool\n", "", "no event of go test's: invalid character 'g' looking for beginning of value\ngo: no such tool\n", false},
	} {
		var says strings.Builder
		if ok := told(strings.NewReader(c.events), &says, regexp.MustCompile(c.may)); ok != c.ok || says.String() != c.want {
			t.Errorf("with %q it is %v, want %v, and says\n%s\nwant\n%s", c.may, ok, c.ok, says.String(), c.want)
		}
	}
}
