# Testing

- [Introduction](#introduction)
- [Generating codes](#generating-codes)
- [A user with two-factor authentication](#a-user-with-two-factor-authentication)
- [Testing the challenge](#testing-the-challenge)
- [Testing recovery codes](#testing-recovery-codes)
- [Testing the throttle](#testing-the-throttle)

<a name="introduction"></a>
## Introduction

Test two-factor logins the way a browser goes through them: post the password to your login route, then post a code to the challenge route with the same client. The test client keeps the session cookie between requests, so the second request finds the pending login. The secrets and recovery codes live in the test's database, which `laraveltest.RefreshDatabase` rolls back when the test ends, so nothing needs faking.

The examples use the `User` model and factory from a new application, the login handler from [The Login Challenge](challenge.md#starting-a-challenge), and the package's challenge route. The framework's `testing.md` guide covers the rest of the test setup, such as `tests.New`.

<a name="generating-codes"></a>
## Generating codes

A test plays the authenticator app: it generates the code from the setup key with the same library the package uses, `github.com/pquerna/otp`. Freeze the clock first with `client.Freeze()`, so the code the test generates is the one the package expects, and read the time from `client.Now()`:

```go
import (
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

func codeAt(t *testing.T, setup *twofactor.Setup, at time.Time) string {
	t.Helper()

	code, err := totp.GenerateCodeCustom(setup.SetupKey().Reveal(), at, totp.ValidateOpts{
		Period:    30,
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	})
	if err != nil {
		t.Fatal(err)
	}

	return code
}
```

<a name="a-user-with-two-factor-authentication"></a>
## A user with two-factor authentication

Call `Enable` and `Confirm` directly, with `client.Context()`. Every code works once, and confirming uses the current one, so travel to the next 30-second step before the test logs in with a code:

```go
func userWithTwoFactor(t *testing.T, client *laraveltest.Client) (models.User, *twofactor.Setup) {
	t.Helper()

	user := client.Create(factories.User)
	setup, err := twofactor.Enable(client.Context(), &user)
	if err != nil {
		t.Fatal(err)
	}
	if err := twofactor.Confirm(client.Context(), &user, codeAt(t, setup, client.Now())); err != nil {
		t.Fatal(err)
	}
	client.Travel(30 * time.Second)

	return user, setup
}
```

<a name="testing-the-challenge"></a>
## Testing the challenge

A correct password leads to the challenge, and the code completes the login:

```go
func TestTheCodeCompletesTheLogin(t *testing.T) {
	client := tests.New(t)
	client.Freeze()
	user, setup := userWithTwoFactor(t, client)

	client.Post("/login", url.Values{"email": {user.Email}, "password": {"password"}}).
		AssertRedirect("/two-factor-challenge").
		AssertGuest()

	client.Post("/two-factor-challenge", url.Values{"code": {codeAt(t, setup, client.Now())}}).
		AssertRedirect("/").
		AssertAuthenticatedAs(&user)
}
```

A wrong code fails validation on `code`. Send the request as JSON to check the field, or with `From` to check the redirect back:

```go
client.WithHeader("Accept", "application/json").
	Post("/two-factor-challenge", url.Values{"code": {"000000"}}).
	AssertInvalidMessage("code", "The provided two-factor authentication code was invalid.")
```

An answer without a pending login gets a `401`:

```go
client.WithHeader("Accept", "application/json").
	Post("/two-factor-challenge", url.Values{"code": {"123456"}}).
	AssertUnauthorized().
	AssertError(twofactor.ErrNoPendingLogin)
```

To check that a second device can't reuse a code, give it its own cookie jar with `client.NewBrowser()`.

<a name="testing-recovery-codes"></a>
## Testing recovery codes

Post one of the setup's codes in `recovery_code`, and count what's left:

```go
func TestARecoveryCodeCompletesTheLogin(t *testing.T) {
	client := tests.New(t)
	client.Freeze()
	user, setup := userWithTwoFactor(t, client)

	client.Post("/login", url.Values{"email": {user.Email}, "password": {"password"}})
	client.Post("/two-factor-challenge", url.Values{"recovery_code": {setup.RecoveryCodes()[0].Reveal()}}).
		AssertAuthenticatedAs(&user)

	remaining, err := twofactor.RemainingRecoveryCodes(client.Context(), &user)
	if err != nil || remaining != 7 {
		t.Fatalf("%d codes remain with error %v, want 7", remaining, err)
	}
}
```

<a name="testing-the-throttle"></a>
## Testing the throttle

Send `TWO_FACTOR_ATTEMPTS_PER_MINUTE` wrong answers, then check that the next one gets a `429` before its code is checked:

```go
for range 5 {
	client.WithHeader("Accept", "application/json").
		Post("/two-factor-challenge", url.Values{"code": {"000000"}}).
		AssertUnprocessable()
}

client.WithHeader("Accept", "application/json").
	Post("/two-factor-challenge", url.Values{"code": {codeAt(t, setup, client.Now())}}).
	AssertTooManyRequests()
```

The counters live in the test's cache store, which each test client gets fresh.
