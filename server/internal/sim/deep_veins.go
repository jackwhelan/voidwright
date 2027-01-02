package sim

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash"
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

// Voidglass, Chronite and Neutronium. Players know the map's seed, so the server places these ores
// with its secret instead. Where they are must never reach a client before its pilot finds out:
// see docs/plans/wear-and-wards.md.

const deepStateKey = "deepVeins"

// movingOre has its veins elsewhere after each Rules.DeepVeins.MoveDays, and they never grow back in place.
const movingOre = catalog.ResourceNeutronium

type deepSite struct {
	vein catalog.AsteroidNode // full
	star catalog.StarSystemDef
	key  [sha256.Size]byte // secret, and too long to guess from what a pilot sees
	name string            // stands for the vein in messages to pilots who don't know where it is
}

// deepSites is every vein of a hidden ore. It is shared, so do not change it.
type deepSites struct {
	turn     int64 // how often movingOre has moved
	byID     map[string]*deepSite
	bySystem map[string][]*deepSite
	list     []*deepSite // in the order of their IDs
}

// deepLeft is what was left in a vein at a moment. It has grown since.
type deepLeft struct {
	Units int   `json:"units"`
	AtMs  int64 `json:"atMs"`
}

// deepNote is what a pilot knows of a vein. RadiusLY is 0 once they know the system.
type deepNote struct {
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	RadiusLY float64 `json:"radiusLY,omitempty"`
	Found    bool    `json:"found,omitempty"` // they have been there
	Left     int     `json:"left,omitempty"`  // when they last looked
	SeenAtMs int64   `json:"seenAtMs"`
}

// draw makes numbers from a vein's key, always the same ones for the same use.
func (s *deepSite) draw(use string) [sha256.Size]byte {
	return sha256.Sum256(append(s.key[:], use...))
}

// fraction is a number from 0 up to 1 made of four of those bytes.
func fraction(b []byte) float64 { return float64(binary.LittleEndian.Uint32(b)) / 4294967296 }

type deepKey struct {
	seed   uint32
	secret string
	turn   int64
	sky    string // nebulae and black holes from events, as skyMarks writes them
}

var (
	deepMu   sync.Mutex
	madeDeep = map[deepKey]*deepSites{}
)

func (w *World) deepTurnLocked() int64 {
	return w.now().UnixMilli() / (catalog.Rules.DeepVeins.MoveDays * 86_400_000)
}

// deepLocked is where the hidden ores are now. Working it out takes a moment, so it waits until someone needs it.
func (w *World) deepLocked() *deepSites {
	turn := w.deepTurnLocked()
	if w.deep == nil || w.deep.turn != turn {
		w.deep = deepOf(deepKey{w.worldSeed, w.surfaceSecret, turn, w.skyMarksLocked(turn)}, w.starIndex)
	}
	return w.deep
}

func deepOf(key deepKey, index universe.StarIndex) *deepSites {
	deepMu.Lock()
	d := madeDeep[key]
	deepMu.Unlock()
	if d != nil {
		return d
	}
	// Not the world's starList, of which the economy simulator keeps only the middle.
	d = makeDeep(key, universe.GenerateGalaxy(key.seed).List, index)
	deepMu.Lock()
	defer deepMu.Unlock()
	if len(madeDeep) >= 4 {
		clear(madeDeep)
	}
	madeDeep[key] = d
	return d
}

// prepareDeepLocked works the next places out in the hour before the ore moves, so that no step has to wait for it.
func (w *World) prepareDeepLocked() {
	month := catalog.Rules.DeepVeins.MoveDays * 86_400_000
	next := deepKey{w.worldSeed, w.surfaceSecret, w.deepTurnLocked() + 1, w.skyMarksLocked(w.deepTurnLocked() + 1)}
	if w.simulated || w.deepPrepared == next.turn || next.turn*month-w.now().UnixMilli() > 3600_000 {
		return
	}
	w.deepPrepared = next.turn
	go deepOf(next, w.starIndex)
}

