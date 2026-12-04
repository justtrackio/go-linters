package linters

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("iferrinline", NewIfErrInline)
}

type IfErrInline struct{}

func NewIfErrInline(_ any) (register.LinterPlugin, error) {
	return &IfErrInline{}, nil
}

func (p *IfErrInline) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	plan := newInlineCompilePlanAnalyzer(inlineRule{"iferrinline", checkedError})
	return []*analysis.Analyzer{newIfErrInlineAnalyzer(plan), plan}, nil
}

func newIfErrInlineAnalyzer(plan *analysis.Analyzer) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name:     "iferrinline",
		Doc:      "reports error assignments followed by a non-nil check that can be inlined into the if initializer",
		Run:      func(pass *analysis.Pass) (any, error) { return runInlineCheck(pass, "iferrinline", plan) },
		Requires: []*analysis.Analyzer{plan},
	}
}

func (p *IfErrInline) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

const errorVariableName = "err"

type candidate struct {
	checkName          string
	assign             *ast.AssignStmt
	ifStmt             *ast.IfStmt
	hoistNames         []string
	block              *ast.BlockStmt
	previous           ast.Stmt
	followingCompanion bool
	fnBody             *ast.BlockStmt
}

type declEdit struct {
	pos, end token.Pos
	text     string
}

type inlineDeclEdits struct {
	top        declEdit
	candidates map[*ast.AssignStmt]candidateDeclEdit
}

type candidateDeclEdit struct {
	local        declEdit
	top          bool
	imports      bool
	blocked      bool
	manualReason string
}

// runInlineCheck shares scope preservation and suggested fixes between the
// error and boolean check analyzers.
func runInlineCheck(pass *analysis.Pass, analyzerName string, prerequisite *analysis.Analyzer) (any, error) {
	plan := pass.ResultOf[prerequisite].(*inlineCompilePlan)
	for _, diagnostic := range plan.diagnostics[analyzerName] {
		pass.Report(diagnostic)
	}

	return nil, nil
}

func collectInlineCandidates(pass *analysis.Pass, file *ast.File, checkedVariable func(*analysis.Pass, ast.Expr) *ast.Ident) []candidate {
	var candidates []candidate
	ast.Inspect(file, func(n ast.Node) bool {
		var ok bool
		var block *ast.BlockStmt

		if block, ok = n.(*ast.BlockStmt); !ok {
			return true
		}

		for i := 0; i < len(block.List)-1; i++ {
			if c, ok := matchPattern(pass, file, block, i, checkedVariable); ok {
				if len(c.hoistNames) > 0 {
					c.followingCompanion = adjacentInlineCompanion(pass, file, block, i)
				}

				candidates = append(candidates, c)
			}
		}

		return true
	})

	return candidates
}

func adjacentInlineCompanion(pass *analysis.Pass, file *ast.File, block *ast.BlockStmt, i int) bool {
	if i+3 >= len(block.List) {
		return false
	}

	next, ok := matchPattern(pass, file, block, i+2, checkedError)
	if ok && len(next.hoistNames) > 0 {
		return true
	}

	next, ok = matchPattern(pass, file, block, i+2, checkedOk)
	return ok && len(next.hoistNames) > 0
}

func computeInlineDeclarations(pass *analysis.Pass, file *ast.File, imports map[string]string, usedImportNames map[string]bool, candidates []candidate) map[*ast.BlockStmt]inlineDeclEdits {
	originalImports := maps.Clone(imports)
	hoistByFn := map[*ast.BlockStmt][]int{}

	for idx, c := range candidates {
		if len(c.hoistNames) > 0 && c.fnBody != nil {
			hoistByFn[c.fnBody] = append(hoistByFn[c.fnBody], idx)
		}
	}

	declEditByFn := map[*ast.BlockStmt]inlineDeclEdits{}
	for _, c := range candidates {
		fnBody := c.fnBody
		if _, done := declEditByFn[fnBody]; fnBody == nil || done {
			continue
		}

		idxs := hoistByFn[fnBody]
		functionImports := maps.Clone(imports)
		functionUsedImportNames := maps.Clone(usedImportNames)

		if edit, ok := computeDeclEdit(pass, file, functionImports, originalImports, functionUsedImportNames, candidates, idxs); ok {
			declEditByFn[fnBody] = edit
			maps.Copy(imports, functionImports)
			maps.Copy(usedImportNames, functionUsedImportNames)
		}
	}

	return declEditByFn
}

func reportInlineCandidates(pass *analysis.Pass, analyzerName string, candidates []candidate, declarations map[*ast.BlockStmt]inlineDeclEdits, importEdits []analysis.TextEdit) {
	varBlockEmitted := map[*ast.BlockStmt]bool{}
	for _, c := range candidates {
		diag := analysis.Diagnostic{
			Pos: c.assign.Pos(), End: c.ifStmt.End(),
			Category: analyzerName, Message: inlineCandidateMessage(c),
		}

		if fix, ok := inlineCandidateFix(pass, c, declarations, varBlockEmitted); ok {
			if len(c.hoistNames) > 0 && declarations[c.fnBody].candidates[c.assign].imports {
				fix.TextEdits = append(fix.TextEdits, importEdits...)
				importEdits = nil
			}

			diag.SuggestedFixes = []analysis.SuggestedFix{fix}
		} else if reason := declarations[c.fnBody].candidates[c.assign].manualReason; reason != "" {
			diag.Message += "; manual fix required (" + reason + ")"
		}

		pass.Report(diag)
	}
}

