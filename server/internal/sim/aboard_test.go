package sim

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// aCaravan is a world with a captain in a Caravan and a friend beside it in a Vesper.
func aCaravan(t *testing.T) (w *World, captain, friend *PlayerSession) {
	t.Helper()
	w, captain, _ = pack(t)
	if err := w.UseTestTool(captain.ID, ToolCaravan); err != nil {
		t.Fatal(err)
	}
	_, _ = w.RegisterNewPlayer("friend", "Friend")
	friend = w.players["friend"]
	w.SetPlayerOnline("friend", true)
	friend.CurrentSystemID, friend.Player.DockedStationID = captain.CurrentSystemID, nil
	friend.Player.X, friend.Player.Y = captain.Player.X+300, captain.Player.Y
	return w, captain, friend
}

func dockAboard(t *testing.T, w *World, captain, friend *PlayerSession) {
	t.Helper()
	do(t, w, captain.ID, `{"type":"INVITE_ABOARD","playerId":"friend","invite":true}`)
	do(t, w, "friend", `{"type":"DOCK","targetId":"aboard-`+captain.ID+`"}`)
	stepFor(w, 15, nil)
	if !isAboard(&friend.Player) {
		t.Fatalf("not aboard, order %s at %.0f, captain at %.0f", friend.Player.Order.Type, friend.Player.X, captain.Player.X)
	}
}

func TestFriendsRideAlong(t *testing.T) {
	w, captain, friend := aCaravan(t)
	do(t, w, "friend", `{"type":"DOCK","targetId":"aboard-`+captain.ID+`"}`)
	stepFor(w, 1, nil)
	if friend.Player.Order.Type != "IDLE" {
		t.Error("flies on to a ship they are not invited to")
	}
	friend.Player.Hull = 20
	dockAboard(t, w, captain, friend)
	do(t, w, captain.ID, `{"type":"MANUAL_THRUST","x":1,"y":0}`)
	stepFor(w, 5, nil)
	do(t, w, captain.ID, `{"type":"MANUAL_THRUST","x":0,"y":0}`)
	// Players move in no set order, so a guest can be one tick behind.
	if tick := math.Hypot(captain.Player.VX, captain.Player.VY) / 20; math.Abs(friend.Player.X-captain.Player.X) > tick*1.1 || friend.Player.Hull <= 20 {
		t.Errorf("left behind at %.0f, captain at %.0f, hull %.0f", friend.Player.X, captain.Player.X, friend.Player.Hull)
	}
	captain.Online = false
	_ = w.WithSnapshot("friend", true, func(s *catalog.SimStateSnapshot) {
		if s.HostHull != catalog.HullCaravan {
			t.Errorf("a guest of a captain who is offline is aboard %q", s.HostHull)
		}
	})
	captain.Online = true
	friend.Player.Fuel = 5
	was := captain.Player.Fuel
	do(t, w, "friend", `{"type":"FUEL_ABOARD"}`)
	if friend.Player.Fuel != w.computeStats(friend).MaxFuel || math.Abs(captain.Player.Fuel+friend.Player.Fuel-5-was) > 1e-6 {
		t.Error("no fuel from the captain's tank")
	}

	// A jump takes both, even if the friend's connection is lost on the way.
	from := captain.CurrentSystemID
	var to string
	for id, s := range w.stars {
		if d := starDist(w.stars[from], s); d > 1 && d < 12 {
			to = id
			break
		}
	}
	captain.Charted[to] = true
	do(t, w, captain.ID, `{"type":"JUMP_SYSTEM","targetSystemId":"`+to+`"}`)
	stepFor(w, 6, nil)
	if captain.Player.JumpTransit == nil || friend.Player.JumpTransit == nil {
		t.Fatal("not both in the jump")
	}
	refuse(t, w, "friend", `{"type":"UNDOCK"}`)
	w.SetPlayerOnline("friend", false)
	stepFor(w, 60, nil)
	if captain.CurrentSystemID != to || friend.CurrentSystemID != to || !friend.Charted[to] || !isAboard(&friend.Player) || friend.Player.JumpTransit != nil {
		t.Errorf("captain in %s, friend in %s, not %s", captain.CurrentSystemID, friend.CurrentSystemID, to)
	}
	// Nobody is trapped when the ship is gone.
	w.SetPlayerOnline("friend", true)
	w.destroyPlayerShipLocked(captain, "a test")
	stepFor(w, 0.1, nil)
	if friend.Player.DockedStationID != nil || friend.CurrentSystemID != to {
		t.Error("still aboard a ship that is gone")
	}
}