func makeDeep(key deepKey, stars []catalog.StarSystemDef, index universe.StarIndex) *deepSites {
	rules, marks := catalog.Rules.DeepVeins, universe.LandmarksOf(key.seed)
	nearHole, newly := map[string]bool{}, newMarks(key.sky, stars, index)
	for _, s := range stars {
		if marks.Sites[s.ID] == catalog.LandmarkBlackHole {
			index.Near(s.X, s.Y, rules.BlackHoleLY, func(o catalog.StarSystemDef, _ float64) { nearHole[o.ID] = true })
		}
	}

	var h hash.Hash
	if key.secret == "" {
		h = sha256.New() // solo, where a curious player can cheat only themselves
	} else {
		h = hmac.New(sha256.New, []byte(key.secret))
	}
	draw := func(what, id string) (out [sha256.Size]byte) {
		h.Reset()
		fmt.Fprintf(h, "%s:%d:%s", what, key.seed, id)
		h.Sum(out[:0])
		return out
	}

	type candidate struct {
		star  *catalog.StarSystemDef
		score float64 // it has the ore below 1
	}
	var hidden []catalog.ResourceID
	for _, id := range catalog.ResourceOrder {
		if catalog.Resources[id].Hidden {
			hidden = append(hidden, id)
		}
	}
	d := &deepSites{turn: key.turn, byID: map[string]*deepSite{}, bySystem: map[string][]*deepSite{}}
	all := map[catalog.ResourceID][]candidate{}
	var extra []candidate
	moving := fmt.Sprintf("deep-veins-%d", key.turn)
	add := func(ore catalog.ResourceID, s catalog.StarSystemDef) {
		turn := "deep-veins"
		if ore == movingOre {
			turn = moving
		}
		d.add(ore, s, draw(turn+"-key-"+string(ore), s.ID))
	}
	for i := range stars {
		s := &stars[i]
		if s.Security != catalog.SecurityDeepVoid {
			continue
		}
		ring, fixed := universe.RingOf(*s), draw("deep-veins", s.ID)
		for n, ore := range hidden {
			chance, roll := catalog.Resources[ore].Spread[ring], fixed
			if chance <= 0 {
				continue
			}
			switch ore {
			case movingOre:
				roll = draw(moving, s.ID)
			case catalog.ResourceVoidglass:
				if _, in := marks.Clouded[s.ID]; in {
					chance *= rules.NebulaMult
				}
			case catalog.ResourceChronite:
				if nearHole[s.ID] {
					chance *= rules.BlackHoleMult
				}
			}
			score := fraction(roll[4*n:]) / chance
			all[ore] = append(all[ore], candidate{s, score})
			if ore == newly[s.ID] && score >= 1 && score < map[catalog.ResourceID]float64{catalog.ResourceVoidglass: rules.NebulaMult, catalog.ResourceChronite: rules.BlackHoleMult}[ore] {
				extra = append(extra, candidate{s, score}) // only adds, so no vein that a pilot knows is gone
			}
		}
	}

	for _, ore := range hidden {
		for _, c := range all[ore] {
			if c.score < 1 {
				add(ore, *c.star)
			}
		}
	}
	// Nobody may get stuck: where chance left too few in reach, those that came closest get the ore too.
	for _, need := range rules.AtLeast {
		reach := wardReach(stars, index, need.Hazard, need.WithinLY)
		in := slices.DeleteFunc(slices.Clone(all[need.Ore]), func(c candidate) bool { return !reach[c.star.ID] })
		slices.SortStableFunc(in, func(a, b candidate) int { return cmp.Compare(a.score, b.score) })
		for _, c := range in[:min(need.Systems, len(in))] {
			if c.score >= 1 {
				add(need.Ore, *c.star)
			}
		}
	}
	for _, c := range extra {
		if ore := newly[c.star.ID]; !slices.ContainsFunc(d.bySystem[c.star.ID], func(s *deepSite) bool { return s.vein.ResourceID == ore }) {
			add(ore, *c.star)
		}
	}
	slices.SortFunc(d.list, func(a, b *deepSite) int { return cmp.Compare(a.vein.ID, b.vein.ID) })
	return d
}

