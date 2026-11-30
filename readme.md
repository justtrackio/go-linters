# go-linters

Custom golangci-lint bundle containing the `constlocal`, `filelength`, `declfilecheck`, `funcmethod`, `gosologger`, `intest`, `iferrinline`, `methodfilecheck`, `multilineblock`, `multilinecallargs`, `multilineifinit`, `multilinestringarg`, `noanonstruct`, `nogroupedparams`, `okinline`, `methodorder`, and `varorder` analyzers.

## Install with mise

Tagged releases include binaries for Linux and macOS on AMD64 and ARM64.
Each archive contains an executable named `golangci-lint`.

Select the bundle through its full backend name in the target repository's `mise.toml`:

```toml
[settings]
# Disable the inherited upstream tool while retaining the full-backend bundle.
disable_tools = ["golangci-lint"]

[tools]
"github:justtrackio/go-linters" = "0.4.2"
```

The version selects a **go-linters release**, not an upstream golangci-lint release.
Remove the repository's upstream version pin.
The full backend name keeps the bundle separate from installed upstream binaries.

```sh
mise install
```

Installing the bundle does not enable its rules.
Merge this configuration into the target repository's `.golangci.yml`.
Keep its existing standard linters and settings.

```yaml
version: "2"

linters:
  enable:
    - justtrack
  settings:
    custom:
      justtrack:
        type: module
        description: runs the justtrack company rules
        original-url: github.com/justtrackio/go-linters
```

The `justtrack` plugin runs the active company analyzers in the bundle.
Do not enable individual plugins already included in the aggregate.

Existing lint commands remain unchanged when mise is activated or its shims are on `PATH`.
For an isolated shell, load the repository's tooling explicitly:

```sh
mise exec -- golangci-lint run --build-tags integration,fixtures ./...
```

`latest` does not continuously update installed tools.
Refresh it with `mise upgrade github:justtrackio/go-linters`, or add that command to the shared lint task.
A committed `mise.lock` can retain an older version.
New releases can introduce lint failures on unchanged branches.

## Rules

| Rule | Autofix support |
| --- | --- |
| `constlocal` | No |
| `filelength` | No |
| `declfilecheck` | No |
| `funcmethod` | No |
| `gosologger` | **Yes**, for literal format strings |
| `intest` | No |
| `iferrinline` | **Yes**, when a safe fix can be generated |
| `methodfilecheck` | No |
| `multilineblock` | **Yes** |
| `multilinecallargs` | **Yes**, for calls outside `if` initializers |
| `multilineifinit` | **Yes**, for short calls that can be collapsed without moving comments |
| `multilinestringarg` | No |
| `noanonstruct` | No |
| `nogroupedparams` | **Yes**, when the parameter type can be copied without duplicating comments |
| `okinline` | **Yes**, when a safe fix can be generated |
| `methodorder` | **Yes**, for safe moves within a file |
| `varorder` | **Yes**, for blank-line changes and safe declaration moves |

Apply supported fixes by running the custom binary with `--fix`:

```sh
cd /path/to/some/other/repo
/path/to/go-linters/bin/golangci-lint run --fix ./...
```

### nogroupedparams

Requires a separate type for each input parameter. Write
`func Open(editor string, path string)` instead of `func Open(editor, path string)`.

The rule checks functions, methods, closures, interfaces, and function types,
including test files. It reports each group once, including groups with blank
parameter names. Generated files are excluded. Named return values, type
parameters, and struct fields are unchanged. The autofix adds the shared type
after each parameter name. Types with internal comments require a manual edit.
The `justtrack` plugin includes this rule. Keep `gocritic.paramTypeCombine`
disabled because it requires the opposite style.

### varorder

When a function, method, or closure starts with `const` and `var` declarations,
put the constants first and leave one blank line before the variables.
The blank line is optional when the section contains exactly one constant and one variable,
each declared on a single line.
Leave one blank line between the opening variables and the first statement that follows.

Consecutive local `var` declarations must put `ok` first, followed by `err`,
followed by other variables. If `ok` is absent, `err` comes first.
Other variables can remain in any order.

```go
const batchSize = 50

var ok bool
var err error
var managerRepository domain.ManagerRepositoryReadOnly
var businessUnitRepository domain.BusinessUnitRepositoryReadOnly
```

