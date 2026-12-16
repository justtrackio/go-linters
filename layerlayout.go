package linters

import (
	"go/ast"
	"go/token"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("layerlayout", NewLayerLayout)
}

// LayerLayoutPlugin opts a module into the standard internal package layout.
type LayerLayoutPlugin struct{}

func NewLayerLayout(_ any) (register.LinterPlugin, error) {
	return &LayerLayoutPlugin{}, nil
}

func (*LayerLayoutPlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (p *LayerLayoutPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "layerlayout",
		Doc:  "reports internal packages outside the standard layer layout",
		Run:  p.run,
	}}, nil
}

func (p *LayerLayoutPlugin) run(pass *analysis.Pass) (any, error) {
	prefix, path := internalPackage(pass)
	if prefix == "" {
		return nil, nil
	}

	for _, file := range pass.Files {
		if !inTestFile(pass, file) && !ast.IsGenerated(file) {
			p.checkLayout(pass, file.Package, path)
			break
		}
	}

	return nil, nil
}

func (*LayerLayoutPlugin) checkLayout(pass *analysis.Pass, pos token.Pos, path string) {
	layer, rest, _ := strings.Cut(path, "/")
	if _, ok := layerImports[layer]; !ok {
		pass.Reportf(pos, "%s has no recognized layer; place entry points in gateways, consumers or subscribers, operations in workflows, reusable logic in services, storage in repositories, integrations in clients and values in model", strings.TrimSuffix("internal/"+path, "/"))

		return
	}

	if layer == "repositories" {
		name, _, _ := strings.Cut(rest, "/")
		switch name {
		case "mysql", "postgres", "postgresql", "sqlite", "mongodb", "dynamodb", "redis", "clickhouse":
			pass.Reportf(pos, "internal/%s groups repositories by storage engine; name the package for its capability and put %s.go beside repository.go", path, name)

			return
		}
	}

	for part := range strings.SplitSeq(rest, "/") {
		if _, ok := layerImports[part]; ok {
			pass.Reportf(pos, "internal/%s nests the %s layer inside %s; move that capability directly under internal/%s", path, part, layer, part)

			return
		}
	}
}
