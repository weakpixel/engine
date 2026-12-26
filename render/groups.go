package render

import (
	"cmp"
	"fmt"
	"image/color"
	"slices"

	"github.com/weakpixel/engine/gfx"
)

// GroupID identifies a layer group of a [GroupConfig]. It is the index
// returned by [GroupConfig.Add].
type GroupID int

// GroupOptions configures a layer group: the render layers From..To
// (inclusive) are drawn into an offscreen image instead of the screen, and
// that image is then composited onto what is below it, through Shader if one
// is set. A group is how a shader applies to a whole layer (water distortion,
// fog, a light map) instead of to one sprite.
type GroupOptions struct {
	// From and To are the first and last render layer of the group,
	// inclusive. A one-layer group has From == To.
	From, To int16
	// Shader composites the group image. The zero handle, and a shader that
	// is loading or failed, composite it unchanged. The shader gets the
	// group image as imageSrc0 (logical screen size, src in pixels),
	// Params as its "Params" vec4 uniform and, with SampleBelow, a copy of
	// what was drawn below the group as imageSrc1.
	Shader gfx.ShaderHandle
	// Params are passed to Shader as its "Params" vec4 uniform.
	Params [4]float32
	// Blend composites the group image onto what is below:
	// BlendNormal, BlendAdditive or BlendMultiply (light maps).
	Blend Blend
	// Clear is what the group image is cleared to every frame. The zero
	// value is transparent. A light map clears to the ambient light color.
	// It is premultiplied; ClearColor makes one from a gfx.Color.
	// A group whose Clear is not transparent is composited even when no
	// item falls into it, so the ambient light still applies, unless all
	// its layers are hidden ([LayerConfig.SetHidden]).
	Clear color.RGBA
	// SampleBelow copies what is on the screen below the group, before the
	// group is composited, and passes the copy to Shader as imageSrc1 (for
	// refraction or water that distorts the scene behind it). It costs one
	// screen-sized copy per frame. Ignored without a shader.
	SampleBelow bool
	// ShadeEmpty runs Shader also when no item falls into the group, for a
	// shader that draws something itself (fog, rain) or bends what is below.
	// Without it an effect is gone while its layers are empty, as a pause
	// screen's must be. A group whose layers are all hidden never runs it.
	ShadeEmpty bool
	// Glow lets the bright parts of the group's image shine over what is below
	// and beside them. It is added right after the group is composited, so
	// layers in front of the group cover it. It is made of the group image as
	// it is before Shader, and it is additive whatever Blend is. It costs five
	// draws, mostly into small images.
	Glow Glow
	// NoComposite draws the group's layers into its image and never
	// composites it onto the scene, not even an empty group with a visible
	// Clear. The image is only seen by post passes that read it with
	// [TargetGroup] (masks, displacement maps, light maps to blur first).
	// Shader, Params, Blend, SampleBelow and Glow are ignored, and the group
	// does not count in [Stats].Groups. Without a pass that reads it the group
	// is drawn for nothing.
	NoComposite bool
	// Off draws the group's layers as if the group were not there: straight
	// onto what is below, without an image or a draw call of its own. The
	// group keeps its ID and its layers, so an effect can come and go without
	// Add and Remove. A pass that reads it with [TargetGroup] gets an empty
	// image.
	Off bool
}

// ClearColor converts c to a [GroupOptions].Clear: c is not premultiplied,
// Clear is. The zero Color is transparent here, not opaque white.
func ClearColor(c gfx.Color) color.RGBA {
	a := uint8(c)
	mul := func(v uint8) uint8 { return uint8(uint16(v) * uint16(a) / 255) }
	return color.RGBA{R: mul(uint8(c >> 24)), G: mul(uint8(c >> 16)), B: mul(uint8(c >> 8)), A: a}
}

// GroupConfig holds the layer groups of a Renderer (see
// [Renderer.SetGroups]). The zero value has no groups and is ready to use.
// Add groups before the first frame; Set may change a group's options at
// any time between frames, for example to animate Params. Add and Remove
// between frames are fine too (a world's band effects come and go with it).
type GroupConfig struct {
	// groups is indexed by GroupID. A removed group stays as a tombstone so
	// the other ids keep their meaning; Add reuses tombstones.
	groups []groupEntry
	// live counts the groups that are not removed.
	live int
	// removals counts Remove calls, so the Renderer notices a removal with
	// one comparison per frame and frees the removed groups' images.
	removals uint64
	// order holds group indices sorted by From. Draw walks it alongside the
	// sorted queue, so finding an item's group is a pointer bump, not a
	// lookup per item.
	order []GroupID
}

