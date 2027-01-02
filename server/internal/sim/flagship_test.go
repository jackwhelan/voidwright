package sim

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

func TestOneLeviathanAPilot(t *testing.T) {
	_, w, at := yardWorld(t)
	ps := w.players["p1"]
	p := &ps.Player
	ps.UnlockedResearch = append(ps.UnlockedResearch, "capital_keels")
	for i := range w.sharedStructures {
		if w.sharedStructures[i].ID == at.ID {
			w.sharedStructures[i].Grid["5,7"] = catalog.TileSlip
		}
	}
	refuse(t, w, "p1", `{"type":"LAY_KEEL","chassis":"leviathan"}`)
	ps.UnlockedResearch = append(ps.UnlockedResearch, "leviathan")
	for range 2 { // which have a limit of their own
		addShip(p, catalog.HullMonolith)
	}
	refuse(t, w, "p1", `{"type":"LAY_KEEL","chassis":"haven"}`)
	do(t, w, "p1", `{"type":"LAY_KEEL","chassis":"leviathan"}`)
	for id, n := range catalog.Hulls[catalog.HullLeviathan].Yard.Goods {
		ps.addToWarehouse("core-1", id, n)
	}
	do(t, w, "p1", `{"type":"GIVE_PARTS","siteId":1}`)
	_, _ = w.RegisterNewPlayer("far", "Far")
	far := w.players["far"]
	w.SetPlayerOnline("far", true)
	w.stepSitesLocked(ps, 240*3600-1)
	if p.ShipOf(catalog.HullLeviathan) != nil {
		t.Error("built in less than 10 days")
	}
	w.stepSitesLocked(ps, 2)
	if p.ShipOf(catalog.HullLeviathan) == nil {
		t.Fatal("not built after 10 days")
	}
	if !heard(far, "launched a Leviathan") {
		t.Error("nobody else heard of it")
	}
	refuse(t, w, "p1", `{"type":"LAY_KEEL","chassis":"leviathan"}`)
}

func heard(ps *PlayerSession, what string) bool {
	for _, e := range ps.Events {
		if strings.Contains(e.Message, what) {
			return true
		}
	}
	return false
}

// A flagship does what the Caravan and the Haven do: it refines, and friends can change parts aboard.
func TestTheLeviathanIsAHome(t *testing.T) {
	w, ps, _ := flying(t, ToolEverything)
	if err := w.UseTestTool(ps.ID, ToolLeviathan); err != nil {
		t.Fatal(err)
	}
	ps.UnlockedResearch = nil
	h := catalog.Hulls[catalog.HullLeviathan]
	if _, makes := w.factoryLocked(ps); len(makes) != 1 || makes[0] != "refinery" {
		t.Errorf("makes %v", makes)
	}
	if n := len(ps.Player.Flown().Carries); n != h.Hangar || !w.refitsAboardLocked(ps, ps.Player.Flown().Carries[0]) {
		t.Errorf("%d ships in its hangar", n)
	}
	if got := spoolSec(ps); got != 20 {
		t.Errorf("charges a jump for %v s", got)
	}
	ps.UnlockedResearch = append(ps.UnlockedResearch, "grand_reactors")
	if got := spoolSec(ps); got != 12 {
		t.Errorf("charges a jump for %v s with Grand Reactors", got)
	}
}

func withEscorts(t *testing.T, n int, tool string, group ...string) (*World, *PlayerSession, *SystemInstance) {
	t.Helper()
	w, ps, inst := flying(t, tool, group...)
	ps.UnlockedResearch = append(ps.UnlockedResearch, "fleet_command")
	for i := range n {
		ps.FleetShips = append(ps.FleetShips, catalog.AutomatedShip{ID: fmt.Sprintf("ship-%d", i+1), Name: fmt.Sprintf("Escort %d", i+1),
			Role: catalog.RoleEscort, HomeSystemID: catalog.CoreHomeSystemID, TargetSystemID: ps.CurrentSystemID, ResourceID: "ferrite", State: "patrolling", CycleDuration: 45, Cargo: map[catalog.ResourceID]int{}})
	}
	return w, ps, inst
}

