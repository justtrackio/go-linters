package linters

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/token"
	"go/types"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("structliteral", NewStructLiteral)
}

// StructLiteralPlugin checks the layout of struct initializers.
type StructLiteralPlugin struct{}

func NewStructLiteral(_ any) (register.LinterPlugin, error) {
	return &StructLiteralPlugin{}, nil
}

func (*StructLiteralPlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (*StructLiteralPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "structliteral",
		Doc:  "requires separate struct initializer lines outside tests and recommends constructors for long test literals",
		Run:  runStructLiteral,
	}}, nil
}

func runStructLiteral(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if ast.IsGenerated(file) {
			continue
		}

		var err error
		test := inTestFile(pass, file)
		ast.Inspect(file, func(node ast.Node) bool {
			if err != nil {
				return false
			}

			literal, ok := node.(*ast.CompositeLit)
			if !ok || len(literal.Elts) == 0 || !structLiteralType(pass.TypesInfo.TypeOf(literal)) {
				return true
			}

			if test {
				// Existing vertical fixtures and constructors are already readable.
				if separateStructLiteralLines(pass.Fset, literal) {
					return true
				}

				var long bool
				if long, err = longTestStructLiteral(pass.Fset, literal); err != nil {
					return false
				}

				if long {
					pass.Reportf(literal.Pos(), "long test struct literal: use a constructor or fixture helper instead of expanding the initializer")
				}
			} else if len(literal.Elts) > 1 && !separateStructLiteralLines(pass.Fset, literal) {
				pass.Reportf(literal.Pos(), "struct literal: put each initialized field on its own line, with opening and closing braces on separate lines")
			}

			return true
		})

		if err != nil {
			return nil, fmt.Errorf("format struct literal: %w", err)
		}
	}

	return nil, nil
}

func structLiteralType(typ types.Type) bool {
	if typ == nil {
		return false
	}

	switch typ := typ.Underlying().(type) {
	case *types.Struct:
		return true
	case *types.Pointer:
		// Elided literals in []*T can carry the pointer's type.
		return structLiteralType(typ.Elem())
	case *types.Interface:
		// A type parameter can inherit its struct constraint through another interface.
		for i := 0; i < typ.NumEmbeddeds(); i++ {
			if structLiteralType(typ.EmbeddedType(i)) {
				return true
			}
		}
	case *types.Union:
		for i := 0; i < typ.Len(); i++ {
			if !structLiteralType(typ.Term(i).Type()) {
				return false
			}
		}

		return typ.Len() > 0
	}

	return false
}

func separateStructLiteralLines(fset *token.FileSet, literal *ast.CompositeLit) bool {
	file := fset.File(literal.Pos())
	previous := file.Line(literal.Lbrace)

	for _, field := range literal.Elts {
		if file.Line(field.Pos()) <= previous {
			return false
		}

		previous = file.Line(field.End() - 1)
	}

	return file.Line(literal.Rbrace) > previous
}

func longTestStructLiteral(fset *token.FileSet, literal *ast.CompositeLit) (bool, error) {
	var output bytes.Buffer
	// Printing the expression omits unrelated indentation, assignments and comments.
	if err := format.Node(&output, fset, literal); err != nil {
		return false, err
	}

	for line := range strings.SplitSeq(output.String(), "\n") {
		column := 0
		for _, character := range line {
			if character == '\t' {
				column += 8 - column%8
			} else {
				column++
			}
		}

		if column > 120 {
			return true, nil
		}
	}

	return false, nil
}
