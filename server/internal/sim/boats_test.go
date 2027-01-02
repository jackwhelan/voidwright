package sim

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
)

// havenWorld has the worker at the helm of a Haven, with a crew and three ships, in the system of a planet nobody has scanned.
func havenWorld(t *testing.T, id string) (*World, *PlayerSession, *time.Duration) {
	t.Helper()
	w, ps, later := crewWorld(t, id)
	ps.PlanetRecords = map[string]*catalog.PlanetRecord{}
	at := ps.CurrentSystemID
	if err := w.UseTestTool("worker", ToolHaven); err != nil {
		t.Fatal(err)
	}
	p := &ps.Player
	ps.CurrentSystemID, p.DockedStationID = at, nil
	x, y, _ := w.planetAtLocked(id)
	p.X, p.Y, p.VX, p.VY = x+900, y+200, 0, 0
	for _, hull := range []catalog.HullID{catalog.HullKestrel, catalog.HullMeridian} {
		id := addShip(p, hull)
		p.Flown().Carries = append(p.Flown().Carries, id)
	}
	return w, ps, later
}

func sendBoat(t *testing.T, w *World, ps *PlayerSession, id, goal string) int {
	t.Helper()
	ship := ps.Player.Flown().Carries[1]
	must(t, w, "worker", map[string]any{"type": "START_EXPEDITION", "planetId": id, "boat": ship,
		"crew": []int{1, 3, 5}, "items": map[string]int{"camp": 1, "power": 2, "drill": 1}, "goal": goal})
	return ship
}

// boatUntil runs the boat and the crew until something is so, and returns how long that took.
func boatUntil(t *testing.T, w *World, ps *PlayerSession, done func() bool) float64 {
	t.Helper()
	for sec := 0.0; sec < 3600; sec += 0.25 {
		if done() {
			return sec
		}
		w.stepBoatLocked(ps, 0.25)
	}
	t.Fatalf("still waiting: %+v", ps.Expedition)
	return 0
}

func TestASmallShipTakesACrewDown(t *testing.T) {
	const id = "core-3-p1"
	w, ps, _ := havenWorld(t, id)
	p := &ps.Player
	ship := sendBoat(t, w, ps, id, "ore")
	e, s := ps.Expedition, p.ShipByID(ship)
	if !s.Away || e.Ship != ship || e.Flying != catalog.FlyingDown || p.Boat == nil || len(w.crewViewLocked(ps).Boats) != 2 {
		t.Fatalf("%+v, boat %+v, ship %+v", e, p.Boat, s)
	}
	// Until it is back, nobody can have the ship, and its place is kept.
	for _, cmd := range []string{`{"type":"BOARD_SHIP","shipId":%d}`, `{"type":"FIT_PART","shipId":%d,"slot":"bay","index":0,"partId":""}`} {
		refuse(t, w, "worker", fmt.Sprintf(cmd, ship))
	}
	if !slices.Contains(p.Flown().Carries, ship) {
		t.Error("its place in the hangar is gone")
	}
	refuse(t, w, "worker", `{"type":"MOVE_ROVER","hex":1}`)
	down := boatUntil(t, w, ps, func() bool { return e.Flying == "" })
	refuse(t, w, "worker", `{"type":"USE_ITEM","item":"camp"}`) // they work by themselves
	work := boatUntil(t, w, ps, func() bool { return e.Flying == catalog.FlyingUp })
	p.X += 500 // the Haven does not wait where it was
	up := boatUntil(t, w, ps, func() bool { return ps.Expedition == nil })
	if s.Away || p.Boat != nil || len(e.Stored) == 0 && len(p.Cargo) == 0 {
		t.Errorf("came back with %v, %+v", p.Cargo, e)
	}
	if down < 2 || down > 60 || up < 2 || work < 60 || work > 15*60 {
		t.Errorf("%.0f s down, %.0f s of work, %.0f s up", down, work, up)
	}
	if m := ps.crewMember(1); m == nil || m.Trips == 0 || m.ReadyMs == 0 {
		t.Errorf("after the trip: %+v", m)
	}
}

