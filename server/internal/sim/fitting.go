package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
)

// A pilot's ships and what is fitted to them. docs/plans/shipyard.md explains the choices made.

const (
	placeMount = "mount"
	placeBay   = "bay"
)

// partPlace is a place on a ship: a core slot by its name, or a numbered mount or bay.
type partPlace struct {
	Slot  string `json:"slot"`
	Index int    `json:"index"`
}

// shipLayout is what should be in every place of a ship.
type shipLayout struct {
	Core   map[catalog.ModuleSlot]string `json:"core"`
	Mounts []string                      `json:"mounts"`
	Bays   []string                      `json:"bays"`
}

func newShip(id int, chassis catalog.HullID) catalog.Ship {
	h := catalog.Hulls[chassis]
	return catalog.Ship{ID: id, Chassis: chassis, Core: map[catalog.ModuleSlot]string{}, Mounts: make([]string, h.Mounts), Bays: make([]string, h.Bays)}
}

// addShip gives the pilot a ship without parts.
func addShip(p *catalog.PlayerState, chassis catalog.HullID) int {
	p.NextShipID++
	p.Ships = append(p.Ships, newShip(p.NextShipID, chassis))
	syncOwned(p)
	return p.NextShipID
}

func hangarFull() *CmdError {
	return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("Your hangar is full. You can own %d ships.", catalog.Rules.Fitting.MaxShips)}
}

// loadShips makes a pilot's ships fit the catalog, and builds them from saves that had one set of modules
// for all hulls. A new pilot gets the free ship.
func loadShips(p *catalog.PlayerState) {
	if p.Parts == nil {
		p.Parts = map[string]int{}
	}
	if p.Tuning == nil {
		p.Tuning = map[string]string{}
	}
	if len(p.Ships) == 0 {
		if _, ok := catalog.Hulls[p.HullID]; !ok {
			p.HullID = catalog.HullVesper
		}
		shipsFromModules(p)
	}
	for i := range p.Ships {
		s := &p.Ships[i]
		h := catalog.Hulls[s.Chassis]
		if s.Core == nil {
			s.Core = map[catalog.ModuleSlot]string{}
		}
		s.Mounts, s.Bays = resized(p, s.Mounts, h.Mounts), resized(p, s.Bays, h.Bays)
		p.NextShipID = max(p.NextShipID, s.ID)
	}
	if p.ShipOf(catalog.HullVesper) == nil {
		p.NextShipID++
		p.Ships = append(p.Ships, newShip(p.NextShipID, catalog.HullVesper))
	}
	if p.Builds == nil {
		p.Builds = []catalog.Build{} // never null for the client
	}
	// A build from another version stays only if its parts still go there.
	p.Builds = slices.DeleteFunc(p.Builds, func(b catalog.Build) bool {
		_, err := layoutFor(0, b.Chassis, shipLayout{Core: b.Core, Mounts: b.Mounts, Bays: b.Bays})
		return catalog.Hulls[b.Chassis].MaxHull == 0 || err != nil
	})
	// A ship of a chassis this version does not know, from a newer one, stays parked until it does.
	if ship := p.Flown(); ship == nil || catalog.Hulls[ship.Chassis].MaxHull == 0 {
		vesper := p.ShipOf(catalog.HullVesper)
		if ship != nil {
			stowPolicy(p, ship)
			takePolicy(p, vesper)
		}
		p.ShipID = vesper.ID
	}
	if p.ClaimWaits == nil {
		p.ClaimWaits = map[catalog.HullID]float64{} // a wait from then ends, as the save does not say for which ship
		assignPolicy(p)
	}
	syncOwned(p)
}

// assignPolicy is for saves in which a pilot had one policy for all ships. It stays with the ship being flown if
// that is worth what was insured. Otherwise it goes to the ship worth closest to that, or to the dearest if the
// policy is so old that it gives back the whole ship.
func assignPolicy(p *catalog.PlayerState) {
	if p.InsuranceTier == "" || p.InsuranceTier == catalog.InsuranceNone {
		return
	}
	misses := func(s *catalog.Ship) int64 {
		if p.InsuredFor == 0 {
			return -s.Value()
		}
		return max(s.Value()-p.InsuredFor, p.InsuredFor-s.Value())
	}
	flown := p.Flown()
	if flown.Value() >= max(p.InsuredFor, 1) {
		return
	}
	best := flown
	for i := range p.Ships {
		if s := &p.Ships[i]; catalog.Hulls[s.Chassis].MaxHull > 0 && misses(s) < misses(best) {
			best = s
		}
	}
	if best != flown {
		stowPolicy(p, best)
		p.InsuranceTier, p.InsuredFor = catalog.InsuranceNone, 0
	}
}

// stowPolicy leaves the policy of the flown ship with that ship while it is parked, and takePolicy gets it back.
func stowPolicy(p *catalog.PlayerState, s *catalog.Ship) {
	s.InsuranceTier, s.InsuredFor = p.InsuranceTier, p.InsuredFor
	if s.InsuranceTier == catalog.InsuranceNone {
		s.InsuranceTier = ""
	}
}

