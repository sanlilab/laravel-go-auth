package apitokens_test

import (
	"testing"
	"time"

	"go.laravel.com/db"

	"github.com/sanlilab/laravel-go-auth/apitokens"
)

func TestPruningDeletesTokensThatExpiredMoreThanTheGivenHoursAgo(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	longExpired := createToken(t, client, &user, "old laptop", []string{"*"}, apitokens.ExpiresIn(time.Hour))
	client.Travel(26 * time.Hour)
	justExpired := createToken(t, client, &user, "phone", []string{"*"}, apitokens.ExpiresIn(time.Hour))
	lasting := createToken(t, client, &user, "ci", []string{"*"})
	client.Travel(2 * time.Hour)

	client.Command("apitokens:prune-expired --hours=24").
		AssertSuccessful().
		AssertErrorOutputContains("Tokens expired for more than 24 hours pruned successfully.")

	client.AssertDatabaseMissing("personal_access_tokens", db.Values{"id": longExpired.Token.ID})
	client.AssertDatabaseHas("personal_access_tokens", db.Values{"id": justExpired.Token.ID})
	client.AssertDatabaseHas("personal_access_tokens", db.Values{"id": lasting.Token.ID})
}

func TestPruningWaitsADayByDefault(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")
	token := createToken(t, client, &user, "phone", []string{"*"}, apitokens.ExpiresIn(time.Hour))
	client.Travel(24 * time.Hour)

	client.Command("apitokens:prune-expired").AssertSuccessful()

	client.AssertDatabaseHas("personal_access_tokens", db.Values{"id": token.Token.ID})
}

func TestPruningRefusesMoreHoursThanTheClockHolds(t *testing.T) {
	client := newApp(t)

	client.Command("apitokens:prune-expired --hours=99999999999").AssertExitCode(2)
}
