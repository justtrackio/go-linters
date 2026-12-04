package linters

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/packages"
)

func inlineTestPass(t *testing.T, sources map[string]string) *analysis.Pass {
	t.Helper()
	fset := token.NewFileSet()
	var files []*ast.File

	// Fixed ordering makes ownership and package versions reproducible.
	for _, name := range []string{"fixture.go", "extra.go"} {
		if source, ok := sources[name]; ok {
			file, err := parser.ParseFile(fset, name, source, parser.ParseComments)
			require.NoError(t, err)
			files = append(files, file)
		}
	}

	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Implicits: map[ast.Node]types.Object{}, Scopes: map[ast.Node]*types.Scope{}, Selections: map[*ast.SelectorExpr]*types.Selection{}}
	sizes := types.SizesFor("gc", "386")
	config := types.Config{Sizes: sizes, GoVersion: "go1.23"}
	pkg, err := config.Check("fixture", fset, files, info)
	require.NoError(t, err)
	return &analysis.Pass{Fset: fset, Files: files, Pkg: pkg, TypesInfo: info, TypesSizes: sizes,
		ReadFile: func(name string) ([]byte, error) {
			if source, ok := sources[name]; ok {
				return []byte(source), nil
			}

			return nil, fmt.Errorf("missing source %s", name)
		}, Report: func(analysis.Diagnostic) {}}
}

func inlineLoadedTestPass(t *testing.T, path string) *analysis.Pass {
	t.Helper()
	testdata := testdataDir(t)
	loaded, err := packages.Load(&packages.Config{
		Mode: packages.NeedName | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedTypesSizes | packages.NeedSyntax | packages.NeedImports | packages.NeedDeps,
		Dir:  filepath.Join(testdata, "src"),
		Env:  append(os.Environ(), "GO111MODULE=off", "GOWORK=off", "GOPATH="+testdata),
	}, path)
	require.NoError(t, err)
	require.Len(t, loaded, 1)
	require.Empty(t, loaded[0].Errors)
	pkg := loaded[0]

	return &analysis.Pass{
		Fset:       pkg.Fset,
		Files:      pkg.Syntax,
		Pkg:        pkg.Types,
		TypesInfo:  pkg.TypesInfo,
		TypesSizes: pkg.TypesSizes,
		ReadFile:   os.ReadFile,
		Report:     func(analysis.Diagnostic) {},
	}
}

func originalInlineDiagnostics(pass *analysis.Pass, rule string) []analysis.Diagnostic {
	var diagnostics []analysis.Diagnostic
	staging := *pass
	staging.Report = func(d analysis.Diagnostic) { diagnostics = append(diagnostics, d) }
	check := checkedError

	if rule == "okinline" {
		check = checkedOk
	}

	for _, file := range pass.Files {
		imports := buildImportMap(file)
		original := maps.Clone(imports)
		candidates := collectInlineCandidates(pass, file, check)
		decls := computeInlineDeclarations(pass, file, imports, collectUsedNamesInFile(file), candidates)
		reportInlineCandidates(&staging, rule, candidates, decls, buildImportEdits(file, original, imports))
	}

	return diagnostics
}

func inlineTestEditedSources(t *testing.T, pass *analysis.Pass, edits []analysis.TextEdit) map[string]string {
	t.Helper()
	sources := map[string]string{}

	for _, file := range pass.Files {
		selected := []analysis.TextEdit{}
		tokenFile := pass.Fset.File(file.Pos())
		source, err := pass.ReadFile(tokenFile.Name())
		require.NoError(t, err)

		for _, edit := range edits {
			if pass.Fset.File(edit.Pos) == tokenFile {
				selected = append(selected, edit)
			}
		}

		sort.SliceStable(selected, func(i, j int) bool {
			if selected[i].Pos != selected[j].Pos {
				return selected[i].Pos < selected[j].Pos
			}

			return selected[i].End < selected[j].End
		})
		var fixed strings.Builder
		cursor := 0

		for _, edit := range selected {
			start, end := tokenFile.Offset(edit.Pos), tokenFile.Offset(edit.End)
			require.GreaterOrEqual(t, start, cursor)
			require.GreaterOrEqual(t, end, start)
			require.LessOrEqual(t, end, len(source))
			fixed.Write(source[cursor:start])
			fixed.Write(edit.NewText)
			cursor = end
		}

		fixed.Write(source[cursor:])
		sources[tokenFile.Name()] = fixed.String()
	}

	return sources
}

func assertOriginalInlineFixBytes(t *testing.T, pass *analysis.Pass, original, guarded []analysis.Diagnostic) {
	t.Helper()
	require.Len(t, guarded, len(original))
	var originalEdits, guardedEdits []analysis.TextEdit

	for i, before := range original {
		after := guarded[i]
		beforeFixes, afterFixes := before.SuggestedFixes, after.SuggestedFixes
		require.Equal(t, before.Pos, after.Pos)
		require.Equal(t, before.End, after.End)
		require.Equal(t, before.Category, after.Category)
		require.Len(t, afterFixes, len(beforeFixes))

		for j, fix := range beforeFixes {
			require.Equal(t, inlineTestEditedSources(t, pass, fix.TextEdits), inlineTestEditedSources(t, pass, afterFixes[j].TextEdits))
		}

		if len(beforeFixes) > 0 {
			originalEdits = append(originalEdits, beforeFixes[0].TextEdits...)
			guardedEdits = append(guardedEdits, afterFixes[0].TextEdits...)
		}
	}

	require.Equal(t, inlineTestEditedSources(t, pass, originalEdits), inlineTestEditedSources(t, pass, guardedEdits))
}

func buildInlineCompilePlan(pass *analysis.Pass) (any, error) {
	return newInlineCompilePlanAnalyzer(inlineRule{"iferrinline", checkedError}, inlineRule{"okinline", checkedOk}).Run(pass)
}

func selectiveInlineFixtures() []struct {
	name   string
	source string
} {
	return []struct {
		name   string
		source string
	}{
		{
			name:   "distinct",
			source: selectiveInlineSource(),
		},
		{
			name:   "sibling-independent",
			source: selectiveInlineSiblingSource(),
		},
	}
}

func selectiveInlineSource() string {
	return `package fixture

func conflict() {
	value, err := pair()
	if err != nil {
		return
	}

	_ = value

	other, ok := lookup()
	if !ok {
		return
	}

	_ = other
}

func pair() (int, error) { return 1, nil }
func lookup() (int, bool) { return 1, true }
`
}

func selectiveInlineSiblingSource() string {
	return `package fixture

func conflict() {
	{
		value, err := pair()
		if err != nil {
			return
		}

		_ = value
	}

	{
		value, ok := lookup()
		if !ok {
			return
		}

		_ = value
	}
}

func pair() (int, error) { return 1, nil }
func lookup() (int, bool) { return 1, true }
`
}