func inlineCandidateMessage(c candidate) string {
	if len(c.hoistNames) == 0 {
		return "if " + c.checkName + " can be inlined into the assignment"
	}

	return "if " + c.checkName + " can be inlined while keeping " + strings.Join(c.hoistNames, ", ") +
		" available after the if by changing := to ="
}

func inlineCandidateFix(pass *analysis.Pass, c candidate, declarations map[*ast.BlockStmt]inlineDeclEdits, emitted map[*ast.BlockStmt]bool) (analysis.SuggestedFix, bool) {
	var ok bool
	var edit inlineDeclEdits

	if len(c.hoistNames) == 0 {
		return buildInlineFix(pass, c.assign, c.ifStmt)
	}

	if edit, ok = declarations[c.fnBody]; !ok {
		return analysis.SuggestedFix{}, false
	}

	candidateEdit := edit.candidates[c.assign]
	if candidateEdit.blocked {
		return analysis.SuggestedFix{}, false
	}

	includeVarBlock := candidateEdit.top && !emitted[c.fnBody]

	fix, ok := buildScopedInlineFix(pass, c, edit, includeVarBlock)
	if ok && includeVarBlock {
		emitted[c.fnBody] = true
	}

	return fix, ok
}

func matchPattern(pass *analysis.Pass, file *ast.File, block *ast.BlockStmt, i int, checkedVariable func(*analysis.Pass, ast.Expr) *ast.Ident) (candidate, bool) {
	var ok bool
	var zero candidate
	var companions []string

	assign, ok := block.List[i].(*ast.AssignStmt)
	if !ok || (assign.Tok != token.DEFINE && assign.Tok != token.ASSIGN) {
		return zero, false
	}

	if len(assign.Rhs) != 1 || len(assign.Lhs) == 0 {
		return zero, false
	}

	ifStmt, ok := block.List[i+1].(*ast.IfStmt)
	if !ok || ifStmt.Init != nil {
		return zero, false
	}

	checked := checkedVariable(pass, ifStmt.Cond)
	if checked == nil {
		return zero, false
	}

	checkName := checked.Name

	if companions, ok = assignmentCompanions(pass, assign, checked); !ok {
		return zero, false
	}

	if pass.Fset.Position(assign.Pos()).Line != pass.Fset.Position(assign.End()).Line {
		return zero, false
	}

	// Plain assignments keep the existing bindings, so inlining does not
	// restrict their scope even when the checked variable or companions are used afterward.
	if assign.Tok == token.ASSIGN {
		return candidate{checkName: checkName, assign: assign, ifStmt: ifStmt}, true
	}

	rest := block.List[i+2:]
	var hoist []string

	for _, name := range companions {
		if usedAfter(rest, name) {
			hoist = append(hoist, name)
		}
	}

	if len(hoist) == 0 && usedAfter(rest, checkName) {
		return zero, false
	}

	c := candidate{
		checkName:  checkName,
		assign:     assign,
		ifStmt:     ifStmt,
		hoistNames: hoist,
		block:      block,
	}

	if i > 0 {
		c.previous = block.List[i-1]
	}

	if len(hoist) == 0 {
		return c, true
	}

	c.fnBody = enclosingFuncBody(file, assign.Pos())
	if c.fnBody == nil {
		return zero, false
	}

	return c, true
}

func assignmentCompanions(pass *analysis.Pass, assign *ast.AssignStmt, checked *ast.Ident) ([]string, bool) {
	var ok bool
	var id *ast.Ident
	var hasCheck bool
	var companions []string

	for _, e := range assign.Lhs {
		if id, ok = e.(*ast.Ident); !ok {
			return nil, false
		}

		switch id.Name {
		case checked.Name:
			if pass.TypesInfo == nil || pass.TypesInfo.ObjectOf(id) == nil || pass.TypesInfo.ObjectOf(id) != pass.TypesInfo.ObjectOf(checked) {
				return nil, false
			}

			hasCheck = true
		case "_":
		default:
			companions = append(companions, id.Name)
		}
	}

	return companions, hasCheck
}

