package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

// Drone raids on what pilots hold outside the Core. A raid only ever takes ore and slows work for a
// while. Enough defence points, or pilots who fight it off, keep a holding safe.

const raidSalt int32 = 20717

// raidState is saved with its pilot.
type raidState struct {
	Clock   float64              `json:"clock,omitempty"`   // seconds until the next warning, at full speed
	Number  int                  `json:"number,omitempty"`  // raids so far. The first takes nothing.
	Away    int                  `json:"away,omitempty"`    // raids in this absence
	Last    string               `json:"last,omitempty"`    // holding ID of the last target
	Peace   float64              `json:"peace,omitempty"`   // seconds without raids, from helping to beat a stronghold
	PaidDay int64                `json:"paidDay,omitempty"` // the day after the one they were last paid on
	Now     *raid                `json:"now,omitempty"`
	Reports []catalog.RaidReport `json:"reports,omitempty"` // newest first
}

type raid struct {
	ID         string             `json:"id"`
	HoldingID  string             `json:"holdingId"`
	Name       string             `json:"name"`
	PlaceID    string             `json:"placeId"`
	SystemID   string             `json:"systemId"`
	Number     int                `json:"number"`
	Hazard     int                `json:"hazard"`
	Free       bool               `json:"free,omitempty"`
	Arrived    bool               `json:"arrived,omitempty"`
	SecLeft    float64            `json:"secLeft"`           // of the warning, then of the fight
	Empty      float64            `json:"empty,omitempty"`   // seconds without a pilot since it arrived
	Wave       int                `json:"-"`                 // the last that came
	Cleared    int                `json:"cleared,omitempty"` // waves destroyed
	NextWaveIn float64            `json:"-"`
	Damage     map[string]float64 `json:"damage,omitempty"` // by pilot
	Heard      map[string]bool    `json:"heard,omitempty"`  // pilots called to help
}

// rest keeps raids away from a pilot who has just come back. A connection that was only lost for a
// moment doesn't count, or raids could be put off for ever.
func (s *raidState) rest(awaySec float64) {
	if least := catalog.Encounters.Raid.LoginMin * 60; s.Clock > 0 && awaySec >= least {
		s.Clock = math.Max(s.Clock, least)
	}
}

func (r *raid) level() catalog.RaidLevel { return catalog.Encounters.Raid.Levels[r.Hazard-1] }

// raidNeed is the defence points that keep what a pilot owns safe from a raid of a hazard level.
func raidNeed(owner *PlayerSession, hazard int, left float64) int {
	return int(math.Ceil(float64(catalog.Encounters.Raid.Levels[hazard-1].Strength)*left*owner.effect("raidStrength") - 1e-9))
}

// strength is what is left of a raid. Each wave destroyed takes its share.
func (r *raid) strength(owner *PlayerSession) int {
	waves := len(r.level().Waves)
	return raidNeed(owner, r.Hazard, float64(max(0, waves-r.Cleared))/float64(waves))
}

func (r *raid) beaten() bool { return r.Cleared >= len(r.level().Waves) }

// loss is what a raid does to a holding defended by some points, or nil if they drive it off.
func (r *raid) loss(owner *PlayerSession, points int) *catalog.RaidLoss {
	rules, need := &catalog.Encounters.Raid, r.strength(owner)
	switch {
	case points >= need || r.beaten():
		return nil
	case points*2 >= need:
		return &rules.Light
	}
	return &rules.Heavy
}

// holding is an outpost, colony or station of a pilot.
type holding struct {
	id, name, placeID, sysID string
	levels                   int
	storage                  map[catalog.ResourceID]int
	damage                   *catalog.RaidDamage
	op                       *catalog.OutpostState
	st                       *catalog.SharedModularStructure
}

func outpostHolding(op *catalog.OutpostState) holding {
	h := holding{id: op.ID, name: op.PlanetName, placeID: op.PlanetID, sysID: op.SystemID, storage: op.Storage, damage: &op.Raided, op: op,
		levels: op.ExtractorLevel + op.RefineryLevel + op.DefenseLevel}
	if op.Tier == catalog.OutpostTierColony {
		h.levels = op.Works.Levels
	}
	return h
}

