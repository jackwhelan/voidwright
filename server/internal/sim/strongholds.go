package sim

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

// Hive strongholds: fortresses that pilots take apart piece by piece, in one fight. The pylons cover the rest,
// then the hangars cover the heart. Raids leave clues to where the nearest one is.

const (
	strongholdSiteSalt  int32 = 20903
	strongholdSalt      int32 = 20947
	strongholdsStateKey       = "strongholds"
)

// hivePhases are the parts that stand open in each phase of the fight.
var hivePhases = [3]string{catalog.DronePylon, catalog.DroneHangar, catalog.DroneHeart}

// stronghold is one of the few in the world, one of each level. Beaten ones come back somewhere else.
type stronghold struct {
	catalog.Stronghold
	number   int32 // how often it has returned; decides everything random about it
	returnAt int64 // ms, while State is StrongholdReturning
	heard    map[string]bool
	damage   map[string]float64 // by pilot
	mended   map[string]float64 // by captain, on friends who fight
	empty    float64            // seconds without pilots
	launchIn float64
	launches int
	pilots   float64 // its heart's strength is for this many
}

func (h *stronghold) level() *catalog.StrongholdLevel {
	return &catalog.Encounters.Stronghold.Levels[h.Level-1]
}

func (h *stronghold) awake() bool {
	return h.State == catalog.StrongholdWaking || h.State == catalog.StrongholdFight
}

// loadStrongholdsLocked restores the strongholds, or places the first ones. Like nests, they are saved without their fight.
func (w *World) loadStrongholdsLocked(ctx context.Context) error {
	var saved []savedNest
	if w.store != nil {
		js, err := w.store.LoadWorldState(ctx, strongholdsStateKey)
		if err != nil {
			return err
		}
		if js != "" {
			if err := json.Unmarshal([]byte(js), &saved); err != nil {
				return fmt.Errorf("strongholds: %w", err)
			}
		}
	}
	chosen := false
	for i := range catalog.Encounters.Stronghold.Levels {
		s := savedNest{}
		if i < len(saved) {
			s = saved[i]
		}
		if _, ok := w.stars[s.SystemID]; !ok {
			s.SystemID, chosen = w.strongholdSiteLocked(i+1, s.Number), true
		}
		if s.SystemID == "" {
			continue // a small world has no place for it
		}
		h := w.placeStrongholdLocked(i+1, s.Number, s.SystemID)
		if s.ReturnAt > 0 {
			h.State, h.returnAt = catalog.StrongholdReturning, s.ReturnAt
		}
		w.strongholds = append(w.strongholds, h)
	}
	if chosen { // or a station built since could move one that pilots have found
		w.saveStrongholdsLocked(ctx)
	}
	return nil
}

func (w *World) saveStrongholdsLocked(ctx context.Context) {
	if w.store == nil {
		return
	}
	saved := make([]savedNest, len(catalog.Encounters.Stronghold.Levels))
	for _, h := range w.strongholds {
		saved[h.Level-1] = savedNest{Number: h.number, SystemID: h.SystemID, ReturnAt: h.returnAt}
	}
	js, _ := json.Marshal(saved)
	w.saved("strongholds", w.store.SaveWorldState(ctx, strongholdsStateKey, string(js)))
}

// strongholdSiteLocked picks a system, away from nests, the other strongholds, its own last place, landmarks and anything built.
func (w *World) strongholdSiteLocked(level int, number int32) string {
	def := catalog.Encounters.Stronghold.Levels[level-1]
	taken := map[string]bool{}
	for _, n := range w.nests {
		taken[n.SystemID] = true
	}
	for _, h := range w.strongholds {
		taken[h.SystemID] = true
	}
	for i := range w.sharedStructures {
		taken[w.sharedStructures[i].SystemID] = true
	}
	var sites []string
	for _, s := range w.starList {
		if ly := math.Hypot(s.X, s.Y); s.HazardLevel == def.Hazard && ly >= def.MinLY && ly <= def.MaxLY && !taken[s.ID] && w.landmarks.Sites[s.ID] == "" {
			sites = append(sites, s.ID)
		}
	}
	if len(sites) == 0 {
		return ""
	}
	slices.Sort(sites)
	rng := prng.NewSeededRng(prng.HashCoords(w.worldSeed, int32(level), number, strongholdSiteSalt))
	return sites[rng.Int(0, len(sites)-1)]
}

