package scripttest

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/weakpixel/engine/game/scriptgame"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/runtime/script"
)

// testT is what a test function gets as t: a running test or subtest.
type testT struct {
	m      *match
	parent *testT // nil for a test function
	res    Result
	// stopped is set when the test is over although its code still runs.
	stopped     bool
	failedCheck bool // a check stopped it: its problem is the last one
	failedSub   bool // a subtest failed
	skipped     bool
	expects     []expectation
}

// expectation is an error of the game that the test waits for.
type expectation struct {
	text string
	at   Problem // where ExpectError was called
	came bool
}

// fail notes a failed check at the call c and ends the test.
func (t *testT) fail(c *goscript.Call, msg string) error {
	t.note(c, msg)
	t.stopped, t.failedCheck = true, true
	return errStopped
}

// note notes a failure at the call c; the test goes on.
func (t *testT) note(c *goscript.Call, msg string) {
	t.res.Problems = append(t.res.Problems, problemAt(c.Pos(), msg))
}

// expected reports whether the test or one around it expects err, and notes that it came.
func (t *testT) expected(err error) bool {
	for ; t != nil; t = t.parent {
		for i := range t.expects {
			if strings.Contains(err.Error(), t.expects[i].text) {
				t.expects[i].came = true
				return true
			}
		}
	}
	return false
}

// checkExpected fails the test for every expected error that did not come.
func (t *testT) checkExpected() {
	for _, e := range t.expects {
		if !e.came {
			t.res.Problems = append(t.res.Problems, e.at)
		}
	}
}

// The types of the parameters, for the compiler's checks; anyType takes
// every value.
var (
	anyType    = goscript.ValueType{}
	intType    = goscript.ValueType{Kind: goscript.KindInt}
	boolType   = goscript.ValueType{Kind: goscript.KindBool}
	stringType = goscript.ValueType{Kind: goscript.KindString}
)

// hand is the value a script holds: t itself, or t.Player(i), which has the
// methods that press the controls of a player.
type hand struct {
	*testT
	player int
}

// method is a method of t or of t.Player(i) with its signature.
type method struct {
	call   func(t hand, c *goscript.Call) error
	params []goscript.ValueType
	// variadic lets the last parameter repeat, or be left out.
	variadic bool
	results  []goscript.ValueType
}

// types is a list of parameter or result types.
func types(ts ...goscript.ValueType) []goscript.ValueType { return ts }

// controlMethods are the methods that t and t.Player(i) share.
var controlMethods = map[string]method{
	"Press":   {call: press, params: types(stringType)},
	"Hold":    {call: hold, params: types(stringType, anyType)},
	"Release": {call: release, params: types(stringType)},
}

// addT adds the types of t and t.Player(i) to env, and the parameter type of
// the functions TestXxx.
func (m *match) addT(env *goscript.Env) {
	m.playerType = newType("testing.Player", controlMethods)
	env.FieldType(m.playerType)

	entity := anyType
	if e := env.NamedType("Entity"); e != nil {
		entity = goscript.HostValueType(e)
	}
	methods := map[string]method{
		"Start":      {call: start},
		"StartWorld": {call: startWorld, params: types(stringType, stringType), variadic: true},
		"Step":       {call: step, params: types(intType)},
		"Wait":       {call: wait, params: types(anyType)},
		"Until":      {call: until, params: types(stringType, intType, anyType), results: types(intType)},

		"Player": {call: player, params: types(intType), results: types(goscript.HostValueType(m.playerType))},
		"Key":    {call: key, params: types(stringType, boolType)},
		"Object": {call: object, params: types(stringType), results: types(entity)},

		"Equal": {call: equal, params: types(anyType, anyType)},
		"Near":  {call: near, params: types(anyType, anyType, anyType)},
		"True":  {call: isTrue, params: types(boolType, anyType), variadic: true},

		"Error": {call: noteError, params: types(anyType), variadic: true},
		"Fatal": {call: fatal, params: types(anyType), variadic: true},
		"Log":   {call: logLine, params: types(anyType), variadic: true},
		"Skip":  {call: skip, params: types(anyType), variadic: true},

		"ExpectError": {call: expectError, params: types(stringType)},
		"Run":         {call: run, params: types(stringType, anyType)},
		"RunNew":      {call: runNew, params: types(stringType, anyType)},
	}
	maps.Copy(methods, controlMethods)
	m.tType = newType("testing.T", methods)
	env.Type(m.tType)
	env.HookPrefix("Test", goscript.HostValueType(m.tType))
}

