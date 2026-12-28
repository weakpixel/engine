package editor

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/runtime/room"
)

// probe is a transition that records what the preview shows it.
type probe struct {
	frames []room.Frame
	ended  int
}

func (p *probe) Begin(f *room.Frame)  { p.frames = append(p.frames, *f) }
func (p *probe) Update(f *room.Frame) { p.frames = append(p.frames, *f) }
func (p *probe) End(*room.Frame)      { p.ended++ }

func (p *probe) phase() room.Phase { return p.frames[len(p.frames)-1].Phase }

// previewFixture is playFixture with the transition "probe" and a clock that
// moves 20 ms per tick (previewTicks).
func previewFixture(t *testing.T) (*fixture, *probe, *time.Time) {
	t.Helper()
	f, d := playFixture(t, room.Config{}, worldObject("rock", "actors", 8, 8, 0))
	now := time.Now()
	f.s.now = func() time.Time { return now }
	p := &probe{}
	d.RegisterTimed("probe", p, 0.1, 0.1)
	return f, p, &now
}

func previewTicks(f *fixture, now *time.Time, n int) {
	for range n {
		*now = now.Add(20 * time.Millisecond)
		f.update()
	}
}

// TestPreviewTransition: the preview goes to the next room at the swap and
// comes back at the end, without an event.
func TestPreviewTransition(t *testing.T) {
	f, p, now := previewFixture(t)
	f.s.Select("rock")
	f.updates(camSettleTicks + 2)
	cam, events := *f.e.Camera(), len(f.events)
	if err := f.s.PreviewTransition("probe", ""); err != nil {
		t.Fatal(err)
	}
	previewTicks(f, now, 3)
	if p.phase() != room.Out || f.e.Camera().Pos != cam.Pos {
		t.Errorf("phase %v, camera %v, want Out in the open room", p.phase(), f.e.Camera().Pos)
	}
	previewTicks(f, now, 5)
	loft := f.s.world.maps["loft"].room.Bounds()
	if want := loft.Min.Add(loft.Max).Mul(0.5); p.phase() != room.In || f.e.Camera().Pos != want {
		t.Errorf("phase %v, camera %v, want In at the loft's middle %v", p.phase(), f.e.Camera().Pos, want)
	}
	previewTicks(f, now, 10)
	if p.ended != 1 || f.e.Camera().Pos != cam.Pos || f.e.Camera().Zoom != cam.Zoom {
		t.Errorf("ended %d times, camera %+v, want it back at %+v", p.ended, *f.e.Camera(), cam)
	}
	f.updates(camSettleTicks + 2)
	if len(f.events) != events || !slices.Equal(f.s.Selected(), []string{"rock"}) {
		t.Errorf("events %v, selection %v", f.events[events:], f.s.Selected())
	}
}

// TestPreviewTransitionEnds: whatever the user or the host does next ends it.
func TestPreviewTransitionEnds(t *testing.T) {
	for _, c := range []struct {
		name string
		do   func(f *fixture)
	}{
		{"click", func(f *fixture) { f.mouse(10, 10, input.MouseLeft) }},
		{"key", func(f *fixture) { f.src.Frame.Keys.Set(input.KeySpace) }},
		{"text", func(f *fixture) { f.apply(rowText(worldObject("rock", "actors", 9, 8, 0))) }},
		{"open", func(f *fixture) {
			if err := f.s.OpenAt("w.world.json", []byte(rowText())); err != nil {
				t.Fatal(err)
			}
		}},
		{"runtime/camera", func(f *fixture) { f.s.SetCamera(gfx.Vec2{X: 1, Y: 2}, 3) }},
		{"frame", func(f *fixture) { f.s.Frame() }},
		{"play", func(f *fixture) { f.s.Play() }},
		{"another", func(f *fixture) {
			if err := f.s.PreviewTransition("cut", ""); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, p, now := previewFixture(t)
			if err := f.s.PreviewTransition("probe", ""); err != nil {
				t.Fatal(err)
			}
			previewTicks(f, now, 8) // past the swap
			c.do(f)
			previewTicks(f, now, 1)
			if p.ended != 1 {
				t.Errorf("ended %d times, want once", p.ended)
			}
			if c.name == "runtime/camera" && f.e.Camera().Pos != (gfx.Vec2{X: 1, Y: 2}) {
				t.Errorf("camera %v, want the host's", f.e.Camera().Pos)
			}
			if len(f.s.Selected()) != 0 {
				t.Errorf("the click that ends the preview selected %v", f.s.Selected())
			}
		})
	}
}

func TestPreviewTransitionTarget(t *testing.T) {
	f, p, _ := previewFixture(t)
	for target, want := range map[string]string{"loft": "loft", "": "loft", "elsewhere": "loft", "start": "loft"} {
		if err := f.s.PreviewTransition("probe", target); err != nil {
			t.Fatal(err)
		}
		if got := p.frames[len(p.frames)-1]; got.From != "start" || got.To != want {
			t.Errorf("target %q: from %q to %q, want %q", target, got.From, got.To, want)
		}
	}
	// In a world of one room it goes to a place beside it.
	text := rowText()
	i, j := strings.Index(text, `{"id":"loft"`), strings.LastIndex(text, "]}")
	if i < 0 {
		t.Fatal("no loft in the text")
	}
	f.apply(strings.TrimRight(strings.TrimSpace(text[:i]), ",") + text[j:])
	f.settleRooms()
	if err := f.s.PreviewTransition("probe", ""); err != nil {
		t.Fatal(err)
	}
	if got := p.frames[len(p.frames)-1].To; got != "" {
		t.Errorf("one room: goes to %q", got)
	}
	f.s.showRoom("")
	view := f.e.Camera().WorldBounds(f.s.screenSize())
	if r := f.s.world.rooms[0].Rect(); view.Min.X < r.Max.X || view.Min.Y < r.Max.Y {
		t.Errorf("view %v shows the room %v", view, r)
	}
}

func TestPreviewTransitionRefuses(t *testing.T) {
	f, _, _ := previewFixture(t)
	if err := f.s.PreviewTransition("nope", ""); err == nil || !strings.Contains(err.Error(), `unknown transition "nope"`) {
		t.Errorf("unknown name: %v", err)
	}
	f.s.Play()
	if err := f.s.PreviewTransition("probe", ""); err == nil {
		t.Error("previewed in Play")
	}
	f.s.Stop()
	if err := f.s.OpenAt("w.world.json", []byte(rowText())); err != nil {
		t.Fatal(err)
	}
	f.settleRooms()
	if err := f.s.PreviewTransition("probe", ""); err == nil {
		t.Error("previewed in the overview")
	}
	plain := worldFixture(t, "w.world.json#start", worldText(startAt, "[0]"))
	if err := plain.s.PreviewTransition("fade", ""); err == nil || len(plain.s.Transitions().Names) != 0 {
		t.Errorf("a game without a director: %v, %v", err, plain.s.Transitions())
	}
}
