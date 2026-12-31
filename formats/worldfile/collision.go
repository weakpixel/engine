package worldfile

import (
	"encoding/json"
	"errors"
	"fmt"
)

// CheckCollision reports what is wrong with the collision settings of the
// tile layers of a world: a "collisionLayer", which is "collisionCategory"
// since the categories of colliders have names, and a "oneWay" of a layer
// without a category, whose tiles block nothing.
//
// The game checks this when it loads a world, and so does wpix assets check.
// [Decode] does not, so that a host can still open and edit a world of a
// game on an older engine, where "collisionLayer" is right.
func CheckCollision(data []byte) error {
	var f struct {
		Layers []struct {
			ID                string          `json:"id"`
			OldName           json.RawMessage `json:"collisionLayer"`
			CollisionCategory string          `json:"collisionCategory"`
			OneWay            string          `json:"oneWay"`
		} `json:"layers"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return fmt.Errorf("worldfile: %w", err)
	}
	var e errs
	for i, l := range f.Layers {
		path := itemPath("layers", l.ID, i)
		switch {
		case l.OldName != nil:
			e.add(path+".collisionLayer", `the key is "collisionCategory" now`)
		case l.OneWay != "" && l.CollisionCategory == "":
			e.add(path+".oneWay", "needs a collisionCategory: without one the tiles block nothing")
		}
	}
	return errors.Join(e...)
}