// skyMarksLocked writes the nebulae and black holes that events left. The ore near one that is a star again stays until
// all ore moves, so that nobody's clue is lost.
func (w *World) skyMarksLocked(turn int64) string {
	var out []string
	for _, c := range w.sky.Changes {
		kind := c.Kind
		if kind == catalog.SkyStar && c.AtMs/(catalog.Rules.DeepVeins.MoveDays*86_400_000) >= turn {
			kind = c.Was
		}
		if kind == catalog.SkyNebula || kind == catalog.SkyHole {
			out = append(out, kind+" "+c.SystemID)
		}
	}
	return strings.Join(out, ",")
}

// newMarks says which hidden ore is more common in a system since an event.
func newMarks(sky string, stars []catalog.StarSystemDef, index universe.StarIndex) map[string]catalog.ResourceID {
	out := map[string]catalog.ResourceID{}
	for mark := range strings.SplitSeq(sky, ",") {
		kind, id, _ := strings.Cut(mark, " ")
		at := slices.IndexFunc(stars, func(s catalog.StarSystemDef) bool { return s.ID == id })
		if at < 0 {
			continue
		}
		ore, ly := catalog.ResourceVoidglass, catalog.Sky.Nova.NebulaLY
		if kind == catalog.SkyHole {
			ore, ly = catalog.ResourceChronite, catalog.Rules.DeepVeins.BlackHoleLY
		}
		index.Near(stars[at].X, stars[at].Y, ly, func(o catalog.StarSystemDef, _ float64) { out[o.ID] = ore })
	}
	return out
}

// wardReach is where a Meridian with a tier III drive gets to by way of systems within a hazard level.
func wardReach(stars []catalog.StarSystemDef, index universe.StarIndex, hazard int, withinLY float64) map[string]bool {
	ly := math.Round(catalog.Modules["drive_t3"].JumpRangeLY*catalog.Hulls[catalog.HullMeridian].JumpRangeMult*10) / 10
	at := slices.IndexFunc(stars, func(s catalog.StarSystemDef) bool { return s.ID == catalog.CoreHomeSystemID })
	seen, queue := map[string]bool{stars[at].ID: true}, []catalog.StarSystemDef{stars[at]}
	for i := 0; i < len(queue); i++ {
		index.Near(queue[i].X, queue[i].Y, ly, func(o catalog.StarSystemDef, _ float64) {
			if o.HazardLevel <= hazard && o.DistanceLY <= withinLY && !seen[o.ID] {
				seen[o.ID] = true
				queue = append(queue, o)
			}
		})
	}
	return seen
}

func (d *deepSites) add(ore catalog.ResourceID, star catalog.StarSystemDef, key [sha256.Size]byte) {
	s := &deepSite{star: star, key: key}
	at, def := s.draw("vein"), catalog.Resources[ore]
	units := def.FarVein[0] + int(fraction(at[0:])*float64(def.FarVein[1]-def.FarVein[0]+1))
	angle, r := fraction(at[4:])*math.Pi*2, (300+460*fraction(at[8:]))*universe.SystemScale(star)
	id := fmt.Sprintf("%s-deep-%s", star.ID, ore)
	if ore == movingOre {
		id += fmt.Sprintf("-%d", d.turn)
	}
	name := s.draw("name")
	s.name = fmt.Sprintf("r%x", name[:8])
	s.vein = catalog.AsteroidNode{
		ID: id, Name: def.Name + " Vein", ResourceID: ore, X: math.Cos(angle) * r, Y: math.Sin(angle) * r, Radius: 16, Amount: units, MaxAmount: units,
	}
	d.byID[id] = s
	d.bySystem[star.ID] = append(d.bySystem[star.ID], s)
	d.list = append(d.list, s)
}

