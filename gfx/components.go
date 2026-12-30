package gfx

import "time"

// Transform places an entity in the world.
//
// The zero Scale means (1, 1), so a zero-valued Transform is valid, and so
// is a new one with only Pos set: it is drawn at Pos from its first frame.
type Transform struct {
	// Pos is the position in world units at the current tick.
	//
	// +game:editor:order=0
	Pos Vec2
	// Rot is the rotation in radians, clockwise on screen.
	//
	// +game:editor:unit=deg,step=5,order=2
	Rot float32
	// Scale multiplies the sprite size. Zero means (1, 1); the editor starts a
	// new Transform at (1, 1).
	//
	// +game:default:X=1,Y=1
	// +game:editor:order=1
	Scale Vec2
	// Prev is the pose at the start of the tick. The
	// extract.SnapshotTransforms system writes it (see Snapshot), and the
	// renderer blends Prev.Pos to Pos so that 60 TPS looks smooth on faster
	// displays (rotation and scale are recorded but not blended). The zero Prev means "no previous pose": the entity is
	// drawn at its current pose for the rest of the tick. That is what a
	// new Transform has, whatever created it, and what Teleport sets, so
	// neither streaks across the screen for a frame. It is runtime state,
	// never in level or prefab files.
	//
	// +game:runtime
	Prev Pose `json:"-"`
}

// Pose is where a Transform was at one tick: its position, rotation and
// scale. The zero Pose (Set false) means "none".
type Pose struct {
	Pos   Vec2
	Rot   float32
	Scale Vec2
	// Set reports whether the pose was recorded. Readers treat an unset pose
	// as the current one.
	Set bool
}

// Snapshot records the current pose in Prev. The engine calls it for every
// Transform at the start of each tick (extract.SnapshotTransforms).
func (t *Transform) Snapshot() {
	t.Prev = Pose{Pos: t.Pos, Rot: t.Rot, Scale: t.Scale, Set: true}
}

// Teleport moves the Transform to p without blending: Prev is cleared, so
// the rest of the tick draws the entity at its current pose instead of
// sliding from where it was. Use it for respawns, doors and anything placed
// rather than moved; moving systems just assign Pos.
func (t *Transform) Teleport(p Vec2) {
	t.Pos = p
	t.Prev = Pose{}
}

// PrevPose returns the pose at the start of the tick: Prev when it is set,
// else the current pose (for an entity created or teleported during this
// tick). The result has Set true.
func (t *Transform) PrevPose() Pose {
	if t.Prev.Set {
		return t.Prev
	}
	return Pose{Pos: t.Pos, Rot: t.Rot, Scale: t.Scale, Set: true}
}

// Sprite draws an image at the entity's Transform.
type Sprite struct {
	// ID selects the image. Animation systems change it per frame. The zero
	// handle draws the placeholder. In the Game Object schema it is an asset
	// key ("chars/hero.aseprite.json#idle_0"); the handle itself is
	// runtime-only (json:"-"), and the resolver package converts the two.
	//
	// +game:asset:kind=sprite
	ID SpriteHandle `json:"-"`
	// Layer is the draw order: higher layers draw on top.
	Layer int16
	// Origin is the pivot as a fraction of the sprite size: (0.5,0.5) is the
	// center. The zero Origin means the sprite's own default pivot, so
	// top-left needs a tiny non-zero value such as (0.0001, 0.0001).
	Origin Vec2
	// FlipX mirrors the sprite horizontally.
	FlipX bool
	// FlipY mirrors the sprite vertically.
	FlipY bool
	// Tint multiplies the sprite's color. Zero means no tint.
	Tint Color
	// Blend is how the sprite is composited onto what is below it. The zero
	// value is BlendNormal. Give blended sprites a layer of their own so they
	// batch.
	Blend Blend
	// Shader draws the sprite through a Kage shader (hit flash, outline,
	// palette swap). The zero handle, and a shader that is still loading or
	// failed, draw the sprite normally. In the Game Object schema it is an
	// asset key ("fx/flash.kage"); the handle is runtime-only (json:"-").
	//
	// +game:asset:kind=shader
	Shader ShaderHandle `json:"-"`
	// Params are passed to Shader as its "Params" vec4 uniform; their meaning
	// is up to the shader. Animate them instead of swapping shaders: changing
	// a field does not move the entity between archetypes.
	Params [4]float32 `json:",omitzero"`
	// Aux is a second image for Shader (a noise texture for a dissolve, a
	// mask, a palette), which the shader reads as imageSrc1; without Shader
	// it is ignored. The zero handle, and a sprite that is loading or
	// failed, give the shader no image (transparent pixels). In the Game
	// Object schema it is an asset key ("fx/noise.png"); the handle is
	// runtime-only (json:"-").
	//
	// +game:asset:kind=sprite
	Aux SpriteHandle `json:"-"`
	// Hidden skips the sprite. It is a field and not a tag so that toggling
	// it does not move the entity between archetypes.
	Hidden bool
}

