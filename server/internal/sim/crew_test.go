package sim

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
)

// crewWorld is a world in which the worker has a crew in orbit around a scanned planet.
func crewWorld(t *testing.T, id string) (*World, *PlayerSession, *time.Duration) {
	t.Helper()
	w := newContractWorld(t)
	at, later := time.Date(2027, 1, 5, 12, 0, 0, 0, time.UTC), new(time.Duration)
	w.now = func() time.Time { return at.Add(*later) }
	ps := w.players["worker"]
	orbitPlanet(w, ps, id)
	ps.Player.Credits = 50_000
	giveCrewLocked(ps)
	must(t, w, "worker", map[string]any{"type": "SURVEY_PLANET", "planetId": id})
	return w, ps, later
}

func landingOf(w *World, ps *PlayerSession, id string) int {
	return strings.IndexFunc(w.surfaceLocked(w.planetLocked(id)).Terrain, func(c rune) bool {
		return catalog.TerrainByChar[byte(c)].Rough == "L"
	})
}

func land(t *testing.T, w *World, ps *PlayerSession, id string, items map[string]int) {
	t.Helper()
	must(t, w, "worker", map[string]any{"type": "START_EXPEDITION", "planetId": id, "hex": landingOf(w, ps, id),
		"crew": []int{1, 3, 5}, "items": items, "goal": "far"})
}

// walk moves the crew to some hex next to it, and settles whatever is there.
func walk(t *testing.T, w *World, ps *PlayerSession) {
	t.Helper()
	e := ps.Expedition
	s := w.surfaceLocked(w.planetLocked(e.PlanetID))
	for _, h := range planet.Neighbors(e.Hex, s.Width, s.Height, true) {
		if catalog.TerrainByChar[s.Terrain[h]].Rough != "L" {
			continue
		}
		must(t, w, "worker", map[string]any{"type": "MOVE_ROVER", "hex": h})
		for e.Site != nil {
			must(t, w, "worker", map[string]any{"type": "RESOLVE_SITE", "choice": -1})
		}
		return
	}
	t.Fatal("nowhere to go")
}

func TestHiring(t *testing.T) {
	w := newContractWorld(t)
	at := time.Date(2027, 1, 5, 12, 0, 0, 0, time.UTC)
	w.now = func() time.Time { return at }
	ps := w.players["worker"]
	ps.Player.Credits = 10_000
	roles := map[string]bool{}
	for range 5 {
		offer := w.crewForHireLocked(ps)
		if len(offer) != 3 || offer[0].Role == offer[1].Role {
			t.Fatalf("on offer: %+v", offer)
		}
		for _, m := range offer {
			roles[m.Role] = true
		}
		at = at.Add(24 * time.Hour)
	}
	if len(roles) != 5 {
		t.Errorf("five days brought %v", roles)
	}
	first := w.crewForHireLocked(ps)[0]
	must(t, w, "worker", map[string]any{"type": "HIRE_CREW", "crewId": first.ID})
	if try(w, "worker", map[string]any{"type": "HIRE_CREW", "crewId": first.ID}) == nil {
		t.Error("the same person was hired twice")
	}
	must(t, w, "worker", map[string]any{"type": "DISMISS_CREW", "crewId": first.ID})
	if len(w.crewForHireLocked(ps)) != 2 || len(ps.Crew.Members) != 0 || ps.Player.Credits != 9600 {
		t.Errorf("after dismissing: %+v, %d cr", ps.Crew, ps.Player.Credits)
	}
	for range 2 {
		for _, m := range w.crewForHireLocked(ps) {
			_ = try(w, "worker", map[string]any{"type": "HIRE_CREW", "crewId": m.ID})
		}
		at = at.Add(24 * time.Hour)
	}
	if len(ps.Crew.Members) != 4 {
		t.Errorf("a roster of %d", len(ps.Crew.Members))
	}
	// The first trip of all, with nothing in the lockers.
	orbitPlanet(w, ps, "core-0-p0")
	must(t, w, "worker", map[string]any{"type": "SURVEY_PLANET", "planetId": "core-0-p0"})
	must(t, w, "worker", map[string]any{"type": "START_EXPEDITION", "planetId": "core-0-p0", "hex": landingOf(w, ps, "core-0-p0"),
		"crew": []int{ps.Crew.Members[0].ID}, "items": map[string]int{"camp": 1, "drill": 1}, "goal": "ore"})
}

