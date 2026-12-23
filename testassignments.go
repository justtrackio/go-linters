package linters

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"golang.org/x/tools/go/types/typeutil"
)

// testAssignments pairs test values with the types they are passed to.
// The package is already type checked; no method-set search or call graph is needed.
type testAssignments struct {
	info   *types.Info
	assign func(target, value types.Type)
}

func (a testAssignments) visit(node ast.Node, stack []ast.Node) bool {
	switch n := node.(type) {
	case *ast.CallExpr:
		fun := a.info.Types[n.Fun]
		if fun.IsType() {
			a.assign(fun.Type, a.info.TypeOf(n.Args[0]))
		} else if sig, ok := fun.Type.Underlying().(*types.Signature); ok {
			a.arguments(sig.Params(), n.Args, sig.Variadic() && !n.Ellipsis.IsValid())

			if fn := typeutil.StaticCallee(a.info, n); fn != nil && fn.Signature().TypeParams().Len() != 0 {
				a.constraints(fn.Signature(), sig)
			}
		}
	case *ast.ValueSpec:
		if n.Type != nil {
			a.values(n.Values, func(_ int, value types.Type) { a.assign(a.info.TypeOf(n.Type), value) })
		}
	case *ast.AssignStmt:
		if n.Tok == token.ASSIGN || n.Tok == token.DEFINE {
			a.values(n.Rhs, func(i int, value types.Type) { a.assign(a.info.TypeOf(n.Lhs[i]), value) })
		}
	case *ast.ReturnStmt:
		for _, parent := range slices.Backward(stack) {
			switch fn := parent.(type) {
			case *ast.FuncDecl:
				a.arguments(a.info.Defs[fn.Name].(*types.Func).Signature().Results(), n.Results, false)

				return true
			case *ast.FuncLit:
				a.arguments(a.info.TypeOf(fn).(*types.Signature).Results(), n.Results, false)

				return true
			}
		}
	case *ast.CompositeLit:
		a.literal(n)
	case *ast.RangeStmt:
		if n.Tok == token.ASSIGN {
			a.rangeAssignment(n)
		}
	case *ast.SendStmt:
		if ch, ok := a.info.TypeOf(n.Chan).Underlying().(*types.Chan); ok {
			a.assign(ch.Elem(), a.info.TypeOf(n.Value))
		}
	}

	return true
}

// Match direct dependency parameters T, not type arguments used only in
// callback schemas. Method expressions have an extra receiver argument.
func (a testAssignments) constraints(decl, call *types.Signature) {
	offset := call.Params().Len() - decl.Params().Len()
	for i := range decl.Params().Len() {
		param := decl.Params().At(i).Type()
		actual := call.Params().At(i + offset).Type()

		if decl.Variadic() && i == decl.Params().Len()-1 {
			param = param.(*types.Slice).Elem()
			actual = actual.(*types.Slice).Elem()
		}

		if t, ok := param.(*types.TypeParam); ok {
			a.assign(t.Constraint(), actual)
		}
	}
}

func (a testAssignments) rangeAssignment(loop *ast.RangeStmt) {
	t := a.info.TypeOf(loop.X).Underlying()
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem().Underlying()
	}

	switch source := t.(type) {
	case *types.Map:
		a.assign(a.info.TypeOf(loop.Key), source.Key())
	case *types.Chan:
		a.assign(a.info.TypeOf(loop.Key), source.Elem())
	case *types.Signature:
		yield, ok := source.Params().At(0).Type().Underlying().(*types.Signature)
		if !ok {
			return // The yield function is itself a type parameter.
		}

		a.assign(a.info.TypeOf(loop.Key), yield.Params().At(0).Type())

		if loop.Value != nil {
			a.assign(a.info.TypeOf(loop.Value), yield.Params().At(1).Type())
		}
	}

	if source, ok := t.(interface{ Elem() types.Type }); ok && loop.Value != nil {
		a.assign(a.info.TypeOf(loop.Value), source.Elem())
	}
}

func (a testAssignments) arguments(params *types.Tuple, args []ast.Expr, variadic bool) {
	a.values(args, func(i int, value types.Type) {
		if variadic && i >= params.Len()-1 {
			a.assign(params.At(params.Len()-1).Type().(*types.Slice).Elem(), value)
		} else {
			a.assign(params.At(i).Type(), value)
		}
	})
}

// A single expression can fill multiple positions, e.g. newService(dependencies()).
func (a testAssignments) values(exprs []ast.Expr, visit func(int, types.Type)) {
	for i, expr := range exprs {
		t := a.info.TypeOf(expr)
		if tuple, ok := t.(*types.Tuple); ok {
			for j := range tuple.Len() {
				visit(j, tuple.At(j).Type())
			}

			return
		}

		visit(i, t)
	}
}

func (a testAssignments) literal(lit *ast.CompositeLit) {
	t := a.info.TypeOf(lit).Underlying()
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem().Underlying()
	}

	for i, elem := range lit.Elts {
		var key ast.Expr
		if kv, ok := elem.(*ast.KeyValueExpr); ok {
			key, elem = kv.Key, kv.Value
		}

		value := a.info.TypeOf(elem)
		switch container := t.(type) {
		case *types.Struct:
			if key != nil {
				a.assign(a.info.TypeOf(key), value)
			} else {
				a.assign(container.Field(i).Type(), value)
			}
		case *types.Map:
			a.assign(container.Key(), a.info.TypeOf(key))
			a.assign(container.Elem(), value)
		case interface{ Elem() types.Type }: // array or slice
			a.assign(container.Elem(), value)
		}
	}
}