func takePolicy(p *catalog.PlayerState, s *catalog.Ship) {
	p.InsuranceTier, p.InsuredFor = s.InsuranceTier, s.InsuredFor
	if p.InsuranceTier == "" {
		p.InsuranceTier = catalog.InsuranceNone
	}
	s.InsuranceTier, s.InsuredFor = "", 0
}

// resized gives a ship as many places as its chassis has. Parts without a place become spares.
func resized(p *catalog.PlayerState, places []string, n int) []string {
	for _, id := range places[min(n, len(places)):] {
		addSpare(p, id)
	}
	out := make([]string, n)
	copy(out, places)
	return out
}

// shipsFromModules is for saves from before ships had slots. The ship flown gets the modules that were
// fitted, and the rest become spares.
func shipsFromModules(p *catalog.PlayerState) {
	bought := func(id string) bool { _, ok := catalog.Modules[id]; return ok && !catalog.IsStarter(id) }
	for _, id := range p.OwnedModules {
		if m := catalog.Modules[id]; bought(id) && id != p.Equipped[m.Slot] {
			p.Parts[id] = 1
		}
	}
	hulls := p.OwnedHulls
	if !slices.Contains(hulls, p.HullID) {
		hulls = append(slices.Clone(hulls), p.HullID)
	}
	for _, id := range hulls {
		if _, ok := catalog.Hulls[id]; !ok || p.ShipOf(id) != nil {
			continue
		}
		p.NextShipID++
		s := newShip(p.NextShipID, id)
		if id == p.HullID {
			p.ShipID = s.ID
			for _, slot := range catalog.CoreSlots {
				if bought(p.Equipped[slot]) {
					s.Core[slot] = p.Equipped[slot]
				}
			}
			for i, slot := range []catalog.ModuleSlot{catalog.SlotWeapon, catalog.SlotMining} {
				if i < len(s.Mounts) && bought(p.Equipped[slot]) {
					s.Mounts[i] = p.Equipped[slot]
				}
			}
			if bought(p.Equipped[catalog.SlotTank]) {
				s.Bays[0] = p.Equipped[catalog.SlotTank]
			}
		}
		p.Ships = append(p.Ships, s)
	}
}

// syncOwned fills in the fields that clients from before slots read. Call it after any change to ships or spares.
func syncOwned(p *catalog.PlayerState) {
	ship := p.Flown()
	p.HullID, p.OwnedHulls = ship.Chassis, []catalog.HullID{}
	p.ClaimWaitSec = p.ClaimWaits[ship.Chassis]
	owned := map[string]bool{}
	for id, n := range p.Parts {
		owned[id] = n > 0
	}
	for i := range p.Ships {
		if s := &p.Ships[i]; catalog.Hulls[s.Chassis].MaxHull > 0 && !slices.Contains(p.OwnedHulls, s.Chassis) {
			p.OwnedHulls = append(p.OwnedHulls, s.Chassis)
		}
		for _, id := range p.Ships[i].Fitted() {
			owned[id] = true
		}
	}
	p.OwnedModules = []string{}
	for _, id := range catalog.ModuleOrder {
		if owned[id] || catalog.IsStarter(id) {
			p.OwnedModules = append(p.OwnedModules, id)
		}
	}
	p.Equipped = map[catalog.ModuleSlot]string{}
	for _, slot := range catalog.SlotOrder {
		p.Equipped[slot] = catalog.StarterModule(slot)
		if at := firstOf(ship, slot); at != nil && *partAt(ship, *at) != "" {
			p.Equipped[slot] = *partAt(ship, *at)
		}
	}
}

func addSpare(p *catalog.PlayerState, id string) {
	if id != "" {
		p.Parts[id]++
	}
}

func takeSpare(p *catalog.PlayerState, id string) bool {
	if p.Parts[id] < 1 {
		return false
	}
	if p.Parts[id]--; p.Parts[id] == 0 {
		delete(p.Parts, id)
	}
	return true
}

// keepsParts says whether a ship's parts stay with it while another is fitted: it was left somewhere, is in the hangar of one
// that was, or is the big ship in flight around the one that is fitted.
func keepsParts(p *catalog.PlayerState, s *catalog.Ship) bool {
	c := carrierOf(p, s.ID)
	return s.Place != nil || c != nil && c.Place != nil || p.DockedStationID == nil && catalog.Hulls[s.Chassis].Heavy
}

// takePart takes a part from the spares, or else out of another ship than the one given.
func takePart(p *catalog.PlayerState, id string, not int) bool {
	if takeSpare(p, id) {
		return true
	}
	for i := range p.Ships {
		if s := &p.Ships[i]; s.ID != not && !keepsParts(p, s) && removePart(s, id) {
			return true
		}
	}
	return false
}

// hasOther says whether takePart would find one.
func hasOther(p *catalog.PlayerState, id string, not int) bool {
	return p.Parts[id] > 0 || slices.ContainsFunc(p.Ships, func(s catalog.Ship) bool {
		return s.ID != not && !keepsParts(p, &s) && slices.Contains(s.Fitted(), id)
	})
}

