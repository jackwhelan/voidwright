package sim

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/prng"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

// A comet passes some systems, one after another. Pilots open it together, and where they do it gets a field of ice
// for good. Work is counted in the minutes it takes, so that a small ship does as much as a big one.

// skyBusyLocked are systems where something else goes on, or that an event may not change.
func (w *World) skyBusyLocked() map[string]bool {
	busy := map[string]bool{}
	for _, n := range w.nests {
		busy[n.SystemID] = true
	}
	for _, h := range w.strongholds {
		busy[h.SystemID] = true
	}
	for id := range w.landmarks.Sites {
		busy[id] = true
	}
	for _, c := range w.sky.Changes {
		if c.Kind != catalog.SkyStar { // a star that shines again is like any other
			busy[c.SystemID] = true
		}
	}
	return busy
}

// placeCometLocked draws a comet's path. Chance decides whether it shows up near Cradle and flies out, or far out and
// comes in. One end is always where a first ship can go.
func (w *World) placeCometLocked(e *skyEvent) bool {
	c, rng, busy := &catalog.Sky.Comet, w.skyRng(1), w.skyBusyLocked()
	for range 24 {
		heading, path := rng.Range(0, math.Pi*2), []string{}
		for i, band := range c.StopsLY {
			heading += rng.Range(-c.Turn, c.Turn) / 2
			best, off := "", math.Inf(1)
			mid := (band[0] + band[1]) / 2
			x, y := math.Cos(heading)*mid, math.Sin(heading)*mid
			for _, s := range w.starList {
				ly := math.Hypot(s.X, s.Y)
				if ly < band[0] || ly > band[1] || s.HasCoreStation || s.HazardLevel > c.StopHazard[i] || busy[s.ID] || slices.Contains(path, s.ID) {
					continue
				}
				if d := math.Hypot(s.X-x, s.Y-y); d < off || d == off && s.ID < best {
					best, off = s.ID, d
				}
			}
			if best == "" {
				break
			}
			path = append(path, best)
		}
		if len(path) < len(c.StopsLY) {
			continue
		}
		if e.Inward = rng.Range(0, 1) < c.DeepShare; e.Inward {
			slices.Reverse(path)
		}
		e.Path, e.Need = path, w.shellLocked()
		e.Name = w.cometNameLocked(e, rng)
		return true
	}
	return false
}

// cometNameLocked takes the name of a comet that is due to return, or a new one.
func (w *World) cometNameLocked(e *skyEvent, rng *prng.SeededRng) string {
	for i, r := range w.sky.Returning {
		if w.now().UnixMilli() >= r.AtMs {
			w.sky.Returning = slices.Delete(w.sky.Returning, i, i+1)
			e.Back = true
			return r.Name
		}
	}
	names, used := catalog.Sky.Comet.Names, map[string]bool{}
	for _, l := range w.sky.Chronicle {
		used[l.Name] = true
	}
	for _, r := range w.sky.Returning {
		used[r.Name] = true
	}
	first := rng.Int(0, len(names)-1)
	for i := range names {
		if n := names[(first+i)%len(names)]; !used[n] {
			return n
		}
	}
	return fmt.Sprintf("%s %d", names[first], e.Number)
}

// shellLocked is how many minutes of work a comet takes, for the pilots who play these days.
func (w *World) shellLocked() float64 {
	c := &catalog.Sky.Comet
	return math.Min(c.MostMin, c.ShellMin+c.PilotMin*float64(w.activePilotsLocked()-1))
}

// cometInLocked is the comet, if it is in this system.
func (w *World) cometInLocked(sysID string) *skyEvent {
	if e := w.sky.Now; e != nil && e.Kind == catalog.SkyComet && e.sys() == sysID {
		return e
	}
	return nil
}

func isCometIce(id string) bool { return strings.HasPrefix(id, "comet-") }

// clearCometLocked takes the comet's ice and the drones around it away.
func (w *World) clearCometLocked() {
	e := w.sky.Now
	if e == nil || e.Kind != catalog.SkyComet {
		return
	}
	if inst := w.systems[e.sys()]; inst != nil {
		inst.State.Asteroids = slices.DeleteFunc(inst.State.Asteroids, func(a catalog.AsteroidNode) bool { return isCometIce(a.ID) })
		inst.State.Drones = slices.DeleteFunc(inst.State.Drones, func(d catalog.DroneEntity) bool { return d.CallID == e.id() })
	}
	w.skyPlay.iceIn = ""
}

// stepCometLocked keeps ice around the comet. A piece that is used up is back after a while.
func (w *World) stepCometLocked() {
	if e := w.sky.Now; e.phase() == catalog.SkyShell && e.Done >= e.Need {
		w.breakCometLocked()
	}
	e, p, ice := w.sky.Now, &w.skyPlay, &catalog.Sky.Comet.Ice
	inst := w.ensureSystem(e.sys())
	if p.iceIn != e.sys() {
		w.clearCometLocked()
		p.iceIn, p.ice, p.waveIn = e.sys(), make([]float64, ice.Pieces), catalog.Sky.Comet.Hive.FirstSec
	}
	if len(w.pilotsAtLocked(e.sys())) == 0 && p.iceNo >= ice.Pieces {
		return
	}
	x, y := w.skySpotLocked()
	for i := range p.ice {
		prefix := fmt.Sprintf("%s-ice%d-", e.id(), i)
		if slices.ContainsFunc(inst.State.Asteroids, func(a catalog.AsteroidNode) bool { return strings.HasPrefix(a.ID, prefix) }) {
			p.ice[i] = w.simTime + ice.BackSec
			continue
		}
		if w.simTime < p.ice[i] {
			continue
		}
		p.iceNo++
		rng := prng.NewSeededRng(prng.HashCoords(w.worldSeed, e.Number, int32(p.iceNo), skySalt))
		total := 0.0
		for _, g := range ice.Goods {
			total += g.Weight
		}
		def, roll := ice.Goods[0], rng.Range(0, total)
		for _, g := range ice.Goods {
			if def = g; roll < g.Weight {
				break
			}
			roll -= g.Weight
		}
		units := rng.Int(def.Least, def.Most)
		angle, far := (float64(i)+rng.Range(-0.25, 0.25))/float64(ice.Pieces)*math.Pi*2, rng.Range(ice.Near, ice.Far)
		inst.State.Asteroids = append(inst.State.Asteroids, catalog.AsteroidNode{
			ID: fmt.Sprintf("%s%d", prefix, p.iceNo), Name: "Comet ice, " + catalog.Resources[def.Ore].Name, ResourceID: def.Ore,
			X: x + math.Cos(angle)*far, Y: y + math.Sin(angle)*far, Radius: rng.Range(12, 19), Amount: units, MaxAmount: units,
		})
	}
}

