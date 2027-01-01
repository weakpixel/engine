package game

import (
	"cmp"
	"errors"
	"time"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"

	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/camera"
)

// roomCamera is the engine's record of the camera settings a room applied
// to the [camera.Rig] (see [Engine.CameraBase]).
type roomCamera struct {
	// applied is set while something is over the game's own settings on the
	// rig: a room's, or a script's (follow). base is then the game's own,
	// captured before.
	applied bool
	base    camera.Settings
	// owner is the room whose settings are applied: the last one that
	// spawned, or the one that took over when it unloaded.
	owner *Room
	// version is the version of owner's world the settings were resolved
	// from; a reload applies again.
	version uint32
	// bounds are the bounds the engine last set. A game that changed them
	// since keeps its value when a reload applies the room again.
	bounds gfx.Rect
	// zone is the camera zone the target is in (camera-zone.go).
	zone zoneState
	// follow is what SetCameraFollow put on top of everything.
	follow worldfile.Camera
	zoom   lentZoom
}

// lentZoom gives Camera.Zoom back to a game that sets it itself (no zoom
// policy), after a zone or SetCameraFollow had a zoom of its own.
type lentZoom struct {
	// lent is set while a zone or SetCameraFollow zooms, and back while the
	// zoom is on its way to own, the game's.
	lent, back bool
	own        float32
	// seen is Camera.Zoom when the way back started; the game keeps a zoom it
	// set since.
	seen float32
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
	e.applyCameraSettings()
}

// SetCameraFollow changes how the camera behaves while the game runs: every
// field that c sets goes over the game's own settings, the room's and a
// camera zone's, from the next tick on and without a snap. Calls add up, and
// fields no call set keep following the room. It stays across rooms until
// [Engine.ResetCameraFollow]; the room director calls that when the game
// enters another world or starts its world again.
//
// It returns the mistakes in c ([worldfile.Camera.Validate]), and an error
// for an Anchor, which belongs to a room; it then changes nothing.
func (e *Engine) SetCameraFollow(c worldfile.Camera) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if c.Anchor != nil {
		return errors.New("camera.anchor: only a room's camera block can set it")
	}
	if c.IsZero() {
		return nil
	}
	e.captureCamera()
	e.cam.follow = e.cam.follow.Merge(&c)
	e.applyCameraSettings()
	return nil
}

// ResetCameraFollow takes back everything [Engine.SetCameraFollow] set.
func (e *Engine) ResetCameraFollow() {
	if e.cam.follow.IsZero() {
		return
	}
	e.cam.follow = worldfile.Camera{}
	e.applyCameraSettings()
	e.releaseCamera()
}

// captureCamera keeps the game's own settings before something goes over
// them.
func (e *Engine) captureCamera() {
	if !e.cam.applied {
		e.cam.base, e.cam.applied = e.rig.Settings(), true
	}
}

// releaseCamera ends captureCamera once nothing is over the game's own
// settings anymore. They are on the rig then, unless the zoom is still on its
// way back.
func (e *Engine) releaseCamera() {
	if c := &e.cam; c.owner == nil && c.follow.IsZero() && !c.zoom.back {
		c.applied = false
	}
}

// applyCameraSettings sets the rig's settings from all that has a say: the
// game's own, the world and the room, the zone, and SetCameraFollow.
func (e *Engine) applyCameraSettings() {
	c := &e.cam
	s := c.base
	if c.owner != nil {
		room, file := e.currentRoom(c.owner.world)
		s = mergeCamera(s, file, room)
	}
	manual := isManual(s.Zoom)
	if z := c.zone.in; z.entity != (ecs.Entity{}) {
		s = z.zone.Over(s, z.area)
	}
	s = CameraSettings(s, c.follow)
	c.zoom.update(manual && !isManual(s.Zoom), manual, e.camera.Zoom)
	if c.zoom.back {
		s.Zoom = camera.Zoom{Mode: camera.ZoomFixed, Value: c.zoom.own}
	}
	e.rig.SetSettings(s)
}

func isManual(z camera.Zoom) bool { return z.Mode == "" || z.Mode == camera.ZoomManual }

// update notes whether the game's zoom is lent now. manual says that the zoom
// is the game's to set without the loan, and zoom is Camera.Zoom.
func (l *lentZoom) update(lent, manual bool, zoom float32) {
	switch {
	case lent && !l.lent && !l.back:
		l.own = cmp.Or(zoom, 1)
	case !lent && l.lent && manual:
		l.back, l.seen = true, zoom
	}
	l.back = l.back && manual && !lent
	l.lent = lent
}