// A crew by itself comes home with something from any planet, and nobody is hurt.
func TestACrewByItself(t *testing.T) {
	trips, goals, lost, found := 0, 0, 0, 0.0
	var planets []string
	t.Run("planets", func(t *testing.T) {
		w := newContractWorld(t)
		for _, sys := range []string{"core-2", "core-3", "core-5", "core-8", "core-12"} {
			for n := 1; n <= 3; n++ {
				if id := fmt.Sprintf("%s-p%d", sys, n); w.planetLocked(id) != nil {
					planets = append(planets, id)
				}
			}
		}
	})
	for _, id := range planets {
		for _, goal := range []string{"sites", "far", "ore"} {
			t.Run(id+" "+goal, func(t *testing.T) { // each on its own, or their worlds all stay open at once
				w, ps, _ := havenWorld(t, id)
				ps.Player.Cargo = map[catalog.ResourceID]int{}
				sendBoat(t, w, ps, id, goal)
				e := ps.Expedition
				boatUntil(t, w, ps, func() bool { return ps.Expedition == nil })
				trips++
				if planet.GoalReached(e) {
					goals++
				}
				value := 0.0
				for rid, c := range ps.Player.Cargo {
					value += float64(c) * float64(catalog.Resources[rid].BasePrice)
				}
				found += value
				if len(e.Haul) > 0 || e.Hex != e.Landing {
					lost++
				}
				if value == 0 || slices.ContainsFunc(ps.Crew.Members, func(m catalog.CrewMember) bool { return m.Hurt }) {
					t.Errorf("worth %.0f, %+v", value, e)
				}
				t.Logf("%d steps, goal %d, worth %.0f", e.Steps, e.Done, value)
			})
		}
	}
	t.Logf("%d trips, %d goals, worth %.0f on average", trips, goals, found/float64(trips))
	if trips < 20 || goals < trips/2 || lost > 0 {
		t.Errorf("%d trips, %d goals, %d lost", trips, goals, lost)
	}
}

func TestAPilotTakesOver(t *testing.T) {
	const id = "core-3-p1"
	w, ps, _ := havenWorld(t, id)
	sendBoat(t, w, ps, id, "far")
	e := ps.Expedition
	boatUntil(t, w, ps, func() bool { return e.Steps > 3 && e.Site == nil })
	must(t, w, "worker", map[string]any{"type": "CREW_ALONE", "on": false})
	at := e.Hex
	for range 400 {
		w.stepBoatLocked(ps, 0.25)
	}
	if e.Hex != at {
		t.Error("they went on by themselves")
	}
	walk(t, w, ps)
	if e.Hex == at {
		t.Error("they did not listen")
	}
	// Called back, they walk to their ship first.
	must(t, w, "worker", map[string]any{"type": "END_EXPEDITION"})
	if e.Hex != e.Landing && (e.Flying != "" || !e.Alone || !e.Homeward) {
		t.Errorf("%+v", e)
	}
	boatUntil(t, w, ps, func() bool { return ps.Expedition == nil })
}

func TestTurnedBackInTheAir(t *testing.T) {
	const id = "core-3-p1"
	w, ps, _ := havenWorld(t, id)
	ship := sendBoat(t, w, ps, id, "far")
	w.stepBoatLocked(ps, 1)
	must(t, w, "worker", map[string]any{"type": "END_EXPEDITION"})
	boatUntil(t, w, ps, func() bool { return ps.Expedition == nil })
	if ps.Player.ShipByID(ship).Away || ps.crewMember(1).ReadyMs != 0 {
		t.Error("they are tired from sitting in a ship")
	}
}

