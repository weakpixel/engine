package script

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/collision"
	"github.com/weakpixel/engine/runtime/physics"
)

// collisionWorld is a test engine with the categories solid and enemy, a hero
// of 10 x 10 at (0, 0) that detects both, a wall on solid from x = 30 and a
// sensor enemy overlapping the hero, after one collision run.
type collisionWorld struct {
	*testEngine
	hero, wall, enemy ecs.Entity
	sys               *collision.System
}

func newCollisionWorld(t *testing.T) *collisionWorld {
	t.Helper()
	collision.NameCategories(map[collision.Categories]string{collision.Category(1): "solid", collision.Category(2): "enemy"})
	cw := &collisionWorld{testEngine: newTestEngine(t, nil)}
	solid, enemy := collision.Category(1), collision.Category(2)
	cw.hero = cw.w.NewEntity(gfx.Transform{}, collision.Collider{Size: gfx.Vec2{X: 10, Y: 10}, ReactsTo: solid | enemy}, physics.Contacts{})
	cw.wall = cw.w.NewEntity(gfx.Transform{Pos: gfx.Vec2{X: 30, Y: -20}}, collision.Collider{Size: gfx.Vec2{X: 10, Y: 50}, Category: solid, Static: true})
	cw.enemy = cw.w.NewEntity(gfx.Transform{Pos: gfx.Vec2{X: 5}}, collision.Collider{Size: gfx.Vec2{X: 4, Y: 4}, Category: enemy, Sensor: true})
	cw.sys = collision.NewSystem(cw.w, collision.Config{})
	cw.sys.Run(nil)
	return cw
}

func TestCollisionNamespace(t *testing.T) {
	cw := newCollisionWorld(t)
	m := cw.load(t, `
func ray() { return collision.Raycast(vec2(0, 5), vec2(100, 5), collision.Category("solid")) }
func miss() { return collision.Raycast(vec2(0, 5), vec2(10, 5), collision.Category("solid")) }
func query() {
	n := 0
	found := nil
	for e := range collision.QueryRect(rect.XYWH(0, 0, 20, 20), collision.Category("enemy")) {
		n++
		found = e
	}
	return n, found
}
func point() {
	n := 0
	for range collision.QueryPoint(vec2(35, 0), collision.Category("solid")|collision.Category("enemy")) {
		n++
	}
	return n
}
func contacts(self) {
	out := list{}
	for other, normal := range collision.Contacts(self) {
		out = append(out, other, normal)
	}
	return len(out), collision.Contacts(self).Len()
}
func nested(self) {
	n := 0
	for range collision.Contacts(self) {
		for range collision.QueryRect(rect.XYWH(-100, -100, 300, 300), collision.Category("solid")) {
			n++
		}
	}
	return n
}
func unknown() { collision.Category("") }
func fresh() { return collision.Category("fresh") == collision.Category("fresh"), collision.Category("fresh") != collision.Category("solid") }
`)
	res, err := cw.call(t, m, "ray")
	if err != nil {
		t.Fatal(err)
	}
	point, _ := AsVec2(res[1])
	normal, _ := AsVec2(res[2])
	if e, _ := entityOf(cw.rt.entityType, res[0]); e != cw.wall || point.X < 29.99 || point.X > 30.01 || point.Y != 5 || normal != (gfx.Vec2{X: -1}) || format(res[3:]) != "true" {
		t.Fatalf("ray = %s, want the wall at (30, 5) with normal (-1, 0)", format(res))
	}
	if res, err := cw.call(t, m, "miss"); err != nil || format(res) != "nil Vec2(0, 0) Vec2(0, 0) false" {
		t.Fatalf("miss = %s, %v", format(res), err)
	}
	if res, err := cw.call(t, m, "query"); err != nil || format(res) != "1 "+cw.entity(cw.enemy).String() {
		t.Fatalf("query = %s, %v", format(res), err)
	}
	if res, err := cw.call(t, m, "point"); err != nil || format(res) != "1" {
		t.Fatalf("point = %s, %v", format(res), err)
	}
	if res, err := cw.call(t, m, "contacts", cw.entity(cw.hero)); err != nil || format(res) != "2 1" {
		t.Fatalf("contacts = %s, %v; want one contact (other and normal) and Len 1", format(res), err)
	}
	if res, err := cw.call(t, m, "nested", cw.entity(cw.hero)); err != nil || format(res) != "1" {
		t.Fatalf("nested = %s, %v", format(res), err)
	}
	if _, err := cw.call(t, m, "unknown"); err == nil || !strings.Contains(err.Error(), "the name of a category is empty") {
		t.Fatalf("empty category: %v", err)
	}
	if res, err := cw.call(t, m, "fresh"); err != nil || format(res) != "true true" {
		t.Fatalf("fresh = %s, %v; a new name is a category of its own", format(res), err)
	}
}

