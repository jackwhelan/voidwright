package sim

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

// A star in the wilds swells for a week, and bursts. Pilots can save the people who live beside it,
// or measure it from up close. What more of them did decides what is left of the star.

type skyProbe struct {
	ring int
	left float64 // seconds
}

// builtLocked are the systems where something of a player stands.
func (w *World) builtLocked() map[string]bool {
	out := map[string]bool{}
	for _, ps := range w.players {
		for i := range ps.Outposts {
			out[ps.Outposts[i].SystemID] = true
		}
		for _, m := range ps.Monuments {
			out[m.SystemID] = true
		}
		for _, s := range ps.Player.Sites {
			out[s.SystemID] = true
		}
	}
	for i := range w.sharedStructures {
		if st := &w.sharedStructures[i]; !isNPC(st.OwnerID) {
			out[st.SystemID] = true
		}
	}
	for _, l := range w.lost { // its owner may win it back
		out[l.Colony.SystemID] = true
	}
	return out
}

// novaSitesLocked are the stars that may burst: wild ones, where no player has built. What stands near is in blast.go.
func (w *World) novaSitesLocked() (sites []string) {
	n, busy, built := &catalog.Sky.Nova, w.skyBusyLocked(), w.builtLocked()
	for i := range w.sharedStructures {
		busy[w.sharedStructures[i].SystemID] = true // relays of NPCs too
	}
	for id := range w.npcColonies {
		busy[id] = true
	}
	for id := range w.deepLocked().bySystem {
		busy[id] = true
	}
	for _, s := range w.starList {
		ly := math.Hypot(s.X, s.Y)
		if _, clouded := w.landmarks.Clouded[s.ID]; clouded || busy[s.ID] || built[s.ID] || s.Security != catalog.SecurityDeepVoid || s.HazardLevel > 3 || ly < n.SiteLY[0] || ly > n.SiteLY[1] {
			continue
		}
		sites = append(sites, s.ID)
	}
	slices.Sort(sites)
	return sites
}

func (w *World) placeNovaLocked(e *skyEvent) bool {
	sites, n := w.novaSitesLocked(), &catalog.Sky.Nova
	if len(sites) == 0 {
		return false
	}
	rng := w.skyRng(2)
	if near := w.nearPlacesLocked(sites); len(near) > 0 && rng.Chance(n.Blast.NearShare) {
		sites = near
	}
	if w.skyPlay.close {
		busy, built := w.skyBusyLocked(), w.builtLocked()
		var all []string
		for _, s := range w.starList {
			if s.Security != catalog.SecurityCore && !busy[s.ID] && !built[s.ID] {
				all = append(all, s.ID)
			}
		}
		if near := w.nearPlacesLocked(all); len(near) > 0 {
			slices.Sort(near)
			sites = near
		}
	}
	star := w.stars[sites[rng.Int(0, len(sites)-1)]]
	e.Path, e.Name = []string{star.ID}, star.Name
	e.Camp = min(n.MostPeople, n.People+n.PilotPeople*(w.activePilotsLocked()-1))
	e.People = e.Camp
	return true
}

// swellingLocked is the supernova, if it is in this system and has not burst.
func (w *World) swellingLocked(sysID string) *skyEvent {
	if e := w.sky.Now; e != nil && e.phase() == catalog.SkySwell && e.sys() == sysID {
		return e
	}
	return nil
}

func (w *World) stepNovaLocked(now int64) {
	e, n := w.sky.Now, &catalog.Sky.Nova
	if e.phase() == catalog.SkySwell && !e.Warned && e.nextMs()-now <= int64(n.WarnSec*1000) {
		e.Warned = true
		w.tellLocked(w.pilotsAtLocked(e.sys()), "danger", "The star bursts in less than a minute. Jump away!")
	}
}

// landSettlersLocked lets the people off a pilot took from a star's camp, once they dock anywhere else.
func (w *World) landSettlersLocked(ps *PlayerSession) {
	n := ps.Player.Settlers
	if n == 0 || ps.Player.DockedStationID == nil || isAboard(&ps.Player) {
		return
	}
	e := w.sky.Now
	if e != nil && e.Kind == catalog.SkyNova && e.sys() == ps.CurrentSystemID {
		return
	}
	ps.Player.Settlers, ps.Dirty = 0, true
	w.pushEvent(ps, "success", fmt.Sprintf("%d settlers are safe here, thanks to you.", n))
	if e != nil && e.Kind == catalog.SkyNova {
		w.helpSettlersLocked(ps, float64(n)*catalog.Sky.Nova.PersonPoints)
	}
}

