package gen

import (
	"go/token"
	"go/types"

	"github.com/weakpixel/engine/internal/marker/enum"
	"github.com/weakpixel/engine/runtime/god"
)

// isEnum reports whether named is declared with +game:enum.
func (l *loaded) isEnum(named *types.Named) bool {
	decl := l.decls[named.Origin().Obj().Pos()]
	if decl == nil {
		return false
	}
	_, ok := l.enumArgs(decl)
	return ok
}

// enumArgs returns the options of the +game:enum marker on named.
func (l *loaded) enumArgs(decl *typeDecl) (enumArgs, bool) {
	markers, _ := decl.typeMarkers()
	m, ok := markers[markEnum]
	if !ok {
		return enumArgs{}, false
	}
	return m.Value.(enumArgs), true
}

func (l *loaded) isOpenEnum(named *types.Named) bool {
	decl := l.decls[named.Origin().Obj().Pos()]
	if decl == nil {
		return false
	}
	args, ok := l.enumArgs(decl)
	return ok && args.Open
}

// enumValues is the x-enum of named: one entry per constant, with its
// documentation when the declaring package was loaded with syntax.
func (l *loaded) enumValues(named *types.Named) []god.EnumValue {
	consts := enum.Consts(named)
	out := make([]god.EnumValue, len(consts))
	for i, c := range consts {
		out[i] = god.EnumValue{Value: c.Value, Name: c.Obj.Name(), Doc: l.consts[c.Obj.Pos()]}
	}
	return out
}

// stringValues is the x-values of named, a string type: one entry per
// constant, like enumValues. An empty constant is left out, since "" is always
// a value.
func (l *loaded) stringValues(named *types.Named) []god.StringValue {
	var out []god.StringValue
	for _, c := range enum.StringConsts(named) {
		if c.Value != "" {
			out = append(out, god.StringValue{Value: c.Value, Doc: l.consts[c.Obj.Pos()]})
		}
	}
	return out
}

// isString reports whether named is a string type.
func isString(named *types.Named) bool {
	b, ok := named.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsString != 0
}

// validEnum reports whether named can carry an x-enum: an integer type
// without custom JSON whose constants include 0 and have distinct values.
// checkEnum reports the reasons for the declarations of a target package.
func validEnum(named *types.Named) bool {
	b, ok := named.Underlying().(*types.Basic)
	if !ok || b.Info()&types.IsInteger == 0 || hasCustomJSON(named) || named.TypeParams() != nil {
		return false
	}
	consts := enum.Consts(named)
	hasZero := false
	for i, c := range consts {
		hasZero = hasZero || c.Value == 0
		if i > 0 && consts[i-1].Value == c.Value {
			return false
		}
	}
	return hasZero
}

// checkEnum enforces the +game:enum rules on a declaration of the target
// package. All problems are reported.
func (p *parser) checkEnum(d *typeDecl, pos token.Pos) {
	label := p.target.Name + "." + d.spec.Name.Name
	named := namedType(d)
	if named == nil || d.spec.Assign.IsValid() || d.spec.TypeParams != nil {
		p.errorf(pos, "%s: +%s requires a named, non-generic integer or string type", label, markEnum)
		return
	}
	if isString(named) {
		p.checkStringEnum(d, named, label, pos)
		return
	}
	if u, ok := named.Underlying().(*types.Basic); !ok || u.Info()&types.IsInteger == 0 {
		p.errorf(pos, "%s: +%s requires a named integer or string type, got %s", label, markEnum, named.Underlying())
		return
	}
	if hasCustomJSON(named) {
		p.errorf(pos, "%s: +%s on a type with MarshalJSON or MarshalText; its wire value is not the integer", label, markEnum)
	}
	consts := enum.Consts(named)
	if len(consts) == 0 {
		p.errorf(pos, "%s: +%s has no exported constants of type %s", label, markEnum, d.spec.Name.Name)
		return
	}
	hasZero := false
	for i, c := range consts {
		hasZero = hasZero || c.Value == 0
		if i > 0 && consts[i-1].Value == c.Value {
			p.errorf(c.Obj.Pos(), "%s: +%s constants %s and %s have the same value %d", label, markEnum, consts[i-1].Obj.Name(), c.Obj.Name(), c.Value)
		}
	}
	if !hasZero {
		p.errorf(pos, "%s: +%s has no constant with value 0; the zero value would not validate", label, markEnum)
	}
}

// checkStringEnum is checkEnum for a string type.
func (p *parser) checkStringEnum(d *typeDecl, named *types.Named, label string, pos token.Pos) {
	if hasCustomJSON(named) {
		p.errorf(pos, "%s: +%s on a type with MarshalJSON or MarshalText; its wire value is not the string", label, markEnum)
	}
	if p.l.isOpenEnum(named) {
		p.errorf(pos, "%s: +%s:open is for integer types; the values of a string type are never validated", label, markEnum)
	}
	consts := enum.StringConsts(named)
	if len(consts) == 0 {
		p.errorf(pos, "%s: +%s has no exported constants of type %s", label, markEnum, d.spec.Name.Name)
	}
	seen := map[string]string{}
	for _, c := range consts {
		if first, ok := seen[c.Value]; ok {
			p.errorf(c.Obj.Pos(), "%s: +%s constants %s and %s have the same value %q", label, markEnum, first, c.Obj.Name(), c.Value)
			continue
		}
		seen[c.Value] = c.Obj.Name()
	}
}