func (w *World) placeStrongholdLocked(level int, number int32, sysID string) *stronghold {
	d, sys := &catalog.Encounters.Stronghold, &w.ensureSystem(sysID).State
	rng := prng.NewSeededRng(prng.HashCoords(sys.Star.Seed, number, 0, strongholdSalt))
	h := &stronghold{number: number, Stronghold: catalog.Stronghold{
		ID: fmt.Sprintf("stronghold-%d-%d", level, number), Name: d.Names[rng.Int(0, len(d.Names)-1)], Level: level,
		SystemID: sysID, MapX: sys.Star.X, MapY: sys.Star.Y, DamageNeed: d.Levels[level-1].MinDamage,
	}}
	// Beyond the planets, which would otherwise pass through it.
	r := 0.0
	for _, pl := range sys.Planets {
		r = math.Max(r, pl.OrbitRadius)
	}
	angle := rng.Range(0, math.Pi*2)
	h.X, h.Y = math.Cos(angle)*(r+d.Outside), math.Sin(angle)*(r+d.Outside)
	h.rest(0)
	return h
}

// rest makes a stronghold whole, and refuses pilots for a while.
func (h *stronghold) rest(sec float64) {
	h.State, h.SecLeft, h.Phase, h.Left, h.Hull = catalog.StrongholdQuiet, sec, 0, 0, 1
	h.Alone = false
	h.heard, h.damage, h.mended = map[string]bool{}, map[string]float64{}, map[string]float64{}
	h.empty, h.launchIn, h.launches, h.pilots = 0, 0, 0, h.level().Pilots
}

func (w *World) strongholdInLocked(sysID string) *stronghold {
	for _, h := range w.strongholds {
		if h.SystemID == sysID && h.State != catalog.StrongholdReturning {
			return h
		}
	}
	return nil
}

// strongholdsKnownLocked are those a player has found or has clues to, and those under attack.
func (w *World) strongholdsKnownLocked(ps *PlayerSession) []catalog.Stronghold {
	d, out := &catalog.Encounters.Stronghold, make([]catalog.Stronghold, 0)
	for _, h := range w.strongholds {
		clues := ps.HiveClues[h.ID]
		if h.State == catalog.StrongholdReturning || clues == 0 && !h.awake() {
			continue
		}
		if clues < d.Clues && !h.awake() {
			// The same number of clues always draws the same circle, so that it gives nothing else away.
			rng := prng.NewSeededRng(prng.HashCoords(w.worldSeed^prng.HashString(h.ID), int32(clues), 0, strongholdSalt))
			r := d.ClueLY[clues-1]
			angle, off := rng.Range(0, math.Pi*2), rng.Range(0, 0.85)*r
			out = append(out, catalog.Stronghold{ID: h.ID, Name: h.Name, Level: h.Level, State: catalog.StrongholdQuiet, Hull: 1, Clues: clues, DamageNeed: h.DamageNeed,
				RadiusLY: r, MapX: roundTo(h.MapX+math.Cos(angle)*off, 10), MapY: roundTo(h.MapY+math.Sin(angle)*off, 10)})
			continue
		}
		view := h.Stronghold
		view.Clues, view.SecLeft, view.Hull = d.Clues, math.Ceil(view.SecLeft), math.Ceil(view.Hull*100)/100
		view.Helpers, view.DamageDone = len(h.helperIDs()), math.Floor(h.work(ps.ID))
		if shares, _ := h.shares(); shares[ps.ID] > 0 {
			view.Share = math.Round(shares[ps.ID]*100) / 100
		}
		out = append(out, view)
	}
	return out
}

// work is what a pilot did for the fight: damage, and what their ship repaired on friends who fight and came aboard.
func (h *stronghold) work(id string) float64 { return h.damage[id] + h.mended[id] }

// helperIDs are the pilots who have earned a share, in a fixed order.
func (h *stronghold) helperIDs() []string {
	ids := slices.Collect(maps.Keys(h.damage))
	for id := range h.mended {
		if _, ok := h.damage[id]; !ok {
			ids = append(ids, id)
		}
	}
	ids = slices.DeleteFunc(ids, func(id string) bool { return h.work(id) < h.DamageNeed })
	slices.Sort(ids)
	return ids
}

