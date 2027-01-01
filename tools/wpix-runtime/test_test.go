//go:build !editor && !js

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/weakpixel/engine/support/testreport"
)

const mixedTests = `package tests

func TestGood(t) { t.Log("fine"); t.Step(3) }

func TestBad(t) {
	t.Log("hello")
	check(t)
}

func check(t) { t.Equal(1, 2) }

func TestLater(t) { t.Skip("not yet") }

func TestSubs(t) { t.Run("one", func(t) { t.Error("no") }) }
`

// TestRunTests checks the report and the exit code of --test.
func TestRunTests(t *testing.T) {
	tests := []struct {
		name  string
		file  string // the text of tests/a_test.gs, "" for none
		flags testFlags
		code  int
		want  string
	}{
		{"mixed", mixedTests, testFlags{}, 1, `FAIL  tests  4 tests  0.00s
  TestBad
    tests/a_test.gs:10:24: got 1, want 2
      called from tests/a_test.gs:7:7
    output:
      hello
  TestLater skip: not yet
  TestSubs/one
    tests/a_test.gs:14:50: no
2 failed, 1 passed, 1 skipped
`},
		{"verbose", mixedTests, testFlags{run: "Good", verbose: true}, 0, "ok    tests  1 test  0.00s\n  TestGood pass\n    output:\n      fine\n1 passed\n"},
		{"skipped", mixedTests, testFlags{run: "Later"}, 0, "ok    tests  1 test  0.00s\n  TestLater skip: not yet\n1 skipped\n"},
		{"no match", mixedTests, testFlags{run: "Nope"}, 1, "no test matches --run \"Nope\"\n"},
		{"no tests", "", testFlags{}, 1, "no tests: write func TestName(t) in a file *_test.gs, in assets/tests/ or next to the library it tests\n"},
		{"does not compile", "package tests\n\nfunc TestA(t) { nope() }\n", testFlags{}, 1, "FAIL  tests  no test ran  0.00s\n    tests/a_test.gs:3:17: undefined: nope\n1 failed\n"},
		{"bad expression", mixedTests, testFlags{run: "("}, 2, ""},
	}
	seconds := regexp.MustCompile(`\d+\.\d\ds`)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := testLayout(t, tt.file)
			var out, errOut bytes.Buffer
			code := runTests(l, tt.flags, &out, &errOut)
			if got := seconds.ReplaceAllString(out.String(), "0.00s"); code != tt.code || got != tt.want {
				t.Errorf("exit code %d, want %d; output:\n%s\nwant:\n%s\nerrors: %s", code, tt.code, got, tt.want, errOut.String())
			}
		})
	}
}

// testLayout is the test game with text as tests/a_test.gs.
func testLayout(t *testing.T, text string) layout {
	t.Helper()
	dir := copyGame(t)
	if text != "" {
		path := filepath.Join(dir, "assets", "tests", "a_test.gs")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	l, err := findLayout(dir)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestRunTestsJSON(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := runTests(testLayout(t, mixedTests), testFlags{json: true}, &out, &errOut); code != 1 {
		t.Errorf("exit code %d\n%s", code, errOut.String())
	}
	var kinds []string
	var end testreport.Event
	if err := testreport.Read(&out, func(e testreport.Event) {
		kinds = append(kinds, string(e.Kind))
		end = e
	}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(kinds, " "); got != "start pass start fail start skip start fail fail end" {
		t.Errorf("events: %s", got)
	}
	if end.Passed != 1 || end.Failed != 2 || end.Skipped != 1 {
		t.Errorf("end = %+v", end)
	}

	// A game that does not load ends the report too.
	l := testLayout(t, mixedTests)
	if err := os.WriteFile(l.GameFile, []byte("package main\n\nfunc main() { nope() }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	code := runTests(l, testFlags{json: true}, &out, &errOut)
	if err := testreport.Read(&out, func(e testreport.Event) { end = e }); err != nil || code != 1 || !strings.Contains(end.Message, "game.gs:3:") {
		t.Errorf("exit code %d, end %+v, error %v", code, end, err)
	}
}

func TestTestFlags(t *testing.T) {
	for _, args := range [][]string{{"--test", "--world", "a.world.json"}, {"--run", "x"}, {"-v"}, {"--json"}} {
		if code := run(args); code != 2 {
			t.Errorf("%v: exit code %d, want 2", args, code)
		}
	}
}
