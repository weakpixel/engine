package viewer

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/editor/toolshell"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/runtime/sound"
)

// testWAV is a 16-bit stereo PCM WAV at 48 kHz of the given number of
// frames; sample returns the value of frame i, in -1..1.
func testWAV(frames int, sample func(i int) float64) []byte {
	data := make([]byte, 0, frames*4)
	for i := range frames {
		v := uint16(int16(sample(i) * 32767))
		data = binary.LittleEndian.AppendUint16(data, v)
		data = binary.LittleEndian.AppendUint16(data, v)
	}
	b := []byte("RIFF")
	b = binary.LittleEndian.AppendUint32(b, uint32(36+len(data)))
	b = append(b, "WAVEfmt "...)
	b = binary.LittleEndian.AppendUint32(b, 16)
	b = binary.LittleEndian.AppendUint16(b, 1)
	b = binary.LittleEndian.AppendUint16(b, 2)
	b = binary.LittleEndian.AppendUint32(b, 48000)
	b = binary.LittleEndian.AppendUint32(b, 48000*4)
	b = binary.LittleEndian.AppendUint16(b, 4)
	b = binary.LittleEndian.AppendUint16(b, 16)
	b = append(b, "data"...)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(data)))
	return append(b, data...)
}

// sine is half the full scale, 440 Hz at 48 kHz.
func sine(i int) float64 { return 0.5 * math.Sin(2*math.Pi*440*float64(i)/48000) }

// fakeClip records what the preview asks of the player and lets a test end
// the clip.
type fakeClip struct {
	playing bool
	pos     time.Duration
	volume  float64
	plays   int
	closed  bool
}

func (c *fakeClip) Play()                   { c.playing = true; c.plays++ }
func (c *fakeClip) Pause()                  { c.playing = false }
func (c *fakeClip) Playing() bool           { return c.playing }
func (c *fakeClip) Position() time.Duration { return c.pos }
func (c *fakeClip) Seek(d time.Duration)    { c.pos = d }
func (c *fakeClip) SetVolume(v float64)     { c.volume = v }
func (c *fakeClip) Close()                  { c.closed = true }

// end is the player reaching the end of the clip.
func (c *fakeClip) end(d time.Duration) { c.playing, c.pos = false, d }

// audioRig opens an audio file in the viewer over a fake clip.
type audioRig struct {
	t     *testing.T
	v     *Viewer
	view  *audioView
	e     *game.Engine
	src   *input.ManualSource
	clips []*fakeClip
	files fstest.MapFS
	srv   *asset.Server
}

func newAudioRig(t *testing.T, key string, wav []byte) *audioRig {
	t.Helper()
	r := &audioRig{t: t, src: &input.ManualSource{}, files: fstest.MapFS{key: {Data: wav}}}
	old := newClip
	newClip = func(_ sound.PCMStream, _ time.Duration) (clip, error) {
		c := &fakeClip{volume: 1}
		r.clips = append(r.clips, c)
		return c, nil
	}
	t.Cleanup(func() { newClip = old })
	r.v = New().(*Viewer)
	sh := toolshell.New(toolshell.Config{Name: "view", Tool: r.v, Key: key, FS: r.files})
	r.e = game.New(game.Config{
		NoAudio: true, Width: 320, Height: 180, FS: r.files, Tool: sh,
		Input: game.InputConfig{Source: r.src},
	})
	t.Cleanup(r.e.Close)
	r.tick(1)
	var ok bool
	if r.view, ok = r.v.inner.(*audioView); !ok {
		t.Fatalf("the viewer opened %T, want an audio view", r.v.inner)
	}
	return r
}

func (r *audioRig) tick(n int) {
	r.t.Helper()
	for range n {
		if err := r.e.Update(); err != nil {
			r.t.Fatal(err)
		}
	}
}

func (r *audioRig) clip() *fakeClip { return r.clips[len(r.clips)-1] }

func (r *audioRig) invoke(id string) {
	r.t.Helper()
	if _, err := r.v.Invoke(id, nil); err != nil {
		r.t.Fatal(err)
	}
}

func (r *audioRig) set(id string, v any) {
	r.t.Helper()
	raw, _ := json.Marshal(v)
	if err := r.v.Set(id, raw); err != nil {
		r.t.Fatal(err)
	}
}

func (r *audioRig) control(id string) toolshell.Control {
	r.t.Helper()
	c, ok := r.v.State().Find(id)
	if !ok {
		r.t.Fatalf("no control %q", id)
	}
	return c
}

