// Package storetest gives tests a private database: SQLite by default, or the
// PostgreSQL server named by TEST_DATABASE_URL.
package storetest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/jackwhelan/voidwright/server/internal/store"
)

// New returns a function that opens the test's database. Calling it again reopens
// the same data, as a server restart would. Each is closed when the test ends, so that nothing
// still writes when PostgreSQL drops the test's tables.
func New(t testing.TB) func() store.Store {
	t.Helper()
	open := sqliteOpener(t)
	if base := os.Getenv("TEST_DATABASE_URL"); base != "" {
		open = postgresOpener(t, base)
	}
	return func() store.Store {
		t.Helper()
		st, err := open()
		if err != nil {
			t.Fatalf("open store: %v", err)
		}
		t.Cleanup(func() { _ = st.Close() })
		return st
	}
}

// Open returns a fresh store.
func Open(t testing.TB) store.Store {
	t.Helper()
	return New(t)()
}

func sqliteOpener(t testing.TB) func() (store.Store, error) {
	path := filepath.Join(t.TempDir(), "test.db")
	return func() (store.Store, error) { return store.OpenSQLite(path) }
}

// postgresOpener isolates the test in its own schema, dropped afterwards.
func postgresOpener(t testing.TB, base string) func() (store.Store, error) {
	t.Helper()
	ctx := context.Background()
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal("TEST_DATABASE_URL is not a valid URL")
	}
	suffix := make([]byte, 8)
	_, _ = rand.Read(suffix)
	schema := "voidwright_test_" + hex.EncodeToString(suffix)

	exec := func(sql string) error {
		conn, err := pgx.Connect(ctx, base)
		if err != nil {
			return err
		}
		defer conn.Close(ctx)
		_, err = conn.Exec(ctx, sql)
		return err
	}
	if err := exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatalf("create test schema: %v", err)
	}
	t.Cleanup(func() {
		if err := exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
	})
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return func() (store.Store, error) { return store.OpenPostgres(ctx, u.String()) }
}