func runInlineTestAnalyzer(t *testing.T, pass *analysis.Pass, analyzer *analysis.Analyzer) []analysis.Diagnostic {
	t.Helper()
	results := map[*analysis.Analyzer]any{}
	var diagnostics []analysis.Diagnostic
	var run func(*analysis.Analyzer)
	run = func(current *analysis.Analyzer) {
		if _, exists := results[current]; exists {
			return
		}

		for _, prerequisite := range current.Requires {
			run(prerequisite)
		}

		selected := *pass
		selected.Analyzer = current
		selected.ResultOf = results
		selected.Report = func(d analysis.Diagnostic) { diagnostics = append(diagnostics, d) }
		result, err := current.Run(&selected)
		require.NoError(t, err)
		results[current] = result
	}
	run(analyzer)
	return diagnostics
}

func TestStandaloneInlineRulesPreserveSafeSameFunctionDeclarations(t *testing.T) {
	for _, fixture := range selectiveInlineFixtures() {
		for _, rule := range []string{"iferrinline", "okinline"} {
			t.Run(fixture.name+"/"+rule, func(t *testing.T) {
				pass := inlineTestPass(t, map[string]string{"fixture.go": fixture.source})
				var analyzers []*analysis.Analyzer
				var err error

				if rule == "iferrinline" {
					analyzers, err = (&IfErrInline{}).BuildAnalyzers()
				} else {
					analyzers, err = (&OkInline{}).BuildAnalyzers()
				}

				require.NoError(t, err)
				diagnostics := runInlineTestAnalyzer(t, pass, analyzers[0])
				require.Len(t, diagnostics, 1)
				assertOriginalInlineFixBytes(t, pass, originalInlineDiagnostics(pass, rule), diagnostics)
				require.Len(t, diagnostics[0].SuggestedFixes, 1)
				checker, err := newInlinePackageChecker(pass)
				require.NoError(t, err)
				require.NoError(t, checker.check(diagnostics[0].SuggestedFixes[0].TextEdits))
			})
		}
	}
}

func TestAggregateInlineRulesHandleSameFunctionDeclarations(t *testing.T) {
	for _, fixture := range selectiveInlineFixtures() {
		t.Run(fixture.name, func(t *testing.T) {
			pass := inlineTestPass(t, map[string]string{"fixture.go": fixture.source})
			analyzers, err := (&JustTrackPlugin{}).BuildAnalyzers()
			require.NoError(t, err)
			var combined []analysis.TextEdit

			for _, analyzer := range analyzers {
				if analyzer.Name != "iferrinline" && analyzer.Name != "okinline" {
					continue
				}

				diagnostics := runInlineTestAnalyzer(t, pass, analyzer)
				require.Len(t, diagnostics, 1)
				original := originalInlineDiagnostics(pass, analyzer.Name)[0]
				require.Equal(t, original.Pos, diagnostics[0].Pos)
				require.Equal(t, original.End, diagnostics[0].End)

				if fixture.name == "distinct" {
					require.Empty(t, diagnostics[0].SuggestedFixes)
					continue
				}

				require.Len(t, diagnostics[0].SuggestedFixes, 1)
				combined = append(combined, diagnostics[0].SuggestedFixes[0].TextEdits...)
			}

			if fixture.name == "sibling-independent" {
				checker, err := newInlinePackageChecker(pass)
				require.NoError(t, err)
				require.NoError(t, checker.check(combined))
			}
		})
	}
}

func TestInlineCompileGuardKeepsIndependentFixWhenSiblingIsUnsafe(t *testing.T) {
	pass := inlineTestPass(t, map[string]string{"fixture.go": `package fixture
type T int
func pair() (int, error) { return 1, nil }
func named() (T, error) { return 1, nil }
func use(int) {}
func useT(T) {}
func f() {
	var T int
	{
		a, err := pair()
		if err != nil { return }
		use(a)
	}
	{
		b, err := named()
		if err != nil { return }
		useT(b)
		_ = T
	}
}`})

	result, err := buildInlineCompilePlan(pass)

	require.NoError(t, err)
	diagnostics := result.(*inlineCompilePlan).diagnostics["iferrinline"]
	require.Len(t, diagnostics, 2)
	require.Len(t, diagnostics[0].SuggestedFixes, 1)
	require.Empty(t, diagnostics[1].SuggestedFixes)
	require.Contains(t, diagnostics[1].Message, "manual fix required")

	checker, err := newInlinePackageChecker(pass)
	require.NoError(t, err)

	require.NoError(t, checker.check(diagnostics[0].SuggestedFixes[0].TextEdits))
}

func TestInlineFixDoesNotMistakeRhsLocalNamesForShadows(t *testing.T) {
	for _, fixture := range []struct {
		name       string
		assignment string
	}{
		{
			name:       "struct-field-key",
			assignment: "x, err := withStruct(S{x: 1})",
		},
		{
			name:       "function-parameter",
			assignment: "x, err := withCallback(func(x int) int { return x })",
		},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			source := `package fixture
type S struct { x int }
func withStruct(s S) (int, error) { return s.x, nil }
func withCallback(fn func(int) int) (int, error) { return fn(1), nil }
func use(int) {}
func f() {
	` + fixture.assignment + `
	if err != nil { return }
	use(x)
}`
			pass := inlineTestPass(t, map[string]string{"fixture.go": source})

			result, err := buildInlineCompilePlan(pass)

			require.NoError(t, err)
			diagnostics := result.(*inlineCompilePlan).diagnostics["iferrinline"]
			require.Len(t, diagnostics, 1)
			require.Len(t, diagnostics[0].SuggestedFixes, 1)

			fixed := inlineTestEditedSources(t, pass, diagnostics[0].SuggestedFixes[0].TextEdits)["fixture.go"]

			require.Contains(t, fixed, "\n\tvar x int\n\tif ")
			require.NotContains(t, fixed, "\n\t\n")

			checker, err := newInlinePackageChecker(pass)
			require.NoError(t, err)

			require.NoError(t, checker.check(diagnostics[0].SuggestedFixes[0].TextEdits))
		})
	}
}

func TestInlineFixRequiresManualChangeForCapturedOuterRhsBinding(t *testing.T) {
	pass := inlineTestPass(t, map[string]string{"fixture.go": `package fixture
func withCallback(fn func() int) (int, error) { return fn(), nil }
func use(int) {}
func f() {
	x := 1
	{
		x, err := withCallback(func() int { return x })
		if err != nil { return }
		use(x)
	}
	use(x)
}`})

	result, err := buildInlineCompilePlan(pass)

	require.NoError(t, err)
	diagnostics := result.(*inlineCompilePlan).diagnostics["iferrinline"]
	require.Len(t, diagnostics, 1)
	require.Empty(t, diagnostics[0].SuggestedFixes)
	require.Contains(t, diagnostics[0].Message, "manual fix required")
}

