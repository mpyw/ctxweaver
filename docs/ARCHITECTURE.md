# ctxweaver Architecture

This document describes the architecture and design decisions of ctxweaver.

## Goals

1. **Weave statements into context-aware functions** - Automatically insert/update code at function entry points
2. **User-defined templates** - Full flexibility in what gets inserted
3. **Performance at scale** - Handle large codebases efficiently
4. **Preserve code integrity** - Never lose comments or formatting
5. **Configuration-driven** - YAML config for complex settings

## Non-Goals

- Import ordering/formatting (use `goimports`/`gci` for that)
- Linting or error detection (see `goroutinectx` for that)
- Runtime code generation

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                        ctxweaver                            │
├─────────────────────────────────────────────────────────────┤
│  CLI Layer (cmd/ctxweaver)                                  │
│  - Flag parsing                                             │
│  - Config loading                                           │
├─────────────────────────────────────────────────────────────┤
│  Config Layer (config/)                                     │
│  - YAML config parsing                                      │
│  - Carrier definitions, with optional templates             │
│  - Carrier registry                                         │
├─────────────────────────────────────────────────────────────┤
│  Template Layer (template/)                                 │
│  - Go template parsing                                      │
│  - Variable substitution                                    │
│  - Built-in functions (quote, backtick, rest)               │
├─────────────────────────────────────────────────────────────┤
│  Processor Layer (processor/)                               │
│  - packages.Load for type info                              │
│  - DST-based transformation                                 │
│  - Statement detection/matching                             │
│  - Import management                                        │
└─────────────────────────────────────────────────────────────┘
```

## Key Design Decisions

### 1. DST over AST

**Decision**: Use [dave/dst](https://github.com/dave/dst) (Decorated Syntax Tree) instead of `go/ast`.

**Rationale**:
- AST does not preserve comment positioning relative to nodes
- Code generation with AST often loses or misplaces comments
- DST explicitly tracks decorations (comments, whitespace) per node
- Allows round-trip parsing → modification → printing without information loss

### 2. packages.Load Strategy

**Decision**: Load all target packages in a single `packages.Load()` call.

**Rationale**:
- `packages.Load()` is expensive (~100ms+ startup overhead)
- Calling it per-file or per-package is prohibitively slow
- Single load with type info provides accurate import resolution

**Implementation**:
```go
cfg := &packages.Config{
    Mode: packages.NeedName |
          packages.NeedFiles |
          packages.NeedSyntax |
          packages.NeedTypes |
          packages.NeedTypesInfo |
          packages.NeedImports,
}
pkgs, err := packages.Load(cfg, patterns...)
```

### 3. YAML Configuration

**Decision**: Use YAML config file instead of CLI flags for complex settings.

**Rationale**:
- Templates can be multi-line
- Multiple imports are common
- Custom carriers need structured data
- Easier to version control and share

**Structure**:
```yaml
template: |
  {{.CtxParam}}, span := tracer.Start({{.CtxParam}}, {{.FuncName | quote}}{{rest}})
  defer span.End()
# Or load from file:
# template:
#   file: ./templates/trace.tmpl

package_files:
  - filename: ctxweaver_tracer.go
    template: |
      var tracer = otel.Tracer({{.PackagePath | quote}})
    imports:
      - go.opentelemetry.io/otel

packages:
  patterns:
    - ./...
  regexps:
    only: []      # Only process packages matching these (empty = all)
    omit:         # Skip packages matching these
      - /mock/
      - _test$

functions:
  types:          # Enum: "function" | "method" (default: both)
    - function
    - method
  scopes:         # Enum: "exported" | "unexported" (default: both)
    - exported
    - unexported
  regexps:
    only: []      # Regex patterns - only process matching (empty = all)
    omit: []      # Regex patterns - skip matching

carriers:
  - package: net/http
    type: Request
    template: |           # Required: in place of the top-level template
      ctx, span := tracer.Start({{.CtxParam}}.Context(), {{.FuncName | quote}}{{rest}})
      defer span.End()
      {{.CtxParam}} = {{.CtxParam}}.WithContext(ctx)