func TestAudioOpensPausedAtZero(t *testing.T) {
	r := newAudioRig(t, "sfx/beep.wav", testWAV(48000, sine))
	r.tick(5)
	if !r.view.peaks.done() {
		t.Error("the waveform of a one second clip is not read after five ticks")
	}
	c := r.clip()
	if c.plays != 0 || c.playing || c.pos != 0 {
		t.Fatalf("clip after open: %+v, want paused at 0 and never played", *c)
	}
	if got := r.control(idAudioPlay).Label; got != "Play" {
		t.Errorf("play label = %q", got)
	}
	for id, want := range map[string]string{"audio.format": "wav", "audio.duration": "1.00"} {
		if got := label(t, r.v, id); got != want {
			t.Errorf("%s = %q, want %q", id, got, want)
		}
	}
	if got := r.v.Capabilities(); len(got) != 2 {
		t.Errorf("capabilities = %v", got)
	}
}

func TestAudioPlayPauseAndScrub(t *testing.T) {
	r := newAudioRig(t, "sfx/beep.wav", testWAV(48000, sine))
	r.invoke(idAudioPlay)
	c := r.clip()
	if !c.playing || r.control(idAudioPlay).Label != "Pause" {
		t.Fatalf("after Play: playing %v, label %q", c.playing, r.control(idAudioPlay).Label)
	}
	r.set(idAudioScrub, 0.25)
	if c.pos != 250*time.Millisecond || !c.playing {
		t.Errorf("after scrub: pos %v, playing %v", c.pos, c.playing)
	}
	if got := label(t, r.v, idAudioTime); got != "0.25" {
		t.Errorf("time = %q", got)
	}
	r.invoke(idAudioPlay)
	if c.playing || c.pos != 250*time.Millisecond {
		t.Errorf("after Pause: playing %v, pos %v, want paused where it was", c.playing, c.pos)
	}
	r.set(idAudioVolume, 0.4)
	if c.volume != 0.4 {
		t.Errorf("volume = %v", c.volume)
	}
}

func TestAudioEnterKey(t *testing.T) {
	r := newAudioRig(t, "sfx/beep.wav", testWAV(48000, sine))
	for _, want := range []bool{true, false} {
		r.src.Frame.Keys.Set(input.KeyEnter)
		r.tick(1)
		r.src.Frame.Keys.Clear(input.KeyEnter)
		r.tick(1)
		if r.clip().playing != want {
			t.Fatalf("after Enter: playing = %v, want %v", r.clip().playing, want)
		}
	}
}

func TestAudioEnd(t *testing.T) {
	r := newAudioRig(t, "sfx/beep.wav", testWAV(48000, sine))
	r.invoke(idAudioPlay)
	c := r.clip()
	c.end(time.Second)
	r.tick(1)
	if c.playing || c.pos != 0 || r.control(idAudioPlay).Label != "Play" {
		t.Errorf("end without loop: %+v, want stopped at 0", *c)
	}
	r.invoke(idAudioPlay) // plays the clip again
	if !c.playing {
		t.Fatal("Play after the end did not play")
	}

	r.set(idAudioLoop, true)
	c.end(time.Second)
	r.tick(1)
	if !c.playing || c.pos != 0 || c.plays != 3 {
		t.Errorf("end with loop: %+v, want playing again from 0", *c)
	}
	r.invoke(idAudioPlay) // Pause
	if c.playing {
		t.Error("Pause did not stop a looping clip")
	}
}

func TestAudioReloadNeverPlays(t *testing.T) {
	r := newAudioRig(t, "sfx/beep.wav", testWAV(48000, sine))
	r.invoke(idAudioPlay)
	first := r.clip()
	first.pos = 300 * time.Millisecond

	// A new version of the file: the store's version moves on a reload.
	st := sound.MusicStoreOf(r.e.Assets())
	r.view.ver = st.Version(r.view.handle) - 1 // as if the store had reloaded
	r.tick(1)
	if !first.closed {
		t.Error("the old clip was not closed")
	}
	if len(r.clips) != 2 {
		t.Fatalf("clips = %d, want a new one", len(r.clips))
	}
	if c := r.clip(); c.plays != 0 || c.playing || c.pos != 0 {
		t.Errorf("clip after reload: %+v, want paused at 0", *c)
	}
	if r.control(idAudioPlay).Label != "Play" {
		t.Error("the button still says Pause after a reload")
	}
}

func TestAudioSwitchClosesClip(t *testing.T) {
	r := newAudioRig(t, "sfx/beep.wav", testWAV(48000, sine))
	r.invoke(idAudioPlay)
	c := r.clip()
	r.v.Close(r.view.shell)
	if !c.closed {
		t.Error("Close left the clip open")
	}
}

