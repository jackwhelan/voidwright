package store

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestClearedTablesNamesEveryTable(t *testing.T) {
	st, err := OpenSQLite(filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	rows, err := st.db.Query("SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	listed, n := strings.Fields(clearedTables), 0
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		if n++; !slices.Contains(listed, name) {
			t.Errorf("a new world would keep the old %s", name)
		}
	}
	if n != len(listed) {
		t.Errorf("%d tables, %d listed", n, len(listed))
	}
}
