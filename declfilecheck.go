package linters

import (
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("declfilecheck", NewDeclFileCheck)
}

// DeclFileCheckPlugin places declarations with their production users.
type DeclFileCheckPlugin struct{}

func NewDeclFileCheck(_ any) (register.LinterPlugin, error) {
	return &DeclFileCheckPlugin{}, nil
}

func (*DeclFileCheckPlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (*DeclFileCheckPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "declfilecheck",
		Doc:  "reports types and private constants and variables owned by one other production file",
		Run:  runDeclFileCheck,
	}}, nil
}

type fileDeclaration struct {
	file   *ast.File
	nodes  []ast.Node
	names  []*ast.Ident
	kind   token.Token
	owners map[*ast.File]bool
	users  map[*fileDeclaration]bool
}

func runDeclFileCheck(pass *analysis.Pass) (any, error) {
	declarations, objects := collectFileDeclarations(pass)
	collectFileDeclarationOwners(pass, declarations, objects)
	keepConstructorRegistries(pass, declarations, objects)
	keepSchemaTypeGroups(declarations)
	propagateFileDeclarationOwners(declarations)
	keepRetainedTypeDependencies(pass, declarations)
	propagateFileDeclarationOwners(declarations)
	reportFileDeclarations(pass, declarations)

	return nil, nil
}

func keepConstructorRegistries(pass *analysis.Pass, declarations []*fileDeclaration, objects map[types.Object]*fileDeclaration) {
	for _, declaration := range declarations {
		if declaration.kind != token.VAR {
			continue
		}

		for _, node := range declaration.nodes {
			spec := node.(*ast.ValueSpec)
			if len(spec.Names) != 1 || len(spec.Values) != 1 {
				continue
			}

			if constructorRegistry(pass, declaration.file, spec.Values[0], objects) {
				// Local ownership also keeps the registry's factory type here.
				declaration.owners[declaration.file] = true
			}
		}
	}
}

func constructorRegistry(pass *analysis.Pass, file *ast.File, value ast.Expr, objects map[types.Object]*fileDeclaration) bool {
	var ok bool
	var literal *ast.CompositeLit
	var registry *types.Map

	if literal, ok = ast.Unparen(value).(*ast.CompositeLit); !ok {
		return false
	}

	if registry, ok = pass.TypesInfo.TypeOf(literal).Underlying().(*types.Map); !ok {
		return false
	}

	if _, ok = registry.Elem().Underlying().(*types.Signature); !ok {
		return false
	}

	shared := sharedInterfaceRegistry(file, registry.Elem(), objects)
	constructors := make(map[*types.Func]bool)

	for _, element := range literal.Elts {
		var entry *ast.KeyValueExpr
		var name *ast.Ident

		if entry, ok = element.(*ast.KeyValueExpr); !ok {
			return false
		}

		if name, ok = ast.Unparen(entry.Value).(*ast.Ident); !ok {
			return false
		}

		constructor, ok := pass.TypesInfo.Uses[name].(*types.Func)
		if !ok || constructor.Pkg() != pass.Pkg ||
			(!shared && (constructor.Pos() < file.Pos() || constructor.Pos() > file.End())) ||
			constructor.Type().(*types.Signature).Recv() != nil || constructorResult(constructor) == nil {
			return false
		}

		constructors[constructor] = true
	}

	return len(constructors) > 1
}

func sharedInterfaceRegistry(file *ast.File, factory types.Type, objects map[types.Object]*fileDeclaration) bool {
	var ok bool
	var named *types.Named
	var signature *types.Signature

	if named, ok = types.Unalias(factory).(*types.Named); !ok {
		return false
	}

	if declaration := objects[named.Obj()]; declaration == nil || declaration.file != file {
		return false
	}

	if signature, ok = named.Underlying().(*types.Signature); !ok || signature.Results().Len() == 0 {
		return false
	}

	if named, ok = types.Unalias(signature.Results().At(0).Type()).(*types.Named); !ok {
		return false
	}

	if _, ok = named.Underlying().(*types.Interface); !ok {
		return false
	}

	declaration := objects[named.Obj()]

	return declaration != nil && declaration.file == file
}

func collectFileDeclarationOwners(pass *analysis.Pass, declarations []*fileDeclaration, objects map[types.Object]*fileDeclaration) {
	nodes := make(map[ast.Node]*fileDeclaration)

	for _, declaration := range declarations {
		for _, node := range declaration.nodes {
			nodes[node] = declaration
		}
	}

	for _, file := range pass.Files {
		if inTestFile(pass, file) {
			continue
		}

		for _, decl := range file.Decls {
			var ok bool
			var group *ast.GenDecl

			if group, ok = decl.(*ast.GenDecl); !ok {
				collectFileDeclarationUses(pass, decl, file, nil, objects)
				if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.IsExported() {
					keepPublicSignatureTypes(pass, fn.Type, objects)
				}

				continue
			}

			for _, spec := range group.Specs {
				collectFileDeclarationUses(pass, spec, file, nodes[spec], objects)
			}
		}
	}
}

