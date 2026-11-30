package linters

import (
	"go/ast"
	"go/scanner"
	"go/token"
	"sort"

	"golang.org/x/tools/go/analysis"
)

const styleMaxLineLength = 240

type styleSource struct {
	file     *token.File
	data     []byte
	comments []*ast.CommentGroup
}

func newStyleSource(pass *analysis.Pass, file *ast.File) (styleSource, error) {
	tokenFile := pass.Fset.File(file.Pos())
	data, err := pass.ReadFile(tokenFile.Name())

	return styleSource{file: tokenFile, data: data, comments: file.Comments}, err
}

func (s styleSource) text(start token.Pos, end token.Pos) []byte {
	return s.data[s.file.Offset(start):s.file.Offset(end)]
}

func (s styleSource) nextLine(pos token.Pos) token.Pos {
	if line := s.file.Line(pos); line < s.file.LineCount() {
		return s.file.LineStart(line + 1)
	}

	return s.file.Pos(len(s.data))
}

func (s styleSource) hasComment(start token.Pos, end token.Pos) bool {
	i := sort.Search(len(s.comments), func(i int) bool {
		return s.comments[i].End() > start
	})

	return i < len(s.comments) && s.comments[i].Pos() < end
}

func reportStyleFix(pass *analysis.Pass, pos token.Pos, message string, edits []analysis.TextEdit) {
	diagnostic := analysis.Diagnostic{Pos: pos, Message: message}
	if len(edits) != 0 {
		diagnostic.SuggestedFixes = []analysis.SuggestedFix{{Message: message, TextEdits: edits}}
	}

	pass.Report(diagnostic)
}

func hasTrailingComma(source []byte) bool {
	var lexer scanner.Scanner
	lexer.Init(token.NewFileSet().AddFile("", -1, len(source)), source, nil, 0)

	for {
		_, kind, _ := lexer.Scan()
		if kind == token.COMMA || kind == token.EOF {
			return kind == token.COMMA
		}
	}
}
