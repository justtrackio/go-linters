package linters

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

func init() {
	register.Plugin("workflowstate", NewWorkflowState)
}

// WorkflowStatePlugin keeps invocation state off shared workflows.
type WorkflowStatePlugin struct{}

func NewWorkflowState(_ any) (register.LinterPlugin, error) {
	return &WorkflowStatePlugin{}, nil
}

func (*WorkflowStatePlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (p *WorkflowStatePlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "workflowstate",
		Doc:  "reports writes to workflow receiver fields during Execute",
		Run:  p.run,
	}}, nil
}

func (*WorkflowStatePlugin) run(pass *analysis.Pass) (any, error) {
	workflows := workflowTypes(pass)
	if len(workflows) == 0 {
		return nil, nil
	}

	writes := workflowWrites{pass, make(map[*types.Func]*ast.BlockStmt), make(map[*types.Var]bool)}
	for _, file := range pass.Files {
		if !productionFile(pass, file) {
			continue
		}

		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}

			writes.bodies[pass.TypesInfo.Defs[fn.Name].(*types.Func)] = fn.Body
		}
	}

	for fn, body := range writes.bodies {
		recv := fn.Signature().Recv()
		if fn.Name() == "Execute" && recv != nil && workflows[namedTypeObject(recv.Type())] != nil {
			writes.check(body, recv)
		}
	}

	return nil, nil
}

type workflowWrites struct {
	pass   *analysis.Pass
	bodies map[*types.Func]*ast.BlockStmt
	seen   map[*types.Var]bool
}

// Visit a helper once per parameter that receives the workflow, even in recursive calls.
func (w *workflowWrites) check(body *ast.BlockStmt, receiver *types.Var) {
	if _, pointer := types.Unalias(receiver.Type()).(*types.Pointer); !pointer || w.seen[receiver] {
		return
	}

	w.seen[receiver] = true
	info := w.pass.TypesInfo
	owner := namedTypeObject(receiver.Type())
	// An alias assigned inside one branch is not evidence in its sibling.
	aliases := map[types.Object]token.Pos{receiver: body.End()}
	isReceiver := func(expr ast.Expr) bool {
		id, ok := ast.Unparen(expr).(*ast.Ident)

		return ok && id.Pos() < aliases[info.Uses[id]]
	}

	unbind := func(targets ...ast.Expr) {
		for _, target := range targets {
			if id, ok := ast.Unparen(target).(*ast.Ident); ok {
				delete(aliases, info.ObjectOf(id))
			}
		}
	}

	write := func(expr ast.Expr) {
		if ptr, ok := ast.Unparen(expr).(*ast.StarExpr); ok && isReceiver(ptr.X) {
			w.pass.Reportf(ptr.Pos(), "workflow %s overwrites its receiver during Execute; keep invocation state local", owner.Name())

			return
		}

		var field *ast.Ident

		// Follow both explicit and promoted fields through inline storage.
		// A pointer below the receiver leads to a different object.
		for {
			if index, ok := ast.Unparen(expr).(*ast.IndexExpr); ok {
				if _, array := info.TypeOf(index.X).Underlying().(*types.Array); !array {
					return
				}

				expr = index.X

				continue
			}

			sel, _ := ast.Unparen(expr).(*ast.SelectorExpr)
			if sel == nil {
				return
			}

			if field == nil {
				field = sel.Sel
			}

			selection := info.Selections[sel]
			if selection == nil {
				return
			}

			base := ast.Unparen(sel.X)
			if ptr, ok := base.(*ast.StarExpr); ok {
				base = ptr.X
			}

			root := isReceiver(base)
			t := selection.Recv()

			if ptr, ok := types.Unalias(t).(*types.Pointer); ok && root {
				t = ptr.Elem()
			}

			for _, index := range selection.Index() {
				s, _ := t.Underlying().(*types.Struct)
				if s == nil {
					return
				}

				t = s.Field(index).Type()
			}

			if root {
				w.pass.Reportf(field.Pos(), "workflow %s writes receiver field %s during Execute; keep invocation state local", owner.Name(), field.Name)

				return
			}

			expr = sel.X
		}
	}

	var visit func(ast.Node) bool
	visit = func(node ast.Node) bool {
		switch stmt := node.(type) {
		case *ast.AssignStmt:
			// Calls and simultaneous assignments use the old receiver bindings.
			for _, rhs := range stmt.Rhs {
				ast.Inspect(rhs, visit)
			}

			var bound []types.Object
			for i, lhs := range stmt.Lhs {
				write(lhs)
				ast.Inspect(lhs, visit)

				id, ok := ast.Unparen(lhs).(*ast.Ident)
				if ok && id.Name != "_" && len(stmt.Lhs) == len(stmt.Rhs) && isReceiver(stmt.Rhs[i]) {
					bound = append(bound, info.ObjectOf(id))
				}
			}

			unbind(stmt.Lhs...)

			for _, obj := range bound {
				aliases[obj] = w.pass.Pkg.Scope().Innermost(stmt.Pos()).End()
			}

			return false
		case *ast.ValueSpec:
			for i, name := range stmt.Names {
				if name.Name != "_" && len(stmt.Names) == len(stmt.Values) && isReceiver(stmt.Values[i]) {
					aliases[info.Defs[name]] = w.pass.Pkg.Scope().Innermost(name.Pos()).End()
				}
			}
		case *ast.IncDecStmt:
			write(stmt.X)
		case *ast.RangeStmt:
			// The range source and both targets use the pre-iteration bindings.
			ast.Inspect(stmt.X, visit)

			for _, target := range []ast.Expr{stmt.Key, stmt.Value} {
				if target != nil {
					write(target)
					ast.Inspect(target, visit)
				}
			}

			unbind(stmt.Key, stmt.Value)
			ast.Inspect(stmt.Body, visit)

			return false
		case *ast.FuncLit:
			return false // Passing a callback is not a call.
		case *ast.CallExpr:
			if lit, ok := ast.Unparen(stmt.Fun).(*ast.FuncLit); ok {
				ast.Inspect(lit.Body, visit)
			} else {
				w.follow(stmt, owner, isReceiver)
			}
		}

		return true
	}
	ast.Inspect(body, visit)
}

func (w *workflowWrites) follow(call *ast.CallExpr, owner *types.TypeName, isReceiver func(ast.Expr) bool) {
	info := w.pass.TypesInfo
	fn := typeutil.StaticCallee(info, call)

	body := w.bodies[fn]
	if body == nil || fn.Exported() {
		return
	}

	sig := fn.Signature()
	args := call.Args

	if recv := sig.Recv(); recv != nil {
		selector := ast.Unparen(call.Fun).(*ast.SelectorExpr)
		base := selector.X

		if info.Selections[selector].Kind() == types.MethodExpr {
			base, args = args[0], args[1:]
		}

		if isReceiver(base) && namedTypeObject(recv.Type()) == owner {
			w.check(body, recv)
		}
	}

	for i, arg := range args {
		if i < sig.Params().Len() && isReceiver(arg) && namedTypeObject(sig.Params().At(i).Type()) == owner {
			w.check(body, sig.Params().At(i))
		}
	}
}
