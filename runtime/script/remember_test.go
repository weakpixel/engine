package script

import (
	"slices"
	"strings"
	"testing"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/runtime/room"
)

// rememberWorld has a room a with a chest that the room remembers, a box that
// it does not, and a target the chest refers to, and a room b.
const rememberWorld = `{"format":"weakpixel.world","version":0,"defaultRoom":"a","tileSize":{"x":8,"y":8},
	"tilesets":[],"layers":[{"id":"main","kind":"objects"}],
	"rooms":[{"id":"a","position":{"x":0,"y":0},"size":{"x":16,"y":8},"objects":[
		{"id":"chest","components":{"Remember":{},"Script":{"File":"chest.gs","Params":{"Name":"gold","Look":"a.png"},"Refs":{"Target":"post"}}}},
		{"id":"box","components":{"Script":{"File":"chest.gs"}}},
		{"id":"post","components":{}}]},
	{"id":"b","position":{"x":16,"y":0},"size":{"x":16,"y":8},"objects":[]}]}`

const chestScript = `package behavior

var Open = false
var Count = 0
var Heat = 0.5
var Name = "none"
var At = vec2(1, 2)
var Tint = rgba(1, 2, 3, 255)
var Look Sprite
var Other Sprite
var Target Entity

func Spawn(self) {
	print("spawn", Open, Count, Heat, Name, At, Tint, Look != nil, Other != nil, world.Alive(Target))
	Open = true
	Count++
	Heat = 0.25
	Name = Name + "!"
	At = vec2(3, 4)
	Tint = rgba(9, 9, 9, 255)
}
`

// TestRememberParams: a chest that the room remembers has the parameters it
// had when the room was left, before its Spawn runs, and any other object
// those of the file.
func TestRememberParams(t *testing.T) {
	files := roomTestFiles()
	files["a.png"] = files["t.png"]
	files["w.world.json"], files["chest.gs"] = rememberWorld, chestScript
	te := newTestEngine(t, files)
	te.e.AddRunner(game.StageSimulate, "behaviors", Behaviors())
	rooms := room.Install(te.e, room.Config{OnError: func(err error) { te.errors = append(te.errors, err) }})
	visit := func(id string) string {
		t.Helper()
		te.out.Reset()
		rooms.GoTo(id, "", room.InWorld("w.world.json"), room.With("cut"))
		gametest.StepUntil(t, te.e, 60, "the room", func() bool { return !rooms.Busy() })
		gametest.Step(t, te.e, 2)
		if len(te.errors) > 0 {
			t.Fatal(te.errors)
		}
		lines := strings.Split(strings.TrimSpace(te.out.String()), "\n")
		slices.Sort(lines)
		return strings.Join(lines, "\n")
	}
	first := visit("a")
	if !strings.Contains(first, "spawn false 0 0.5 gold") || !strings.Contains(first, "true false true") {
		t.Fatalf("first visit:\n%s", first)
	}
	visit("b")
	second := visit("a")
	if !strings.Contains(second, "spawn true 1 0.25 gold!") || !strings.Contains(second, "true false true") || !strings.Contains(second, "spawn false 0 0.5 none") {
		t.Fatalf("second visit:\n%s", second)
	}
	visit("b")
	if third := visit("a"); !strings.Contains(third, "spawn true 2 0.25 gold!!") {
		t.Fatalf("third visit:\n%s", third)
	}

	// Without a run of the scripts the values stay what they were.
	visit("b")
	te.rt.SetEnabled(false)
	visit("a")
	visit("b")
	te.rt.SetEnabled(true)
	if got := visit("a"); !strings.Contains(got, "spawn true 3 0.25 gold!!!") {
		t.Fatalf("after a visit without scripts:\n%s", got)
	}

	m := te.load(t, `
func forget() { room.Forget() }
func forgetRoom() { room.ForgetRoom("a") }`)
	for _, fn := range []string{"forget", "forgetRoom"} {
		if _, err := te.call(t, m, fn); err != nil {
			t.Fatal(err)
		}
		visit("b")
		if got := visit("a"); !strings.Contains(got, "spawn false 0 0.5 gold") {
			t.Fatalf("after %s:\n%s", fn, got)
		}
	}
}
