package sim

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
)

// city grows a colony to a full City in the home system, and finds room there for a grand project.
func city(t *testing.T) (*World, *PlayerSession, *catalog.OutpostState, int) {
	t.Helper()
	w, ps := holder(t, 0, 0)
	for range catalog.Town.Stages {
		if err := w.UseTestTool("p", ToolColony); err != nil {
			t.Fatal(err)
		}
	}
	op := &ps.Outposts[0]
	op.NextEventSec = 1e9
	hex := planet.ProjectSpot(op, w.surfaceLocked(w.planetLocked(op.PlanetID)), w.othersOnLocked(op))
	if hex < 0 {
		t.Fatal("no room for a grand project")
	}
	ps.Player.Credits = 1e6
	ps.Player.Cargo = map[catalog.ResourceID]int{}
	return w, ps, op, hex
}

func send(w *World, id, format string, args ...any) error {
	if err := w.Dispatch(id, fmt.Appendf(nil, format, args...)); err != nil {
		return err
	}
	return nil
}

func begin(t *testing.T, w *World, op *catalog.OutpostState, kind string, hex int) {
	t.Helper()
	if err := send(w, "p", `{"type":"START_PROJECT","outpostId":%q,"kind":%q,"hex":%d}`, op.ID, kind, hex); err != nil {
		t.Fatal(err)
	}
}

func finish(t *testing.T, w *World, op *catalog.OutpostState, kind string, hex int) {
	t.Helper()
	op.Project = &catalog.Project{Kind: kind, Hex: hex}
	w.finishProjectLocked(w.players["p"], op, w.players["p"])
}

func TestGrandProjectIsPaidForBitByBit(t *testing.T) {
	w, ps, op, hex := city(t)
	def := catalog.ProjectsByID["deep_core"]
	home := func(ps *PlayerSession) map[catalog.ResourceID]int { return ps.Warehouses[op.SystemID] }
	op.Stage--
	if send(w, "p", `{"type":"START_PROJECT","outpostId":%q,"kind":"deep_core","hex":%d}`, op.ID, hex) == nil {
		t.Fatal("begun in a Town")
	}
	op.Stage++
	begin(t, w, op, "deep_core", hex)
	if ps.Player.Credits != 1e6 {
		t.Error("beginning cost something")
	}
	if send(w, "p", `{"type":"START_PROJECT","outpostId":%q,"kind":"university","hex":%d}`, op.ID, hex) == nil {
		t.Error("two in one city")
	}
	for _, h := range append(planet.Neighbors(hex, w.surfaceLocked(w.planetLocked(op.PlanetID)).Width, 1000, true), hex) {
		if send(w, "p", `{"type":"BUILD_ROAD","outpostId":%q,"hex":%d}`, op.ID, h) == nil {
			t.Errorf("a road was built through it at %d", h)
		}
	}
	give := func(id, more string) error {
		return send(w, id, `{"type":"GIVE_TO_PROJECT","planetId":%q,"hex":%d%s}`, op.PlanetID, *op.Hex, more)
	}
	ps.Player.Cargo["alloy"] = 30
	ps.addToWarehouse(op.SystemID, "alloy", 200)
	if err := give("p", `,"resourceId":"alloy","units":50`); err != nil || op.Project.Given["alloy"] != 50 || ps.Player.Cargo["alloy"] != 0 || home(ps)["alloy"] != 180 {
		t.Fatalf("%v: gave %v, left %v and %v", err, op.Project.Given, ps.Player.Cargo, home(ps))
	}
	if give("p", `,"resourceId":"ferrite"`) == nil || give("p", `,"credits":-5`) == nil {
		t.Error("took what it does not need")
	}
	if err := give("p", `,"credits":120000`); err != nil || ps.Player.Credits != 88e4 || op.Project.Level() != 2 {
		t.Fatalf("%v: %d credits left, level %d", err, ps.Player.Credits, op.Project.Level())
	}

	// A friend brings goods, but can't pay credits.
	if _, err := w.RegisterNewPlayer("q", "Friend"); err != nil {
		t.Fatal(err)
	}
	q := w.players["q"]
	q.CurrentSystemID = op.SystemID
	q.Player.Credits = 1e6
	for rid, n := range def.Goods {
		q.addToWarehouse(op.SystemID, rid, n)
	}
	if give("q", `,"credits":5`) == nil {
		t.Error("a friend paid credits")
	}
	q.CurrentSystemID = "core-1"
	if give("q", "") == nil {
		t.Error("given from another system")
	}
	q.CurrentSystemID = op.SystemID
	if err := give("q", ""); err != nil || home(q)["alloy"] != 50 || home(q)["heavy_frame"] != 0 {
		t.Fatalf("%v: the friend has %v left", err, home(q))
	}
	if op.Project.Done || len(op.Project.View().Helpers) != 2 {
		t.Fatalf("too early: %+v", op.Project)
	}
	if err := give("p", `,"credits":900000`); err != nil || ps.Player.Credits != 1e6-150000 || !op.Project.Done {
		t.Fatalf("%v: %d credits left, %+v", err, ps.Player.Credits, op.Project)
	}
	if give("p", `,"credits":1`) == nil {
		t.Error("more was taken for a finished one")
	}
	if town := w.planetInfoLocked(q, w.ensureSystem(op.SystemID))[op.PlanetID].Towns[0]; town.Project != "deep_core" {
		t.Errorf("from orbit: %+v", town)
	}
	view := outpostView(op)
	if view.Project.Helpers != nil || op.Project.Helpers == nil {
		t.Error("the IDs of helpers are sent, or lost")
	}

	// Who is deleted leaves no name.
	w.forgetProjectHelperLocked("q")
	if got := op.Project.View().Helpers; got[0] != "Pilot" || got[1] == "Friend" {
		t.Errorf("helpers %v", got)
	}

	// Taken down, half of it is back.
	if err := send(w, "p", `{"type":"CANCEL_PROJECT","outpostId":%q}`, op.ID); err != nil || op.Project != nil || ps.Player.Credits != 1e6-75000 || home(ps)["heavy_frame"] != 45 {
		t.Fatalf("%v: %d credits, %v", err, ps.Player.Credits, home(ps))
	}
}

