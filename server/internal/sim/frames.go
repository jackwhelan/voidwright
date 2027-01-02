package sim

import (
	"bytes"
	"encoding/json"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// Frames keep a client's copy of its snapshot up to date by sending only what changed.
// What everyone in a system sees is encoded once for all of them. docs/PROTOCOL.md
// describes the format.

const (
	slowEvery    = 5             // frames between checks of what changes rarely
	bookEvery    = 4 * slowEvery // the same for other pilots' market orders and stations, as those lists can be long
	farEvery     = 5 * bookEvery // the same for outposts in other systems
	peerMinGap   = 2             // frames between two updates of one ship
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
	trades   int
	pulse    bool
	sent     map[string][]byte            // field path -> JSON
	outposts map[string]map[string][]byte // outpost ID -> field -> JSON
}

// Reset makes the next frame complete, for a client that missed one.
func (f *Feed) Reset() { f.sys, f.sent = nil, nil }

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
	item    []byte // room to write one drone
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
	clear(w.shared)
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
	// After a jump the client still has everything of the player's own, which late in the game is most of it.
	if f.sent == nil || f.frame != w.frameNo-1 {
		f.sent = make(map[string][]byte)
	}
	if full {
		f.outposts = make(map[string]map[string][]byte)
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
		snap := w.ownSnapshotLocked(ps)
		out = w.enc.appendFields(out, start, f.sent, "", snap)
		out = w.enc.appendFields(out, start, f.sent, "player.", &snap.Player)
		out = w.enc.appendFields(out, start, f.sent, "multiplayer.", snap.Multiplayer)
		if full || f.trades != ps.trades || (w.frameNo+int64(hashShipID(ps.ID)))%bookEvery == 0 {
			out = appendChanged(out, start, f.sent, "orders", encode(w.ownOrdersLocked(ps)))
			out = w.appendOffersLocked(out, start, f.sent, ps)
			f.trades = ps.trades
		}
		if full || f.commands != ps.commands || (w.frameNo+int64(hashShipID(ps.ID)))%bookEvery == 0 {
			out = appendChanged(out, start, f.sent, "multiplayer.sharedStructures", w.encodeStructuresLocked(ps))
		}
	} else {
		out = w.enc.appendFields(out, start, f.sent, "player.", &ps.Player)
		if ps.ScanPulse != nil || f.pulse {
			out = appendChanged(out, start, f.sent, "scanPulse", encode(ps.ScanPulse))
		}
		if slices.ContainsFunc(ps.FleetShips, func(s catalog.AutomatedShip) bool {
			return s.HomeSystemID == ps.CurrentSystemID || s.TargetSystemID == ps.CurrentSystemID
		}) {
			out = appendChanged(out, start, f.sent, "fleetShips", w.enc.encode(&ps.FleetShips))
		}
	}
	out = append(out, '}')
	out = w.appendOutposts(out, f, ps, full || f.commands != ps.commands)
	f.sys, f.frame, f.commands, f.pulse = sf, w.frameNo, ps.commands, ps.ScanPulse != nil
	return append(out, '}')
}

// appendOutposts adds the fields of each outpost that changed, and the IDs of those that are gone. Their numbers move all the time, so those out of sight are sent less often.
func (w *World) appendOutposts(out []byte, f *Feed, ps *PlayerSession, all bool) []byte {
	turn := w.frameNo + int64(hashShipID(ps.ID))
	if !all && turn%bookEvery != 0 {
		return out
	}
	var set, gone []byte
	for i := range ps.Outposts {
		op := &ps.Outposts[i]
		sent := f.outposts[op.ID]
		if !all && sent != nil && op.SystemID != ps.CurrentSystemID && turn%farEvery != 0 {
			continue
		}
		if sent == nil {
			sent = make(map[string][]byte)
			f.outposts[op.ID] = sent
		}
		view := outpostView(op)
		item := w.enc.appendItem(w.item[:0], sent, op.ID, &view)
		w.item = item
		if len(item) > 0 {
			set = append(comma(set), item...)
		}
	}
	for id := range f.outposts {
		if ps.outpost(id) == nil {
			delete(f.outposts, id)
			gone = append(comma(gone), encode(id)...)
		}
	}
	if len(set)+len(gone) == 0 {
		return out
	}
	return append(appendLists(append(out, `,"outposts":{`...), list{"set", set}, list{"gone", gone}), '}')
}

func outpostViews(ps *PlayerSession) []catalog.OutpostState {
	out := make([]catalog.OutpostState, len(ps.Outposts))
	for i := range out {
		out[i] = outpostView(&ps.Outposts[i])
	}
	return out
}

