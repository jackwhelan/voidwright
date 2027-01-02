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
	ps.UnlockedResearch = []catalog.ResearchID{catalog.ResearchOutpostAutomation, catalog.ResearchFleetAI, catalog.ResearchPatrolEscorts}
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
	plainCaptains(w, ps)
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

func TestDronesReturnWithoutRelics(t *testing.T) {
	w := marketWorld(t)
	var sysID string
	for id := range w.stars {
		if d := w.ensureSystem(id).State.Drones; len(d) > 0 && d[0].Loot[catalog.ResourceRelic] > 0 {
			sysID = id
			break
		}
	}
	inst := w.systems[sysID]
	id, before := inst.State.Drones[0].ID, len(inst.State.Drones)
	w.SetPlayerOnline("worker", true)
	w.players["worker"].CurrentSystemID = sysID
	inst.State.Drones[0].Hull = -5
	w.destroyDroneLocked(inst, 0, w.players["worker"])
	always := func() float64 { return 0 }
	w.returnDronesLocked(60, always)
	if len(inst.State.Drones) != before-1 {
		t.Fatal("a drone came back in front of a player")
	}
	w.players["worker"].CurrentSystemID = catalog.CoreHomeSystemID
	w.returnDronesLocked(60, func() float64 { return 0.5 })
	if len(inst.State.Drones) != before-1 {
		t.Fatal("a drone came back too soon")
	}
	w.returnDronesLocked(60, always)
	back := inst.State.Drones[len(inst.State.Drones)-1]
	if len(inst.State.Drones) != before || back.ID != id || back.Hull != back.MaxHull || back.Loot[catalog.ResourceRelic] != 0 {
		t.Fatalf("returned as %+v", back)
	}
	// Destroyed again and loaded from a save, it still has no relic to give.
	w.destroyDroneLocked(inst, len(inst.State.Drones)-1, nil)
	delta := catalog.SystemDelta{DestroyedDroneIDs: []string{id}, ReturnedDroneIDs: []string{id}}
	if dead := deadDrones(w.stars[sysID], delta); len(dead) != 1 || dead[0].Loot[catalog.ResourceRelic] != 0 || !dead[0].Returned {
		t.Fatalf("saved as %+v", dead)
	}
}

// A new job used to finish at once, so goods crossed the galaxy in seconds.
func TestNewJobsDoNotMoveAIShipsAtOnce(t *testing.T) {
	w, ps := fleetWorld(t, 1)
	near, far := w.stars["core-0"], w.stars["cluster-vela-0"]
	leg := w.legSecondsLocked(ps, &ps.FleetShips[0], near, far)
	ship := func(role catalog.AutomatedShipRole, state, home, target string, ore int) *catalog.AutomatedShip {
		s := &ps.FleetShips[0]
		s.Role, s.State, s.HomeSystemID, s.TargetSystemID, s.CycleProgress, s.CycleDuration = role, state, home, target, 0, 4
		s.Cargo = map[catalog.ResourceID]int{}
		if ore > 0 {
			s.Cargo[ferrite] = ore
		}
		return s
	}
	for _, c := range []struct {
		what         string
		role         catalog.AutomatedShipRole
		state        string
		ore          int
		home, target string // before
		toHome, to   string
		wantState    string
		wantSec      float64
	}{
		{"laden hauler at home", catalog.RoleHauler, "unloading", 5, near.ID, near.ID, far.ID, near.ID, "transit_back", leg},
		{"empty hauler at home", catalog.RoleHauler, "unloading", 0, near.ID, near.ID, near.ID, far.ID, "transit_out", leg},
		{"laden hauler under way", catalog.RoleHauler, "transit_back", 5, near.ID, far.ID, far.ID, far.ID, "transit_back", leg + 4},
		{"same home under way", catalog.RoleHauler, "transit_back", 5, near.ID, far.ID, near.ID, near.ID, "transit_back", 4},
		{"empty hauler where it loads", catalog.RoleHauler, "loading", 0, near.ID, far.ID, far.ID, far.ID, "loading", haulerLoadSec},
		{"laden miner", catalog.RoleMiner, "mining", 5, near.ID, near.ID, near.ID, far.ID, "unloading", leg},
		{"laden miner under way", catalog.RoleMiner, "unloading", 5, near.ID, near.ID, near.ID, near.ID, "unloading", 4},
		{"empty miner", catalog.RoleMiner, "unloading", 0, near.ID, near.ID, near.ID, far.ID, "mining", 4},
	} {
		s := ship(c.role, c.state, c.home, c.target, c.ore)
		w.rerouteLocked(ps, s, c.toHome, c.to)
		if s.State != c.wantState || s.CycleDuration != c.wantSec || s.CycleProgress != 0 {
			t.Errorf("%s: %s for %.0f s, want %s for %.0f s", c.what, s.State, s.CycleDuration, c.wantState, c.wantSec)
		}
	}
}

