package decl

import (
	"github.com/weakpixel/engine/internal/gamemark"
	"github.com/weakpixel/engine/internal/marker"
)

// The markers a library's components and resources may carry: the
// generator's +game:component, +game:default and +game:editor, with the
// same meaning, and +game:resource, which only libraries have.
const (
	markComponent   = gamemark.Component
	markResource    = gamemark.Resource
	markDefault     = gamemark.Default
	markEditor      = gamemark.Editor
	markerNamespace = "game:"
)

type (
	componentArgs = gamemark.ComponentArgs
	resourceArgs  = gamemark.ResourceArgs
)

// registry holds the markers of library components and resources. Every other +game:
// marker is unknown here and reported, so a marker the generator knows but
// a script cannot use (+game:asset, +game:runtime, ...) is not ignored.
var registry = func() *marker.Registry {
	r := marker.NewRegistry(marker.WithPrefix(markerNamespace))
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	must(r.Define(markComponent, marker.DescribesType, gamemark.ComponentArgs{}))
	must(r.Define(markResource, marker.DescribesType, gamemark.ResourceArgs{}))
	must(r.Define(markEditor, marker.DescribesField, gamemark.EditorArgs{}))
	must(r.DefinePaths(markDefault, marker.DescribesField))
	return r
}()
