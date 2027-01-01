package sim

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
)

func try(w *World, who string, fields map[string]any) *CmdError {
	raw, _ := json.Marshal(fields)
	return w.Dispatch(who, raw)
}

func must(t *testing.T, w *World, who string, fields map[string]any) {
	t.Helper()
	if err := try(w, who, fields); err != nil {
		t.Fatalf("%v: %v", fields, err)
	}
}

func orbitPlanet(w *World, ps *PlayerSession, id string) {
	ps.CurrentSystemID, ps.Player.DockedStationID = id[:strings.LastIndex(id, "-p")], nil
	for _, p := range w.ensureSystem(ps.CurrentSystemID).State.Planets {
		if p.ID == id {
			ps.Player.X, ps.Player.Y = math.Cos(p.OrbitAngle)*p.OrbitRadius, math.Sin(p.OrbitAngle)*p.OrbitRadius
		}
	}
}

func TestSecretHidesTheGround(t *testing.T) {
	w := newContractWorld(t)
	const id = "core-0-p0"
	public := w.surfaceLocked(w.planetLocked(id)).Terrain
	w.SetSurfaceSecret("one")
	first := w.surfaceLocked(w.planetLocked(id)).Terrain
	w.SetSurfaceSecret("two")
	if second := w.surfaceLocked(w.planetLocked(id)).Terrain; first == public || first == second {
		t.Fatal("the ground must depend on the secret")
	}
	w.SetSurfaceSecret("one")
	if w.surfaceLocked(w.planetLocked(id)).Terrain != first {
		t.Fatal("the same secret must give the same ground")
	}

	var sent []BroadcastEvent
	w.broadcastFn = func(ev BroadcastEvent) { sent = append(sent, ev) }
	orbitPlanet(w, w.players["worker"], id)
	must(t, w, "worker", map[string]any{"type": "VIEW_PLANET", "planetId": id})
	must(t, w, "worker", map[string]any{"type": "SURVEY_PLANET", "planetId": id})
	last := sent[len(sent)-1]
	if last.Type != "surface_change" || !last.Recipients["worker"] || len(last.Recipients) != 1 {
		t.Fatalf("sent %+v", last)
	}
	view := w.players["worker"].views[0].sent
	for _, h := range last.Payload.(*catalog.SurfaceChange).Hexes {
		if !strings.Contains("LHW", h.Tile) || h.Feature != nil {
			t.Fatalf("a rough scan gave away %+v", h)
		}
	}
	if strings.Trim(view.Tiles, "LHW") != "" || len(view.Features) != 0 {
		t.Fatalf("a rough scan gave away %q and %v", view.Tiles, view.Features)
	}
	raw, _ := json.Marshal(w.planetInfoLocked(w.players["issuer"], w.ensureSystem("core-0")))
	if strings.Contains(string(raw), "seed") {
		t.Fatalf("planet info gives away the seed: %s", raw)
	}
}

func TestSettlementsShareAPlanet(t *testing.T) {
	w := newContractWorld(t)
	const id = "core-0-p0"
	d := w.planetLocked(id)
	buildable := func(ok func(hex int) bool) int {
		for h := range len(w.surfaceLocked(d).Terrain) {
			if catalog.TerrainByChar[w.surfaceLocked(d).Terrain[h]].Buildable && h != w.surfaceLocked(d).VaultHex && ok(h) {
				return h
			}
		}
		t.Fatal("no room")
		return -1
	}
	for _, who := range []string{"issuer", "worker"} {
		ps := w.players[who]
		ps.Player.Credits = 100_000
		ps.UnlockedResearch = append(ps.UnlockedResearch, catalog.ResearchOutpostAutomation, catalog.ResearchColonyHabitats)
		orbitPlanet(w, ps, id)
		must(t, w, who, map[string]any{"type": "DEPLOY_OUTPOST", "planetId": id})
		w.groundLocked(ps, id, true).Record.Known = strings.Repeat("O", len(w.surfaceLocked(d).Terrain)) // everything
	}
	least := catalog.Planets.Settlement.MinDistance
	first := buildable(func(int) bool { return true })
	near := buildable(func(h int) bool {
		n := planet.Distance(first, h, w.surfaceLocked(d).Width, true)
		return n > 0 && n < least
	})
	far := buildable(func(h int) bool { return planet.Distance(first, h, w.surfaceLocked(d).Width, true) >= least })
	found := func(who string, hex int) *CmdError {
		return try(w, who, map[string]any{"type": "FOUND_SETTLEMENT", "outpostId": w.players[who].Outposts[0].ID, "hex": hex})
	}
	if err := found("issuer", first); err != nil {
		t.Fatal(err)
	}
	if err := found("worker", near); err == nil {
		t.Fatal("two colonies must not be next to each other")
	}
	if err := found("worker", far); err != nil {
		t.Fatal(err)
	}
	if err := found("worker", far); err == nil {
		t.Fatal("a colony can only be founded once")
	}
	if n := len(w.settlementsLocked(id)); n != 2 {
		t.Fatalf("%d settlements", n)
	}
}

