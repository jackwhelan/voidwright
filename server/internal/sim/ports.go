package sim

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

// A spaceport is a station with a market that stands in a colony. To be landed is to be docked there. The
// colony has all that is saved about it, and the station is made from that whenever one is asked for, so
// a port goes wherever its colony goes: to another owner, or into ruin. It is not in w.sharedStructures, which
// holds the stations that are built, raided and taken apart.

const portPrefix = "port:"

func portID(op *catalog.OutpostState) string {
	return fmt.Sprintf("%s%s:%d", portPrefix, op.PlanetID, *op.Hex)
}

func isPort(stationID string) bool { return strings.HasPrefix(stationID, portPrefix) }

// landedAt is the spaceport where a pilot is, or "".
func landedAt(p *catalog.PlayerState) string {
	if p.DockedStationID != nil && isPort(*p.DockedStationID) {
		return *p.DockedStationID
	}
	return ""
}

// colonyOfPortLocked finds the colony whose spaceport an ID names, and who owns it.
func (w *World) colonyOfPortLocked(id string) (owner *PlayerSession, op *catalog.OutpostState) {
	rest, ok := strings.CutPrefix(id, portPrefix)
	cut := strings.LastIndexByte(rest, ':')
	if !ok || cut < 0 {
		return nil, nil
	}
	planetID := rest[:cut]
	hub, err := strconv.Atoi(rest[cut+1:])
	d := w.planetLocked(planetID)
	if err != nil || d == nil {
		return nil, nil
	}
	w.ensureSystem(d.star.ID) // colonies of NPCs are only built once somebody comes near
	w.holdingsOnLocked(planetID, func(by *PlayerSession, o *catalog.OutpostState) {
		if o.Port != nil && o.Hex != nil && *o.Hex == hub {
			owner, op = by, o
		}
	})
	return owner, op
}

// portLocked is the station that a spaceport is, or nil if it is gone. Changing it changes nothing.
func (w *World) portLocked(id string) *catalog.SharedModularStructure {
	if owner, op := w.colonyOfPortLocked(id); op != nil {
		return w.portStationLocked(owner, op)
	}
	return nil
}

func (w *World) portStationLocked(owner *PlayerSession, op *catalog.OutpostState) *catalog.SharedModularStructure {
	name := op.PlanetName
	if isNPC(owner.ID) {
		name = w.npcColonyNameLocked(op)
	}
	st := &catalog.SharedModularStructure{OwnerID: owner.ID, OwnerCallsign: owner.Callsign, AccessMode: cmp.Or(op.Port.Access, catalog.AccessPublic)}
	st.ID, st.Name, st.SystemID, st.PlanetID, st.Level = portID(op), name+" Spaceport", op.SystemID, op.PlanetID, op.Port.Level
	st.HasMarket, st.MarketTaxPercent = true, op.Port.Tax
	st.Grid, st.Storage = map[string]catalog.GridTileType{}, map[catalog.ResourceID]int{}
	return st
}

// portsInLocked calls fn for each spaceport in a system that a pilot may use.
func (w *World) portsInLocked(ps *PlayerSession, sysID string, fn func(st *catalog.SharedModularStructure)) {
	if _, ok := w.stars[sysID]; !ok {
		return
	}
	pilot := "" // a stranger
	if ps != nil {
		pilot = ps.ID
	}
	for _, pl := range w.ensureSystem(sysID).State.Planets {
		w.holdingsOnLocked(pl.ID, func(owner *PlayerSession, op *catalog.OutpostState) {
			if op.Port == nil {
				return
			}
			if st := w.portStationLocked(owner, op); w.mayUseLocked(st, pilot) {
				fn(st)
			}
		})
	}
}

// hasPortLocked is whether a pilot can land in a system. Without a pilot only ports open to all count.
func (w *World) hasPortLocked(ps *PlayerSession, sysID string) (has bool) {
	w.portsInLocked(ps, sysID, func(*catalog.SharedModularStructure) { has = true })
	return has
}

// knownPortsLocked lists the spaceports of all colonies that have been built, in a fixed order. Every pilot gets
// those they may use with the stations.
func (w *World) knownPortsLocked() []*catalog.SharedModularStructure {
	var out []*catalog.SharedModularStructure
	for planetID := range w.settlers {
		w.holdingsOnLocked(planetID, func(owner *PlayerSession, op *catalog.OutpostState) {
			if op.Port != nil && op.Hex != nil {
				out = append(out, w.portStationLocked(owner, op))
			}
		})
	}
	slices.SortFunc(out, func(a, b *catalog.SharedModularStructure) int { return cmp.Compare(a.ID, b.ID) })
	return out
}

