package linters

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/cfg"
)

func init() {
	register.Plugin("gatewaycomposition", NewGatewayComposition)
}

// GatewayCompositionPlugin keeps business sequencing out of HTTP handlers.
type GatewayCompositionPlugin struct{}

func NewGatewayComposition(_ any) (register.LinterPlugin, error) {
	return &GatewayCompositionPlugin{}, nil
}

func (*GatewayCompositionPlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (p *GatewayCompositionPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "gatewaycomposition",
		Doc:  "reports HTTP handlers that sequence distinct workflows",
		Run:  p.run,
	}}, nil
}

func (*GatewayCompositionPlugin) run(pass *analysis.Pass) (any, error) {
	prefix, path := internalPackage(pass)

	layer, _, _ := strings.Cut(path, "/")
	if layer != "gateways" {
		return nil, nil
	}

	g, handlers := compositionIndex(pass, prefix, layer)
	for _, handler := range handlers {
		g.reportSequence(handler.Pos(), "HTTP handler", g.handler(handler, gatewayFlow{}))
	}

	return nil, nil
}

func compositionIndex(pass *analysis.Pass, prefix, layer string) (*gatewayRoutes, []ast.Expr) {
	g := gatewayRoutes{
		pass: pass, prefix: prefix,
		bodies: make(map[*types.Func]*ast.BlockStmt),
		values: make(map[*types.Var]ast.Expr),
		flows:  make(map[gatewayCall]gatewayFlow),
		local:  make(map[*types.Package]bool),
	}
	var handlers []ast.Expr

	for _, file := range pass.Files {
		if !productionFile(pass, file) {
			continue
		}

		for node := range ast.Preorder(file) {
			switch n := node.(type) {
			case *ast.FuncDecl:
				g.bodies[pass.TypesInfo.Defs[n.Name].(*types.Func)] = n.Body
			case *ast.KeyValueExpr:
				g.record(n.Key, n.Value)
			case *ast.AssignStmt:
				if len(n.Lhs) == len(n.Rhs) {
					for i, lhs := range n.Lhs {
						g.record(lhs, n.Rhs[i])
					}
				}
			case *ast.ValueSpec:
				if len(n.Names) == len(n.Values) {
					for i, name := range n.Names {
						g.record(name, n.Values[i])
					}
				}
			case *ast.CallExpr:
				if layer == "gateways" && g.route(n) {
					handlers = append(handlers, n.Args[len(n.Args)-1])
				}
			}
		}
	}

	return &g, handlers
}

const gatewayGinPackage = "github.com/gin-gonic/gin"

// A helper reached after a workflow must also be checked on paths that
// never return to its caller, including panic and recursive branches.
type gatewayCall struct {
	body *ast.BlockStmt
	in   gatewayFlow
}

// Keep paths with different deferred work separate at a control-flow join.
type gatewayBlock struct {
	block    *cfg.Block
	deferred gatewayFlow
}

type gatewayRoutes struct {
	pass   *analysis.Pass
	prefix string
	bodies map[*types.Func]*ast.BlockStmt
	values map[*types.Var]ast.Expr
	flows  map[gatewayCall]gatewayFlow
	local  map[*types.Package]bool
	outer  *gatewayRoutes
	site   *ast.CallExpr
	args   map[*types.Var]ast.Expr
}

func (g *gatewayRoutes) reportSequence(pos token.Pos, entry string, flow gatewayFlow) {
	if !flow.conflict {
		return
	}

	first, second := flow.first.Name(), flow.second.Name()
	if first == second {
		first = strings.TrimPrefix(flow.first.Pkg().Path(), g.prefix) + "." + first
		second = strings.TrimPrefix(flow.second.Pkg().Path(), g.prefix) + "." + second
	}

	g.pass.Reportf(pos, "%s sequences workflows %s and %s; move the sequence into one workflow", entry, first, second)
}

