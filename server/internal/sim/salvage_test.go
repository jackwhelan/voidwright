package sim

import (
	"encoding/json"
	"fmt"
	"maps"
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
	w := newContractWorld(t)
	star, n := w.stars["cluster-vela-1"], 0
	star.HazardLevel = 3
	for i := range 2000 {
		if part := w.partInWreckLocked(star, fmt.Sprint("wreck-", i)); part == "power_unit" {
			n++
		} else if part != "" {
			t.Fatal("found", part)
		}
	}
	if n < 500 || n > 700 {
		t.Errorf("%d of 2000 wrecks had a part", n)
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
			if done && (rid == ferrite || rid == "circuitry") {
				want = n / 4
			}
			if kept[rid] != want || left[rid] != n-want {
				t.Errorf("researched %v: %d of %d %s saved, %d in the wreck", done, kept[rid], n, rid, left[rid])
			}
		}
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

	// Without its shield a ward comes back out, and so it does when a colony is let go.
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
		if now := w.lost[len(w.lost)-1].Colony; now.Ward != "" || now.Works.Hazard != 3 || ps.Player.Parts["ward_t3"] == 1 != letGo {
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
