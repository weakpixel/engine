package collision

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/bits"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// maxCategories is how many categories fit in [Categories].
const maxCategories = 32

// defaultCategoryName is the name of [DefaultCategory].
const defaultCategoryName = "default"

// names are the names of the categories by number, "" for a free one.
type names [maxCategories]string

// index returns the number of the category name, or -1.
func (n *names) index(name string) int { return slices.Index(n[:], name) }

// categoryNames holds the names of the process: a file, a script and Go code
// that use the same word mean the same category. A change swaps the whole
// table under namesMu, so reading takes no lock.
var (
	categoryNames atomic.Pointer[names]
	namesMu       sync.Mutex
)

func init() { resetNames() }

// resetNames forgets every name but "default".
func resetNames() { categoryNames.Store(&names{defaultCategoryName}) }

// NameCategories names the categories a Go game has constants for, so that
// its files and scripts can use them. Call it at startup, before anything is
// loaded: loading gives every name it does not know yet a number of its own
// (see [CategoryFor]). A game whose Go code needs no constants needs no call.
//
// Panics with "collision: NameCategories: ..." if a key is not a single
// category, a name is empty, a category has another name already, or a name
// has another category already. Naming a category the same again is fine.
func NameCategories(byCategory map[Categories]string) {
	namesMu.Lock()
	defer namesMu.Unlock()
	next := *categoryNames.Load()
	for c, name := range byCategory {
		if bits.OnesCount32(uint32(c)) != 1 {
			panic("collision: NameCategories: " + strconv.FormatUint(uint64(c), 10) + " is not a single category")
		}
		n := bits.TrailingZeros32(uint32(c))
		switch i := next.index(name); {
		case name == "":
			panic(fmt.Sprintf("collision: NameCategories: category %d: the name is empty", n))
		case i >= 0 && i != n:
			panic(fmt.Sprintf("collision: NameCategories: %q is category %d already", name, i))
		case next[n] != "" && next[n] != name:
			panic(fmt.Sprintf("collision: NameCategories: category %d is %q already", n, next[n]))
		}
		next[n] = name
	}
	categoryNames.Store(&next)
}

// CategoryFor returns the category called name. A name nobody used yet gets
// a free number, from 31 down, for the rest of the process: names need no
// list, and constants of Go code, which start low, are not in the way. The
// numbers follow the order of loading, so never save one.
//
// It is an error when name is empty and when all 32 categories have another
// name. It scans the names, so look a name up once and keep the result
// rather than calling it per collider and tick. Safe for concurrent use.
func CategoryFor(name string) (Categories, error) {
	if c, ok := CategoryNamed(name); ok {
		return c, nil
	}
	if name == "" {
		return NoCategories, errors.New("collision: the name of a category is empty")
	}
	namesMu.Lock()
	defer namesMu.Unlock()
	next := *categoryNames.Load()
	if i := next.index(name); i >= 0 { // named since the look without the lock
		return Category(i), nil
	}
	for i := maxCategories - 1; i >= 0; i-- {
		if next[i] == "" {
			next[i] = name
			categoryNames.Store(&next)
			return Category(i), nil
		}
	}
	return NoCategories, fmt.Errorf("collision: no category left for %q, at most %d: %s", name, maxCategories, strings.Join(next[:], ", "))
}

// CategoryNamed returns the category called name, and false when nothing
// used that name yet. Unlike [CategoryFor] it adds nothing.
func CategoryNamed(name string) (Categories, bool) {
	if name == "" {
		return NoCategories, false
	}
	if i := categoryNames.Load().index(name); i >= 0 {
		return Category(i), true
	}
	return NoCategories, false
}

// CategoryNames returns the names in use, sorted; "default" is always one.
// The slice is the caller's.
func CategoryNames() []string {
	var list []string
	for _, name := range categoryNames.Load() {
		if name != "" {
			list = append(list, name)
		}
	}
	slices.Sort(list)
	return list
}

// MarshalJSON writes the names of the set, sorted, as a list: ["player",
// "wall"], [] for the empty set. A category without a name is an error,
// because its number means nothing to a reader.
func (c Categories) MarshalJSON() ([]byte, error) {
	list := make([]string, 0, bits.OnesCount32(uint32(c)))
	for i, name := range categoryNames.Load() {
		switch {
		case c&(1<<i) == 0:
		case name == "":
			return nil, fmt.Errorf("collision: category %d has no name: name it with collision.NameCategories", i)
		default:
			list = append(list, name)
		}
	}
	slices.Sort(list)
	return json.Marshal(list)
}

// UnmarshalJSON reads a list of names, each as [CategoryFor] does.
func (c *Categories) UnmarshalJSON(data []byte) error {
	var list []string
	if err := json.Unmarshal(data, &list); err != nil {
		return fmt.Errorf(`collision: want a list of category names, such as ["player"], got %s`, data)
	}
	var set Categories
	for _, name := range list {
		one, err := CategoryFor(name)
		if err != nil {
			return err
		}
		set |= one
	}
	*c = set
	return nil
}