// dropSettlersLocked is for when a ship is lost. Nobody dies: they fly back to their camp in escape pods.
func (w *World) dropSettlersLocked(ps *PlayerSession) {
	if ps.Player.Settlers == 0 {
		return
	}
	if e := w.sky.Now; e != nil && e.phase() == catalog.SkySwell {
		e.People, w.skyPlay.dirty = e.People+ps.Player.Settlers, true
	}
	ps.Player.Settlers = 0
	w.pushEvent(ps, "warn", "The settlers got away in escape pods.")
}

// helpSettlersLocked counts points for the people, up to a full part of a pilot.
func (w *World) helpSettlersLocked(ps *PlayerSession, points float64) {
	e := w.sky.Now
	p := e.partOf(ps.ID)
	points = math.Min(points, catalog.Sky.FullPart-p.Helped)
	if points <= 0 {
		return
	}
	p.Helped += points
	if e.phase() == catalog.SkySwell {
		e.Saved += points
	}
	w.skyPlay.dirty = true
	w.payNovaLocked(ps)
}

func (w *World) payNovaLocked(ps *PlayerSession) {
	data := catalog.Sky.Nova.Data
	if w.paySkyLocked(ps, map[catalog.ResourceID]int{catalog.ResourceDataPrecursor: data}, fmt.Sprintf("You have done your part. Dr. Sethi sends you %d Precursor Data, and a reading of something very rare.", data)) {
		w.tellOfVeinLocked(ps)
	}
}

func (w *World) takeSettlersLocked(ps *PlayerSession) *CmdError {
	if err := w.closeToSkyLocked(ps, catalog.SkyNova, "the settlers' camp"); err != nil {
		return err
	}
	e, n := w.sky.Now, &catalog.Sky.Nova
	if e.phase() != catalog.SkySwell || e.People == 0 {
		return &CmdError{Code: "INVALID_STATE", Message: "Nobody is left at the camp."}
	}
	most := int(math.Ceil((catalog.Sky.FullPart-e.partOf(ps.ID).Helped)/n.PersonPoints-1e-6)) - ps.Player.Settlers
	if most <= 0 {
		return &CmdError{Code: "INVALID_STATE", Message: "You have done your part. Other pilots take the rest."}
	}
	room := int((w.computeStats(ps).CargoCapacity - modular.ComputeStorageVolume(ps.Player.Cargo) + 1e-9) / n.PersonVolume)
	took := min(e.People, room, most)
	if took <= 0 {
		return &CmdError{Code: "CARGO_FULL", Message: fmt.Sprintf("Each settler needs %.0f m³ in your hold. Make room first.", n.PersonVolume)}
	}
	e.People -= took
	ps.Player.Settlers += took
	w.pushEvent(ps, "success", fmt.Sprintf("%d settlers came aboard. Dock at any station outside this system to let them off.", took))
	w.saveSkyLocked()
	return nil
}

// giveSuppliesLocked hands over goods that help settlers leave by themselves, as far as they still count.
func (w *World) giveSuppliesLocked(ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		ResourceID catalog.ResourceID `json:"resourceId"`
	}
	n := &catalog.Sky.Nova
	if json.Unmarshal(raw, &c) != nil || n.Supplies[c.ResourceID] == 0 {
		return &CmdError{Code: "INVALID_INPUT", Message: "The settlers can't use that."}
	}
	if err := w.closeToSkyLocked(ps, catalog.SkyNova, "the settlers' camp"); err != nil {
		return err
	}
	e := w.sky.Now
	if e.phase() != catalog.SkySwell {
		return &CmdError{Code: "INVALID_STATE", Message: "The star has burst already."}
	}
	each := n.Supplies[c.ResourceID] * n.PersonPoints
	units := min(ps.Player.Cargo[c.ResourceID]-w.haulGoodsLocked(ps)[c.ResourceID], int(math.Ceil((catalog.Sky.FullPart-e.partOf(ps.ID).Helped)/each-1e-6)))
	if units <= 0 {
		return &CmdError{Code: "INSUFFICIENT_ORE", Message: "You have none to give, or have given enough already."}
	}
	takeGoods(ps.Player.Cargo, c.ResourceID, units)
	w.recordLedger(context.Background(), "colony_supplies", moveEntries("player:"+ps.ID, "world:salvage", string(c.ResourceID), int64(units)))
	w.pushEvent(ps, "success", fmt.Sprintf("You gave the settlers %d %s.", units, catalog.Resources[c.ResourceID].Name))
	w.helpSettlersLocked(ps, float64(units)*each)
	w.saveSkyLocked()
	return nil
}

