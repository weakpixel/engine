package diag

import "github.com/weakpixel/engine/tools/internal/gen/testdata/diag/nogroup"

// A component used by an object may have no group: its key is its name.
// +game:view
type UsesUngrouped struct {
	// +game:component
	V *nogroup.Plain
}

// rule: component keys are unique within a package.
// +game:component:name=Clash
type ClashA struct{ N int }

// +game:component:name=Clash
type ClashB struct{ N int }

// rule: a group is a lower-case word, a name starts upper case.
// +game:component:group=a-b,name=1x
type BadIdentity struct{ N int }

// rule: group and name belong on the type, not on a field.
// +game:view
type FieldArgs struct {
	// +game:component:name=X
	V *V1
}

// rule: the old marker +game:object names its replacement.
// +game:object:group=Bad_Group,class=lower
type BadClass struct{}