// newType makes the host type name, whose values point to a hand.
func newType(name string, methods map[string]method) *goscript.Type {
	t := &goscript.Type{
		Name:        name,
		Methods:     map[string]func(*goscript.Call) error{},
		MethodTypes: map[string]goscript.Signature{},
	}
	for name, md := range methods {
		t.MethodTypes[name] = goscript.Signature{Params: md.params, Variadic: md.variadic, Results: md.results}
		t.Methods[name] = func(c *goscript.Call) error {
			h, ok := goscript.HostPointer[hand](t, c.Arg(0))
			if !ok {
				return fmt.Errorf("t.%s: the receiver is not a test", name)
			}
			if got, want := len(c.Args())-1, len(md.params); got < want && !(md.variadic && got == want-1) || got > want && !md.variadic {
				return fmt.Errorf("t.%s: got %d arguments, want %d", name, got, want)
			}
			if h.stopped {
				return errStopped
			}
			err := md.call(*h, c)
			if err == nil || h.stopped {
				return err
			}
			return h.fail(c, "t."+name+": "+err.Error())
		}
	}
	return t
}

func start(t hand, c *goscript.Call) error { return t.m.startGame(t.testT, scriptgame.Start{}) }

func startWorld(t hand, c *goscript.Call) error {
	var at [3]string // the world, the room and the spawn point
	if len(c.Args())-1 > len(at) {
		return fmt.Errorf("got %d arguments, want a world, a room and a spawn point", len(c.Args())-1)
	}
	for i := range len(c.Args()) - 1 {
		s, err := c.String(i + 1)
		if err != nil {
			return err
		}
		at[i] = s
	}
	if at[0] == "" {
		return errors.New("the world is empty: t.Start opens the game's first room")
	}
	return t.m.startGame(t.testT, scriptgame.Start{World: at[0], Room: at[1], Spawn: at[2]})
}

func step(t hand, c *goscript.Call) error {
	n, err := c.Int(1)
	if err != nil {
		return err
	}
	if n < 0 {
		return fmt.Errorf("cannot run %d ticks", n)
	}
	return t.m.step(t.testT, int(n))
}

func wait(t hand, c *goscript.Call) error {
	s, err := c.Float(1)
	if err != nil {
		return err
	}
	if !(s >= 0) || math.IsInf(s, 0) {
		return fmt.Errorf("cannot wait %v seconds", s)
	}
	// Rounded up, but 0.1 seconds at 60 ticks are 6 ticks, not 7.
	return t.m.step(t.testT, int(math.Ceil(s*float64(t.m.tps)-1e-6)))
}

func until(t hand, c *goscript.Call) error {
	what, err := c.String(1)
	if err != nil {
		return err
	}
	most, err := c.Int(2)
	if err != nil {
		return err
	}
	f, ok := c.Arg(3).AsFunc()
	if !ok {
		return errors.New("the last argument is not a function")
	}
	for n := int64(0); ; n++ {
		var res [1]goscript.Value
		if _, err := f.Call(nil, res[:]); err != nil {
			return t.callFailed(c, err)
		}
		done, ok := res[0].AsBool()
		if !ok {
			return fmt.Errorf("the function returned %s, not true or false", res[0])
		}
		if done {
			c.Return(goscript.Int(n))
			return nil
		}
		if n >= most {
			return fmt.Errorf("%s: not after %d ticks", what, most)
		}
		if err := t.m.step(t.testT, 1); err != nil {
			return err
		}
	}
}

