package linters

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestHTTPAuthz(t *testing.T) {
	plugin, err := NewHTTPAuthz(nil)
	require.NoError(t, err)
	analyzers, err := plugin.BuildAnalyzers()
	require.NoError(t, err)
	require.Len(t, analyzers, 1)
	analysistest.Run(t, testdataDir(t), analyzers[0], "testlintdata/httpauthz")
}

func TestExemptionCommentPhysicalPosition(t *testing.T) {
	tests := []struct {
		name string
		body string
		want bool
	}{
		{name: "adjacent", body: "// authz:exempt Public.\ncall()", want: true},
		{name: "blank line", body: "// authz:exempt Public.\n\ncall()"},
		{name: "trailing comment", body: "other() // authz:exempt Public.\ncall()"},
		{name: "line directive", body: "// authz:exempt Public.\n//line virtual.go:3\ncall()"},
		{name: "line directive before comment", body: "//line virtual_test.go:100\n// authz:exempt Public.\ncall()", want: true},
		{name: "empty", body: "// authz:exempt  \ncall()"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source := []byte("package p\nfunc f() {\n" + tt.body + "\n}\n")
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, "physical.go", source, parser.ParseComments)
			require.NoError(t, err)

			var target token.Pos
			ast.Inspect(file, func(node ast.Node) bool {
				if call, ok := node.(*ast.CallExpr); ok {
					if ident, ok := call.Fun.(*ast.Ident); ok && ident.Name == "call" {
						target = call.Pos()
					}
				}

				return true
			})

			require.NotEqual(t, token.NoPos, target)
			require.Equal(t, tt.want, hasExemptionComment(&analysis.Pass{Fset: fset}, file, source, target))
		})
	}
}
