package scriptgame

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/support/gameconfig"
	"github.com/weakpixel/engine/runtime/room"
	"github.com/weakpixel/engine/runtime/script"
)

// behaviorsProbe has one system per stage that prints its stage's name, so
// the order of a tick shows where the behaviors runner sits among them.
const behaviorsProbe = `package probe

type Input struct{}

func (p *Input) Update(dt) { print("input") }

type Simulate struct{}

func (p *Simulate) Update(dt) { print("simulate") }

type Camera struct{}

func (p *Camera) Update(dt) { print("runtime/camera") }

type Post struct{}

func (p *Post) Update(dt) { print("post") }
`

// behaviorsMain is the part of main that every case has; a case adds its
// calls to behaviors.
const behaviorsMain = `package main

func main() {
	engine.Resolution(64, 64)
	engine.System(engine.Input, "input", "global/lib/probe", "Input")
	engine.System(engine.Simulate, "simulate", "global/lib/probe", "Simulate")
	engine.System(engine.Camera, "runtime/camera", "global/lib/probe", "Camera")
	engine.System(engine.Post, "post", "global/lib/probe", "Post")
	%s
	engine.StartWorld("one/one.world.json", "", "")
}
`

// runBehaviors loads a game whose main is behaviorsMain with extra, with the
// game.json text config (none when empty), runs it for a few ticks after its
// room is up and returns the lines the scripts printed, and the error of
// loading the game.
func runBehaviors(t *testing.T, extra, config string) ([]string, error) {
	t.Helper()
	files := fstest.MapFS{
		"global/lib/probe/probe.gs": {Data: []byte(behaviorsProbe)},
		"global/object.gs":          {Data: []byte("package behavior\n\nfunc Update(self, dt) { print(\"behavior\") }\n")},
		"one/one.world.json": {Data: []byte(`{"format":"weakpixel.world","version":0,"defaultRoom":"a","tileSize":{"x":8,"y":8},
			"layers":[{"id":"main","kind":"objects"}],"tilesets":[],"rooms":[` +
			scrollRoom("a", 0, scrollObject("thing", 8, `"Script":{"File":"global/object.gs"}`)) + `]}`)},
	}
	src := Source{Name: "game.gs", Text: []byte(strings.Replace(behaviorsMain, "%s", extra, 1))}
	if config != "" {
		src.ConfigName, src.Config = gameconfig.FileName, []byte(config)
	}
	g, err := Load(src)
	if err != nil {
		return nil, err
	}
	cfg, err := g.Config(game.Config{}, files)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ = gametest.Config(cfg)
	cfg.OnAssetError = func(err error) { t.Error(err) }
	e := game.New(cfg)
	t.Cleanup(e.Close)
	var out strings.Builder
	g.Setup(e, script.Config{Output: &out, OnError: func(err error) { t.Error(err) }})
	g.Start(e)
	rooms := ecs.GetResource[room.Rooms](e.World())
	gametest.StepUntil(t, e, 120, "the room", func() bool { return rooms.Current() != nil && !rooms.Busy() })
	out.Reset()
	gametest.Step(t, e, 8)
	return strings.Fields(out.String()), nil
}

// stageBefore returns the line before the last "behavior", the system of the
// stage that the runner follows, "" when it never ran.
func stageBefore(lines []string) string {
	i := slices.Index(lines, "behavior")
	if i < 1 {
		return ""
	}
	return lines[i-1]
}

// TestBehaviorsDefault: without a call and without the key, the behaviors
// run every tick in Simulate, after the systems of main there.
func TestBehaviorsDefault(t *testing.T) {
	lines, err := runBehaviors(t, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if n := slices.Index(lines, "behavior"); n < 0 {
		t.Fatalf("no behavior ran: %v", lines)
	}
	if got := stageBefore(lines); got != "simulate" {
		t.Errorf("behaviors follow %q, want the system of simulate", got)
	}
	if n := count(lines, "behavior"); n != count(lines, "simulate") {
		t.Errorf("%d behavior runs in %d ticks", n, count(lines, "simulate"))
	}
}

func count(lines []string, s string) int {
	n := 0
	for _, l := range lines {
		if l == s {
			n++
		}
	}
	return n
}

// TestBehaviorsConfig: "scripts.objects" of game.json picks the stage, and "none"
// runs no behaviors.
func TestBehaviorsConfig(t *testing.T) {
	for _, stage := range gameconfig.ObjectScriptStages {
		t.Run(stage, func(t *testing.T) {
			lines, err := runBehaviors(t, "", `{"scripts": {"objects": "`+stage+`"}}`)
			if err != nil {
				t.Fatal(err)
			}
			if stage == gameconfig.ObjectScriptsNone {
				if n := count(lines, "behavior"); n != 0 {
					t.Errorf("%d behavior runs, want none", n)
				}
				if count(lines, "simulate") == 0 {
					t.Error("the game did not run")
				}
				return
			}
			if got := stageBefore(lines); got != stage {
				t.Errorf("behaviors follow %q, want %q", got, stage)
			}
			if n := count(lines, "behavior"); n != count(lines, stage) {
				t.Errorf("%d behavior runs in %d ticks", n, count(lines, stage))
			}
		})
	}
}

// TestBehaviorsExplicit: a call places the runner and the default does not
// add a second one.
func TestBehaviorsExplicit(t *testing.T) {
	lines, err := runBehaviors(t, "engine.Behaviors(engine.Camera)", "")
	if err != nil {
		t.Fatal(err)
	}
	if got := stageBefore(lines); got != "runtime/camera" {
		t.Errorf("behaviors follow %q, want camera", got)
	}
	if n := count(lines, "behavior"); n != count(lines, "runtime/camera") {
		t.Errorf("%d behavior runs in %d ticks: a second runner?", n, count(lines, "runtime/camera"))
	}
}

// TestBehaviorsErrors: two calls, and a call with the key, are errors that
// say so.
func TestBehaviorsErrors(t *testing.T) {
	tests := []struct {
		name, extra, config string
		want                []string
	}{
		{"twice", "engine.Behaviors(engine.Simulate)\n\tengine.Behaviors(engine.Camera)", "", []string{"engine.Behaviors", "called twice"}},
		{"both", "engine.Behaviors(engine.Simulate)", `{"scripts": {"objects": "post"}}`, []string{"engine.Behaviors", `sets "scripts.objects" too; keep one of them`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := runBehaviors(t, tt.extra, tt.config)
			if err == nil {
				t.Fatal("no error")
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error = %v\nwant %q", err, want)
				}
			}
		})
	}
}

// TestObjectScriptStageNames: the names of game.json are those of the engine's
// stages, and every stage has one.
func TestObjectScriptStageNames(t *testing.T) {
	var stages []string
	for st := game.StageInput; st.String() != "invalid"; st++ {
		stages = append(stages, st.String())
	}
	var names []string
	for _, name := range gameconfig.ObjectScriptStages {
		if name != gameconfig.ObjectScriptsNone {
			names = append(names, name)
		}
	}
	if !slices.Equal(stages, names) {
		t.Errorf("ObjectScriptStages = %v, the engine's stages are %v", names, stages)
	}
}