func keepPublicSignatureTypes(pass *analysis.Pass, signature *ast.FuncType, objects map[types.Object]*fileDeclaration) {
	ast.Inspect(signature, func(node ast.Node) bool {
		if name, ok := node.(*ast.Ident); ok && name.IsExported() {
			if declaration := objects[pass.TypesInfo.Uses[name]]; declaration != nil && declaration.kind == token.TYPE {
				declaration.owners[declaration.file] = true
			}
		}

		return true
	})
}

func keepSchemaTypeGroups(declarations []*fileDeclaration) {
	schemas := make(map[*fileDeclaration]bool)
	for _, declaration := range declarations {
		if declaration.kind != token.TYPE {
			continue
		}

		structure, ok := declaration.nodes[0].(*ast.TypeSpec).Type.(*ast.StructType)
		if ok && len(structure.Fields.List) > 0 {
			schemas[declaration] = true
		}
	}

	nested := make(map[*fileDeclaration]bool)
	for declaration := range schemas {
		for user := range declaration.users {
			if schemas[user] && user.file == declaration.file {
				nested[declaration] = true
			}
		}
	}

	for declaration := range schemas {
		for user := range declaration.users {
			if schemas[user] && !nested[user] && user.file == declaration.file {
				// A root with a nonempty nested struct anchors the schema and its dependencies.
				user.owners[user.file] = true
			}
		}
	}
}

func keepRetainedTypeDependencies(pass *analysis.Pass, declarations []*fileDeclaration) {
	collections := typeCollections(pass, declarations)

	for _, declaration := range declarations {
		if declaration.kind == token.TYPE && fileDeclarationDestination(pass, declaration, collections) == nil {
			// Retained containing types anchor their dependencies before ownership propagates again.
			declaration.owners[declaration.file] = true
		}
	}
}

func propagateFileDeclarationOwners(declarations []*fileDeclaration) {
	// A declaration inherits the owners of declarations that reference it.
	// Iterate to a fixed point so chains and recursive type groups agree.
	for changed := true; changed; {
		changed = false
		for _, declaration := range declarations {
			for user := range declaration.users {
				for owner := range user.owners {
					if !declaration.owners[owner] {
						declaration.owners[owner] = true
						changed = true
					}
				}
			}
		}
	}
}

func reportFileDeclarations(pass *analysis.Pass, declarations []*fileDeclaration) {
	collections := typeCollections(pass, declarations)

	for _, declaration := range declarations {
		owner := fileDeclarationDestination(pass, declaration, collections)
		if owner == nil {
			continue
		}

		filename := filepath.Base(pass.Fset.PositionFor(owner.Pos(), false).Filename)
		for _, name := range declaration.names {
			pass.Reportf(name.Pos(), "%s %s is used only by %s; move it to that file", declaration.kind, name.Name, filename)
		}
	}
}

func fileDeclarationDestination(pass *analysis.Pass, declaration *fileDeclaration, collections map[*ast.File]bool) *ast.File {
	if collections[declaration.file] || len(declaration.owners) != 1 {
		return nil
	}

	for owner := range declaration.owners {
		if owner != declaration.file && !ast.IsGenerated(owner) && !declarationFileGuarded(pass, owner) {
			return owner
		}
	}

	return nil
}

func typeCollections(pass *analysis.Pass, declarations []*fileDeclaration) map[*ast.File]bool {
	collections := make(map[*ast.File]bool)
	typeCounts := make(map[*ast.File]int)

	for _, declaration := range declarations {
		if declaration.kind != token.TYPE {
			continue
		}

		typeCounts[declaration.file]++

		filename := filepath.Base(pass.Fset.PositionFor(declaration.file.Pos(), false).Filename)
		if typeCounts[declaration.file] > 1 && strings.Contains(filename, "types") {
			collections[declaration.file] = true
		}
	}

	return collections
}

func collectFileDeclarations(pass *analysis.Pass) (declarations []*fileDeclaration, objects map[types.Object]*fileDeclaration) {
	objects = make(map[types.Object]*fileDeclaration)

	for _, file := range pass.Files {
		if inTestFile(pass, file) || ast.IsGenerated(file) || declarationFileGuarded(pass, file) {
			continue
		}

		for _, decl := range file.Decls {
			group, ok := decl.(*ast.GenDecl)
			if !ok || (group.Tok != token.TYPE && group.Tok != token.CONST && group.Tok != token.VAR) {
				continue
			}

			if group.Tok == token.CONST && constantBlockDependsOnPosition(pass, group) {
				declarations = addFileDeclaration(pass, file, group.Tok, group.Specs, declarations, objects)

				continue
			}

			for _, spec := range group.Specs {
				declarations = addFileDeclaration(pass, file, group.Tok, []ast.Spec{spec}, declarations, objects)
			}
		}
	}

	return declarations, objects
}