// ringAt is the ring of a swelling star that a ship is in, or -1.
func ringAt(star catalog.StarSystemDef, p *catalog.PlayerState) int {
	r := math.Hypot(p.X, p.Y) / universe.SystemScale(star)
	for i, ring := range catalog.Sky.Nova.Rings {
		if r >= ring.From && r <= ring.To {
			return i
		}
	}
	return -1
}

func (w *World) placeProbeLocked(ps *PlayerSession) *CmdError {
	e, p := w.swellingLocked(ps.CurrentSystemID), &ps.Player
	if e == nil || p.JumpTransit != nil || p.DockedStationID != nil {
		return &CmdError{Code: "INVALID_STATE", Message: "Fly to a star that is about to burst first."}
	}
	ring := ringAt(w.stars[ps.CurrentSystemID], p)
	switch {
	case ring < 0:
		return &CmdError{Code: "OUT_OF_RANGE", Message: "Fly into one of the rings around the star first."}
	case slices.Contains(e.partOf(ps.ID).Probes, ring):
		return &CmdError{Code: "INVALID_STATE", Message: "Your probe is in this ring already. Try another."}
	case w.skyPlay.probes[ps.ID] != nil:
		return nil
	}
	if w.skyPlay.probes == nil {
		w.skyPlay.probes = map[string]*skyProbe{}
	}
	w.skyPlay.probes[ps.ID] = &skyProbe{ring, catalog.Sky.Nova.ProbeSec}
	return nil
}

// stepSwellingLocked is the heat of a star that is about to burst, and the probes pilots set out there.
func (w *World) stepSwellingLocked(inst *SystemInstance, dt float64) {
	star, n := inst.State.Star, &catalog.Sky.Nova
	e := w.swellingLocked(star.ID)
	if e == nil {
		return
	}
	for _, ps := range w.pilotsAtLocked(star.ID) {
		if !combatTarget(ps, star.ID) {
			delete(w.skyPlay.probes, ps.ID)
			continue
		}
		if pr := w.skyPlay.probes[ps.ID]; pr != nil {
			if ringAt(star, &ps.Player) != pr.ring {
				delete(w.skyPlay.probes, ps.ID)
				w.pushEvent(ps, "warn", "You left the ring before the probe was out. Try again.")
			} else if pr.left -= dt; pr.left <= 0 {
				delete(w.skyPlay.probes, ps.ID)
				part := e.partOf(ps.ID)
				points := math.Min(n.ProbePoints, catalog.Sky.FullPart-part.Measured)
				part.Probes = append(part.Probes, pr.ring)
				part.Measured += points
				e.Measured += points
				w.pushEvent(ps, "success", fmt.Sprintf("Probe %d of %d is out.", len(part.Probes), len(n.Rings)))
				w.payNovaLocked(ps)
				w.saveSkyLocked()
			}
		}
		if math.Hypot(ps.Player.X, ps.Player.Y) <= n.HeatWithin*universe.SystemScale(star) {
			stats := w.computeStats(ps)
			rate := (stats.MaxHull + stats.MaxShield) * n.HeatShare
			if stats.HazardRating >= 4 {
				rate *= n.WardHeat
			}
			ps.Player.HazardDamageRate += rate
			w.damagePlayerLocked(ps, rate*dt, "the heat of a dying star")
		}
	}
}

// burstLocked is the end of a star. It decides what is left, and throws ships out of the system.
func (w *World) burstLocked() {
	e, now, n := w.sky.Now, w.now().UnixMilli(), &catalog.Sky.Nova
	star := w.stars[e.sys()]
	w.throwOutLocked(star)
	w.strikePlacesLocked(e, star)
	e.TurnMs, e.Left = e.nextMs(), catalog.SkyQuiet
	change := catalog.SkyChange{SystemID: star.ID, Name: star.Name, AtMs: now}
	switch {
	case e.Saved <= 0 && e.Measured <= 0:
	case e.Saved >= e.Measured:
		e.Left = catalog.SkySaved
		change.Kind, change.Name, change.RadiusLY = catalog.SkyNebula, star.Name+" Veil", n.NebulaLY
		w.sky.Changes = append(w.sky.Changes, change)
		w.foundRefugeLocked(e, star)
	default:
		e.Left = catalog.SkySeen
		change.Kind = catalog.SkyHole
		w.sky.Changes = append(w.sky.Changes, change)
	}
	e.People = 0
	w.changeSkyLocked()
	w.tellOfSkyLocked()
}

