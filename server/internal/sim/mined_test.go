package sim

import (
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

// Mining fires many times a minute, and is one ledger entry a minute for each ore.
func TestMiningIsRecordedOnceAMinute(t *testing.T) {
	db := storetest.New(t)()
	w, err := NewWorld(42077, 20, db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.RegisterNewPlayer("p", "Pilot"); err != nil {
		t.Fatal(err)
	}
	ps := w.players["p"]
	w.SetPlayerOnline("p", true)
	inst := w.ensureSystem(ps.CurrentSystemID)
	mine := func() { w.mineAsteroidLocked(ps, inst, 0, 2) }
	entries := func() int64 {
		n, err := db.LedgerCount(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := entries()
	for range 10 {
		mine()
	}
	if err := w.FlushAll(); err != nil { // nothing is lost when the server stops
		t.Fatal(err)
	}
	if got := entries() - before; got != 2 {
		t.Errorf("%d entries for one batch of ore, want 2", got)
	}
}
