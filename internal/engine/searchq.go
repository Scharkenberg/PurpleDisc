package engine

import "github.com/Scharkenberg/PurpleDisc/v4/internal/accountdata"

// The queries the signed-in account searched for on this device (internal/accountdata), also
// in offline mode: the account is the last one signed in.

// SearchQueries returns up to n recent queries, newest first.
func SearchQueries(n int) []accountdata.Query { return accountdata.Queries(offlineUser(), n) }

// AddSearchQuery records q as the newest query, unless the session is private.
func AddSearchQuery(q string) error {
	if Private() {
		return nil
	}
	return accountdata.AddQuery(offlineUser(), q)
}

// RemoveSearchQuery forgets q.
func RemoveSearchQuery(q string) error { return accountdata.RemoveQuery(offlineUser(), q) }

// ClearSearchQueries forgets every query of the account.
func ClearSearchQueries() error { return accountdata.ClearQueries(offlineUser()) }
