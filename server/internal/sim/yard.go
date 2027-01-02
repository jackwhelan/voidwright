package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

// Ships too big for a workshop are built beside a station with a Dry Dock or a Great Slip, in stages. Each stage waits for its
// share of the parts, which anyone may bring if the owner allows it, and then takes its share of the time.
// Such a ship is never lost either: beaten, it stays where it was until it is repaired.

const (
	yardAccount  = "npc:yard"
	yardReason   = "yard"
	crewPrice    = 50    // credits a head
	cityHaste    = 0.75  // of the time, with a City of the owner in the system
	berthStep    = 600.0 // seconds
	repairShare  = 0.15  // of the parts, for a crippled ship
	repairedHull = 0.25
	towShare     = 0.01 // of the ship's value
	towPerLY     = 20
)

// yardStages are the shares of the time. siteNeeds has the parts.
var yardStages = []float64{0.25, 0.35, 0.2, 0.15, 0.05}

var yardStageNames = []string{"keel", "frames", "power", "armour", "launch"}

// siteNeeds is what a site must have been given to start a stage: a quarter of the keel, then the rest of it and
// the circuitry, then the reactors, then everything.
func siteNeeds(chassis catalog.HullID, stage int) map[catalog.ResourceID]int {
	out := map[catalog.ResourceID]int{}
	for rid, n := range catalog.Hulls[chassis].Yard.Goods {
		switch {
		case rid == catalog.ResourceKeelSection && stage == 0:
			out[rid] = (n + 3) / 4
		case rid == catalog.ResourceKeelSection || stage >= 3 || stage >= 1 && rid == catalog.ResourceCircuitry || stage >= 2 && rid == catalog.ResourceMainReactor:
			out[rid] = n
		}
	}
	return out
}

// siteMissing is everything a site still has to be given.
func siteMissing(s *catalog.Site) map[catalog.ResourceID]int {
	out := map[catalog.ResourceID]int{}
	for rid, n := range catalog.Hulls[s.Chassis].Yard.Goods {
		if n > s.Given[rid] {
			out[rid] = n - s.Given[rid]
		}
	}
	return out
}

func siteReady(s *catalog.Site) bool {
	for rid, n := range siteNeeds(s.Chassis, s.Stage) {
		if s.Given[rid] < n {
			return false
		}
	}
	return true
}

// siteSpeed is how fast a site is built. Any City of the owner in the system helps, and every Orbital Berth there adds to that.
func siteSpeed(ps *PlayerSession, s *catalog.Site) float64 {
	speed, berths := 1.0, 0.0
	for i := range ps.Outposts {
		if op := &ps.Outposts[i]; op.SystemID == s.SystemID {
			if op.Stage >= catalog.Projects.Stage {
				speed = 1 / cityHaste
			}
			berths += op.Project.Works().Yard
		}
	}
	return speed + berths
}

func siteOf(ps *PlayerSession, id int) *catalog.Site {
	if ps == nil {
		return nil
	}
	if i := slices.IndexFunc(ps.Player.Sites, func(s catalog.Site) bool { return s.ID == id && catalog.Hulls[s.Chassis].Yard != nil }); i >= 0 {
		return &ps.Player.Sites[i]
	}
	return nil
}

// sameYard says whether the same kind of yard builds both.
func sameYard(a, b catalog.HullID) bool {
	x, y := catalog.Hulls[a].Yard, catalog.Hulls[b].Yard
	return x != nil && y != nil && x.At == y.At
}

// sameClass says whether two big ships share a limit: cruisers do, capital ships do, and a flagship has its own.
func sameClass(a, b catalog.HullID) bool {
	x, y := catalog.Hulls[a].Yard, catalog.Hulls[b].Yard
	return x != nil && y != nil && x.Requires == y.Requires
}

// hasYard is whether big ships are built at a station.
func hasYard(st *catalog.SharedModularStructure) bool {
	return st.HasTile(catalog.TileDryDock) || st.HasTile(catalog.TileSlip)
}