func computeDeclEdit(pass *analysis.Pass, file *ast.File, imports map[string]string, originalImports map[string]string, usedImportNames map[string]bool, candidates []candidate, idxs []int) (inlineDeclEdits, bool) {
	var ok bool
	var newCollected []hoistDeclaration

	if pass.TypesInfo == nil || len(idxs) == 0 {
		return inlineDeclEdits{}, false
	}

	fnBody := candidates[idxs[0]].fnBody
	if fnBody == nil {
		return inlineDeclEdits{}, false
	}

	allNames, topStmts := collectVarContext(fnBody)
	topPos := fnBody.Lbrace + 1
	canPlaceTop := true

	if len(topStmts) > 0 {
		topPos, _, canPlaceTop = hoistInsertionPosition(pass, file, fnBody, topStmts)
	}

	seen := map[string]bool{}

	for name := range allNames {
		seen[name] = true
	}

	for name := range functionScopeNames(file, fnBody) {
		seen[name] = true
	}

	result := inlineDeclEdits{candidates: map[*ast.AssignStmt]candidateDeclEdit{}}

candidateLoop:
	for _, idx := range idxs {
		c := candidates[idx]
		var local []hoistDeclaration
		var candidateTop []hoistDeclaration
		ownObjs := candidateOwnObjs(pass, c.assign)
		candidateImports := maps.Clone(imports)
		candidateUsedImportNames := maps.Clone(usedImportNames)
		qualify := hoistPackageQualifier(pass, candidateImports, candidateUsedImportNames)
		usesNewImport := false
		qualPkgs := func(pkg *types.Package) string {
			alias := qualify(pkg)
			if pkg != nil && pkg != pass.Pkg {
				originalAlias, existed := originalImports[pkg.Path()]
				if !existed || originalAlias != candidateImports[pkg.Path()] {
					usesNewImport = true
				}
			}

			return alias
		}

		for _, expr := range c.assign.Lhs {
			id, isIdent := expr.(*ast.Ident)
			if !isIdent {
				result.candidates[c.assign] = candidateDeclEdit{blocked: true}
				continue candidateLoop
			}

			if id.Name == "_" || pass.TypesInfo.Defs[id] == nil {
				continue
			}

			obj := pass.TypesInfo.Defs[id]

			declType, accessible := accessibleHoistType(obj.Type(), pass.Pkg)
			if !accessible {
				result.candidates[c.assign] = candidateDeclEdit{blocked: true}
				continue candidateLoop
			}

			declaration := hoistDeclaration{
				name: id.Name,
				typ:  types.TypeString(declType, qualPkgs),
			}
			localTypeShadowed := typeReferencesShadowed(pass, file, c.assign.Pos(), declaration.typ, declType)

			isCheckName := id.Name == c.checkName ||
				id.Name == "err" && types.Implements(obj.Type(), types.Universe.Lookup("error").Type().Underlying().(*types.Interface)) ||
				id.Name == "ok" && types.AssignableTo(obj.Type(), types.Typ[types.Bool])
			if (isCheckName || localTypeShadowed) && canPlaceTop && c.block == fnBody && !seen[declaration.name] &&
				!typeReferencesShadowed(pass, file, topPos, declaration.typ, declType) &&
				!hoistWouldShadow(pass, fnBody, id.Name, ownObjs) {
				candidateTop = append(candidateTop, declaration)
			} else {
				if localTypeShadowed {
					result.candidates[c.assign] = candidateDeclEdit{blocked: true}
					continue candidateLoop
				}

				if reason := localDeclarationShadowReason(pass, c.assign, id); reason != "" {
					result.candidates[c.assign] = candidateDeclEdit{
						blocked:      true,
						manualReason: reason,
					}
					continue candidateLoop
				}

				local = append(local, declaration)
			}
		}

		localEdit, rendered := renderLocalDeclarations(pass, c.previous, c.assign, local)
		if !rendered {
			result.candidates[c.assign] = candidateDeclEdit{blocked: true}
			continue
		}

		result.candidates[c.assign] = candidateDeclEdit{
			local:   localEdit,
			top:     len(candidateTop) > 0,
			imports: usesNewImport,
		}

		for _, declaration := range candidateTop {
			seen[declaration.name] = true
			newCollected = append(newCollected, declaration)
		}

		maps.Copy(imports, candidateImports)
		maps.Copy(usedImportNames, candidateUsedImportNames)
	}

	if len(newCollected) == 0 {
		return result, true
	}

	sort.SliceStable(newCollected, func(i, j int) bool {
		return varPriority(newCollected[i].name) < varPriority(newCollected[j].name)
	})

	if result.top, ok = renderHoistDeclarations(pass, file, fnBody, topStmts, newCollected); !ok {
		return inlineDeclEdits{}, false
	}

	return result, true
}

func candidateOwnObjs(pass *analysis.Pass, assign *ast.AssignStmt) map[types.Object]bool {
	var ok bool
	var id *ast.Ident

	objs := map[types.Object]bool{}
	if pass.TypesInfo == nil {
		return objs
	}

	for _, e := range assign.Lhs {
		if id, ok = e.(*ast.Ident); !ok {
			continue
		}

		if obj := pass.TypesInfo.Defs[id]; obj != nil {
			objs[obj] = true
		}
	}

	return objs
}

// hoistWouldShadow reports whether introducing `var name ...` at the top of
// fnBody would change the meaning of an existing reference. Hoisting moves a
// binding from the inner :=' scope (effective after the assignment) to the
// outer function-body scope (effective from the very start of the body), so
// any reference to `name` that originally resolved to a parameter, import,
// or other outer-scope binding would now resolve to the new variable.
func hoistWouldShadow(pass *analysis.Pass, fnBody *ast.BlockStmt, name string, ownObjs map[types.Object]bool) bool {
	if pass.TypesInfo == nil {
		return true
	}

	skipSel := map[*ast.Ident]bool{}
	ast.Inspect(fnBody, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel != nil {
			skipSel[sel.Sel] = true
		}

		return true
	})

	var shadow bool
	ast.Inspect(fnBody, func(n ast.Node) bool {
		if shadow {
			return false
		}

		id, ok := n.(*ast.Ident)
		if !ok || id.Name != name || skipSel[id] {
			return true
		}

		obj := pass.TypesInfo.Uses[id]
		if obj == nil {
			return true
		}

		if ownObjs[obj] {
			return true
		}

		if v, ok := obj.(*types.Var); ok && v.IsField() {
			return true
		}

		if obj.Pos() < fnBody.Pos() || obj.Pos() >= fnBody.End() {
			shadow = true

			return false
		}

		return true
	})

	return shadow
}

