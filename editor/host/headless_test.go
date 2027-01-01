package host

import "github.com/weakpixel/engine/editor/headless"

// The headless games of the tests run without Ebiten's loop, also where the
// machine has a display.
func init() { runHeadless = headless.Tick }
