package goscript

import (
	"go/ast"
	"go/token"
)

func (tc *checker) stmts(list []ast.Stmt) {
	for _, s := range list {
		tc.stmt(s)
	}
}

func (tc *checker) scoped(list []ast.Stmt) {
	tc.openScope()
	tc.stmts(list)
	tc.closeScope()
}

func (tc *checker) stmt(s ast.Stmt) {
	switch s := s.(type) {
	case *ast.BlockStmt:
		tc.scoped(s.List)
	case *ast.ExprStmt:
		tc.exprMulti(s.X)
	case *ast.AssignStmt:
		tc.assignStmt(s)
	case *ast.IncDecStmt:
		t := tc.expr(s.X)
		if t.known() && !t.numeric() && t.kind != KindHost {
			tc.c.d.errorf(s.TokPos, "operator %s not defined on %s", s.Tok, t)
		}
	case *ast.DeclStmt:
		tc.declStmt(s.Decl.(*ast.GenDecl))
	case *ast.IfStmt:
		tc.openScope()
		if s.Init != nil {
			tc.stmt(s.Init)
		}
		tc.cond(s.Cond)
		tc.scoped(s.Body.List)
		if s.Else != nil {
			tc.stmt(s.Else)
		}
		tc.closeScope()
	case *ast.ForStmt:
		tc.openScope()
		if s.Init != nil {
			tc.stmt(s.Init)
		}
		if s.Cond != nil {
			tc.cond(s.Cond)
		}
		if s.Post != nil {
			tc.stmt(s.Post)
		}
		tc.scoped(s.Body.List)
		tc.closeScope()
	case *ast.RangeStmt:
		tc.rangeStmt(s)
	case *ast.SwitchStmt:
		tc.openScope()
		if s.Init != nil {
			tc.stmt(s.Init)
		}
		if s.Tag != nil {
			tc.expr(s.Tag)
		}
		for _, cl := range s.Body.List {
			cc := cl.(*ast.CaseClause)
			for _, e := range cc.List {
				if s.Tag == nil {
					tc.cond(e)
				} else {
					tc.expr(e)
				}
			}
			tc.scoped(cc.Body)
		}
		tc.closeScope()
	case *ast.LabeledStmt:
		tc.stmt(s.Stmt)
	case *ast.ReturnStmt:
		tc.returnStmt(s)
	}
}

// cond checks a condition: a known type must be bool.
func (tc *checker) cond(e ast.Expr) {
	if t := tc.expr(e); t.known() && t.kind != KindBool {
		tc.c.d.errorf(e.Pos(), "non-bool %s used as condition", t)
	}
}

func (tc *checker) assignStmt(s *ast.AssignStmt) {
	if op, ok := assignOps[s.Tok]; ok {
		if len(s.Lhs) != 1 || len(s.Rhs) != 1 {
			return // reported by the compiler
		}
		dst := tc.expr(s.Lhs[0])
		t := tc.binary(op, dst, tc.expr(s.Rhs[0]), s.TokPos)
		tc.assignable(t, dst, s.Rhs[0].Pos(), "assignment")
		return
	}
	if s.Tok == token.DEFINE {
		types := tc.values(s.Rhs, len(s.Lhs))
		for i, e := range s.Lhs {
			id, ok := e.(*ast.Ident)
			if !ok {
				continue
			}
			t := types[i]
			if old, exists := tc.sc.names[id.Name]; exists {
				tc.assignable(t, old, tc.valuePos(s.Rhs, i), "assignment")
				continue
			}
			tc.declareLocal(id, t.typed())
		}
		return
	}
	targets := make([]sType, len(s.Lhs))
	for i, e := range s.Lhs {
		targets[i] = tc.target(e)
	}
	for i, t := range tc.values(s.Rhs, len(s.Lhs)) {
		tc.assignable(t, targets[i], tc.valuePos(s.Rhs, i), "assignment")
	}
}

// valuePos returns the position of the i'th value: its expression, or the
// one call that gives all of them.
func (tc *checker) valuePos(rhs []ast.Expr, i int) token.Pos {
	if i < len(rhs) {
		return rhs[i].Pos()
	}
	return rhs[0].Pos()
}

// target returns the type a value assigned to e must fit.
func (tc *checker) target(e ast.Expr) sType {
	if id, ok := e.(*ast.Ident); ok && id.Name == "_" {
		return anyType
	}
	return tc.expr(e)
}

