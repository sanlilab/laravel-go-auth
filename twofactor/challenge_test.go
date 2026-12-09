package twofactor_test

import (
	"net/http"
	"net/url"
	"sync"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/rate"

	"github.com/sanlilab/laravel-go-auth/twofactor"
)

func TestUsersWithoutTwoFactorLogInWithTheirPassword(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")

	logIn(client, "taylor@laravel.com").AssertRedirect("/").AssertAuthenticatedAs(&user)
}

func TestACorrectPasswordLeadsToTheChallengeInsteadOfLoggingIn(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	userWithTwoFactor(t, client, "taylor@laravel.com")

	logIn(client, "taylor@laravel.com").AssertRedirect("/two-factor-challenge").AssertGuest()
}

func TestTheCurrentCodeCompletesTheLogin(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	user, setup := userWithTwoFactor(t, client, "taylor@laravel.com")
	client.Travel(30 * time.Second)

	logIn(client, "taylor@laravel.com")
	client.Post("/two-factor-challenge", url.Values{"code": {codeAt(t, setup, client.Now())}}).
		AssertRedirect("/").
		AssertAuthenticatedAs(&user)

	client.Get("/dashboard").AssertOK()
}

func TestAJSONClientGetsNoContent(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	user, setup := userWithTwoFactor(t, client, "taylor@laravel.com")
	client.Travel(30 * time.Second)

	logIn(client, "taylor@laravel.com")
	answer(client, "code", codeAt(t, setup, client.Now())).AssertNoContent().AssertAuthenticatedAs(&user)
}

func TestTheChallengeRemembersTheUserWhenTheLoginAsked(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	_, setup := userWithTwoFactor(t, client, "taylor@laravel.com")
	client.Travel(30 * time.Second)

	client.Post("/login", url.Values{"email": {"taylor@laravel.com"}, "password": {"password"}, "remember": {"1"}}).
		AssertCookieMissing("remember_web")
	answer(client, "code", codeAt(t, setup, client.Now())).AssertCookiePresent("remember_web")
}

func TestSpacesInACodeAreIgnored(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	user, setup := userWithTwoFactor(t, client, "taylor@laravel.com")
	client.Travel(30 * time.Second)
	code := codeAt(t, setup, client.Now())

	logIn(client, "taylor@laravel.com")
	answer(client, "code", code[:3]+" "+code[3:]).AssertNoContent().AssertAuthenticatedAs(&user)
}

func TestCodesStillWorkAfterTheAccountNameGainsAColon(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	user, setup := userWithTwoFactor(t, client, "taylor@laravel.com")
	if err := model.Update(client.Context(), &user, db.Values{"email": "taylor:admin@laravel.com"}); err != nil {
		t.Fatal(err)
	}
	client.Travel(30 * time.Second)

	logIn(client, "taylor:admin@laravel.com")
	answer(client, "code", codeAt(t, setup, client.Now())).AssertNoContent().AssertAuthenticatedAs(&user)
}

func TestASessionPlantedBeforeThePasswordCannotAnswerTheChallenge(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	_, setup := userWithTwoFactor(t, client, "taylor@laravel.com")
	client.Travel(30 * time.Second)

	planted := logIn(client, "nobody@laravel.com").Cookie(sessionCookie)
	if planted == nil {
		t.Fatal("the failed login set no session cookie")
	}
	victim := client.NewBrowser().WithCookie(sessionCookie, planted.Value)
	logIn(victim, "taylor@laravel.com").AssertRedirect("/two-factor-challenge")

	attacker := client.NewBrowser().WithCookie(sessionCookie, planted.Value)
	answer(attacker, "code", codeAt(t, setup, client.Now())).
		AssertUnauthorized().
		AssertError(twofactor.ErrNoPendingLogin).
		AssertGuest()
}

func TestAWrongCodeIsRejected(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	userWithTwoFactor(t, client, "taylor@laravel.com")

	logIn(client, "taylor@laravel.com")
	client.From("/two-factor-challenge").Post("/two-factor-challenge", url.Values{"code": {"000000"}}).
		AssertRedirectBackWithErrors("code").
		AssertGuest()
}

func TestACodeIsAcceptedOnlyOnce(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	_, setup := userWithTwoFactor(t, client, "taylor@laravel.com")

	// Confirming used the current code.
	logIn(client, "taylor@laravel.com")
	answer(client, "code", codeAt(t, setup, client.Now())).
		AssertInvalidMessage("code", "The provided two-factor authentication code was invalid.")
}

func TestACodeFromBeforeOneAlreadyUsedIsRejected(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	user, setup := userWithTwoFactor(t, client, "taylor@laravel.com")
	client.Travel(30 * time.Second)
	now := client.Now()

	logIn(client, "taylor@laravel.com")
	answer(client, "code", codeAt(t, setup, now.Add(30*time.Second))).AssertNoContent().AssertAuthenticatedAs(&user)

	second := client.NewBrowser()
	logIn(second, "taylor@laravel.com")
	answer(second, "code", codeAt(t, setup, now)).AssertInvalid("code").AssertGuest()
}

func TestACodeFromLongAgoIsRejected(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	_, setup := userWithTwoFactor(t, client, "taylor@laravel.com")

	logIn(client, "taylor@laravel.com")
	answer(client, "code", codeAt(t, setup, client.Now().Add(-5*time.Minute))).AssertInvalid("code")
}

