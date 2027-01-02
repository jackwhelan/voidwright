package sim

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
)

// besideWreck puts a wreck next to a pilot who has nothing in their hold, and lets them salvage it.
func besideWreck(t *testing.T, part catalog.ResourceID) (*World, *PlayerSession, *SystemInstance) {
	t.Helper()
	w := newContractWorld(t)
	ps, _ := away(w, "worker", "cluster-vela-1")
	inst := w.ensureSystem(ps.CurrentSystemID)
	inst.State.Drones = nil
	ps.Player.Cargo = map[catalog.ResourceID]int{}
	inst.State.Wrecks = []catalog.WreckEntity{{ID: "wr", Origin: "drone", X: ps.Player.X + 40, Y: ps.Player.Y, CreatedAt: w.simTime, Search: true, More: 5, Part: part,
		Cargo: map[catalog.ResourceID]int{catalog.ResourceDataCombat: 10, ferrite: 3}}}
	salvage(t, w, ps)
	return w, ps, inst
}

func salvage(t *testing.T, w *World, ps *PlayerSession) {
	t.Helper()
	if err := w.Dispatch(ps.ID, json.RawMessage(`{"type":"SALVAGE","targetId":"wr"}`)); err != nil {
		t.Fatal(err)
	}
}

func TestStayingBesideAWreckFindsMore(t *testing.T) {
	w, ps, inst := besideWreck(t, "power_unit")
	p := &ps.Player
	run(w, 1, 0.05)
	if p.Cargo[ferrite] != 3 || p.Cargo[catalog.ResourceDataCombat] != 10 || p.Order.Type != "SALVAGE" {
		t.Fatalf("after a second: %v, order %s", p.Cargo, p.Order.Type)
	}
	run(w, 8, 0.05)
	if p.Cargo[catalog.ResourceDataCombat] != 15 || p.Cargo["power_unit"] != 0 || p.AmbushRisk <= 0 {
		t.Fatalf("after 9 seconds: %v, risk %v", p.Cargo, p.AmbushRisk)
	}
	salvage(t, w, ps) // pressing it again changes nothing
	run(w, 12, 0.05)
	if p.Cargo["power_unit"] != 1 || p.Order.Type != "IDLE" || p.SalvageSec != 0 || len(inst.State.Wrecks) != 0 {
		t.Fatalf("after 21 seconds: %v, order %s, %d wrecks", p.Cargo, p.Order.Type, len(inst.State.Wrecks))
	}
}

func TestLeavingAWreckLosesNothing(t *testing.T) {
	for name, leave := range map[string]func(w *World, ps *PlayerSession){
		"hit": func(w *World, ps *PlayerSession) { w.hitPlayerLocked(ps, 1) },
		"thrust": func(w *World, ps *PlayerSession) {
			ps.Player.ManualThrust.X = 1
			run(w, 0.1, 0.05)
			ps.Player.ManualThrust.X = 0
		},
		"stop": func(w *World, ps *PlayerSession) { _ = w.Dispatch("worker", json.RawMessage(`{"type":"STOP"}`)) },
	} {
		w, ps, inst := besideWreck(t, "power_unit")
		p := &ps.Player
		run(w, 7, 0.05)
		leave(w, ps)
		run(w, 0.05, 0.05)
		if p.SalvageSec > 0.1 || p.Cargo[catalog.ResourceDataCombat] != 10 || len(inst.State.Wrecks) != 1 {
			t.Errorf("%s: %v seconds, %v, %d wrecks", name, p.SalvageSec, p.Cargo, len(inst.State.Wrecks))
		}
		salvage(t, w, ps)
		run(w, 21, 0.05)
		if p.Cargo[catalog.ResourceDataCombat] != 15 || p.Cargo["power_unit"] != 1 || p.Cargo[ferrite] != 3 {
			t.Errorf("%s: %v after coming back", name, p.Cargo)
		}
	}
}