// layKeelLocked starts a ship at the pilot's own station.
func (w *World) layKeelLocked(ps *PlayerSession, inst *SystemInstance, chassis catalog.HullID) *CmdError {
	h := catalog.Hulls[chassis]
	if h.Yard == nil {
		return &CmdError{Code: "INVALID_INPUT", Message: "No yard builds that."}
	}
	yard := catalog.GridTiles[h.Yard.At].Name
	_, st, _ := w.workshopLocked(ps, inst)
	if st == nil || !st.HasTile(h.Yard.At) || st.OwnerID != ps.ID {
		return &CmdError{Code: "NOT_DOCKED", Message: fmt.Sprintf("Dock at a station of yours with a %s.", yard)}
	}
	if !hasResearch(ps, h.Yard.Requires) {
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("Research %s first.", catalog.ResearchTree[h.Yard.Requires].Name)}
	}
	p := &ps.Player
	if slices.ContainsFunc(p.Sites, func(s catalog.Site) bool { return s.StationID == st.ID && sameYard(s.Chassis, chassis) }) {
		return &CmdError{Code: "LIMIT", Message: fmt.Sprintf("This %s is busy. It builds one ship at a time.", yard)}
	}
	have, id := 0, 0
	for _, s := range p.Ships {
		if sameClass(s.Chassis, chassis) {
			have++
		}
	}
	for _, s := range p.Sites {
		if sameClass(s.Chassis, chassis) {
			have++
		}
	}
	if have >= h.Yard.Most {
		return &CmdError{Code: "LIMIT", Message: fmt.Sprintf("You can have %d ship%s of this class, with those being built.", h.Yard.Most, plural(h.Yard.Most))}
	}
	if len(p.Ships)+len(p.Sites) >= catalog.Rules.Fitting.MaxShips {
		return hangarFull()
	}
	for _, s := range p.Sites {
		id = max(id, s.ID)
	}
	p.Sites = append(slices.Clone(p.Sites), catalog.Site{
		ID: id + 1, Chassis: chassis, SystemID: ps.CurrentSystemID, StationID: st.ID, X: st.X, Y: st.Y,
		Given: map[catalog.ResourceID]int{}, SecLeft: h.Yard.Seconds * yardStages[0],
	})
	w.pushEvent(ps, "success", fmt.Sprintf("The keel of your %s is laid. Bring its parts, as slowly as you like.", h.Name))
	return nil
}

// givePartsLocked moves everything a pilot has here that a site still needs into it.
func (w *World) givePartsLocked(ps, owner *PlayerSession, id int) *CmdError {
	s := siteOf(owner, id)
	if s == nil || owner != ps && !s.Open {
		return &CmdError{Code: "INVALID_INPUT", Message: "You can't bring parts to that ship."}
	}
	if s.SystemID != ps.CurrentSystemID || ps.Player.JumpTransit != nil {
		return &CmdError{Code: "TOO_FAR", Message: "Fly to " + w.stars[s.SystemID].Name + " to bring parts."}
	}
	if owner != ps && w.newGuestLocked(ps) {
		return newGuestErr("give parts to others")
	}
	take, worth := map[catalog.ResourceID]int{}, 0
	for rid, n := range siteMissing(s) {
		if n = min(n, w.pooledLocked(ps, rid, true)); n > 0 {
			take[rid] = n
			worth += n * int(catalog.Resources[rid].BasePrice)
		}
	}
	name := catalog.Hulls[s.Chassis].Name
	if worth == 0 {
		return &CmdError{Code: "INSUFFICIENT_ORE", Message: fmt.Sprintf("You have nothing here that the %s still needs.", name)}
	}
	w.recordLedger(context.Background(), yardReason, w.consumePooledLocked(ps, take, true, yardAccount))
	s.Given = maps.Clone(s.Given)
	if s.Given == nil {
		s.Given = map[catalog.ResourceID]int{}
	}
	for rid, n := range take {
		s.Given[rid] += n
	}
	if owner != ps {
		s.Helpers = slices.Clone(s.Helpers)
		at := slices.IndexFunc(s.Helpers, func(h catalog.RelayHelper) bool { return h.ID == ps.ID })
		if at < 0 {
			s.Helpers, at = append(s.Helpers, catalog.RelayHelper{ID: ps.ID, Name: ps.Callsign}), len(s.Helpers)
		}
		s.Helpers[at].Units += worth
		w.pushEvent(owner, "success", fmt.Sprintf("%s brought parts for your %s in %s.", ps.Callsign, name, w.stars[s.SystemID].Name))
	}
	w.pushEvent(ps, "success", fmt.Sprintf("Your parts are with the %s.", name))
	// The giver first, so that parts are never both given and still in their hold.
	w.savePlayerLocked(context.Background(), ps)
	if owner != ps {
		w.savePlayerLocked(context.Background(), owner)
	}
	return nil
}

