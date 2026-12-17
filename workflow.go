package linters

import (
	"go/ast"
	"go/types"
	"maps"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// New<Type> may return an interface. For additional constructors use the
// concrete result, not a prefix match between e.g. NewGetDetails and Get.
func workflowConstructor(pass *analysis.Pass, fn *types.Func, workflows map[*types.TypeName]*ast.TypeSpec) *types.TypeName {
	if fn.Pkg() != pass.Pkg {
		return nil
	}

	if name, ok := strings.CutPrefix(fn.Name(), "New"); ok {
		if obj, ok := pass.Pkg.Scope().Lookup(name).(*types.TypeName); ok && workflows[obj] != nil {
			return obj
		}
	}

	results := fn.Signature().Results()
	if isConstructorName(fn.Name()) && results.Len() > 0 {
		if obj := namedTypeObject(results.At(0).Type()); workflows[obj] != nil {
			return obj
		}
	}

	return nil
}

// A nil map means the package is outside the workflow layer. A workflow
// package without structs must still be checked for standalone functions.
func workflowTypes(pass *analysis.Pass) map[*types.TypeName]*ast.TypeSpec {
	_, path := internalPackage(pass)
	if layer, _, _ := strings.Cut(path, "/"); layer != "workflows" {
		return nil
	}

	return maps.Collect(exportedStructs(pass))
}