func removePart(s *catalog.Ship, id string) bool {
	for _, slot := range catalog.CoreSlots {
		if s.Core[slot] == id {
			delete(s.Core, slot)
			return true
		}
	}
	for _, places := range [][]string{s.Mounts, s.Bays} {
		if i := slices.Index(places, id); i >= 0 {
			places[i] = ""
			return true
		}
	}
	return false
}

// partAt reads a place on a ship, or returns nil if the ship has no such place.
func partAt(s *catalog.Ship, at partPlace) *string {
	places := s.Mounts
	switch at.Slot {
	case placeMount:
	case placeBay:
		places = s.Bays
	default:
		if !slices.Contains(catalog.CoreSlots, catalog.ModuleSlot(at.Slot)) {
			return nil
		}
		id := s.Core[catalog.ModuleSlot(at.Slot)]
		return &id
	}
	if at.Index < 0 || at.Index >= len(places) {
		return nil
	}
	return &places[at.Index]
}

func setPart(s *catalog.Ship, at partPlace, id string) {
	if at.Slot == placeMount || at.Slot == placeBay {
		*partAt(s, at) = id
	} else if id == "" {
		delete(s.Core, catalog.ModuleSlot(at.Slot))
	} else {
		s.Core[catalog.ModuleSlot(at.Slot)] = id
	}
}

// kindOfPlace is where a module goes.
func kindOfPlace(slot catalog.ModuleSlot) string {
	switch slot {
	case catalog.SlotWeapon, catalog.SlotMining:
		return placeMount
	case catalog.SlotTank, catalog.SlotHold, catalog.SlotArmour, catalog.SlotBooster, catalog.SlotThrusters, catalog.SlotWard:
		return placeBay
	}
	return string(slot)
}

// fitsHeavy says whether a heavy ship can carry a module. Scanners and wards are the same for every ship.
func fitsHeavy(m catalog.ModuleDef) bool {
	return m.Heavy || catalog.IsStarter(m.ID) || m.Slot == catalog.SlotScanner || m.Slot == catalog.SlotWard
}

// firstOf is the place of a ship's first module of a kind, else the first empty place for one, else nil.
func firstOf(s *catalog.Ship, slot catalog.ModuleSlot) *partPlace {
	kind := kindOfPlace(slot)
	if kind == string(slot) {
		return &partPlace{Slot: kind}
	}
	places := s.Mounts
	if kind == placeBay {
		places = s.Bays
	}
	i := slices.IndexFunc(places, func(id string) bool { return catalog.Modules[id].Slot == slot })
	if i < 0 {
		i = slices.Index(places, "")
	}
	if i < 0 {
		return nil
	}
	return &partPlace{Slot: kind, Index: i}
}

// checkPlace says why a module cannot go in a place, or nil.
func checkPlace(s *catalog.Ship, at partPlace, m catalog.ModuleDef) *CmdError {
	if partAt(s, at) == nil {
		return &CmdError{Code: "INVALID_INPUT", Message: "This ship has no such slot."}
	}
	if heavy := catalog.Hulls[s.Chassis].Heavy; heavy && !fitsHeavy(m) {
		return &CmdError{Code: "INVALID_INPUT", Message: fmt.Sprintf("The %s is too small for this ship. It takes heavy parts.", m.Name)}
	} else if m.Heavy && !heavy {
		return &CmdError{Code: "INVALID_INPUT", Message: fmt.Sprintf("The %s is too big for this ship.", m.Name)}
	}
	if kindOfPlace(m.Slot) != at.Slot {
		return &CmdError{Code: "INVALID_INPUT", Message: fmt.Sprintf("The %s does not fit there.", m.Name)}
	}
	return nil
}

// fitInPlaceOf puts a spare module where the flown ship's first of its kind is, and reports whether there was a place.
func fitInPlaceOf(p *catalog.PlayerState, m catalog.ModuleDef) bool {
	ship := p.Flown()
	at := firstOf(ship, m.Slot)
	if at == nil || !takeSpare(p, m.ID) {
		return false
	}
	addSpare(p, *partAt(ship, *at))
	setPart(ship, *at, m.ID)
	return true
}

// parkedHold is the room for goods on a ship that waits somewhere.
func parkedHold(s *catalog.Ship) float64 { return wholeHold(s, s.Tuning) }

// wholeHold is the room on a ship, with that which passengers take. The tuning of the ship that is flown is in
// PlayerState.
func wholeHold(s *catalog.Ship, tuning map[string]string) float64 {
	return math.Round((catalog.Hulls[s.Chassis].CargoCapacity + s.BayEffects().Cargo) * tuneBy(tuning, "cargo"))
}

// passengersFitErr says why a ship with this hold is too small for a pilot's passengers, or nil.
func passengersFitErr(ps *PlayerSession, hold float64) *CmdError {
	if room := passengerRoom(ps); room > hold+1e-9 {
		return &CmdError{Code: "CARGO_FULL", Message: fmt.Sprintf("Your passengers need %.0f m³, and that hold has %.0f m³. Take them where they want to go first.", room, hold)}
	}
	return nil
}

