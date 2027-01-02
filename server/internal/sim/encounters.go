package sim

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/prng"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

// Ambushes, distress calls and the daily bounty board.

const (
	ambushSalt   int32 = 20411
	distressSalt int32 = 20507
	boardSalt    int32 = 20611
)

// distressCall is a convoy under attack, for every pilot who heard it.
type distressCall struct {
	catalog.DistressCall
	number int32
	heard  map[string]bool
	damage map[string]float64 // by pilot
}

func hazardOf(star catalog.StarSystemDef) int { return min(max(star.HazardLevel, 1), 3) }

// raiseAmbushRiskLocked is called while a pilot mines or salvages. The risk belongs to one
// system: it waits there while they sell a load, and starts again when they work elsewhere.
func (w *World) raiseAmbushRiskLocked(ps *PlayerSession, star catalog.StarSystemDef, dt float64) {
	p, a := &ps.Player, catalog.Encounters.Ambush
	fill := a.FillSec[star.Security]
	if fill <= 0 || p.AmbushIn > 0 || w.cometInLocked(star.ID) != nil { // the Hive has other plans there
		return
	}
	if p.AmbushSystemID != star.ID {
		p.AmbushSystemID, p.AmbushRisk = star.ID, 0
	}
	if w.inNebulaLocked(star.ID) {
		dt *= catalog.Landmarks.Nebula.AmbushMult
	}
	if p.AmbushRisk += dt / fill; p.AmbushRisk >= 1 {
		p.AmbushRisk, p.AmbushIn = 1, a.WarnSec
		w.pushEvent(ps, "danger", fmt.Sprintf("Drones are closing in on you! They arrive in %.0f seconds.", a.WarnSec))
	}
}

func (w *World) stepAmbushLocked(ps *PlayerSession, inst *SystemInstance, dt float64) {
	p, a := &ps.Player, catalog.Encounters.Ambush
	if p.AmbushIn <= 0 {
		return
	}
	if p.AmbushIn -= dt; p.AmbushIn > 0 {
		return
	}
	w.ambushLocked(ps, inst, a.SnareChance)
}

// ambushLocked brings the drones of an ambush, and perhaps one that keeps the pilot from jumping.
func (w *World) ambushLocked(ps *PlayerSession, inst *SystemInstance, snareChance float64) {
	p, a := &ps.Player, catalog.Encounters.Ambush
	p.AmbushIn, p.AmbushRisk = 0, 0
	star := inst.State.Star
	rng := prng.NewSeededRng(prng.HashCoords(star.Seed, int32(w.simTime), 0, ambushSalt))
	group := universe.PickGroup(rng, a.Groups, hazardOf(star))
	from := rng.Range(0, math.Pi*2)
	if snareChance < 1 {
		if h := w.comesForLocked(ps, rng); h != nil {
			w.comeForLocked(h, ps, from)
			return
		}
	}
	said := "Ambush! Drones attack."
	if rng.Chance(snareChance) {
		group, said = append(slices.Clone(group), catalog.DroneSnare), "Ambush! A Snare is with them: you can't jump or dock near it."
	}
	for _, dr := range w.addVisitorsLocked(inst, rng, group, p.X+math.Cos(from)*a.Distance, p.Y+math.Sin(from)*a.Distance, p.X, p.Y, "") {
		dr.AlertLeft, dr.AlertedBy = a.AlertSec, ps.ID
	}
	w.pushEvent(ps, "danger", said)
}

// escapeAmbushLocked is for pilots who dock or jump before the drones arrive.
func (w *World) escapeAmbushLocked(ps *PlayerSession) {
	if ps.Player.AmbushIn > 0 {
		ps.Player.AmbushIn, ps.Player.AmbushRisk = 0, 0
		w.pushEvent(ps, "success", "You got away before the drones arrived.")
	}
}

