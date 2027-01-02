package sim

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/prng"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

// Comets and supernovas: when they come, how far they are and what they leave. comet.go and nova.go have what
// pilots do at one. docs/plans/people-and-events.md

const (
	skyStateKey       = "sky"
	skySalt     int32 = 21911
	hourMs            = 3_600_000
	skySaveSec        = 15 // between saves while pilots work. A crash loses no more.

	// What a pilot has been told of an event.
	skyToldStart = 1
	skyToldTurn  = 2 // the comet broke, or the star burst
)

var skyWord = map[catalog.SkyKind]string{catalog.SkyComet: "comet", catalog.SkyNova: "supernova"}

// skyState is saved as one value.
type skyState struct {
	Number    int32                          `json:"number"` // of events so far. It decides everything random about the next.
	NextAt    int64                          `json:"nextAt"`
	Paused    bool                           `json:"paused,omitempty"` // by the operator
	Now       *skyEvent                      `json:"now,omitempty"`
	Changes   []catalog.SkyChange            `json:"changes,omitempty"`
	Chronicle []skyLine                      `json:"chronicle,omitempty"`
	Returning []skyReturn                    `json:"returning,omitempty"`
	Shields   map[string]map[string][]string `json:"shields,omitempty"` // places that will stand, by star and owner
}

// skyEvent is what happens now. How far it is follows from the clock, so a restart changes nothing.
type skyEvent struct {
	Number   int32               `json:"number"`
	Kind     catalog.SkyKind     `json:"kind"`
	Name     string              `json:"name"`
	StartMs  int64               `json:"startMs"`
	TurnMs   int64               `json:"turnMs,omitempty"` // when the comet broke, or the star burst
	Path     []string            `json:"path"`             // of a supernova, only its star
	Stop     int                 `json:"stop"`
	Inward   bool                `json:"inward,omitempty"` // it came from deep space
	Back     bool                `json:"back,omitempty"`
	Need     float64             `json:"need"`
	Done     float64             `json:"done"`
	People   int                 `json:"people,omitempty"` // at the camp
	Camp     int                 `json:"camp,omitempty"`   // how many it was made for
	Saved    float64             `json:"saved,omitempty"`
	Measured float64             `json:"measured,omitempty"`
	Left     catalog.SkyEnd      `json:"left,omitempty"`
	Colony   string              `json:"colony,omitempty"`
	Parts    map[string]*skyPart `json:"parts,omitempty"` // by pilot
	Told     map[string]int      `json:"told,omitempty"`
	Warned   bool                `json:"warned,omitempty"`
}

// skyPart is what one pilot did.
type skyPart struct {
	Work     float64 `json:"work,omitempty"` // minutes at a comet
	Helped   float64 `json:"helped,omitempty"`
	Measured float64 `json:"measured,omitempty"`
	Probes   []int   `json:"probes,omitempty"`
	Half     bool    `json:"half,omitempty"` // has what half a part earns
	Paid     bool    `json:"paid,omitempty"`
	Seen     bool    `json:"seen,omitempty"`
}

func (p *skyPart) total() float64 { return p.Work + p.Helped + p.Measured }

type skyLine struct {
	catalog.ChronicleLine
	Who []founder `json:"who,omitempty"`
}

// skyReturn is a comet that left whole.
type skyReturn struct {
	Name string `json:"name"`
	AtMs int64  `json:"atMs"`
}

func (e *skyEvent) id() string  { return fmt.Sprintf("%s-%d", e.Kind, e.Number) }
func (e *skyEvent) sys() string { return e.Path[min(e.Stop, len(e.Path)-1)] }

// reach is how far out the comet is, from 0.
func (e *skyEvent) reach() int {
	at := min(e.Stop, len(e.Path)-1)
	if e.Inward {
		return len(e.Path) - 1 - at
	}
	return at
}

