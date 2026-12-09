package apitokens_test

import (
	"testing"

	"go.laravel.com/schema"
)

// nameLimit is the longest index name PostgreSQL keeps whole. MySQL refuses
// names over 64 characters.
const nameLimit = 63

func TestIndexNamesFitPostgresAndMySQL(t *testing.T) {
	client := newApp(t)

	indexes, err := schema.Indexes(client.Context(), "personal_access_tokens")
	if err != nil {
		t.Fatal(err)
	}
	if len(indexes) == 0 {
		t.Fatal("the table has no indexes")
	}
	for _, index := range indexes {
		if len(index.Name) > nameLimit {
			t.Errorf("index %s has %d characters, more than %d", index.Name, len(index.Name), nameLimit)
		}
	}
}
