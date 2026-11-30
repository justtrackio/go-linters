package linters

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"unicode/utf8"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("multilineliteral", NewMultilineLiteral)
}

type multilineLiteralSettings struct {
	MaxLength *int `json:"max-length"`
}

// MultilineLiteralPlugin formats literals and requires named multiline range slices.
type MultilineLiteralPlugin struct {
	maxLength int
}

func NewMultilineLiteral(rawSettings any) (register.LinterPlugin, error) {
	var err error
	var settings multilineLiteralSettings

	if settings, err = register.DecodeSettings[multilineLiteralSettings](rawSettings); err != nil {
		return nil, fmt.Errorf("multilineliteral: %w", err)
	}

	maxLength := 120
	if settings.MaxLength != nil {
		maxLength = *settings.MaxLength
	}

	if maxLength <= 0 {
		return nil, fmt.Errorf("multilineliteral: max-length must be greater than zero")
	}

	return &MultilineLiteralPlugin{maxLength: maxLength}, nil
}

func (*MultilineLiteralPlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (p *MultilineLiteralPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "multilineliteral",
		Doc:  "formats literals and requires variables for multiline range slices",
		Run:  p.runMultilineLiteral,
	}}, nil
}

func (p *MultilineLiteralPlugin) runMultilineLiteral(pass *analysis.Pass) (any, error) {
	var err error
	var source []byte

	for _, file := range pass.Files {
		if ast.IsGenerated(file) {
			continue
		}

		if source, err = pass.ReadFile(pass.Fset.File(file.Pos()).Name()); err != nil {
			return nil, err
		}

		expand := make(map[*ast.CompositeLit]bool)
		ast.Inspect(file, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.RangeStmt:
				p.checkRangeSliceLiteral(pass, node)
			case *ast.FuncLit:
				p.checkFunctionLiteralLines(pass, node)
			case *ast.CompositeLit:
				siblings := p.multilineLiteralSiblings(pass, node, source)
				for _, sibling := range siblings {
					expand[sibling] = true
				}

				needsExpansion := expand[node] || len(siblings) > 0 || p.denseCompositeLiteral(pass, node, source)
				p.checkCompositeLiteralLines(pass, node, source, needsExpansion)
			}

			return true
		})
	}

	return nil, nil
}

func (p *MultilineLiteralPlugin) checkRangeSliceLiteral(pass *analysis.Pass, statement *ast.RangeStmt) {
	var ok bool
	var literal *ast.CompositeLit

	if literal, ok = ast.Unparen(statement.X).(*ast.CompositeLit); !ok {
		return
	}

	slice, ok := literal.Type.(*ast.ArrayType)
	if !ok || slice.Len != nil {
		return
	}

	tokenFile := pass.Fset.File(literal.Pos())
	if tokenFile.Line(literal.Pos()) != tokenFile.Line(literal.Rbrace) {
		pass.Reportf(literal.Pos(), "assign multiline slice literal to a variable before range")
	}
}

func (p *MultilineLiteralPlugin) checkFunctionLiteralLines(pass *analysis.Pass, literal *ast.FuncLit) {
	previous := literal.Body.Lbrace
	var edits []analysis.TextEdit

	for _, statement := range literal.Body.List {
		if pass.Fset.Position(statement.Pos()).Line <= pass.Fset.Position(previous).Line {
			edits = append(edits, analysis.TextEdit{
				Pos:     statement.Pos(),
				End:     statement.Pos(),
				NewText: []byte("\n"),
			})
		}

		previous = statement.End() - 1
	}

	message := "put function literal body statements on separate lines"
	if len(literal.Body.List) > 0 && pass.Fset.Position(literal.Body.Rbrace).Line <= pass.Fset.Position(previous).Line {
		if len(edits) == 0 {
			message = "put function literal closing brace on a separate line"
		}

		edits = append(edits, analysis.TextEdit{
			Pos:     literal.Body.Rbrace,
			End:     literal.Body.Rbrace,
			NewText: []byte("\n"),
		})
	}

	p.reportLiteralFix(pass, literal.Body.Lbrace, message, edits)
}

func (p *MultilineLiteralPlugin) denseCompositeLiteral(pass *analysis.Pass, literal *ast.CompositeLit, source []byte) bool {
	if len(literal.Elts) == 0 {
		return false
	}

	tokenFile := pass.Fset.File(literal.Pos())

	return tokenFile.Line(literal.Lbrace) == tokenFile.Line(literal.Rbrace) &&
		utf8.RuneCount(source[tokenFile.Offset(literal.Pos()):tokenFile.Offset(literal.End())]) > p.maxLength
}

