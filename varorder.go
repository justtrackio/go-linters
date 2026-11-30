package linters

import (
	"go/ast"
	"go/token"
	"slices"
	"sort"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("varorder", NewVarOrder)
}

// VarOrderPlugin orders opening declarations and puts ok and err first among local vars.
type VarOrderPlugin struct{}

func NewVarOrder(_ any) (register.LinterPlugin, error) {
	return &VarOrderPlugin{}, nil
}

func (p *VarOrderPlugin) GetLoadMode() string {
	return register.LoadModeSyntax
}

func (p *VarOrderPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "varorder",
		Doc:  "orders opening const and var declarations and puts ok first and err next among local vars",
		Run:  runVarOrder,
	}}, nil
}

func runVarOrder(pass *analysis.Pass) (any, error) {
	var err error
	var source styleSource

	for _, file := range pass.Files {
		if ast.IsGenerated(file) {
			continue
		}

		if source, err = newStyleSource(pass, file); err != nil {
			return nil, err
		}

		ast.PreorderStack(file, nil, func(node ast.Node, stack []ast.Node) bool {
			switch node := node.(type) {
			case *ast.BlockStmt:
				start := 0
				switch stack[len(stack)-1].(type) {
				case *ast.FuncDecl, *ast.FuncLit:
					start = reportOpeningDeclarations(pass, source, node.List)
				}

				reportVarOrder(pass, source, node.List[start:])
			case *ast.CaseClause:
				reportVarOrder(pass, source, node.Body)
			case *ast.CommClause:
				reportVarOrder(pass, source, node.Body)
			}

			return true
		})
	}

	return nil, nil
}

func reportOpeningDeclarations(pass *analysis.Pass, source styleSource, statements []ast.Stmt) int {
	var constants, variables []*ast.GenDecl
	var misplaced *ast.GenDecl

	for _, statement := range statements {
		group := localDeclaration(statement)
		if group == nil || (group.Tok != token.CONST && group.Tok != token.VAR) {
			break
		}

		if group.Tok == token.VAR {
			variables = append(variables, group)
		} else {
			constants = append(constants, group)
			if misplaced == nil && len(variables) != 0 {
				misplaced = group
			}
		}
	}

	opening := len(constants) + len(variables)
	if len(variables) != 0 && opening < len(statements) {
		reportDeclarationSpacing(pass, source, statements[opening-1].End(), statements[opening].Pos(), false, "put one blank line after the opening var declarations")
	}

	allowAdjacent := singleLineDeclaration(source.file, constants) && singleLineDeclaration(source.file, variables)
	if misplaced != nil {
		edits := reorderOpeningDeclarations(source, constants, variables, allowAdjacent)
		reportStyleFix(pass, misplaced.Pos(), "const declarations must come before var declarations at the start of a function", edits)

		if len(edits) != 0 {
			// The same edit also orders the variables in this section.
			return opening
		}
	} else if len(constants) != 0 && len(variables) != 0 {
		reportDeclarationSpacing(
			pass,
			source,
			constants[len(constants)-1].End(),
			variables[0].Pos(),
			allowAdjacent,
			"put one blank line between const and var declarations at the start of a function",
		)
	}

	return 0
}

func singleLineDeclaration(file *token.File, groups []*ast.GenDecl) bool {
	if len(groups) != 1 {
		return false
	}

	group := groups[0]

	return len(group.Specs) == 1 && len(group.Specs[0].(*ast.ValueSpec).Names) == 1 &&
		file.PositionFor(group.Pos(), false).Line == file.PositionFor(group.End()-1, false).Line
}

