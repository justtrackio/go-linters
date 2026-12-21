package linters

import (
	"go/ast"
	"go/build/constraint"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("layertestisolation", NewLayerTestIsolation)
}

var (
	forbiddenEntryPointMocks = []string{"services", "repositories", "clients"}
	forbiddenTestMocks       = map[string][]string{
		"gateways":    forbiddenEntryPointMocks,
		"consumers":   forbiddenEntryPointMocks,
		"subscribers": forbiddenEntryPointMocks,
		"workflows":   {"repositories", "clients"},
		"services":    {"gateways", "workflows"},
	}
)

// LayerTestIsolationPlugin keeps unit tests from mocking across layer boundaries.
type LayerTestIsolationPlugin struct{}

func NewLayerTestIsolation(_ any) (register.LinterPlugin, error) {
	return &LayerTestIsolationPlugin{}, nil
}

func (*LayerTestIsolationPlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (p *LayerTestIsolationPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "layertestisolation",
		Doc:  "reports unit tests importing mocks across layer boundaries",
		Run:  p.run,
	}}, nil
}

func (p *LayerTestIsolationPlugin) run(pass *analysis.Pass) (any, error) {
	prefix, path := internalPackage(pass)

	// External tests at the layer root have a synthetic path such as gateways_test.
	if strings.HasSuffix(pass.Pkg.Name(), "_test") {
		path = strings.TrimSuffix(path, "_test")
	}

	from, _, _ := strings.Cut(path, "/")

	forbidden := forbiddenTestMocks[from]
	if forbidden == nil {
		return nil, nil
	}

	for _, file := range pass.Files {
		if !inTestFile(pass, file) || ast.IsGenerated(file) || p.integrationTest(pass, file) {
			continue
		}

		for _, spec := range file.Imports {
			name, _ := strconv.Unquote(spec.Path.Value)

			target, local := strings.CutPrefix(name, prefix)
			if !local || !strings.HasSuffix(target, "/mocks") {
				continue
			}

			to, _, _ := strings.Cut(target, "/")
			if slices.Contains(forbidden, to) && inModule(pass.Module, target) {
				pass.Reportf(spec.Path.Pos(), "%s unit tests must not import %s mocks (internal/%s); mock direct dependencies instead", from, to, target)
			}
		}
	}

	return nil, nil
}

func (p *LayerTestIsolationPlugin) integrationTest(pass *analysis.Pass, file *ast.File) bool {
	name := filepath.Base(pass.Fset.PositionFor(file.Pos(), false).Filename)
	if name == "integration_test.go" || strings.HasSuffix(name, "_integration_test.go") {
		return true
	}

	legacy := false
	for _, group := range file.Comments {
		if group.Pos() >= file.Package {
			break
		}

		for _, comment := range group.List {
			if expr, err := constraint.Parse(comment.Text); err == nil {
				if constraint.IsGoBuild(comment.Text) {
					return p.requiresIntegration(expr, false)
				}

				// Multiple legacy +build lines are ANDed.
				legacy = legacy || group != file.Doc && p.requiresIntegration(expr, false)
			}
		}
	}

	return legacy
}

// An optional or negated integration tag must not exempt a unit test.
func (p *LayerTestIsolationPlugin) requiresIntegration(expr constraint.Expr, negated bool) bool {
	switch x := expr.(type) {
	case *constraint.TagExpr:
		return !negated && x.Tag == "integration"
	case *constraint.NotExpr:
		return p.requiresIntegration(x.X, !negated)
	case *constraint.AndExpr:
		if negated {
			return p.requiresIntegration(x.X, true) && p.requiresIntegration(x.Y, true)
		}

		return p.requiresIntegration(x.X, false) || p.requiresIntegration(x.Y, false)
	case *constraint.OrExpr:
		if negated {
			return p.requiresIntegration(x.X, true) || p.requiresIntegration(x.Y, true)
		}

		return p.requiresIntegration(x.X, false) && p.requiresIntegration(x.Y, false)
	}

	return false
}