func TestInlineFixKeepsLocalNameWhenRhsDoesNotUseOuterBinding(t *testing.T) {
	pass := inlineTestPass(t, map[string]string{"fixture.go": `package fixture
func pair() (int, error) { return 1, nil }
func use(int) {}
func f(x int) {
	{
		x, err := pair()
		if err != nil { return }
		use(x)
	}
	use(x)
}`})

	result, err := buildInlineCompilePlan(pass)

	require.NoError(t, err)
	diagnostics := result.(*inlineCompilePlan).diagnostics["iferrinline"]
	require.Len(t, diagnostics, 1)
	require.Len(t, diagnostics[0].SuggestedFixes, 1)

	fixed := inlineTestEditedSources(t, pass, diagnostics[0].SuggestedFixes[0].TextEdits)["fixture.go"]

	require.Contains(t, fixed, "var x int")
	require.Contains(t, fixed, "if x, err = pair(); err != nil")
	require.NotContains(t, fixed, "x2")

	checker, err := newInlinePackageChecker(pass)
	require.NoError(t, err)

	require.NoError(t, checker.check(diagnostics[0].SuggestedFixes[0].TextEdits))
}

func TestInlineLocalDeclarationStaysWithIf(t *testing.T) {
	const sourceTemplate = `package fixture
func pair() (int, error) { return 1, nil }
func prepare() {}
func use(int) {}
func f() {
	prepare()
SEPARATOR	value, err := pair()
	if err != nil { return }
	use(value)
}`

	for _, fixture := range []struct {
		name      string
		separator string
	}{
		{
			name: "adjacent statement",
		},
		{
			name:      "existing blank line",
			separator: "\n",
		},
		{
			name:      "whitespace-only line",
			separator: "\t\n",
		},
		{
			name:      "multiple blank lines",
			separator: "\n\n",
		},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			source := strings.Replace(sourceTemplate, "SEPARATOR", fixture.separator, 1)
			pass := inlineTestPass(t, map[string]string{"fixture.go": source})

			result, err := buildInlineCompilePlan(pass)

			require.NoError(t, err)
			diagnostics := result.(*inlineCompilePlan).diagnostics["iferrinline"]
			require.Len(t, diagnostics, 1)
			require.Len(t, diagnostics[0].SuggestedFixes, 1)

			fixed := inlineTestEditedSources(t, pass, diagnostics[0].SuggestedFixes[0].TextEdits)["fixture.go"]

			require.Contains(t, fixed, "prepare()\n\n\tvar value int\n\tif value, err = pair(); err != nil")
			require.NotContains(t, fixed, "prepare()\n\n\n")
			require.NotContains(t, fixed, "\n\t\n")
		})
	}
}

func TestInlineScopedFixPreservesAssignmentComments(t *testing.T) {
	for _, fixture := range []struct {
		name    string
		between string
		comment string
	}{
		{
			name:    "trailing line comment",
			between: " // keep trailing",
			comment: "// keep trailing",
		},
		{
			name:    "comment between statements",
			between: "\n\t// keep between",
			comment: "// keep between",
		},
		{
			name:    "trailing block comment",
			between: " /* keep block */",
			comment: "/* keep block */",
		},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			source := `package fixture
func pair() (int, error) { return 1, nil }
func use(int) {}
func f() {
	value, err := pair()` + fixture.between + `
	if err != nil { return }
	use(value)
}`
			pass := inlineTestPass(t, map[string]string{"fixture.go": source})

			result, err := buildInlineCompilePlan(pass)

			require.NoError(t, err)
			diagnostics := result.(*inlineCompilePlan).diagnostics["iferrinline"]
			require.Len(t, diagnostics, 1)
			require.Len(t, diagnostics[0].SuggestedFixes, 1)

			fix := diagnostics[0].SuggestedFixes[0]
			fixed := inlineTestEditedSources(t, pass, fix.TextEdits)["fixture.go"]

			require.Contains(t, fixed, "\tvar value int\n\t"+fixture.comment+"\n\tif value, err = pair(); err != nil")
			require.Equal(t, 1, strings.Count(fixed, fixture.comment))

			checker, err := newInlinePackageChecker(pass)
			require.NoError(t, err)
			require.NoError(t, checker.check(fix.TextEdits))
		})
	}
}

func TestAdjacentInlineLocalDeclarationsHaveOneSeparator(t *testing.T) {
	for _, fixture := range []struct {
		name       string
		secondCall string
		secondIf   string
	}{
		{
			name:       "same rule",
			secondCall: "pair()",
			secondIf:   "err != nil",
		},
		{
			name:       "different rules",
			secondCall: "flag()",
			secondIf:   "!ok",
		},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			source := `package fixture
func pair() (int, error) { return 1, nil }
func flag() (int, bool) { return 1, true }
func use(int) {}
func f() {
	var err error
	var ok bool
	a, err := pair()
	if err != nil { return }
	b, SECOND := SECOND_CALL
	if SECOND_IF { return }
	use(a)
	use(b)
	_ = ok
}`
			secondName := "err"

			if fixture.name == "different rules" {
				secondName = "ok"
			}

			source = strings.Replace(source, "SECOND", secondName, 1)
			source = strings.Replace(source, "SECOND_CALL", fixture.secondCall, 1)
			source = strings.Replace(source, "SECOND_IF", fixture.secondIf, 1)
			pass := inlineTestPass(t, map[string]string{"fixture.go": source})

			result, err := buildInlineCompilePlan(pass)

			require.NoError(t, err)
			var edits []analysis.TextEdit

			for _, rule := range []string{"iferrinline", "okinline"} {
				for _, diagnostic := range result.(*inlineCompilePlan).diagnostics[rule] {
					require.Len(t, diagnostic.SuggestedFixes, 1, "%s: %s", rule, diagnostic.Message)
					edits = append(edits, diagnostic.SuggestedFixes[0].TextEdits...)
				}
			}

			fixed := inlineTestEditedSources(t, pass, edits)["fixture.go"]

			require.Contains(t, fixed, "if a, err = pair(); err != nil { return }\n\n\tvar b int\n\tif b, "+secondName+" = "+fixture.secondCall+"; "+fixture.secondIf)
			require.NotContains(t, fixed, "return }\n\n\n\tvar b")
		})
	}
}

func TestInlineCompileGuardDoesNotGroupLocalOnlyFixWithTopDeclaration(t *testing.T) {
	pass := inlineTestPass(t, map[string]string{"fixture.go": `package fixture
type T int
func pair() (int, error) { return 1, nil }
func named() (T, error) { return 1, nil }
func use(int) {}
func useT(T) {}
func f(convErr error) {
	var T int
	a, err := pair()
	if err != nil { return }
	use(a)
	{
		b, convErr := named()
		if convErr != nil { return }
		useT(b)
		_ = T
	}
}`})

	result, err := buildInlineCompilePlan(pass)

	require.NoError(t, err)
	diagnostics := result.(*inlineCompilePlan).diagnostics["iferrinline"]
	require.Len(t, diagnostics, 2)
	require.Len(t, diagnostics[0].SuggestedFixes, 1)
	require.Empty(t, diagnostics[1].SuggestedFixes)

	checker, err := newInlinePackageChecker(pass)
	require.NoError(t, err)

	require.NoError(t, checker.check(diagnostics[0].SuggestedFixes[0].TextEdits))
}

