package sim

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// What a client is sent, and what it must then have. tests/messages.test.ts replays it through the
// client's own code, so the two sides cannot drift apart while the tests of each still pass.
type recordedMessages struct {
	Welcome    any               `json:"welcome"`    // without the map, which clients make themselves
	RelayLinks any               `json:"relayLinks"` // which clients work out
	Steps      []recordedStep    `json:"steps"`
	Surfaces   []recordedSurface `json:"surfaces"`
}

type recordedStep struct {
	Delta any    `json:"delta"`
	After string `json:"after,omitempty"` // what just happened, where there is a snapshot to compare
	Want  any    `json:"want,omitempty"`
}

type recordedSurface struct {
	Type    string `json:"type"`
	Payload any    `json:"payload"`
	Want    any    `json:"want"`
}

// withoutTimes is v as JSON with every time of day at 1 and lists in order of ID, so that recording it again gives
// the same.
func withoutTimes(v any) any {
	out := toJSON(v)
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case object:
			for k, x := range v {
				if n, ok := x.(float64); ok && n > 1e12 {
					v[k] = 1.0
				}
				walk(x)
			}
		case []any:
			for _, x := range v {
				walk(x)
			}
			id := func(x any) string {
				o, _ := x.(object)
				id, _ := o["id"].(string)
				return id
			}
			slices.SortStableFunc(v, func(a, b any) int { return strings.Compare(id(a), id(b)) })
		}
	}
	walk(out)
	return out
}