func TestAWreckKeepsWhatDoesNotFitAndFadesOnceEmpty(t *testing.T) {
	w, ps, inst := besideWreck(t, "power_unit")
	p := &ps.Player
	p.Cargo[catalog.ResourceSilicate] = int(w.computeStats(ps).CargoCapacity / catalog.Resources[catalog.ResourceSilicate].VolumePerUnit)
	run(w, 21, 0.05)
	if wr := inst.State.Wrecks; len(wr) != 1 || wr[0].Search || wr[0].Cargo["power_unit"] != 1 {
		t.Fatalf("with a full hold: %+v", wr)
	}
	p.Cargo = map[catalog.ResourceID]int{}
	salvage(t, w, ps)
	run(w, 1, 0.05)
	if p.Cargo["power_unit"] != 1 || len(inst.State.Wrecks) != 0 {
		t.Fatalf("came back for %v, %d wrecks", p.Cargo, len(inst.State.Wrecks))
	}

	w, ps, inst = besideWreck(t, "")
	run(w, 2, 0.05)
	_ = w.Dispatch("worker", json.RawMessage(`{"type":"STOP"}`))
	w.simTime += catalog.Drones.Salvage.FadeSec + 1
	if run(w, 0.05, 0.05); len(inst.State.Wrecks) != 0 {
		t.Error("an empty wreck stays for ever")
	}
}

func TestPlayersAreNotToldOfPartsInWrecks(t *testing.T) {
	_, _, inst := besideWreck(t, "power_unit")
	if raw, _ := json.Marshal(wrecksSeen(inst.State.Wrecks)); strings.Contains(string(raw), "power_unit") || inst.State.Wrecks[0].Part == "" {
		t.Errorf("sent %s", raw)
	}
}

// kill destroys drones of some kinds at one place, and returns the wreck they leave.
func kill(t *testing.T, w *World, inst *SystemInstance, x float64, kinds ...string) *catalog.WreckEntity {
	t.Helper()
	for _, kind := range kinds {
		inst.State.Drones = []catalog.DroneEntity{{ID: w.genID("dr"), Name: kind, Variant: kind, X: x, Hull: 1}}
		w.destroyDroneLocked(inst, 0, nil)
	}
	return &inst.State.Wrecks[len(inst.State.Wrecks)-1]
}

func TestTheClassOfAShipDecidesWhatItsWreckHides(t *testing.T) {
	w := newContractWorld(t)
	inst := w.ensureSystem("cluster-vela-1")
	for _, def := range catalog.Drones.Types {
		if def.Fixed {
			continue
		}
		found, n, want := map[catalog.ResourceID]int{}, 3000, catalog.DroneClasses[def.Class].Chance
		for range n {
			inst.State.Wrecks = nil
			wr := kill(t, w, inst, 0, def.Variant)
			if wr.Chance < want-1e-9 || wr.Chance > want+1e-9 || !wr.Search {
				t.Fatalf("%s: the card says %v, want %v", def.Variant, wr.Chance, want)
			}
			found[wr.Part]++
		}
		if share := 1 - float64(found[""])/float64(n); share < want-0.03 || share > want+0.03 {
			t.Errorf("%s: a part in %.2f of its wrecks, want %.2f", def.Variant, share, want)
		}
		delete(found, "")
		for _, p := range def.Parts {
			if found[p.ID] == 0 {
				t.Errorf("%s never leaves a %s", def.Variant, p.ID)
			}
			delete(found, p.ID)
		}
		if len(found) > 0 {
			t.Errorf("%s left %v", def.Variant, found)
		}
	}
}

