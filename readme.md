# go-linters

Custom golangci-lint bundle with two independent groups. `justtrack` checks general Go conventions. `multi-tier-architecture` enforces a layered application design. `httpauthz` is a separate, opt-in check.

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

`justtrack` runs `cfgstruct`, `constlocal`, `declfilecheck`, `funcmethod`, `gosologger`, `intest`, `iferrinline`, `methodfilecheck`, `methodorder`, `mockerylayout`, `mockerytest`, `multilineblock`, `noanonstruct` and `okinline`.
It does not enforce an application architecture. Do not enable individual plugins already included in an enabled group.

Existing lint commands remain unchanged when mise is activated or its shims are on `PATH`.
For an isolated shell, load the repository's tooling explicitly:

```sh
mise exec -- golangci-lint run --build-tags integration,fixtures ./...
```

`latest` does not continuously update installed tools.
Refresh it with `mise upgrade github:justtrackio/go-linters`, or add that command to the shared lint task.
A committed `mise.lock` can retain an older version.
New releases can introduce lint failures on unchanged branches.

## Internal package boundaries

Enable `multi-tier-architecture` to run all the rules below, from `layerlayout` through `layertestisolation`.
Enable individual rules instead if a module is still migrating. All skip generated code. Only `layertestisolation` checks tests.

`layerimports` checks a direct import only when **both** packages belong to recognized layers under the same module's `internal/` directory.
The first directory after `internal/` determines the layer. For example, `internal/model/api` belongs to `model`, but `internal/legacy/services` does not belong to `services`.

| Importing layer | Allowed layers |
| --- | --- |
| `gateways` | `gateways`, `workflows`, `model` |
| `consumers` | `consumers`, `workflows`, `model` |
| `subscribers` | `subscribers`, `workflows`, `model` |
| `workflows` | `services`, `model` |
| `services` | `services`, `repositories`, `clients`, `model` |
| `repositories` | `repositories`, `model` |
| `clients` | `clients`, `model` |
| `model` | `model` |

Two workflow packages cannot import each other, even in one direction. Extract shared operations into a service.
The rule does not check calls within a package or follow transitive imports.

`layeraccess` applies the same table to method calls and method values, even when the file has no forbidden import.
For example, `repo := w.orders.Repository(); repo.Save(ctx)` still makes the workflow responsible for storage.
Expose `Save` on the orders service instead. The rule checks the static receiver and the method's declaring package, including promoted methods.
It does not guess the implementation behind a local interface.

`layerlayout` reports packages under `internal/` without a recognized root, layers nested inside other layers and repositories grouped by storage engine.
For example, move `internal/repositories/mysql` to a capability such as `internal/repositories/invoices`, with `mysql.go` beside `repository.go`.
Use only the layers you need.

To run both groups, register and enable them in your `.golangci.yml`:

```yaml
version: "2"
linters:
  enable: [justtrack, multi-tier-architecture]
  settings:
    custom:
      justtrack: {type: module, original-url: github.com/justtrackio/go-linters}
      multi-tier-architecture: {type: module, original-url: github.com/justtrackio/go-linters}
```

## Gateway composition

`gatewaycomposition` reports a registered HTTP handler that runs two distinct workflows on the same execution path.
For example, if a handler creates a customer and then starts a subscription, move both steps and the decision about what to do on failure into one workflow.
Keep binding, authorization, validation and response mapping in the handler.

The check follows concrete workflow `Execute` calls through local helpers in `internal/gateways`.
This includes handler fields wired through `httpserver.With` and callbacks forwarded through generic helpers to `BindR` and `BindNR`.
It allows mutually exclusive dispatch, multiple routes on the same handler, repeated calls to the same workflow and endpoints without a workflow.
It does not guess which implementation an interface selects.

## Consumer and subscriber composition

