package sim

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/prng"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

// Hive nests: where they are, their waves and stages, and what beating one gives.

const (
	nestSiteSalt  int32 = 20707
	nestSalt      int32 = 20809
	nestsStateKey       = "nests"
)

// hiveNest is one of the few nests in the world. Each has a slot, and comes back somewhere
// else in it once beaten.
type hiveNest struct {
	catalog.HiveNest
	slot     int
	number   int32 // how often it has returned; decides everything random about it
	returnAt int64 // ms, while State is NestReturning
	heard    map[string]bool
	damage   map[string]float64 // by pilot
	empty    float64            // seconds without pilots
	launchIn float64
	pilots   float64 // its carrier's strength is for this many
}

// savedNest is what outlasts a restart. A fight does not: the nest sleeps again.
type savedNest struct {
	Number   int32  `json:"number"`
	SystemID string `json:"systemId"`
	ReturnAt int64  `json:"returnAt,omitempty"` // 0 if it is there
}

// loadNestsLocked restores the nests, or places the first ones.
func (w *World) loadNestsLocked(ctx context.Context) error {
	var saved []savedNest
	if w.store != nil {
		js, err := w.store.LoadWorldState(ctx, nestsStateKey)
		if err != nil {
			return err
		}
		if js != "" {
			if err := json.Unmarshal([]byte(js), &saved); err != nil {
				return fmt.Errorf("nests: %w", err)
			}
		}
	}
	for slot := range catalog.Encounters.Nest.Slots {
		s := savedNest{}
		if slot < len(saved) {
			s = saved[slot]
		}
		if _, ok := w.stars[s.SystemID]; !ok {
			s.SystemID = w.nestSiteLocked(slot, s.Number)
		}
		n := w.placeNestLocked(slot, s.Number, s.SystemID)
		if s.ReturnAt > 0 {
			n.State, n.returnAt = catalog.NestReturning, s.ReturnAt
		}
		w.nests = append(w.nests, n)
	}
	return nil
}

func (w *World) saveNestsLocked(ctx context.Context) {
	if w.store == nil {
		return
	}
	saved := make([]savedNest, len(w.nests))
	for i, n := range w.nests {
		saved[i] = savedNest{Number: n.number, SystemID: n.SystemID, ReturnAt: n.returnAt}
	}
	js, _ := json.Marshal(saved)
	w.saved("nests", w.store.SaveWorldState(ctx, nestsStateKey, string(js)))
}

// nestSiteLocked picks a system for a nest, away from every other nest and its own last place.
func (w *World) nestSiteLocked(slot int, number int32) string {
	def := catalog.Encounters.Nest.Slots[slot]
	var sites []string
	for _, s := range w.starList {
		ly := math.Hypot(s.X, s.Y)
		if s.Security == def.Zone && ly >= def.MinLY && ly <= def.MaxLY &&
			!slices.ContainsFunc(w.nests, func(n *hiveNest) bool { return n.SystemID == s.ID }) &&
			!slices.ContainsFunc(w.strongholds, func(h *stronghold) bool { return h.SystemID == s.ID }) {
			sites = append(sites, s.ID)
		}
	}
	slices.Sort(sites)
	rng := prng.NewSeededRng(prng.HashCoords(w.worldSeed, int32(slot), number, nestSiteSalt))
	return sites[rng.Int(0, len(sites)-1)]
}

func (w *World) placeNestLocked(slot int, number int32, sysID string) *hiveNest {
	return newNest(&w.ensureSystem(sysID).State, slot, number)
}

func newNest(sys *catalog.ActiveSystemState, slot int, number int32) *hiveNest {
	d := catalog.Encounters.Nest
	level := d.Slots[slot].Level
	rng := prng.NewSeededRng(prng.HashCoords(sys.Star.Seed, number, 0, nestSalt))
	n := &hiveNest{slot: slot, number: number, HiveNest: catalog.HiveNest{
		ID: fmt.Sprintf("nest-%d-%d", slot, number), Name: d.Names[rng.Int(0, len(d.Names)-1)], SystemID: sys.Star.ID, Level: level,
		Waves: len(d.Levels[level-1].Waves), Stages: len(d.Stages), DamageNeed: d.MinDamage,
	}}
	n.X, n.Y = openSpot(sys, rng.Range(0, math.Pi*2))
	n.sleep(0)
	return n
}

