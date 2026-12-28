package viewer

import (
	"encoding/json"
	"fmt"
	"image/color"
	"path"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/editor/toolshell"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/runtime/sound"
)

// The control IDs of the audio preview. The playback ones are the
// well-known IDs of the preview.playback and preview.scrubbing capabilities
// (doc/design/tool-protocol.md#capabilities).
const (
	idAudioPlay   = "playback.play"
	idAudioScrub  = "playback.scrub"
	idAudioTime   = "playback.time"
	idAudioLoop   = "audio.loop"
	idAudioVolume = "audio.volume"
)

// peakBudget is the wall time one tick spends reading the waveform, so a
// long track fills in over several ticks and never stalls one: the audio
// callback of a browser page runs on the same thread, and a long tick makes
// playback stutter. A budget in audio seconds would not do: decoding is
// many times slower in a browser than natively.
const peakBudget = 3 * time.Millisecond

// audioView previews a sound or music file: it plays the clip, with a
// timeline, loop and volume, over the clip's waveform. Opening a file never
// starts playback: the clip waits at 0:00 until Play.
//
// The clip is loaded as [sound.Music] (it stays compressed and is decoded
// while it plays) and plays through its own player, not through the
// engine's audio system, which cannot pause or seek. It is not mixed
// through the Mixer's buses.
type audioView struct {
	shell *toolshell.Shell
	scope *asset.Scope
	key   string

	handle gfx.MusicHandle
	// ver is the track's version when it was opened, to notice a reload.
	ver uint32
	m   *sound.Music

	clip clip
	// playing is the user's intent: set by Play, cleared by Pause and at
	// the end of a clip that does not loop. Sync compares it with the
	// clip to notice the end.
	playing bool
	loop    bool
	volume  float64
	peaks   *peaks
	// silent is set when there is no audio device: the clip keeps time and
	// makes no sound.
	silent bool
}

var _ toolshell.Capable = (*audioView)(nil)

// Capabilities implements [toolshell.Capable]: Studio draws Play and Pause
// in its toolbar and the timeline under the view for these.
func (*audioView) Capabilities() []string { return []string{"preview.playback", "preview.scrubbing"} }

// Open implements [toolshell.Tool]: it loads the file and makes a paused
// clip at 0. It never plays.
func (v *audioView) Open(s *toolshell.Shell, key string) error {
	v.shell, v.key, v.volume = s, key, 1
	h, err := sound.LoadMusicSync(v.scope, key)
	if err != nil {
		return fmt.Errorf("view: %w", err)
	}
	v.handle = h
	if err := v.attach(); err != nil {
		return fmt.Errorf("view: %s: %w", path.Base(key), err)
	}
	s.Frame(gfx.Rect{Max: gfx.Vec2{X: 64, Y: 32}}) // nothing to frame: keep the camera sane
	return nil
}

// store is the engine's track store.
func (v *audioView) store() sound.MusicStore {
	return sound.MusicStoreOf(v.shell.Engine().Assets())
}

// attach makes the clip and the waveform of the loaded track, paused at 0.
func (v *audioView) attach() error {
	st := v.store()
	v.m, v.ver = st.Get(v.handle), st.Version(v.handle)
	stream, err := v.m.Open()
	if err != nil {
		return err
	}
	c, err := newClip(stream, v.m.Duration)
	if err != nil {
		return err
	}
	_, isSilent := c.(*silentClip)
	v.clip, v.silent, v.playing = c, isSilent, false
	c.SetVolume(v.volume)
	// The waveform reads its own decoder at the file's rate: resampling is
	// most of the decoding cost, and a waveform does not need it.
	if wave, _, err := v.m.OpenAtFileRate(); err == nil {
		v.peaks = newPeaks(wave)
	}
	return nil
}

// detach stops and closes the clip.
func (v *audioView) detach() {
	if v.clip != nil {
		v.clip.Close()
		v.clip = nil
	}
	v.playing, v.peaks = false, nil
}

// close implements [closer].
func (v *audioView) close(*toolshell.Shell) { v.detach() }

// seconds is d in seconds.
func seconds(d time.Duration) float64 { return d.Seconds() }

// togglePlay is Play or Pause. Play at the end of the clip starts over.
func (v *audioView) togglePlay() {
	if v.clip == nil || v.m.Duration <= 0 {
		return
	}
	if v.playing {
		v.clip.Pause()
		v.playing = false
		return
	}
	if v.clip.Position() >= v.m.Duration {
		v.clip.Seek(0)
	}
	v.clip.Play()
	v.playing = true
}

// Update implements [toolshell.Tool]: Enter plays and pauses.
func (v *audioView) Update(s *toolshell.Shell) {
	if s.Down(input.KeyControlLeft) || s.Down(input.KeyControlRight) || s.Down(input.KeyMetaLeft) || s.Down(input.KeyMetaRight) {
		return
	}
	if s.Pressed(input.KeyEnter) {
		v.togglePlay()
	}
}

// Sync implements [toolshell.Syncer]: it follows a reload of the file,
// handles the end of the clip and reads some more of the waveform.
func (v *audioView) Sync(s *toolshell.Shell) {
	if v.clip == nil {
		return
	}
	if v.store().Version(v.handle) != v.ver {
		// A reloaded file is a new clip: stopped, at 0, never started again.
		v.detach()
		if err := v.attach(); err != nil {
			s.ReportError(fmt.Errorf("view: %s: %w", path.Base(v.key), err))
		}
		return
	}
	if v.playing && !v.clip.Playing() {
		// The clip ended: a loop goes on, anything else waits at 0.
		v.clip.Seek(0)
		if v.loop {
			v.clip.Play()
		} else {
			v.playing = false
		}
	}
	if v.peaks != nil && !v.peaks.done() {
		v.peaks.stepFor(peakBudget, time.Now)
	}
}

