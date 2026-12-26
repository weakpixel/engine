package worldfile

import "encoding/json"

// Glow lets the bright parts of a layer shine over what is around them
// ([Effect.Glow]).
type Glow struct {
	// Threshold is the brightness, 0 to 1, above which a pixel glows.
	Threshold float32 `json:"threshold"`
	// Strength scales the glow; 0 is none.
	Strength float32 `json:"strength"`
	// Radius is how far it reaches: 1 is about 8 pixels each way.
	Radius float32 `json:"radius"`
}

// DefaultGlow is the glow of `{}`: a field that is absent in a file has its
// value.
var DefaultGlow = Glow{Threshold: 0.7, Strength: 1, Radius: 1}

// The largest values of a [Glow]. More strength only makes the glow white,
// and a larger radius shows the single taps of the blur.
const (
	MaxGlowStrength = 10
	MaxGlowRadius   = 4
)

// UnmarshalJSON reads g with the values of [DefaultGlow] for absent fields.
func (g *Glow) UnmarshalJSON(data []byte) error {
	type plain Glow
	v := plain(DefaultGlow)
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*g = Glow(v)
	return nil
}

func (g *Glow) check(e *errs, path string) {
	for _, f := range []struct {
		name   string
		v, max float32
	}{{"threshold", g.Threshold, 1}, {"strength", g.Strength, MaxGlowStrength}, {"radius", g.Radius, MaxGlowRadius}} {
		if !(f.v >= 0 && f.v <= f.max) { // also for NaN
			e.add(path+"."+f.name, "%g is not in 0..%g", f.v, f.max)
		}
	}
}
