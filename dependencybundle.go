package linters

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("dependencybundle", NewDependencyBundle)
}

// DependencyBundlePlugin keeps dependency collections out of component wiring.
type DependencyBundlePlugin struct{}

func NewDependencyBundle(_ any) (register.LinterPlugin, error) {
	return &DependencyBundlePlugin{}, nil
}

func (*DependencyBundlePlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (p *DependencyBundlePlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "dependencybundle",
		Doc:  "reports dependency collections retained or acquired when wiring a component",
		Run:  p.run,
	}}, nil
}

func (*DependencyBundlePlugin) run(pass *analysis.Pass) (any, error) {
	prefix, path := internalPackage(pass)
	if mockPackage(path) {
		return nil, nil
	}

	layer, _, _ := strings.Cut(path, "/")
	switch layer {
	case "gateways", "consumers", "subscribers", "workflows", "services":
	default:
		return nil, nil
	}

	check := bundleCheck{dependencyTypes: dependencyTypes{pass: pass, prefix: prefix, layers: make(map[*types.Package]string)}}
	for _, file := range pass.Files {
		if !productionFile(pass, file) {
			continue
		}

		for _, decl := range file.Decls {
			switch node := decl.(type) {
			case *ast.GenDecl:
				if node.Tok == token.TYPE {
					check.fields(node, layer)
				}
			case *ast.FuncDecl:
				if node.Recv == nil && node.Type.Results != nil {
					check.constructor(node)
				}
			}
		}
	}

	return nil, nil
}

type bundleCheck struct {
	dependencyTypes
}

func (c *bundleCheck) fields(decl *ast.GenDecl, layer string) {
	for _, spec := range decl.Specs {
		t := spec.(*ast.TypeSpec)
		if _, ok := t.Type.(*ast.StructType); !ok || t.Assign.IsValid() {
			continue
		}

		owner := c.pass.TypesInfo.Defs[t.Name].Type().(*types.Named)
		if owner.NumMethods() == 0 && !(layer == "services" && t.Name.Name == "Service") && !(layer == "workflows" && t.Name.IsExported()) {
			continue
		}

		for field := range owner.Underlying().(*types.Struct).Fields() {
			if path := c.collection(field.Type(), make(map[types.Type]bool)); path != "" {
				c.pass.Reportf(field.Pos(), "%s.%s retains a dependency collection containing %s; declare each required dependency directly", t.Name, field.Name(), path)
			}
		}
	}
}

func (c *bundleCheck) constructor(fn *ast.FuncDecl) {
	obj := c.pass.TypesInfo.Defs[fn.Name].(*types.Func)

	name := obj.Name()
	if name != "New" && name != "Provide" && name != "provide" && !isConstructorName(name) {
		return
	}

	// A business callback such as createOrder(stores Stores) error is not a constructor.
	sig := obj.Signature()
	if sig.Results().Len() == 0 || types.Identical(sig.Results().At(0).Type(), types.Universe.Lookup("error").Type()) {
		return
	}

	for param := range sig.Params().Variables() {
		if path := c.collection(param.Type(), make(map[types.Type]bool)); path != "" {
			c.pass.Reportf(param.Pos(), "%s accepts a dependency collection containing %s; pass each required dependency directly", fn.Name, path)
		}
	}

	if fn.Body == nil {
		return
	}

	// Include provider closures. A transaction callback's parameters are not constructor inputs.
	for node := range ast.Preorder(fn.Body) {
		call, ok := node.(*ast.CallExpr)
		if !ok || c.pass.TypesInfo.Types[call.Fun].IsType() {
			continue
		}

		if path := c.collection(c.pass.TypesInfo.TypeOf(call), make(map[types.Type]bool)); path != "" {
			c.pass.Reportf(call.Pos(), "%s resolves a dependency collection containing %s; use the individual providers instead", fn.Name, path)
		}
	}
}

// Only traverse data. A dependency's own implementation fields are not its caller's dependencies.
func (c *bundleCheck) collection(t types.Type, seen map[types.Type]bool) string {
	if results, ok := t.(*types.Tuple); ok {
		for result := range results.Variables() {
			if path := c.collection(result.Type(), seen); path != "" {
				return path
			}
		}

		return ""
	}

	t = types.Unalias(t)
	if ptr, ok := t.(*types.Pointer); ok {
		t = types.Unalias(ptr.Elem())
	}

	fields, ok := t.Underlying().(*types.Struct)
	if !ok || seen[t] {
		return ""
	}

	if named, ok := t.(*types.Named); ok {
		if named.NumMethods() > 0 || !c.local(named.Obj().Pkg()) || c.classify(named.Obj(), true) != "" {
			return ""
		}
	}

	seen[t] = true
	for field := range fields.Fields() {
		// An interface declared alongside the collection can be a clock or logger
		// even when another package imports the collection.
		obj := namedTypeObject(field.Type())
		if obj != nil && c.classify(obj, obj.Pkg() != field.Pkg() && obj.Pkg() != c.pass.Pkg) != "" {
			return field.Name()
		}

		if path := c.collection(field.Type(), seen); path != "" {
			return field.Name() + "." + path
		}
	}

	return ""
}

// A wrapper may live outside a recognized layer. Only the dependencies inside
// it need to belong to an architectural layer.
func (c *bundleCheck) local(pkg *types.Package) bool {
	if pkg == c.pass.Pkg || c.layer(pkg) != "" {
		return true
	}

	path, ok := strings.CutPrefix(pkg.Path(), c.prefix)
	return ok && !mockPackage(path) && inModule(c.pass.Module, path)
}
