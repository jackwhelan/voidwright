package sim

import (
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

const hireMiner = `{"type":"COMMISSION_FLEET_SHIP","role":"miner","homeSystemId":"core-0","targetSystemId":"core-0","resourceId":"ferrite"}`

func fleetWorld(t *testing.T, ships int) (*World, *PlayerSession) {
	t.Helper()
	w := marketWorld(t)
	ps := w.players["worker"]
	ps.UnlockedResearch = []catalog.ResearchID{catalog.ResearchOutpostAutomation, catalog.ResearchFleetAI}
	ps.Player.Credits = 100_000
	for range ships {
		do(t, w, "worker", hireMiner)
	}
	return w, ps
}

func pass(w *World, seconds int) {
	for range seconds {
		w.stepMacroLocked(1)
	}
}

func TestFleetLimitGrowsWithResearch(t *testing.T) {
	w, ps := fleetWorld(t, catalog.Rules.Fleet.BaseLimit)
	refuse(t, w, "worker", hireMiner)
	ps.UnlockedResearch = append(ps.UnlockedResearch, catalog.ResearchColonyHabitats)
	do(t, w, "worker", hireMiner)
	for id := range catalog.ResearchTree {
		if !hasResearch(ps, id) {
			ps.UnlockedResearch = append(ps.UnlockedResearch, id)
		}
	}
	if got := fleetLimit(ps); got != 12 {
		t.Fatalf("limit with all research = %d, want 12", got)
	}
}

func TestFleetStopsWhenUpkeepIsUnpaid(t *testing.T) {
	w, ps := fleetWorld(t, 3)
	before := ps.Player.Credits
	pass(w, 3600)
	if got := before - ps.Player.Credits; got != 450 {
		t.Fatalf("an hour of upkeep cost %d, want 450", got)
	}
	ps.Player.Credits = 10
	pass(w, 700)
	mined := stored(w, "worker")
	pass(w, 3600)
	if ps.Player.Credits != 10 || !ps.FleetUnpaid || stored(w, "worker") != mined {
		t.Fatalf("unpaid fleet kept going: %d cr, %d then %d ore", ps.Player.Credits, mined, stored(w, "worker"))
	}
	// Paying resumes work without charging for the time it stood still.
	ps.Player.Credits = 100
	pass(w, 300)
	if ps.Player.Credits != 25 || ps.FleetUnpaid || stored(w, "worker") <= mined {
		t.Fatalf("fleet did not resume: %d cr, unpaid %v", ps.Player.Credits, ps.FleetUnpaid)
	}
}

// AI miners share a system's reserves, and never touch the asteroids players mine.
func TestMinersShareReserves(t *testing.T) {
	w, _ := fleetWorld(t, 3)
	belt := func() (n int) {
		for _, a := range w.ensureSystem("core-0").State.Asteroids {
			n += a.Amount
		}
		return n
	}
	r := w.reserveLocked("core-0", ferrite)
	start := belt()
	r.Left = 10
	pass(w, 100)
	if belt() < start {
		t.Fatal("AI miners took from the belt")
	}
	if r.Left < 0 || r.Left > 10 || stored(w, "worker") < 8 {
		t.Fatalf("reserve left %.1f, stored %d", r.Left, stored(w, "worker"))
	}
	refuse(t, w, "worker", `{"type":"COMMISSION_FLEET_SHIP","role":"miner","homeSystemId":"core-0","targetSystemId":"core-0","resourceId":"relic"}`)
}

func TestProductionPausesWhenOwnerIsAwayTooLong(t *testing.T) {
	w, ps := fleetWorld(t, 1)
	limit := catalog.Rules.Player.OfflineHours * 3600
	ps.Online, ps.OfflineSec = false, limit+1
	credits := ps.Player.Credits
	pass(w, 2000)
	if ps.Player.Credits != credits || stored(w, "worker") != 0 {
		t.Fatal("fleet worked for an owner who has been away too long")
	}
	w.SetPlayerOnline("worker", true)
	pass(w, 200)
	if stored(w, "worker") == 0 {
		t.Fatal("fleet did not resume")
	}
}

func TestRelicsReturnSlowly(t *testing.T) {
	w := marketWorld(t)
	var sysID string
	for id, star := range w.stars {
		if star.Security == catalog.SecurityDeepVoid && len(w.ensureSystem(id).State.Derelicts) > 0 {
			sysID = id
			break
		}
	}
	d := &w.systems[sysID].State.Derelicts[0]
	d.Salvaged, d.Loot = true, map[catalog.ResourceID]int{}
	w.SetPlayerOnline("worker", true)
	w.players["issuer"].Online, w.players["issuer"].OfflineSec = false, 48*3600
	perWeek := catalog.Rules.Map.RelicsPerPlayerWeek
	chance := perWeek * 60 / (7 * 24 * 3600) // one active player, a minute
	w.returnRelicLocked(60, chance)
	if !d.Salvaged {
		t.Fatal("returned too often")
	}
	w.players["worker"].CurrentSystemID = sysID
	w.returnRelicLocked(60, 0)
	if !d.Salvaged {
		t.Fatal("returned in front of a player")
	}
	w.players["worker"].CurrentSystemID = catalog.CoreHomeSystemID
	w.returnRelicLocked(60, chance*0.99)
	if d.Salvaged || d.Loot[catalog.ResourceRelic] != 1 {
		t.Fatalf("not returned: %+v", d)
	}
}
