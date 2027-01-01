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

// What a player can ask for must not miss a table that someone adds.
func TestExportCoversEveryTable(t *testing.T) {
	// Those without anything about one player, and those that package sim exports.
	without := strings.Fields("system_deltas market_days world_state factions faction_members faction_diplomacy structure_sieges")
	all := ""
	for _, q := range exportQueries {
		all += q.sql + " "
	}
	for _, table := range strings.Fields(clearedTables) {
		if strings.Contains(all, "FROM "+table+" ") == slices.Contains(without, table) {
			t.Errorf("%s: add it to exportQueries, or say here why not", table)
		}
	}
}
