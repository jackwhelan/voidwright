package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/jackwhelan/voidwright/server/internal/catalog"
	gateway "github.com/jackwhelan/voidwright/server/internal/net"
	"github.com/jackwhelan/voidwright/server/internal/sim"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

// countedConn counts what comes over the wire, after compression.
type countedConn struct {
	net.Conn
	n *atomic.Int64
}

func (c countedConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.n.Add(int64(n))
	return n, err
}

// bot plays one pilot. Like the app it keeps a copy of the world up to date from the server's changes,
// and it only acts on what is in there.
type bot struct {
	sim.LoadPilot
	run   *run1
	token string
	zip   bool // on mobile data
	rng   *rand.Rand
	bytes atomic.Int64

	write sync.Mutex
	conn  *websocket.Conn

	mu       sync.Mutex
	fields   map[string]json.RawMessage
	drones   map[string]map[string]json.RawMessage
	outposts map[string]map[string]json.RawMessage
	surface  struct {
		PlanetID      string
		Width, Height int
	}
	last          time.Time // when the last update came
	simTime       float64
	online        bool
	updates, lost int
	full          int
	gaps, pings   []float64      // ms
	size          map[string]int // bytes of each field, before compression
	clockAt       time.Time
	clockSim      float64
	sent          map[string]int
	refused       map[string]map[string]int
	seqs          map[int64]string
	seq           int64

	place, step int // of the role
}

// frame is an update as the server writes it. What no role looks at is left out.
type frame struct {
	SimTime float64
	Full    bool
	Sys     struct {
		Set    map[string]json.RawMessage
		Drones struct {
			Set  []map[string]json.RawMessage
			Gone []string
		}
	}
	Own      map[string]json.RawMessage
	Outposts struct {
		Set  []map[string]json.RawMessage
		Gone []string
	}
}

func (b *bot) connect() error {
	d := websocket.Dialer{HandshakeTimeout: 20 * time.Second, EnableCompression: b.zip}
	d.NetDialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		c, err := (&net.Dialer{}).DialContext(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		return countedConn{c, &b.bytes}, nil
	}
	url := fmt.Sprintf("%s/ws?token=%s&d=1&p=%d&map=%d", strings.Replace(b.run.srv.base, "http", "ws", 1), b.token, gateway.ClientVersion, universe.MapVersion)
	if b.zip {
		url += "&z=1"
	}
	conn, _, err := d.Dial(url, http.Header{})
	if err != nil {
		return err
	}
	b.write.Lock()
	b.conn = conn
	b.write.Unlock()
	b.mu.Lock()
	b.last, b.clockAt, b.seqs = time.Time{}, time.Time{}, map[int64]string{}
	b.mu.Unlock()
	return nil
}

// live stays connected, waiting longer after each failure as the app does.
func (b *bot) live(ctx context.Context) {
	for tries := 0; ctx.Err() == nil; tries++ {
		if b.connect() == nil {
			if b.read() {
				tries = 0
			}
			b.mu.Lock()
			if b.online && ctx.Err() == nil {
				b.lost++
			}
			b.online = false
			b.mu.Unlock()
		}
		time.Sleep(time.Duration(min(15_000, 1000*math.Pow(1.7, float64(tries)))) * time.Millisecond)
	}
}

func (b *bot) read() (worked bool) {
	defer b.conn.Close()
	for {
		_, raw, err := b.conn.ReadMessage()
		if err != nil {
			return worked
		}
		now := time.Now()
		var env struct {
			Type    string
			Payload json.RawMessage
		}
		if json.Unmarshal(raw, &env) != nil {
			continue
		}
		b.mu.Lock()
		switch env.Type {
		case "delta":
			worked = true
			b.apply(env.Payload, now)
		case "pong":
			var p struct{ ClientTimeMs int64 }
			_ = json.Unmarshal(env.Payload, &p)
			b.pings = append(b.pings, float64(now.UnixMicro()-p.ClientTimeMs)/1000)
		case "cmd_error":
			var p struct {
				ClientSeq     int64
				Code, Message string
			}
			_ = json.Unmarshal(env.Payload, &p)
			if b.refused[b.seqs[p.ClientSeq]] == nil {
				b.refused[b.seqs[p.ClientSeq]] = map[string]int{}
			}
			b.refused[b.seqs[p.ClientSeq]][p.Code+" "+p.Message]++
		case "surface":
			_ = json.Unmarshal(env.Payload, &b.surface)
		}
		b.mu.Unlock()
	}
}

func merge(into map[string]map[string]json.RawMessage, set []map[string]json.RawMessage, gone []string) {
	for _, d := range set {
		var id string
		_ = json.Unmarshal(d["id"], &id)
		if into[id] == nil {
			into[id] = map[string]json.RawMessage{}
		}
		for k, v := range d {
			into[id][k] = v
		}
	}
	for _, id := range gone {
		delete(into, id)
	}
}

func (b *bot) apply(raw json.RawMessage, now time.Time) {
	var f frame
	if err := json.Unmarshal(raw, &f); err != nil {
		panic(err) // the test itself is wrong
	}
	if f.Full {
		b.full++
		b.drones, b.outposts = map[string]map[string]json.RawMessage{}, map[string]map[string]json.RawMessage{}
	}
	for _, set := range []map[string]json.RawMessage{f.Sys.Set, f.Own} {
		for k, v := range set {
			b.fields[k] = v
			b.size[k] += len(k) + len(v) + 4
		}
	}
	for _, d := range f.Sys.Drones.Set {
		for k, v := range d {
			b.size["(drones)"] += len(k) + len(v) + 4
		}
	}
	b.size["(all)"] += len(raw)
	merge(b.drones, f.Sys.Drones.Set, f.Sys.Drones.Gone)
	merge(b.outposts, f.Outposts.Set, f.Outposts.Gone)
	b.updates++
	if !b.last.IsZero() {
		b.gaps = append(b.gaps, float64(now.Sub(b.last).Microseconds())/1000)
	}
	b.last, b.simTime, b.online = now, f.SimTime, true
	if b.clockAt.IsZero() {
		b.clockAt, b.clockSim = now, f.SimTime
	}
}

func (b *bot) send(kind string, payload map[string]any) {
	body, _ := json.Marshal(map[string]any{"v": 1, "type": kind, "payload": payload})
	b.write.Lock()
	defer b.write.Unlock()
	if b.conn != nil {
		_ = b.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		_ = b.conn.WriteMessage(websocket.TextMessage, body)
	}
}

type args map[string]any

func (b *bot) do(command string, a args) {
	c := map[string]any{"type": command}
	for k, v := range a {
		c[k] = v
	}
	b.mu.Lock()
	b.seq++
	seq := b.seq
	b.sent[command]++
	b.seqs[seq] = command
	delete(b.seqs, seq-200)
	b.mu.Unlock()
	b.send("cmd", map[string]any{"clientSeq": seq, "command": c})
}

// get reads a field of the world, such as player.fuel. It stays empty if the server never sent it.
func get[T any](b *bot, path string) (v T) {
	b.mu.Lock()
	raw := b.fields[path]
	b.mu.Unlock()
	if raw != nil {
		if err := json.Unmarshal(raw, &v); err != nil {
			panic(fmt.Sprintf("%s: %v", path, err)) // the test itself is wrong
		}
	}
	return v
}

func read[T any](m map[string]json.RawMessage, key string) (v T) {
	_ = json.Unmarshal(m[key], &v)
	return v
}

// play acts once a second, and a fighter who aims more often.
func (b *bot) play(ctx context.Context) {
	act := roles[b.Role]
	time.Sleep(time.Duration(b.rng.Intn(1000)) * time.Millisecond)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for n := 0; ; n++ {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		b.mu.Lock()
		on := b.online
		b.mu.Unlock()
		if !on {
			continue
		}
		if n%2 == 0 {
			b.send("ping", map[string]any{"clientTimeMs": time.Now().UnixMicro()})
		}
		if get[*json.RawMessage](b, "player.jumpTransit") == nil && get[*json.RawMessage](b, "player.jumpSpool") == nil {
			act(b)
		}
		b.step++
	}
}

func (b *bot) here() string { return get[string](b, "currentSystemId") }

// goTo jumps to a system for free, which the fill allows some of them.
func (b *bot) goTo(system string) { b.do("JUMP_SYSTEM", args{"targetSystemId": system}) }

// dock flies to a place to trade, and reports whether it is there.
func (b *bot) dock() bool {
	if get[*string](b, "player.dockedStationId") != nil {
		return true
	}
	target := ""
	for _, s := range get[[]struct{ ID string }](b, "activeSystem.stations") {
		target = s.ID
	}
	for _, s := range get[[]struct {
		ID, SystemID string
		HasMarket    bool
	}](b, "multiplayer.sharedStructures") {
		if target == "" && s.HasMarket && s.SystemID == b.here() {
			target = s.ID
		}
	}
	if target == "" {
		return false
	}
	if o := get[struct{ Type string }](b, "player.order"); o.Type != "DOCK" || b.step%15 == 0 {
		b.do("DOCK", args{"targetId": target})
	}
	return false
}

// mine digs until the hold is fairly full, or for two minutes, and then sells.
func mine(b *bot) {
	if b.step%150 < 120 {
		if o := get[struct{ Type string }](b, "player.order"); o.Type == "MINE" && b.step%30 != 0 {
			return
		}
		rocks := get[[]struct {
			ID     string
			Amount int
		}](b, "activeSystem.asteroids")
		for range 10 {
			if len(rocks) == 0 {
				return
			}
			if r := rocks[b.rng.Intn(len(rocks))]; r.Amount > 0 {
				b.do("MINE", args{"targetId": r.ID})
				return
			}
		}
		return
	}
	if b.dock() {
		switch b.step % 5 {
		case 0:
			b.do("SELL_CARGO", nil)
		case 2:
			b.do("REFUEL", nil)
		case 4:
			b.do("REPAIR_HULL", nil)
		}
	}
}

// trade buys, sells, stores and offers jobs at a market, one thing every three seconds.
func trade(b *bot) {
	if !b.dock() || b.step%3 != 0 {
		return
	}
	res := catalog.ResourceOrder[b.rng.Intn(4)]
	price := 1000 + b.rng.Intn(1000)
	switch b.rng.Intn(7) {
	case 0:
		b.do("PLACE_MARKET_ORDER", args{"side": "buy", "resourceId": res, "price": price, "quantity": 1 + b.rng.Intn(3)})
	case 1:
		b.do("DEPOSIT_GOODS", args{"resourceId": res, "units": 5})
	case 2:
		b.do("PLACE_MARKET_ORDER", args{"side": "sell", "resourceId": res, "price": price, "quantity": 1})
	case 3, 4: // they tidy up, as a pilot may only have so many
		for _, o := range get[[]struct{ ID, OwnerID string }](b, "orders") {
			b.do("CANCEL_MARKET_ORDER", args{"orderId": o.ID})
			return
		}
	case 5:
		b.do("BUY_CARGO", args{"resourceId": res, "units": 1})
	case 6:
		b.do("SELL_CARGO", args{"resourceId": res, "units": 1})
	}
}

// fight goes for the nearest drone and keeps the guns on it. With none left it moves on.
func fight(b *bot) {
	x, y := get[float64](b, "player.x"), get[float64](b, "player.y")
	best, near := "", math.Inf(1)
	var tx, ty float64
	b.mu.Lock()
	for id, d := range b.drones {
		dx, dy := read[float64](d, "x"), read[float64](d, "y")
		if r := math.Hypot(dx-x, dy-y); r < near {
			best, near, tx, ty = id, r, dx, dy
		}
	}
	b.mu.Unlock()
	if !in(b.here(), b.Places) || best == "" && b.step%10 == 9 || b.step%300 == 299 {
		b.place++
		b.goTo(b.Places[b.place%len(b.Places)])
		return
	}
	if best == "" {
		return
	}
	if near > 250 {
		b.do("MOVE_TO", args{"x": tx, "y": ty})
	} else {
		b.do("ATTACK", args{"targetId": best})
	}
	b.do("AIM", args{"angle": math.Atan2(ty-y, tx-x), "firing": near < 400})
}

func in(s string, list []string) bool {
	for _, v := range list {
		if s == v {
			return true
		}
	}
	return false
}

// settle looks after colonies, scans planets and drives a rover.
func settle(b *bot) {
	planets := get[[]struct{ ID string }](b, "activeSystem.planets")
	if len(planets) == 0 {
		return
	}
	home := planets[0].ID
	b.mu.Lock()
	var colony struct {
		id   string
		hex  int
		have []catalog.Building
	}
	for id, o := range b.outposts {
		if read[string](o, "systemId") != read[string](b.fields, "currentSystemId") {
			continue
		}
		if h := read[*int](o, "hex"); h != nil && (colony.id == "" || id < colony.id) {
			colony.id, colony.hex, colony.have = id, *h, read[[]catalog.Building](o, "buildings")
			home = read[string](o, "planetId")
		}
	}
	w, h := b.surface.Width, b.surface.Height
	b.mu.Unlock()
	planet := planets[b.step/120%len(planets)].ID
	if b.step/120%2 == 0 {
		planet = home
	}
	rover := get[*struct{ Hex int }](b, "expedition")
	switch b.step % 120 {
	case 0, 90:
		b.do("VIEW_PLANET", args{"planetId": planet})
	case 4:
		b.do("SURVEY_PLANET", args{"planetId": planet})
	case 8, 12, 16:
		b.do("SURVEY_PLANET", args{"planetId": planet, "focus": []string{"signals", "minerals", "terrain"}[b.rng.Intn(3)], "sector": b.rng.Intn(3)})
	case 20:
		if rover == nil && w > 0 {
			b.do("START_EXPEDITION", args{"planetId": planet, "hex": b.rng.Intn(w * h)})
		}
	case 80:
		if rover != nil {
			b.do("END_EXPEDITION", nil)
		}
	case 95, 99, 103:
		if colony.id != "" && len(colony.have) > 0 {
			b.do("UPGRADE_BUILDING", args{"outpostId": colony.id, "hex": colony.have[b.rng.Intn(len(colony.have))].Hex})
		}
	case 97, 101, 105:
		if colony.id != "" {
			b.do("PLACE_BUILDING", args{"outpostId": colony.id, "kind": "housing", "hex": colony.hex + 1 + b.rng.Intn(4)})
		}
	default:
		if rover != nil && b.step%4 == 0 && w > 0 {
			step := []int{1, -1, w, -w}[b.rng.Intn(4)]
			b.do("MOVE_ROVER", args{"hex": (rover.Hex + step + w*h) % (w * h)})
		}
	}
}

// travel jumps to a system in range as soon as it can.
func travel(b *bot) {
	if b.run.together && time.Now().Unix()%20 > 1 {
		return
	}
	stats := get[catalog.ComputedShipStats](b, "stats")
	if get[float64](b, "player.fuel") < stats.MaxFuel*0.7 {
		b.do("REFINE_DEUTERIUM", args{"units": 200})
	}
	from := stars[b.here()]
	var near []string
	for id, s := range stars {
		if id != from.ID && s.ClusterID == from.ClusterID && math.Hypot(s.X-from.X, s.Y-from.Y) < stats.JumpRangeLY*0.95 {
			near = append(near, id)
		}
	}
	if len(near) > 0 {
		b.do("JUMP_SYSTEM", args{"targetSystemId": near[b.rng.Intn(len(near))]})
	}
}

// view opens the planets of a system one after the other, at the same moment as every other viewer.
func view(b *bot) {
	planets := get[[]struct{ ID string }](b, "activeSystem.planets")
	if now := time.Now().Unix(); now%5 == 0 && len(planets) > 0 {
		b.do("VIEW_PLANET", args{"planetId": planets[int(now/5)%len(planets)].ID})
	}
}

func idle(b *bot) {
	if !b.dock() {
		return
	}
	if b.step%20 == b.rng.Intn(20) {
		b.do("SEND_CHAT", args{"channel": "global", "text": "Anyone trading ferrite today?"})
	}
}

var stars = func() map[string]catalog.StarSystemDef {
	out := map[string]catalog.StarSystemDef{}
	for _, s := range universe.GenerateArchipelago(catalog.DefaultWorldSeed, 1).Stars {
		out[s.ID] = s
	}
	return out
}()
