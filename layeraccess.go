package linters

import (
	"go/token"
	"go/types"
	"slices"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("layeraccess", NewLayerAccess)
}

// LayerAccessPlugin checks method access even when the caller never imports the receiver's package.
type LayerAccessPlugin struct{}

func NewLayerAccess(_ any) (register.LinterPlugin, error) {
	return &LayerAccessPlugin{}, nil
}

func (*LayerAccessPlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (p *LayerAccessPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "layeraccess",
		Doc:  "reports method access across forbidden layer boundaries",
		Run:  p.run,
	}}, nil
}

func (*LayerAccessPlugin) run(pass *analysis.Pass) (any, error) {
	from := layerOfPackage(pass, pass.Pkg)
	if from == "" {
		return nil, nil
	}

	// Cache module checks per package, not per selector.
	layers := make(map[*types.Package]string)
	forbidden := func(pkg *types.Package) string {
		if pkg == nil || pkg == pass.Pkg {
			return ""
		}

		to, known := layers[pkg]
		if !known {
			to = layerOfPackage(pass, pkg)
			if slices.Contains(layerImports[from], to) {
				to = ""
			}

			layers[pkg] = to
		}

		return to
	}

	excluded := make(map[*token.File]bool)
	for _, file := range pass.Files {
		if !productionFile(pass, file) {
			excluded[pass.Fset.File(file.Pos())] = true
		}
	}

	for expr, sel := range pass.TypesInfo.Selections {
		if sel.Kind() == types.FieldVal || excluded[pass.Fset.File(expr.Pos())] {
			continue
		}

		// A service may promote a repository method, or a repository may
		// embed an interface whose methods were declared outside the module.
		to := forbidden(sel.Obj().Pkg())
		if recv := namedTypeObject(sel.Recv()); to == "" && recv != nil {
			to = forbidden(recv.Pkg())
		}

		if to != "" {
			pass.Reportf(expr.Sel.Pos(), "%s must not access %s method %s on %s; %s", from, to, expr.Sel.Name, types.TypeString(sel.Recv(), (*types.Package).Name), layerAdvice(from))
		}
	}

	return nil, nil
}