func reportDeclarationSpacing(pass *analysis.Pass, source styleSource, previousEnd token.Pos, nextStart token.Pos, allowAdjacent bool, message string) {
	start, end, blankLines, hasComments := declarationGap(source, previousEnd, nextStart)
	if blankLines == 1 || (allowAdjacent && blankLines == 0) {
		return
	}

	if hasComments {
		reportStyleFix(pass, nextStart, message, nil)

		return
	}

	newText := "\n\n"
	startLine := source.file.PositionFor(start, false).Line

	endLine := source.file.PositionFor(end, false).Line
	if startLine == endLine {
		start = end
	} else {
		// Keep the declaration's newline available to fixes that append variables.
		start = source.file.LineStart(startLine + 1)
		end = source.file.LineStart(endLine)
		newText = "\n"
	}

	edits := []analysis.TextEdit{{Pos: start, End: end, NewText: []byte(newText)}}
	reportStyleFix(pass, nextStart, message, edits)
}

func declarationGap(source styleSource, start token.Pos, end token.Pos) (gapStart token.Pos, gapEnd token.Pos, blankLines int, hasComments bool) {
	var ok bool
	var offset int

	first := sort.Search(len(source.comments), func(index int) bool {
		return source.comments[index].Pos() >= start
	})
	line := source.file.PositionFor(start, false).Line
	endLine := source.file.PositionFor(end, false).Line

	for _, comment := range source.comments[first:] {
		if comment.Pos() >= end {
			break
		}

		last := comment.List[len(comment.List)-1]

		if offset, ok = inlineCommentEnd(source.data, source.file.Offset(last.Pos()), source.file.Offset(end)); !ok {
			return start, end, 0, true
		}

		physicalEnd := source.file.Pos(offset)
		commentStart := source.file.PositionFor(comment.Pos(), false).Line
		commentEnd := source.file.PositionFor(physicalEnd-1, false).Line

		if !hasComments && commentStart == line {
			start = physicalEnd
		} else {
			blankLines += max(0, commentStart-line-1)
			if endLine-commentEnd <= 1 {
				return start, comment.Pos(), blankLines, hasComments
			}

			hasComments = true
		}

		line = commentEnd
	}

	return start, end, blankLines + max(0, endLine-line-1), hasComments
}

func reorderOpeningDeclarations(source styleSource, constants []*ast.GenDecl, variables []*ast.GenDecl, allowAdjacent bool) []analysis.TextEdit {
	start := min(constants[0].Pos(), variables[0].Pos())

	end := max(constants[len(constants)-1].End(), variables[len(variables)-1].End())
	if declarationRangeHasComments(source, start, end) || !openingDeclarationsCanMove(slices.Concat(constants, variables)) {
		return nil
	}

	lines := make([]string, 0, len(constants)+len(variables)+1)
	for _, group := range constants {
		lines = append(lines, string(source.text(group.Pos(), group.End())))
	}

	if !allowAdjacent {
		lines = append(lines, "")
	}

	if len(misorderedVars(variables)) != 0 {
		ordered := orderedVarText(source, variables)
		if ordered == "" {
			return nil
		}

		lines = append(lines, ordered)
	} else {
		for _, group := range variables {
			lines = append(lines, string(source.text(group.Pos(), group.End())))
		}
	}

	return []analysis.TextEdit{{Pos: start, End: end, NewText: []byte(strings.Join(lines, "\n"))}}
}

func openingDeclarationsCanMove(declarations []*ast.GenDecl) bool {
	// A name in a declaration can change what it refers to if the two declarations cross.
	declared := make(map[string]*ast.GenDecl)
	for _, group := range declarations {
		for _, spec := range group.Specs {
			for _, name := range spec.(*ast.ValueSpec).Names {
				declared[name.Name] = group
			}
		}
	}

	delete(declared, "_")

	for _, group := range declarations {
		for node := range ast.Preorder(group) {
			switch node := node.(type) {
			case *ast.FuncLit:
				// The closure can have its own fix inside the declaration.
				return false
			case *ast.Ident:
				if constVarDeclarationsCross(group, declared[node.Name]) {
					return false
				}
			}
		}
	}

	return true
}

func constVarDeclarationsCross(first *ast.GenDecl, second *ast.GenDecl) bool {
	if second == nil {
		return false
	}

	if second.Pos() < first.Pos() {
		first, second = second, first
	}

	return first.Tok == token.VAR && second.Tok == token.CONST
}

