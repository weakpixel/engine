// Package scripttest runs the tests a script game has in goscript: the
// functions TestXxx(t) in the files *_test.gs of its asset folder.
//
// A test file in the folder of a script library belongs to the library and
// sees its private names; the files directly in tests/ are a package of their
// own, for tests of the whole game. Every test gets a new game, made from
// game.gs and game.json as for a player, but without a window, a sound device
// and the wall clock: time passes only when the test runs ticks. An error of
// the game fails the test that runs, also when the test's own checks pass.
//
//	src, err := scriptgame.ReadSource(os.DirFS(dir))
//	...
//	results, err := scripttest.Run(scripttest.Options{Source: src, Assets: os.DirFS(assets)})
//
// The command wpix-runtime --test is this package with a report. A Go game
// that loads a game.gs calls it from its own go test. What the value t offers
// is in the methods of testing.T in t.go.
package scripttest

import (
	"bytes"
	"io/fs"
	"regexp"
	"time"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/scriptgame"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/script"
)

// Options says which tests of which game to run.
type Options struct {
	// Source holds the texts of game.gs and game.json. Its Start and Tests
	// are set by Run.
	Source scriptgame.Source
	// Assets is the game's asset folder.
	Assets fs.FS
	// Run, when set, selects the tests whose function name it matches.
	Run *regexp.Regexp
	// Shots is the folder where t.Shot writes its pictures, as
	// <package>/<test>/<name>.png. With "" t.Shot only checks its name, and
	// the run loads no textures. A run with pictures needs Ebiten's game loop:
	// make it with [New] and call [Runner.Next] in the loop.
	Shots string
	// Started, when set, is called before each test, with its Package, Test
	// and place. Finished is called with every result when it is there.
	Started, Finished func(Result)

	// Config, Env and Setup are for a Go game with scripts: Config changes the
	// engine's configuration before the headless settings are made, Env adds
	// the game's host functions (script.Config.Env), and Setup adds its
	// systems after those of game.gs. Each is called for every test; nil does
	// nothing.
	Config func(game.Config) game.Config
	Env    func(*goscript.Env)
	Setup  func(*game.Engine)
}

// Status is how a test ended.
type Status string

// The ways a test can end.
const (
	Passed  Status = "pass"
	Failed  Status = "fail"
	Skipped Status = "skip"
)

// Result is a finished test or subtest.
type Result struct {
	// Package is the folder of the test's file in the asset folder: "tests"
	// or the import path of a script library.
	Package string
	// Test is the name of the function, with "/" and the subtest's name for
	// each t.Run inside. It is "" for a package whose tests could not run
	// because a file is in the wrong place or does not compile.
	Test string
	// Key and Line are where the function is; zero for a result without a
	// function.
	Key  string
	Line int

	Status Status
	// Problems say why the test failed, in the order they came.
	Problems []Problem
	// SkipReason is what t.Skip was called with.
	SkipReason string
	// Log is what the test and the game printed. Subtests share their test's,
	// but a part of t.RunNew has the log of its own game.
	Log string
	// Shots are the files that t.Shot wrote.
	Shots []string
	// Elapsed is the real time it took, Ticks how many ticks the game ran.
	Elapsed time.Duration
	Ticks   int
}

// Run runs the tests one after the other and returns their results: the
// packages in the order of their paths, the tests of a package in the order of
// the files and their lines, a test before its subtests. The error is for a
// game that cannot start at all, such as a game.gs with a mistake; a test that
// fails is not one. No tests is an empty result.
//
// While it runs it takes the output of the standard log package, to put it
// into the test's Log, so two Runs at a time mix theirs.
func Run(o Options) ([]Result, error) {
	r, err := New(o)
	if err != nil {
		return nil, err
	}
	for r.Next() {
	}
	return r.Results(), nil
}

// New prepares the run that [Run] makes, for a program that runs it in steps.
// Its errors are those of Run.
func New(o Options) (*Runner, error) {
	o.Source.Tests, o.Source.Start = true, scriptgame.Start{}
	g, err := scriptgame.Load(o.Source)
	if err != nil {
		return nil, err
	}
	pkgs, problems, err := find(o.Assets)
	if err != nil {
		return nil, err
	}
	r := &Runner{o: o, game: g, pkgs: pkgs}
	for _, p := range problems {
		r.finish(p)
	}
	return r, nil
}

// Runner runs the tests in steps.
type Runner struct {
	o       Options
	game    *scriptgame.Game
	results []Result

	pkgs []testPackage // those that did not start
	// pkg is the package that runs, tests what is left of it, and run its
	// test that has started, nil between two tests.
	pkg   string
	tests []testFunc
	run   *testRun
}

// Results are those of the tests that ran so far.
func (r *Runner) Results() []Result { return r.results }