func (e *skyEvent) phase() catalog.SkyPhase {
	switch {
	case e.Kind == catalog.SkyComet && e.TurnMs == 0:
		return catalog.SkyShell
	case e.Kind == catalog.SkyComet:
		return catalog.SkyHeart
	case e.TurnMs == 0:
		return catalog.SkySwell
	}
	return catalog.SkyLight
}

// nextMs is when the comet moves on, the star bursts, or the event ends.
func (e *skyEvent) nextMs() int64 {
	c, n := &catalog.Sky.Comet, &catalog.Sky.Nova
	switch e.phase() {
	case catalog.SkyShell:
		return e.StartMs + int64(float64(e.Stop+1)*c.StopHours*hourMs)
	case catalog.SkyHeart:
		return e.TurnMs + int64(c.HeartHours*hourMs)
	case catalog.SkySwell:
		return e.StartMs + int64(n.SwellDays*dayMs)
	}
	return e.TurnMs + int64(n.LightDays*dayMs)
}

func (e *skyEvent) endsMs() int64 {
	if e.phase() == catalog.SkyShell {
		return e.StartMs + int64(float64(len(e.Path))*catalog.Sky.Comet.StopHours*hourMs)
	}
	return e.nextMs()
}

func (e *skyEvent) partOf(id string) *skyPart {
	p := e.Parts[id]
	if p == nil {
		p = &skyPart{}
		if e.Parts == nil {
			e.Parts = map[string]*skyPart{}
		}
		e.Parts[id] = p
	}
	return p
}

func (e *skyEvent) pilots() (n int) {
	for _, p := range e.Parts {
		if p.total() > 0 {
			n++
		}
	}
	return n
}

// skyPlay is what a restart may forget.
type skyPlay struct {
	dirty   bool
	savedAt float64
	iceIn   string    // the system that has the comet's ice
	ice     []float64 // when each piece is back, by simTime
	iceNo   int
	waveIn  float64
	shared  []catalog.ChronicleLine      // for every pilot's snapshot
	probes  map[string]*skyProbe         // that are out now, by pilot
	x, y    float64                      // of the comet or the camp
	risks   map[string][]catalog.SkyRisk // what stars would reach, by owner
	close   bool                         // a Test tool wants a star near places of the pilot
	placed  string                       // the event and system that x and y are for
}

func (w *World) loadSkyLocked(ctx context.Context) error {
	if w.store != nil {
		js, err := w.store.LoadWorldState(ctx, skyStateKey)
		if err != nil {
			return err
		}
		if js != "" {
			if err := json.Unmarshal([]byte(js), &w.sky); err != nil {
				return fmt.Errorf("comets and supernovas: %w", err)
			}
		}
	}
	if e := w.sky.Now; e != nil && (len(e.Path) == 0 || slices.ContainsFunc(e.Path, func(id string) bool { return w.stars[id].ID == "" })) {
		w.sky.Now = nil
	}
	w.changeSkyLocked()
	return nil
}

func (w *World) saveSkyLocked() {
	w.skyPlay.dirty, w.skyPlay.savedAt = false, w.simTime
	if w.store != nil && !w.simulated {
		js, _ := json.Marshal(w.sky)
		w.saved("comets and supernovas", w.store.SaveWorldState(context.Background(), skyStateKey, string(js)))
	}
}

// changeSkyLocked makes the galaxy show what events have left.
func (w *World) changeSkyLocked() {
	w.landmarks = universe.LandmarksOf(w.worldSeed)
	if len(w.sky.Changes) > 0 {
		w.landmarks = w.landmarks.With(w.sky.Changes, w.stars, w.starIndex)
	}
	w.deep = nil
	for _, c := range w.sky.Changes {
		if star, ok := w.stars[c.SystemID]; ok && c.Kind == catalog.SkyIce && !star.Iced {
			star.Iced = true
			w.stars[star.ID] = star
			delete(w.reserves, star.ID) // it has more now
			if inst := w.systems[star.ID]; inst != nil {
				inst.State.Star.Iced, inst.untouched, inst.beltFull, inst.beltUnsaved = true, nil, false, true
				inst.State.Asteroids = append(inst.State.Asteroids, universe.IceField(star, nil)...)
			}
		}
	}
}