// refitLocked changes a pilot's ships and spares, and then brings the rest in line. Everything is put back
// and refused if the cargo no longer fits in the hold. The hull keeps its share of damage.
func (w *World) refitLocked(ps *PlayerSession, change func()) *CmdError {
	p := &ps.Player
	was, flown, tuning := w.computeStats(ps), p.ShipID, maps.Clone(p.Tuning)
	ships, parts := slices.Clone(p.Ships), maps.Clone(p.Parts)
	tier, insured := p.InsuranceTier, p.InsuredFor
	for i := range ships {
		s := &ships[i]
		s.Carries = slices.Clone(s.Carries)
		s.Core, s.Mounts, s.Bays, s.Tuning = maps.Clone(s.Core), slices.Clone(s.Mounts), slices.Clone(s.Bays), maps.Clone(s.Tuning)
	}
	before := wholeHold(p.Flown(), p.Tuning)
	change()
	now := w.computeStats(ps)
	if hold := wholeHold(p.Flown(), p.Tuning); hold < before || p.ShipID != flown {
		if err := passengersFitErr(ps, hold); err != nil {
			p.Ships, p.Parts, p.ShipID, p.Tuning = ships, parts, flown, tuning
			p.InsuranceTier, p.InsuredFor = tier, insured
			return err
		}
	}
	if hold := now.CargoCapacity; modular.ComputeStorageVolume(p.Cargo) > hold+1e-9 && (hold < was.CargoCapacity || p.ShipID != flown) {
		p.Ships, p.Parts, p.ShipID, p.Tuning = ships, parts, flown, tuning
		p.InsuranceTier, p.InsuredFor = tier, insured
		return &CmdError{Code: "CARGO_FULL", Message: fmt.Sprintf("Empty your hold to %.0f m³ first.", hold)}
	}
	for i := range p.Ships {
		s := &p.Ships[i]
		if s.Place == nil {
			continue
		}
		hold := parkedHold(s)
		if modular.ComputeStorageVolume(s.Place.Cargo) > hold+1e-9 && (ships[i].Place == nil || hold < parkedHold(&ships[i])) {
			p.Ships, p.Parts, p.ShipID, p.Tuning = ships, parts, flown, tuning
			p.InsuranceTier, p.InsuredFor = tier, insured
			return &CmdError{Code: "CARGO_FULL", Message: fmt.Sprintf("The goods aboard your %s would not fit any more. Empty its hold to %.0f m³ first.", catalog.Hulls[s.Chassis].Name, hold)}
		}
	}
	syncOwned(p)
	if now.HazardRating > was.HazardRating && now.HazardRating > 3 {
		where := "the outer arms, past 350 LY"
		if now.HazardRating > 4 {
			where = "the far reaches, past 1,000 LY, and everywhere else"
		}
		w.pushEvent(ps, "success", fmt.Sprintf("Hazard rating %d. Your ship can now live in %s.", now.HazardRating, where))
	}
	if now.MaxHull != was.MaxHull {
		p.Hull *= now.MaxHull / was.MaxHull
	}
	if p.DockedStationID != nil || p.ShipID != flown {
		p.Shield = now.MaxShield
	}
	p.Shield, p.Fuel = math.Min(p.Shield, now.MaxShield), math.Min(p.Fuel, now.MaxFuel)
	return nil
}

// boardShipLocked moves the pilot into another ship. Each ship keeps its own damage and insurance. With bring, the parts and
// tuning come along, what was on the other ship is taken off, and what finds no place becomes a spare.
func (w *World) boardShipLocked(ps *PlayerSession, id int, bring bool) *CmdError {
	return w.boardMakingRoomLocked(ps, id, bring, ps.Player.ShipID)
}

