package linters

import (
	"testing"

	"github.com/golangci/plugin-module-register/register"
	"github.com/stretchr/testify/require"
	"golang.org/x/tools/go/analysis/analysistest"
)

var styleFixCases = []struct {
	rule   string
	before string
	after  string
}{
	{"nogroupedparams", groupedParametersBefore, groupedParametersAfter},
	{"multilinecallargs", callArgumentsBefore, callArgumentsAfter},
	{"multilinecallargs", execContextBefore, execContextAfter},
	{"multilinecallargs", nestedCallBefore, nestedCallAfter},
	{"multilinecallargs", longStringCallsBefore, longStringCallsAfter},
	{"multilineifinit", ifInitializerBefore, ifInitializerAfter},
	{"varorder", varOrderBefore + varOrderCRLFBefore, varOrderAfter + varOrderCRLFAfter},
	{"varorder", openingDeclarationsBefore + openingDeclarationsManual, openingDeclarationsAfter + openingDeclarationsManual},
	{"methodorder", methodOrderBefore, methodOrderAfter},
	{"methodorder", methodWithDirective, methodWithDirective},
}

func TestStyleFixes(t *testing.T) {
	for _, test := range styleFixCases {
		t.Run(test.rule, func(t *testing.T) {
			constructor, err := register.GetPlugin(test.rule)
			require.NoError(t, err)
			plugin, err := constructor(nil)
			require.NoError(t, err)
			analyzers, err := plugin.BuildAnalyzers()
			require.NoError(t, err)
			files := map[string]string{
				"fixture/style.go":        "package fixture\n\n" + test.before,
				"fixture/style.go.golden": "package fixture\n\n" + test.after,
			}
			dir, cleanup, err := analysistest.WriteFiles(files)
			require.NoError(t, err)
			t.Cleanup(cleanup)
			analysistest.RunWithSuggestedFixes(t, dir, analyzers[0], "fixture")
		})
	}
}

const groupedParametersBefore = `func Open[T any](name /* reason */, path string, first, second T) {} // want "grouped parameters" "grouped parameters"
`

const groupedParametersAfter = `func Open[T any](name string /* reason */, path string, first T, second T) {} // want "grouped parameters" "grouped parameters"
`

const callArgumentsBefore = `import tm "time"

func fixed(int, int) {}
func delay(int, ...tm.Duration) {}
func generic[T any](...T) {}

func Calls() {
	fixed(1, // want "put each argument on a separate line"
		2)
	delay(1, 2, // want "group variadic arguments"
		3)
	generic(1, 2, // want "group variadic arguments"
		3)
}

func Shadowed() {
	tm := 0
	delay(1, 2, // want "group variadic arguments"
		3)
	_ = tm
}

type note struct {
	ID int
	Body string
}

type discussion struct{ Notes []*note }

func Append(discussions []discussion) {
	// want +1 "group variadic arguments"
	discussions[0].Notes = append(discussions[0].Notes,
		&note{ID: 2, Body: "Add a test"},
		&note{ID: 3, Body: "Check the other caller"},
	)
	discussions[0].Notes = append(discussions[0].Notes, // want "group variadic arguments"
		&note{ID: 4},
	)
	previous := discussions[0].Notes[0]
	// want +1 "^fit the call arguments on one line$"
	discussions[0].Notes = append(discussions[0].Notes,
		&note{ID: 5}, previous)
	// want +1 "^fit the call arguments on one line$"
	generic(note{ID: 6},
		note{ID: 7})
}
`

const callArgumentsAfter = `import tm "time"

func fixed(int, int) {}
func delay(int, ...tm.Duration) {}
func generic[T any](...T) {}

func Calls() {
	fixed(
		1, // want "put each argument on a separate line"
		2,
	)
	delay(1, []tm.Duration{
		2, // want "group variadic arguments"
		3,
	}...)
	generic(
		1,
		2, // want "group variadic arguments"
		3,
	)
}

func Shadowed() {
	tm := 0
	delay(
		1,
		2, // want "group variadic arguments"
		3,
	)
	_ = tm
}

type note struct {
	ID int
	Body string
}

type discussion struct{ Notes []*note }

func Append(discussions []discussion) {
	// want +1 "group variadic arguments"
	discussions[0].Notes = append(discussions[0].Notes, []*note{
		&note{ID: 2, Body: "Add a test"},
		&note{ID: 3, Body: "Check the other caller"},
	}...)
	discussions[0].Notes = append(
		discussions[0].Notes, // want "group variadic arguments"
		[]*note{
			&note{ID: 4},
		}...,
	)
	previous := discussions[0].Notes[0]
	// want +1 "^fit the call arguments on one line$"
	discussions[0].Notes = append(discussions[0].Notes, &note{ID: 5}, previous)
	// want +1 "^fit the call arguments on one line$"
	generic(note{ID: 6}, note{ID: 7})
}
`