// takesPartLocked says whether what a ship does by itself counts as its pilot's work. The small guns and the escorts of a big
// ship would earn a share for somebody who left it there.
func (w *World) takesPartLocked(ps *PlayerSession) bool {
	return ps == nil || ps.Player.Aim != nil || ps.Player.Order.Type == "ATTACK" || w.simTime-ps.actedAt <= catalog.Encounters.Stronghold.IdleSec
}

// aloneLocked says whether one ship fights without the other pilot that the far stronghold takes on a shared server. Who did
// enough for a share counts for the rest of the fight, so that a lost ship does not undo what a group did. A flagship is enough
// by itself, and so is any capital ship in solo. Escorts are no company: this is there to bring players together.
func (w *World) aloneLocked(h *stronghold, pilots []*PlayerSession) bool {
	if w.solo || h.level().Mend == 0 {
		return false
	}
	fighting := map[string]bool{}
	for _, id := range h.helperIDs() {
		fighting[id] = true
	}
	for _, ps := range pilots {
		if strengthOf(ps) >= catalog.Encounters.Stronghold.AloneBelow {
			return false
		}
		if h.work(ps.ID) > 0 {
			fighting[ps.ID] = true
		}
	}
	return len(fighting) < 2
}

// mendedLocked remembers what a captain's ship repaired on a guest who takes part in a fight here.
func (w *World) mendedLocked(captain, guest *PlayerSession, amount float64) {
	if h := w.strongholdInLocked(guest.CurrentSystemID); h != nil && h.State == catalog.StrongholdFight && h.damage[guest.ID] > 0 && amount > 0 {
		h.mended[captain.ID] += amount
	}
}

// shares is the part of the reward that each helper has earned, and how many rewards they share. Some of it is the same for
// all, for those who support, and the rest goes by damage. A pilot who does little adds little to what is shared, so that
// bringing a second account along gains next to nothing.
func (h *stronghold) shares() (shares map[string]float64, rewards float64) {
	d, ids, total := &catalog.Encounters.Stronghold, h.helperIDs(), 0.0
	for _, id := range ids {
		total += h.damage[id]
		rewards += math.Min(1, h.work(id)/d.FullDamage)
	}
	fixed := d.FixedShare
	if total == 0 {
		fixed, total = 1, 1 // only repairs
	}
	shares = map[string]float64{}
	for _, id := range ids {
		shares[id] = fixed/float64(len(ids)) + (1-fixed)*h.damage[id]/total
	}
	return shares, math.Max(1, rewards)
}

// divide splits whole units by shares that add up to 1. What is left over goes to those who miss the most, the earlier first.
func divide(units int, shares []float64) []int {
	out, left, order := make([]int, len(shares)), units, make([]int, len(shares))
	miss := make([]float64, len(shares))
	for i, s := range shares {
		want := float64(units) * s
		out[i], order[i] = int(want+1e-9), i
		miss[i] = want - float64(out[i])
		left -= out[i]
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(miss[b], miss[a]) })
	for i := range left {
		out[order[i%len(order)]]++
	}
	return out
}

func (w *World) findStrongholdLocked(ps *PlayerSession, h *stronghold) {
	if ps.HiveClues[h.ID] < catalog.Encounters.Stronghold.Clues {
		w.clueLocked(ps, h, catalog.Encounters.Stronghold.Clues)
	}
}

// clueLocked brings a pilot closer to finding a stronghold.
func (w *World) clueLocked(ps *PlayerSession, h *stronghold, n int) {
	d, had := &catalog.Encounters.Stronghold, ps.HiveClues[h.ID]
	if had >= d.Clues {
		return
	}
	if ps.HiveClues == nil {
		ps.HiveClues = map[string]int{}
	}
	now := min(had+n, d.Clues)
	ps.HiveClues[h.ID], ps.Dirty = now, true
	if now == d.Clues {
		ps.Charted[h.SystemID] = true
		w.pushEvent(ps, "warn", fmt.Sprintf("You found a Hive stronghold: %s in %s. It is on your map.", h.Name, w.stars[h.SystemID].Name))
		return
	}
	w.pushEvent(ps, "info", fmt.Sprintf("The raiders came from the Hive stronghold %s. Clue %d of %d: a circle on your map shows about where it is.", h.Name, now, d.Clues))
}