// boardMakingRoomLocked also takes a ship out of the hangar of the other one, if the one the pilot comes in finds no room there.
func (w *World) boardMakingRoomLocked(ps *PlayerSession, id int, bring bool, out int) *CmdError {
	p := &ps.Player
	from, to := p.Flown(), p.ShipByID(id)
	if to == nil || catalog.Hulls[to.Chassis].MaxHull == 0 {
		return &CmdError{Code: "FORBIDDEN", Message: "Ship not owned."}
	}
	if from == to {
		return nil
	}
	if err := awayErr(to); err != nil {
		return err
	}
	if err := w.reachLocked(ps, to); err != nil {
		return err
	}
	comesIn := catalog.Hulls[to.Chassis].Hangar > 0 && !catalog.Hulls[from.Chassis].Heavy
	if name := catalog.Hulls[to.Chassis].Name; to.Crippled {
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("Your %s is crippled. Repair it first.", name)}
	} else if to.Crew < catalog.Hulls[to.Chassis].Crew {
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("Your %s needs its crew first.", name)}
	}
	if comesIn {
		if err := roomInHangar(p, to, from.ID, out); err != nil {
			return err
		}
	}
	cargo, fuel, at := p.Cargo, p.Fuel, to.Place
	place := w.partWaysLocked(ps, from, to)
	if place != nil && ps.inCombat() && w.stars[ps.CurrentSystemID].Security != catalog.SecurityCore {
		place.Fight = &catalog.ShipFight{Left: combatTimeoutSec, Shield: p.Shield, MaxHull: w.computeStats(ps).MaxHull}
	}
	// Their parts don't fit each other, so each keeps its own.
	bring = bring && catalog.Hulls[from.Chassis].Heavy == catalog.Hulls[to.Chassis].Heavy
	damage, left, spared := 1-p.Hull/w.computeStats(ps).MaxHull, 1-to.Damage, 0
	if err := w.refitLocked(ps, func() {
		tuning := to.Tuning
		if bring {
			spared = moveParts(p, from, to)
			tuning, from.Tuning = p.Tuning, tuning
		} else {
			from.Tuning = p.Tuning
		}
		if tuning == nil {
			tuning = map[string]string{}
		}
		stowPolicy(p, from)
		takePolicy(p, to)
		p.ShipID, p.Tuning = to.ID, tuning
		from.Damage, to.Tuning, to.Damage = damage, nil, 0
		from.Place, to.Place = place, nil
		leaveHangar(p, to.ID)
		if comesIn {
			enterHangar(p, to, from.ID, out)
		}
	}); err != nil {
		p.Cargo, p.Fuel = cargo, fuel
		return err
	}
	p.Hull = left * w.computeStats(ps).MaxHull
	if at != nil && at.Fight != nil { // whoever wakes aboard takes the helm in the middle of it
		p.Shield = math.Min(p.Shield, at.Fight.Shield)
	}
	if at != nil && w.stars[at.SystemID].ID != "" {
		p.X, p.Y, p.VX, p.VY, p.Angle, p.DockedStationID = at.X, at.Y, 0, 0, at.Angle, nil
		if at.StationID != "" && w.berthLocked(ps.ID, at.SystemID, at.StationID) {
			p.DockedStationID = &at.StationID
		}
	}
	p.Order = catalog.ShipOrder{Type: "IDLE"} // it may be one that the other ship cannot carry out, like mining
	standDown(p)
	if p.JumpSpool != nil { // it was charged for the other ship's drive and tank
		p.JumpSpool = nil
		w.pushEvent(ps, "info", "Jump called off, as you changed ships.")
	}
	if spared > 0 {
		w.pushEvent(ps, "info", fmt.Sprintf("%s has fewer slots. %d of your parts went to your spares.", catalog.Hulls[to.Chassis].Name, spared))
	}
	return nil
}

// moveParts fits what is on one ship to another, and returns how many parts found no place and became spares.
func moveParts(p *catalog.PlayerState, from, to *catalog.Ship) (left int) {
	for _, id := range to.Fitted() {
		addSpare(p, id)
	}
	old := *from
	for _, s := range []*catalog.Ship{from, to} {
		empty := newShip(s.ID, s.Chassis)
		s.Core, s.Mounts, s.Bays = empty.Core, empty.Mounts, empty.Bays
	}
	for _, slot := range catalog.CoreSlots {
		if id := old.Core[slot]; id != "" {
			to.Core[slot] = id
		}
	}
	// If the other ship has fewer places, the best part of each kind goes first, weapons before others.
	fit := func(parts, places []string) {
		parts = slices.DeleteFunc(slices.Clone(parts), func(id string) bool { return id == "" })
		if len(parts) > len(places) {
			tier := func(id string) int { return catalog.Modules[id].Tier }
			slices.SortStableFunc(parts, func(a, b string) int { return tier(b) - tier(a) })
			first := map[catalog.ModuleSlot]int{}
			for i := len(parts) - 1; i >= 0; i-- {
				first[catalog.Modules[parts[i]].Slot] = i
			}
			var order, rest []string
			for i, id := range parts {
				if slot := catalog.Modules[id].Slot; first[slot] != i {
					rest = append(rest, id)
				} else if slot == catalog.SlotWeapon {
					order = slices.Insert(order, 0, id)
				} else {
					order = append(order, id)
				}
			}
			parts = append(order, rest...)
		}
		for i, id := range parts {
			if i < len(places) {
				places[i] = id
			} else {
				addSpare(p, id)
				left++
			}
		}
	}
	fit(old.Mounts, to.Mounts)
	fit(old.Bays, to.Bays)
	return left
}