// pillar is a collision.TileGrid with one solid cell of 16 x 16 at (64, 0).
type pillar struct{}

func (pillar) Solid(cx, cy int) bool { return cx == 4 && cy == 0 }
func (pillar) CellRect(cx, cy int) gfx.Rect {
	return gfx.Rect{Min: gfx.Vec2{X: float32(cx * 16), Y: float32(cy * 16)}, Max: gfx.Vec2{X: float32(cx*16 + 16), Y: float32(cy*16 + 16)}}
}
func (pillar) CellOf(p gfx.Vec2) (int, int) {
	return int(math.Floor(float64(p.X / 16))), int(math.Floor(float64(p.Y / 16)))
}

func TestCollisionOverlaps(t *testing.T) {
	cw := newCollisionWorld(t)
	collision.SpaceOf(cw.w).AddTiles(pillar{}, collision.TileOptions{Category: collision.Category(1)})
	m := cw.load(t, `
var onlyTiles = collision.OverlapOptions{SkipEntities: true}

func tile() { return collision.Overlaps(rect.XYWH(60, 2, 8, 8), collision.Category("solid")) }
func wall() { return collision.Overlaps(rect.XYWH(25, 2, 8, 8), collision.Category("solid")) }
func free() { return collision.Overlaps(rect.XYWH(45, 2, 8, 8), collision.Category("solid")) }
func except(e) {
	area := rect.XYWH(25, 2, 8, 8)
	return collision.Overlaps(area, collision.Category("solid"), collision.OverlapOptions{Except: e})
}
func noTiles() {
	return collision.Overlaps(rect.XYWH(60, 2, 8, 8), collision.Category("solid"), collision.OverlapOptions{SkipTiles: true})
}
func kept() { return collision.Overlaps(rect.XYWH(25, 2, 8, 8), collision.Category("solid"), onlyTiles) }
func wrong(x) { return collision.Overlaps(rect.XYWH(0, 0, 8, 8), collision.Category("solid"), x) }
func tooMany(x) { return collision.Overlaps(rect.XYWH(0, 0, 8, 8), collision.Category("solid"), onlyTiles, onlyTiles) }
`)
	tests := []struct {
		fn   string
		args []goscript.Value
		want string
	}{
		{"tile", nil, "true"},
		{"wall", nil, "true"},
		{"free", nil, "false"},
		{"except", []goscript.Value{cw.entity(cw.wall)}, "false"},
		{"except", []goscript.Value{cw.entity(cw.hero)}, "true"},
		{"noTiles", nil, "false"},
		{"kept", nil, "false"},
	}
	for _, tc := range tests {
		if res, err := cw.call(t, m, tc.fn, tc.args...); err != nil || format(res) != tc.want {
			t.Errorf("%s = %s, %v; want %s", tc.fn, format(res), err, tc.want)
		}
	}
	for fn, want := range map[string]string{
		"wrong":   "collision.Overlaps: argument 3: cannot use int as collision.OverlapOptions",
		"tooMany": "collision.Overlaps: want 2 or 3 arguments, got 4",
	} {
		args := []goscript.Value{goscript.Int(1)}
		if _, err := cw.call(t, m, fn, args...); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", fn, err, want)
		}
	}
}