// deepUnitsLocked is how much a vein holds now.
func (w *World) deepUnitsLocked(s *deepSite) int {
	was, mined := w.deepLeft[s.vein.ID]
	if !mined {
		return s.vein.MaxAmount
	}
	return min(s.vein.MaxAmount, was.Units+int(max(0, w.now().UnixMilli()-was.AtMs)/growMs(s)))
}

// growMs is how long a vein takes to grow by one unit.
func growMs(s *deepSite) int64 {
	if s.vein.ResourceID == movingOre {
		return math.MaxInt64
	}
	return int64(catalog.Resources[s.vein.ResourceID].RefillHours * 3600_000 / float64(s.vein.MaxAmount))
}

// placeDeepLocked puts the hidden ores of a system in its belt, as they are now.
func (w *World) placeDeepLocked(inst *SystemInstance) {
	d, st := w.deepLocked(), &inst.State
	inst.deep = d
	st.Asteroids = slices.DeleteFunc(st.Asteroids, func(a catalog.AsteroidNode) bool {
		return catalog.Resources[a.ResourceID].Hidden && d.byID[a.ID] == nil
	})
	for _, s := range d.bySystem[st.Star.ID] {
		units := w.deepUnitsLocked(s)
		vein := s.vein
		vein.Amount = units
		at := slices.IndexFunc(st.Asteroids, func(a catalog.AsteroidNode) bool { return a.ID == s.vein.ID })
		switch {
		case at >= 0 && units > 0:
			st.Asteroids[at] = vein
		case at >= 0:
			st.Asteroids = slices.Delete(st.Asteroids, at, at+1)
		case units > 0:
			st.Asteroids = append(st.Asteroids, vein)
		}
	}
}

// deepMinedLocked keeps count of what was taken from a vein.
func (w *World) deepMinedLocked(ps *PlayerSession, id string, units int) {
	s := w.deepLocked().byID[id]
	if s == nil {
		return // it moved a moment ago
	}
	now, had := w.now().UnixMilli(), w.deepUnitsLocked(s)
	left := deepLeft{Units: max(0, had-units), AtMs: now}
	if was, ok := w.deepLeft[id]; ok && had < s.vein.MaxAmount { // keep the time towards the next unit
		left.AtMs = was.AtMs + int64(had-was.Units)*growMs(s)
	}
	w.deepLeft[id] = left
	w.saveDeepLocked()
	if w.store != nil && !w.simulated {
		w.saveSoon = append(w.saveSoon, ps) // the hold together with the vein, so that no crash loses or doubles the ore
	}
	w.lookAtDeepLocked(ps, s)
}

// growDeepLocked is called every minute. It shows what grew back where someone may be looking, and moves
// the ore that moves.
func (w *World) growDeepLocked() {
	if w.deep == nil && len(w.deepLeft) == 0 {
		return
	}
	d, changed := w.deepLocked(), false
	for id := range w.deepLeft {
		s := d.byID[id]
		if s != nil {
			if inst := w.systems[s.star.ID]; inst != nil {
				w.placeDeepLocked(inst)
			}
		}
		if s == nil || w.deepUnitsLocked(s) >= s.vein.MaxAmount {
			delete(w.deepLeft, id)
			changed = true
		}
	}
	if changed {
		w.saveDeepLocked()
	}
	for _, ps := range w.players {
		if ps.Online {
			w.noticeDeepLocked(ps)
		}
	}
	w.prepareDeepLocked()
}

func (w *World) loadDeepLocked(ctx context.Context) error {
	w.deepLeft = map[string]deepLeft{}
	if w.store == nil {
		return nil
	}
	js, err := w.store.LoadWorldState(ctx, deepStateKey)
	if err != nil || js == "" {
		return err
	}
	if err := json.Unmarshal([]byte(js), &w.deepLeft); err != nil {
		return fmt.Errorf("very rare veins: %w", err)
	}
	return nil
}