// Scrapping used to work from anywhere, which made cargo vanish or would have moved it at once.
func TestScrappingTakesARecallAndAVisit(t *testing.T) {
	w, ps := fleetWorld(t, 1)
	near, far := w.stars["core-0"], w.stars["cluster-vela-0"]
	leg := w.legSecondsLocked(ps, &ps.FleetShips[0], near, far)
	s := &ps.FleetShips[0]
	recall := `{"type":"RECALL_FLEET_SHIP","shipId":"` + s.ID + `"}`
	scrap := func(take string) string {
		return `{"type":"DECOMMISSION_FLEET_SHIP","shipId":"` + s.ID + `","take":` + take + `}`
	}
	for _, c := range []struct {
		role  catalog.AutomatedShipRole
		state string
		want  float64
	}{
		{catalog.RoleMiner, "mining", leg},
		{catalog.RoleMiner, "unloading", leg + 5},
		{catalog.RoleEscort, "patrolling", leg},
		{catalog.RoleHauler, "loading", leg},
		{catalog.RoleHauler, "transit_out", leg + 5},
		{catalog.RoleHauler, "transit_back", 5},
		{catalog.RoleHauler, "unloading", 0},
	} {
		s.Role, s.State, s.CycleProgress, s.CycleDuration = c.role, c.state, 0.5, 10
		s.HomeSystemID, s.TargetSystemID = near.ID, far.ID
		w.recallLocked(ps, s)
		if s.CycleDuration != c.want || (s.State == "parked") != (c.want == 0) {
			t.Errorf("%s while %s: %s for %.1f s, want %.1f s", c.role, c.state, s.State, s.CycleDuration, c.want)
		}
	}

	s.Role, s.State, s.CycleProgress, s.Cargo = catalog.RoleMiner, "mining", 0, map[catalog.ResourceID]int{ferrite: 9}
	ps.CurrentSystemID, ps.Player.Cargo = near.ID, map[catalog.ResourceID]int{}
	refuse(t, w, "worker", scrap(`{}`))
	do(t, w, "worker", recall)
	pass(w, int(leg)-1)
	refuse(t, w, "worker", scrap(`{}`))
	pass(w, 2)
	ps.CurrentSystemID = far.ID
	refuse(t, w, "worker", scrap(`{}`))
	ps.CurrentSystemID = near.ID
	for _, take := range []string{`{"ferrite":10}`, `{"ferrite":-1}`, `{"ferrite":1.5}`, `{"silicate":1}`} {
		refuse(t, w, "worker", scrap(take))
	}
	hold := w.computeStats(ps).CargoCapacity
	ps.Player.Cargo[ferrite] = int(hold / catalog.Resources[ferrite].VolumePerUnit)
	refuse(t, w, "worker", scrap(`{"ferrite":9}`))
	ps.Player.Cargo = map[catalog.ResourceID]int{}
	do(t, w, "worker", scrap(`{"ferrite":4}`))
	if len(ps.FleetShips) != 0 || ps.Player.Cargo[ferrite] != 4 {
		t.Fatalf("scrapped into %v with %d ships left", ps.Player.Cargo, len(ps.FleetShips))
	}
}

// A miner that got a new job while it waited for room kept that short wait as its mining cycle,
// and dug over ten times too fast from then on.
func TestMinersKeepTheirPaceAfterANewJob(t *testing.T) {
	w, ps := fleetWorld(t, 2)
	s := &ps.FleetShips[0]
	s.State, s.CycleDuration = "unloading", minerRetrySec
	do(t, w, "worker", `{"type":"REASSIGN_FLEET_SHIP","shipId":"`+s.ID+`","homeSystemId":"core-0","targetSystemId":"core-0","resourceId":"ferrite"}`)
	ps.FleetShips[1].CycleDuration = 6 // as in a save from before this was fixed
	pass(w, 1800)
	want := 1800 / int(minerCycleSec) * int(ps.FleetShips[0].CargoCapacity*catalog.Rules.Fleet.MinerBatchShare/catalog.Resources[ferrite].VolumePerUnit)
	for _, s := range ps.FleetShips {
		if s.TotalUnitsMoved != want {
			t.Errorf("%s dug %d in half an hour, want %d", s.Name, s.TotalUnitsMoved, want)
		}
	}
}