// Animator plays an animation clip on the entity's Sprite: the anim
// package's AnimationSystem advances Time and writes Sprite.ID each tick.
//
// Animator is a standalone Game Object component; objects opt in by marking
// a field of this type as a component. Clip and Speed are authored data (Clip
// is an asset key such as "chars/hero.aseprite.json#run"); Time, Frame and
// Done are runtime state, in the schema but marked x-runtime, so they are
// never serialized.
//
// Restart a clip by setting Clip to the new handle and zeroing Time, Frame
// and Done.
//
// +game:component
type Animator struct {
	// Clip selects the clip. The zero handle, and a clip that is not loaded
	// yet, leave the Sprite untouched.
	//
	// +game:asset:kind=clip
	Clip ClipHandle `json:"-"`
	// Time is how long the clip has played, scaled by Speed.
	//
	// +game:runtime
	Time time.Duration `json:"-"`
	// Frame is the index of the current frame in the clip, written by the
	// system so that gameplay can react to it.
	//
	// +game:runtime
	Frame int32 `json:"-"`
	// Speed scales the playback rate. Zero means 1; negative values are
	// treated as 1 too, because the clip's direction comes from the clip. The
	// editor starts a new Animator at 1.
	//
	// +game:default=1
	Speed float32
	// Done is set when a non-looping clip has reached its last frame. The
	// system then stops advancing the entity.
	//
	// +game:runtime
	Done bool `json:"-"`
}

// SoundEmitter plays a sound at the entity: the sound package's AudioSystem
// starts it once the sound is loaded. A one-shot emitter starts once, sets
// Done, and plays to its end even if the entity is deleted; a looping one
// plays for as long as the entity has the component, and stops when the
// entity is deleted, the component removed or Done set.
// If the entity has a Transform, the sound is panned (and, with a listener
// range, attenuated) by its position relative to the sound.Listener.
//
// Sound, Volume, Bus and Loop are authored data (Sound is an asset key such
// as "sfx/waterfall.ogg"); Voice and Done are runtime state, never
// serialized. Replay a one-shot emitter by zeroing Done.
//
// +game:component
type SoundEmitter struct {
	// Sound selects the effect. The zero handle plays nothing; a sound that
	// is still loading starts when it is ready, a failed one sets Done.
	//
	// +game:asset:kind=sound
	Sound SoundHandle `json:"-"`
	// Volume scales the sound. Zero means 1 (full volume), like
	// Animator.Speed; a negative value is silent. The editor starts a new
	// emitter at 1.
	//
	// +game:default=1
	Volume float32
	// Bus is the mixer bus (a sound.Bus) whose volume applies. Zero is
	// sound.BusSFX.
	Bus uint8
	// Loop repeats the sound while the emitter exists.
	Loop bool
	// Voice identifies the playing voice in the AudioSystem; zero means none.
	//
	// +game:runtime
	Voice uint32 `json:"-"`
	// Done is set when a one-shot sound has started (or the sound failed to
	// load). The system then ignores the emitter.
	//
	// +game:runtime
	Done bool `json:"-"`
}

// EmitShape selects the area a particle emitter spawns particles in.
//
// +game:enum
type EmitShape uint8

