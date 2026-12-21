package linters

import (
	"go/ast"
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
		Doc:  "reports exported dependency fields on services and workflows",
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
		pass:      pass,
		prefix:    prefix,
		workflow:  workflows != nil,
		layers:    make(map[*types.Package]string),
		consumers: make(map[*types.Var]*types.TypeName),
	}

	if service != nil {
		check.fields(service)
	}

	for owner := range workflows {
		check.fields(owner)
	}

	if len(check.consumers) > 0 {
		check.initializers()
	}

	return nil, nil
}

type dependencyFields struct {
	pass      *analysis.Pass
	prefix    string
	workflow  bool
	layers    map[*types.Package]string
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

		if d.dependency(obj) {
			d.report(owner, field)
		} else if iface, ok := obj.Type().Underlying().(*types.Interface); ok && obj.Pkg() == d.pass.Pkg && !iface.Empty() {
			d.consumers[field] = owner
		}
	}
}

func mockPackage(path string) bool {
	return strings.HasSuffix(path, "/mocks") || strings.Contains(path, "/mocks/")
}

func (d *dependencyFields) dependency(obj *types.TypeName) bool {
	pkg := obj.Pkg()
	if pkg == nil {
		return false
	}

	layer, known := d.layers[pkg]
	if !known {
		if !mockPackage(strings.TrimPrefix(pkg.Path(), d.prefix)) {
			layer = layerOfPackage(d.pass, pkg)
		}

		d.layers[pkg] = layer
	}

	switch typ := obj.Type().Underlying().(type) {
	case *types.Interface:
		return !typ.Empty() && (layer == "repositories" || layer == "clients" || layer == "services" && d.workflow)
	case *types.Struct:
		if layer == "clients" && obj.Name() == "Client" {
			return true
		}

		if layer == "repositories" || layer == "clients" {
			name := "Repository"
			if layer == "clients" {
				name = "Client"
			}

			if contract, ok := pkg.Scope().Lookup(name).(*types.TypeName); ok {
				iface, ok := contract.Type().Underlying().(*types.Interface)

				return ok && !iface.Empty() && types.Implements(types.NewPointer(obj.Type()), iface)
			}
		}

		if layer == "services" {
			return obj.Name() == "Service" && strings.HasPrefix(strings.TrimPrefix(pkg.Path(), d.prefix), "services/")
		}

		if layer == "workflows" && obj.Exported() {
			for method := range obj.Type().(*types.Named).Methods() {
				if method.Name() == "Execute" {
					return true
				}
			}
		}
	}

	return false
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

	if obj := namedTypeObject(d.pass.TypesInfo.TypeOf(value)); obj != nil && d.dependency(obj) {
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
