package linters

import (
	"bytes"
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

const (
	authzHTTPPackage  = "github.com/gosoline-project/authz/httpserver"
	httpServerPackage = "github.com/gosoline-project/httpserver"
)

func init() {
	register.Plugin("httpauthz", NewHTTPAuthz)
}

// HTTPAuthzPlugin enforces explicit authorization at HTTP route registrations.
type HTTPAuthzPlugin struct{}

func NewHTTPAuthz(_ any) (register.LinterPlugin, error) {
	return &HTTPAuthzPlugin{}, nil
}

func (*HTTPAuthzPlugin) GetLoadMode() string { return register.LoadModeTypesInfo }

func (*HTTPAuthzPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{HTTPAuthzAnalyzer()}, nil
}

// HTTPAuthzAnalyzer returns the analyzer shared by the plugin and standalone command.
func HTTPAuthzAnalyzer() *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "httpauthz",
		Doc:  "requires explicit authorization on HTTP route registrations",
		Run:  runHTTPAuthz,
	}
}

func runHTTPAuthz(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if inTestFile(pass, file) {
			continue
		}

		var source []byte
		var readErr error

		ast.PreorderStack(file, nil, func(node ast.Node, stack []ast.Node) bool {
			switch n := node.(type) {
			case *ast.CallExpr:
				fn := calledFunc(pass, n.Fun)
				checkHTTPAuthzCall(pass, n, fn)

				if packageFunctionIs(fn, authzHTTPPackage, "Exempt") {
					if source == nil && readErr == nil {
						source, readErr = pass.ReadFile(pass.Fset.File(file.Pos()).Name())
					}

					if readErr == nil && !exemptionHasReason(pass, file, source, n, stack) {
						pass.Reportf(n.Pos(), "add // authz:exempt <reason> immediately above the route statement or exemption call")
					}
				}
			case *ast.SelectorExpr:
				selection := pass.TypesInfo.Selections[n]
				if selection == nil || (selection.Kind() != types.MethodExpr && isDirectHTTPCall(n, stack)) {
					break
				}

				fn, _ := selection.Obj().(*types.Func)
				if isRouteMethod(fn) {
					pass.Reportf(n.Pos(), "opaque HTTP registration method values and expressions are not supported")
				}
			case *ast.Ident:
				fn, _ := pass.TypesInfo.Uses[n].(*types.Func)
				if packageFunctionIs(fn, authzHTTPPackage, "Exempt") {
					var expr ast.Expr = n
					if len(stack) > 0 {
						if sel, ok := stack[len(stack)-1].(*ast.SelectorExpr); ok && sel.Sel == n {
							expr = sel
							stack = stack[:len(stack)-1]
						}
					}

					if !isDirectHTTPCall(expr, stack) {
						pass.Reportf(n.Pos(), "call authzhttp.Exempt directly and add // authz:exempt <reason>")
					}
				}
			}

			return true
		})

		if readErr != nil {
			return nil, readErr
		}
	}

	return nil, nil
}

func isDirectHTTPCall(expr ast.Expr, stack []ast.Node) bool {
	for i := len(stack) - 1; i >= 0; i-- {
		switch n := stack[i].(type) {
		case *ast.CallExpr:
			return uninstantiate(n.Fun) == expr
		case *ast.ParenExpr, *ast.IndexExpr, *ast.IndexListExpr:
			continue
		default:
			return false
		}
	}

	return false
}

func uninstantiate(expr ast.Expr) ast.Expr {
	for {
		switch e := expr.(type) {
		case *ast.ParenExpr:
			expr = e.X
		case *ast.IndexExpr:
			expr = e.X
		case *ast.IndexListExpr:
			expr = e.X
		default:
			return expr
		}
	}
}

func calledFunc(pass *analysis.Pass, expr ast.Expr) *types.Func {
	switch e := uninstantiate(expr).(type) {
	case *ast.Ident:
		fn, _ := pass.TypesInfo.Uses[e].(*types.Func)
		return fn
	case *ast.SelectorExpr:
		fn, _ := pass.TypesInfo.Uses[e.Sel].(*types.Func)
		return fn
	}

	return nil
}

func packageFunctionIs(fn *types.Func, pkg, name string) bool {
	return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == pkg && fn.Name() == name && fn.Signature().Recv() == nil
}

func isRouteMethod(fn *types.Func) bool {
	if fn == nil || fn.Signature().Recv() == nil || !isHTTPRouter(fn.Signature().Recv().Type()) {
		return false
	}

	switch fn.Name() {
	case "Handle", "HandleWith", "GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS":
		return true
	}

	return false
}

func isHTTPRouter(t types.Type) bool {
	t = types.Unalias(t)
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}

	named, ok := t.(*types.Named)

	return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == httpServerPackage && named.Obj().Name() == "Router"
}

