package script

import (
	"fmt"
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/collision"
	"github.com/weakpixel/engine/runtime/physics"
)

const batV1 = `package behavior
var Speed = 40.0 // +script:param min=0 max=200
var Mode = 0     // +script:param enum=idle,chase
var Home Vec2
var spawned = 0

func Spawn(self) {
	spawned++
	self.ScriptData["sum"] = 0.0
	print("spawn v1", Speed, Mode, Home.X, spawned)
}

func Update(self, dt) {
	self.ScriptData["sum"] += Speed
	Speed += 1 // stays with the entity
}

func Despawn(self) {
	spawned--
	print("despawn", spawned, world.Alive(self))
}
`

// behaviorEntity spawns an entity running key with the overrides.
func (te *testEngine) behaviorEntity(key string, params map[string]any) ecs.Entity {
	return te.w.NewEntity(tTag{}, Behavior{File: Load(te.e.Assets().Global(), key), Params: params})
}

// bagFloat reads a number from e's bag.
func (te *testEngine) bagFloat(e ecs.Entity, key string) float64 {
	b := ecs.GetCompOrNil[Data](te.w, e)
	if b == nil {
		return -1
	}
	v, _ := b.Dict().Get(goscript.String(key))
	f, _ := v.Number()
	return f
}

func TestBehaviors(t *testing.T) {
	te := newTestEngine(t, map[string]string{"bat.gs": batV1})
	te.e.AddRunner(game.StageSimulate, "behaviors", Behaviors())
	a := te.behaviorEntity("bat.gs", map[string]any{"Speed": 10.0, "Mode": "chase", "Home": map[string]any{"X": 3.0, "Y": 4.0}})
	b := te.behaviorEntity("bat.gs", nil)
	gametest.StepUntil(t, te.e, 20, "the bats spawn", func() bool { return strings.Count(te.out.String(), "spawn v1") == 2 })
	if len(te.errors) > 0 {
		t.Fatal(te.errors)
	}
	out := te.out.String()
	for _, want := range []string{"spawn v1 10 1 3 1", "spawn v1 40 0 0 2"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	gametest.Step(t, te.e, 1)
	// Two Updates each: Speed, then Speed+1, per entity.
	if got := te.bagFloat(a, "sum"); got != 21 {
		t.Errorf("a's sum = %v, want 21", got)
	}
	if got := te.bagFloat(b, "sum"); got != 81 {
		t.Errorf("b's sum = %v, want 81", got)
	}

	// A deleted entity runs Despawn once.
	te.w.DeleteEntity(b)
	gametest.Step(t, te.e, 2)
	if got := strings.Count(te.out.String(), "despawn 1 false"); got != 1 {
		t.Fatalf("Despawn ran %d times:\n%s", got, te.out.String())
	}
	// Removing the Behavior despawns too.
	c := te.behaviorEntity("bat.gs", nil)
	gametest.Step(t, te.e, 1)
	ecs.RemoveComp[Behavior](te.w, c)
	gametest.Step(t, te.e, 1)
	if !strings.Contains(te.out.String(), "despawn 1 true") {
		t.Fatalf("removing the Behavior did not run Despawn:\n%s", te.out.String())
	}

	// A copied component starts a fresh instance.
	cp := *ecs.GetCompOrNil[Behavior](te.w, a)
	d := te.w.NewEntity(tTag{}, cp)
	gametest.Step(t, te.e, 1)
	if got := te.bagFloat(d, "sum"); got != 10 {
		t.Fatalf("copy's sum = %v, want 10 (its own Spawn and first Update)", got)
	}

	// A reload: fresh vars, parameters rebuilt from the overrides, no Spawn.
	sumA := te.bagFloat(a, "sum")
	te.edit("bat.gs", strings.ReplaceAll(strings.ReplaceAll(batV1, "40.0", "50.0"), "+= Speed", "+= Speed * 100"), 10)
	gametest.StepUntil(t, te.e, 20, "the new version runs", func() bool { return te.bagFloat(a, "sum") >= sumA+1000 })
	if strings.Contains(te.out.String(), "spawn v2") || strings.Count(te.out.String(), "spawn v1") != 4 {
		t.Fatalf("Spawn ran again on reload:\n%s", te.out.String())
	}
	if len(te.errors) > 0 {
		t.Fatal(te.errors)
	}
}

func TestBehaviorErrors(t *testing.T) {
	te := newTestEngine(t, map[string]string{
		"bat.gs":    batV1,
		"boom.gs":   "package behavior\nfunc Update(self, dt) { panic(\"boom\") }",
		"params.gs": "package behavior\nvar Who = nil\nvar Odd = 1 // +script:param size=3\nfunc Update(self, dt) {}",
	})
	te.e.AddRunner(game.StageSimulate, "behaviors", Behaviors())
	te.behaviorEntity("bat.gs", map[string]any{"Nope": 1.0, "Speed": "fast", "Mode": "flee"})
	boom := te.behaviorEntity("boom.gs", nil)
	te.behaviorEntity("params.gs", nil)
	gametest.StepUntil(t, te.e, 20, "the scripts load", func() bool { return len(te.errors) >= 6 })
	gametest.Step(t, te.e, 1)
	var msgs []string
	for _, err := range te.errors {
		msgs = append(msgs, err.Error())
	}
	all := strings.Join(msgs, "\n")
	for _, want := range []string{
		"bat.gs, entity", "override Nope: the script has no parameter Nope",
		`override Speed: want a number, got "fast"`,
		`override Mode: "flee" is not one of idle, chase`,
		"params.gs:2:5: parameter Who: needs a type or a default value",
		`params.gs:3:5: parameter Odd: unknown marker key "size"`,
		"behavior boom.gs, entity " + itoaEntity(boom) + ": boom.gs:2:30: goscript: panic: boom",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("errors lack %q:\n%s", want, all)
		}
	}
	if n := strings.Count(all, "override Nope"); n != 1 {
		t.Errorf("an override error was reported %d times, want once", n)
	}
	if n := strings.Count(all, "panic: boom"); n < 2 {
		t.Errorf("a failing Update should run every tick: %d errors", n)
	}
}

