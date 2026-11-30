package linters

import (
	"go/ast"
	"strings"
	"unicode/utf8"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("multilineifinit", NewMultilineIfInit)
}

// MultilineIfInitPlugin requires single-line calls in if initializers.
type MultilineIfInitPlugin struct{}

func NewMultilineIfInit(_ any) (register.LinterPlugin, error) {
	return &MultilineIfInitPlugin{}, nil
}

func (*MultilineIfInitPlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (*MultilineIfInitPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "multilineifinit",
		Doc:  "reports multiline function calls in if initializers",
		Run:  runMultilineIfInit,
	}}, nil
}

func runMultilineIfInit(pass *analysis.Pass) (any, error) {
	var err error
	var source styleSource

	for _, file := range pass.Files {
		if ast.IsGenerated(file) {
			continue
		}

		if source, err = newStyleSource(pass, file); err != nil {
			return nil, err
		}

		for node := range ast.Preorder(file) {
			stmt, ok := node.(*ast.IfStmt)
			if !ok || stmt.Init == nil {
				continue
			}

			checkIfInitializerCalls(pass, source, stmt.Init)
		}
	}

	return nil, nil
}

func checkIfInitializerCalls(pass *analysis.Pass, source styleSource, init ast.Stmt) {
	ast.Inspect(init, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			if source.file.Line(node.Pos()) != source.file.Line(node.End()-1) && !pass.TypesInfo.Types[node.Fun].IsType() {
				reportStyleFix(pass, node.Pos(), "function call in if initializer must fit on one line", compactIfCall(source, node))

				return false
			}
		}

		return true
	})
}

func compactIfCall(source styleSource, call *ast.CallExpr) []analysis.TextEdit {
	line := source.file.Line(call.Pos())
	if line != source.file.Line(call.Lparen) || source.hasComment(call.Pos(), call.End()) {
		return nil
	}

	var compact strings.Builder
	compact.Write(source.text(call.Pos(), call.Lparen+1))

	for i, arg := range call.Args {
		if source.file.Line(arg.Pos()) != source.file.Line(arg.End()-1) {
			return nil
		}

		if i != 0 {
			compact.WriteString(", ")
		}

		compact.Write(source.text(arg.Pos(), arg.End()))
	}

	if call.Ellipsis.IsValid() {
		compact.WriteString("...")
	}

	compact.WriteByte(')')
	prefix := source.text(source.file.LineStart(line), call.Pos())
	suffix := source.text(call.End(), source.nextLine(call.Rparen))

	lineLength := utf8.RuneCount(prefix) + utf8.RuneCountInString(compact.String()) + utf8.RuneCount([]byte(strings.TrimRight(string(suffix), "\r\n")))
	if lineLength > styleMaxLineLength {
		return nil
	}

	return []analysis.TextEdit{{Pos: call.Pos(), End: call.End(), NewText: []byte(compact.String())}}
}
