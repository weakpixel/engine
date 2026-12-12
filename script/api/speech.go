package api

import (
	"errors"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/speech"
)

// speechOf returns the controller speech.Install set up.
func speechOf(ctx *game.Context) (*speech.Speech, error) {
	s := ecs.GetResourceOrNil[speech.Speech](ctx.World)
	if s == nil {
		return nil, errors.New("speech is not installed (speech.Install)")
	}
	return s, nil
}

// checkSay returns the errors speech.Speech.Say would panic with.
func checkSay(ctx *game.Context, e ecs.Entity, voice gfx.VoiceHandle) error {
	switch {
	case !ctx.World.IsAlive(e):
		return errors.New("Say on an entity that is not alive")
	case voice.IsZero() && ecs.GetCompOrNil[speech.Speaker](ctx.World, e) == nil:
		return errors.New("Say on an entity without a SpeechVoice and without a voice")
	}
	return nil
}

// speechSay speaks text with e's voice (its SpeechVoice), replacing a
// line e is saying; see speech.Speech.Say.
//
// +script:export:ns=speech,name=Say
func speechSay(ctx *game.Context, e ecs.Entity, text string) error {
	s, err := speechOf(ctx)
	if err != nil {
		return err
	}
	if err := checkSay(ctx, e, gfx.VoiceHandle{}); err != nil {
		return err
	}
	s.Say(e, text, speech.SayOptions{})
	return nil
}

// speechSayWith is Say with a speed factor (0 means 1) and instant, which
// shows the whole text at once.
//
// +script:export:ns=speech,name=SayWith
func speechSayWith(ctx *game.Context, e ecs.Entity, text string, speed float32, instant bool) error {
	s, err := speechOf(ctx)
	if err != nil {
		return err
	}
	if err := checkSay(ctx, e, gfx.VoiceHandle{}); err != nil {
		return err
	}
	s.Say(e, text, speech.SayOptions{Speed: speed, Instant: instant})
	return nil
}

// speechSayAs is Say with voice instead of e's own, so an entity without a
// SpeechVoice can speak.
//
// +script:export:ns=speech,name=SayAs
func speechSayAs(ctx *game.Context, e ecs.Entity, text string, voice gfx.VoiceHandle) error {
	s, err := speechOf(ctx)
	if err != nil {
		return err
	}
	if err := checkSay(ctx, e, voice); err != nil {
		return err
	}
	s.Say(e, text, speech.SayOptions{Voice: voice})
	return nil
}

// speechCall is a speech call on one entity that returns nothing.
func speechCall(ctx *game.Context, e ecs.Entity, f func(*speech.Speech, ecs.Entity)) error {
	s, err := speechOf(ctx)
	if err != nil {
		return err
	}
	f(s, e)
	return nil
}

// speechSkip ends e's line at once, all text shown.
//
// +script:export:ns=speech,name=Skip
func speechSkip(ctx *game.Context, e ecs.Entity) error {
	return speechCall(ctx, e, (*speech.Speech).Skip)
}

// speechStop ends e's line where it is.
//
// +script:export:ns=speech,name=Stop
func speechStop(ctx *game.Context, e ecs.Entity) error {
	return speechCall(ctx, e, (*speech.Speech).Stop)
}

// speechPause pauses e's line.
//
// +script:export:ns=speech,name=Pause
func speechPause(ctx *game.Context, e ecs.Entity) error {
	return speechCall(ctx, e, (*speech.Speech).Pause)
}

// speechResume resumes e's paused line.
//
// +script:export:ns=speech,name=Resume
func speechResume(ctx *game.Context, e ecs.Entity) error {
	return speechCall(ctx, e, (*speech.Speech).Resume)
}

// speechSpeaking reports whether e is saying a line.
//
// +script:export:ns=speech,name=Speaking
func speechSpeaking(ctx *game.Context, e ecs.Entity) (bool, error) {
	s, err := speechOf(ctx)
	if err != nil {
		return false, err
	}
	return s.Speaking(e), nil
}

// speechRevealed returns how many bytes of e's line are shown.
//
// +script:export:ns=speech,name=Revealed
func speechRevealed(ctx *game.Context, e ecs.Entity) (int, error) {
	s, err := speechOf(ctx)
	if err != nil {
		return 0, err
	}
	return s.Revealed(e), nil
}

// speechPlay plays the dialogue of the DialogueBox box from line start.
//
// +script:export:ns=speech,name=Play
func speechPlay(ctx *game.Context, box ecs.Entity, start int) error {
	s, err := speechOf(ctx)
	if err != nil {
		return err
	}
	switch {
	case !ctx.World.IsAlive(box):
		return errors.New("Play on an entity that is not alive")
	case ecs.GetCompOrNil[speech.DialogueBox](ctx.World, box) == nil:
		return errors.New("Play on an entity without a DialogueBox")
	}
	s.Play(box, start)
	return nil
}

// speechNext advances box's dialogue: it completes the running line or
// goes on to the next one (the game's "advance" input).
//
// +script:export:ns=speech,name=Next
func speechNext(ctx *game.Context, box ecs.Entity) error {
	return speechCall(ctx, box, (*speech.Speech).Next)
}

// speechStopDialogue stops box's dialogue.
//
// +script:export:ns=speech,name=StopDialogue
func speechStopDialogue(ctx *game.Context, box ecs.Entity) error {
	return speechCall(ctx, box, (*speech.Speech).StopDialogue)
}

// speechPauseDialogue pauses box's dialogue.
//
// +script:export:ns=speech,name=PauseDialogue
func speechPauseDialogue(ctx *game.Context, box ecs.Entity) error {
	return speechCall(ctx, box, (*speech.Speech).PauseDialogue)
}

// speechResumeDialogue resumes box's paused dialogue.
//
// +script:export:ns=speech,name=ResumeDialogue
func speechResumeDialogue(ctx *game.Context, box ecs.Entity) error {
	return speechCall(ctx, box, (*speech.Speech).ResumeDialogue)
}

// speechPlaying reports whether box plays a dialogue.
//
// +script:export:ns=speech,name=Playing
func speechPlaying(ctx *game.Context, box ecs.Entity) (bool, error) {
	s, err := speechOf(ctx)
	if err != nil {
		return false, err
	}
	return s.Playing(box), nil
}
