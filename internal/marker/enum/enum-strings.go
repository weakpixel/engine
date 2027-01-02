package enum

import (
	"cmp"
	"go/constant"
	"go/types"
	"slices"
)

// StringConst is one exported constant of a string type.
type StringConst struct {
	Obj   *types.Const
	Value string
}

// StringConsts returns the exported package-level string constants of exactly
// type named in the order of their declaration, which is the order an author
// wants to see them in. It returns nil when named has no package.
func StringConsts(named *types.Named) []StringConst {
	obj := named.Obj()
	if obj.Pkg() == nil {
		return nil
	}
	scope := obj.Pkg().Scope()
	var out []StringConst
	for _, name := range scope.Names() {
		c, ok := scope.Lookup(name).(*types.Const)
		if !ok || !c.Exported() || !types.Identical(c.Type(), named) || c.Val().Kind() != constant.String {
			continue
		}
		out = append(out, StringConst{c, constant.StringVal(c.Val())})
	}
	slices.SortFunc(out, func(a, b StringConst) int { return cmp.Compare(a.Obj.Pos(), b.Obj.Pos()) })
	return out
}
