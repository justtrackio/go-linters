package linters

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"unicode/utf8"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("multilinecallargs", NewMultilineCallArgs)
}

type multilineCallArgsSettings struct {
	NestedCallMaxLength int `json:"nested-call-max-length"`
}

// MultilineCallArgsPlugin requires separate lines for arguments in multiline calls.
type MultilineCallArgsPlugin struct {
	nestedCallMaxLength int
}

func NewMultilineCallArgs(rawSettings any) (register.LinterPlugin, error) {
	var err error
	var settings multilineCallArgsSettings

	if settings, err = register.DecodeSettings[multilineCallArgsSettings](rawSettings); err != nil {
		return nil, fmt.Errorf("multilinecallargs: %w", err)
	}

	if settings.NestedCallMaxLength < 0 {
		return nil, fmt.Errorf("multilinecallargs: nested-call-max-length must be nonnegative")
	}

	return &MultilineCallArgsPlugin{nestedCallMaxLength: settings.NestedCallMaxLength}, nil
}

func (*MultilineCallArgsPlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (p *MultilineCallArgsPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	run := runMultilineCallArgs
	maxLength := p.nestedCallMaxLength

	return []*analysis.Analyzer{{
		Name: "multilinecallargs",
		Doc:  "requires separate lines for arguments in multiline calls",
		Run: func(pass *analysis.Pass) (any, error) {
			return run(pass, maxLength)
		},
	}}, nil
}

func runMultilineCallArgs(pass *analysis.Pass, nestedCallMaxLength int) (any, error) {
	var err error
	var source styleSource

	for _, file := range pass.Files {
		if ast.IsGenerated(file) {
			continue
		}

		if source, err = newStyleSource(pass, file); err != nil {
			return nil, err
		}

		reportFileCallLayouts(pass, source, file, nestedCallMaxLength)
	}

	return nil, nil
}

func reportFileCallLayouts(pass *analysis.Pass, source styleSource, file *ast.File, nestedCallMaxLength int) {
	type candidate struct {
		call     *ast.CallExpr
		inIfInit bool
	}

	var candidates []candidate
	reserved := make(map[*ast.BlockStmt]map[string]bool)
	fileScope := pass.TypesInfo.Scopes[file]

	ast.PreorderStack(file, nil, func(node ast.Node, stack []ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || len(call.Args) < 2 {
			return true
		}

		if nestedCallMaxLength > 0 && shouldWrapLongNestedCall(source, pass.TypesInfo, call, stack, nestedCallMaxLength) {
			edits, _ := wrapCallArguments(source, call, -1, "")
			reportStyleFix(pass, call.Lparen, "put nested call arguments on separate lines", edits)

			return false
		}

		if !validCallArgLayout(source.file, call) {
			if edits := extractLongStringArgument(source, pass.TypesInfo, fileScope, call, stack, reserved); len(edits) != 0 {
				reportStyleFix(pass, call.Lparen, "extract a long string argument into a local constant", edits)
			} else {
				candidates = append(candidates, candidate{call: call, inIfInit: inIfInitializer(call, stack)})
			}
		}

		return true
	})

	imports := buildImportMap(file)
	wrapped := make(map[*ast.CallExpr]bool)

	// Plan inner fixes first so callers can keep shared parenthesis lines.
	for _, candidate := range slices.Backward(candidates) {
		call := candidate.call

		nested := boundaryNestedCall(source.file, call, source.file.Line(call.Lparen), source.file.Line(call.Rparen))
		if wrapped[nested] && source.file.Line(nested.Lparen) == source.file.Line(call.Lparen) {
			continue
		}

		wrapped[call] = reportCallArgLayout(pass, source, imports, call, candidate.inIfInit)
	}
}

func shouldWrapLongNestedCall(source styleSource, info *types.Info, call *ast.CallExpr, stack []ast.Node, maxLength int) bool {
	line := source.file.Line(call.Pos())
	if line != source.file.Line(call.Rparen) || utf8.RuneCount(source.text(source.file.LineStart(line), call.End())) <= maxLength {
		return false
	}

	var nested int
	for _, arg := range call.Args {
		if inner, ok := ast.Unparen(arg).(*ast.CallExpr); ok && !info.Types[inner.Fun].IsType() {
			nested++
		}
	}

	if nested < 2 || inIfInitializer(call, stack) {
		return false
	}

	// Wrapping an argument in isolation can invalidate its enclosing call's layout.
	for _, parent := range slices.Backward(stack) {
		switch parent.(type) {
		case *ast.CallExpr:
			return false
		case ast.Stmt:
			return true
		}
	}

	return true
}

func reportCallArgLayout(pass *analysis.Pass, source styleSource, imports map[string]string, call *ast.CallExpr, inIfInit bool) bool {
	var joined []analysis.TextEdit
	if !inIfInit {
		joined = compactCallArguments(source, call)
	}

	message := "fit the call arguments on one line or put each argument on a separate line"
	first, sliceType := individualVariadicArguments(pass.TypesInfo, call)
	var slicePrefix string

	if sliceType != nil && (len(joined) == 0 || allCompositeLiteralArguments(call.Args[first:])) {
		typeName := types.TypeString(sliceType, func(pkg *types.Package) string {
			if pkg == pass.Pkg || imports[pkg.Path()] == "." {
				return ""
			}

			if alias := imports[pkg.Path()]; alias != "" && alias != "_" {
				return alias
			}

			return pkg.Name()
		})
		message = fmt.Sprintf("group variadic arguments as %s{...}...", typeName)

		if !inIfInit && safeVariadicType(pass, call, sliceType, typeName) {
			slicePrefix = typeName + "{\n"
		}
	}

	if len(joined) > 0 && slicePrefix == "" {
		reportStyleFix(pass, call.Lparen, "fit the call arguments on one line", joined)

		return true
	}

	var edits []analysis.TextEdit
	var sharesBoundary bool

	if !inIfInit {
		edits, sharesBoundary = wrapCallArguments(source, call, first, slicePrefix)
	}

	reportStyleFix(pass, call.Lparen, message, edits)

	return len(edits) > 0 && sharesBoundary
}

func allCompositeLiteralArguments(args []ast.Expr) bool {
	for _, arg := range args {
		if compositeLiteralValue(arg) == nil {
			return false
		}
	}

	return true
}

func inIfInitializer(call *ast.CallExpr, stack []ast.Node) bool {
	for i := len(stack) - 1; i >= 0; i-- {
		switch parent := stack[i].(type) {
		case *ast.FuncLit, *ast.FuncDecl:
			return false
		case *ast.IfStmt:
			if parent.Init != nil && parent.Init.Pos() <= call.Pos() && call.End() <= parent.Init.End() {
				return true
			}
		}
	}

	return false
}

func individualVariadicArguments(info *types.Info, call *ast.CallExpr) (int, types.Type) {
	calleeType := info.TypeOf(call.Fun)
	if call.Ellipsis.IsValid() || calleeType == nil {
		return 0, nil
	}

	signature, ok := calleeType.Underlying().(*types.Signature)
	if !ok || !signature.Variadic() || len(call.Args) < signature.Params().Len() {
		return 0, nil
	}

	first := signature.Params().Len() - 1

	return first, signature.Params().At(first).Type()
}

func safeVariadicType(pass *analysis.Pass, call *ast.CallExpr, sliceType types.Type, typeName string) bool {
	var name *ast.Ident
	switch callee := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		name = callee
	case *ast.SelectorExpr:
		name = callee.Sel
	}

	// A typed slice must not change the callee's inferred type arguments.
	if name != nil && pass.TypesInfo.Instances[name].Type != nil {
		return false
	}

	var err error
	var expr ast.Expr

	if expr, err = parser.ParseExpr(typeName); err != nil {
		return false
	}

	info := types.Info{Types: make(map[ast.Expr]types.TypeAndValue)}
	err = types.CheckExpr(pass.Fset, pass.Pkg, call.Pos(), expr, &info)
	value := info.Types[expr]

	return err == nil && value.IsType() && types.Identical(value.Type, sliceType)
}