// throwOutLocked carries every ship in space to the nearest other system that its pilot can live in. None is lost.
func (w *World) throwOutLocked(star catalog.StarSystemDef) {
	n := &catalog.Sky.Nova
	var to catalog.StarSystemDef
	for _, s := range w.starList {
		if s.ID != star.ID && s.HazardLevel <= star.HazardLevel && (to.ID == "" || starDist(star, s) < starDist(star, to)) {
			to = s
		}
	}
	for _, ps := range w.players {
		p := &ps.Player
		if ps.CurrentSystemID != star.ID || p.JumpTransit != nil || p.DockedStationID != nil || to.ID == "" {
			continue
		}
		w.escapeAmbushLocked(ps)
		maxHull := w.computeStats(ps).MaxHull
		p.Hull = math.Max(math.Min(p.Hull, maxHull*n.HullLeast), p.Hull-maxHull*n.HullLoss)
		p.Shield, p.JumpSpool, p.Aim, p.HazardDamageRate = 0, nil, nil, 0
		p.Order = catalog.ShipOrder{Type: "IDLE"}
		standDown(p)
		ps.Charted[to.ID] = true
		p.JumpTransit = newTransit(star, to, float64(catalog.ComputeJumpDurationSec(starDist(star, to), star.ClusterID != to.ClusterID, true)), false, nil)
		w.leaveCrewLocked(ps)
		w.pushEvent(ps, "danger", fmt.Sprintf("The star burst, and threw you to %s. Your ship needs repairs.", to.Name))
		w.savePlayerLocked(context.Background(), ps)
	}
}

// foundRefugeLocked gives the people of a burst star a colony nearby, with the names of those who helped most.
func (w *World) foundRefugeLocked(e *skyEvent, star catalog.StarSystemDef) {
	n, busy, built := &catalog.Sky.Nova, w.skyBusyLocked(), w.builtLocked()
	busy[star.ID] = true
	var near []catalog.StarSystemDef
	w.starIndex.Near(star.X, star.Y, n.ColonyLY[1], func(s catalog.StarSystemDef, ly float64) {
		if _, taken := w.npcColonies[s.ID]; ly >= n.ColonyLY[0] && !taken && !busy[s.ID] && !built[s.ID] && s.HazardLevel <= 3 && s.Security != catalog.SecurityCore {
			near = append(near, s)
		}
	})
	slices.SortFunc(near, func(a, b catalog.StarSystemDef) int {
		return cmp.Or(cmp.Compare(starDist(star, a), starDist(star, b)), cmp.Compare(a.ID, b.ID))
	})
	people := min(n.ColonyPeople[1], n.ColonyPeople[0]+int(e.Saved/n.PersonPoints))
	for _, s := range near[:min(len(near), 12)] {
		c := catalog.SkyChange{SystemID: s.ID, Kind: catalog.SkyColony, Name: "New " + star.Name, People: people, AtMs: w.now().UnixMilli()}
		w.npcColonies[s.ID] = npcColony{owner: catalog.NPCs.Settlers, stage: 1, name: c.Name, people: people}
		if inst := w.systems[s.ID]; inst != nil {
			w.placeColonyLocked(inst)
		}
		w.ensureSystem(s.ID)
		op := w.colonyThereLocked(s.ID)
		if op == nil { // no planet here has room
			delete(w.npcColonies, s.ID)
			continue
		}
		t := w.newTownLocked(op, float64(people))
		var by []founder
		for _, h := range w.skyHelpersLocked(e) {
			if e.Parts[h.ID].Helped > 0 && len(by) < catalog.NPCs.Growth.Founders {
				by = append(by, h)
			}
		}
		if len(by) > 0 {
			t.Founders = append(t.Founders, townFounders{1, by})
		}
		e.Colony, w.settled = c.Name, nil
		w.sky.Changes = append(w.sky.Changes, c)
		w.saveTownsLocked()
		return
	}
}