// scrapSiteLocked takes a site down. A quarter of each kind of part is lost, rounded to whole ones, and the rest goes to the
// owner, whoever brought it. lostParts in src/client-view/yard-ui.ts says so beforehand.
func (w *World) scrapSiteLocked(ps *PlayerSession, id int) *CmdError {
	s := siteOf(ps, id)
	if s == nil {
		return &CmdError{Code: "INVALID_INPUT", Message: "Nothing is being built there."}
	}
	var entries []store.LedgerEntry
	for _, rid := range catalog.ResourceOrder {
		if n := s.Given[rid] - (s.Given[rid]+2)/4; n > 0 {
			ps.addToWarehouse(s.SystemID, rid, n)
			entries = append(entries, moveEntries(yardAccount, "player:"+ps.ID, string(rid), int64(n))...)
		}
	}
	if len(entries) > 0 {
		w.recordLedger(context.Background(), yardReason, entries)
	}
	w.pushEvent(ps, "info", fmt.Sprintf("Your %s is taken down. What was left of its parts is in your warehouse in %s.", catalog.Hulls[s.Chassis].Name, w.stars[s.SystemID].Name))
	ps.Player.Sites = slices.DeleteFunc(slices.Clone(ps.Player.Sites), func(s catalog.Site) bool { return s.ID == id })
	return nil
}

// stepSitesLocked builds on, whether or not the owner is here.
func (w *World) stepSitesLocked(ps *PlayerSession, dt float64) {
	if len(ps.Player.Sites) == 0 {
		return
	}
	// A long time is taken in short steps, as an Orbital Berth may make parts on the way.
	step := dt
	if slices.ContainsFunc(ps.Outposts, func(o catalog.OutpostState) bool { return len(o.Project.Works().Parts) > 0 }) {
		step = berthStep
	}
	for ; dt > step; dt -= step {
		w.stepBerthsLocked(ps, step)
		w.buildSitesLocked(ps, step)
	}
	w.stepBerthsLocked(ps, dt)
	w.buildSitesLocked(ps, dt)
}

func (w *World) buildSitesLocked(ps *PlayerSession, dt float64) {
	done := false
	for i := range ps.Player.Sites {
		s := &ps.Player.Sites[i]
		h := catalog.Hulls[s.Chassis]
		if h.Yard == nil {
			continue
		}
		left := dt * siteSpeed(ps, s)
		for s.Stage < len(yardStages) && left > 0 && siteReady(s) {
			if s.SecLeft > left {
				s.SecLeft -= left
				break
			}
			left -= s.SecLeft
			if s.Stage++; s.Stage < len(yardStages) {
				s.SecLeft = h.Yard.Seconds * yardStages[s.Stage]
				if !siteReady(s) {
					w.pushEvent(ps, "info", fmt.Sprintf("Your %s in %s waits for parts: %s.", h.Name, w.stars[s.SystemID].Name, yardStageNames[s.Stage]))
				}
			}
		}
		if s.Stage < len(yardStages) {
			continue
		}
		done = true
		addShip(&ps.Player, s.Chassis)
		ship := &ps.Player.Ships[len(ps.Player.Ships)-1]
		ship.Helpers = s.Helpers
		ship.Place = &catalog.ShipPlace{SystemID: s.SystemID, StationID: s.StationID, X: s.X, Y: s.Y, Fuel: ship.FuelCapacity(), Cargo: map[catalog.ResourceID]int{}}
		waits := "its crew and its parts"
		if from := crewFrom(ps, s.SystemID, h.Crew, true); from != nil {
			from.Population -= float64(h.Crew)
			ship.Crew = h.Crew
			waits = "its parts. " + fmt.Sprintf("%d people from %s are its crew", h.Crew, from.PlanetName)
		}
		for _, other := range w.players {
			if other == ps {
				w.pushEvent(ps, "success", fmt.Sprintf("Your %s is finished! It waits in %s for %s.", h.Name, w.stars[s.SystemID].Name, waits))
			} else if other.Online && h.Yard.Most == 1 { // there is no larger ship, so everyone hears of it
				w.pushEvent(other, "success", fmt.Sprintf("%s has launched a %s in %s!", ps.Callsign, h.Name, w.stars[s.SystemID].Name))
			} else if other.Online && other.CurrentSystemID == s.SystemID {
				w.pushEvent(other, "success", fmt.Sprintf("%s's %s is finished, beside you in %s.", ps.Callsign, h.Name, w.stars[s.SystemID].Name))
			}
		}
	}
	if done {
		ps.Player.Sites = slices.DeleteFunc(slices.Clone(ps.Player.Sites), func(s catalog.Site) bool { return s.Stage >= len(yardStages) })
		w.savePlayerLocked(context.Background(), ps)
	}
}