// returnZoom ends the way of the zoom back to the game's once it is there, or
// when the game set another one.
func (e *Engine) returnZoom() {
	l := &e.cam.zoom
	if !l.back {
		return
	}
	now := e.camera.Zoom
	there := now == l.own && !e.rig.Gliding() && !e.rig.Pending()
	if !there && (l.seen == 0 || now == l.seen) {
		l.seen = 0 // from here on the rig writes the zoom
		return
	}
	l.back = false
	e.applyCameraSettings()
	e.releaseCamera()
}

// Camera returns the camera settings the room asks for: the
// game's own settings ([Engine.CameraBase]) with the world's camera block
// and then the room's merged over them, without a camera zone. Code that does not use the engine's
// automatic application ([Config.NoRoomCamera]) applies it with
// Engine.CameraRig().SetSettings. It returns the zero Settings for a
// document, and before the room's world is
// Ready.
func (rm *Room) Camera() camera.Settings {
	r := rm.world
	if r == nil || r.room == nil {
		return camera.Settings{}
	}
	room, file := r.e.currentRoom(r)
	return mergeCamera(r.e.CameraBase(), file, room)
}

// mergeCamera applies the world's and then the room's camera block over
// base.
func mergeCamera(base camera.Settings, f *worldfile.File, room *worldfile.Room) camera.Settings {
	c := f.Camera.Merge(room.Camera)
	s := CameraSettings(base, c)
	if a := c.Anchor; a != nil {
		s.Anchor, s.Anchored = CameraAnchor(roomRect(room), *a), true
	}
	return s
}

// CameraAnchor converts the anchor of a camera block, in pixels from the
// top-left corner of a room that covers the world rectangle room, to
// [camera.Settings] Anchor.
func CameraAnchor(room gfx.Rect, a worldfile.Vec) gfx.Vec2 {
	return room.Min.Add(gfx.Vec2{X: float32(a.X), Y: float32(a.Y)})
}