// Emit shapes.
const (
	// EmitPoint spawns every particle at the emitter's position.
	EmitPoint EmitShape = iota
	// EmitCircle spawns inside a disc of radius ShapeSize.X.
	EmitCircle
	// EmitRect spawns inside a rectangle of ShapeSize.X by ShapeSize.Y
	// centered on the emitter.
	EmitRect
)

// Blend selects how a drawable is composited onto what is below it. It
// mirrors render.Blend value for value (gfx cannot import render); extract
// systems convert with render.Blend(b).
//
// +game:enum
type Blend uint8

// Blend modes.
const (
	// BlendNormal draws the source over what is below (alpha blending).
	BlendNormal Blend = iota
	// BlendAdditive adds the source color to what is below: glows, fire,
	// sparks.
	BlendAdditive
	// BlendMultiply multiplies what is below by the source color: white
	// keeps it, black darkens it to black.
	BlendMultiply
	// BlendScreen brightens like BlendAdditive but never exceeds white:
	// soft glows, light shafts, flashes.
	BlendScreen
	// BlendSubtract subtracts the source color from what is below:
	// darkening tints, negative light.
	BlendSubtract
	// BlendLighten keeps the brighter of source and destination per
	// channel: overlapping glows that do not add up.
	BlendLighten
	// BlendErase removes what is below by the source's alpha. Use it inside
	// a layer group to cut holes (fog of war, flashlight masks).
	BlendErase
)

// ParticleEmitter plays a particle effect at the entity's Transform: the particles
// package's System simulates it every tick and its Extract draws the
// particles as batched sprites. The effect itself (image, colors, rate,
// lifetimes, speeds, shape, gravity) is an asset, an *.fx.json file; the
// component holds its handle, as Animator holds a clip, plus the few things
// that differ per placed instance. ParticleEmitter are not entities; they live in
// pools owned by the system, so thousands of them cost no archetype churn.
//
// The Transform's Rot turns the emission direction, the spawn shape and the
// particles' start rotation; its Scale stretches the spawn shape and the
// particle size. Both apply when a particle spawns, not to live particles.
// An effect that is still loading spawns nothing; editing its file restarts
// the particles of every entity that plays it.
//
// An effect may hold several emitters (up to fxfile.MaxEmitters, in package
// particles/fxfile); they play together, and Layer, Stop and Seed apply to
// all of them. Overrides change single values of single emitters.
//
// Randomness is deterministic: the same Seed (or entity) and inputs give
// the same particles. Pool, Time, Live and Done are runtime state, never
// serialized. Restart a finished effect by zeroing Time and Done.
//
// +game:component
type ParticleEmitter struct {
	// Effect is the particle effect to play. The zero handle plays nothing.
	//
	// +game:asset:kind=effect
	Effect EffectHandle `json:"-"`
	// Layer is the draw order, as for Sprite. Give additive particles their
	// own layer so they batch.
	Layer int16
	// Stop stops spawning; live particles finish their life.
	Stop bool
	// DespawnOnDone deletes the entity once Done is set, for one-shot
	// effects (a hit spark, a dust puff) spawned as entities of their own.
	// The particles System queues the deletion on its context's Commands.
	DespawnOnDone bool
	// Seed seeds the random numbers. Zero derives it from the entity.
	Seed uint32

	// Overrides change values of the effect's emitters for this instance:
	// entry i overrides emitter i of the file. An entry past the file's
	// emitters is ignored, and an emitter past the entries plays as the file
	// says. The slice stays as short as the last emitter that has an
	// override. The slice and the pointees of its entries are shared by
	// clones: replace the slice (see [EmitterOverride]), never write through
	// it. An instance cannot override the image or the shader of an emitter:
	// that is a different effect file.
	//
	// +game:editor:hidden=true
	Overrides []EmitterOverride `json:",omitzero"`

	// Pool identifies the particle pool in the system; zero means none.
	//
	// +game:runtime
	Pool uint32 `json:"-"`
	// Time is how long the current cycle of the effect's first emitter has
	// run, in seconds. Zeroing it restarts the cycle of every emitter.
	//
	// +game:runtime
	Time float32 `json:"-"`
	// Live is the number of live particles of all emitters, written by the
	// system for gameplay and the inspector.
	//
	// +game:runtime
	Live uint16 `json:"-"`
	// Done is set when every emitter of a non-looping effect has finished
	// and its last particle died.
	//
	// +game:runtime
	Done bool `json:"-"`
}