// callFailed ends the test after a function that it passed to t failed with
// err, a script error with its own place.
func (t *testT) callFailed(c *goscript.Call, err error) error {
	if !t.stopped {
		t.res.Problems = append(t.res.Problems, problemOf(err))
		t.stopped = true
	}
	return errStopped
}

func player(t hand, c *goscript.Call) error {
	i, err := c.Int(1)
	if err != nil {
		return err
	}
	if n := t.m.input.router.Players(); i < 0 || int(i) >= n {
		return fmt.Errorf("no player %d: the game has %d, counted from 0", i, n)
	}
	c.Return(goscript.HostValue(t.m.playerType, &hand{t.testT, int(i)}))
	return nil
}

func press(t hand, c *goscript.Call) error {
	name, err := c.String(1)
	if err != nil {
		return err
	}
	h, err := t.m.input.action(t.player, name, 1, 0)
	if err != nil {
		return err
	}
	t.m.input.pressed = append(t.m.input.pressed, h)
	return nil
}

func hold(t hand, c *goscript.Call) error {
	name, err := c.String(1)
	if err != nil {
		return err
	}
	var x, y float32
	v := c.Arg(2)
	if b, ok := v.AsBool(); ok {
		if b {
			x = 1
		}
	} else if n, ok := v.Number(); ok {
		x = float32(n)
	} else if d, ok := script.AsVec2(v); ok {
		x, y = d.X, d.Y
	} else {
		return fmt.Errorf("the value is %s, not true, false, a number or a Vec2", v)
	}
	if !(x >= -1 && x <= 1 && y >= -1 && y <= 1) {
		return fmt.Errorf("the value %s is not in -1 to 1", v)
	}
	h, err := t.m.input.action(t.player, name, x, y)
	if err != nil {
		return err
	}
	t.m.input.release(t.player, name)
	t.m.input.held = append(t.m.input.held, h)
	return nil
}

func release(t hand, c *goscript.Call) error {
	name, err := c.String(1)
	if err != nil {
		return err
	}
	if _, err := t.m.input.lookup(name); err != nil {
		return err
	}
	t.m.input.release(t.player, name)
	return nil
}

func key(t hand, c *goscript.Call) error {
	name, err := c.String(1)
	if err != nil {
		return err
	}
	down, err := c.Bool(2)
	if err != nil {
		return err
	}
	k, ok := input.ParseKey(name)
	if !ok {
		return fmt.Errorf("no key %q; keys are named like Space, A and ArrowUp", name)
	}
	name = "key " + name // apart from an action of the same name
	t.m.input.release(0, name)
	if down {
		t.m.input.held = append(t.m.input.held, held{name: name, values: []input.ControlValue{{Control: input.KeyControl(k), Value: 1}}})
	}
	return nil
}

func object(t hand, c *goscript.Call) error {
	id, err := c.String(1)
	if err != nil {
		return err
	}
	v, err := t.m.object(id)
	if err != nil {
		return err
	}
	c.Return(v)
	return nil
}

func equal(t hand, c *goscript.Call) error {
	got, want := c.Arg(1), c.Arg(2)
	if goscript.DeepEqual(got, want) {
		return nil
	}
	return t.fail(c, fmt.Sprintf("got %s, want %s", show(got), show(want)))
}

func near(t hand, c *goscript.Call) error {
	tolerance, err := c.Float(3)
	if err != nil {
		return err
	}
	got, want := c.Arg(1), c.Arg(2)
	a, ok1 := numbers(got)
	b, ok2 := numbers(want)
	if !ok1 || !ok2 || len(a) != len(b) {
		return fmt.Errorf("got %s and %s, want two numbers or two Vec2", show(got), show(want))
	}
	for i := range a {
		if !(math.Abs(a[i]-b[i]) <= tolerance) { // also for NaN
			return t.fail(c, fmt.Sprintf("got %s, want %s with a tolerance of %v", show(got), show(want), tolerance))
		}
	}
	return nil
}

// numbers returns a number, or the two of a Vec2.
func numbers(v goscript.Value) ([]float64, bool) {
	if n, ok := v.Number(); ok {
		return []float64{n}, true
	}
	p, ok := script.AsVec2(v)
	return []float64{float64(p.X), float64(p.Y)}, ok
}