// skyColoniesLocked adds the colonies that settlers founded after a supernova to those of the seed.
func (w *World) skyColoniesLocked() {
	for _, c := range w.sky.Changes {
		if c.Kind == catalog.SkyColony && w.stars[c.SystemID].ID != "" {
			w.npcColonies[c.SystemID] = npcColony{owner: catalog.NPCs.Settlers, stage: 1, name: c.Name, people: c.People}
		}
	}
}

func (w *World) skyRng(salt int32) *prng.SeededRng {
	return prng.NewSeededRng(prng.HashCoords(w.worldSeed, w.sky.Number, salt, skySalt))
}

func (w *World) activePilotsLocked() (n int) {
	for _, ps := range w.players {
		if ps.activeWithin(int(catalog.Sky.ActiveDays)) {
			n++
		}
	}
	return max(1, n)
}

// readyForSky says whether a pilot knows enough of the game to be told of events.
func readyForSky(ps *PlayerSession) bool { return ps.MilestonesFlags["m1"] }

// stepSkyLocked runs once a second. It brings events, moves them on and ends them.
func (w *World) stepSkyLocked() {
	if w.simulated {
		return
	}
	s, now := &w.sky, w.now().UnixMilli()
	if s.NextAt == 0 {
		s.NextAt = now + int64(catalog.Sky.FirstDays*dayMs)
		w.saveSkyLocked()
	}
	w.findRisksLocked()
	w.stepRemnantsLocked(now)
	if s.Now == nil {
		if s.Paused || now < s.NextAt {
			return
		}
		for _, ps := range w.players { // an event waits for somebody to see it begin
			if ps.Online && readyForSky(ps) {
				w.startSkyLocked(w.nextKindLocked())
				break
			}
		}
		return
	}
	for s.Now != nil && now >= s.Now.nextMs() {
		if !w.advanceSkyLocked() {
			break
		}
	}
	if s.Now == nil {
		return
	}
	w.findRisksLocked()
	w.tellOfSkyLocked()
	if s.Now.Kind == catalog.SkyComet {
		w.stepCometLocked()
	} else {
		w.stepNovaLocked(now)
	}
	if w.skyPlay.dirty && w.simTime-w.skyPlay.savedAt >= skySaveSec {
		w.saveSkyLocked()
	}
}

// nextKindLocked takes turns. A comet that nobody opened goes first, so it is back about a month after it came.
func (w *World) nextKindLocked() catalog.SkyKind {
	s := &w.sky
	if slices.ContainsFunc(s.Returning, func(r skyReturn) bool { return w.now().UnixMilli() >= r.AtMs }) {
		return catalog.SkyComet
	}
	for _, l := range s.Chronicle {
		if l.End == catalog.SkyGathered || l.End == catalog.SkyFaded {
			continue
		}
		if l.Kind == catalog.SkyComet {
			return catalog.SkyNova
		}
		break
	}
	return catalog.SkyComet
}

// startSkyLocked begins an event now, and reports whether the galaxy has a place for it.
func (w *World) startSkyLocked(kind catalog.SkyKind) bool {
	s, now := &w.sky, w.now().UnixMilli()
	s.Number++
	e := &skyEvent{Number: s.Number, Kind: kind, StartMs: now}
	placed := false
	if kind == catalog.SkyNova {
		if placed = w.placeNovaLocked(e); !placed { // everything out there belongs to somebody
			e.Kind = catalog.SkyComet
		}
	}
	if !placed && !w.placeCometLocked(e) {
		s.NextAt = now + dayMs
		w.saveSkyLocked()
		return false
	}
	s.Now = e
	w.skyPlay = skyPlay{}
	w.findRisksLocked()
	w.tellOfSkyLocked()
	for _, d := range w.dangersLocked() {
		if d.cause == dangerStar {
			w.warnAwayLocked(d)
		}
	}
	w.saveSkyLocked()
	return true
}

