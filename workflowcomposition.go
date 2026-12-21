package linters

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("workflowcomposition", NewWorkflowComposition)
}

// WorkflowCompositionPlugin keeps workflows in the same package independent.
type WorkflowCompositionPlugin struct{}

func NewWorkflowComposition(_ any) (register.LinterPlugin, error) {
	return &WorkflowCompositionPlugin{}, nil
}

func (*WorkflowCompositionPlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (p *WorkflowCompositionPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "workflowcomposition",
		Doc:  "reports dependencies between workflows in the same package",
		Run:  p.run,
	}}, nil
}

type workflowFunction struct {
	owner *types.TypeName
	body  *ast.BlockStmt
}

func (p *WorkflowCompositionPlugin) run(pass *analysis.Pass) (any, error) {
	workflows := workflowTypes(pass)
	if len(workflows) < 2 {
		return nil, nil
	}

	functions := make(map[*types.Func]workflowFunction)
	roots := make(map[*types.TypeName][]*ast.BlockStmt)

	for _, file := range pass.Files {
		if !productionFile(pass, file) {
			continue
		}

		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}

			obj := pass.TypesInfo.Defs[fn.Name].(*types.Func)
			owner := p.owner(pass, obj, workflows)
			functions[obj] = workflowFunction{owner, fn.Body}

			if owner != nil {
				roots[owner] = append(roots[owner], fn.Body)
			}
		}
	}

	for owner := range workflows {
		report := func(pos token.Pos, target *types.TypeName) {
			if target != owner && workflows[target] != nil {
				pass.Reportf(pos, "workflow %s depends on workflow %s; extract the shared operation into a service and inject it into both workflows", owner.Name(), target.Name())
			}
		}

		for field := range owner.Type().Underlying().(*types.Struct).Fields() {
			p.checkField(pass.Pkg, field, report)
		}

		p.checkBodies(pass.TypesInfo, roots[owner], functions, report)
	}

	return nil, nil
}

func (*WorkflowCompositionPlugin) checkField(pkg *types.Package, field *types.Var, report func(token.Pos, *types.TypeName)) {
	// Follow local dependency holders, but stop at a workflow or foreign type.
	seen := make(map[types.Type]bool)
	pending := []types.Type{field.Type()}

	for len(pending) > 0 {
		t := types.Unalias(pending[len(pending)-1])
		pending = pending[:len(pending)-1]

		if seen[t] {
			continue
		}

		seen[t] = true
		if named, ok := t.(*types.Named); ok && named.Obj().Pkg() != pkg {
			continue
		}

		switch container := t.Underlying().(type) {
		case *types.Struct:
			if obj := namedTypeObject(t); obj != nil && obj.Exported() {
				report(field.Pos(), obj)

				continue
			}

			for inner := range container.Fields() {
				pending = append(pending, inner.Type())
			}
		case *types.Map:
			pending = append(pending, container.Key(), container.Elem())
		case interface{ Elem() types.Type }: // pointers, arrays, slices and channels
			pending = append(pending, container.Elem())
		}
	}
}

func (*WorkflowCompositionPlugin) owner(pass *analysis.Pass, fn *types.Func, workflows map[*types.TypeName]*ast.TypeSpec) *types.TypeName {
	recv := fn.Signature().Recv()
	if recv == nil {
		return workflowConstructor(pass, fn, workflows)
	}

	owner := namedTypeObject(recv.Type())
	if workflows[owner] == nil {
		return nil
	}

	return owner
}

func (*WorkflowCompositionPlugin) checkBodies(info *types.Info, bodies []*ast.BlockStmt, functions map[*types.Func]workflowFunction, report func(token.Pos, *types.TypeName)) {
	// Follow local helpers once per workflow, including recursive and shared helpers.
	seen := make(map[*ast.BlockStmt]bool)
	for len(bodies) > 0 {
		body := bodies[len(bodies)-1]
		bodies = bodies[:len(bodies)-1]

		if seen[body] {
			continue
		}

		seen[body] = true

		var last token.Pos
		for node := range ast.Preorder(body) {
			target := constructedType(info, node)
			var referenced *types.Func

			switch expr := node.(type) {
			case *ast.SelectorExpr:
				// Check the selection itself: a method may be passed as a callback.
				referenced, _ = info.Uses[expr.Sel].(*types.Func)
			case *ast.Ident:
				if fn, ok := info.Uses[expr].(*types.Func); ok && fn.Signature().Recv() == nil {
					referenced = fn
				}
			}

			if referenced != nil {
				fn, ok := functions[referenced.Origin()]
				target = fn.owner

				if ok && target == nil {
					bodies = append(bodies, fn.body)
				}
			}

			// NewOther().Execute() is one dependency, not two.
			if target != nil && node.Pos() != last {
				report(node.Pos(), target)
				last = node.Pos()
			}
		}
	}
}

func constructedType(info *types.Info, node ast.Node) *types.TypeName {
	switch expr := node.(type) {
	case *ast.ValueSpec:
		// A zero-valued struct constructs a component; a nil pointer does not.
		if expr.Type != nil && len(expr.Values) == 0 {
			if named, ok := types.Unalias(info.TypeOf(expr.Type)).(*types.Named); ok {
				return named.Obj()
			}
		}
	case *ast.CompositeLit:
		return namedTypeObject(info.TypeOf(expr))
	case *ast.CallExpr:
		// new(value) takes the address of an existing value, unlike new(Type).
		if id, ok := ast.Unparen(expr.Fun).(*ast.Ident); ok && info.Uses[id] == types.Universe.Lookup("new") && info.Types[expr.Args[0]].IsType() {
			return namedTypeObject(info.TypeOf(expr))
		}
	}

	return nil
}