// addVisitorsLocked brings in drones that never return once destroyed, and leave when they
// have nobody to hunt. Those with a callID stay until that call or nest fight ends.
func (w *World) addVisitorsLocked(inst *SystemInstance, rng *prng.SeededRng, group []string, x, y, ax, ay float64, callID string) []*catalog.DroneEntity {
	w.nextVisitID++
	crew := universe.Crew(rng, group, fmt.Sprintf("visit-%d-", w.nextVisitID), 0, x, y, ax, ay)
	first := len(inst.State.Drones)
	for i := range crew {
		crew[i].Visitor, crew[i].LeaveIn, crew[i].CallID = true, catalog.Encounters.Ambush.LeaveSec, callID
	}
	inst.State.Drones = append(inst.State.Drones, crew...)
	out := make([]*catalog.DroneEntity, len(crew))
	for i := range out {
		out[i] = &inst.State.Drones[first+i]
	}
	return out
}

// stepVisitors sends home visitors that have had nobody to hunt for a while. Drones at a
// convoy stay until its call ends.
func stepVisitors(inst *SystemInstance, dt float64) {
	inst.State.Drones = slices.DeleteFunc(inst.State.Drones, func(dr catalog.DroneEntity) bool {
		return dr.Visitor && dr.CallID == "" && dr.LeaveIn <= 0
	})
	for i := range inst.State.Drones {
		if dr := &inst.State.Drones[i]; dr.Hunting {
			dr.LeaveIn = catalog.Encounters.Ambush.LeaveSec
		} else {
			dr.LeaveIn -= dt
		}
	}
}

// creditDroneHitsLocked counts a destroyed drone for every pilot who did enough of the damage, by themselves or with their wing.
func (w *World) creditDroneHitsLocked(dr *catalog.DroneEntity, star catalog.StarSystemDef) {
	for _, ps := range w.earnedLocked(dr.HitBy, (dr.MaxHull+dr.MaxShield)*catalog.Encounters.Board.KillShare, 0) {
		if e := w.cometInLocked(star.ID); e != nil && dr.CallID == e.id() {
			w.workAtCometLocked(ps, catalog.Sky.Comet.KillMin)
		}
		w.countBountyLocked(ps, dr.Variant, star.Security)
		w.creditTrustKillLocked(ps, star)
	}
}

func (w *World) boardDay() int64 {
	return w.now().UnixMilli() / (int64(catalog.Encounters.Board.Hours) * 3_600_000)
}

// boardJobs are the bounties of one day, one from each slot.
func boardJobs(worldSeed uint32, day int64) []catalog.Bounty {
	out := make([]catalog.Bounty, 0, len(catalog.Encounters.Board.Slots))
	for i, slot := range catalog.Encounters.Board.Slots {
		rng := prng.NewSeededRng(prng.HashCoords(worldSeed, int32(day), int32(i), boardSalt))
		out = append(out, slot[rng.Int(0, len(slot)-1)])
	}
	return out
}

// bountyKillsLocked is the player's progress on each of today's bounties.
func (w *World) bountyKillsLocked(ps *PlayerSession) []int {
	if day := w.boardDay(); ps.BoardDay != day || len(ps.BoardKills) != len(catalog.Encounters.Board.Slots) {
		ps.BoardDay, ps.BoardKills = day, make([]int, len(catalog.Encounters.Board.Slots))
	}
	return ps.BoardKills
}

func (w *World) countBountyLocked(ps *PlayerSession, variant string, zone catalog.SecurityZone) {
	kills := w.bountyKillsLocked(ps)
	for i, job := range boardJobs(w.worldSeed, ps.BoardDay) {
		if job.Zone != zone || (len(job.Variants) > 0 && !slices.Contains(job.Variants, variant)) || kills[i] >= job.Count {
			continue
		}
		kills[i]++
		ps.Dirty = true
		if kills[i] == job.Count {
			w.rewardLocked(ps, job.Credits, job.Goods, "Bounty done: "+job.Title)
		} else {
			w.pushEvent(ps, "info", fmt.Sprintf("Bounty: %d of %d. %s.", kills[i], job.Count, job.Title))
		}
	}
}

func (w *World) boardLocked(ps *PlayerSession) catalog.BountyBoard {
	kills := w.bountyKillsLocked(ps)
	b := catalog.BountyBoard{EndsAtMs: (ps.BoardDay + 1) * int64(catalog.Encounters.Board.Hours) * 3_600_000}
	for i, job := range boardJobs(w.worldSeed, ps.BoardDay) {
		b.Jobs = append(b.Jobs, catalog.BountyProgress{Bounty: job, Kills: kills[i]})
	}
	return b
}