func TestShipsThatShareAWreckLeaveOnePartAtMost(t *testing.T) {
	w := newContractWorld(t)
	inst := w.ensureSystem("cluster-vela-1")
	wr := kill(t, w, inst, 0, "carrier", "scout", "sentinel", "carrier")
	if len(inst.State.Wrecks) != 1 || wr.Chance != 1 || catalog.Resources[wr.Part].BasePrice < catalog.Resources["reactor_cell"].BasePrice || wr.More != 20+3+5+20 {
		t.Fatalf("%+v", inst.State.Wrecks)
	}
	if betterPart("grav_coil", "circuitry") != "grav_coil" || betterPart("circuitry", "grav_coil") != "grav_coil" || betterPart("", "circuitry") != "circuitry" {
		t.Error("a worse part hides a better one")
	}
	inst.State.Wrecks = nil
	if wr = kill(t, w, inst, 0, "warden", "sentinel"); math.Abs(wr.Chance-0.615) > 1e-9 {
		t.Errorf("a Warden and a Sentinel: %v", wr.Chance)
	}
	// What was searched already is worth it again once another ship falls there.
	wr.Search, wr.Part, wr.Chance, wr.More = false, "", 0, 0
	if wr = kill(t, w, inst, 0, "sentinel"); len(inst.State.Wrecks) != 1 || !wr.Search || math.Abs(wr.Chance-0.45) > 1e-9 || wr.More != 5 {
		t.Errorf("after a search: %+v", wr)
	}
}

// What a group is worth, as the wiki and the plans say. Run it with -v after changing a class.
func TestWorthOfHiddenParts(t *testing.T) {
	price := func(id catalog.ResourceID) float64 { return float64(catalog.Resources[id].BasePrice) }
	w := newContractWorld(t)
	inst := w.ensureSystem("cluster-vela-1")
	goods := func(d catalog.DroneDef) float64 {
		sum := 1.5 * float64(d.Data) * price(catalog.ResourceDataCombat)
		for _, l := range d.Loot {
			sum += float64(l.Min+l.Max) / 2 * price(l.ID)
		}
		return sum
	}
	for _, d := range catalog.Drones.Types {
		if !d.Fixed {
			worth, weight := 0.0, 0
			for _, p := range d.Parts {
				worth, weight = worth+float64(p.Weight)*price(p.ID), weight+p.Weight
			}
			t.Logf("%-10s goods %5.0f, parts %5.0f", d.Variant, goods(d), worth/float64(weight)*catalog.DroneClasses[d.Class].Chance)
		}
	}
	for hazard := 1; hazard <= 5; hazard++ {
		var all, parts, weight float64
		for _, g := range catalog.GuardGroups(hazard) {
			sum := 0.0
			for range 400 {
				inst.State.Wrecks = nil
				sum += price(kill(t, w, inst, 0, g.Drones...).Part)
			}
			for _, v := range g.Drones {
				all += float64(g.Weight) * goods(catalog.DroneTypes[v])
			}
			parts, weight = parts+float64(g.Weight)*sum/400, weight+float64(g.Weight)
		}
		t.Logf("hazard %d: a group carries %.0f cr, and hides %.0f cr more", hazard, all/weight, parts/weight)
		if parts > all*0.6 {
			t.Errorf("at hazard %d parts are worth %.0f, against %.0f for everything else", hazard, parts/weight, all/weight)
		}
	}
}

func TestShieldedHoldsSaveAQuarterOfTheCargo(t *testing.T) {
	for _, done := range []bool{false, true} {
		w := newContractWorld(t)
		ps, _ := away(w, "worker", "cluster-vela-1")
		if done {
			ps.UnlockedResearch = append(ps.UnlockedResearch, "shielded_holds")
		}
		carried := map[catalog.ResourceID]int{ferrite: 21, "circuitry": 8, catalog.ResourceRelic: 8, catalog.ResourceHiveCore: 8, "voidglass": 8, "packed_hold_t1": 8}
		ps.Player.Cargo = maps.Clone(carried)
		if err := w.UseTestTool(ps.ID, ToolLoseShip); err != nil {
			t.Fatal(err)
		}
		kept := ps.Warehouses[catalog.CoreHomeSystemID]
		wrecks := w.ensureSystem("cluster-vela-1").State.Wrecks
		left := wrecks[len(wrecks)-1].Cargo
		for rid, n := range carried {
			want := 0
			if done && rid != catalog.ResourceRelic && rid != catalog.ResourceHiveCore {
				want = n / 4
			}
			if kept[rid] != want || left[rid] != n-want {
				t.Errorf("researched %v: %d of %d %s saved, %d in the wreck", done, kept[rid], n, rid, left[rid])
			}
		}
	}
}

