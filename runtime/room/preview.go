package room

import (
	"errors"
	"fmt"
)

// Preview runs a transition without a room change, for an editor that shows
// what it looks like: nothing loads, no hook runs and no object moves. Get
// one from [Rooms.Preview], call Step until it returns false, or Stop. Like
// the director, it belongs to the game goroutine.
type Preview struct {
	r     *Rooms
	tr    Transition
	seq   seq
	frame Frame
	swap  func()
	ended bool
}

// Preview starts a preview of the registered transition name ("" is the
// default one), with the durations an exit gives it. swap runs once, while
// the screen is covered, and changes what the screen shows, such as the
// camera. from and to are the ids in [Frame]. An unknown name is an error,
// and so is a preview while the rooms change ([Rooms.Busy]).
func (r *Rooms) Preview(name, from, to string, swap func()) (*Preview, error) {
	if r.Busy() {
		return nil, errors.New("room: no preview while the rooms change")
	}
	if name == "" {
		name = r.DefaultTransition()
	}
	t, ok := r.transitions.byName[name]
	if !ok {
		return nil, fmt.Errorf("room: unknown transition %q", name)
	}
	p := &Preview{r: r, tr: t.Transition, swap: swap, frame: Frame{Engine: r.e, From: from, To: to}}
	p.seq.start(r.seconds(t))
	p.updateFrame()
	p.tr.Begin(&p.frame)
	return p, nil
}

// Step advances the preview by dt seconds and reports whether it still
// runs. Call it once per tick.
func (p *Preview) Step(dt float32) bool {
	if p.ended {
		return false
	}
	switch p.seq.tick(dt, true) {
	case evSwap:
		p.swap()
	case evDone:
		p.Stop()
		return false
	}
	p.updateFrame()
	p.tr.Update(&p.frame)
	return true
}

// Stop ends the preview at once, as its last Step does: the transition takes
// away what it drew. It does not call swap. A second Stop does nothing.
func (p *Preview) Stop() {
	if p.ended {
		return
	}
	p.ended = true
	p.frame.Phase, p.frame.T, p.frame.Progress = Idle, 0, 0
	p.tr.End(&p.frame)
}

func (p *Preview) updateFrame() {
	p.frame.follow(&p.seq)
	// The traveler stays in the old room, so it is no focus in the new one.
	if p.frame.Phase == In {
		p.frame.Focus = p.r.screenCenter()
	} else {
		p.frame.Focus = p.r.focus()
	}
}
