# sysml-v2-compiler

A SysML v2 and KerML front end in Go: it reads the textual notation, builds the
specification's own model of it, and resolves names across files and against the
standard library.

The grammar is not hand-written. The parser interprets the OMG pilot
implementation's Xtext grammars (`KerML.xtext`, `KerMLExpressions.xtext`,
`SysML.xtext`), and the semantic layer is ported from the pilot's Java, checked
against the pilot's own output (see [Conformance](#conformance)).

## Use

```go
w, err := sysml.NewWorkspace()
if err != nil { /* ... */ }
if _, err := w.Add("vehicle.sysml", src); err != nil {
	// a *sysml.SyntaxError with file, line and column
}
for _, d := range w.Resolve() {
	fmt.Println(d) // vehicle.sysml:12:9: cannot resolve "Engin" (searched from Vehicle)
}
```

`sysml.Parse` reads one file when names do not matter. A `Workspace` resolves
files against each other and the bundled standard library (`WithoutStandardLibrary`
turns that off). The model is generic: an `Element` has a metaclass name, a
source span and ordered properties named as in the specification; `IsA`,
`Children`, `Child`, `Text`, `IsTrue` and `Refs` read it. Every exported
identifier is documented; run `go doc github.com/quality-connected/sysml-v2-compiler/sysml`.

On top of the generic tree are three views a consumer that draws or tabulates
models can use without knowing how the metamodel encodes things:

- **`Workspace.Facts(e)`** gives the resolved properties of one element:
  - identity, owner, and members with how each is held (owning, feature,
    parameter, import, alias);
  - direction, the composite/reference and other feature flags, the portion
    kind, and multiplicity as numbers (`Upper == -1` for `*`);
  - typing, subsetting, reference subsetting, redefinition, specialization and
    conjugation, written or implied;
  - the ends of a connector or message and the feature each points to, with the
    source and target of a flow, message or succession;
  - the value expression (computed when possible, with its source text);
  - behaviour: entry, do and exit actions, successions and transitions with
    trigger, guard and effect, the condition of an `if` or `while`, and the kind
    of a control node. A succession end the source does not write is the step
    before or the member after it, marked implied;
  - requirement roles (subject, actors, stakeholders, objective, assumed and
    required constraints, and what a `satisfy` or `verify` targets);
  - a view's or package's `filter` conditions, and the documentation, comments
    and textual representations that annotate the element.
- **Evaluation** never guesses. `Workspace.Eval` gives a typed `Result`: a
  value, "not determined" when an input has no value, or "not evaluable" with
  the reason and the element responsible. Built on it:
  - `Matches` evaluates a `filter` condition for an element
    (`@SysML::PartUsage`, `@Safety and Safety::level > 2`);
  - `ViewContent` returns the elements a view's `expose`s bring in that pass its
    filters;
  - `EvalConstraint`, `EvalRequirement` and `EvalCalculation` say whether
    constraints hold and what a calculation gives, including calls of the
    model's own calculations;
  - a number with a unit (`1800 [kg]`) is a `Quantity` that carries its unit.
    Units of the same quantity convert through the library's conversions
    (`3 [m] + 2 [km]` is `2003 [m]`), and derived units work
    (`100 [km] / 2 [h]` is `50 [km/h]`, and `5 [kg] * 2 [m/s^2]` equals
    `10 [N]`); units of different quantities do not mix.
- **`LibraryFiles`** returns the standard library's files (path, language,
  source) for a consumer that wants to show them; `Workspace.FileOf` names the
  file of a library element `library:` and that path.

## Command line

```
go install github.com/quality-connected/sysml-v2-compiler/cmd/sysmlc@latest

sysmlc check   [-nolib] <file or directory>...   syntax errors and unresolved names
sysmlc resolve [-nolib] <file or directory>...   each reference and its target
sysmlc implied [-nolib] <file or directory>...   the relationships the specification implies
sysmlc facts   [-nolib] <file or directory>...   the resolved facts about each element
sysmlc eval    [-nolib] <file or directory>...   values, constraint results and calculations, or why not
sysmlc lsp                                       a language server on stdin/stdout
sysmlc dump    [-spans] <file>...                the model as a tree
```

Exit status: 0 nothing to report, 1 problems in the models, 2 usage or I/O error.

## Language server

`sysml-lsp` (or `sysmlc lsp`, the same server) runs a Language Server Protocol
server on standard input and output, so an editor or a platform gets the
compiler's knowledge as you type:

```
go install github.com/quality-connected/sysml-v2-compiler/cmd/sysml-lsp@latest

sysml-lsp                         # standard input and output
sysml-lsp -listen 127.0.0.1:2087  # a TCP address; each connection gets a server of its own
sysml-lsp -library-cache dir      # where the standard library files are written
sysml-lsp -virtual-library        # send library files as sysml-library: URIs instead
sysml-lsp -version
```


- diagnostics: syntax errors (all of them), unresolved names and constraint
  violations, as the file changes, for every model file in the editor's folders
  (files created, changed or deleted outside the editor are picked up; the
  client can limit this to open files or exclude paths with
  `initializationOptions`);
- hover (kind, qualified name, types, supertypes, computed value,
  documentation), go to definition (including into the standard library, which
  opens from a cache directory), find references and rename;
- outline (document symbols), workspace symbol search, and completion of names
  in scope, qualified names after `::`, and keywords.

