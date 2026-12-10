package apitokens_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/sanlilab/laravel-go-auth/apitokens"
)

func TestATokenAuthenticatesItsOwner(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	token := createToken(t, client, &user, "laptop", []string{"*"})

	client.WithToken(token.PlainText.Reveal()).Get("/api/me").
		AssertOK().
		AssertExactJSON(map[string]any{"email": "taylor@laravel.com", "token": "laptop"})
}

func TestUsingATokenRecordsWhenItWasLastUsed(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	token := createToken(t, client, &user, "laptop", []string{"*"})

	client.WithToken(token.PlainText.Reveal()).Get("/api/me").AssertOK()

	stored, err := model.Find[apitokens.PersonalAccessToken](client.Context(), token.Token.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.LastUsedAt == nil {
		t.Fatal("last_used_at is empty after a request used the token")
	}
	if !stored.UpdatedAt.Equal(token.Token.UpdatedAt) {
		t.Errorf("updated_at moved from %s to %s, but using a token isn't an edit", token.Token.UpdatedAt, stored.UpdatedAt)
	}
}

func TestOnlyTheHashOfATokenIsStored(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	token := createToken(t, client, &user, "laptop", []string{"*"})
	_, secret, _ := strings.Cut(token.PlainText.Reveal(), "|")
	sum := sha256.Sum256([]byte(secret))

	if len(secret) != 40 {
		t.Errorf("the secret has %d characters, want 40", len(secret))
	}
	client.AssertDatabaseMissing("personal_access_tokens", db.Values{"token": secret})
	client.AssertDatabaseHas("personal_access_tokens", db.Values{"id": token.Token.ID, "token": hex.EncodeToString(sum[:])})
}

func TestThePlainTextNeverPrints(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	token := createToken(t, client, &user, "laptop", []string{"*"})
	secret := token.PlainText.Reveal()

	var logged strings.Builder
	slog.New(slog.NewTextHandler(&logged, nil)).Info("created", "token", token.PlainText, "new", token)
	printed := []string{
		fmt.Sprint(token.PlainText),
		fmt.Sprintf("%v %+v %#v %s %q", token, token, token, token.PlainText, token.PlainText),
		logged.String(),
	}
	for _, out := range printed {
		if strings.Contains(out, secret) {
			t.Errorf("the plain text leaked into %q", out)
		}
	}
	if _, err := json.Marshal(token); err == nil {
		t.Error("a NewToken marshaled to JSON with its plain text")
	}
}

func TestRequestsWithoutATokenAreUnauthenticated(t *testing.T) {
	client := newApp(t)

	client.Get("/api/me").AssertUnauthorized()
}

func TestATokenWithTheWrongSecretIsRejected(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	token := createToken(t, client, &user, "laptop", []string{"*"})
	forged := strconv.FormatInt(token.Token.ID, 10) + "|" + strings.Repeat("x", 40)

	client.WithToken(forged).Get("/api/me").AssertUnauthorized()
}

func TestAMalformedTokenIsRejected(t *testing.T) {
	client := newApp(t)

	for _, token := range []string{"not-a-token", "abc|secret", "1|", "0|secret", "-1|secret"} {
		client.WithToken(token).Get("/api/me").AssertUnauthorized()
	}
}

func TestARevokedTokenIsRejected(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	token := createToken(t, client, &user, "laptop", []string{"*"})

	if err := token.Token.Revoke(client.Context()); err != nil {
		t.Fatal(err)
	}

	client.WithToken(token.PlainText.Reveal()).Get("/api/me").AssertUnauthorized()
}

func TestAUserRevokesOneOfTheirTokensByItsKey(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	laptop := createToken(t, client, &user, "laptop", []string{"*"})
	phone := createToken(t, client, &user, "phone", []string{"*"})

	if err := apitokens.RevokeToken(client.Context(), &user, laptop.Token.ID); err != nil {
		t.Fatal(err)
	}

	client.WithToken(laptop.PlainText.Reveal()).Get("/api/me").AssertUnauthorized()
	client.WithToken(phone.PlainText.Reveal()).Get("/api/me").AssertOK()
}

func TestAUserCannotRevokeSomeoneElsesToken(t *testing.T) {
	client := newApp(t)
	taylor := createUser(t, client, "taylor@laravel.com")
	abigail := createUser(t, client, "abigail@laravel.com")
	token := createToken(t, client, &taylor, "laptop", []string{"*"})

	err := apitokens.RevokeToken(client.Context(), &abigail, token.Token.ID)
	if !errors.Is(err, apitokens.ErrTokenNotFound) || web.StatusOf(err) != 404 {
		t.Fatalf("got %v, want a 404", err)
	}

	client.WithToken(token.PlainText.Reveal()).Get("/api/me").AssertOK()
}

func TestRevokingEveryTokenLogsOutEveryClient(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	laptop := createToken(t, client, &user, "laptop", []string{"*"})
	phone := createToken(t, client, &user, "phone", []string{"*"})

	revoked, err := apitokens.RevokeTokens(client.Context(), &user)
	if err != nil || revoked != 2 {
		t.Fatalf("revoked %d tokens with error %v, want 2", revoked, err)
	}

	client.WithToken(laptop.PlainText.Reveal()).Get("/api/me").AssertUnauthorized()
	client.WithToken(phone.PlainText.Reveal()).Get("/api/me").AssertUnauthorized()
}

func TestATokenWorksUntilItExpires(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	token := createToken(t, client, &user, "laptop", []string{"*"}, apitokens.ExpiresIn(time.Hour))

	client.Travel(59 * time.Minute)
	client.WithToken(token.PlainText.Reveal()).Get("/api/me").AssertOK()

	client.Travel(time.Minute)
	client.WithToken(token.PlainText.Reveal()).Get("/api/me").AssertUnauthorized()
}

func TestATokenExpiresAtAGivenTime(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	token := createToken(t, client, &user, "audit", []string{"*"}, apitokens.ExpiresAt(client.Now().Add(2*time.Hour)))

	if token.Token.IsExpired(client.Context()) {
		t.Fatal("a token expiring in two hours is already expired")
	}

	client.Travel(2 * time.Hour)
	client.WithToken(token.PlainText.Reveal()).Get("/api/me").AssertUnauthorized()
}

func TestTokensExpireAfterTheConfiguredMinutes(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"API_TOKENS_EXPIRATION": "30"}))
	user := createUser(t, client, "taylor@laravel.com")
	token := createToken(t, client, &user, "laptop", []string{"*"})

	client.Travel(31 * time.Minute)
	client.WithToken(token.PlainText.Reveal()).Get("/api/me").AssertUnauthorized()
}

