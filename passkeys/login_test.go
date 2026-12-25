package passkeys_test

import (
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/descope/virtualwebauthn"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/rate"

	"github.com/sanlilab/laravel-go-auth/passkeys"
)

func rejected(*passkeys.RejectedError) bool { return true }

func TestAPasskeyLogsItsOwnerIn(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	browser := newBrowser(t, client)
	browser.register(&user, "MacBook").AssertCreated().AssertJSONPath("name", "MacBook")

	browser.logIn().
		AssertOK().
		AssertExactJSON(map[string]any{"two_factor": false}).
		AssertAuthenticatedAs(&user)
}

func TestLoggingInRecordsWhenThePasskeyWasUsed(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	browser := newBrowser(t, client)
	browser.register(&user, "MacBook").AssertCreated()

	browser.logIn().AssertOK()

	list, err := passkeys.List(client.Context(), &user)
	if err != nil || len(list) != 1 || list[0].LastUsedAt == nil {
		t.Fatalf("got %+v with error %v, want one passkey with last_used_at", list, err)
	}
}

func TestRememberGivesTheRememberCookie(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	browser := newBrowser(t, client)
	browser.register(&user, "MacBook").AssertCreated()

	credential := browser.get(browser.loginOptions())
	browser.client.PostJSON("/login/passkey", map[string]any{"credential": credential, "remember": true}).
		AssertOK().
		AssertCookiePresent("remember_web")
}

func TestAnUnknownPasskeyIsRejected(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	registered := newBrowser(t, client)
	registered.register(&user, "MacBook").AssertCreated()

	stranger := newBrowser(t, client)
	stranger.authenticator.Options.UserHandle = registered.authenticator.Options.UserHandle
	stranger.logIn().AssertUnprocessable().AssertErrorWhere(rejected).AssertGuest()
}

func TestAPasskeyAnsweredWithAnotherUserHandleIsRejected(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	browser := newBrowser(t, client)
	browser.register(&user, "MacBook").AssertCreated()

	browser.authenticator.Options.UserHandle = []byte("0123456789abcdef")
	browser.logIn().AssertUnprocessable().AssertErrorWhere(rejected).AssertGuest()
}

func TestASignatureForAnotherChallengeIsRejected(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	browser := newBrowser(t, client)
	browser.register(&user, "MacBook").AssertCreated()

	old := browser.loginOptions()
	browser.loginOptions()
	browser.client.PostJSON("/login/passkey", map[string]any{"credential": browser.get(old)}).
		AssertUnprocessable().
		AssertErrorWhere(rejected).
		AssertGuest()
}

func TestAskingForLoginOptionsAgainReplacesTheSessionsCeremony(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	browser := newBrowser(t, client)
	browser.register(&user, "MacBook").AssertCreated()

	browser.loginOptions()
	latest := browser.loginOptions()
	browser.client.PostJSON("/login/passkey", map[string]any{"credential": browser.get(latest)}).
		AssertOK().
		AssertAuthenticatedAs(&user)
}

func TestALoginCeremonyWorksOnce(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	browser := newBrowser(t, client)
	browser.register(&user, "MacBook").AssertCreated()

	options := browser.loginOptions()
	browser.client.PostJSON("/login/passkey", map[string]any{"credential": browser.get(options)}).AssertOK()

	browser.credential.Counter++
	browser.client.PostJSON("/login/passkey", map[string]any{"credential": browser.get(options)}).
		AssertUnprocessable().
		AssertError(passkeys.ErrNoCeremony)
}