func stationHolding(st *catalog.SharedModularStructure) holding {
	return holding{id: st.ID, name: st.Name, placeID: st.ID, sysID: st.SystemID, storage: st.Storage, damage: &st.Raided, st: st, levels: len(st.Grid)}
}

// raidableLocked are a pilot's holdings outside the Core.
func (w *World) raidableLocked(ps *PlayerSession) (out []holding) {
	for i := range ps.Outposts {
		if op := &ps.Outposts[i]; w.stars[op.SystemID].Security != catalog.SecurityCore {
			out = append(out, outpostHolding(op))
		}
	}
	for i := range w.sharedStructures {
		if st := &w.sharedStructures[i]; st.OwnerID == ps.ID && w.stars[st.SystemID].Security != catalog.SecurityCore {
			out = append(out, stationHolding(st))
		}
	}
	return out
}

func (w *World) canBeRaidedLocked(ps *PlayerSession) bool {
	return slices.ContainsFunc(ps.Outposts, func(op catalog.OutpostState) bool { return w.stars[op.SystemID].Security != catalog.SecurityCore }) ||
		slices.ContainsFunc(w.sharedStructures, func(st catalog.SharedModularStructure) bool {
			return st.OwnerID == ps.ID && w.stars[st.SystemID].Security != catalog.SecurityCore
		})
}

func (w *World) holdingLocked(ps *PlayerSession, id string) *holding {
	if op := ps.outpost(id); op != nil {
		h := outpostHolding(op)
		return &h
	}
	for i := range w.sharedStructures {
		if st := &w.sharedStructures[i]; st.ID == id && st.OwnerID == ps.ID {
			h := stationHolding(st)
			return &h
		}
	}
	return nil
}

// defencePointsLocked adds up what defends a pilot's holdings, by system. In one system they defend each other.
func (w *World) defencePointsLocked(ps *PlayerSession) map[string]int {
	p, out := catalog.Encounters.Raid.Points, map[string]int{}
	each := p.Defence + ps.bonus("defencePoints")
	for i := range ps.Outposts {
		op := &ps.Outposts[i]
		out[op.SystemID] += each*op.DefenseLevel + p.Wards[op.Ward]
	}
	for i := range w.sharedStructures {
		st := &w.sharedStructures[i]
		if st.OwnerID != ps.ID {
			continue
		}
		for _, tile := range st.Grid {
			switch tile {
			case catalog.TileTurret:
				out[st.SystemID] += p.Turret
			case catalog.TileShield:
				out[st.SystemID] += p.Shield
			}
		}
	}
	for i := range ps.FleetShips {
		if s := &ps.FleetShips[i]; onPost(s) {
			out[s.TargetSystemID] += p.Escort
		}
	}
	for sysID := range projectCover(ps) {
		out[sysID] += p.Spire
	}
	return out
}

// raidHazard is how strong raids on a holding are. Drones that hold a region come in greater numbers for colonies.
func (w *World) raidHazard(h *holding) int {
	star, more := w.stars[h.sysID], 0
	if h.op != nil && h.op.Tier == catalog.OutpostTierColony {
		more = catalog.Colonies.Regions[star.Trait].RaidLevels
	}
	return min(max(star.HazardLevel, 1)+more, len(catalog.Encounters.Raid.Levels))
}

// oreTaken is what a raid that takes a share of the ore finds in a store.
func oreTaken(storage map[catalog.ResourceID]int, share float64) (lost map[catalog.ResourceID]int, units int) {
	for _, rid := range catalog.ResourceOrder {
		if n := int(math.Floor(float64(storage[rid]) * share)); n > 0 && catalog.Resources[rid].Group == "ore" {
			if lost == nil {
				lost = map[catalog.ResourceID]int{}
			}
			lost[rid] = n
			units += n
		}
	}
	return lost, units
}