// rewardLocked pays credits at once, and leaves goods in the player's warehouse at Cradle Prime.
func (w *World) rewardLocked(ps *PlayerSession, credits int64, goods map[catalog.ResourceID]int, what string) {
	ps.Player.Credits += credits
	ps.StatsTracker.TotalCreditsEarned += credits
	entries := moveEntries("npc:bounty", "player:"+ps.ID, "credits", credits)
	for _, rid := range catalog.ResourceOrder {
		if n := goods[rid]; n > 0 {
			ps.addToWarehouse(catalog.CoreHomeSystemID, rid, n)
			entries = append(entries, moveEntries("npc:bounty", "player:"+ps.ID, string(rid), int64(n))...)
		}
	}
	ctx := context.Background()
	w.recordLedger(ctx, "encounter", append([]store.LedgerEntry{}, entries...))
	w.pushEvent(ps, "success", fmt.Sprintf("%s. +%d cr, and goods in your warehouse at Cradle Prime.", what, credits))
	w.savePlayerLocked(ctx, ps)
}

// hearsLocked reports whether a player knows of a call: they heard it go out, or are in range now.
func (w *World) hearsLocked(ps *PlayerSession, c *distressCall) bool {
	a, b := w.stars[ps.CurrentSystemID], w.stars[c.SystemID]
	return c.heard[ps.ID] || math.Hypot(a.X-b.X, a.Y-b.Y) <= catalog.Encounters.Distress.RangeLY
}

func (w *World) callsHeardLocked(ps *PlayerSession) []catalog.DistressCall {
	out := make([]catalog.DistressCall, 0)
	for _, c := range w.calls {
		if w.hearsLocked(ps, c) {
			d := c.DistressCall
			d.DamageDone = w.countedLocked(c.damage, ps, d.DamageNeed)
			out = append(out, d)
		}
	}
	return out
}

// placeCallsLocked runs once a second. Pilots outside the Core who have heard nothing for a
// while get a call nearby, which goes out to everyone in range.
func (w *World) placeCallsLocked(dt float64) {
	d := catalog.Encounters.Distress
	for _, ps := range w.players {
		if !ps.Online || ps.Player.JumpTransit != nil || w.stars[ps.CurrentSystemID].Security == catalog.SecurityCore ||
			slices.ContainsFunc(w.calls, func(c *distressCall) bool { return w.hearsLocked(ps, c) }) {
			continue
		}
		if ps.CallWait == 0 {
			ps.CallWait = d.WaitSec * (0.75 + rand.Float64()*0.5)
		}
		if ps.CallWait -= dt; ps.CallWait > 0 {
			continue
		}
		ps.CallWait = 60 // looks again if there is nowhere to put one
		if id := w.callSiteLocked(ps); id != "" {
			w.startCallLocked(id, int32(w.simTime))
		}
	}
}

// callSiteLocked picks a system near a pilot, in the same zone and with nobody in it.
func (w *World) callSiteLocked(ps *PlayerSession) string {
	here, near := w.stars[ps.CurrentSystemID], math.Min(catalog.Encounters.Distress.NearLY, w.computeStats(ps).JumpRangeLY)
	busy := map[string]bool{here.ID: true}
	for _, o := range w.players {
		if o.Online {
			busy[o.CurrentSystemID] = true
		}
	}
	for _, c := range w.calls {
		busy[c.SystemID] = true
	}
	for _, n := range w.nests {
		busy[n.SystemID] = true
	}
	for _, h := range w.strongholds {
		busy[h.SystemID] = true
	}
	for sysID := range w.raids {
		busy[sysID] = true
	}
	for _, h := range w.named {
		busy[h.SystemID] = true
	}
	if w.sky.Now != nil {
		busy[w.sky.Now.sys()] = true
	}
	var sites []string
	w.starIndex.Near(here.X, here.Y, near, func(s catalog.StarSystemDef, _ float64) {
		if !busy[s.ID] && s.Security == here.Security {
			sites = append(sites, s.ID)
		}
	})
	if len(sites) == 0 {
		return ""
	}
	return sites[rand.Intn(len(sites))]
}