func TestTheHavenJumpsAway(t *testing.T) {
	const id = "core-3-p1"
	w, ps, later := havenWorld(t, id)
	ship := sendBoat(t, w, ps, id, "sites")
	e := ps.Expedition
	boatUntil(t, w, ps, func() bool { return e.Steps > 2 })
	if err := w.groundHoldsShipLocked(ps); err != nil {
		t.Fatalf("held back: %v", err)
	}
	home := ps.CurrentSystemID
	w.leaveCrewLocked(ps)
	ps.CurrentSystemID = "core-7"
	// They finish, and then wait at their ship.
	boatUntil(t, w, ps, func() bool { return e.Homeward && e.Hex == e.Landing })
	for range 200 {
		w.stepBoatLocked(ps, 0.25)
	}
	if e.Flying != "" || ps.Expedition == nil || w.expeditionViewLocked(ps).WaitHours != 7*24 {
		t.Fatalf("%+v", e)
	}
	ps.CurrentSystemID = home
	w.meetCrewLocked(ps)
	boatUntil(t, w, ps, func() bool { return ps.Expedition == nil })

	// Or they come after it, for free, when told to or after a week.
	for _, told := range []bool{true, false} {
		for i := range ps.Crew.Members {
			ps.Crew.Members[i].ReadyMs = 0
		}
		sendBoat(t, w, ps, id, "sites")
		w.leaveCrewLocked(ps)
		ps.CurrentSystemID = "core-7"
		before := ps.Player.Credits
		if told {
			must(t, w, "worker", map[string]any{"type": "END_EXPEDITION"})
		} else {
			*later += 7*24*time.Hour + time.Minute
			w.stepCrewLocked(ps)
		}
		if ps.Expedition != nil || ps.Player.ShipByID(ship).Away || ps.Player.Credits != before {
			t.Errorf("told %v: %+v, %d cr of %d", told, ps.Expedition, ps.Player.Credits, before)
		}
		ps.CurrentSystemID = home
	}
}

func TestTheyWaitForTheEndOfAFight(t *testing.T) {
	const id = "core-3-p1"
	w, ps, _ := havenWorld(t, id)
	sendBoat(t, w, ps, id, "far")
	e := ps.Expedition
	boatUntil(t, w, ps, func() bool { return e.Flying == catalog.FlyingUp })
	ps.CombatLeft = 10
	refuse(t, w, "worker", `{"type":"START_EXPEDITION","planetId":"core-3-p2","crew":[2],"boat":`+strconv.Itoa(ps.Player.Flown().Carries[0])+`}`)
	for range 400 {
		w.stepBoatLocked(ps, 0.25)
	}
	if ps.Expedition == nil || e.Flying != catalog.FlyingUp {
		t.Fatal("they docked in the middle of a fight")
	}
	ps.CombatLeft = 0
	boatUntil(t, w, ps, func() bool { return ps.Expedition == nil })
}

func TestTheHavenIsBeatenWithACrewOut(t *testing.T) {
	const id = "core-3-p1"
	for _, others := range []bool{true, false} {
		w, ps, _ := havenWorld(t, id)
		p := &ps.Player
		star := w.stars[ps.CurrentSystemID]
		star.Security = catalog.SecurityFrontier
		w.stars[ps.CurrentSystemID] = star
		ship := sendBoat(t, w, ps, id, "sites")
		haven, e := p.Flown(), ps.Expedition
		boatUntil(t, w, ps, func() bool { return e.Steps > 2 })
		if !others {
			haven.Carries = catalog.Hangar{ship}
		}
		w.destroyPlayerShipLocked(ps, "test")
		if !haven.Crippled || ps.CurrentSystemID != star.ID {
			t.Fatalf("crippled %v, in %s", haven.Crippled, ps.CurrentSystemID)
		}
		if others {
			if p.ShipID == ship || ps.Expedition == nil || !p.ShipByID(ship).Away {
				t.Fatalf("flies %d, %+v", p.ShipID, ps.Expedition)
			}
			boatUntil(t, w, ps, func() bool { return ps.Expedition == nil })
			if !slices.Contains(p.ShipByID(haven.ID).Carries, ship) {
				t.Error("it did not go back to the wreck")
			}
		} else if p.ShipID != ship || ps.Expedition != nil || p.Flown().Away {
			t.Errorf("flies %d, not the one with the crew: %+v", p.ShipID, ps.Expedition)
		}
	}
}

