package script

import (
	"strings"
	"testing"

	"github.com/weakpixel/engine/collision"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
)

// The acceptance test of behaviors: a prefab with a script:Behavior, a bag
// and a collider, placed by a level with a parameter override, moves,
// counts a hit from a real collision, despawns itself and runs Despawn.

const hitBat = `
var Speed = 1.0 // +script:param min=0
var live = 0

func Spawn(self) {
	live++
	print("spawn", Speed, self.script.Bag["hits"])
}

func Update(self, dt) {
	self.gfx.Transform.Pos.Y += Speed
}

func Enter(self, other) {
	bag := self.script.Bag
	bag["hits"]++
	print("hit", bag["hits"])
	if bag["hits"] >= 1 {
		world.Despawn(self)
	}
}

func Despawn(self) {
	live--
	print("gone", live)
}
`

const batPrefab = `{"objects":[{"group":"gfx","class":"Visual","components":{
	"gfx:Transform":{"Pos":{"X":0,"Y":0},"Scale":{"X":1,"Y":1}},
	"gfx:Sprite":{"ID":""},
	"script:Behavior":{"Script":"bat.gs","Params":{"Speed":1}},
	"script:Bag":{"hits":0},
	"collision:Collider":{"Size":{"X":4,"Y":4},"Layer":1,"Mask":1}}}]}`

const batLevel = `{"objects":[
	{"id":"bat","prefab":"bat.prefab.json","components":{"script:Behavior":{"Params":{"Speed":5}}}},
	{"id":"wall","group":"gfx","class":"Visual","components":{
		"gfx:Transform":{"Pos":{"X":0,"Y":12},"Scale":{"X":1,"Y":1}},
		"gfx:Sprite":{"ID":""},
		"collision:Collider":{"Size":{"X":40,"Y":4},"Layer":1,"Static":true}}}]}`

func TestBehaviorLevel(t *testing.T) {
	te := newTestEngine(t, map[string]string{"bat.gs": hitBat, "bat.prefab.json": batPrefab, "lvl.json": batLevel})
	col := collision.NewSystem(te.w, collision.Config{})
	te.e.AddRunner(game.StageSimulate, Behaviors(), game.Wrap(col))
	l, err := te.e.LoadLevel("lvl.json")
	if err != nil {
		t.Fatal(err)
	}
	gametest.StepUntil(t, te.e, 60, "the bat is gone", func() bool { return strings.Contains(te.out.String(), "gone") })
	if len(te.errors) > 0 {
		t.Fatal(te.errors)
	}
	out := te.out.String()
	// Speed 5 from the level, the bag's hits from the prefab; the bat moved
	// 5 a tick until it touched the wall at 12 (its bottom at 4 + y).
	if !strings.HasPrefix(out, "spawn 5 0\n") || !strings.Contains(out, "hit 1\ngone 0\n") {
		t.Fatalf("output:\n%s", out)
	}
	bat := l.Objects()[0].Entity
	if te.w.IsAlive(bat) {
		t.Fatal("the bat is alive after despawning itself")
	}
	if n := strings.Count(out, "gone"); n != 1 {
		t.Fatalf("Despawn ran %d times", n)
	}
	gametest.Step(t, te.e, 3)
	if strings.Count(te.out.String(), "gone") != 1 {
		t.Fatal("Despawn ran again")
	}
}
