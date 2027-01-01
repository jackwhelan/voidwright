package sim

import (
	"encoding/json"
	"math"
	"strconv"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

func TestACruiserWaitsWhereItWasLeft(t *testing.T) {
	open := storetest.New(t)
	st := open()
	w, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	js, _ := w.RegisterNewPlayer("p1", "Ace")
	if err := st.CreatePlayer(t.Context(), store.PlayerRecord{ID: "p1", Callsign: "Ace", CurrentSystemID: "core-0", StateJSON: js}); err != nil {
		t.Fatal(err)
	}
	ps := w.players["p1"]
	p := &ps.Player
	cradle := w.ensureSystem("core-0").State.Stations[0]
	p.DockedStationID, p.X, p.Y = &cradle.ID, cradle.X, cradle.Y
	if err := w.UseTestTool("p1", ToolCruiser); err != nil {
		t.Fatal(err)
	}
	cruiser, vesper := p.ShipID, p.ShipOf(catalog.HullVesper).ID
	p.Cargo, p.Hull = map[catalog.ResourceID]int{"ferrite": 120}, p.Hull/2
	hull, fuel := p.Hull, p.Fuel
	if err := w.boardShipLocked(ps, vesper, false); err != nil {
		t.Fatal(err)
	}
	at := p.ShipByID(cruiser).Place
	if at == nil || at.StationID != cradle.ID || at.Cargo["ferrite"] != 120 || len(p.Cargo) != 0 || math.Abs(at.Fuel+p.Fuel-fuel) > 1e-6 || p.Fuel != w.computeStats(ps).MaxFuel {
		t.Fatalf("left %+v, with %v and %.0f fuel in the Vesper", at, p.Cargo, p.Fuel)
	}
	if got := w.vesselsLocked("core-0"); len(got) != 1 || got[0].ShipID != cruiser || got[0].StationID != cradle.ID {
		t.Errorf("others see %+v", got)
	}
	// Nothing on it can be reached from elsewhere.
	ps.CurrentSystemID, p.DockedStationID = "core-1", nil
	board := `{"type":"BOARD_SHIP","shipId":` + strconv.Itoa(cruiser) + `}`
	refuse(t, w, "p1", board)
	if w.fitPartLocked(ps, cruiser, partPlace{Slot: placeMount}, "") == nil || hasOther(p, "autocannon_h", vesper) {
		t.Error("its parts were taken from another system")
	}

	w.WaitForSaves()
	w.saveAll()
	w.WaitForSaves()
	if w, err = NewWorld(42077, 20, open()); err != nil {
		t.Fatal(err)
	}
	ps = w.players["p1"]
	p = &ps.Player
	refuse(t, w, "p1", board)
	ps.CurrentSystemID = "core-0"
	refuse(t, w, "p1", board) // not docked there
	p.DockedStationID, p.Cargo = &cradle.ID, map[catalog.ResourceID]int{"ferrite": 10}
	left := p.ShipByID(cruiser).Place.Fuel + p.Fuel
	do(t, w, "p1", board)
	if p.ShipID != cruiser || p.Cargo["ferrite"] != 130 || math.Abs(p.Hull-hull) > 1 || math.Abs(p.Fuel-left) > 1e-6 || p.Flown().Place != nil {
		t.Errorf("aboard with %v, %.0f hull of %.0f, %.0f fuel of %.0f", p.Cargo, p.Hull, hull, p.Fuel, left)
	}
	w.frameNo += slowEvery
	if got := w.vesselsLocked("core-0"); len(got) != 0 {
		t.Errorf("still there: %+v", got)
	}
}

func TestACruiserOutlivesItsStation(t *testing.T) {
	w, ps, _ := cruiserAmong(t)
	p := &ps.Player
	cruiser := p.ShipID
	if err := w.boardShipLocked(ps, p.ShipOf(catalog.HullVesper).ID, false); err != nil {
		t.Fatal(err)
	}
	at := p.ShipByID(cruiser).Place
	at.StationID = "a station that was taken down"
	x, y := at.X, at.Y
	board := `{"type":"BOARD_SHIP","shipId":` + strconv.Itoa(cruiser) + `}`
	p.X = x + 900
	refuse(t, w, ps.ID, board)
	p.X = x + 100
	// Too much cargo changes nothing.
	p.Cargo = map[catalog.ResourceID]int{"ferrite": 5000}
	refuse(t, w, ps.ID, board)
	if p.Cargo["ferrite"] != 5000 || p.ShipByID(cruiser).Place == nil {
		t.Error("a refusal moved things")
	}
	p.Cargo = map[catalog.ResourceID]int{}
	do(t, w, ps.ID, board)
	if p.ShipID != cruiser || p.X != x || p.Y != y || p.DockedStationID != nil {
		t.Errorf("aboard ship %d at %.0f, %.0f", p.ShipID, p.X, p.Y)
	}
}

// A save may hold an order to mine in a ship without lasers. JSON has no number for how long that takes.
func TestSnapshotOfMiningWithoutLasers(t *testing.T) {
	w, _ := NewWorld(42077, 20, nil)
	_, _ = w.RegisterNewPlayer("p", "P")
	if err := w.UseTestTool("p", ToolCruiser); err != nil {
		t.Fatal(err)
	}
	ps := w.players["p"]
	ps.Player.Order = catalog.ShipOrder{Type: "MINE", TargetID: w.ensureSystem(ps.CurrentSystemID).State.Asteroids[0].ID}
	if _, err := json.Marshal(w.ownSnapshotLocked(ps)); err != nil {
		t.Error(err)
	}
}

func TestResearchQueueIsNeverNull(t *testing.T) {
	w, _ := NewWorld(42077, 20, nil)
	_, _ = w.RegisterNewPlayer("p", "P")
	ps := w.players["p"]
	ps.ResearchQueue = nil
	if js, _ := json.Marshal(w.ownSnapshotLocked(ps).ResearchQueue); string(js) != "[]" {
		t.Errorf("an empty queue is sent as %s", js)
	}
}