func (g *gatewayRoutes) route(call *ast.CallExpr) bool {
	fn := calledFunc(g.pass, call.Fun)
	if fn == nil || fn.Signature().Recv() == nil || call.Ellipsis.IsValid() {
		return false
	}

	// The last handler is the endpoint; preceding handlers are middleware.
	if len(call.Args) < fn.Signature().Params().Len() {
		return false
	}

	if isRouteMethod(fn) {
		return fn.Name() != "HandleWith" // its callback contains the registrations
	}

	if fn.Pkg() == nil || fn.Pkg().Path() != gatewayGinPackage {
		return false
	}

	router := namedTypeObject(fn.Signature().Recv().Type())
	if router == nil || (router.Name() != "RouterGroup" && router.Name() != "Engine" && router.Name() != "IRoutes" && router.Name() != "IRouter") {
		return false
	}

	switch fn.Name() {
	case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "Any", "Match", "Handle":
		return true
	}

	return false
}

// Only follow a single initializer. A field's identity, not its spelling,
// connects a handler factory to the registration in another function.
func (g *gatewayRoutes) record(lhs, rhs ast.Expr) {
	v := g.variable(lhs)
	if v == nil {
		return
	}

	if _, ok := v.Type().Underlying().(*types.Signature); !ok {
		return
	}

	if _, exists := g.values[v]; exists {
		rhs = nil
	}

	g.values[v] = rhs
}

func (g *gatewayRoutes) variable(expr ast.Expr) *types.Var {
	var id *ast.Ident
	switch e := ast.Unparen(expr).(type) {
	case *ast.Ident:
		id = e
	case *ast.SelectorExpr:
		id = e.Sel
	default:
		return nil
	}

	v, _ := g.pass.TypesInfo.ObjectOf(id).(*types.Var)
	return v
}

func (g *gatewayRoutes) handler(expr ast.Expr, in gatewayFlow) gatewayFlow {
	scope, body, fn := g.resolve(expr)
	if fn != nil {
		return scope.function(fn, in)
	}

	return scope.analyze(body, in)
}

// Keep the factory bindings of the resolved literal or named callback.
func (g *gatewayRoutes) resolve(expr ast.Expr) (*gatewayRoutes, *ast.BlockStmt, *types.Func) {
	seen := make(map[ast.Expr]bool)
	for expr != nil && !seen[expr] {
		seen[expr] = true
		switch e := ast.Unparen(expr).(type) {
		case *ast.FuncLit:
			return g, e.Body, nil
		case *ast.CallExpr:
			fn := calledFunc(g.pass, e.Fun)
			switch {
			case g.pass.TypesInfo.Types[e.Fun].IsType():
				expr = e.Args[0] // explicit conversion to a handler type
			case g.binder(fn), packageFunctionIs(fn, authzHTTPPackage, "Exempt"):
				expr = e.Args[0]
			case len(e.Args) >= 3 && packageFunctionIs(fn, "github.com/gosoline-project/authz", "Decorate"):
				expr = e.Args[2] // optional decorator settings follow the callback
			default:
				g, expr = g.factory(fn, e)
			}
		default:
			if fn := calledFunc(g.pass, expr); fn != nil {
				return g, nil, fn.Origin()
			}

			v := g.variable(expr)
			expr = g.values[v]

			for scope := g; scope != nil; scope = scope.outer {
				if arg := scope.args[v]; arg != nil {
					g, expr = scope.outer, arg
					break
				}
			}
		}
	}

	return g, nil, nil
}

func (*gatewayRoutes) binder(fn *types.Func) bool {
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != httpServerPackage || fn.Signature().Recv() != nil {
		return false
	}

	switch fn.Name() {
	case "Bind", "BindR", "BindN", "BindNR", "BindSse", "BindSseR", "BindSseN", "BindSseNR":
		return true
	}

	return false
}

