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
	register.Plugin("dependencyencapsulation", NewDependencyEncapsulation)
}

// DependencyEncapsulationPlugin keeps injected dependencies private after construction.
type DependencyEncapsulationPlugin struct{}

func NewDependencyEncapsulation(_ any) (register.LinterPlugin, error) {
	return &DependencyEncapsulationPlugin{}, nil
}

func (*DependencyEncapsulationPlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (p *DependencyEncapsulationPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "dependencyencapsulation",
		Doc:  "reports dependencies exposed by service and workflow fields or method results",
		Run:  p.run,
	}}, nil
}

func (*DependencyEncapsulationPlugin) run(pass *analysis.Pass) (any, error) {
	prefix, path := internalPackage(pass)
	if mockPackage(path) {
		return nil, nil
	}

	service, _ := serviceDeclaration(pass)

	workflows := workflowTypes(pass)
	if service == nil && len(workflows) == 0 {
		return nil, nil
	}

	check := dependencyFields{
		dependencyTypes: dependencyTypes{pass: pass, prefix: prefix, layers: make(map[*types.Package]string)},
		workflow:        workflows != nil,
		consumers:       make(map[*types.Var]*types.TypeName),
	}

	excluded := make(map[*token.File]bool)
	for _, file := range pass.Files {
		if !productionFile(pass, file) {
			excluded[pass.Fset.File(file.Pos())] = true
		}
	}

	if service != nil {
		check.fields(service)
		check.results(service, workflows, excluded)
	}

	for owner := range workflows {
		check.fields(owner)
		check.results(owner, workflows, excluded)
	}

	if len(check.consumers) > 0 {
		check.initializers()
	}

	return nil, nil
}

type dependencyTypes struct {
	pass   *analysis.Pass
	prefix string
	layers map[*types.Package]string
}

func (d *dependencyTypes) layer(pkg *types.Package) string {
	if pkg == nil {
		return ""
	}

	layer, known := d.layers[pkg]
	if !known {
		if !mockPackage(strings.TrimPrefix(pkg.Path(), d.prefix)) {
			layer = layerOfPackage(d.pass, pkg)
		}

		d.layers[pkg] = layer
	}

	return layer
}

func (d *dependencyTypes) classify(obj *types.TypeName, serviceInterfaces bool) string {
	if obj == nil {
		return ""
	}

	layer := d.layer(obj.Pkg())
	switch typ := obj.Type().Underlying().(type) {
	case *types.Interface:
		if !typ.Empty() && (layer == "repositories" || layer == "clients" || layer == "services" && serviceInterfaces) {
			return layer
		}
	case *types.Struct:
		if adapterDependency(layer, obj) {
			return layer
		}

		if layer == "services" && obj.Name() == "Service" && strings.HasPrefix(strings.TrimPrefix(obj.Pkg().Path(), d.prefix), "services/") {
			return layer
		}

		if layer == "workflows" && obj.Exported() {
			for method := range obj.Type().(*types.Named).Methods() {
				if method.Name() == "Execute" {
					return layer
				}
			}
		}
	}

	return ""
}

type dependencyFields struct {
	dependencyTypes
	workflow  bool
	consumers map[*types.Var]*types.TypeName
}

func (d *dependencyFields) fields(owner *types.TypeName) {
	for field := range owner.Type().Underlying().(*types.Struct).Fields() {
		if !field.Exported() {
			continue
		}

		obj := namedTypeObject(field.Type())
		if obj == nil || obj == owner {
			continue
		}

		if d.dependency(obj) != "" {
			d.report(owner, field)
		} else if iface, ok := obj.Type().Underlying().(*types.Interface); ok && obj.Pkg() == d.pass.Pkg && !iface.Empty() {
			d.consumers[field] = owner
		}
	}
}

func (d *dependencyFields) results(owner *types.TypeName, workflows map[*types.TypeName]*ast.TypeSpec, excluded map[*token.File]bool) {
	fields := owner.Type().Underlying().(*types.Struct)
	for method := range types.NewMethodSet(types.NewPointer(owner.Type())).Methods() {
		fn := method.Obj().(*types.Func)
		if !fn.Exported() || d.workflow && fn.Name() != "Execute" || excluded[d.pass.Fset.File(fn.Pos())] {
			continue
		}

		// An embedded workflow's Execute is already checked at its declaration.
		if len(method.Index()) > 1 && workflows[namedTypeObject(fn.Signature().Recv().Type())] != nil {
			continue
		}

		for result := range fn.Signature().Results().Variables() {
			obj := namedTypeObject(result.Type())

			layer := d.dependency(obj)
			if layer != "repositories" && layer != "clients" && (!d.workflow || layer != "services") {
				continue
			}

			pos := result.Pos()
			if path := method.Index(); len(path) > 1 {
				pos = fields.Field(path[0]).Pos()
			}

			d.pass.Reportf(pos, "%s.%s must not return dependency %s.%s; return the operation result instead", owner.Name(), fn.Name(), obj.Pkg().Name(), obj.Name())
		}
	}
}

func mockPackage(path string) bool {
	return strings.HasSuffix(path, "/mocks") || strings.Contains(path, "/mocks/")
}

func (d *dependencyFields) dependency(obj *types.TypeName) string {
	return d.classify(obj, d.workflow)
}

// A consumer-owned interface alone says nothing about which layer implements it.
func (d *dependencyFields) initializers() {
	info := d.pass.TypesInfo
	for _, file := range d.pass.Files {
		if !productionFile(d.pass, file) {
			continue
		}

		for node := range ast.Preorder(file) {
			if len(d.consumers) == 0 {
				return
			}

			switch expr := node.(type) {
			case *ast.CompositeLit:
				obj := namedTypeObject(info.TypeOf(expr))
				if obj == nil || obj.Pkg() != d.pass.Pkg {
					continue
				}

				fields, ok := obj.Type().Underlying().(*types.Struct)
				if !ok {
					continue
				}

				for i, value := range expr.Elts {
					if pair, ok := value.(*ast.KeyValueExpr); ok {
						d.assigned(info.Uses[pair.Key.(*ast.Ident)], pair.Value)
					} else {
						d.assigned(fields.Field(i), value)
					}
				}
			case *ast.AssignStmt:
				if len(expr.Lhs) != len(expr.Rhs) {
					continue
				}

				for i, lhs := range expr.Lhs {
					if sel, ok := ast.Unparen(lhs).(*ast.SelectorExpr); ok {
						d.assigned(info.Uses[sel.Sel], expr.Rhs[i])
					}
				}
			}
		}
	}
}

func (d *dependencyFields) assigned(target types.Object, value ast.Expr) {
	field, _ := target.(*types.Var)
	if field == nil {
		return
	}

	field = field.Origin()

	owner := d.consumers[field]
	if owner == nil {
		return
	}

	if d.dependency(namedTypeObject(d.pass.TypesInfo.TypeOf(value))) != "" {
		d.report(owner, field)
		delete(d.consumers, field)
	}
}

func (d *dependencyFields) report(owner *types.TypeName, field *types.Var) {
	pos := field.Pos()
	if field.Pkg() != d.pass.Pkg {
		pos = owner.Pos()
	}

	d.pass.Reportf(pos, "make dependency %s.%s private and inject it in the constructor", owner.Name(), field.Name())
}