The rule also checks grouped declarations, names within one declaration,
nested blocks, switch cases, select cases, and test files.
Comments and blank lines do not separate consecutive variables.
A statement other than a `var` declaration starts a new variable sequence.
Package variables, short declarations (`:=`), and generated files are excluded.
The rule checks names regardless of their types or initializers.
Autofix adjusts spacing and moves declarations when it can preserve name binding,
initializer order, and comments. The `justtrack` plugin includes this rule.

## Build and check the bundle

The root `mise.toml` selects the published `github:justtrackio/go-linters` release for normal local linting.
The bundle task deliberately uses the upstream Aqua runner instead, so a released bundle is never used to rebuild itself:

```sh
mise install
mise run test
mise run bundle
mise run test-bundle
```

`mise run bundle` installs `aqua:golangci/golangci-lint@2.15.0` and invokes the
binary returned by `mise which golangci-lint --tool aqua:golangci/golangci-lint@2.15.0`.
The build task does not resolve its runner through PATH.
`.custom-gcl.yml` pins the upstream version and imports this local checkout.
The custom binary is written to `./bin/golangci-lint`.
Analyzer tests use `analysistest` with checked-in Go fixtures and expected fix outputs.
The Go bundle integration test reuses these fixtures to check diagnostics and real `--fix` behavior.
It compiles the actual corrected packages and checks that only the expected
manual-fix diagnostics remain. Per-rule tests check the exact golden output.

For self-linting, run this command from the checkout:

```sh
mise exec -- golangci-lint run --build-tags integration,fixtures \
  --max-issues-per-linter=0 --max-same-issues=0 --uniq-by-line=false ./...
```

This includes integration tests and reports all findings. The repository's
`.golangci.yml` enables the company rules. Analyzer source and tests must pass
without suppressions or changes to the test fixtures.

Run the custom binary from the project that you want to lint:

```sh
/path/to/go-linters/bin/golangci-lint run ./...
```

It reads that project's `.golangci.yml`, including the `justtrack` configuration shown above.

## Adding more analyzers

See [Add a linter](docs/adding-linters.md) for implementation, fixtures, autofix tests, and release steps.
The bundle test discovers existing golden files without additional per-rule examples.

## Releases

After merging a release commit, create and push a new `v*` tag.
The bundle workflow runs tests and builds all four platform archives.
It runs the Go bundle integration test on the native Linux AMD64 binary before publication.
The release job uploads the archives and `SHA256SUMS` to GitHub.
Pull requests and main-branch pushes build archives without publishing releases.

The bundle release version and embedded golangci-lint version are separate.
Keep the upstream builder pin in the `mise.toml` bundle task, the embedded version in `.custom-gcl.yml`,
and the upstream license URL in the workflow aligned when upgrading golangci-lint.
Each archive includes the upstream runner's GPLv3 license as `LICENSE.golangci-lint`.

## funcmethod

**Autofix: No.**

Reports private package functions whose production callers belong to one receiver
type, even when the function does not access receiver fields:

```go
func (s *SetupSchemaService) updateTable() {
    buildSchemaUpdate()
}

func buildSchemaUpdate() {} // make it a method of SetupSchemaService
```

The intended refactor is:

```go
func (s *SetupSchemaService) updateTable() {
    s.buildSchemaUpdate()
}

func (s *SetupSchemaService) buildSchemaUpdate() {}
```

Ownership follows direct calls through private helper chains across the whole
package, including recursive groups and calls inside closures, `go`, and `defer`.
Pointer and value receivers of the same type share ownership, as do generic
instantiations and receiver aliases. A helper shared by multiple receiver types
is allowed.

Test files do not establish ownership and receive no diagnostics. Ownership is
inferred from methods and production entry points (exported functions, `init`,
`main`, package initializers, and escaped function values). Private helpers
unreachable from these entry points, such as a `planSchemaUpdate` called only
from tests, do not prevent their callees from belonging to a production receiver
type. This works whether or not tests are loaded.