// Analyze the returned handler, not just its callback. Each registration
// has its own bindings, even when two endpoints use the same wrapper.
func (g *gatewayRoutes) factory(fn *types.Func, call *ast.CallExpr) (*gatewayRoutes, ast.Expr) {
	if fn == nil || fn.Pkg() != g.pass.Pkg {
		return g, nil
	}

	result := namedTypeObject(g.pass.TypesInfo.TypeOf(call))
	if result == nil || result.Name() != "HandlerFunc" || result.Pkg().Path() != gatewayGinPackage {
		return g, nil
	}

	body := g.bodies[fn.Origin()]
	if body == nil || len(body.List) == 0 {
		return g, nil
	}

	ret, ok := body.List[len(body.List)-1].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return g, nil
	}

	for scope := g; scope != nil; scope = scope.outer {
		if scope.site == call {
			return g, nil
		}
	}

	bound := *g
	bound.outer, bound.site = g, call
	bound.flows = make(map[gatewayCall]gatewayFlow)
	bound.args = make(map[*types.Var]ast.Expr)
	params := fn.Origin().Signature().Params()

	for i := range min(params.Len(), len(call.Args)) {
		param := params.At(i)
		if _, ok := param.Type().Underlying().(*types.Signature); ok {
			bound.args[param] = call.Args[i]
		}
	}

	return &bound, ret.Results[0]
}

func (g *gatewayRoutes) analyze(body *ast.BlockStmt, in gatewayFlow) gatewayFlow {
	if body == nil {
		return in
	}

	key := gatewayCall{body, in}
	if flow, known := g.flows[key]; known {
		return flow
	}

	result := gatewayFlow{stopped: true}
	g.flows[key] = result // stop recursion only when the incoming state repeats
	graph := cfg.New(body, func(call *ast.CallExpr) bool {
		id, ok := ast.Unparen(call.Fun).(*ast.Ident)
		return !ok || g.pass.TypesInfo.Uses[id] != types.Universe.Lookup("panic")
	})
	seen := make(map[gatewayBlock]gatewayFlow)
	var visit func(*cfg.Block, gatewayFlow, gatewayFlow)
	visit = func(block *cfg.Block, flow, deferred gatewayFlow) {
		state := gatewayBlock{block, deferred}
		prev, visited := seen[state]
		flow.gatewayTrace = prev.gatewayTrace.join(flow.gatewayTrace)

		if result.conflict || visited && prev == flow {
			return
		}

		seen[state] = flow

		for _, node := range block.Nodes {
			// Go and defer evaluate receivers and arguments immediately.
			// Only defer schedules the outer call on this function's exit.
			var delayed *ast.CallExpr
			switch stmt := node.(type) {
			case *ast.GoStmt:
				delayed = stmt.Call
			case *ast.DeferStmt:
				delayed = stmt.Call
			}

			// Evaluate arguments before entering the called helper.
			var visitExpr func(ast.Node) bool
			visitExpr = func(n ast.Node) bool {
				if flow.conflict || flow.stopped {
					return false
				}

				switch e := n.(type) {
				case *ast.FuncLit:
					return false
				case *ast.CallExpr:
					ast.Inspect(e.Fun, visitExpr)
					for _, arg := range e.Args {
						ast.Inspect(arg, visitExpr)
					}

					if e != delayed && !flow.conflict && !flow.stopped {
						flow = g.handler(e.Fun, flow)
						// Panicking paths unwind now. Only normal returns reach
						// subsequent statements and newly registered defers.
						if flow.panics && !flow.conflict {
							exit := flow.panicked.then(deferred.exits())
							if exit.conflict {
								flow = gatewayFlow{gatewayTrace: exit}
							} else {
								result.panics = true
								flow.panics = false
								result.panicked = result.panicked.join(exit)
								flow.panicked = gatewayTrace{}
							}
						}
					}

					return false
				}

				return true
			}
			ast.Inspect(node, visitExpr)

			if flow.conflict {
				result = flow
				return
			}

			if flow.stopped {
				return
			}

			if stmt, ok := node.(*ast.DeferStmt); ok {
				// Prepend in LIFO order without growing a stack around loops.
				deferred = g.handler(stmt.Call.Fun, gatewayFlow{}).then(deferred)
			}
		}

		if len(block.Succs) == 0 {
			flow = flow.then(deferred)
			if flow.conflict {
				result = flow
			} else if block.Return() == nil {
				result.panics = true
				result.panicked = result.panicked.join(flow.exits())
			} else {
				result.gatewayTrace = result.gatewayTrace.join(flow.gatewayTrace)
				result.panics = result.panics || flow.panics
				result.panicked = result.panicked.join(flow.panicked)
				result.stopped = result.stopped && flow.stopped
			}

			return
		}

		for _, next := range block.Succs {
			visit(next, flow, deferred)
		}
	}

	visit(graph.Blocks[0], in, gatewayFlow{})
	g.flows[key] = result

	return result
}