func TestRecordedMessages(t *testing.T) {
	w := crowd(t, 2)
	day := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC) // jobs and crew for hire change every day
	w.now = func() time.Time { return day }
	delete(w.players, "issuer")
	delete(w.players, "worker")
	me, mate := w.players["pilot-0"], w.players["pilot-1"]
	w.SetPlayerOnline("pilot-1", false)
	for i, sys := range []string{"core-1", "core-2", "core-3", "cluster-vela-1"} {
		relay(w, sys, sys, mate.ID, 0)
		w.sharedStructures[i].RelayRangeLY = float64(8 * i) // the first reaches any distance
	}
	feed := Feed{PlayerID: me.ID}
	var got recordedMessages
	snapshot := func() any {
		snap, err := w.BuildSnapshot(me.ID)
		if err != nil {
			t.Fatal(err)
		}
		snap.KnownStars, snap.Clusters = nil, nil
		return withoutTimes(snap)
	}
	do := func(ps *PlayerSession, command string) {
		t.Helper()
		if err := w.Dispatch(ps.ID, []byte(command)); err != nil {
			t.Fatalf("%s: %v", command, err)
		}
	}
	got.Welcome, got.RelayLinks = snapshot(), w.relayLinksLocked(me.ID)

	seen := map[string]bool{}
	for step := range 200 {
		switch step {
		case 10:
			w.SetPlayerOnline("pilot-1", true) // joins
			do(mate, `{"type":"MOVE_TO","x":500,"y":-200}`)
			do(me, `{"type":"SCAN_DEEP_SPACE"}`)
		case 30:
			do(me, `{"type":"SAVE_BUILD","name":"A","chassis":"vesper","mounts":["",""],"bays":["",""]}`)
			fitForTest(&mate.Player, "lance_t2")
		case 40: // a wing, and what its pilots do
			do(me, `{"type":"ASK_WING","playerId":"pilot-1"}`)
			do(mate, `{"type":"ANSWER_WING","playerId":"pilot-0","yes":true}`)
			me.party.id = "wing-1" // otherwise the time
			do(mate, `{"type":"FOLLOW_WING","on":true}`)
			do(mate, `{"type":"WING_CALL","call":"wait"}`)
		case 50:
			do(mate, `{"type":"LEAVE_WING"}`)
			w.SetPlayerOnline("pilot-1", false) // leaves
			addColony(t, w, me.ID, "core-0")
			me.Outposts[0].Event = &catalog.ColonyEvent{ID: catalog.Planets.Events[0].ID, SecLeft: 999}
			me.commands++
		case 65: // fields and whole things that go
			me.Outposts[0].Event = nil
			do(me, `{"type":"DELETE_BUILD","name":"A","chassis":"vesper"}`)
		case 80: // to a system with drones
			sys := w.ensureSystem("cluster-vela-1")
			me.CurrentSystemID, me.Player.Hull = "cluster-vela-1", 1e6
			me.Charted["cluster-vela-1"] = true
			me.Player.X, me.Player.Y = sys.State.Drones[0].X+60, sys.State.Drones[0].Y
			me.Player.Missiles = 8
			fitForTest(&me.Player, "missiles_t1")
			me.commands++
		case 130:
			feed.Reset() // a message got lost
		case 150:
			me.Outposts = nil
			me.commands++
		}
		if step > 80 && step%10 == 0 {
			if d := w.ensureSystem("cluster-vela-1").State.Drones; len(d) > 0 {
				aim, _ := json.Marshal(object{"type": "AIM", "angle": math.Atan2(d[0].Y-me.Player.Y, d[0].X-me.Player.X) + 0.3, "firing": step < 180})
				do(me, string(aim))
			}
		}
		w.Step(0.05)
		w.BeginFrame()
		after := map[int]string{9: "the start", 19: "another ship joined", 39: "a refit and a saved build", 45: "a wing", 59: "a ship left and a colony came", 74: "an event and a build went",
			89: "a jump", 119: "a fight", 139: "a lost message", 164: "the colony went", 199: "the end"}[step]
		if after != "" {
			me.commands++ // sends all of the player's own
		}
		raw := w.EncodeFrame(&feed)
		for what, sign := range map[string]string{"a ship joining": `"join":[[`, "a ship leaving": `"gone":[2]`, "a shot": `"shots":{"set":[{`, "a field that goes": `:null`, "a beam": `"kind":"`} {
			seen[what] = seen[what] || bytes.Contains(raw, []byte(sign))
		}
		s := recordedStep{Delta: withoutTimes(json.RawMessage(raw)), After: after}
		if after != "" {
			s.Want = snapshot()
		}
		got.Steps = append(got.Steps, s)
	}
	for _, what := range []string{"a ship joining", "a ship leaving", "a shot", "a field that goes", "a beam"} {
		if !seen[what] {
			t.Errorf("the messages never show %s", what)
		}
	}

	// A planet is sent whole, and then what changes.
	w.broadcastFn = func(ev BroadcastEvent) {
		if ev.Type == "surface" || ev.Type == "surface_change" {
			got.Surfaces = append(got.Surfaces, recordedSurface{Type: ev.Type, Payload: withoutTimes(ev.Payload)})
		}
	}
	me.Player.Aim, me.CurrentSystemID = nil, catalog.CoreHomeSystemID
	pl := w.ensureSystem(me.CurrentSystemID).State.Planets[0]
	look := func(command string) {
		me.Player.X, me.Player.Y = math.Cos(pl.OrbitAngle)*pl.OrbitRadius, math.Sin(pl.OrbitAngle)*pl.OrbitRadius
		do(me, command)
		last := &got.Surfaces[len(got.Surfaces)-1]
		last.Want = withoutTimes(me.views[slices.IndexFunc(me.views, func(v *planetView) bool { return v.planetID == pl.ID })].sent)
	}
	look(`{"type":"VIEW_PLANET","planetId":"` + pl.ID + `"}`)
	look(`{"type":"SURVEY_PLANET","planetId":"` + pl.ID + `"}`)
	look(`{"type":"SURVEY_PLANET","planetId":"` + pl.ID + `","focus":"minerals","sector":0}`)

	const path = "testdata/messages.json"
	if *update {
		raw, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(raw, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	var want any
	readTestdata(t, "messages.json", &want)
	diffJSON(t, "", toJSON(got), want)
}