// crewFrom is the pilot's largest colony in a system that can spare a crew, or nil. `berth` asks for one with an Orbital Berth.
func crewFrom(ps *PlayerSession, sysID string, need int, berth bool) (from *catalog.OutpostState) {
	for i := range ps.Outposts {
		o := &ps.Outposts[i]
		if o.SystemID == sysID && o.Population >= float64(2*need) && (from == nil || o.Population > from.Population) && (!berth || o.Project.Works().Yard > 0) {
			from = o
		}
	}
	return from
}

// crewShipLocked fills a ship's bunks, for credits or with people from the pilot's own colony in the system.
func (w *World) crewShipLocked(ps *PlayerSession, s *catalog.Ship, colony bool) *CmdError {
	h := catalog.Hulls[s.Chassis]
	need := h.Crew - s.Crew
	if need <= 0 {
		return &CmdError{Code: "INVALID_STATE", Message: "Its crew is complete."}
	}
	if err := w.reachLocked(ps, s); err != nil {
		return err
	}
	if colony {
		from := crewFrom(ps, ps.CurrentSystemID, need, false)
		if from == nil {
			return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("You need a colony in this system with at least %d people.", 2*need)}
		}
		from.Population -= float64(need)
		w.pushEvent(ps, "success", fmt.Sprintf("%d people from %s are the crew of your %s.", need, from.PlanetName, h.Name))
	} else {
		cost := int64(need * crewPrice)
		if ps.Player.Credits < cost {
			return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("Its crew of %d costs %d cr.", need, cost)}
		}
		ps.Player.Credits -= cost
		w.recordLedger(context.Background(), "hire_crew", moveEntries("player:"+ps.ID, "npc:crew", "credits", cost))
		w.pushEvent(ps, "success", fmt.Sprintf("Hired %d for your %s.", need, h.Name))
	}
	s.Crew = h.Crew
	return nil
}

