# ctxweaver for Laravel Go users

[Laravel Go](https://laravel.com/go/docs/tracing) records spans on its own. It traces requests, commands, jobs, queries and more. ctxweaver adds a span to each of your own functions that take a `context.Context`. Those spans become children of the span Laravel Go started.

## Configuration

```yaml
# ctxweaver.yaml
template: |
  {{.CtxVar}}, span := tracing.Start({{.Ctx}}, {{.FuncName | quote}}{{rest}}); defer span.End()

imports:
  - go.laravel.com/tracing

packages:
  patterns:
    - ./...
```

| Part | Why |
|------|-----|
| `{{.CtxVar}}, span :=` | Calls made after it see the new span, because the context parameter now carries it |
| `{{.FuncName \| quote}}` | Names the span after the function, such as `services.PopularPosts`. Use `{{.FullFuncName}}` when two packages share a name |
| `{{rest}}` | Lets you add attributes by hand. ctxweaver keeps them. See [Attributes](#attributes) |

## Result

Run `ctxweaver ./...` on this file:

```go
func PopularPosts(ctx context.Context, user User) []string {
	return nil
}

func TrendingPosts(ctx context.Context, user User) []string {
	ctx, span := tracing.Start(ctx, "services.PopularPosts", "user.id", user.ID)
	defer span.End()

	return nil
}

func RefreshFeeds(ctx context.Context) error {
	ctx, span := tracing.Start(ctx, "feeds:refresh") //ctxweaver:skip // a command's root span
	defer span.End()

	return nil
}
```

The result is:

```go
func PopularPosts(ctx context.Context, user User) []string {
	ctx, span := tracing.Start(ctx, "services.PopularPosts")
	defer span.End()

	return nil
}

func TrendingPosts(ctx context.Context, user User) []string {
	ctx, span := tracing.Start(ctx, "services.TrendingPosts", "user.id", user.ID)
	defer span.End()

	return nil
}

func RefreshFeeds(ctx context.Context) error {
	ctx, span := tracing.Start(ctx, "feeds:refresh") //ctxweaver:skip // a command's root span
	defer span.End()

	return nil
}
```

| Function | What ctxweaver did |
|----------|--------------------|
| `PopularPosts` | Inserted a span |
| `TrendingPosts` | Updated the span name after a rename, and kept `"user.id", user.ID` |
| `RefreshFeeds` | Kept the statement as it is, because of `//ctxweaver:skip` |

## Attributes

`tracing.Start` takes attributes after the span name. Add them to a woven statement by hand:

```go
ctx, span := tracing.Start(ctx, "services.PopularPosts", "user.id", user.ID)
```

ctxweaver still recognizes this statement as its own, because of `{{rest}}` in the template. A later run updates only the span name.

> [!WARNING]
> Without `{{rest}}`, ctxweaver does not recognize a statement with added attributes. It inserts a second one above it, and `span` is then declared twice in one scope. The code does not compile.

## Span names of your own

A span name such as `feeds:refresh` does not follow the function name. Mark the statement with `//ctxweaver:skip`, or ctxweaver renames it to the function name:

```go
ctx, span := tracing.Start(ctx, "feeds:refresh") //ctxweaver:skip // a command's root span
```

## Why not to add `*web.Request` as a carrier

Only `context.Context` is a carrier by default. Leave `*web.Request` out of `carriers`:

| Reason | Detail |
|--------|--------|
| Laravel Go traces requests already | Each request gets a span named after its method and route, such as `GET /users/{user}` |
| The template cannot reassign `r` | `r, span := tracing.Start(r, ...)` assigns a `context.Context` to a `*web.Request`. It does not compile |
| Laravel Go asks for `context.Context` in your own functions | A function that takes a `*web.Request` can run only during a request |

So keep handlers thin, and pass `r` to functions that take a `context.Context`. ctxweaver weaves those functions:

```go
func Ship(r *web.Request) *web.Response {
	posts := services.PopularPosts(r, user) // r is a context.Context
	// ...
}
```

> [!CAUTION]
> Do not add `*web.Request` as a [carrier](../README.md#context-carriers) without a template of its own. With the template above, every handler then fails to compile.