// EmitterOverride changes values of one emitter of a [ParticleEmitter]'s
// effect: the element type of [ParticleEmitter].Overrides. Every field
// overrides the effect value of the same name (see fxfile.Emitter for what
// each does), in the component's units: radians, packed colors, enum
// numbers. Nil means "from the effect", so an instance lists only what it
// overrides and every other value follows the file, hot reloads included.
// The pointees are immutable: clones share them, so replace a pointer (see
// [Override]) and never write through it.
type EmitterOverride struct {
	// Params override the shader's Params vec4.
	Params *[4]float32 `json:",omitzero"`
	// Blend overrides the blend mode.
	Blend *Blend `json:",omitzero"`
	// Color overrides the tint at birth.
	//
	// +game:editor:color=true
	Color *Color `json:",omitzero"`
	// EndColor overrides the tint at death.
	//
	// +game:editor:color=true
	EndColor *Color `json:",omitzero"`
	// Scale overrides the particle size at birth.
	Scale *float32 `json:",omitzero"`
	// EndScale overrides the size at death.
	EndScale *float32 `json:",omitzero"`
	// FadeIn overrides the fraction of the life over which alpha ramps up.
	//
	// +game:editor:min=0,max=1,step=0.05
	FadeIn *float32 `json:",omitzero"`
	// FadeOut overrides the fraction of the life over which alpha ramps down.
	//
	// +game:editor:min=0,max=1,step=0.05
	FadeOut *float32 `json:",omitzero"`
	// Rate overrides the particles spawned per second.
	//
	// +game:editor:unit=/s
	Rate *float32 `json:",omitzero"`
	// Burst overrides the particles spawned at the start of each cycle.
	Burst *uint16 `json:",omitzero"`
	// Duration overrides the cycle length in seconds; zero is forever.
	//
	// +game:editor:unit=s
	Duration *float32 `json:",omitzero"`
	// Loop overrides whether the cycle restarts after Duration.
	Loop *bool `json:",omitzero"`
	// Max overrides the pool capacity; zero means 256.
	Max *uint16 `json:",omitzero"`
	// Shape overrides the spawn area.
	Shape *EmitShape `json:",omitzero"`
	// ShapeSize overrides the spawn area's size.
	ShapeSize *Vec2 `json:",omitzero"`
	// LifeMin overrides the shortest lifetime in seconds.
	//
	// +game:editor:unit=s
	LifeMin *float32 `json:",omitzero"`
	// LifeMax overrides the longest lifetime in seconds.
	//
	// +game:editor:unit=s
	LifeMax *float32 `json:",omitzero"`
	// Angle overrides the emission direction.
	//
	// +game:editor:unit=deg,step=5
	Angle *float32 `json:",omitzero"`
	// Spread overrides the full cone width around Angle.
	//
	// +game:editor:unit=deg,step=5
	Spread *float32 `json:",omitzero"`
	// SpeedMin overrides the slowest initial speed in units/s.
	//
	// +game:editor:unit=u/s
	SpeedMin *float32 `json:",omitzero"`
	// SpeedMax overrides the fastest initial speed in units/s.
	//
	// +game:editor:unit=u/s
	SpeedMax *float32 `json:",omitzero"`
	// Gravity overrides the constant acceleration in units/s².
	Gravity *Vec2 `json:",omitzero"`
	// Drag overrides the slowdown factor per second.
	Drag *float32 `json:",omitzero"`
	// SpinMin overrides the slowest rotation speed.
	//
	// +game:editor:unit=deg,step=5
	SpinMin *float32 `json:",omitzero"`
	// SpinMax overrides the fastest rotation speed.
	//
	// +game:editor:unit=deg,step=5
	SpinMax *float32 `json:",omitzero"`
	// RandomRotation overrides whether particles start rotated at random.
	RandomRotation *bool `json:",omitzero"`
	// Local overrides whether particles move with the emitter.
	Local *bool `json:",omitzero"`
}

