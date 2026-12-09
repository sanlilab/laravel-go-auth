// Package migrations holds the twofactor package's migrations. The package
// registers them, so an application doesn't list them itself.
package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// All lists the migrations in the order they run.
var All = []db.Migration{
	{Name: "2026_12_01_000100_create_two_factor_credentials_table", Run: createTwoFactorCredentialsTable},
	{Name: "2026_12_01_000200_create_two_factor_recovery_codes_table", Run: createTwoFactorRecoveryCodesTable},
}

func createTwoFactorCredentialsTable(ctx context.Context) error {
	return schema.Create(ctx, "two_factor_credentials", func(table *db.Blueprint) {
		table.ID()
		table.String("authenticatable_type")
		table.String("authenticatable_id")
		table.Text("secret")
		table.Timestamp("confirmed_at").Nullable()
		table.BigInteger("last_used_step").Nullable()
		table.Timestamps()

		// The conventional name has 69 characters, past MySQL's limit of 64.
		table.Unique("authenticatable_type", "authenticatable_id").Name("two_factor_credentials_authenticatable_unique")
	})
}

func createTwoFactorRecoveryCodesTable(ctx context.Context) error {
	return schema.Create(ctx, "two_factor_recovery_codes", func(table *db.Blueprint) {
		table.ID()
		table.ForeignID("two_factor_credential_id").Constrained().CascadeOnDelete()
		table.String("code").Length(64)
		table.Timestamp("used_at").Nullable()
		table.Timestamps()
	})
}
