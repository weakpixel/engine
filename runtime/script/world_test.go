package script

import (
	"slices"
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/xmath"
)

func TestWorld(t *testing.T) {
	te := newTestEngine(t, nil)
	e := te.w.NewEntity(tHealth{HP: 1}, tTag{})
	m := te.load(t, `
func spawn(n) {
	for i := range n {
		world.Spawn(comp.Transform{Pos: vec2(i, 0)}, comp.test.Vel{V: vec2(1, 0)})
	}
}

func spawnCopy(e) { world.Spawn(e.test.Health) }
func spawnTagged() {
	e := world.Spawn(comp.test.Health{HP: 5})
	e.test.Tag = comp.test.Tag{}
	return e
}
func readHP(e) { return e.test.Health.HP, e.test.Tag != nil }
func spawnRead() { return world.Spawn(comp.test.Health{}).test.Health }
func remove(e) { world.Remove(e, comp.test.Tag, comp.test.Health) }
func despawn(e) { world.Despawn(e); world.Despawn(e) }
func alive(e) { return world.Alive(e), world.Alive(nil) }
`)
	if _, err := te.call(t, m, "spawn", goscript.Int(3)); err != nil {
		t.Fatal(err)
	}
	var xs []float32
	for _, c := range te.w.Query(ecs.RegisterComp[gfx.Transform](), ecs.RegisterComp[tVel]()).Each() {
		xs = append(xs, c[0].(*gfx.Transform).Pos.X)
	}
	slices.Sort(xs)
	if !slices.Equal(xs, []float32{0, 1, 2}) {
		t.Fatalf("spawned %v", xs)
	}
	if _, err := te.call(t, m, "spawnCopy", te.entity(e)); err != nil {
		t.Fatal(err)
	}
	n := 0
	for range te.w.Query(ecs.RegisterComp[tHealth]()).Each() {
		n++
	}
	if n != 2 {
		t.Fatalf("%d entities with Health, want 2", n)
	}
	res, err := te.call(t, m, "spawnTagged")
	if err != nil {
		t.Fatal(err)
	}
	if res, err := te.call(t, m, "readHP", res[0]); err != nil || format(res) != "5 true" {
		t.Fatalf("the returned entity: %s, %v; want 5 true", format(res), err)
	}
	if _, err := te.call(t, m, "spawnRead"); err == nil || !strings.Contains(err.Error(), "is spawned at the end of the stage") {
		t.Fatalf("reading a spawn of the stage: %v", err)
	}
	if _, err := te.call(t, m, "remove", te.entity(e)); err != nil {
		t.Fatal(err)
	}
	if te.w.HasComp(e, ecs.RegisterComp[tTag]()) || te.w.HasComp(e, ecs.RegisterComp[tHealth]()) {
		t.Fatal("components not removed")
	}
	res, _ = te.call(t, m, "alive", te.entity(e))
	if format(res) != "true false" {
		t.Fatalf("alive: %s", format(res))
	}
	if _, err := te.call(t, m, "despawn", te.entity(e)); err != nil {
		t.Fatal(err)
	}
	if te.w.IsAlive(e) {
		t.Fatal("not despawned")
	}
}

func TestResources(t *testing.T) {
	te := newTestEngine(t, nil)
	m := te.load(t, `
func missing() { return res.Settings == nil }
func bump() { s := res.Settings; s.Level++; s.Speed *= 2; return s.Level, s.Speed }
func direct() { res.Settings.Level += 10; res.test.Limits.Max = 7 }
`)
	res, err := te.call(t, m, "missing")
	if err != nil || format(res) != "true" {
		t.Fatalf("missing: %v %v", res, err)
	}
	ecs.SetResource(te.w, &tSettings{Speed: 2, Level: 1})
	ecs.SetResource(te.w, &tLimits{})
	if _, err := te.call(t, m, "bump"); err != nil {
		t.Fatal(err)
	}
	if _, err := te.call(t, m, "direct"); err != nil {
		t.Fatal(err)
	}
	if s := ecs.GetResource[tSettings](te.w); *s != (tSettings{Speed: 4, Level: 12}) {
		t.Fatalf("settings %+v", s)
	}
	if l := ecs.GetResource[tLimits](te.w); l.Max != 7 {
		t.Fatalf("limits %+v", l)
	}
	// Go owns when a resource exists: scripts cannot create, replace or
	// name one.
	for src, want := range map[string]string{
		`func f() { res.Settings = res.Settings }`:       "cannot assign to res.Settings (read-only)",
		`func f() { res.test.Limits = res.test.Limits }`: "cannot assign to res.test.Limits (read-only)",
		`func f() { res.Settings += 1 }`:                 "cannot assign to res.Settings (read-only)",
		`func f() { return res.Settings{} }`:             "res.Settings",
	} {
		_, err := goscript.Compile("t.gs", testScript("t.gs", src), te.rt.Env())
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error %v, want %q", src, err, want)
		}
	}
}

func TestReservedResourceNames(t *testing.T) {
	for _, tt := range []struct{ group, name, want string }{
		{"", "Get", "script: resource name Get is reserved"},
		{"", "Set", "script: resource name Set is reserved"},
		{"", "settings", `script: resource settings: name "settings" must be an identifier that starts upper case`},
		{"Bad_group", "Settings", `script: resource Bad_group.Settings: group "Bad_group" must be a lower-case word`},
	} {
		mustPanic(t, tt.want, func() { RegisterResource[tSettings](tt.group, tt.name) })
	}
}

