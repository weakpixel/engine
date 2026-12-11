package combat

// Health is how much damage an entity can take.
// +game:component
type Health struct {
	// Current is the health left.
	// +game:default=10
	// +game:editor:min=0,max=100
	Current int
	Max     int // Max is the health at full strength.
}

// Armor absorbs damage.
// +game:component:name=Plate,group=gear
type Armor struct {
	Value float32
	Small uint8
	Big   uint64
	Rate  float
	Pos   Vec2 // where the armor sits
	// +game:default:X=1,Y=2
	Offset Vec2
	Bounds Rect
	// +game:default="#ff0000ff"
	Tint   Color
	Owner  Entity
	Icon   Sprite
	Hit    Sound
	Shiny  bool
	// +game:editor:showIf=Shiny
	Glow   float32
	Label  string
}

// +game:component:internal=true
type Stunned struct{}

type private struct{ n int }

func Damage(e, n) {}
