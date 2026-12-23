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
	register.Plugin("mockerytest", NewMockeryTest)
}

// MockeryTestPlugin reports handwritten test doubles and untyped expectations.
type MockeryTestPlugin struct{}

func NewMockeryTest(_ any) (register.LinterPlugin, error) {
	return &MockeryTestPlugin{}, nil
}

func (*MockeryTestPlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (p *MockeryTestPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "mockerytest",
		Doc:  "reports handwritten test doubles and untyped expectations",
		Run:  p.run,
	}}, nil
}

func (p *MockeryTestPlugin) run(pass *analysis.Pass) (any, error) {
	var tests []*ast.File
	candidates := make(map[*types.TypeName]bool)

	for _, file := range pass.Files {
		switch {
		case ast.IsGenerated(file):
			continue
		case inTestFile(pass, file):
			tests = append(tests, file)
			p.checkTestFile(pass, file, candidates)
		default:
			for _, declaration := range file.Decls {
				if group, ok := declaration.(*ast.GenDecl); ok && group.Tok == token.TYPE {
					for _, spec := range group.Specs {
						p.checkMockStruct(pass, spec.(*ast.TypeSpec))
					}
				}
			}
		}
	}

	if len(candidates) > 0 {
		p.checkDoubles(pass, tests, candidates)
	}

	return nil, nil
}

func (p *MockeryTestPlugin) checkTestFile(pass *analysis.Pass, file *ast.File, candidates map[*types.TypeName]bool) {
	ast.Inspect(file, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.TypeSpec:
			if p.checkMockStruct(pass, node) || node.Assign.IsValid() || node.Name.Name == "_" {
				break
			}

			obj := pass.TypesInfo.Defs[node.Name].(*types.TypeName)
			if p.canBeDouble(obj.Type().(*types.Named)) {
				candidates[obj] = true
			}
		case *ast.SelectorExpr:
			p.checkExpectation(pass, node)
		}

		return true
	})
}

func (*MockeryTestPlugin) canBeDouble(named *types.Named) bool {
	if named.NumMethods() > 0 {
		return !types.IsInterface(named)
	}

	// Embedding the interface alone is a stub. Inheriting a concrete
	// implementation, as in a test payload with extra fields, is not.
	if s, ok := named.Underlying().(*types.Struct); ok {
		for field := range s.Fields() {
			if field.Embedded() && types.IsInterface(field.Type()) {
				return true
			}
		}
	}

	return false
}

const mockeryException = "; //nolint:justtrack (standalone: //nolint:mockerytest) is ok if there is an explicit justified reason for the handwritten mock"

func (p *MockeryTestPlugin) checkMockStruct(pass *analysis.Pass, spec *ast.TypeSpec) bool {
	structure, ok := ast.Unparen(spec.Type).(*ast.StructType)
	if !ok || spec.Name.Name == "_" {
		return false
	}

	for _, field := range structure.Fields.List {
		if p.isTestifyMock(pass.TypesInfo.TypeOf(field.Type)) {
			pass.Reportf(spec.Name.Pos(), "generate %s with Mockery instead of using a handwritten Testify mock"+mockeryException, spec.Name.Name)

			return true
		}
	}

	return false
}

func (p *MockeryTestPlugin) checkDoubles(pass *analysis.Pass, tests []*ast.File, candidates map[*types.TypeName]bool) {
	// Match actual uses, never a cross product of types and interfaces.
	uses := testAssignments{info: pass.TypesInfo, assign: func(target, value types.Type) {
		obj := p.concreteType(value)
		if !candidates[obj] {
			return
		}

		iface, ok := types.Unalias(target).(*types.Named)
		if !ok || !types.IsInterface(iface) || !p.isDependency(pass, iface.Obj()) {
			return
		}

		if !p.suppliesMethod(value, iface.Underlying().(*types.Interface)) {
			return
		}

		name := iface.Obj().Name()
		if pkg := iface.Obj().Pkg(); pkg != pass.Pkg {
			name = pkg.Name() + "." + name
		}

		pass.Reportf(obj.Pos(), "replace handwritten test double %s for %s with Mockery"+mockeryException, obj.Name(), name)
		delete(candidates, obj)
	}}

	for _, file := range tests {
		if len(candidates) == 0 {
			break
		}

		ast.PreorderStack(file, nil, uses.visit)
	}
}

// Ignore unrelated helper methods and behavior inherited from a concrete fixture.
func (*MockeryTestPlugin) suppliesMethod(value types.Type, iface *types.Interface) bool {
	if !iface.IsMethodSet() {
		return false
	}

	for method := range iface.Methods() {
		if selection, ok := types.LookupSelection(value, false, method.Pkg(), method.Name()); ok {
			path := selection.Index()
			if len(path) == 1 || len(path) == 2 && types.IsInterface(selection.Obj().(*types.Func).Signature().Recv().Type()) {
				return true
			}
		}
	}

	return false
}

func (*MockeryTestPlugin) concreteType(t types.Type) *types.TypeName {
	t = types.Unalias(t)
	if ptr, ok := t.(*types.Pointer); ok {
		t = types.Unalias(ptr.Elem())
	}

	if named, ok := t.(*types.Named); ok {
		return named.Obj()
	}

	return nil
}

func (*MockeryTestPlugin) isDependency(pass *analysis.Pass, obj *types.TypeName) bool {
	if obj.Pkg() == nil || strings.HasSuffix(pass.Fset.PositionFor(obj.Pos(), false).Filename, "_test.go") {
		return false
	}

	// A suite implements the test runner's contract, not an application dependency.
	switch obj.Pkg().Path() {
	case "testing", "github.com/stretchr/testify/suite", "github.com/justtrackio/gosoline/pkg/test/suite":
		return false
	}

	return true
}

func (p *MockeryTestPlugin) checkExpectation(pass *analysis.Pass, selector *ast.SelectorExpr) {
	if selector.Sel.Name != "On" {
		return
	}

	selection := pass.TypesInfo.Selections[selector]
	if selection == nil || selection.Kind() == types.FieldVal {
		return
	}

	method := selection.Obj().(*types.Func)
	if p.isTestifyMock(method.Signature().Recv().Type()) {
		pass.Reportf(selector.Sel.Pos(), "use Mockery's typed EXPECT() methods instead of Testify Mock.On")
	}
}

func (*MockeryTestPlugin) isTestifyMock(typ types.Type) bool {
	typ = types.Unalias(typ)
	if pointer, ok := typ.(*types.Pointer); ok {
		typ = types.Unalias(pointer.Elem())
	}

	if named, ok := typ.(*types.Named); ok {
		object := named.Obj()
		pkg := object.Pkg()

		return pkg != nil && pkg.Path() == "github.com/stretchr/testify/mock" && pkg.Scope().Lookup("Mock") == object
	}

	return false
}
