package loot

import "global/lib/combat"

// Loot is what an entity leaves behind when it dies.
// +game:component
type Loot struct {
	// Drop is the prefab spawned where the entity died.
	Drop Prefab
	// +game:default=1
	// +game:editor:min=0,max=1,step=0.05
	Chance float32
}

// Drop spawns e's loot at its position, with the loot's chance.
func Drop(e any) {
	l := e.Loot
	if l == nil || math.Rand() > l.Chance {
		return
	}
	prefab.Spawn(l.Drop, comp.Transform{Pos: e.Transform.Pos})
}

// Smash deals more damage than any armor absorbs and drops e's loot when
// it dies.
func Smash(e any) bool {
	if !combat.Damage(e, combat.MaxArmor*2) {
		return false
	}
	Drop(e)
	return true
}