// advanceSkyLocked does what was due, and reports whether anything more may be.
func (w *World) advanceSkyLocked() bool {
	e := w.sky.Now
	switch e.phase() {
	case catalog.SkyShell:
		w.clearCometLocked()
		if e.Stop++; e.Stop >= len(e.Path) {
			e.Stop = len(e.Path) - 1
			if !e.Back { // it comes back once, or a galaxy where nobody cares would see nothing else
				w.sky.Returning = append(w.sky.Returning, skyReturn{e.Name, w.now().UnixMilli() + int64(catalog.Sky.Comet.ReturnDays*dayMs)})
			}
			w.endSkyLocked(catalog.SkyAway)
			return false
		}
		e.Need = math.Max(e.Need, w.shellLocked())
		for id, p := range e.Parts {
			if ps := w.players[id]; ps != nil && ps.Online && p.total() > 0 {
				w.pushEvent(ps, "info", fmt.Sprintf("The comet %s has moved on to %s, in %s.", e.Name, w.stars[e.sys()].Name, whereabouts(w.stars[e.sys()])))
			}
		}
	case catalog.SkyHeart:
		w.clearCometLocked()
		w.endSkyLocked(catalog.SkyBroken)
		return false
	case catalog.SkySwell:
		w.burstLocked()
	default:
		w.endSkyLocked(e.Left)
		return false
	}
	w.saveSkyLocked()
	return true
}

// endSkyLocked writes an event into the chronicle, and sets when the next one comes.
func (w *World) endSkyLocked(end catalog.SkyEnd) {
	s, e, now := &w.sky, w.sky.Now, w.now().UnixMilli()
	line := skyLine{ChronicleLine: catalog.ChronicleLine{AtMs: now, Kind: e.Kind, Name: e.Name, SystemID: e.sys(), End: end, Pilots: e.pilots(), Colony: e.Colony}, Who: w.skyHelpersLocked(e)}
	w.writeSkyLocked(line)
	quiet := w.skyRng(3).Range(catalog.Sky.QuietDays[0], catalog.Sky.QuietDays[1])
	s.Now, s.NextAt, w.skyPlay = nil, now+int64(quiet*dayMs), skyPlay{}
	w.saveSkyLocked()
}

func (w *World) writeSkyLocked(line skyLine) {
	s := &w.sky
	s.Chronicle = append([]skyLine{line}, s.Chronicle...)
	s.Chronicle = s.Chronicle[:min(len(s.Chronicle), catalog.Sky.Chronicle)]
	w.skyPlay.shared = nil
}

// skyHelpersLocked are those who did most at an event.
func (w *World) skyHelpersLocked(e *skyEvent) (by []founder) {
	ids := slices.SortedFunc(maps.Keys(e.Parts), func(a, b string) int {
		return cmp.Or(cmp.Compare(e.Parts[b].total(), e.Parts[a].total()), cmp.Compare(a, b))
	})
	for _, id := range ids {
		if ps := w.players[id]; ps != nil && e.Parts[id].total() > 0 && len(by) < 8 {
			by = append(by, founder{id, ps.Callsign})
		}
	}
	return by
}

// tellOfSkyLocked brings the news to each pilot once, also if they were away when it happened.
func (w *World) tellOfSkyLocked() {
	e := w.sky.Now
	stage := skyToldStart
	if e.TurnMs > 0 {
		stage = skyToldTurn
	}
	for _, ps := range w.players {
		if ps.Online && (readyForSky(ps) || len(w.openRisksLocked(ps, e.sys())) > 0) && e.Told[ps.ID] < stage {
			w.tellOneOfSkyLocked(ps, stage)
		}
	}
}

