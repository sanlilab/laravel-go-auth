package twofactor_test

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/rate"
	"go.laravel.com/web"

	"github.com/sanlilab/laravel-go-auth/twofactor"
)

func TestEnablingReturnsAQRCodeAndRecoveryCodes(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")

	setup, err := twofactor.Enable(client.Context(), &user)
	if err != nil {
		t.Fatal(err)
	}

	if err := xml.Unmarshal([]byte(setup.QRCodeSVG()), new(struct{})); err != nil || !strings.HasPrefix(setup.QRCodeSVG(), "<svg") {
		t.Errorf("the QR code isn't an SVG document: %v", err)
	}
	if got := len(setup.RecoveryCodes()); got != 8 {
		t.Errorf("got %d recovery codes, want 8", got)
	}
	if got := len(setup.SetupKey().Reveal()); got != 32 {
		t.Errorf("the setup key has %d characters, want 32", got)
	}
	for _, code := range setup.RecoveryCodes() {
		if first, second, ok := strings.Cut(code.Reveal(), "-"); !ok || len(first) != 10 || len(second) != 10 {
			t.Errorf("a recovery code reads %d characters, not two groups of 10", len(code.Reveal()))
		}
	}
}

func TestTwoFactorIsOffUntilTheFirstCodeIsConfirmed(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	user := createUser(t, client, "taylor@laravel.com")
	setup, err := twofactor.Enable(client.Context(), &user)
	if err != nil {
		t.Fatal(err)
	}

	assertEnabled(t, client, &user, false)
	if err := twofactor.Confirm(client.Context(), &user, codeAt(t, setup, client.Now())); err != nil {
		t.Fatal(err)
	}
	assertEnabled(t, client, &user, true)
}

func TestAWrongConfirmationCodeFailsValidation(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	if _, err := twofactor.Enable(client.Context(), &user); err != nil {
		t.Fatal(err)
	}

	err := twofactor.Confirm(client.Context(), &user, "000000")
	invalid, ok := errors.AsType[*web.InputError](err)
	if !ok || len(invalid.Fields.Messages("code")) == 0 {
		t.Fatalf("got %v, want a validation error on code", err)
	}
	assertEnabled(t, client, &user, false)
}

func TestConcurrentWrongConfirmationCodesCannotOutrunTheThrottle(t *testing.T) {
	client := newApp(t, laraveltest.Env(testEnv(map[string]string{"CACHE_STORE": "database"})))
	user := createUser(t, client, "taylor@laravel.com")
	if _, err := twofactor.Enable(client.Context(), &user); err != nil {
		t.Fatal(err)
	}

	errs := make(chan error, 10)
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() { errs <- twofactor.Confirm(client.Context(), &user, "000000") })
	}
	wg.Wait()
	close(errs)

	throttled := 0
	for err := range errs {
		if _, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			throttled++
		}
	}
	if throttled != 5 {
		t.Fatalf("%d of 10 confirmations were throttled, want 5", throttled)
	}
}

func TestAnAccountNameWithAColonCannotEnableTwoFactor(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor:admin@laravel.com")

	if _, err := twofactor.Enable(client.Context(), &user); !errors.Is(err, twofactor.ErrInvalidAccountName) || web.StatusOf(err) != 422 {
		t.Fatalf("got %v, want ErrInvalidAccountName", err)
	}
	assertEnabled(t, client, &user, false)
	client.AssertDatabaseEmpty("two_factor_credentials")
}

func TestConfirmingWithoutEnablingFirstFails(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")

	if err := twofactor.Confirm(client.Context(), &user, "123456"); !errors.Is(err, twofactor.ErrNotEnabled) {
		t.Fatalf("got %v, want ErrNotEnabled", err)
	}
}

func TestEnablingAgainAfterConfirmingFails(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	user, _ := userWithTwoFactor(t, client, "taylor@laravel.com")

	if _, err := twofactor.Enable(client.Context(), &user); !errors.Is(err, twofactor.ErrAlreadyEnabled) || web.StatusOf(err) != 409 {
		t.Fatalf("got %v, want ErrAlreadyEnabled", err)
	}
	if err := twofactor.Confirm(client.Context(), &user, "123456"); !errors.Is(err, twofactor.ErrAlreadyEnabled) {
		t.Fatalf("confirming again: got %v, want ErrAlreadyEnabled", err)
	}
}

func TestEnablingAgainBeforeConfirmingStartsOver(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	user := createUser(t, client, "taylor@laravel.com")
	first, err := twofactor.Enable(client.Context(), &user)
	if err != nil {
		t.Fatal(err)
	}
	second, err := twofactor.Enable(client.Context(), &user)
	if err != nil {
		t.Fatal(err)
	}

	client.AssertDatabaseCount("two_factor_credentials", 1)
	client.AssertDatabaseCount("two_factor_recovery_codes", 8)
	if err := twofactor.Confirm(client.Context(), &user, codeAt(t, first, client.Now())); err == nil && first.SetupKey().Reveal() != second.SetupKey().Reveal() {
		t.Fatal("the replaced secret's code confirmed")
	}
	if err := twofactor.Confirm(client.Context(), &user, codeAt(t, second, client.Now())); err != nil {
		t.Fatal(err)
	}
	assertEnabled(t, client, &user, true)
}

