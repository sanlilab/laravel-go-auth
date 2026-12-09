package apitokens_test

import (
	"testing"

	"github.com/sanlilab/laravel-go-auth/apitokens"
)

func missing(ability string) func(*apitokens.MissingAbilityError) bool {
	return func(err *apitokens.MissingAbilityError) bool { return err.Ability == ability }
}

func TestATokenWithTheAbilityPasses(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	token := createToken(t, client, &user, "ci", []string{"servers:read"})

	client.WithToken(token.PlainText.Reveal()).Get("/api/servers").AssertOK()
}

func TestATokenMissingTheAbilityIsForbidden(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	token := createToken(t, client, &user, "ci", []string{"servers:write"})

	client.WithToken(token.PlainText.Reveal()).Get("/api/servers").
		AssertForbidden().
		AssertErrorWhere(missing("servers:read"))
}

func TestEveryAbilityIsNeededWhenAllAreRequired(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	reader := createToken(t, client, &user, "reader", []string{"servers:read"})
	deployer := createToken(t, client, &user, "deployer", []string{"servers:read", "servers:deploy"})

	client.WithToken(reader.PlainText.Reveal()).Post("/api/deploys", nil).
		AssertForbidden().
		AssertErrorWhere(missing("servers:deploy"))
	client.WithToken(deployer.PlainText.Reveal()).Post("/api/deploys", nil).AssertOK()
}

func TestTheWildcardAbilityAllowsEverything(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	token := createToken(t, client, &user, "admin", []string{"*"})

	client.WithToken(token.PlainText.Reveal()).Get("/api/servers").AssertOK()
}

func TestATokenWithoutAbilitiesStillAuthenticates(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	token := createToken(t, client, &user, "empty", nil)

	client.WithToken(token.PlainText.Reveal()).Get("/api/me").AssertOK()
	client.WithToken(token.PlainText.Reveal()).Get("/api/servers").AssertForbidden()
}

func TestAnyOneOfSeveralAbilitiesIsEnough(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	admin := createToken(t, client, &user, "admin", []string{"servers:admin"})
	reader := createToken(t, client, &user, "reader", []string{"servers:read"})

	client.WithToken(admin.PlainText.Reveal()).Delete("/api/servers").AssertOK()
	client.WithToken(reader.PlainText.Reveal()).Delete("/api/servers").
		AssertForbidden().
		AssertErrorWhere(missing("servers:delete"))
}

func TestAbilityChecksNeedATokenEvenForLoggedInUsers(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")

	client.ActingAs(&user).WithHeader("Accept", "application/json").Get("/session-servers").
		AssertUnauthorized().
		AssertError(apitokens.ErrNoToken)
}

func TestCurrentCopiesTheAbilities(t *testing.T) {
	token := apitokens.AccessToken{Abilities: []string{"servers:read"}}

	if !token.Can("servers:read") || token.Can("servers:delete") || !token.Cant("servers:delete") {
		t.Fatal("Can and Cant disagree with the abilities")
	}
	if _, ok := apitokens.Current(t.Context()); ok {
		t.Fatal("a context without a token has one")
	}
}
