package viewer

import (
	"time"

	"github.com/hajimehoshi/ebiten/v2/audio"

	"github.com/weakpixel/engine/runtime/sound"
)

// clip is the player of the audio preview: one clip that can be played,
// paused and moved, from the game goroutine. It is not a [sound.Voice]: a
// voice only plays and stops, a preview needs a position.
type clip interface {
	// Play starts or resumes playback.
	Play()
	// Pause stops playback and keeps the position.
	Pause()
	// Playing reports whether the clip is playing; it turns false by itself
	// at the end.
	Playing() bool
	// Position returns how far the clip has played.
	Position() time.Duration
	// Seek moves to d, playing or not.
	Seek(d time.Duration)
	// SetVolume sets the level, 0 to 1.
	SetVolume(v float64)
	// Close releases the player. The clip must not be used afterwards.
	Close()
}

// newClip makes the clip of a stream decoded at the sample rate of the
// audio device, paused at 0. It is a variable so tests can play on a fake.
// Without an audio device (a tool that started without sound: NoAudio) the
// clip is silent but runs in time, so the preview and its controls work the
// same.
var newClip = func(stream sound.PCMStream, length time.Duration) (clip, error) {
	ctx := audio.CurrentContext()
	if ctx == nil {
		return &silentClip{clock: wallClock{length: length, now: time.Now}}, nil
	}
	p, err := ctx.NewPlayer(stream)
	if err != nil {
		return nil, err
	}
	return &ebitenClip{p: p, ready: ctx.IsReady, clock: wallClock{length: length, now: time.Now}}, nil
}

// wallClock is the position of a clip kept from the wall clock: where it
// was when it last paused or seeked, plus the time since it started
// playing, up to its length.
type wallClock struct {
	length  time.Duration
	now     func() time.Time
	running bool
	at      time.Duration
	started time.Time
}

func (c *wallClock) position() time.Duration {
	if !c.running {
		return c.at
	}
	return min(c.at+c.now().Sub(c.started), c.length)
}

func (c *wallClock) start() {
	if !c.running {
		c.running, c.started = true, c.now()
	}
}

func (c *wallClock) stop() { c.at, c.running = c.position(), false }

func (c *wallClock) seek(d time.Duration) { c.at, c.started = max(min(d, c.length), 0), c.now() }

// player is the part of Ebiten's *audio.Player the clip uses, so tests can
// stand in for the device.
type player interface {
	Play()
	Pause()
	IsPlaying() bool
	Position() time.Duration
	SetPosition(time.Duration) error
	SetVolume(float64)
	Close() error
}

// ebitenClip plays through an Ebiten audio player over a seekable stream.
//
// Its position comes from the player once the audio context is ready, and
// from a wall clock before. In a browser, Ebiten marks the context ready
// only after a mouse, key or touch event inside the page, and until then
// reports 0 as the position of every playing player, although the page
// plays (Studio allows autoplay, and its Play button is not in the page).
// The clock keeps the timeline and the playhead moving in that case.
type ebitenClip struct {
	p     player
	ready func() bool
	clock wallClock
}

func (c *ebitenClip) Play() {
	c.p.Play()
	c.clock.start()
}

func (c *ebitenClip) Pause() {
	c.p.Pause()
	c.clock.stop()
}

func (c *ebitenClip) Playing() bool {
	playing := c.p.IsPlaying()
	if !playing && c.clock.running {
		c.clock.stop() // the player reached the end
	}
	return playing
}

func (c *ebitenClip) Position() time.Duration {
	if c.ready() {
		return c.p.Position()
	}
	return c.clock.position()
}

func (c *ebitenClip) Seek(d time.Duration) {
	_ = c.p.SetPosition(d) // the stream is seekable: no error
	c.clock.seek(d)
}

func (c *ebitenClip) SetVolume(v float64) { c.p.SetVolume(v) }
func (c *ebitenClip) Close()              { _ = c.p.Close() }

// silentClip is a clip with no sound: it keeps the time the way a player
// would, from the wall clock.
type silentClip struct{ clock wallClock }

func (c *silentClip) Position() time.Duration { return c.clock.position() }

func (c *silentClip) Playing() bool {
	if c.clock.running && c.clock.position() >= c.clock.length {
		c.clock.stop()
	}
	return c.clock.running
}

func (c *silentClip) Play()                { c.clock.start() }
func (c *silentClip) Pause()               { c.clock.stop() }
func (c *silentClip) Seek(d time.Duration) { c.clock.seek(d) }
func (c *silentClip) SetVolume(float64)    {}
func (c *silentClip) Close()               { c.clock.stop() }