func TestPhysicsNamespace(t *testing.T) {
	cw := newCollisionWorld(t)
	m := cw.load(t, `
func move(e, d) { return physics.MoveAndSlide(e, d) }
`)
	res, err := cw.call(t, m, "move", cw.entity(cw.hero), Vec2Value(gfx.Vec2{X: 50}))
	if err != nil || format(res) != "Vec2(20, 0)" {
		t.Fatalf("move = %s, %v; want stopped at the wall after 20", format(res), err)
	}
	if c := ecs.GetComp[physics.Contacts](cw.w, cw.hero); c.OnWall != 1 {
		t.Fatalf("Contacts.OnWall = %d, want 1", c.OnWall)
	}
	ecs.SetComp(cw.w, cw.hero, physics.Mover{Pixel: true})
	for range 4 {
		if _, err := cw.call(t, m, "move", cw.entity(cw.hero), Vec2Value(gfx.Vec2{X: -0.25})); err != nil {
			t.Fatal(err)
		}
	}
	if p := ecs.GetComp[gfx.Transform](cw.w, cw.hero).Pos; p.X != 19 {
		t.Fatalf("x = %v after four pixel moves of -0.25, want 19", p.X)
	}
	if _, err := cw.call(t, m, "move", cw.entity(cw.wall), Vec2Value(gfx.Vec2{X: 1})); err != nil {
		t.Fatalf("a static wall moves too: %v", err)
	}
	bare := cw.w.NewEntity(gfx.Transform{})
	if _, err := cw.call(t, m, "move", cw.entity(bare), Vec2Value(gfx.Vec2{X: 1})); err == nil || !strings.Contains(err.Error(), "has no Collider") {
		t.Fatalf("move without a collider: %v", err)
	}
}

func TestDebugNamespace(t *testing.T) {
	te := newTestEngine(t, nil)
	m := te.load(t, `
func draw() {
	debug.Line(vec2(0, 0), vec2(10, 0), rgba(255, 0, 0, 255))
	debug.Rect(rect.XYWH(0, 0, 4, 4), rgba(0, 255, 0, 255))
	debug.Circle(vec2(3, 3), 2, rgba(0, 0, 255, 255))
	return debug.Enabled()
}
`)
	d := ecs.GetResource[gfx.DebugDraw](te.w)
	if res, err := te.call(t, m, "draw"); err != nil || format(res) != "false" || len(d.Shapes) != 0 {
		t.Fatalf("debug off: %s, %v, %d shapes", format(res), err, len(d.Shapes))
	}
	te.e.SetDebug(true)
	if res, err := te.call(t, m, "draw"); err != nil || format(res) != "true" || len(d.Shapes) != 3 {
		t.Fatalf("debug on: %s, %v, %d shapes", format(res), err, len(d.Shapes))
	}
	if s := d.Shapes[0]; s.Kind != gfx.ShapeLine || s.B != (gfx.Vec2{X: 10}) || s.Color != gfx.RGBA(255, 0, 0, 255) {
		t.Fatalf("line = %+v", s)
	}
}

