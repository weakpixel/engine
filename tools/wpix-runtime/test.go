//go:build !editor && !js

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/weakpixel/engine/game/scriptgame"
	"github.com/weakpixel/engine/game/scriptgame/scripttest"
	"github.com/weakpixel/engine/support/testreport"
)

// testFlags are the flags of --test.
type testFlags struct {
	test    bool
	run     string
	verbose bool
	json    bool
	shots   string // the folder for the pictures of t.Shot, "" for none
}

// check returns an error for flags that do not go together.
func (f testFlags) check(start scriptgame.Start) error {
	if f.test && start != (scriptgame.Start{}) {
		return errors.New("--world, --room and --spawn do not work with --test: a test opens a room with t.StartWorld")
	}
	if !f.test && (f.run != "" || f.verbose || f.json) {
		return errors.New("--run, -v and --json need --test")
	}
	return nil
}

// runTests runs the tests of the game in l and reports them to out. It
// returns the exit code: 0 when all tests passed, 1 when one failed, when the
// game does not load and when there is no test to run, 2 for a bad --run.
func runTests(l layout, f testFlags, out, errOut io.Writer) int {
	o := scripttest.Options{Assets: l.assetFS(), Shots: f.shots}
	if f.run != "" {
		re, err := regexp.Compile(f.run)
		if err != nil {
			fmt.Fprintf(errOut, "--run: %v\n", err)
			return 2
		}
		o.Run = re
	}
	var rep reporter = &textReport{out: out, verbose: f.verbose}
	if f.json {
		rep = &jsonReport{enc: json.NewEncoder(out)}
	}
	total := testreport.Event{Kind: testreport.End}
	o.Started = func(r scripttest.Result) {
		rep.event(testreport.Event{Kind: testreport.Start, Package: r.Package, Test: r.Test, Key: r.Key, Line: r.Line})
	}
	o.Finished = func(r scripttest.Result) {
		count(&total, r)
		rep.event(eventOf(r))
	}
	begin := time.Now()
	// finish reports the end of the run and returns the exit code.
	finish := func(err error) int {
		total.Seconds = time.Since(begin).Seconds()
		switch {
		case err != nil:
			total.Message = err.Error()
		case total.Passed+total.Failed+total.Skipped > 0:
		case f.run != "":
			total.Message = fmt.Sprintf("no test matches --run %q", f.run)
		default:
			total.Message = "no tests: write func TestName(t) in a file *_test.gs, in assets/tests/ or next to the library it tests"
		}
		rep.event(total)
		if total.Failed > 0 || total.Message != "" {
			return 1
		}
		return 0
	}
	src, _, err := l.readGame()
	if err != nil {
		return finish(err)
	}
	o.Source = src
	r, err := scripttest.New(o)
	if err != nil {
		return finish(err)
	}
	if f.shots != "" {
		return runHidden(r.Next, finish)
	}
	for r.Next() {
	}
	return finish(nil)
}

// count adds r to the totals. Subtests count with their test.
func count(total *testreport.Event, r scripttest.Result) {
	switch {
	case isSubtest(r.Test):
	case r.Status == scripttest.Failed:
		total.Failed++
	case r.Status == scripttest.Skipped:
		total.Skipped++
	default:
		total.Passed++
	}
}

func isSubtest(name string) bool { return strings.Contains(name, "/") }

// eventOf returns r as the event that ends the test.
func eventOf(r scripttest.Result) testreport.Event {
	e := testreport.Event{
		Kind: testreport.Kind(r.Status), Package: r.Package, Test: r.Test, Key: r.Key, Line: r.Line,
		Message: r.SkipReason, Log: r.Log, Seconds: r.Elapsed.Seconds(), Shots: r.Shots,
	}
	for _, p := range r.Problems {
		q := testreport.Problem{Key: p.Key, Line: p.Line, Col: p.Col, Message: p.Message}
		for _, c := range p.Callers {
			q.Callers = append(q.Callers, fmt.Sprintf("%s:%d:%d", c.Key, c.Line, c.Col))
		}
		e.Problems = append(e.Problems, q)
	}
	return e
}

// reporter shows the events of a run.
type reporter interface{ event(testreport.Event) }

// jsonReport writes each event as a line of JSON.
type jsonReport struct{ enc *json.Encoder }

func (r *jsonReport) event(e testreport.Event) { r.enc.Encode(e) }

// textReport writes a line per package, with what failed below it.
type textReport struct {
	out     io.Writer
	verbose bool // also the tests that passed, and what they printed
	// events are the results of the package that runs.
	events []testreport.Event
}

func (r *textReport) event(e testreport.Event) {
	if len(r.events) > 0 && (e.Kind == testreport.End || e.Package != r.events[0].Package) {
		r.writePackage()
	}
	switch e.Kind {
	case testreport.Start:
	case testreport.End:
		r.writeTotal(e)
	default:
		r.events = append(r.events, e)
	}
}

func (r *textReport) writePackage() {
	word, n, seconds := "ok", 0, 0.0
	for _, e := range r.events {
		if e.Kind == testreport.Fail {
			word = "FAIL"
		}
		if e.Test != "" && !isSubtest(e.Test) {
			n++
		}
		if !isSubtest(e.Test) {
			seconds += e.Seconds
		}
	}
	tests := plural(n, "test")
	if n == 0 {
		tests = "no test ran"
	}
	fmt.Fprintf(r.out, "%-4s  %s  %s  %.2fs\n", word, r.events[0].Package, tests, seconds)
	for _, e := range r.events {
		r.writeTest(e)
	}
	for _, e := range r.events {
		for _, file := range e.Shots {
			fmt.Fprintln(r.out, file)
		}
	}
	r.events = nil
}

// writeTest writes what there is to say about a test: why it failed or was
// skipped, and for a failed test what it printed.
func (r *textReport) writeTest(e testreport.Event) {
	show := r.verbose || len(e.Problems) > 0 || e.Kind == testreport.Skip || e.Kind == testreport.Fail && e.Log != ""
	if !show {
		return
	}
	if e.Test != "" {
		line := "  " + e.Test
		if r.verbose || e.Kind == testreport.Skip {
			line += " " + string(e.Kind)
		}
		if e.Message != "" {
			line += ": " + e.Message
		}
		fmt.Fprintln(r.out, line)
	}
	for _, p := range e.Problems {
		writeIndented(r.out, "    ", p.String())
		for _, c := range p.Callers {
			fmt.Fprintf(r.out, "      called from %s\n", c)
		}
	}
	if e.Log != "" && (r.verbose || e.Kind == testreport.Fail) {
		fmt.Fprintln(r.out, "    output:")
		writeIndented(r.out, "      ", strings.TrimRight(e.Log, "\n"))
	}
}

func writeIndented(w io.Writer, indent, text string) {
	fmt.Fprintln(w, indent+strings.ReplaceAll(text, "\n", "\n"+indent))
}

func (r *textReport) writeTotal(e testreport.Event) {
	if e.Message != "" {
		fmt.Fprintln(r.out, e.Message)
		return
	}
	var parts []string
	for _, p := range []struct {
		n    int
		word string
	}{{e.Failed, "failed"}, {e.Passed, "passed"}, {e.Skipped, "skipped"}} {
		if p.n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", p.n, p.word))
		}
	}
	fmt.Fprintln(r.out, strings.Join(parts, ", "))
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}