func TestARecoveryCodeCompletesTheLogin(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	user, setup := userWithTwoFactor(t, client, "taylor@laravel.com")

	logIn(client, "taylor@laravel.com")
	client.Post("/two-factor-challenge", url.Values{"recovery_code": {" " + setup.RecoveryCodes()[0].Reveal() + "\n"}}).
		AssertRedirect("/").
		AssertAuthenticatedAs(&user)

	remaining, err := twofactor.RemainingRecoveryCodes(client.Context(), &user)
	if err != nil || remaining != 7 {
		t.Fatalf("%d recovery codes remain with error %v, want 7", remaining, err)
	}
}

func TestAUsedRecoveryCodeIsRejected(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	_, setup := userWithTwoFactor(t, client, "taylor@laravel.com")
	code := setup.RecoveryCodes()[0].Reveal()

	logIn(client, "taylor@laravel.com")
	answer(client, "recovery_code", code).AssertNoContent()

	second := client.NewBrowser()
	logIn(second, "taylor@laravel.com")
	answer(second, "recovery_code", code).
		AssertInvalidMessage("recovery_code", "The provided two-factor recovery code was invalid.").
		AssertGuest()
}

func TestAnotherUsersRecoveryCodeIsRejected(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	userWithTwoFactor(t, client, "taylor@laravel.com")
	_, abigail := userWithTwoFactor(t, client, "abigail@laravel.com")

	logIn(client, "taylor@laravel.com")
	answer(client, "recovery_code", abigail.RecoveryCodes()[0].Reveal()).AssertInvalid("recovery_code")
}

func TestRepeatedWrongCodesAreThrottled(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	_, setup := userWithTwoFactor(t, client, "taylor@laravel.com")
	client.Travel(30 * time.Second)

	logIn(client, "taylor@laravel.com")
	for range 5 {
		answer(client, "code", "000000").AssertUnprocessable()
	}

	answer(client, "code", codeAt(t, setup, client.Now())).
		AssertTooManyRequests().
		AssertErrorWhere(func(*rate.TooManyAttemptsError) bool { return true })
}

func TestConcurrentWrongAnswersCannotOutrunTheThrottle(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	userWithTwoFactor(t, client, "taylor@laravel.com")

	logIn(client, "taylor@laravel.com")
	statuses := make(chan int, 10)
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			statuses <- answer(client, "recovery_code", "wrong-guess").Status
		})
	}
	wg.Wait()
	close(statuses)

	throttled := 0
	for status := range statuses {
		if status == http.StatusTooManyRequests {
			throttled++
		}
	}
	if throttled != 5 {
		t.Fatalf("%d of 10 answers were throttled, want 5", throttled)
	}
}

func TestAnAnswerWithoutACodeFailsValidationWithoutUsingAnAttempt(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	user, setup := userWithTwoFactor(t, client, "taylor@laravel.com")
	client.Travel(30 * time.Second)

	logIn(client, "taylor@laravel.com")
	for range 6 {
		answer(client, "code", "  ").AssertInvalid("code", "recovery_code")
	}

	answer(client, "code", codeAt(t, setup, client.Now())).AssertNoContent().AssertAuthenticatedAs(&user)
}

func TestAnAnswerWithBothKindsOfCodeFailsValidation(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	_, setup := userWithTwoFactor(t, client, "taylor@laravel.com")
	client.Travel(30 * time.Second)

	logIn(client, "taylor@laravel.com")
	client.WithHeader("Accept", "application/json").Post("/two-factor-challenge", url.Values{
		"code":          {codeAt(t, setup, client.Now())},
		"recovery_code": {setup.RecoveryCodes()[0].Reveal()},
	}).AssertInvalid("code").AssertGuest()
}

func TestTheChallengeNeedsAPendingLogin(t *testing.T) {
	client := newApp(t)

	answer(client, "code", "123456").AssertUnauthorized().AssertError(twofactor.ErrNoPendingLogin)
}

func TestASuspendedUserCannotFinishTheChallenge(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	user, setup := userWithTwoFactor(t, client, "taylor@laravel.com")
	client.Travel(30 * time.Second)

	logIn(client, "taylor@laravel.com")
	if err := model.Update(client.Context(), &user, db.Values{"suspended": true}); err != nil {
		t.Fatal(err)
	}

	answer(client, "code", codeAt(t, setup, client.Now())).AssertUnauthorized().AssertError(twofactor.ErrNoPendingLogin)
}

func TestTurningTwoFactorOffDuringTheChallengeEndsIt(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	user, setup := userWithTwoFactor(t, client, "taylor@laravel.com")
	client.Travel(30 * time.Second)

	logIn(client, "taylor@laravel.com")
	if err := twofactor.Disable(client.Context(), &user); err != nil {
		t.Fatal(err)
	}

	answer(client, "code", codeAt(t, setup, client.Now())).AssertConflict().AssertError(twofactor.ErrNotEnabled)
}

func TestARecoveryCodeSentTwiceAtOnceLogsInOnce(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	_, setup := userWithTwoFactor(t, client, "taylor@laravel.com")
	code := setup.RecoveryCodes()[0].Reveal()

	browsers := make([]*laraveltest.Client, 10)
	for i := range browsers {
		browsers[i] = client.NewBrowser()
		logIn(browsers[i], "taylor@laravel.com").AssertRedirect("/two-factor-challenge")
	}
	statuses := make(chan int, len(browsers))
	var wg sync.WaitGroup
	for _, browser := range browsers {
		wg.Go(func() { statuses <- answer(browser, "recovery_code", code).Status })
	}
	wg.Wait()
	close(statuses)

	passed := 0
	for status := range statuses {
		if status == http.StatusNoContent {
			passed++
		}
	}
	if passed != 1 {
		t.Fatalf("%d of %d answers with one recovery code logged in, want 1", passed, len(browsers))
	}
}