test: false
```

### 4. context.Context Is the Only Built-in Carrier

**Decision**: Build in `context.Context` only. Every other carrier comes from the config, with a template of its own.

**Rationale**:
- Whether a carrier needs the new context written back depends on the tracing library as well as the carrier. New Relic only reads the context. OpenTelemetry, Datadog and Laravel Go return a new one.
- A template such as `{{.CtxParam}}, span := ...Start({{.CtxParam}}, ...)` does not compile for a carrier that is not a `context.Context`. Built-in carriers turned it into broken handlers, with no config of the user's to fix.
- The write-back differs per framework, and some of them mutate state the framework shares. That choice belongs in the user's config, where it is visible.

**Rejected**:
- Built-in carriers with an embedded `carriers.yaml`, toggled by `carriers.default`. They only knew how to read the context, which is not enough for libraries that return a new context.
- A write-back expression on each carrier. The write-back depends on the tracing library too, so it belongs in the template.

- An `accessor` on each carrier, appended to the parameter to read the context as `{{.Ctx}}`. It was removed for the same reason: the template already spells out how to reach the context when it writes it back, so the accessor split one carrier's shape across two fields. It let one top-level template that only reads the context, such as New Relic's, serve every carrier, but that saved only a line per carrier.

### 5. Per-Carrier Templates

**Decision**: A carrier must set `template`, used in place of the top-level `template` for the functions it matches. The top-level template is for `context.Context` only, and `{{.CtxParam}}` is always the parameter itself.

**Implementation**: The schema requires `template` on each carrier. `processor.WithCarriers` registers the carriers and parses their templates when the processor is built, so a missing or bad template fails before any file is read.

### 6. Template Union Type

**Decision**: Support both inline strings and file references for templates.

**Rationale**:
- Simple templates work well inline in YAML
- Complex templates (multi-line, conditional logic) are easier to maintain in separate files
- File templates can be shared across projects
- YAML custom unmarshaling handles the union type transparently

**Implementation**:
```yaml
# Inline string
template: |
  defer trace({{.CtxParam}})

# File reference
template:
  file: ./templates/trace.tmpl
```

### 7. First Carrier Parameter, in Any Position

**Decision**: Check the parameters in order, and take the first that is a carrier.

**Rationale**:
- `net/http` handlers take `(w http.ResponseWriter, r *http.Request)`. With the first parameter only, a `*http.Request` carrier never matched one.
- The first match wins, so `func(ctx context.Context, r *http.Request)` is woven for `ctx`.

**Rejected**: First parameter only. It followed the Go convention for `context.Context`, but frameworks do not all follow it.

### 8. Statement Pattern Detection

**Decision**: Detect existing statements by structural pattern matching.

**Rationale**:
- Exact string matching is fragile
- Need to detect "same intent" even with different function names
- Allows updating when functions are renamed

**Current implementation**: Specific to `defer XXX.StartSegment(ctx, "name").End()` pattern.
Future work could generalize this.

### 9. No Built-in Import Ordering

**Decision**: Do not integrate `gci` or implement import ordering.

**Rationale**:
- Import ordering is a separate concern
- Many projects have their own preferences
- `goimports`/`gci` do this well
- Reduces complexity and dependencies

### 10. CLI Override Behavior

**Decision**: CLI arguments override (not merge) config file values.

**Behavior**:
| Source | Config Field | CLI | Behavior |
|--------|--------------|-----|----------|
| Package patterns | `packages.patterns` | positional args | **Override**: CLI args replace config entirely |
| Test mode | `test` | `--test`, `--no-test` | **Override**: Only when one of them is passed |

**Rationale**:
- Simple mental model: CLI takes precedence
- `--test` and `--no-test` say each direction, so "not passed" is never mistaken for `false`
- No complex merge logic to reason about

### 11. Package Files

**Decision**: `package_files` lists files that ctxweaver writes into each package that holds the woven statement. Each has its own template for its declarations. ctxweaver writes the `Code generated` header, the package clause and the imports.

**Rationale**:
- The OpenTelemetry idiom is a package-level `var tracer = otel.Tracer(...)`. Without a file per package, the woven `tracer.Start(...)` does not compile.
- A list lets a package get more than one file, such as a tracer and a meter. Each file has a template of its own, so a test file can declare something else.
- ctxweaver writes the package clause, so a template does not depend on the package name.

**Rules, and why**:

| Rule | Why |
|------|-----|
| A package holds the statement when any of its functions does, after the run | The file must exist exactly while code uses it |
| Functions under `//ctxweaver:skip`, and files held by a directive warning, are read too | They keep their statements, so they still use the file |
| A normal run never removes the file | A function ctxweaver did not read may still use it, such as one under a filter that changed. An unused package-level variable still compiles |
| `ctxweaver remove` removes a file that nothing holds | Nothing woven uses it any more |
| A file without the header is never written or removed | ctxweaver must not overwrite code that someone wrote |
| The file is written before the woven file is | goimports reads the other files of the directory. Without the file, it resolves `tracer` to some package named `tracer` in the module cache. This happened with DataDog's `ddtrace/tracer` |
| A file joins the package itself, unless `external_test_package` is set | Go puts a `_test.go` file in the package itself unless it says `package p_test`. ctxweaver follows Go |
| `external_test_package` needs a `_test.go` name | Only a test file can join the external test package |
| Warn when a package holds the statement, but no file would compile with it | The woven code does not compile, and the run does not fail on it |

**Rejected**:
- Writing package files at the end of the run. goimports then adds a wrong import, as the table says.
- One `package_file` with `filename` and `test_filename`. It allowed one file per package, and a single template for both.
- Telling the external test package from the name alone, by `_test.go`. Then no package file could be a test-only file of the package itself.
- Putting a test file in the package itself when only its tests are woven, and in the external test package otherwise. Once a non-test file is woven too, two files declare the same name, and the package no longer compiles.

## File Processing Pipeline