func (w *World) saveDeepLocked() {
	if w.store != nil && !w.simulated {
		js, _ := json.Marshal(w.deepLeft)
		w.saved("very rare veins", w.store.SaveWorldState(context.Background(), deepStateKey, string(js)))
	}
}

// deepPingLocked is part of a deep-space ping. It reports the veins in range, more exactly from nearby, or by
// the names of their systems with Anomaly Mapping, but never what they hold.
func (w *World) deepPingLocked(ps *PlayerSession, cur catalog.StarSystemDef, rangeLY float64) {
	mapped := hasResearch(ps, catalog.ResearchAnomalyMapping)
	if !mapped {
		rangeLY *= catalog.Rules.DeepVeins.PingShare
	}
	type reading struct {
		s  *deepSite
		ly float64
	}
	var in []reading
	w.starIndex.Near(cur.X, cur.Y, rangeLY, func(star catalog.StarSystemDef, ly float64) {
		if star.Security != catalog.SecurityDeepVoid {
			return // near home there is nothing to work out
		}
		for _, s := range w.deepLocked().bySystem[star.ID] {
			if star.ID != cur.ID && w.deepUnitsLocked(s) > 0 {
				if !mapped {
					ly = 0 // the order they are told in must not say which is nearest
				}
				in = append(in, reading{s, ly})
			}
		}
	})
	if len(in) == 0 {
		if cur.Security == catalog.SecurityDeepVoid {
			w.pushEvent(ps, "info", "No unusual readings in range.")
		}
		return
	}
	slices.SortFunc(in, func(a, b reading) int { return cmp.Or(cmp.Compare(a.ly, b.ly), cmp.Compare(a.s.name, b.s.name)) })
	news := false
	for _, r := range in {
		news = w.noteDeepLocked(ps, cur, r.s, mapped) || news
	}
	if !news {
		w.pushEvent(ps, "info", "No unusual readings but those on your map.")
	}
}

// noteDeepLocked puts a vein on a pilot's map if that tells them something new, and reports whether it did.
func (w *World) noteDeepLocked(ps *PlayerSession, cur catalog.StarSystemDef, s *deepSite, mapped bool) bool {
	n, known := ps.DeepNotes[s.vein.ID]
	if known && n.RadiusLY == 0 {
		return false
	}
	now := deepNote{X: s.star.X, Y: s.star.Y, SeenAtMs: w.now().UnixMilli()}
	if mapped {
		ps.noteDeep(s.vein.ID, now)
		w.pushEvent(ps, "success", "Unusual readings come from "+s.star.Name+". Something very rare is there.")
		return true
	}
	now.RadiusLY = deepCircle(math.Hypot(s.star.X-cur.X, s.star.Y-cur.Y))
	if known && n.RadiusLY <= now.RadiusLY {
		return false
	}
	// The same ping from the same place always draws the same circle, so repeating it tells nothing more.
	from := s.draw("from " + cur.ID)
	angle, off := fraction(from[0:])*math.Pi*2, fraction(from[4:])*0.85*now.RadiusLY
	now.X, now.Y = roundTo(s.star.X+math.Cos(angle)*off, 10), roundTo(s.star.Y+math.Sin(angle)*off, 10)
	ps.noteDeep(s.vein.ID, now)
	what := "Unusual readings"
	if known {
		what = "The unusual readings are clearer now,"
	}
	w.pushEvent(ps, "success", fmt.Sprintf("%s %s. A circle on your map shows where.", what, towards(now.X-cur.X, now.Y-cur.Y)))
	return true
}

// deepCircle is how wide a circle a ping from this far away draws. It grows in steps, because a pilot could
// otherwise work the distance out from it, and the system from that.
func deepCircle(ly float64) float64 {
	r := catalog.Rules.DeepVeins.MinCircleLY
	for r < ly*catalog.Rules.DeepVeins.CircleShare {
		r *= 1.5
	}
	return roundTo(r, 10)
}