func (w *World) tellOneOfSkyLocked(ps *PlayerSession, stage int) {
	e := w.sky.Now
	if e.Told == nil {
		e.Told = map[string]int{}
	}
	star := w.stars[e.sys()]
	e.Told[ps.ID], w.skyPlay.dirty = stage, true
	for _, id := range e.Path {
		ps.Charted[id] = true
	}
	if p := e.Parts[ps.ID]; p != nil {
		p.Seen = false
	}
	ps.Dirty = true
	msg := ""
	switch e.phase() {
	case catalog.SkyShell:
		msg = fmt.Sprintf("The comet %s is passing %s, in %s. Look under Jobs.", e.Name, star.Name, whereabouts(star))
		if e.Back {
			msg = fmt.Sprintf("The comet %s is back, and passes %s, in %s. Look under Jobs.", e.Name, star.Name, whereabouts(star))
		}
	case catalog.SkyHeart:
		msg = fmt.Sprintf("The comet %s has broken open in %s. Its heart stays open for a day.", e.Name, star.Name)
	case catalog.SkySwell:
		msg = fmt.Sprintf("The star %s will burst in %s. Look under Jobs.", star.Name, awayText(float64(e.nextMs()-w.now().UnixMilli())/1000))
	case catalog.SkyLight:
		msg = fmt.Sprintf("The star %s has burst.", star.Name)
		switch e.Left {
		case catalog.SkySaved:
			msg += fmt.Sprintf(" It left a nebula, and its settlers have founded %s.", e.Colony)
		case catalog.SkySeen:
			msg += " It left a black hole."
		}
	}
	if at := w.openRisksLocked(ps, e.sys()); e.phase() == catalog.SkySwell && len(at) > 0 {
		w.pushEvent(ps, "danger", fmt.Sprintf("The star %s will burst in %s, and would destroy %s. Shield your places under Jobs or Empire.", star.Name, awayText(float64(e.nextMs()-w.now().UnixMilli())/1000), riskNames(at)))
		return
	}
	w.pushEvent(ps, "info", msg)
}

// paySkyLocked rewards a pilot for half a part, and for the rest of it. What cannot be halved goes by the whole piece:
// all the data comes with the first half, and an odd piece of ore with the second. It reports whether the part just
// became full.
func (w *World) paySkyLocked(ps *PlayerSession, from string, ore catalog.ResourceID, units, data int) bool {
	p, full := w.sky.Now.partOf(ps.ID), catalog.Sky.FullPart-1e-6
	if p.Paid || p.total() < full/2 || p.Half && p.total() < full {
		return false
	}
	goods, credits, pieces := map[catalog.ResourceID]int{}, int64(0), 0
	if !p.Half {
		credits, pieces, goods[catalog.ResourceDataPrecursor] = catalog.Sky.Credits/2, units/2, data
	}
	if p.Half, p.Paid = true, p.total() >= full; p.Paid {
		credits, pieces = credits+catalog.Sky.Credits-catalog.Sky.Credits/2, pieces+units-units/2
	}
	said := fmt.Sprintf("%s %s cr", from, commas(credits))
	if pieces > 0 {
		goods[ore] = pieces
		said += fmt.Sprintf(", %d %s", pieces, catalog.Resources[ore].Name)
	}
	if goods[catalog.ResourceDataPrecursor] > 0 {
		said += fmt.Sprintf(", %d Precursor Data", data)
	}
	if !p.Paid {
		said += ". The rest comes with a full part"
	} else if units == 0 {
		said += ", and a reading of something very rare"
	}
	w.pushEvent(ps, "success", said+".")
	ps.Player.Credits += credits
	w.recordLedger(context.Background(), "sky_reward", moveEntries("npc:treasury", "player:"+ps.ID, "credits", credits))
	w.landFindsLocked(ps, goods)
	ps.Dirty = true
	w.saveSkyLocked()
	w.savePlayerLocked(context.Background(), ps) // both, so that nobody is paid twice
	return p.Paid
}

// ageSkyLocked makes an event further along by some time.
func (w *World) ageSkyLocked(ms int64) {
	e := w.sky.Now
	if e == nil {
		w.sky.NextAt -= max(0, ms)
	} else {
		e.StartMs -= ms
		if e.TurnMs > 0 {
			e.TurnMs -= ms
		}
	}
	w.saveSkyLocked()
}