func call(i int) string { return fmt.Sprintf(`{"type":"CALL_ESCORT","shipId":"ship-%d"}`, i) }

// The size of the ship and the research both limit how many fly along.
func TestBiggerShipsLeadMoreEscorts(t *testing.T) {
	w, ps, _ := withEscorts(t, 7, ToolLeviathan)
	for _, tc := range []struct {
		hull  catalog.HullID
		known catalog.ResearchID
		most  int
	}{{"kestrel", "", 0}, {"kestrel", "escort_wing", 2}, {"kestrel", "fleet_command", 2}, {"halberd", "escort_wing", 2}, {"halberd", "wing_command", 4},
		{"rampart", "fleet_command", 4}, {"monolith", "wing_command", 4}, {"haven", "fleet_command", 6}, {"leviathan", "fleet_command", 6}} {
		ps.Player.HullID, ps.UnlockedResearch = tc.hull, []catalog.ResearchID{tc.known}
		if got := wingMost(ps); got != tc.most {
			t.Errorf("%s with %q: %d", tc.hull, tc.known, got)
		}
	}
	for i := 1; i <= 6; i++ {
		do(t, w, ps.ID, call(i))
	}
	refuse(t, w, ps.ID, call(7))
	ps.Player.HullID = "kestrel"
	w.stepMacroLocked(1)
	along := 0
	for i := range ps.FleetShips {
		if withPilot(&ps.FleetShips[i]) {
			along++
		}
	}
	if along != 2 || ps.FleetShips[5].State != "recalled" && ps.FleetShips[5].State != "parked" || !heard(ps, "Escort 6 flies home") {
		t.Errorf("%d fly with a small ship, and the last is %s", along, ps.FleetShips[5].State)
	}
}

func TestEscortsFlyWithTheirPilot(t *testing.T) {
	w, ps, _ := withEscorts(t, 6, ToolLeviathan)
	ps.Player.DockedStationID, ps.InstantJump = nil, true
	ps.UnlockedResearch = ps.UnlockedResearch[:len(ps.UnlockedResearch)-1]
	refuse(t, w, ps.ID, call(1))
	ps.UnlockedResearch = append(ps.UnlockedResearch, "fleet_command")
	for i := 1; i <= 4; i++ {
		do(t, w, ps.ID, call(i))
	}
	refuse(t, w, ps.ID, call(1))
	if got := ps.FleetShips[0]; got.State != fleetWing || onPost(&got) || !onPost(&ps.FleetShips[5]) {
		t.Fatalf("%+v", got)
	}

	from, to := ps.CurrentSystemID, ""
	for id, s := range w.stars {
		if d := starDist(w.stars[from], s); d > 1 && d < 50 && id != catalog.CoreHomeSystemID { // an escort sent home there is home at once
			to = id
			break
		}
	}
	ps.Charted[to] = true
	do(t, w, ps.ID, `{"type":"JUMP_SYSTEM","targetSystemId":"`+to+`"}`)
	stepFor(w, 40, nil)
	if ps.CurrentSystemID != to {
		t.Fatal("did not jump")
	}
	for i := range 4 {
		s := ps.FleetShips[i]
		if d := math.Hypot(s.X-ps.Player.X, s.Y-ps.Player.Y); s.TargetSystemID != to || d > 400 {
			t.Errorf("%s is in %s, %.0f away", s.Name, s.TargetSystemID, d)
		}
	}

	// One that is somewhere else takes the time to fly there.
	do(t, w, ps.ID, `{"type":"RECALL_FLEET_SHIP","shipId":"ship-1"}`)
	if s := ps.FleetShips[0]; s.State != "recalled" {
		t.Fatalf("%s after it was sent home", s.State)
	}
	do(t, w, ps.ID, call(6))
	s := &ps.FleetShips[5]
	if s.State != fleetJoining || getAutomatedShipVisibleSystemID(s) != "" {
		t.Fatalf("%+v", s)
	}
	left := s.CycleDuration
	w.stepMacroLocked(left / 2)
	if s.State != fleetJoining {
		t.Error("there at once")
	}
	w.stepMacroLocked(left/2 + 1)
	if s.State != fleetWing || s.TargetSystemID != to {
		t.Errorf("%+v", s)
	}
}