func compactCallArguments(source styleSource, call *ast.CallExpr) []analysis.TextEdit {
	line := source.file.Line(call.Pos())
	if line != source.file.Line(call.Lparen) || source.hasComment(call.Pos(), call.End()) {
		return nil
	}

	width := joinedCallWidth(source, call, source.file.LineStart(line))
	if width == 0 || width > styleMaxLineLength {
		return nil
	}

	return joinCallArgumentLines(source, call)
}

func joinedCallWidth(source styleSource, call *ast.CallExpr, lineStart token.Pos) int {
	suffix := bytes.TrimRight(source.text(call.End(), source.nextLine(call.Rparen)), "\r\n")
	width := utf8.RuneCount(source.text(lineStart, call.Lparen+1)) + 2*(len(call.Args)-1) + 1 + utf8.RuneCount(suffix)

	for _, arg := range call.Args {
		if source.file.Line(arg.Pos()) != source.file.Line(arg.End()-1) {
			return 0
		}

		width += utf8.RuneCount(source.text(arg.Pos(), arg.End()))
	}

	if call.Ellipsis.IsValid() {
		width += len("...")
	}

	return width
}

func joinCallArgumentLines(source styleSource, call *ast.CallExpr) []analysis.TextEdit {
	var edits []analysis.TextEdit
	previous := call.Lparen + 1
	separator := ""

	for _, arg := range call.Args {
		if !bytes.Equal(source.text(previous, arg.Pos()), []byte(separator)) {
			edits = append(edits, analysis.TextEdit{Pos: previous, End: arg.Pos(), NewText: []byte(separator)})
		}

		previous = arg.End()
		separator = ", "
	}

	ending := ""
	if call.Ellipsis.IsValid() {
		ending = "..."
	}

	if !bytes.Equal(source.text(previous, call.Rparen), []byte(ending)) {
		edits = append(edits, analysis.TextEdit{Pos: previous, End: call.Rparen, NewText: []byte(ending)})
	}

	return edits
}