// sleep makes a nest as good as new, and refuses pilots for a while.
func (n *hiveNest) sleep(rest float64) {
	n.State, n.SecLeft, n.Wave, n.NextWaveIn, n.Stage, n.Hull, n.MaxHull = catalog.NestAsleep, rest, 0, 0, 0, 0, 0
	n.heard, n.damage, n.empty, n.launchIn, n.pilots = map[string]bool{}, map[string]float64{}, 0, 0, float64(catalog.Encounters.Nest.Pilots)
}

func (n *hiveNest) awake() bool {
	return n.State == catalog.NestWaking || n.State == catalog.NestWaves || n.State == catalog.NestBoss
}

// helpers are the pilots who have earned a share.
func (n *hiveNest) helpers() int {
	c := 0
	for _, dealt := range n.damage {
		if dealt >= n.DamageNeed {
			c++
		}
	}
	return c
}

// strengthOf is how many pilots the Hive takes a player for, by the ship they fly.
func strengthOf(ps *PlayerSession) float64 {
	if ps == nil {
		return 1
	}
	return math.Max(1, catalog.Hulls[ps.Player.HullID].Pilots)
}

func strengthOfAll(pilots []*PlayerSession) float64 {
	sum := 0.0
	for _, ps := range pilots {
		sum += strengthOf(ps)
	}
	return sum
}

// helpStrengthLocked is the strength of all helpers together.
func (w *World) helpStrengthLocked(n *hiveNest) float64 {
	sum := 0.0
	for id, dealt := range n.damage {
		if dealt >= n.DamageNeed {
			sum += strengthOf(w.players[id])
		}
	}
	return sum
}

// nestHarmLocked is how many times as hard the drones of a nest that is awake hit a pilot, by the ship they fly.
func (w *World) nestHarmLocked(ps *PlayerSession) float64 {
	return w.nestHarmTo(ps.CurrentSystemID, ps.Player.HullID)
}

func (w *World) nestHarmTo(sysID string, hull catalog.HullID) float64 {
	if catalog.Hulls[hull].Pilots <= float64(catalog.Encounters.Nest.Pilots) {
		return 1
	}
	if n := w.nestInLocked(sysID); n != nil && n.awake() {
		return cmp.Or(catalog.Encounters.Nest.Levels[n.Level-1].BigShipHarm[hull], 1)
	}
	return 1
}

func (w *World) nestInLocked(sysID string) *hiveNest {
	for _, n := range w.nests {
		if n.SystemID == sysID && n.State != catalog.NestReturning {
			return n
		}
	}
	return nil
}

// nestsKnownLocked are the nests a player has found, and those that call everyone.
func (w *World) nestsKnownLocked(ps *PlayerSession) []catalog.HiveNest {
	out := make([]catalog.HiveNest, 0)
	for _, n := range w.nests {
		if n.State == catalog.NestReturning || !(n.awake() || ps.FoundNests[n.ID]) {
			continue
		}
		view := n.HiveNest
		view.SecLeft, view.NextWaveIn = math.Ceil(view.SecLeft), math.Ceil(view.NextWaveIn)
		view.Hull, view.Helpers, view.DamageDone = math.Ceil(view.Hull), n.helpers(), math.Floor(w.countedLocked(n.damage, ps, n.DamageNeed))
		out = append(out, view)
	}
	return out
}

func (w *World) findNestLocked(ps *PlayerSession, n *hiveNest) {
	if ps.FoundNests[n.ID] {
		return
	}
	if ps.FoundNests == nil {
		ps.FoundNests = map[string]bool{}
	}
	ps.FoundNests[n.ID], ps.Charted[n.SystemID], ps.Dirty = true, true, true
	w.pushEvent(ps, "warn", fmt.Sprintf("You found a Hive nest: %s sleeps in %s.", n.Name, w.stars[n.SystemID].Name))
}