// Escorts attack what their pilot does, and help with what hunts them, but never begin a fight.
func TestEscortsFightForTheirPilot(t *testing.T) {
	for _, hunted := range []bool{false, true} {
		w, ps, inst := withEscorts(t, 4, ToolCruiser, "scout", "scout")
		for i := 1; i <= 4; i++ {
			do(t, w, ps.ID, call(i))
		}
		for i := range ps.Player.Flown().Mounts {
			ps.Player.Flown().Mounts[i] = ""
		}
		if !hunted { // out of their sight, and in reach of the escorts
			ps.Player.X, ps.Player.Y = inst.State.Drones[0].X+500, inst.State.Drones[0].Y
		}
		ps.Player.Aim = nil
		steps(w, 15)
		if left := len(inst.State.Drones); hunted != (left == 0) {
			t.Errorf("hunted %v, and %d drones are left", hunted, left)
		}
		if hunted && ps.StatsTracker.DronesDestroyed != 2 {
			t.Errorf("the pilot is credited with %d", ps.StatsTracker.DronesDestroyed)
		}
	}
}

// Drones turn on escorts that fly with their pilot. A beaten one is gone, and the others repair themselves.
func TestEscortsCanBeDestroyed(t *testing.T) {
	r := catalog.Rules.Fleet
	w, ps, _ := withEscorts(t, 3, ToolCruiser)
	plainCaptains(w, ps)
	for i := 1; i <= 2; i++ {
		do(t, w, ps.ID, call(i))
	}
	shoot := func(i int, damage float64) bool {
		s := ps.FleetShips[i]
		return w.hitWingLocked(ps, s.X-50, s.Y, s.X+50, s.Y, 1, damage, false)
	}
	steps(w, 1)
	if ps.FleetShips[2].X, ps.FleetShips[2].Y = 5000, 5000; shoot(2, 100) {
		t.Error("hit one that guards a system")
	}
	if !shoot(1, r.WingHull*0.75) || ps.FleetShips[1].Damage != 0.75 || !heard(ps, "Escort 2 is badly damaged") {
		t.Errorf("%+v", ps.FleetShips[1])
	}
	w.stepMacroLocked(r.WingRestSec)
	if ps.FleetShips[1].Damage != 0.75 {
		t.Error("repaired in the middle of a fight")
	}
	w.stepMacroLocked(r.WingRepairSec / 2)
	if d := ps.FleetShips[1].Damage; math.Abs(d-0.25) > 0.01 {
		t.Errorf("%v of its hull is still missing", d)
	}
	ps.Dirty = false
	if !shoot(1, r.WingHull) || len(ps.FleetShips) != 2 || ps.FleetShips[1].ID != "ship-3" || !ps.Dirty || !heard(ps, "Escort 2 was destroyed") {
		t.Errorf("%+v", ps.FleetShips)
	}

	// Of a group only some turn on the escorts, never its first.
	e := &ps.FleetShips[0]
	for slot := range 2 * r.WingDrawnShare {
		dr := &catalog.DroneEntity{Slot: slot, X: e.X + 100, Y: e.Y}
		if got := drawnTo(ps, dr, 400); (got != nil) != (slot%r.WingDrawnShare == r.WingDrawnShare-1) {
			t.Errorf("slot %d: %v", slot, got)
		}
	}
}

