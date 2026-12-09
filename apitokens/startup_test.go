package apitokens_test

import (
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"

	"github.com/sanlilab/laravel-go-auth/apitokens"
)

func startupError(t *testing.T, env map[string]string, packages ...laravel.Package) error {
	t.Helper()

	options := options(packages...)
	options.Config = laraveltest.Config()
	options.Env = config.NewEnv(env)
	_, err := laravel.New(options)

	return err
}

func TestAnExpiryTooFarAwayStopsTheApplication(t *testing.T) {
	for _, minutes := range []string{"99999999999", "10000000000", "-1"} {
		err := startupError(t, map[string]string{"API_TOKENS_EXPIRATION": minutes})
		if err == nil || !strings.Contains(err.Error(), "API_TOKENS_EXPIRATION") {
			t.Errorf("API_TOKENS_EXPIRATION=%s: got %v, want an error naming the variable", minutes, err)
		}
	}
}

func TestANegativeExpirationInCodeStopsTheApplication(t *testing.T) {
	err := startupError(t, nil, apitokens.New(func(cfg *apitokens.Config) {
		cfg.Expiration = -time.Minute
	}))
	if err == nil || !strings.Contains(err.Error(), "Expiration") {
		t.Fatalf("got %v, want an error naming Config.Expiration", err)
	}
}

func TestCodeMayChangeTheSettings(t *testing.T) {
	tokens := apitokens.New(func(cfg *apitokens.Config) {
		cfg.Prefix = "acme_"
	})
	if err := startupError(t, map[string]string{"API_TOKENS_EXPIRATION": "90"}, tokens); err != nil {
		t.Fatal(err)
	}

	cfg := tokens.Config()
	if cfg.Prefix != "acme_" || cfg.Expiration != 90*time.Minute {
		t.Fatalf("got %+v, want the prefix from code and 90 minutes from the environment", cfg)
	}
}