// Next runs the next game: a test, or one part of a test that uses t.RunNew.
// It returns false when nothing was left to run. In Ebiten's loop, let two
// frames end between two calls: the textures of a finished game are freed then,
// and many games in one frame fill the memory.
func (r *Runner) Next() bool {
	if r.run == nil && !r.nextTest() {
		return false
	}
	results, loaded, done := r.run.game()
	if !done {
		return true
	}
	r.run = nil
	r.finish(results...)
	if !loaded {
		r.tests = nil // every test of the package would fail for the same reason
	}
	return true
}

func (r *Runner) finish(res ...Result) {
	for _, res := range res {
		r.results = append(r.results, res)
		if r.o.Finished != nil {
			r.o.Finished(res)
		}
	}
}

// nextTest starts the next test, and reports whether there is one.
func (r *Runner) nextTest() bool {
	for len(r.tests) == 0 {
		if len(r.pkgs) == 0 {
			return false
		}
		r.pkg, r.tests = r.pkgs[0].path, r.chosen(r.pkgs[0])
		r.pkgs = r.pkgs[1:]
	}
	t := r.tests[0]
	r.tests = r.tests[1:]
	if r.o.Started != nil && t.name != "" {
		r.o.Started(Result{Package: r.pkg, Test: t.name, Key: t.key, Line: t.line})
	}
	r.run = &testRun{r: r, pkg: r.pkg, f: t, begin: time.Now(), g: r.game}
	return true
}

// chosen returns the tests of p that Options.Run selects.
func (r *Runner) chosen(p testPackage) []testFunc {
	tests := p.tests
	if r.o.Run != nil {
		tests = nil
		for _, t := range p.tests {
			if r.o.Run.MatchString(t.name) {
				tests = append(tests, t)
			}
		}
	}
	if len(tests) == 0 && p.broken {
		return []testFunc{{}} // to get the compile errors
	}
	return tests
}

// testRun is one test, which runs in a game of its own, and in one more for
// each part it runs with t.RunNew.
type testRun struct {
	r     *Runner
	pkg   string
	f     testFunc
	begin time.Time
	// g and start are the next game and its room.
	g     *scriptgame.Game
	start scriptgame.Start
	// parts are the results of the parts that ran, and ticks their ticks.
	parts [][]Result
	ticks int
}

// game runs the next game of the test. Its results count when done is true.
// loaded is false when the package did not load; the result is then the
// package's.
func (tr *testRun) game() (results []Result, loaded, done bool) {
	m, err := newMatch(tr.r, tr.g, tr.pkg, tr.start)
	if err == nil {
		err = m.load()
	}
	if err != nil {
		if m != nil {
			m.close()
		}
		res := Result{Package: tr.pkg, Status: Failed, Problems: problemsOf(err), Elapsed: time.Since(tr.begin)}
		if m != nil {
			res.Log = m.log.String()
		}
		return []Result{res}, false, true
	}
	m.parts = tr.parts
	results = m.run(tr.f)
	m.close()
	switch {
	case m.ran != nil:
		tr.parts = append(tr.parts, m.ran)
		tr.ticks += m.ticks
		tr.g, tr.start = tr.r.game, scriptgame.Start{}
		return nil, true, false
	case m.restart == nil:
		results[0].Elapsed = time.Since(tr.begin)
		results[0].Ticks += tr.ticks
		return results, true, true
	}
	// main asked engine.DirectRun before the test chose its room: make the
	// game again with the room known, and run the test from its start.
	tr.start = *m.restart
	src := tr.r.o.Source
	src.Start = tr.start
	if tr.g, err = scriptgame.Load(src); err != nil {
		f := tr.f
		return []Result{{Package: tr.pkg, Test: f.name, Key: f.key, Line: f.line, Status: Failed, Problems: problemsOf(err), Elapsed: time.Since(tr.begin)}}, true, true
	}
	return nil, true, false
}

// scriptConfig is the configuration of the script runtime of a match.
func (m *match) scriptConfig(pkg string) script.Config {
	return script.Config{
		Output:  &m.log,
		OnError: m.gameError,
		Tests:   pkg,
		Env: func(env *goscript.Env) {
			m.addT(env)
			if m.r.o.Env != nil {
				m.r.o.Env(env)
			}
		},
	}
}

// output is the log of a match: the bytes of Write up to a limit, so that a
// loop that prints does not fill the memory.
type output struct {
	bytes.Buffer
	cut bool
}

// maxOutput is how much of a test's output is kept.
const maxOutput = 1 << 20

func (o *output) Write(p []byte) (int, error) {
	if room := maxOutput - o.Len(); len(p) > room {
		if !o.cut {
			o.cut = true
			o.Buffer.WriteString("\n(more output is left out)\n")
		}
		return len(p), nil
	}
	return o.Buffer.Write(p)
}
