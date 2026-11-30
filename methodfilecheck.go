package linters

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("methodfilecheck", NewMethodFileCheck)
}

type methodFileSettings struct {
	MaxMergedLines *int `json:"max-merged-lines"`
}

type methodFileType struct {
	file  *ast.File
	index int
}

// MethodFileCheckPlugin keeps small receivers together and permits large receiver groups.
type MethodFileCheckPlugin struct {
	maxMergedLines int
}

func NewMethodFileCheck(rawSettings any) (register.LinterPlugin, error) {
	var err error
	var settings methodFileSettings

	if settings, err = register.DecodeSettings[methodFileSettings](rawSettings); err != nil {
		return nil, fmt.Errorf("methodfilecheck: %w", err)
	}

	maxLines := 1000

	if settings.MaxMergedLines != nil {
		maxLines = *settings.MaxMergedLines
	}

	if maxLines <= 0 {
		return nil, fmt.Errorf("methodfilecheck: max-merged-lines must be greater than zero")
	}

	return &MethodFileCheckPlugin{maxMergedLines: maxLines}, nil
}

func (p *MethodFileCheckPlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (p *MethodFileCheckPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "methodfilecheck",
		Doc:  "keeps receiver types, constructors, and contiguous method blocks in the same file",
		Run:  p.runMethodFileCheck,
	}}, nil
}

func (p *MethodFileCheckPlugin) runMethodFileCheck(pass *analysis.Pass) (any, error) {
	locations := make(map[string]methodFileType)
	named := make(map[string]*types.Named)
	guarded := make(map[*ast.File]bool)

	for _, file := range pass.Files {
		if ast.IsGenerated(file) {
			continue
		}

		guarded[file] = methodFileGuarded(file)
		p.methodFileCollectTypes(pass, file, locations, named)
	}

	mergedLines := make(map[string]int)

	for name, location := range locations {
		mergedLines[name] = p.methodFileMergedLines(pass, name, location, named[name])
	}

	for _, file := range pass.Files {
		if ast.IsGenerated(file) {
			continue
		}

		p.checkMethodFile(pass, file, locations, named, guarded, mergedLines)
	}

	return nil, nil
}

func (p *MethodFileCheckPlugin) checkMethodFile(pass *analysis.Pass, file *ast.File, locations map[string]methodFileType, named map[string]*types.Named, guarded map[*ast.File]bool, mergedLines map[string]int) {
	first := make(map[string]*ast.FuncDecl)
	previousReceiver := ""
	singleReceiver := p.methodFileSingleReceiver(file)

	for index, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)

		if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 {
			continue
		}

		receiver := p.methodFileTypeName(fn.Recv.List[0].Type)

		if receiver == "" {
			continue
		}

		typ, known := locations[receiver]

		if first[receiver] == nil {
			first[receiver] = fn

			if known && typ.file == file && (index < typ.index || !p.methodFileOnlyConstructors(pass, file.Decls[typ.index+1:index], named[receiver])) {
				pass.Reportf(fn.Pos(), "method %s.%s: keep the receiver type, its constructors, and its first method together", receiver, fn.Name.Name)
			}
		} else if receiver != previousReceiver {
			pass.Reportf(fn.Pos(), "method %s.%s: keep %s methods contiguous; another receiver's methods separate this block", receiver, fn.Name.Name, receiver)
		}

		if known && typ.file != file && !guarded[file] && !guarded[typ.file] && (!singleReceiver || mergedLines[receiver] <= p.maxMergedLines) {
			filename := filepath.Base(pass.Fset.Position(typ.file.Pos()).Filename)
			pass.Reportf(fn.Pos(), "method %s.%s: must be declared in %s with receiver type %s; "+
				"splitting requires an estimated merged size above %d lines (estimated %d) and one receiver type per additional file",
				receiver, fn.Name.Name, filename, receiver, p.maxMergedLines, mergedLines[receiver])
		}

		previousReceiver = receiver
	}

	p.checkMethodFileConstructors(pass, file, locations, named, first)
}

func (p *MethodFileCheckPlugin) checkMethodFileConstructors(pass *analysis.Pass, file *ast.File, locations map[string]methodFileType, named map[string]*types.Named, first map[string]*ast.FuncDecl) {
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)

		if !ok || fn.Recv != nil {
			continue
		}

		for name, recv := range named {
			typ, known := locations[name]

			method := first[name]

			if !known || typ.file != file || method == nil || fn.Pos() <= method.Pos() || !p.methodFileConstructsFor(pass, fn, recv) {
				continue
			}

			pass.Reportf(fn.Pos(), "constructor %s for %s: must be declared before %s methods", fn.Name.Name, name, name)
		}
	}
}

func (p *MethodFileCheckPlugin) methodFileOnlyConstructors(pass *analysis.Pass, decls []ast.Decl, recv *types.Named) bool {
	if recv == nil {
		return true
	}

	for _, decl := range decls {
		fn, ok := decl.(*ast.FuncDecl)

		if !ok || !p.methodFileConstructsFor(pass, fn, recv) {
			return false
		}
	}

	return true
}