func TestInlineFixDoesNotHoistNonErrorNamedErr(t *testing.T) {
	pass := inlineTestPass(t, map[string]string{"fixture.go": `package fixture
func pair() (int, bool) { return 1, true }
func use(int) {}
func f() {
	err, ok := pair()
	if !ok { return }
	use(err)
}`})

	result, runErr := buildInlineCompilePlan(pass)

	require.NoError(t, runErr)
	diagnostics := result.(*inlineCompilePlan).diagnostics["okinline"]
	require.Len(t, diagnostics, 1)
	require.Len(t, diagnostics[0].SuggestedFixes, 1)

	fixed := inlineTestEditedSources(t, pass, diagnostics[0].SuggestedFixes[0].TextEdits)["fixture.go"]

	require.Contains(t, fixed, "\n\tvar ok bool")
	require.Contains(t, fixed, "\n\tvar err int\n\tif ")

	checker, err := newInlinePackageChecker(pass)
	require.NoError(t, err)

	require.NoError(t, checker.check(diagnostics[0].SuggestedFixes[0].TextEdits))
}

func TestInlineFixHoistsResultWhoseTypeIsShadowedLocally(t *testing.T) {
	pass := inlineTestPass(t, map[string]string{"fixture.go": `package fixture
type T int
func dur() (T, error) { return 1, nil }
func f() {
	T := 1
	d, err := dur()
	if err != nil { return }
	_, _ = d, T
}`})

	result, err := buildInlineCompilePlan(pass)

	require.NoError(t, err)
	diagnostics := result.(*inlineCompilePlan).diagnostics["iferrinline"]
	require.Len(t, diagnostics, 1)
	require.Len(t, diagnostics[0].SuggestedFixes, 1)

	fixed := inlineTestEditedSources(t, pass, diagnostics[0].SuggestedFixes[0].TextEdits)["fixture.go"]

	require.Contains(t, fixed, "var d T")
	require.Contains(t, fixed, "T := 1")
	require.Less(t, strings.Index(fixed, "var d T"), strings.Index(fixed, "T := 1"))

	checker, err := newInlinePackageChecker(pass)
	require.NoError(t, err)

	require.NoError(t, checker.check(diagnostics[0].SuggestedFixes[0].TextEdits))
}

func TestInlineFixHoistsResultWhoseTypeNameIsShadowedLocally(t *testing.T) {
	pass := inlineTestPass(t, map[string]string{"fixture.go": `package fixture
type T int
func dur() (T, error) { return 1, nil }
func f() {
	type T string
	d, err := dur()
	if err != nil { return }
	_ = d
}`})

	result, err := buildInlineCompilePlan(pass)

	require.NoError(t, err)
	diagnostics := result.(*inlineCompilePlan).diagnostics["iferrinline"]
	require.Len(t, diagnostics, 1)
	require.Len(t, diagnostics[0].SuggestedFixes, 1)

	fixed := inlineTestEditedSources(t, pass, diagnostics[0].SuggestedFixes[0].TextEdits)["fixture.go"]

	require.Contains(t, fixed, "var d T")
	require.Less(t, strings.Index(fixed, "var d T"), strings.Index(fixed, "type T string"))

	checker, err := newInlinePackageChecker(pass)
	require.NoError(t, err)

	require.NoError(t, checker.check(diagnostics[0].SuggestedFixes[0].TextEdits))
}

func TestInlineFixWithholdsNestedResultWhoseTypeIsShadowedLocally(t *testing.T) {
	pass := inlineTestPass(t, map[string]string{"fixture.go": `package fixture
type T int
func dur() (T, error) { return 1, nil }
func f() {
	{
		T := 1
		d, err := dur()
		if err != nil { return }
		_, _ = d, T
	}
}`})

	result, err := buildInlineCompilePlan(pass)

	require.NoError(t, err)
	diagnostics := result.(*inlineCompilePlan).diagnostics["iferrinline"]
	require.Len(t, diagnostics, 1)
	require.Empty(t, diagnostics[0].SuggestedFixes)
	require.Contains(t, diagnostics[0].Message, "manual fix required")
}

func TestInlineFixDoesNotMoveCapturedBindingOutOfLoop(t *testing.T) {
	for _, fixture := range []struct {
		rule       string
		checked    string
		resultType string
		result     string
		condition  string
	}{
		{
			rule:       "iferrinline",
			checked:    "err",
			resultType: "error",
			result:     "nil",
			condition:  "err != nil",
		},
		{
			rule:       "okinline",
			checked:    "ok",
			resultType: "bool",
			result:     "true",
			condition:  "!ok",
		},
	} {
		t.Run(fixture.rule, func(t *testing.T) {
			source := strings.NewReplacer(
				"CHECKED", fixture.checked,
				"RESULTTYPE", fixture.resultType,
				"RESULT", fixture.result,
				"CONDITION", fixture.condition,
			).Replace(`package main
type T int
func dur(value int) (T, RESULTTYPE) { return T(value), RESULT }
func main() {
	var captured []func() int
	for n := 1; n <= 3; n++ {
		T := 0
		d, CHECKED := dur(n)
		if CONDITION { return }
		captured = append(captured, func() int { return int(d) })
		_ = T
	}
	for _, get := range captured { println(get()) }
}`)
			pass := inlineTestPass(t, map[string]string{"fixture.go": source})

			result, err := buildInlineCompilePlan(pass)

			require.NoError(t, err)
			diagnostics := result.(*inlineCompilePlan).diagnostics[fixture.rule]
			require.Len(t, diagnostics, 1)
			require.Empty(t, diagnostics[0].SuggestedFixes)
			require.Contains(t, diagnostics[0].Message, "manual fix required")
			require.Equal(t, "1\n2\n3\n", runInlineHoistProgram(t, source))
		})
	}
}

func TestInlineFixHoistsResultWhosePackageIsShadowedLocally(t *testing.T) {
	pass := inlineLoadedTestPass(t, "testlintdata/inlineguardshadowing")

	result, err := buildInlineCompilePlan(pass)

	require.NoError(t, err)
	diagnostics := result.(*inlineCompilePlan).diagnostics["iferrinline"]
	require.Len(t, diagnostics, 1)
	require.Len(t, diagnostics[0].SuggestedFixes, 1)

	filename := pass.Fset.File(pass.Files[0].Pos()).Name()
	fixed := inlineTestEditedSources(t, pass, diagnostics[0].SuggestedFixes[0].TextEdits)[filename]

	require.Contains(t, fixed, "var d time.Duration")
	require.Contains(t, fixed, "time := 1")
	require.Less(t, strings.Index(fixed, "var d time.Duration"), strings.Index(fixed, "time := 1"))

	checker, err := newInlinePackageChecker(pass)
	require.NoError(t, err)

	require.NoError(t, checker.check(diagnostics[0].SuggestedFixes[0].TextEdits))
}

