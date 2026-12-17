package linters

import (
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("workflowstructure", NewWorkflowStructure)
}

// WorkflowStructurePlugin keeps a workflow and its public entry points together.
type WorkflowStructurePlugin struct{}

func NewWorkflowStructure(_ any) (register.LinterPlugin, error) {
	return &WorkflowStructurePlugin{}, nil
}

func (*WorkflowStructurePlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (p *WorkflowStructurePlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "workflowstructure",
		Doc:  "checks the file, constructor and Execute method of each workflow",
		Run:  p.run,
	}}, nil
}

func (p *WorkflowStructurePlugin) run(pass *analysis.Pass) (any, error) {
	workflows := workflowTypes(pass)
	if workflows == nil {
		return nil, nil
	}

	constructors := make(map[*types.TypeName]bool)
	executors := make(map[*types.TypeName]bool)
	excluded := make(map[*token.File]bool)

	for _, file := range pass.Files {
		if !productionFile(pass, file) {
			excluded[pass.Fset.File(file.Pos())] = true

			continue
		}

		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !fn.Name.IsExported() {
				continue
			}

			function := pass.TypesInfo.Defs[fn.Name].(*types.Func)

			sig := function.Signature()
			if sig.Recv() == nil {
				if owner := workflowConstructor(pass, function, workflows); owner == nil {
					pass.Reportf(fn.Name.Pos(), "move exported function %s into a workflow's Execute method or make it private", fn.Name.Name)
				} else if fn.Name.Name == "New"+owner.Name() {
					p.checkLocation(pass, owner, fn)
					constructors[owner] = true
				}

				continue
			}

			owner := namedTypeObject(sig.Recv().Type())
			if workflows[owner] == nil {
				continue
			}

			if fn.Name.Name != "Execute" {
				pass.Reportf(fn.Name.Pos(), "%s should expose only Execute; make %s private or give the operation its own workflow", owner.Name(), fn.Name.Name)

				continue
			}

			executors[owner] = true
			p.checkLocation(pass, owner, fn)

			if !p.contextFirst(sig) {
				pass.Reportf(fn.Name.Pos(), "make context.Context the first parameter of %s.Execute", owner.Name())
			}
		}
	}

	seen := make(map[*token.File]*types.TypeName)
	for obj := range workflows {
		file := pass.Fset.File(obj.Pos())
		p.checkPromotedMethods(pass, obj, excluded)

		expected := p.filename(obj.Name())
		if filepath.Base(file.Name()) != expected {
			pass.Reportf(obj.Pos(), "declare %s in %s with one workflow per file", obj.Name(), expected)
		} else if other := seen[file]; other != nil {
			first, second := other, obj
			if first.Pos() > second.Pos() {
				first, second = second, first
			}

			pass.Reportf(second.Pos(), "%s and %s both map to %s; rename one and give each workflow its own file", first.Name(), second.Name(), expected)
		} else {
			seen[file] = obj
		}

		if !constructors[obj] {
			pass.Reportf(obj.Pos(), "declare New%s in %s beside the workflow", obj.Name(), expected)
		}

		if !executors[obj] {
			pass.Reportf(obj.Pos(), "declare Execute with context.Context first on %s in %s", obj.Name(), expected)
		}
	}

	return nil, nil
}

func (*WorkflowStructurePlugin) checkPromotedMethods(pass *analysis.Pass, owner *types.TypeName, excluded map[*token.File]bool) {
	fields := owner.Type().Underlying().(*types.Struct)
	for method := range types.NewMethodSet(types.NewPointer(owner.Type())).Methods() {
		path := method.Index()
		if len(path) == 1 || !method.Obj().Exported() || method.Obj().Name() == "Execute" {
			continue
		}

		if !excluded[pass.Fset.File(method.Obj().Pos())] {
			pass.Reportf(fields.Field(path[0]).Pos(), "%s should expose only Execute; use a named field to avoid promoting %s", owner.Name(), method.Obj().Name())
		}
	}
}

func (*WorkflowStructurePlugin) checkLocation(pass *analysis.Pass, owner *types.TypeName, fn *ast.FuncDecl) {
	file := pass.Fset.File(owner.Pos())
	if file != pass.Fset.File(fn.Pos()) {
		pass.Reportf(fn.Name.Pos(), "move %s to %s with %s", fn.Name.Name, filepath.Base(file.Name()), owner.Name())
	}
}

func (*WorkflowStructurePlugin) contextFirst(sig *types.Signature) bool {
	if sig.Params().Len() == 0 {
		return false
	}

	named, ok := types.Unalias(sig.Params().At(0).Type()).(*types.Named)

	return ok && named.Obj().Name() == "Context" && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "context"
}

func (*WorkflowStructurePlugin) filename(name string) string {
	var b strings.Builder
	letters := []rune(name)

	for i, r := range letters {
		if i > 0 && unicode.IsUpper(r) {
			prev := letters[i-1]
			if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && i+1 < len(letters) && unicode.IsLower(letters[i+1])) {
				b.WriteByte('_')
			}
		}

		b.WriteRune(unicode.ToLower(r))
	}

	b.WriteString(".go")

	return b.String()
}
