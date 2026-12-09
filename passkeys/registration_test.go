package passkeys_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/descope/virtualwebauthn"
	"go.laravel.com/db"

	"github.com/sanlilab/laravel-go-auth/passkeys"
)

func TestAUserRegistersAPasskey(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	browser := newBrowser(t, client)

	browser.register(&user, "  MacBook  ").
		AssertCreated().
		AssertJSONPath("name", "MacBook").
		AssertJSONPath("last_used_at", nil)

	client.AssertDatabaseHas("passkeys", db.Values{"authenticatable_type": "user", "authenticatable_id": user.AuthIdentifier(), "name": "MacBook"})
}

func TestRegistrationAsksForAPasskeyThatCanLogInWithoutAUsername(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")

	client.ActingAs(&user).WithHeader("Accept", "application/json").Post("/user/passkeys/options", nil).
		AssertOK().
		AssertJSONPath("publicKey.rp.id", "localhost").
		AssertJSONPath("publicKey.rp.name", "Laravel").
		AssertJSONPath("publicKey.user.name", "taylor@laravel.com").
		AssertJSONPath("publicKey.user.displayName", "Taylor").
		AssertJSONPath("publicKey.authenticatorSelection.residentKey", "required").
		AssertJSONPath("publicKey.authenticatorSelection.requireResidentKey", true).
		AssertJSONPath("publicKey.authenticatorSelection.userVerification", "required").
		AssertJSONPath("publicKey.attestation", "none").
		AssertJSONPath("publicKey.timeout", float64(300000))
}

func TestASecondPasskeyKeepsTheUserHandleAndExcludesTheFirst(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	first := newBrowser(t, client)
	first.register(&user, "MacBook").AssertCreated()

	second := newBrowser(t, client)
	options := second.registrationOptions(&user)

	if options.UserID != string(first.authenticator.Options.UserHandle) {
		t.Error("the second passkey's options name another user handle")
	}
	if len(options.ExcludeCredentials) != 1 {
		t.Errorf("the options exclude %d passkeys, want the first one", len(options.ExcludeCredentials))
	}
	second.client.ActingAs(&user).PostJSON("/user/passkeys", map[string]any{"name": "iPhone", "credential": second.create(options)}).AssertCreated()
	second.logIn().AssertOK().AssertAuthenticatedAs(&user)
}

func TestACorruptStoredUserHandleIsAServerError(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	newBrowser(t, client).register(&user, "MacBook").AssertCreated()
	if _, err := db.Table("passkeys").Update(client.Context(), db.Values{"user_handle": "not-a-uuid"}); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&user).WithHeader("Accept", "application/json").Post("/user/passkeys/options", nil).AssertInternalServerError()
}

func TestGuestsCannotRegisterPasskeys(t *testing.T) {
	client := newApp(t).WithHeader("Accept", "application/json")

	client.Post("/user/passkeys/options", nil).AssertUnauthorized()
	client.PostJSON("/user/passkeys", map[string]any{"credential": map[string]any{}}).AssertUnauthorized()
	client.Get("/user/passkeys").AssertUnauthorized()
}

func TestRegisteringNeedsOptionsFirst(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	browser := newBrowser(t, client)
	options := browser.registrationOptions(&user)

	stranger := newBrowser(t, client)
	stranger.client.ActingAs(&user).PostJSON("/user/passkeys", map[string]any{"credential": browser.create(options)}).
		AssertUnprocessable().
		AssertError(passkeys.ErrNoCeremony)
}

func TestARegistrationCeremonyWorksOnce(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	browser := newBrowser(t, client)
	credential := browser.create(browser.registrationOptions(&user))

	response := browser.client.ActingAs(&user).PostJSON("/user/passkeys", map[string]any{"credential": credential}).AssertCreated()
	cookie := response.Cookie(sessionCookie)
	browser.client.ActingAs(&user).PostJSON("/user/passkeys", map[string]any{"credential": credential}).
		AssertError(passkeys.ErrNoCeremony)

	if cookie != nil {
		replay := client.NewBrowser().WithHeader("Accept", "application/json").WithCookie(cookie.Name, cookie.Value)
		replay.ActingAs(&user).PostJSON("/user/passkeys", map[string]any{"credential": credential}).
			AssertError(passkeys.ErrNoCeremony)
	}
	client.AssertDatabaseCount("passkeys", 1)
}

func TestAskingForRegistrationOptionsAgainReplacesTheSessionsCeremony(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	browser := newBrowser(t, client)

	old := browser.registrationOptions(&user)
	latest := browser.registrationOptions(&user)
	browser.client.ActingAs(&user).PostJSON("/user/passkeys", map[string]any{"credential": browser.create(old)}).
		AssertUnprocessable().
		AssertErrorWhere(rejected)

	// The failed answer used the latest ceremony up too.
	browser.client.ActingAs(&user).PostJSON("/user/passkeys", map[string]any{"credential": browser.create(latest)}).
		AssertError(passkeys.ErrNoCeremony)
	client.AssertDatabaseEmpty("passkeys")
}