// skySpotLocked is where the comet or the camp is in its system.
func (w *World) skySpotLocked() (x, y float64) {
	e, p := w.sky.Now, &w.skyPlay
	if at := fmt.Sprint(e.id(), e.Stop); p.placed != at {
		star := w.stars[e.sys()]
		rng := prng.NewSeededRng(prng.HashCoords(star.Seed, e.Number, 1, skySalt))
		p.placed = at
		p.x, p.y = openSpot(&w.ensureSystem(star.ID).State, rng.Range(0, math.Pi*2))
	}
	return p.x, p.y
}

// skySecLocked is how long until then, in whole minutes, so that it is not sent anew each second.
func (w *World) skySecLocked(ms int64) int64 {
	sec := max(0, ms-w.now().UnixMilli()) / 1000
	if sec > 120 {
		sec -= sec % 60
	}
	return sec
}

func (w *World) skyViewLocked(ps *PlayerSession) catalog.SkyView {
	s := &w.sky
	v := catalog.SkyView{Changes: s.Changes, AtRisk: append([]catalog.SkyRisk{}, w.skyPlay.risks[ps.ID]...), Chronicle: w.skyPlay.shared}
	if v.Changes == nil {
		v.Changes = []catalog.SkyChange{}
	}
	if v.Chronicle == nil {
		v.Chronicle = make([]catalog.ChronicleLine, len(s.Chronicle))
		for i, l := range s.Chronicle {
			v.Chronicle[i] = l.ChronicleLine
			for _, by := range l.Who {
				v.Chronicle[i].By = append(v.Chronicle[i].By, by.Name)
			}
		}
		w.skyPlay.shared = v.Chronicle
	}
	e := s.Now
	if e == nil || e.Told[ps.ID] == 0 {
		return v
	}
	part := e.Parts[ps.ID]
	if part == nil {
		part = &skyPart{}
	}
	x, y := w.skySpotLocked()
	v.Event = &catalog.SkyEvent{
		ID: e.id(), Kind: e.Kind, Name: e.Name, Phase: e.phase(), SystemID: e.sys(), Path: e.Path, Stop: e.Stop, Inward: e.Inward, NextSec: w.skySecLocked(e.nextMs()), EndsSec: w.skySecLocked(e.endsMs()),
		X: math.Round(x), Y: math.Round(y), Back: e.Back, Need: e.Need, Part: roundTo(part.total(), 10), Half: part.Half, Paid: part.Paid, Pilots: e.pilots(), Seen: part.Seen,
		People: e.People, Saved: roundTo(e.Saved, 10), Measured: roundTo(e.Measured, 10), Helped: roundTo(part.Helped, 10), Probes: append([]int{}, part.Probes...), Left: e.Left, Colony: e.Colony,
	}
	if e.Need > 0 {
		v.Event.Done = math.Floor(math.Min(1, e.Done/e.Need)*1000) / 1000
	}
	if p := w.skyPlay.probes[ps.ID]; p != nil {
		v.Event.Probing = math.Ceil(p.left)
	}
	return v
}

// closeToSkyLocked refuses unless the pilot is close to the camp or comet.
func (w *World) closeToSkyLocked(ps *PlayerSession, kind catalog.SkyKind, what string) *CmdError {
	e, p := w.sky.Now, &ps.Player
	if e != nil && e.Kind == kind && e.sys() == ps.CurrentSystemID && p.JumpTransit == nil && p.DockedStationID == nil {
		if x, y := w.skySpotLocked(); math.Hypot(p.X-x, p.Y-y) <= catalog.Sky.UseRange {
			return nil
		}
	}
	return &CmdError{Code: "OUT_OF_RANGE", Message: "Fly close to " + what + " first."}
}

