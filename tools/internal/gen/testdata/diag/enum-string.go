package diag

// rule: a string type with +game:enum needs exported constants.
//
// +game:enum
type WordEmpty string

// rule: open is for integer types.
//
// +game:enum:open=true
type WordOpen string

const WordOpenA WordOpen = "a"

// rule: two constants must not share a value.
//
// +game:enum
type WordTwice string

const (
	WordTwiceA WordTwice = "a"
	WordTwiceB WordTwice = "a"
)
