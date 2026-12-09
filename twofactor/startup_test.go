package twofactor_test

import (
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	"github.com/sanlilab/laravel-go-auth/twofactor"
)

func startupError(t *testing.T, env map[string]string, packages ...laravel.Package) error {
	t.Helper()

	options := options(packages...)
	options.Config = laraveltest.Config()
	options.Config.App.Name = testEnv(env)["APP_NAME"]
	options.Env = config.NewEnv(testEnv(env))
	_, err := laravel.New(options)

	return err
}

func TestSettingsThatCantWorkStopTheApplication(t *testing.T) {
	cases := []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{"TWO_FACTOR_ISSUER": "Acme: Staging"}, "TWO_FACTOR_ISSUER"},
		{map[string]string{"APP_NAME": "Acme: Staging"}, "TWO_FACTOR_ISSUER"},
		{map[string]string{"TWO_FACTOR_ATTEMPTS_PER_MINUTE": "0"}, "TWO_FACTOR_ATTEMPTS_PER_MINUTE"},
		{map[string]string{"TWO_FACTOR_RECOVERY_CODES": "-1"}, "TWO_FACTOR_RECOVERY_CODES"},
		{map[string]string{"TWO_FACTOR_WINDOW": "11"}, "TWO_FACTOR_WINDOW"},
		{map[string]string{"TWO_FACTOR_PATH": "challenge"}, "TWO_FACTOR_PATH"},
		{map[string]string{"TWO_FACTOR_WINDOW": "wide"}, "TWO_FACTOR_WINDOW"},
	}
	for _, c := range cases {
		err := startupError(t, c.env)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: got %v, want an error naming %s", c.env, err, c.want)
		}
	}
}

func TestTheDefaultsStart(t *testing.T) {
	tf := twofactor.New[User](auth.ModelUsers[User]{})
	if err := startupError(t, nil, tf); err != nil {
		t.Fatal(err)
	}

	cfg := tf.Config()
	if cfg.Issuer != "Laravel" || cfg.RecoveryCodes != 8 || cfg.Window != 1 || cfg.AttemptsPerMinute != 5 || cfg.Redirect != "/" || !cfg.Routes || cfg.Path != "/two-factor-challenge" {
		t.Fatalf("got %+v, want the documented defaults", cfg)
	}
}

func TestCodeMayChangeTheSettings(t *testing.T) {
	tf := twofactor.New[User](auth.ModelUsers[User]{}, func(cfg *twofactor.Config) {
		cfg.Issuer = "Acme"
		cfg.RecoveryCodes = 10
	})
	if err := startupError(t, nil, tf); err != nil {
		t.Fatal(err)
	}

	if cfg := tf.Config(); cfg.Issuer != "Acme" || cfg.RecoveryCodes != 10 {
		t.Fatalf("got %+v, want the settings from code", cfg)
	}
}

func TestNewNeedsUsers(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("New accepted nil users")
		}
	}()

	twofactor.New[User](nil)
}

// nameLimit is the longest index name PostgreSQL keeps whole. MySQL refuses
// names over 64 characters.
const nameLimit = 63

func TestIndexAndForeignKeyNamesFitPostgresAndMySQL(t *testing.T) {
	client := newApp(t)

	for _, table := range []string{"two_factor_credentials", "two_factor_recovery_codes"} {
		indexes, err := schema.Indexes(client.Context(), table)
		if err != nil {
			t.Fatal(err)
		}
		for _, index := range indexes {
			if len(index.Name) > nameLimit {
				t.Errorf("index %s has %d characters, more than %d", index.Name, len(index.Name), nameLimit)
			}
		}
		keys, err := schema.ForeignKeys(client.Context(), table)
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range keys {
			if len(key.Name) > nameLimit {
				t.Errorf("foreign key %s has %d characters, more than %d", key.Name, len(key.Name), nameLimit)
			}
		}
	}
}
