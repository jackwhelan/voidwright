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
