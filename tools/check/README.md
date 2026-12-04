# Linting format arguments passed to `*Cause` methods

Passing arguments to `GenWithStackByCause` or `FastGenWithCause` is deprecated. Previously, wrapped error strings were treated as `printf` format templates, and will behave wrongly if the message contained format directives (e.g. `%s`).

Keep cause text literal and pass format arguments to the template methods instead:
* **Formatting a template:** `errCode.GenWithStackByArgs(args...)` or `errCode.FastGenByArgs(args...)`
* **Wrapping a literal cause:** `errCode.Wrap(err).GenWithStackByCause()` or `errCode.Wrap(err).FastGenWithCause()`

In the future versions we will remove support for passing format arguments directly to `*Cause` methods, and only the template methods will accept formatting arguments.

Currently, you can enforce this in downstream repositories using the [Ruleguard rules](check/ruleguard/pingcap-errors.go).

## Setup with golangci-lint

Add `ruleguard` to your `.golangci.yml`:

```yaml
version: "2"
linters:
  enable:
    - gocritic

  settings:
    gocritic:
      disable-all: true
      enabled-checks:
        - ruleguard
      settings:
        ruleguard:
          failOn: all
          rules: '${config-path}/tools/check/ruleguard/pingcap-errors.go'

```

(Note: `${config-path}` resolves to the directory where `.golangci.yml` lives. If you already have `gocritic` enabled, just add `ruleguard` to your existing `enabled-checks` list instead of disabling everything else.)

Next, pull the rule file from your `pingcap/errors` dependency into your repo (or run this as a CI step before linting):

```sh
go mod download github.com/pingcap/errors
errors_dir=$(go list -m -f '{{.Dir}}' github.com/pingcap/errors)
mkdir -p tools/check/ruleguard
cp "$errors_dir/tools/check/ruleguard/pingcap-errors.go" tools/check/ruleguard/pingcap-errors.go
golangci-lint run
```

## Troubleshooting:

* **Missing DSL package:** Ruleguard requires `github.com/quasilyte/go-ruleguard/dsl` at runtime. If your linter fails to resolve it, add the DSL module to `go.mod`.