// outpostView is an outpost with its numbers rounded to what anyone can see, and without its bookkeeping.
func outpostView(op *catalog.OutpostState) catalog.OutpostState {
	v := *op
	v.ExtractAccumPrimary, v.ExtractAccumSecondary, v.TaxPoolCredits = 0, 0, 0
	v.Raided.RepairSec = about(v.Raided.RepairSec, 600)
	v.DataAccum, v.MineAccum, v.FoodAccum = 0, nil, 0
	if v.StandIn != nil {
		v.StandIn = &catalog.StandIn{}
	}
	if v.Project != nil { // who helped is on the ground, without their IDs
		p := *v.Project
		p.Helpers = nil
		v.Project = &p
	}
	v.Neglect, v.PartLeft = math.Ceil(v.Neglect*10-1e-6)/10, roundTo(v.PartLeft, 10)
	if len(op.Supplied) > 0 { // only which needs are met, as the rest changes all the time
		v.Supplied = make(map[catalog.ResourceID]float64, len(op.Supplied))
		for id := range op.Supplied {
			v.Supplied[id] = 1
		}
	}
	if len(op.Short) > 0 {
		v.Short = make(map[catalog.ResourceID]float64, len(op.Short))
		for id, hours := range op.Short {
			v.Short[id] = math.Floor(hours + 1e-6)
		}
	}
	v.Population, v.FuelStock, v.Morale = roundTo(v.Population, 10), roundTo(v.FuelStock, 10), roundTo(v.Morale, 10)
	v.BoostSec, v.NextEventSec = math.Ceil(v.BoostSec/60)*60, math.Ceil(v.NextEventSec/60)*60
	if v.Governor != nil {
		g := *v.Governor
		g.Since, g.Served, g.Recent = roundTo(g.Since, 100), roundTo(g.Served, 100), nil
		v.Governor = &g
	}
	if v.Plan != nil {
		p := *v.Plan
		p.Saved = math.Floor(p.Saved/50) * 50
		v.Plan = &p
	}
	v.SpecialitySec = math.Ceil(v.SpecialitySec/60) * 60
	if v.Event != nil {
		ev := *v.Event
		ev.SecLeft = math.Ceil(ev.SecLeft/60) * 60
		v.Event = &ev
	}
	return v
}

// appendItem writes an object with the ID and the changed fields of the struct v points to, or
// nothing if none changed. A field that JSON leaves out now becomes null.
func (e *encoder) appendItem(item []byte, sent map[string][]byte, id string, v any) []byte {
	item = append(item, '{')
	for _, fd := range e.fields(v) {
		if fd.name == "id" {
			continue
		}
		if val := e.field(v, fd); val != nil {
			item = appendChanged(item, 1, sent, fd.name, val)
		} else if _, had := sent[fd.name]; had {
			delete(sent, fd.name)
			item = appendField(item, 1, fd.name, []byte("null"))
		}
	}
	if len(item) == 1 {
		return item[:0]
	}
	return append(appendField(item, 1, "id", encode(id)), '}')
}

// seesStationLocked reports whether the station of another is on a pilot's screen. A guest who is docked when
// the owner closes it still needs it there, to finish and to undock.
func (w *World) seesStationLocked(ps *PlayerSession, st *catalog.SharedModularStructure) bool {
	return w.mayUseLocked(st, ps.ID) || ps.Player.DockedStationID != nil && *ps.Player.DockedStationID == st.ID
}

// encodeStructuresLocked writes the stations a pilot can use. What others see of a station is
// encoded once a frame.
func (w *World) encodeStructuresLocked(ps *PlayerSession) []byte {
	out := append(w.list[:0], '[')
	for i := range w.sharedStructures {
		st := &w.sharedStructures[i]
		if st.OwnerID == ps.ID {
			out = append(nextItem(out), w.enc.encode(st)...)
		} else if w.seesStationLocked(ps, st) {
			item, ok := w.shared[st.ID]
			if !ok {
				public := publicStructure(*st)
				item = bytes.Clone(w.enc.encode(&public))
				w.shared[st.ID] = item
			}
			out = append(nextItem(out), item...)
		}
	}
	if w.portsAt != w.frameNo || w.ports == nil {
		w.ports, w.portsAt = w.knownPortsLocked(), w.frameNo
	}
	for _, st := range w.ports {
		if st.OwnerID != ps.ID && !w.seesStationLocked(ps, st) {
			continue
		}
		item, ok := w.shared[st.ID]
		if !ok {
			public := publicStructure(*st)
			item = bytes.Clone(w.enc.encode(&public))
			w.shared[st.ID] = item
		}
		out = append(nextItem(out), item...)
	}
	w.list = append(out, ']')
	return w.list
}

// nextItem separates the items of a list whose bracket is already open.
func nextItem(list []byte) []byte {
	if len(list) > 1 {
		return append(list, ',')
	}
	return list
}