func (w *World) dispatchFittingLocked(ps *PlayerSession, inst *SystemInstance, head string, raw json.RawMessage) *CmdError {
	var c struct {
		ModuleID   string         `json:"moduleId"`
		PartID     string         `json:"partId"`
		HullID     catalog.HullID `json:"hullId"`
		ShipID     int            `json:"shipId"`
		BringParts bool           `json:"bringParts"`
		Out        int            `json:"out"`
		Another    bool           `json:"another"`
		Name       string         `json:"name"`
		Chassis    catalog.HullID `json:"chassis"`
		shipLayout
		Buy bool `json:"buy"`
		partPlace
	}
	if json.Unmarshal(raw, &c) != nil {
		return &CmdError{Code: "INVALID_INPUT", Message: "Invalid fitting command."}
	}
	p := &ps.Player
	if c.ShipID != 0 {
		if err := awayErr(p.ShipByID(c.ShipID)); err != nil {
			return err
		}
	}
	switch head {
	case "SAVE_BUILD":
		return saveBuild(p, c.Name, c.Chassis, c.shipLayout)
	case "DELETE_BUILD":
		at := buildAt(p, c.Chassis, c.Name)
		if at < 0 {
			return &CmdError{Code: "INVALID_INPUT", Message: "You have no such build."}
		}
		p.Builds = slices.Delete(slices.Clone(p.Builds), at, at+1)
		return nil
	case "BUY_MODULE", "EQUIP_MODULE":
		if !w.hasDockedMarket(ps, inst) {
			return &CmdError{Code: "NOT_DOCKED", Message: "Dock at an Exchange to change modules."}
		}
		m, ok := catalog.Modules[c.ModuleID]
		if !ok {
			return &CmdError{Code: "INVALID_INPUT", Message: "Unknown module."}
		}
		if head == "EQUIP_MODULE" || (c.Slot == "" && containsStr(p.OwnedModules, m.ID)) {
			return w.equipModuleLocked(ps, m)
		}
		return w.buyModuleLocked(ps, m, c.partPlace)
	case "FIT_PART":
		if !w.hasDockedMarket(ps, inst) && !w.hasDockedShipyard(ps, inst) && !w.refitsAboardLocked(ps, c.ShipID) {
			return &CmdError{Code: "NOT_DOCKED", Message: "Dock at an Exchange or a shipyard to change parts."}
		}
		return w.fitPartLocked(ps, c.ShipID, c.partPlace, c.PartID)
	case "FIT_LAYOUT":
		market := w.hasDockedMarket(ps, inst)
		if !market && !w.hasDockedShipyard(ps, inst) && !w.refitsAboardLocked(ps, c.ShipID) {
			return &CmdError{Code: "NOT_DOCKED", Message: "Dock at an Exchange or a shipyard to change parts."}
		}
		if c.Buy && !market {
			return &CmdError{Code: "NOT_DOCKED", Message: "Dock at an Exchange to buy parts."}
		}
		return w.fitLayoutLocked(ps, c.ShipID, c.shipLayout, c.Buy)
	}
	// A heavy ship is boarded where it is, with or without a shipyard.
	if s := p.ShipByID(c.ShipID); head == "BOARD_SHIP" && s != nil && (s.Place != nil || slices.Contains(p.Flown().Carries, s.ID)) {
		if ps.CombatLeft > 0 && p.DockedStationID == nil && s.Place != nil { // but into a ship from the hangar they can get away
			return &CmdError{Code: "FORBIDDEN", Message: "Not in a fight."}
		}
		if s.Place != nil && s.Place.Fight != nil {
			return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("Your %s is still under attack.", catalog.Hulls[s.Chassis].Name)}
		}
		return w.boardMakingRoomLocked(ps, c.ShipID, false, c.Out)
	}
	if !w.hasDockedShipyard(ps, inst) {
		return &CmdError{Code: "NOT_DOCKED", Message: "Dock at a Shipyard."}
	}
	if head == "STOW_SHIP" {
		return w.stowShipLocked(ps, c.ShipID, c.Out)
	}
	if head == "BOARD_SHIP" {
		return w.boardMakingRoomLocked(ps, c.ShipID, c.BringParts, c.Out)
	}
	h, ok := catalog.Hulls[c.HullID]
	if !ok {
		return &CmdError{Code: "INVALID_INPUT", Message: "Unknown hull."}
	}
	if own := p.ShipOf(h.ID); own != nil && !c.Another {
		if p.HullID == h.ID {
			own = p.Flown()
		}
		return w.boardShipLocked(ps, own.ID, true)
	}
	if head == "EQUIP_HULL" {
		return &CmdError{Code: "FORBIDDEN", Message: "Hull not owned."}
	}
	return w.buyHullLocked(ps, h, !c.Another)
}

func buildAt(p *catalog.PlayerState, chassis catalog.HullID, name string) int {
	return slices.IndexFunc(p.Builds, func(b catalog.Build) bool { return b.Chassis == chassis && b.Name == name })
}

// saveBuild keeps a layout under a name, in place of the one that has it. The pilot need not own its parts.
func saveBuild(p *catalog.PlayerState, name string, chassis catalog.HullID, want shipLayout) *CmdError {
	rules := catalog.Rules.Fitting
	name = strings.Join(strings.Fields(name), " ")
	if n := utf8.RuneCountInString(name); n == 0 || n > rules.MaxBuildName || strings.ContainsFunc(name, unicode.IsControl) {
		return &CmdError{Code: "INVALID_INPUT", Message: fmt.Sprintf("Give it a name of up to %d characters.", rules.MaxBuildName)}
	}
	if catalog.Hulls[chassis].MaxHull == 0 {
		return &CmdError{Code: "INVALID_INPUT", Message: "Unknown hull."}
	}
	s, err := layoutFor(0, chassis, want)
	if err != nil {
		return err
	}
	b := catalog.Build{Name: name, Chassis: chassis, Core: s.Core, Mounts: s.Mounts, Bays: s.Bays}
	builds := slices.Clone(p.Builds)
	if at := buildAt(p, chassis, name); at >= 0 {
		builds[at] = b
	} else {
		same := 0
		for _, b := range builds {
			if b.Chassis == chassis {
				same++
			}
		}
		if same >= rules.MaxBuilds {
			return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("You can save %d builds for each kind of ship. Delete one first.", rules.MaxBuilds)}
		}
		builds = append(builds, b)
	}
	p.Builds = builds
	return nil
}

