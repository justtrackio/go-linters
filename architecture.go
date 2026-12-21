package linters

import (
	"go/ast"
	"go/token"
	"go/types"
	"iter"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("multi-tier-architecture", NewMultiTierArchitecture)
}

// MultiTierArchitecturePlugin opts a module into the layered architecture.
type MultiTierArchitecturePlugin struct{}

func NewMultiTierArchitecture(_ any) (register.LinterPlugin, error) {
	return &MultiTierArchitecturePlugin{}, nil
}

func (*MultiTierArchitecturePlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (*MultiTierArchitecturePlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return buildAnalyzerGroup(
		NewLayerLayout,
		NewLayerImports,
		NewLayerAccess,
		NewGatewayComposition,
		NewConsumerComposition,
		NewWorkflowStructure,
		NewWorkflowComposition,
		NewWorkflowState,
		NewServiceStructure,
		NewRepositoryStructure,
		NewDependencyResolution,
		NewDependencyEncapsulation,
		NewDependencyBundle,
		NewDependencyNaming,
		NewRequestContext,
		NewTransportIsolation,
		NewStorageIsolation,
		NewLayerTestIsolation,
	)
}

func productionFile(pass *analysis.Pass, file *ast.File) bool {
	return !inTestFile(pass, file) && !ast.IsGenerated(file)
}

func namedTypeObject(t types.Type) *types.TypeName {
	if named := funcMethodReceiver(t); named != nil {
		return named.Obj()
	}

	return nil
}

func exportedStructs(pass *analysis.Pass) iter.Seq2[*types.TypeName, *ast.TypeSpec] {
	return func(yield func(*types.TypeName, *ast.TypeSpec) bool) {
		for _, file := range pass.Files {
			if !productionFile(pass, file) {
				continue
			}

			for _, decl := range file.Decls {
				group, ok := decl.(*ast.GenDecl)
				if !ok || group.Tok != token.TYPE {
					continue
				}

				for _, item := range group.Specs {
					spec := item.(*ast.TypeSpec)
					if !spec.Name.IsExported() || spec.Assign.IsValid() {
						continue
					}

					obj := pass.TypesInfo.Defs[spec.Name].(*types.TypeName)
					if _, ok := obj.Type().Underlying().(*types.Struct); ok && !yield(obj, spec) {
						return
					}
				}
			}
		}
	}
}

func contextFirst(sig *types.Signature) bool {
	return sig.Params().Len() > 0 && isContext(sig.Params().At(0).Type())
}

func isContext(t types.Type) bool {
	named, ok := types.Unalias(t).(*types.Named)

	return ok && named.Obj().Name() == "Context" && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "context"
}

// Match the adapter itself, not unrelated values such as client options.
func adapterDependency(layer string, obj *types.TypeName) bool {
	var name string
	switch layer {
	case "clients":
		name = "Client"
	case "repositories":
		name = "Repository"
	default:
		return false
	}

	if obj.Name() == name {
		return true
	}

	contract, _ := obj.Pkg().Scope().Lookup(name).(*types.TypeName)
	if contract == nil {
		return false
	}

	iface, ok := contract.Type().Underlying().(*types.Interface)

	implementation := obj.Type()
	if !types.IsInterface(implementation) {
		implementation = types.NewPointer(implementation)
	}

	return ok && !iface.Empty() && types.Implements(implementation, iface)
}