// ScreenSpace marks an object as fixed to the screen (HUD, UI): its Sprite,
// NineSlice, ParallaxPanel, Label and ParticleEmitter are drawn in screen space, with
// Transform.Pos in logical screen pixels, the camera ignored and no culling.
// A room leaves the position of a tagged root in screen pixels.
// Adding or removing the tag moves the entity between archetypes:
// set it when authoring, not every tick.
//
// +game:component
type ScreenSpace struct{}

// ScreenHidden keeps an entity with [ScreenSpace] from being drawn. The engine
// sets and removes it on the objects a room placed on a screen layer of its
// world, which only show while that room is the active one; it is no part of
// saved data.
type ScreenHidden struct{}

// Insets are the widths of the four borders of a nine-slice image, in pixels
// of the source image.
type Insets struct {
	Left, Top, Right, Bottom uint16
}

// NineSlice draws an image at any size without distorting its border: the
// four corners keep their pixel size, the four edges stretch along one axis
// and the center stretches along both (or repeats, with Tile). The same
// 24x24 panel image then serves a dialog, a button and a health-bar frame.
// Resize a panel by writing Size; that never moves the entity between
// archetypes.
//
// Zero values draw normally: a zero Size is the image's own size, a zero
// Origin the top-left corner, a zero Tint white and zero Insets stretch the
// whole image. Transform.Scale multiplies everything, corners included, and
// Transform.Rot rotates the panel around its origin. Insets that exceed the
// image are clamped; when Size is smaller than the borders together, the
// borders shrink in proportion and the center is empty.
//
// Insets are measured on the frame as stored: use untrimmed art for
// atlas frames.
//
// +game:component
type NineSlice struct {
	// ID selects the image. In the Game Object schema it is an asset key
	// ("ui/panel.png"); the handle is runtime-only (json:"-").
	//
	// +game:asset:kind=sprite
	ID SpriteHandle `json:"-"`
	// Insets are the border widths in source pixels.
	Insets Insets
	// Size is the drawn size in pixels before Transform.Scale. Zero means the
	// image's own size.
	Size Vec2
	// Layer is the draw order, as for Sprite.
	Layer int16
	// Origin is the pivot as a fraction of Size. The zero Origin is the
	// top-left corner.
	Origin Vec2
	// Tint multiplies the image color. Zero means no tint.
	Tint Color
	// Blend is how the panel is composited onto what is below it. Zero is
	// BlendNormal.
	Blend Blend
	// Tile repeats the edges and the center at the image's pixel size instead
	// of stretching them. The last repeat in a row or column is cropped.
	Tile bool
	// Shader draws the panel through a Kage shader. The shader gets the
	// whole panel at its Size as one image, with a transparent margin of 4
	// pixels around it for outlines and glows, and Tint as its color
	// argument. The zero handle, and a shader that is still loading or
	// failed, draw the panel normally. A shaded panel is a draw call of its
	// own. In the Game Object schema it is an asset key ("fx/outline.kage");
	// the handle is runtime-only (json:"-").
	//
	// +game:asset:kind=shader
	Shader ShaderHandle `json:"-"`
	// Params are passed to Shader as its "Params" vec4 uniform; their meaning
	// is up to the shader.
	Params [4]float32 `json:",omitzero"`
	// Hidden skips the panel. It is a field and not a tag so that toggling it
	// does not move the entity between archetypes.
	Hidden bool
}

// ParallaxLook says how a [ParallaxPanel] places and moves one of its images.
type ParallaxLook struct {
	// Parallax is how far the image moves with the panel when the camera
	// moves: 1 is fixed to the panel, 0 moves with the camera, as something
	// infinitely far away, and more than 1 is in front of the panel. While the
	// camera is on the panel's center, every image sits at its Offset. A panel
	// built in Go has to set it: the zero value moves with the camera.
	//
	// +game:default:X=1,Y=1
	Parallax Vec2
	// Scroll moves the image by itself, in panel pixels per second: positive X
	// to the right, positive Y down. The image repeats along an axis it
	// scrolls on. It can change at any time; the image goes on from where it is.
	Scroll Vec2
	// Offset is where the image's top-left corner is, in pixels from the
	// panel's.
	Offset Vec2
	// RepeatX repeats the image to the left and right.
	RepeatX bool
	// RepeatY repeats the image up and down.
	RepeatY bool
	// Tint multiplies the image's color. Zero means no tint.
	Tint Color
}