func TestDocksAreFew(t *testing.T) {
	w, captain, friend := aCaravan(t)
	do(t, w, captain.ID, `{"type":"OPEN_DOCKS","open":true}`)
	for _, id := range []string{"a", "b"} {
		_, _ = w.RegisterNewPlayer(id, id)
		at := aboardPrefix + captain.ID
		w.players[id].Player.DockedStationID = &at
	}
	if err := w.welcomeLocked(friend, captain); err == nil || err.Code != "LIMIT" {
		t.Errorf("a third guest: %v", err)
	}
}

func TestAFlyingFactory(t *testing.T) {
	w, captain, friend := aCaravan(t)
	p := &captain.Player
	for id := range catalog.ResearchTree {
		captain.UnlockedResearch = append(captain.UnlockedResearch, id)
	}
	var makes catalog.RecipeDef
	for _, r := range catalog.Recipes {
		if r.At == "refinery" && (makes.Makes == "" || r.Makes < makes.Makes) {
			makes = r
		}
	}
	p.Cargo = map[catalog.ResourceID]int{}
	for id, n := range makes.Needs {
		p.Cargo[id] = n * 2
	}
	p.Credits = 100000
	job := `{"type":"START_JOB","makes":"` + string(makes.Makes) + `","count":2}`
	refuse(t, w, "friend", job) // not aboard
	do(t, w, captain.ID, job)
	if captain.Jobs[0].Place != aboardPrefix+captain.ID || captain.Jobs[0].Seconds != makes.Seconds*2 {
		t.Errorf("%+v, a unit takes %.0f s", captain.Jobs[0], makes.Seconds)
	}
	// There may be no market here, and so no way into a warehouse: what went in comes back to the hold.
	do(t, w, captain.ID, `{"type":"CANCEL_JOB","jobId":1}`)
	for id, n := range makes.Needs {
		if p.Cargo[id] != n*2 {
			t.Errorf("%d of %d %s in the hold after cancelling", p.Cargo[id], n*2, id)
		}
	}
	do(t, w, captain.ID, job)
	p.JumpTransit = &catalog.JumpTransitState{TargetSystemID: "core-1", Duration: 1e9}
	w.stepJobsLocked(captain, 1e5)
	if len(captain.Jobs) != 1 {
		t.Error("handed over in a jump")
	}
	p.JumpTransit = nil
	w.stepJobsLocked(captain, 1)
	if len(captain.Jobs) != 0 || p.Cargo[makes.Makes] != 2 {
		t.Errorf("made %v", p.Cargo)
	}
	// What a friend makes goes to their warehouse in the system the ship is in by then.
	friend.Jobs = []catalog.ProductionJob{{ID: 1, Makes: makes.Makes, Count: 3, Place: aboardPrefix + captain.ID, SystemID: "core-0", Seconds: 1, SecLeft: 1}}
	captain.CurrentSystemID = "core-2"
	w.stepJobsLocked(friend, 2)
	if friend.Warehouses["core-2"][makes.Makes] != 3 {
		t.Errorf("the friend has %v", friend.Warehouses)
	}
}

func TestAHangar(t *testing.T) {
	w, captain, _ := aCaravan(t)
	p := &captain.Player
	caravan, small := p.ShipID, p.Flown().Carries[0]
	if s := p.ShipByID(small); s == nil || catalog.Hulls[s.Chassis].Heavy {
		t.Fatalf("carries %d", small)
	}
	board := func(id int) string { return `{"type":"BOARD_SHIP","shipId":` + strconv.Itoa(id) + `}` }
	do(t, w, captain.ID, board(small)) // far from any shipyard
	c := p.ShipByID(caravan)
	if p.ShipID != small || c.Place == nil || c.Place.StationID != "" || len(c.Carries) != 0 {
		t.Errorf("flies %d, the Caravan is %+v", p.ShipID, c)
	}
	captain.CombatLeft = 5
	refuse(t, w, captain.ID, board(caravan))
	captain.CombatLeft = 0
	do(t, w, captain.ID, board(caravan))
	if p.ShipID != caravan || !slices.Contains(p.Flown().Carries, small) {
		t.Error("the small ship did not come aboard")
	}
	// The ship in the hangar is not at every shipyard as well.
	other := addShip(p, catalog.HullKestrel)
	captain.CombatLeft = 0
	if err := w.boardShipLocked(captain, other, false); err != nil {
		t.Fatal(err)
	}
	p.X += 5000
	refuse(t, w, captain.ID, board(small))
}