// stepRaidClockLocked runs a pilot's raids for a while, however long, except for the fight itself.
func (w *World) stepRaidClockLocked(ps *PlayerSession, dt float64) {
	rules, s := &catalog.Encounters.Raid, &ps.Raids
	if s.Peace > 0 {
		calm := min(dt, s.Peace)
		if s.Peace, dt = s.Peace-calm, dt-calm; s.Peace <= 0 {
			w.pushEvent(ps, "warn", "Your time without drone raids is over.")
		}
	}
	for dt > 0 {
		r := s.Now
		if r == nil {
			rate := 1.0
			if !ps.Online {
				if rate = rules.AwayRate; s.Away >= rules.MostAway {
					return
				}
			}
			if !w.canBeRaidedLocked(ps) {
				return
			}
			if s.Clock <= 0 {
				s.Clock = rules.EveryHours * 3600
			}
			if s.Clock -= dt * rate; s.Clock > 0 {
				return
			}
			dt, s.Clock = -s.Clock/rate, 0
			if target := w.raidTargetLocked(ps); target != nil {
				w.startRaidLocked(ps, target, rules.WarnMin*60*ps.effect("raidWarning"))
				s.Clock = rules.EveryHours * 3600
			} else {
				s.Clock = rules.RetrySec
			}
			continue
		}
		if w.holdingLocked(ps, r.HoldingID) == nil {
			w.dropRaidLocked(ps)
			if r.Free {
				s.Number = 0 // it never happened, so the next one is free
			}
			w.pushEvent(ps, "info", "The drones on their way to "+r.Name+" turned around.")
			continue
		}
		if !r.Arrived {
			if r.SecLeft -= dt; r.SecLeft > 0 {
				return
			}
			dt = -r.SecLeft
			r.Arrived, r.SecLeft, ps.Dirty = true, rules.FightSec, true
			if ps.Online {
				w.pushEvent(ps, "danger", "Drones are raiding "+r.Name+" in "+w.stars[r.SystemID].Name+"!")
			}
			continue
		}
		left := r.SecLeft
		if len(w.pilotsAtLocked(r.SystemID)) > 0 {
			r.Empty = 0
		} else {
			left = min(left, rules.EmptySec-r.Empty)
			r.Empty += dt
		}
		if r.SecLeft -= dt; left > dt {
			return
		}
		dt -= max(0, left)
		w.endRaidLocked(ps)
	}
}

// raidTargetLocked picks a holding where nothing else is going on. Big ones, and those with much ore, are
// picked more often, and none twice in a row unless there is no other.
func (w *World) raidTargetLocked(ps *PlayerSession) *holding {
	all := w.raidableLocked(ps)
	busy := map[string]bool{}
	for sysID := range w.raids {
		busy[sysID] = true
	}
	for _, c := range w.calls {
		busy[c.SystemID] = true
	}
	for _, n := range w.nests {
		busy[n.SystemID] = busy[n.SystemID] || n.awake()
	}
	for _, h := range w.strongholds {
		busy[h.SystemID] = busy[h.SystemID] || h.awake()
	}
	if w.sky.Now != nil {
		busy[w.sky.Now.sys()] = true
	}
	if len(all) > 1 {
		all = slices.DeleteFunc(all, func(h holding) bool { return h.id == ps.Raids.Last })
	}
	all = slices.DeleteFunc(all, func(h holding) bool { return busy[h.sysID] })
	if len(all) == 0 {
		return nil
	}
	weights, total := make([]float64, len(all)), 0.0
	for i, h := range all {
		ore := 0.0
		for rid, n := range h.storage {
			if catalog.Resources[rid].Group == "ore" {
				ore += float64(n) * catalog.Resources[rid].VolumePerUnit
			}
		}
		weights[i] = 1 + float64(h.levels) + ore/100*catalog.Encounters.Raid.PerHundredM3
		total += weights[i]
	}
	roll := prng.NewSeededRng(prng.HashCoords(w.worldSeed^prng.HashString(ps.ID), int32(ps.Raids.Number), 0, raidSalt)).Range(0, total)
	for i := range all {
		if roll -= weights[i]; roll < 0 {
			return &all[i]
		}
	}
	return &all[len(all)-1]
}