func TestTheHiveComesForCapitalShips(t *testing.T) {
	r := catalog.Encounters.Notice
	w, ps, inst := flying(t, ToolMonolith)
	p := &ps.Player
	p.DockedStationID = nil
	star := w.stars[ps.CurrentSystemID]
	zone := func(z catalog.SecurityZone) {
		star.Security, inst.State.Star.Security = z, z
		w.stars[star.ID] = star
	}
	zone(catalog.SecurityCore)
	w.stepNoticeLocked(ps, 600)
	if p.Notice != 0 {
		t.Error("noticed in the Core")
	}
	zone(catalog.SecurityFrontier)
	w.stepNoticeLocked(ps, r.FillSec/2)
	if math.Abs(p.Notice-0.5) > 1e-9 {
		t.Fatalf("notice %v after half the time", p.Notice)
	}
	loseTrail(p)
	if math.Abs(p.Notice-0.5+r.JumpShare) > 1e-9 {
		t.Errorf("notice %v after a jump", p.Notice)
	}
	home := "station"
	p.DockedStationID = &home
	w.stepNoticeLocked(ps, r.EmptySec)
	if p.Notice != 0 {
		t.Errorf("notice %v after a rest", p.Notice)
	}
	p.DockedStationID = nil

	w.stepNoticeLocked(ps, r.FillSec+1)
	if p.NoticeIn != r.WarnSec || len(inst.State.Drones) != 0 {
		t.Fatalf("%v s of warning, %d drones", p.NoticeIn, len(inst.State.Drones))
	}
	p.DockedStationID = &home // in time
	w.stepNoticeLocked(ps, 1)
	if p.NoticeIn != 0 || p.Notice != 0 {
		t.Error("still coming")
	}
	p.DockedStationID = nil
	w.stepNoticeLocked(ps, r.FillSec+1)
	from := ps.CurrentSystemID // and an instant jump, which takes no time at all
	ps.InstantJump, ps.Charted[catalog.CoreHomeSystemID] = true, true
	do(t, w, ps.ID, `{"type":"JUMP_SYSTEM","targetSystemId":"`+catalog.CoreHomeSystemID+`"}`)
	w.Step(0.05)
	if ps.CurrentSystemID == from || p.NoticeIn != 0 {
		t.Errorf("in %s, with a carrier in %v s", ps.CurrentSystemID, p.NoticeIn)
	}
	ps.InstantJump, ps.CurrentSystemID = false, from
	w.stepNoticeLocked(ps, r.FillSec+1)
	w.stepNoticeLocked(ps, r.WarnSec)
	if len(inst.State.Drones) != 1+len(r.Drones) || inst.State.Drones[0].MaxHull != r.HullPerPilot*4 {
		t.Fatalf("%d drones came", len(inst.State.Drones))
	}
	p.Hull = 1e9
	launched := false
	for range int((r.LaunchSec + 5) * 20) {
		w.Step(0.05)
		launched = launched || slices.ContainsFunc(inst.State.Drones, func(dr catalog.DroneEntity) bool { return dr.Launched })
	}
	if !launched {
		t.Error("the carrier launched nothing")
	}

	// Hiding in a small ship does not help the big one that waits in space.
	w, ps, inst = flying(t, ToolHaven)
	p = &ps.Player
	p.DockedStationID = nil
	big, small := p.ShipID, p.Flown().Carries[0]
	w.stepNoticeLocked(ps, r.FillSec/2)
	board := func(id int) { do(t, w, ps.ID, fmt.Sprintf(`{"type":"BOARD_SHIP","shipId":%d}`, id)) }
	board(small)
	w.stepNoticeLocked(ps, r.EmptySec)
	if math.Abs(p.Notice-0.5) > 1e-9 {
		t.Errorf("notice %v with the ship left in space", p.Notice)
	}
	board(big)
	w.stepNoticeLocked(ps, r.FillSec)
	board(small)
	w.stepNoticeLocked(ps, 1)
	if p.NoticeIn != r.WarnSec-1 {
		t.Fatalf("%v s of warning after launching a small ship", p.NoticeIn)
	}
	at := *p.ShipByID(big).Place
	p.X += 3000
	w.stepNoticeLocked(ps, r.WarnSec)
	if len(inst.State.Drones) == 0 || inst.State.Drones[0].MaxHull != r.HullPerPilot*catalog.Hulls[p.ShipByID(big).Chassis].Pilots {
		t.Fatalf("%d drones came for the ship in space", len(inst.State.Drones))
	}
	if d := inst.State.Drones[0]; math.Hypot(d.X-at.X, d.Y-at.Y) > r.Distance*1.5 {
		t.Errorf("came %.0f from the big ship", math.Hypot(d.X-at.X, d.Y-at.Y))
	}
	p.NoticeIn = 10
	p.JumpTransit = newTransit(w.stars[ps.CurrentSystemID], w.stars[catalog.CoreHomeSystemID], 5, false, nil)
	w.stepNoticeLocked(ps, 1)
	if p.NoticeIn != 0 {
		t.Error("followed a small ship through a jump")
	}

	// A small ship is nothing to it.
	w, ps, _ = flying(t, ToolCruiser)
	ps.Player.DockedStationID = nil
	w.stepNoticeLocked(ps, r.FillSec+1)
	if ps.Player.Notice != 0 {
		t.Error("noticed a cruiser")
	}
}