func TestATokenMayOptOutOfTheConfiguredExpiry(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"API_TOKENS_EXPIRATION": "30"}))
	user := createUser(t, client, "taylor@laravel.com")
	token := createToken(t, client, &user, "laptop", []string{"*"}, apitokens.NeverExpires())

	client.Travel(365 * 24 * time.Hour)
	client.WithToken(token.PlainText.Reveal()).Get("/api/me").AssertOK()
}

func TestTheOwnerDecidesWhoMayUseTokens(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	token := createToken(t, client, &user, "laptop", []string{"*"})

	if err := model.Update(client.Context(), &user, db.Values{"suspended": true}); err != nil {
		t.Fatal(err)
	}

	client.WithToken(token.PlainText.Reveal()).Get("/api/me").AssertUnauthorized()
}

func TestTokensCarryTheConfiguredPrefix(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"API_TOKENS_PREFIX": "acme_"}))
	user := createUser(t, client, "taylor@laravel.com")
	token := createToken(t, client, &user, "laptop", []string{"*"})

	if !strings.HasPrefix(token.PlainText.Reveal(), "acme_") {
		t.Fatal("the token doesn't start with the prefix")
	}
	client.WithToken(token.PlainText.Reveal()).Get("/api/me").AssertOK()

	unprefixed := strings.TrimPrefix(token.PlainText.Reveal(), "acme_")
	client.WithToken(unprefixed).Get("/api/me").AssertOK()
}

func TestAUserListsOnlyTheirOwnTokensNewestFirst(t *testing.T) {
	client := newApp(t)
	taylor := createUser(t, client, "taylor@laravel.com")
	abigail := createUser(t, client, "abigail@laravel.com")
	createToken(t, client, &taylor, "laptop", []string{"*"})
	createToken(t, client, &taylor, "phone", []string{"*"})
	createToken(t, client, &abigail, "tablet", []string{"*"})

	tokens, err := apitokens.TokensOf(client.Context(), &taylor)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, token := range tokens {
		names = append(names, token.Name)
	}
	if strings.Join(names, ",") != "phone,laptop" {
		t.Fatalf("listed %v, want [phone laptop]", names)
	}
}

func TestAListedTokenSerializesWithoutItsHash(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	token := createToken(t, client, &user, "laptop", []string{"servers:read"})

	body, err := json.Marshal(token.Token)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), token.Token.Hash) || strings.Contains(string(body), `"token"`) {
		t.Fatalf("the JSON holds the hash: %s", body)
	}
}

func TestATokenAuthenticatesOnlyItsOwnUserType(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	// The same key in both tables, so only the type tells the owners apart.
	admin := Admin{ID: user.ID, Email: "abigail@laravel.com", Password: "password"}
	if err := model.Create(client.Context(), &admin); err != nil {
		t.Fatal(err)
	}
	userToken := createToken(t, client, &user, "laptop", []string{"*"})
	adminToken := createToken(t, client, &admin, "laptop", []string{"*"})

	client.WithToken(userToken.PlainText.Reveal()).Get("/api/admin/me").AssertUnauthorized()
	client.WithToken(adminToken.PlainText.Reveal()).Get("/api/me").AssertUnauthorized()
	client.WithToken(adminToken.PlainText.Reveal()).Get("/api/admin/me").AssertOK().AssertSee("abigail@laravel.com")
}

func TestFindByPlainTextChecksTheSecret(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	token := createToken(t, client, &user, "laptop", []string{"*"})

	found, err := apitokens.FindByPlainText(client.Context(), token.PlainText.Reveal())
	if err != nil || found == nil || found.ID != token.Token.ID {
		t.Fatalf("found %v with error %v, want token %d", found, err, token.Token.ID)
	}

	forged := strconv.FormatInt(token.Token.ID, 10) + "|wrong"
	if found, err := apitokens.FindByPlainText(client.Context(), forged); err != nil || found != nil {
		t.Fatalf("found %v with error %v for a wrong secret", found, err)
	}
}

func TestActingAsHasNoToken(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")

	client.ActingAs(&user).Get("/api/me").AssertOK().AssertJSONPath("token", nil)
	client.ActingAs(&user).Get("/api/servers").AssertUnauthorized().AssertError(apitokens.ErrNoToken)
}
