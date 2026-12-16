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
		if !workflowFile(pass, file) {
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
			p.checkField(field.Pos(), field.Type(), make(map[types.Type]bool), report)
		}

		p.checkBodies(pass.TypesInfo, roots[owner], functions, report)
	}

	return nil, nil
}

func (p *WorkflowCompositionPlugin) checkField(pos token.Pos, t types.Type, seen map[types.Type]bool, report func(token.Pos, *types.TypeName)) {
	// Named collections can refer to themselves, e.g. type Tree map[string]Tree.
	if seen[t] {
		return
	}

	seen[t] = true
	switch container := t.Underlying().(type) {
	case *types.Map:
		p.checkField(pos, container.Key(), seen, report)
		p.checkField(pos, container.Elem(), seen, report)
	case interface{ Elem() types.Type }: // pointers, arrays, slices and channels
		p.checkField(pos, container.Elem(), seen, report)
	default:
		report(pos, workflowType(t))
	}
}

func (*WorkflowCompositionPlugin) owner(pass *analysis.Pass, fn *types.Func, workflows map[*types.TypeName]*ast.TypeSpec) *types.TypeName {
	recv := fn.Signature().Recv()
	if recv == nil {
		return workflowConstructor(pass, fn, workflows)
	}

	owner := workflowType(recv.Type())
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
			var target *types.TypeName
			switch expr := node.(type) {
			case *ast.CompositeLit:
				target = workflowType(info.TypeOf(expr))
			case *ast.CallExpr:
				switch callee := typeutil.Callee(info, expr).(type) {
				case *types.Builtin:
					if callee == types.Universe.Lookup("new") {
						target = workflowType(info.TypeOf(expr))
					}
				case *types.Func:
					fn, ok := functions[callee]
					if ok && fn.owner == nil {
						bodies = append(bodies, fn.body)
					}

					target = fn.owner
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