// TestAllocsCollisionAPI: a raycast, an area check, a query loop, a contacts loop, a move,
// anim.Play of the playing clip and debug drawing allocate nothing per call
// once warm.
func TestAllocsCollisionAPI(t *testing.T) {
	cw := newCollisionWorld(t)
	cw.e.SetDebug(true)
	ecs.SetComp(cw.w, cw.hero, gfx.Animator{Speed: 1})
	m := cw.load(t, `
var area = rect.XYWH(0, 0, 20, 20)
var options = collision.OverlapOptions{SkipEntities: true}
func tick(self) {
	n := 0
	_, p, _, ok := collision.Raycast(vec2(0, 5), vec2(100, 5), collision.Category("solid"))
	if collision.Overlaps(area, collision.Category("solid"), options) {
		return 0
	}
	for e := range collision.QueryRect(area, collision.Category("enemy")) {
		if world.Alive(e) {
			n++
		}
	}
	for range collision.Contacts(self) {
		n++
	}
	physics.MoveAndSlide(self, vec2(0, 0))
	anim.Play(self, "chars/player.aseprite.json#run")
	debug.Line(vec2(0, 0), p, rgba(255, 0, 0, 255))
	debug.Circle(p, 2, rgba(255, 0, 0, 255))
	if ok {
		return n
	}
	return 0
}
`)
	f := m.Func("tick")
	ctx := cw.ctx()
	args := []goscript.Value{cw.entity(cw.hero)}
	res := make([]goscript.Value, 1)
	d := ecs.GetResource[gfx.DebugDraw](cw.w)
	run := func() {
		cw.rt.begin(ctx)
		_, err := f.Call(args, res)
		cw.rt.end()
		if err != nil {
			t.Fatal(err)
		}
		d.Clear()
	}
	for range 20 {
		run()
	}
	if n, _ := res[0].AsInt(); n != 2 {
		t.Fatalf("tick = %s, want 2", res[0])
	}
	if n := testing.AllocsPerRun(50, run); n != 0 {
		t.Fatalf("%v allocs per call, want 0", n)
	}
}

// gameplayExample is the behavior of the scripting guide's example for the
// collision, physics, animation, particles and debug namespaces.
const gameplayExample = `package behavior

var Speed = 600.0

func Update(self, dt) {
	moved := physics.MoveAndSlide(self, vec2(Speed*dt, 0))
	if self.Contacts.OnWall != 0 {
		anim.Play(self, "chars/player.aseprite.json#idle")
	} else if moved.X != 0 {
		anim.Play(self, "chars/player.aseprite.json#run")
	}
	_, point, _, ok := collision.Raycast(self.Transform.Pos, self.Transform.Pos+vec2(64, 0), collision.Category("solid"))
	if ok {
		debug.Line(self.Transform.Pos, point, rgba(255, 0, 0, 255))
	}
	for other := range collision.QueryRect(rect.Centered(self.Transform.Pos, vec2(48, 48)), collision.Category("enemy")) {
		particles.Play("fx/spark.fx.json", other.Transform.Pos)
	}
}
`

func TestGameplayExample(t *testing.T) {
	cw := newCollisionWorld(t)
	cw.fs["hero.gs"] = &fstest.MapFile{Data: []byte(gameplayExample)}
	cw.e.AddRunner(game.StageSimulate, "behaviors", Behaviors())
	cw.e.AddRunner(game.StagePost, "collision", game.Wrap(cw.sys))
	cw.e.SetDebug(true)
	ecs.SetComp(cw.w, cw.hero, gfx.Animator{Speed: 1})
	ecs.SetComp(cw.w, cw.hero, Behavior{File: Load(cw.e.Assets().Global(), "hero.gs")})
	gametest.StepUntil(t, cw.e, 60, "the hero reaches the wall", func() bool {
		return ecs.GetComp[gfx.Transform](cw.w, cw.hero).Pos.X == 20
	})
	gametest.Step(t, cw.e, 2)
	for _, err := range cw.errors {
		if !strings.HasPrefix(err.Error(), "asset: ") { // the clips and the effect have no files
			t.Fatal(err)
		}
	}
	idle, err := cw.rt.keyAsset(handleTypeOf(reflect.TypeFor[gfx.ClipHandle]()), "chars/player.aseprite.json#idle")
	if err != nil {
		t.Fatal(err)
	}
	if got := ecs.GetComp[gfx.Animator](cw.w, cw.hero).Clip; got.Ref != idle {
		t.Fatal("the hero at the wall does not play idle")
	}
	n := 0
	for range ecs.NewView1[gfx.ParticleEmitter](cw.w).Each() {
		n++
	}
	if n == 0 {
		t.Fatal("no sparks for the enemy in range")
	}
}
