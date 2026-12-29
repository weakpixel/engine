package game

import (
	"errors"
	"slices"

	"github.com/weakpixel/engine/render"
)

// PostChange says what differs between two lists of post effects, see
// [ComparePost].
type PostChange uint8

const (
	// PostSame means the lists do the same.
	PostSame PostChange = iota
	// PostValues means only values differ: Params, Off or the numbers of a
	// bloom. [Engine.UpdatePost] takes the change.
	PostValues
	// PostStructure means anything else differs: which effects there are,
	// their order, a shader, a bloom in place of a shader, or Final. It takes
	// [Engine.ReconfigurePost].
	PostStructure
)

// ErrPostStructure is what [Engine.UpdatePost] returns for a valid list that
// needs [Engine.ReconfigurePost].
var ErrPostStructure = errors.New("game: the list of post effects differs in more than values")

// ComparePost says what differs between two lists of post effects. The names
// count as structure: a renamed effect is another one. A zero field of a
// bloom equals its default, and Src does not count, as it does not apply. It
// checks neither list ([CheckPostEffects]) and allocates nothing.
func ComparePost(old, new []PostEffect) PostChange {
	if len(old) != len(new) {
		return PostStructure
	}
	change := PostSame
	for i := range old {
		a, b := &old[i], &new[i]
		if a.Name != b.Name || a.Shader != b.Shader || a.Final != b.Final || (a.Bloom == nil) != (b.Bloom == nil) {
			return PostStructure
		}
		if postValuesOf(a) != postValuesOf(b) {
			change = PostValues
		}
	}
	return change
}

// postValues are the parts of an effect that change without changing the
// chain.
type postValues struct {
	off bool
	// params are the Params of a shader, or of a bloom the threshold, the
	// strength and the radius, as [Engine.SetPostParam] counts them.
	params [4]float32
}

// postValuesOf returns the values fx is configured with.
func postValuesOf(fx *PostEffect) postValues {
	if fx.Bloom == nil {
		return postValues{off: fx.Off, params: fx.Params}
	}
	o := fx.Bloom.WithDefaults()
	return postValues{off: fx.Off, params: [4]float32{o.Threshold, o.Strength, o.Radius}}
}

// bloom returns the values as the options of a bloom.
func (v *postValues) bloom() render.BloomOptions {
	return render.BloomOptions{Threshold: notDefault(v.params[0]), Strength: notDefault(v.params[1]), Radius: notDefault(v.params[2])}
}

// follow takes over what the configuration changed from old to new. A value
// it did not change stays, so what the game set with [Engine.SetPost] or
// [Engine.SetPostParam] survives a change of something else.
func (v *postValues) follow(old, new postValues) {
	if old.off != new.off {
		v.off = new.off
	}
	for i := range v.params {
		if old.params[i] != new.params[i] {
			v.params[i] = new.params[i]
		}
	}
}

// notDefault returns v as a field of render.BloomOptions, where a zero is not
// zero but the default.
func notDefault(v float32) float32 {
	if v == 0 {
		return 1e-6
	}
	return v
}

// clonePost returns a copy of list that shares nothing with it.
func clonePost(list []PostEffect) []PostEffect {
	list = slices.Clone(list)
	for i := range list {
		if b := list[i].Bloom; b != nil {
			o := *b
			list[i].Bloom = &o
		}
	}
	return list
}
