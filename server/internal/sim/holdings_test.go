package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

// addColony gives a pilot a colony on the first planet of a system where they have none.
func addColony(tb testing.TB, w *World, playerID, sysID string) *catalog.OutpostState {
	tb.Helper()
	ps := w.players[playerID]
	for _, pl := range w.ensureSystem(sysID).State.Planets {
		if ps.outpostOn(pl.ID) != nil {
			continue
		}
		hex := 0
		op := catalog.OutpostState{ID: fmt.Sprintf("outpost-%d", ps.NextOutpostID), PlanetID: pl.ID, PlanetName: pl.Name, SystemID: sysID,
			Tier: catalog.OutpostTierColony, Hex: &hex, PrimaryResource: pl.PrimaryResource, SecondaryResource: pl.SecondaryResource,
			Richness: 1, ExtractorLevel: 1, Population: 60, Storage: map[catalog.ResourceID]int{}, StorageCapacity: 500}
		ps.NextOutpostID++
		d := w.planetLocked(pl.ID)
		planet.InitOutpost(&op, d.profile)
		planet.ScheduleEvent(&op, d.profile)
		ps.Outposts = append(ps.Outposts, op)
		w.settleLocked(pl.ID, ps)
		return &ps.Outposts[len(ps.Outposts)-1]
	}
	tb.Fatalf("no free planet in %s", sysID)
	return nil
}

func (ps *PlayerSession) outpostOn(planetID string) *catalog.OutpostState {
	for i := range ps.Outposts {
		if ps.Outposts[i].PlanetID == planetID {
			return &ps.Outposts[i]
		}
	}
	return nil
}

// partStore counts the rows it is asked to write.
type partStore struct {
	store.Store
	wrote []string
	fail  bool
}

func (s *partStore) Atomically(ctx context.Context, fn func(store.Store) error) error {
	return s.Store.Atomically(ctx, func(tx store.Store) error {
		in := &partStore{Store: tx, fail: s.fail}
		err := fn(in)
		s.wrote = append(s.wrote, in.wrote...)
		return err
	})
}

func (s *partStore) SavePlayerState(ctx context.Context, id, sys, js, transit string, at int64, parts ...store.PlayerPart) error {
	if s.fail {
		return context.DeadlineExceeded
	}
	for _, p := range parts {
		s.wrote = append(s.wrote, p.Kind)
	}
	return s.Store.SavePlayerState(ctx, id, sys, js, transit, at, parts...)
}

func partWorld(t *testing.T, open func() store.Store) (*World, *partStore) {
	t.Helper()
	st := &partStore{Store: open()}
	w, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	return w, st
}

func TestHoldingsAreSavedInTheirOwnRows(t *testing.T) {
	open := storetest.New(t)
	w, st := partWorld(t, open)
	ctx := context.Background()
	js, _ := w.RegisterNewPlayer("p", "Pilot")
	if err := st.CreatePlayer(ctx, store.PlayerRecord{ID: "p", Callsign: "Pilot", CurrentSystemID: "core-0", StateJSON: js}); err != nil {
		t.Fatal(err)
	}
	ps := w.players["p"]
	save := func() []string {
		w.WaitForSaves() // a new world saves itself
		st.wrote = nil
		w.savePlayerLocked(ctx, ps)
		w.WaitForSaves()
		return st.wrote
	}
	for range 11 { // so that "outpost-10" must sort after "outpost-2"
		for _, sys := range []string{"core-0", "core-1", "core-2", "core-3", "core-4", "core-5"} {
			if len(ps.Outposts) < 11 && ps.freePlanet(w, sys) {
				addColony(t, w, "p", sys)
			}
		}
	}
	n := len(ps.Outposts)
	ground := ps.Outposts[0].PlanetID
	w.groundLocked(ps, ground, true)
	if got := save(); len(got) != n+1 {
		t.Fatalf("the first save wrote %v, want %d outposts and one planet", got, n)
	}
	if got := save(); len(got) != 0 {
		t.Fatalf("saving again wrote %v", got)
	}
	ps.Outposts[3].Storage[catalog.ResourceFerrite] = 7
	if got := save(); !reflect.DeepEqual(got, []string{store.PartOutpost}) {
		t.Fatalf("one change wrote %v", got)
	}

	// The save after one that fails makes up for it, also for what has gone since.
	ps.Outposts[2].Storage[catalog.ResourceFerrite] = 9
	st.fail = true
	ps.Outposts = ps.Outposts[:n-1]
	save()
	st.fail = false
	w.FlushAll()
	want, _ := json.Marshal(ps.Outposts)
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	w, st = partWorld(t, open)
	ps = w.players["p"]
	if got, _ := json.Marshal(ps.Outposts); string(got) != string(want) {
		t.Fatalf("after a restart the outposts are\n%s\nwant\n%s", got, want)
	}
	if ps.PlanetRecords[ground] == nil {
		t.Fatal("explored ground is lost")
	}
	if len(w.settlementsLocked(ps.Outposts[1].PlanetID)) != 1 {
		t.Fatal("nobody seems to live on a settled planet after a restart")
	}
	if got := save(); len(got) != 0 {
		t.Fatalf("the first save after a restart wrote %v", got)
	}

	planetID := ps.Outposts[1].PlanetID
	if err := w.DeletePlayer(ctx, "p", "Pilot"); err != nil {
		t.Fatal(err)
	}
	if parts, err := st.LoadPlayerParts(ctx); err != nil || len(parts) != 0 {
		t.Fatalf("%d rows are left of a deleted player (%v)", len(parts), err)
	}
	if len(w.settlementsLocked(planetID)) != 0 {
		t.Fatal("a deleted player still has a colony")
	}
	_ = st.Close()
}

