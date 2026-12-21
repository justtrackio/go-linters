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

// DependencyResolutionPlugin keeps dependency lookup out of runtime entry points.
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
		Doc:       "reports handlers, workflows, services and message callbacks resolving dependencies at runtime",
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
	entries := make(map[*types.Func]string)
	callers := make(map[*types.Func][]resolutionCall)
	anchors := make(map[*types.Func]string)
	var queue []*types.Func

	record := func(caller, callee *types.Func, pos token.Pos) {
		if _, seen := anchors[callee]; !seen {
			anchors[callee] = p.anchor(pass, prefix, callee)
			if anchors[callee] != "" {
				queue = append(queue, callee)
			}
		}

		if callee.Pkg() == pass.Pkg || anchors[callee] != "" {
			callers[callee] = append(callers[callee], resolutionCall{caller, pos})
		}
	}

	if layer == "gateways" {
		p.handlers(pass, prefix, entries, record)
	}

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
			if entries[caller] == "handler" {
				continue // already walked with the registration's callback bindings
			}

			if role := p.entry(caller, layer, service, workflows); role != "" {
				entries[caller] = role
			} else if p.constructor(pass, caller, layer, service, workflows) {
				anchors[caller] = pass.Pkg.Name() + "." + caller.Name()
				queue = append(queue, caller)
			}

			p.calls(pass.TypesInfo, fn.Body, func(callee *types.Func, call *ast.CallExpr) {
				if callee != nil {
					record(caller, callee, call.Pos())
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
			if role := entries[caller]; role != "" {
				name := "HTTP handler"
				if role != "handler" {
					name = caller.Name()
				}

				pass.Reportf(call.pos, "%s resolves a dependency through %s (%s); inject it in the %s constructor", name, fn.Name(), anchor, role)

				continue // report at the innermost entry, not again at its callers
			}

			if anchors[caller] == "" {
				anchors[caller] = anchor
				queue = append(queue, caller)
			}
		}
	}

	return nil, nil
}

func (*DependencyResolutionPlugin) entry(fn *types.Func, layer string, service *types.TypeName, workflows map[*types.TypeName]*ast.TypeSpec) string {
	sig := fn.Signature()
	if sig.Recv() == nil || !fn.Exported() {
		return ""
	}

	owner := namedTypeObject(sig.Recv().Type())
	switch {
	case fn.Name() == "Execute" && workflows[owner] != nil:
		return "workflow"
	case service != nil && owner == service:
		return "service"
	case (layer == "consumers" || layer == "subscribers") && sig.Params().Len() >= 2 && contextFirst(sig):
		if fn.Name() == "Consume" || fn.Name() == "Handle" || layer == "subscribers" && (fn.Name() == "Transform" || fn.Name() == "Persist") {
			return strings.TrimSuffix(layer, "s")
		}
	}

	return ""
}

func (*DependencyResolutionPlugin) constructor(pass *analysis.Pass, fn *types.Func, layer string, service *types.TypeName, workflows map[*types.TypeName]*ast.TypeSpec) bool {
	if service == nil && workflows == nil && layer != "repositories" {
		return false
	}

	var suffix string
	var ok bool
	if suffix, ok = strings.CutPrefix(fn.Name(), "New"); !ok {
		suffix, ok = strings.CutPrefix(fn.Name(), "Provide")
	}

	if !ok || suffix != "" && !ast.IsExported(suffix) {
		return false
	}

	sig := fn.Signature()

	if sig.Recv() != nil || sig.Results().Len() == 0 {
		return false
	}

	if workflows != nil {
		return workflowConstructor(pass, fn, workflows) != nil
	}

	result := namedTypeObject(sig.Results().At(0).Type())
	return result != nil && (result == service ||
		layer == "repositories" && result.Pkg() == fn.Pkg() && result.Name() == "Repository")
}

func (*DependencyResolutionPlugin) anchor(pass *analysis.Pass, prefix string, fn *types.Func) string {
	pkg := fn.Pkg()
	if pkg == nil {
		return ""
	}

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

// Follow invoked callbacks with each registration's bindings, not factory setup.
func (p *DependencyResolutionPlugin) handlers(pass *analysis.Pass, prefix string, entries map[*types.Func]string, record func(*types.Func, *types.Func, token.Pos)) {
	routes, handlers := gatewayHandlers(pass, prefix)
	seen := make(map[token.Pos]bool)
	active := make(map[*ast.BlockStmt]bool)
	var walk func(*gatewayRoutes, ast.Expr)
	walk = func(scope *gatewayRoutes, expr ast.Expr) {
		scope, body, fn := scope.resolve(expr)
		if fn != nil && fn.Pkg() != pass.Pkg {
			// A sibling package exports the lookup fact, not the handler body.
			entries[nil] = "handler"
			record(nil, fn, expr.Pos())

			return
		}

		if fn != nil {
			body = scope.bodies[fn]
		}

		if body == nil || active[body] {
			return
		}

		entries[fn] = "handler" // nil denotes an inline callback
		active[body] = true
		p.calls(pass.TypesInfo, body, func(callee *types.Func, call *ast.CallExpr) {
			if callee == nil {
				walk(scope, call.Fun)
			} else if !seen[call.Pos()] {
				seen[call.Pos()] = true
				record(fn, callee, call.Pos())
			}
		})
		delete(active, body)
	}

	for _, handler := range handlers {
		walk(routes, handler)
	}
}

func (p *DependencyResolutionPlugin) calls(info *types.Info, body *ast.BlockStmt, visit func(*types.Func, *ast.CallExpr)) {
	ast.Inspect(body, func(node ast.Node) bool {
		switch expr := node.(type) {
		case *ast.FuncLit:
			return false // Passing or returning a callback does not call it.
		case *ast.CallExpr:
			if lit, ok := ast.Unparen(expr.Fun).(*ast.FuncLit); ok {
				p.calls(info, lit.Body, visit)
			} else if fn := typeutil.StaticCallee(info, expr); fn != nil {
				visit(fn.Origin(), expr)
			} else {
				visit(nil, expr)
			}
		}

		return true
	})
}