func itoaEntity(e ecs.Entity) string { return fmt.Sprintf("%d:%d", e.ID, e.Generation) }

// sendRunner sends one event of each kind on its next Run after fire is
// set.
type sendRunner struct {
	fire        bool
	self, other ecs.Entity
}

func (r *sendRunner) Run(ctx *game.Context) {
	if !r.fire {
		return
	}
	r.fire = false
	system.EventsOf[collision.Enter](ctx.World).Send(collision.Enter{Contact: collision.Contact{Self: r.self, Other: r.other}})
	system.EventsOf[collision.Exit](ctx.World).Send(collision.Exit{Self: r.self, Other: r.other})
	system.EventsOf[physics.Impact](ctx.World).Send(physics.Impact{Self: r.self, Other: r.other})
	system.EventsOf[collision.Stay](ctx.World).Send(collision.Stay{Contact: collision.Contact{Self: r.other, Other: r.self}})
}

func TestBehaviorEvents(t *testing.T) {
	te := newTestEngine(t, map[string]string{"hit.gs": `package behavior
func Enter(self, other) { print("enter", other.test.Tag != nil) }
func Stay(self, other) { print("stay") }
func Exit(self, other) { print("exit") }
func Impact(self, other) { print("impact") }
`})
	self := te.behaviorEntity("hit.gs", nil)
	other := te.w.NewEntity(tTag{})
	send := &sendRunner{self: self, other: other}
	te.e.AddRunner(game.StageSimulate, "send", send)
	te.e.AddRunner(game.StageSimulate, "behaviors", Behaviors())
	gametest.StepUntil(t, te.e, 20, "the script loads", func() bool {
		return StoreOf(te.e.Assets()).Ready(ecs.GetCompOrNil[Behavior](te.w, self).File)
	})
	gametest.Step(t, te.e, 1)
	send.fire = true
	gametest.Step(t, te.e, 3)
	if got := te.out.String(); got != "enter true\nexit\nimpact\n" {
		t.Fatalf("handlers printed %q (Stay's Self is not a behavior)", got)
	}
	if len(te.errors) > 0 {
		t.Fatal(te.errors)
	}
}

