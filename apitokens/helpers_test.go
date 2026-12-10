package apitokens_test

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/sanlilab/laravel-go-auth/apitokens"
)

type User struct {
	ID            int64     `json:"id"`
	Email         string    `json:"email"`
	Password      string    `json:"-"`
	RememberToken *string   `json:"-"`
	Suspended     bool      `json:"suspended" db:",default"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (u User) AuthIdentifier() string    { return strconv.FormatInt(u.ID, 10) }
func (u User) AuthPassword() string      { return u.Password }
func (u User) AuthRememberToken() string { return "" }
func (User) TokenableType() string       { return "user" }

// Admin is a second user type, whose tokens share the table with User's.
type Admin struct {
	ID            int64     `json:"id"`
	Email         string    `json:"email"`
	Password      string    `json:"-"`
	RememberToken *string   `json:"-"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (a Admin) AuthIdentifier() string    { return strconv.FormatInt(a.ID, 10) }
func (a Admin) AuthPassword() string      { return a.Password }
func (a Admin) AuthRememberToken() string { return "" }
func (Admin) TokenableType() string       { return "admin" }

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
	{Name: "2026_01_01_000001_create_admins_table", Run: func(ctx context.Context) error {
		return schema.Create(ctx, "admins", func(table *db.Blueprint) {
			table.ID()
			table.String("email").Unique()
			table.String("password")
			table.String("remember_token").Nullable()
			table.Timestamps()
		})
	}},
}

func options(packages ...laravel.Package) laravel.Options {
	if len(packages) == 0 {
		packages = []laravel.Package{apitokens.New()}
	}

	return laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver},
		Packages:   packages,
		Migrations: testMigrations,
		Routes: laravel.Routes{
			API: apiRoutes,
			Web: func(route *routing.Router, _ *config.Config) {
				route.Middleware(auth.Authenticate{}, apitokens.All("servers:read")).Get("/session-servers", text("servers"))
			},
		},
	}
}

func apiRoutes(route *routing.Router, _ *config.Config) {
	route.Middleware(apitokens.Authenticate[Admin](auth.ModelUsers[Admin]{})).Get("/admin/me", func(r *web.Request) *web.Response {
		return web.Text(r.User[Admin]().Email)
	})

	route.Middleware(apitokens.Authenticate[User](activeUsers{})).Group(func(route *routing.Router) {
		route.Get("/me", me)
		route.Middleware(apitokens.All("servers:read")).Get("/servers", text("servers"))
		route.Middleware(apitokens.All("servers:read", "servers:deploy")).Post("/deploys", text("deploying"))
		route.Middleware(apitokens.Any("servers:delete", "servers:admin")).Delete("/servers", text("deleted"))
	})
}

func me(r *web.Request) *web.Response {
	body := map[string]any{"email": r.User[User]().Email, "token": nil}
	if token, ok := apitokens.Current(r); ok {
		body["token"] = token.Name
	}

	return web.JSON(body)
}

func text(body string) web.Handler {
	return func(*web.Request) *web.Response { return web.Text(body) }
}

func newApp(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{"DATABASE_URL": databaseURL()}),
		laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, options(), with...)
}

func createUser(t testing.TB, client *laraveltest.Client, email string) User {
	t.Helper()

	user := User{Email: email, Password: "password"}
	if err := model.Create(client.Context(), &user); err != nil {
		t.Fatal(err)
	}

	return user
}

func createToken[U apitokens.Tokenable](t testing.TB, client *laraveltest.Client, user *U, name string, abilities []string, options ...apitokens.Option) *apitokens.NewToken {
	t.Helper()

	token, err := apitokens.Create(client.Context(), user, name, abilities, options...)
	if err != nil {
		t.Fatal(err)
	}

	return token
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
