package solo

import (
	"encoding/json"
	"maps"
	"strings"
	"testing"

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