func TestInlineFixHoistsCompositeTypeWithNewImportAndShadowedName(t *testing.T) {
	for _, fixture := range []struct {
		name   string
		path   string
		shadow string
	}{
		{
			name:   "package-type",
			path:   "testlintdata/inlineguardcompositeshadow",
			shadow: "type T string",
		},
		{
			name:   "dot-imported-type",
			path:   "testlintdata/inlineguarddotshadow",
			shadow: "type Duration string",
		},
		{
			name:   "builtin-type",
			path:   "testlintdata/inlineguardbuiltinshadow",
			shadow: "type error string",
		},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			pass := inlineLoadedTestPass(t, fixture.path)

			result, err := buildInlineCompilePlan(pass)

			require.NoError(t, err)
			diagnostics := result.(*inlineCompilePlan).diagnostics["iferrinline"]
			require.Len(t, diagnostics, 1)
			require.Len(t, diagnostics[0].SuggestedFixes, 1)

			filename := pass.Fset.File(pass.Files[0].Pos()).Name()
			fixed := inlineTestEditedSources(t, pass, diagnostics[0].SuggestedFixes[0].TextEdits)[filename]

			require.Contains(t, fixed, "var result struct")
			require.Contains(t, fixed, fixture.shadow)
			require.Contains(t, fixed, "testlintdata/inlineguardimports/value")
			require.Less(t, strings.Index(fixed, "var result struct"), strings.Index(fixed, fixture.shadow))

			checker, err := newInlinePackageChecker(pass)
			require.NoError(t, err)

			require.NoError(t, checker.check(diagnostics[0].SuggestedFixes[0].TextEdits))
		})
	}
}

func TestInlineDeclarationsRemainLocalWhenTopInsertionCannotBeEncoded(t *testing.T) {
	source := `package fixture
func pair() (int, error) { return 1, nil }
func f() {
	var earlier int
	item, err := pair()
	if err != nil { return }
	_, _ = item, earlier
}`
	pass := inlineTestPass(t, map[string]string{"fixture.go": source})
	gap := strings.Index(source, "var earlier int") + len("var earlier int")
	pass.ReadFile = func(string) ([]byte, error) {
		modified := []byte(source)
		modified[gap] = '@'

		return modified, nil
	}
	file := pass.Files[0]
	candidates := collectInlineCandidates(pass, file, checkedError)
	require.Len(t, candidates, 1)
	declarations := computeInlineDeclarations(
		pass,
		file,
		buildImportMap(file),
		collectUsedNamesInFile(file),
		candidates,
	)

	declaration := declarations[candidates[0].fnBody]
	require.Empty(t, declaration.top.text)
	require.Contains(t, declaration.candidates[candidates[0].assign].local.text, "var item int")
	require.Contains(t, declaration.candidates[candidates[0].assign].local.text, "var err error")
	require.False(t, declaration.candidates[candidates[0].assign].blocked)
}

func TestInlineCompileGuardPreservesOriginalSafeFixes(t *testing.T) {
	pass := inlineTestPass(t, map[string]string{"fixture.go": `package fixture
func pair() (int,error) { return 1,nil }
func lookup() (int,bool) { return 1,true }
func errorsOnly() { value,err := pair(); if err != nil { return }; _ = value }
func booleansOnly() { value,ok := lookup(); if !ok { return }; _ = value }
func ordinary() { err := error(nil); if err != nil { return } }
`, "extra.go": `package fixture
func more() { err := error(nil); if err != nil { return } }
`})
	result, err := buildInlineCompilePlan(pass)
	require.NoError(t, err)
	plan := result.(*inlineCompilePlan)
	var combined []analysis.TextEdit

	for _, rule := range []string{"iferrinline", "okinline"} {
		original := originalInlineDiagnostics(pass, rule)
		assertOriginalInlineFixBytes(t, pass, original, plan.diagnostics[rule])

		for _, d := range plan.diagnostics[rule] {
			combined = append(combined, d.SuggestedFixes[0].TextEdits...)
		}
	}

	checker, err := newInlinePackageChecker(pass)
	require.NoError(t, err)
	require.NoError(t, checker.check(combined))
}

func TestInlineCompileGuardAcceptsNestedLocalDeclarations(t *testing.T) {
	for _, rule := range []string{"iferrinline", "okinline"} {
		t.Run(rule, func(t *testing.T) {
			checked, condition, typ, result := "err", "err != nil", "error", "nil"
			if rule == "okinline" {
				checked, condition, typ, result = "ok", "!ok", "bool", "true"
			}

			source := fmt.Sprintf(`package fixture
func pair() (int,%s) { return 1,%s }
func unsafe() {
 { value,%s := pair(); if %s { return }; _ = value }
 %s := %s(%s); _ = %s
 { other,%s := pair(); if %s { return }; _ = other }
}
func safe() { %s := %s(%s); if %s { return } }
`, typ, result, checked, condition, checked, typ, result, checked, checked, condition, checked, typ, result, condition)
			pass := inlineTestPass(t, map[string]string{"fixture.go": source})
			original := originalInlineDiagnostics(pass, rule)
			require.Len(t, original, 3)
			checker, err := newInlinePackageChecker(pass)
			require.NoError(t, err)
			var originalEdits []analysis.TextEdit

			for _, d := range original {
				originalEdits = append(originalEdits, d.SuggestedFixes[0].TextEdits...)
			}

			require.NoError(t, checker.check(originalEdits))
			planResult, err := buildInlineCompilePlan(pass)
			require.NoError(t, err)
			diagnostics := planResult.(*inlineCompilePlan).diagnostics[rule]
			assertOriginalInlineFixBytes(t, pass, original, diagnostics)
			var guardedEdits []analysis.TextEdit

			for _, diagnostic := range diagnostics {
				guardedEdits = append(guardedEdits, diagnostic.SuggestedFixes[0].TextEdits...)
			}

			require.NoError(t, checker.check(guardedEdits))
		})
	}
}

func TestInlineCompileGuardRejectsCombinedOriginalVarOwners(t *testing.T) {
	pass := inlineTestPass(t, map[string]string{"fixture.go": `package fixture
func pair() (int,error) { return 1,nil }
func lookup() (int,bool) { return 1,true }
func conflict() {
 value,err := pair(); if err != nil { return }; _ = value
 other,ok := lookup(); if !ok { return }; _ = other
}
func safe() { err := error(nil); if err != nil { return } }
`})
	result, err := buildInlineCompilePlan(pass)
	require.NoError(t, err)
	plan := result.(*inlineCompilePlan)

	for _, rule := range []string{"iferrinline", "okinline"} {
		require.Empty(t, plan.diagnostics[rule][0].SuggestedFixes)
		require.Contains(t, plan.diagnostics[rule][0].Message, "manual fix required")
	}

	require.NotEmpty(t, plan.diagnostics["iferrinline"][1].SuggestedFixes)
}