func TestVaultIsEmptiedForEveryone(t *testing.T) {
	w := newContractWorld(t)
	id := ""
	for _, st := range w.starList {
		if id != "" {
			break
		}
		if st.Security != catalog.SecurityDeepVoid {
			continue
		}
		for _, p := range w.ensureSystem(st.ID).State.Planets {
			if w.surfaceLocked(w.planetLocked(p.ID)).VaultHex >= 0 {
				id = p.ID
				break
			}
		}
	}
	d := w.planetLocked(id)
	for _, who := range []string{"issuer", "worker"} {
		ps := w.players[who]
		orbitPlanet(w, ps, id)
		must(t, w, who, map[string]any{"type": "SURVEY_PLANET", "planetId": id})
		vault := "vault"
		ps.Expedition = &catalog.Expedition{PlanetID: id, Landing: w.surfaceLocked(d).VaultHex, Hex: w.surfaceLocked(d).VaultHex, Power: 20, MaxPower: 30,
			Hull: 3, Haul: map[catalog.ResourceID]int{}, Site: &vault}
		must(t, w, who, map[string]any{"type": "RESOLVE_SITE", "choice": 0})
		v := ps.Expedition.Vault // put the rover beside the core
		core := strings.IndexByte(v.Tiles, 'X')
		for _, h := range planet.Neighbors(core, v.Width, v.Height, false) {
			if v.Tiles[h] == '.' {
				v.Hex = h
			}
		}
		if try(w, who, map[string]any{"type": "JUMP_SYSTEM", "targetSystemId": "core-0"}) == nil {
			t.Fatal("jumped away from the rover")
		}
	}
	core := map[string]any{"type": "VAULT_ACTION", "action": "move", "hex": strings.IndexByte(w.players["issuer"].Expedition.Vault.Tiles, 'X')}
	must(t, w, "issuer", core)
	if n := w.players["issuer"].Expedition.Haul[catalog.ResourceRelic]; n != 1 {
		t.Fatalf("%d relics", n)
	}
	core["hex"] = strings.IndexByte(w.players["worker"].Expedition.Vault.Tiles, 'X')
	must(t, w, "worker", core)
	if haul := w.players["worker"].Expedition.Haul; len(haul) != 0 {
		t.Fatalf("the second rover found %v", haul)
	}

	// A restart remembers the vault and the rover.
	w.FlushAll()
	w2, err := NewWorld(42077, 20, w.store.Store)
	if err != nil {
		t.Fatal(err)
	}
	if !w2.openedVaults[id] {
		t.Fatal("the vault filled up again")
	}
	ps := w2.players["issuer"]
	if ps == nil || ps.Expedition == nil || ps.Expedition.Haul[catalog.ResourceRelic] != 1 || ps.PlanetRecords[id] == nil {
		t.Fatalf("the expedition was lost: %+v", ps)
	}
	must(t, w2, "issuer", map[string]any{"type": "END_EXPEDITION"})
	if ps.Player.Cargo[catalog.ResourceRelic] == 0 || ps.Expedition != nil {
		t.Fatal("the haul did not come aboard")
	}
}

