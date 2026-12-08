package diag

// FeatPos is a component the features below use.
// +game:component
type FeatPos struct {
	X    float32
	Kind Level
}

// FeatNoLabel has an empty label.
// +game:feature:label=""
type FeatNoLabel struct {
	// +game:component
	P *FeatPos
}

// FeatEmpty has no component.
// +game:feature:label="Empty"
type FeatEmpty struct{}

// FeatBadInit sets values that do not fit.
// +game:feature:label="Bad init"
type FeatBadInit struct {
	// +game:component
	// +game:init:Missing=1
	// +game:init:X="x"
	// +game:init:Kind=LevelMissing
	P *FeatPos
}

// FeatInitBare uses the field form.
// +game:feature:label="Bare"
type FeatInitBare struct {
	// +game:component
	// +game:init=1
	P *FeatPos
}

// FeatTwice lists a component twice.
// +game:feature:label="Twice"
type FeatTwice struct {
	// +game:component
	A *FeatPos
	// +game:component
	B *FeatPos
}

// FeatCycleA and FeatCycleB require each other.
// +game:feature:label="A"
type FeatCycleA struct {
	*FeatCycleB
	// +game:component
	P *FeatPos
}

// FeatCycleB see FeatCycleA.
// +game:feature:label="B"
type FeatCycleB struct {
	*FeatCycleA
	// +game:component
	P *FeatPos
}

// FeatBoth is both.
// +game:feature:label="X"
// +game:preset:label="X",base=Thing
type FeatBoth struct{}

// PresetBadBase names an invalid base.
// +game:preset:label="P",base=lower
type PresetBadBase struct {
	FeatNoLabel
}

// PresetEmpty turns nothing on.
// +game:preset:label="Empty",base=Thing
type PresetEmpty struct{}

// FeatInitOnObject puts +game:init on an object.
// +game:object
type FeatInitOnObject struct {
	// +game:component
	// +game:init:X=1
	P *FeatPos
}

// FeatOptional uses +game:optional.
// +game:feature:label="Optional"
type FeatOptional struct {
	// +game:component
	// +game:optional
	P *FeatPos
}

// FeatDup has the key of FeatOptional.
// +game:feature:name=FeatOptional,label="Dup"
type FeatDup struct {
	// +game:component
	P *FeatPos
}
