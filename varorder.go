package linters

import (
	"go/ast"
	"go/token"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("varorder", NewVarOrder)
}

// VarOrderPlugin puts ok and err first in consecutive local var declarations.
type VarOrderPlugin struct{}

func NewVarOrder(_ any) (register.LinterPlugin, error) {
	return &VarOrderPlugin{}, nil
}

func (p *VarOrderPlugin) GetLoadMode() string {
	return register.LoadModeSyntax
}

func (p *VarOrderPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "varorder",
		Doc:  "requires ok first and err next in consecutive local var declarations",
		Run:  runVarOrder,
	}}, nil
}

func runVarOrder(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if ast.IsGenerated(file) {
			continue
		}

		ast.Inspect(file, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.BlockStmt:
				reportVarOrder(pass, node.List)
			case *ast.CaseClause:
				reportVarOrder(pass, node.Body)
			case *ast.CommClause:
				reportVarOrder(pass, node.Body)
			}

			return true
		})
	}

	return nil, nil
}

func reportVarOrder(pass *analysis.Pass, statements []ast.Stmt) {
	var ok bool
	var decl *ast.DeclStmt
	var group *ast.GenDecl

	priority := 0
	for _, statement := range statements {
		if decl, ok = statement.(*ast.DeclStmt); !ok {
			priority = 0

			continue
		}

		if group, ok = decl.Decl.(*ast.GenDecl); !ok || group.Tok != token.VAR {
			priority = 0

			continue
		}

		for _, spec := range group.Specs {
			for _, name := range spec.(*ast.ValueSpec).Names {
				current := varPriority(name.Name)
				if current < priority {
					pass.Reportf(name.Pos(), "var declarations must put ok first, then err, then other variables")
				}

				priority = max(priority, current)
			}
		}
	}
}