func TestChangingShipsCallsOffAJump(t *testing.T) {
	w, captain, _ := aCaravan(t)
	p := &captain.Player
	p.JumpSpool = &catalog.JumpSpoolState{}
	do(t, w, captain.ID, `{"type":"BOARD_SHIP","shipId":`+strconv.Itoa(p.Flown().Carries[0])+`}`)
	if p.JumpSpool != nil {
		t.Error("the small ship makes the Caravan's jump")
	}
}

func TestAParkedShipKeepsRoomForItsGoods(t *testing.T) {
	w, captain, _ := aCaravan(t)
	p := &captain.Player
	caravan, small := p.ShipID, p.Flown().Carries[0]
	bay := slices.IndexFunc(p.Flown().Bays, func(id string) bool { return catalog.Modules[id].CargoBonus > 0 })
	if bay < 0 {
		t.Fatalf("no hold among %v", p.Flown().Bays)
	}
	p.Cargo = map[catalog.ResourceID]int{"ferrite": int(w.computeStats(captain).CargoCapacity / catalog.Resources["ferrite"].VolumePerUnit)}
	do(t, w, captain.ID, `{"type":"BOARD_SHIP","shipId":`+strconv.Itoa(small)+`}`)
	parts := len(p.Parts)
	if err := w.fitPartLocked(captain, caravan, partPlace{Slot: placeBay, Index: bay}, ""); err == nil || err.Code != "CARGO_FULL" || len(p.Parts) != parts {
		t.Errorf("took out the hold its goods are in: %v", err)
	}
	do(t, w, captain.ID, `{"type":"BOARD_SHIP","shipId":`+strconv.Itoa(caravan)+`}`)
}

func TestAHangarShipsPartsStayWithIt(t *testing.T) {
	w, captain, _ := aCaravan(t)
	p := &captain.Player
	s := p.ShipByID(p.Flown().Carries[0])
	s.Core[catalog.SlotDrive] = "drive_t4"
	if !hasOther(p, "drive_t4", p.ShipID) {
		t.Fatal("not found in the hangar")
	}
	other := addShip(p, catalog.HullKestrel)
	if err := w.boardShipLocked(captain, other, false); err != nil {
		t.Fatal(err)
	}
	for i := range p.Ships { // the Kestrel came from the hangar's side, so the first ship is in there again
		if h := catalog.Hulls[p.Ships[i].Chassis]; h.Heavy {
			p.Ships[i].Carries = catalog.Hangar{p.ShipOf(catalog.HullVesper).ID}
		}
	}
	if hasOther(p, "drive_t4", p.ShipID) {
		t.Error("taken out of a ship that is far away")
	}
}

func TestJobsAboardGoOnThroughAJump(t *testing.T) {
	w, captain, _ := aCaravan(t)
	at := aboardPrefix + captain.ID
	for i := range 3 {
		captain.Jobs = append(captain.Jobs, catalog.ProductionJob{ID: i + 1, Makes: "alloy", Count: 1, Place: at, SystemID: "core-0", Seconds: 100, SecLeft: 100})
	}
	captain.Player.JumpTransit = &catalog.JumpTransitState{TargetSystemID: "core-1", Duration: 1e9}
	w.stepJobsLocked(captain, 250)
	if len(captain.Jobs) != 3 || captain.Jobs[1].SecLeft != 0 || captain.Jobs[2].SecLeft != 50 {
		t.Errorf("%+v", captain.Jobs)
	}
}

func TestABlockedPilotIsNotWelcome(t *testing.T) {
	w, captain, friend := aCaravan(t)
	friend.Blocked = []catalog.BlockedPilot{{PlayerID: captain.ID}}
	was := friend.NextEventID
	do(t, w, captain.ID, `{"type":"INVITE_ABOARD","playerId":"friend","invite":true}`)
	if friend.NextEventID != was {
		t.Error("told of an invitation by a pilot they blocked")
	}
	captain.Blocked = []catalog.BlockedPilot{{PlayerID: "friend"}}
	if w.welcomeLocked(friend, captain) == nil {
		t.Error("a blocked pilot may dock")
	}
}

func TestATowLeavesGuestsWithTheirRover(t *testing.T) {
	w, captain, friend := aCaravan(t)
	dockAboard(t, w, captain, friend)
	from := friend.CurrentSystemID
	friend.Expedition = &catalog.Expedition{}
	if w.groundHoldsShipLocked(friend) == nil {
		t.Fatal("nothing holds the ship")
	}
	captain.CurrentSystemID = "core-3"
	w.rideLocked(friend, 0.1)
	if isAboard(&friend.Player) || friend.CurrentSystemID != from {
		t.Errorf("dragged to %s", friend.CurrentSystemID)
	}
}