// equipModuleLocked swaps an owned module for the first of its kind on the ship flown.
func (w *World) equipModuleLocked(ps *PlayerSession, m catalog.ModuleDef) *CmdError {
	p, ship := &ps.Player, ps.Player.Flown()
	if !containsStr(p.OwnedModules, m.ID) {
		return &CmdError{Code: "INVALID_INPUT", Message: "Module not owned."}
	}
	at := firstOf(ship, m.Slot)
	if at == nil {
		if catalog.IsStarter(m.ID) {
			return nil
		}
		return &CmdError{Code: "FORBIDDEN", Message: "Every slot for it is taken. Take a part off first."}
	}
	if !catalog.IsStarter(m.ID) && slices.Contains(ship.Fitted(), m.ID) {
		return nil
	}
	return w.fitPartLocked(ps, ship.ID, *at, m.ID)
}

// fitPartLocked puts an owned part in a place, and what was there with the spares. No part, or a starter
// module, leaves the place empty.
func (w *World) fitPartLocked(ps *PlayerSession, shipID int, at partPlace, id string) *CmdError {
	p, ship := &ps.Player, ps.Player.ShipByID(shipID)
	if ship == nil {
		return &CmdError{Code: "FORBIDDEN", Message: "Ship not owned."}
	}
	if err := w.reachLocked(ps, ship); err != nil {
		return err
	}
	old := partAt(ship, at)
	if old == nil {
		return &CmdError{Code: "INVALID_INPUT", Message: "This ship has no such slot."}
	}
	was := *old
	if id != "" {
		m, ok := catalog.Modules[id]
		if !ok {
			return &CmdError{Code: "INVALID_INPUT", Message: "Unknown module."}
		}
		if err := checkPlace(ship, at, m); err != nil {
			return err
		}
		if catalog.IsStarter(id) {
			id = ""
		}
	}
	if id == was {
		return nil
	}
	if id != "" && !hasOther(p, id, ship.ID) {
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("You have no spare %s.", catalog.Modules[id].Name)}
	}
	return w.refitLocked(ps, func() {
		if id != "" {
			takePart(p, id, ship.ID)
		}
		addSpare(p, was)
		setPart(ship, at, id)
	})
}

// layoutFor is a ship with every place as asked, or an error if a part does not go there.
func layoutFor(id int, chassis catalog.HullID, want shipLayout) (catalog.Ship, *CmdError) {
	next := newShip(id, chassis)
	if len(want.Mounts) != len(next.Mounts) || len(want.Bays) != len(next.Bays) {
		return next, &CmdError{Code: "INVALID_INPUT", Message: "This ship has other slots."}
	}
	put := func(at partPlace, id string) *CmdError {
		if id == "" {
			return nil
		}
		m, ok := catalog.Modules[id]
		if !ok {
			return &CmdError{Code: "INVALID_INPUT", Message: "Unknown module."}
		}
		if err := checkPlace(&next, at, m); err != nil {
			return err
		}
		if !catalog.IsStarter(id) {
			setPart(&next, at, id)
		}
		return nil
	}
	for slot := range want.Core {
		if !slices.Contains(catalog.CoreSlots, slot) {
			return next, &CmdError{Code: "INVALID_INPUT", Message: "This ship has no such slot."}
		}
	}
	for _, slot := range catalog.CoreSlots {
		if err := put(partPlace{Slot: string(slot)}, want.Core[slot]); err != nil {
			return next, err
		}
	}
	for i, id := range want.Mounts {
		if err := put(partPlace{Slot: placeMount, Index: i}, id); err != nil {
			return next, err
		}
	}
	for i, id := range want.Bays {
		if err := put(partPlace{Slot: placeBay, Index: i}, id); err != nil {
			return next, err
		}
	}
	return next, nil
}