func TestAudioEmptyClip(t *testing.T) {
	r := newAudioRig(t, "sfx/none.wav", testWAV(0, sine))
	if !r.control(idAudioPlay).Disabled {
		t.Error("Play is enabled for an empty clip")
	}
	r.invoke(idAudioPlay)
	if r.clip().plays != 0 {
		t.Error("an empty clip played")
	}
}

func TestAudioUnknownControl(t *testing.T) {
	r := newAudioRig(t, "sfx/beep.wav", testWAV(4800, sine))
	if err := r.v.Set("audio.nope", json.RawMessage(`1`)); err == nil || !strings.Contains(err.Error(), "unknown control") {
		t.Errorf("Set unknown = %v", err)
	}
	if _, err := r.v.Invoke("audio.nope", nil); err == nil {
		t.Error("Invoke unknown succeeded")
	}
}

func TestAudioBadFile(t *testing.T) {
	v := New().(*Viewer)
	sh := toolshell.New(toolshell.Config{Name: "view", Tool: v, Key: "bad.ogg"})
	e := game.New(game.Config{
		NoAudio: true, Width: 320, Height: 180,
		FS: fstest.MapFS{"bad.ogg": {Data: []byte("not ogg")}}, Tool: sh,
	})
	defer e.Close()
	if err := v.Open(sh, "bad.ogg"); err == nil || !strings.Contains(err.Error(), "bad.ogg") {
		t.Errorf("Open of a broken file = %v, want an error naming it", err)
	}
}

// The silent clip, used without an audio device, keeps time like a player.
func TestSilentClip(t *testing.T) {
	now := time.Unix(0, 0)
	c := &silentClip{clock: wallClock{length: time.Second, now: func() time.Time { return now }}}
	if c.Playing() || c.Position() != 0 {
		t.Fatal("a new clip is not paused at 0")
	}
	c.Play()
	now = now.Add(400 * time.Millisecond)
	if !c.Playing() || c.Position() != 400*time.Millisecond {
		t.Errorf("playing: %v at %v", c.Playing(), c.Position())
	}
	c.Pause()
	now = now.Add(time.Second)
	if c.Position() != 400*time.Millisecond {
		t.Errorf("paused moved to %v", c.Position())
	}
	c.Seek(900 * time.Millisecond)
	c.Play()
	now = now.Add(time.Second)
	if c.Playing() || c.Position() != time.Second {
		t.Errorf("at the end: playing %v at %v, want stopped at 1s", c.Playing(), c.Position())
	}
}

// fakePlayer stands in for Ebiten's player: its position is what a test
// sets, as Ebiten reports 0 in a browser page before the first click.
type fakePlayer struct {
	playing bool
	pos     time.Duration
}

func (p *fakePlayer) Play()                             { p.playing = true }
func (p *fakePlayer) Pause()                            { p.playing = false }
func (p *fakePlayer) IsPlaying() bool                   { return p.playing }
func (p *fakePlayer) Position() time.Duration           { return p.pos }
func (p *fakePlayer) SetPosition(d time.Duration) error { p.pos = d; return nil }
func (p *fakePlayer) SetVolume(float64)                 {}
func (p *fakePlayer) Close() error                      { return nil }

// Before the audio context is ready the clip's position comes from the wall
// clock, so a seek holds and playing moves on from it; once it is ready,
// the player's position is used.
func TestEbitenClipPositionBeforeReady(t *testing.T) {
	now := time.Unix(0, 0)
	ready := false
	p := &fakePlayer{}
	c := &ebitenClip{p: p, ready: func() bool { return ready }, clock: wallClock{length: 5 * time.Second, now: func() time.Time { return now }}}

	c.Seek(2500 * time.Millisecond)
	if c.Position() != 2500*time.Millisecond || p.pos != 2500*time.Millisecond {
		t.Fatalf("after seek: clip %v, player %v", c.Position(), p.pos)
	}
	c.Play()
	p.pos = 0 // what Ebiten reports while not ready
	now = now.Add(time.Second)
	if got := c.Position(); got != 3500*time.Millisecond {
		t.Errorf("playing before ready: %v, want 3.5s", got)
	}
	c.Pause()
	now = now.Add(time.Second)
	if got := c.Position(); got != 3500*time.Millisecond {
		t.Errorf("paused moved to %v", got)
	}
	c.Play()
	now = now.Add(10 * time.Second)
	p.playing = false // the player reached the end
	if c.Playing() || c.Position() != 5*time.Second {
		t.Errorf("at the end: playing %v at %v, want stopped at 5s", c.Playing(), c.Position())
	}

	ready = true
	p.pos = 1234 * time.Millisecond
	if got := c.Position(); got != p.pos {
		t.Errorf("ready: %v, want the player's %v", got, p.pos)
	}
}
