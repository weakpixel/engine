package gen

import (
	"go/token"
	"go/types"

	"github.com/weakpixel/engine/internal/gamemark"
	"github.com/weakpixel/engine/internal/marker"
	"github.com/weakpixel/engine/runtime/god"
)

// pendingShowIf is a showIf condition waiting for the sibling properties of
// its struct, which may be declared after the field that uses it.
type pendingShowIf struct {
	prop *god.TypeSchema
	pos  token.Pos
	cond string
	// label is the field label for messages.
	label string
}

// applyEditor sets x-editor on prop, the schema of field v, from its
// +game:editor marker and reports hints that cannot take effect. The showIf
// condition is checked later by checkShowIf, once the siblings are known.
func (s *schemaBuilder) applyEditor(v *types.Var, prop *god.TypeSchema, mv marker.Marker) {
	args := mv.Value.(gamemark.EditorArgs)
	label := s.fieldLabel(v)
	h, problems := gamemark.EditorHints(args, prop)
	for _, msg := range problems {
		s.errorf(mv.Pos, "%s: +%s %s", label, markEditor, msg)
	}
	if args.ShowIf != "" {
		s.pending = append(s.pending, pendingShowIf{prop, mv.Pos, args.ShowIf, label})
	}
	prop.XEditor = h
}

// rejectEditor reports a +game:editor on field v that cannot take effect.
func (s *schemaBuilder) rejectEditor(v *types.Var, has bool, mv marker.Marker, reason string) {
	if has {
		s.errorf(mv.Pos, "%s: +%s is not allowed on %s", s.fieldLabel(v), markEditor, reason)
	}
}

// checkShowIf resolves the showIf conditions collected while building out's
// properties against its siblings and sets their ShowIf hint.
func (s *schemaBuilder) checkShowIf(out *god.TypeSchema, pending []pendingShowIf) {
	for _, p := range pending {
		cond, msg := gamemark.ShowIf(out, p.prop, p.cond)
		if msg != "" {
			s.errorf(p.pos, "%s: +%s showIf %q: %s", p.label, markEditor, p.cond, msg)
			continue
		}
		p.prop.XEditor.ShowIf = cond
	}
}