// planetNowLocked is where a planet is, and how large.
func (w *World) planetNowLocked(sysID, planetID string) (x, y, r float64, ok bool) {
	for _, pl := range w.ensureSystem(sysID).State.Planets {
		if pl.ID == planetID {
			return math.Cos(pl.OrbitAngle) * pl.OrbitRadius, math.Sin(pl.OrbitAngle) * pl.OrbitRadius, pl.Radius, true
		}
	}
	return 0, 0, 0, false
}

// landLocked flies a pilot to a spaceport and lands there.
func (w *World) landLocked(ps *PlayerSession, held bool, dt float64, stats catalog.ComputedShipStats) {
	p := &ps.Player
	st := w.portLocked(p.Order.TargetID)
	if st == nil || st.SystemID != ps.CurrentSystemID || !w.mayUseLocked(st, ps.ID) {
		p.Order = catalog.ShipOrder{Type: "IDLE"}
		w.pushEvent(ps, "warn", "You can't land there.")
		return
	}
	x, y, r, _ := w.planetNowLocked(st.SystemID, st.PlanetID)
	reach := r + catalog.Rules.Structure.DockRadius
	if math.Hypot(x-p.X, y-p.Y) > reach || held {
		steerTowards(p, x, y, reach*0.6, dt, stats)
		return
	}
	p.DockedStationID = &st.ID
	p.X, p.Y, p.VX, p.VY = x, y, 0, 0
	p.Order = catalog.ShipOrder{Type: "IDLE"}
	w.pushEvent(ps, "success", "Landed at "+st.Name+".")
	if _, op := w.colonyOfPortLocked(st.ID); op != nil {
		planet.SeeTown(w.groundLocked(ps, op.PlanetID, true), *op.Hex)
		for _, v := range ps.views { // the game opens the planet on the way down
			if v.planetID == op.PlanetID {
				w.sendSurfaceLocked(ps, v)
			}
		}
	}
	w.dropOffLocked(ps, st)
	ps.Dirty = true
}

// stayLandedLocked keeps a landed ship with its planet, and lifts it off if the port is gone.
func (w *World) stayLandedLocked(ps *PlayerSession) {
	id := landedAt(&ps.Player)
	if id == "" {
		return
	}
	p := &ps.Player
	_, op := w.colonyOfPortLocked(id)
	if op == nil || op.SystemID != ps.CurrentSystemID {
		w.takeOffLocked(ps)
		w.pushEvent(ps, "warn", "The Spaceport has closed. Your ship took off safely.")
		ps.Dirty = true
		return
	}
	// Not for every small step, as each has to be sent to everyone here.
	if x, y, _, ok := w.planetNowLocked(op.SystemID, op.PlanetID); ok && math.Hypot(x-p.X, y-p.Y) > 5 {
		p.X, p.Y = x, y
	}
}

// takeOffLocked undocks a landed ship beside its planet.
func (w *World) takeOffLocked(ps *PlayerSession) {
	p, r := &ps.Player, 0.0
	if d := w.planetLocked(strings.TrimPrefix(landedAt(p)[:strings.LastIndexByte(landedAt(p), ':')], portPrefix)); d != nil && d.star.ID == ps.CurrentSystemID {
		p.X, p.Y, r, _ = w.planetNowLocked(d.star.ID, d.body.ID)
	}
	p.DockedStationID = nil
	p.X += r + 110
	p.VX, p.VY = 0, 0
}

// ownPortLocked is the colony whose spaceport has an ID, if it is the pilot's.
func (w *World) ownPortLocked(ps *PlayerSession, id string) (*catalog.OutpostState, *CmdError) {
	owner, op := w.colonyOfPortLocked(id)
	if op == nil {
		return nil, &CmdError{Code: "NOT_FOUND", Message: "There is no Spaceport there."}
	}
	if owner != ps {
		return nil, &CmdError{Code: "FORBIDDEN", Message: "Only its owner can decide that."}
	}
	return op, nil
}

// changePortLocked changes who may land at a pilot's own spaceport, or its tax.
func (w *World) changePortLocked(ps *PlayerSession, id string, change func(p *catalog.Port)) *CmdError {
	op, err := w.ownPortLocked(ps, id)
	if err != nil {
		return err
	}
	next := *op.Port
	change(&next)
	op.Port = &next
	ps.Dirty = true
	return nil
}