```
1. Load config (YAML)
2. Set defaults (types, scopes)
3. Parse template (inline or from file)
4. Create carrier registry (context.Context + configured carriers)
5. Compile regex patterns (packages.regexps, functions.regexps)
6. Run pre-hooks (unless --no-hooks)
7. packages.Load(patterns)
8. For each package:
   a. Check packages.regexps.only (skip if not matching)
   b. Check packages.regexps.omit (skip if matching)
   c. For each file:
      - Warn about directives ctxweaver does not read. Such a file is only read
      - Check file-level skip directive
      - Parse with fresh fset
      - Convert AST → DST
      - For each function:
        * Check function-level skip directive (the function is then only read)
        * Check functions.types filter (function/method)
        * Check functions.scopes filter (exported/unexported)
        * Check functions.regexps.only filter
        * Check functions.regexps.omit filter
        * Find the first parameter that is a carrier
        * Render template with variables
        * Detect existing statement
        * Insert/Update/Remove/Skip
      - If the package now holds the statement, write its package files (package_files)
      - If modified:
        * Convert DST → AST
        * Add imports via astutil
        * Format, run goimports, and write
   d. With remove, remove each package file that nothing holds any more
9. Run post-hooks (unless --no-hooks)
10. Report results
```

## Template Variables

| Variable | Source | Example |
|----------|--------|---------|
| `CtxParam` | param.Names[0].Name | `ctx`, `r`, `c` |
| `FuncName` | naming logic | `pkg.(*Service).Method` |
| `FullFuncName` | naming logic, with pkg.PkgPath | `github.com/example/myapp/pkg.(*Service).Method` |
| `LocalFuncName` | naming logic, without the package | `(*Service).Method` |
| `PackageName` | df.Name.Name | `service` |
| `PackagePath` | pkg.PkgPath | `github.com/example/myapp/pkg/service` |
| `FuncBaseName` | decl.Name.Name | `Method` |
| `ReceiverType` | receiver type analysis | `Service` |
| `ReceiverVar` | recv.Names[0].Name | `s` |
| `IsMethod` | decl.Recv != nil | `true` |
| `IsPointerReceiver` | receiver is *Type | `true` |
| `IsGenericFunc` | decl.Type.TypeParams != nil | `true` |
| `IsGenericReceiver` | receiver has type params | `true` |

## Filtering Mechanisms

### Package Filtering

Package filtering uses regex patterns matched against full import paths:

```
packages:
  regexps:
    only: [/handler/, /service/]  # Whitelist (empty = all)
    omit: [/mock/, _test$]        # Blacklist
```

**Filtering Logic**:
1. If `only` is non-empty: package must match at least one pattern
2. If `omit` matches: package is skipped regardless of `only`
3. Invalid regex patterns are logged as warnings and skipped

### Function Filtering

Function filtering combines type, scope, and regex criteria:

```
functions:
  types: [function, method]       # Enum: "function" | "method"
  scopes: [exported, unexported]  # Enum: "exported" | "unexported"
  regexps:
    only: [^Handle]               # Regex patterns (whitelist)
    omit: [Mock, Helper$]         # Regex patterns (blacklist)
```

**Type Filtering** (enum values):
- `"function"`: Top-level functions without receivers
- `"method"`: Functions with receivers (value or pointer)

**Scope Filtering** (enum values):
- `"exported"`: Functions starting with uppercase (e.g., `GetUser`)
- `"unexported"`: Functions starting with lowercase (e.g., `parseInput`)

**Filtering Order**:
1. Skip directive check
2. Type filter (function/method)
3. Scope filter (exported/unexported)
4. Regex `only` filter
5. Regex `omit` filter
6. Carrier match check

All filters must pass for a function to be processed.

## Error Handling

- **Config errors**: Fail fast (user configuration error)
- **Parse errors**: Report and skip file, continue with others
- **Template errors**: Fail fast (configuration error)
- **Write errors**: Report and continue (best effort)
- **Package load errors**: Report and continue
- **Invalid regex patterns**: Log warning and skip the pattern (continue processing)
- **Directives ctxweaver does not read**: Only `//ctxweaver:skip` (line comment, lowercase name, no spaces) is a directive, optionally followed by a reason after `//` or ` - `. A malformed spelling, an unknown name, free text after `skip`, or a `ctxweaver:` directive after another comment in the same comment gets a warning with its `file:line` position. The file holding it is not rewritten, since ctxweaver cannot tell what it was meant to do, and is counted in the summary. Other files are processed, and the exit status is not affected
- **Pre-hook failures**: Abort processing, no files modified
- **Post-hook failures**: Log error but files already modified

## Future Considerations

### Potential Features

1. **`--check` mode**: Exit non-zero if changes would be made (for CI)
2. **Generic pattern detection**: User-defined patterns for existing statement detection
3. **Multiple templates**: Different templates for different function patterns

### Not Planned

1. **IDE integration**: Use CLI + file watcher instead
2. **AST-only mode**: Defeats the purpose of preserving comments
3. **Import formatting**: Use external tools
