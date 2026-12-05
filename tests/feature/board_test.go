//go:build crm || kanban || !(crm || kanban || blog || corporate || shop)

package feature_test

import (
	"strings"
	"testing"
)

func boardIDs(t *testing.T, body string) (task, column string) {
	t.Helper()
	at := func(attr string, n int) string {
		parts := strings.Split(body, attr+`="`)
		if len(parts) <= n {
			t.Fatalf("no %s #%d", attr, n)
		}
		return parts[n][:strings.Index(parts[n], `"`)]
	}
	return at("data-id", 1), at("data-column", 2)
}