The rule conservatively skips exported functions, unused functions, constructors, 
function values passed around as callbacks, functions reached from package 
initializers or unrestricted package functions, generic functions with their 
own type parameters, and names that collide with receiver fields or methods. 
Generated declarations receive no diagnostics, but their calls still count. 
It analyzes the files selected by the current build tags and platform.

No automatic fix is offered: converting helper chains requires adding receivers
and updating calls, including tests, while choosing pointer or value receivers.

Enable it in the target project's golangci-lint v2 configuration after rebuilding
the custom binary with `golangci-lint custom -v`:

```yaml
linters:
  enable:
    - funcmethod
  settings:
    custom:
      funcmethod:
        type: module
        description: reports private functions used only by a single receiver type that should be methods
        original-url: github.com/justtrackio/go-linters
```

## intest

**Autofix: No.**

Reports private package functions declared in production files that are reachable
from tests but not from production entry points. For example, a
`missingImageReferences` helper called only in `_test.go` should either move into
a test file or be removed with its obsolete test.

References include calls and function values, generic instantiations, and helper
chains across files, including recursive groups. Production entry points include
exported functions, methods, `init`, `main`, package initializers, and generated
code. Generated declarations, exported functions, methods, test declarations,
and completely unused functions receive no diagnostics. Exported functions and
methods are skipped because their callers cannot be inferred reliably within a
single package. Use `unused` for completely unused code.

Keep `run.tests: true` (the golangci-lint default). Without loaded tests, this rule
cannot identify test usage. Only files selected by the current build tags and
platform participate in the analysis. The aggregate `justtrack` plugin includes
this rule; for selective use, enable `intest`:

```yaml
linters:
  enable:
    - intest
  settings:
    custom:
      intest:
        type: module
        description: reports private production functions used only by tests
        original-url: github.com/justtrackio/go-linters
```

## iferrinline