// notOwn are fields that never belong to one player, or that EncodeFrame adds in another way.
var notOwn = map[string]bool{
	"simTime": true, "activeSystem": true, "activeMarketPrices": true, "player": true, "multiplayer": true,
	"outposts": true, "multiplayer.sharedStructures": true, "offers": true, "orders": true, "tradeHistory": true,
	"multiplayer.onlineCount": true, "multiplayer.peers": true, "multiplayer.discoveries": true,
	"multiplayer.contracts": true, "multiplayer.chat": true,
	"knownStars": true, "clusters": true, // only in the welcome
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
	for i := range st.Beams { // drawn once and gone, so a tenth of a unit is plenty
		b := &st.Beams[i]
		b.X1, b.Y1, b.X2, b.Y2 = roundTo(b.X1, 10), roundTo(b.Y1, 10), roundTo(b.X2, 10), roundTo(b.Y2, 10)
	}
	add("activeSystem.beams", st.Beams)
	if first {
		add("activeSystem.star", st.Star)
	}
	if first || w.frameNo%slowEvery == 0 {
		add("activeSystem.stations", st.Stations)
		add("activeSystem.asteroids", st.Asteroids)
		add("activeSystem.derelicts", st.Derelicts)
		add("activeSystem.wrecks", wrecksSeen(st.Wrecks))
		add("activeSystem.vessels", w.vesselsLocked(sysID))
		add("activeMarketPrices", w.getMarketQuotesLocked(sysID))
		add("multiplayer.onlineCount", w.onlineLocked())
		add("multiplayer.discoveries", w.discoveriesNearLocked(sysID))
		add("multiplayer.contracts", w.contracts)
		add("tradeHistory", w.history)
		add("multiplayer.chat", w.chatLocked(sysID))
	}
	out = append(out, `},"peers":{`...)
	out = w.appendPeersLocked(out, sf, sysID, dt)
	out = append(out, `},"drones":{`...)
	out = sf.appendDrones(out, &w.enc, st.Drones)
	out = append(out, `},"shots":{`...)
	out = sf.appendShots(out, st.Projectiles, dt)
	sf.delta = append(out, "}}"...)
	return sf
}

// appendDrones adds the fields of each drone that changed, and null for one it no longer has.
func (sf *systemFeed) appendDrones(out []byte, enc *encoder, drones []catalog.DroneEntity) []byte {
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
		if sf.item = enc.appendItem(sf.item[:0], sent, dr.ID, &dr); len(sf.item) > 0 {
			set = append(comma(set), sf.item...)
		}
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

// encoder writes JSON over what it wrote last, because most of it is only compared with what a
// client already has.
type encoder struct {
	buf   bytes.Buffer
	json  *json.Encoder
	known map[reflect.Type][]structField
}

type structField struct {
	name  string
	index int
	omit  bool // when empty
}

// encode returns JSON that is only good until the next call.
func (e *encoder) encode(v any) []byte {
	if e.json == nil {
		e.json = json.NewEncoder(&e.buf)
	}
	e.buf.Reset()
	if e.json.Encode(v) != nil {
		return []byte("null")
	}
	return bytes.TrimSuffix(e.buf.Bytes(), []byte("\n"))
}

// fields lists the JSON fields of the struct v points to. It does not look into embedded structs.
func (e *encoder) fields(v any) []structField {
	typ := reflect.TypeOf(v).Elem()
	list, ok := e.known[typ]
	if ok {
		return list
	}
	for i := range typ.NumField() {
		name, options, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
		if name != "-" {
			list = append(list, structField{name, i, options == "omitempty" || options == "omitzero"})
		}
	}
	if e.known == nil {
		e.known = make(map[reflect.Type][]structField)
	}
	e.known[typ] = list
	return list
}

// field encodes one field, or returns nil if JSON leaves it out.
func (e *encoder) field(v any, fd structField) []byte {
	val := reflect.ValueOf(v).Elem().Field(fd.index)
	if fd.omit && (val.IsZero() || (val.Kind() == reflect.Slice || val.Kind() == reflect.Map) && val.Len() == 0) {
		return nil
	}
	return e.encode(val.Addr().Interface())
}

// appendFields adds the fields that changed of the struct v points to. One that JSON leaves out when it is empty is
// sent as null, or the client would keep what it had.
func (e *encoder) appendFields(out []byte, start int, sent map[string][]byte, prefix string, v any) []byte {
	for _, fd := range e.fields(v) {
		path := prefix + fd.name
		if notOwn[path] {
			continue
		}
		val := e.field(v, fd)
		if val == nil {
			val = []byte("null")
		}
		out = appendChanged(out, start, sent, path, val)
	}
	return out
}

func appendChanged(out []byte, start int, sent map[string][]byte, path string, val []byte) []byte {
	if old, ok := sent[path]; ok && bytes.Equal(old, val) {
		return out
	}
	sent[path] = append(sent[path][:0], val...)
	return appendField(out, start, path, val)
}

func appendField(out []byte, start int, path string, val []byte) []byte {
	if len(out) > start {
		out = append(out, ',')
	}
	out = append(append(out, '"'), path...)
	return append(append(out, `":`...), val...)
}