`consumercomposition` applies the same sequencing rule to message processing in `internal/consumers` and `internal/subscribers`.
It checks `Consume` and `Handle` methods, plus `Transform` and `Persist` on subscribers, with a context followed by message input.
Filter events, validate input and decide whether to acknowledge or retry in the callback.
If processing one event requires both creating an invoice and notifying the customer, call one workflow that owns both steps.
Dispatching different events to different workflows is fine. The check follows local helpers, not dynamic interface calls.

## Workflow boundaries

The workflow rules apply only to the module's `internal/workflows` package and its subpackages, not to paths such as `internal/legacy/workflows`.

`workflowstructure` treats each exported struct as one operation.
For example, put `CancelOrder`, `NewCancelOrder` and `CancelOrder.Execute` together in `cancel_order.go`.
Give `Execute` a `context.Context` as its first argument and make it the only exported method.
Keep helpers private. Shared interfaces, aliases and private types can live in separate files.
Export constructors, not standalone business functions. The rule recognizes `New<Type>` by name without prescribing its signature.
Additional constructors can return the workflow or a pointer to it as their first result.

`workflowcomposition` checks dependencies that `layerimports` cannot see inside one package.
Do not store, embed or construct another workflow, call its methods or use them as callbacks. This includes private methods.
If `CancelOrder` and `ReturnOrder` both release inventory, inject the inventory service into both workflows.
The rule uses concrete Go types. It does not infer which workflow might implement an interface.

`workflowstate` reports writes to fields of a shared workflow in `Execute` and in private helpers it calls.
Initialize dependencies in the constructor. Pass request data as arguments instead of writing `w.scope = scope`.
The rule does not prohibit a service from updating its own cache.

## Services and dependency resolution

`servicestructure` expects a capability such as `internal/services/inventory` to declare its primary `Service` struct in `service.go`.
It checks packages with exported structs. Interface-only packages need no placeholder service.
Services can have multiple public methods, compose other services and define helper types.

`dependencyencapsulation` checks exported dependency fields on workflows and the primary `Service`.
Keep fields such as `orders orders.Repository` private so callers cannot replace them after construction.
Configuration, model values and response fields can remain public.
Do not return a repository or client from a public method on `Service`, or a service from a workflow's `Execute`.
For example, expose `Cancel(ctx, id)` instead of `Repository() orders.Repository`. Callers need the operation, not access to the store.
This check applies to results, not parameters. Constructors can return the dependencies they build.

`dependencynaming` checks fields, local variables and parameters in production code.
Name workflows for the action (`cancelSubscription.Execute`), and services and repositories for the capability
or data (`inventory.Reserve`, `orders.Find`). Avoid generic names such as `workflow`, `svc` and `repo`,
and redundant suffixes such as `Workflow`, `Service`, `Repo` and `Repository`.
The check uses dependency types and direct assignments, including a workflow's `Execute` method value.
It does not infer a dependency from a callback signature or enforce an exact replacement.

`dependencybundle` checks gateways, consumers, subscribers, workflows and services.
Give each component its dependencies directly. Do not retain a collection such as `repositories.Set`, pass it to a constructor
or resolve it in a provider just to extract one field. Call `orders.Provide` instead of `repositories.Provide` if you need only orders.
This also applies to nested collections and a component's own `Dependencies` struct.
The rule looks for typed dependencies inside data-only structs. It leaves configuration, infrastructure-only groups,
transaction callback parameters and standalone type declarations alone.

`dependencyresolution` checks registered HTTP handlers, workflow `Execute` methods, service operations and message processing.
Resolve dependencies at startup. For example, call `inventory.Provide` in `NewCancelOrder`, then call `w.inventory.Release` in `Execute`.
The check follows statically resolved helpers to Gosoline's `appctx.Get` and `appctx.Provide` and recognizes constructors by their result types.
For example, construct a client or a concrete implementation of `Repository` in the service constructor, not on each call. `NewOptions` returning configuration is fine.
Handler factories, workflow and service constructors, model creation and calls to injected dependencies are allowed.

