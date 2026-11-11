package linters

import (
	"go/ast"
	"go/token"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("multilinestringarg", NewMultilineStringArg)
}

// MultilineStringArgPlugin requires named multiline strings in call arguments.
type MultilineStringArgPlugin struct{}

func NewMultilineStringArg(_ any) (register.LinterPlugin, error) {
	return &MultilineStringArgPlugin{}, nil
}

func (*MultilineStringArgPlugin) GetLoadMode() string {
	return register.LoadModeSyntax
}

func (*MultilineStringArgPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "multilinestringarg",
		Doc:  "reports multiline string literals in call arguments",
		Run:  runMultilineStringArg,
	}}, nil
}

func runMultilineStringArg(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if ast.IsGenerated(file) {
			continue
		}

		ast.Inspect(file, func(node ast.Node) bool {
			var ok bool
			var call *ast.CallExpr

			if call, ok = node.(*ast.CallExpr); !ok {
				return true
			}

			for _, argument := range call.Args {
				checkMultilineStringArgument(pass, argument)
			}

			return true
		})
	}

	return nil, nil
}

func checkMultilineStringArgument(pass *analysis.Pass, argument ast.Expr) {
	ast.Inspect(argument, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.CallExpr, *ast.FuncLit:
			// Nested calls are checked separately; closure bodies have their own scope.
			return false
		case *ast.BasicLit:
			if node.Kind == token.STRING && strings.Contains(node.Value, "\n") {
				pass.Reportf(node.Pos(), "multiline string in call argument: declare a variable or constant before the call")
			}
		}

		return true
	})
}