// clueFromRaidLocked tells the owner of a raided place about the nearest stronghold. Destroying every wave tells them more.
func (w *World) clueFromRaidLocked(ps *PlayerSession, r *raid) {
	var nearest *stronghold
	from := w.stars[r.SystemID]
	for _, h := range w.strongholds {
		if h.State != catalog.StrongholdReturning && (nearest == nil || starDist(from, w.stars[h.SystemID]) < starDist(from, w.stars[nearest.SystemID])) {
			nearest = h
		}
	}
	if nearest == nil {
		return
	}
	n := 1
	if r.beaten() {
		n = 2
	}
	w.clueLocked(ps, nearest, n)
}

// scanForStrongholdsLocked is part of a deep-space ping.
func (w *World) scanForStrongholdsLocked(ps *PlayerSession, cur catalog.StarSystemDef, rangeLY float64) {
	for _, h := range w.strongholds {
		if h.State != catalog.StrongholdReturning && starDist(cur, w.stars[h.SystemID]) <= rangeLY {
			w.findStrongholdLocked(ps, h)
		}
	}
}

// attackStrongholdLocked starts the countdown to a fight, and calls everyone to it.
func (w *World) attackStrongholdLocked(ps *PlayerSession) *CmdError {
	d, h := &catalog.Encounters.Stronghold, w.strongholdInLocked(ps.CurrentSystemID)
	if h == nil || !combatTarget(ps, h.SystemID) || math.Hypot(ps.Player.X-h.X, ps.Player.Y-h.Y) > d.WakeRange {
		return &CmdError{Code: "OUT_OF_RANGE", Message: "Fly close to a Hive stronghold to attack it."}
	}
	if h.awake() {
		return &CmdError{Code: "INVALID_STATE", Message: "The stronghold is already under attack."}
	}
	if h.SecLeft > 0 {
		return &CmdError{Code: "INVALID_STATE", Message: fmt.Sprintf("The stronghold is still rebuilding. Wait %.0f seconds.", math.Ceil(h.SecLeft))}
	}
	w.findStrongholdLocked(ps, h)
	h.State, h.SecLeft = catalog.StrongholdWaking, d.GatherSec
	if w.onlineLocked() < 2 {
		h.SecLeft = d.AloneSec
	}
	w.announceStrongholdLocked(h, ps.Callsign+" attacks")
	return nil
}

// announceStrongholdLocked tells every pilot online who has not heard of an attack yet.
func (w *World) announceStrongholdLocked(h *stronghold, what string) {
	star := w.stars[h.SystemID]
	for _, ps := range w.players {
		if ps.Online && !h.heard[ps.ID] {
			h.heard[ps.ID], ps.Charted[star.ID], ps.Dirty = true, true, true
			w.pushEvent(ps, "warn", fmt.Sprintf("%s the Hive stronghold %s in %s! The fight begins in %s.", what, h.Name, star.Name, clock(h.SecLeft)))
		}
	}
}

// stepStrongholdsElsewhereLocked runs once a second for what does not need pilots nearby.
func (w *World) stepStrongholdsElsewhereLocked(dt float64) {
	d := &catalog.Encounters.Stronghold
	for i, h := range w.strongholds {
		switch h.State {
		case catalog.StrongholdReturning:
			if w.now().UnixMilli() >= h.returnAt {
				w.strongholds[i] = w.placeStrongholdLocked(h.Level, h.number, h.SystemID)
				w.saveStrongholdsLocked(context.Background())
			}
			continue
		case catalog.StrongholdQuiet:
			h.SecLeft = math.Max(0, h.SecLeft-dt)
		case catalog.StrongholdWaking:
			w.announceStrongholdLocked(h, "A pilot attacks")
			if h.SecLeft -= dt; h.SecLeft <= 0 {
				w.openStrongholdLocked(h)
			}
		case catalog.StrongholdFight:
			if len(w.pilotsAtLocked(h.SystemID)) > 0 {
				h.empty = 0
			} else if h.empty += dt; h.empty >= d.EmptySec {
				w.removeCrewLocked(h)
				for _, ps := range w.players {
					if ps.Online && h.damage[ps.ID] > 0 {
						w.pushEvent(ps, "danger", "Nobody is left at the Hive stronghold "+h.Name+". It rebuilds itself.")
					}
				}
				h.rest(d.RestSec)
			}
		}
		for _, ps := range w.players {
			if ps.Online && ps.CurrentSystemID == h.SystemID && ps.Player.JumpTransit == nil {
				w.findStrongholdLocked(ps, h)
			}
		}
	}
}