func TestARegistrationStartedForAnotherUserIsRejected(t *testing.T) {
	client := newApp(t)
	taylor := createUser(t, client, "taylor@laravel.com")
	abigail := createUser(t, client, "abigail@laravel.com")
	browser := newBrowser(t, client)
	credential := browser.create(browser.registrationOptions(&taylor))

	browser.client.ActingAs(&abigail).PostJSON("/user/passkeys", map[string]any{"credential": credential}).
		AssertUnprocessable().
		AssertError(passkeys.ErrNoCeremony)
	client.AssertDatabaseEmpty("passkeys")
}

func TestARegistrationFromAnotherOriginIsRejected(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	browser := newBrowser(t, client)
	options := browser.registrationOptions(&user)
	browser.authenticator.Options.UserHandle = []byte(options.UserID)
	phishing := virtualwebauthn.RelyingParty{ID: "localhost", Name: "Laravel", Origin: "http://evil.localhost"}
	credential := virtualwebauthn.CreateAttestationResponse(phishing, browser.authenticator, browser.credential, *options)

	browser.client.ActingAs(&user).PostJSON("/user/passkeys", map[string]any{"credential": rawJSON(credential)}).
		AssertUnprocessable().
		AssertErrorWhere(rejected)
}

func TestARegistrationWithoutUserVerificationIsRejected(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	browser := newBrowser(t, client)
	browser.authenticator.Options.UserNotVerified = true

	browser.register(&user, "MacBook").AssertUnprocessable().AssertErrorWhere(rejected)
}

func TestPasskeyNamesAreLimitedWithoutUsingTheCeremony(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	browser := newBrowser(t, client)
	credential := browser.create(browser.registrationOptions(&user))

	browser.client.ActingAs(&user).PostJSON("/user/passkeys", map[string]any{"name": strings.Repeat("é", 256), "credential": credential}).
		AssertInvalidMessage("name", "The name field must not be greater than 255 characters.")
	browser.client.ActingAs(&user).PostJSON("/user/passkeys", map[string]any{"name": " ", "credential": credential}).
		AssertCreated().
		AssertJSONPath("name", "Passkey")
}

func TestACredentialThatIsntWebAuthnJSONFailsValidationWithoutUsingTheCeremony(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	browser := newBrowser(t, client)
	credential := browser.create(browser.registrationOptions(&user))

	browser.client.ActingAs(&user).PostJSON("/user/passkeys", map[string]any{"credential": map[string]any{"id": "x"}}).AssertInvalid("credential")
	browser.client.ActingAs(&user).PostJSON("/user/passkeys", map[string]any{"name": "MacBook"}).AssertInvalid("credential")
	browser.client.ActingAs(&user).PostJSON("/user/passkeys", map[string]any{"credential": credential}).AssertCreated()
}

func TestAPasskeyRegisteredTwiceIsAConflict(t *testing.T) {
	client := newApp(t)
	taylor := createUser(t, client, "taylor@laravel.com")
	abigail := createUser(t, client, "abigail@laravel.com")
	browser := newBrowser(t, client)
	browser.register(&taylor, "MacBook").AssertCreated()

	browser.register(&abigail, "MacBook").AssertConflict().AssertError(passkeys.ErrAlreadyRegistered)
}

func TestAUserListsAndDeletesTheirPasskeys(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	newBrowser(t, client).register(&user, "MacBook").AssertCreated()
	newBrowser(t, client).register(&user, "iPhone").AssertCreated()

	list := client.ActingAs(&user).Get("/user/passkeys").AssertOK().AssertJSONCount("", 2).JSON[[]passkeys.RegisteredPasskey]()
	if list[0].Name != "MacBook" || list[1].Name != "iPhone" {
		t.Fatalf("listed %+v, want MacBook then iPhone", list)
	}
	for _, item := range client.ActingAs(&user).Get("/user/passkeys").JSON[[]map[string]any]() {
		if len(item) != 4 || item["id"] == nil || item["name"] == nil || item["created_at"] == nil {
			t.Fatalf("a listed passkey reads %v, want id, name, created_at, and last_used_at only", item)
		}
	}

	client.ActingAs(&user).Delete(fmt.Sprintf("/user/passkeys/%d", list[0].ID)).AssertNoContent()
	remaining, err := passkeys.List(client.Context(), &user)
	if err != nil || len(remaining) != 1 || remaining[0].Name != "iPhone" {
		t.Fatalf("got %+v with error %v, want only iPhone", remaining, err)
	}
}

func TestAUserCannotDeleteSomeoneElsesPasskey(t *testing.T) {
	client := newApp(t)
	taylor := createUser(t, client, "taylor@laravel.com")
	abigail := createUser(t, client, "abigail@laravel.com")
	newBrowser(t, client).register(&taylor, "MacBook").AssertCreated()
	list, _ := passkeys.List(client.Context(), &taylor)

	client.ActingAs(&abigail).Delete(fmt.Sprintf("/user/passkeys/%d", list[0].ID)).AssertNotFound()
	client.AssertDatabaseCount("passkeys", 1)
}
