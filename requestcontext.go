package linters

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("requestcontext", NewRequestContext)
}

// RequestContextPlugin checks context arguments at layer call sites.
type RequestContextPlugin struct{}

func NewRequestContext(_ any) (register.LinterPlugin, error) {
	return &RequestContextPlugin{}, nil
}

func (*RequestContextPlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (p *RequestContextPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "requestcontext",
		Doc:  "reports Gin contexts and discarded request contexts passed to context.Context parameters",
		Run:  p.run,
	}}, nil
}

func (*RequestContextPlugin) run(pass *analysis.Pass) (any, error) {
	_, path := internalPackage(pass)
	if layer, _, _ := strings.Cut(path, "/"); layerImports[layer] == nil {
		return nil, nil
	}

	for _, file := range pass.Files {
		if !productionFile(pass, file) {
			continue
		}

		origins := make(contextOrigins)
		var stack []ast.Node
		ast.Inspect(file, func(node ast.Node) bool {
			if node != nil {
				if loop, ok := node.(*ast.RangeStmt); ok && loop.Tok == token.ASSIGN {
					origins.forget(pass, loop.Key)
					origins.forget(pass, loop.Value)
				}

				stack = append(stack, node)

				return true
			}

			// Visit the RHS before overwriting its inputs, e.g. ctx, cancel := context.WithCancel(ctx).
			node = stack[len(stack)-1]
			stack = stack[:len(stack)-1]

			switch n := node.(type) {
			case *ast.AssignStmt:
				for i, lhs := range n.Lhs {
					if id, ok := ast.Unparen(lhs).(*ast.Ident); ok {
						origins.record(pass, id, n.Rhs, i, len(n.Lhs))
					}
				}
			case *ast.ValueSpec:
				for i, id := range n.Names {
					origins.record(pass, id, n.Values, i, len(n.Names))
				}
			case *ast.UnaryExpr:
				if n.Op == token.AND {
					origins.forget(pass, n.X)
				}
			case *ast.CallExpr:
				origins.check(pass, n, stack)
			}

			return true
		})
	}

	return nil, nil
}

type contextOrigin struct {
	name string
	end  token.Pos
}

// Keep only known local origins. A write in a branch invalidates the previous
// value but does not establish a new one beyond that branch.
type contextOrigins map[types.Object]contextOrigin

func (o contextOrigins) forget(pass *analysis.Pass, expr ast.Expr) {
	if id, ok := ast.Unparen(expr).(*ast.Ident); ok {
		delete(o, pass.TypesInfo.Uses[id])
	}
}

func (o contextOrigins) record(pass *analysis.Pass, id *ast.Ident, rhs []ast.Expr, i, count int) {
	v, ok := pass.TypesInfo.ObjectOf(id).(*types.Var)
	if !ok || v.Parent() == pass.Pkg.Scope() || !isContext(v.Type()) {
		return
	}

	delete(o, v)
	if len(rhs) == count && (count == 1 || pass.TypesInfo.Defs[id] != nil) {
		if name := o.source(pass, rhs[i]); name != "" {
			o[v] = contextOrigin{name, pass.Pkg.Scope().Innermost(id.Pos()).End()}
		}
	}
}

func (o contextOrigins) source(pass *analysis.Pass, arg ast.Expr) string {
	if o.pointer(pass.TypesInfo.TypeOf(arg), gatewayGinPackage, "Context") {
		return "*gin.Context"
	}

	switch expr := ast.Unparen(arg).(type) {
	case *ast.Ident:
		if origin := o[pass.TypesInfo.Uses[expr]]; expr.Pos() < origin.end {
			return origin.name
		}
	case *ast.CallExpr:
		if pass.TypesInfo.Types[expr.Fun].IsType() && isContext(pass.TypesInfo.TypeOf(expr)) {
			return o.source(pass, expr.Args[0])
		}

		fn := calledFunc(pass, expr.Fun)
		if packageFunctionIs(fn, "context", "Background") || packageFunctionIs(fn, "context", "TODO") {
			return "context." + fn.Name() + "()"
		}
	}

	return ""
}

func (o contextOrigins) check(pass *analysis.Pass, call *ast.CallExpr, stack []ast.Node) {
	fun := pass.TypesInfo.Types[call.Fun]
	if len(call.Args) == 0 || !fun.IsValue() {
		return
	}

	sig, _ := fun.Type.Underlying().(*types.Signature)
	if sig == nil {
		return
	}

	last := sig.Params().Len() - 1
	for i, arg := range call.Args {
		t := sig.Params().At(min(i, last)).Type()
		if sig.Variadic() && i >= last && !call.Ellipsis.IsValid() {
			t = t.Underlying().(*types.Slice).Elem()
		}

		if !isContext(t) {
			continue
		}

		name := o.source(pass, arg)
		if name == "*gin.Context" {
			pass.Reportf(arg.Pos(), "do not pass *gin.Context as context.Context; pass c.Request.Context() instead")
		} else if name != "" && o.available(pass, stack, arg.Pos()) {
			pass.Reportf(arg.Pos(), "%s discards the available request context; forward it or derive a child context instead", name)
		}
	}
}

func (o contextOrigins) available(pass *analysis.Pass, stack []ast.Node, pos token.Pos) bool {
	scope := pass.Pkg.Scope().Innermost(pos)
	for _, node := range stack {
		var params *ast.FieldList
		switch fn := node.(type) {
		case *ast.FuncDecl:
			params = fn.Type.Params
		case *ast.FuncLit:
			params = fn.Type.Params
		default:
			continue
		}

		for _, field := range params.List {
			t := pass.TypesInfo.TypeOf(field.Type)
			if isContext(t) || o.pointer(t, gatewayGinPackage, "Context") || o.pointer(t, "net/http", "Request") {
				for _, name := range field.Names {
					if _, visible := scope.LookupParent(name.Name, pos); visible != nil && visible == pass.TypesInfo.Defs[name] {
						return true
					}
				}
			}
		}
	}

	return false
}

func (contextOrigins) pointer(t types.Type, pkg, name string) bool {
	if _, ok := types.Unalias(t).(*types.Pointer); !ok {
		return false
	}

	obj := namedTypeObject(t)

	return obj != nil && obj.Name() == name && obj.Pkg() != nil && obj.Pkg().Path() == pkg
}