func TestInlineCompileGuardFailsClosed(t *testing.T) {
	for _, failure := range []string{"read", "sizes", "baseline"} {
		t.Run(failure, func(t *testing.T) {
			pass := inlineTestPass(t, map[string]string{"fixture.go": "package fixture\nfunc f() { err := error(nil); if err != nil { return } }\n"})
			switch failure {
			case "read":
				pass.ReadFile = func(string) ([]byte, error) { return nil, fmt.Errorf("overlay unavailable") }
			case "sizes":
				pass.TypesSizes = nil
			case "baseline":
				originalRead := pass.ReadFile
				pass.ReadFile = func(name string) ([]byte, error) {
					data, err := originalRead(name)
					return []byte(strings.ReplaceAll(string(data), "error(nil)", "wrong(nil)")), err
				}
			}

			result, err := buildInlineCompilePlan(pass)
			require.NoError(t, err)
			d := result.(*inlineCompilePlan).diagnostics["iferrinline"][0]
			require.Empty(t, d.SuggestedFixes)
			require.Contains(t, d.Message, "manual fix required")
		})
	}
}

func TestInlinePackageCheckerCompilerFailureClasses(t *testing.T) {
	for _, test := range []struct{ source, replacement, message string }{
		{"package fixture\nfunc f() { _ = 1 }\n", "package fixture\nfunc f() { _ = err }\n", "undefined: err"},
		{"package fixture\nfunc f() { _ = 1 }\n", "package fixture\nfunc f() { var err error }\n", "declared and not used: err"},
		{"package fixture\nfunc f() { _ = 1 }\n", "package fixture\nfunc f() { var ok bool }\n", "declared and not used: ok"},
	} {
		pass := inlineTestPass(t, map[string]string{"fixture.go": test.source})
		checker, err := newInlinePackageChecker(pass)
		require.NoError(t, err)
		file := pass.Fset.File(pass.Files[0].Pos())
		err = checker.check([]analysis.TextEdit{{Pos: file.Pos(0), End: file.Pos(file.Size()), NewText: []byte(test.replacement)}})
		require.ErrorContains(t, err, test.message)
	}
}

func TestInlineCompileGuardKeepsNestedBindingsLocal(t *testing.T) {
	for _, test := range []struct {
		rule string
		body string
	}{
		{
			rule: "iferrinline",
			body: `{ value,err := pair(); if err != nil { return }; _ = value }; var err error; _ = err`,
		},
		{
			rule: "okinline",
			body: `{ value,ok := lookup(); if !ok { return }; _ = value }; var ok bool; _ = ok`,
		},
	} {
		pass := inlineTestPass(t, map[string]string{"fixture.go": "package fixture\nfunc pair()(int,error){return 1,nil}\nfunc lookup()(int,bool){return 1,true}\nfunc f(){" + test.body + "}\n"})
		original := originalInlineDiagnostics(pass, test.rule)
		require.Len(t, original, 1)
		require.Len(t, original[0].SuggestedFixes, 1)
		checker, err := newInlinePackageChecker(pass)
		require.NoError(t, err)
		require.NoError(t, checker.check(original[0].SuggestedFixes[0].TextEdits))
		result, err := buildInlineCompilePlan(pass)
		require.NoError(t, err)
		diagnostics := result.(*inlineCompilePlan).diagnostics[test.rule]
		require.Len(t, diagnostics, 1)
		assertOriginalInlineFixBytes(t, pass, original, diagnostics)
	}
}

func TestInlineCompileGuardSharedImportOwnerAndTransitiveTypes(t *testing.T) {
	testdata := testdataDir(t)
	loaded, err := packages.Load(&packages.Config{
		Mode: packages.NeedName | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedTypesSizes | packages.NeedSyntax | packages.NeedImports | packages.NeedDeps,
		Dir:  filepath.Join(testdata, "src"),
		Env:  append(os.Environ(), "GO111MODULE=off", "GOWORK=off", "GOPATH="+testdata),
	}, "testlintdata/inlineguardimports")
	require.NoError(t, err)
	require.Len(t, loaded, 1)
	require.Empty(t, loaded[0].Errors)
	pkg := loaded[0]
	pass := &analysis.Pass{Fset: pkg.Fset, Files: pkg.Syntax, Pkg: pkg.Types, TypesInfo: pkg.TypesInfo, TypesSizes: pkg.TypesSizes, ReadFile: os.ReadFile, Report: func(analysis.Diagnostic) {}}
	original := originalInlineDiagnostics(pass, "iferrinline")
	require.Len(t, original, 2)
	checker, err := newInlinePackageChecker(pass)
	require.NoError(t, err)
	require.NoError(t, checker.check(original[0].SuggestedFixes[0].TextEdits), "safe original import owner uses a newly emitted transitive import")
	result, err := buildInlineCompilePlan(pass)
	require.NoError(t, err)

	diagnostics := result.(*inlineCompilePlan).diagnostics["iferrinline"]
	assertOriginalInlineFixBytes(t, pass, original, diagnostics)
	var combined []analysis.TextEdit

	for _, diagnostic := range diagnostics {
		combined = append(combined, diagnostic.SuggestedFixes[0].TextEdits...)
	}

	require.NoError(t, checker.check(combined))
}

func TestInlineCompileGuardKeepsImportOwnerIndependentOfLocalFix(t *testing.T) {
	pass := inlineLoadedTestPass(t, "testlintdata/inlineguardimportisolation")

	result, err := buildInlineCompilePlan(pass)

	require.NoError(t, err)
	diagnostics := result.(*inlineCompilePlan).diagnostics["iferrinline"]
	require.Len(t, diagnostics, 2)
	require.Len(t, diagnostics[0].SuggestedFixes, 1)
	require.Empty(t, diagnostics[1].SuggestedFixes)

	checker, err := newInlinePackageChecker(pass)
	require.NoError(t, err)

	require.NoError(t, checker.check(diagnostics[0].SuggestedFixes[0].TextEdits))
}

func TestInlineCompileGuardKeepsTopDeclarationIndependentOfImportFix(t *testing.T) {
	pass := inlineLoadedTestPass(t, "testlintdata/inlineguardtopimportisolation")
	functions := map[string]*ast.FuncDecl{}

	for _, declaration := range pass.Files[0].Decls {
		if function, ok := declaration.(*ast.FuncDecl); ok {
			functions[function.Name.Name] = function
		}
	}

	result, err := buildInlineCompilePlan(pass)

	require.NoError(t, err)
	diagnostics := result.(*inlineCompilePlan).diagnostics["iferrinline"]
	require.Len(t, diagnostics, 2)

	for i, name := range []string{"safeTop", "unsafeImportTop"} {
		function, ok := functions[name]
		require.True(t, ok)
		require.GreaterOrEqual(t, diagnostics[i].Pos, function.Pos())
		require.Less(t, diagnostics[i].Pos, function.End())
	}

	require.Contains(t, diagnostics[0].Message, "if err can be inlined")
	require.Len(t, diagnostics[0].SuggestedFixes, 1)
	require.Contains(t, diagnostics[1].Message, "if err can be inlined")
	require.Contains(t, diagnostics[1].Message, "manual fix required")
	require.Empty(t, diagnostics[1].SuggestedFixes)

	checker, err := newInlinePackageChecker(pass)
	require.NoError(t, err)

	require.NoError(t, checker.check(diagnostics[0].SuggestedFixes[0].TextEdits))
}