func towards(dx, dy float64) string {
	ly := math.Hypot(dx, dy)
	if ly < 5 {
		return "very close by"
	}
	names := []string{"east", "south-east", "south", "south-west", "west", "north-west", "north", "north-east"}
	turn := int(math.Round(math.Atan2(dy, dx)/(math.Pi/4))+8) % 8 // the map's y grows downwards
	return fmt.Sprintf("to the %s, about %.0f LY away", names[turn], math.Max(5, math.Round(ly/5)*5))
}

func (ps *PlayerSession) noteDeep(id string, n deepNote) {
	if ps.DeepNotes == nil {
		ps.DeepNotes = map[string]deepNote{}
	}
	ps.DeepNotes[id] = n
	ps.Dirty = true
}

// lookAtDeepLocked writes down what a pilot sees of a vein in their own system.
func (w *World) lookAtDeepLocked(ps *PlayerSession, s *deepSite) {
	ps.noteDeep(s.vein.ID, deepNote{X: s.star.X, Y: s.star.Y, Found: true, Left: w.deepUnitsLocked(s), SeenAtMs: w.now().UnixMilli()})
}

// findDeepLocked is for a pilot who has just arrived.
func (w *World) findDeepLocked(ps *PlayerSession, star catalog.StarSystemDef) {
	if star.Security != catalog.SecurityDeepVoid {
		return
	}
	for _, s := range w.deepLocked().bySystem[star.ID] {
		w.meetDeepLocked(ps, s)
	}
}

func (w *World) meetDeepLocked(ps *PlayerSession, s *deepSite) {
	w.lookAtDeepLocked(ps, s)
	ore := catalog.Resources[s.vein.ResourceID].Name
	if units := w.deepUnitsLocked(s); units > 0 {
		w.pushEvent(ps, "success", fmt.Sprintf("%s! There is a vein with %d units in this system. Mining it draws drones fast.", ore, units))
	} else {
		w.pushEvent(ps, "warn", ore+" was here, but someone has mined it all.")
	}
}

// noticeDeepLocked is for a pilot who was there already: ore may have moved in, or grown, or been mined by others.
func (w *World) noticeDeepLocked(ps *PlayerSession) {
	if ps.Player.JumpTransit != nil || w.stars[ps.CurrentSystemID].Security != catalog.SecurityDeepVoid {
		return
	}
	for _, s := range w.deepLocked().bySystem[ps.CurrentSystemID] {
		if n := ps.DeepNotes[s.vein.ID]; !n.Found {
			w.meetDeepLocked(ps, s)
		} else if n.Left != w.deepUnitsLocked(s) {
			w.lookAtDeepLocked(ps, s)
		}
	}
}

// readingsLocked is what a pilot knows, and nothing more. Veins that have moved are left out.
func (w *World) readingsLocked(ps *PlayerSession) []catalog.DeepReading {
	out := []catalog.DeepReading{}
	if len(ps.DeepNotes) == 0 {
		return out
	}
	d := w.deepLocked()
	for id, n := range ps.DeepNotes {
		s := d.byID[id]
		if s == nil {
			delete(ps.DeepNotes, id)
			continue
		}
		r := catalog.DeepReading{ID: s.name, X: n.X, Y: n.Y, RadiusLY: n.RadiusLY, SeenAtMs: n.SeenAtMs}
		if n.RadiusLY == 0 {
			r.SystemID = s.star.ID
		}
		if n.Found {
			r.Ore, r.Left = s.vein.ResourceID, n.Left
		}
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b catalog.DeepReading) int { return cmp.Compare(a.ID, b.ID) })
	return out
}

// miningSpeed is how much of a ship's mining speed works on an ore.
func miningSpeed(ore catalog.ResourceID) float64 {
	if catalog.Resources[ore].Hidden {
		return catalog.Rules.DeepVeins.MineShare
	}
	return 1
}
