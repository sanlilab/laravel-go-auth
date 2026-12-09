// Package migrations holds the passkeys package's migrations. The package
// registers them, so an application doesn't list them itself.
package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// All lists the migrations in the order they run.
var All = []db.Migration{
	{Name: "2026_12_01_000300_create_passkeys_table", Run: createPasskeysTable},
}

func createPasskeysTable(ctx context.Context) error {
	return schema.Create(ctx, "passkeys", func(table *db.Blueprint) {
		table.ID()
		table.String("authenticatable_type")
		table.String("authenticatable_id")
		table.String("user_handle").Length(36)
		table.String("credential_id").Length(64).Unique()
		table.String("name")
		table.JSON("credential")
		table.BigInteger("sign_count").Default(0)
		table.Timestamp("last_used_at").Nullable()
		table.Timestamps()

		table.Index("authenticatable_type", "authenticatable_id")
	})
}
