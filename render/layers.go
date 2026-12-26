package render

// layerBits is the number of int16 layers; one bit per layer.
const layerBits = 1 << 16

// LayerOptions configures how one layer is sorted.
type LayerOptions struct {
	// YSort orders items of the layer by Item.SortY (top-down games: things
	// lower on the screen draw in front).
	YSort bool
}

// LayerConfig holds per-layer options. The zero value is ready to use and
// means "no layer is Y-sorted". It is read while sorting, so configure it
// before the first tick rather than during one.
type LayerConfig struct {
	// ySort is a bitset indexed by layer+32768: a lookup is one load, which
	// matters because the sort comparator asks for it on every comparison.
	ySort [layerBits / 64]uint64
	// hidden holds one bitset per HideOwner, indexed like ySort.
	hidden [hideOwners][layerBits / 64]uint64
	// nHidden counts the set bits of hidden, so Queue.Sort skips the
	// hidden-layer pass entirely while nothing is hidden (the usual case).
	nHidden int
	// plain draws the layers without their effects (SetPlain).
	plain bool
}

// HideOwner says who hides a layer. Each owner has its own flag, so one
// never shows what another hid: a layer draws only while no owner hides
// it.
type HideOwner uint8

const (
	// HideGame is the game's own visibility: a world layer authored
	// invisible, or game code that hides one.
	HideGame HideOwner = iota
	// HideEditor is a level editor's view-only toggle.
	HideEditor
	hideOwners
)

// Set applies opts to layer.
func (c *LayerConfig) Set(layer int16, opts LayerOptions) {
	word, bit := layerIndex(layer)
	if opts.YSort {
		c.ySort[word] |= bit
	} else {
		c.ySort[word] &^= bit
	}
}

// Options returns the options of layer.
func (c *LayerConfig) Options(layer int16) LayerOptions {
	return LayerOptions{YSort: c.ySortLayer(layer)}
}

func (c *LayerConfig) ySortLayer(layer int16) bool {
	if c == nil {
		return false
	}
	word, bit := layerIndex(layer)
	return c.ySort[word]&bit != 0
}

func layerIndex(layer int16) (word int, bit uint64) {
	i := int(layer) + 1<<15
	return i / 64, 1 << (i % 64)
}

// SetHidden hides (on) or shows layer for owner. Items on a layer that any
// owner hides are dropped by [Queue.Sort] and counted as culled. It panics
// for an unknown owner.
func (c *LayerConfig) SetHidden(layer int16, owner HideOwner, on bool) {
	if owner >= hideOwners {
		panic("render: SetHidden: unknown owner")
	}
	word, bit := layerIndex(layer)
	set := &c.hidden[owner][word]
	switch was := *set&bit != 0; {
	case on && !was:
		*set |= bit
		c.nHidden++
	case !on && was:
		*set &^= bit
		c.nHidden--
	}
}

// Hidden reports whether any owner hides layer.
func (c *LayerConfig) Hidden(layer int16) bool {
	if c == nil || c.nHidden == 0 {
		return false
	}
	word, bit := layerIndex(layer)
	for o := range c.hidden {
		if c.hidden[o][word]&bit != 0 {
			return true
		}
	}
	return false
}

// HiddenBy reports whether owner hides layer.
func (c *LayerConfig) HiddenBy(layer int16, owner HideOwner) bool {
	if c == nil || owner >= hideOwners {
		return false
	}
	word, bit := layerIndex(layer)
	return c.hidden[owner][word]&bit != 0
}

// anyHidden reports whether some layer is hidden.
func (c *LayerConfig) anyHidden() bool { return c != nil && c.nHidden > 0 }

// SetPlain draws every layer without its effects (on), or with them again:
// the layer groups ([GroupConfig]) draw as if each were Off, and tile and
// image layers of a tilemap draw without their own shader. Shaders of single
// sprites, panels and labels stay, and so does a NoComposite group, whose
// layers are not meant for the screen. It changes no group's options. The
// level editor uses it so that an effect is not in the way of editing.
func (c *LayerConfig) SetPlain(on bool) { c.plain = on }

// Plain reports what [LayerConfig.SetPlain] set last; false for a nil config.
func (c *LayerConfig) Plain() bool { return c != nil && c.plain }