The server loads the `.sysml` and `.kerml` files under the workspace folders,
so names resolve across files, and the editor's unsaved buffers take precedence.
It skips directories of build output and dependencies (`target`, `build`, `out`,
`dist`, `node_modules`, and names starting with a dot) and loads at most 2000
files and 8 MiB; what it leaves out it reports in its log, and the files open in
the editor are always analysed. An analysis that takes more than a minute is
abandoned, and each open file says so. `sysml-lsp` exits when its input ends or
the editor's process is gone.
Besides the standard requests, the server answers `sysml/libraryFiles` (the
standard library's model files, each `{path, uri}`) and `sysml/libraryFile`
(`{uri}` to `{path, text}`), so a client can list and show the library without
reading it from disk; hover, go to definition and the outline work inside a
library file, which stays read-only and is not added to the user's files when
the client opens it.

Point any LSP client at the command `sysml-lsp` for the file types `sysml`
(`.sysml`) and `kerml` (`.kerml`). For a client that connects over a socket,
such as a web editor through a proxy, use `-listen`.

Quality Connected publishes a VS Code extension that runs this server, with diagrams
and traceability on top: *SysML v2 Language Support by Quality Connected* on the
Marketplace. It is a separate, proprietary product and not part of this repository.

### Embedding the server

To host language servers inside a Go program, such as a web service with a
session for each browser tab, use the `lsp` package instead of the process. A
`lsp.Host` holds what sessions share: the model of the standard library is built
once, so a session costs only its own documents, and a bound on how many
sessions compute at once. A `Session` serves one client, over a framed stream
(`Serve`) or whole messages such as WebSocket frames (`ServeMessages`):

```go
host := lsp.NewHost(lsp.Options{MaxDocuments: 200, MaxBytes: 8 << 20})
session, _ := host.NewSession()
session.SetDocument("file:///imports/1.sysml", text, sysml.SysML) // read-only for the client
err := session.ServeMessages(ctx, conn)
```

The package reads no files and ignores the client's root and workspace folders;
the program supplies other documents with `SetDocument`. A request is cancelled
by `$/cancelRequest` or its context, and an edit abandons a resolution it has
made obsolete. Limits, hooks, `Stats`, panic isolation and the library's
`sysml-library:///` addresses are described in the package documentation. It
builds for `GOOS=js GOARCH=wasm`.

A program can add requests and diagnostics of its own with
`lsp.Options.Extension`; `lsp/command` runs the server on standard input and
output with one.

## What is and is not covered

- **Syntax:** all of SysML v2 and KerML, including expressions. All 404 models
  in the release (library and examples) parse, and every node the parser makes
  is a metaclass and property the metamodel defines.
- **Structure:** the parser's post-processing and the pilot's adapters that give
  the tree its shape (relationship ends, parameter directions, result
  parameters, default multiplicities).
- **Names:** the KerML/SysML scoping rules, including imports, redefinition,
  feature chains and the standard library.
- **Implied relationships:** the default supertypes, cross features, featuring
  types and binding connectors the specification adds are computed on request
  (`ImpliedGeneralizations`, `ImpliedFeaturingTypes`, `ImpliedBindings`,
  `sysmlc implied`) and match the pilot for 99.86% of the 99,685 in the standard
  library. `Materialize` writes them into the tree as elements marked
  `isImplied`; `sysmlc dump -implied` shows them.
- **Validation:** `Workspace.Validate` and `sysmlc check` apply the structural
  constraints of the specification, and check that a value bound to a feature
  (`= ...`) conforms to the feature's types when the value's type is certain from
  the source: literals, a number in a unit (by the quantity types measured in
  that unit), and references to features and feature chains. The other
  constraints are not checked yet.
- **Evaluation:** expressions over literals and values, arithmetic, comparison
  and boolean operators, calls of the model's own calculations, constraints,
  views and filters. Calls of library functions are mostly not evaluated (287
  of the library's 394 functions have no body).
- **Known gaps:** the release's example models resolve, and validation reports
  three diagnostics in the SysML ones, one of which may be a false positive
  ([#46](https://github.com/quality-connected/sysml-v2-compiler/issues/46)).
  There are no typed accessors per metaclass.

## Status

The work that remains is tracked as [GitHub issues](https://github.com/quality-connected/sysml-v2-compiler/issues):
the remaining differences from the pilot, behaviour rules not yet confirmed
against it, and the validation constraints not yet checked. Releases and what
changed in each are in [CHANGELOG.md](CHANGELOG.md).

## Conformance

The tests compare against the pilot implementation's XMI for the standard
library (pinned in `UPSTREAM`): all 94 library files match structurally
exactly, and 19,116 of the 19,119 name references (99.98%) resolve to the same
element the pilot chooses. The remaining differences are listed and ratcheted in
`internal/conformance`. The XMI files (25 MB and 120 MB) are fetched by
`tools/fetch-oracle.sh` into `.oracle/`; tests that need them skip when absent
and run in CI.

## Layout

| Path | |
|---|---|
| `sysml/` | the public API |
| `cmd/sysmlc/`, `cmd/sysml-lsp/` | the commands |
| `lsp/`, `internal/lspcmd` | the language server, and what runs it as a command |
| `internal/grammar`, `internal/syntax` | Xtext grammar loader and the parser |
| `internal/schema` | the metamodel, generated from `SysML.ecore` |
| `internal/model`, `internal/postprocess` | the element tree and its post-processing |
| `internal/semantics` | structure, implicit types, scoping and resolution |
| `internal/library` | the embedded standard library |
| `internal/conformance` | comparison with the pilot's output |

## Licence

Eclipse Public License 2.0. The grammars, metamodel and library are from the
OMG SysML v2 release and pilot implementation; see `NOTICE`.