// newCall sets out a convoy, clear of the places drones guard.
func newCall(sys *catalog.ActiveSystemState, number int32) *distressCall {
	d, star := catalog.Encounters.Distress, sys.Star
	level := d.Levels[hazardOf(star)-1]
	rng := prng.NewSeededRng(prng.HashCoords(star.Seed, number, 0, distressSalt))
	c := &distressCall{number: number, heard: map[string]bool{}, damage: map[string]float64{}, DistressCall: catalog.DistressCall{
		ID: fmt.Sprintf("call-%s-%d", star.ID, number), Name: d.Names[rng.Int(0, len(d.Names)-1)], SystemID: star.ID, Hazard: level.Hazard,
		SecLeft: d.AnswerSec, Hull: d.ConvoyHull, MaxHull: d.ConvoyHull, Waves: len(level.Waves), Credits: level.Credits, DamageNeed: d.MinDamage,
	}}
	c.X, c.Y = openSpot(sys, rng.Range(0, math.Pi*2))
	return c
}

func (w *World) startCallLocked(sysID string, number int32) *distressCall {
	c, d := newCall(&w.ensureSystem(sysID).State, number), catalog.Encounters.Distress
	star := w.stars[sysID]
	for _, ps := range w.players {
		if !ps.Online || !w.hearsLocked(ps, c) {
			continue
		}
		c.heard[ps.ID] = true
		ps.Charted[sysID] = true
		ps.Dirty = true
		ps.CallWait = d.WaitSec * (0.75 + rand.Float64()*0.5)
		w.pushEvent(ps, "warn", fmt.Sprintf("Distress call: convoy %s is under attack in %s. It can hold out for %.0f minutes.", c.Name, star.Name, d.AnswerSec/60))
	}
	w.calls = append(w.calls, c)
	return c
}

// expireCallsLocked runs once a second. A call waits only while nobody is there.
func (w *World) expireCallsLocked(dt float64) {
	w.calls = slices.DeleteFunc(w.calls, func(c *distressCall) bool {
		if len(w.pilotsAtLocked(c.SystemID)) > 0 {
			return false
		}
		if c.SecLeft -= dt; c.SecLeft > 0 {
			return false
		}
		w.releaseCallDronesLocked(c)
		return true
	})
	// Systems without pilots are not stepped, so their visitors leave from here.
	occupied := map[string]bool{}
	for _, ps := range w.players {
		if ps.Online {
			occupied[ps.CurrentSystemID] = true
		}
	}
	for id, inst := range w.systems {
		if !occupied[id] && slices.ContainsFunc(inst.State.Drones, func(dr catalog.DroneEntity) bool { return dr.Visitor }) {
			for i := range inst.State.Drones {
				inst.State.Drones[i].Hunting = false
			}
			stepVisitors(inst, dt)
		}
	}
}

func (w *World) releaseCallDronesLocked(c *distressCall) {
	for i := range w.ensureSystem(c.SystemID).State.Drones {
		if dr := &w.systems[c.SystemID].State.Drones[i]; dr.CallID == c.ID {
			dr.CallID, dr.LeaveIn = "", catalog.Encounters.Ambush.LeaveSec
		}
	}
}

func (w *World) pilotsAtLocked(sysID string) []*PlayerSession {
	var out []*PlayerSession
	for _, ps := range w.players {
		if combatTarget(ps, sysID) {
			out = append(out, ps)
		}
	}
	return out
}