func TestBehaviorScenes(t *testing.T) {
	te := newTestEngine(t, map[string]string{"count.gs": `package behavior
func Update(self, dt) {
	bag := self.ScriptData
	if bag["n"] == nil {
		bag["n"] = 0
	}
	bag["n"]++
}
`})
	te.e.AddRunner(game.StageSimulate, "behaviors", Behaviors())
	root := te.behaviorEntity("count.gs", nil)
	pause := game.NewScene("pause", game.SceneOptions{})
	pause.AddRunner(game.StageSimulate, "behaviors", Behaviors())
	var button ecs.Entity
	pause.OnEnter(func(*game.Engine, *game.Scene) {
		button = te.behaviorEntity("count.gs", nil)
		pause.Own(button)
	})
	gametest.StepUntil(t, te.e, 20, "the root behavior runs", func() bool { return te.bagFloat(root, "n") >= 1 })
	te.e.Push(pause)
	gametest.Step(t, te.e, 1)
	frozen := te.bagFloat(root, "n")
	gametest.Step(t, te.e, 3)
	if got := te.bagFloat(root, "n"); got != frozen {
		t.Errorf("the covered root's behavior ran: n %v -> %v", frozen, got)
	}
	if got := te.bagFloat(button, "n"); got < 3 {
		t.Errorf("the pause scene's behavior ran %v times, want at least 3", got)
	}
	te.e.Pop()
	gametest.Step(t, te.e, 2)
	if got := te.bagFloat(root, "n"); got != frozen+2 {
		t.Errorf("after the pop the root's behavior ran %v times, want 2", got-frozen)
	}
}

// TestBehaviorsDisabled: with the runtime disabled no behavior runs, a new
// entity is not spawned, and turning it on again resumes where it stopped.
func TestBehaviorsDisabled(t *testing.T) {
	te := newTestEngine(t, map[string]string{"bat.gs": batV1})
	te.e.AddRunner(game.StageSimulate, "behaviors", Behaviors())
	a := te.behaviorEntity("bat.gs", map[string]any{"Speed": 10.0})
	gametest.StepUntil(t, te.e, 20, "the bat spawns", func() bool { return strings.Contains(te.out.String(), "spawn v1") })

	te.rt.SetEnabled(false)
	if te.rt.Enabled() {
		t.Fatal("Enabled after SetEnabled(false)")
	}
	b := te.behaviorEntity("bat.gs", nil)
	te.w.DeleteEntity(a)
	gametest.Step(t, te.e, 3)
	if got := te.bagFloat(b, "sum"); got != -1 {
		t.Errorf("b ran with scripts off: sum %v", got)
	}
	if out := te.out.String(); strings.Count(out, "spawn v1") != 1 || strings.Contains(out, "despawn") {
		t.Fatalf("scripts ran while off:\n%s", out)
	}
	te.rt.SetEnabled(true)
	gametest.Step(t, te.e, 1)
	if got := te.bagFloat(b, "sum"); got != 40 {
		t.Errorf("b's sum = %v after scripts came back on, want 40", got)
	}
	if out := te.out.String(); strings.Count(out, "spawn v1") != 2 || !strings.Contains(out, "despawn") {
		t.Errorf("turning scripts on did not spawn b and despawn a:\n%s", out)
	}
	if len(te.errors) > 0 {
		t.Fatal(te.errors)
	}
}

// TestBehaviorScrollsPanel: a script changes the speed of one image of a
// parallax panel.
func TestBehaviorScrollsPanel(t *testing.T) {
	te := newTestEngine(t, map[string]string{"wind.gs": `package behavior

func Update(self, dt) {
	self.ParallaxPanel.Look2.Scroll.X = 60
}
`})
	te.e.AddRunner(game.StageSimulate, "behaviors", Behaviors())
	en := te.behaviorEntity("wind.gs", nil)
	ecs.SetComp(te.w, en, gfx.ParallaxPanel{})
	gametest.StepUntil(t, te.e, 20, "the script sets the speed", func() bool {
		return ecs.GetComp[gfx.ParallaxPanel](te.w, en).Look2.Scroll.X == 60
	})
	if len(te.errors) > 0 {
		t.Fatal(te.errors)
	}
}
