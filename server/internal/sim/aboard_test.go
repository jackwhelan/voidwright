package sim

import (
	"math"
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
	if friend.Player.X != captain.Player.X || friend.Player.Hull <= 20 {
		t.Errorf("left behind at %.0f, captain at %.0f, hull %.0f", friend.Player.X, captain.Player.X, friend.Player.Hull)
	}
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
	caravan, small := p.ShipID, p.Flown().Carries
	if s := p.ShipByID(small); s == nil || catalog.Hulls[s.Chassis].Heavy {
		t.Fatalf("carries %d", small)
	}
	board := func(id int) string { return `{"type":"BOARD_SHIP","shipId":` + strconv.Itoa(id) + `}` }
	captain.CombatLeft = 5
	refuse(t, w, captain.ID, board(small))
	captain.CombatLeft = 0
	do(t, w, captain.ID, board(small)) // far from any shipyard
	c := p.ShipByID(caravan)
	if p.ShipID != small || c.Place == nil || c.Place.StationID != "" || c.Carries != 0 {
		t.Errorf("flies %d, the Caravan is %+v", p.ShipID, c)
	}
	do(t, w, captain.ID, board(caravan))
	if p.ShipID != caravan || p.Flown().Carries != small {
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
