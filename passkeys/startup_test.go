package passkeys_test

import (
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	"github.com/sanlilab/laravel-go-auth/passkeys"
)

func startupError(t *testing.T, env map[string]string, packages ...laravel.Package) error {
	t.Helper()

	vars := testEnv(env)
	options := options(packages...)
	options.Config = laraveltest.Config()
	options.Config.App.URL = vars["APP_URL"]
	options.Config.App.Name = vars["APP_NAME"]
	options.Env = config.NewEnv(vars)
	_, err := laravel.New(options)

	return err
}

func TestSettingsThatCantWorkStopTheApplication(t *testing.T) {
	cases := []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{"PASSKEYS_ATTEMPTS_PER_MINUTE": "0"}, "PASSKEYS_ATTEMPTS_PER_MINUTE"},
		{map[string]string{"PASSKEYS_LOGIN_OPTIONS_PER_MINUTE": "0"}, "PASSKEYS_LOGIN_OPTIONS_PER_MINUTE"},
		{map[string]string{"PASSKEYS_ORIGIN": "not a url"}, `the origin "not a url"`},
		{map[string]string{"APP_URL": "http://127.0.0.1:8000"}, "IP address"},
		{map[string]string{"PASSKEYS_RP_ID": "example.com"}, "PASSKEYS_RP_ID"},
		{map[string]string{"PASSKEYS_ORIGIN": "https://login.example.com", "PASSKEYS_RP_ID": "ample.com"}, "PASSKEYS_RP_ID"},
		{map[string]string{"PASSKEYS_LOGIN_PATH": "login"}, "PASSKEYS_LOGIN_PATH"},
	}
	for _, c := range cases {
		err := startupError(t, c.env)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: got %v, want an error naming %s", c.env, err, c.want)
		}
	}
}

func TestARelyingPartyIDMayBeAParentDomain(t *testing.T) {
	pk := passkeys.New[User](auth.ModelUsers[User]{})
	err := startupError(t, map[string]string{"PASSKEYS_ORIGIN": "https://login.example.com", "PASSKEYS_RP_ID": "example.com"}, pk)
	if err != nil {
		t.Fatal(err)
	}
}

func TestTheDefaultsStart(t *testing.T) {
	pk := passkeys.New[User](auth.ModelUsers[User]{})
	if err := startupError(t, nil, pk); err != nil {
		t.Fatal(err)
	}

	cfg := pk.Config()
	if cfg.Origin != "http://localhost" || cfg.RelyingPartyName != "Laravel" || cfg.AttemptsPerMinute != 10 || cfg.LoginOptionsPerMinute != 30 ||
		!cfg.Routes || cfg.ManagePath != "/user/passkeys" || cfg.LoginPath != "/login/passkey" {
		t.Fatalf("got %+v, want the documented defaults", cfg)
	}
}

func TestNewNeedsUsers(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("New accepted nil users")
		}
	}()

	passkeys.New[User](nil)
}

// nameLimit is the longest index name PostgreSQL keeps whole. MySQL refuses
// names over 64 characters.
const nameLimit = 63

func TestIndexNamesFitPostgresAndMySQL(t *testing.T) {
	client := newApp(t)

	indexes, err := schema.Indexes(client.Context(), "passkeys")
	if err != nil {
		t.Fatal(err)
	}
	for _, index := range indexes {
		if len(index.Name) > nameLimit {
			t.Errorf("index %s has %d characters, more than %d", index.Name, len(index.Name), nameLimit)
		}
	}
}
