package linters

import (
	"bytes"
	"go/ast"
	"go/token"
	"go/types"
	"unicode/utf8"

	"golang.org/x/tools/go/analysis"
)

func extractLongStringArgument(source styleSource, info *types.Info, fileScope *types.Scope, call *ast.CallExpr, stack []ast.Node, reserved map[*ast.BlockStmt]map[string]bool) []analysis.TextEdit {
	if len(stack) < 2 || fileScope == nil {
		return nil
	}

	block, ok := stack[len(stack)-2].(*ast.BlockStmt)
	if !ok || !isWholeCallStatement(stack[len(stack)-1], call) {
		return nil
	}

	stmt := stack[len(stack)-1]

	line := source.file.Line(call.Pos())
	if source.file.Line(stmt.Pos()) != line || source.file.Line(call.Lparen) != line || source.hasComment(call.Pos(), call.End()) {
		return nil
	}

	lineStart := source.file.LineStart(line)

	indent := source.text(lineStart, stmt.Pos())
	if len(bytes.TrimSpace(indent)) != 0 || source.hasComment(source.file.LineStart(max(1, line-1)), stmt.Pos()) {
		return nil
	}

	width := joinedCallWidth(source, call, lineStart)
	if width <= styleMaxLineLength {
		return nil
	}

	used := reserved[block]
	if used == nil {
		used = collectUsedNames(block)
		for scope := fileScope.Innermost(stmt.Pos()); scope != nil; scope = scope.Parent() {
			for _, name := range scope.Names() {
				used[name] = true
			}
		}

		reserved[block] = used
	}

	literal, name := findExtractableString(source, info, call, used, width, utf8.RuneCount(indent))
	if literal == nil {
		return nil
	}

	used[name] = true
	declaration := "const " + name + " = " + string(source.text(literal.Pos(), literal.End())) + "\n" + string(indent)
	edits := joinCallArgumentLines(source, call)

	return append(
		edits,
		analysis.TextEdit{Pos: stmt.Pos(), End: stmt.Pos(), NewText: []byte(declaration)},
		analysis.TextEdit{Pos: literal.Pos(), End: literal.End(), NewText: []byte(name)},
	)
}

func isWholeCallStatement(node ast.Node, call *ast.CallExpr) bool {
	switch stmt := node.(type) {
	case *ast.AssignStmt:
		return len(stmt.Rhs) == 1 && stmt.Rhs[0] == call
	case *ast.ExprStmt:
		return stmt.X == call
	case *ast.ReturnStmt:
		return len(stmt.Results) == 1 && stmt.Results[0] == call
	default:
		return false
	}
}

func findExtractableString(source styleSource, info *types.Info, call *ast.CallExpr, used map[string]bool, callWidth int, indentWidth int) (literal *ast.BasicLit, name string) {
	var longest int

	for i, arg := range call.Args {
		candidate, ok := arg.(*ast.BasicLit)
		if !ok || candidate.Kind != token.STRING {
			continue
		}

		width := utf8.RuneCount(source.text(candidate.Pos(), candidate.End()))
		if width <= longest || callWidth-width >= styleMaxLineLength {
			continue
		}

		candidateName := stringArgumentName(info, call, i)
		if used[candidateName] {
			candidateName = pickFreshName(candidateName, nil, used)
		}

		nameWidth := utf8.RuneCountInString(candidateName)
		if candidateName == "" || callWidth-width+nameWidth > styleMaxLineLength || indentWidth+len("const  = ")+nameWidth+width > styleMaxLineLength {
			continue
		}

		literal, name, longest = candidate, candidateName, width
	}

	return literal, name
}

func stringArgumentName(info *types.Info, call *ast.CallExpr, index int) string {
	const fallback = "text"

	callee := info.TypeOf(call.Fun)
	if callee == nil {
		return fallback
	}

	signature, ok := callee.Underlying().(*types.Signature)
	if !ok || index >= signature.Params().Len() || signature.Variadic() && index == signature.Params().Len()-1 {
		return fallback
	}

	if name := signature.Params().At(index).Name(); name != "" && name != "_" {
		return name
	}

	return fallback
}