func TestTheSecretIsStoredEncrypted(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	setup, err := twofactor.Enable(client.Context(), &user)
	if err != nil {
		t.Fatal(err)
	}

	client.AssertDatabaseCount("two_factor_credentials", 1)
	client.AssertDatabaseMissing("two_factor_credentials", db.Values{"secret": setup.SetupKey().Reveal()})
}

func TestOnlyHashesOfRecoveryCodesAreStored(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	setup, err := twofactor.Enable(client.Context(), &user)
	if err != nil {
		t.Fatal(err)
	}

	for _, code := range setup.RecoveryCodes() {
		client.AssertDatabaseMissing("two_factor_recovery_codes", db.Values{"code": code.Reveal()})
	}
	client.AssertDatabaseCount("two_factor_recovery_codes", 8)
}

func TestSecretsNeverPrint(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	setup, err := twofactor.Enable(client.Context(), &user)
	if err != nil {
		t.Fatal(err)
	}
	key := setup.SetupKey()
	code := setup.RecoveryCodes()[0]

	var logged strings.Builder
	slog.New(slog.NewTextHandler(&logged, nil)).Info("setup", "key", key, "code", code, "setup", setup)
	printed := []string{
		fmt.Sprintf("%v %+v %#v %s %q", setup, setup, setup, key, code),
		fmt.Sprint(setup.RecoveryCodes(), twofactor.CodeAnswer("123456"), twofactor.RecoveryCodeAnswer(code.Reveal())),
		logged.String(),
	}
	for _, out := range printed {
		for _, secret := range []string{key.Reveal(), code.Reveal(), "123456"} {
			if strings.Contains(out, secret) {
				t.Errorf("a secret leaked into %q", out)
			}
		}
	}
	if _, err := json.Marshal(map[string]any{"key": key}); err == nil {
		t.Error("a SetupKey marshaled to JSON")
	}
	if _, err := json.Marshal(setup.RecoveryCodes()); err == nil {
		t.Error("recovery codes marshaled to JSON")
	}
}

func TestDisablingRemovesTheSecretAndRecoveryCodes(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	user, _ := userWithTwoFactor(t, client, "taylor@laravel.com")

	if err := twofactor.Disable(client.Context(), &user); err != nil {
		t.Fatal(err)
	}
	if err := twofactor.Disable(client.Context(), &user); err != nil {
		t.Fatalf("disabling twice: %v", err)
	}

	assertEnabled(t, client, &user, false)
	client.AssertDatabaseEmpty("two_factor_credentials")
	client.AssertDatabaseEmpty("two_factor_recovery_codes")
	logIn(client, "taylor@laravel.com").AssertRedirect("/").AssertAuthenticatedAs(&user)
}

func TestRegeneratingRecoveryCodesReplacesTheOldOnes(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	user, setup := userWithTwoFactor(t, client, "taylor@laravel.com")

	codes, err := twofactor.RegenerateRecoveryCodes(client.Context(), &user)
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != 8 {
		t.Fatalf("got %d codes, want 8", len(codes))
	}
	for _, code := range codes {
		for _, old := range setup.RecoveryCodes() {
			if code.Reveal() == old.Reveal() {
				t.Fatal("a regenerated code repeats an old one")
			}
		}
	}
	if remaining, _ := twofactor.RemainingRecoveryCodes(client.Context(), &user); remaining != 8 {
		t.Fatalf("%d codes remain, want 8", remaining)
	}

	logIn(client, "taylor@laravel.com")
	answer(client, "recovery_code", setup.RecoveryCodes()[0].Reveal()).AssertInvalid("recovery_code")
	answer(client, "recovery_code", codes[0].Reveal()).AssertNoContent()
}

func TestRegeneratingWithoutASecretFails(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")

	if _, err := twofactor.RegenerateRecoveryCodes(client.Context(), &user); !errors.Is(err, twofactor.ErrNotEnabled) {
		t.Fatalf("got %v, want ErrNotEnabled", err)
	}
	if remaining, err := twofactor.RemainingRecoveryCodes(client.Context(), &user); remaining != 0 || err != nil {
		t.Fatalf("%d codes remain with error %v, want 0", remaining, err)
	}
}

func TestTheNumberOfRecoveryCodesIsConfigurable(t *testing.T) {
	client := newApp(t, laraveltest.Env(testEnv(map[string]string{"TWO_FACTOR_RECOVERY_CODES": "4"})))
	user := createUser(t, client, "taylor@laravel.com")

	setup, err := twofactor.Enable(client.Context(), &user)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(setup.RecoveryCodes()); got != 4 {
		t.Fatalf("got %d recovery codes, want 4", got)
	}
}

func assertEnabled(t *testing.T, client *laraveltest.Client, user *User, want bool) {
	t.Helper()

	enabled, err := twofactor.IsEnabled(client.Context(), user)
	if err != nil {
		t.Fatal(err)
	}
	if enabled != want {
		t.Fatalf("IsEnabled is %v, want %v", enabled, want)
	}
}
