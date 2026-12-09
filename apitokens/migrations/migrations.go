// Package migrations holds the apitokens package's migrations. The package
// registers them, so an application doesn't list them itself.
package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// All lists the migrations in the order they run.
var All = []db.Migration{
	{Name: "2026_12_01_000000_create_personal_access_tokens_table", Run: createPersonalAccessTokensTable},
}

func createPersonalAccessTokensTable(ctx context.Context) error {
	return schema.Create(ctx, "personal_access_tokens", func(table *db.Blueprint) {
		table.ID()
		table.String("tokenable_type")
		table.String("tokenable_id")
		table.String("name")
		table.String("token").Length(64).Unique()
		table.JSON("abilities")
		table.Timestamp("last_used_at").Nullable()
		table.Timestamp("expires_at").Nullable().Index()
		table.Timestamps()

		table.Index("tokenable_type", "tokenable_id")
	})
}
