package particles

import (
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/particles/fxfile"
)

// Resolve returns the emitter i of the effect that c plays: eff's, with the
// non-nil fields of c.Overrides[i] applied. Without an entry i (the slice is
// shorter, or empty) it returns the effect's emitter unchanged. It copies
// the emitter and does not allocate. The Sprite and Shader keys stay the
// emitter's, and the System and [Extract] draw with the effect's SpriteRef
// and ShaderRef: an instance cannot override them.
//
// The System resolves every tick instead of caching, so a value c does not
// override follows the effect file at once, hot reloads included.
func Resolve(eff *EffectEmitter, c *gfx.ParticleEmitter, i int) fxfile.Emitter {
	if i < len(c.Overrides) {
		return fxfile.Apply(eff.Emitter, &c.Overrides[i])
	}
	return eff.Emitter
}