func (p *MultilineLiteralPlugin) multilineLiteralSiblings(pass *analysis.Pass, literal *ast.CompositeLit, source []byte) []*ast.CompositeLit {
	var siblings []*ast.CompositeLit
	multiline := false

	for _, element := range literal.Elts {
		child := compositeLiteralValue(element)
		if child == nil || len(child.Elts) == 0 {
			continue
		}

		siblings = append(siblings, child)
		multiline = multiline || p.compositeLiteralWillExpand(pass, child, source)
	}

	if multiline && len(siblings) > 1 {
		return siblings
	}

	return nil
}

func (p *MultilineLiteralPlugin) compositeLiteralWillExpand(pass *analysis.Pass, literal *ast.CompositeLit, source []byte) bool {
	tokenFile := pass.Fset.File(literal.Pos())
	if tokenFile.Line(literal.Lbrace) != tokenFile.Line(literal.Rbrace) {
		return len(p.compactMapEdits(pass, literal, source)) == 0
	}

	return p.denseCompositeLiteral(pass, literal, source) || p.literalHasFunctionBody(literal)
}

func (*MultilineLiteralPlugin) literalHasFunctionBody(literal ast.Node) bool {
	for node := range ast.Preorder(literal) {
		if function, ok := node.(*ast.FuncLit); ok && len(function.Body.List) > 0 {
			return true
		}
	}

	return false
}

func compositeLiteralValue(expression ast.Expr) *ast.CompositeLit {
	if keyed, ok := expression.(*ast.KeyValueExpr); ok {
		expression = keyed.Value
	}

	expression = ast.Unparen(expression)
	if address, ok := expression.(*ast.UnaryExpr); ok && address.Op == token.AND {
		expression = ast.Unparen(address.X)
	}

	literal, _ := expression.(*ast.CompositeLit)

	return literal
}

func (p *MultilineLiteralPlugin) checkCompositeLiteralLines(pass *analysis.Pass, literal *ast.CompositeLit, source []byte, expand bool) {
	if edits, ok := p.joinSingleSliceElementBraces(pass, literal, source); ok {
		p.reportLiteralFix(pass, literal.Lbrace, "keep the braces of a single-element slice and its element together", edits)

		return
	}

	tokenFile := pass.Fset.File(literal.Pos())

	compact := tokenFile.Line(literal.Lbrace) == tokenFile.Line(literal.Rbrace)
	if !expand && !compact {
		p.reportLiteralFix(pass, literal.Lbrace, "put single-entry map literal on one line", p.compactMapEdits(pass, literal, source))
	}

	if !expand && (compact || len(literal.Elts) < 2 || !p.isStructLiteral(pass, literal)) {
		return
	}

	groupElements := p.isBasicSliceLiteral(pass, literal)
	previous := literal.Lbrace
	rowStart := literal.Lbrace
	var edits []analysis.TextEdit

	for _, element := range literal.Elts {
		if tokenFile.Line(element.Pos()) > tokenFile.Line(previous) || !expand && previous == literal.Lbrace {
			rowStart = element.Pos()
		} else if previous == literal.Lbrace || !groupElements ||
			compact && utf8.RuneCount(source[tokenFile.Offset(rowStart):tokenFile.Offset(element.End())]) >= p.maxLength {
			edits = append(edits, analysis.TextEdit{
				Pos:     element.Pos(),
				End:     element.Pos(),
				NewText: []byte("\n"),
			})
			rowStart = element.Pos()
		}

		previous = element.End() - 1
	}

	message := "put dense composite literal elements on separate lines"
	if !expand {
		message = "put struct literal fields on separate lines"
	} else if groupElements {
		message = "wrap dense basic slice literal across lines"
	}

	if expand && tokenFile.Line(literal.Rbrace) <= tokenFile.Line(previous) {
		if len(edits) == 0 {
			message = "put dense composite literal closing brace on a separate line"
		}

		edits = append(edits, p.compositeLiteralClosingEdits(pass, literal, source)...)
	}

	p.reportLiteralFix(pass, literal.Lbrace, message, edits)
}

func (p *MultilineLiteralPlugin) joinSingleSliceElementBraces(pass *analysis.Pass, literal *ast.CompositeLit, source []byte) ([]analysis.TextEdit, bool) {
	if len(literal.Elts) != 1 {
		return nil, false
	}

	element, ok := literal.Elts[0].(*ast.CompositeLit)
	if !ok || element.Type != nil {
		return nil, false
	}

	if _, ok := p.literalUnderlyingType(pass, literal).(*types.Slice); !ok {
		return nil, false
	}

	tokenFile := pass.Fset.File(literal.Pos())
	if tokenFile.Line(element.Lbrace) == tokenFile.Line(element.Rbrace) {
		return nil, false
	}

	left, right := literal.Lbrace+1, element.End()
	leading := source[tokenFile.Offset(left):tokenFile.Offset(element.Lbrace)]

	trailing := string(bytes.TrimSpace(source[tokenFile.Offset(right):tokenFile.Offset(literal.Rbrace)]))
	if len(bytes.TrimSpace(leading)) != 0 || (trailing != "" && trailing != ",") {
		return nil, false
	}

	var edits []analysis.TextEdit
	if left != element.Lbrace {
		edits = append(edits, analysis.TextEdit{Pos: left, End: element.Lbrace})
	}

	if right != literal.Rbrace {
		edits = append(edits, analysis.TextEdit{Pos: right, End: literal.Rbrace})
	}

	return edits, true
}