func TestWhoCanSendASmallShip(t *testing.T) {
	const id = "core-3-p1"
	w, ps, _ := havenWorld(t, id)
	ship := ps.Player.Flown().Carries[0]
	send := func(boat int, crew string) string {
		return fmt.Sprintf(`{"type":"START_EXPEDITION","planetId":"%s","boat":%d,"crew":%s,"goal":"far"}`, id, boat, crew)
	}
	for _, cmd := range []string{send(99, "[1]"), send(ps.Player.ShipID, "[1]"), send(ship, "[99]"), send(ship, "[]")} {
		refuse(t, w, "worker", cmd)
	}
	if rec := ps.PlanetRecords[id]; rec != nil && strings.Trim(rec.Known, "0") != "" {
		t.Error("a planet was scanned by nobody")
	}
	do(t, w, "worker", fmt.Sprintf(`{"type":"BOARD_SHIP","shipId":%d}`, ship))
	refuse(t, w, "worker", send(ps.Player.ShipOf(catalog.HullHaven).Carries[0], "[1]"))
}

func TestAFullHangarAsks(t *testing.T) {
	w, ps, _ := flying(t, ToolEverything)
	if err := w.UseTestTool(ps.ID, ToolHaven); err != nil {
		t.Fatal(err)
	}
	p := &ps.Player
	haven, in := p.ShipID, slices.Clone(p.Flown().Carries)
	other := addShip(p, catalog.HullKestrel)
	cradle := w.ensureSystem("core-0").State.Stations[0]
	ps.CurrentSystemID, p.DockedStationID = "core-0", &cradle.ID
	cmd := func(head string, id, out int) string {
		return fmt.Sprintf(`{"type":"%s","shipId":%d,"out":%d}`, head, id, out)
	}
	for _, out := range []int{0, 99, other} {
		if err := send(w, ps.ID, "%s", cmd("STOW_SHIP", other, out)); err == nil || !strings.Contains(err.Error(), "is full") {
			t.Errorf("without a ship to take out: %v", err)
		}
	}
	do(t, w, ps.ID, cmd("STOW_SHIP", other, in[1]))
	if !slices.Equal(p.Flown().Carries, catalog.Hangar{in[0], in[2], other}) {
		t.Fatalf("carries %v", p.Flown().Carries)
	}
	// The same on coming aboard in a fourth ship, which can also be the one to stay.
	do(t, w, ps.ID, fmt.Sprintf(`{"type":"BOARD_SHIP","shipId":%d}`, in[1]))
	if err := send(w, ps.ID, "%s", cmd("BOARD_SHIP", haven, 0)); err == nil || !strings.Contains(err.Error(), "is full") || p.ShipID != in[1] {
		t.Errorf("came aboard: %v", err)
	}
	do(t, w, ps.ID, cmd("BOARD_SHIP", haven, in[1]))
	if p.ShipID != haven || !slices.Equal(p.Flown().Carries, catalog.Hangar{in[0], in[2], other}) {
		t.Errorf("flies %d with %v", p.ShipID, p.Flown().Carries)
	}
	do(t, w, ps.ID, fmt.Sprintf(`{"type":"BOARD_SHIP","shipId":%d}`, in[1]))
	do(t, w, ps.ID, cmd("BOARD_SHIP", haven, other))
	if !slices.Equal(p.Flown().Carries, catalog.Hangar{in[0], in[2], in[1]}) {
		t.Errorf("carries %v", p.Flown().Carries)
	}
}
