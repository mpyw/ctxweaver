# Repository instructions

Guidance for contributors and coding agents working in this repository.

## Project Overview

**ctxweaver** is a Go code generator that weaves statements into functions receiving [`context.Context`](https://pkg.go.dev/context#Context) or other context-carrying types. It automatically inserts or updates statements at the beginning of context-aware functions for APM instrumentation, logging setup, or custom middleware.

### Key Features

- **Template-based insertion**: Fully customizable via Go templates
- **Context carrier detection**: Recognizes `context.Context`, and other types declared in the config, each with a template of its own
- **Package filtering**: Filter packages by patterns and regex (only/omit)
- **Package files**: Writes a file, such as one that declares a package-level tracer, into each package that holds the woven statement
- **Function filtering**: Filter functions by type, scope, and regex patterns
- **Statement detection**: Detects existing statements and updates them when function names change
- **Comment preservation**: Uses DST (Decorated Syntax Tree) to preserve comments and formatting

### Directives

- `//ctxweaver:skip` - Skip processing for a file, a function, or a matching statement

Only `//ctxweaver:skip` (line comment, lowercase name, no spaces) is a directive, optionally followed by a reason after `//` or ` - `. Any other comment addressed to ctxweaver (a malformed spelling, an unknown name, free text after `skip`, or `ctxweaver:` after a later `//` in another comment) has no effect, and `Process` returns a warning with its position in `ProcessResult.Warnings`. ctxweaver writes files, so it fails safe: a file with such a warning is not rewritten, and `ProcessResult.FilesHeld` counts it. A warning does not fail the run.

## Architecture

```
ctxweaver/
├── cmd/
│   └── ctxweaver/              # CLI entry point
│       ├── main.go             # main, and the exit code
│       ├── command.go          # Commands and global flags
│       ├── weave.go            # apply and remove
│       ├── init.go             # init
│       ├── hook.go             # Pre and post hooks
│       └── color.go            # Color helpers
├── pkg/
│   ├── config/                 # YAML configuration
│   │   ├── config.go           # Config parsing, carrier definitions
│   │   └── schema.json         # JSON Schema for config validation
│   ├── processor/              # Core processing logic
│   │   ├── processor.go        # Main processor struct
│   │   ├── process.go          # File processing pipeline
│   │   ├── inspect.go          # Function inspection, carrier matching
│   │   └── action.go           # Insert/Update/Remove actions
│   ├── template/               # Template handling
│   │   ├── template.go         # Template parsing and rendering
│   │   └── vars.go             # Template variable construction
│   └── carrier/                # Context carrier utilities
│       └── match.go            # Carrier type matching
├── internal/
│   ├── directive/              # Directive parsing
│   │   └── skip.go             # //ctxweaver:skip handling
│   ├── dstutil/                # DST utilities
│   │   ├── matcher.go          # Visitor pattern node comparison
│   │   └── stmt.go             # Statement manipulation
│   ├── color.go                # TTY-aware color output utilities
│   └── helpers.go              # Shared utilities
├── testdata/                   # Integration test fixtures
├── docs/
│   └── ARCHITECTURE.md         # Technical specification
└── README.md
```

### Key Design Decisions

1. **DST over AST**: Uses [dave/dst](https://github.com/dave/dst) to preserve comments and formatting
2. **Single packages.Load**: All target packages loaded in one pass for performance
3. **YAML configuration**: Complex settings (templates, imports, carriers) in config file
4. **context.Context is the only built-in carrier**: Other carriers come from the config. Whether a carrier needs the new context written back depends on the tracing library, so it belongs in the carrier's template. See `docs/ARCHITECTURE.md`
5. **First carrier parameter, in any position**: The first parameter that is a carrier is used, so `func(w http.ResponseWriter, r *http.Request)` is woven for `r`
6. **No import ordering**: Uses external tools (`goimports`/`gci`) for import formatting
7. **Package files are written before the woven files**: goimports reads the other files of the directory. If `ctxweaver_tracer.go` is not there yet, it imports some package named `tracer` from the module cache. `apply` never removes a package file. Only `remove` does. See `docs/ARCHITECTURE.md`

### File Processing Pipeline

```
1. Load config (YAML)
2. Parse template
3. Create carrier registry (context.Context + configured carriers, each with its template)
4. Compile regex patterns (packages.regexps, functions.regexps)
5. packages.Load(patterns)
6. For each package:
   a. Check packages.regexps (only/omit) against package import path
   b. For each file:
      - Check file-level skip directive
      - Parse with fresh fset
      - Convert AST → DST
      - For each function:
        - Check function-level skip (the function is then only read)
        - Check function filter (types, scopes, regexps)
        - Find the first parameter that is a carrier
        - Render template with variables
        - Detect existing statement
        - Insert/Update/Skip
      - If the package now holds the statement, write its package file
      - If modified:
        - Add imports via astutil
        - Format, run goimports, and write
   c. With remove, remove each package file that nothing holds any more
7. Report results
```

## Development Commands

```bash
# Run tests
go test ./...

# Build CLI
go build -o bin/ctxweaver ./cmd/ctxweaver

# Run on a project
./bin/ctxweaver --config ctxweaver.yaml ./...

# Dry run
./bin/ctxweaver apply --dry-run --verbose ./...
```

## Releasing

Releases are cut from GitHub Actions, never locally:

- **Tag and Release** (`tag_and_release.yml`) — the normal path: creates the `vX.Y.Z` tag, then builds and publishes.
- `tag.yml` / `release.yml` are the two halves, dispatchable on their own when a tag already exists.

`release.yml` runs goreleaser (`.goreleaser.yaml`) once for all six targets — darwin/linux/windows x amd64/arm64, `CGO_ENABLED=0` — and uploads the archives plus `checksums.txt` to the release. Those assets are what makes `mise use -g "github:mpyw/ctxweaver"` work, so a release with no assets breaks the documented install path. goreleaser is pinned to 2.17.1: 2.18.0 attests every build artifact, which fails the job.

Validate config changes with `goreleaser check`, and dry-run with `goreleaser release --snapshot --clean --skip=publish`.

## Testing Strategy

- Integration tests in root `*_test.go` files
- Test fixtures in `testdata/` directory organized by scenario
- Each test directory contains:
  - `config.yaml` - Test configuration
  - `*.input.go` - Input source files
  - `*.golden.go` - Expected output files

## Code Style

- Follow standard Go conventions
- Use `golang.org/x/tools/go/packages` for type information
- Use `dave/dst` for AST manipulation with comment preservation
- Unexported types by default; only export what's needed

### Template Variables

| Variable | Description |
|----------|-------------|
| `CtxParam` | Name of the parameter that is the `context.Context` or its carrier (e.g., `ctx`, `r`) |
| `FuncName` | Function name, qualified with the package name (e.g., `pkg.(*Service).Method`) |
| `FullFuncName` | Function name, qualified with the import path (e.g., `github.com/example/myapp/pkg.(*Service).Method`) |
| `PackageName` | Package name |
| `PackagePath` | Full import path |
| `LocalFuncName` | Function name inside its package, with the receiver but not the package (e.g., `(*Service).Method`) |
| `FuncBaseName` | Function name without package/receiver |
| `ReceiverType` | Receiver type name (empty if not a method) |
| `ReceiverVar` | Receiver variable name |
| `IsMethod` | Whether this is a method |
| `IsPointerReceiver` | Whether receiver is a pointer |
| `IsGenericFunc` | Whether the function or method has its own type parameters |
| `IsGenericReceiver` | Whether receiver type has type parameters |

## Related Projects

- [goroutinectx](https://github.com/mpyw/goroutinectx) - Goroutine context propagation linter
- [zerologlintctx](https://github.com/mpyw/zerologlintctx) - Zerolog context propagation linter
- [gormreuse](https://github.com/mpyw/gormreuse) - GORM instance reuse linter