// stepCallsLocked runs the fight around a convoy while pilots are in its system.
func (w *World) stepCallsLocked(inst *SystemInstance, dt float64) {
	i := slices.IndexFunc(w.calls, func(c *distressCall) bool { return c.SystemID == inst.State.Star.ID })
	if i < 0 {
		return
	}
	c, d := w.calls[i], catalog.Encounters.Distress
	pilots := w.pilotsAtLocked(c.SystemID)
	if len(pilots) == 0 {
		return
	}
	alive := 0
	for j := range inst.State.Drones {
		dr := &inst.State.Drones[j]
		if dr.CallID != c.ID {
			continue
		}
		alive++
		// Drones shoot the convoy unless a pilot keeps them busy.
		if !dr.Hunting && math.Hypot(dr.X-c.X, dr.Y-c.Y) <= d.AttackRange {
			c.Hull -= math.Max(dr.DPS, 10) * d.ConvoyDamageShare * dt
			if math.Sin(w.simTime*5+float64(dr.Slot)*2) > 0.6 {
				inst.State.Beams = append(inst.State.Beams, catalog.BeamEffect{Kind: "laser", X1: dr.X, Y1: dr.Y, X2: c.X, Y2: c.Y, Color: "#e05a4f"})
			}
		}
	}
	if c.Hull <= 0 {
		w.releaseCallDronesLocked(c)
		w.calls = slices.Delete(w.calls, i, i+1)
		for _, ps := range pilots {
			w.pushEvent(ps, "danger", "Convoy "+c.Name+" was destroyed.")
		}
		return
	}
	if alive > 0 {
		return
	}
	if c.Wave == c.Waves {
		w.calls = slices.Delete(w.calls, i, i+1)
		reward := d.Levels[c.Hazard-1]
		for _, ps := range w.earnedLocked(c.damage, d.MinDamage, catalog.Rules.Wing.LeastShare) {
			ps.did("calls")
			w.rewardLocked(ps, reward.Credits, reward.Goods, "Convoy "+c.Name+" is safe")
		}
		return
	}
	if c.NextWaveIn -= dt; c.NextWaveIn > 0 {
		return
	}
	c.Wave++
	c.NextWaveIn = d.WaveGapSec
	rng := prng.NewSeededRng(prng.HashCoords(inst.State.Star.Seed, c.number, int32(c.Wave), distressSalt))
	choices := d.Levels[c.Hazard-1].Waves[c.Wave-1]
	group := slices.Clone(choices[rng.Int(0, len(choices)-1)])
	for range min(int(strengthOfAll(pilots)-1), d.MaxExtra) {
		group = append(group, d.ExtraDrone)
	}
	from, dist := rng.Range(0, math.Pi*2), 0.0
	if c.Wave > 1 {
		dist = d.WaveDistance
	}
	w.addVisitorsLocked(inst, rng, group, c.X+math.Cos(from)*dist, c.Y+math.Sin(from)*dist, c.X, c.Y, c.ID)
	for _, ps := range pilots {
		w.pushEvent(ps, "warn", fmt.Sprintf("Convoy %s: attack %d of %d.", c.Name, c.Wave, c.Waves))
	}
}

// recordHitLocked remembers how much of a drone's strength a pilot has taken.
func (w *World) recordHitLocked(dr *catalog.DroneEntity, owner string, dealt float64) {
	if dr.HitBy == nil {
		dr.HitBy = map[string]float64{}
	}
	dr.HitBy[owner] += dealt
	for _, c := range w.calls {
		if dr.CallID == c.ID {
			c.damage[owner] += dealt
		}
	}
	for _, n := range w.nests {
		if dr.CallID == n.ID {
			n.damage[owner] += dealt
		}
	}
	for _, h := range w.strongholds {
		if dr.CallID == h.ID {
			h.damage[owner] += dealt
		}
	}
	if dr.CallID != "" {
		for _, ps := range w.raids {
			if ps.Raids.Now.ID == dr.CallID {
				ps.Raids.Now.Damage[owner] += dealt
			}
		}
	}
}

// heldLocked says whether a drone keeps a ship from jumping and docking, which its pilot sees as a circle around it.
func (w *World) heldLocked(ps *PlayerSession) bool {
	inst := w.systems[ps.CurrentSystemID]
	return inst != nil && slices.ContainsFunc(inst.State.Drones, func(dr catalog.DroneEntity) bool {
		hold := catalog.DroneTypes[dr.Variant].Hold
		return hold != nil && math.Hypot(dr.X-ps.Player.X, dr.Y-ps.Player.Y) <= hold.Radius
	})
}
