package collision

import (
	"strconv"
	"strings"
)

// Categories is a set of collision categories: what a collider is, or what
// it reacts to. It is a bitmask of the categories 0..31, so matching two
// sets is one instruction. Files and scripts use names ("player", "wall"),
// see [CategoryFor]; Go code may name its own constants once with [Category]
// and [NameCategories] and combine them with [CategoriesOf] and the methods,
// so game code never spells out bit operations:
//
//	var (
//		Player = collision.Category(1)
//		Wall   = collision.Category(4)
//	)
//	hero := collision.Collider{Category: Player, ReactsTo: collision.CategoriesOf(Wall)}
type Categories uint32

// Common sets.
const (
	// NoCategories is the empty set.
	NoCategories Categories = 0
	// DefaultCategory is category 0, named "default": that of a collider
	// with a zero Category.
	DefaultCategory Categories = 1
	// AllCategories has every category.
	AllCategories Categories = ^Categories(0)
)

// Category returns the set holding only category n.
//
// Panics with "collision: category <n> out of range 0..31" for other n.
func Category(n int) Categories {
	if n < 0 || n >= maxCategories {
		panic("collision: category " + strconv.Itoa(n) + " out of range 0..31")
	}
	return 1 << n
}

// CategoriesOf returns the union of cs.
func CategoriesOf(cs ...Categories) Categories {
	var u Categories
	for _, c := range cs {
		u |= c
	}
	return u
}

// Has reports whether c holds every category of o.
func (c Categories) Has(o Categories) bool { return c&o == o }

// Any reports whether c holds at least one category of o.
func (c Categories) Any(o Categories) bool { return c&o != 0 }

// With returns c plus the categories of o.
func (c Categories) With(o Categories) Categories { return c | o }

// Without returns c minus the categories of o.
func (c Categories) Without(o Categories) Categories { return c &^ o }

// IsEmpty reports whether c holds no category.
func (c Categories) IsEmpty() bool { return c == 0 }

// String lists the categories of c by name, or by number when unnamed,
// joined by "|": "1|3|4", "player|wall". The empty set is "none".
func (c Categories) String() string {
	if c == 0 {
		return "none"
	}
	names := categoryNames.Load()
	var b strings.Builder
	for i := range maxCategories {
		if c&(1<<i) == 0 {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('|')
		}
		if names[i] != "" {
			b.WriteString(names[i])
		} else {
			b.WriteString(strconv.Itoa(i))
		}
	}
	return b.String()
}

// CategoryOrDefault returns c.Category, or DefaultCategory when it is zero.
func (c *Collider) CategoryOrDefault() Categories {
	if c.Category == 0 {
		return DefaultCategory
	}
	return c.Category
}

// Detects reports whether c reacts to other: c's ReactsTo has a category of
// other. This is the one rule events, contacts and physics follow.
func (c *Collider) Detects(other *Collider) bool { return c.ReactsTo.Any(other.CategoryOrDefault()) }

// DetectedBy reports whether other reacts to c.
func (c *Collider) DetectedBy(other *Collider) bool { return other.Detects(c) }
