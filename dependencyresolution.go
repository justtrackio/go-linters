package linters

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

func init() {
	register.Plugin("dependencyresolution", NewDependencyResolution)
}

type resolutionFact struct {
	Prefix string
	Anchor string
}

func (*resolutionFact) AFact() {}

type resolutionCall struct {
	caller *types.Func
	pos    token.Pos
}

// DependencyResolutionPlugin keeps dependency lookup out of workflow execution.
type DependencyResolutionPlugin struct{}

func NewDependencyResolution(_ any) (register.LinterPlugin, error) {
	return &DependencyResolutionPlugin{}, nil
}

func (*DependencyResolutionPlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (p *DependencyResolutionPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name:      "dependencyresolution",
		Doc:       "reports workflows resolving dependencies during Execute",
		Run:       p.run,
		FactTypes: []analysis.Fact{new(resolutionFact)},
	}}, nil
}

func (p *DependencyResolutionPlugin) run(pass *analysis.Pass) (any, error) {
	prefix, path := internalPackage(pass)

	layer, _, _ := strings.Cut(path, "/")
	if layerImports[layer] == nil {
		return nil, nil
	}

	workflows := workflowTypes(pass)
	service, _ := serviceDeclaration(pass)
	callers := make(map[*types.Func][]resolutionCall)
	anchors := make(map[*types.Func]string)
	var queue []*types.Func

	for _, file := range pass.Files {
		if !productionFile(pass, file) {
			continue
		}

		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}

			caller := pass.TypesInfo.Defs[fn.Name].(*types.Func)
			if service != nil && p.serviceConstructor(caller, service) {
				anchors[caller] = pass.Pkg.Name() + "." + caller.Name()
				queue = append(queue, caller)
			}

			p.calls(pass.TypesInfo, fn.Body, func(callee *types.Func, pos token.Pos) {
				if _, seen := anchors[callee]; !seen {
					anchors[callee] = p.anchor(pass, prefix, callee)
					if anchors[callee] != "" {
						queue = append(queue, callee)
					}
				}

				if callee.Pkg() == pass.Pkg || anchors[callee] != "" {
					callers[callee] = append(callers[callee], resolutionCall{caller, pos})
				}
			})
		}
	}

	// Walk backwards once per resolving function, even through recursive helpers.
	for len(queue) > 0 {
		fn := queue[0]
		queue = queue[1:]

		anchor := anchors[fn]
		if fn.Pkg() == pass.Pkg && fn.Exported() {
			pass.ExportObjectFact(fn, &resolutionFact{Prefix: prefix, Anchor: anchor})
		}

		for _, call := range callers[fn] {
			caller := call.caller
			if recv := caller.Signature().Recv(); recv != nil && caller.Name() == "Execute" && workflows[namedTypeObject(recv.Type())] != nil {
				pass.Reportf(call.pos, "Execute resolves a dependency through %s (%s); inject it in the workflow constructor", fn.Name(), anchor)
			}

			if anchors[caller] == "" {
				anchors[caller] = anchor
				queue = append(queue, caller)
			}
		}
	}

	return nil, nil
}

func (*DependencyResolutionPlugin) serviceConstructor(fn *types.Func, service *types.TypeName) bool {
	suffix, ok := strings.CutPrefix(fn.Name(), "New")
	if !ok || suffix != "" && !ast.IsExported(suffix) {
		return false
	}

	sig := fn.Signature()

	return sig.Recv() == nil && sig.Results().Len() > 0 && namedTypeObject(sig.Results().At(0).Type()) == service
}

func (*DependencyResolutionPlugin) anchor(pass *analysis.Pass, prefix string, fn *types.Func) string {
	pkg := fn.Pkg()
	if pkg.Path() == "github.com/justtrackio/gosoline/pkg/appctx" && fn.Signature().Recv() == nil && (fn.Name() == "Get" || fn.Name() == "Provide") {
		return "appctx." + fn.Name()
	}

	if !strings.HasPrefix(pkg.Path(), prefix) {
		return ""
	}

	// The defining pass knows its actual module, including nested modules and replacements.
	var fact resolutionFact
	if pkg != pass.Pkg && pass.ImportObjectFact(fn, &fact) && fact.Prefix == prefix {
		return fact.Anchor
	}

	return ""
}

func (p *DependencyResolutionPlugin) calls(info *types.Info, body *ast.BlockStmt, visit func(*types.Func, token.Pos)) {
	ast.Inspect(body, func(node ast.Node) bool {
		switch expr := node.(type) {
		case *ast.FuncLit:
			return false // Passing or returning a callback does not call it.
		case *ast.CallExpr:
			if lit, ok := ast.Unparen(expr.Fun).(*ast.FuncLit); ok {
				p.calls(info, lit.Body, visit)
			} else if fn := typeutil.StaticCallee(info, expr); fn != nil {
				visit(fn.Origin(), expr.Pos())
			}
		}

		return true
	})
}
