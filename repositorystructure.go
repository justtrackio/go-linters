package linters

import (
	"go/token"
	"go/types"
	"path/filepath"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("repositorystructure", NewRepositoryStructure)
}

// RepositoryStructurePlugin separates repository contracts from storage implementations.
type RepositoryStructurePlugin struct{}

func NewRepositoryStructure(_ any) (register.LinterPlugin, error) {
	return &RepositoryStructurePlugin{}, nil
}

func (*RepositoryStructurePlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (p *RepositoryStructurePlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "repositorystructure",
		Doc:  "requires a storage-independent Repository interface in repository.go",
		Run:  p.run,
	}}, nil
}

func (p *RepositoryStructurePlugin) run(pass *analysis.Pass) (any, error) {
	_, path := internalPackage(pass)

	layer, capability, _ := strings.Cut(path, "/")
	if layer != "repositories" || capability == "" || capability == "mocks" || capability == "internal" || strings.Contains(capability, "/") {
		return nil, nil
	}

	var first token.Pos
	var contractFile *token.File
	production := make(map[*token.File]bool)

	for _, file := range pass.Files {
		if !productionFile(pass, file) {
			continue
		}

		if !first.IsValid() {
			first = file.Package
		}

		source := pass.Fset.File(file.Pos())
		production[source] = true

		if filepath.Base(source.Name()) == "repository.go" {
			contractFile = source
		}
	}

	if !first.IsValid() {
		return nil, nil
	}

	scope := pass.Pkg.Scope()
	var contract *types.Interface

	if obj, ok := scope.Lookup("Repository").(*types.TypeName); ok && production[pass.Fset.File(obj.Pos())] && !obj.IsAlias() {
		contract, _ = obj.Type().Underlying().(*types.Interface)
		if contract != nil && pass.Fset.File(obj.Pos()) != contractFile {
			pass.Reportf(obj.Pos(), "move the Repository interface to repository.go")
		}
	}

	if contract == nil {
		pass.Reportf(first, "declare a Repository interface in repository.go")
	}

	methods := make(map[*types.Func]token.Pos)
	for _, name := range scope.Names() {
		obj, ok := scope.Lookup(name).(*types.TypeName)
		if !ok || !production[pass.Fset.File(obj.Pos())] {
			continue
		}

		if iface, ok := obj.Type().Underlying().(*types.Interface); ok {
			if obj.Exported() {
				for method := range iface.Methods() {
					methods[method] = obj.Pos()
				}
			}

			continue
		}

		// An empty interface would classify every neutral type as an implementation.
		if !obj.IsAlias() && contractFile != nil && contract != nil && contract.NumMethods() > 0 {
			p.checkImplementation(pass, contractFile, contract, obj.Type().(*types.Named))
		}
	}

	for method, pos := range methods {
		check := repositorySignature{pkg: pass.Pkg, seen: make(map[types.Type]bool)}
		if !check.exposesStorage(method.Signature()) {
			continue
		}

		// Report imported or specialized embedded methods at the local contract.
		if method.Pkg() == pass.Pkg && production[pass.Fset.File(method.Pos())] && method == method.Origin() {
			pos = method.Pos()
		}

		pass.Reportf(pos, "repository method %s exposes a storage type; use model values instead", method.Name())
	}

	return nil, nil
}

func (*RepositoryStructurePlugin) checkImplementation(pass *analysis.Pass, file *token.File, contract *types.Interface, typ *types.Named) {
	if !types.Implements(types.NewPointer(typ), contract) {
		return
	}

	if pass.Fset.File(typ.Obj().Pos()) == file {
		pass.Reportf(typ.Obj().Pos(), "move Repository implementation %s out of repository.go", typ.Obj().Name())
	}

	for method := range typ.Methods() {
		if pass.Fset.File(method.Pos()) != file {
			continue
		}

		if required, _, _ := types.LookupFieldOrMethod(contract, false, pass.Pkg, method.Name()); required != nil {
			pass.Reportf(method.Pos(), "move Repository method %s out of repository.go", method.Name())
		}
	}
}

type repositorySignature struct {
	pkg  *types.Package
	seen map[types.Type]bool
}

func (s repositorySignature) exposesStorage(t types.Type) bool {
	t = types.Unalias(t)
	if s.seen[t] {
		return false
	}

	s.seen[t] = true
	switch typ := t.(type) {
	case *types.TypeParam:
		return s.exposesStorage(typ.Constraint().Underlying())
	case *types.Union:
		for term := range typ.Terms() {
			if s.exposesStorage(term.Type()) {
				return true
			}
		}
	case *types.Named:
		if storageType(typ) {
			return true
		}

		for arg := range typ.TypeArgs().Types() {
			if s.exposesStorage(arg) {
				return true
			}
		}

		// Inspect repository options, not the internals of imported model types.
		switch u := typ.Underlying().(type) {
		case *types.Struct:
			if typ.Obj().Pkg() == s.pkg {
				for field := range u.Fields() {
					if !field.Exported() {
						continue
					}

					// Nullable scalar fields are values, not transaction handles.
					if obj := namedTypeObject(field.Type()); obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == "database/sql" && strings.HasPrefix(obj.Name(), "Null") {
						continue
					}

					if s.exposesStorage(field.Type()) {
						return true
					}
				}
			}

			return false
		case *types.Interface:
			return typ.Obj().Pkg() == s.pkg && s.exposesStorage(u)
		}

		return s.exposesStorage(typ.Underlying())
	case *types.Map:
		return s.exposesStorage(typ.Key()) || s.exposesStorage(typ.Elem())
	case interface{ Elem() types.Type }:
		return s.exposesStorage(typ.Elem())
	case *types.Signature:
		return s.exposesStorage(typ.Params()) || s.exposesStorage(typ.Results())
	case *types.Tuple:
		for v := range typ.Variables() {
			if s.exposesStorage(v.Type()) {
				return true
			}
		}
	case *types.Struct:
		for field := range typ.Fields() {
			if s.exposesStorage(field.Type()) {
				return true
			}
		}
	case *types.Interface:
		for embedded := range typ.EmbeddedTypes() {
			if s.exposesStorage(embedded) {
				return true
			}
		}

		for method := range typ.Methods() {
			if s.exposesStorage(method.Signature()) {
				return true
			}
		}
	}

	return false
}