// crippleLocked is what losing a heavy ship means. The ship stays, and its pilot gets away in the ship from its hangar,
// or wakes at Cradle in their Vesper.
func (w *World) crippleLocked(ps *PlayerSession, source string) {
	p := &ps.Player
	from, name := p.Flown(), catalog.Hulls[p.HullID].Name
	from.Place = &catalog.ShipPlace{SystemID: ps.CurrentSystemID, X: p.X, Y: p.Y, Angle: p.Angle, Cargo: map[catalog.ResourceID]int{}}
	from.Crippled, from.Damage, from.Tuning = true, 1-repairedHull, p.Tuning
	stowPolicy(p, from)
	to, fuel := p.ShipOf(catalog.HullVesper), p.Fuel
	boat := (*catalog.Ship)(nil)
	for _, id := range slices.Backward(from.Carries) { // the others stay in its hangar
		if s := p.ShipByID(id); s != nil && (boat == nil || boat.Away && !s.Away) {
			boat = s
		}
	}
	fetched := boat != nil && boat.Away // the crew leaves the planet to fetch their pilot, if there is no other ship
	if boat != nil {
		to = boat
	}
	leaveHangar(p, to.ID)
	left := 1 - to.Damage
	p.ShipID, p.Tuning, to.Tuning, to.Damage = to.ID, to.Tuning, nil, 0
	if p.Tuning == nil {
		p.Tuning = map[string]string{}
	}
	takePolicy(p, to)
	syncOwned(p)
	p.Unpaid, p.WageDue = false, 0
	where := w.stars[ps.CurrentSystemID].Name
	if boat != nil {
		outOfFight(ps)
		stats := w.computeStats(ps)
		p.Hull, p.Shield, p.Fuel = left*stats.MaxHull, stats.MaxShield, min(fuel, stats.MaxFuel)
		w.pushEvent(ps, "danger", fmt.Sprintf("Your %s is crippled (%s). You got away in your %s. It waits here until you repair it.", name, source, catalog.Hulls[to.Chassis].Name))
		if fetched {
			w.pushEvent(ps, "info", "Your crew broke off their trip to fetch you.")
			w.bringCrewHomeLocked(ps, 0)
			return
		}
		w.meetCrewLocked(ps) // their ship is gone, but the pilot is not
		return
	}
	w.wakeAtHomeLocked(ps)
	w.pushEvent(ps, "danger", fmt.Sprintf("Your %s is crippled in %s (%s). It waits there until you repair it. You are in your %s at Cradle.", name, where, source, catalog.Hulls[to.Chassis].Name))
}

// repairGoods is what it takes to get a crippled ship going. That is never ore, as Neutronium takes a journey to find.
func repairGoods(chassis catalog.HullID) map[catalog.ResourceID]int {
	out := map[catalog.ResourceID]int{}
	for rid, n := range catalog.Hulls[chassis].Yard.Goods {
		if k := int(math.Round(float64(n) * repairShare)); k > 0 && catalog.Resources[rid].Group != "ore" {
			out[rid] = k
		}
	}
	return out
}

func (w *World) repairShipLocked(ps *PlayerSession, s *catalog.Ship) *CmdError {
	if err := w.reachLocked(ps, s); err != nil {
		return err
	}
	goods, name := repairGoods(s.Chassis), catalog.Hulls[s.Chassis].Name
	for _, rid := range catalog.ResourceOrder {
		if n := goods[rid] - w.pooledLocked(ps, rid, true); n > 0 {
			return &CmdError{Code: "INSUFFICIENT_ORE", Message: fmt.Sprintf("Your %s needs %d more %s from your hold or stores here.", name, n, catalog.Resources[rid].Name)}
		}
	}
	w.recordLedger(context.Background(), yardReason, w.consumePooledLocked(ps, goods, true, yardAccount))
	s.Crippled = false
	if s.Place != nil {
		s.Place.Fuel = max(s.Place.Fuel, s.FuelCapacity()/4)
	}
	w.pushEvent(ps, "success", fmt.Sprintf("Your %s works again, with a quarter of its hull.", name))
	return nil
}

func starsApart(a, b catalog.StarSystemDef) float64 { return math.Hypot(a.X-b.X, a.Y-b.Y) }

// towShipLocked brings a crippled ship to the pilot's nearest Dry Dock or Great Slip, or to Cradle.
func (w *World) towShipLocked(ps *PlayerSession, s *catalog.Ship) *CmdError {
	from := w.stars[s.Place.SystemID]
	home := w.stars[catalog.CoreHomeSystemID]
	cradle := w.ensureSystem(home.ID).State.Stations[0]
	to := catalog.ShipPlace{SystemID: home.ID, StationID: cradle.ID, X: cradle.X, Y: cradle.Y, Fuel: s.Place.Fuel, Cargo: s.Place.Cargo}
	dist := math.Inf(1)
	for i := range w.sharedStructures {
		st := &w.sharedStructures[i]
		if d := starsApart(from, w.stars[st.SystemID]); st.OwnerID == ps.ID && hasYard(st) && d < dist {
			dist, to.SystemID, to.StationID, to.X, to.Y = d, st.SystemID, st.ID, st.X, st.Y
		}
	}
	if math.IsInf(dist, 1) {
		dist = starsApart(from, home)
	}
	if to.StationID == s.Place.StationID {
		return &CmdError{Code: "INVALID_STATE", Message: "It is there already."}
	}
	cost := int64(math.Ceil(float64(catalog.GearValue(string(s.Chassis)))*towShare + dist*towPerLY))
	if ps.Player.Credits < cost {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("The tow costs %d cr.", cost)}
	}
	ps.Player.Credits -= cost
	w.recordLedger(context.Background(), "tow", moveEntries("player:"+ps.ID, "npc:tow", "credits", cost))
	s.Place = &to
	w.pushEvent(ps, "success", fmt.Sprintf("Your %s was towed to %s for %d cr.", catalog.Hulls[s.Chassis].Name, w.stars[to.SystemID].Name, cost))
	return nil
}