func TestWhatGrandProjectsDo(t *testing.T) {
	w, ps, op, hex := city(t)
	s := w.surfaceLocked(w.planetLocked(op.PlanetID))
	plain := *op

	finish(t, w, op, "great_dome", hex)
	if got := op.Works.Homes - plain.Works.Homes; got != 1500 {
		t.Errorf("a dome has %d homes", got)
	}
	op.Works.Homes = 9000
	if got := planet.PopulationCap(op); got != 6500 {
		t.Errorf("a city with a dome holds %v", got)
	}
	op.Morale = 5
	planet.StepColony(op, w.planetLocked(op.PlanetID).profile, w.planetLocked(op.PlanetID).body, 1)
	if op.Morale != 60 {
		t.Errorf("morale under a dome is %v", op.Morale)
	}

	finish(t, w, op, "deep_core", hex)
	for rid, n := range plain.Works.Mines {
		if got := op.Works.Mines[rid] / n; got < 1.099 || got > 1.101 {
			t.Errorf("mines dig %v times as much", got)
		}
	}
	mines := func(n int) string {
		c := *op
		c.Buildings = nil
		for _, h := range planet.Within(*op.Hex, 4, s.Width, s.Height) {
			if len(c.Buildings) < n && planet.CheckSpot(&c, s, nil, h) == "" {
				c.Buildings = append(c.Buildings, catalog.Building{Hex: h, Kind: "mine", Level: 1})
				old, had := s.Deposits[h]
				s.Deposits[h] = catalog.Deposit{ResourceID: ferrite, Size: 1}
				defer func() {
					if delete(s.Deposits, h); had {
						s.Deposits[h] = old
					}
				}()
			}
		}
		return planet.TryTown(&c, s)
	}
	if why := mines(5); strings.Contains(why, "can have") {
		t.Errorf("five mines: %s", why)
	}
	if why := mines(6); !strings.Contains(why, "5 mines") {
		t.Errorf("six mines: %s", why)
	}

	finish(t, w, op, "university", hex)
	if op.Works.Data != plain.Works.Data*2 || schooling(ps) != 0.25 {
		t.Errorf("a university: %v data, %v faster", op.Works.Data, schooling(ps))
	}

	finish(t, w, op, "aegis_spire", hex)
	if projectCover(ps)[op.SystemID] != 3 {
		t.Error("a spire covers nothing")
	}
	if got := w.defencePointsLocked(ps)[op.SystemID] - 3*op.DefenseLevel; got != 6 {
		t.Errorf("a spire is worth %d points against raids", got)
	}

	size := ps.warehouseSize(op.SystemID)
	finish(t, w, op, "space_elevator", hex)
	if got := ps.warehouseSize(op.SystemID) - size; got != 10000 {
		t.Errorf("an elevator adds %v m³", got)
	}
	keep := planet.Reserve(op, "food")
	op.Storage = map[catalog.ResourceID]int{"ferrite": 70, "food": keep + 5, "maintenance_parts": 9}
	w.liftGoodsLocked(ps, op, liftEverySec)
	if here := ps.Warehouses[op.SystemID]; here["ferrite"] != 70 || here["food"] != 5 || op.Storage["food"] != keep || op.Storage["maintenance_parts"] != 9 {
		t.Errorf("up %v, left %v", here, op.Storage)
	}
	ps.addToWarehouse(op.SystemID, "ferrite", 1e6)
	op.Storage["ferrite"] = 10
	if w.liftGoodsLocked(ps, op, liftEverySec); op.Storage["ferrite"] != 10 {
		t.Error("lifted into a full warehouse")
	}
}

