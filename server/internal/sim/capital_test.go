package sim

import (
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// flying is a world with a pilot at the helm of a big ship, in open space.
func flying(t *testing.T, tool string, group ...string) (*World, *PlayerSession, *SystemInstance) {
	t.Helper()
	w, ps, inst := pack(t, group...)
	if err := w.UseTestTool(ps.ID, tool); err != nil {
		t.Fatal(err)
	}
	return w, ps, inst
}

func TestAGreatSlipBuildsCapitalShips(t *testing.T) {
	_, w, at := yardWorld(t)
	ps := w.players["p1"]
	p := &ps.Player
	ps.UnlockedResearch = append(ps.UnlockedResearch, "cruiser_keels", "capital_keels")
	refuse(t, w, "p1", `{"type":"LAY_KEEL","chassis":"monolith"}`) // a Dry Dock is too small
	st := &w.sharedStructures[slices.IndexFunc(w.sharedStructures, func(s catalog.SharedModularStructure) bool { return s.ID == at.ID })]
	st.Grid["5,7"] = catalog.TileSlip
	do(t, w, "p1", `{"type":"LAY_KEEL","chassis":"monolith"}`)
	do(t, w, "p1", `{"type":"LAY_KEEL","chassis":"rampart"}`) // in the Dry Dock beside it
	refuse(t, w, "p1", `{"type":"LAY_KEEL","chassis":"haven"}`)
	for id, n := range catalog.Hulls[catalog.HullMonolith].Yard.Goods {
		ps.addToWarehouse("core-1", id, n)
	}
	do(t, w, "p1", `{"type":"GIVE_PARTS","siteId":1}`)
	if left := siteMissing(&p.Sites[0]); len(left) > 0 || ps.Warehouses["core-1"]["neutronium"] != 0 {
		t.Fatalf("still needs %v", left)
	}
	w.stepSitesLocked(ps, 96*3600-1)
	if p.ShipOf(catalog.HullMonolith) != nil {
		t.Error("built in less than 4 days")
	}
	w.stepSitesLocked(ps, 2)
	s := p.ShipOf(catalog.HullMonolith)
	if s == nil {
		t.Fatal("not built after 4 days")
	}
	for range 2 {
		addShip(p, catalog.HullHaven)
	}
	refuse(t, w, "p1", `{"type":"LAY_KEEL","chassis":"haven"}`) // two at most

	// A repair never asks for ore that takes a journey to find.
	if goods := repairGoods(catalog.HullMonolith); goods["neutronium"] != 0 || goods["keel_section"] != 5 || goods["armour_belt"] != 2 {
		t.Errorf("a repair takes %v", goods)
	}
}

func TestACarriersHangar(t *testing.T) {
	w, ps, _ := flying(t, ToolEverything)
	if err := w.UseTestTool(ps.ID, ToolHaven); err != nil {
		t.Fatal(err)
	}
	p := &ps.Player
	haven := p.ShipID
	in := slices.Clone(p.Flown().Carries)
	if len(in) != 3 {
		t.Fatalf("carries %v", in)
	}
	p.DockedStationID = nil
	p.X, p.Y = 900, 900

	// Parts of the ships on its deck can be changed in flight, and its own can't.
	small := p.ShipByID(in[1])
	small.Damage = 0.12
	fit := func(ship int, part string) string {
		return `{"type":"FIT_PART","shipId":` + strconv.Itoa(ship) + `,"slot":"bay","index":0,"partId":"` + part + `"}`
	}
	do(t, w, ps.ID, fit(in[1], "hold_t3"))
	refuse(t, w, ps.ID, fit(haven, "hold_h"))
	if small.Bays[0] != "hold_t3" {
		t.Errorf("its bays have %v", small.Bays)
	}

	// The carrier's shield does not fill up with it, and none of its own parts come off.
	p.Shield = 5
	do(t, w, ps.ID, fit(in[1], ""))
	if p.Shield != 5 {
		t.Errorf("a new part on a ship inside brought the shield to %.0f", p.Shield)
	}
	p.Parts = map[string]int{"hold_t3": 1}
	for i := range p.Ships {
		for s := &p.Ships[i]; s.ID != haven && removePart(s, "ward_t3"); {
		}
	}
	own := slices.Clone(p.Flown().Bays)
	refuse(t, w, ps.ID, fit(in[1], "ward_t3"))
	if !slices.Equal(p.Flown().Bays, own) || !slices.Contains(own, "ward_t3") {
		t.Errorf("the carrier now has %v", p.Flown().Bays)
	}
	do(t, w, ps.ID, fit(in[1], "hold_t3"))

	// They are repaired as it flies.
	for range 29 {
		w.mendHangarLocked(ps, 1)
	}
	if math.Abs(small.Damage-0.02) > 1e-9 {
		t.Errorf("%.2f damage left after 29 s", small.Damage)
	}
	w.mendHangarLocked(ps, 1)
	if small.Damage != 0 {
		t.Errorf("%.2f damage left after 30 s", small.Damage)
	}

	// Each can be launched, and lands again.
	board := func(id int) string { return `{"type":"BOARD_SHIP","shipId":` + strconv.Itoa(id) + `}` }
	do(t, w, ps.ID, board(in[1]))
	if p.ShipID != in[1] || !slices.Equal(p.ShipByID(haven).Carries, catalog.Hangar{in[0], in[2]}) {
		t.Fatalf("flies %d, and the carrier has %v", p.ShipID, p.ShipByID(haven).Carries)
	}
	refuse(t, w, ps.ID, fit(in[0], "hold_t3")) // nobody is aboard
	do(t, w, ps.ID, board(haven))
	if p.ShipID != haven || !slices.Equal(p.Flown().Carries, catalog.Hangar{in[0], in[2], in[1]}) {
		t.Fatalf("flies %d with %v", p.ShipID, p.Flown().Carries)
	}

	// Beaten, its captain leaves in one of them, and the others stay inside.
	w.crippleLocked(ps, "test")
	if s := p.ShipByID(haven); p.ShipID != in[1] || !s.Crippled || !slices.Equal(s.Carries, catalog.Hangar{in[0], in[2]}) {
		t.Fatalf("flies %d, and the wreck has %v", p.ShipID, s.Carries)
	}
}

func TestOneShipInTheHangarOfAnOldSave(t *testing.T) {
	var s catalog.Ship
	for raw, want := range map[string]catalog.Hangar{`{"carries":4}`: {4}, `{"carries":0}`: nil, `{}`: nil, `{"carries":[4,7]}`: {4, 7}} {
		s = catalog.Ship{}
		if err := json.Unmarshal([]byte(raw), &s); err != nil || !slices.Equal(s.Carries, want) {
			t.Errorf("%s is %v, %v", raw, s.Carries, err)
		}
	}
}

// Whoever loses a small ship near a Haven wakes aboard, and elsewhere at Cradle.
func TestWakingAboardACarrier(t *testing.T) {
	w, ps, inst := flying(t, ToolHaven)
	p := &ps.Player
	haven, vesper := p.ShipID, p.Flown().Carries[0]
	p.X, p.Y = 900, 900
	_, _ = w.RegisterNewPlayer("friend", "Friend")
	friend := w.players["friend"]
	w.SetPlayerOnline("friend", true)
	friend.CurrentSystemID, friend.Player.DockedStationID = ps.CurrentSystemID, nil
	inst.State.Star.Security = catalog.SecurityFrontier
	star := w.stars[ps.CurrentSystemID]
	star.Security = catalog.SecurityFrontier
	w.stars[ps.CurrentSystemID] = star

	w.destroyPlayerShipLocked(friend, "test") // not invited
	if isAboard(&friend.Player) || friend.CurrentSystemID != catalog.CoreHomeSystemID {
		t.Error("aboard without an invitation")
	}
	p.OpenDocks = true
	friend.CurrentSystemID, friend.Player.DockedStationID = ps.CurrentSystemID, nil
	w.destroyPlayerShipLocked(friend, "test")
	if !isAboard(&friend.Player) || friend.CurrentSystemID != ps.CurrentSystemID || friend.Player.Hull <= 0 {
		t.Fatalf("not aboard, in %s", friend.CurrentSystemID)
	}

	do(t, w, ps.ID, `{"type":"BOARD_SHIP","shipId":`+strconv.Itoa(vesper)+`}`)
	p.X, p.Hull = 2000, -5
	ps.Expedition = &catalog.Expedition{PlanetID: inst.State.Planets[0].ID, Crew: []catalog.CrewMember{{}}}
	w.destroyPlayerShipLocked(ps, "test")
	if ps.Expedition == nil || ps.Expedition.UntilMs != 0 {
		t.Error("the crew on the ground waits for a pilot who is there")
	}
	ps.Expedition = nil
	if p.ShipID != haven || p.X != 900 || p.Flown().Place != nil || p.Hull <= 0 || p.ShipByID(vesper).Damage != 0 {
		t.Fatalf("flies %d at %.0f with %.0f hull", p.ShipID, p.X, p.Hull)
	}
	w.Step(0.05)

	// A beaten Haven lets its guests out, and nobody wakes in it.
	w.destroyPlayerShipLocked(ps, "test")
	if p.ShipID != vesper || !p.ShipByID(haven).Crippled {
		t.Fatalf("flies %d", p.ShipID)
	}
	w.Step(0.05)
	if isAboard(&friend.Player) {
		t.Error("a guest is still aboard")
	}
	w.destroyPlayerShipLocked(ps, "test")
	if ps.CurrentSystemID != catalog.CoreHomeSystemID {
		t.Error("woke in a wreck")
	}
}

// Six friends ride along through a jump, and a seventh finds no dock.
func TestSixFriendsInACarrier(t *testing.T) {
	w, ps, _ := flying(t, ToolHaven)
	ps.Player.OpenDocks, ps.InstantJump = true, true
	ps.Player.X, ps.Player.Y = 900, 900
	var friends []*PlayerSession
	for i := range 7 {
		id := "friend-" + strconv.Itoa(i)
		_, _ = w.RegisterNewPlayer(id, id)
		f := w.players[id]
		w.SetPlayerOnline(id, true)
		f.CurrentSystemID, f.Player.DockedStationID = ps.CurrentSystemID, nil
		f.Player.X, f.Player.Y = 950, 900+float64(i)*10
		do(t, w, id, `{"type":"DOCK","targetId":"aboard-`+ps.ID+`"}`)
		friends = append(friends, f)
	}
	stepFor(w, 3, nil)
	if n := w.guestsLocked(ps); n != 6 {
		t.Fatalf("%d aboard", n)
	}
	from, to := ps.CurrentSystemID, ""
	for id, s := range w.stars {
		if d := starDist(w.stars[from], s); d > 1 && d < 50 {
			to = id
			break
		}
	}
	ps.Charted[to] = true
	do(t, w, ps.ID, `{"type":"JUMP_SYSTEM","targetSystemId":"`+to+`"}`)
	stepFor(w, 12, nil)
	came := 0
	for _, f := range friends {
		if f.CurrentSystemID == to && isAboard(&f.Player) {
			came++
		}
	}
	if ps.CurrentSystemID != to || came != 6 {
		t.Errorf("captain in %s of %s, with %d", ps.CurrentSystemID, to, came)
	}
}

// How the battleship and the carrier do against today's groups.
func TestMeasuredCapitalShips(t *testing.T) {
	groups := map[string][]string{
		"4 swarm drones":          {"swarm", "swarm", "swarm", "swarm"},
		"sentinel with 4 helpers": {"mender", "warden", "marksman", "sentinel", "scout"},
		"3 sentinels":             {"sentinel", "sentinel", "sentinel"},
	}
	for name, group := range groups {
		for _, tool := range []string{ToolCruiser, ToolCaravan, ToolMonolith, ToolHaven} {
			// One start says little: a few steps to the side can double the time. So this is the mean of nine.
			const starts = 9
			total, left, was := 0.0, 0.0, 0.0
			for start := range starts {
				w, ps, inst := flying(t, tool, group...)
				for i := range ps.Player.Flown().Mounts {
					ps.Player.Flown().Mounts[i] = "railgun_h"
				}
				for i := range inst.State.Drones {
					inst.State.Drones[i].X += float64(start*13 - 52)
					inst.State.Drones[i].Y += float64(start%3*17 - 17)
				}
				pilot, sec := scriptedPilot{ps: ps}, 0.0
				was = vitality(ps)
				for ; sec < 300 && len(inst.State.Drones) > 0; sec += 0.05 {
					if ps.Player.Aim != nil {
						ps.Player.Aim.TargetID = inst.State.Drones[0].ID
					}
					pilot.act(t, w, inst, sec)
					w.Step(0.05)
				}
				total, left = total+sec/starts, left+vitality(ps)/starts
			}
			t.Logf("%-24s %-9s %5.1f s, %.0f of %.0f left", name, tool, total, left, was)
			if total >= 120 {
				t.Errorf("a %s does not beat %s in two minutes", tool, name)
			}
		}
	}
}