// workAtCometLocked counts some minutes of work at the comet.
func (w *World) workAtCometLocked(ps *PlayerSession, minutes float64) {
	e := w.sky.Now
	if e == nil || e.Kind != catalog.SkyComet || minutes <= 0 {
		return
	}
	e.partOf(ps.ID).Work += minutes
	w.skyPlay.dirty = true
	if e.phase() == catalog.SkyShell {
		e.Done = math.Min(e.Need, e.Done+minutes) // it breaks with the next stepCometLocked
		return
	}
	w.payHeartLocked(ps)
}

func (w *World) payHeartLocked(ps *PlayerSession) {
	e := w.sky.Now
	h := catalog.Sky.Comet.Hearts[e.reach()]
	w.paySkyLocked(ps, "From the heart of "+e.Name+" you have", h.Ore, h.Units, catalog.Sky.Comet.Data)
}

func (w *World) breakCometLocked() {
	e, now := w.sky.Now, w.now().UnixMilli()
	e.TurnMs, e.Done = now, e.Need
	inst := w.ensureSystem(e.sys())
	inst.State.Drones = slices.DeleteFunc(inst.State.Drones, func(d catalog.DroneEntity) bool { return d.CallID == e.id() })
	w.sky.Changes = append(w.sky.Changes, catalog.SkyChange{SystemID: e.sys(), Kind: catalog.SkyIce, Name: e.Name, AtMs: now})
	w.changeSkyLocked()
	w.tellOfSkyLocked()
	for id := range e.Parts {
		if ps := w.players[id]; ps != nil {
			w.payHeartLocked(ps)
		}
	}
	w.saveSkyLocked()
}

// cometMinedLocked counts ice that a pilot took.
func (w *World) cometMinedLocked(ps *PlayerSession, sysID string, ore catalog.ResourceID, units int) {
	if speed := w.computeStats(ps).MiningYieldPerSec * miningSpeed(ore); speed > 0 && w.cometInLocked(sysID) != nil {
		w.workAtCometLocked(ps, float64(units)/speed/60)
	}
}

// cometHitLocked says whether something that flies along a line hits the comet.
func (w *World) cometHitLocked(sysID string, x1, y1, x2, y2 float64) bool {
	if w.cometInLocked(sysID) == nil {
		return false
	}
	x, y := w.skySpotLocked()
	return segmentDistance(x1, y1, x2, y2, x, y) <= catalog.Sky.Comet.Radius
}

// shootCometLocked counts damage to the shell, in the time the ship needs for it.
func (w *World) shootCometLocked(owner string, damage float64) {
	if ps := w.players[owner]; ps != nil {
		if dps := w.computeStats(ps).WeaponDPS; dps > 0 {
			w.workAtCometLocked(ps, damage/dps/60*catalog.Sky.Comet.GunShare)
		}
	}
}

// stepCometHiveLocked brings the Hive to a comet far from home, which wants it too.
func (w *World) stepCometHiveLocked(inst *SystemInstance, dt float64) {
	e, h := w.cometInLocked(inst.State.Star.ID), &catalog.Sky.Comet.Hive
	if e == nil || e.phase() != catalog.SkyShell || e.reach()+1 < h.FromStop || w.skyPlay.iceIn != e.sys() {
		return
	}
	x, y := w.skySpotLocked()
	near := slices.DeleteFunc(w.pilotsAtLocked(e.sys()), func(ps *PlayerSession) bool {
		return !combatTarget(ps, e.sys()) || math.Hypot(ps.Player.X-x, ps.Player.Y-y) > h.Distance*1.5
	})
	if len(near) == 0 {
		return
	}
	if w.skyPlay.waveIn -= dt; w.skyPlay.waveIn > 0 {
		return
	}
	w.skyPlay.waveIn = h.EverySec
	rng := prng.NewSeededRng(prng.HashCoords(inst.State.Star.Seed, int32(w.simTime), e.Number, skySalt))
	group := slices.Clone(universe.PickGroup(rng, catalog.Encounters.Ambush.Groups, hazardOf(inst.State.Star)))
	for range min(int(strengthOfAll(near)), 6) - 1 {
		group = append(group, group[0])
	}
	from := rng.Range(0, math.Pi*2)
	w.addVisitorsLocked(inst, rng, group, x+math.Cos(from)*h.Distance, y+math.Sin(from)*h.Distance, x, y, e.id())
	w.tellLocked(near, "danger", "The Hive wants the comet too. Drones are coming!")
}