// CameraSettings returns base with every field that the camera block c
// sets replacing base's: the conversion the engine applies when a room
// spawns, for tools that preview it. c is usually a world's block merged
// with a room's ([worldfile.Camera.Merge]), and valid ([worldfile.Validate]
// checks it). It skips the anchor, which needs the room's place
// ([CameraAnchor]).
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
	if rm := c.LookAhead; rm != nil {
		if rm.On != nil {
			base.LookAhead.On = *rm.On
		}
		if rm.Distance != nil {
			base.LookAhead.Distance = float32(*rm.Distance)
		}
		if rm.Time != nil {
			base.LookAhead.Time = seconds(*rm.Time)
		}
		if rm.MinSpeed != nil {
			base.LookAhead.MinSpeed = float32(*rm.MinSpeed)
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

// AutoRoomCamera reports whether the engine applies a room's camera settings
// when the room spawns: false with [Config.NoRoomCamera].
func (e *Engine) AutoRoomCamera() bool { return !e.cfg.NoRoomCamera }

// ApplyRoomCamera makes the room rm the one whose camera blocks the
// rig uses, as if it had just spawned: the rig gets its settings (the
// game's own, then the world's and the room's block, see
// [Room.Camera]), its rectangle as the bounds, and a snap. Several
// rooms can be loaded at once (an editor's overview, rooms kept beside
// the current one), and the last one to spawn is the one whose settings the
// engine applied; call this to pick another. It works with
// [Config.NoRoomCamera] too. When the room unloads, the settings of another
// loaded room, or else the game's own, come back.
//
// It panics with `game: ApplyRoomCamera: not a spawned room` for a room that
// has not spawned, a document and an unloaded room.
func (e *Engine) ApplyRoomCamera(rm *Room) {
	if !rm.isSpawnedInWorld() {
		panic("game: ApplyRoomCamera: not a spawned room")
	}
	e.useRoomCamera(rm, true)
}

// EnterRoomCamera is [Engine.ApplyRoomCamera] without the snap: the camera
// keeps its place, and Rig.Blend eases the new bounds and zoom. It is for a
// target that moves from one loaded room into another.
//
// It panics with `game: EnterRoomCamera: not a spawned room` for a room that
// has not spawned, a document and an unloaded room.
func (e *Engine) EnterRoomCamera(rm *Room) {
	if !rm.isSpawnedInWorld() {
		panic("game: EnterRoomCamera: not a spawned room")
	}
	e.useRoomCamera(rm, false)
}

// isSpawnedInWorld reports whether rm is a spawned room of a world, whose
// camera settings and effect values can be applied.
func (rm *Room) isSpawnedInWorld() bool {
	return rm != nil && rm.scope != nil && rm.spawned && rm.world != nil && rm.world.room != nil
}

// enterRoomCamera applies the settings of the room rm that just
// spawned, unless Config.NoRoomCamera. The director and the game's OnEnter
// run later and have the last word.
func (e *Engine) enterRoomCamera(rm *Room) {
	if !e.cfg.NoRoomCamera {
		e.useRoomCamera(rm, true)
	}
}

// useRoomCamera makes rm the owner of the rig's camera settings: the first
// room captures the game's own settings, and every room sets the rig's
// settings and bounds, and snaps it if snap is set.
func (e *Engine) useRoomCamera(rm *Room, snap bool) {
	e.captureCamera()
	e.applyRoomCamera(rm, true)
	if snap {
		e.rig.Snap()
	}
}

// applyRoomCamera sets the rig from the room rm, which becomes the
// owner: its current settings ([Engine.currentRoom]), and its bounds
// (always for a room the camera enters, else only while the game left the
// last ones alone). Entering a room also clears Rig.Reach, which belongs to
// the room before, and leaves the zone.
func (e *Engine) applyRoomCamera(rm *Room, enter bool) {
	c := &e.cam
	c.owner = rm
	if enter {
		e.leaveCameraZone()
	}
	e.applyCameraSettings()
	room, _ := e.currentRoom(rm.world)
	bounds := &e.rig.Bounds
	if c.zone.held && *bounds == c.zone.in.area {
		bounds = &c.zone.outside
	}
	if b := roomRect(room); enter || *bounds == c.bounds {
		*bounds, c.bounds = b, b
	}
	if enter {
		e.rig.Reach = gfx.Rect{}
	}
	c.version = rm.world.latest.version
}

// currentRoom returns room r as of its world's latest version: a reload (a
// changed file, or new text from SetWorldData) changes the camera block, the
// size and the custom properties of a room that stays spawned. The decode is cached per version.
// While the world is not Ready, or its new version does not decode (the
// room's own reload reports that), it returns the last good one, at first
// the room r spawned from.
func (e *Engine) currentRoom(r *worldRoom) (*worldfile.Room, *worldfile.File) {
	worlds := e.Stores().Worlds()
	v := worlds.Version(r.ref.world)
	if r.latest.room == nil {
		r.latest = newRoomVersion(0, r.room, r.file)
	}
	if v == r.latest.version {
		return r.latest.room, r.latest.file
	}
	w, st := worlds.Lookup(r.ref.world)
	if st != asset.Ready {
		return r.latest.room, r.latest.file
	}
	r.latest.version = v // a text that does not decode is not tried again
	if room, file, _, err := e.decodeRoom(r, w); err == nil {
		r.latest = newRoomVersion(v, room, file)
	}
	return r.latest.room, r.latest.file
}

// syncRoomCamera applies the owner's settings again when its world was
// reloaded, without a snap. With no room applied it is a nil check.
func (e *Engine) syncRoomCamera() {
	c := &e.cam
	if c.owner == nil {
		return
	}
	r := c.owner.world
	if e.Stores().Worlds().Version(r.ref.world) == c.version {
		return
	}
	// Apply only once the new version is decoded: while the world is not
	// Ready the settings have not changed, and setting them every tick
	// would be wasted work.
	if e.currentRoom(r); r.latest.version != c.version {
		e.applyRoomCamera(c.owner, false)
	}
}

// leaveRoomCamera is called when the room rm unloads. The settings of
// another spawned room take over; with none left the game's own come back
// (the bounds stay, as for every room unload).
func (e *Engine) leaveRoomCamera(rm *Room) {
	c := &e.cam
	if c.owner != rm {
		return
	}
	for i := len(e.rooms) - 1; i >= 0; i-- {
		if o := e.rooms[i]; o != rm && o.world != nil && o.spawned && o.world.room != nil {
			e.applyRoomCamera(o, false)
			return
		}
	}
	c.owner = nil
	e.leaveCameraZone()
	c.zone.owed = 0 // nothing to glide to
	e.applyCameraSettings()
	e.releaseCamera()
}