func TestBadPlanetCommandsAreRefused(t *testing.T) {
	w := newContractWorld(t)
	orbitPlanet(w, w.players["worker"], "core-0-p0")
	must(t, w, "worker", map[string]any{"type": "SURVEY_PLANET", "planetId": "core-0-p0"})
	for _, c := range []map[string]any{
		{"type": "SURVEY_PLANET", "planetId": "core-0-p0", "focus": "terrain", "sector": 9},
		{"type": "SURVEY_PLANET", "planetId": "core-0-p0", "focus": "secrets"},
		{"type": "SURVEY_PLANET", "planetId": "core-1-p0"},
		{"type": "START_EXPEDITION", "planetId": "core-0-p0", "hex": -5},
		{"type": "START_EXPEDITION", "planetId": "core-0-p0", "hex": 1 << 30},
		{"type": "START_EXPEDITION", "planetId": "core-0-p0", "hex": "x"},
		{"type": "MOVE_ROVER", "hex": 3},
		{"type": "VAULT_ACTION", "action": "move"},
		{"type": "FOUND_SETTLEMENT", "outpostId": "nope", "hex": 1},
		{"type": "RESOLVE_COLONY_EVENT", "outpostId": "nope", "choice": 0},
	} {
		if try(w, "worker", c) == nil {
			t.Errorf("%v was accepted", c)
		}
	}
	must(t, w, "worker", map[string]any{"type": "VIEW_PLANET", "planetId": "no-such-planet"})
}

func TestEachConnectionHasItsOwnPlanet(t *testing.T) {
	w := newContractWorld(t)
	const a, b = "core-0-p0", "core-0-p1"
	ps := w.players["worker"]
	ps.Online = true
	orbitPlanet(w, ps, a)
	var got []string // connection, type and planet of each message
	full := false
	w.broadcastFn = func(ev BroadcastEvent) {
		if !strings.HasPrefix(ev.Type, "surface") {
			return
		}
		if full {
			ev.Missed()
			return
		}
		js, _ := json.Marshal(ev.Payload)
		var p struct{ PlanetID string }
		_ = json.Unmarshal(js, &p)
		got = append(got, fmt.Sprintf("%d %s %s", ev.Conn, ev.Type, p.PlanetID))
	}
	send := func(conn int64, cmd string) {
		t.Helper()
		if err := w.DispatchFrom("worker", conn, []byte(cmd)); err != nil {
			t.Fatal(err)
		}
	}
	want := func(why string, msgs ...string) {
		t.Helper()
		if !slices.Equal(got, msgs) {
			t.Errorf("%s: sent %q, want %q", why, got, msgs)
		}
		got = nil
	}
	view := func(id string) string { return `{"type":"VIEW_PLANET","planetId":"` + id + `"}` }
	send(1, view(a))
	send(2, view(b))
	want("two planets", "1 surface "+a, "2 surface "+b)
	w.sendGroundLocked(a)
	want("a change on the first", "1 surface_change "+a)
	send(3, view(a))
	got = nil
	w.sendGroundLocked(a)
	want("two devices on one planet", "1 surface_change "+a, "3 surface_change "+a)
	send(2, `{"type":"VIEW_PLANET","planetId":null}`)
	w.CloseView("worker", 3)
	w.sendGroundLocked(b)
	w.sendGroundLocked(a)
	want("the others closed", "1 surface_change "+a)

	full = true
	w.sendGroundLocked(a)
	full = false
	w.showLooksLocked(ps)
	want("one went missing", "1 surface "+a)
	w.showLooksLocked(ps)
	want("nothing new")
}

// The ground of a planet leaves memory when nobody looks at it, and comes back the same.
func TestUnseenGroundIsDropped(t *testing.T) {
	w := marketWorld(t)
	now := time.Now()
	w.now = func() time.Time { return now }
	d := w.planetLocked(w.ensureSystem("core-0").State.Planets[0].ID)
	first := *w.surfaceLocked(d)
	sites := w.sitesLocked(d, 5)
	w.dropGroundLocked()
	if d.surface == nil {
		t.Fatal("dropped too early")
	}
	now = now.Add(groundKept + time.Second)
	w.dropGroundLocked()
	if d.surface != nil || d.sites != nil {
		t.Fatal("still in memory")
	}
	if !reflect.DeepEqual(first, *w.surfaceLocked(d)) || !reflect.DeepEqual(sites, w.sitesLocked(d, 5)) {
		t.Fatal("came back different")
	}
}