func TestASmallShipIsPutInTheHangar(t *testing.T) {
	w, captain, _ := aCaravan(t)
	p := &captain.Player
	// Coming from another cruiser brings no small ship, but the test tool finds one.
	p.Flown().Carries = nil
	for _, tool := range []string{ToolCruiser, ToolCaravan} {
		if err := w.UseTestTool(captain.ID, tool); err != nil {
			t.Fatal(err)
		}
	}
	vesper := p.ShipOf(catalog.HullVesper).ID
	if !slices.Equal(p.Flown().Carries, catalog.Hangar{vesper}) {
		t.Error("the test tool left the hangar empty")
	}
	kestrel := addShip(p, catalog.HullKestrel)
	stow := func(id int) string { return `{"type":"STOW_SHIP","shipId":` + strconv.Itoa(id) + `}` }
	refuse(t, w, captain.ID, stow(kestrel)) // not at a shipyard
	cradle := w.ensureSystem("core-0").State.Stations[0]
	captain.CurrentSystemID, p.DockedStationID = "core-0", &cradle.ID
	refuse(t, w, captain.ID, stow(p.ShipOf(catalog.HullRampart).ID))
	refuse(t, w, captain.ID, stow(99))
	refuse(t, w, captain.ID, stow(kestrel)) // it is full, and nobody said which to take out
	do(t, w, captain.ID, fmt.Sprintf(`{"type":"STOW_SHIP","shipId":%d,"out":%d}`, kestrel, vesper))
	if !slices.Equal(p.Flown().Carries, catalog.Hangar{kestrel}) || carrierOf(p, vesper) != nil {
		t.Errorf("carries %d, not the Kestrel", p.Flown().Carries)
	}
	do(t, w, captain.ID, `{"type":"BOARD_SHIP","shipId":`+strconv.Itoa(vesper)+`}`)
	refuse(t, w, captain.ID, stow(kestrel)) // no hangar
}

func TestACruiserIsNotLockedInAStationThatCloses(t *testing.T) {
	_, w, at := yardWorld(t)
	p := &w.players["p2"].Player
	p.DockedStationID, p.X, p.Y = &at.ID, at.X, at.Y
	if err := w.UseTestTool("p2", ToolCaravan); err != nil {
		t.Fatal(err)
	}
	board := `{"type":"BOARD_SHIP","shipId":` + strconv.Itoa(p.ShipID) + `}`
	do(t, w, "p2", `{"type":"BOARD_SHIP","shipId":`+strconv.Itoa(p.Flown().Carries[0])+`}`)
	do(t, w, "p2", `{"type":"UNDOCK"}`)
	refuse(t, w, "p2", board) // while it is open, they have to dock
	do(t, w, "p1", `{"type":"SET_RELAY_ACCESS","structureId":"yard-1","accessMode":"PRIVATE","tollCredits":0}`)
	w.vessels = nil
	if v := w.vesselsLocked("core-1"); len(v) != 1 || v[0].StationID != "" {
		t.Errorf("shown as %+v", v)
	}
	do(t, w, "p2", board)
	if p.HullID != catalog.HullCaravan || p.DockedStationID != nil {
		t.Errorf("in a %s, docked at %v", p.HullID, p.DockedStationID)
	}
}

func TestCaptainSendsGuestsOff(t *testing.T) {
	w, captain, friend := aCaravan(t)
	dockAboard(t, w, captain, friend)
	friend.Online = false
	_ = w.WithSnapshot(captain.ID, true, func(s *catalog.SimStateSnapshot) {
		if len(s.GuestsAboard) != 1 || s.GuestsAboard[0] != (catalog.GuestAboard{PlayerID: "friend", Callsign: "Friend"}) {
			t.Errorf("the captain sees %+v aboard", s.GuestsAboard)
		}
	})
	off := `{"type":"SEND_OFF","playerId":"friend"}`
	if err := w.Dispatch("friend", []byte(off)); err == nil {
		t.Error("a guest sent themselves off")
	}
	here := w.stars[captain.CurrentSystemID]
	deadly := here
	deadly.HazardLevel = 5
	w.stars[here.ID] = deadly
	if err := w.Dispatch(captain.ID, []byte(off)); err == nil || !isAboard(&friend.Player) {
		t.Error("sent off where their ship can't survive")
	}
	here.HazardLevel = 0
	w.stars[here.ID] = here
	do(t, w, captain.ID, off)
	if isAboard(&friend.Player) || friend.CurrentSystemID != here.ID || len(captain.Player.Invited) != 0 || w.guestsLocked(captain) != 0 {
		t.Errorf("still aboard %v, invited %v", friend.Player.DockedStationID, captain.Player.Invited)
	}
}