func TestATripWithACrew(t *testing.T) {
	const id = "core-0-p0"
	w, ps, later := crewWorld(t, id)
	delete(ps.Crew.Gear, "camp")
	land(t, w, ps, id, map[string]int{"camp": 1, "medkit": 1})
	if ps.Player.Credits != 50_000-150 || ps.Warehouses[ps.CurrentSystemID]["food"] != 27 {
		t.Errorf("paid %d cr, %d food left", 50_000-ps.Player.Credits, ps.Warehouses[ps.CurrentSystemID]["food"])
	}
	if try(w, "worker", map[string]any{"type": "DISMISS_CREW", "crewId": 1}) == nil {
		t.Error("somebody was dismissed while on the ground")
	}
	walk(t, w, ps)
	ps.Expedition.Haul["ferrite"] = 5
	must(t, w, "worker", map[string]any{"type": "USE_ITEM", "item": "camp"})
	if ps.Expedition.Stored["ferrite"] != 5 || len(ps.Expedition.Haul) != 0 {
		t.Errorf("the camp did not store it: %+v", ps.Expedition)
	}
	for ps.Expedition.Site != nil {
		must(t, w, "worker", map[string]any{"type": "RESOLVE_SITE", "choice": -1})
	}
	walk(t, w, ps)
	ps.Expedition.Haul["ferrite"], ps.Expedition.Hex = 7, 200 // far from the lander and the camp
	had, credits := ps.Player.Cargo["ferrite"], ps.Player.Credits
	// Saving and loading in the middle changes nothing.
	js, _, _ := w.marshalPlayerState(ps)
	var saved persistedPlayerState
	if err := json.Unmarshal([]byte(js), &saved); err != nil {
		t.Fatal(err)
	}
	ps.Expedition, ps.Crew = saved.Expedition, saved.Crew
	must(t, w, "worker", map[string]any{"type": "END_EXPEDITION"})
	if got := ps.Player.Cargo["ferrite"] - had; got != 5 || credits-ps.Player.Credits != 150 {
		t.Errorf("a trip cut short brought %d ferrite and cost %d cr", got, credits-ps.Player.Credits)
	}
	if ps.Crew.Gear["medkit"] != 6 || ps.Crew.Gear["camp"] != 0 {
		t.Errorf("equipment after the trip: %v", ps.Crew.Gear)
	}
	view := w.crewViewLocked(ps)
	for _, m := range view.Members {
		if (m.RestMin > 0) != (m.ID == 1 || m.ID == 3 || m.ID == 5) || m.Out {
			t.Errorf("%s rests %d minutes", m.Name, m.RestMin)
		}
	}
	again := map[string]any{"type": "START_EXPEDITION", "planetId": id, "hex": landingOf(w, ps, id), "crew": []int{1}, "items": map[string]int{}, "goal": "far"}
	if try(w, "worker", again) == nil {
		t.Error("somebody tired went out again")
	}
	*later = 16 * time.Hour
	must(t, w, "worker", again)
	must(t, w, "worker", map[string]any{"type": "END_EXPEDITION"}) // no step taken, so no rest needed
	if w.crewViewLocked(ps).Members[0].RestMin != 0 {
		t.Error("landing and leaving at once tires nobody")
	}
}

func TestACrewWaitsAtCamp(t *testing.T) {
	const id = "core-0-p0"
	w, ps, later := crewWorld(t, id)
	land(t, w, ps, id, map[string]int{"camp": 1})
	var other string
	for sys := range ps.Charted {
		if sys != ps.CurrentSystemID {
			other = sys
			break
		}
	}
	ps.InstantJump = true
	jump := map[string]any{"type": "JUMP_SYSTEM", "targetSystemId": other}
	walk(t, w, ps)
	if try(w, "worker", jump) == nil {
		t.Fatal("the ship left a crew without a camp")
	}
	must(t, w, "worker", map[string]any{"type": "USE_ITEM", "item": "camp"})
	for ps.Expedition.Site != nil {
		must(t, w, "worker", map[string]any{"type": "RESOLVE_SITE", "choice": -1})
	}
	ps.Expedition.Stored["ferrite"] = 9
	away := func() {
		t.Helper()
		must(t, w, "worker", jump)
		w.enterJumpTransitLocked(ps)
		if ps.Player.JumpTransit == nil {
			t.Fatal("no jump")
		}
		w.completeTransitArrivalLocked(ps)
	}
	home := ps.CurrentSystemID
	away()
	if v := w.expeditionViewLocked(ps); v.WaitHours != 7*24 {
		t.Errorf("they wait %d hours", v.WaitHours)
	}
	if try(w, "worker", map[string]any{"type": "MOVE_ROVER", "hex": 1}) == nil {
		t.Error("they moved without their ship")
	}
	jump["targetSystemId"] = home
	away()
	if ps.Expedition.UntilMs != 0 {
		t.Error("they still wait")
	}
	jump["targetSystemId"] = other
	away()
	had, credits := ps.Player.Cargo["ferrite"], ps.Player.Credits
	*later = 6 * 24 * time.Hour
	w.stepCrewLocked(ps)
	if ps.Expedition == nil {
		t.Fatal("they gave up early")
	}
	*later = 8 * 24 * time.Hour
	w.stepCrewLocked(ps)
	if ps.Expedition != nil || ps.Player.Cargo["ferrite"] != had+9 || credits-ps.Player.Credits != 500 {
		t.Errorf("after the rescue: %+v, %d cr", ps.Player.Cargo, credits-ps.Player.Credits)
	}
}

