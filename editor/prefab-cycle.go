package editor

import (
	"fmt"
	"path"

	"github.com/weakpixel/engine/runtime/god"
)

// CheckNesting returns an error when, in a prefab [Stage], an instance of
// the prefab p would make a prefab cycle: p is the prefab being edited
// (Config.Path), or p is built from it, directly or through other prefabs
// ([god.Prefab.DependsOn]). Saved, such a file would fail to load with
// `prefab cycle`; the editor refuses it first. In a document it returns nil:
// no prefab is built from a document. It never panics.
func (s *Session) CheckNesting(p *god.Prefab) error {
	if s.cfg.Stage == nil || p == nil {
		return nil
	}
	self := path.Clean(s.cfg.Path)
	switch {
	case path.Clean(p.Key()) == self:
		return fmt.Errorf("prefab %q is the prefab being edited: it cannot hold an instance of itself", p.Key())
	case p.DependsOn(self):
		return fmt.Errorf("prefab %q is built from %q, the prefab being edited: an instance of it would make a prefab cycle", p.Key(), self)
	}
	return nil
}
