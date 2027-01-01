// Package testreport is the output of a run of a script game's tests, as
// `wpix test --json` writes it: one JSON object per line, for editors and
// other tools that start the run and show its results.
package testreport

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Kind says what an [Event] tells.
type Kind string

// The kinds of events. A test that starts ends with Pass, Fail or Skip. The
// last event of a run is End; output without it is of a run that broke off.
const (
	Start Kind = "start"
	Pass  Kind = "pass"
	Fail  Kind = "fail"
	Skip  Kind = "skip"
	End   Kind = "end"
)

// Event is one line of the output.
type Event struct {
	Kind Kind `json:"event"`
	// Package is the folder of the test file in the asset folder. Test is the
	// name of the test, "TestA/name" for a subtest; it is empty for a package
	// whose tests could not run.
	Package string `json:"package,omitempty"`
	Test    string `json:"test,omitempty"`
	// Key and Line are where the test is: an asset key, and from 1.
	Key  string `json:"key,omitempty"`
	Line int    `json:"line,omitempty"`
	// Problems say why a test failed.
	Problems []Problem `json:"problems,omitempty"`
	// Message is the reason of a Skip, or why a run ended without running
	// tests.
	Message string `json:"message,omitempty"`
	// Log is what the test and the game printed.
	Log     string  `json:"log,omitempty"`
	Seconds float64 `json:"seconds,omitempty"`
	// Shots are the picture files that t.Shot wrote, in a run with pictures.
	Shots []string `json:"shots,omitempty"`
	// Passed, Failed and Skipped count the tests, in the End event. Subtests
	// are not counted; a package whose tests could not run counts as failed.
	Passed  int `json:"passed,omitempty"`
	Failed  int `json:"failed,omitempty"`
	Skipped int `json:"skipped,omitempty"`
}

// Problem is one reason why a test failed.
type Problem struct {
	// Key, Line and Col are where it happened; Key is empty when it is not
	// known.
	Key     string `json:"key,omitempty"`
	Line    int    `json:"line,omitempty"`
	Col     int    `json:"col,omitempty"`
	Message string `json:"message"`
	// Callers are the places that led there, "file:line:col", innermost first.
	Callers []string `json:"callers,omitempty"`
}

// String returns the problem as one line, "file:line:col: message".
func (p Problem) String() string {
	switch {
	case p.Key == "":
		return p.Message
	case p.Line == 0:
		return p.Key + ": " + p.Message
	}
	return fmt.Sprintf("%s:%d:%d: %s", p.Key, p.Line, p.Col, p.Message)
}

// maxLine bounds one event: a test keeps at most 1 MB of output, which JSON
// may write longer.
const maxLine = 16 << 20

// ErrNoEnd is the error of [Read] for output that stops before the End event.
var ErrNoEnd = errors.New("the test run broke off: its output has no end")

// Read calls fn with each event of r until the End event, and returns an
// error when a line is not an event or the output has no end.
func Read(r io.Reader, fn func(Event)) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, maxLine)
	for sc.Scan() {
		if len(sc.Bytes()) == 0 {
			continue
		}
		var e Event
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			return fmt.Errorf("the test run printed a line that is not an event: %.200q", sc.Text())
		}
		fn(e)
		if e.Kind == End {
			return nil
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	return ErrNoEnd
}