// A declaration before the if becomes visible to the assignment right-hand side. A short
// declaration would not expose its new bindings until after the right-hand side runs.
func localDeclarationShadowReason(pass *analysis.Pass, assign *ast.AssignStmt, declared *ast.Ident) string {
	declaredObj := pass.TypesInfo.Defs[declared]
	for _, expr := range assign.Rhs {
		var shadowedObj types.Object
		ast.PreorderStack(expr, nil, func(node ast.Node, stack []ast.Node) bool {
			if shadowedObj != nil {
				return false
			}

			used, ok := node.(*ast.Ident)
			if !ok || used.Name != declared.Name {
				return true
			}

			if len(stack) > 0 {
				if selector, ok := stack[len(stack)-1].(*ast.SelectorExpr); ok && selector.Sel == used {
					return true
				}
			}

			if obj := pass.TypesInfo.Uses[used]; obj != nil && obj != declaredObj {
				if field, ok := obj.(*types.Var); ok && field.IsField() {
					return true
				}

				if obj.Pos() >= assign.Pos() && obj.Pos() < assign.End() {
					return true
				}

				shadowedObj = obj
				return false
			}

			return true
		})

		if shadowedObj != nil {
			if _, ok := shadowedObj.(*types.PkgName); ok {
				return "rename " + declared.Name + " so the right-hand side can still refer to the " + declared.Name + " package"
			}

			return "rename " + declared.Name + " so the right-hand side keeps using its outer binding"
		}
	}

	return ""
}

// A generated type must resolve to the same kinds of names at its insertion
// point. An intervening local variable can hide a package or a named type.
func typeReferencesShadowed(pass *analysis.Pass, file *ast.File, pos token.Pos, typeText string, expected types.Type) bool {
	var err error

	if pass.TypesInfo == nil {
		return false
	}

	fileScope := pass.TypesInfo.Scopes[file]
	if fileScope == nil {
		return false
	}

	var expr ast.Expr
	if expr, err = parser.ParseExpr(typeText); err != nil {
		return false
	}

	scope := fileScope.Innermost(pos)
	if scope == nil {
		scope = fileScope
	}

	expectedNames := unqualifiedTypeNames(expected, pass.Pkg, file)

	shadowed := false
	ast.PreorderStack(expr, nil, func(node ast.Node, stack []ast.Node) bool {
		var ok bool

		if shadowed {
			return false
		}

		var id *ast.Ident
		if id, ok = node.(*ast.Ident); !ok {
			return true
		}

		packageName := false
		if len(stack) > 0 {
			switch parent := stack[len(stack)-1].(type) {
			case *ast.SelectorExpr:
				if parent.Sel == id {
					return true
				}

				packageName = parent.X == id
			case *ast.Field:
				if slices.Contains(parent.Names, id) {
					return true
				}
			}
		}

		_, obj := scope.LookupParent(id.Name, pos)
		if obj == nil {
			return true
		}

		if packageName {
			if _, ok := obj.(*types.PkgName); ok {
				return true
			}
		} else {
			if expectedObj := expectedNames[id.Name]; expectedObj != nil && obj == expectedObj {
				return true
			}

			if expectedNames[id.Name] == nil {
				if _, ok := obj.(*types.TypeName); ok {
					return true
				}
			}
		}

		shadowed = true
		return false
	})

	if shadowed {
		return true
	}

	// Eval may fail for an import that the fix has not inserted yet. The
	// identifier checks above still verify every original named type.
	resolved, err := types.Eval(pass.Fset, pass.Pkg, pos, typeText)
	return err == nil && resolved.IsType() && !types.Identical(resolved.Type, expected)
}

func unqualifiedTypeNames(typ types.Type, current *types.Package, file *ast.File) map[string]types.Object {
	names := map[string]types.Object{}
	seen := map[types.Type]bool{}
	dotImports := map[string]bool{}

	for _, spec := range file.Imports {
		if spec.Name == nil || spec.Name.Name != "." {
			continue
		}

		path, err := strconv.Unquote(spec.Path.Value)
		if err == nil {
			dotImports[path] = true
		}
	}

	record := func(obj *types.TypeName) {
		if obj.Pkg() == current || obj.Pkg() != nil && dotImports[obj.Pkg().Path()] || types.Universe.Lookup(obj.Name()) == obj {
			names[obj.Name()] = obj
		}
	}

	var visit func(types.Type)
	visit = func(typ types.Type) {
		if typ == nil || seen[typ] {
			return
		}

		seen[typ] = true
		switch typ := typ.(type) {
		case *types.Named:
			record(typ.Obj())
			for arg := range typ.TypeArgs().Types() {
				visit(arg)
			}
		case *types.Alias:
			record(typ.Obj())
			if args := typ.TypeArgs(); args != nil {
				for arg := range args.Types() {
					visit(arg)
				}
			}
		case *types.TypeParam:
			names[typ.Obj().Name()] = typ.Obj()
		case *types.Basic:
			if obj, ok := types.Universe.Lookup(typ.Name()).(*types.TypeName); ok {
				record(obj)
			}
		case *types.Pointer:
			visit(typ.Elem())
		case *types.Slice:
			visit(typ.Elem())
		case *types.Array:
			visit(typ.Elem())
		case *types.Map:
			visit(typ.Key())
			visit(typ.Elem())
		case *types.Chan:
			visit(typ.Elem())
		case *types.Signature:
			visit(typ.Params())
			visit(typ.Results())
		case *types.Tuple:
			for v := range typ.Variables() {
				visit(v.Type())
			}
		case *types.Struct:
			for field := range typ.Fields() {
				visit(field.Type())
			}
		case *types.Interface:
			for method := range typ.Methods() {
				visit(method.Type())
			}

			for embedded := range typ.EmbeddedTypes() {
				visit(embedded)
			}
		case *types.Union:
			for term := range typ.Terms() {
				visit(term.Type())
			}
		}
	}
	visit(typ)

	return names
}