// ParallaxImages is how many images a [ParallaxPanel] has.
const ParallaxImages = 4

// ParallaxPanel shows up to four images behind each other in a frame, each
// with its own parallax and scrolling: the view through a window, a sky with
// clouds and hills. The images are cropped at the frame, and a panel placed in
// a room of a world also at the room's border.
//
// Images are drawn at their own pixel size, from Image1 (the back) to Image4
// (the front); empty ones are skipped. Transform.Scale scales the panel with
// its images; a negative scale and Transform.Rot are ignored. With a
// ScreenSpace the panel is fixed to the screen and its images scroll, but have
// no parallax.
//
// +game:component
type ParallaxPanel struct {
	// Size is the size of the frame in pixels before Transform.Scale. A zero
	// axis is the size of the first image that is set.
	Size Vec2
	// Origin is the pivot as a fraction of Size. The zero Origin is the
	// top-left corner.
	Origin Vec2 `json:",omitzero"`
	// Layer is the draw order, as for Sprite.
	Layer int16
	// Tint multiplies the color of every image. Zero means no tint.
	Tint Color `json:",omitzero"`
	// Shader draws the panel through a Kage shader. The shader gets the
	// whole frame at its Size as one picture, with a transparent margin of 4
	// pixels around it, and Tint as its color argument. What it paints is
	// cropped like the images. The zero handle, a shader that is still
	// loading or failed, and a frame over 4088 pixels wide or high draw the
	// panel normally. A shaded panel is a draw call of its own.
	//
	// +game:asset:kind=shader
	Shader ShaderHandle `json:"-"`
	// Params are passed to Shader as its "Params" vec4 uniform; their meaning
	// is up to the shader.
	Params [4]float32 `json:",omitzero"`
	// Image1 is the image at the back.
	//
	// +game:asset:kind=sprite
	Image1 SpriteHandle `json:"-"`
	// Look1 places and moves Image1.
	Look1 ParallaxLook
	// Image2 is in front of Image1.
	//
	// +game:asset:kind=sprite
	Image2 SpriteHandle `json:"-"`
	// Look2 places and moves Image2.
	Look2 ParallaxLook
	// Image3 is in front of Image2.
	//
	// +game:asset:kind=sprite
	Image3 SpriteHandle `json:"-"`
	// Look3 places and moves Image3.
	Look3 ParallaxLook
	// Image4 is the image at the front.
	//
	// +game:asset:kind=sprite
	Image4 SpriteHandle `json:"-"`
	// Look4 places and moves Image4.
	Look4 ParallaxLook
	// Hidden skips the panel. It is a field and not a tag so that toggling it
	// does not move the entity between archetypes.
	Hidden bool

	// Scrolled is how far Scroll has moved each image, in panel pixels, less
	// than the image's size.
	//
	// +game:runtime
	Scrolled [ParallaxImages]Vec2 `json:"-"`
	// Room is the rectangle of the room the panel was placed in, which crops
	// it. The zero Rect, as of a panel spawned by code, crops nothing.
	//
	// +game:runtime
	Room Rect `json:"-"`
}

// Images returns the panel's images from the back to the front, with how each
// is placed. The looks point into p.
func (p *ParallaxPanel) Images() [ParallaxImages]ParallaxImage {
	return [ParallaxImages]ParallaxImage{
		{p.Image1, &p.Look1}, {p.Image2, &p.Look2}, {p.Image3, &p.Look3}, {p.Image4, &p.Look4},
	}
}

// FirstImage returns the image furthest back that is set, the zero handle
// when none is.
func (p *ParallaxPanel) FirstImage() SpriteHandle {
	for _, img := range p.Images() {
		if !img.ID.IsZero() {
			return img.ID
		}
	}
	return SpriteHandle{}
}

