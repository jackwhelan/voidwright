package sim

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// frameClient rebuilds snapshots from frames, as src/client-view/transport.ts does.
type frameClient struct {
	feed          Feed
	time          float64
	tree          map[string]any
	peers         map[float64]map[string]any
	drones, shots map[string]map[string]any
	outposts      map[string]map[string]any
}

type frame struct {
	SimTime float64
	Full    bool
	Sys     struct {
		Set   map[string]any
		Peers struct {
			Join [][2]any
			Move [][]float64
			Gone []float64
		}
		Drones, Shots struct {
			Set  []map[string]any
			Gone []string
		}
	}
	Own      map[string]any
	Outposts struct {
		Set  []map[string]any
		Gone []string
	}
}

func setFields(into map[string]map[string]any, changes []map[string]any, gone []string) {
	for _, d := range changes {
		id := d["id"].(string)
		if into[id] == nil {
			into[id] = map[string]any{}
		}
		for key, v := range d {
			if into[id][key] = v; v == nil {
				delete(into[id], key)
			}
		}
	}
	for _, id := range gone {
		delete(into, id)
	}
}

func (c *frameClient) apply(t *testing.T, raw []byte) frame {
	t.Helper()
	var f frame
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatalf("bad frame: %v\n%s", err, raw)
	}
	dt := f.SimTime - c.time
	c.time = f.SimTime
	if f.Full {
		if c.tree == nil { // the app starts with what the welcome holds
			c.tree = map[string]any{"player": map[string]any{}, "multiplayer": map[string]any{}, "activeSystem": map[string]any{}, "offers": map[string]any{}}
		}
		c.peers = map[float64]map[string]any{}
		c.outposts = map[string]map[string]any{}
		c.drones, c.shots = map[string]map[string]any{}, map[string]map[string]any{}
	} else {
		for _, p := range c.tree["activeSystem"].(map[string]any)["planets"].([]any) {
			pl := p.(map[string]any)
			pl["orbitAngle"] = pl["orbitAngle"].(float64) + pl["orbitSpeed"].(float64)*dt
		}
	}
	for _, set := range []map[string]any{f.Sys.Set, f.Own} {
		for path, v := range set {
			if group, field, ok := strings.Cut(path, "."); ok {
				c.tree[group].(map[string]any)[field] = v
				if group == "offers" && v == nil {
					delete(c.tree[group].(map[string]any), field)
				}
			} else {
				c.tree[path] = v
			}
		}
	}
	for _, p := range c.peers {
		p["x"] = p["x"].(float64) + p["vx"].(float64)*dt
		p["y"] = p["y"].(float64) + p["vy"].(float64)*dt
	}
	move := func(m []float64) {
		for i, key := range []string{"x", "y", "vx", "vy", "angle", "shield", "hull"} {
			c.peers[m[0]][key] = m[i+1]
		}
	}
	for _, j := range f.Sys.Peers.Join {
		var m []float64
		for _, v := range j[0].([]any) {
			m = append(m, v.(float64))
		}
		c.peers[m[0]] = j[1].(map[string]any)
		move(m)
	}
	for _, m := range f.Sys.Peers.Move {
		move(m)
	}
	for _, n := range f.Sys.Peers.Gone {
		delete(c.peers, n)
	}
	for _, s := range c.shots {
		s["x"] = s["x"].(float64) + s["vx"].(float64)*dt
		s["y"] = s["y"].(float64) + s["vy"].(float64)*dt
	}
	for _, s := range f.Sys.Shots.Set {
		c.shots[s["id"].(string)] = s
	}
	for _, id := range f.Sys.Shots.Gone {
		delete(c.shots, id)
	}
	setFields(c.drones, f.Sys.Drones.Set, f.Sys.Drones.Gone)
	setFields(c.outposts, f.Outposts.Set, f.Outposts.Gone)
	return f
}

