package linters

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("mockerytest", NewMockeryTest)
}

// MockeryTestPlugin reports handwritten Testify mocks and untyped expectations.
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
		Doc:  "reports handwritten Testify mocks and untyped expectations",
		Run:  p.run,
	}}, nil
}

func (p *MockeryTestPlugin) run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		switch {
		case ast.IsGenerated(file):
			continue
		case inTestFile(pass, file):
			p.checkTestFile(pass, file)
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

	return nil, nil
}

func (p *MockeryTestPlugin) checkTestFile(pass *analysis.Pass, file *ast.File) {
	ast.Inspect(file, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.TypeSpec:
			p.checkMockStruct(pass, node)
		case *ast.SelectorExpr:
			p.checkExpectation(pass, node)
		}

		return true
	})
}

func (p *MockeryTestPlugin) checkMockStruct(pass *analysis.Pass, spec *ast.TypeSpec) {
	structure, ok := ast.Unparen(spec.Type).(*ast.StructType)
	if !ok || spec.Name.Name == "_" {
		return
	}

	for _, field := range structure.Fields.List {
		if p.isTestifyMock(pass.TypesInfo.TypeOf(field.Type)) {
			pass.Reportf(spec.Name.Pos(), "generate %s with Mockery instead of using a handwritten Testify mock", spec.Name.Name)

			return
		}
	}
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