// values returns the types of the values of rhs for n targets: one per
// expression, or the results of one call (any when unknown).
func (tc *checker) values(rhs []ast.Expr, n int) []sType {
	out := make([]sType, n)
	if len(rhs) == n {
		for i, e := range rhs {
			out[i] = tc.expr(e)
		}
		return out
	}
	if len(rhs) != 1 {
		for _, e := range rhs {
			tc.expr(e)
		}
		return out
	}
	e := ast.Unparen(rhs[0])
	if n == 2 {
		switch x := e.(type) {
		case *ast.IndexExpr:
			tc.expr(x)
			out[1] = boolType
			return out
		case *ast.TypeAssertExpr:
			out[0] = tc.expr(x)
			out[1] = boolType
			return out
		}
	}
	results, known := tc.exprMulti(e)
	if known {
		if len(results) != n {
			tc.c.d.errorf(e.Pos(), "assignment mismatch: %s returns %d values, want %d", exprString(e), len(results), n)
			return out
		}
		copy(out, results)
	}
	return out
}

func (tc *checker) declStmt(g *ast.GenDecl) {
	switch g.Tok {
	case token.CONST:
		for _, spec := range g.Specs {
			vs := spec.(*ast.ValueSpec)
			for i, id := range vs.Names {
				t := anyType
				if i < len(vs.Values) {
					t = tc.expr(vs.Values[i])
				}
				tc.declareLocal(id, t)
			}
		}
	case token.VAR:
		for _, spec := range g.Specs {
			vs := spec.(*ast.ValueSpec)
			var want sType
			typed := vs.Type != nil
			if typed {
				want = sTypeOf(tc.annotation(vs.Type))
			}
			types := tc.values(vs.Values, len(vs.Names))
			for i, id := range vs.Names {
				t := want
				if len(vs.Values) > 0 {
					if typed {
						tc.assignable(types[i], want, tc.valuePos(vs.Values, i), "variable declaration")
					} else {
						t = types[i].typed()
					}
				}
				tc.declareLocal(id, t)
			}
		}
	}
}

func (tc *checker) rangeStmt(s *ast.RangeStmt) {
	tc.openScope()
	key, value := anyType, anyType
	switch x := tc.expr(s.X); x.kind {
	case KindList:
		key = intType
	case KindString:
		key, value = intType, intType
	case KindInt:
		key = intType
	case KindHost:
		key, value = sTypeOfValueType(x.host.RangeKey), sTypeOfValueType(x.host.RangeValue)
	case KindBool, KindFloat, KindStruct, KindFunc:
		tc.c.d.errorf(s.X.Pos(), "cannot range over %s", x)
	}
	for i, e := range []ast.Expr{s.Key, s.Value} {
		if e == nil {
			continue
		}
		t := key
		if i == 1 {
			t = value
		}
		if s.Tok == token.DEFINE {
			if id, ok := e.(*ast.Ident); ok {
				tc.declareLocal(id, t)
			}
			continue
		}
		tc.assignable(t, tc.target(e), e.Pos(), "range")
	}
	tc.scoped(s.Body.List)
	tc.closeScope()
}

func (tc *checker) returnStmt(s *ast.ReturnStmt) {
	sig := tc.fn
	if sig == nil || !sig.known || len(s.Results) == 0 {
		for _, e := range s.Results {
			tc.exprMulti(e)
		}
		return
	}
	want := sig.results
	if len(s.Results) == 1 && len(want) != 1 {
		if results, known := tc.exprMulti(s.Results[0]); known && len(results) != len(want) {
			tc.c.d.errorf(s.Pos(), "%s returns %d values, not %d", sig.name, len(want), len(results))
		} else if known {
			for i, t := range results {
				tc.assignable(t, want[i], s.Results[0].Pos(), "return statement")
			}
		}
		return
	}
	if len(s.Results) != len(want) {
		tc.c.d.errorf(s.Pos(), "%s returns %d values, not %d", sig.name, len(want), len(s.Results))
		for _, e := range s.Results {
			tc.expr(e)
		}
		return
	}
	for i, e := range s.Results {
		tc.assignable(tc.expr(e), want[i], e.Pos(), "return statement")
	}
}
