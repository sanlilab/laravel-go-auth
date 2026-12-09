# Testing

- [Introduction](#introduction)
- [Testing without an authenticator](#testing-without-an-authenticator)
- [A software authenticator](#a-software-authenticator)
- [Testing registration and login](#testing-registration-and-login)
- [Testing throttling](#testing-throttling)

<a name="introduction"></a>
## Introduction

Many passkey tests need no authenticator: listing and deleting passkeys, the shape of the options, and who may call which route. A test that registers a passkey or logs in with one needs something that signs like an authenticator. [`github.com/descope/virtualwebauthn`](https://github.com/descope/virtualwebauthn) is a software authenticator for Go tests, and the package's own tests use it.

The examples use the `User` model and factory from a new application, and the package's routes at their default paths. The framework's `testing.md` guide covers the rest of the test setup, such as `tests.New`.

<a name="testing-without-an-authenticator"></a>
## Testing without an authenticator

`ActingAs` logs a user in for the management routes, and guests get a `401`:

```go
func TestRegistrationAsksForADiscoverablePasskey(t *testing.T) {
	client := tests.New(t).WithHeader("Accept", "application/json")
	user := client.Create(factories.User)

	client.ActingAs(&user).Post("/user/passkeys/options", nil).
		AssertOK().
		AssertJSONPath("publicKey.authenticatorSelection.residentKey", "required").
		AssertJSONPath("publicKey.authenticatorSelection.userVerification", "required")
	client.ActingAs(&user).Get("/user/passkeys").AssertOK().AssertJSONCount("", 0)
}

func TestGuestsCannotRegisterPasskeys(t *testing.T) {
	client := tests.New(t).WithHeader("Accept", "application/json")

	client.Post("/user/passkeys/options", nil).AssertUnauthorized()
}
```

<a name="a-software-authenticator"></a>
## A software authenticator

Add the software authenticator as a test dependency:

```shell
go get github.com/descope/virtualwebauthn@v1.0.5
```

The authenticator signs for one origin, which must be the relying party's. Set `APP_URL=http://localhost` in `.env.testing`, and use the same origin below.

The helper plays the browser: it answers the server's options as `navigator.credentials.create` and `navigator.credentials.get` would. It keeps its own cookie jar with `client.NewBrowser()`, so an answer reaches the session that holds its ceremony. The authenticator returns the user handle that registration gave it, as a discoverable passkey does:

```go
import "github.com/descope/virtualwebauthn"

var relyingParty = virtualwebauthn.RelyingParty{ID: "localhost", Name: "Laravel", Origin: "http://localhost"}

// browser is a browser with a software authenticator that holds one passkey.
type browser struct {
	client        *laraveltest.Client
	authenticator virtualwebauthn.Authenticator
	credential    virtualwebauthn.Credential
}

func newBrowser(client *laraveltest.Client) *browser {
	return &browser{
		client:        client.NewBrowser().WithHeader("Accept", "application/json"),
		authenticator: virtualwebauthn.NewAuthenticator(),
		credential:    virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2),
	}
}

// register registers the passkey for user, and returns the answer of the route that stores it.
func (b *browser) register(t *testing.T, user *models.User, name string) *webtest.Response {
	options, err := virtualwebauthn.ParseAttestationOptions(
		b.client.ActingAs(user).Post("/user/passkeys/options", nil).AssertOK().Body)
	if err != nil {
		t.Fatal(err)
	}
	b.authenticator.Options.UserHandle = []byte(options.UserID)
	credential := virtualwebauthn.CreateAttestationResponse(relyingParty, b.authenticator, b.credential, *options)

	return b.client.ActingAs(user).PostJSON("/user/passkeys", map[string]any{
		"name":       name,
		"credential": json.RawMessage(credential),
	})
}

// logIn logs in with the passkey, and returns the answer of the login route.
func (b *browser) logIn(t *testing.T) *webtest.Response {
	options, err := virtualwebauthn.ParseAssertionOptions(
		b.client.Post("/login/passkey/options", nil).AssertOK().Body)
	if err != nil {
		t.Fatal(err)
	}
	credential := virtualwebauthn.CreateAssertionResponse(relyingParty, b.authenticator, b.credential, *options)

	return b.client.PostJSON("/login/passkey", map[string]any{"credential": json.RawMessage(credential)})
}
```

To test the [signature counter](security.md#the-signature-counter), set `b.credential.Counter` before a login.

<a name="testing-registration-and-login"></a>
## Testing registration and login

With the helper, a test registers a passkey as the logged-in user, then logs in with it as a guest:

```go
func TestARegisteredPasskeyLogsItsOwnerIn(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	browser := newBrowser(client)

	browser.register(t, &user, "MacBook").AssertCreated().AssertJSONPath("name", "MacBook")

	browser.logIn(t).
		AssertOK().
		AssertExactJSON(map[string]any{"two_factor": false}).
		AssertAuthenticatedAs(&user)
}
```

A deleted passkey stops logging in, even though the authenticator still holds it:

```go
func TestADeletedPasskeyCannotLogIn(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	browser := newBrowser(client)
	browser.register(t, &user, "MacBook").AssertCreated()
	list, _ := passkeys.List(client.Context(), &user)

	client.ActingAs(&user).Delete(fmt.Sprintf("/user/passkeys/%d", list[0].ID)).AssertNoContent()

	browser.logIn(t).
		AssertUnprocessable().
		AssertErrorWhere(func(*passkeys.RejectedError) bool { return true }).
		AssertGuest()
}
```

With a login handler that [asks for a two-factor code](two-factor.md), the same helper tests a login that waits for one: assert `{"two_factor": true}` and `AssertGuest()`, then answer the challenge with the same client, as `twofactor`'s testing guide shows.

<a name="testing-throttling"></a>
## Testing throttling

The login's rate limit counts every answer before it checks anything, and only a successful login starts it over. An answer sent without the session that asked for options fails with `passkeys.ErrNoCeremony` after it's counted, so a test can spend the limit with one signed credential:

```go
stranger := client.NewBrowser().WithHeader("Accept", "application/json")
for range 10 {
	stranger.PostJSON("/login/passkey", map[string]any{"credential": credential}).AssertUnprocessable()
}

stranger.PostJSON("/login/passkey", map[string]any{"credential": credential}).AssertTooManyRequests()
```

Requests for login options count against a limit of their own, `PASSKEYS_LOGIN_OPTIONS_PER_MINUTE`, `30` by default, and every login asks for options first. Each test client gets a fresh cache, so one test's attempts never reach another.