// scanForNestsLocked is part of a deep-space ping.
func (w *World) scanForNestsLocked(ps *PlayerSession, cur catalog.StarSystemDef, rangeLY float64) {
	for _, n := range w.nests {
		if star := w.stars[n.SystemID]; n.State != catalog.NestReturning && math.Hypot(star.X-cur.X, star.Y-cur.Y) <= rangeLY {
			w.findNestLocked(ps, n)
		}
	}
}

// wakeNestLocked starts the countdown to a fight, and calls everyone to it.
func (w *World) wakeNestLocked(ps *PlayerSession) *CmdError {
	d, n := catalog.Encounters.Nest, w.nestInLocked(ps.CurrentSystemID)
	if n == nil || ps.Player.JumpTransit != nil || ps.Player.DockedStationID != nil || math.Hypot(ps.Player.X-n.X, ps.Player.Y-n.Y) > d.WakeRange {
		return &CmdError{Code: "OUT_OF_RANGE", Message: "Fly close to a Hive nest to wake it."}
	}
	if n.awake() {
		return &CmdError{Code: "INVALID_STATE", Message: "The nest is already awake."}
	}
	if n.SecLeft > 0 {
		return &CmdError{Code: "INVALID_STATE", Message: fmt.Sprintf("The nest is still settling. Wait %.0f seconds.", math.Ceil(n.SecLeft))}
	}
	w.findNestLocked(ps, n)
	n.State, n.SecLeft = catalog.NestWaking, d.GatherSec
	if w.onlineLocked() < 2 {
		n.SecLeft = d.AloneSec
	}
	w.announceNestLocked(n, ps.Callsign+" is waking")
	return nil
}

// announceNestLocked tells every pilot online who has not heard of a waking nest yet.
func (w *World) announceNestLocked(n *hiveNest, what string) {
	star := w.stars[n.SystemID]
	for _, ps := range w.players {
		if !ps.Online || n.heard[ps.ID] {
			continue
		}
		n.heard[ps.ID], ps.Charted[star.ID], ps.Dirty = true, true, true
		w.pushEvent(ps, "warn", fmt.Sprintf("%s the Hive nest %s in %s! It wakes in %s.", what, n.Name, star.Name, clock(n.SecLeft)))
	}
}