func (w *World) startRaidLocked(ps *PlayerSession, h *holding, warnSec float64) {
	rules, s, star := &catalog.Encounters.Raid, &ps.Raids, w.stars[h.sysID]
	r := &raid{ID: fmt.Sprintf("raid-%s-%d", h.id, s.Number), HoldingID: h.id, Name: h.name, PlaceID: h.placeID, SystemID: h.sysID,
		Number: s.Number, Hazard: w.raidHazard(h), SecLeft: warnSec, Damage: map[string]float64{}, Heard: map[string]bool{}}
	if s.Number == 0 {
		r.Free, r.Hazard = true, 1
	}
	s.Now, s.Last = r, h.id
	s.Number++
	w.raids[h.sysID] = ps
	ps.Dirty = true
	points := w.defencePointsLocked(ps)[h.sysID]
	in := fmt.Sprintf("%.0f minutes", math.Ceil(warnSec/60))
	if warnSec <= 60 {
		in = fmt.Sprintf("%.0f seconds", warnSec)
	}
	msg, severity := fmt.Sprintf("Drones will raid %s in %s in %s. ", h.name, star.Name, in), "danger"
	switch loss := r.loss(ps, points); {
	case r.Free:
		msg += "This first raid takes nothing, whatever happens."
	case loss == nil:
		msg, severity = msg+fmt.Sprintf("Your defences, %d of %d, are enough.", points, r.strength(ps)), "warn"
	default:
		msg += fmt.Sprintf("Your defences are %d of %d. Fight the drones off, or it loses %.0f%% of its ore.", points, r.strength(ps), loss.Ore*100)
	}
	w.pushEvent(ps, severity, msg)
	if r.Free || r.loss(ps, points) == nil {
		return
	}
	for _, o := range w.players {
		if o != ps && o.Online && starDist(w.stars[o.CurrentSystemID], star) <= rules.RangeLY {
			r.Heard[o.ID], o.Charted[star.ID], o.Dirty = true, true, true
			w.pushEvent(o, "warn", fmt.Sprintf("%s needs help: drones will raid %s in %s in %s.", ps.Callsign, h.name, star.Name, in))
		}
	}
}

// dropRaidLocked ends a raid with nothing done to anyone.
func (w *World) dropRaidLocked(ps *PlayerSession) {
	r := ps.Raids.Now
	if r == nil {
		return
	}
	if inst := w.systems[r.SystemID]; inst != nil {
		for i := range inst.State.Drones {
			if dr := &inst.State.Drones[i]; dr.CallID == r.ID {
				dr.CallID, dr.LeaveIn = "", catalog.Encounters.Ambush.LeaveSec
			}
		}
	}
	delete(w.raids, r.SystemID)
	ps.Raids.Now, ps.Dirty = nil, true
}

// endRaidLocked compares what is left of a raid with the defences, and takes what they don't protect.
func (w *World) endRaidLocked(ps *PlayerSession) {
	r, h, rules := ps.Raids.Now, w.holdingLocked(ps, ps.Raids.Now.HoldingID), &catalog.Encounters.Raid
	w.dropRaidLocked(ps)
	if !ps.Online {
		ps.Raids.Away++
	}
	if h == nil {
		return
	}
	points := w.defencePointsLocked(ps)[r.SystemID]
	rep := catalog.RaidReport{Name: h.name, SystemID: h.sysID, SystemName: w.stars[h.sysID].Name, HoldingID: h.id, Away: !ps.Online,
		Points: points, Need: r.strength(ps), Free: r.Free, Beaten: r.beaten()}
	loss := r.loss(ps, points)
	switch {
	case r.beaten():
		w.pushEvent(ps, "success", "The raid on "+h.name+" was beaten.")
	case loss == nil:
		w.pushEvent(ps, "success", fmt.Sprintf("The defences of %s drove off a raid. Nothing was lost.", h.name))
	case r.Free:
		w.pushEvent(ps, "warn", fmt.Sprintf("Drones raided %s, but took nothing this first time. The next raid will: build defences there.", h.name))
	default:
		lost, units := oreTaken(h.storage, loss.Ore)
		for rid, n := range lost {
			takeGoods(h.storage, rid, n)
			if h.st != nil { // what outposts store is on nobody's account yet
				w.recordLedger(context.Background(), "raid", moveEntries("player:"+ps.ID, "npc:hive", string(rid), int64(n)))
			}
		}
		h.damage.Slower, h.damage.RepairSec = max(h.damage.Slower, loss.Slower), rules.RepairHours*3600
		if h.st != nil {
			w.raidedStations[h.id] = true
			w.saveStationLocked(h.st)
		}
		rep.Lost, rep.Slower = lost, h.damage.Slower
		w.pushEvent(ps, "danger", fmt.Sprintf("Drones raided %s. It lost %d ore and works %d%% slower until repaired.", h.name, units, h.damage.Slower))
	}
	ps.Raids.Reports = append([]catalog.RaidReport{rep}, ps.Raids.Reports[:min(len(ps.Raids.Reports), rules.MaxReports-1)]...)
	if r.beaten() {
		for _, id := range slices.Sorted(maps.Keys(r.Damage)) {
			w.payRaiderLocked(w.players[id], r)
		}
	}
	w.clueFromRaidLocked(ps, r)
	w.savePlayerLocked(context.Background(), ps)
}

