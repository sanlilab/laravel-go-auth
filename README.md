# laravel-go-auth

<a href="https://sanlilab.dev">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/sanlilab/assets/main/logo/made-by-sanlilab-dark.svg">
    <img alt="Made by SanliLab" src="https://raw.githubusercontent.com/sanlilab/assets/main/logo/made-by-sanlilab-light.svg" height="32">
  </picture>
</a>

Community authentication packages for [Laravel Go](https://laravel.com/go). Laravel Go ships session login, password reset, email verification, and social login. These packages add what it leaves out:

- [`twofactor`](twofactor): TOTP two-factor authentication with recovery codes
- [`passkeys`](passkeys): passwordless login with passkeys (WebAuthn)
- [`apitokens`](apitokens): hashed, scoped, expiring API tokens

They port the behavior of the Rust crates in [laravel-rust-auth](https://github.com/sanlilab/laravel-rust-auth) to Laravel Go's own API.

Each package is its own Go module, so an application downloads only the packages it uses:

```shell
go get github.com/sanlilab/laravel-go-auth/twofactor
```

Each package is a `laravel.Package`. Register it in `bootstrap/app.go`:

```go
Packages: []laravel.Package{
	twofactor.New[models.User](models.Users{}),
	passkeys.New[models.User](models.Users{}),
	apitokens.New(),
},
```

Each package's README covers installation and an example, and links the package's guides. The guides live in the package's `docs/` directory and ship in the module, so an application reads the guides that match the version in its `go.mod`, offline.

## Agent skills

Each package also ships an [Agent Skill](https://agentskills.io) for coding agents that work in an application using it. The skill points the agent at the installed package's guides and lists the rules agents most often get wrong. Install the skills for the packages you use:

```shell
npx skills add sanlilab/laravel-go-auth --skill twofactor
npx skills add sanlilab/laravel-go-auth --skill passkeys
npx skills add sanlilab/laravel-go-auth --skill apitokens
```

The skills live in `<package>/skills/<package>/`, and `skills.sh.json` points the CLI there.

## Running the tests

Each package is its own module. Run the gates in each one:

```shell
for module in */go.mod; do
	(cd "$(dirname "$module")" && test -z "$(gofmt -l .)" && go vet ./... && go test ./...)
done
```

The tests use an in-memory SQLite database. To run them against PostgreSQL or MySQL, name a database in `TEST_DATABASE_URL`. Each test binary borrows a numbered copy of it, such as `auth_tests_1`, so the user needs permission to create databases:

```shell
TEST_DATABASE_URL=postgres://postgres@127.0.0.1/auth_tests go test ./...
TEST_DATABASE_URL=mysql://root@127.0.0.1/auth_tests go test ./...
```

For local work across modules, create an uncommitted workspace with `go work init ./*/`.