func clock(sec float64) string {
	s := int(math.Ceil(sec))
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// stepNestsElsewhereLocked runs once a second for what does not need pilots nearby.
func (w *World) stepNestsElsewhereLocked(dt float64) {
	d := catalog.Encounters.Nest
	for i, n := range w.nests {
		switch n.State {
		case catalog.NestReturning:
			if w.now().UnixMilli() >= n.returnAt {
				w.nests[i] = w.placeNestLocked(n.slot, n.number, n.SystemID)
				w.saveNestsLocked(context.Background())
			}
			continue
		case catalog.NestAsleep:
			n.SecLeft = math.Max(0, n.SecLeft-dt)
		case catalog.NestWaking:
			w.announceNestLocked(n, "A pilot is waking")
			if n.SecLeft -= dt; n.SecLeft <= 0 {
				n.State, n.SecLeft = catalog.NestWaves, 0
			}
		default:
			if len(w.pilotsAtLocked(n.SystemID)) > 0 {
				n.empty = 0
			} else if n.empty += dt; n.empty >= d.EmptySec {
				w.removeNestDronesLocked(n)
				for _, ps := range w.players {
					if ps.Online && n.damage[ps.ID] > 0 {
						w.pushEvent(ps, "danger", "The Hive nest "+n.Name+" went back to sleep.")
					}
				}
				n.sleep(d.RestSec)
			}
		}
		for _, ps := range w.players {
			if ps.Online && ps.CurrentSystemID == n.SystemID && ps.Player.JumpTransit == nil {
				w.findNestLocked(ps, n)
			}
		}
	}
}

// nestCrewLocked brings in drones that belong to a nest.
func (w *World) nestCrewLocked(inst *SystemInstance, n *hiveNest, rng *prng.SeededRng, group []string, x, y float64) []*catalog.DroneEntity {
	return w.addVisitorsLocked(inst, rng, group, x, y, n.X, n.Y, n.ID)
}

// nestWave is the group of a wave for pilots of some strength together.
func nestWave(n *catalog.HiveNest, strength float64) []string {
	d := catalog.Encounters.Nest
	level := d.Levels[n.Level-1]
	group := slices.Clone(level.Waves[n.Wave-1])
	for i := range int((math.Min(strength, float64(d.MaxPilots)) - float64(d.Pilots)) * float64(d.ExtraDrones)) {
		group = append(group, level.Extra[i%len(level.Extra)])
	}
	return group
}

// stepNestLocked runs the fight in a system with pilots.
func (w *World) stepNestLocked(inst *SystemInstance, dt float64) {
	n := w.nestInLocked(inst.State.Star.ID)
	if n == nil || (n.State != catalog.NestWaves && n.State != catalog.NestBoss) {
		return
	}
	pilots := w.pilotsAtLocked(n.SystemID)
	if len(pilots) == 0 {
		return
	}
	if n.State == catalog.NestBoss {
		w.stepCarrierLocked(inst, n, pilots, dt)
		return
	}
	if slices.ContainsFunc(inst.State.Drones, func(dr catalog.DroneEntity) bool { return dr.CallID == n.ID }) {
		return
	}
	if n.NextWaveIn -= dt; n.NextWaveIn > 0 {
		return
	}
	d := catalog.Encounters.Nest
	n.Wave++
	n.NextWaveIn = d.WaveGapSec
	rng := prng.NewSeededRng(prng.HashCoords(inst.State.Star.Seed, n.number, int32(n.Wave), nestSalt))
	if n.Wave <= n.Waves {
		from := rng.Range(0, math.Pi*2)
		w.nestCrewLocked(inst, n, rng, nestWave(&n.HiveNest, strengthOfAll(pilots)), n.X+math.Cos(from)*d.WaveDistance, n.Y+math.Sin(from)*d.WaveDistance)
		w.tellLocked(pilots, "warn", fmt.Sprintf("Nest %s: wave %d of %d.", n.Name, n.Wave, n.Waves))
		return
	}
	n.Wave, n.State, n.Stage, n.launchIn = n.Waves, catalog.NestBoss, 1, 0
	level := d.Levels[n.Level-1]
	boss := w.nestCrewLocked(inst, n, rng, []string{d.Boss}, n.X, n.Y)[0]
	boss.Name = catalog.DroneTypes[d.Boss].Name
	boss.Hull, boss.MaxHull, boss.Shield, boss.MaxShield = level.BossHull, level.BossHull, level.BossShield, level.BossShield
	n.Hull, n.MaxHull = boss.Hull, boss.MaxHull
	w.tellLocked(pilots, "danger", "The Hive carrier wakes!")
}

// stepCarrierLocked makes the carrier launch drones, and ends the fight once it is gone.
func (w *World) stepCarrierLocked(inst *SystemInstance, n *hiveNest, pilots []*PlayerSession, dt float64) {
	d := catalog.Encounters.Nest
	at, launched := -1, 0
	for i := range inst.State.Drones {
		if dr := &inst.State.Drones[i]; dr.CallID == n.ID {
			if dr.Variant == d.Boss {
				at = i
			} else {
				launched++
			}
		}
	}
	if at < 0 {
		w.beatNestLocked(n)
		return
	}
	boss := &inst.State.Drones[at]
	// It is stronger for every pilot who takes a real part, and more so for a big ship.
	if s := math.Min(w.helpStrengthLocked(n), float64(d.MaxPilots)); s > n.pilots {
		more := d.Levels[n.Level-1].BossHull * d.BossGrowth * (s - n.pilots)
		n.pilots = s
		boss.Hull += more
		boss.MaxHull += more
	}
	n.Hull, n.MaxHull = boss.Hull, boss.MaxHull
	for n.Stage < len(d.Stages) && boss.Hull <= boss.MaxHull*d.Stages[n.Stage].At {
		n.Stage++
		n.launchIn = 0
		w.tellLocked(pilots, "danger", "The Hive carrier is damaged, and launches more drones!")
	}
	if !boss.Hunting {
		return
	}
	stage := d.Stages[n.Stage-1]
	if n.launchIn -= dt; n.launchIn > 0 || launched+len(stage.Launch) > d.MaxLaunched {
		return
	}
	n.launchIn = stage.EverySec
	rng := prng.NewSeededRng(prng.HashCoords(inst.State.Star.Seed, n.number, int32(w.simTime), nestSalt))
	x, y, alert, by := boss.X, boss.Y, boss.AlertLeft, boss.AlertedBy
	for _, dr := range w.nestCrewLocked(inst, n, rng, stage.Launch, x, y) {
		dr.Launched, dr.AlertLeft, dr.AlertedBy = true, alert, by
	}
}

// beatNestLocked pays everyone who helped, and sends the nest to its next place.
func (w *World) beatNestLocked(n *hiveNest) {
	d, ctx := catalog.Encounters.Nest, context.Background()
	w.removeNestDronesLocked(n)
	level := d.Levels[n.Level-1]
	goods := map[catalog.ResourceID]int{catalog.ResourceHiveCore: level.Cores}
	for id, units := range level.Goods {
		goods[id] = units
	}
	type helper struct {
		name  string
		dealt float64
	}
	var by []helper
	for _, ps := range w.earnedLocked(n.damage, n.DamageNeed, catalog.Rules.Wing.LeastShare) {
		ps.did("nests")
		w.rewardLocked(ps, level.Credits, goods, fmt.Sprintf("The Hive carrier is destroyed! You earn %d Hive core%s", level.Cores, plural(level.Cores)))
		by = append(by, helper{ps.Callsign, n.damage[ps.ID]})
	}
	slices.SortFunc(by, func(a, b helper) int { return cmp.Or(cmp.Compare(b.dealt, a.dealt), cmp.Compare(a.name, b.name)) })
	names := make([]string, 0, 3)
	for _, h := range by[:min(3, len(by))] {
		names = append(names, h.name)
	}
	who := strings.Join(names, ", ")
	if more := len(by) - len(names); more > 0 {
		who += fmt.Sprintf(" and %d more", more)
	}
	for _, ps := range w.players {
		delete(ps.FoundNests, n.ID)
		if ps.Online && who != "" {
			w.pushEvent(ps, "info", fmt.Sprintf("The Hive nest %s has fallen to %s.", n.Name, who))
		}
	}
	n.State = catalog.NestReturning
	n.returnAt = w.now().Add(time.Duration(d.ReturnHours * float64(time.Hour))).UnixMilli()
	n.number++
	n.SystemID = w.nestSiteLocked(n.slot, n.number)
	w.saveNestsLocked(ctx)
}

func (w *World) removeNestDronesLocked(n *hiveNest) {
	st := &w.ensureSystem(n.SystemID).State
	st.Drones = slices.DeleteFunc(st.Drones, func(dr catalog.DroneEntity) bool { return dr.CallID == n.ID })
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func (w *World) tellLocked(pilots []*PlayerSession, severity, msg string) {
	for _, ps := range pilots {
		w.pushEvent(ps, severity, msg)
	}
}

// openSpot is the clearest of eight places around the star, away from what drones guard.
func openSpot(sys *catalog.ActiveSystemState, turn float64) (x, y float64) {
	best, r := -1.0, catalog.Rules.Map.ArrivalRadius*1.4*universe.SystemScale(sys.Star)
	for i := range 8 {
		a := turn + float64(i)*math.Pi/4
		ax, ay, clear := math.Cos(a)*r, math.Sin(a)*r, math.Inf(1)
		for _, der := range sys.Derelicts {
			clear = math.Min(clear, math.Hypot(der.X-ax, der.Y-ay))
		}
		if clear > best+1e-6 {
			best, x, y = clear, ax, ay
		}
	}
	return x, y
}
