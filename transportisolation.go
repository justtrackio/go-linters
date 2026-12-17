package linters

import (
	"go/ast"
	"go/types"
	"strconv"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("transportisolation", NewTransportIsolation)
}

// TransportIsolationPlugin keeps inbound HTTP handling out of business and data layers.
type TransportIsolationPlugin struct{}

func NewTransportIsolation(_ any) (register.LinterPlugin, error) {
	return &TransportIsolationPlugin{}, nil
}

func (*TransportIsolationPlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (p *TransportIsolationPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "transportisolation",
		Doc:  "reports inbound HTTP dependencies in workflows, services, repositories and model",
		Run:  p.run,
	}}, nil
}

func (p *TransportIsolationPlugin) run(pass *analysis.Pass) (any, error) {
	_, path := internalPackage(pass)
	layer, _, _ := strings.Cut(path, "/")

	switch layer {
	case "workflows", "services", "repositories", "model":
	default:
		return nil, nil
	}

	for _, file := range pass.Files {
		if !productionFile(pass, file) {
			continue
		}

		usesHTTP := false
		for _, spec := range file.Imports {
			name, _ := strconv.Unquote(spec.Path.Value)
			switch name {
			case "github.com/gin-gonic/gin", httpServerPackage:
				pass.Reportf(spec.Path.Pos(), "%s must not import %s; move HTTP handling to a gateway", layer, name)
			case "net/http":
				usesHTTP = true
			}
		}

		if usesHTTP {
			p.checkHTTPTypes(pass, file, layer)
		}
	}

	return nil, nil
}

func (*TransportIsolationPlugin) checkHTTPTypes(pass *analysis.Pass, file *ast.File, layer string) {
	for node := range ast.Preorder(file) {
		var id *ast.Ident
		var ok bool

		if id, ok = node.(*ast.Ident); !ok {
			continue
		}

		switch id.Name {
		case "Request", "ResponseWriter", "Handler", "HandlerFunc":
			obj, ok := pass.TypesInfo.Uses[id].(*types.TypeName)
			if ok && obj.Pkg() != nil && obj.Pkg().Path() == "net/http" {
				pass.Reportf(id.Pos(), "%s must not use http.%s; handle HTTP in a gateway and pass model values instead", layer, id.Name)
			}
		}
	}
}