// payRaiderLocked rewards a pilot who helped to destroy a raid, once a day.
func (w *World) payRaiderLocked(ps *PlayerSession, r *raid) {
	if ps == nil || r.Damage[ps.ID] < catalog.Encounters.Raid.MinDamage {
		return
	}
	ps.did("raids")
	if w.raidPaidLocked(ps) {
		w.pushEvent(ps, "info", "You were already paid for a raid today. Wrecks are still yours to salvage.")
		return
	}
	ps.Raids.PaidDay = w.boardDay() + 1
	w.rewardLocked(ps, r.level().Credits, r.level().Goods, "You helped to save "+r.Name)
}

func (w *World) raidPaidLocked(ps *PlayerSession) bool { return ps.Raids.PaidDay == w.boardDay()+1 }

// stepRaidFightLocked brings in the waves while pilots are in the system.
func (w *World) stepRaidFightLocked(inst *SystemInstance, dt float64) {
	owner := w.raids[inst.State.Star.ID]
	if owner == nil || !owner.Raids.Now.Arrived {
		return
	}
	r, rules := owner.Raids.Now, &catalog.Encounters.Raid
	pilots := w.pilotsAtLocked(r.SystemID)
	x, y, ok := w.findEntityPosLocked(inst, r.PlaceID)
	if len(pilots) == 0 || !ok {
		return
	}
	alive := false
	for i := range inst.State.Drones {
		dr := &inst.State.Drones[i]
		if dr.CallID != r.ID {
			continue
		}
		alive = true
		dr.AnchorX, dr.AnchorY = x, y // planets move
		if !dr.Hunting && math.Hypot(dr.X-x, dr.Y-y) <= rules.AttackRange && math.Sin(w.simTime*5+float64(dr.Slot)*2) > 0.6 {
			inst.State.Beams = append(inst.State.Beams, catalog.BeamEffect{Kind: "laser", X1: dr.X, Y1: dr.Y, X2: x, Y2: y, Color: "#e05a4f"})
		}
	}
	if alive {
		return
	}
	waves := r.level().Waves
	if r.Wave > r.Cleared {
		r.Cleared, r.NextWaveIn, owner.Dirty = r.Wave, rules.WaveGapSec, true
		if r.beaten() {
			w.endRaidLocked(owner)
			return
		}
	}
	if r.NextWaveIn -= dt; r.NextWaveIn > 0 {
		return
	}
	r.Wave++
	rng := prng.NewSeededRng(prng.HashCoords(inst.State.Star.Seed, int32(r.Number), int32(r.Wave), raidSalt))
	choices := waves[r.Wave-1]
	group := slices.Clone(choices[rng.Int(0, len(choices)-1)])
	for range min(int(strengthOfAll(pilots)-1), rules.MaxExtra) {
		group = append(group, rules.ExtraDrone)
	}
	from := rng.Range(0, math.Pi*2)
	w.addVisitorsLocked(inst, rng, group, x+math.Cos(from)*rules.WaveDistance, y+math.Sin(from)*rules.WaveDistance, x, y, r.ID)
	for _, ps := range pilots {
		w.pushEvent(ps, "warn", fmt.Sprintf("Raid on %s: wave %d of %d.", r.Name, r.Wave, len(waves)))
	}
}