func constantBlockDependsOnPosition(pass *analysis.Pass, group *ast.GenDecl) bool {
	for _, spec := range group.Specs {
		if len(spec.(*ast.ValueSpec).Values) == 0 {
			return true
		}
	}

	depends := false
	ast.Inspect(group, func(node ast.Node) bool {
		if ident, ok := node.(*ast.Ident); ok && pass.TypesInfo.Uses[ident] == types.Universe.Lookup("iota") {
			depends = true
		}

		return !depends
	})

	return depends
}

func addFileDeclaration(pass *analysis.Pass, file *ast.File, kind token.Token, specs []ast.Spec, declarations []*fileDeclaration, objects map[types.Object]*fileDeclaration) []*fileDeclaration {
	declaration := &fileDeclaration{file: file, kind: kind, owners: make(map[*ast.File]bool), users: make(map[*fileDeclaration]bool)}
	for _, spec := range specs {
		declaration.nodes = append(declaration.nodes, spec)
		var names []*ast.Ident

		switch spec := spec.(type) {
		case *ast.TypeSpec:
			names = []*ast.Ident{spec.Name}
		case *ast.ValueSpec:
			names = spec.Names
		}

		for _, name := range names {
			if name.Name == "_" || (ast.IsExported(name.Name) && kind != token.TYPE) {
				return declarations
			}

			declaration.names = append(declaration.names, name)
		}
	}

	for _, name := range declaration.names {
		objects[pass.TypesInfo.Defs[name]] = declaration
	}

	return append(declarations, declaration)
}

func collectFileDeclarationUses(pass *analysis.Pass, node ast.Node, file *ast.File, user *fileDeclaration, objects map[types.Object]*fileDeclaration) {
	ast.Inspect(node, func(node ast.Node) bool {
		var ok bool
		var ident *ast.Ident

		if literal, ok := node.(*ast.CompositeLit); ok {
			keepRegisteredFunctionType(pass, literal, objects)
		}

		if ident, ok = node.(*ast.Ident); !ok {
			return true
		}

		declaration := objects[pass.TypesInfo.Uses[ident]]
		if declaration == nil {
			return true
		}

		if user == nil {
			declaration.owners[file] = true
		} else if user != declaration {
			declaration.users[user] = true
		}

		return true
	})
}

func keepRegisteredFunctionType(pass *analysis.Pass, literal *ast.CompositeLit, objects map[types.Object]*fileDeclaration) {
	var ok bool
	var element types.Type
	var named *types.Named

	switch collection := pass.TypesInfo.TypeOf(literal).Underlying().(type) {
	case *types.Slice:
		element = collection.Elem()
	case *types.Array:
		element = collection.Elem()
	case *types.Map:
		element = collection.Elem()
	default:
		return
	}

	if named, ok = types.Unalias(element).(*types.Named); !ok {
		return
	}

	if _, ok = named.Underlying().(*types.Signature); !ok {
		return
	}

	declaration := objects[named.Obj()]
	if declaration == nil {
		return
	}

	functions := make(map[*types.Func]bool)
	for _, entry := range literal.Elts {
		var name *ast.Ident

		value := entry
		if keyed, ok := entry.(*ast.KeyValueExpr); ok {
			value = keyed.Value
		}

		if name, ok = ast.Unparen(value).(*ast.Ident); !ok {
			continue
		}

		function, ok := pass.TypesInfo.Uses[name].(*types.Func)
		if ok && function.Pos() >= declaration.file.Pos() && function.Pos() <= declaration.file.End() {
			functions[function] = true
		}
	}

	if len(functions) > 1 {
		declaration.owners[declaration.file] = true
	}
}

func declarationFileGuarded(pass *analysis.Pass, file *ast.File) bool {
	if methodFileGuarded(file) {
		return true
	}

	for _, group := range file.Comments {
		for _, comment := range group.List {
			if strings.HasPrefix(comment.Text, "// +build") {
				return true
			}
		}
	}

	filename := filepath.Base(pass.Fset.PositionFor(file.Pos(), false).Filename)
	parts := strings.Split(strings.TrimSuffix(filename, ".go"), "_")
	platforms := " aix android darwin dragonfly freebsd hurd illumos ios js linux nacl netbsd openbsd plan9 solaris wasip1 windows zos " +
		"386 amd64 amd64p32 arm armbe arm64 arm64be loong64 mips mipsle mips64 mips64le mips64p32 mips64p32le ppc ppc64 ppc64le riscv riscv64 s390 s390x sparc sparc64 wasm "

	return len(parts) > 1 && strings.Contains(platforms, " "+parts[len(parts)-1]+" ")
}