const execContextFixture = `import (
	"context"
	"database/sql"
)

type state struct{ db *sql.DB }

type requestInfo struct {
	Number int
	URL string
	State string
}

`

const execContextBefore = execContextFixture + `func (s state) link(projectID int, provider, branch string, request requestInfo, data []byte, needsSync, replace bool) error {
	const query = "INSERT INTO worktree_change_requests VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)"
	var err error

	// want +1 "^fit the call arguments on one line$"
	_, err = s.db.ExecContext(context.Background(), query,
		projectID, provider, branch, request.Number, request.URL, request.State, string(data), needsSync, replace)
	return err
}

func (s state) exec(query string, args []any) error {
	// want +1 "^fit the call arguments on one line$"
	_, err := s.db.ExecContext(context.Background(),
		query, args...) // The arguments are already a slice.
	return err
}
`

const execContextAfter = execContextFixture + `func (s state) link(projectID int, provider, branch string, request requestInfo, data []byte, needsSync, replace bool) error {
	const query = "INSERT INTO worktree_change_requests VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)"
	var err error

	// want +1 "^fit the call arguments on one line$"
	_, err = s.db.ExecContext(context.Background(), query, projectID, provider, branch, request.Number, request.URL, request.State, string(data), needsSync, replace)
	return err
}

func (s state) exec(query string, args []any) error {
	// want +1 "^fit the call arguments on one line$"
	_, err := s.db.ExecContext(context.Background(), query, args...) // The arguments are already a slice.
	return err
}
`

const nestedCallFixture = `const ProviderGitHub = "github"

type ChangeRequestInfo struct {
	Number int
	URL string
	State string
}

type projectInfo struct{ Id int }
type requestState struct{}
type assertions struct{}

var require assertions

func (assertions) NoError(any, error) {}
func (s requestState) changeRequests() requestState { return s }
func (requestState) linkChangeRequest(id int, provider string, branch string, info ChangeRequestInfo, details *int, replace bool) error { return nil }

`

const nestedCallBefore = nestedCallFixture + `func Link(t any, state requestState, project projectInfo) {
	// want +1 "put each argument on a separate line"
	require.NoError(t, state.changeRequests().linkChangeRequest(project.Id, ProviderGitHub, "123-feature", ChangeRequestInfo{
		Number: 42,
		URL:    "https://github.com/group/service/pull/42",
		State:  "open",
	}, nil, true))
}
`

const nestedCallAfter = nestedCallFixture + `func Link(t any, state requestState, project projectInfo) {
	// want +1 "put each argument on a separate line"
	require.NoError(t, state.changeRequests().linkChangeRequest(
		project.Id,
		ProviderGitHub,
		"123-feature",
		ChangeRequestInfo{
			Number: 42,
			URL:    "https://github.com/group/service/pull/42",
			State:  "open",
		},
		nil,
		true,
	))
}
`

const longStringValue = `"The release is ready for independent review. Please confirm that the updated integration test covers both the normal delivery path and the failure case before approving the deployment."`

const longStringCallFixture = `func send(message string, destination string, priority int) {}
func sendUnnamed(string, string, ...int) {}

`

const longStringCallsBefore = longStringCallFixture + `func Send(destinationForIndependentReviewOfUpdatesToTheIntegrationTestEnvironment string) {
	// want +2 "extract a long string argument into a local constant"

	send(` + longStringValue + `,
		destinationForIndependentReviewOfUpdatesToTheIntegrationTestEnvironment, 1)
	// want +2 "extract a long string argument into a local constant"

	send(` + longStringValue + `,
		destinationForIndependentReviewOfUpdatesToTheIntegrationTestEnvironment, 2)
	// want +2 "extract a long string argument into a local constant"

	sendUnnamed(` + longStringValue + `,
		destinationForIndependentReviewOfUpdatesToTheIntegrationTestEnvironment, 3)
}

func Collision(message string, destinationForIndependentReviewOfUpdatesToTheIntegrationTestEnvironment string) {
	// want +2 "extract a long string argument into a local constant"

	send(` + longStringValue + `,
		destinationForIndependentReviewOfUpdatesToTheIntegrationTestEnvironment, 4)
	message2 := "later declaration"
	_ = message + message2
}
`