type hoistDeclaration struct {
	name string
	typ  string
}

func hoistPackageQualifier(pass *analysis.Pass, imports map[string]string, usedImportNames map[string]bool) types.Qualifier {
	return func(p *types.Package) string {
		if p == nil || p == pass.Pkg {
			return ""
		}

		alias, ok := imports[p.Path()]
		if !ok || alias == "_" {
			alias = p.Name()
			for suffix := 2; usedImportNames[alias] || types.Universe.Lookup(alias) != nil; suffix++ {
				alias = p.Name() + strconv.Itoa(suffix)
			}

			usedImportNames[alias] = true
			imports[p.Path()] = alias

			if alias == p.Name() {
				imports[p.Path()] = ""
			}
		}

		if alias == "." {
			return ""
		}

		if alias == "" {
			return p.Name()
		}

		return alias
	}
}

func renderLocalDeclarations(pass *analysis.Pass, previous ast.Stmt, assign *ast.AssignStmt, declarations []hoistDeclaration) (declEdit, bool) {
	if len(declarations) == 0 {
		return declEdit{pos: assign.Pos()}, true
	}

	if pass.ReadFile == nil {
		return declEdit{}, false
	}

	file := pass.Fset.File(assign.Pos())
	if file == nil {
		return declEdit{}, false
	}

	var source []byte
	var err error

	if source, err = pass.ReadFile(file.Name()); err != nil {
		return declEdit{}, false
	}

	line := file.Line(assign.Pos())
	lineStart := file.LineStart(line)
	start := file.Offset(lineStart)
	end := file.Offset(assign.Pos())

	if start < 0 || end > len(source) || start > end {
		return declEdit{}, false
	}

	indent := source[start:end]
	inline := len(bytes.Trim(indent, " \t")) != 0

	var b strings.Builder
	pos := assign.Pos()

	if !inline {
		pos = lineStart
		for priorLine := line - 1; priorLine > 0; priorLine-- {
			priorStart := file.Offset(file.LineStart(priorLine))

			priorEnd := file.Offset(file.LineStart(priorLine + 1))
			if priorStart < 0 || priorEnd > len(source) || priorStart > priorEnd {
				return declEdit{}, false
			}

			if len(bytes.TrimSpace(source[priorStart:priorEnd])) != 0 {
				break
			}

			pos = file.LineStart(priorLine)
		}

		if pos != lineStart || (previous != nil && file.Line(previous.End()) == line-1) {
			b.WriteByte('\n')
		}

		b.Write(indent)
	}

	for i, declaration := range declarations {
		b.WriteString("var ")
		b.WriteString(declaration.name)
		b.WriteByte(' ')
		b.WriteString(declaration.typ)

		if inline {
			b.WriteString("; ")
		} else {
			b.WriteByte('\n')
			if i < len(declarations)-1 {
				b.Write(indent)
			}
		}
	}

	if !inline {
		b.Write(indent)
	}

	return declEdit{
		pos:  pos,
		text: b.String(),
	}, true
}

func renderHoistDeclarations(pass *analysis.Pass, file *ast.File, fnBody *ast.BlockStmt, topStmts []ast.Stmt, declarations []hoistDeclaration) (declEdit, bool) {
	var ok bool
	var b strings.Builder
	var pos token.Pos
	var atLineStart bool

	if len(topStmts) == 0 {
		for _, declaration := range declarations {
			b.WriteString("\n\tvar ")
			b.WriteString(declaration.name)
			b.WriteByte(' ')
			b.WriteString(declaration.typ)
		}

		b.WriteByte('\n')
		pos := fnBody.Lbrace + 1
		return declEdit{pos: pos, end: pos, text: b.String()}, true
	}

	if pos, atLineStart, ok = hoistInsertionPosition(pass, file, fnBody, topStmts); !ok {
		return declEdit{}, false
	}

	if !atLineStart {
		b.WriteByte('\n')
	}

	for _, declaration := range declarations {
		b.WriteString("\tvar ")
		b.WriteString(declaration.name)
		b.WriteByte(' ')
		b.WriteString(declaration.typ)
		b.WriteByte('\n')
	}

	return declEdit{pos: pos, end: pos, text: b.String()}, true
}

// hoistInsertionPosition leaves the original var prefix and its trailing
// comments untouched. New bindings begin only after its initializers, and
// comments belonging to the next statement stay after the new declarations.
func hoistInsertionPosition(pass *analysis.Pass, file *ast.File, fnBody *ast.BlockStmt, topStmts []ast.Stmt) (token.Pos, bool, bool) {
	pos := topStmts[len(topStmts)-1].End()
	next := fnBody.Rbrace

	if len(topStmts) < len(fnBody.List) {
		next = fnBody.List[len(topStmts)].Pos()
	}

	tokenFile := pass.Fset.File(pos)
	if tokenFile == nil || pass.ReadFile == nil {
		return token.NoPos, false, false
	}

	source, err := pass.ReadFile(tokenFile.Name())
	if err != nil || len(source) != tokenFile.Size() || next < pos || next > tokenFile.Pos(len(source)) {
		return token.NoPos, false, false
	}

	limit := tokenFile.Offset(next)
	lastLine := tokenFile.Line(pos)
	nextLine := tokenFile.Line(next)

	for _, group := range file.Comments {
		if group.Pos() < pos || group.Pos() >= next {
			continue
		}

		var end int
		for _, comment := range group.List {
			var ok bool

			if end, ok = inlineCommentEnd(source, tokenFile.Offset(comment.Pos()), limit); !ok {
				return token.NoPos, false, false
			}
		}

		groupEnd := tokenFile.Pos(end)
		startLine := tokenFile.Line(group.Pos())

		endLine := tokenFile.Line(groupEnd)
		if startLine == lastLine || (startLine == lastLine+1 && endLine+1 < nextLine) {
			pos = groupEnd
			lastLine = endLine
		}
	}

	offset := tokenFile.Offset(pos)
	for offset < limit {
		switch source[offset] {
		case ' ', '\t', '\r', ';':
			offset++
		case '\n':
			return tokenFile.Pos(offset + 1), true, true
		case '/':
			end, ok := inlineCommentEnd(source, offset, limit)
			if !ok {
				return token.NoPos, false, false
			}

			offset = end
		default:
			return token.NoPos, false, false
		}
	}

	return tokenFile.Pos(offset), false, true
}