// ParallaxImage is one image of a [ParallaxPanel].
type ParallaxImage struct {
	// ID is the image, the zero handle for none.
	ID SpriteHandle
	// Look is how the image is placed.
	Look *ParallaxLook
}

// FrameSize is the size of the frame before scale: Size, with a zero axis
// from the first image that is set. sizeOf gives the size of an image.
func (p *ParallaxPanel) FrameSize(sizeOf func(SpriteHandle) Vec2) Vec2 {
	size := p.Size
	if size.X != 0 && size.Y != 0 {
		return size
	}
	first := p.FirstImage()
	if first.IsZero() {
		return size
	}
	own := sizeOf(first)
	if size.X == 0 {
		size.X = own.X
	}
	if size.Y == 0 {
		size.Y = own.Y
	}
	return size
}

// PanelScale is a Transform.Scale as a [ParallaxPanel] uses it: zero is
// (1, 1), and a flip is ignored.
func PanelScale(s Vec2) Vec2 {
	if s == (Vec2{}) {
		return Vec2{X: 1, Y: 1}
	}
	return s.Abs()
}

// Label draws text at the entity's Transform: in the world, or in screen
// space when the entity has a ScreenSpace.
type Label struct {
	// Text is the string to draw.
	Text string
	// Font selects the font face. In the Game Object schema it is an asset key
	// ("fonts/ui.json"); the handle is runtime-only (json:"-").
	//
	// +game:asset:kind=font
	Font FontHandle `json:"-"`
	// Layer is the draw order, as for Sprite.
	Layer int16
	// Color is the text color. Zero means white.
	Color Color
	// Shader draws the text through a Kage shader. The shader gets the whole
	// text as one image, with a transparent margin of 4 pixels around it for
	// outlines and glows, and Color as its color argument. The zero handle,
	// and a shader that is still loading or failed, draw the text normally.
	// A shaded text is a draw call of its own. In the Game Object schema it
	// is an asset key ("fx/outline.kage"); the handle is runtime-only
	// (json:"-").
	//
	// +game:asset:kind=shader
	Shader ShaderHandle `json:"-"`
	// Params are passed to Shader as its "Params" vec4 uniform; their meaning
	// is up to the shader.
	Params [4]float32 `json:",omitzero"`
}

// ShapeKind selects what a DebugShape draws.
//
// +game:enum
type ShapeKind uint8

// Debug shape kinds.
const (
	// ShapeRect is a rectangle of Size from the Transform's position.
	ShapeRect ShapeKind = iota
	// ShapeCircle is a circle of radius Size.X around the position.
	ShapeCircle
	// ShapeLine is a line from the position to position + Size.
	ShapeLine
)

// DebugShape draws an outline-style primitive at the entity's Transform in
// world space, for collider and path visualization.
type DebugShape struct {
	// Kind selects the primitive.
	Kind ShapeKind
	// Size is the width/height of a rect, the radius (in X) of a circle, or
	// the end offset of a line.
	Size Vec2
	// Color is the line color. Zero means white.
	Color Color
}

// PlayerSlot says which input player controls the entity: the index of an
// input.Player (Router.Player). Game systems read the player's State through
// it, so the same controller system drives every player's character.
//
// +game:component
type PlayerSlot struct {
	// Player is the player index, 0..input.MaxPlayers-1.
	Player uint8
}

// Override returns a pointer to v for an optional field of
// [EmitterOverride]: o.Rate = gfx.Override(float32(30)). The value is shared by
// clones and must not be written through.
func Override[T any](v T) *T { return &v }

// UnscaledTime marks an entity that keeps real time while the game clock is
// slowed down or stopped (Time.Scale): its sprite clip (Animator) and its
// particles advance by Time.UnscaledTime instead of the scaled delta. Put it on
// the entities of a pause menu that must keep moving while time stands. It
// has no fields; the systems iterate marked entities in their own views, so
// it costs nothing per entity.
//
// +game:component
type UnscaledTime struct{}
