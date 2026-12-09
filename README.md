# laravel-go-auth

<a href="https://sanlilab.dev">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/sanlilab/assets/main/logo/made-by-sanlilab-dark.svg">
    <img alt="Made by SanliLab" src="https://raw.githubusercontent.com/sanlilab/assets/main/logo/made-by-sanlilab-light.svg" height="32">
  </picture>
</a>

Community authentication packages for [Laravel Go](https://laravel.com/go). Laravel Go ships session login, password reset, email verification, and social login. These packages add what it leaves out:

- `twofactor`: TOTP two-factor authentication with recovery codes
- `passkeys`: passwordless login with passkeys (WebAuthn)
- `apitokens`: hashed, scoped, expiring API tokens

Work in progress.

Each package is its own Go module, so an application downloads only the packages it uses:

```shell
go get github.com/sanlilab/laravel-go-auth/twofactor
```

Each package is a `laravel.Package`. Register it in `bootstrap/app.go`:

```go
Packages: []laravel.Package{twofactor.New()},
```
