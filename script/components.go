package script

import (
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
)

// Behavior gives an entity a script: the behavior runner ([Behaviors])
// calls the script's Spawn(self), Update(self, dt), Despawn(self) and
// event handlers for it. An entity has at most one behavior.
//
// +game:component:name=Script
type Behavior struct {
	// File is the *.gs file. The zero handle, a missing or a failed
	// script does nothing until a version compiles.
	//
	// +game:asset:kind=script
	File gfx.ScriptHandle `json:"-"`
	// Params overrides the script's parameters (its exported top-level
	// vars) for this entity, by name: numbers, strings, bools, Vec2 as
	// {"X": x, "Y": y}, Color as "#rrggbbaa" and asset parameters (Sprite,
	// Sound, Prefab, ...) as asset keys. A parameter left out keeps
	// the script's default. A name the script does not declare, or a value
	// of the wrong type, is reported to game.Config.OnAssetError and the
	// default is used.
	Params map[string]any
	// Refs sets the script's entity parameters (vars of type Entity) for
	// this entity, by name: in a GOD file the id of another object of the
	// same document, or null. A parameter left out reads as nil. Like
	// Params, a name the script does not declare is reported to
	// game.Config.OnAssetError.
	Refs map[string]ecs.Entity

	// inst is the runner's state for the entity. It belongs to the entity
	// it was made for: a copied component (a prefab spawn, an editor copy)
	// holds another entity's pointer, which the runner ignores.
	inst *instance
}

// Data is a data bag: string-keyed, dynamic script data. As a component it
// holds one entity's data (e.ScriptData in scripts); as a resource,
// data scripts share (res.ScriptData). In GOD files it is a JSON object
// of plain data: numbers, strings, bools, lists and objects, and entities
// as {"$entity": "<object id>"}, mapped like entity fields.
//
// Scripts write it, so editors hide it; it stays in files and saves.
//
// +game:component:name=ScriptData,internal=true
// +game:entityrefs
type Data struct {
	dict *goscript.Dict
	// refs is set when the bag was decoded with entities, which the dict
	// holds as placeholders until a script reads the bag (the runtime's
	// Entity type is per runtime; decoding has none).
	refs bool
}

// NewData returns a bag holding d, or an empty one when d is nil.
func NewData(d *goscript.Dict) Data {
	if d == nil {
		d = goscript.NewDict()
	}
	return Data{dict: d}
}

// Dict returns the bag's dict, which scripts index. The zero Data has none
// and returns nil.
func (b Data) Dict() *goscript.Dict { return b.dict }
