package store

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

func TestSQLiteLedgerAndPersistence(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	st, err := OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	ctx := context.Background()

	// Reject unbalanced ledger tx
	err = st.RecordLedgerTx(ctx, "tx-bad", "exploit", []LedgerEntry{
		{Account: "player:1", Asset: "credits", Credit: 100},
	}, 1000)
	if err == nil {
		t.Fatalf("expected unbalanced ledger tx rejection")
	}

	// Accept balanced double-entry tx
	err = st.RecordLedgerTx(ctx, "tx-ok", "trade", []LedgerEntry{
		{Account: "npc:exchange", Asset: "credits", Debit: 500},
		{Account: "player:1", Asset: "credits", Credit: 500},
	}, 1001)
	if err != nil {
		t.Fatalf("RecordLedgerTx ok: %v", err)
	}
	if n, _ := st.LedgerCount(ctx); n != 2 {
		t.Fatalf("LedgerCount = %d, want 2", n)
	}

	// Discovery uniqueness
	first, err := st.RecordDiscovery(ctx, catalog.SystemDiscovery{SystemID: "cluster-vela-0", FirstChartedBy: "Alpha", FirstChartedAt: 1})
	if err != nil || !first {
		t.Fatalf("first discovery failed: %v %v", first, err)
	}
	second, _ := st.RecordDiscovery(ctx, catalog.SystemDiscovery{SystemID: "cluster-vela-0", FirstChartedBy: "Beta", FirstChartedAt: 2})
	if second {
		t.Fatalf("expected duplicate discovery rejected")
	}
	_ = st.Close()

	// Reopen persistence check
	st2, err := OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer st2.Close()
	disc, _ := st2.LoadDiscoveries(ctx)
	if disc["cluster-vela-0"].FirstChartedBy != "Alpha" {
		t.Fatalf("discovery did not persist across reopen: %+v", disc)
	}
}

func TestSQLiteDeleteSharedStructure(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "structs.db")
	st, err := OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	ctx := context.Background()

	ss := catalog.SharedModularStructure{
		ModularStructure: catalog.ModularStructure{
			ID:       "struct-del-1",
			Name:     "Temp Yard",
			SystemID: "core-0",
			Grid:     map[string]catalog.GridTileType{"2,2": catalog.TileCore},
			Storage:  map[catalog.ResourceID]int{},
		},
		OwnerID:       "p1",
		OwnerCallsign: "Alpha",
		AccessMode:    catalog.AccessPublic,
	}
	if err := st.SaveSharedStructure(ctx, ss, `{"id":"struct-del-1","name":"Temp Yard","systemId":"core-0","grid":{"2,2":"core"},"storage":{}}`); err != nil {
		t.Fatalf("SaveSharedStructure: %v", err)
	}
	loaded, err := st.LoadSharedStructures(ctx)
	if err != nil || len(loaded) != 1 {
		t.Fatalf("expected 1 structure before delete, got %d (err=%v)", len(loaded), err)
	}
	if err := st.DeleteSharedStructure(ctx, ss.ID); err != nil {
		t.Fatalf("DeleteSharedStructure: %v", err)
	}
	_ = st.Close()

	st2, err := OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer st2.Close()
	loaded2, err := st2.LoadSharedStructures(ctx)
	if err != nil || len(loaded2) != 0 {
		t.Fatalf("expected 0 structures after reopen, got %d (err=%v)", len(loaded2), err)
	}
}
