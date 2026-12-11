package behavior

import (
	"global/lib/combat"
	"global/lib/loot"
)

// Hit is the damage the golem takes per tick (a parameter per entity).
var Hit = 12.0 // +script:param min=0 max=50

func Spawn(self) {
	print("golem angry at", self.Aggro.Target.Health.Value)
}

func Update(self, dt) {
	if combat.Damage(self, Hit) {
		print("golem died, kills", combat.Kills, "health", self.Health.Value)
		loot.Drop(self)
		world.Despawn(self)
	}
}
