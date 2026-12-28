package goddoc

import "github.com/weakpixel/engine/runtime/god"

// Definitions are the merged definitions of a set of GOD files.
type Definitions struct {
	Components []god.ComponentSchema // sorted by key
	Features   []god.Feature         // sorted by key
	Presets    []god.Preset          // sorted by key
}

// Load reads the GOD files named by inputs (files, directories and "..."
// patterns, as for `wpix doc`) and returns their merged definitions. All
// problems are reported together.
func Load(inputs []string) (Definitions, error) {
	files, err := collect(inputs)
	if err != nil {
		return Definitions{}, err
	}
	doc, err := loadDocument("", files)
	if err != nil {
		return Definitions{}, err
	}
	return Definitions{Components: doc.merged().Components, Features: doc.Features, Presets: doc.Presets}, nil
}