// A pilot who loses a ship with the goods of a job still owes all of them, and can't give the job up for free.
func TestSavedGoodsOfAJobAreStillOwed(t *testing.T) {
	w, _, worker, job := newHaulWorld(t)
	worker.UnlockedResearch = append(worker.UnlockedResearch, "shielded_holds")
	do(t, w, "issuer", postMove(""))
	do(t, w, "worker", job("ACCEPT_CONTRACT"))
	do(t, w, "worker", job("LOAD_HAUL"))
	away(w, "worker", frontierSys)
	worker.Player.Cargo = map[catalog.ResourceID]int{ferrite: 60}
	w.destroyPlayerShipLocked(worker, "a test")
	if n := worker.Warehouses[catalog.CoreHomeSystemID][ferrite]; n != 15 {
		t.Fatalf("%d saved", n)
	}
	if owed := w.haulGoodsLocked(worker)[ferrite]; owed != 60 {
		t.Errorf("owes %d of 60", owed)
	}
	refuse(t, w, "worker", job("LOAD_HAUL")) // no second load while the first is missing
	before := worker.Player.Credits
	do(t, w, "worker", job("DROP_HAUL"))
	if worker.Player.Credits != before || worker.Haul.Record.Missed != 1 {
		t.Errorf("gave up for free: %d missed", worker.Haul.Record.Missed)
	}
}

func TestWardsInColonies(t *testing.T) {
	w, ps, op := raided(t)
	setHazard(w, op.SystemID, 5)
	ps.Player.Parts = map[string]int{"ward_t2": 1, "ward_t3": 1}
	put := func(ward string) *CmdError {
		return w.Dispatch(ps.ID, json.RawMessage(fmt.Sprintf(`{"type":"SET_COLONY_WARD","outpostId":%q,"ward":%q}`, op.ID, ward)))
	}
	if put("ward_t3") == nil {
		t.Fatal("a ward without a Storm Shield")
	}
	if _, err := w.fortifyForTestLocked(ps); err != nil {
		t.Fatal(err)
	}
	if why := planet.TryTown(op, w.surfaceLocked(w.planetLocked(op.PlanetID))); why != "" {
		t.Fatal("the test tool built a town that does not work:", why)
	}
	points := func() int { return w.defencePointsLocked(ps)[op.SystemID] }
	base := points()
	for _, c := range []struct {
		ward           string
		points, hazard int
		left           map[string]int
	}{
		{"ward_t2", 4, 4, map[string]int{"ward_t3": 1}},
		{"ward_t3", 9, 5, map[string]int{"ward_t2": 1}},
		{"", 0, 3, map[string]int{"ward_t2": 1, "ward_t3": 1}},
	} {
		if err := put(c.ward); err != nil {
			t.Fatal(c.ward, err)
		}
		if points()-base != c.points || op.Works.Hazard != c.hazard || !maps.Equal(ps.Player.Parts, c.left) {
			t.Errorf("%q: %d points, cancels %d, spares %v", c.ward, points()-base, op.Works.Hazard, ps.Player.Parts)
		}
	}
	if put("") == nil || put("shield_t3") == nil {
		t.Error("something that is no change was accepted")
	}

	// Without its shield a ward comes back out. It is lost with the colony, also with one that is let go.
	_ = put("ward_t3")
	hex := planet.WardShield(op).Hex
	if err := w.Dispatch(ps.ID, json.RawMessage(fmt.Sprintf(`{"type":"REMOVE_BUILDING","outpostId":%q,"hex":%d}`, op.ID, hex))); err != nil {
		t.Fatal(err)
	}
	if op.Ward != "" || op.Works.Hazard != 0 || ps.Player.Parts["ward_t3"] != 1 {
		t.Errorf("without the shield: ward %q, cancels %d, spares %v", op.Ward, op.Works.Hazard, ps.Player.Parts)
	}
	for _, letGo := range []bool{true, false} {
		w, ps, op := raided(t)
		if _, err := w.fortifyForTestLocked(ps); err != nil {
			t.Fatal(err)
		}
		put := fmt.Sprintf(`{"type":"SET_COLONY_WARD","outpostId":%q,"ward":"ward_t3"}`, op.ID)
		if err := w.Dispatch(ps.ID, json.RawMessage(put)); err != nil {
			t.Fatal(err)
		}
		if letGo {
			_ = w.letGoLocked(ps, json.RawMessage(fmt.Sprintf(`{"outpostId":%q}`, op.ID)))
		} else {
			w.releaseAsLocked(ps, 0, ps.ID, false, 1)
		}
		if now := w.lost[len(w.lost)-1].Colony; now.Ward != "" || now.Works.Hazard != 3 || ps.Player.Parts["ward_t3"] != 0 {
			t.Errorf("let go %v: ward %q, cancels %d, spares %v", letGo, now.Ward, now.Works.Hazard, ps.Player.Parts)
		}
	}
}