// inlineCommentEnd uses physical source offsets: ast.Comment.End may fall
// inside a CRLF comment because the parser strips carriage returns from Text.
func inlineCommentEnd(source []byte, offset, limit int) (int, bool) {
	if offset < 0 || offset+1 >= limit || limit > len(source) || source[offset] != '/' {
		return 0, false
	}

	switch source[offset+1] {
	case '/':
		newline := bytes.IndexByte(source[offset+2:limit], '\n')
		if newline >= 0 {
			return offset + newline + 2, true
		}
	case '*':
		end := bytes.Index(source[offset+2:limit], []byte("*/"))
		if end >= 0 {
			return offset + end + 4, true
		}
	}

	return 0, false
}

// accessibleHoistType avoids spelling private imported types in generated declarations.
// Only interfaces preserving the complete public method set are considered; a
// narrower interface could remove methods needed by subsequent statements.
func accessibleHoistType(typ types.Type, current *types.Package) (types.Type, bool) {
	if hoistTypeAccessible(typ, current) {
		return typ, true
	}

	base := types.Unalias(typ)
	if ptr, ok := base.(*types.Pointer); ok {
		base = types.Unalias(ptr.Elem())
	}

	named, ok := base.(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return nil, false
	}

	methods := types.NewMethodSet(typ)
	publicMethods := 0

	for method := range methods.Methods() {
		if method.Obj().Exported() {
			publicMethods++
		}
	}

	if publicMethods == 0 {
		return nil, false
	}

	var replacement types.Type
	scope := named.Obj().Pkg().Scope()

	for _, name := range scope.Names() {
		obj, ok := scope.Lookup(name).(*types.TypeName)
		if !ok || !obj.Exported() || !hoistTypeAccessible(obj.Type(), current) {
			continue
		}

		iface, ok := obj.Type().Underlying().(*types.Interface)
		if !ok || !iface.IsMethodSet() || iface.NumMethods() != publicMethods || !types.Implements(typ, iface) {
			continue
		}

		if replacement != nil && !types.Identical(replacement, obj.Type()) {
			// Multiple public contracts are ambiguous: keep the inferred binding.
			return nil, false
		}

		replacement = obj.Type()
	}

	return replacement, replacement != nil
}

func hoistTypeAccessible(typ types.Type, current *types.Package) bool {
	// Parsing the rendered type also covers nested pointers, containers,
	// function signatures, aliases, and generic type arguments.
	expr, err := parser.ParseExpr(types.TypeString(typ, func(pkg *types.Package) string {
		if pkg == current {
			return ""
		}

		return "external"
	}))
	if err != nil {
		return false
	}

	accessible := true
	ast.Inspect(expr, func(node ast.Node) bool {
		if selector, ok := node.(*ast.SelectorExpr); ok && !selector.Sel.IsExported() {
			accessible = false
		}

		return accessible
	})

	return accessible
}

func collectVarContext(fnBody *ast.BlockStmt) (allNames map[string]bool, topStmts []ast.Stmt) {
	var ok bool
	var decl *ast.DeclStmt
	var vs *ast.ValueSpec

	allNames = map[string]bool{}

	for _, stmt := range fnBody.List {
		if decl, ok = stmt.(*ast.DeclStmt); !ok {
			continue
		}

		gen, ok := decl.Decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}

		for _, spec := range gen.Specs {
			if vs, ok = spec.(*ast.ValueSpec); !ok {
				continue
			}

			for _, n := range vs.Names {
				allNames[n.Name] = true
			}
		}
	}

	for _, stmt := range fnBody.List {
		if decl, ok = stmt.(*ast.DeclStmt); !ok {
			break
		}

		gen, ok := decl.Decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			break
		}

		topStmts = append(topStmts, stmt)
	}

	return
}

func buildInlineFix(pass *analysis.Pass, assign *ast.AssignStmt, ifStmt *ast.IfStmt) (analysis.SuggestedFix, bool) {
	var err error
	var src []byte

	if pass.ReadFile == nil {
		return analysis.SuggestedFix{}, false
	}

	filename := pass.Fset.Position(assign.Pos()).Filename

	if src, err = pass.ReadFile(filename); err != nil {
		return analysis.SuggestedFix{}, false
	}

	startOff := pass.Fset.Position(assign.Pos()).Offset

	endOff := pass.Fset.Position(assign.End()).Offset
	if startOff < 0 || endOff > len(src) || startOff >= endOff {
		return analysis.SuggestedFix{}, false
	}

	assignText := append([]byte(nil), src[startOff:endOff]...)
	assignText = append(assignText, []byte("; ")...)

	return analysis.SuggestedFix{
		Message: "inline assignment into the if statement",
		TextEdits: []analysis.TextEdit{
			{Pos: assign.Pos(), End: ifStmt.Pos()},
			{Pos: ifStmt.Cond.Pos(), End: ifStmt.Cond.Pos(), NewText: assignText},
		},
	}, true
}