func TestALostShipLeavesTheCrewWaiting(t *testing.T) {
	const id = "core-1-p0"
	w, ps, _ := crewWorld(t, id)
	land(t, w, ps, id, nil)
	walk(t, w, ps)
	ps.Expedition.Haul["ferrite"] = 4
	w.destroyPlayerShipLocked(ps, "test")
	e := ps.Expedition
	if e == nil || e.UntilMs == 0 || e.Stored["ferrite"] != 4 || e.Hex != e.Landing {
		t.Fatalf("after losing the ship: %+v", e)
	}
	must(t, w, "worker", map[string]any{"type": "END_EXPEDITION"})
	if ps.Expedition != nil || len(ps.Crew.Members) != 5 {
		t.Error("they were not rescued")
	}
}

// A pilot who gets away in the ship from their hangar never left the system.
func TestACrippledCarrierKeepsItsCrew(t *testing.T) {
	w, ps, _ := crewWorld(t, "core-0-p0")
	id := ""
	for i := 0; id == ""; i++ {
		if st := w.starList[i]; st.Security == catalog.SecurityFrontier {
			for _, p := range w.ensureSystem(st.ID).State.Planets {
				if landingOf(w, ps, p.ID) >= 0 {
					id = p.ID
					break
				}
			}
		}
	}
	orbitPlanet(w, ps, id)
	must(t, w, "worker", map[string]any{"type": "SURVEY_PLANET", "planetId": id})
	if err := w.boardCruiserLocked(ps, catalog.HullCaravan); err != nil {
		t.Fatal(err)
	}
	land(t, w, ps, id, nil)
	system := ps.CurrentSystemID
	w.destroyPlayerShipLocked(ps, "test")
	if ps.CurrentSystemID != system || catalog.Hulls[ps.Player.HullID].Heavy {
		t.Fatalf("in %s with a %s", ps.CurrentSystemID, ps.Player.HullID)
	}
	if e := ps.Expedition; e == nil || e.UntilMs != 0 {
		t.Fatalf("the crew waits for a ship that is there: %+v", e)
	}
	walk(t, w, ps)
}

func TestFullHoldKeepsFindsInTheWarehouse(t *testing.T) {
	const id = "core-0-p0"
	w, ps, _ := crewWorld(t, id)
	land(t, w, ps, id, nil)
	ps.Expedition.Stored["ferrite"] = 5000
	before := ps.Player.Cargo["ferrite"] + ps.Warehouses[ps.CurrentSystemID]["ferrite"]
	must(t, w, "worker", map[string]any{"type": "END_EXPEDITION"})
	if got := ps.Player.Cargo["ferrite"] + ps.Warehouses[ps.CurrentSystemID]["ferrite"] - before; got != 5000 {
		t.Errorf("%d of 5000 came home", got)
	}
}

// A trip that is saved and loaded at any moment goes on as if nothing had happened.
func TestATripSurvivesARestart(t *testing.T) {
	const id = "core-0-p0"
	w, ps, _ := crewWorld(t, id)
	land(t, w, ps, id, map[string]int{"camp": 1})
	walk(t, w, ps)
	w.FlushAll()
	w2, err := NewWorld(42077, 20, w.store)
	if err != nil {
		t.Fatal(err)
	}
	w2.now = w.now
	ps = w2.players["worker"]
	ps.Expedition.Haul["ferrite"] = 3
	must(t, w2, "worker", map[string]any{"type": "USE_ITEM", "item": "camp"})
	if ps.Expedition.Stored["ferrite"] != 3 {
		t.Errorf("stored %v", ps.Expedition.Stored)
	}
	ps.Expedition.Stored, ps.Expedition.Goal, ps.Expedition.Done = nil, "far", 1000
	ps.Expedition.UntilMs = 1
	w2.stepCrewLocked(ps)
	if ps.Expedition != nil || len(ps.Crew.Members) != 5 {
		t.Error("the rescue did not come")
	}
}

