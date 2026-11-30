package linters

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/scanner"
	"go/token"
	"go/types"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("methodorder", NewMethodOrder)
}

// MethodOrderPlugin orders receiver types, callers, and private helpers.
type MethodOrderPlugin struct{}

func NewMethodOrder(_ any) (register.LinterPlugin, error) {
	return &MethodOrderPlugin{}, nil
}

func (p *MethodOrderPlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (p *MethodOrderPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "methodorder",
		Doc:  "reports methods before their receiver type and private helpers before their sole caller in the same file",
		Run:  runMethodOrder,
	}}, nil
}

func runMethodOrder(pass *analysis.Pass) (any, error) {
	var err error
	var source styleSource

	users := methodOrderUsers(pass)
	for _, file := range pass.Files {
		if ast.IsGenerated(file) {
			continue
		}

		if source, err = newStyleSource(pass, file); err != nil {
			return nil, err
		}

		reportMethodOrder(pass, file, source, users)
	}

	return nil, nil
}

type methodOrderConstraint struct {
	after   ast.Decl
	message string
}

func reportMethodOrder(pass *analysis.Pass, file *ast.File, source styleSource, users map[*types.Func]map[*ast.FuncDecl]bool) {
	receivers := receiverTypeDeclarations(file)
	constraints := make(map[ast.Decl][]methodOrderConstraint)

	for _, decl := range file.Decls {
		if method, ok := decl.(*ast.FuncDecl); ok {
			if constraint := methodOrderReceiver(method, receivers); constraint.after != nil {
				constraints[decl] = append(constraints[decl], constraint)
			}

			if constraint := methodOrderCaller(pass, file, method, users); constraint.after != nil {
				constraints[decl] = append(constraints[decl], constraint)
			}
		}
	}

	edits := reorderMethods(source, file.Decls, constraints)
	for _, decl := range file.Decls {
		for _, constraint := range constraints[decl] {
			if decl.Pos() < constraint.after.Pos() {
				reportStyleFix(pass, decl.(*ast.FuncDecl).Name.Pos(), constraint.message, edits)
			}
		}
	}
}

func methodOrderReceiver(method *ast.FuncDecl, receivers map[string]*ast.GenDecl) methodOrderConstraint {
	if method.Recv == nil || len(method.Recv.List) != 1 {
		return methodOrderConstraint{}
	}

	receiver := methodOrderName(method.Recv.List[0].Type)
	if receiver == nil {
		return methodOrderConstraint{}
	}

	if decl := receivers[receiver.Name]; decl != nil {
		return methodOrderConstraint{
			after:   decl,
			message: fmt.Sprintf("method %s must be declared after receiver type %s in the same file", method.Name.Name, receiver.Name),
		}
	}

	return methodOrderConstraint{}
}

func methodOrderCaller(pass *analysis.Pass, file *ast.File, method *ast.FuncDecl, users map[*types.Func]map[*ast.FuncDecl]bool) methodOrderConstraint {
	obj, _ := pass.TypesInfo.Defs[method.Name].(*types.Func)
	if obj == nil || obj.Exported() {
		return methodOrderConstraint{}
	}

	caller := methodOrderSoleCaller(pass, users, obj)
	if caller != nil && file.Pos() <= caller.Pos() && caller.End() <= file.End() {
		kind := "function"
		if method.Recv != nil {
			kind = "method"
		}

		return methodOrderConstraint{
			after:   caller,
			message: fmt.Sprintf("%s %s is used only by %s; declare it after %s in the same file", kind, method.Name.Name, caller.Name.Name, caller.Name.Name),
		}
	}

	return methodOrderConstraint{}
}

func reorderMethods(source styleSource, declarations []ast.Decl, constraints map[ast.Decl][]methodOrderConstraint) []analysis.TextEdit {
	var plan methodOrderPlan
	plan.destinations = make(map[ast.Decl]ast.Decl)
	plan.moves = make(map[ast.Decl][]ast.Decl)

	for _, decl := range declarations {
		plan.destination(decl, constraints)
	}

	var edits []analysis.TextEdit
	for _, decl := range declarations {
		if moves := plan.moves[decl]; len(moves) != 0 {
			group := methodMoveEdits(source, decl, moves)
			if len(group) == 0 {
				return nil
			}

			edits = append(edits, group...)
		}
	}

	return edits
}

type methodOrderPlan struct {
	destinations map[ast.Decl]ast.Decl
	moves        map[ast.Decl][]ast.Decl
}

func (p methodOrderPlan) destination(decl ast.Decl, constraints map[ast.Decl][]methodOrderConstraint) ast.Decl {
	if destination := p.destinations[decl]; destination != nil {
		return destination
	}

	destination := decl
	for _, constraint := range constraints[decl] {
		if anchor := p.destination(constraint.after, constraints); anchor.Pos() > destination.Pos() {
			destination = anchor
		}
	}

	if destination != decl {
		p.moves[destination] = append(p.moves[destination], decl)
	}

	p.destinations[decl] = destination

	return destination
}

