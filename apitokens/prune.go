package apitokens

import (
	"context"
	"flag"
	"math"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/model"
)

// PruneExpired is the apitokens:prune-expired command. It deletes the tokens
// that expired more than --hours ago, 24 by default.
type PruneExpired struct {
	hours uint
}

func (*PruneExpired) Name() string { return "apitokens:prune-expired" }

func (*PruneExpired) Description() string {
	return "Delete the API tokens that expired more than the given number of hours ago"
}

func (p *PruneExpired) Flags(flags *flag.FlagSet) {
	flags.UintVar(&p.hours, "hours", 24, "Delete tokens that expired more than this many `hours` ago")
}

func (p *PruneExpired) Run(ctx context.Context, c *console.Console) error {
	if p.hours > math.MaxInt64/uint(time.Hour) {
		return console.Usagef("--hours=%d is more hours than the clock can go back", p.hours)
	}
	cutoff := date.Now(ctx).Add(-time.Duration(p.hours) * time.Hour)

	if _, err := model.Query[PersonalAccessToken]().WhereLt("expires_at", cutoff).Delete(ctx); err != nil {
		return err
	}
	c.Successf("Tokens expired for more than %d hours pruned successfully.", p.hours)

	return nil
}
