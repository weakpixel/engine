package gameconfig

import "encoding/json"

// MaxCollisionLayer is the highest "layer" of an entry of "collisionLayers"
// (collision.Layer).
const MaxCollisionLayer = 31

// CollisionLayer is one entry of "collisionLayers": the name of a collision
// layer.
type CollisionLayer struct {
	// Name is what the tile layers of worlds and scripts use.
	Name string `json:"name"`
	// Layer is the number of the layer, 0 to [MaxCollisionLayer]: the bit
	// that colliders have in their Layer and Mask.
	Layer *int `json:"layer"`
}

// collisionLayers reads the list and reports every problem of it at the
// entry that has it.
func collisionLayers(p *parser, raw json.RawMessage) error {
	items, err := decode[[]json.RawMessage](raw)
	if err != nil {
		return err
	}
	p.c.CollisionLayers = make([]CollisionLayer, 0, len(items))
	names := map[string]bool{}
	numbers := map[int]string{}
	return entries(raw, items, "a name and a layer", func(i, _ int, l CollisionLayer, add addProblem) {
		switch {
		case l.Name == "":
			add(`entry %d: "name" is missing`, i)
		case names[l.Name]:
			add("%q is listed twice", l.Name)
		}
		names[l.Name] = true
		switch {
		case l.Layer == nil:
			add(`%q: "layer" is missing`, l.Name)
			return
		case *l.Layer < 0 || *l.Layer > MaxCollisionLayer:
			add("%q: layer %d is not in 0..%d", l.Name, *l.Layer, MaxCollisionLayer)
		case numbers[*l.Layer] != "":
			add("%q: layer %d is %q already", l.Name, *l.Layer, numbers[*l.Layer])
		}
		numbers[*l.Layer] = l.Name
		p.c.CollisionLayers = append(p.c.CollisionLayers, l)
	})
}