func TestALoginCeremonyWorksOnceEvenWhenTheCookieIsSentAgain(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	browser := newBrowser(t, client)
	browser.register(&user, "MacBook").AssertCreated()

	response := browser.client.Post("/login/passkey/options", nil).AssertOK()
	cookie := response.Cookie(sessionCookie)
	options, err := virtualwebauthn.ParseAssertionOptions(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	credential := browser.get(options)

	browser.client.PostJSON("/login/passkey", map[string]any{"credential": credential}).AssertOK()
	replay := client.NewBrowser().WithHeader("Accept", "application/json").WithCookie(cookie.Name, cookie.Value)
	replay.PostJSON("/login/passkey", map[string]any{"credential": credential}).
		AssertUnprocessable().
		AssertError(passkeys.ErrNoCeremony).
		AssertGuest()
}

func TestASignatureCounterLowerThanOneAlreadySeenIsRejected(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	browser := newBrowser(t, client)
	browser.register(&user, "Security key").AssertCreated()

	browser.credential.Counter = 5
	browser.logIn().AssertOK()

	copied := *browser
	copied.client = client.NewBrowser().WithHeader("Accept", "application/json")
	copied.credential.Counter = 3
	copied.logIn().AssertUnprocessable().AssertErrorWhere(rejected).AssertGuest()

	copied.credential.Counter = 0
	copied.logIn().AssertUnprocessable().AssertErrorWhere(rejected)
}

func TestAPasskeyOfAUserWhoMayNotLogInIsRejected(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	browser := newBrowser(t, client)
	browser.register(&user, "MacBook").AssertCreated()
	if err := model.Update(client.Context(), &user, db.Values{"suspended": true}); err != nil {
		t.Fatal(err)
	}

	browser.logIn().AssertUnprocessable().AssertErrorWhere(rejected).AssertGuest()
}

func TestADeletedPasskeyCannotLogIn(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	browser := newBrowser(t, client)
	browser.register(&user, "MacBook").AssertCreated()
	list, _ := passkeys.List(client.Context(), &user)

	client.ActingAs(&user).Delete(fmt.Sprintf("/user/passkeys/%d", list[0].ID)).AssertNoContent()

	browser.logIn().AssertUnprocessable().AssertErrorWhere(rejected).AssertGuest()
}

func TestALoginWithoutACredentialFailsValidation(t *testing.T) {
	client := newApp(t)

	client.WithHeader("Accept", "application/json").PostJSON("/login/passkey", map[string]any{}).AssertInvalid("credential")
	client.WithHeader("Accept", "application/json").PostJSON("/login/passkey", map[string]any{"credential": map[string]any{"id": "x"}}).AssertInvalid("credential")
}

func TestAClientAskingForLoginOptionsTooOftenIsThrottledBeforeAnythingIsStored(t *testing.T) {
	client := newApp(t)
	browser := newBrowser(t, client)

	for range 30 {
		browser.client.Post("/login/passkey/options", nil).AssertOK()
	}
	browser.client.Post("/login/passkey/options", nil).
		AssertTooManyRequests().
		AssertHeaderPresent("Retry-After").
		AssertErrorWhere(func(*rate.TooManyAttemptsError) bool { return true })
}

func TestLoginOptionsAreCountedPerIPv6Network(t *testing.T) {
	client := newApp(t)

	for i := range 30 {
		client.NewBrowser().WithIP(fmt.Sprintf("2001:db8:1:2::%x", i+1)).Post("/login/passkey/options", nil).AssertOK()
	}
	client.NewBrowser().WithIP("2001:db8:1:2:ffff::1").Post("/login/passkey/options", nil).AssertTooManyRequests()
	client.NewBrowser().WithIP("2001:db8:1:3::1").Post("/login/passkey/options", nil).AssertOK()
}

func TestPasskeyLoginsAreThrottled(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	browser := newBrowser(t, client)
	browser.register(&user, "MacBook").AssertCreated()
	credential := browser.get(browser.loginOptions())

	// Without the session that asked for options, each answer fails after
	// it's counted.
	stranger := client.NewBrowser().WithHeader("Accept", "application/json")
	for range 10 {
		stranger.PostJSON("/login/passkey", map[string]any{"credential": credential}).AssertUnprocessable()
	}

	stranger.PostJSON("/login/passkey", map[string]any{"credential": credential}).AssertStatus(http.StatusTooManyRequests)
}

func TestASuccessfulPasskeyLoginStartsTheCountOver(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	browser := newBrowser(t, client)
	browser.register(&user, "MacBook").AssertCreated()
	failed := func() {
		client.NewBrowser().WithHeader("Accept", "application/json").
			PostJSON("/login/passkey", map[string]any{"credential": browser.get(browser.loginOptions())}).
			AssertUnprocessable()
	}

	for range 9 {
		failed()
	}
	browser.logIn().AssertOK()

	for range 10 {
		failed()
	}
}

func TestALoginCeremonyAnsweredTwiceAtOnceLogsInOnce(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	browser := newBrowser(t, client)
	browser.register(&user, "MacBook").AssertCreated()

	response := browser.client.Post("/login/passkey/options", nil).AssertOK()
	cookie := response.Cookie(sessionCookie)
	options, err := virtualwebauthn.ParseAssertionOptions(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	credential := browser.get(options)

	statuses := make(chan int, 10)
	var wg sync.WaitGroup
	for range 10 {
		replay := client.NewBrowser().WithHeader("Accept", "application/json").WithCookie(cookie.Name, cookie.Value)
		wg.Go(func() {
			statuses <- replay.PostJSON("/login/passkey", map[string]any{"credential": credential}).Status
		})
	}
	wg.Wait()
	close(statuses)

	passed := 0
	for status := range statuses {
		if status == http.StatusOK {
			passed++
		}
	}
	if passed != 1 {
		t.Fatalf("%d of 10 answers to one ceremony logged in, want 1", passed)
	}
}