func wrapCallArguments(source styleSource, call *ast.CallExpr, firstVariadic int, slicePrefix string) ([]analysis.TextEdit, bool) {
	var edits []analysis.TextEdit
	previous := call.Lparen
	args := call.Args
	var sliceEnd string
	sharesBoundary := slicePrefix == "" || firstVariadic > 0

	if slicePrefix != "" {
		sliceEnd = "}...,\n"
		if head, ok := compactVariadicHead(source, call, firstVariadic, slicePrefix); ok {
			edits = append(edits, head)
			previous = args[firstVariadic].End() - 1
			args = args[firstVariadic+1:]
			firstVariadic = -1
			sliceEnd = "}..."
			sharesBoundary = true
		}
	}

	for i, arg := range args {
		var prefix string
		if source.file.Line(arg.Pos()) == source.file.Line(previous) {
			prefix = "\n"
		}

		if i == firstVariadic {
			prefix += slicePrefix
		}

		if prefix != "" {
			edits = append(edits, analysis.TextEdit{Pos: arg.Pos(), End: arg.Pos(), NewText: []byte(prefix)})
		}

		previous = arg.End() - 1
	}

	end := previous + 1
	if call.Ellipsis.IsValid() {
		end = call.Ellipsis + 3
	}

	return append(edits, wrapCallEnd(source, call.Rparen, end, sliceEnd)...), sharesBoundary
}

func compactVariadicHead(source styleSource, call *ast.CallExpr, firstVariadic int, slicePrefix string) (analysis.TextEdit, bool) {
	start := call.Lparen + 1
	openingLine := source.file.Line(call.Lparen)

	if firstVariadic > 0 {
		start = call.Args[firstVariadic-1].End()
		if source.file.Line(start-1) != openingLine {
			return analysis.TextEdit{}, false
		}

		slicePrefix = ", " + slicePrefix
	}

	end := call.Args[firstVariadic].Pos()

	prefix := source.text(source.file.LineStart(openingLine), start)
	if source.hasComment(start, end) || utf8.RuneCount(prefix)+utf8.RuneCountInString(slicePrefix)-1 > styleMaxLineLength {
		return analysis.TextEdit{}, false
	}

	return analysis.TextEdit{Pos: start, End: end, NewText: []byte(slicePrefix)}, true
}

func wrapCallEnd(source styleSource, closing token.Pos, lastEnd token.Pos, sliceEnd string) []analysis.TextEdit {
	var edits []analysis.TextEdit
	var suffix string

	if !hasTrailingComma(source.text(lastEnd, closing)) {
		if lastEnd == closing {
			suffix = ","
		} else {
			edits = append(edits, analysis.TextEdit{Pos: lastEnd, End: lastEnd, NewText: []byte(",")})
		}
	}

	if source.file.Line(lastEnd-1) == source.file.Line(closing) {
		suffix += "\n"
	}

	suffix += sliceEnd

	if suffix != "" {
		edits = append(edits, analysis.TextEdit{Pos: closing, End: closing, NewText: []byte(suffix)})
	}

	return edits
}

func validCallArgLayout(file *token.File, call *ast.CallExpr) bool {
	previousLine, closingLine := file.Line(call.Lparen), file.Line(call.Rparen)
	if previousLine == closingLine || callHasBoundaryLiteral(file, call, previousLine, closingLine) {
		return true
	}

	if nested := boundaryNestedCall(file, call, previousLine, closingLine); nested != nil {
		return callHasBoundaryLiteral(file, nested, previousLine, closingLine) ||
			callHasSeparateParenLines(file, nested, previousLine, closingLine)
	}

	for _, arg := range call.Args {
		if file.Line(arg.Pos()) == previousLine {
			return false
		}

		previousLine = file.Line(arg.End() - 1)
	}

	return previousLine < closingLine
}

func boundaryNestedCall(file *token.File, call *ast.CallExpr, openingLine int, closingLine int) *ast.CallExpr {
	nested, ok := call.Args[len(call.Args)-1].(*ast.CallExpr)
	if ok && file.Line(nested.Pos()) == openingLine && file.Line(nested.Rparen) == closingLine {
		return nested
	}

	return nil
}

func callHasSeparateParenLines(file *token.File, call *ast.CallExpr, openingLine int, closingLine int) bool {
	return len(call.Args) > 1 && file.Line(call.Lparen) == openingLine &&
		file.Line(call.Args[0].Pos()) > openingLine &&
		file.Line(call.Args[len(call.Args)-1].End()-1) < closingLine
}

func callHasBoundaryLiteral(file *token.File, call *ast.CallExpr, openingLine int, closingLine int) bool {
	if len(call.Args) == 0 {
		return false
	}

	last := len(call.Args) - 1
	if literal, ok := call.Args[last].(*ast.FuncLit); ok {
		return file.Line(literal.Pos()) == openingLine && file.Line(literal.Body.Rbrace) == closingLine
	}

	if last > 0 && call.Ellipsis.IsValid() && file.Line(call.Args[last].Pos()) == closingLine {
		last--
	}

	literal, ok := call.Args[last].(*ast.CompositeLit)

	return ok && file.Line(literal.Pos()) == openingLine && file.Line(literal.Rbrace) == closingLine
}