func buildScopedInlineFix(pass *analysis.Pass, c candidate, edit inlineDeclEdits, includeVarBlock bool) (analysis.SuggestedFix, bool) {
	var err error
	var src []byte

	if pass.ReadFile == nil {
		return analysis.SuggestedFix{}, false
	}

	filename := pass.Fset.Position(c.assign.Pos()).Filename

	if src, err = pass.ReadFile(filename); err != nil {
		return analysis.SuggestedFix{}, false
	}

	startOff := pass.Fset.Position(c.assign.Pos()).Offset
	tokOff := pass.Fset.Position(c.assign.TokPos).Offset

	endOff := pass.Fset.Position(c.assign.End()).Offset

	ifOff := pass.Fset.Position(c.ifStmt.Pos()).Offset
	if startOff < 0 || ifOff > len(src) || endOff > ifOff || tokOff+2 > endOff || tokOff < startOff {
		return analysis.SuggestedFix{}, false
	}

	lhsText := src[startOff:tokOff]
	rhsText := src[tokOff+2 : endOff]

	insert := make([]byte, 0, len(lhsText)+1+len(rhsText)+2)
	insert = append(insert, lhsText...)
	insert = append(insert, '=')
	insert = append(insert, rhsText...)
	insert = append(insert, []byte("; ")...)

	edits := make([]analysis.TextEdit, 0, 8)
	if includeVarBlock && edit.top.text != "" {
		edits = append(edits, analysis.TextEdit{
			Pos:     edit.top.pos,
			End:     edit.top.end,
			NewText: []byte(edit.top.text),
		})
	}

	localEdit := edit.candidates[c.assign].local
	localText := []byte(localEdit.text)

	between := bytes.TrimLeft(src[endOff:ifOff], " \t\r\n")
	if len(bytes.TrimSpace(between)) > 0 {
		localText = append(localText, between...)
	}

	edits = append(edits,
		analysis.TextEdit{
			Pos:     localEdit.pos,
			End:     c.ifStmt.Pos(),
			NewText: localText,
		},
		analysis.TextEdit{
			Pos:     c.ifStmt.Cond.Pos(),
			End:     c.ifStmt.Cond.Pos(),
			NewText: insert,
		},
	)

	if !c.followingCompanion {
		edits = append(edits, analysis.TextEdit{
			Pos:     c.ifStmt.End(),
			End:     c.ifStmt.End(),
			NewText: []byte("\n"),
		})
	}

	return analysis.SuggestedFix{
		Message:   "declare variables and inline assignment",
		TextEdits: edits,
	}, true
}

func checkedError(pass *analysis.Pass, expr ast.Expr) *ast.Ident {
	bin, ok := expr.(*ast.BinaryExpr)
	if !ok || bin.Op != token.NEQ {
		return nil
	}

	x, xok := bin.X.(*ast.Ident)

	y, yok := bin.Y.(*ast.Ident)
	if !xok || !yok || pass.TypesInfo == nil {
		return nil
	}

	if pass.TypesInfo.ObjectOf(y) != types.Universe.Lookup("nil") {
		return nil
	}

	obj, ok := pass.TypesInfo.ObjectOf(x).(*types.Var)
	if !ok || !types.Implements(obj.Type(), types.Universe.Lookup("error").Type().Underlying().(*types.Interface)) {
		return nil
	}

	return x
}

func buildImportMap(file *ast.File) map[string]string {
	var err error
	var path string

	m := make(map[string]string, len(file.Imports))
	for _, imp := range file.Imports {
		if path, err = strconv.Unquote(imp.Path.Value); err != nil {
			continue
		}

		alias := ""
		if imp.Name != nil {
			alias = imp.Name.Name
		}

		m[path] = alias
	}

	return m
}

// functionScopeNames returns names declared at the function-body scope of
// fnBody — i.e. receiver, parameters, and named return values. Per the Go
// spec, these share a block with the function body, so introducing a `var X`
// at the top of the body for any of those names would be a redeclaration.
func functionScopeNames(file *ast.File, fnBody *ast.BlockStmt) map[string]bool {
	names := map[string]bool{}
	var (
		recv   *ast.FieldList
		fnType *ast.FuncType
		found  bool
	)
	ast.Inspect(file, func(n ast.Node) bool {
		if found {
			return false
		}

		switch x := n.(type) {
		case *ast.FuncDecl:
			if x.Body == fnBody {
				recv = x.Recv
				fnType = x.Type
				found = true

				return false
			}
		case *ast.FuncLit:
			if x.Body == fnBody {
				fnType = x.Type
				found = true

				return false
			}
		}

		return true
	})
	addFunctionFieldNames(names, recv)

	if fnType != nil {
		addFunctionFieldNames(names, fnType.Params)
		addFunctionFieldNames(names, fnType.Results)
	}

	return names
}

func addFunctionFieldNames(names map[string]bool, list *ast.FieldList) {
	if list == nil {
		return
	}

	for _, field := range list.List {
		for _, ident := range field.Names {
			if ident.Name != "" && ident.Name != "_" {
				names[ident.Name] = true
			}
		}
	}
}