// Colours of the waveform: the played part, the rest and the playhead.
var (
	wavePlayed   = color.RGBA{R: 90, G: 150, B: 255, A: 255}
	wavePlayhead = color.RGBA{R: 255, G: 255, B: 255, A: 255}
)

// Draw implements [toolshell.Tool]: the waveform with the playhead, in the
// free area of the window.
func (v *audioView) Draw(s *toolshell.Shell, screen ebiten.FinalScreen) {
	if v.clip == nil || v.peaks == nil {
		return
	}
	free := s.FreeRect()
	const margin = 24
	w := free.Dx() - 2*margin
	if w < 8 {
		return
	}
	h := float32(min(max(free.Dy()/3, 80), 320))
	x0 := float32(free.Min.X + margin)
	mid := float32(free.Min.Y) + float32(free.Dy())/2

	bg := s.Background()
	dark := 0.299*float64(bg.R)+0.587*float64(bg.G)+0.114*float64(bg.B) < 128
	rest := color.RGBA{R: 120, G: 120, B: 120, A: 255}
	axis := color.RGBA{R: 60, G: 60, B: 60, A: 60}
	if dark {
		rest = color.RGBA{R: 110, G: 110, B: 120, A: 255}
		axis = color.RGBA{R: 90, G: 90, B: 90, A: 90}
	}
	s.FillRect(screen, x0, mid, float32(w), 1, axis)

	var frac float64
	if v.m.Duration > 0 {
		frac = min(max(seconds(v.clip.Position())/seconds(v.m.Duration), 0), 1)
	}
	playedCols := int(frac * float64(w))
	scale := h / 2 / v.peaks.loudest()
	for x := range w {
		lo, hi, ok := v.peaks.column(x, w)
		if !ok {
			continue
		}
		top, bottom := mid-hi*scale, mid-lo*scale
		if bottom-top < 1 { // a flat line stays visible
			bottom = top + 1
		}
		c := rest
		if x < playedCols {
			c = wavePlayed
		}
		s.FillRect(screen, x0+float32(x), top, 1, bottom-top, c)
	}
	px := x0 + float32(playedCols)
	s.FillRect(screen, px, mid-h/2-6, 2, h+12, wavePlayhead)
}

// State implements [toolshell.Tool].
func (v *audioView) State() toolshell.State {
	st := toolshell.State{Title: path.Base(v.key)}
	if v.clip == nil {
		st.Groups = []toolshell.Group{v.shell.ViewGroup()}
		return st
	}
	span := max(seconds(v.m.Duration), 0.01)
	pos := min(seconds(v.clip.Position()), span)
	play := "Play"
	if v.playing {
		play = "Pause"
	}
	playBtn := toolshell.Action(idAudioPlay, play).WithHint("Enter")
	if v.m.Duration <= 0 {
		playBtn = playBtn.AsDisabled()
	}
	output := "Audio device"
	if v.silent {
		output = "None (no audio device: the clip keeps time without sound)"
	}
	st.Groups = []toolshell.Group{
		{ID: "playback", Label: "Playback", Controls: []toolshell.Control{
			playBtn,
			toolshell.Number(idAudioScrub, "Position", pos).Range(0, span).WithStep(0.01).WithDigits(2).WithUnit("s").WithHint("Jump to a time in the clip"),
			toolshell.Readout(idAudioTime, "Time", fmt.Sprintf("%.2f", pos)).WithUnit("s"),
			toolshell.Boolean(idAudioLoop, "Loop", v.loop),
			toolshell.Number(idAudioVolume, "Volume", v.volume).Range(0, 1).WithStep(0.05).WithDigits(2).WithHint("Preview level only; the file is not changed"),
		}},
		{ID: "info", Label: "Info", Controls: []toolshell.Control{
			toolshell.Readout("audio.format", "Format", v.m.Format.String()),
			toolshell.Readout("audio.duration", "Duration", fmt.Sprintf("%.2f", seconds(v.m.Duration))).WithUnit("s"),
			toolshell.Readout("audio.size", "File size", fileSize(len(v.m.Data))),
			toolshell.Readout("audio.output", "Output", output),
		}},
		v.shell.ViewGroup(),
	}
	return st
}

// fileSize is n bytes as "812 B", "41.3 KB" or "3.2 MB".
func fileSize(n int) string {
	switch {
	case n < 1<<10:
		return fmt.Sprintf("%d B", n)
	case n < 1<<20:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
}

// Set implements [toolshell.Tool].
func (v *audioView) Set(id string, val json.RawMessage) error {
	switch id {
	case idAudioScrub:
		var f float64
		if err := json.Unmarshal(val, &f); err != nil {
			return fmt.Errorf("view: position must be a number of seconds: %w", err)
		}
		if v.clip != nil {
			v.clip.Seek(time.Duration(f * float64(time.Second)))
		}
	case idAudioLoop:
		return json.Unmarshal(val, &v.loop)
	case idAudioVolume:
		if err := json.Unmarshal(val, &v.volume); err != nil {
			return fmt.Errorf("view: volume must be a number: %w", err)
		}
		if v.clip != nil {
			v.clip.SetVolume(v.volume)
		}
	default:
		return fmt.Errorf("view: unknown control %q", id)
	}
	return nil
}

// Invoke implements [toolshell.Tool].
func (v *audioView) Invoke(command string, _ json.RawMessage) (json.RawMessage, error) {
	if command != idAudioPlay {
		return nil, fmt.Errorf("view: %w", toolshell.ErrUnknownCommand)
	}
	v.togglePlay()
	return nil, nil
}