// moveAtPortLocked moves goods between a city and its owner's warehouse there, while they are landed.
func (w *World) moveAtPortLocked(ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		ResourceID catalog.ResourceID `json:"resourceId"`
		Units      int                `json:"units"` // all there is, or that fits, if 0
		ToCity     bool               `json:"toCity"`
	}
	if json.Unmarshal(raw, &c) != nil || c.Units < 0 || catalog.Resources[c.ResourceID].VolumePerUnit <= 0 {
		return &CmdError{Code: "INVALID_INPUT", Message: "Choose what to move."}
	}
	id := landedAt(&ps.Player)
	if id == "" {
		return &CmdError{Code: "NOT_DOCKED", Message: "Land at your colony's Spaceport first."}
	}
	op, err := w.ownPortLocked(ps, id)
	if err != nil {
		return err
	}
	rid, me := c.ResourceID, "player:"+ps.ID
	have := op.Storage[rid]
	if c.ToCity {
		have = ps.Warehouses[op.SystemID][rid]
	}
	n := have
	if c.Units > 0 {
		n = min(n, c.Units)
	}
	if n <= 0 {
		return &CmdError{Code: "INSUFFICIENT_ORE", Message: "There is none of that to move."}
	}
	name := catalog.Resources[rid].Name
	if c.ToCity {
		if n = min(n, roomFor(op, rid)); n <= 0 {
			return &CmdError{Code: "CARGO_FULL", Message: "The city has no room for more."}
		}
		ps.takeFromWarehouse(op.SystemID, rid, n)
		op.Storage[rid] += n
		// What a colony stores is not in its owner's account until they collect it.
		w.recordLedger(context.Background(), "colony_supplies", moveEntries(me, "world:salvage", string(rid), int64(n)))
		w.pushEvent(ps, "success", fmt.Sprintf("%d %s moved to the city.", n, name))
		return nil
	}
	if n = ps.fillWarehouse(op.SystemID, rid, n); n <= 0 {
		return &CmdError{Code: "CARGO_FULL", Message: "Your warehouse here is full."}
	}
	takeGoods(op.Storage, rid, n)
	w.recordLedger(context.Background(), "salvage", moveEntries("world:salvage", me, string(rid), int64(n)))
	w.pushEvent(ps, "success", fmt.Sprintf("%d %s moved to your warehouse here.", n, name))
	return nil
}

// Passengers want to go from one spaceport to another. They are jobs of haulState, with the same limits and
// paid out of the same credits a day. They take room in the hold, and have no goods.

func isPassengers(j *catalog.HaulJob) bool { return j.Group != "" }

// passengerRoom is how much of the hold a pilot's passengers take, in m³. passengerRoom in src/sim-core/hauls.ts does the same.
func passengerRoom(ps *PlayerSession) (m3 float64) {
	for i := range ps.Haul.Taken {
		if j := &ps.Haul.Taken[i]; isPassengers(j) {
			m3 += float64(j.Quantity) * catalog.Ports.Passengers.Volume
		}
	}
	return m3 + float64(ps.Player.Settlers)*catalog.Sky.Nova.PersonVolume
}

// portNear is a spaceport somebody may want to go to. It has no station ID if its colony has not been built yet.
type portNear struct{ sysID, name, stationID string }

// portsNearLocked are those open to a pilot near a system they know, the nearest first.
func (w *World) portsNearLocked(ps *PlayerSession, sysID string) (out []portNear) {
	here := w.stars[sysID]
	known := map[string][]portNear{}
	for _, st := range w.knownPortsLocked() {
		if w.mayUseLocked(st, ps.ID) {
			known[st.SystemID] = append(known[st.SystemID], portNear{st.SystemID, st.Name, st.ID})
		}
	}
	w.starIndex.Near(here.X, here.Y, catalog.Ports.Passengers.WithinLY, func(s catalog.StarSystemDef, _ float64) {
		if s.ID == sysID || !ps.AllCharted && !ps.Charted[s.ID] {
			return
		}
		if c, ok := w.npcColonies[s.ID]; ok && w.systems[s.ID] == nil && w.towns["npc-colony-"+s.ID] == nil && catalog.Ports.NPCLevels[c.stage] > 0 {
			out = append(out, portNear{s.ID, c.name + " Spaceport", ""})
		}
		out = append(out, known[s.ID]...)
	})
	slices.SortStableFunc(out, func(a, b portNear) int {
		return cmp.Or(cmp.Compare(starDist(here, w.stars[a.sysID]), starDist(here, w.stars[b.sysID])), cmp.Compare(a.sysID, b.sysID), cmp.Compare(a.name, b.name))
	})
	return out
}

