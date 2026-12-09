# laravel-go-auth

Community authentication packages for Laravel Go (`go.laravel.com`, 0.x). Laravel Go has session login but no two-factor, passkeys, or API tokens; these packages fill that gap.

- `twofactor`: TOTP two-factor authentication with recovery codes.
- `passkeys`: passwordless login with passkeys (WebAuthn).
- `apitokens`: hashed, scoped, expiring API tokens, used through `auth.Via`.

## Layout

- One Go module per package, in its own top-level directory: `github.com/sanlilab/<repo>/<package>`. No `go.mod` at the root.
- Release a package with a prefixed tag: `<package>/vX.Y.Z`. Before 1.0, a minor bump may break.
- For local work across modules, use an uncommitted `go.work` (`go work init ./*/`). It is in `.gitignore`.
- The minimum Go version equals Laravel Go's, currently 1.27.

## Read before writing code

- Framework docs: https://laravel.com/go/docs (0.x). Source: https://github.com/laravel/go, read from the module cache of the version in `go.mod`.
- Never guess a framework API from PHP Laravel, Laravel for Rust, or another Go framework. Read the docs, then the framework source.

## Shape: it should feel like a first-party Laravel package

- Each package is a `laravel.Package`: a type with `Register(app *laravel.Registrar) error`, built by `New()`.
- Follow the package guide's naming: prefix routes, commands, seeders, feature flags, and service types with the package name; views use `<package>::`; migrations live in a `migrations` package with an `All` variable.
- Small public API with domain names. Keep internals in `internal/`. Do not leak the wrapped library's types unless that is the point.
- Tests live in `<package>_test`; shared helpers in `helpers_test.go` or `internal/testapp`.
- Start with the docs' `packages`, `authentication`, `middleware`, `session`, `migrations`, `models`, and `testing` guides.
- Bind to the framework's own hooks: `auth.Authenticatable`, `auth.ModelUsers[User]`, `auth.Via`, `auth.Session[User]`.

## Rules

- Each package builds on a popular, maintained Go library instead of reimplementing what it does. Pin exact versions at least two weeks old.
- Secrets (tokens, keys, webhook URLs) never reach logs, error messages, or `%v` output.
- Comments only for a non-obvious *why*.
- Each package ships its guides in `docs/` and an agent skill in `skills/<package>/`. A change to a public item, a limit, an error, or a variable changes the guide that documents it in the same commit.

## Done means

`gofmt`, `go vet`, and `go test ./...` pass in every module you touched.

## Git

Small logical commits. No attribution trailers. Never push or publish. The maintainer does.

## Tests

Use the framework's testing helpers and a real database driver (SQLite in memory by default). Test behavior, not internals. No network calls.
