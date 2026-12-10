package passkeys_test

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/descope/virtualwebauthn"
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/webtest"

	"github.com/sanlilab/laravel-go-auth/passkeys"
)

type User struct {
	ID            int64     `json:"id"`
	Name          string    `json:"name"`
	Email         string    `json:"email"`
	Password      string    `json:"-"`
	RememberToken *string   `json:"-"`
	Suspended     bool      `json:"suspended" db:",default"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (u User) AuthIdentifier() string { return strconv.FormatInt(u.ID, 10) }
func (u User) AuthPassword() string   { return u.Password }
func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}
	return *u.RememberToken
}
func (User) PasskeyType() string          { return "user" }
func (u User) PasskeyName() string        { return u.Email }
func (u User) PasskeyDisplayName() string { return u.Name }

// activeUsers keeps suspended users out, as an application's own auth.Users
// would.
type activeUsers struct {
	auth.ModelUsers[User]
}

func (activeUsers) Find(ctx context.Context, id string) (*User, error) {
	user, err := model.Query[User]().WhereEq("suspended", false).Find(ctx, id)

	return auth.Found(&user, err)
}

var testMigrations = []db.Migration{
	{Name: "2026_01_01_000000_create_users_table", Run: func(ctx context.Context) error {
		return schema.Create(ctx, "users", func(table *db.Blueprint) {
			table.ID()
			table.String("name")
			table.String("email").Unique()
			table.String("password")
			table.String("remember_token").Nullable()
			table.Boolean("suspended").Default(false)
			table.Timestamps()
		})
	}},
	{Name: "2026_01_01_000001_create_cache_table", Run: cache.CreateTables},
}

func options(packages ...laravel.Package) laravel.Options {
	if len(packages) == 0 {
		packages = []laravel.Package{passkeys.New[User](activeUsers{})}
	}

	return laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver},
		Packages:   packages,
		Migrations: testMigrations,
		Users:      []laravel.UserProvider{laravel.Users[User](activeUsers{})},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(auth.Session[User]{})
		},
	}
}

func testEnv(vars map[string]string) map[string]string {
	env := map[string]string{
		"DATABASE_URL":   databaseURL(),
		"APP_URL":        "http://localhost",
		"APP_NAME":       "Laravel",
		"SESSION_COOKIE": sessionCookie,
	}
	for name, value := range vars {
		env[name] = value
	}

	return env
}

func newApp(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	return newAppWith(t, options(), with...)
}

func newAppWith(t testing.TB, options laravel.Options, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	with = append([]laraveltest.Option{
		laraveltest.Env(testEnv(nil)),
		laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, options, with...)
}

func createUser(t testing.TB, client *laraveltest.Client, email string) User {
	t.Helper()

	user := User{Name: "Taylor", Email: email, Password: "password"}
	if err := model.Create(client.Context(), &user); err != nil {
		t.Fatal(err)
	}

	return user
}

const sessionCookie = "test_session"

var relyingParty = virtualwebauthn.RelyingParty{ID: "localhost", Name: "Laravel", Origin: "http://localhost"}

// browser is a browser with a software authenticator that holds one passkey.
// It answers the server's options as navigator.credentials.create and
// navigator.credentials.get would, and keeps its own cookies, as a browser
// does, so an answer reaches the session that holds its ceremony.
type browser struct {
	t             testing.TB
	client        *laraveltest.Client
	authenticator virtualwebauthn.Authenticator
	credential    virtualwebauthn.Credential
	registerPath  string
	loginPath     string
}

func newBrowser(t testing.TB, client *laraveltest.Client) *browser {
	return &browser{
		t:             t,
		client:        client.NewBrowser().WithHeader("Accept", "application/json"),
		authenticator: virtualwebauthn.NewAuthenticator(),
		credential:    virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2),
		registerPath:  "/user/passkeys",
		loginPath:     "/login/passkey",
	}
}

// registrationOptions asks for options as user, and returns them parsed.
func (b *browser) registrationOptions(user *User) *virtualwebauthn.AttestationOptions {
	b.t.Helper()

	response := b.client.ActingAs(user).Post(b.registerPath+"/options", nil).AssertOK()
	options, err := virtualwebauthn.ParseAttestationOptions(response.Body)
	if err != nil {
		b.t.Fatal(err)
	}

	return options
}

// create answers registration options as navigator.credentials.create would.
func (b *browser) create(options *virtualwebauthn.AttestationOptions) json.RawMessage {
	b.authenticator.Options.UserHandle = []byte(options.UserID)

	return json.RawMessage(virtualwebauthn.CreateAttestationResponse(relyingParty, b.authenticator, b.credential, *options))
}

// register registers the browser's passkey for user, and returns the answer of
// the route that stores it.
func (b *browser) register(user *User, name string) *webtest.Response {
	b.t.Helper()

	credential := b.create(b.registrationOptions(user))

	return b.client.ActingAs(user).PostJSON(b.registerPath, map[string]any{"name": name, "credential": credential})
}

// loginOptions asks for login options as a guest, and returns them parsed.
func (b *browser) loginOptions() *virtualwebauthn.AssertionOptions {
	b.t.Helper()

	response := b.client.Post(b.loginPath+"/options", nil).AssertOK()
	options, err := virtualwebauthn.ParseAssertionOptions(response.Body)
	if err != nil {
		b.t.Fatal(err)
	}

	return options
}

// get answers login options as navigator.credentials.get would.
func (b *browser) get(options *virtualwebauthn.AssertionOptions) json.RawMessage {
	return json.RawMessage(virtualwebauthn.CreateAssertionResponse(relyingParty, b.authenticator, b.credential, *options))
}

// logIn logs in with the browser's passkey, and returns the answer of the
// login route.
func (b *browser) logIn() *webtest.Response {
	b.t.Helper()

	return b.client.PostJSON(b.loginPath, map[string]any{"credential": b.get(b.loginOptions())})
}

func rawJSON(text string) json.RawMessage {
	return json.RawMessage(text)
}

// databaseURL is in-memory SQLite, unless TEST_DATABASE_URL names a PostgreSQL
// or MySQL database, such as postgres://postgres@127.0.0.1/auth_tests.
// laraveltest.RefreshDatabase gives each test binary a numbered copy of it.
// Its own variable keeps a DATABASE_URL exported for an application from
// pointing these tests at that application's database.
func databaseURL() string {
	if url := os.Getenv("TEST_DATABASE_URL"); url != "" {
		return url
	}

	return "sqlite::memory:"
}
