package combat

// Health is what an entity can lose before it dies.
// +game:component
type Health struct {
	// +game:default=100
	// +game:editor:min=0
	Value float32
}

// Armor absorbs damage before Health.
// +game:component
type Armor struct {
	// +game:default=10
	// +game:editor:min=0,max=100
	Value float32
}

// Aggro is the entity a creature is angry at.
// +game:component
type Aggro struct {
	Target Entity
}
