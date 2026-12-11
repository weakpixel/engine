package system

import (
	"global/lib/combat"
	"global/lib/loot"
)

func Update(dt) {
	for e := range world.Query(comp.Health, comp.Armor) {
		if e.Armor.Value >= combat.MaxArmor {
			if loot.Smash(e) {
				print("smashed")
				world.Despawn(e)
			}
		}
	}
}
