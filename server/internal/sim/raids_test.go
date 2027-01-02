package sim

import (
	"encoding/json"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

const raidDay = 24 * 3600.0

// raided gives a pilot who has been raided before a colony in the Frontier with all kinds of goods in it.
func raided(t *testing.T) (*World, *PlayerSession, *catalog.OutpostState) {
	t.Helper()
	w := newContractWorld(t)
	ps, _ := away(w, "worker", "cluster-vela-1")
	op := addColony(t, w, ps.ID, ps.CurrentSystemID)
	op.StorageCapacity = 1e6
	for _, rid := range catalog.ResourceOrder {
		op.Storage[rid] = 1000
	}
	ps.Raids.Number = 1
	return w, ps, op
}

func setHazard(w *World, sysID string, level int) {
	star := w.stars[sysID]
	star.HazardLevel = level
	w.stars[sysID] = star
}

// nextRaid runs only the raid clock until another raid has ended.
func nextRaid(t *testing.T, w *World, ps *PlayerSession) catalog.RaidReport {
	t.Helper()
	ps.Raids.Reports = nil
	for range 100 * 24 {
		if w.stepRaidClockLocked(ps, 3600); len(ps.Raids.Reports) > 0 {
			return ps.Raids.Reports[0]
		}
	}
	t.Fatal("no raid came")
	return catalog.RaidReport{}
}

func TestRaidTakesOnlyOre(t *testing.T) {
	for _, c := range []struct {
		hazard, defence, slower, left int
	}{
		{1, 0, 50, 750}, {1, 1, 0, 1000}, {2, 1, 25, 900}, {2, 2, 0, 1000}, {3, 1, 50, 750}, {3, 2, 25, 900}, {3, 3, 0, 1000}, {4, 3, 25, 900}, {5, 2, 50, 750}, {5, 3, 25, 900},
	} {
		w, ps, op := raided(t)
		setHazard(w, op.SystemID, c.hazard)
		op.DefenseLevel, ps.Online = c.defence, false
		before, credits := *op, ps.Player.Credits
		ps.Warehouses[op.SystemID] = map[catalog.ResourceID]int{ferrite: 1000}
		if rep := nextRaid(t, w, ps); rep.Slower != c.slower || op.Raided.Slower != c.slower {
			t.Errorf("hazard %d, defence %d: %+v", c.hazard, c.defence, rep)
		}
		for rid, n := range op.Storage {
			want := 1000
			if catalog.Resources[rid].Group == "ore" {
				want = c.left
			}
			if n != want {
				t.Errorf("hazard %d, defence %d: %d %s left", c.hazard, c.defence, n, rid)
			}
		}
		// Nothing else is touched.
		if op.Neglect != before.Neglect || op.Morale != before.Morale || op.Population != before.Population || op.DefenseLevel != before.DefenseLevel ||
			len(op.Buildings) != len(before.Buildings) || ps.Player.Credits != credits || ps.Warehouses[op.SystemID][ferrite] != 1000 {
			t.Errorf("hazard %d, defence %d: a raid took more than ore", c.hazard, c.defence)
		}
	}
}

func TestEverythingInASystemDefends(t *testing.T) {
	w, ps, op := raided(t)
	op.DefenseLevel = 3
	w.sharedStructures = append(w.sharedStructures, catalog.SharedModularStructure{OwnerID: ps.ID, ModularStructure: catalog.ModularStructure{
		ID: "st", SystemID: op.SystemID, Storage: map[catalog.ResourceID]int{ferrite: 100}, Grid: map[string]catalog.GridTileType{"1,1": catalog.TileCore, "1,2": catalog.TileTurret, "2,1": catalog.TileTurret, "0,1": catalog.TileShield},
	}})
	ps.FleetShips = []catalog.AutomatedShip{{Role: catalog.RoleEscort, TargetSystemID: op.SystemID}, {Role: catalog.RoleEscort, TargetSystemID: op.SystemID, State: "recalled"},
		{Role: catalog.RoleMiner, TargetSystemID: op.SystemID}}
	if got := w.defencePointsLocked(ps)[op.SystemID]; got != 9+2+2+1+2 {
		t.Errorf("%d points", got)
	}
	if n := len(w.raidableLocked(ps)); n != 2 {
		t.Errorf("%d holdings can be raided", n)
	}
	// Two targets take turns, and a station works slower too.
	setHazard(w, op.SystemID, 5)
	op.DefenseLevel, ps.FleetShips = 0, nil
	first, second := nextRaid(t, w, ps), nextRaid(t, w, ps)
	if first.HoldingID == second.HoldingID {
		t.Error("the same holding was raided twice in a row")
	}
	if st := &w.sharedStructures[0]; st.Raided.Slower != 50 || st.Storage[ferrite] != 75 || !w.raidedStations["st"] {
		t.Errorf("the station: %+v", st.Raided)
	}
	ps.Jobs = []catalog.ProductionJob{{Place: "st", SystemID: op.SystemID, Makes: "plate", Count: 1, SecLeft: 100}, {Place: "other", SystemID: op.SystemID, Makes: "plate", Count: 1, SecLeft: 100}}
	w.stepJobsLocked(ps, 60)
	if ps.Jobs[0].SecLeft != 70 || ps.Jobs[1].SecLeft != 40 {
		t.Errorf("jobs have %v and %v s left", ps.Jobs[0].SecLeft, ps.Jobs[1].SecLeft)
	}
	w.stepRepairsLocked(ps, raidDay)
	if w.sharedStructures[0].Raided.Slower != 0 || op.Raided.Slower != 0 || len(w.raidedStations) != 0 {
		t.Error("not repaired after a day of work")
	}
	// The settlers get a station in good order.
	w.sharedStructures[0].Raided.Slower = 50
	w.giveToSettlersLocked(&w.sharedStructures[0])
	if w.sharedStructures[0].Raided.Slower != 0 {
		t.Error("the settlers got a damaged station")
	}
}

func TestRaidsWhileAway(t *testing.T) {
	for _, step := range []float64{4, 3600} {
		w, ps, op := raided(t)
		setHazard(w, op.SystemID, 5)
		op.DefenseLevel, ps.Online = 0, false
		var times []float64
		for sec := 0.0; sec < 60*raidDay; sec += step {
			n := ps.Raids.Away
			if w.stepRaidClockLocked(ps, step); ps.Raids.Away > n {
				times = append(times, sec)
			}
		}
		if len(times) != 3 || op.Storage[ferrite] != 423 { // 750, 563, 423: rounded in the owner's favour
			t.Fatalf("steps of %v s: raids at %v, %d ore left", step, times, op.Storage[ferrite])
		}
		for i := 1; i < 3; i++ {
			if times[i]-times[i-1] < 4*raidDay-step {
				t.Errorf("only %.1f days between raids", (times[i]-times[i-1])/raidDay)
			}
		}
		if op.Raided.Slower != 50 {
			t.Errorf("%d%% slower after three raids", op.Raided.Slower)
		}
		// They come again after a visit, but not at once.
		w.SetPlayerOnline(ps.ID, false)
		ps.Raids.Clock = 1
		w.SetPlayerOnline(ps.ID, true) // a moment later
		if w.SetPlayerOnline(ps.ID, false); ps.Raids.Clock != 1 {
			t.Error("a short break put the next raid off")
		}
		ps.OfflineSec = 3600
		w.SetPlayerOnline(ps.ID, true)
		if ps.Raids.Away != 0 || ps.Raids.Clock != 600 {
			t.Errorf("after a login: %+v", ps.Raids)
		}
	}
}

func TestFirstRaidIsFree(t *testing.T) {
	w, ps, op := raided(t)
	setHazard(w, op.SystemID, 5)
	op.DefenseLevel, ps.Raids = 0, raidState{}
	if rep := nextRaid(t, w, ps); !rep.Free || rep.Need != 3 || op.Storage[ferrite] != 1000 || op.Raided.Slower != 0 {
		t.Errorf("first: %+v", rep)
	}
	if rep := nextRaid(t, w, ps); rep.Free || rep.Need != 18 || op.Storage[ferrite] != 750 {
		t.Errorf("second: %+v", rep)
	}
}

// Someone who plays 2 hours a day is raided about every 3 days.
func TestHowOftenRaidsCome(t *testing.T) {
	w, ps, op := raided(t)
	op.DefenseLevel = 3
	raids := 0
	for range 30 {
		w.SetPlayerOnline(ps.ID, true)
		for _, hours := range []float64{2, 22} {
			ps.Raids.Reports = nil
			for range int(hours * 60) {
				w.stepRaidClockLocked(ps, 60)
			}
			raids += len(ps.Raids.Reports)
			if hours == 2 {
				ps.Connections = 1
				w.SetPlayerOnline(ps.ID, false)
			}
		}
	}
	if raids < 9 || raids > 10 {
		t.Errorf("%d raids in 30 days", raids)
	}
}

func TestCoreIsNeverRaided(t *testing.T) {
	w := newContractWorld(t)
	ps := w.players["worker"]
	op := addColony(t, w, ps.ID, catalog.CoreHomeSystemID)
	op.Storage[ferrite] = 100
	w.stepRaidClockLocked(ps, 100*raidDay)
	if ps.Raids.Number != 0 || ps.Raids.Clock != 0 || w.raidsViewLocked(ps).NextMin != 0 {
		t.Errorf("raids in the Core: %+v", ps.Raids)
	}
}

func TestRaidIsCalledOff(t *testing.T) {
	w, ps, op := raided(t)
	w.startRaidLocked(ps, w.holdingLocked(ps, op.ID), 60)
	w.releaseColonyLocked(ps, 0, ps.ID)
	if w.stepRaidClockLocked(ps, 1); ps.Raids.Now != nil || len(w.raids) != 0 || len(ps.Raids.Reports) != 0 {
		t.Error("a raid went on for a colony that is lost")
	}

	w, ps, op = raided(t)
	ps.Raids.Number = 0
	w.startRaidLocked(ps, w.holdingLocked(ps, op.ID), 60)
	ps.Outposts = nil
	if w.stepRaidClockLocked(ps, 1); ps.Raids.Number != 0 {
		t.Error("the free raid was used up by one that never came")
	}

	w, ps, op = raided(t)
	w.startRaidLocked(ps, w.holdingLocked(ps, op.ID), 60)
	w.settleDeletedLocked(t.Context(), ps.ID, ps.Callsign)
	if len(w.raids) != 0 {
		t.Error("a raid went on for a deleted player")
	}
	w.Step(0.05)
}

// Waves come while a pilot is there. Each one destroyed makes the raid weaker, and all of them end it.
func TestFightingARaid(t *testing.T) {
	kill := func(w *World, ps *PlayerSession, inst *SystemInstance) {
		for i := len(inst.State.Drones) - 1; i >= 0; i-- {
			dr := &inst.State.Drones[i]
			w.recordHitLocked(dr, ps.ID, dr.MaxHull)
			dr.Hull = 0
			w.destroyDroneLocked(inst, i, ps)
		}
	}
	for hazard := 1; hazard <= 5; hazard++ {
		w, ps, op := raided(t)
		inst := w.ensureSystem(op.SystemID)
		setHazard(w, op.SystemID, hazard)
		op.DefenseLevel = 0
		level, credits := catalog.Encounters.Raid.Levels[hazard-1], ps.Player.Credits
		w.startRaidLocked(ps, w.holdingLocked(ps, op.ID), 1)
		steps(w, 3)
		for wave := 1; wave <= len(level.Waves); wave++ {
			view := w.raidsViewLocked(ps).Raids[0]
			if len(inst.State.Drones) == 0 || view.Wave != wave || !view.Arrived {
				t.Fatalf("hazard %d, wave %d: %d drones, %+v", hazard, wave, len(inst.State.Drones), view)
			}
			ps.Player.Hull = 1e6
			kill(w, ps, inst)
			steps(w, 7)
		}
		if ps.Raids.Now != nil || len(ps.Raids.Reports) != 1 || !ps.Raids.Reports[0].Beaten || op.Raided.Slower != 0 || ps.Player.Credits < credits+level.Credits { // and bounties
			t.Errorf("hazard %d: %+v, %d cr", hazard, ps.Raids, ps.Player.Credits-credits)
		}
		// The second raid of a day pays nothing.
		credits = ps.Player.Credits
		w.startRaidLocked(ps, w.holdingLocked(ps, op.ID), 1)
		for range 100 {
			if steps(w, 1); ps.Raids.Now == nil {
				break
			}
			ps.Player.Hull = 1e6
			kill(w, ps, inst)
		}
		if ps.Raids.Now != nil || ps.Player.Credits >= credits+level.Credits {
			t.Errorf("hazard %d: the second raid paid %d cr", hazard, ps.Player.Credits-credits)
		}
	}
}

// One wave of three destroyed leaves 6 of 8, for which two levels of defence are enough.
func TestPartOfARaidBeaten(t *testing.T) {
	w, ps, op := raided(t)
	inst := w.ensureSystem(op.SystemID)
	setHazard(w, op.SystemID, 3)
	op.DefenseLevel = 2
	w.startRaidLocked(ps, w.holdingLocked(ps, op.ID), 1)
	steps(w, 3)
	for i := len(inst.State.Drones) - 1; i >= 0; i-- {
		w.destroyDroneLocked(inst, i, ps)
	}
	steps(w, 1)
	if r := ps.Raids.Now; r == nil || r.strength(ps) != 6 {
		t.Fatalf("%+v", r)
	}
	ps.CurrentSystemID = catalog.CoreHomeSystemID // the pilot leaves
	steps(w, 65)
	if ps.Raids.Now != nil || op.Raided.Slower != 0 || ps.Raids.Reports[0].Beaten {
		t.Errorf("%+v", ps.Raids)
	}
	for _, dr := range inst.State.Drones {
		if dr.CallID != "" {
			t.Error("a drone stays after the raid")
		}
	}
}

func TestFightEndsInTime(t *testing.T) {
	w, ps, op := raided(t)
	setHazard(w, op.SystemID, 1)
	op.DefenseLevel, ps.Player.Hull = 0, 1e9
	w.startRaidLocked(ps, w.holdingLocked(ps, op.ID), 1)
	steps(w, 590)
	if ps.Raids.Now == nil {
		t.Fatal("over too early")
	}
	if steps(w, 15); ps.Raids.Now != nil || op.Raided.Slower != 50 {
		t.Errorf("after 10 minutes: %+v", ps.Raids.Now)
	}
}

func TestOthersAreCalled(t *testing.T) {
	w, ps, op := raided(t)
	friend, _ := away(w, "issuer", op.SystemID)
	op.DefenseLevel = 0
	w.startRaidLocked(ps, w.holdingLocked(ps, op.ID), 60)
	v := w.raidsViewLocked(friend)
	if len(v.Raids) != 1 || v.Raids[0].Mine || v.Raids[0].Owner != ps.Callsign || v.Raids[0].OreAtRisk != 0 {
		t.Fatalf("a friend sees %+v", v.Raids)
	}
	op.DefenseLevel = 3
	setHazard(w, op.SystemID, 1)
	if v = w.raidsViewLocked(friend); len(v.Raids) != 0 {
		t.Error("a friend was called to a raid that the defences drive off")
	}
}

func TestRepairNow(t *testing.T) {
	w, ps, op := raided(t)
	repair := func() *CmdError {
		return w.Dispatch(ps.ID, json.RawMessage(`{"type":"REPAIR_HOLDING","holdingId":"`+op.ID+`"}`))
	}
	if repair() == nil {
		t.Error("repaired without damage")
	}
	damage := func() { op.Raided.Slower, op.Raided.RepairSec = 50, raidDay }
	damage()
	ps.Player.Cargo, ps.CurrentSystemID = map[catalog.ResourceID]int{partID: 1}, catalog.CoreHomeSystemID
	ps.Warehouses[catalog.CoreHomeSystemID] = map[catalog.ResourceID]int{partID: 1}
	op.Storage = map[catalog.ResourceID]int{partID: 7}
	d := w.raidsViewLocked(ps).Holdings[op.ID]
	if d.Parts != 4 || d.BoughtParts != 2 || d.Credits <= 0 {
		t.Fatalf("%+v", d)
	}
	ps.Player.Credits = d.Credits - 1
	if repair() == nil {
		t.Error("repaired without enough credits")
	}
	ps.Player.Credits = d.Credits
	if err := repair(); err != nil {
		t.Fatal(err)
	}
	if op.Raided.Slower != 0 || ps.Player.Credits != 0 || ps.Player.Cargo[partID] != 0 || len(ps.Warehouses) != 0 || op.Storage[partID] != 7 {
		t.Errorf("after the repair: %+v, %d cr, hold %v, warehouses %v, colony %v", op.Raided, ps.Player.Credits, ps.Player.Cargo, ps.Warehouses, op.Storage)
	}
	// Parts that a colony lives on stay where they are.
	damage()
	ps.Warehouses[op.SystemID] = map[catalog.ResourceID]int{partID: 1}
	op.Storage = map[catalog.ResourceID]int{}
	if d = w.raidsViewLocked(ps).Holdings[op.ID]; d.BoughtParts != 4 {
		t.Errorf("%+v", d)
	}
}

func TestDamageSlowsDiggingOnly(t *testing.T) {
	w, ps, op := raided(t)
	op.Tier, op.Hex, op.ExtractorLevel, op.StorageCapacity = catalog.OutpostTierOutpost, nil, 1, 1e9
	op.Storage = map[catalog.ResourceID]int{}
	dug := func() int {
		n := op.Storage[op.PrimaryResource]
		for range 100 {
			w.stepPlayerOutpostsLocked(ps, 360, true)
		}
		return op.Storage[op.PrimaryResource] - n
	}
	whole := dug()
	op.Raided.Slower = 50
	if half := dug(); whole == 0 || half < whole/2-1 || half > whole/2+1 {
		t.Errorf("%d and %d", whole, half)
	}
}

// Everything about a raid is saved, and a fight goes on with the wave that was there.
func TestRaidIsSaved(t *testing.T) {
	open := storetest.New(t)
	start := func() *World {
		w, err := NewWorld(42077, 20, open())
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	w, st := start(), open()
	js, _ := w.RegisterNewPlayer("p", "Pilot")
	_ = st.CreatePlayer(t.Context(), store.PlayerRecord{ID: "p", Callsign: "Pilot", CurrentSystemID: "core-0", StateJSON: js, UpdatedAtMs: 1})
	ps, inst := away(w, "p", "cluster-vela-1")
	op := addColony(t, w, "p", ps.CurrentSystemID)
	op.Raided.Slower, op.Raided.RepairSec = 25, 5000
	setHazard(w, op.SystemID, 3)
	ps.Raids = raidState{Number: 3, Clock: 5000, Away: 1, PaidDay: 9, Reports: []catalog.RaidReport{{Name: "A"}}}
	w.startRaidLocked(ps, w.holdingLocked(ps, op.ID), 1)
	steps(w, 3)
	inst.State.Drones = nil
	steps(w, 7.5)
	if r := ps.Raids.Now; r.Cleared != 1 || r.Wave != 2 {
		t.Fatalf("%+v", r)
	}
	ps.Raids.Now.Damage["p"] = 120
	if err := w.FlushAll(); err != nil {
		t.Fatal(err)
	}

	w = start()
	ps = w.players["p"]
	r := ps.Raids.Now
	if r == nil || r.Cleared != 1 || r.Wave != 1 || !r.Arrived || r.Damage["p"] != 120 || w.raids[r.SystemID] != ps || ps.Raids.PaidDay != 9 || len(ps.Raids.Reports) != 1 || ps.Outposts[0].Raided.Slower != 25 {
		t.Fatalf("after a restart: %+v", ps.Raids)
	}
	w.SetPlayerOnline("p", true)
	ps.Player.Hull = 1e6
	steps(w, 1)
	if r.Wave != 2 {
		t.Errorf("the wave that was there did not come again: %+v, %+v, %v", r, ps.CurrentSystemID, ps.Player.DockedStationID)
	}
}