func (w *World) removeCrewLocked(h *stronghold) {
	st := &w.ensureSystem(h.SystemID).State
	st.Drones = slices.DeleteFunc(st.Drones, func(dr catalog.DroneEntity) bool { return dr.CallID == h.ID })
}

// openStrongholdLocked puts its parts in space, where they can be shot at.
func (w *World) openStrongholdLocked(h *stronghold) {
	d, level, inst := &catalog.Encounters.Stronghold, h.level(), w.ensureSystem(h.SystemID)
	h.State, h.SecLeft, h.Phase, h.launchIn = catalog.StrongholdFight, 0, 1, 4
	rng := prng.NewSeededRng(prng.HashCoords(inst.State.Star.Seed, h.number, 1, strongholdSalt))
	group := slices.Concat(slices.Repeat([]string{catalog.DronePylon}, len(level.PylonAt)), slices.Repeat([]string{catalog.DroneHangar}, len(level.HangarAt)), []string{catalog.DroneHeart})
	at := append(slices.Concat(level.PylonAt, level.HangarAt), [2]float64{})
	for i, dr := range w.addVisitorsLocked(inst, rng, group, h.X, h.Y, h.X, h.Y, h.ID) {
		dr.X, dr.Y, dr.Launched, dr.Covered = h.X+at[i][0]*d.Size, h.Y+at[i][1]*d.Size, true, dr.Variant != catalog.DronePylon
		dr.Name = catalog.DroneTypes[dr.Variant].Name
		dr.Hull, dr.MaxHull, dr.Shield, dr.MaxShield = dr.Hull*level.Strength, dr.MaxHull*level.Strength, dr.Shield*level.Strength, dr.MaxShield*level.Strength
		if level.Seal > 0 && dr.Variant == catalog.DronePylon {
			dr.Shield, dr.MaxShield, dr.Sealed = level.Seal, level.Seal, true
		}
		if beam := catalog.DroneTypes[dr.Variant].Beam; beam != nil { // one after another
			dr.BeamCooldown = 4 + beam.CooldownSec*float64(i%len(level.PylonAt))/float64(len(level.PylonAt))
		}
	}
	pilots, said := w.pilotsAtLocked(h.SystemID), "Destroy its pylons: they cover everything else."
	if level.Seal > 0 {
		said = "Only the guns of a capital ship break the shields of its pylons. Then everyone can destroy them."
		if !slices.ContainsFunc(pilots, flyingCapital) {
			said = "No capital ship is here, and only its guns break the shields of the pylons. Bring a Monolith, Haven or Leviathan."
		} else if !w.solo && len(pilots) == 1 && strengthOf(pilots[0]) < d.AloneBelow {
			said += " You also need another pilot here: the heart heals while only one fights."
		}
	}
	w.tellLocked(pilots, "danger", "The stronghold wakes! "+said)
}