func TestOneUnreadablePartLocksOutOnlyItsPlayer(t *testing.T) {
	open := storetest.New(t)
	w, st := partWorld(t, open)
	ctx := context.Background()
	for _, id := range []string{"p", "q"} {
		js, _ := w.RegisterNewPlayer(id, id)
		if err := st.CreatePlayer(ctx, store.PlayerRecord{ID: id, Callsign: id, CurrentSystemID: "core-0", StateJSON: js}); err != nil {
			t.Fatal(err)
		}
		addColony(t, w, id, "core-0")
	}
	w.FlushAll()
	js, _, _ := w.marshalPlayerState(w.players["p"])
	if err := st.SavePlayerState(ctx, "p", "core-0", js, "", 1, store.PlayerPart{Kind: store.PartOutpost, ID: "outpost-1", JSON: "{bad"}); err != nil {
		t.Fatal(err)
	}
	_ = st.Close()
	w, st = partWorld(t, open)
	defer st.Close()
	if w.HasPlayer("p") || !w.HasPlayer("q") {
		t.Fatal("only the pilot whose save is broken should be locked out")
	}
}

func (ps *PlayerSession) freePlanet(w *World, sysID string) bool {
	for _, pl := range w.ensureSystem(sysID).State.Planets {
		if ps.outpostOn(pl.ID) == nil {
			return true
		}
	}
	return false
}

// Saves from before there were rows hold everything in one record.
func TestOldSavesMoveToRows(t *testing.T) {
	open := storetest.New(t)
	w, st := partWorld(t, open)
	ctx := context.Background()
	js, _ := w.RegisterNewPlayer("p", "Pilot")
	op := addColony(t, w, "p", "core-0")
	w.groundLocked(w.players["p"], op.PlanetID, true)
	var old map[string]any
	_ = json.Unmarshal([]byte(js), &old)
	old["outposts"], old["planetRecords"] = w.players["p"].Outposts, w.players["p"].PlanetRecords
	oldJS, _ := json.Marshal(old)
	want, _ := json.Marshal(op)
	if err := st.CreatePlayer(ctx, store.PlayerRecord{ID: "p", Callsign: "Pilot", CurrentSystemID: "core-0", StateJSON: string(oldJS)}); err != nil {
		t.Fatal(err)
	}
	w.WaitForSaves()
	_ = st.Close()
	for range 2 {
		w, st = partWorld(t, open)
		ps := w.players["p"]
		if got, _ := json.Marshal(ps.Outposts); string(got) != "["+string(want)+"]" || ps.PlanetRecords[op.PlanetID] == nil {
			t.Fatalf("outposts are %s, want %s", got, want)
		}
		w.FlushAll()
		rec, err := st.GetPlayerByID(ctx, "p")
		if err != nil || strings.Contains(rec.StateJSON, `"outposts"`) || strings.Contains(rec.StateJSON, `"planetRecords"`) {
			t.Fatalf("the player's record still holds them: %v %v", rec, err)
		}
		_ = st.Close()
	}
}