// A constructor returns the receiver type, or an interface it implements, as
// its first result, alone or alongside a final error.
func (p *MethodFileCheckPlugin) methodFileConstructsFor(pass *analysis.Pass, fn *ast.FuncDecl, recv *types.Named) bool {
	var ok bool
	var obj *types.Func

	if fn.Recv != nil {
		return false
	}

	if obj, ok = pass.TypesInfo.Defs[fn.Name].(*types.Func); !ok {
		return false
	}

	named := constructorResult(obj)

	if named == nil {
		return false
	}

	if named.Origin() == recv.Origin() {
		return true
	}

	// Universe interfaces such as error are implemented by every type, so they
	// do not identify a constructed type.
	iface, ok := named.Underlying().(*types.Interface)

	if !ok || named.Obj().Pkg() == nil {
		return false
	}

	return types.Implements(recv, iface) || types.Implements(types.NewPointer(recv), iface)
}

func (p *MethodFileCheckPlugin) methodFileTypeName(expr ast.Expr) string {
	switch expr := expr.(type) {
	case *ast.Ident:
		return expr.Name
	case *ast.StarExpr:
		return p.methodFileTypeName(expr.X)
	case *ast.IndexExpr:
		return p.methodFileTypeName(expr.X)
	case *ast.IndexListExpr:
		return p.methodFileTypeName(expr.X)
	default:
		return ""
	}
}

func methodFileGuarded(file *ast.File) bool {
	for _, group := range file.Comments {
		for _, comment := range group.List {
			if strings.HasPrefix(comment.Text, "//go:build") {
				return true
			}
		}
	}

	return false
}

func (p *MethodFileCheckPlugin) methodFileSingleReceiver(file *ast.File) bool {
	receiver := ""

	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)

		if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 {
			continue
		}

		name := p.methodFileTypeName(fn.Recv.List[0].Type)

		if receiver != "" && name != receiver {
			return false
		}

		receiver = name
	}

	return receiver != ""
}

// Estimate only declarations that must move together; package helpers stay separate.
func (p *MethodFileCheckPlugin) methodFileMergedLines(pass *analysis.Pass, name string, location methodFileType, recv *types.Named) int {
	lines := 1 // package clause
	imports := make(map[string]bool)

	for _, file := range pass.Files {
		if ast.IsGenerated(file) {
			continue
		}

		for index, decl := range file.Decls {
			node, doc := p.methodFileMergedDeclaration(pass, file, index, decl, name, location, recv)

			if node == nil {
				continue
			}

			source := pass.Fset.File(node.Pos())
			lines += source.PositionFor(node.End(), false).Line - source.PositionFor(node.Pos(), false).Line + 2

			if doc != nil {
				lines += source.PositionFor(doc.End(), false).Line - source.PositionFor(doc.Pos(), false).Line + 1
			}

			p.methodFileCollectImports(pass, file, node, imports)
		}
	}

	// One blank line followed by a parenthesized import block.
	if len(imports) > 0 {
		lines += len(imports) + 3
	}

	return lines
}

func (p *MethodFileCheckPlugin) methodFileMergedDeclaration(pass *analysis.Pass, file *ast.File, index int, decl ast.Decl, name string, location methodFileType, recv *types.Named) (ast.Node, *ast.CommentGroup) {
	if file == location.file && index == location.index {
		group := decl.(*ast.GenDecl)

		for _, spec := range group.Specs {
			typ := spec.(*ast.TypeSpec)

			if typ.Name.Name != name {
				continue
			}

			doc := typ.Doc

			if doc == nil {
				doc = group.Doc
			}

			return typ, doc
		}
	}

	var ok bool
	var fn *ast.FuncDecl

	if fn, ok = decl.(*ast.FuncDecl); !ok {
		return nil, nil
	}

	if fn.Recv != nil && len(fn.Recv.List) > 0 && p.methodFileTypeName(fn.Recv.List[0].Type) == name || fn.Recv == nil && recv != nil && p.methodFileConstructsFor(pass, fn, recv) {
		return fn, fn.Doc
	}

	return nil, nil
}

func (p *MethodFileCheckPlugin) methodFileCollectImports(pass *analysis.Pass, file *ast.File, node ast.Node, imports map[string]bool) {
	ast.Inspect(node, func(n ast.Node) bool {
		var ok bool
		var ident *ast.Ident

		if ident, ok = n.(*ast.Ident); !ok {
			return true
		}

		obj := pass.TypesInfo.Uses[ident]

		if pkg, ok := obj.(*types.PkgName); ok {
			imports[pkg.Imported().Path()] = true
		}

		// Dot imports have no package identifier at the use site.
		if obj != nil && obj.Pkg() != nil {
			for _, spec := range file.Imports {
				if spec.Name != nil && spec.Name.Name == "." && spec.Path.Value == fmt.Sprintf("%q", obj.Pkg().Path()) {
					imports[obj.Pkg().Path()] = true
				}
			}
		}

		return true
	})
}

func (p *MethodFileCheckPlugin) methodFileCollectTypes(pass *analysis.Pass, file *ast.File, locations map[string]methodFileType, named map[string]*types.Named) {
	for index, decl := range file.Decls {
		group, ok := decl.(*ast.GenDecl)

		if !ok || group.Tok != token.TYPE {
			continue
		}

		for _, spec := range group.Specs {
			typ := spec.(*ast.TypeSpec)
			name := typ.Name.Name

			if _, exists := locations[name]; exists {
				continue
			}

			locations[name] = methodFileType{file: file, index: index}

			if typeName, ok := pass.TypesInfo.Defs[typ.Name].(*types.TypeName); ok {
				if n, ok := typeName.Type().(*types.Named); ok {
					named[name] = n.Origin()
				}
			}
		}
	}
}