func isTrue(t hand, c *goscript.Call) error {
	ok, err := c.Bool(1)
	if err != nil || ok {
		return err
	}
	msg := text(c.Args()[2:])
	if msg == "" {
		msg = "got false, want true"
	}
	return t.fail(c, msg)
}

func noteError(t hand, c *goscript.Call) error {
	t.note(c, text(c.Args()[1:]))
	return nil
}

func fatal(t hand, c *goscript.Call) error { return t.fail(c, text(c.Args()[1:])) }

func logLine(t hand, c *goscript.Call) error {
	fmt.Fprintln(&t.m.log, text(c.Args()[1:]))
	return nil
}

func skip(t hand, c *goscript.Call) error {
	t.res.SkipReason = text(c.Args()[1:])
	t.skipped, t.stopped = true, true
	return errStopped
}

func expectError(t hand, c *goscript.Call) error {
	want, err := c.String(1)
	if err != nil {
		return err
	}
	if want == "" {
		return errors.New("the text is empty, which every error contains")
	}
	t.expects = append(t.expects, expectation{text: want, at: problemAt(c.Pos(), fmt.Sprintf("the game had no error with %q", want))})
	return nil
}

func run(t hand, c *goscript.Call) error {
	_, err := runPart(t, c, t.testT)
	return err
}

// runNew runs a part in a new game. A function value belongs to the game it
// was made in, so the test function runs again from its start for every part:
// a game skips the parts that ran before, runs the next one and ends. The last
// game finds no part left and gives the test its own result.
func runNew(t hand, c *goscript.Call) error {
	m := t.m
	if m.current != m.top {
		return errors.New("a part cannot start a new game: call it in the test function, not inside t.Run or t.RunNew")
	}
	i := m.nextPart
	m.nextPart++
	if i < len(m.parts) {
		m.results = append(m.results, m.parts[i]...)
		t.failedSub = t.failedSub || m.parts[i][0].Status == Failed
		return nil
	}
	// The part has no parent: an error that the test expects must come in the
	// test's own code, which the last game runs without the parts.
	results, err := runPart(t, c, nil)
	if err != nil {
		return err
	}
	results[0].Log = m.log.String()
	m.ran = results
	t.stopped = true
	return errStopped
}

// runPart runs the function of t.Run or t.RunNew as a subtest of t, whose
// errors parent can expect, and returns its results, its own first.
func runPart(t hand, c *goscript.Call, parent *testT) ([]Result, error) {
	name, err := c.String(1)
	if err != nil {
		return nil, err
	}
	f, ok := c.Arg(2).AsFunc()
	if !ok {
		return nil, errors.New("the last argument is not a function")
	}
	m, pos := t.m, c.Pos()
	sub := &testT{m: m, parent: parent, res: Result{Package: m.pkg, Test: t.res.Test + "/" + name, Key: pos.Filename, Line: pos.Line}}
	at, before := len(m.results), m.ticks
	m.results = append(m.results, Result{}) // its place, before those of its own subtests
	begin := time.Now()
	m.call(sub, func() error {
		_, err := f.Call([]goscript.Value{goscript.HostValue(m.tType, &hand{testT: sub})}, nil)
		return err
	})
	sub.res.Elapsed, sub.res.Ticks = time.Since(begin), m.ticks-before
	m.results[at] = sub.res
	if sub.res.Status == Failed {
		t.failedSub = true
	}
	if m.restart != nil { // a subtest chose the room: the whole test starts again
		t.stopped = true
		return nil, errStopped
	}
	return slices.Clone(m.results[at:]), nil
}

// text joins values with spaces.
func text(vs []goscript.Value) string {
	parts := make([]string, len(vs))
	for i, v := range vs {
		parts[i] = v.String()
	}
	return strings.Join(parts, " ")
}

// show returns v for a message, a string in quotes.
func show(v goscript.Value) string {
	if s, ok := v.AsString(); ok {
		return fmt.Sprintf("%q", s)
	}
	return v.String()
}
