package gameconfig

import (
	"encoding/json"
	"fmt"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

// MaxScreenLayers is the most "screenLayers" (worldmap.MaxScreenLayers).
const MaxScreenLayers = worldfile.MaxLayers

// screenLayers reads the list and reports every problem of it at the entry
// that has it.
func screenLayers(p *parser, raw json.RawMessage) error {
	items, err := decode[[]json.RawMessage](raw)
	if err != nil {
		return err
	}
	if len(items) > MaxScreenLayers {
		return fmt.Errorf("%d layers, at most %d", len(items), MaxScreenLayers)
	}
	p.c.ScreenLayers = make([]ScreenLayer, 0, len(items))
	seen := map[string]bool{}
	return entries(raw, items, "an id and an effect", func(i, _ int, l ScreenLayer, add addProblem) {
		switch {
		case l.ID == "":
			add(`entry %d: "id" is missing`, i)
		case seen[l.ID]:
			add("%q is listed twice", l.ID)
		}
		seen[l.ID] = true
		if l.Effect != nil {
			for _, err := range problems(l.Effect.Check()) {
				add("%q: effect.%v", l.ID, err)
			}
		}
		p.c.ScreenLayers = append(p.c.ScreenLayers, l)
	})
}