func TestInlineCompileGuardPreservesOriginalImportInsertionBytes(t *testing.T) {
	testdata := testdataDir(t)
	loaded, err := packages.Load(&packages.Config{
		Mode: packages.NeedName | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedTypesSizes | packages.NeedSyntax | packages.NeedImports | packages.NeedDeps,
		Dir:  filepath.Join(testdata, "src"),
		Env:  append(os.Environ(), "GO111MODULE=off", "GOWORK=off", "GOPATH="+testdata),
	}, "testlintdata/missingimport")
	require.NoError(t, err)
	require.Len(t, loaded, 1)
	require.Empty(t, loaded[0].Errors)
	pkg := loaded[0]
	pass := &analysis.Pass{Fset: pkg.Fset, Files: pkg.Syntax, Pkg: pkg.Types, TypesInfo: pkg.TypesInfo, TypesSizes: pkg.TypesSizes, ReadFile: os.ReadFile, Report: func(analysis.Diagnostic) {}}
	original := originalInlineDiagnostics(pass, "iferrinline")
	require.NotEmpty(t, original)
	result, err := buildInlineCompilePlan(pass)
	require.NoError(t, err)
	diagnostics := result.(*inlineCompilePlan).diagnostics["iferrinline"]
	assertOriginalInlineFixBytes(t, pass, original, diagnostics)
	var edits []analysis.TextEdit

	for _, diagnostic := range diagnostics {
		require.Len(t, diagnostic.SuggestedFixes, 1)
		edits = append(edits, diagnostic.SuggestedFixes[0].TextEdits...)
	}

	checker, err := newInlinePackageChecker(pass)
	require.NoError(t, err)
	require.NoError(t, checker.check(edits))
}

func TestStandaloneInlineSharedImportOwnersPreserveOriginalBytes(t *testing.T) {
	gopath := t.TempDir()
	sourceRoot := filepath.Join(gopath, "src")
	filename := filepath.Join(sourceRoot, "fixture", "fixture.go")
	require.NoError(t, os.MkdirAll(filepath.Dir(filename), 0o755))
	require.NoError(t, os.WriteFile(filename, []byte(selectiveInlineImportSource()), 0o644))
	writeInlineSharedImportDependencies(t, sourceRoot)
	loaded, err := packages.Load(&packages.Config{
		Mode: packages.NeedName | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedTypesSizes | packages.NeedSyntax | packages.NeedImports | packages.NeedDeps,
		Dir:  sourceRoot,
		Env:  append(os.Environ(), "GO111MODULE=off", "GOWORK=off", "GOPATH="+gopath),
	}, "fixture")
	require.NoError(t, err)
	require.Len(t, loaded, 1)
	require.Empty(t, loaded[0].Errors)
	pkg := loaded[0]
	pass := &analysis.Pass{Fset: pkg.Fset, Files: pkg.Syntax, Pkg: pkg.Types, TypesInfo: pkg.TypesInfo, TypesSizes: pkg.TypesSizes, ReadFile: os.ReadFile, Report: func(analysis.Diagnostic) {}}

	for _, rule := range []inlineRule{{"iferrinline", checkedError}, {"okinline", checkedOk}} {
		t.Run(rule.name, func(t *testing.T) {
			result, err := newInlineCompilePlanAnalyzer(rule).Run(pass)
			require.NoError(t, err)
			diagnostics := result.(*inlineCompilePlan).diagnostics[rule.name]
			require.Len(t, diagnostics, 1)
			assertOriginalInlineFixBytes(t, pass, originalInlineDiagnostics(pass, rule.name), diagnostics)
			require.Len(t, diagnostics[0].SuggestedFixes, 1)
			checker, err := newInlinePackageChecker(pass)
			require.NoError(t, err)
			require.NoError(t, checker.check(diagnostics[0].SuggestedFixes[0].TextEdits))
		})
	}
}

func selectiveInlineImportSource() string {
	return `package fixture

import (
	a "example.com/importcollision/a/provider" // Preserve the first group's comment.

	// Preserve the second group's leading comment.
	b "example.com/importcollision/b/provider"
)

func errorCase() {
	value, err := a.Pair()
	if err != nil {
		return
	}

	_ = value
}

func booleanCase() {
	value, ok := b.Lookup()
	if !ok {
		return
	}

	_ = value
}
`
}

func writeInlineSharedImportDependencies(t *testing.T, sourceRoot string) {
	t.Helper()
	for path, source := range map[string]string{
		"example.com/importcollision/a/shared/value.go": "package shared\n\ntype Value struct{}\n",
		"example.com/importcollision/b/shared/value.go": "package shared\n\ntype Value struct{}\n",
		"example.com/importcollision/a/provider/provider.go": `package provider

import "example.com/importcollision/a/shared"

func Pair() (shared.Value, error) { return shared.Value{}, nil }
`,
		"example.com/importcollision/b/provider/provider.go": `package provider

import "example.com/importcollision/b/shared"

func Lookup() (shared.Value, bool) { return shared.Value{}, true }
`,
	} {
		filename := filepath.Join(sourceRoot, filepath.FromSlash(path))
		require.NoError(t, os.MkdirAll(filepath.Dir(filename), 0o755))
		require.NoError(t, os.WriteFile(filename, []byte(source), 0o644))
	}
}

func TestInlineCompileGuardPreservesCompatibleBoundaryOwners(t *testing.T) {
	pass := inlineTestPass(t, map[string]string{"fixture.go": `package fixture; func pair()(int,error){return 1,nil}; func f(){err:=error(nil);if err!=nil{return};value,otherErr:=pair();if otherErr!=nil{return};_=value}`})
	result, err := buildInlineCompilePlan(pass)
	require.NoError(t, err)
	assertOriginalInlineFixBytes(t, pass, originalInlineDiagnostics(pass, "iferrinline"), result.(*inlineCompilePlan).diagnostics["iferrinline"])
}

