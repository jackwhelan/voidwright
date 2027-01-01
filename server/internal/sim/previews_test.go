package sim

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// What trips and workshop jobs really cost, and when they are refused, next to what the client knew
// beforehand. tests/previews.test.ts holds the client's previews to it.
type recordedPreview struct {
	Name     string         `json:"name"`
	Kind     string         `json:"kind"` // jump, road or job
	Snapshot any            `json:"snapshot"`
	Command  map[string]any `json:"command"`
	Refused  bool           `json:"refused"`
	// What it took, if it was not refused.
	Credits int64                      `json:"credits"`
	Fuel    float64                    `json:"fuel"` // left in the tank
	Goods   map[catalog.ResourceID]int `json:"goods"`
	Seconds float64                    `json:"seconds"` // of a job
}

func TestRecordedPreviews(t *testing.T) {
	t.Parallel() // long, and only reads the rules
	var got []recordedPreview
	// try plays one case and returns what it took.
	try := func(name, kind, command string, setUp func(t *testing.T) (*World, *PlayerSession), change func(*PlayerSession)) recordedPreview {
		t.Helper()
		p := recordedPreview{Name: name, Kind: kind, Goods: map[catalog.ResourceID]int{}}
		t.Run(name, func(t *testing.T) { // so that each world closes its database before the next
			w, ps := setUp(t)
			if change != nil {
				change(ps)
			}
			w.now = func() time.Time { return time.UnixMilli(1000 * int64(catalog.Planets.Rules.SiteDays) * 86_400_000) }
			snap, err := w.BuildSnapshot(ps.ID)
			if err != nil {
				t.Fatal(err)
			}
			snap.KnownStars, snap.Clusters = nil, nil
			p.Snapshot = withoutTimes(snap)
			if err := json.Unmarshal([]byte(command), &p.Command); err != nil {
				t.Fatal(err)
			}
			credits, before := ps.Player.Credits, map[catalog.ResourceID]int{}
			for _, id := range catalog.ResourceOrder {
				before[id] = ps.Player.Cargo[id]
			}
			if cerr := w.Dispatch(ps.ID, []byte(command)); cerr != nil {
				p.Refused = true
				return
			}
			if kind == "job" {
				p.Seconds = ps.Jobs[len(ps.Jobs)-1].Seconds
			} else {
				untilStop(t, w, ps, p.Command["targetSystemId"].(string))
			}
			p.Credits, p.Fuel = credits-ps.Player.Credits, ps.Player.Fuel
			for _, id := range catalog.ResourceOrder {
				if n := before[id] - ps.Player.Cargo[id]; n != 0 {
					p.Goods[id] = n
				}
			}
		})
		got = append(got, p)
		return p
	}
	// edges plays a case with plenty, with exactly what it took, and with one less of each thing.
	edges := func(name, kind, command string, setUp func(t *testing.T) (*World, *PlayerSession)) {
		t.Helper()
		var tank float64
		took := try(name, kind, command, setUp, func(ps *PlayerSession) { tank = ps.Player.Fuel })
		if took.Refused {
			t.Fatalf("%s: refused with plenty", name)
		}
		exactly := func(ps *PlayerSession) {
			ps.Player.Credits = took.Credits
			for id, n := range took.Goods {
				ps.Player.Cargo[id] = n
			}
			if kind == "jump" {
				ps.Player.Fuel = tank - took.Fuel
			}
		}
		less := func(what string, change func(*PlayerSession)) {
			if !try(name+", "+what, kind, command, setUp, func(ps *PlayerSession) { exactly(ps); change(ps) }).Refused {
				t.Errorf("%s: not refused with %s", name, what)
			}
		}
		if try(name+", just enough", kind, command, setUp, exactly).Refused {
			t.Errorf("%s: refused with just enough", name)
		}
		if took.Credits > 0 {
			less("one credit short", func(ps *PlayerSession) { ps.Player.Credits-- })
		}
		if kind == "jump" {
			less("one unit of fuel short", func(ps *PlayerSession) { ps.Player.Fuel-- })
		}
		for _, id := range catalog.ResourceOrder {
			if took.Goods[id] > 0 {
				less("one "+string(id)+" short", func(ps *PlayerSession) { ps.Player.Cargo[id]-- })
			}
		}
	}

	// Trips. The first relay takes 100 cr and the second 40, and a third 7.
	trip := func(tank float64) func(t *testing.T) (*World, *PlayerSession) {
		return func(t *testing.T) (*World, *PlayerSession) {
			w, ps := roadWorld(t)
			ps.Player.Credits, ps.Player.Fuel = 50_000, tank
			ps.Player.Cargo = map[catalog.ResourceID]int{catalog.ResourceDeuterium: 20}
			return w, ps
		}
	}
	jump := `{"type":"JUMP_SYSTEM","targetSystemId":"` + relaySysB + `"}`
	edges("one relay", "jump", jump, trip(60))
	edges("without a relay", "jump", jump, func(t *testing.T) (*World, *PlayerSession) {
		w, ps := trip(60)(t)
		w.sharedStructures = nil
		return w, ps
	})
	edges("one end of your own", "jump", jump, func(t *testing.T) (*World, *PlayerSession) {
		w, ps := trip(60)(t)
		relay(w, "own", frontierSys, ps.ID, 0)
		return w, ps
	})
	edges("two relays", "road", road+`}`, trip(60))
	edges("two relays, buying fuel", "road", road+`,"fuelFrom":"credits"}`, trip(0))
	edges("two relays, burning ice", "road", road+`,"fuelFrom":"deuterium"}`, trip(0))
	edges("two relays, buying part of the fuel", "road", road+`,"fuelFrom":"credits"}`, trip(2.5))
	try("two relays with an empty tank", "road", road+`}`, trip(0), nil)

	// Workshops.
	shop := func(owner string, tax float64, tiles ...catalog.GridTileType) func(t *testing.T) (*World, *PlayerSession) {
		return func(t *testing.T) (*World, *PlayerSession) {
			w := newContractWorld(t)
			ps := w.players["worker"]
			id := "forge"
			grid := map[string]catalog.GridTileType{"2,2": catalog.TileCore}
			for i, tile := range tiles {
				grid[[]string{"2,1", "1,2"}[i]] = tile
			}
			w.sharedStructures = append(w.sharedStructures, catalog.SharedModularStructure{OwnerID: owner, AccessMode: catalog.AccessPublic,
				ModularStructure: catalog.ModularStructure{ID: id, SystemID: "core-1", HasMarket: true, MarketTaxPercent: tax, Grid: grid, Storage: map[catalog.ResourceID]int{}}})
			if ps.CurrentSystemID = "core-1"; owner == "" {
				ps.CurrentSystemID, id = catalog.CoreHomeSystemID, cradleDock
			}
			ps.Player.DockedStationID, ps.Player.Credits = &id, 50_000
			ps.UnlockedResearch = []catalog.ResearchID{"basic_refining", "component_assembly"}
			ps.Player.Cargo = map[catalog.ResourceID]int{catalog.ResourceFerrite: 60, catalog.ResourceCarbon: 30, catalog.ResourceSilicate: 30, "plate": 3, "glass": 1}
			return w, ps
		}
	}
	simple := `{"type":"START_JOB","makes":"plate","count":3,"deep":false}`
	edges("plates at your own station", "job", simple, shop("worker", 10, catalog.TileRefinery))
	edges("plates at another pilot's station, with tax", "job", simple, shop("issuer", 7, catalog.TileRefinery))
	edges("plates at Cradle", "job", simple, shop("", 0))
	try("no refinery", "job", simple, shop("issuer", 0, catalog.TileAssembly), nil)
	try("a full line", "job", simple, shop("", 0), func(ps *PlayerSession) {
		for i := range catalog.Rules.Production.LineSize {
			ps.Jobs = append(ps.Jobs, catalog.ProductionJob{ID: i + 1, Makes: "plate", Count: 1, Place: cradleDock, SystemID: catalog.CoreHomeSystemID, Seconds: 99, SecLeft: 99})
		}
	})
	deep := `{"type":"START_JOB","makes":"hull_frame","count":2,"deep":true}`
	edges("parts that are short, at Cradle", "job", deep, shop("", 0))
	edges("parts that are short, at another pilot's station", "job", deep, shop("issuer", 5, catalog.TileRefinery, catalog.TileAssembly))
	try("parts that are short, without their research", "job", deep, shop("", 0), func(ps *PlayerSession) {
		ps.UnlockedResearch = []catalog.ResearchID{"component_assembly"}
	})

	const path = "testdata/previews.json"
	if *update {
		raw, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(raw, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	var want any
	readTestdata(t, "previews.json", &want)
	diffJSON(t, "", toJSON(got), want)
}