type groupEntry struct {
	opts GroupOptions
	// clear is a copy of opts.Clear that Add allocates once and Set
	// overwrites. Fill takes a color.Color, and a pointer becomes one without
	// allocating, where a color.RGBA would allocate on every change or frame.
	clear *color.RGBA
	// removed marks a tombstone left by Remove.
	removed bool
}

// Add adds a group and returns its ID. It may return the ID of a group
// removed earlier.
//
// Panics with "render: group From > To" for an empty range and with
// "render: group layers overlap" when the range shares a layer with another
// group.
func (c *GroupConfig) Add(opts GroupOptions) GroupID {
	c.check(-1, opts)
	id := GroupID(slices.IndexFunc(c.groups, func(e groupEntry) bool { return e.removed }))
	if id < 0 {
		c.groups = append(c.groups, groupEntry{})
		id = GroupID(len(c.groups) - 1)
	}
	clear := opts.Clear
	c.groups[id] = groupEntry{opts: opts, clear: &clear}
	c.live++
	c.order = append(c.order, id)
	c.sort()
	return id
}

// Set replaces the options of group id. Changing only Params, Shader, Blend,
// Clear, Glow or Off does not allocate.
//
// Panics like [GroupConfig.Add], and with "render: unknown group" for an id
// that Add did not return.
func (c *GroupConfig) Set(id GroupID, opts GroupOptions) {
	c.entry(id)
	c.check(id, opts)
	e := &c.groups[id]
	moved := e.opts.From != opts.From
	*e.clear = opts.Clear
	e.opts = opts
	if moved {
		c.sort()
	}
}

// Remove removes group id. The IDs of the other groups stay valid; id is
// invalid until Add returns it again. The Renderer frees the group's image
// at its next Draw. A post pass that still reads [TargetGroup](id) panics
// like one that names a group that never existed.
//
// Panics with "render: unknown group" for an id that Add did not return or
// that was removed.
func (c *GroupConfig) Remove(id GroupID) {
	c.entry(id)
	c.groups[id] = groupEntry{removed: true}
	c.order = slices.DeleteFunc(c.order, func(g GroupID) bool { return g == id })
	c.live--
	c.removals++
}

// Free reports whether no group uses a layer of From..To (inclusive), so
// that Add of that range would not panic for an overlap. Use it to check a
// range that comes from data before adding it. An empty range (From > To)
// is never free.
func (c *GroupConfig) Free(from, to int16) bool {
	if from > to {
		return false
	}
	return c.overlapping(-1, from, to) < 0
}

// Options returns the options of group id. Panics with "render: unknown
// group" for an id that Add did not return.
func (c *GroupConfig) Options(id GroupID) GroupOptions { return c.entry(id).opts }

// Len returns the number of groups (removed ones not counted).
func (c *GroupConfig) Len() int {
	if c == nil {
		return 0
	}
	return c.live
}

// slots returns one more than the largest GroupID in use or removed: the
// length of the Renderer's per-group slices.
func (c *GroupConfig) slots() int {
	if c == nil {
		return 0
	}
	return len(c.groups)
}

// exists reports whether id names a group that is not removed.
func (c *GroupConfig) exists(id GroupID) bool {
	return id >= 0 && int(id) < len(c.groups) && !c.groups[id].removed
}

func (c *GroupConfig) entry(id GroupID) *groupEntry {
	if !c.exists(id) {
		panic(fmt.Sprintf("render: unknown group %d", id))
	}
	return &c.groups[id]
}

// check validates opts for group self (-1 for a new group).
func (c *GroupConfig) check(self GroupID, opts GroupOptions) {
	if opts.From > opts.To {
		panic(fmt.Sprintf("render: group From > To (%d > %d)", opts.From, opts.To))
	}
	if i := c.overlapping(self, opts.From, opts.To); i >= 0 {
		g := c.groups[i].opts
		panic(fmt.Sprintf("render: group layers overlap (%d..%d and %d..%d)", opts.From, opts.To, g.From, g.To))
	}
}

// overlapping returns the first group other than self that shares a layer
// with from..to, or -1.
func (c *GroupConfig) overlapping(self GroupID, from, to int16) GroupID {
	for i, g := range c.groups {
		if GroupID(i) == self || g.removed {
			continue
		}
		if from <= g.opts.To && g.opts.From <= to {
			return GroupID(i)
		}
	}
	return -1
}

func (c *GroupConfig) sort() {
	slices.SortFunc(c.order, func(a, b GroupID) int {
		return cmp.Compare(c.groups[a].opts.From, c.groups[b].opts.From)
	})
}