// However steps fall, everyone's production runs for as long as the game does.
func TestMacroTurnsKeepTime(t *testing.T) {
	w := crowd(t, 40)
	rng := rand.New(rand.NewSource(3))
	ran := map[string]float64{}
	busiest := 0
	for w.simTime < 60 {
		before := map[string]float64{}
		for id, ps := range w.players {
			before[id] = ps.macroAt
		}
		w.Step([]float64{0.05, 0.05, 0.05, 0.2}[rng.Intn(4)])
		n := 0
		for id, ps := range w.players {
			if ps.macroAt != before[id] {
				ran[id] += ps.macroAt - before[id]
				n++
			}
		}
		busiest = max(busiest, n)
	}
	for id := range w.players {
		if ran[id] < w.simTime-1.21 || ran[id] > w.simTime {
			t.Fatalf("%s produced for %.2f s of %.2f", id, ran[id], w.simTime)
		}
	}
	if busiest > 25 {
		t.Fatalf("%d of %d pilots took their turn in one step", busiest, len(w.players))
	}
}

func TestSurfaceChangesRebuildTheView(t *testing.T) {
	w := crowd(t, 1)
	ps := w.players["pilot-0"]
	ps.UnlockedResearch = append(ps.UnlockedResearch, catalog.ResearchSurveyProbes)
	id := w.ensureSystem("core-0").State.Planets[0].ID
	var view *catalog.SurfaceView
	biggest := 0
	w.SetBroadcast(func(ev BroadcastEvent) {
		js, _ := json.Marshal(ev.Payload)
		switch ev.Type {
		case "surface":
			view = &catalog.SurfaceView{}
			_ = json.Unmarshal(js, view)
		case "surface_change":
			var c catalog.SurfaceChange
			_ = json.Unmarshal(js, &c)
			if c.Rev != view.Rev+1 || c.PlanetID != view.PlanetID {
				t.Fatalf("change %d follows view %d", c.Rev, view.Rev)
			}
			known, tiles := []byte(view.Known), []byte(view.Tiles)
			for _, h := range c.Hexes {
				known[h.Hex], tiles[h.Hex] = h.Known[0], h.Tile[0]
				delete(view.Features, h.Hex)
				if h.Feature != nil {
					view.Features[h.Hex] = *h.Feature
				}
			}
			view.Known, view.Tiles, view.Passes, view.Epoch, view.Settlements, view.Rev = string(known), string(tiles), c.Passes, c.Epoch, c.Settlements, c.Rev
			if len(c.Regions) > 0 {
				view.Regions, view.RegionOf = c.Regions, c.RegionOf
			}
			if ps.Expedition != nil {
				biggest = max(biggest, len(js))
			}
		}
	})
	send := func(format string, args ...any) {
		t.Helper()
		if err := w.Dispatch("pilot-0", fmt.Appendf(nil, format, args...)); err != nil {
			t.Fatalf("%s: %v", format, err)
		}
		want, _ := json.Marshal(ps.views[0].sent)
		if got, _ := json.Marshal(view); string(got) != string(want) {
			t.Fatalf("after %s the client has\n%s\nwant\n%s", format, got, want)
		}
	}
	send(`{"type":"VIEW_PLANET","planetId":%q}`, id)
	send(`{"type":"SURVEY_PLANET","planetId":%q}`, id)
	send(`{"type":"SURVEY_PLANET","planetId":%q,"focus":"terrain","sector":0}`, id)
	send(`{"type":"SURVEY_PLANET","planetId":%q,"focus":"signals","sector":0}`, id)
	d := w.planetLocked(id)
	land := 0
	for catalog.TerrainByChar[w.surfaceLocked(d).Terrain[land]].Rough != "L" {
		land++
	}
	send(`{"type":"START_EXPEDITION","planetId":%q,"hex":%d}`, id, land)
	for range 4 {
		if e := ps.Expedition; e != nil && e.Site == nil {
			for _, h := range planet.Neighbors(e.Hex, w.surfaceLocked(d).Width, w.surfaceLocked(d).Height, true) {
				if catalog.TerrainByChar[w.surfaceLocked(d).Terrain[h]].Cost <= e.Power {
					send(`{"type":"MOVE_ROVER","hex":%d}`, h)
					break
				}
			}
		}
	}
	if biggest == 0 || biggest > 2048 {
		t.Fatalf("a rover step sent %d bytes, want under 2 KB", biggest)
	}
	send(`{"type":"VIEW_PLANET","planetId":%q}`, id)
}
