package api

import (
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
)

// animatorOf returns e's Animator, or an error.
func animatorOf(ctx *game.Context, e ecs.Entity) (*gfx.Animator, error) {
	return compOf[gfx.Animator](ctx, e, "Animator")
}

// animPlay plays clip on e's Animator. It restarts only when the clip
// changes, so calling it every tick with the same clip keeps it playing.
//
// +script:export:ns=anim,name=Play
func animPlay(ctx *game.Context, e ecs.Entity, clip gfx.ClipHandle) error {
	an, err := animatorOf(ctx, e)
	if err != nil {
		return err
	}
	if an.Clip != clip {
		an.Clip = clip
		an.Time, an.Frame, an.Done = 0, 0, false
	}
	return nil
}

// animRestart plays e's clip from its start.
//
// +script:export:ns=anim,name=Restart
func animRestart(ctx *game.Context, e ecs.Entity) error {
	an, err := animatorOf(ctx, e)
	if err != nil {
		return err
	}
	an.Time, an.Frame, an.Done = 0, 0, false
	return nil
}

// animDone reports whether e's non-looping clip reached its last frame.
//
// +script:export:ns=anim,name=Done
func animDone(ctx *game.Context, e ecs.Entity) (bool, error) {
	an, err := animatorOf(ctx, e)
	if err != nil {
		return false, err
	}
	return an.Done, nil
}

// animFrame returns the index of e's current frame in its clip.
//
// +script:export:ns=anim,name=Frame
func animFrame(ctx *game.Context, e ecs.Entity) (int, error) {
	an, err := animatorOf(ctx, e)
	if err != nil {
		return 0, err
	}
	return int(an.Frame), nil
}