func (w *World) skyCommandLocked(ps *PlayerSession, command string, raw json.RawMessage) *CmdError {
	switch command {
	case "READ_SKY":
		if e := w.sky.Now; e != nil && e.Told[ps.ID] > 0 {
			e.partOf(ps.ID).Seen, w.skyPlay.dirty = true, true
		}
		return nil
	case "TAKE_SETTLERS":
		return w.takeSettlersLocked(ps)
	case "GIVE_SUPPLIES":
		return w.giveSuppliesLocked(ps, raw)
	case "SHIELD_PLACES":
		return w.shieldPlacesLocked(ps, raw)
	}
	return w.placeProbeLocked(ps)
}

// nobodyBuildsLocked refuses to build where a star is about to burst.
func (w *World) nobodyBuildsLocked(sysID string) *CmdError {
	if e := w.sky.Now; e != nil && e.phase() == catalog.SkySwell && e.sys() == sysID {
		return &CmdError{Code: "FORBIDDEN", Message: "This star is about to burst. Nobody can build here now."}
	}
	return nil
}

// forgetSkyLocked leaves nothing of a deleted player in events but that somebody took part.
func (w *World) forgetSkyLocked(id string) {
	if e := w.sky.Now; e != nil {
		delete(e.Parts, id)
		delete(e.Told, id)
		delete(w.skyPlay.probes, id)
	}
	for _, by := range w.sky.Shields {
		delete(by, id)
	}
	w.renameSkyLocked(id, "", store.FormerPilot)
}

func (w *World) renameSkyLocked(id, newID, name string) {
	for i := range w.sky.Chronicle {
		for j := range w.sky.Chronicle[i].Who {
			if f := &w.sky.Chronicle[i].Who[j]; f.ID == id {
				*f = founder{newID, name}
			}
		}
	}
	w.skyPlay.shared = nil
	w.saveSkyLocked()
}

// What the operator can do about events.
const (
	SkyStart  = "start"
	SkyStop   = "stop"
	SkyPause  = "pause"
	SkyResume = "resume"
	SkyShow   = "show"
)

// ControlSky starts, stops or pauses events for the operator, and says what happens now.
func (w *World) ControlSky(do, kind string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	s, when := &w.sky, func(ms int64) string { return time.UnixMilli(ms).UTC().Format("2 January 15:04") + " UTC" }
	switch do {
	case SkyStart:
		if kind != string(catalog.SkyComet) && kind != string(catalog.SkyNova) {
			return "", fmt.Errorf("start a comet or a nova, not %q", kind)
		}
		if s.Now != nil {
			return "", fmt.Errorf("%s is still going on. Stop it first", s.Now.Name)
		}
		if !w.startSkyLocked(catalog.SkyKind(kind)) {
			return "", fmt.Errorf("the galaxy has no place for it")
		}
		if string(s.Now.Kind) != kind {
			return fmt.Sprintf("No star is far enough from what players built, so the comet %s comes instead.", s.Now.Name), nil
		}
	case SkyStop:
		if s.Now == nil {
			return "", fmt.Errorf("nothing is going on")
		}
		w.dropSkyLocked()
		return "Stopped. The next event comes on " + when(s.NextAt) + ".", nil
	case SkyPause, SkyResume:
		s.Paused = do == SkyPause
		w.saveSkyLocked()
	case SkyShow:
	default:
		return "", fmt.Errorf("unknown: %q", do)
	}
	switch {
	case s.Now != nil:
		return fmt.Sprintf("%s %s (%s) is at %s until %s.", s.Now.Kind, s.Now.Name, s.Now.phase(), w.stars[s.Now.sys()].Name, when(s.Now.nextMs())), nil
	case s.Paused:
		return "No comet or supernova will come until you run: sky resume", nil
	}
	return "The next one comes after " + when(s.NextAt) + ", as soon as a pilot is online.", nil
}

// dropSkyLocked ends an event as if it had never come.
func (w *World) dropSkyLocked() {
	e := w.sky.Now
	delete(w.sky.Shields, e.sys())
	w.clearCometLocked()
	for _, ps := range w.players {
		if ps.Player.Settlers > 0 {
			ps.Player.Settlers, ps.Dirty = 0, true
		}
	}
	if e.Left != "" || e.TurnMs > 0 { // what it changed stays
		end := e.Left
		if e.Kind == catalog.SkyComet {
			end = catalog.SkyBroken
		}
		w.endSkyLocked(end)
		return
	}
	quiet := w.skyRng(3).Range(catalog.Sky.QuietDays[0], catalog.Sky.QuietDays[1])
	w.sky.Now, w.sky.NextAt, w.skyPlay = nil, w.now().UnixMilli()+int64(quiet*dayMs), skyPlay{}
	w.saveSkyLocked()
}

