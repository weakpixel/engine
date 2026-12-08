package feature

import "github.com/weakpixel/engine/gfx"

// Sound plays a sound at the object's position.
// +game:feature:label="Sound",category=Sound
type Sound struct {
	// +game:component
	SoundEmitter *gfx.SoundEmitter
}

// Particles plays a particle effect at the object's position.
// +game:feature:label="Particles",category=Effects
type Particles struct {
	// +game:component
	ParticleEmitter *gfx.ParticleEmitter
}