// stepStrongholdLocked runs the fight in a system with pilots.
func (w *World) stepStrongholdLocked(inst *SystemInstance, dt float64) {
	h := w.strongholdInLocked(inst.State.Star.ID)
	if h == nil || h.State != catalog.StrongholdFight {
		return
	}
	pilots := w.pilotsAtLocked(h.SystemID)
	if len(pilots) == 0 {
		return
	}
	d, level := &catalog.Encounters.Stronghold, h.level()
	hull, full, launched := 0.0, 0.0, 0
	left := map[string]int{}
	var heart *catalog.DroneEntity
	for i := range inst.State.Drones {
		dr := &inst.State.Drones[i]
		if dr.CallID != h.ID {
			continue
		}
		if !catalog.DroneTypes[dr.Variant].Fixed {
			launched++
			continue
		}
		left[dr.Variant]++
		hull += dr.Hull
		if dr.Variant == catalog.DroneHeart {
			heart = dr
		}
	}
	if heart == nil {
		w.beatStrongholdLocked(h)
		return
	}
	// Its heart is stronger for every pilot who takes a real part, and more so for a big ship.
	strength := 0.0
	for _, id := range h.helperIDs() {
		strength += strengthOf(w.players[id])
	}
	if s := math.Min(strength, d.MaxPilots); s > h.pilots {
		more := catalog.DroneTypes[catalog.DroneHeart].Hull * level.Strength * d.Growth * (s - h.pilots)
		h.pilots = s
		heart.Hull += more
		heart.MaxHull += more
		hull += more
	}
	if h.Alone = w.aloneLocked(h, pilots); h.Alone {
		more := math.Min(heart.MaxHull-heart.Hull, heart.MaxHull*level.Mend*dt)
		heart.Hull += more
		hull += more
	}
	full = heart.MaxHull + level.Strength*(float64(len(level.PylonAt))*catalog.DroneTypes[catalog.DronePylon].Hull+float64(len(level.HangarAt))*catalog.DroneTypes[catalog.DroneHangar].Hull)
	h.Hull = hull / full
	for left[hivePhases[h.Phase-1]] == 0 {
		h.Phase++
		h.launchIn = math.Min(h.launchIn, 5)
		open := hivePhases[h.Phase-1]
		for i := range inst.State.Drones {
			if dr := &inst.State.Drones[i]; dr.CallID == h.ID && dr.Variant == open {
				dr.Covered = false
			}
		}
		if h.Phase == 2 {
			w.tellLocked(pilots, "danger", "The pylons are down! Destroy the hangars, which launch the drones.")
		} else {
			w.tellLocked(pilots, "danger", "The hangars are gone, and the heart lies open!")
			if h.Alone {
				w.tellLocked(pilots, "danger", "The heart heals faster than one ship can hurt it. You need another pilot here.")
			}
		}
	}
	h.Left = left[hivePhases[h.Phase-1]]

	phase := level.Phases[h.Phase-1]
	if h.launchIn -= dt; h.launchIn > 0 {
		return
	}
	group := slices.Clone(phase.Launch[h.launches%len(phase.Launch)])
	here := math.Min(strengthOfAll(pilots), d.MaxPilots)
	for i := range int(2 * math.Max(0, here-level.Pilots)) {
		group = append(group, level.Extra[i%len(level.Extra)])
	}
	// Fewer come, and fewer stay around it, for fewer pilots than it is built for. The worst of each group are last, and
	// stay away first. Here a big ship counts as one: many small drones are what it is worst at.
	few := clamp(float64(len(pilots))/level.Pilots, d.FewShare, 1)
	group = group[:int(math.Ceil(float64(len(group))*few))]
	room := int(math.Ceil(float64(d.MaxLaunched)*few)) - launched
	if room <= 0 {
		return
	}
	group = group[:min(room, len(group))]
	h.launches++
	h.launchIn = phase.EverySec
	// From a hangar while there is one, in turn, and then from the heart.
	x, y, n := h.X, h.Y, 0
	for i := range inst.State.Drones {
		if dr := &inst.State.Drones[i]; dr.CallID == h.ID && dr.Variant == catalog.DroneHangar {
			if n == 0 || h.launches%2 == 0 {
				x, y = dr.X, dr.Y
			}
			n++
		}
	}
	rng := prng.NewSeededRng(prng.HashCoords(inst.State.Star.Seed, h.number, int32(100+h.launches), strongholdSalt))
	for _, dr := range w.addVisitorsLocked(inst, rng, group, x, y, h.X, h.Y, h.ID) {
		dr.Launched, dr.AlertLeft, dr.AlertedBy = true, catalog.Rules.Combat.AlertSec, pilots[h.launches%len(pilots)].ID
	}
}

