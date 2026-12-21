package linters

import (
	"go/ast"
	"go/types"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("consumercomposition", NewConsumerComposition)
}

// ConsumerCompositionPlugin keeps business sequencing out of message callbacks.
type ConsumerCompositionPlugin struct{}

func NewConsumerComposition(_ any) (register.LinterPlugin, error) {
	return &ConsumerCompositionPlugin{}, nil
}

func (*ConsumerCompositionPlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (p *ConsumerCompositionPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "consumercomposition",
		Doc:  "reports consumer and subscriber callbacks that sequence distinct workflows",
		Run:  p.run,
	}}, nil
}

func (p *ConsumerCompositionPlugin) run(pass *analysis.Pass) (any, error) {
	prefix, path := internalPackage(pass)

	layer, _, _ := strings.Cut(path, "/")
	if layer != "consumers" && layer != "subscribers" {
		return nil, nil
	}

	g, _ := compositionIndex(pass, prefix, layer)
	for fn, body := range g.bodies {
		if !messageCallback(fn, layer) || body == nil {
			continue
		}

		flow := g.analyze(body, gatewayFlow{})
		if flow.conflict && !p.delegatesCallback(g, body, layer) {
			g.reportSequence(fn.Pos(), fn.Name(), flow)
		}
	}

	return nil, nil
}

// For a pure forwarding callback, report the sequence on its callee only.
// Never change the callee's control flow to suppress a duplicate diagnostic.
func (*ConsumerCompositionPlugin) delegatesCallback(g *gatewayRoutes, body *ast.BlockStmt, layer string) bool {
	if len(body.List) != 1 {
		return false
	}

	ret, ok := body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return false
	}

	call, _ := ast.Unparen(ret.Results[0]).(*ast.CallExpr)
	if call == nil {
		return false
	}

	for node := range ast.Preorder(call) {
		if nested, ok := node.(*ast.CallExpr); ok && nested != call {
			return false
		}
	}

	_, _, fn := g.resolve(call.Fun)
	return g.bodies[fn] != nil && messageCallback(fn, layer) && g.analyze(g.bodies[fn], gatewayFlow{}).conflict
}

func messageCallback(fn *types.Func, layer string) bool {
	switch fn.Name() {
	case "Consume", "Handle":
		if layer != "consumers" && layer != "subscribers" {
			return false
		}
	case "Transform", "Persist":
		if layer != "subscribers" {
			return false
		}
	default:
		return false
	}

	sig := fn.Signature()
	return sig.Recv() != nil && sig.Params().Len() >= 2 && contextFirst(sig)
}