// skyForTestLocked begins an event for the pilot who asked, in place of what goes on.
func (w *World) skyForTestLocked(ps *PlayerSession, kind catalog.SkyKind) (string, *CmdError) {
	if w.sky.Now != nil {
		w.dropSkyLocked()
	}
	w.skyPlay.close = true
	if !w.startSkyLocked(kind) || w.sky.Now.Kind != kind {
		return "", &CmdError{Code: "FORBIDDEN", Message: "The galaxy has no place for it now."}
	}
	e := w.sky.Now
	if e.Told[ps.ID] == 0 {
		w.tellOneOfSkyLocked(ps, skyToldStart)
	}
	if kind == catalog.SkyComet {
		return fmt.Sprintf("A comet has come, in %s. It is under Jobs, and on your map. Turn on instant jumps to get there at once.", whereabouts(w.stars[e.sys()])), nil
	}
	if len(w.openRisksLocked(ps, e.sys())) > 0 {
		return "A star near your places is about to burst. Shield them under Empire, or see what happens without. It is under Jobs, and on your map.", nil
	}
	return "A star is about to burst. It is under Jobs, and on your map. Turn on instant jumps to get there at once.", nil
}

// skySkipForTestLocked moves an event on to what comes next.
func (w *World) skySkipForTestLocked() (string, *CmdError) {
	e := w.sky.Now
	if e == nil {
		return "", &CmdError{Code: "FORBIDDEN", Message: "Start a comet or a supernova first."}
	}
	left, warn := e.nextMs()-w.now().UnixMilli(), int64(catalog.Sky.Nova.WarnSec*1000)
	if e.phase() == catalog.SkySwell && left > warn {
		w.ageSkyLocked(left - warn)
		return "The star bursts in a minute.", nil
	}
	w.ageSkyLocked(left)
	was := e.phase()
	w.advanceSkyLocked()
	switch {
	case w.sky.Now == nil:
		return "The event is over. It is in the chronicle.", nil
	case was == catalog.SkySwell:
		return "The star has burst.", nil
	}
	return "The comet is at its next stop, " + w.stars[e.sys()].Name + ", in " + whereabouts(w.stars[e.sys()]) + ".", nil
}

// skyPartForTestLocked does nearly all of a pilot's part.
func (w *World) skyPartForTestLocked(ps *PlayerSession) (string, *CmdError) {
	e := w.sky.Now
	switch {
	case e == nil:
		return "", &CmdError{Code: "FORBIDDEN", Message: "Start a comet or a supernova first."}
	case e.phase() == catalog.SkyShell:
		p := e.partOf(ps.ID)
		p.Work = math.Max(p.Work, catalog.Sky.FullPart)
		e.Done = math.Max(e.Done, e.Need-0.1)
		w.saveSkyLocked()
		return "Your part is done, and the comet is about to break. Mine its ice or shoot it once more.", nil
	case e.phase() == catalog.SkyHeart:
		w.workAtCometLocked(ps, catalog.Sky.FullPart)
	case e.phase() == catalog.SkySwell:
		w.helpSettlersLocked(ps, catalog.Sky.FullPart)
	default:
		return "", &CmdError{Code: "FORBIDDEN", Message: "The star has burst already."}
	}
	return "Your part is done.", nil
}

// whereabouts says how safe a system is, so that nobody flies a first ship to its end.
func whereabouts(star catalog.StarSystemDef) string {
	if star.HazardLevel == 0 {
		return "safe space"
	}
	return fmt.Sprintf("deep space at hazard %d", star.HazardLevel)
}
