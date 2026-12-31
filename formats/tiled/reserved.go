package tiled

import (
	"fmt"
	"strings"
)

// CollisionCategoryProp is the reserved tile property with the collision
// category of the tile, see [Properties.CollisionCategory].
const CollisionCategoryProp = "collisionCategory"

// ReservedProperty is a custom property that the engine gives a meaning.
type ReservedProperty struct {
	// Name and Type are those of the [Property].
	Name, Type string
	// Doc says what the property does, for people who edit tilesets.
	Doc string
}

// ReservedTileProperties are the properties of a tile that the engine reads.
// Every other name is the game's own. A host shows these in fields of their
// own. Do not modify the slice.
var ReservedTileProperties = []ReservedProperty{
	{CollisionCategoryProp, "string", "What the tile is to colliders, such as hazard, in place of the category of its tile layer."},
}

// IsReservedTileProperty reports whether the engine gives the tile property
// name a meaning.
func IsReservedTileProperty(name string) bool {
	for _, r := range ReservedTileProperties {
		if r.Name == name {
			return true
		}
	}
	return false
}

// CollisionCategory returns the collision category that a tile's properties
// give it, "" for a tile that has the one of its layer. A property of another
// type than string and an empty name are errors.
func (p Properties) CollisionCategory() (string, error) {
	pr, ok := p.Get(CollisionCategoryProp)
	if !ok {
		return "", nil
	}
	if pr.Type != "string" {
		return "", fmt.Errorf("property %s: want type string, not %s", CollisionCategoryProp, pr.Type)
	}
	name, _ := pr.Value.(string)
	if strings.TrimSpace(name) == "" {
		return "", fmt.Errorf("property %s: want a name, or no property for the category of the layer", CollisionCategoryProp)
	}
	return name, nil
}
