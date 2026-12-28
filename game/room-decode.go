package game

import (
	"bytes"
	"time"

	"github.com/weakpixel/asset"

	"github.com/weakpixel/engine/runtime/god"
)

// Reading a room's objects costs far more than creating them, so the engine
// reads them ahead of the spawn: at once, or for a room with
// tilemap.SpawnOptions.Gradual a little in every tick.

// Hurry makes a room of tilemap.SpawnOptions.Gradual spawn as soon as it
// can, no matter how long that takes in one tick: the player is waiting for
// it. It does nothing for a room that has spawned or loads at once anyway.
func (r *Room) Hurry() { r.opts.Gradual = false }

// decodeObjects reads the objects of rm, whose prefabs are Ready, and
// reports whether all are read and the room can spawn. The error is for a
// room whose objects are no GOD document; a bad object fails the spawn.
func (e *Engine) decodeObjects(rm *Room) (bool, error) {
	r := rm.world
	if r.doc == nil {
		return true, nil
	}
	defer e.resolveInto(rm.scope)()
	start := time.Now()
	spent := func() bool {
		return rm.opts.Gradual && e.cfg.CommitBudget > 0 && time.Since(start) >= e.cfg.CommitBudget
	}
	if r.decoder == nil {
		var err error
		if r.decoder, err = god.NewDecoder(e.world, bytes.NewReader(r.doc)); err != nil {
			return false, err
		}
		if spent() {
			return false, nil
		}
	}
	for r.decoder.Next() {
		if spent() {
			return false, nil
		}
	}
	return true, nil
}

// resolveInto makes the asset keys of components load into scope until the
// returned function runs.
func (e *Engine) resolveInto(scope *asset.Scope) (restore func()) {
	prev := e.resolver.Scope()
	e.resolver.SetScope(scope)
	return func() { e.resolver.SetScope(prev) }
}