// stepRepairsLocked mends damage while holdings work.
func (w *World) stepRepairsLocked(ps *PlayerSession, dt float64) {
	mend := func(h holding) (done bool) {
		if h.damage.Slower == 0 {
			return false
		}
		if h.damage.RepairSec -= dt; h.damage.RepairSec > 0 {
			return false
		}
		*h.damage = catalog.RaidDamage{}
		w.pushEvent(ps, "success", h.name+" has repaired the damage from the raid.")
		ps.Dirty = true
		return true
	}
	for i := range ps.Outposts {
		mend(outpostHolding(&ps.Outposts[i]))
	}
	if len(w.raidedStations) == 0 {
		return
	}
	for i := range w.sharedStructures {
		st := &w.sharedStructures[i]
		if st.OwnerID != ps.ID || !w.raidedStations[st.ID] {
			continue
		}
		before := math.Ceil(st.Raided.RepairSec / 3600)
		if mend(stationHolding(st)) {
			delete(w.raidedStations, st.ID)
		}
		if math.Ceil(st.Raided.RepairSec/3600) != before {
			w.saveStationLocked(st)
		}
	}
}

// stationWorkLocked is the speed of a pilot's own workshop jobs at a station of theirs.
func (w *World) stationWorkLocked(ps *PlayerSession, id string) float64 {
	if w.raidedStations[id] {
		if h := w.holdingLocked(ps, id); h != nil {
			return h.damage.Work()
		}
	}
	return 1
}

// holdingWorthLocked is about what a holding cost its owner in credits.
func (w *World) holdingWorthLocked(h *holding) (worth float64) {
	if h.st != nil {
		for _, tile := range h.st.Grid {
			worth += float64(catalog.GridTiles[tile].CostCredits)
		}
		return worth
	}
	op := h.op
	worth = float64(catalog.OutpostDeployCost(w.stars[op.SystemID].Security))
	for track, level := range map[catalog.OutpostUpgradeTrack]int{
		catalog.UpgradeExtractor: op.ExtractorLevel, catalog.UpgradeRefinery: op.RefineryLevel, catalog.UpgradeDefense: op.DefenseLevel,
	} {
		for l := catalog.Rules.Outpost.Upgrades[track].StartLevel; op.Tier != catalog.OutpostTierColony && l < level; l++ {
			worth += float64(catalog.OutpostUpgradeCost(track, l, op.BuildPercent, 1))
		}
	}
	if op.Tier == catalog.OutpostTierColony {
		worth += float64(catalog.SettlementCost(op.BuildPercent, 1, 0, 0))
		for stage := 1; stage <= op.Stage; stage++ {
			worth += float64(catalog.StageCost(stage, op.BuildPercent, 1))
		}
		for _, b := range op.Buildings {
			worth += catalog.BuildingWorth(catalog.BuildingsByID[b.Kind], b.Level) * float64(op.BuildPercent) / 100
		}
		if op.Port != nil {
			worth += catalog.BuildingWorth(catalog.Ports.Building, op.Port.Level) * float64(op.BuildPercent) / 100
		}
		worth += float64(len(op.Roads)) * float64(catalog.RoadCost(op.BuildPercent, 1))
	}
	return worth
}

// sparePartsLocked is how many maintenance parts a pilot has for repairs, up to most. What their colonies
// live on is not among them.
func (w *World) sparePartsLocked(ps *PlayerSession, most int) int {
	part := catalog.Town.Care.Part
	have := ps.Player.Cargo[part]
	for sysID := range ps.Warehouses {
		if have >= most {
			break
		}
		have += w.spareSuppliesLocked(ps, sysID, part)
	}
	return min(have, most)
}

// repairCostLocked is what repairs a holding at once. The credits include parts that have to be bought.
func (w *World) repairCostLocked(ps *PlayerSession, h *holding) (credits int64, parts, bought int) {
	rules := &catalog.Encounters.Raid
	if h.damage.Slower == 0 {
		return 0, 0, 0
	}
	if parts = rules.Light.Parts; h.damage.Slower >= rules.Heavy.Slower {
		parts = rules.Heavy.Parts
	}
	bought = parts - w.sparePartsLocked(ps, parts)
	each := float64(catalog.Resources[catalog.Town.Care.Part].BasePrice) * catalog.Town.Delivery.BuysAt
	credits = min(rules.RepairMost, int64(math.Round(w.holdingWorthLocked(h)*rules.RepairShare))) + int64(math.Ceil(float64(bought)*each))
	return credits, parts, bought
}

