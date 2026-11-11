package linters

import (
	"go/ast"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("nogroupedparams", NewNoGroupedParams)
}

// NoGroupedParamsPlugin requires a separate type for each input parameter.
type NoGroupedParamsPlugin struct{}

func NewNoGroupedParams(_ any) (register.LinterPlugin, error) {
	return &NoGroupedParamsPlugin{}, nil
}

func (p *NoGroupedParamsPlugin) GetLoadMode() string {
	return register.LoadModeSyntax
}

func (p *NoGroupedParamsPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "nogroupedparams",
		Doc:  "requires a separate type for each input parameter",
		Run:  runNoGroupedParams,
	}}, nil
}

func runNoGroupedParams(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if ast.IsGenerated(file) {
			continue
		}

		ast.Inspect(file, func(node ast.Node) bool {
			if fn, ok := node.(*ast.FuncType); ok && fn.Params != nil {
				for _, field := range fn.Params.List {
					if len(field.Names) > 1 {
						pass.Reportf(field.Pos(), "grouped parameters: declare a separate type for each parameter")
					}
				}
			}

			return true
		})
	}

	return nil, nil
}
