# Testing

- [Introduction](#introduction)
- [Sending a token](#sending-a-token)
- [ActingAs skips the guard](#actingas-skips-the-guard)
- [Testing abilities](#testing-abilities)
- [Testing expiry and revocation](#testing-expiry-and-revocation)
- [Testing pruning](#testing-pruning)

<a name="introduction"></a>
## Introduction

Test your token routes the way a client calls them: create a real token in the test, and send it in the `Authorization` header. The tokens live in the test's database, which `laraveltest.RefreshDatabase` rolls back when the test ends, so nothing needs faking.

The examples use the `User` model and factory from a new application, and the routes from [Authenticating Requests](authentication.md#protecting-routes), [Token Abilities](abilities.md#checking-abilities-with-middleware), and [Issuing and Revoking Tokens](tokens.md#revoking-tokens). The framework's `testing.md` guide covers the rest of the test setup, such as `tests.New`.

<a name="sending-a-token"></a>
## Sending a token

`apitokens.Create` works in a test as it does in your application: pass it `client.Context()`. Send the plain text with the client's `WithToken`, which sets the `Authorization: Bearer` header:

```go
func TestATokenAuthenticatesItsOwner(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	token, err := apitokens.Create(client.Context(), &user, "laptop", []string{"*"})
	if err != nil {
		t.Fatal(err)
	}

	client.WithToken(token.PlainText.Reveal()).Get("/api/me").
		AssertOK().
		AssertSee(user.Email)
}
```

A request without a token, or with a wrong one, gets a `401`:

```go
func TestAWrongTokenIsRejected(t *testing.T) {
	client := tests.New(t)

	client.WithToken("1|not-the-secret").Get("/api/me").AssertUnauthorized()
}
```

<a name="actingas-skips-the-guard"></a>
## ActingAs skips the guard

`client.ActingAs(&user)` logs the user in without running `apitokens.Authenticate`'s guard, so the request has no token. Routes that only need the user pass, but every route behind `All` or `Any` answers `401`, because [abilities belong to tokens](abilities.md#requests-the-session-authenticated):

```go
func TestActingAsHasNoTokenAbilities(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).Get("/api/me").AssertOK()
	client.ActingAs(&user).Get("/api/servers").
		AssertUnauthorized().
		AssertError(apitokens.ErrNoToken)
}
```

Create a token with the abilities you want, and send it with `WithToken`, to test those routes.

<a name="testing-abilities"></a>
## Testing abilities

Create one token with the ability and one without, and check that the route lets only the first through. `AssertErrorWhere` checks which ability the `403` names:

```go
func TestListingServersNeedsTheReadAbility(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	reader, _ := apitokens.Create(client.Context(), &user, "reader", []string{"servers:read"})
	deployer, _ := apitokens.Create(client.Context(), &user, "deployer", []string{"servers:deploy"})

	client.WithToken(reader.PlainText.Reveal()).Get("/api/servers").AssertOK()
	client.WithToken(deployer.PlainText.Reveal()).Get("/api/servers").
		AssertForbidden().
		AssertErrorWhere(func(err *apitokens.MissingAbilityError) bool {
			return err.Ability == "servers:read"
		})
}
```

<a name="testing-expiry-and-revocation"></a>
## Testing expiry and revocation

`client.Travel` moves the clock that the package reads, so a test can step past a token's expiry:

```go
func TestATokenStopsWorkingWhenItExpires(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	token, _ := apitokens.Create(client.Context(), &user, "laptop", []string{"*"},
		apitokens.ExpiresIn(time.Hour))

	client.Travel(59 * time.Minute)
	client.WithToken(token.PlainText.Reveal()).Get("/api/me").AssertOK()

	client.Travel(2 * time.Minute)
	client.WithToken(token.PlainText.Reveal()).Get("/api/me").AssertUnauthorized()
}
```

To test `API_TOKENS_EXPIRATION`, pass `laraveltest.Env(map[string]string{"API_TOKENS_EXPIRATION": "30"})` to `tests.New`.

Revoke through your own route, then check that the token no longer works:

```go
func TestARevokedTokenStopsWorking(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	token, _ := apitokens.Create(client.Context(), &user, "laptop", []string{"*"})

	client.ActingAs(&user).Delete(fmt.Sprintf("/settings/tokens/%d", token.Token.ID)).AssertFound()

	client.WithToken(token.PlainText.Reveal()).Get("/api/me").AssertUnauthorized()
	client.AssertDatabaseMissing("personal_access_tokens", db.Values{"id": token.Token.ID})
}
```

<a name="testing-pruning"></a>
## Testing pruning

Run the command with `client.Command`, after traveling past the expiry:

```go
func TestPruningDeletesTokensThatExpiredLongAgo(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	expired, _ := apitokens.Create(client.Context(), &user, "old laptop", []string{"*"},
		apitokens.ExpiresIn(time.Hour))
	lasting, _ := apitokens.Create(client.Context(), &user, "ci", []string{"*"},
		apitokens.NeverExpires())

	client.Travel(26 * time.Hour)
	client.Command("apitokens:prune-expired --hours=24").AssertSuccessful()

	client.AssertDatabaseMissing("personal_access_tokens", db.Values{"id": expired.Token.ID})
	client.AssertDatabaseHas("personal_access_tokens", db.Values{"id": lasting.Token.ID})
}
```