func methodMoveEdits(source styleSource, anchor ast.Decl, moves []ast.Decl) []analysis.TextEdit {
	var replacement bytes.Buffer
	var edits []analysis.TextEdit

	end := methodLineEnd(source, anchor)
	if end == token.NoPos {
		return nil
	}

	for _, decl := range moves {
		method := decl.(*ast.FuncDecl)
		start := method.Pos()

		if method.Doc != nil {
			start = method.Doc.Pos()
		}

		line := source.file.LineStart(source.file.Line(start))
		if len(bytes.TrimSpace(source.text(line, start))) != 0 {
			return nil
		}

		last := methodLineEnd(source, method)
		if last == token.NoPos || methodHasDirective(source, start, last) {
			return nil
		}

		replacement.WriteByte('\n')
		replacement.Write(bytes.TrimRight(source.text(line, last), "\r\n"))
		replacement.WriteByte('\n')
		edits = append(edits, analysis.TextEdit{Pos: line, End: last})
	}

	return append(edits, analysis.TextEdit{Pos: end, End: end, NewText: replacement.Bytes()})
}

func methodLineEnd(source styleSource, decl ast.Decl) token.Pos {
	end := source.nextLine(decl.End() - 1)
	tail := source.text(decl.End(), end)
	var lexer scanner.Scanner
	lexer.Init(token.NewFileSet().AddFile("", -1, len(tail)), tail, nil, 0)

	if _, kind, _ := lexer.Scan(); kind == token.EOF && lexer.ErrorCount == 0 {
		return end
	}

	return token.NoPos
}

func methodHasDirective(source styleSource, start token.Pos, end token.Pos) bool {
	for _, group := range source.comments {
		if start <= group.Pos() && group.Pos() < end {
			for _, comment := range group.List {
				if strings.HasPrefix(comment.Text, "//go:") || strings.HasPrefix(comment.Text, "//line ") || strings.HasPrefix(comment.Text, "/*line ") {
					return true
				}
			}
		}
	}

	return false
}

// Include generated files when counting users. Test references do not establish
// production ownership, but still count for helpers declared in test files.
func methodOrderUsers(pass *analysis.Pass) map[*types.Func]map[*ast.FuncDecl]bool {
	users := make(map[*types.Func]map[*ast.FuncDecl]bool)
	for _, file := range pass.Files {
		testFile := methodOrderTestFile(pass, file.Pos())
		for _, decl := range file.Decls {
			collectMethodOrderUsers(pass, decl, testFile, users)
		}
	}

	return users
}

func collectMethodOrderUsers(pass *analysis.Pass, decl ast.Decl, testFile bool, users map[*types.Func]map[*ast.FuncDecl]bool) {
	caller, _ := decl.(*ast.FuncDecl)
	ast.Inspect(decl, func(node ast.Node) bool {
		var ok bool
		var id *ast.Ident
		var obj *types.Func

		if id, ok = node.(*ast.Ident); !ok {
			return true
		}

		if obj, ok = pass.TypesInfo.Uses[id].(*types.Func); !ok {
			return true
		}

		obj = obj.Origin()
		if testFile && !methodOrderTestFile(pass, obj.Pos()) {
			return true
		}

		// Recursion does not introduce another user.
		if caller != nil && pass.TypesInfo.Defs[caller.Name] == obj {
			return true
		}

		if users[obj] == nil {
			users[obj] = make(map[*ast.FuncDecl]bool)
		}

		users[obj][caller] = true

		return true
	})
}

func methodOrderTestFile(pass *analysis.Pass, pos token.Pos) bool {
	return strings.HasSuffix(pass.Fset.PositionFor(pos, false).Filename, "_test.go")
}

// Cycles cannot satisfy caller-before-helper ordering, so leave them alone.
func methodOrderSoleCaller(pass *analysis.Pass, users map[*types.Func]map[*ast.FuncDecl]bool, obj *types.Func) *ast.FuncDecl {
	var first *ast.FuncDecl
	seen := make(map[*types.Func]bool)

	for obj != nil && len(users[obj]) == 1 {
		if seen[obj] {
			return nil
		}

		seen[obj] = true

		var caller *ast.FuncDecl
		for user := range users[obj] {
			caller = user
		}

		if caller == nil {
			break
		}

		if first == nil {
			first = caller
		}

		obj, _ = pass.TypesInfo.Defs[caller.Name].(*types.Func)
	}

	return first
}

func receiverTypeDeclarations(file *ast.File) map[string]*ast.GenDecl {
	types := make(map[string]*ast.GenDecl)
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}

		for _, spec := range gen.Specs {
			typ := spec.(*ast.TypeSpec)
			types[typ.Name.Name] = gen
		}
	}

	return types
}

func methodOrderName(expr ast.Expr) *ast.Ident {
	switch expr := ast.Unparen(expr).(type) {
	case *ast.Ident:
		return expr
	case *ast.StarExpr:
		return methodOrderName(expr.X)
	case *ast.IndexExpr:
		return methodOrderName(expr.X)
	case *ast.IndexListExpr:
		return methodOrderName(expr.X)
	default:
		return nil
	}
}
