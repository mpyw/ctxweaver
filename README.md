# ctxweaver

[![Go Reference](https://pkg.go.dev/badge/github.com/mpyw/ctxweaver.svg)](https://pkg.go.dev/github.com/mpyw/ctxweaver)
[![CI](https://github.com/mpyw/ctxweaver/actions/workflows/ci.yml/badge.svg)](https://github.com/mpyw/ctxweaver/actions/workflows/ci.yml)
[![Codecov](https://codecov.io/gh/mpyw/ctxweaver/graph/badge.svg)](https://codecov.io/gh/mpyw/ctxweaver)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)

A Go code generator that weaves statements into functions receiving context-like parameters.

## Overview

`ctxweaver` automatically inserts or updates statements at the beginning of functions that receive [`context.Context`](https://pkg.go.dev/context#Context) or other context-carrying types. This is useful for:

- **APM instrumentation**: Automatically add tracing segments to all context-aware functions
- **Logging setup**: Insert structured logging initialization
- **Metrics collection**: Add timing or counting instrumentation
- **Custom middleware**: Any pattern that needs to run at function entry with context

## How It Works

```go
// Before: A function receiving context
func (s *Service) ProcessOrder(ctx context.Context, orderID string) error {
    // business logic...
}

// After: ctxweaver inserts your template at the top
func (s *Service) ProcessOrder(ctx context.Context, orderID string) error {
    ctx, span := tracer.Start(ctx, "myapp.(*Service).ProcessOrder")
    defer span.End()

    // business logic...
}
```

The inserted statement is fully customizable via Go templates. Here `tracer` is a package-level variable, in a file that ctxweaver writes into the package as well. See [Package Files](#package-files).

## Installation & Usage

### <a href="https://mise.jdx.dev/"><img src="https://mise.jdx.dev/logo.svg" height="28" alt=""></a> Using [mise](https://mise.jdx.dev/) (macOS/Linux/Windows)

**Recommended.** ctxweaver is installable directly from GitHub Releases via mise's `github` backend — no extra registry required, and no Go toolchain needed because the binaries are prebuilt:

```bash
mise use "github:mpyw/ctxweaver@0.12.1"
ctxweaver ./...
```

Run it in the project root. It pins the version in the project's `mise.toml`, so every checkout and CI run the same one:

```toml
[tools]
"github:mpyw/ctxweaver" = "0.12.1"
```

Add `-g` to install it for every project on your machine instead.

> [!IMPORTANT]
> The `go`-based methods below build ctxweaver from source, which requires **Go 1.27 or later**. With an older toolchain installed, the `go` command downloads a matching toolchain automatically unless `GOTOOLCHAIN=local` is set. `go tool` also needs Go 1.24+ on `PATH`, which is where tool directives were introduced.

### Using [`go tool`](https://pkg.go.dev/cmd/go#hdr-Run_specified_go_tool)

```bash
# Add to go.mod as a tool dependency
go get -tool github.com/mpyw/ctxweaver/cmd/ctxweaver@latest

# Run via go tool
go tool ctxweaver ./...
```

### Using [`go install`](https://pkg.go.dev/cmd/go#hdr-Compile_and_install_packages_and_dependencies)

```bash
go install github.com/mpyw/ctxweaver/cmd/ctxweaver@latest
ctxweaver ./...
```

### Using [`go run`](https://pkg.go.dev/cmd/go#hdr-Compile_and_run_Go_program)

```bash
go run github.com/mpyw/ctxweaver/cmd/ctxweaver@latest ./...
```

> [!CAUTION]
> To prevent supply chain attacks, pin to a specific version tag instead of `@latest` in CI/CD pipelines (e.g., `@v0.9.0`).

<details>
<summary><a href="https://curl.se/"><img src="https://cdn.simpleicons.org/curl" height="20" alt=""></a> Downloading the tarball directly (macOS/Linux/Windows)</summary>

No package manager? Grab the archive for your platform from [GitHub Releases](https://github.com/mpyw/ctxweaver/releases):

```bash
export VERSION=0.0.0
export OS=linux    # or darwin
export ARCH=amd64  # or arm64
export BASE_URL="https://github.com/mpyw/ctxweaver/releases/download/v${VERSION}"

# Download the archive and the release's checksum list
curl -LO "${BASE_URL}/ctxweaver_${VERSION}_${OS}_${ARCH}.tar.gz"
curl -LO "${BASE_URL}/checksums.txt"

# Verify before installing (use `shasum -a 256 -c` on macOS)
sha256sum --ignore-missing -c checksums.txt

tar xzf "ctxweaver_${VERSION}_${OS}_${ARCH}.tar.gz"
sudo mv ctxweaver /usr/local/bin/
```

On Windows, download `ctxweaver_${VERSION}_windows_${ARCH}.zip` and extract `ctxweaver.exe` somewhere on your `PATH`.

</details>

## Configuration

ctxweaver uses a YAML configuration file. Create `ctxweaver.yaml` in your project root.

**OpenTelemetry**

```yaml
# ctxweaver.yaml
template: |
  {{.CtxParam}}, span := tracer.Start({{.CtxParam}}, {{.FuncName | quote}}{{rest}})
  defer span.End()

package_files:
  - filename: ctxweaver_tracer.go
    template: |
      var tracer = otel.Tracer({{.PackagePath | quote}})
    imports:
      - go.opentelemetry.io/otel

packages:
  patterns:
    - ./...
```

**New Relic**

```yaml
# ctxweaver.yaml
template: |
  defer newrelic.FromContext({{.CtxParam}}).StartSegment({{.FuncName | quote}}).End()

imports:
  - github.com/newrelic/go-agent/v3/newrelic

packages:
  patterns:
    - ./...
```

> [!TIP]
> The New Relic template fits on one line, because `defer` delays only the last call. Go evaluates `newrelic.FromContext(ctx).StartSegment(...)` at once, which starts the segment. Only `.End()` runs when the function returns.

Both templates weave functions that take a `context.Context`. For other types such as `*http.Request`, see [Context Carriers](#context-carriers).

Each provider has a complete example, ready to copy. Each has all options. `ctxweaver init <provider>` writes one as your `ctxweaver.yaml`:

| Provider | `<provider>` | Example |
|----------|--------------|---------|
| OpenTelemetry | `otel` | [`examples/otel.yaml`](./examples/otel.yaml), with a carrier for each common framework |
| New Relic | `newrelic` | [`examples/newrelic.yaml`](./examples/newrelic.yaml), with a carrier for each common framework |
| Datadog | `datadog` | [`examples/datadog.yaml`](./examples/datadog.yaml), with a carrier for each common framework |
| [Laravel Go](https://laravel.com/go/docs/tracing) (OpenTelemetry) | `otel-laravel` | [`examples/otel-laravel.yaml`](./examples/otel-laravel.yaml) |

> [!TIP]
> Laravel Go traces requests, commands, jobs and queries on its own. ctxweaver adds a span to each of your own functions, as a child of those. Two things to watch:
>
> - Do not add `*web.Request` as a carrier. Laravel Go traces each request already, and `r, span := tracing.Start(r, ...)` does not compile. Keep handlers thin, and pass `r` to functions that take a `context.Context`.
> - A span name of your own, such as a command's `feeds:refresh`, does not follow the function name. Mark its statement with `//ctxweaver:skip`, or ctxweaver renames it.

### Configuration Options

| Option | Type | Required | Default | Description |
|--------|------|:--------:|---------|-------------|
| `template` | `string \| {file: string}` | ✅ | | Go template for the statement to insert (inline or file path) |
| `imports` | `[]string` | | `[]` | Import paths to add when statement is inserted |
| `packages.patterns` | `[]string` | ✅ | | Package patterns to process (overridden by CLI args) |
| `packages.regexps.only` | `[]string` | | `[]` | Only process packages matching these regex patterns |
| `packages.regexps.omit` | `[]string` | | `[]` | Skip packages matching these regex patterns |
| `functions.types` | `[]FuncType` | | `["function", "method"]` | Enum: `"function"` \| `"method"` |
| `functions.scopes` | `[]FuncScope` | | `["exported", "unexported"]` | Enum: `"exported"` \| `"unexported"` |
| `functions.regexps.only` | `[]string` | | `[]` | Only process functions matching these regex patterns |
| `functions.regexps.omit` | `[]string` | | `[]` | Skip functions matching these regex patterns |
| `test` | `bool` | | `false` | Whether to process test files (overridden by `--test` and `--no-test`) |
| `carriers` | `[]Carrier` | | `[]` | Types other than `context.Context` that carry a context (see [Context Carriers](#context-carriers)) |
| `package_files` | `[]PackageFile` | | `[]` | Files written into each package that holds the woven statement (see [Package Files](#package-files)) |
| `hooks.pre` | `[]string` | | `[]` | Shell commands to run before processing |
| `hooks.post` | `[]string` | | `[]` | Shell commands to run after processing |

> [!NOTE]
> - `template` can be an inline string or an object with `file` key pointing to a template file.
> - **CLI override behavior:**
>   - Package patterns (CLI args): **Override** `packages.patterns` when provided
>   - `--test` and `--no-test`: **Override** `test` config when passed

### Package Filtering

Control which packages are processed using `packages.patterns` and regex filters:

```yaml
packages:
  patterns:
    - ./...
  regexps:
    # Only process packages matching these patterns (empty = all)
    only:
      - /handler/
      - /service/
    # Skip packages matching these patterns
    omit:
      - /internal/
      - /mock/
      - _test$
```

Regex patterns are matched against the full import path (e.g., `github.com/user/repo/internal/util`).

### Function Filtering

Control which functions are processed using type, scope, and regex filters:

```yaml
functions:
  # Filter by function type (enum, default: both)
  types:
    - function  # "function": Top-level functions without receivers
    - method    # "method": Methods with receivers

  # Filter by export scope (enum, default: both)
  scopes:
    - exported    # "exported": Public functions (e.g., GetUser)
    - unexported  # "unexported": Private functions (e.g., parseInput)

  # Regex filters on function names
  regexps:
    only:
      - ^Handle   # Only functions starting with "Handle"
    omit:
      - Helper$   # Skip functions ending with "Helper"
```

**Example: Only instrument exported handlers**
```yaml
functions:
  types: [function]
  scopes: [exported]
  regexps:
    only: [^Handle]
```

**Example: Skip test helpers and mocks**
```yaml
functions:
  regexps:
    omit:
      - Mock
      - Helper$
      - ^setup
```

## Commands

```
ctxweaver [global options] [command [command options]] [packages...]
```

| Command | Description |
|---------|-------------|
| `apply` | Inserts or updates the statements, and writes the [package files](#package-files). `ctxweaver` without a command runs it |
| `remove` | Removes the statements, and the package files that nothing uses any more |
| `init <provider>` | Writes the [example](#configuration) of a provider to `ctxweaver.yaml`. It never overwrites a file |
| `help [command]` | Shows the help of ctxweaver, or of a command |

`[packages...]` are `go list` patterns, such as `./...`. Without them, `packages.patterns` in the config is used.

| Global option | Default | Description |
|---------------|---------|-------------|
| `--config`, `-c` | `ctxweaver.yaml` | Path to the config file. `init` writes it there |
| `--verbose`, `-v` | `false` | Print each file processed |
| `--silent`, `-s` | `false` | Print nothing but errors and warnings |
| `--no-hooks` | `false` | Skip the pre and post [hooks](#hooks) of the config |

| Option of `apply` and `remove` | Default | Description |
|--------------------------------|---------|-------------|
| `--dry-run`, `-n` | `false` | Print the result without writing files |
| `--test`, `--no-test` | `test` in the config | Process test files (`*_test.go`), or not |

### Examples

```bash
# Write a config for OpenTelemetry
ctxweaver init otel

# Weave, with ctxweaver.yaml
ctxweaver ./...

# Use another config file
ctxweaver --config .ctxweaver.yaml ./...

# Preview the changes
ctxweaver apply --dry-run --verbose ./...

# Include test files
ctxweaver apply --test ./...

# Remove the statements
ctxweaver remove ./...

# Skip hooks (useful in CI)
ctxweaver --no-hooks ./...
```

> [!TIP]
> **Refreshing statements after template changes:**
> When you modify your template, ctxweaver detects existing statements via skeleton matching. If the template structure changes significantly, old statements may not be recognized and will remain alongside newly inserted ones.
>
> To cleanly refresh all statements after a template change:
> ```bash
> # Step 1: Remove with the OLD template still in config
> ctxweaver remove ./...
>
> # Step 2: Update your template in ctxweaver.yaml
>
> # Step 3: Re-run to insert with the NEW template
> ctxweaver ./...
> ```

## Template System

> [!TIP]
> For Go `text/template` syntax guide, see: https://docs.gomplate.ca/syntax/

### Available Variables

| Variable | Type | Description |
|----------|------|-------------|
| `{{.CtxParam}}` | `string` | Name of the parameter that is the `context.Context` or its carrier (e.g., `ctx`, `r`) |
| `{{.FuncName}}` | `string` | Function name, qualified with the package name |
| `{{.FullFuncName}}` | `string` | Function name, qualified with the import path |
| `{{.LocalFuncName}}` | `string` | Function name inside its package, with the receiver but not the package (e.g., `(*Service).Method`, `(*List[...]).Push`) |
| `{{.PackageName}}` | `string` | Package name |
| `{{.PackagePath}}` | `string` | Full import path of the package |
| `{{.FuncBaseName}}` | `string` | Function name without package/receiver |
| `{{.ReceiverType}}` | `string` | Receiver type name (empty if not a method) |
| `{{.ReceiverVar}}` | `string` | Receiver variable name (empty if not a method) |
| `{{.IsMethod}}` | `bool` | Whether this is a method |
| `{{.IsPointerReceiver}}` | `bool` | Whether the receiver is a pointer |
| `{{.IsGenericFunc}}` | `bool` | Whether the function or method has its own type parameters |
| `{{.IsGenericReceiver}}` | `bool` | Whether the receiver type has type parameters |

### FuncName Format

`{{.FuncName}}` and `{{.FullFuncName}}` write the receiver and type parameters as Go stack traces do:

- Type arguments are collapsed to `[...]`.
- A generic method (Go 1.27+) carries its own `[...]`, apart from its receiver.

`{{.FuncName}}` starts with the package name. `{{.FullFuncName}}` starts with the import path instead, such as `github.com/example/myapp/service.CreateUser`.

| Type | Format | Example |
|------|--------|---------|
| Function | `pkg.Func` | `service.CreateUser` |
| Method (pointer receiver) | `pkg.(*Type).Method` | `service.(*UserService).GetByID` |
| Method (value receiver) | `pkg.Type.Method` | `service.UserService.String` |
| Generic function | `pkg.Func[...]` | `service.Process[...]` |
| Generic method (pointer) | `pkg.(*Type).Method[...]` | `service.(*Registry).Register[...]` |
| Generic method (value) | `pkg.Type.Method[...]` | `service.Registry.Lookup[...]` |
| Method on generic type (pointer) | `pkg.(*Type[...]).Method` | `service.(*Container[...]).Get` |
| Method on generic type (value) | `pkg.Type[...].Method` | `service.Wrapper[...].Unwrap` |
| Generic method on generic type | `pkg.Type[...].Method[...]` | `service.Container[...].Map[...]` |

> [!TIP]
> Use `{{.FullFuncName}}` when two packages share a name. For example, `admin/users.List` and `api/users.List` both give `users.List` as `{{.FuncName}}`.

> [!NOTE]
> `{{.FullFuncName}}` always starts with the import path. Go stack traces differ from it in two cases:
>
> | Package | `{{.FullFuncName}}` | Go stack trace |
> |---------|---------------------|----------------|
> | `package main` | `example.com/app.F` | `main.F` |
> | A dot in the last path element | `example.com/app/yaml.v3.(*T).M` | `example.com/app/yaml%2ev3.(*T).M` |

### Built-in Functions

| Function | Description |
|----------|-------------|
| `quote` | Wraps string in double quotes |
| `backtick` | Wraps string in backticks |
| `rest` | Marks where a call may take more arguments, added by hand. See [Arguments Added by Hand](#arguments-added-by-hand) |

### Arguments Added by Hand

Some tracing APIs take attributes after the span name. Put `{{rest}}` right after the last argument of the call to let users add their own:

```yaml
template: |
  {{.CtxParam}}, span := tracer.Start({{.CtxParam}}, {{.FuncName | quote}}{{rest}})
  defer span.End()
```

| When ctxweaver | What `{{rest}}` does |
|----------------|----------------------|
| Inserts a statement | Renders nothing: `tracer.Start(ctx, "service.PopularPosts")` |
| Looks for an existing statement | Accepts any number of arguments in its place |
| Updates a statement | Keeps the arguments in its place, and updates the rest of the call |

So a statement that a user extended stays as it is, and only its span name follows a rename:

```go
// Before the rename, from PopularPosts to TrendingPosts
ctx, span := tracer.Start(ctx, "service.PopularPosts",
	trace.WithAttributes(attribute.Int("user.id", user.ID)),
)

// After ctxweaver runs again
ctx, span := tracer.Start(ctx, "service.TrendingPosts",
	trace.WithAttributes(attribute.Int("user.id", user.ID)),
)
```

> [!NOTE]
> `{{rest}}` must follow at least one argument, as it renders its own leading comma. Without `{{rest}}`, an existing statement with more arguments than the template is not recognized, and ctxweaver inserts a second one.

### Custom Function Name Format

If you need a different naming format, you can build it yourself using template variables. The following example replicates the default `{{.FuncName}}` behavior:

```yaml
template: |
  {{- $receiver := .ReceiverType -}}
  {{- if .IsGenericReceiver -}}
    {{- $receiver = printf "%s[...]" .ReceiverType -}}
  {{- end -}}
  {{- $base := .FuncBaseName -}}
  {{- if .IsGenericFunc -}}
    {{- $base = printf "%s[...]" .FuncBaseName -}}
  {{- end -}}
  {{- $name := "" -}}
  {{- if .IsMethod -}}
    {{- if .IsPointerReceiver -}}
      {{- $name = printf "%s.(*%s).%s" .PackageName $receiver $base -}}
    {{- else -}}
      {{- $name = printf "%s.%s.%s" .PackageName $receiver $base -}}
    {{- end -}}
  {{- else -}}
    {{- $name = printf "%s.%s" .PackageName $base -}}
  {{- end -}}
  {{.CtxParam}}, span := tracer.Start({{.CtxParam}}, {{$name | quote}})
  defer span.End()
```

This gives you full control over the naming format. Available variables for building custom names:
- `{{.PackageName}}` - Package name (e.g., `service`)
- `{{.PackagePath}}` - Full import path (e.g., `github.com/example/myapp/pkg/service`). Use it in place of `.PackageName` above to replicate `{{.FullFuncName}}`
- `{{.ReceiverType}}` - Receiver type name without generics (e.g., `UserService`, `Container`)
- `{{.FuncBaseName}}` - Function/method name (e.g., `GetByID`)
- `{{.IsMethod}}` - `true` if method, `false` if function
- `{{.IsPointerReceiver}}` - `true` if pointer receiver
- `{{.IsGenericFunc}}` - `true` if generic function (e.g., `func Foo[T any]()`)
- `{{.IsGenericReceiver}}` - `true` if generic receiver type (e.g., `func (c *Container[T]) Method()`)

## Context Carriers

A carrier is a parameter type that holds a `context.Context`. ctxweaver weaves a function for the first of its parameters that is a carrier, in any position. So `func(w http.ResponseWriter, r *http.Request)` is woven for `r`.

[`context.Context`](https://pkg.go.dev/context#Context) is the only built-in carrier. Declare any other carrier in your config:

```yaml
carriers:
  - package: net/http
    type: Request
    template: |
      ctx, span := tracer.Start({{.CtxParam}}.Context(), {{.FuncName | quote}}{{rest}})
      defer span.End()
      {{.CtxParam}} = {{.CtxParam}}.WithContext(ctx)
```

| Field | Type | Required | Description |
|-------|------|:--------:|-------------|
| `package` | `string` | ✅ | Import path of the package containing the type |
| `type` | `string` | ✅ | Name of the type |
| `template` | `string \| {file: string}` | ✅ | Template for this carrier, in place of the top-level `template` |

The top-level template is used only for `context.Context`. In a carrier template, `{{.CtxParam}}` is the carrier, so the template gets the context from it, as `{{.CtxParam}}.Context()` above.

A template that returns a new context must also write it back. `r, span := ...Start(r.Context(), ...)` would assign a `context.Context` to a `*http.Request`, which does not compile. The carrier template above declares a new `ctx` instead, and writes it back to `r`. The functions called after it then get the span.

A template that only reads the context, such as New Relic's, needs no write-back:

```yaml
carriers:
  - package: net/http
    type: Request
    template: |
      defer newrelic.FromContext({{.CtxParam}}.Context()).StartSegment({{.FuncName | quote}}).End()
```

[`examples/otel.yaml`](./examples/otel.yaml) has an OpenTelemetry carrier for each of these frameworks. [`examples/datadog.yaml`](./examples/datadog.yaml) writes back the same way:

<table>
<thead>
<tr><th>Carrier</th><th>Context</th><th>Written back with</th></tr>
</thead>
<tbody>
<tr>
<td><a href="https://pkg.go.dev/net/http#Request"><code>*http.Request</code></a></td>
<td>

```go
r.Context()
```

</td>
<td>

```go
r = r.WithContext(ctx)
```

</td>
</tr>
<tr>
<td><a href="https://pkg.go.dev/github.com/labstack/echo/v4#Context"><code>echo.Context</code></a></td>
<td>

```go
c.Request().Context()
```

</td>
<td>

```go
c.SetRequest(c.Request().WithContext(ctx))
```

</td>
</tr>
<tr>
<td><a href="https://pkg.go.dev/github.com/gin-gonic/gin#Context"><code>*gin.Context</code></a></td>
<td>

```go
c.Request.Context()
```

</td>
<td>

```go
c.Request = c.Request.WithContext(ctx)
```

</td>
</tr>
<tr>
<td><a href="https://pkg.go.dev/github.com/gofiber/fiber/v2#Ctx"><code>*fiber.Ctx</code></a></td>
<td>

```go
c.UserContext()
```

</td>
<td>

```go
c.SetUserContext(ctx)
```

</td>
</tr>
<tr>
<td><a href="https://pkg.go.dev/github.com/spf13/cobra#Command"><code>*cobra.Command</code></a></td>
<td>

```go
cmd.Context()
```

</td>
<td>

```go
cmd.SetContext(ctx)
```

</td>
</tr>
<tr>
<td><a href="https://pkg.go.dev/github.com/urfave/cli/v2#Context"><code>*cli.Context</code></a></td>
<td>

```go
c.Context
```

</td>
<td>

```go
c.Context = ctx
```

</td>
</tr>
</tbody>
</table>

> [!WARNING]
> Echo, Gin and Fiber share the carrier with the framework. A write-back changes it for the middleware that runs after the handler returns. That middleware then sees the ended span as the current one. Leave HTTP request spans to middleware such as [`otelhttp`](https://pkg.go.dev/go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp), and weave only the functions the handlers call.

## Package Files

The OpenTelemetry idiom keeps one tracer per package, in a package-level variable. The templates in this README call `tracer.Start(...)` for that reason. `package_files` writes the variable into each package that holds the woven statement:

```yaml
# ctxweaver.yaml
package_files:
  - filename: ctxweaver_tracer.go
    template: |
      var tracer = otel.Tracer({{.PackagePath | quote}})
    imports:
      - go.opentelemetry.io/otel
```

Each package that holds the statement gets this `ctxweaver_tracer.go`:

```go
// Code generated by ctxweaver. DO NOT EDIT.

package service

import "go.opentelemetry.io/otel"

var tracer = otel.Tracer("github.com/example/myapp/service")
```

Each entry of `package_files` is one file:

| Option | Type | Required | Description |
|--------|------|:--------:|-------------|
| `filename` | `string` | ✅ | The name of the file. It must end in `.go` |
| `external_test_package` | `bool` | | Puts the file in the external test package. `filename` must then end in `_test.go` |
| `template` | `string \| {file: string}` | ✅ | Go template for the declarations. ctxweaver writes the header, the package clause and the imports |
| `imports` | `[]string` | | Import paths of the file |

The template gets `{{.PackageName}}` and `{{.PackagePath}}`. The other [variables](#available-variables) are empty.

> [!TIP]
> Start each file name with `ctxweaver_`, as the examples do. Then it does not take the name of a file you write, such as your own `tracer.go`. ctxweaver never overwrites such a file. It reports an error instead.

ctxweaver decides on each package from the files as they are after the run:

| The package | ctxweaver |
|-------------|-----------|
| Holds the statement | Writes its files, or leaves each one that is up to date |
| Holds no statement | Leaves the files as they are. `ctxweaver remove` removes them |
| Has a file of that name that ctxweaver did not write | Reports an error, and leaves the file |

A package holds the statement when any of its functions does. That includes the functions ctxweaver leaves unchanged, such as one with [`//ctxweaver:skip`](#ctxweaverskip).

Each file joins one package:

| The entry | Package clause | Compiled into |
|-----------|----------------|---------------|
| `filename: ctxweaver_tracer.go` | `package service` | The package, and its tests |
| `filename: ctxweaver_fake_test.go` | `package service` | Its in-package tests only |
| `filename: ctxweaver_tracer_test.go` with `external_test_package: true` | `package service_test` | The external test package only |

An external test package cannot see what the package declares. So with `test: true`, it needs a file of its own:

```yaml
package_files:
  - filename: ctxweaver_tracer.go
    template: |
      var tracer = otel.Tracer({{.PackagePath | quote}})
    imports:
      - go.opentelemetry.io/otel
  - filename: ctxweaver_tracer_test.go
    external_test_package: true
    template: |
      var tracer = otel.Tracer({{.PackagePath | quote}})
    imports:
      - go.opentelemetry.io/otel
```

ctxweaver warns when a package holds the statement, but none of the files would compile with its woven code:

| The package | And `package_files` has |
|-------------|-------------------------|
| Holds it outside tests | No entry for the package whose name does not end in `_test.go` |
| Holds it only in in-package tests | No entry for the package |
| Is an external test package that holds it | No entry with `external_test_package` |

> [!NOTE]
> ctxweaver writes the package files before the woven files. `goimports` then finds `tracer` in the package, so it adds no import for it.

> [!WARNING]
> A template with a different structure does not match the statements of the old one. Switching from `otel.Tracer(...).Start(...)` to `tracer.Start(...)` inserts a second statement. Run `ctxweaver remove` with the old config first, then weave with the new one.

## Directives

### `//ctxweaver:skip`

Skip processing for a specific function or entire file:

```go
//ctxweaver:skip
func legacyHandler(ctx context.Context) {
    // This function will not be modified
}
```

File-level skip (place at the top of the file):

```go
//ctxweaver:skip

package legacy

// All functions in this file will be skipped
```

Statement-level skip, as a leading or trailing comment, keeps a matching statement as it is:

```go
func handler(ctx context.Context) {
    ctx, span := tracer.Start(ctx, "manually.Named") //ctxweaver:skip
    defer span.End()
}
```

To say why, write a reason after `//`, as in `//ctxweaver:skip // traced upstream`. A reason after ` - ` is also accepted, for compatibility.

> [!IMPORTANT]
> A comment such as `//ctxweaver:bogus` gets a warning, as does any other comment starting with `ctxweaver:`.
> The file that holds it is left unchanged. The run still exits 0.

> [!WARNING]
> Do not start a comment in the template with `ctxweaver:`, as in `// ctxweaver: generated`. Every woven file would then hold a malformed directive, and ctxweaver would not rewrite it again.

## Existing Statement Detection

ctxweaver detects if a matching statement already exists and:

1. **Skips** if the statement is up-to-date
2. **Updates** if the function name in the statement doesn't match (e.g., after rename)
3. **Inserts** if no matching statement exists

A statement matches when it has the same structure as the rendered template. Identifiers must be equal, while string and number literals may differ. So a renamed function updates its span name, but a changed variable name gives a new statement. Arguments in place of [`{{rest}}`](#arguments-added-by-hand) are not compared.

An update keeps the comments around each statement it rewrites.

## Performance

ctxweaver uses `golang.org/x/tools/go/packages` to load type information efficiently:

- **Single load**: All target packages are loaded in one pass
- **Accurate type resolution**: Import paths are resolved correctly via type information
- **Comment preservation**: Uses DST (Decorated Syntax Tree) to preserve comments

## Import Management

ctxweaver automatically adds imports specified in the config file when statements are inserted.

> [!NOTE]
> ctxweaver does not reorder or reformat existing imports. Use `goimports` or `gci` after ctxweaver if you need consistent import formatting.

## Hooks

ctxweaver supports pre and post hooks to run shell commands before and after processing.

```yaml
hooks:
  pre:
    - go mod tidy
  post:
    - gci write .
    - gofmt -w .
```

### Pre Hooks

Commands run sequentially before processing. If any command fails (non-zero exit), processing is aborted and no files are modified. Useful for:

- Running `go mod tidy` to ensure dependencies are up to date
- Validating preconditions

### Post Hooks

Commands run sequentially after processing. If any command fails, an error is reported but files have already been modified. Useful for:

- Formatting code with `gofmt`
- Organizing imports with `gci` or `goimports`
- Running linters with auto-fix

> [!TIP]
> ctxweaver adds imports but does not organize them. Since `goimports` only adds/removes imports without reordering, use tools like [`gci`](https://github.com/daixiang0/gci) or `golangci-lint run --fix` (with gci enabled) to enforce consistent import ordering.
>
> **Recommended post hooks:**
> ```yaml
> hooks:
>   post:
>     - gci write .
>     - gofmt -w .
> ```
>
> Or with golangci-lint:
> ```yaml
> hooks:
>   post:
>     - golangci-lint run --fix ./...
> ```

Use the `--no-hooks` option to skip hooks (useful for CI or when running ctxweaver as part of a larger pipeline).

## Documentation

- [Architecture](./docs/ARCHITECTURE.md) - Technical specification and design decisions
- [AGENTS.md](./AGENTS.md) - Repository instructions for contributors and coding agents

## Development

```bash
# Run tests
go test ./...

# Build CLI
go build -o bin/ctxweaver ./cmd/ctxweaver

# Run on a project
./bin/ctxweaver --config ctxweaver.yaml ./...
```

## Why ctxweaver?

For Go instrumentation, there are two main approaches: **compile-time instrumentation** (like [Datadog Orchestrion](https://github.com/DataDog/orchestrion)) and **code generation** (like ctxweaver). Here's how they compare:

| Feature | ctxweaver | [Orchestrion](https://github.com/DataDog/orchestrion) |
|---------|-----------|-------------|
| Approach | Explicit code generation | Compile-time AST injection |
| Output visibility | Generated code in source files | Hidden in build process |
| Comment preservation | Yes ([DST](https://github.com/dave/dst)) | N/A (no source modification) |
| Vendor lock-in | None (template-based) | Datadog by default |
| Custom templates | Full control via Go templates | Limited (`//dd:span` directive) |
| Framework support | Carriers in the config (Echo, Gin, Fiber, etc.) | Via integrations |
| Reversibility | `ctxweaver remove` | Remove toolchain config |
| Git diff | Visible changes | No source changes |

### When to Choose ctxweaver

1. **You want visible, reviewable code**: Generated statements appear in your source files and git history. Code reviewers can see exactly what instrumentation is added.

2. **You need full template control**: Define exactly what gets inserted using Go templates. Not limited to predefined patterns.

3. **You want vendor independence**: Works with any APM (New Relic, OpenTelemetry, custom solutions). No SDK lock-in.

4. **You use context-carrying frameworks**: Built-in support for Echo, Gin, Fiber, Cobra, urfave/cli context types.

5. **You want idempotent updates**: Re-running ctxweaver updates existing statements (e.g., after function rename) without duplication.

### When to Choose Orchestrion

1. **You prefer zero source changes**: Instrumentation happens at compile time with no visible code modifications.

2. **You use Datadog**: Native integration with Datadog APM and ASM.

3. **You want automatic library instrumentation**: Orchestrion can instrument third-party library calls automatically.

> [!NOTE]
> Traditional AOP libraries ([gogap/aop](https://github.com/gogap/aop), [AspectGo](https://github.com/AkihiroSuda/aspectgo)) exist but are largely unmaintained. Go's culture favors explicit code over implicit magic, which is why ctxweaver generates visible source code rather than hiding instrumentation in the build process.

## License

MIT License
