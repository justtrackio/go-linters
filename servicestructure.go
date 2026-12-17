package linters

import (
	"go/types"
	"path/filepath"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("servicestructure", NewServiceStructure)
}

// ServiceStructurePlugin checks the primary type of each service package.
type ServiceStructurePlugin struct{}

func NewServiceStructure(_ any) (register.LinterPlugin, error) {
	return &ServiceStructurePlugin{}, nil
}

func (*ServiceStructurePlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (p *ServiceStructurePlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "servicestructure",
		Doc:  "requires service packages with exported structs to define Service in service.go",
		Run:  p.run,
	}}, nil
}

func (*ServiceStructurePlugin) run(pass *analysis.Pass) (any, error) {
	service, first := serviceDeclaration(pass)
	if service != nil {
		if filepath.Base(pass.Fset.File(service.Pos()).Name()) != "service.go" {
			pass.Reportf(service.Pos(), "move the Service struct to service.go")
		}
	} else if first != nil {
		pass.Reportf(first.Pos(), "service packages with exported structs must define a Service struct in service.go")
	}

	return nil, nil
}

// Use the same definition for layout and for identifying service constructors.
func serviceDeclaration(pass *analysis.Pass) (service, first *types.TypeName) {
	_, path := internalPackage(pass)
	if !strings.HasPrefix(path, "services/") {
		return nil, nil
	}

	for obj := range exportedStructs(pass) {
		if obj.Name() == "Service" {
			return obj, first
		}

		if first == nil {
			first = obj
		}
	}

	return nil, first
}