// fitLayoutLocked changes every place of a ship at once, or nothing. Parts come from the ship itself, the spares
// and then the pilot's other ships. With buy, those still missing are bought.
func (w *World) fitLayoutLocked(ps *PlayerSession, shipID int, want shipLayout, buy bool) *CmdError {
	p, ship := &ps.Player, ps.Player.ShipByID(shipID)
	if ship == nil {
		return &CmdError{Code: "FORBIDDEN", Message: "Ship not owned."}
	}
	if err := w.reachLocked(ps, ship); err != nil {
		return err
	}
	next, err := layoutFor(ship.ID, ship.Chassis, want)
	if err != nil {
		return err
	}
	if maps.Equal(next.Core, ship.Core) && slices.Equal(next.Mounts, ship.Mounts) && slices.Equal(next.Bays, ship.Bays) {
		return nil
	}

	have := maps.Clone(p.Parts)
	for i := range p.Ships {
		if s := &p.Ships[i]; s == ship || !keepsParts(p, s) {
			for _, id := range s.Fitted() {
				have[id]++
			}
		}
	}
	missing, cost := []string{}, int64(0)
	for _, id := range next.Fitted() {
		if have[id] > 0 {
			have[id]--
			continue
		}
		m := catalog.Modules[id]
		if !buy {
			return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("You have no spare %s.", m.Name)}
		}
		if m.BuiltOnly || m.From != "" {
			return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("No shop sells the %s.", m.Name)}
		}
		missing = append(missing, id)
		cost += m.Cost
	}
	if p.Credits < cost {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: "Insufficient credits."}
	}

	if err := w.refitLocked(ps, func() {
		for _, id := range slices.Concat(missing, ship.Fitted()) {
			addSpare(p, id)
		}
		for _, id := range next.Fitted() {
			takePart(p, id, ship.ID)
		}
		ship.Core, ship.Mounts, ship.Bays = next.Core, next.Mounts, next.Bays
	}); err != nil {
		return err
	}
	if cost > 0 {
		p.Credits -= cost
		w.recordLedger(context.Background(), "buy_module", moveEntries("player:"+ps.ID, "npc:exchange", "credits", cost))
	}
	for _, id := range missing {
		if catalog.Modules[id].Tier >= 2 {
			ps.MilestonesFlags["m2"] = true
		}
	}
	return nil
}

// buyModuleLocked buys a module and fits it in a place, or in that of the first of its kind.
func (w *World) buyModuleLocked(ps *PlayerSession, m catalog.ModuleDef, at partPlace) *CmdError {
	p, ship := &ps.Player, ps.Player.Flown()
	if at.Slot == "" {
		if first := firstOf(ship, m.Slot); first != nil {
			at = *first
		} else {
			return &CmdError{Code: "FORBIDDEN", Message: "Every slot for it is taken. Take a part off first."}
		}
	}
	if err := checkPlace(ship, at, m); err != nil {
		return err
	}
	if catalog.IsStarter(m.ID) || *partAt(ship, at) == m.ID { // also a second tap on the button
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("The %s is already fitted there.", m.Name)}
	}
	if m.BuiltOnly {
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("No shop sells the %s. Make it in a workshop.", m.Name)}
	}
	if p.Credits < m.Cost {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: "Insufficient credits."}
	}
	cores := map[catalog.ResourceID]int{catalog.ResourceHiveCore: m.Cores}
	if m.From != "" && !containsStr(p.OwnedModules, m.From) {
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("You need a %s to make this from.", catalog.Modules[m.From].Name)}
	}
	if !w.canAffordPooledLocked(ps, cores, true) {
		return &CmdError{Code: "INSUFFICIENT_ORE", Message: fmt.Sprintf("You need %d Hive cores in your hold or stores here.", m.Cores)}
	}
	if err := w.refitLocked(ps, func() { swapInNew(p, ship, at, m) }); err != nil {
		return err
	}
	p.Credits -= m.Cost
	entries := append(moveEntries("player:"+ps.ID, "npc:exchange", "credits", m.Cost), w.consumePooledLocked(ps, cores, true, "npc:exchange")...)
	w.recordLedger(context.Background(), "buy_module", entries)
	if m.Tier >= 2 {
		ps.MilestonesFlags["m2"] = true
	}
	return nil
}

// swapInNew fits a new module in a place. It uses up the one it is made from, and what was there becomes a spare.
func swapInNew(p *catalog.PlayerState, ship *catalog.Ship, at partPlace, m catalog.ModuleDef) {
	if m.From != "" { // the one in that place, else a spare, else from this ship, else from another
		if *partAt(ship, at) == m.From {
			setPart(ship, at, "")
		} else if !takeSpare(p, m.From) && !removePart(ship, m.From) {
			takePart(p, m.From, ship.ID)
		}
	}
	addSpare(p, *partAt(ship, at))
	setPart(ship, at, m.ID)
}

func (w *World) buyHullLocked(ps *PlayerSession, h catalog.HullDef, board bool) *CmdError {
	p := &ps.Player
	if h.BuiltOnly {
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("No shipyard sells the %s. Make it in a workshop.", h.Name)}
	}
	if h.Cost == 0 {
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("Every pilot gets one %s.", h.Name)}
	}
	if len(p.Ships) >= catalog.Rules.Fitting.MaxShips {
		return hangarFull()
	}
	if p.Credits < h.Cost {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: "Insufficient credits."}
	}
	id := addShip(p, h.ID)
	if board {
		if err := w.boardShipLocked(ps, id, true); err != nil {
			p.Ships = p.Ships[:len(p.Ships)-1]
			syncOwned(p)
			return err
		}
	}
	p.Credits -= h.Cost
	ps.MilestonesFlags["m2"] = true
	w.recordLedger(context.Background(), "buy_hull", moveEntries("player:"+ps.ID, "npc:exchange", "credits", h.Cost))
	return nil
}
