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
	var err error
	var source styleSource

	for _, file := range pass.Files {
		if ast.IsGenerated(file) {
			continue
		}

		if source, err = newStyleSource(pass, file); err != nil {
			return nil, err
		}

		for node := range ast.Preorder(file) {
			if fn, ok := node.(*ast.FuncType); ok && fn.Params != nil {
				checkGroupedParameters(pass, source, fn.Params)
			}
		}
	}

	return nil, nil
}

func checkGroupedParameters(pass *analysis.Pass, source styleSource, params *ast.FieldList) {
	for _, field := range params.List {
		if len(field.Names) > 1 {
			reportStyleFix(pass, field.Pos(), "grouped parameters: declare a separate type for each parameter", ungroupParameterEdits(source, field))
		}
	}
}

func ungroupParameterEdits(source styleSource, field *ast.Field) []analysis.TextEdit {
	if source.hasComment(field.Type.Pos(), field.Type.End()) {
		return nil
	}

	parameterType := []byte(" " + string(source.text(field.Type.Pos(), field.Type.End())))
	edits := make([]analysis.TextEdit, 0, len(field.Names)-1)

	for _, name := range field.Names[:len(field.Names)-1] {
		edits = append(edits, analysis.TextEdit{Pos: name.End(), End: name.End(), NewText: parameterType})
	}

	return edits
}