**Autofix: Yes**, when a safe fix can be generated (see [Autofix](#autofix)).

`iferrinline` flags the pattern

```go
err := foo()
if err != nil { ... }
```

when `err` isn't referenced after the `if`, and suggests inlining it as

```go
if err := foo(); err != nil { ... }
```

Error variables are recognized by their type, so names such as `convErr` and
`listErr` are handled as well. The check must refer to the same variable assigned
by the preceding statement. Non-error values are skipped, even if named `err`.

It also handles multi-return assignments. When the other variables are
unused after the `if`, the suggestion is the same inline form:

```go
x, err := bar()
if err != nil { ... }
// ↓
if x, err := bar(); err != nil { ... }
```

When a companion variable (e.g. `x`) is used after the `if`, the fix hoists the
variables to declarations at the top of the enclosing function and switches
the assignment to `=`:

```go
var x SomeType
var err error
// ...
if x, err = bar(); err != nil { ... }
use(x)
```

### Autofix

The analyzer attaches a `SuggestedFix` for the simple-inline case, so
running the custom golangci-lint binary with `--fix` rewrites the source in-place.
Example:

```sh
cd /path/to/some/other/repo
/path/to/go-linters/bin/golangci-lint run --fix ./...
```

New declarations retain the existing function-top hoisting, renames, imports,
and type rendering. Existing leading `var` declarations remain unchanged;
generated declarations follow them. Initializers, inferred types, grouped
declarations, comments, and evaluation order are preserved.

When an inferred result has a private type from another package, the existing
fix can use an exported interface that preserves its public methods. If no such
interface exists or the choice is ambiguous, no automatic fix is offered.

Both `iferrinline` and `okinline` use the same compiler-safety check. It applies
the proposed edits in memory and type-checks the selected package using its
loaded imports, language version, and target sizes. Edits that cannot be proven
compiler-safe are withheld; the diagnostic remains and says `manual fix required`.

A standalone plugin checks only its own rule's edits, so a disabled rule cannot
block its safe fixes. The `justtrack` aggregate shares one plan for both rules
and also checks their combined edits.

Fixes that share function-level declarations or import edits are checked as a
group. If the original group cannot compile safely, the group is left unchanged
rather than generating a different transformation.

Shared declaration and import edits preserve the original resulting source
bytes, but cover common ownership boundaries so the fixer cannot apply
conflicting standalone groups together. A deferred group can be applied on a
later pass. Run read-only lint after `--fix` and repeat as needed; a successful
`--fix` exit alone does not prove that every fix was applied.

Each plan also has a distinct root cache identity, so changing between the
aggregate and standalone plugins cannot reuse the other selection's fixes.

This check covers compilation, not semantic equivalence. Review the changes and
compile the affected production and test packages before committing them.

## constlocal

Reports a private package-level string constant whose initializer spans several source lines
when all its references are inside one function or method.
The number of references does not matter. Nested closures belong to their enclosing function.
References are checked across files in the analyzed package variant. Uses outside function bodies prevent a report.
Test references count when test files are included in that variant; a production-only variant cannot see them.

Related constants declared in one `const (...)` block stay together at package scope when the checked private constants
span multiple functions or one is referenced outside a function body. A block used only by one
function is still reported. Separate declarations are checked independently.

Move the constant into its owning function:

```go
// Before
const query = `SELECT
name FROM views`

func List() string {
    return query
}

// After
func List() string {
    const query = `SELECT
name FROM views`
    return query
}
```

Local string constants whose initializers span several source lines and have exactly one reference are also reported:
inline their value at that reference, unless the reference is in a call argument.
Keep call-argument constants local so multiline SQL does not interrupt the call's argument list.
This includes raw strings combined with quoted string fragments. Single-line strings containing `\n`,
numbers, and other non-string constants are not reported by either check.
Local constants used several times remain valid, including references from nested closures.

Exported package constants, explicitly typed constants, unused constants, generated declarations,
and declarations in build-constrained files are skipped. Blocks with `iota` or implicit values are skipped.
A reference from generated code prevents a report. No automatic fix is offered.

The `justtrack` bundle includes this rule. To enable it individually, configure `constlocal` as a module plugin.

## declfilecheck

Reports package types and unexported constants and variables whose production users
belong to exactly one other file. Move the declaration to the reported file.
Ownership follows references through other declarations, including
recursive type groups, so a helper type used by another helper type inherits its
ultimate users. References within the declaration itself do not establish ownership.
Unused declarations are left to `unused`.

Exported types referenced in exported function or method signatures stay in their
current file. Dependencies inherit the local ownership of containing types that
stay, including unused types and types with multiple production users. This keeps
public schemas such as `Metadata`, `StreamMetadata`, and `StreamConsumerMetadata`
together without a filename convention. Use only in a function body does not
establish public-signature protection.

Linked schema structs stay together regardless of the filename or their callers.
A schema group has a root struct that references another nonempty struct in the
same file, and is not itself referenced by another nonempty struct in that file.
The root and its dependencies inherit local ownership. Field tags are not required.
Single structs, unrelated declarations in the same file, groups split across files,
and recursive groups without a root do not receive this exception.

Constructor maps stay with their local implementations when every value is a
constructor function declared in the same file and there are at least two distinct
constructors. Their factory types inherit this local ownership. Constructors may
instead live in other files of the same package when the map, its named factory
type, and the named interface returned by that factory are declared together.
This preserves shared interface, factory, and registration groups such as
`context_handler.go`. Every entry must be a direct constructor reference, with at
least two distinct constructors. Single constructors, repeated entries for one
constructor, and groups split across files do not receive this exception.
Constructor names and result types follow the same rules as `methodfilecheck`.

A named function type also stays with its implementations when a production slice,
array, or map literal registers at least two distinct functions declared in the
type's file. The collection can be inside another file's function or initializer.
Only direct function references count; duplicate entries, closures, function
variables, and registrations split across separate literals do not establish this
ownership. Functions from other files do not count toward the minimum.

A file containing multiple package types is treated as a type collection only
when its filename contains `types`, for example `request_types.go`. No declarations
in a type collection are reported. A single type is checked even in `types.go`.

Test references do not establish production ownership. Exported types used only
by implementation code are checked like unexported types. Functions and methods establish ownership in
their own file, preserving the receiver placement enforced by `methodfilecheck`.
Independent constant specs are checked separately. Constant blocks containing implicit
expressions or the built-in `iota` are considered as a unit to preserve their positional semantics. Multi-name
constant and variable specs also stay together. Constant and variable units containing
exported names or blank identifiers are skipped.

Generated files, files with build directives, and platform-specific filenames
are not move candidates or destinations. Their references still establish ownership
and prevent a shared declaration from being moved elsewhere. Only files selected
by the current build tags and platform participate in the analysis.

This rule is separate from `methodfilecheck`, which checks receiver placement and
method ordering. It offers no autofix: moving declarations can require import
changes, and moving variable initializers can affect initialization order.
The aggregate `justtrack` plugin enables it automatically. For selective use:

```yaml
linters:
  enable:
    - declfilecheck
  settings:
    custom:
      declfilecheck:
        type: module
        description: reports types and private constants and variables owned by one other production file
        original-url: github.com/justtrackio/go-linters
```

## methodfilecheck

**Autofix: No.**

Keeps receiver types and their methods in the same file unless their estimated
merged size exceeds `max-merged-lines` (default: 1000). At or below the limit,
each method in a different file is reported. Above the limit, additional files
are allowed when all their methods belong to one receiver type. Pointer and
value receivers count as the same type. Supporting types and package functions
are allowed in these files.

The estimate includes the receiver declaration, constructors, methods, attached
documentation and comments inside declarations, one blank line between declarations,
a package clause, and one deduplicated parenthesized import block for imports
used by those declarations. Physical source lines are used. Unrelated declarations
and package helpers are excluded. This is an estimate, not a simulated merge.
Only non-generated files selected for the analysis contribute.

`max-merged-lines` must be a positive integer. The `justtrack` bundle accepts it
under `methodfilecheck`, for example `methodfilecheck: {max-merged-lines: 1000}`.

Within the receiver's file, the first method must follow the type declaration
with only constructors in between.
A constructor is a package function named with a `New`, `Provide`, `Create`, or
`Build` prefix, exported or unexported, whose first result is the receiver type
or a pointer to it, alone or alongside a final error.
Constructors in the type's file must appear before its first method.

```go
// Before: the constructor appears after the first method.
type Service struct{}

func (s *Service) Start() {}
func BuildService() (*Service, error) { return nil, nil } // reported
func (s *Service) Stop() {}
```

Move the constructor before the methods:

```go
type Service struct{}

func BuildService() (*Service, error) { return nil, nil }

func (s *Service) Start() {}
func (s *Service) Stop()  {}
```

Methods for one receiver must remain contiguous relative to other receivers'
methods: once another receiver's methods appear, returning to the earlier
receiver is reported. Package functions and other non-method declarations between
methods do not interrupt a receiver's method group.

Pointer, value, and generic receivers and grouped type declarations are supported.
Receiver aliases are checked under their declared alias name. The same-file
requirement is waived when either the type's file or the method's file contains a
`//go:build` directive; ordering and method grouping are still checked. Test files
are checked, and generated files are skipped. Only files selected by the current
build tags and platform participate in the check.

No automatic fix is offered. Merge methods into the receiver file at or below
the limit. Above the limit, use cohesive files with one receiver type each.

Enable it after rebuilding the custom binary with `golangci-lint custom -v`:

```yaml
linters:
  enable:
    - methodfilecheck
  settings:
    custom:
      methodfilecheck:
        type: module
        description: keeps receiver types, constructors, and contiguous method blocks in the same file
        original-url: github.com/justtrackio/go-linters
        settings:
          max-merged-lines: 1000
```

## multilineblock

**Autofix: Yes.** Inserts the required blank lines.

Requires a blank line after blocks and before `if`,
`for` (including range), `switch` (including type switches), and `select` when
the preceding contiguous group of statements spans more than one source line.
This includes a single multiline assignment or several one-line statements.
One-line assignments may still touch the following block. Leading comments on
the first statement do not count toward the group's length. Existing blank lines
separate groups, and generated files are skipped.

```go
// Before: a multiline statement group touches the following control block.
name := "worker"
retries := 3
if name != "" { // reported: missing blank line before the block
    start(name, retries)
}
stop(name) // reported: missing blank line after the block
```

The automatic fix separates the group and the blocks:

```go
name := "worker"
retries := 3

if name != "" {
    start(name, retries)
}

stop(name)
```

When an assignment immediately precedes an `if` whose condition uses
one of the assigned variables, the assignment and check stay together. If earlier
statements make the group span multiple lines, the blank line is inserted before
the assignment instead. This includes multiple return values and compound
conditions such as `err == nil || status.Exists != nil`, including multiline
calls and assignments. Checks with an `if` initializer use the normal rule.

After-block spacing also covers standalone blocks and labeled control blocks.
No blank line is required before an enclosing closing brace or between `if`
and `else`. A deferred cleanup using a variable from the acquisition assignment
may immediately follow its `if err != nil` check. Other deferred calls require
the usual blank line.

The automatic fix inserts a blank line after the preceding statement, preserving
its trailing comment and keeping intervening comments attached to the block.
Rebuild the custom binary with `golangci-lint custom -v`, then enable:

```yaml
linters:
  enable:
    - multilineblock
  settings:
    custom:
      multilineblock:
        type: module
        description: requires blank lines after blocks and before control blocks following multiline statement groups
        original-url: github.com/justtrackio/go-linters
```

Run `golangci-lint run --fix` with the custom binary to insert the blank lines.

## multilinecallargs

Calls with two or more arguments can keep the argument list on one line.
When the list spans multiple lines, put each argument on its own line and
keep the opening and closing parentheses on separate lines from the arguments.
If the last argument is a multiline function or composite literal, all
arguments may start on the opening parenthesis line and the call may close
with `})`.
An expanded variadic slice may follow a composite literal on the same line
as its closing brace.
The last argument may also be a call with a multiline function or composite
literal in one of these layouts. This applies one level deep when both calls
open and close on the same lines as the literal.
The last argument may also be a nested call with two or more arguments
between its opening and closing parenthesis lines. Both calls must open and
close on the same lines. The rule checks the layout of the inner arguments
on the inner call. When fixing the inner call makes this layout valid, the
autofix keeps the outer call on the shared parenthesis lines.
The autofix prefers grouping individual variadic arguments when all of them are
composite literals and the slice type can be written without changing inference.
Other calls can join their arguments when the result fits within 240 characters
and the call contains no comments. When a call needs to wrap, the fix puts each
argument on its own line and groups variadic arguments when safe. The diagnostic
shows the slice form to use, such as `[]any{...}...` for `fmt.Sprintf`.
When the fixed arguments and slice opening fit on the call's opening line,
the fix keeps them there and closes the call with `}...)`.
Set `nested-call-max-length` to wrap single-line outer calls that have at least
two calls as arguments. The limit counts the source line through the outer
call's closing parenthesis. The fix puts each argument on its own line and
preserves individual variadic arguments and comments. The default `0` disables
this check. Set it under `multilinecallargs.settings` or under
`justtrack.settings.multilinecallargs` in the custom linter configuration.
Calls inside an `if` initializer are handled by `multilineifinit`.
An argument can itself span several lines. When extracting a single-line string
literal lets both the call statement and a new local constant fit within 240
characters, the autofix prefers extraction. It uses the parameter name, or
`text` for an unnamed or variadic argument, and adds a suffix to avoid collisions.
The `lll` linter applies its configured line length limit to the result.

```go
call(first, second, third)

call(
	first,
	second,
	third,
)
```

Generated files are skipped. The `justtrack` bundle includes this rule.

## multilineifinit

Requires function call expressions in `if` initializers to fit on one source
line. The autofix joins short calls with single-line arguments when the result
fits within 240 characters and the call contains no comments. Name long
arguments or move the call before the `if` if it needs several lines.

## noanonstruct

**Autofix: No.**

Requires a declared type name for non-empty structs in production Go files.
Checks literals, variable declarations, function signatures, and nested types.
Empty structs (`struct{}`) and all structs in `_test.go` files are allowed.
Direct struct type declarations (including aliases) are allowed; anonymous
structs nested inside them are still reported. No automatic fix is offered,
since naming and placing the new type requires a design decision.

```go
// Before: a non-empty anonymous struct in a production file.
var config struct { // reported: define a named type instead
    Name string
}
```

Declare a named type:

```go
type Config struct {
    Name string
}

var config Config
```

Enable it in the target project's golangci-lint v2 configuration after rebuilding
the custom binary with `golangci-lint custom -v`:

```yaml
linters:
  enable:
    - noanonstruct
  settings:
    custom:
      noanonstruct:
        type: module
        description: reports non-empty anonymous structs outside test files
        original-url: github.com/justtrackio/go-linters
```

## okinline

**Autofix: Yes.** Shares the safe-fix limitations of `iferrinline`.

Reports assignments to `ok` immediately followed by `if !ok` or `if ok`,
including function calls, map lookups, type assertions, and channel receives.
It shares scope preservation and autofix behavior with `iferrinline`.

When the assigned variables are only used inside the `if`, it keeps `:=`:

```go
event, ok := NormalizeDenormalizeEventType(s.events, eventType)
if !ok {
    return SetupTableStatus{}, newBadRequestError("eventType is not configured")
}
// ↓
if event, ok := NormalizeDenormalizeEventType(s.events, eventType); !ok {
    return SetupTableStatus{}, newBadRequestError("eventType is not configured")
}
```

When `event` is used afterward, it declares `event` and `ok` at the top of the
function and uses `=` so the value remains available:

```go
var ok bool
var event EventType
// ...
if event, ok = NormalizeDenormalizeEventType(s.events, eventType); !ok {
    return SetupTableStatus{}, newBadRequestError("eventType is not configured")
}
use(event)
```

Existing `=` assignments can also be inlined. Like `iferrinline`, it skips
multiline assignments and checks that already have an initializer. A `:=`
assignment whose `ok` is used afterward without a companion to hoist is left
alone.

Enable it after rebuilding the custom binary with `golangci-lint custom -v`:

```yaml
linters:
  enable:
    - okinline
  settings:
    custom:
      okinline:
        type: module
        description: reports ok assignments followed by `if !ok` or `if ok` that can be inlined
        original-url: github.com/justtrackio/go-linters
```

## methodorder

Requires methods to appear after their receiver type when that type is declared
in the same file. Go permits either order; this rule enforces declaration order
as a style convention. Pointer, value, and generic receivers are checked,
including types in grouped declarations and receiver aliases. Methods whose
receiver type is declared in another file are allowed. Test files are checked;
generated files are skipped.

Unexported functions and methods used exclusively by one other function or method
must also appear after
that caller when both are in the same file. References are resolved across the
package, including method values and method expressions. References from test
files are ignored for production functions and methods, so unit tests do not hide a helper's
sole production caller. Helpers declared in test files still count test references.
Repeated uses by the
same caller count once; self-recursion is ignored. Shared helpers, unused functions and methods,
package-level references, and recursive caller cycles are exempt.

```go
func (s *QueueService[T, F]) PurgeJobs() {} // reported

type QueueService[T any, F any] struct{}
```

The autofix moves the declaration and its attached comments after the receiver
type and caller as required. Declarations with compiler directives or shared
source lines require a manual edit.

Enable it after rebuilding the custom binary with `golangci-lint custom -v`:

```yaml
linters:
  enable:
    - methodorder
  settings:
    custom:
      methodorder:
        type: module
        description: reports methods before their receiver type and private helpers before their sole caller in the same file
        original-url: github.com/justtrackio/go-linters
```

## gosologger

**Autofix: Yes**, for error directives in literal format strings.

Requires `%w` for arguments implementing `error` in Gosoline `logger.Error`
calls, preserving the error chain. Requires `%s` for error arguments in
`logger.Warn`, `logger.Info`, `logger.Debug`, and `logger.Trace` calls.
Formatting, pointer arguments, and error directives have separate checks and
diagnostic categories within the same plugin. Unrelated loggers are left alone.

```diff
-logger.Error(ctx, "could not load record: %s", err)
+logger.Error(ctx, "could not load record: %w", err)
-logger.Warn(ctx, "retrying request: %w", err)
+logger.Warn(ctx, "retrying request: %s", err)
```

The rule uses type information to identify methods from
`github.com/justtrackio/gosoline/pkg/log`, including derived loggers,
embedded interfaces, and method expressions. It handles
multiple errors, explicit argument indexes, `*` width and precision, and `%%`.
Flags, widths, and precision are preserved when replacing a verb.

Format/type validation reuses Go's `printf` analyzer: for example, `%s` with
an integer, `%d` with a string, `%w` with a non-error, and a non-integer `*`
width or precision are reported. It also checks missing/extra arguments,
malformed directives, indexed arguments, and generic constraints, while
respecting `fmt.Stringer`, `error`, and `fmt.Formatter` behavior. Mismatches
require manual fixes, since the intended value or representation is unknown.

Pointer arguments are forbidden, including named pointer types, aliases,
`unsafe.Pointer`, and type parameters whose constraints allow pointers.
Pointer implementations of `error`, `fmt.Stringer`, or `fmt.Formatter` are
also reported when passed with a pointer static type. `%p` is forbidden even
for slices or maps. These findings require an explicit value or a deliberate
conversion such as `.String()`; dereferencing is not automatically safe.

Constant formats are validated, and error directives in literals can be
automatically fixed. Shared constants and concatenations require manual changes.
Dynamic formats cannot be validated, but pointer arguments are still checked.
Variadic slices hide their element values; literal expansions expose pointer
arguments, and format syntax is still validated for other expansions. Error
directive fixes skip expansions. Calls through stored method values are skipped.
Interfaces such as `any` or `error` can hide runtime pointer values that cannot
be inferred from their static types. The receiver and context are excluded from
pointer checks. Test files are checked, and generated files are skipped.

The rule is active in `justtrack`. To enable it individually after rebuilding:

```yaml
linters:
  enable:
    - gosologger
  settings:
    custom:
      gosologger:
        type: module
        description: enforces Gosoline error format directives by log level
        original-url: github.com/justtrackio/go-linters
```

Run `golangci-lint run --fix` with the custom binary to correct literal formats.

## Develop

```sh
go mod tidy
go test ./...
```

## multilinestringarg

Requires string literals that span source lines in function or method call arguments
to be declared as a variable or constant before the call. This includes literals
inside concatenations, conversions, and composite literals passed as arguments.
Single-line strings containing `\n` are allowed. Generated files are skipped;
test files are checked. Closure bodies are checked independently of the outer call.

```go
// Before:
rows, err := db.QueryContext(ctx, `SELECT name
FROM views`)

// After:
const query = `SELECT name
FROM views`
rows, err := db.QueryContext(ctx, query)
```

The `justtrack` bundle includes this rule. It reports findings without an autofix.
The `constlocal` rule preserves single-use multiline constants passed to calls.

## filelength

Reports Go files with more than 1000 physical lines by default, including comments and blank
lines. Test files are checked; generated files are skipped. The diagnostic is
attached to the package declaration:

```text
file has 1200 lines (limit 1000); split by domain responsibility; split large receivers into single-receiver files when their estimated merged size exceeds methodfilecheck max-merged-lines; otherwise keep each type and its methods in one file; preserve behavior and update callers; avoid arbitrary file chunks, forwarding-only wrappers, and lint suppressions
```

Choose cohesive domain responsibilities and give the resulting files meaningful names.
If a receiver's estimated merged size exceeds `methodfilecheck`'s
`max-merged-lines`, split its methods into cohesive files with one receiver type
per additional file. Otherwise keep the receiver and its methods together.
Set `filelength.max-lines` and `methodfilecheck.max-merged-lines` to the same value
in most projects; the former counts actual file lines and the latter estimates
only the declarations that belong to a receiver. Extract focused types when that
improves the design. Preserve validation, error handling, resource ownership, and
operation ordering. Avoid forwarding-only wrappers and lint suppressions used
only to satisfy the line limit.
The rule measures size; it does not infer responsibilities or validate the split.
There is no autofix. The `justtrack` bundle includes this rule.

To enable it separately:

```yaml
linters:
  enable:
    - filelength
  settings:
    custom:
      filelength:
        type: module
        description: reports large files with guidance to split by responsibility
        original-url: github.com/justtrackio/go-linters
```

Set a positive integer `max-lines` to override the default. With `justtrack`, use:

```yaml
linters:
  settings:
    custom:
      justtrack:
        settings:
          filelength:
            max-lines: 1500
```

With the standalone `filelength` plugin, use:

```yaml
linters:
  settings:
    custom:
      filelength:
        settings:
          max-lines: 1500
```

Merge these settings into the plugin configuration shown above. Zero, negative,
non-integer values, and unknown settings are rejected. Omitted or null
`max-lines` uses 1000.
