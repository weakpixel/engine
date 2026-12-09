package gen

import (
	"github.com/weakpixel/engine/internal/marker"
)

const (
	markView      = "game:view"
	markComponent = "game:component"
	markOptional  = "game:optional"
	markEmbed     = "game:embed"
	markGroup     = "game:group"
	markAsset     = "game:asset"
	markRuntime   = "game:runtime"
	markEnum      = "game:enum"
	markDefault   = "game:default"
	markEditor    = "game:editor"
	markRefs      = "game:entityrefs"
	markFeature   = "game:feature"
	markPreset    = "game:preset"
	markInit      = "game:init"

	markerNamespace = "game:"
	markerPrefix    = "+" + markerNamespace
)

// componentArgs are the optional arguments of +game:component on a type:
// the component's identity, and whether editors hide it. On a field the
// marker takes no arguments.
type componentArgs struct {
	Group string `marker:"group,optional"`
	Name  string `marker:"name,optional"`
	// Internal marks runtime state that editors do not show: only features
	// add or remove it.
	Internal bool `marker:"internal,optional"`
}

// groupArgs are the arguments of the package marker +game:group.
type groupArgs struct {
	Name string `marker:"name"`
}

// assetArgs are the arguments of +game:asset: the asset kind ("sprite",
// "clip", ...), a free string that only the runtime's AssetResolver interprets.
type assetArgs struct {
	Kind string `marker:"kind"`
}

// markOldObject is the marker views had while they were also object
// classes of the GOD; oldObjectMsg replaces its "unknown marker" diagnostic.
const (
	markOldObject = "game:object"
	oldObjectMsg  = "+game:object was renamed +game:view: object classes left the GOD, a view is code only and takes no arguments"
)

// registry holds the generator's markers.
var registry = newRegistry()

func newRegistry() *marker.Registry {
	r := marker.NewRegistry(marker.WithPrefix(markerNamespace))
	for _, d := range []struct {
		name   string
		target marker.TargetType
		args   any
	}{
		{markView, marker.DescribesType, struct{}{}},
		{markComponent, marker.DescribesType | marker.DescribesField, componentArgs{}},
		{markOptional, marker.DescribesField, struct{}{}},
		{markEmbed, marker.DescribesField, struct{}{}},
		{markGroup, marker.DescribesPackage, groupArgs{}},
		{markAsset, marker.DescribesField, assetArgs{}},
		{markRuntime, marker.DescribesField, struct{}{}},
		{markEnum, marker.DescribesType, struct{}{}},
		{markRefs, marker.DescribesType, struct{}{}},
		{markEditor, marker.DescribesField, editorArgs{}},
		{markFeature, marker.DescribesType, featureArgs{}},
		{markPreset, marker.DescribesType, presetArgs{}},
	} {
		if err := r.Define(d.name, d.target, d.args); err != nil {
			panic(err)
		}
	}
	if err := r.DefinePaths(markDefault, marker.DescribesField); err != nil {
		panic(err)
	}
	if err := r.DefinePaths(markInit, marker.DescribesField); err != nil {
		panic(err)
	}
	return r
}
