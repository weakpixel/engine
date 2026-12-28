package editor

import (
	"errors"
	"time"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/room"
)

// This file previews a room transition in a room view. The game's director
// draws the real transition; the session moves the camera to another room
// where the game would swap the rooms, and back at the end.

// Transitions are the room transitions a game has.
type Transitions struct {
	// Names are the registered ones, in the order of their registration.
	Names []string
	// Default is the one that exits take without a name.
	Default string
}

// Transitions returns the transitions of the game's room director, none for a
// game without one.
func (s *Session) Transitions() Transitions {
	d := s.director()
	if d == nil {
		return Transitions{}
	}
	return Transitions{Names: d.Transitions(), Default: d.DefaultTransition()}
}

// director is the game's room director, nil without one.
func (s *Session) director() *room.Rooms {
	if s.e == nil {
		return nil
	}
	return ecs.GetResourceOrNil[room.Rooms](s.e.World())
}

// transitionPreview is a running preview.
type transitionPreview struct {
	run *room.Preview
	// camera is the editor's, which comes back at the end; last is when the
	// preview was stepped.
	camera render.Camera
	last   time.Time
}

// maxPreviewStep caps a step of a preview, so a tick that took long (or came
// at the idle rate) does not skip a short transition.
const maxPreviewStep = 50 * time.Millisecond

// PreviewTransition runs the transition name ("" for the default) from the
// open room of a world to the room target, with the durations an exit gives
// it. Without a target in the world it goes to the next room, since from a
// room to itself a dissolve shows nothing, and in a world of one room to an
// empty place. The new room shows its tiles and images, not its objects.
//
// It changes no document and emits nothing. A click, a key, a new text,
// another document, a camera command and Play end it at once, and so does
// another preview. It is an error outside a room view, in Play, in a game
// without a room director and for an unknown name.
func (s *Session) PreviewTransition(name, target string) error {
	d := s.director()
	switch {
	case s.play || s.spawnedOpenRoom() == nil:
		return errors.New("editor: a transition previews in an open room, outside Play")
	case d == nil:
		return errors.New("editor: the game has no room director")
	}
	s.endTransition()
	s.cancelDrag()
	to := s.previewTarget(target)
	p := &transitionPreview{camera: *s.e.Camera(), last: s.now()}
	run, err := d.Preview(name, s.world.room, to, func() { s.showRoom(to) })
	if err != nil {
		return err
	}
	p.run = run
	s.transition = p
	return nil
}

// previewTarget is the room a preview goes to, "" for none.
func (s *Session) previewTarget(target string) string {
	rooms := s.world.rooms
	next := ""
	for i, r := range rooms {
		switch r.ID {
		case s.world.room:
			if n := rooms[(i+1)%len(rooms)].ID; n != r.ID {
				next = n
			}
		case target:
			return target
		}
	}
	return next
}

// showRoom points the camera at the room id with its effect values, at an
// empty place beside every room for "".
func (s *Session) showRoom(id string) {
	if m := s.world.maps[id]; m != nil && m.room.Spawned() {
		s.e.ApplyRoomEffects(m.room)
	}
	var all gfx.Rect
	for _, r := range s.world.rooms {
		if r.ID == id {
			s.centerCamera(r.Rect())
			return
		}
		all.Max.X, all.Max.Y = max(all.Max.X, r.Rect().Max.X), max(all.Max.Y, r.Rect().Max.Y)
	}
	view := s.e.Camera().WorldBounds(s.screenSize())
	s.centerCamera(gfx.Rect{Min: all.Max.Add(view.Max.Sub(view.Min)), Max: all.Max.Add(view.Max.Sub(view.Min))})
}

// tickTransition runs a tick of edit mode while a transition previews.
func (s *Session) tickTransition(e *game.Engine) game.TickMode {
	p := s.transition
	if s.src != nil {
		held, keys := s.mouse.buttons, s.prevKeys
		s.src.Poll(&s.frame, &s.devs)
		s.mouse.buttons, s.prevKeys = s.frame.Mouse.Buttons, s.frame.Keys
		if s.frame.Mouse.Buttons&^held != 0 || newKey(s.frame.Keys, keys) {
			s.endTransition()
		}
	}
	now := s.now()
	step := min(now.Sub(p.last), maxPreviewStep)
	p.last = now
	if s.transition != nil && !p.run.Step(float32(step.Seconds())) {
		s.endTransition()
	}
	e.Camera().Jump()
	s.paceTick(true)
	return game.TickPause
}

// newKey reports whether a key of now was not down before.
func newKey(now, before [2]uint64) bool {
	return now[0]&^before[0]|now[1]&^before[1] != 0
}

// endTransition ends a running preview and shows the open room again.
func (s *Session) endTransition() {
	p := s.transition
	if p == nil {
		return
	}
	s.transition = nil
	p.run.Stop()
	*s.e.Camera() = p.camera
	s.e.Camera().Jump()
	if rm := s.spawnedOpenRoom(); rm != nil {
		s.e.ApplyRoomEffects(rm)
	}
}