func enclosingFuncBody(file *ast.File, pos token.Pos) *ast.BlockStmt {
	var result *ast.BlockStmt
	ast.Inspect(file, func(n ast.Node) bool {
		var body *ast.BlockStmt
		switch x := n.(type) {
		case *ast.FuncDecl:
			body = x.Body
		case *ast.FuncLit:
			body = x.Body
		default:
			return true
		}

		if body == nil {
			return true
		}

		if body.Pos() <= pos && pos < body.End() {
			result = body

			return true
		}

		return false
	})

	return result
}

func varPriority(name string) int {
	switch name {
	case "ok":
		return 0
	case errorVariableName:
		return 1
	default:
		return 2
	}
}

func usedAfter(stmts []ast.Stmt, name string) bool {
	for _, s := range stmts {
		var found bool
		ast.Inspect(s, func(n ast.Node) bool {
			if ident, ok := n.(*ast.Ident); ok && ident.Name == name {
				found = true

				return false
			}

			return true
		})

		if found {
			return true
		}
	}

	return false
}

// Reserve identifiers throughout the file so new package qualifiers cannot
// shadow existing bindings or be shadowed at a generated declaration.
func collectUsedNamesInFile(file *ast.File) map[string]bool {
	names := map[string]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			names[id.Name] = true
		}

		return true
	})

	return names
}

func buildImportEdits(file *ast.File, original, updated map[string]string) []analysis.TextEdit {
	var edits []analysis.TextEdit
	var paths []string

	for path, alias := range updated {
		old, exists := original[path]
		if !exists {
			paths = append(paths, path)

			continue
		}

		if old == "_" && alias != old {
			edits = append(edits, importAliasEdits(file, path, alias)...)
		}
	}

	sort.Strings(paths)
	if len(paths) == 0 {
		return edits
	}

	return append(edits, importAdditionEdits(file, paths, updated)...)
}

func importAliasEdits(file *ast.File, path, alias string) []analysis.TextEdit {
	var edits []analysis.TextEdit
	for _, imp := range file.Imports {
		if imp.Path.Value == strconv.Quote(path) {
			edits = append(edits, analysis.TextEdit{Pos: imp.Name.Pos(), End: imp.Name.End(), NewText: []byte(alias)})
		}
	}

	return edits
}

func importAdditionEdits(file *ast.File, paths []string, updated map[string]string) []analysis.TextEdit {
	var additions strings.Builder
	for _, path := range paths {
		additions.WriteString("\n" + importText(path, updated[path]))
	}

	additions.WriteString("\n")
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.IMPORT {
			continue
		}

		// Keep cgo's import and its preamble together in their own declaration.
		if isCgoImport(gen) {
			continue
		}

		if gen.Lparen.IsValid() {
			return groupedImportEdits(gen, paths, updated)
		}

		spec := gen.Specs[0].(*ast.ImportSpec)
		end := importSpecEnd(spec)

		return []analysis.TextEdit{
			{Pos: spec.Pos(), End: spec.Pos(), NewText: []byte("(" + additions.String())},
			{Pos: end, End: end, NewText: []byte("\n)")},
		}
	}

	return []analysis.TextEdit{{Pos: file.Name.End(), End: file.Name.End(), NewText: []byte("\n\nimport (" + additions.String() + ")")}}
}

func isCgoImport(gen *ast.GenDecl) bool {
	for _, spec := range gen.Specs {
		if spec.(*ast.ImportSpec).Path.Value == strconv.Quote("C") {
			return true
		}
	}

	return false
}

func groupedImportEdits(gen *ast.GenDecl, paths []string, updated map[string]string) []analysis.TextEdit {
	insertions := map[token.Pos]string{}
	for _, path := range paths {
		pos := importInsertionPosition(gen, path)
		insertions[pos] += "\n\t" + importText(path, updated[path])
	}

	var positions []token.Pos
	for pos := range insertions {
		positions = append(positions, pos)
	}

	sort.Slice(positions, func(i, j int) bool { return positions[i] < positions[j] })
	var edits []analysis.TextEdit

	for _, pos := range positions {
		edits = append(edits, analysis.TextEdit{Pos: pos, End: pos, NewText: []byte(insertions[pos])})
	}

	return edits
}

func importInsertionPosition(gen *ast.GenDecl, path string) token.Pos {
	var err error
	var existing string

	pos := gen.Lparen + 1
	bestScore := -1

	for _, spec := range gen.Specs {
		imp := spec.(*ast.ImportSpec)
		if existing, err = strconv.Unquote(imp.Path.Value); err != nil {
			continue
		}

		score := importMatchScore(path, existing)
		if score > bestScore {
			bestScore = score
			pos = importSpecEnd(imp)
		}
	}

	return pos
}

func importSpecEnd(imp *ast.ImportSpec) token.Pos {
	if imp.Comment != nil {
		return imp.Comment.End()
	}

	return imp.End()
}

func importText(path, alias string) string {
	if alias == "" {
		return strconv.Quote(path)
	}

	return alias + " " + strconv.Quote(path)
}

// Prefer the longest shared path prefix, then an import of the same kind.
// Taking the first match on ties keeps local import groups separate.
func importMatchScore(path, existing string) int {
	score := 0
	if strings.Contains(strings.Split(path, "/")[0], ".") == strings.Contains(strings.Split(existing, "/")[0], ".") {
		score = 1
	}

	left, right := strings.Split(path, "/"), strings.Split(existing, "/")
	for i := 0; i < len(left) && i < len(right) && left[i] == right[i]; i++ {
		score += 2
	}

	return score
}
