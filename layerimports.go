package linters

import (
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("layerimports", NewLayerImports)
}

// The keys are also the roots recognized by layerlayout. Unknown roots are
// deliberately outside the import policy, on both sides of an import.
var layerImports = map[string][]string{
	"gateways":     {"gateways", "workflows", "model"},
	"consumers":    {"consumers", "workflows", "model"},
	"subscribers":  {"subscribers", "workflows", "model"},
	"workflows":    {"services", "model"},
	"services":     {"services", "repositories", "clients", "model"},
	"repositories": {"repositories", "model"},
	"clients":      {"clients", "model"},
	"model":        {"model"},
}

func moduleInternalPrefix(pass *analysis.Pass) string {
	if pass.Module != nil && pass.Module.Path != "" {
		return pass.Module.Path + "/internal/"
	}

	// GOPATH drivers have no module metadata.
	pkg := pass.Pkg.Path()

	module, _, internal := strings.Cut(pkg, "/internal/")
	if !internal {
		module, _, _ = strings.Cut(strings.TrimSuffix(pkg, "/internal"), "/cmd/")
		module = strings.TrimSuffix(module, "/cmd")
	}

	return module + "/internal/"
}

// internalPackage returns the module's internal/ prefix and the path beneath it.
func internalPackage(pass *analysis.Pass) (prefix, path string) {
	pkg := pass.Pkg.Path()

	prefix = moduleInternalPrefix(pass)
	if pkg == strings.TrimSuffix(prefix, "/") {
		return prefix, ""
	}

	if path, ok := strings.CutPrefix(pkg, prefix); ok {
		return prefix, path
	}

	return "", ""
}

// Resolve a type's declaring package, not the package that handed it to the caller.
func layerOfPackage(pass *analysis.Pass, pkg *types.Package) string {
	if pkg == nil {
		return ""
	}

	prefix := moduleInternalPrefix(pass)

	target, local := strings.CutPrefix(pkg.Path(), prefix)
	if !local {
		return ""
	}

	layer, _, _ := strings.Cut(target, "/")
	if layerImports[layer] == nil || pkg != pass.Pkg && !inModule(pass.Module, target) {
		return ""
	}

	return layer
}

// LayerImportsPlugin checks direct imports between recognized layers.
type LayerImportsPlugin struct{}

func NewLayerImports(_ any) (register.LinterPlugin, error) {
	return &LayerImportsPlugin{}, nil
}

func (*LayerImportsPlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (p *LayerImportsPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "layerimports",
		Doc:  "reports direct imports that violate layer boundaries",
		Run:  p.run,
	}}, nil
}

func (p *LayerImportsPlugin) run(pass *analysis.Pass) (any, error) {
	prefix, path := internalPackage(pass)
	from, _, _ := strings.Cut(path, "/")
	allowed := layerImports[from]

	if allowed == nil {
		return nil, nil
	}

	for _, file := range pass.Files {
		if !productionFile(pass, file) {
			continue
		}

		for _, spec := range file.Imports {
			name, _ := strconv.Unquote(spec.Path.Value)

			target, local := strings.CutPrefix(name, prefix)
			if !local {
				continue
			}

			to, _, _ := strings.Cut(target, "/")
			if _, recognized := layerImports[to]; !recognized || slices.Contains(allowed, to) || !inModule(pass.Module, target) {
				continue
			}

			pass.Reportf(spec.Path.Pos(), "%s must not import %s (internal/%s); %s", from, to, target, layerAdvice(from))
		}
	}

	return nil, nil
}

// A nested or replaced module can share our import prefix. Only check the
// filesystem after finding a candidate package under internal/.
func inModule(module *analysis.Module, target string) bool {
	if module == nil || module.Dir == "" {
		return true // GOPATH
	}

	dir := module.Dir
	for part := range strings.SplitSeq("internal/"+target, "/") {
		dir = filepath.Join(dir, part)
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return false
		}
	}

	// A replacement may supply the package even if a directory with the
	// same name exists locally and contains only subpackages.
	files, _ := os.ReadDir(dir)

	for _, file := range files {
		if !file.IsDir() && strings.HasSuffix(file.Name(), ".go") {
			return true
		}
	}

	return false
}

func layerAdvice(from string) string {
	switch from {
	case "gateways", "consumers", "subscribers":
		return "delegate the operation to a workflow and keep input and output handling at the entry point"
	case "workflows":
		return "extract reusable operations into a service and keep sequencing in the workflow"
	case "services":
		return "move sequencing into a workflow or share the operation through a service"
	case "repositories", "clients":
		return "coordinate adapters in a service and share values through model"
	default:
		return "keep model independent of I/O and move the operation into a service"
	}
}