// passengerOffersLocked lists who waits at the spaceport where a pilot is landed. It is the same all day.
func (w *World) passengerOffersLocked(ps *PlayerSession, day int64) (out []catalog.HaulJob) {
	here := w.portLocked(landedAt(&ps.Player))
	if here == nil {
		return nil
	}
	r := catalog.Ports.Passengers
	near := w.portsNearLocked(ps, here.SystemID)
	if len(near) == 0 {
		return nil
	}
	for slot := range r.Jobs {
		place := fmt.Sprintf("%s:%d", here.ID, slot)
		if ps.Haul.Day == day && slices.Contains(ps.Haul.Used, place) {
			continue
		}
		rng := prng.NewSeededRng(prng.HashString(fmt.Sprintf("%d:%d:%s:passengers", w.worldSeed, day, place)))
		// The first go somewhere near, and the last to one of the furthest.
		first := len(near) * slot / r.Jobs
		to := near[rng.Int(first, max(first, len(near)*(slot+1)/r.Jobs-1))]
		g := r.Groups[rng.Int(0, len(r.Groups)-1)]
		n := rng.Int(g.Least, g.Most)
		out = append(out, catalog.HaulJob{
			ID: fmt.Sprintf("trip:%d:%s:%s", day, place, to.sysID), FromSystemID: here.SystemID, ToSystemID: to.sysID, From: here.Name, To: to.name,
			Quantity: n, RewardCredits: w.farePayLocked(n, here.SystemID, to.sysID), Group: g.Name, Settle: g.Settle, ToStationID: to.stationID,
		})
	}
	return out
}

// farePayLocked is what passengers pay: as much as goods that take the same room, without a share of their value.
func (w *World) farePayLocked(n int, from, to string) int64 {
	h, a, b := catalog.Rules.Haul, w.stars[from], w.stars[to]
	loads := math.Ceil(float64(n)*catalog.Ports.Passengers.Volume/h.Load - 1e-9)
	return int64(math.Round(loads * (h.Credits + h.PerLY*starDist(a, b)) * (1 + h.PerHazard*float64(max(a.HazardLevel, b.HazardLevel)))))
}

// boardPassengersLocked takes passengers aboard. They need no loading, and get off by themselves when the pilot lands where they want to go.
func (w *World) boardPassengersLocked(ps *PlayerSession, job catalog.HaulJob) *CmdError {
	if free := w.computeStats(ps).CargoCapacity - modular.ComputeStorageVolume(ps.Player.Cargo); free+1e-9 < float64(job.Quantity)*catalog.Ports.Passengers.Volume {
		return &CmdError{Code: "CARGO_FULL", Message: fmt.Sprintf("They need %.0f m³ of your hold, and %.0f m³ is free.", float64(job.Quantity)*catalog.Ports.Passengers.Volume, math.Max(0, free))}
	}
	if job.ToStationID == "" { // a colony that nobody had been near
		w.portsInLocked(nil, job.ToSystemID, func(st *catalog.SharedModularStructure) {
			if isNPC(st.OwnerID) {
				job.ToStationID = st.ID
			}
		})
	}
	if w.portLocked(job.ToStationID) == nil {
		ps.offers = haulOffers{}
		return &CmdError{Code: "NOT_FOUND", Message: "There is no Spaceport there any more. Look at the others."}
	}
	job.Loaded = job.Quantity
	w.startJobOfColonyLocked(ps, job)
	w.pushEvent(ps, "success", fmt.Sprintf("%s (%d) came aboard. Land at %s in %s.", job.Group, job.Quantity, job.To, w.stars[job.ToSystemID].Name))
	return nil
}

// dropOffLocked lets passengers off at the spaceport they wanted to go to.
func (w *World) dropOffLocked(ps *PlayerSession, st *catalog.SharedModularStructure) {
	for _, j := range slices.Clone(ps.Haul.Taken) {
		if !isPassengers(&j) || j.ToStationID != st.ID {
			continue
		}
		j.Delivered = j.Quantity
		w.finishJobLocked(ps, &j, false)
		if owner, op := w.colonyOfPortLocked(st.ID); j.Settle && owner == ps {
			if n := int(math.Min(float64(j.Quantity), math.Min(planet.PopulationCap(op), planet.SupplyCap(op))-op.Population)); n > 0 {
				op.Population += float64(n)
				w.pushEvent(ps, "success", fmt.Sprintf("%d of them moved into your colony on %s.", n, op.PlanetName))
			}
		}
	}
}

// losePassengersLocked is for a ship that is lost. Everyone gets away.
func (w *World) losePassengersLocked(ps *PlayerSession) {
	for _, j := range slices.Clone(ps.Haul.Taken) {
		if isPassengers(&j) {
			w.pushEvent(ps, "warn", j.Group+" got away in escape pods.")
			w.finishJobLocked(ps, &j, false)
		}
	}
}
