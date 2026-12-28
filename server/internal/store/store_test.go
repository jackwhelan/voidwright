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