// Losing a vault's loot at the lander would lose it for good.
func TestAVaultUnderTheLander(t *testing.T) {
	w := newContractWorld(t)
	id := ""
	for i := 0; id == ""; i++ {
		if st := w.starList[i]; st.Security == catalog.SecurityDeepVoid {
			for _, p := range w.ensureSystem(st.ID).State.Planets {
				if w.surfaceLocked(w.planetLocked(p.ID)).VaultHex >= 0 {
					id = p.ID
					break
				}
			}
		}
	}
	ps := w.players["worker"]
	orbitPlanet(w, ps, id)
	giveCrewLocked(ps)
	must(t, w, "worker", map[string]any{"type": "SURVEY_PLANET", "planetId": id})
	land(t, w, ps, id, nil)
	e, vault := ps.Expedition, "vault"
	e.Hex = w.surfaceLocked(w.planetLocked(id)).VaultHex
	e.Landing, e.Site = e.Hex, &vault
	must(t, w, "worker", map[string]any{"type": "RESOLVE_SITE", "choice": 0})
	core := strings.IndexByte(e.Vault.Tiles, 'X')
	for _, h := range planet.Neighbors(core, e.Vault.Width, e.Vault.Height, false) {
		if e.Vault.Tiles[h] == '.' {
			e.Vault.Hex = h
		}
	}
	must(t, w, "worker", map[string]any{"type": "VAULT_ACTION", "action": "move", "hex": core})
	if e.Stored[catalog.ResourceRelic] != 1 {
		t.Errorf("stored %v, carrying %v", e.Stored, e.Haul)
	}
}

func TestTheDeadAreRemembered(t *testing.T) {
	const id = "core-0-p0"
	w, ps, _ := crewWorld(t, id)
	land(t, w, ps, id, nil)
	dead := ps.Expedition.Crew[0]
	ps.Expedition.Crew = ps.Expedition.Crew[1:]
	if err := w.finishGroundLocked(ps, planet.Result{Dead: []catalog.CrewMember{dead}}); err != nil {
		t.Fatal(err)
	}
	if ps.crewMember(dead.ID) != nil || len(ps.Crew.Memorial) != 1 || !strings.HasPrefix(ps.Crew.Memorial[0], dead.Name) {
		t.Errorf("%+v", ps.Crew)
	}
}

func TestBadCrewCommandsAreRefused(t *testing.T) {
	const id = "core-0-p0"
	w, ps, _ := crewWorld(t, id)
	hex := landingOf(w, ps, id)
	for _, bad := range []map[string]any{
		{"crew": []int{1, 1}, "goal": "far"}, {"crew": []int{1, 2, 3, 4}, "goal": "far"}, {"crew": []int{99}, "goal": "far"},
		{"crew": []int{1}, "goal": "gold"}, {"crew": []int{1}, "goal": "far", "items": map[string]int{"camp": 99}},
		{"crew": []int{1}, "goal": "far", "items": map[string]int{"camp": -1}}, {"crew": []int{1}, "goal": "far", "items": map[string]int{"tank": 1}},
	} {
		bad["type"], bad["planetId"], bad["hex"] = "START_EXPEDITION", id, hex
		if try(w, "worker", bad) == nil {
			t.Errorf("%v was allowed", bad)
		}
	}
	land(t, w, ps, id, nil)
	for _, bad := range []map[string]any{
		{"type": "USE_ITEM", "item": "camp"}, {"type": "USE_ITEM"}, {"type": "MOVE_CREW", "hex": 4}, {"type": "MOVE_LANDER"},
		{"type": "HIRE_CREW", "crewId": 1}, {"type": "DISMISS_CREW", "crewId": -1}, {"type": "RESOLVE_SITE", "choice": 0},
	} {
		if try(w, "worker", bad) == nil {
			t.Errorf("%v was allowed", bad)
		}
	}
	if ps.Expedition == nil || len(ps.Expedition.Crew) != 3 {
		t.Error("a refused command changed the trip")
	}
}