// A project stays with a city that its owner loses, and comes back with it.
func TestGrandProjectOutlivesItsOwner(t *testing.T) {
	w, ps, op, hex := city(t)
	finish(t, w, op, "great_dome", hex)
	planetID := op.PlanetID
	op.Project.Helpers = []catalog.RelayHelper{{ID: "helper", Name: "Helper"}}
	l := w.releaseColonyLocked(ps, 0, ps.ID)
	if w.renameProjectHelperLocked("helper", "helper", "Pilot-1"); l.Colony.Project.Helpers[0].Name != "Pilot-1" {
		t.Error("a helper keeps a name that was taken away")
	}
	w.townsDirty = false
	if w.forgetProjectHelperLocked("helper"); !w.townsDirty || l.Colony.Project.Helpers[0].ID != "" {
		t.Error("a helper who left is still saved with the town")
	}
	seen := w.settlementsLocked(planetID)
	if len(seen) != 1 || seen[0].Project == nil || !seen[0].Project.Done {
		t.Fatalf("after a revolt: %+v", seen)
	}
	w.rejoinLocked(ps, l)
	if got := ps.Outposts[0].Project; got == nil || got.Kind != "great_dome" || ps.Outposts[0].Works.Homes < 1500 {
		t.Errorf("won back with %+v", got)
	}
}

func TestNobodySettlesOnAProject(t *testing.T) {
	w, _, op, hex := city(t)
	finish(t, w, op, "university", hex)
	s := w.surfaceLocked(w.planetLocked(op.PlanetID))
	for _, h := range append(planet.Neighbors(hex, s.Width, s.Height, true), hex) {
		if !planet.Occupied(op, h, s.Width) {
			t.Errorf("hex %d counts as free", h)
		}
	}
	other := catalog.OutpostState{Stage: 1, Population: 200}
	if planet.BuildNPCTown(&other, s, 0, []*catalog.OutpostState{op}) && planet.Occupied(op, *other.Hex, s.Width) {
		t.Error("an NPC colony stands on it")
	}
}

func TestProjectTestTool(t *testing.T) {
	w, ps := holder(t, 0, 0)
	if w.UseTestTool("p", ToolProject) == nil {
		t.Error("a project without a City")
	}
	w, ps, _, _ = city(t)
	for _, def := range append(catalog.Projects.Projects, catalog.Projects.Projects[0]) {
		if err := w.UseTestTool("p", ToolProject); err != nil {
			t.Fatal(err)
		}
		if p := ps.Outposts[0].Project; p.Kind != def.ID || !p.Done {
			t.Fatalf("got %+v, want %s", p, def.ID)
		}
	}
}

// Every world has room for a grand project beside a City that is built up.
func TestCitiesHaveRoomForAProject(t *testing.T) {
	w, _ := holder(t, 0, 0)
	cities, room := 0, 0
	for i := 0; i < 40; i++ {
		id := fmt.Sprintf("core-%d", i)
		if w.stars[id].ID == "" {
			break
		}
		for _, pl := range w.ensureSystem(id).State.Planets {
			s := w.surfaceLocked(w.planetLocked(pl.ID))
			op := catalog.OutpostState{Stage: 3, Population: 5000, BuildPercent: 100}
			if !planet.BuildNPCTown(&op, s, 0, nil) {
				continue
			}
			if cities++; planet.ProjectSpot(&op, s, nil) >= 0 {
				room++
			}
		}
	}
	t.Logf("%d of %d cities have room", room, cities)
	if cities == 0 || room*10 < cities*9 {
		t.Errorf("only %d of %d cities have room", room, cities)
	}
}
