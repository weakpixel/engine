package api

import (
	"fmt"
	"time"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/sound"
	"github.com/weakpixel/engine/xmath"
)

// soundPlay plays s once on the effects bus: sound.Play("sfx/jump.wav").
// A sound that is not loaded (yet) plays nothing, like every request of
// the sound queue.
//
// +script:export:ns=sound,name=Play
func soundPlay(ctx *game.Context, s gfx.SoundHandle) {
	ctx.Engine.Sound().Play(sound.PlaySound{Sound: s})
}

// soundPlayAt plays s once at the world position at, panned and
// attenuated by the listener.
//
// +script:export:ns=sound,name=PlayAt
func soundPlayAt(ctx *game.Context, s gfx.SoundHandle, at xmath.Vec2) {
	ctx.Engine.Sound().Play(sound.PlaySound{Sound: s, Positional: true, At: at})
}

// soundPlayMusic switches the music to track, crossfading over fade
// seconds; see sound.Queue.PlayMusic.
//
// +script:export:ns=sound,name=PlayMusic
func soundPlayMusic(ctx *game.Context, track gfx.MusicHandle, fade float64) {
	ctx.Engine.Sound().PlayMusic(track, seconds(fade))
}

// soundStopMusic fades the music out over fade seconds.
//
// +script:export:ns=sound,name=StopMusic
func soundStopMusic(ctx *game.Context, fade float64) {
	ctx.Engine.Sound().StopMusic(seconds(fade))
}

// soundSetVolume sets the volume of the bus named bus: "sfx", "music",
// "ui", "voice", or "bus4" to "bus7" for the game's own buses.
//
// +script:export:ns=sound,name=SetVolume
func soundSetVolume(ctx *game.Context, bus string, v float32) error {
	b, err := busNamed(bus)
	if err != nil {
		return err
	}
	ctx.Engine.Mixer().SetVolume(b, v)
	return nil
}

// soundVolume returns the volume of the bus named bus.
//
// +script:export:ns=sound,name=Volume
func soundVolume(ctx *game.Context, bus string) (float32, error) {
	b, err := busNamed(bus)
	if err != nil {
		return 0, err
	}
	return ctx.Engine.Mixer().Volume(b), nil
}

// busNamed returns the bus a script names.
func busNamed(name string) (sound.Bus, error) {
	switch name {
	case "sfx":
		return sound.BusSFX, nil
	case "music":
		return sound.BusMusic, nil
	case "ui":
		return sound.BusUI, nil
	case "voice":
		return sound.BusVoice, nil
	}
	for b := sound.BusVoice + 1; b < sound.NumBuses; b++ {
		if name == fmt.Sprintf("bus%d", b) {
			return b, nil
		}
	}
	return 0, fmt.Errorf("unknown bus %q: want sfx, music, ui, voice or bus4 to bus%d", name, sound.NumBuses-1)
}

// seconds converts a script's seconds to a duration.
func seconds(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }
