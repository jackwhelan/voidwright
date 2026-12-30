package sim

import (
	"bytes"
	"encoding/json"
	"math"
	"slices"
	"strconv"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// Frames keep a client's copy of its snapshot up to date by sending only what changed.
// What everyone in a system sees is encoded once for all of them. docs/PROTOCOL.md
// describes the format.

const (
	slowEvery    = 5 // frames between checks of what changes rarely
	peerMinGap   = 2 // frames between two updates of one ship
	peerMaxDrift = 1.0
	peerMaxTurn  = 0.06
	shotMaxDrift = 3.0
)

// Feed is what one connection has been sent so far.
type Feed struct {
	PlayerID string
	sys      *systemFeed
	frame    int64
	commands int
	pulse    bool
	sent     map[string][]byte // field path -> JSON
}

// Reset makes the next frame complete, for a client that missed one.
func (f *Feed) Reset() { f.sys = nil }

// systemFeed is what the clients in one system have been sent so far.
type systemFeed struct {
	frame   int64
	simTime float64
	sent    map[string][]byte
	peers   map[string]*peerView
	nextN   int
	drones  map[string]map[string][]byte // ID -> field -> JSON
	shots   map[string]*shotView
	delta   []byte // for clients that have the frame before this one
	full    []byte // for the others, encoded when first needed
}

// peerView is a ship as clients show it: they move it along its last known velocity.
type peerView struct {
	n     int
	info  []byte // what rarely changes
	x, y  float64
	vx    float64
	vy    float64
	angle float64
	hp    [2]float64 // shield, hull
	frame int64
}

// shotView is a shot as clients show it, flying straight on.
type shotView struct {
	x, y, vx, vy float64
}

// BeginFrame starts a new round of EncodeFrame calls.
func (w *World) BeginFrame() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.frameNo++
	for id, sf := range w.sysFeeds {
		if sf.frame < w.frameNo-1 {
			delete(w.sysFeeds, id) // nobody watched it last time
		}
	}
}

// EncodeFrame returns the JSON that brings a client up to date, or nil if the player is unknown.
func (w *World) EncodeFrame(f *Feed) []byte {
	w.mu.Lock()
	defer w.mu.Unlock()
	ps, ok := w.players[f.PlayerID]
	if !ok {
		return nil
	}
	sf := w.systemFrameLocked(ps.CurrentSystemID)
	full := f.sys != sf || f.frame != w.frameNo-1
	if full {
		f.sent = make(map[string][]byte)
	}

	out := make([]byte, 0, 1024+len(sf.delta))
	out = append(out, `{"simTime":`...)
	out = appendJSON(out, w.simTime)
	out = append(out, `,"full":`...)
	out = strconv.AppendBool(out, full)
	out = append(out, `,"sys":`...)
	if full {
		if sf.full == nil {
			// Clients move the planets themselves, so only a full frame has them.
			sf.sent["activeSystem.planets"] = encode(w.ensureSystem(ps.CurrentSystemID).State.Planets)
			sf.full = sf.encodeFull(w.ensureSystem(ps.CurrentSystemID).State.Projectiles)
		}
		out = append(out, sf.full...)
	} else {
		out = append(out, sf.delta...)
	}
	out = append(out, `,"own":{`...)
	start := len(out)
	if full || f.commands != ps.commands || (w.frameNo+int64(hashShipID(ps.ID)))%slowEvery == 0 {
		for key, val := range fieldsOf(w.ownSnapshotLocked(ps)) {
			switch key {
			case "simTime", "activeSystem", "activeMarketPrices":
			case "player":
				out = appendFields(out, start, f.sent, "player.", val)
			case "multiplayer":
				out = appendFields(out, start, f.sent, "multiplayer.", val)
			default:
				out = appendChanged(out, start, f.sent, key, val)
			}
		}
	} else {
		out = appendFields(out, start, f.sent, "player.", encode(ps.Player))
		if ps.ScanPulse != nil || f.pulse {
			out = appendChanged(out, start, f.sent, "scanPulse", encode(ps.ScanPulse))
		}
		if slices.ContainsFunc(ps.FleetShips, func(s catalog.AutomatedShip) bool {
			return s.HomeSystemID == ps.CurrentSystemID || s.TargetSystemID == ps.CurrentSystemID
		}) {
			out = appendChanged(out, start, f.sent, "fleetShips", encode(ps.FleetShips))
		}
	}
	f.sys, f.frame, f.commands, f.pulse = sf, w.frameNo, ps.commands, ps.ScanPulse != nil
	return append(out, "}}"...)
}

// sharedFields never belong to one player, so a player's own part leaves them out.
var sharedFields = map[string]bool{
	"multiplayer.onlineCount": true, "multiplayer.peers": true, "multiplayer.discoveries": true,
	"multiplayer.contracts": true, "multiplayer.marketHistory": true, "multiplayer.chat": true,
}

func (w *World) systemFrameLocked(sysID string) *systemFeed {
	sf := w.sysFeeds[sysID]
	if sf == nil {
		sf = &systemFeed{sent: make(map[string][]byte), peers: make(map[string]*peerView), drones: make(map[string]map[string][]byte), shots: make(map[string]*shotView)}
		w.sysFeeds[sysID] = sf
	}
	if sf.frame == w.frameNo {
		return sf
	}
	dt := w.simTime - sf.simTime
	first := sf.frame == 0
	sf.frame, sf.simTime, sf.full = w.frameNo, w.simTime, nil

	st := &w.ensureSystem(sysID).State
	out := append([]byte(nil), `{"set":{`...)
	start := len(out)
	add := func(path string, v any) { out = appendChanged(out, start, sf.sent, path, encode(v)) }
	add("activeSystem.beams", st.Beams)
	if first {
		add("activeSystem.star", st.Star)
	}
	if first || w.frameNo%slowEvery == 0 {
		add("activeSystem.stations", st.Stations)
		add("activeSystem.asteroids", st.Asteroids)
		add("activeSystem.derelicts", st.Derelicts)
		add("activeSystem.wrecks", st.Wrecks)
		add("activeMarketPrices", w.getMarketQuotesLocked(sysID))
		add("multiplayer.onlineCount", w.onlineLocked())
		add("multiplayer.discoveries", w.discoveriesNearLocked(sysID))
		add("multiplayer.contracts", w.contracts)
		add("multiplayer.marketHistory", w.history[sysID])
		add("multiplayer.chat", w.chatLocked(sysID))
	}
	out = append(out, `},"peers":{`...)
	out = w.appendPeersLocked(out, sf, sysID, dt)
	out = append(out, `},"drones":{`...)
	out = sf.appendDrones(out, st.Drones)
	out = append(out, `},"shots":{`...)
	out = sf.appendShots(out, st.Projectiles, dt)
	sf.delta = append(out, "}}"...)
	return sf
}

// appendDrones adds the fields of each drone that changed, and null for one it no longer has.
func (sf *systemFeed) appendDrones(out []byte, drones []catalog.DroneEntity) []byte {
	var set, gone []byte
	seen := make(map[string]bool, len(drones))
	for _, dr := range drones {
		seen[dr.ID] = true
		dr.X, dr.Y, dr.VX, dr.VY = roundTo(dr.X, 10), roundTo(dr.Y, 10), roundTo(dr.VX, 10), roundTo(dr.VY, 10)
		dr.Angle, dr.FireCooldown = roundTo(dr.Angle, 100), roundTo(dr.FireCooldown, 10)
		dr.Hull, dr.Shield = roundTo(dr.Hull, 10), roundTo(dr.Shield, 10)
		sent := sf.drones[dr.ID]
		if sent == nil {
			sent = make(map[string][]byte)
			sf.drones[dr.ID] = sent
		}
		item := append([]byte(nil), '{')
		fields := fieldsOf(dr)
		id := fields["id"]
		delete(fields, "id")
		for key, val := range fields {
			item = appendChanged(item, 1, sent, key, val)
		}
		for key := range sent {
			if _, ok := fields[key]; !ok {
				delete(sent, key)
				item = appendField(item, 1, key, []byte("null"))
			}
		}
		if len(item) == 1 {
			continue
		}
		item = appendField(item, 1, "id", id)
		set = append(append(comma(set), item...), '}')
	}
	for id := range sf.drones {
		if !seen[id] {
			delete(sf.drones, id)
			gone = append(comma(gone), encode(id)...)
		}
	}
	return appendLists(out, list{"set", set}, list{"gone", gone})
}

// appendShots adds shots that are new, turned, or ended.
func (sf *systemFeed) appendShots(out []byte, shots []catalog.ProjectileEntity, dt float64) []byte {
	var set, gone []byte
	seen := make(map[string]bool, len(shots))
	for _, pr := range shots {
		seen[pr.ID] = true
		v := sf.shots[pr.ID]
		if v != nil {
			v.x += v.vx * dt
			v.y += v.vy * dt
			if math.Hypot(pr.X-v.x, pr.Y-v.y) <= shotMaxDrift {
				continue
			}
		}
		sf.shots[pr.ID] = &shotView{x: pr.X, y: pr.Y, vx: pr.VX, vy: pr.VY}
		set = append(comma(set), encodeShot(pr)...)
	}
	for id := range sf.shots {
		if !seen[id] {
			delete(sf.shots, id)
			gone = append(comma(gone), encode(id)...)
		}
	}
	return appendLists(out, list{"set", set}, list{"gone", gone})
}

func encodeShot(pr catalog.ProjectileEntity) []byte {
	pr.X, pr.Y, pr.VX, pr.VY = roundTo(pr.X, 10), roundTo(pr.Y, 10), roundTo(pr.VX, 10), roundTo(pr.VY, 10)
	pr.Life, pr.Damage = roundTo(pr.Life, 100), roundTo(pr.Damage, 10)
	return encode(pr)
}

type list struct {
	key   string
	items []byte
}

// appendLists adds the lists that have something in them to an object that has just begun.
func appendLists(out []byte, lists ...list) []byte {
	start := len(out)
	for _, l := range lists {
		if len(l.items) > 0 {
			out = appendField(out, start, l.key, append(append([]byte{'['}, l.items...), ']'))
		}
	}
	return out
}

func roundTo(x, unit float64) float64 { return math.Round(x*unit) / unit }

// appendPeersLocked adds ships that came, left, or are no longer where clients show them.
func (w *World) appendPeersLocked(out []byte, sf *systemFeed, sysID string, dt float64) []byte {
	var join, move, gone []byte
	seen := make(map[string]bool, len(sf.peers))
	for _, ps := range w.players {
		if !ps.visibleIn(sysID) {
			continue
		}
		seen[ps.ID] = true
		now := w.peerLocked(ps)
		v := sf.peers[ps.ID]
		if v == nil {
			sf.nextN++
			v = &peerView{n: sf.nextN}
			sf.peers[ps.ID] = v
		}
		v.x += v.vx * dt
		v.y += v.vy * dt
		about := now
		about.X, about.Y, about.VX, about.VY, about.Angle, about.Shield, about.Hull = 0, 0, 0, 0, 0, 0, 0
		if info := encode(about); !bytes.Equal(info, v.info) {
			v.info = info
			v.update(now, w.frameNo)
			join = v.appendJoin(comma(join))
		} else if w.frameNo-v.frame >= peerMinGap && v.outdated(now) {
			v.update(now, w.frameNo)
			move = v.appendMotion(comma(move))
		}
	}
	for id, v := range sf.peers {
		if !seen[id] {
			delete(sf.peers, id)
			gone = strconv.AppendInt(comma(gone), int64(v.n), 10)
		}
	}
	return appendLists(out, list{"join", join}, list{"move", move}, list{"gone", gone})
}

func (sf *systemFeed) encodeFull(shots []catalog.ProjectileEntity) []byte {
	out := append([]byte(nil), `{"set":{`...)
	start := len(out)
	for path, val := range sf.sent {
		out = appendField(out, start, path, val)
	}
	out = append(out, `},"peers":{"join":[`...)
	var join []byte
	for _, v := range sf.peers {
		join = v.appendJoin(comma(join))
	}
	out = append(append(out, join...), `]},"drones":{"set":[`...)
	var set []byte
	for id, sent := range sf.drones {
		item := appendField([]byte{'{'}, 1, "id", encode(id))
		for key, val := range sent {
			item = appendField(item, 1, key, val)
		}
		set = append(append(comma(set), item...), '}')
	}
	out = append(append(out, set...), `]},"shots":{"set":[`...)
	set = nil
	for _, pr := range shots {
		set = append(comma(set), encodeShot(pr)...)
	}
	return append(append(out, set...), "]}}"...)
}

func (v *peerView) outdated(p catalog.RemotePeerState) bool {
	return math.Hypot(p.X-v.x, p.Y-v.y) > peerMaxDrift ||
		math.Abs(normalizeAngle(p.Angle-v.angle)) > peerMaxTurn ||
		math.Round(p.Shield) != v.hp[0] || math.Round(p.Hull) != v.hp[1]
}

// update stores rounded values, because those are what clients calculate with.
func (v *peerView) update(p catalog.RemotePeerState, frame int64) {
	v.x, v.y, v.vx, v.vy = roundTo(p.X, 10), roundTo(p.Y, 10), roundTo(p.VX, 10), roundTo(p.VY, 10)
	v.angle = roundTo(p.Angle, 100)
	v.hp = [2]float64{math.Round(p.Shield), math.Round(p.Hull)}
	v.frame = frame
}

// appendMotion writes [number, x, y, vx, vy, angle, shield, hull].
func (v *peerView) appendMotion(out []byte) []byte {
	out = strconv.AppendInt(append(out, '['), int64(v.n), 10)
	for _, x := range []float64{v.x, v.y, v.vx, v.vy, v.angle, v.hp[0], v.hp[1]} {
		out = strconv.AppendFloat(append(out, ','), x, 'f', -1, 64)
	}
	return append(out, ']')
}

// appendJoin writes [motion, everything else].
func (v *peerView) appendJoin(out []byte) []byte {
	out = append(v.appendMotion(append(out, '[')), ',')
	return append(append(out, v.info...), ']')
}

func comma(list []byte) []byte {
	if len(list) > 0 {
		return append(list, ',')
	}
	return list
}

func encode(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return []byte("null")
	}
	return b
}

func appendJSON(out []byte, v any) []byte { return append(out, encode(v)...) }

// fieldsOf splits a struct into its encoded fields.
func fieldsOf(v any) map[string]json.RawMessage {
	raw, ok := v.(json.RawMessage)
	if !ok {
		raw = encode(v)
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	return fields
}

func appendFields(out []byte, start int, sent map[string][]byte, prefix string, raw json.RawMessage) []byte {
	for key, val := range fieldsOf(raw) {
		if path := prefix + key; !sharedFields[path] {
			out = appendChanged(out, start, sent, path, val)
		}
	}
	return out
}

func appendChanged(out []byte, start int, sent map[string][]byte, path string, val []byte) []byte {
	if old, ok := sent[path]; ok && bytes.Equal(old, val) {
		return out
	}
	sent[path] = val
	return appendField(out, start, path, val)
}

func appendField(out []byte, start int, path string, val []byte) []byte {
	if len(out) > start {
		out = append(out, ',')
	}
	out = append(append(out, '"'), path...)
	return append(append(out, `":`...), val...)
}
