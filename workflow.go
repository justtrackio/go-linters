package linters

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

func workflowFile(pass *analysis.Pass, file *ast.File) bool {
	return !inTestFile(pass, file) && !ast.IsGenerated(file)
}

func workflowType(t types.Type) *types.TypeName {
	if named := funcMethodReceiver(t); named != nil {
		return named.Obj()
	}

	return nil
}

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
		if obj := workflowType(results.At(0).Type()); workflows[obj] != nil {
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

	workflows := make(map[*types.TypeName]*ast.TypeSpec)
	for _, file := range pass.Files {
		if !workflowFile(pass, file) {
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
				if _, ok := obj.Type().Underlying().(*types.Struct); ok {
					workflows[obj] = spec
				}
			}
		}
	}

	return workflows
}