// renameYardHelperLocked changes a pilot's name on the ships they helped to build.
func (w *World) renameYardHelperLocked(id, newID, name string) {
	for _, ps := range w.players {
		changed := false
		rename := func(list []catalog.RelayHelper) []catalog.RelayHelper {
			at := slices.IndexFunc(list, func(h catalog.RelayHelper) bool { return h.ID == id })
			if at >= 0 {
				list = slices.Clone(list)
				list[at].ID, list[at].Name, changed = newID, name, true
			}
			return list
		}
		for i := range ps.Player.Sites {
			ps.Player.Sites[i].Helpers = rename(ps.Player.Sites[i].Helpers)
		}
		for i := range ps.Player.Ships {
			ps.Player.Ships[i].Helpers = rename(ps.Player.Ships[i].Helpers)
		}
		if changed && ps.ID != id {
			w.savePlayerLocked(context.Background(), ps)
		}
	}
}

// dispatchYardLocked handles building, crewing and repairing big ships, and reports whether head was one of those commands.
func (w *World) dispatchYardLocked(ps *PlayerSession, head string, raw json.RawMessage) (bool, *CmdError) {
	switch head {
	case "LAY_KEEL", "GIVE_PARTS", "OPEN_SITE", "SCRAP_SITE", "CREW_SHIP", "REPAIR_SHIP", "TOW_SHIP":
	default:
		return false, nil
	}
	var c struct {
		Chassis catalog.HullID `json:"chassis"`
		OwnerID string         `json:"ownerId"`
		SiteID  int            `json:"siteId"`
		ShipID  int            `json:"shipId"`
		Open    bool           `json:"open"`
		Colony  bool           `json:"colony"`
	}
	if json.Unmarshal(raw, &c) != nil || len(c.OwnerID) > maxTargetID {
		return true, &CmdError{Code: "INVALID_INPUT", Message: "Invalid command."}
	}
	switch head {
	case "LAY_KEEL":
		return true, w.layKeelLocked(ps, w.ensureSystem(ps.CurrentSystemID), c.Chassis)
	case "GIVE_PARTS":
		owner := ps
		if c.OwnerID != "" {
			owner = w.players[c.OwnerID]
		}
		return true, w.givePartsLocked(ps, owner, c.SiteID)
	case "SCRAP_SITE":
		return true, w.scrapSiteLocked(ps, c.SiteID)
	case "OPEN_SITE":
		s := siteOf(ps, c.SiteID)
		if s == nil {
			return true, &CmdError{Code: "INVALID_INPUT", Message: "Nothing is being built there."}
		}
		s.Open = c.Open
		return true, nil
	}
	s := ps.Player.ShipByID(c.ShipID)
	if s == nil || !catalog.Hulls[s.Chassis].Heavy {
		return true, &CmdError{Code: "INVALID_INPUT", Message: "Ship not owned."}
	}
	if head == "CREW_SHIP" {
		return true, w.crewShipLocked(ps, s, c.Colony)
	}
	if !s.Crippled || s.Place == nil || ps.Player.JumpTransit != nil {
		return true, &CmdError{Code: "INVALID_STATE", Message: "That ship can't be repaired now."}
	}
	if head == "TOW_SHIP" {
		return true, w.towShipLocked(ps, s)
	}
	return true, w.repairShipLocked(ps, s)
}