const longStringCallsAfter = longStringCallFixture + `func Send(destinationForIndependentReviewOfUpdatesToTheIntegrationTestEnvironment string) {
	// want +2 "extract a long string argument into a local constant"

	const message = ` + longStringValue + `
	send(message, destinationForIndependentReviewOfUpdatesToTheIntegrationTestEnvironment, 1)
	// want +2 "extract a long string argument into a local constant"

	const message2 = ` + longStringValue + `
	send(message2, destinationForIndependentReviewOfUpdatesToTheIntegrationTestEnvironment, 2)
	// want +2 "extract a long string argument into a local constant"

	const text = ` + longStringValue + `
	sendUnnamed(text, destinationForIndependentReviewOfUpdatesToTheIntegrationTestEnvironment, 3)
}

func Collision(message string, destinationForIndependentReviewOfUpdatesToTheIntegrationTestEnvironment string) {
	// want +2 "extract a long string argument into a local constant"

	const message3 = ` + longStringValue + `
	send(message3, destinationForIndependentReviewOfUpdatesToTheIntegrationTestEnvironment, 4)
	message2 := "later declaration"
	_ = message + message2
}
`

const ifInitializerBefore = `func check(string, string) bool { return true }

func Check() {
	// want +1 "function call in if initializer must fit on one line"
	if ok := !check(
		"ready", "set",
	); ok {
		return
	}
	if ok := check( // want "function call in if initializer must fit on one line"
		// Keep this explanation with the inputs.
		"ready", "set",
	); ok {
		return
	}
}
`

const ifInitializerAfter = `func check(string, string) bool { return true }

func Check() {
	// want +1 "function call in if initializer must fit on one line"
	if ok := !check("ready", "set"); ok {
		return
	}
	if ok := check( // want "function call in if initializer must fit on one line"
		// Keep this explanation with the inputs.
		"ready", "set",
	); ok {
		return
	}
}
`

const varOrderBefore = `func Order() {
	// want +2 "var declarations must put ok first" "var declarations must put ok first"

	var result, err, ok any
	_, _, _ = result, err, ok // want "put one blank line after the opening var declarations"
}

func Checked() {
	// want +3 "var declarations must put ok first"

	var result [2]int
	var ok [len(result)]bool

	_, _ = result, ok
}

func SameLine() { var value int; _ = value } // want "put one blank line after the opening var declarations"
`

const varOrderAfter = `func Order() {
	// want +2 "var declarations must put ok first" "var declarations must put ok first"

	var ok any
	var err any
	var result any

	_, _, _ = result, err, ok // want "put one blank line after the opening var declarations"
}

func Checked() {
	// want +3 "var declarations must put ok first"

	var result [2]int
	var ok [len(result)]bool

	_, _ = result, ok
}

func SameLine() {
	var value int

	_ = value
} // want "put one blank line after the opening var declarations"
`

const (
	varOrderCRLFHead   = "\r\nfunc CRLFComment() {\r\n\tvar value int /*\r\n\r\n\r\n*/\r\n"
	varOrderCRLFTail   = "\t_ = value // want \"put one blank line after the opening var declarations\"\r\n}\r\n"
	varOrderCRLFBefore = varOrderCRLFHead + varOrderCRLFTail
	varOrderCRLFAfter  = varOrderCRLFHead + "\r\n" + varOrderCRLFTail
)