// repairHoldingLocked works from anywhere.
func (w *World) repairHoldingLocked(ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		HoldingID string `json:"holdingId"`
	}
	_ = json.Unmarshal(raw, &c)
	h := w.holdingLocked(ps, c.HoldingID)
	if h == nil || h.damage.Slower == 0 {
		return &CmdError{Code: "INVALID_INPUT", Message: "There is no raid damage to repair there."}
	}
	credits, parts, bought := w.repairCostLocked(ps, h)
	if ps.Player.Credits < credits {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("Need %s cr to repair %s. It also repairs itself in time.", commas(credits), h.name)}
	}
	ps.Player.Credits -= credits
	part, own := catalog.Town.Care.Part, parts-bought
	entries := append(moveEntries("player:"+ps.ID, "npc:treasury", "credits", credits), moveEntries("player:"+ps.ID, "npc:treasury", string(part), int64(own))...)
	if n := min(own, ps.Player.Cargo[part]); n > 0 {
		removeCargo(ps, part, n)
		own -= n
	}
	for _, sysID := range slices.Sorted(maps.Keys(ps.Warehouses)) {
		if n := min(own, w.spareSuppliesLocked(ps, sysID, part)); n > 0 {
			ps.takeFromWarehouse(sysID, part, n)
			own -= n
		}
	}
	w.recordLedger(context.Background(), "raid_repair", entries)
	*h.damage = catalog.RaidDamage{}
	if h.st != nil {
		delete(w.raidedStations, h.id)
		w.saveStationLocked(h.st)
	} else {
		w.sendGroundLocked(h.placeID)
	}
	w.pushEvent(ps, "success", fmt.Sprintf("%s is repaired, for %s cr and %d Maintenance Parts.", h.name, commas(credits), parts-bought))
	return nil
}

// loadRaidsLocked picks up a raid where the world was closed. Its drones were not saved, so the last wave comes again.
func (w *World) loadRaidsLocked(ps *PlayerSession, saved raidState) {
	ps.Raids = saved
	if r := saved.Now; r != nil {
		if _, ok := w.stars[r.SystemID]; !ok || r.Hazard < 1 || r.Hazard > len(catalog.Encounters.Raid.Levels) || w.raids[r.SystemID] != nil {
			if r.Free {
				ps.Raids.Number = 0
			}
			ps.Raids.Now = nil
			return
		}
		r.Cleared = min(r.Cleared, len(r.level().Waves)-1) // there may be fewer waves than there were
		r.Wave = r.Cleared
		if r.Damage == nil {
			r.Damage = map[string]float64{}
		}
		if r.Heard == nil {
			r.Heard = map[string]bool{}
		}
		w.raids[r.SystemID] = ps
	}
}

// about rounds a time so that it is not sent again all the time.
func about(sec, step float64) float64 { return math.Ceil(sec/step) * step }