During setup, use the owning package's constructor or provider instead of `&orders.Cancel{}`, `new(inventory.Service)`
or `var cancel orders.Cancel`. These forms can leave dependencies uninitialized. This applies outside the declaring
package, including `cmd`, to workflows and primary services with at least one field. Nil pointer declarations,
zero-field components, model values, tests and generated code are unaffected.

## Request context

`requestcontext` checks arguments passed to `context.Context` parameters in recognized layers.
In a Gin handler, pass `c.Request.Context()`, not `c`. When a context is available, pass it on instead of starting over with `context.Background()` or `context.TODO()`.
Derive timeouts and cancellation from that context. Explicit `context.WithoutCancel(ctx)` is allowed.

## HTTP transport isolation

`transportisolation` keeps inbound HTTP handling out of workflows, services, repositories and model packages.
Keep Gin and Gosoline HTTP server imports at the edge. Bind input there and pass `context.Context` and typed values into the workflow.
The rule rejects references to `net/http`'s `Request`, `ResponseWriter`, `Handler` and `HandlerFunc`.
HTTP status and method constants, headers and outbound clients are allowed.

## Repository contracts and storage

`repositorystructure` checks capability packages directly under `internal/repositories`.
Declare `type Repository interface` in `repository.go`. Put the implementation in a separate file such as `mysql.go`.
Additional interfaces are fine. The repository root and private infrastructure such as `internal/repositories/internal/mysqltx` do not need a contract.

Keep database handles, transactions and query builders out of repository method signatures.
For example, expose `Find(ctx, customerID)` rather than `Find(ctx, *sql.Tx, customerID)`.
The implementation owns the query and the transaction.

`storageisolation` checks for database operations outside repositories in the other recognized layers.
It identifies database access by Go type and package (`database/sql` and Gosoline `sqlc` and `sqlr`), not by method names like `Get` or `Query` alone.
Calling a repository, embedding `sqlr.Entity` in a model and checking `sqlr.ErrNotFound` are allowed.

## Unit-test isolation

`layertestisolation` checks imports of the module's own Mockery `mocks` packages in unit tests.
Mock the layer the code talks to directly. A gateway test should exercise request and response handling without rebuilding the workflow's dependencies.

| Unit test | Do not import mocks from |
| --- | --- |
| Gateway, consumer or subscriber | Services, repositories, clients |
| Workflow | Repositories, clients |
| Service | Gateways, workflows |

Using mocks is optional. Tests in `integration_test.go`, `*_integration_test.go` or files that require the `integration` build tag can exercise multiple layers.

## HTTP authorization

`httpauthz` is separate from `justtrack`. To run it in CI:

```sh
go run github.com/justtrackio/go-linters/cmd/httpauthz@<version> -test=false ./...
```

In the golangci-lint bundle, register and enable `httpauthz` the same way as `justtrack` above.

Routes on `httpserver.Router` must declare a policy via `httpserver.Bind(authz.Decorate(...))`
or use `authzhttp.Exempt(handler)` with a `// authz:exempt <reason>` comment immediately above
the route statement or the exemption call. The linter checks the decision, not its mode or contents.
Use an inline `httpserver.With` callback with `HandleWith`. The check does not trace interface dispatch or other routers.

## Rules

| Rule | Autofix support |
| --- | --- |
| `cfgstruct` | No |
| `constlocal` | No |
| `declfilecheck` | No |
| `funcmethod` | No |
| `gosologger` | **Yes**, for literal format strings |
| `intest` | No |
| `iferrinline` | **Yes**, when a safe fix can be generated |
| `methodfilecheck` | No |
| `multilineblock` | **Yes** |
| `noanonstruct` | No |
| `okinline` | **Yes**, when a safe fix can be generated |
| `methodorder` | No |
| `mockerylayout` | No |
| `mockerytest` | No |

Apply supported fixes by running the custom binary with `--fix`:

```sh
cd /path/to/some/other/repo
/path/to/go-linters/bin/golangci-lint run --fix ./...
```

## cfgstruct

Use a config struct when a function reads multiple options under the same dotted prefix.
The rule checks Gosoline `cfg.Config` getters, including `Get`, `GetString`, and `GetInt`.
It reports distinct constant keys on the same config receiver, including nested keys with a common ancestor.
Repeated reads of one key, separate receivers, and separate functions do not form a group.
Dynamic keys and generated files are not checked.

Replace separate reads such as `config.GetString("invoice_import.cutoff")` and
`config.GetInt("invoice_import.max_pages")` with a config struct:

```go
type ImportSettings struct {
	Cutoff   string `cfg:"cutoff"`
	MaxPages int    `cfg:"max_pages" default:"10"`
}

func readSettings(config cfg.Config) (ImportSettings, error) {
	var settings ImportSettings
	err := config.UnmarshalKey("invoice_import", &settings)
	return settings, err
}
```

The diagnostic names the shared prefix and recommends `UnmarshalKey` to populate the struct.
Preserve defaults and application-specific validation when you convert the reads.
The rule runs through `justtrack` and does not offer an autofix.
It does not trace receiver aliases or calls through helper functions.

## mockerylayout

Checks Go files generated by Mockery's Testify template. Put reusable mocks in
`mocks/<Interface>.go` with `package mocks`. Name the mock type after the
interface; for a private interface, the mock type may capitalize the first letter.
A mock generated in the interface's own package may use `<Interface>_test.go`
instead, for example to avoid an import cycle.

The rule is part of `justtrack`. To see its diagnostics, allow golangci-lint to
report on generated files. This setting also applies to other enabled linters:

```yaml
linters:
  exclusions:
    generated: disable
```

Fix the Mockery configuration and regenerate, rather than editing generated Go.
The rule checks output on the current build, not the YAML configuration.
For reusable mocks, it checks the filename, Go package, and immediate directory
name. Mockery's output does not identify the source package, so the rule cannot
verify that `mocks/` is beside the original interface.

## mockerytest

Generate Testify mocks with Mockery instead of writing structs that embed or
store `mock.Mock`. In Go tests, configure expectations with typed methods
instead of string-based calls to Testify's `Mock.On`:

```go
repo.EXPECT().Get(ctx, id).Return(item, nil)
```

Regenerate older mocks if they do not expose `EXPECT()`. The rule leaves
generated code, plain fakes, and unrelated `On` methods alone. It is part of
`justtrack` and works with the default generated-file exclusions. Keep
`run.tests: true` (the golangci-lint default) to check expectation calls.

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
Context accessors recognized by `methodorder` stay with their key type.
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

When a companion variable (e.g. `x`) is used after the `if`, the fix declares
it immediately before the `if` and switches the assignment to `=`. A newly
declared error or `ok` variable may stay at the top of the function when that
preserves its original binding:

```go
var err error
// ...

var x SomeType
if x, err = bar(); err != nil { ... }
use(x)
```

If a local name hides the companion's type or package, the fix declares that
companion at the function top when the assignment is directly in the function
body and the move is safe. Inside a nested block or loop, the diagnostic
remains without an automatic fix so the binding is not moved across scopes.

### Autofix

The analyzer attaches a `SuggestedFix` for the simple-inline case, so
running the custom golangci-lint binary with `--fix` rewrites the source in-place.
Example:

```sh
cd /path/to/some/other/repo
/path/to/go-linters/bin/golangci-lint run --fix ./...
```

If declaring a local binding would shadow a name used by the assignment's
right-hand side, the diagnostic requires a manual fix instead of inventing a
new variable name. Safe fixes preserve required imports and type rendering.
Existing leading `var` declarations remain unchanged; generated top declarations
follow them. In nested blocks, the fix declares new bindings before the `if`
when moving them to function scope would change their meaning. Initializers,
inferred types, grouped declarations, comments, and evaluation order are preserved.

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

