package sim

import (
	"maps"
	"math/rand"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// scripted turns a pilot with a City into a scripted player who can make everything.
func scripted(t *testing.T) (*simulation, *simPlayer, *catalog.OutpostState) {
	t.Helper()
	w, ps, op, _ := city(t)
	w.PlaceNPCs()
	ps.AllCharted = true
	s := &simulation{w: w, refilled: map[string]int{}, rng: rand.New(rand.NewSource(1))}
	w.now = func() time.Time { return time.Unix(int64(s.now), 0) }
	b := &simPlayer{kind: simKinds["hauler"], ps: ps, scanned: map[string]bool{}, deepScanned: map[string]float64{},
		owed: map[string]float64{}, reached: map[string]float64{}, spent: map[string]float64{}}
	s.players = []*simPlayer{b}
	for id := range catalog.ResearchTree {
		if !hasResearch(ps, id) {
			ps.UnlockedResearch = append(ps.UnlockedResearch, id)
		}
	}
	b.dock()
	s.do(b, "BUY_HULL", map[string]any{"hullId": catalog.HullKestrel})
	for _, g := range expeditionKit {
		s.do(b, "BUY_MODULE", map[string]any{"moduleId": g.module})
	}
	s.do(b, "REFUEL", nil)
	ps.Player.Credits = 1e6
	return s, b, op
}

func TestScriptedPlayersPayForProjectsAndMonuments(t *testing.T) {
	s, b, op := scripted(t)
	if !s.giveToProject(b) || op.Project == nil || op.Project.Credits != catalog.Projects.Credits {
		t.Fatalf("project %+v", op.Project)
	}
	goods := catalog.ProjectsByID[op.Project.Kind].Goods
	for range 100 {
		if b.wish = s.projectWish(b, op); b.wish == nil {
			break
		}
		for rid, n := range b.wish.goods {
			b.ps.addToWarehouse(op.SystemID, rid, n)
		}
		b.dock()
		if !s.growTown(b) {
			t.Fatal("did not bring the goods")
		}
	}
	if !op.Project.Done || !maps.Equal(op.Project.Given, goods) {
		t.Fatalf("project %+v", op.Project)
	}

	before := b.ps.Player.Credits
	for i := range 2 { // at Cradle, and then somewhere else
		b.dock()
		s.do(b, "REFUEL", nil)
		s.raiseMonument(b) // starts to make the goods
		for rid, n := range catalog.MonumentsByID[b.statue].Goods {
			b.ps.addToWarehouse(catalog.CoreHomeSystemID, rid, n)
		}
		b.dock()
		if !s.raiseMonument(b) || len(b.ps.Monuments) != i+1 {
			t.Fatalf("%d monuments, wants %q", len(b.ps.Monuments), b.statue)
		}
	}
	if spent := before - b.ps.Player.Credits; spent < 2*catalog.Monuments.Credits || b.ps.Monuments[0].SystemID == b.ps.Monuments[1].SystemID {
		t.Fatalf("spent %d on %+v", spent, b.ps.Monuments)
	}

	b.statue, s.opts.Stop = "", true
	b.kind = simKinds["idle"]
	if s.showOff(b, true) || s.showOff(b, false) || s.dayTrips(b) {
		t.Fatal("bought something after they stopped")
	}
}

func TestScriptedPlayersTakeDayTrips(t *testing.T) {
	s, b, _ := scripted(t)
	for range 3 * 24 { // new jobs every day, and rest between trips
		b.dock()
		s.do(b, "REFUEL", nil)
		s.dayTrips(b)
		s.now += 3600
	}
	if b.ps.Haul.Record.Done == 0 || b.ps.Haul.Record.Missed > 0 {
		t.Errorf("jobs %+v", b.ps.Haul.Record)
	}
	if n := len(b.ps.Crew.Members); n < simCrew-1 || b.spent == nil || b.ps.Warehouses[catalog.CoreHomeSystemID][catalog.ResourceData]+b.ps.Player.Cargo[catalog.ResourceData] < 60 {
		t.Errorf("%d crew, warehouse %v, hold %v", n, b.ps.Warehouses[catalog.CoreHomeSystemID], b.ps.Player.Cargo)
	}
}

// A pilot who comes home to a full warehouse keeps some ore in the hold, and must still go for the rest.
func TestScriptedPlayersFetchOreWithSomeInTheHold(t *testing.T) {
	s, b, _ := scripted(t)
	b.ps.Player.Cargo = map[catalog.ResourceID]int{catalog.ResourceFerrite: 40}
	s.fetchOre(b, map[catalog.ResourceID]int{catalog.ResourceFerrite: 20})
	if n := b.ps.Player.Cargo[catalog.ResourceFerrite]; n != 60 {
		t.Fatalf("%d ferrite, not 60", n)
	}
}