// sameEntities compares lists by ID. Numbers may differ by a little, and positions by more.
func sameEntities(t *testing.T, kind string, want []any, got map[string]map[string]any, off float64) {
	t.Helper()
	if len(want) != len(got) {
		t.Fatalf("client has %d %s, want %d", len(got), kind, len(want))
	}
	for _, e := range want {
		w := e.(map[string]any)
		g := got[w["id"].(string)]
		if len(g) != len(w) {
			t.Fatalf("%s: client has %v, want %v", kind, g, w)
		}
		for key, v := range w {
			n, isNum := v.(float64)
			if !isNum {
				if !reflect.DeepEqual(v, g[key]) {
					t.Fatalf("%s: %s is %v, want %v", kind, key, g[key], v)
				}
				continue
			}
			tolerance := 0.06
			if kind == "shots" && (key == "x" || key == "y") {
				tolerance = off
			}
			if h, ok := g[key].(float64); key != "life" && kind+key != "shotsvx" && kind+key != "shotsvy" && (!ok || math.Abs(h-n) > tolerance) {
				t.Fatalf("%s: %s is %v, want %v", kind, key, g[key], n)
			}
		}
	}
}

// check compares what the client worked out with the snapshot an older client would get.
func (c *frameClient) check(t *testing.T, w *World) {
	t.Helper()
	snap, err := w.buildSnapshotLocked(c.feed.PlayerID, false)
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]any
	_ = json.Unmarshal(encode(snap), &want)
	delete(want, "simTime")
	mp := want["multiplayer"].(map[string]any)
	peers := mp["peers"].([]any)
	delete(mp, "peers")
	sys := want["activeSystem"].(map[string]any)
	sameEntities(t, "drones", sys["drones"].([]any), c.drones, 0)
	sameEntities(t, "shots", sys["projectiles"].([]any), c.shots, shotMaxDrift+0.1)
	sameEntities(t, "outposts", want["outposts"].([]any), c.outposts, 0)
	delete(want, "outposts")
	delete(sys, "drones")
	delete(sys, "projectiles")
	planets := func(tree map[string]any) (out []float64) {
		for _, p := range tree["activeSystem"].(map[string]any)["planets"].([]any) {
			out = append(out, p.(map[string]any)["orbitAngle"].(float64))
		}
		return out
	}
	was, is := planets(want), planets(c.tree)
	for i := range was {
		if math.Abs(was[i]-is[i]) > 1e-6 {
			t.Fatalf("planet %d is at %v, want %v", i, is[i], was[i])
		}
	}
	for group, v := range want {
		fields, ok := v.(map[string]any)
		if !ok || (group != "player" && group != "multiplayer" && group != "activeSystem") {
			if !reflect.DeepEqual(v, c.tree[group]) {
				t.Fatalf("%s: client has %v, want %v", group, c.tree[group], v)
			}
			continue
		}
		for field, v := range fields {
			if got := c.tree[group].(map[string]any)[field]; field != "planets" && !reflect.DeepEqual(v, got) {
				t.Fatalf("%s.%s: client has %v, want %v", group, field, got, v)
			}
		}
		for field, got := range c.tree[group].(map[string]any) {
			if _, ok := fields[field]; !ok && got != nil && field != "peers" {
				t.Fatalf("%s.%s: client still has %v", group, field, got)
			}
		}
	}
	if len(c.peers) != len(peers)+1 && snap.Player.JumpTransit == nil {
		t.Fatalf("client sees %d ships and itself, want %d", len(c.peers)-1, len(peers))
	}
	for _, p := range peers {
		peer, found := p.(map[string]any), false
		for _, got := range c.peers {
			if got["playerId"] != peer["playerId"] {
				continue
			}
			found = true
			for _, key := range []string{"callsign", "hullId", "maxShield", "maxHull", "dockedStationId"} {
				if !reflect.DeepEqual(got[key], peer[key]) {
					t.Fatalf("ship %v has %s %v, want %v", peer["playerId"], key, got[key], peer[key])
				}
			}
			if off := math.Hypot(got["x"].(float64)-peer["x"].(float64), got["y"].(float64)-peer["y"].(float64)); off > 12 {
				t.Fatalf("ship %v is shown %.1f from where it is", peer["playerId"], off)
			}
		}
		if !found {
			t.Fatalf("ship %v is missing", peer["playerId"])
		}
	}
}

func crowd(tb testing.TB, n int) *World {
	w := newContractWorld(tb)
	for i := range n {
		id := fmt.Sprintf("pilot-%d", i)
		if _, err := w.RegisterNewPlayer(id, fmt.Sprintf("Pilot_%d", i)); err != nil {
			tb.Fatal(err)
		}
		w.AcceptRules(id, catalog.Rules.ConductVersion)
		w.SetPlayerOnline(id, true)
		ps := w.players[id]
		ps.Player.DockedStationID = nil
	}
	return w
}

func flyAbout(w *World, rng *rand.Rand, n int) {
	for i := range n {
		if rng.Intn(60) == 0 {
			_ = w.Dispatch(fmt.Sprintf("pilot-%d", i), fmt.Appendf(nil, `{"type":"MOVE_TO","x":%d,"y":%d}`, rng.Intn(1600)-800, rng.Intn(1600)-800))
		}
	}
}

// Frames only send what changed. A field that JSON leaves out when it is empty would never be seen to go back to that.
func TestThePilotsOwnFieldsAreAlwaysSent(t *testing.T) {
	typ := reflect.TypeFor[catalog.PlayerState]()
	for i := range typ.NumField() {
		if tag := typ.Field(i).Tag.Get("json"); strings.Contains(tag, "omitempty") {
			t.Errorf("%s is left out when empty, so clients would keep its old value", typ.Field(i).Name)
		}
	}
}

func TestFramesRebuildTheSnapshot(t *testing.T) {
	t.Parallel() // long, and only reads the rules
	const n = 8
	w, rng := crowd(t, n), rand.New(rand.NewSource(1))
	clients := make([]*frameClient, n)
	for i := range clients {
		clients[i] = &frameClient{feed: Feed{PlayerID: fmt.Sprintf("pilot-%d", i)}}
	}
	do := func(i int, format string, args ...any) {
		if err := w.Dispatch(clients[i].feed.PlayerID, fmt.Appendf(nil, format, args...)); err != nil {
			t.Fatalf("%s: %v", format, err)
		}
	}
	fulls := 0
	for step := range 1500 {
		flyAbout(w, rng, n)
		switch step {
		case 100:
			do(1, `{"type":"SEND_CHAT","channel":"system","text":"hi"}`)
			do(2, `{"type":"DOCK","targetId":"station-cradle-exchange"}`)
			do(3, `{"type":"MINE","targetId":"core-0-ast0"}`)
			do(4, `{"type":"SCAN_DEEP_SPACE"}`)
			do(4, `{"type":"SAVE_BUILD","name":"A","chassis":"vesper","mounts":["",""],"bays":["",""]}`)
		case 200:
			do(4, `{"type":"DELETE_BUILD","name":"A","chassis":"vesper"}`)
		case 300:
			w.players["pilot-5"].Charted["core-1"] = true
			do(5, `{"type":"JUMP_SYSTEM","targetSystemId":"core-1"}`)
		case 500:
			w.SetPlayerOnline("pilot-6", false)
		case 700:
			w.SetPlayerOnline("pilot-6", true)
			clients[7].feed.Reset() // it missed a message
		case 800: // a colony comes, has something to decide, and later goes
			addColony(t, w, "pilot-4", "core-0")
		case 850:
			w.players["pilot-4"].Outposts[0].Event = &catalog.ColonyEvent{ID: catalog.Planets.Events[0].ID, SecLeft: 999}
		case 870:
			w.players["pilot-4"].Outposts[0].Event = nil
		case 890:
			w.players["pilot-4"].Outposts = nil
		case 900:
			// A fight, with drones, shots and a wreck.
			ps := w.players["pilot-1"]
			sys := w.ensureSystem("cluster-vela-1")
			ps.CurrentSystemID, ps.Player.Hull = "cluster-vela-1", 1e6
			if len(sys.State.Drones) > 0 {
				ps.Player.X, ps.Player.Y = sys.State.Drones[0].X+60, sys.State.Drones[0].Y
			}
			ps.commands++
			ps.Player.Missiles = 8
			fitForTest(&ps.Player, "missiles_t1")
		}
		if step > 900 && step%20 == 0 {
			if d := w.ensureSystem("cluster-vela-1").State.Drones; len(d) > 0 {
				p := w.players["pilot-1"].Player
				do(1, `{"type":"AIM","angle":%f,"firing":true}`, math.Atan2(d[0].Y-p.Y, d[0].X-p.X)+0.4)
			}
		}
		w.Step(0.05)
		w.BeginFrame()
		compare := w.frameNo%slowEvery == 0
		for i, c := range clients {
			if compare {
				w.players[c.feed.PlayerID].commands++ // sends everything of the player's own
			}
			if f := c.apply(t, w.EncodeFrame(&c.feed)); f.Full {
				fulls++
			}
			if compare && !(i == 6 && step >= 500 && step < 700) {
				c.check(t, w)
			}
		}
	}
	// One each at the start, one for the missed message, and one for each move between systems.
	if fulls > n+4 {
		t.Fatalf("%d complete frames were sent", fulls)
	}
}

func TestOrdersShowInTheNextFrame(t *testing.T) {
	w := crowd(t, 1)
	c := &frameClient{feed: Feed{PlayerID: "pilot-0"}}
	w.players["pilot-0"].Player.Credits = 5000
	id := "station-cradle-exchange"
	w.players["pilot-0"].Player.DockedStationID = &id
	next := func() frame {
		w.BeginFrame()
		return c.apply(t, w.EncodeFrame(&c.feed))
	}
	next()
	if f := next(); f.Own["stats"] != nil || f.Own["player.credits"] != nil {
		t.Fatal("sent something that did not change")
	}
	if err := w.Dispatch("pilot-0", []byte(`{"type":"BUY_MODULE","moduleId":"tank_t2"}`)); err != nil {
		t.Fatal(err)
	}
	if f := next(); f.Own["stats"] == nil || f.Own["player.credits"] == nil {
		t.Fatal("the result of an order was not sent at once")
	}
}

func TestOthersSeeARefit(t *testing.T) {
	w := crowd(t, 2)
	c := &frameClient{feed: Feed{PlayerID: "pilot-0"}}
	see := func() (bool, []any) {
		w.BeginFrame()
		f := c.apply(t, w.EncodeFrame(&c.feed))
		for _, p := range c.peers {
			if p["playerId"] == "pilot-1" {
				return len(f.Sys.Peers.Join) > 0, p["mounts"].([]any)
			}
		}
		t.Fatal("the other ship is missing")
		return false, nil
	}
	see()
	if again, _ := see(); again {
		t.Fatal("a ship that did not change was described again")
	}
	fitForTest(&w.players["pilot-1"].Player, "lance_t2")
	if again, mounts := see(); !again || mounts[0] != "lance_t2" {
		t.Fatalf("after a refit others see %v", mounts)
	}
}

func BenchmarkCrowd(b *testing.B) {
	for _, n := range []int{10, 100, 200} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			w, rng := crowd(b, n), rand.New(rand.NewSource(1))
			feeds := make([]Feed, n)
			for i := range feeds {
				feeds[i].PlayerID = fmt.Sprintf("pilot-%d", i)
			}
			sent := 0
			b.ResetTimer()
			for range b.N {
				flyAbout(w, rng, n)
				w.Step(0.05)
				w.BeginFrame()
				for i := range feeds {
					sent += len(w.EncodeFrame(&feeds[i]))
				}
			}
			b.ReportMetric(float64(sent)/float64(b.N*n), "bytes/frame")
		})
	}
}

// What is encoded once for several players must equal what a complete snapshot holds.
func TestSharedListsMatchTheSnapshot(t *testing.T) {
	w, all, _ := oldWorld(t, 12)
	for _, ps := range all {
		ps.CurrentSystemID = all[0].CurrentSystemID
	}
	w.sharedStructures[1].AccessMode = catalog.AccessPrivate
	for range 2 {
		w.BeginFrame()
		for _, ps := range all {
			snap, err := w.BuildSnapshot(ps.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := string(w.encodeStructuresLocked(ps)), string(encode(snap.Multiplayer.SharedStructures)); got != want || len(got) < 10 {
				t.Fatalf("stations: %s\nwant %s", got, want)
			}
		}
	}
}

func TestTradesShowInTime(t *testing.T) {
	w := marketWorld(t)
	setCargo(w, "worker", 20)
	clients := map[string]*frameClient{}
	next := func() (own, others bool) {
		w.Step(0.05)
		w.BeginFrame()
		for _, id := range []string{"worker", "issuer"} {
			if clients[id] == nil {
				clients[id] = &frameClient{feed: Feed{PlayerID: id}}
			}
			f := clients[id].apply(t, w.EncodeFrame(&clients[id].feed))
			if id == "worker" {
				own = f.Own["orders"] != nil // their own are not among the offers
			} else {
				others = f.Own["offers.ferrite"] != nil
			}
		}
		return own, others
	}
	next()
	do(t, w, "worker", `{"type":"PLACE_MARKET_ORDER","side":"sell","resourceId":"ferrite","price":9,"quantity":5}`)
	own, seen := next()
	if !own {
		t.Fatal("a pilot did not see their own order at once")
	}
	for range bookEvery {
		_, others := next()
		seen = seen || others
	}
	if !seen {
		t.Fatal("the other pilot did not see the order within a second")
	}
}