const openingDeclarationsBefore = `func Mixed() {
	// want +3 "const declarations must come before var declarations"

	var text string
	const (
		zero = iota
		one
	)
	var err error
	var ok bool
	var values [one]int
	_, _, _, _, _ = text, zero, err, ok, values // want "put one blank line after the opening var declarations"
}

func Spacing() {
	// want +4 "put one blank line between const and var declarations"
	// want +4 "var declarations must put ok first"

	const size = 1
	var text string
	var err error
	_, _, _ = size, text, err // want "put one blank line after the opening var declarations"
}

func Closure() {
	_ = func() {
		const size = 1 // Array length.


		// Allocate space for size elements.
		var values [size]int // want "put one blank line between const and var declarations"


		// Read the array.
		_ = values // want "put one blank line after the opening var declarations"
	}
}

func Initialized() {
	// want +4 "const declarations must come before var declarations"

	var err = error(nil)
	var text = "hello"
	const size = 1

	_, _, _ = err, text, size
}

func ReversedPair() {
	// want +3 "const declarations must come before var declarations"

	var state *string
	const errorKey = "error"

	_, _ = errorKey, state
}

func MultilineConstant() {
	const branchPrompt = "Review committed changes.\n" +
		"Read the files at the selected commit."
	var path string // want "put one blank line between const and var declarations"

	_, _ = branchPrompt, path
}

func ReversedMultilineVariable() {
	// want +5 "const declarations must come before var declarations"

	var (
		path string
	)
	const errorKey = "error"

	_, _ = errorKey, path
}

// want +5 "put one blank line between const and var declarations"
// want +8 "const declarations must come before var declarations"
func NestedFix() {
	var run = func() {
		const size, capacity = 1, 2
		var values [size + capacity]int

		_ = values
	}
	const size = 2

	_, _ = run, size
}
`

const openingDeclarationsAfter = `func Mixed() {
	// want +3 "const declarations must come before var declarations"

	const (
		zero = iota
		one
	)

	var ok bool
	var err error
	var text string
	var values [one]int

	_, _, _, _, _ = text, zero, err, ok, values // want "put one blank line after the opening var declarations"
}

func Spacing() {
	// want +4 "put one blank line between const and var declarations"
	// want +4 "var declarations must put ok first"

	const size = 1

	var err error
	var text string

	_, _, _ = size, text, err // want "put one blank line after the opening var declarations"
}

func Closure() {
	_ = func() {
		const size = 1 // Array length.

		// Allocate space for size elements.
		var values [size]int // want "put one blank line between const and var declarations"

		// Read the array.
		_ = values // want "put one blank line after the opening var declarations"
	}
}

func Initialized() {
	// want +4 "const declarations must come before var declarations"

	const size = 1

	var err = error(nil)
	var text = "hello"

	_, _, _ = err, text, size
}

func ReversedPair() {
	// want +3 "const declarations must come before var declarations"

	const errorKey = "error"
	var state *string

	_, _ = errorKey, state
}

func MultilineConstant() {
	const branchPrompt = "Review committed changes.\n" +
		"Read the files at the selected commit."

	var path string // want "put one blank line between const and var declarations"

	_, _ = branchPrompt, path
}

func ReversedMultilineVariable() {
	// want +5 "const declarations must come before var declarations"

	const errorKey = "error"

	var (
		path string
	)

	_, _ = errorKey, path
}

// want +5 "put one blank line between const and var declarations"
// want +8 "const declarations must come before var declarations"
func NestedFix() {
	var run = func() {
		const size, capacity = 1, 2

		var values [size + capacity]int

		_ = values
	}
	const size = 2

	_, _ = run, size
}
`

const openingDeclarationsManual = `
const size = 10

func AdjacentPair() {
	const errorKey = "error"
	var state *string

	_, _ = errorKey, state
}

func Shadowed() {
	// want +3 "const declarations must come before var declarations"

	var values [size]int
	const size = 1

	_, _ = size, values
}

func Dependent() {
	// want +3 "const declarations must come before var declarations"

	var values [2]int
	const length = len(values)

	_, _ = length, values
}

func NestedBlock() {
	if true {
		var text string
		const size = 1
		_, _ = text, size
	}
}

func StandaloneComment() {
	const size = 1

	// Keep this standalone comment in place.

	var values [size]int // want "put one blank line between const and var declarations"

	_ = values
}
`

const methodOrderBefore = `// helper documents the move.
func (T) helper() {} // want "method helper must be declared after receiver type" "method helper is used only by Run"

func (t T) Run() { t.helper() } // want "method Run must be declared after receiver type"

type T struct{}
`

const methodOrderAfter = `type T struct{}

func (t T) Run() { t.helper() } // want "method Run must be declared after receiver type"

// helper documents the move.
func (T) helper() {} // want "method helper must be declared after receiver type" "method helper is used only by Run"
`

const methodWithDirective = `//go:noinline
func (T) Before() {} // want "method Before must be declared after receiver type"

type T struct{}
`