func (w *World) raidsViewLocked(ps *PlayerSession) catalog.RaidsView {
	rules, points := &catalog.Encounters.Raid, w.defencePointsLocked(ps)
	v := catalog.RaidsView{Raids: []catalog.Raid{}, Holdings: map[string]catalog.HoldingDefence{}, Reports: append([]catalog.RaidReport{}, ps.Raids.Reports...)}
	all := w.raidableLocked(ps)
	for i := range all {
		h := &all[i]
		d := catalog.HoldingDefence{Points: points[h.sysID], Need: raidNeed(ps, w.raidHazard(h), 1)}
		d.Credits, d.Parts, d.BoughtParts = w.repairCostLocked(ps, h)
		v.Holdings[h.id] = d
	}
	if len(all) > 0 && ps.Raids.Now == nil {
		clock := ps.Raids.Clock
		if clock <= 0 {
			clock = rules.EveryHours * 3600
		}
		v.NextMin = int(about(clock/60, 30))
		v.AwayMin = int(math.Round(float64(v.NextMin) / rules.AwayRate))
	}
	v.PeaceHours = int(math.Ceil(ps.Raids.Peace / 3600))
	for _, owner := range w.raids {
		r := owner.Raids.Now
		mine := owner == ps
		if !mine && (r.Free || !r.Heard[ps.ID] && starDist(w.stars[ps.CurrentSystemID], w.stars[r.SystemID]) > rules.RangeLY) {
			continue
		}
		h := w.holdingLocked(owner, r.HoldingID)
		if h == nil {
			continue
		}
		p := points
		if !mine {
			p = w.defencePointsLocked(owner)
		}
		loss := r.loss(owner, p[r.SystemID])
		if !mine && !r.Arrived && loss == nil {
			continue
		}
		one := catalog.Raid{ID: r.ID, HoldingID: r.HoldingID, Name: h.name, PlaceID: r.PlaceID, SystemID: r.SystemID, Owner: owner.Callsign, Mine: mine, Hazard: r.Hazard,
			Need: r.strength(owner), Points: p[r.SystemID], Free: r.Free, Arrived: r.Arrived, SecLeft: math.Ceil(r.SecLeft), Wave: r.Wave, Waves: len(r.level().Waves),
			Credits: r.level().Credits, Paid: w.raidPaidLocked(ps), DamageDone: math.Floor(r.Damage[ps.ID]), DamageNeed: rules.MinDamage}
		if !r.Arrived && r.SecLeft > 120 {
			one.SecLeft = about(r.SecLeft, 60)
		}
		if mine && loss != nil && !r.Free { // what others store is their business
			one.Slower = max(loss.Slower, h.damage.Slower)
			_, one.OreAtRisk = oreTaken(h.storage, loss.Ore)
		}
		v.Raids = append(v.Raids, one)
	}
	slices.SortFunc(v.Raids, func(a, b catalog.Raid) int { return strings.Compare(a.ID, b.ID) })
	return v
}

// raidForTestLocked starts a raid here or nearby, or brings on the one that is on its way.
func (w *World) raidForTestLocked(ps *PlayerSession) (string, *CmdError) {
	if r := ps.Raids.Now; r != nil {
		if r.Arrived {
			return "", &CmdError{Code: "FORBIDDEN", Message: "Drones are raiding " + r.Name + " in " + w.stars[r.SystemID].Name + " already."}
		}
		r.SecLeft = 0.01
		return "The drones arrive at " + r.Name + " now.", nil
	}
	here := w.stars[ps.CurrentSystemID]
	all := w.raidableLocked(ps)
	if len(all) == 0 && here.Security != catalog.SecurityCore {
		if w.foundForTestLocked(ps, ps.CurrentSystemID) == nil {
			return "", &CmdError{Code: "FORBIDDEN", Message: "No planet here has room for a colony."}
		}
		all = w.raidableLocked(ps)
	}
	ps.Raids.Peace = 0
	if len(all) == 0 {
		return "", &CmdError{Code: "FORBIDDEN", Message: "Drones never raid the Core. Jump to a system outside it and use this tool again: it founds a colony there."}
	}
	slices.SortStableFunc(all, func(a, b holding) int {
		if d := starDist(here, w.stars[a.sysID]) - starDist(here, w.stars[b.sysID]); d != 0 {
			return int(math.Copysign(1, d))
		}
		return len(b.storage) - len(a.storage)
	})
	h := &all[0]
	if w.raids[h.sysID] != nil {
		return "", &CmdError{Code: "FORBIDDEN", Message: "Another raid is under way in " + w.stars[h.sysID].Name + "."}
	}
	ps.Raids.Number = max(ps.Raids.Number, 1) // not the first one, which takes nothing
	// So that there is something to lose.
	if ore := h.oreFor(); ore != "" {
		if h.op != nil {
			if h.op.Storage == nil {
				h.op.Storage = map[catalog.ResourceID]int{}
			}
			h.storage = h.op.Storage
			free := int((h.op.StorageCapacity/2 - modular.ComputeStorageVolume(h.storage)) / catalog.Resources[ore].VolumePerUnit)
			if free > 0 {
				h.storage[ore] += free
			}
		}
	}
	w.startRaidLocked(ps, h, 60)
	return "Drones are on their way to " + h.name + " in " + w.stars[h.sysID].Name + ". Use this tool again to bring them at once.", nil
}

func (h *holding) oreFor() catalog.ResourceID {
	if h.op == nil {
		return ""
	}
	return h.op.PrimaryResource
}