// fight steps a big ship through a fight until it is over or the ship is lost, and returns the time and the share of hull left.
func fight(t *testing.T, w *World, ps *PlayerSession, inst *SystemInstance, idle bool, over func() bool) (sec, left float64) {
	t.Helper()
	ship, hull := ps.Player.ShipID, w.computeStats(ps).MaxHull
	for ; sec < 900 && ps.Player.ShipID == ship && !over(); sec += 0.05 {
		if !idle {
			besiege(t, w, ps, inst)
		}
		w.Step(0.05)
		if ps.Player.ShipID == ship {
			left = ps.Player.Hull / hull
		} else {
			left = 0
		}
	}
	return sec, left
}

func railguns(ps *PlayerSession) {
	ps.Player.Flown().Mounts = repeat("railgun_h", len(ps.Player.Flown().Mounts))
}

// How the biggest ships do against what the Hive sends after them, and in the deepest nest.
func TestMeasuredHunters(t *testing.T) {
	t.Parallel() // long, and only reads the rules
	for _, tc := range []struct {
		tool    string
		escorts int
		idle    bool
	}{{ToolMonolith, 0, false}, {ToolHaven, 0, false}, {ToolHaven, 4, false}, {ToolHaven, 6, false}, {ToolLeviathan, 0, false}, {ToolLeviathan, 6, false}, {ToolMonolith, 0, true}, {ToolLeviathan, 0, true}} {
		w, ps, inst := withEscorts(t, tc.escorts, tc.tool)
		railguns(ps)
		ps.Player.X, ps.Player.Y, ps.Player.DockedStationID = 2500, 0, nil
		for i := 1; i <= tc.escorts; i++ {
			do(t, w, ps.ID, call(i))
		}
		w.sendHunterLocked(ps)
		sec, left := fight(t, w, ps, inst, tc.idle, func() bool { return len(inst.State.Drones) == 0 })
		t.Logf("hunters, %-9s with %d escorts, idle %-5v %5.0f s, %3.0f%% hull and %d escorts left", tc.tool, tc.escorts, tc.idle, sec, left*100, len(ps.FleetShips))
		if !tc.idle && (sec < 40 || sec > 420 || left < 0.2) || tc.idle && left > 0 {
			t.Errorf("not the fight it should be")
		}
	}
	for _, tool := range []string{ToolMonolith, ToolLeviathan} {
		// Where the pilot starts changes what is left by up to half the hull, so this is the mean of six.
		const starts = 6
		sec, left := 0.0, 0.0
		for start := range starts {
			w := newContractWorld(t)
			n := w.nests[1]
			_, _ = w.RegisterNewPlayer("p", "p")
			ps := atNest(w, "p", n)
			if err := w.UseTestTool("p", tool); err != nil {
				t.Fatal(err)
			}
			railguns(ps)
			ps.Player.X, ps.Player.Y = n.X+450*math.Cos(float64(start)), n.Y+450*math.Sin(float64(start))
			n.State = catalog.NestWaves
			s, l := fight(t, w, ps, w.ensureSystem(n.SystemID), false, func() bool { return w.nests[1] != n || !n.awake() })
			sec, left = sec+s/starts, left+l/starts
		}
		t.Logf("deep nest, %-9s alone %5.0f s, %3.0f%% hull left", tool, sec, left*100)
		if least := map[string]float64{ToolMonolith: 0.35, ToolLeviathan: 0.6}[tool]; left < least || left > least+0.3 {
			t.Errorf("a deep nest should cost a Monolith about half of its hull, and a Leviathan a quarter")
		}
	}
}
