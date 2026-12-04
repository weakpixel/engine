package goscript

import (
	"go/ast"
	"go/token"
)

// findCaptures returns the declarations (by their identifier) of the
// locals that a function literal nested in fn captures. The compiler boxes
// exactly those locals in cells; every other local stays a plain register.
//
// The walk mirrors the compiler's scopes. It may mark more than needed
// (a struct literal's field key named like an outer local, say): that only
// boxes a local that did not need it. It must never mark less.
func findCaptures(params *ast.FieldList, recv *ast.FieldList, body *ast.BlockStmt) map[*ast.Ident]bool {
	w := &captureWalk{captured: map[*ast.Ident]bool{}}
	w.push()
	w.declareFields(recv)
	w.declareFields(params)
	w.stmts(body.List)
	return w.captured
}

type captureDecl struct {
	id    *ast.Ident
	depth int // function nesting depth of the declaration
}

type captureWalk struct {
	scopes   []map[string]captureDecl
	depth    int
	captured map[*ast.Ident]bool
}

func (w *captureWalk) push() { w.scopes = append(w.scopes, map[string]captureDecl{}) }
func (w *captureWalk) pop()  { w.scopes = w.scopes[:len(w.scopes)-1] }

func (w *captureWalk) declare(id *ast.Ident) {
	if id != nil && id.Name != "_" {
		w.scopes[len(w.scopes)-1][id.Name] = captureDecl{id: id, depth: w.depth}
	}
}

// declareFields declares parameters, named or untyped (`func f(a, b)`
// parses as unnamed parameters whose types are the names).
func (w *captureWalk) declareFields(fl *ast.FieldList) {
	if fl == nil {
		return
	}
	for _, f := range fl.List {
		if f.Names == nil {
			if id, ok := f.Type.(*ast.Ident); ok {
				w.declare(id)
			}
			continue
		}
		for _, id := range f.Names {
			w.declare(id)
		}
	}
}

func (w *captureWalk) use(id *ast.Ident) {
	for i := len(w.scopes) - 1; i >= 0; i-- {
		if d, ok := w.scopes[i][id.Name]; ok {
			if d.depth < w.depth {
				w.captured[d.id] = true
			}
			return
		}
	}
}

func (w *captureWalk) stmts(list []ast.Stmt) {
	for _, s := range list {
		w.stmt(s)
	}
}

func (w *captureWalk) block(list []ast.Stmt) {
	w.push()
	w.stmts(list)
	w.pop()
}

func (w *captureWalk) stmt(s ast.Stmt) {
	switch s := s.(type) {
	case *ast.BlockStmt:
		w.block(s.List)
	case *ast.ExprStmt:
		w.expr(s.X)
	case *ast.IncDecStmt:
		w.expr(s.X)
	case *ast.AssignStmt:
		for _, e := range s.Rhs {
			w.expr(e)
		}
		if s.Tok != token.DEFINE {
			for _, e := range s.Lhs {
				w.expr(e)
			}
			return
		}
		cur := w.scopes[len(w.scopes)-1]
		for _, e := range s.Lhs {
			id, ok := e.(*ast.Ident)
			if !ok {
				continue
			}
			if _, exists := cur[id.Name]; exists {
				w.use(id)
			} else {
				w.declare(id)
			}
		}
	case *ast.DeclStmt:
		g, ok := s.Decl.(*ast.GenDecl)
		if !ok {
			return
		}
		for _, spec := range g.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for _, e := range vs.Values {
				w.expr(e)
			}
			for _, id := range vs.Names {
				w.declare(id)
			}
		}
	case *ast.IfStmt:
		w.push()
		if s.Init != nil {
			w.stmt(s.Init)
		}
		w.expr(s.Cond)
		w.block(s.Body.List)
		if s.Else != nil {
			w.stmt(s.Else)
		}
		w.pop()
	case *ast.ForStmt:
		w.push()
		if s.Init != nil {
			w.stmt(s.Init)
		}
		if s.Cond != nil {
			w.expr(s.Cond)
		}
		if s.Post != nil {
			w.stmt(s.Post)
		}
		w.block(s.Body.List)
		w.pop()
	case *ast.RangeStmt:
		w.expr(s.X)
		w.push()
		if s.Tok == token.DEFINE {
			for _, e := range []ast.Expr{s.Key, s.Value} {
				if id, ok := e.(*ast.Ident); ok {
					w.declare(id)
				}
			}
		} else {
			if s.Key != nil {
				w.expr(s.Key)
			}
			if s.Value != nil {
				w.expr(s.Value)
			}
		}
		w.block(s.Body.List)
		w.pop()
	case *ast.SwitchStmt:
		w.push()
		if s.Init != nil {
			w.stmt(s.Init)
		}
		if s.Tag != nil {
			w.expr(s.Tag)
		}
		for _, cl := range s.Body.List {
			cc := cl.(*ast.CaseClause)
			for _, e := range cc.List {
				w.expr(e)
			}
			w.block(cc.Body)
		}
		w.pop()
	case *ast.LabeledStmt:
		w.stmt(s.Stmt)
	case *ast.ReturnStmt:
		for _, e := range s.Results {
			w.expr(e)
		}
	}
}

func (w *captureWalk) expr(e ast.Expr) {
	ast.Inspect(e, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			w.use(n)
		case *ast.SelectorExpr:
			w.expr(n.X) // n.Sel names a field, not a variable
			return false
		case *ast.FuncLit:
			w.depth++
			w.push()
			w.declareFields(n.Type.Params)
			w.stmts(n.Body.List)
			w.pop()
			w.depth--
			return false
		}
		return true
	})
}