func TestQueries(t *testing.T) {
	te := newTestEngine(t, nil)
	for i := range 6 {
		vals := []any{gfx.Transform{Pos: xmath.V(float32(i), 0)}, tVel{V: xmath.V(1, 1)}}
		if i%2 == 0 {
			vals = append(vals, tTag{})
		}
		if i == 5 {
			vals = vals[:1] // no Vel
		}
		te.w.NewEntity(vals...)
	}
	m := te.load(t, `
func move(dt) {
	n := 0
	for e := range world.Query(comp.Transform, comp.test.Vel) {
		e.Transform.Pos += e.test.Vel.V * dt
		n++
	}
	return n
}

func count() {
	untagged := 0
	for range world.Query(comp.test.Vel).Without(comp.test.Tag) {
		untagged++
	}
	tagged := 0
	for range world.Query(comp.test.Vel).With(comp.test.Tag) {
		tagged++
	}
	return untagged, tagged
}

func pairs() {
	n := 0
	q := world.Query(comp.test.Tag)
	for a := range q {
		for b := range q {
			if a != b {
				n++
			}
		}
	}
	return n
}

func early() {
	for e := range world.Query(comp.test.Vel) {
		return e != nil
	}
}

func same() { return world.Query(comp.Transform, comp.test.Vel) == world.Query(comp.test.Vel, comp.Transform) }
`)
	res, err := te.call(t, m, "move", goscript.Float(2))
	if err != nil || format(res) != "5" {
		t.Fatalf("move: %v %v", res, err)
	}
	for _, c := range te.w.Query(ecs.RegisterComp[gfx.Transform](), ecs.RegisterComp[tVel]()).Each() {
		if c[0].(*gfx.Transform).Pos.Y != 2 {
			t.Fatalf("not moved: %+v", c[0])
		}
	}
	for fn, want := range map[string]string{"count": "2 3", "pairs": "6", "early": "true", "same": "true"} {
		res, err := te.call(t, m, fn)
		if err != nil || format(res) != want {
			t.Errorf("%s: %s %v, want %s", fn, format(res), err, want)
		}
	}
	if len(te.rt.queries) != 5 {
		t.Errorf("%d cached queries, want 5", len(te.rt.queries))
	}
}

func TestWorldErrors(t *testing.T) {
	te := newTestEngine(t, nil)
	e := te.w.NewEntity(tTag{})
	m := te.load(t, `
func f(e, which) {
	switch which {
	case 0: world.Spawn(vec2(1, 1))
	case 1: world.Remove(e, Vec2)
	case 2: world.Remove(e, 3)
	case 3: world.Despawn(which)
	case 4: world.Query(comp.test.Vel, comp.test.Vel)
	case 5: world.Query(comp.test.Vel).Without(comp.test.Vel)
	case 6: world.Query(res)
	case 7: for range world { }
	}
}
`)
	tests := []string{
		"world.Spawn: argument 1: want a component, got Vec2",
		"world.Remove: argument 2: Vec2 is not a component type",
		"world.Remove: argument 2: want a component type such as comp.Sprite, got int",
		"world.Despawn: argument 1: want Entity, got int",
		"world.Query: argument 2: component listed twice",
		"Query.Without: argument 1: component both required and excluded",
		"world.Query: argument 1",
		"cannot range over World",
	}
	for i, want := range tests {
		_, err := te.call(t, m, "f", te.entity(e), goscript.Int(int64(i)))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("case %d: error %v, want %q", i, err, want)
		}
	}
	// Outside a script call there is no context to queue on.
	m2 := te.load(t, "func g() { world.Spawn(comp.test.Tag{}) }")
	if _, err := m2.Func("g").Call(nil, nil); err == nil || !strings.Contains(err.Error(), "world.Spawn outside a script call") {
		t.Fatalf("outside a call: %v", err)
	}
}

// TestTypeRoots checks that component types are named under comp, that a
// bare type or group.Name is a compile error with a hint, and that script
// names may equal a group.
func TestTypeRoots(t *testing.T) {
	te := newTestEngine(t, nil)
	e := te.w.NewEntity(gfx.Transform{Pos: xmath.V(2, 0)})
	m := te.load(t, `
func f(e) {
	test := 1
	gfx := e.Transform
	return test + gfx.Pos.X, host(comp.Transform), host(comp.test.Vel)
}
func annotated() Vec2 {
	var t comp.Transform = comp.Transform{Pos: vec2(1, 2)} // a bare type may be an annotation
	return t.Pos
}
func host(t) { return string(t) }
`)
	res, err := te.call(t, m, "f", te.entity(e))
	if err != nil {
		t.Fatal(err)
	}
	if got := format(res); got != "3 comp.Transform comp.test.Vel" {
		t.Fatalf("got %s", got)
	}
	if res, err := te.call(t, m, "annotated"); err != nil || format(res) != "Vec2(1, 2)" {
		t.Fatalf("annotated = %s, %v", format(res), err)
	}
	errs := []struct{ src, want string }{
		{"func f() { return Transform }", "undefined: Transform (did you mean comp.Transform?)"},
		{"func f() { return test.Vel{} }", "undefined: test (did you mean comp.test.Vel?)"},
		{"func f() { return Transform{} }", "undefined: Transform (did you mean comp.Transform?)"},
		{"func f() { return comp.test.Settings{} }", "undefined: comp.test.Settings"},
		{"func f() { return comp.test }", "use of namespace comp.test without a member"},
		{"type T struct { test int }", "test is a reserved group name"},
	}
	for _, tt := range errs {
		_, err := goscript.Compile("t.gs", testScript("t.gs", tt.src), te.rt.Env())
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: error %v, want %q", tt.src, err, tt.want)
		}
	}
}
