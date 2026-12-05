package diag

import "github.com/weakpixel/engine/game"

// +script:export
func BadParam(ch chan int) {}

// +script:export
func BadVariadic(xs ...int) {}

// +script:export
func BadResult() map[string]int { return nil }

// +script:export
func TooMany() (a, b, c, d, e int) { return }

// +script:export
func BadContext(ctx game.Context) {}

// +script:export:ns=1x
func BadName() {}

type receiver struct{}

// +script:export
func (receiver) Method() {}

// +script:export
func Generic[T any](x T) {}

// +script:export:name=Dup
func DupA() {}

// +script:export:name=Dup
func DupB() {}

// +script:export:nope=1
func BadArg() {}
