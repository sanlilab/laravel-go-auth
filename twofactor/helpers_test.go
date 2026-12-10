package twofactor_test

import (
	"context"
	"net/url"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/schema"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/sanlilab/laravel-go-auth/twofactor"
)

const sessionCookie = "test_session"

type User struct {
	ID            int64     `json:"id"`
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
func (User) TwoFactorType() string      { return "user" }
func (u User) TwoFactorAccount() string { return u.Email }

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
			table.String("email").Unique()
			table.String("password")
			table.String("remember_token").Nullable()
			table.Boolean("suspended").Default(false)
			table.Timestamps()
		})
	}},
	{Name: "2026_01_01_000001_create_cache_table", Run: cache.CreateTables},
}

type loginForm struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Remember bool   `json:"remember"`
}

// login is the application's login handler, which starts a challenge for a
// user with two-factor authentication.
func login(r *web.Request) *web.Response {
	form, err := r.Bind[loginForm]()
	if err != nil {
		return web.Fail(err)
	}
	user, err := auth.Validate[User](r, form.Email, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		return web.Invalid("email", "These credentials do not match our records.")
	}

	enabled, err := twofactor.IsEnabled(r, user)
	if err != nil {
		return web.Fail(err)
	}
	if enabled {
		if err := twofactor.Challenge(r, user, form.Remember); err != nil {
			return web.Fail(err)
		}

		return web.Redirect("/two-factor-challenge")
	}
	if err := auth.Login(r, user, form.Remember); err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/")
}

func options(packages ...laravel.Package) laravel.Options {
	if len(packages) == 0 {
		packages = []laravel.Package{twofactor.New[User](activeUsers{})}
	}

	return laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver},
		Packages:   packages,
		Migrations: testMigrations,
		Users:      []laravel.UserProvider{laravel.Users[User](activeUsers{})},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(auth.Session[User]{})
		},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Post("/login", login)
				route.Middleware(auth.Authenticate{}).Get("/dashboard", text("dashboard"))
				route.Middleware(auth.Authenticate{}, twofactor.Required[User]{}).Get("/admin", text("admin"))
				route.Middleware(auth.Authenticate{}, twofactor.Required[User]{RedirectTo: "/settings/security"}).Get("/billing", text("billing"))
			},
		},
	}
}

func text(body string) web.Handler {
	return func(*web.Request) *web.Response { return web.Text(body) }
}

func testEnv(vars map[string]string) map[string]string {
	env := map[string]string{
		"DATABASE_URL":   databaseURL(),
		"SESSION_COOKIE": sessionCookie,
		"APP_NAME":       "Laravel",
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

	hashed, err := hash.Make(client.Context(), "password")
	if err != nil {
		t.Fatal(err)
	}
	user := User{Email: email, Password: hashed}
	if err := model.Create(client.Context(), &user); err != nil {
		t.Fatal(err)
	}

	return user
}

// userWithTwoFactor creates a user who has turned two-factor authentication on.
// Confirming uses the current step's code, so the test travels a step before a
// login can use a code.
func userWithTwoFactor(t testing.TB, client *laraveltest.Client, email string) (User, *twofactor.Setup) {
	t.Helper()

	user := createUser(t, client, email)
	setup, err := twofactor.Enable(client.Context(), &user)
	if err != nil {
		t.Fatal(err)
	}
	if err := twofactor.Confirm(client.Context(), &user, codeAt(t, setup, client.Now())); err != nil {
		t.Fatal(err)
	}

	return user, setup
}

func codeAt(t testing.TB, setup *twofactor.Setup, at time.Time) string {
	t.Helper()

	code, err := totp.GenerateCodeCustom(setup.SetupKey().Reveal(), at, totp.ValidateOpts{
		Period:    30,
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	})
	if err != nil {
		t.Fatal(err)
	}

	return code
}

func logIn(client *laraveltest.Client, email string) *webtest.Response {
	return client.Post("/login", url.Values{"email": {email}, "password": {"password"}})
}

func answer(client *laraveltest.Client, field, value string) *webtest.Response {
	return client.WithHeader("Accept", "application/json").
		Post("/two-factor-challenge", url.Values{field: {value}})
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