func checkHTTPAuthzCall(pass *analysis.Pass, call *ast.CallExpr, fn *types.Func) {
	if passesRouterToOpaqueCall(pass, call, fn) {
		pass.Reportf(call.Pos(), "passing httpserver.Router to an external or unresolved registration helper is unsupported")
		return
	}

	if !isRouteMethod(fn) {
		return
	}

	if sel, ok := uninstantiate(call.Fun).(*ast.SelectorExpr); ok {
		if selection := pass.TypesInfo.Selections[sel]; selection != nil && selection.Kind() == types.MethodExpr {
			return
		}
	}

	if fn.Name() == "HandleWith" {
		checkHTTPAuthzWith(pass, call)
		return
	}

	if !approvedHTTPHandler(pass, routeHandler(fn, call)) {
		pass.Reportf(call.Pos(), "route must have exactly one direct httpserver.Bind(authz.Decorate(...), ...) or authzhttp.Exempt(...) handler")
	}
}

func routeHandler(fn *types.Func, call *ast.CallExpr) ast.Expr {
	start := 1
	if fn.Name() == "Handle" {
		start = 2
	}

	if call.Ellipsis.IsValid() || len(call.Args) != start+1 {
		return nil
	}

	return ast.Unparen(call.Args[start])
}

func passesRouterToOpaqueCall(pass *analysis.Pass, call *ast.CallExpr, fn *types.Func) bool {
	if fn != nil && (fn.Pkg() == nil || fn.Pkg() == pass.Pkg || fn.Pkg().Path() == httpServerPackage) {
		return false
	}

	for _, arg := range call.Args {
		if isHTTPRouter(pass.TypesInfo.TypeOf(arg)) {
			return true
		}
	}

	return false
}

func checkHTTPAuthzWith(pass *analysis.Pass, call *ast.CallExpr) {
	if len(call.Args) == 1 {
		if with, ok := ast.Unparen(call.Args[0]).(*ast.CallExpr); ok && packageFunctionIs(calledFunc(pass, with.Fun), httpServerPackage, "With") && len(with.Args) == 2 {
			if _, ok := ast.Unparen(with.Args[1]).(*ast.FuncLit); ok {
				return
			}
		}
	}

	pass.Reportf(call.Pos(), "HandleWith requires direct httpserver.With with an inline registration callback")
}

func approvedHTTPHandler(pass *analysis.Pass, expr ast.Expr) bool {
	if call, ok := expr.(*ast.CallExpr); ok {
		fn := calledFunc(pass, call.Fun)
		if packageFunctionIs(fn, authzHTTPPackage, "Exempt") {
			return true
		}

		if packageFunctionIs(fn, httpServerPackage, "Bind") && len(call.Args) > 0 {
			if decorated, ok := ast.Unparen(call.Args[0]).(*ast.CallExpr); ok {
				return packageFunctionIs(calledFunc(pass, decorated.Fun), "github.com/gosoline-project/authz", "Decorate")
			}
		}
	}

	return false
}

func exemptionHasReason(pass *analysis.Pass, file *ast.File, source []byte, exemption *ast.CallExpr, stack []ast.Node) bool {
	if hasExemptionComment(pass, file, source, exemption.Pos()) {
		return true
	}

	for i := len(stack) - 1; i >= 0; i-- {
		if route, ok := stack[i].(*ast.CallExpr); ok {
			fn := calledFunc(pass, route.Fun)
			if !isRouteMethod(fn) || fn.Name() == "HandleWith" || routeHandler(fn, route) != exemption {
				return false
			}

			for j := i - 1; j >= 0; j-- {
				switch stmt := stack[j].(type) {
				case *ast.ParenExpr:
					continue
				case *ast.ExprStmt:
					return ast.Unparen(stmt.X) == route && hasExemptionComment(pass, file, source, stmt.Pos())
				case *ast.DeferStmt:
					return stmt.Call == route && hasExemptionComment(pass, file, source, stmt.Pos())
				case *ast.GoStmt:
					return stmt.Call == route && hasExemptionComment(pass, file, source, stmt.Pos())
				default:
					return false
				}
			}

			return false
		}
	}

	return false
}

func hasExemptionComment(pass *analysis.Pass, file *ast.File, source []byte, target token.Pos) bool {
	tf := pass.Fset.File(target)
	position := pass.Fset.PositionFor(target, false)
	offset := tf.Offset(target)
	lineStart := tf.Offset(tf.LineStart(position.Line))

	if len(bytes.TrimSpace(source[lineStart:offset])) != 0 {
		return false
	}

	for _, group := range file.Comments {
		for _, comment := range group.List {
			if pass.Fset.PositionFor(comment.Pos(), false).Line != position.Line-1 || !strings.HasPrefix(comment.Text, "// authz:exempt ") {
				continue
			}

			commentOffset := tf.Offset(comment.Pos())
			commentStart := tf.Offset(tf.LineStart(position.Line - 1))

			if len(bytes.TrimSpace(source[commentStart:commentOffset])) == 0 && strings.TrimSpace(strings.TrimPrefix(comment.Text, "// authz:exempt ")) != "" {
				return true
			}
		}
	}

	return false
}
