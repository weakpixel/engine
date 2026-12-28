package smash

import (
	"global/lib/combat"
	"global/lib/loot"
)

// Smash is a script system: it smashes armored creatures and drops loot.
type Smash struct {
	gem any
}

// Init starts loading the loot the creatures drop.
func (s *Smash) Init() { s.gem = prefab.Load("global/prefabs/gem.prefab.json") }

func (s *Smash) Update(dt) {
	if !prefab.Ready(s.gem) {
		return
	}
	for e := range world.Query(comp.Health, comp.Armor) {
		if e.Armor.Value >= combat.MaxArmor {
			if loot.Smash(e) {
				print("smashed")
				world.Despawn(e)
			}
		}
	}
}
