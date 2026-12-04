package script

import (
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
)

// Behavior gives an entity a script: the behavior runner ([Behaviors])
// calls the script's Spawn(self), Update(self, dt), Despawn(self) and
// event handlers for it. An entity has at most one behavior.
//
// +game:component
type Behavior struct {
	// Script is the *.gs file. The zero handle, a missing or a failed
	// script does nothing until a version compiles.
	//
	// +game:asset:kind=script
	Script gfx.ScriptHandle `json:"-"`
	// Params overrides the script's parameters (its exported top-level
	// vars) for this entity, by name: numbers, strings, bools, Vec2 as
	// {"X": x, "Y": y} and Color as "#rrggbbaa". A parameter left out keeps
	// the script's default. A name the script does not declare, or a value
	// of the wrong type, is reported to game.Config.OnAssetError and the
	// default is used.
	Params map[string]any

	// inst is the runner's state for the entity. It belongs to the entity
	// it was made for: a copied component (a prefab spawn, an editor copy)
	// holds another entity's pointer, which the runner ignores.
	inst *instance
}

// Bag is a data bag: string-keyed, dynamic script data. As a component it
// holds one entity's data (e.script.Bag in scripts); as a resource,
// data scripts share (world.script.Bag). In GOD files it is a JSON object
// of plain data: numbers, strings, bools, lists and objects.
//
// +game:component
type Bag struct {
	dict *goscript.Dict
}

// NewBag returns a bag holding d, or an empty one when d is nil.
func NewBag(d *goscript.Dict) Bag {
	if d == nil {
		d = goscript.NewDict()
	}
	return Bag{dict: d}
}

// Dict returns the bag's dict, which scripts index. The zero Bag has none
// and returns nil.
func (b Bag) Dict() *goscript.Dict { return b.dict }