Reports a private package-level constant when all its references are inside one function or method.
The number of references does not matter. Nested closures belong to their enclosing function.
References are checked across files in the analyzed package variant. Uses outside function bodies prevent a report.
Test references count when test files are included in that variant; a production-only variant cannot see them.

Move the constant into its owning function. If it has one reference, use its value directly instead:

```go
// Before
const query = `SELECT name FROM views`

func List() string {
    return query
}

// After
func List() string {
    return `SELECT name FROM views`
}
```

Local constants with exactly one reference are also reported: inline their value at that reference.
An exception applies when the initializer spans several source lines and the reference is in a call argument.
Keep these constants local so multiline SQL does not interrupt the call's argument list.
This includes raw strings combined with quoted string fragments. Single-line strings containing `\n` still qualify for inlining.
Local constants used several times remain valid, including references from nested closures.

Exported package constants, explicitly typed constants, unused constants, generated declarations,
and declarations in build-constrained files are skipped. Blocks with `iota` or implicit values are skipped.
Two or more adjacent constants in the same `const` declaration are also skipped when their first
word matches case-insensitively, as in `metricRequestCount`, `metric_request_size`, and `MetricTotalDuration`.
Camel-case transitions and underscores separate words.
A reference from generated code prevents a report. No automatic fix is offered.

The `justtrack` bundle includes this rule. To enable it individually, configure `constlocal` as a module plugin.

## declfilecheck

Reports unexported package types, constants, and variables whose production users
belong to exactly one other file. Move the declaration to the reported file.
Ownership follows references through other private declarations, including
recursive type groups, so a helper type used by another helper type inherits its
ultimate users. References within the declaration itself do not establish ownership.
Unused declarations are left to `unused`.

A file containing a type used by at least two other production files is treated
as a package type collection: no declarations in that file are reported.
Both exported and unexported types establish a collection, and ownership follows
type dependencies. The exemption uses references, not the filename. Uses in the
declaration's own file and in tests do not establish a shared collection.

Test references do not establish production ownership. Exported declarations and
functions establish ownership in their own file; methods do too, preserving the
receiver placement enforced by `methodfilecheck`. Context key types with a read
and write accessor stay with their `methodorder` group. Adjacent constants in
the same declaration use the same name grouping as `constlocal` and are checked
together against the combined set of production users. Independent
constant specs are checked separately. Constant blocks containing implicit
expressions or the built-in `iota` are considered as a unit to preserve their
positional semantics. Multi-name constant and variable specs also stay together.
Units containing exported names or blank identifiers are skipped.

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
        description: reports private types, constants, and variables owned by one other production file
        original-url: github.com/justtrackio/go-linters
```

## methodfilecheck

**Autofix: No.**

Keeps receiver types and their methods in the same file. Within that file, the
first method must follow the type declaration. Constructors and context
accessors for keys declared there may appear in between.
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

No automatic fix is offered. Move declarations to keep the type, constructors,
and method groups together.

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

When `event` is used afterward, it declares `event` before the `if` and uses
`=` so the value remains available. A newly declared `ok` may be placed at the
top of the function when safe:

```go
var ok bool
// ...

var event EventType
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

**Autofix: No.**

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

Context value accessors stay with their key type. A package-level reader and
writer form a group when they return the result of `context.Context.Value` and
`context.WithValue` respectively, using literals of the same private empty
struct key type. This includes readers that return a type-asserted value and
its `ok` result. Declare the accessors together directly after the key's type
declaration in the same file, in either order. When a single `type` block
declares several keys, keep each key's accessors in their own consecutive run
after that block. The sole-caller rule gives way to this placement. Cross-file
checks skip generated and build-constrained files.

```go
func (s *QueueService[T, F]) PurgeJobs() {} // reported

type QueueService[T any, F any] struct{}
```

Move the method and its comments below the type declaration to resolve the
diagnostic. No automatic fix is offered.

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
