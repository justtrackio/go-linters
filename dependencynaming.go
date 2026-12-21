package linters

import (
	"go/token"
	"go/types"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("dependencynaming", NewDependencyNaming)
}

// DependencyNamingPlugin keeps the business meaning visible at dependency use sites.
type DependencyNamingPlugin struct{}

func NewDependencyNaming(_ any) (register.LinterPlugin, error) {
	return &DependencyNamingPlugin{}, nil
}

func (*DependencyNamingPlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (p *DependencyNamingPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "dependencynaming",
		Doc:  "names dependencies after the operation or domain rather than the layer",
		Run:  p.run,
	}}, nil
}

func excludedDependencyFiles(pass *analysis.Pass) map[*token.File]bool {
	excluded := make(map[*token.File]bool)
	for _, file := range pass.Files {
		if !productionFile(pass, file) {
			excluded[pass.Fset.File(file.Pos())] = true
		}
	}

	return excluded
}

func (p *DependencyNamingPlugin) run(pass *analysis.Pass) (any, error) {
	prefix := moduleInternalPrefix(pass)
	if mockPackage(pass.Pkg.Path()) {
		return nil, nil
	}

	check := dependencyNames{
		dependencyTypes: dependencyTypes{pass: pass, prefix: prefix, layers: make(map[*types.Package]string)},
		unresolved:      make(map[*types.Var]string),
	}
	excluded := excludedDependencyFiles(pass)

	for id, obj := range pass.TypesInfo.Defs {
		v, ok := obj.(*types.Var)
		if !ok || v.Embedded() {
			continue
		}

		switch v.Kind() {
		case types.FieldVar, types.LocalVar, types.ParamVar:
		default:
			continue
		}

		layer := p.architecturalName(v.Name())
		if layer == "" || excluded[pass.Fset.File(id.Pos())] || check.reportName(v, layer, v.Type()) {
			continue
		}

		switch v.Type().Underlying().(type) {
		case *types.Interface, *types.Signature:
			check.unresolved[v] = layer
		}
	}

	if len(check.unresolved) > 0 {
		check.initializers(check.assigned)
	}

	return nil, nil
}

func (*DependencyNamingPlugin) architecturalName(name string) string {
	switch {
	case name == "workflow", name == "wf", name == "operation", name == "useCase",
		name == "Operation", name == "UseCase", name == "WF", strings.HasSuffix(name, "Workflow"):
		return "workflows"
	case name == "service", name == "svc", name == "Svc", strings.HasSuffix(name, "Service"):
		return "services"
	case name == "repository", name == "repo", name == "store", name == "Store",
		strings.HasSuffix(name, "Repo"), strings.HasSuffix(name, "Repository"):
		return "repositories"
	}

	return ""
}

type dependencyNames struct {
	dependencyTypes
	unresolved map[*types.Var]string
}

func (d *dependencyNames) assigned(target types.Object, value types.Type) {
	v, _ := target.(*types.Var)
	if v == nil {
		return
	}

	v = v.Origin()

	layer := d.unresolved[v]
	if layer == "" {
		return
	}

	if d.reportName(v, layer, value) {
		delete(d.unresolved, v)
	}
}

func (d *dependencyNames) reportName(v *types.Var, layer string, typ types.Type) bool {
	obj := namedTypeObject(typ)
	if obj == nil || d.classify(obj, obj.Name() == "Service") != layer {
		return false
	}

	if layer == "workflows" {
		d.pass.Reportf(v.Pos(), "name %s after the action performed by %s.%s; use a verb and business object", v.Name(), obj.Pkg().Name(), obj.Name())
	} else {
		d.pass.Reportf(v.Pos(), "name %s after the capability or data of %s.%s, not its layer", v.Name(), obj.Pkg().Name(), obj.Name())
	}

	return true
}