func reportVarOrder(pass *analysis.Pass, source styleSource, statements []ast.Stmt) {
	var declarations []*ast.GenDecl
	for _, statement := range statements {
		if group := localDeclaration(statement); group != nil && group.Tok == token.VAR {
			declarations = append(declarations, group)
		} else {
			reportVarRun(pass, source, declarations)
			declarations = declarations[:0]
		}
	}

	reportVarRun(pass, source, declarations)
}

func localDeclaration(statement ast.Stmt) *ast.GenDecl {
	if decl, ok := statement.(*ast.DeclStmt); ok {
		group, _ := decl.Decl.(*ast.GenDecl)

		return group
	}

	return nil
}

func reportVarRun(pass *analysis.Pass, source styleSource, declarations []*ast.GenDecl) {
	violations := misorderedVars(declarations)
	if len(violations) != 0 {
		edits := reorderVarRun(source, declarations)
		for _, pos := range violations {
			reportStyleFix(pass, pos, "var declarations must put ok first, then err, then other variables", edits)
		}
	}
}

func misorderedVars(declarations []*ast.GenDecl) []token.Pos {
	var violations []token.Pos
	priority := 0

	for _, group := range declarations {
		for _, spec := range group.Specs {
			for _, name := range spec.(*ast.ValueSpec).Names {
				current := varPriority(name.Name)
				if current < priority {
					violations = append(violations, name.Pos())
				}

				priority = max(priority, current)
			}
		}
	}

	return violations
}

func reorderVarRun(source styleSource, declarations []*ast.GenDecl) []analysis.TextEdit {
	start := declarations[0].Pos()
	end := declarations[len(declarations)-1].End()

	if declarationRangeHasComments(source, start, end) {
		return nil
	}

	replacement := orderedVarText(source, declarations)
	if replacement == "" {
		return nil
	}

	return []analysis.TextEdit{{Pos: start, End: end, NewText: []byte(replacement)}}
}

func declarationRangeHasComments(source styleSource, start token.Pos, end token.Pos) bool {
	firstLine := source.file.Line(start)

	return source.hasComment(source.file.LineStart(max(1, firstLine-1)), source.nextLine(end-1))
}

func orderedVarText(source styleSource, declarations []*ast.GenDecl) string {
	declared := make(map[string]bool)
	grouped := false

	for _, group := range declarations {
		grouped = grouped || group.Lparen.IsValid()
		for _, spec := range group.Specs {
			value := spec.(*ast.ValueSpec)
			if len(value.Values) != 0 || value.Type == nil {
				return ""
			}

			for _, name := range value.Names {
				declared[name.Name] = true
			}
		}
	}

	lines := orderedVarLines(source, declarations, declared)
	if len(lines) == 0 {
		return ""
	}

	replacement := "var " + strings.Join(lines, "\nvar ")
	if grouped {
		replacement = "var (\n" + strings.Join(lines, "\n") + "\n)"
	}

	return replacement
}

func orderedVarLines(source styleSource, declarations []*ast.GenDecl, declared map[string]bool) []string {
	var ordered [3][]string
	for _, group := range declarations {
		for _, spec := range group.Specs {
			value := spec.(*ast.ValueSpec)
			if varTypeUsesDeclaration(value.Type, declared) {
				return nil
			}

			var names [3][]string
			for _, name := range value.Names {
				i := varPriority(name.Name)
				names[i] = append(names[i], name.Name)
			}

			for i, groupNames := range names {
				if len(groupNames) != 0 {
					ordered[i] = append(ordered[i], strings.Join(groupNames, ", ")+" "+string(source.text(value.Type.Pos(), value.Type.End())))
				}
			}
		}
	}

	return append(append(ordered[0], ordered[1]...), ordered[2]...)
}

func varTypeUsesDeclaration(typ ast.Expr, declared map[string]bool) bool {
	for node := range ast.Preorder(typ) {
		if id, ok := node.(*ast.Ident); ok && declared[id.Name] {
			return true
		}
	}

	return false
}