func (p *MultilineLiteralPlugin) compactMapEdits(pass *analysis.Pass, literal *ast.CompositeLit, source []byte) []analysis.TextEdit {
	if len(literal.Elts) != 1 || compositeLiteralValue(literal.Elts[0]) != nil {
		return nil
	}

	if _, ok := p.literalUnderlyingType(pass, literal).(*types.Map); !ok {
		return nil
	}

	entry := literal.Elts[0]

	tokenFile := pass.Fset.File(literal.Pos())
	if tokenFile.Line(literal.Pos()) != tokenFile.Line(literal.Lbrace) || tokenFile.Line(entry.Pos()) != tokenFile.Line(entry.End()-1) {
		return nil
	}

	start := tokenFile.Offset(entry.Pos())
	end := tokenFile.Offset(entry.End())
	afterOpen := tokenFile.Offset(literal.Lbrace + 1)
	beforeClose := tokenFile.Offset(literal.Rbrace)

	trailing := string(bytes.TrimSpace(source[end:beforeClose]))
	if len(bytes.TrimSpace(source[afterOpen:start])) != 0 || (trailing != "" && trailing != ",") {
		return nil
	}

	length := utf8.RuneCount(source[tokenFile.Offset(literal.Pos()):afterOpen]) + utf8.RuneCount(source[start:end]) + 1
	if length > p.maxLength || p.literalHasFunctionBody(entry) {
		return nil
	}

	return []analysis.TextEdit{
		{Pos: literal.Lbrace + 1, End: entry.Pos()},
		{Pos: entry.End(), End: literal.Rbrace},
	}
}

func (p *MultilineLiteralPlugin) isStructLiteral(pass *analysis.Pass, literal *ast.CompositeLit) bool {
	_, ok := p.literalUnderlyingType(pass, literal).(*types.Struct)

	return ok
}

func (*MultilineLiteralPlugin) literalUnderlyingType(pass *analysis.Pass, literal *ast.CompositeLit) types.Type {
	literalType := pass.TypesInfo.TypeOf(literal)
	if literalType == nil {
		return nil
	}

	underlying := literalType.Underlying()
	if pointer, ok := underlying.(*types.Pointer); ok {
		return pointer.Elem().Underlying()
	}

	return underlying
}

func (*MultilineLiteralPlugin) isBasicSliceLiteral(pass *analysis.Pass, literal *ast.CompositeLit) bool {
	literalType := pass.TypesInfo.TypeOf(literal)
	if literalType == nil {
		return false
	}

	if slice, ok := literalType.Underlying().(*types.Slice); ok {
		_, basic := slice.Elem().Underlying().(*types.Basic)

		return basic
	}

	return false
}

func (p *MultilineLiteralPlugin) compositeLiteralClosingEdits(pass *analysis.Pass, literal *ast.CompositeLit, source []byte) []analysis.TextEdit {
	lastEnd := literal.Elts[len(literal.Elts)-1].End()
	tokenFile := pass.Fset.File(literal.Pos())
	gap := source[tokenFile.Offset(lastEnd):tokenFile.Offset(literal.Rbrace)]
	var edits []analysis.TextEdit

	if !hasTrailingComma(gap) {
		if lastEnd == literal.Rbrace {
			return []analysis.TextEdit{{
				Pos:     lastEnd,
				End:     lastEnd,
				NewText: []byte(",\n"),
			}}
		}

		edits = append(edits, analysis.TextEdit{
			Pos:     lastEnd,
			End:     lastEnd,
			NewText: []byte(","),
		})
	}

	return append(edits, analysis.TextEdit{
		Pos:     literal.Rbrace,
		End:     literal.Rbrace,
		NewText: []byte("\n"),
	})
}

func (p *MultilineLiteralPlugin) reportLiteralFix(pass *analysis.Pass, pos token.Pos, message string, edits []analysis.TextEdit) {
	if len(edits) == 0 {
		return
	}

	pass.Report(analysis.Diagnostic{
		Pos:     pos,
		Message: message,
		SuggestedFixes: []analysis.SuggestedFix{{
			Message:   message,
			TextEdits: edits,
		}},
	})
}
