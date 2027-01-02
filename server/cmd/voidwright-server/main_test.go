package main

import (
	"path/filepath"
	"testing"
)

func TestOpenStoreNeverFallsBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.db")
	for _, driver := range []string{"postgres", "Postgres", "mysql", ""} {
		if st, err := openStore(t.Context(), driver, path, ""); err == nil {
			_ = st.Close()
			t.Errorf("driver %q opened a store without a valid configuration", driver)
		}
	}
	st, err := openStore(t.Context(), "sqlite", path, "")
	if err != nil {
		t.Fatal(err)
	}
	_ = st.Close()
}

func TestPublishedPasswordIsRefused(t *testing.T) {
	known := "postgres://voidwright:voidwright_dev_pw@postgres:5432/voidwright?sslmode=disable"
	if checkDatabase("postgres", known, false) == nil {
		t.Error("a server starts with the password from the repository")
	}
	for _, ok := range []error{
		checkDatabase("postgres", known, true),
		checkDatabase("postgres", "postgres://voidwright:3f9c@postgres:5432/voidwright", false),
		checkDatabase("sqlite", "", false),
	} {
		if ok != nil {
			t.Error(ok)
		}
	}
}
