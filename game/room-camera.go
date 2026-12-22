package game

import (
	"time"

	"github.com/weakpixel/asset"

	"github.com/weakpixel/engine/camera"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// roomCamera is the engine's record of the camera settings a room applied
// to the [camera.Rig] (see [Engine.CameraBase]).
type roomCamera struct {
	// applied is set while a room's settings are on the rig; base is then
	// the game's own settings, captured before the first room applied
	// anything.
	applied bool
	base    camera.Settings
	// owner is the room level whose settings are applied: the last one that
	// spawned, or the one that took over when it unloaded.
	owner *Level
	// version is the version of owner's world the settings were resolved
	// from; a reload applies again.
	version uint32
	// bounds are the bounds the engine last set. A game that changed them
	// since keeps its value when a reload applies the room again.
	bounds gfx.Rect
}

// CameraBase returns the game's own camera settings: what the rig has
// while no room's settings are applied, and what a room's settings are
// merged over while one is. It is the rig's current settings before the
// first room spawns.
func (e *Engine) CameraBase() camera.Settings {
	if e.cam.applied {
		return e.cam.base
	}
	return e.rig.Settings()
}

// SetCameraBase replaces the game's own camera settings (see
// [Engine.CameraBase]). With no room's settings applied it sets the rig's
// settings; while a room's are applied, the room's block is merged over s
// and applied again at once, without a snap, so Rig.Blend eases the change.
// It panics like [camera.Settings.Check] for invalid settings and then
// changes nothing.
func (e *Engine) SetCameraBase(s camera.Settings) {
	s.Check()
	if !e.cam.applied {
		e.rig.SetSettings(s)
		return
	}
	e.cam.base = s
	e.applyRoomCamera(e.cam.owner, false)
}

// RoomCamera returns the camera settings the room level l asks for: the
// game's own settings ([Engine.CameraBase]) with the world's camera block
// and then the room's merged over them. Code that does not use the engine's
// automatic application ([Config.NoRoomCamera]) applies it with
// Engine.CameraRig().SetSettings. It returns the zero Settings for a level
// that is not a room of a native world, and before the room's world is
// Ready.
func (l *Level) RoomCamera() camera.Settings {
	r := l.room
	if r == nil || r.room == nil {
		return camera.Settings{}
	}
	room, file := r.e.currentRoom(r)
	return mergeCamera(r.e.CameraBase(), file, room)
}

// mergeCamera applies the world's and then the room's camera block over
// base.
func mergeCamera(base camera.Settings, f *worldfile.File, room *worldfile.Room) camera.Settings {
	return CameraSettings(base, f.Camera.Merge(room.Camera))
}

// CameraSettings returns base with every field that the camera block c
// sets replacing base's: the conversion the engine applies when a room
// spawns, for tools that preview it. c is usually a world's block merged
// with a room's ([worldfile.Camera.Merge]), and valid ([worldfile.Validate]
// checks it).
func CameraSettings(base camera.Settings, c worldfile.Camera) camera.Settings {
	if c.Mode != "" {
		base.Mode = camera.FollowMode(c.Mode)
	}
	if c.Axes != "" {
		base.Axes = camera.FollowAxes(c.Axes)
	}
	if z := c.Zoom; z != nil {
		base.Zoom = camera.Zoom{Mode: camera.ZoomMode(z.Mode), Value: float32(z.Value), Integer: z.Integer}
	}
	if c.Blend != nil {
		base.Blend = seconds(*c.Blend)
	}
	if c.Teleport != nil {
		base.TeleportDistance = float32(*c.Teleport)
	}
	if s := c.Smooth; s != nil && s.Time != nil {
		base.Smooth.Time = seconds(*s.Time)
	}
	if d := c.DeadZone; d != nil {
		if d.On != nil {
			base.DeadZone.On = *d.On
		}
		if d.Size != nil {
			// The block holds the window's size, the rig its half.
			base.DeadZone.HalfSize = gfx.Vec2{X: float32(d.Size.X / 2), Y: float32(d.Size.Y / 2)}
		}
	}
	if s := c.Spring; s != nil {
		if s.Frequency != nil {
			base.Spring.Frequency = float32(*s.Frequency)
		}
		if s.Damping != nil {
			base.Spring.Damping = float32(*s.Damping)
		}
	}
	if l := c.LookAhead; l != nil {
		if l.On != nil {
			base.LookAhead.On = *l.On
		}
		if l.Distance != nil {
			base.LookAhead.Distance = float32(*l.Distance)
		}
		if l.Time != nil {
			base.LookAhead.Time = seconds(*l.Time)
		}
		if l.MinSpeed != nil {
			base.LookAhead.MinSpeed = float32(*l.MinSpeed)
		}
	}
	return base
}

// seconds converts a block's seconds to a duration.
func seconds(v float64) time.Duration { return time.Duration(v * float64(time.Second)) }

// roomRect is the room's rectangle in world pixels.
func roomRect(room *worldfile.Room) gfx.Rect {
	pos := gfx.Vec2{X: float32(room.Position.X), Y: float32(room.Position.Y)}
	return gfx.Rect{Min: pos, Max: pos.Add(gfx.Vec2{X: float32(room.Size.X), Y: float32(room.Size.Y)})}
}

// ApplyRoomCamera makes the room level l the one whose camera blocks the
// rig uses, as if it had just spawned: the rig gets its settings (the
// game's own, then the world's and the room's block, see
// [Level.RoomCamera]), its rectangle as the bounds, and a snap. Several
// rooms can be loaded at once (a level editor's overview, rooms kept beside
// the current one), and the last one to spawn is the one whose settings the
// engine applied; call this to pick another. It works with
// [Config.NoRoomCamera] too. When the level unloads, the settings of another
// loaded room, or else the game's own, come back.
//
// It panics with `game: ApplyRoomCamera: not a spawned room level` for a
// level that is not a spawned room of a native world, and for an unloaded
// one.
func (e *Engine) ApplyRoomCamera(l *Level) {
	if l == nil || l.room == nil || l.room.room == nil || !l.spawned || l.scope == nil {
		panic("game: ApplyRoomCamera: not a spawned room level")
	}
	e.useRoomCamera(l)
}

// enterRoomCamera applies the settings of the room level l that just
// spawned, unless Config.NoRoomCamera. The director and the game's OnEnter
// run later and have the last word.
func (e *Engine) enterRoomCamera(l *Level) {
	if !e.cfg.NoRoomCamera {
		e.useRoomCamera(l)
	}
}

// useRoomCamera makes l the owner of the rig's camera settings: the first
// room captures the game's own settings, and every room sets the rig's
// settings and bounds and snaps it.
func (e *Engine) useRoomCamera(l *Level) {
	if !e.cam.applied {
		e.cam.base, e.cam.applied = e.rig.Settings(), true
	}
	e.cam.owner = l
	e.applyRoomCamera(l, true)
}

// applyRoomCamera sets the rig from the room level l, which becomes the
// owner: its current settings ([Engine.currentRoom]), and its bounds
// (always on a spawn, else only while the game left the last ones alone). A
// spawn also snaps the rig, so the camera jumps instead of sweeping from the
// old room.
func (e *Engine) applyRoomCamera(l *Level, spawn bool) {
	c := &e.cam
	room, file := e.currentRoom(l.room)
	e.rig.SetSettings(mergeCamera(c.base, file, room))
	if b := roomRect(room); spawn || e.rig.Bounds == c.bounds {
		e.rig.Bounds, c.bounds = b, b
	}
	if spawn {
		e.rig.Snap()
	}
	c.owner = l
	c.version = l.room.cam.version
}

// currentRoom returns room r as of its world's latest version: a reload (a
// changed file, or new text from SetWorldData) changes the camera block and
// the size of a room that stays spawned. The decode is cached per version.
// While the world is not Ready, or its new version does not decode (the
// room's own reload reports that), it returns the last good one, at first
// the room r spawned from.
func (e *Engine) currentRoom(r *roomLevel) (*worldfile.Room, *worldfile.File) {
	worlds := e.Stores().Worlds()
	v := worlds.Version(r.world.world)
	if r.cam.room == nil {
		r.cam = roomVersion{room: r.room, file: r.file}
	}
	if v == r.cam.version {
		return r.cam.room, r.cam.file
	}
	w, st := worlds.Lookup(r.world.world)
	if st != asset.Ready {
		return r.cam.room, r.cam.file
	}
	r.cam.version = v // a text that does not decode is not tried again
	if room, file, _, err := e.decodeRoom(r, w); err == nil {
		r.cam.room, r.cam.file = room, file
	}
	return r.cam.room, r.cam.file
}

// syncRoomCamera applies the owner's settings again when its world was
// reloaded, without a snap. With no room applied it is a nil check.
func (e *Engine) syncRoomCamera() {
	c := &e.cam
	if c.owner == nil {
		return
	}
	r := c.owner.room
	if e.Stores().Worlds().Version(r.world.world) == c.version {
		return
	}
	// Apply only once the new version is decoded: while the world is not
	// Ready the settings have not changed, and setting them every tick
	// would be wasted work.
	if e.currentRoom(r); r.cam.version != c.version {
		e.applyRoomCamera(c.owner, false)
	}
}

// leaveRoomCamera is called when the room level l unloads. The settings of
// another spawned room take over; with none left the game's own come back
// (the bounds stay, as for every level unload).
func (e *Engine) leaveRoomCamera(l *Level) {
	c := &e.cam
	if c.owner != l {
		return
	}
	for i := len(e.levels) - 1; i >= 0; i-- {
		if o := e.levels[i]; o != l && o.room != nil && o.spawned && o.room.room != nil {
			e.applyRoomCamera(o, false)
			return
		}
	}
	c.owner, c.applied = nil, false
	e.rig.SetSettings(c.base)
}
