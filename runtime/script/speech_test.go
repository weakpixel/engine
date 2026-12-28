package script

import (
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/speech"
)

// talker says one line on its first Update and prints its speech events.
const talker = `package behavior
var said = false
func Update(self, dt) {
	if !said {
		said = true
		speech.Say(self, "Hello there.")
	}
}
func Speech(self, kind, line) {
	if kind == speech.Started {
		print("started", line)
	}
	if kind == speech.Completed {
		print("completed", line, speech.Speaking(self))
	}
}
`

func TestSpeechNamespace(t *testing.T) {
	te := newTestEngine(t, map[string]string{"talker.gs": talker})
	speech.Install(te.e, speech.Config{})
	te.e.AddRunner(game.StageSimulate, "behaviors", Behaviors())
	h := Load(te.e.Assets().Global(), "talker.gs")
	e := te.w.NewEntity(gfx.Transform{}, gfx.Label{}, speech.Speaker{Voice: speech.LoadVoice(te.e.Assets().Global(), "chirpy"), Speed: 4}, Behavior{File: h})
	gametest.StepUntil(t, te.e, 60*20, "the behavior hears the line complete", func() bool {
		return strings.Contains(te.out.String(), "completed")
	})
	if out := te.out.String(); !strings.Contains(out, "started 1") || !strings.Contains(out, "completed 1 false") {
		t.Fatalf("output %q, want the Started and Completed events of line 1", out)
	}
	if got := ecs.GetComp[gfx.Label](te.w, e).Text; got != "Hello there." {
		t.Fatalf("label %q", got)
	}
	if len(te.errors) > 0 {
		t.Fatal(te.errors)
	}
}

func TestSpeechErrors(t *testing.T) {
	te := newTestEngine(t, nil)
	mute := te.w.NewEntity(gfx.Transform{})
	m := te.load(t, `
func say(e) { speech.Say(e, "hi") }
func play(e) { speech.Play(e, 0) }
`)
	if _, err := te.call(t, m, "say", te.entity(mute)); err == nil || !strings.Contains(err.Error(), "speech.Say: speech is not installed") {
		t.Fatalf("without speech.Install: %v", err)
	}
	speech.Install(te.e, speech.Config{})
	tests := []struct{ fn, want string }{
		{"say", "speech.Say: Say on an entity without a SpeechVoice and without a voice"},
		{"play", "speech.Play: Play on an entity without a DialogueBox"},
	}
	for _, tt := range tests {
		t.Run(tt.fn, func(t *testing.T) {
			if _, err := te.call(t, m, tt.fn, te.entity(mute)); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("%s: %v, want %q", tt.fn, err, tt.want)
			}
		})
	}
}
