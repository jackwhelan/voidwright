package sim

import (
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
)

func npcTowns(w *World) map[string]catalog.OutpostState {
	out := map[string]catalog.OutpostState{}
	for sys := range w.npcColonies {
		w.ensureSystem(sys)
	}
	for _, list := range w.settlers {
		for _, ps := range list {
			if isNPC(ps.ID) {
				out[ps.Outposts[0].SystemID] = ps.Outposts[0]
			}
		}
	}
	return out
}

func TestNPCColonies(t *testing.T) {
	t.Parallel() // long, and only reads the rules
	for _, seed := range []uint32{42077, 1, 99} {
		place := func() *World {
			w, err := NewWorld(seed, 20, nil)
			if err != nil {
				t.Fatal(err)
			}
			w.PlaceNPCs()
			return w
		}
		w := place()
		var zones [6]int
		for zone, stars := range w.zonesLocked() {
			for _, s := range stars {
				if _, ok := w.npcColonies[s.ID]; ok {
					zones[zone]++
				}
			}
		}
		start := time.Now()
		var worst time.Duration
		for sys := range w.npcColonies {
			at := time.Now()
			w.ensureSystem(sys)
			worst = max(worst, time.Since(at))
		}
		towns := npcTowns(w)
		t.Logf("seed %d: %v by zone, %d built in %v, the slowest in %v", seed, zones, len(towns), time.Since(start), worst)
		if len(towns) < len(w.npcColonies)*95/100 {
			t.Errorf("only %d of %d found room", len(towns), len(w.npcColonies))
		}
		names := map[string]bool{}
		for _, c := range w.npcColonies {
			names[c.name] = true
		}
		if len(names) != len(w.npcColonies) {
			t.Error("two colonies share a name")
		}
		kinds := map[string]int{}
		for sys, op := range towns {
			d := w.planetLocked(op.PlanetID)
			ground := w.surfaceLocked(d)
			if why := planet.TryTown(&op, ground); why != "" {
				t.Errorf("%s: %s", sys, why)
			}
			if op.Population > planet.PopulationCap(&op) {
				t.Errorf("%s has %v people and homes for %v", sys, op.Population, planet.PopulationCap(&op))
			}
			if hazard := min(3, w.hazardLocked(sys)); int(op.Works.Hazard) < hazard || op.DefenseLevel < hazard {
				t.Errorf("%s at hazard %d has a shield of %v and turrets of %d", sys, hazard, op.Works.Hazard, op.DefenseLevel)
			}
			for _, b := range op.Buildings {
				kinds[b.Kind]++
			}
		}
		t.Log(kinds)
		if again := npcTowns(place()); !reflect.DeepEqual(again, towns) {
			t.Error("the colonies moved")
		}
	}
}

func TestNPCTurretsShoot(t *testing.T) {
	t.Parallel() // long, and only reads the rules
	w, _ := NewWorld(42077, 20, nil)
	w.PlaceNPCs()
	for sys, op := range npcTowns(w) {
		if op.DefenseLevel == 0 {
			continue
		}
		inst := w.ensureSystem(sys)
		for _, pl := range inst.State.Planets {
			if pl.ID != op.PlanetID {
				continue
			}
			dr := catalog.DroneEntity{ID: "d", Name: "Drone", Hull: 0.01, X: math.Cos(pl.OrbitAngle) * pl.OrbitRadius, Y: math.Sin(pl.OrbitAngle) * pl.OrbitRadius}
			for wrecks, by := range []map[string]float64{nil, {"a pilot": 5}} {
				dr.HitBy = by
				inst.State.Drones, inst.State.Wrecks = []catalog.DroneEntity{dr}, nil
				w.stepSystemDefensesLocked(inst, 1)
				if len(inst.State.Drones) != 0 || len(inst.State.Wrecks) != wrecks {
					t.Errorf("hit by %v: %d drones and %d wrecks", by, len(inst.State.Drones), len(inst.State.Wrecks))
				}
			}
		}
		return
	}
	t.Error("no colony has a turret")
}