func (g *gatewayRoutes) function(fn *types.Func, in gatewayFlow) gatewayFlow {
	if fn.Pkg() == g.pass.Pkg {
		return g.analyze(g.bodies[fn], in)
	}

	if fn.Name() != "Execute" || fn.Signature().Recv() == nil {
		return in
	}

	obj := namedTypeObject(fn.Signature().Recv().Type())
	if obj == nil || !obj.Exported() {
		return in
	}

	target, local := strings.CutPrefix(obj.Pkg().Path(), g.prefix)
	layer, _, _ := strings.Cut(target, "/")

	if _, ok := obj.Type().Underlying().(*types.Struct); !ok || !local || layer != "workflows" {
		return in
	}

	if _, known := g.local[obj.Pkg()]; !known {
		g.local[obj.Pkg()] = inModule(g.pass.Module, target)
	}

	if !g.local[obj.Pkg()] {
		return in
	}

	in.gatewayTrace = in.gatewayTrace.then(gatewayTrace{first: obj})

	return in
}

// Keep panic exits separate: they run outer defers but cannot reach the
// caller's next statement.
type gatewayFlow struct {
	gatewayTrace
	panicked gatewayTrace
	panics   bool
	stopped  bool
}

func (f gatewayFlow) exits() gatewayTrace {
	return f.gatewayTrace.join(f.panicked)
}

// Deferred calls run after both normal returns and panics.
func (f gatewayFlow) then(next gatewayFlow) gatewayFlow {
	if f.conflict {
		return f
	}

	if next.conflict {
		return next
	}

	var panicked gatewayTrace
	if f.panics {
		panicked = f.panicked.then(next.exits())
	}

	if !f.stopped && next.panics {
		panicked = panicked.join(f.gatewayTrace.then(next.panicked))
	}

	if panicked.conflict {
		return gatewayFlow{gatewayTrace: panicked}
	}

	result := gatewayFlow{panicked: panicked, panics: f.panics || !f.stopped && next.panics, stopped: f.stopped || next.stopped}
	if !result.stopped {
		result.gatewayTrace = f.gatewayTrace.then(next.gatewayTrace)
	}

	return result
}

// Two alternatives suffice: any subsequent workflow differs from at least
// one of them. Joining branches alone is not evidence of a sequence.
type gatewayTrace struct {
	first, second *types.TypeName
	conflict      bool
}

func (f gatewayTrace) then(next gatewayTrace) gatewayTrace {
	if f.first == nil {
		return next
	}

	if next.first == nil {
		return f
	}

	switch {
	case f.first != next.first:
		return gatewayTrace{first: f.first, second: next.first, conflict: true}
	case f.second != nil:
		return gatewayTrace{first: f.second, second: next.first, conflict: true}
	case next.second != nil:
		return gatewayTrace{first: f.first, second: next.second, conflict: true}
	}

	return f
}

func (f gatewayTrace) join(other gatewayTrace) gatewayTrace {
	if f.first == nil || other.conflict {
		return other
	}

	if f.second == nil {
		f.second = other.first
		if f.first == other.first {
			f.second = other.second
		}
	}

	return f
}