// What the plan promises for a colony at the far end: the escorts it still needs with the highest defence level.
func TestDefenceResearchKeepsTheFarEndSafe(t *testing.T) {
	for _, c := range []struct {
		done []catalog.ResearchID
		ward string
		h4   int
		h5   int
	}{
		{nil, "", 2, 5},
		{[]catalog.ResearchID{"fortified_outposts"}, "", 1, 3},
		{[]catalog.ResearchID{"fortified_outposts", "siege_shielding"}, "", 0, 1},
		{nil, "ward_t3", 0, 0},
		{nil, "ward_t2", 0, 3},
	} {
		for hazard, want := range map[int]int{4: c.h4, 5: c.h5} {
			w, ps, op := raided(t)
			setHazard(w, op.SystemID, hazard)
			ps.UnlockedResearch, op.DefenseLevel, op.Ward = c.done, 3, c.ward
			d := w.raidsViewLocked(ps).Holdings[op.ID]
			each := catalog.Encounters.Raid.Points.Escort
			if got := (max(0, d.Need-d.Points) + each - 1) / each; got != want {
				t.Errorf("%v, ward %q, hazard %d: %d escorts for %d of %d, want %d", c.done, c.ward, hazard, got, d.Points, d.Need, want)
			}
			w.startRaidLocked(ps, w.holdingLocked(ps, op.ID), catalog.Encounters.Raid.WarnMin*60)
			if r := ps.Raids.Now; r.strength(ps) != d.Need || (r.loss(ps, d.Points) == nil) != (want == 0) {
				t.Errorf("hazard %d: the raid needs %d and the card says %d", hazard, r.strength(ps), d.Need)
			}
		}
	}
}

func TestSiegeShieldingWarnsEarlier(t *testing.T) {
	for _, done := range []bool{false, true} {
		w, ps, _ := raided(t)
		want := 20 * 60.0
		if done {
			ps.UnlockedResearch, want = append(ps.UnlockedResearch, "siege_shielding"), 40*60
		}
		ps.Raids.Clock = 1
		w.stepRaidClockLocked(ps, 1)
		if r := ps.Raids.Now; r == nil || r.SecLeft != want {
			t.Errorf("researched %v: %+v", done, r)
		}
	}
}