// beatStrongholdLocked shares the reward among everyone who helped, mostly by damage, keeps raids away from them for a while,
// and sends the stronghold to its next place.
func (w *World) beatStrongholdLocked(h *stronghold) {
	d, level, ctx := &catalog.Encounters.Stronghold, h.level(), context.Background()
	w.removeCrewLocked(h)
	goods := map[catalog.ResourceID]int{catalog.ResourceHiveCore: level.Cores, catalog.ResourceRelic: level.Relics}
	for id, units := range level.Goods {
		goods[id] = units
	}
	var by []*PlayerSession
	// Whoever no longer exists takes no share with them.
	gone := func(id string, _ float64) bool { return w.players[id] == nil }
	maps.DeleteFunc(h.damage, gone)
	maps.DeleteFunc(h.mended, gone)
	for _, id := range h.helperIDs() {
		by = append(by, w.players[id])
	}
	slices.SortFunc(by, func(a, b *PlayerSession) int {
		return cmp.Or(cmp.Compare(h.damage[b.ID], h.damage[a.ID]), cmp.Compare(a.Callsign, b.Callsign))
	})
	byID, rewards := h.shares()
	shares := make([]float64, len(by))
	for i, ps := range by {
		shares[i] = byID[ps.ID]
	}
	split := map[catalog.ResourceID][]int{}
	if len(by) > 0 {
		for id, units := range goods {
			split[id] = divide(int(math.Round(float64(units)*rewards)), shares)
		}
	}
	h.State = catalog.StrongholdReturning
	h.returnAt = w.now().Add(time.Duration(d.ReturnHours * float64(time.Hour))).UnixMilli()
	names := make([]string, 0, 3)
	for i, ps := range by {
		if i < cap(names) {
			names = append(names, ps.Callsign)
		}
		if r := ps.Raids.Now; r != nil && !r.Arrived {
			w.dropRaidLocked(ps)
			w.pushEvent(ps, "info", "The raid on its way to "+r.Name+" turns back.")
		}
		ps.Raids.Peace = math.Max(ps.Raids.Peace, d.PeaceHours*3600)
		ps.did("nests")
		mine := map[catalog.ResourceID]int{}
		for id, units := range split {
			mine[id] = units[i]
		}
		cores, relics, part := mine[catalog.ResourceHiveCore], mine[catalog.ResourceRelic], ""
		if len(by) > 1 {
			part = fmt.Sprintf("Your part is %.0f%% of the reward. ", shares[i]*100)
		}
		w.rewardLocked(ps, int64(math.Round(float64(level.Credits)*rewards*shares[i])), mine, fmt.Sprintf("%s is destroyed! %sYou earn %d Hive core%s and %d relic%s, and no drones raid you for %.0f days",
			h.Name, part, cores, plural(cores), relics, plural(relics), d.PeaceHours/24))
		for _, other := range w.strongholds { // each leads to the next
			if other.Level == h.Level+1 && other.State != catalog.StrongholdReturning {
				w.findStrongholdLocked(ps, other)
			}
		}
	}
	who := strings.Join(names, ", ")
	if more := len(by) - len(names); more > 0 {
		who += fmt.Sprintf(" and %d more", more)
	}
	for _, ps := range w.players {
		delete(ps.HiveClues, h.ID)
		if ps.Online && who != "" {
			w.pushEvent(ps, "info", fmt.Sprintf("The Hive stronghold %s has fallen to %s.", h.Name, who))
		}
	}
	h.number++
	if next := w.strongholdSiteLocked(h.Level, h.number); next != "" {
		h.SystemID = next
	}
	w.saveStrongholdsLocked(ctx)
}

// strongholdForTestLocked puts the next stronghold on the pilot's map, the nearest one first.
func (w *World) strongholdForTestLocked(ps *PlayerSession) string {
	var at *stronghold
	for i, h := range w.strongholds {
		if h.State == catalog.StrongholdReturning {
			h = w.placeStrongholdLocked(h.Level, h.number, h.SystemID)
			w.strongholds[i] = h
			w.saveStrongholdsLocked(context.Background())
		}
		if at == nil && ps.HiveClues[h.ID] < catalog.Encounters.Stronghold.Clues {
			at = h
		}
	}
	if at == nil {
		return "All strongholds are on your map already."
	}
	w.findStrongholdLocked(ps, at)
	return fmt.Sprintf("The %s stronghold is in %s, and on your map.", strings.ToLower(at.level().Label), w.stars[at.SystemID].Name)
}
