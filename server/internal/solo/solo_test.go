package solo

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// device plays the part of the browser's storage.
type device map[string]string

func (d device) keep(g *Game) {
	for key, value := range g.TakeChanges() {
		if value == nil {
			delete(d, key)
		} else {
			d[key] = *value
		}
	}
}

func command(g *Game, cmd string) {
	g.Message(`{"v":1,"type":"cmd","payload":{"clientSeq":1,"command":` + cmd + `}}`)
}

func pilot(t *testing.T, g *Game) catalog.PlayerState {
	t.Helper()
	var p catalog.PlayerState
	if err := g.world.WithSnapshot(pilotID, false, func(s *catalog.SimStateSnapshot) { p = s.Player }); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestGameIsSavedAndContinued(t *testing.T) {
	disk := device{}
	g, err := Open(42077, nil)
	if err != nil {
		t.Fatal(err)
	}
	first := g.TakeMessages()
	if len(first) != 2 || !strings.Contains(first[0], `"type":"welcome"`) || !strings.Contains(first[1], `"full":true`) {
		t.Fatalf("a new game starts with %d messages, want a welcome and a full frame", len(first))
	}
	start := pilot(t, g)
	command(g, `{"type":"MOVE_TO","x":900,"y":400}`)
	if msgs := g.TakeMessages(); len(msgs) != 1 {
		t.Fatalf("a command was answered with %d messages, want 1 frame even while paused", len(msgs))
	}
	for range 100 {
		g.Tick(0.05)
	}
	moved := pilot(t, g)
	if moved.X == start.X {
		t.Fatal("the ship did not move")
	}
	g.Save()
	disk.keep(g)

	g, err = Open(42077, maps.Clone(disk))
	if err != nil {
		t.Fatal(err)
	}
	if p := pilot(t, g); p.X != moved.X || p.Y != moved.Y || p.Credits != moved.Credits {
		t.Fatalf("continued at %v,%v with %d cr, want %v,%v with %d", p.X, p.Y, p.Credits, moved.X, moved.Y, moved.Credits)
	}
}

func TestCommandsBetweenPlayersDoNothing(t *testing.T) {
	g, err := Open(42077, nil)
	if err != nil {
		t.Fatal(err)
	}
	g.TakeMessages()
	for _, kind := range notInSolo {
		command(g, `{"type":"`+kind+`","text":"hi","channel":"global"}`)
	}
	g.Message("not json")
	if msgs := g.TakeMessages(); len(msgs) != 0 {
		t.Fatalf("got answers: %v", msgs)
	}
}

// A save that cannot be read must stop the game, not start a new one that is saved over it.
func TestBrokenSaveIsNotReplaced(t *testing.T) {
	disk := device{}
	g, err := Open(42077, nil)
	if err != nil {
		t.Fatal(err)
	}
	disk.keep(g)
	for _, broken := range []string{"{", `{"id":"solo","callsign":"Pilot","stateJson":"{"}`} {
		save := maps.Clone(disk)
		save["player/solo"] = broken
		if _, err := Open(42077, save); err == nil {
			t.Errorf("%s was opened", broken)
		}
	}
	old := maps.Clone(disk)
	old["world/mapVersion"] = `1`
	if _, err := Open(42077, old); err == nil {
		t.Error("a save from another map was opened")
	}
	if !json.Valid([]byte(disk["player/solo"])) {
		t.Error("the save is not JSON")
	}
}

// What an empire is made of must be there after a restart, and keep working.
func TestEmpireSurvivesRestart(t *testing.T) {
	disk := device{}
	g, err := Open(42077, nil)
	if err != nil {
		t.Fatal(err)
	}
	disk.keep(g)
	// Edit the save, as earning all of this would take hours.
	var row, state map[string]any
	_ = json.Unmarshal([]byte(disk["player/solo"]), &row)
	_ = json.Unmarshal([]byte(row["stateJson"].(string)), &state)
	player, cargo := state["player"].(map[string]any), map[string]int{}
	for _, id := range catalog.ResourceOrder {
		cargo[string(id)] = 500
	}
	player["credits"], player["cargo"], player["dockedStationId"] = 5_000_000, cargo, "station-cradle-exchange"
	research := []string{}
	for id := range catalog.ResearchTree {
		research = append(research, string(id))
	}
	state["unlockedResearch"] = research
	js, _ := json.Marshal(state)
	row["stateJson"] = string(js)
	js, _ = json.Marshal(row)
	disk["player/solo"] = string(js)

	if g, err = Open(42077, maps.Clone(disk)); err != nil {
		t.Fatal(err)
	}
	disk.keep(g)
	snapshot := func() (s catalog.SimStateSnapshot) {
		_ = g.world.WithSnapshot(pilotID, false, func(now *catalog.SimStateSnapshot) { s = *now })
		return s
	}
	g.TakeMessages()
	command(g, `{"type":"BUILD_STRUCTURE","name":"Yard","grid":{"2,2":"core","2,1":"reactor","2,3":"reactor","3,2":"shipyard","1,2":"market"}}`)
	command(g, `{"type":"DEPLOY_OUTPOST","planetId":"`+snapshot().ActiveSystem.Planets[0].ID+`"}`)
	command(g, `{"type":"COMMISSION_FLEET_SHIP","role":"miner","homeSystemId":"core-0","targetSystemId":"core-0","resourceId":"ferrite"}`)
	for _, m := range g.TakeMessages() {
		if strings.Contains(m, "cmd_error") {
			t.Fatal(m)
		}
	}
	g.Save()
	disk.keep(g)

	if g, err = Open(42077, maps.Clone(disk)); err != nil {
		t.Fatal(err)
	}
	for range 1200 {
		g.Tick(0.05)
	}
	s := snapshot()
	if len(s.Structures) != 1 || s.Structures[0].Name != "Yard" || len(s.Structures[0].Grid) != 5 || !s.Structures[0].HasMarket {
		t.Errorf("stations after a restart: %+v", s.Structures)
	}
	if len(s.Outposts) != 1 || len(s.FleetShips) != 1 {
		t.Fatalf("%d outposts and %d AI ships after a restart, want 1 and 1", len(s.Outposts), len(s.FleetShips))
	}
	if s.FleetShips[0].State == "idle" {
		t.Error("the AI miner does nothing")
	}
}

func TestOffersOnTheExchangeAreSaved(t *testing.T) {
	d := device{}
	g, err := Open(42077, nil)
	if err != nil {
		t.Fatal(err)
	}
	command(g, `{"type":"DOCK","targetId":"station-cradle-exchange"}`)
	for range 1200 {
		if g.Tick(0.05); pilot(t, g).DockedStationID != nil {
			break
		}
	}
	command(g, `{"type":"TEST_TOOL","tool":"goods"}`)
	command(g, `{"type":"PLACE_MARKET_ORDER","side":"sell","resourceId":"ferrite","price":900,"quantity":2}`)
	for _, m := range g.TakeMessages() {
		if strings.Contains(m, "cmd_error") {
			t.Fatal(m)
		}
	}
	g.Save()
	d.keep(g)
	again, err := Open(42077, d)
	if err != nil {
		t.Fatal(err)
	}
	if welcome := strings.Join(again.TakeMessages(), ""); !strings.Contains(welcome, `"price":900`) {
		t.Fatal("the offer is gone after loading the save")
	}
}

func TestCommandsInALongPauseStartFromThen(t *testing.T) {
	g, err := Open(42077, nil)
	if err != nil {
		t.Fatal(err)
	}
	disk := device{}
	disk.keep(g)
	var row, state map[string]any
	_ = json.Unmarshal([]byte(disk["player/solo"]), &row)
	_ = json.Unmarshal([]byte(row["stateJson"].(string)), &state)
	state["player"].(map[string]any)["credits"] = 100_000
	state["warehouses"] = map[string]any{"core-0": map[string]int{"data_industrial": 100}}
	js, _ := json.Marshal(state)
	row["stateJson"] = string(js)
	js, _ = json.Marshal(row)
	disk["player/solo"] = string(js)
	if g, err = Open(42077, disk); err != nil {
		t.Fatal(err)
	}
	queue := func() (q []catalog.ResearchJob) {
		_ = g.world.WithSnapshot(pilotID, false, func(s *catalog.SimStateSnapshot) { q = slices.Clone(s.ResearchQueue) })
		return q
	}
	pause := func(d time.Duration) { g.ticked = g.ticked.Add(-d) }
	g.Tick(0.05)
	g.TakeMessages()
	command(g, `{"type":"QUEUE_RESEARCH","researchId":"module_tuning"}`)
	if len(queue()) != 1 {
		t.Fatalf("nothing is being researched: %.300s", g.TakeMessages()[0])
	}

	// What was there before gets the whole pause once, and what comes during it nothing.
	pause(11 * time.Minute)
	command(g, `{"type":"QUEUE_RESEARCH","researchId":"field_repairs"}`)
	command(g, `{"type":"QUEUE_RESEARCH","researchId":"deposit_analysis"}`)
	g.Tick(0.05)
	if q := queue(); len(q) != 2 || q[0].ID != "field_repairs" || q[0].SecLeft < 299 || q[1].SecLeft < 300 {
		t.Errorf("after the pause: %+v", q)
	}

	// Short pauses are no time away, however many follow each other.
	pause(9 * time.Minute)
	command(g, `{"type":"CANCEL_RESEARCH","researchId":"deposit_analysis"}`)
	pause(9 * time.Minute)
	g.Tick(0.05)
	if q := queue(); len(q) != 1 || q[0].SecLeft < 299 {
		t.Errorf("after short pauses: %+v", q)
	}
}