func TestInlinePackageCheckerPreservesLiteralPackageIdentity(t *testing.T) {
	imported := types.NewPackage("vendor/source/literal", "foreign")
	name := types.NewTypeName(token.NoPos, imported, "Value", nil)
	types.NewNamed(name, types.NewStruct(nil, nil), nil)
	imported.Scope().Insert(name)
	imported.MarkComplete()
	fset := token.NewFileSet()
	source := "package fixture\nimport alias \"source/literal\"\nvar _ alias.Value\n"
	file, err := parser.ParseFile(fset, "fixture.go", source, parser.ParseComments)
	require.NoError(t, err)
	info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Implicits: map[ast.Node]types.Object{}}
	config := types.Config{Importer: inlineOriginalImporter{"source/literal": imported}, Sizes: types.SizesFor("gc", "386"), GoVersion: "go1.23"}
	pkg, err := config.Check("fixture", fset, []*ast.File{file}, info)
	require.NoError(t, err)
	pass := &analysis.Pass{Fset: fset, Files: []*ast.File{file}, Pkg: pkg, TypesInfo: info, TypesSizes: config.Sizes, ReadFile: func(string) ([]byte, error) { return []byte(source), nil }}
	checker, err := newInlinePackageChecker(pass)
	require.NoError(t, err)
	resolved, err := checker.imports.Import("source/literal")
	require.NoError(t, err)
	require.Same(t, imported, resolved)
	require.NoError(t, checker.check(nil))
	delete(checker.imports, "source/literal")
	require.Error(t, checker.check(nil), "missing importer identity must fail closed")
}

func TestInlinePackageCheckerTargetSizesAndLanguageVersion(t *testing.T) {
	pass := inlineTestPass(t, map[string]string{"fixture.go": "package fixture\nvar number int = 1\n"})
	checker, err := newInlinePackageChecker(pass)
	require.NoError(t, err)
	file := pass.Fset.File(pass.Files[0].Pos())
	replace := func(source string) error {
		return checker.check([]analysis.TextEdit{{Pos: file.Pos(0), End: file.Pos(file.Size()), NewText: []byte(source)}})
	}
	require.Error(t, replace("package fixture\nvar number int = 1 << 40\n"), "386 target overflow must be checked, not host sizes")
	checker.version = "go1.17"
	require.Error(t, replace("package fixture\nfunc identity[T any](v T) T { return v }\n"), "original language version must reject newer syntax")
}

func TestInlineCompileGuardNoCandidatesDoesNotReadSources(t *testing.T) {
	pass := inlineTestPass(t, map[string]string{"fixture.go": "package fixture\nfunc f() {}\n"})
	pass.ReadFile = func(string) ([]byte, error) { t.Fatal("empty plan must not read sources"); return nil, nil }
	result, err := buildInlineCompilePlan(pass)
	require.NoError(t, err)
	require.Empty(t, result.(*inlineCompilePlan).diagnostics["iferrinline"])
	require.Empty(t, result.(*inlineCompilePlan).diagnostics["okinline"])
}

func TestInlineCompileGuardGeneratedImportVisibility(t *testing.T) {
	for _, test := range []struct {
		imported, client string
		safe             bool
	}{
		{"example.com/provider/internal/value", "example.com/client", false},
		{"example.com/provider/internal/value", "example.com/provider/client", true},
		{"example.com/provider/vendor/value", "example.com/client", false},
		{"example.com/provider/vendor", "example.com/client", true},
		{"_/private/local/value", "example.com/client", false},
	} {
		valuePackage := types.NewPackage(test.imported, "value")
		name := types.NewTypeName(token.NoPos, valuePackage, "Value", nil)
		valueType := types.NewNamed(name, types.NewStruct(nil, nil), nil)
		valuePackage.Scope().Insert(name)
		valuePackage.MarkComplete()
		provider := types.NewPackage("example.com/provider", "provider")
		signature := types.NewSignatureType(nil, nil, nil, types.NewTuple(), types.NewTuple(
			types.NewVar(token.NoPos, provider, "", valueType),
			types.NewVar(token.NoPos, provider, "", types.Universe.Lookup("error").Type()),
		), false)
		provider.Scope().Insert(types.NewFunc(token.NoPos, provider, "New", signature))
		provider.SetImports([]*types.Package{valuePackage})
		provider.MarkComplete()
		source := "package fixture\nimport \"example.com/provider\"\nfunc f(){value,err:=provider.New();if err!=nil{return};_=value}\n"
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "fixture.go", source, parser.ParseComments)
		require.NoError(t, err)
		info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Implicits: map[ast.Node]types.Object{}, Scopes: map[ast.Node]*types.Scope{}, Selections: map[*ast.SelectorExpr]*types.Selection{}}
		config := types.Config{Importer: inlineOriginalImporter{"example.com/provider": provider}, Sizes: types.SizesFor("gc", "amd64"), GoVersion: "go1.23"}
		pkg, err := config.Check(test.client, fset, []*ast.File{file}, info)
		require.NoError(t, err)
		pass := &analysis.Pass{Fset: fset, Files: []*ast.File{file}, Pkg: pkg, TypesInfo: info, TypesSizes: config.Sizes, ReadFile: func(string) ([]byte, error) { return []byte(source), nil }, Report: func(analysis.Diagnostic) {}}
		original := originalInlineDiagnostics(pass, "iferrinline")
		require.Len(t, original, 1)
		require.NotEmpty(t, original[0].SuggestedFixes)
		result, err := buildInlineCompilePlan(pass)
		require.NoError(t, err)
		diagnostic := result.(*inlineCompilePlan).diagnostics["iferrinline"][0]

		if test.safe {
			assertOriginalInlineFixBytes(t, pass, original[:1], []analysis.Diagnostic{diagnostic})
		} else {
			require.Empty(t, diagnostic.SuggestedFixes)
			require.Contains(t, diagnostic.Message, "manual fix required")
		}
	}
}

func TestInlineCompileGuardNamedReturnsAndParametersPreserveOriginal(t *testing.T) {
	pass := inlineTestPass(t, map[string]string{"fixture.go": `package fixture
func pair()(int,error){return 1,nil}
func parameter(value int) error { value,err:=pair();if err!=nil{return err};_=value;return nil }
func named()(value int,err error){value,err=pair();if err!=nil{return};return}
`})
	result, err := buildInlineCompilePlan(pass)
	require.NoError(t, err)
	assertOriginalInlineFixBytes(t, pass, originalInlineDiagnostics(pass, "iferrinline"), result.(*inlineCompilePlan).diagnostics["iferrinline"])
}

func TestInlineCompileGuardNestedCrossRuleEditsAreWithheld(t *testing.T) {
	pass := inlineTestPass(t, map[string]string{"fixture.go": `package fixture
func f(flag bool){ value,err:=func()(int,error){ok:=flag;if !ok{return 0,nil};return 1,nil}();if err!=nil{return};_=value }
`})
	result, err := buildInlineCompilePlan(pass)
	require.NoError(t, err)

	for _, rule := range []string{"iferrinline", "okinline"} {
		diagnostics := result.(*inlineCompilePlan).diagnostics[rule]
		require.Len(t, diagnostics, 1)
		require.Empty(t, diagnostics[0].SuggestedFixes)
		require.Contains(t, diagnostics[0].Message, "manual fix required")
	}
}
