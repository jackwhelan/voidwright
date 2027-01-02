package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

// Grand projects: one great work to a city, paid for bit by bit. Its owner gives the credits, and anyone
// can bring goods. What each does is in projects.json, and is applied where the rule it changes is.

// projectAccount holds what was given, as goods that are gone for good.
const (
	projectAccount = "npc:treasury"
	projectReason  = "grand_project"
	liftEverySec   = 600
)

func (w *World) projectCommandLocked(ps *PlayerSession, command string, raw json.RawMessage) *CmdError {
	var c struct {
		OutpostID  string             `json:"outpostId"`
		Kind       string             `json:"kind"`
		Hex        *int               `json:"hex"`
		PlanetID   string             `json:"planetId"`
		ResourceID catalog.ResourceID `json:"resourceId"`
		Credits    int64              `json:"credits"`
		Units      int                `json:"units"`
	}
	bad := &CmdError{Code: "INVALID_INPUT", Message: "Invalid project command."}
	if json.Unmarshal(raw, &c) != nil || c.Credits < 0 || c.Units < 0 {
		return bad
	}
	if command == "GIVE_TO_PROJECT" {
		if c.Hex == nil {
			return bad
		}
		return w.giveToProjectLocked(ps, c.PlanetID, *c.Hex, c.ResourceID, c.Units, c.Credits)
	}
	op := ps.outpost(c.OutpostID)
	if op == nil || op.Hex == nil {
		return &CmdError{Code: "INVALID_INPUT", Message: "Colony not found."}
	}
	if op.SystemID != ps.CurrentSystemID {
		return &CmdError{Code: "FORBIDDEN", Message: "Fly to " + op.SystemName + " to build there."}
	}
	if command == "CANCEL_PROJECT" {
		return w.cancelProjectLocked(ps, op)
	}
	def, known := catalog.ProjectsByID[c.Kind]
	if !known || c.Hex == nil {
		return bad
	}
	if why := planet.CheckProject(op, w.surfaceLocked(w.planetLocked(op.PlanetID)), w.othersOnLocked(op), *c.Hex); why != "" {
		return &CmdError{Code: "FORBIDDEN", Message: why}
	}
	op.Project = &catalog.Project{Kind: c.Kind, Hex: *c.Hex, Given: map[catalog.ResourceID]int{}}
	w.pushEvent(ps, "success", def.Name+" begun. Bring what it needs, as slowly as you like.")
	w.sendGroundLocked(op.PlanetID)
	return nil
}

// othersOnLocked lists the other colonies on a colony's planet.
func (w *World) othersOnLocked(op *catalog.OutpostState) (others []*catalog.OutpostState) {
	w.holdingsOnLocked(op.PlanetID, func(_ *PlayerSession, o *catalog.OutpostState) {
		if o != op {
			others = append(others, o)
		}
	})
	return others
}

// giveToProjectLocked takes goods from the hold and the warehouse here, or credits from the owner. Without
// a resource or credits it takes all the goods that are still needed.
func (w *World) giveToProjectLocked(ps *PlayerSession, planetID string, hub int, rid catalog.ResourceID, units int, credits int64) *CmdError {
	var owner *PlayerSession
	var op *catalog.OutpostState
	w.holdingsOnLocked(planetID, func(by *PlayerSession, o *catalog.OutpostState) {
		if o.Hex != nil && *o.Hex == hub && !isNPC(by.ID) {
			owner, op = by, o
		}
	})
	if op == nil || op.Project == nil || op.Project.Done {
		return &CmdError{Code: "INVALID_INPUT", Message: "Nothing is being built there."}
	}
	if op.SystemID != ps.CurrentSystemID {
		return &CmdError{Code: "FORBIDDEN", Message: "Fly to " + op.SystemName + " to give something."}
	}
	if owner != ps && w.newGuestLocked(ps) {
		return newGuestErr("give goods to others")
	}
	p, me := op.Project, "player:"+ps.ID
	def := catalog.ProjectsByID[p.Kind]
	var entries []store.LedgerEntry
	worth, filled := 0, false
	if credits > 0 {
		if owner != ps {
			return &CmdError{Code: "FORBIDDEN", Message: "Only the city's owner pays the credits. You can give goods."}
		}
		if credits = min(credits, catalog.Projects.Credits-p.Credits); credits <= 0 {
			return &CmdError{Code: "INVALID_STATE", Message: "All the credits are paid."}
		}
		if ps.Player.Credits < credits {
			return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("You don't have %d cr.", credits)}
		}
		ps.Player.Credits -= credits
		p.Credits += credits
		worth = int(credits)
		entries = moveEntries(me, projectAccount, "credits", credits)
	} else {
		var notTheirs map[catalog.ResourceID]int
		if rid == "" { // all there is, but not what is aboard for haul jobs
			notTheirs = w.haulGoodsLocked(ps)
		}
		for _, id := range catalog.ResourceOrder {
			if rid != "" && id != rid {
				continue
			}
			store := ps.Warehouses[op.SystemID]
			own := max(0, ps.Player.Cargo[id]-notTheirs[id])
			n := min(def.Goods[id]-p.Given[id], own+store[id])
			if rid != "" && units > 0 {
				n = min(n, units)
			}
			if n <= 0 {
				continue
			}
			held := min(n, own)
			if held > 0 {
				takeGoods(ps.Player.Cargo, id, held)
			}
			if n > held {
				ps.takeFromWarehouse(op.SystemID, id, n-held)
			}
			if p.Given == nil {
				p.Given = map[catalog.ResourceID]int{}
			}
			p.Given[id] += n
			filled = filled || p.Given[id] == def.Goods[id]
			worth += n * int(catalog.Resources[id].BasePrice)
			entries = append(entries, moveEntries(me, projectAccount, string(id), int64(n))...)
		}
		if worth == 0 {
			return &CmdError{Code: "INSUFFICIENT_ORE", Message: "You have nothing here that it still needs."}
		}
	}
	w.recordLedger(context.Background(), projectReason, entries)
	at := slices.IndexFunc(p.Helpers, func(h catalog.RelayHelper) bool { return h.ID == ps.ID })
	tell := at < 0 || filled // not for every single unit
	if at < 0 {
		p.Helpers, at = append(p.Helpers, catalog.RelayHelper{ID: ps.ID, Name: ps.Callsign}), len(p.Helpers)
	}
	p.Helpers[at].Units += worth
	if p.Complete() {
		w.finishProjectLocked(owner, op, ps)
	} else {
		w.pushEvent(ps, "success", fmt.Sprintf("Given to the %s. It is %d%% paid for.", def.Name, int(p.Share()*100)))
		if owner != ps && tell {
			w.pushEvent(owner, "success", fmt.Sprintf("%s brought goods for your %s on %s.", ps.Callsign, def.Name, op.PlanetName))
		}
	}
	// The giver first, so that goods are never both given and still in their hold.
	w.savePlayerLocked(context.Background(), ps)
	if owner != ps {
		w.savePlayerLocked(context.Background(), owner)
	}
	w.sendGroundLocked(op.PlanetID)
	return nil
}

func (w *World) finishProjectLocked(owner *PlayerSession, op *catalog.OutpostState, last *PlayerSession) {
	op.Project.Done = true
	planet.Rebuild(op, w.surfaceLocked(w.planetLocked(op.PlanetID)))
	def := catalog.ProjectsByID[op.Project.Kind]
	for _, ps := range w.players {
		switch {
		case ps == owner:
			w.pushEvent(ps, "success", fmt.Sprintf("The %s on %s is finished. %s", def.Name, op.PlanetName, def.Effect))
		case ps == last || ps.Online:
			w.pushEvent(ps, "success", fmt.Sprintf("The %s on %s in %s is finished, a grand project of %s.", def.Name, op.PlanetName, op.SystemName, owner.Callsign))
		}
	}
}

// cancelProjectLocked takes a project down, finished or not, for part of what was given.
func (w *World) cancelProjectLocked(ps *PlayerSession, op *catalog.OutpostState) *CmdError {
	p := op.Project
	if p == nil {
		return &CmdError{Code: "INVALID_INPUT", Message: "There is no grand project there."}
	}
	ground := w.surfaceLocked(w.planetLocked(op.PlanetID))
	next := *op
	next.Project = nil
	if why := planet.TryTown(&next, ground); why != "" {
		return &CmdError{Code: "FORBIDDEN", Message: why}
	}
	op.Project = nil
	planet.Rebuild(op, ground)
	share, me := catalog.Projects.RefundShare, "player:"+ps.ID
	var entries []store.LedgerEntry
	if back := int64(float64(p.Credits) * share); back > 0 {
		ps.Player.Credits += back
		entries = moveEntries(projectAccount, me, "credits", back)
	}
	for _, rid := range catalog.ResourceOrder {
		if n := int(float64(p.Given[rid]) * share); n > 0 {
			ps.addToWarehouse(op.SystemID, rid, n)
			entries = append(entries, moveEntries(projectAccount, me, string(rid), int64(n))...)
		}
	}
	said := catalog.ProjectsByID[p.Kind].Name + " taken down."
	if len(entries) > 0 {
		w.recordLedger(context.Background(), projectReason, entries)
		said += " Half of what was given is back, the goods in your warehouse here."
	}
	w.pushEvent(ps, "success", said)
	w.sendGroundLocked(op.PlanetID)
	return nil
}

// showProjectGroundLocked lets the owner of a Town or City see where a Spaceport or a grand project could
// stand, which colonies from before there were any have not seen.
func (w *World) showProjectGroundLocked(ps *PlayerSession, planetID string) {
	for i := range ps.Outposts {
		if op := &ps.Outposts[i]; op.PlanetID == planetID && op.Hex != nil && op.Stage >= min(catalog.Projects.Stage, catalog.Ports.Stage) {
			planet.Settle(w.groundLocked(ps, planetID, true), *op.Hex)
		}
	}
}

// schooling is how much faster a pilot's research is for all their Universities.
func schooling(ps *PlayerSession) (more float64) {
	for i := range ps.Outposts {
		more += ps.Outposts[i].Project.Works().Research
	}
	return more
}

// projectCover is how many hazard levels Aegis Spires cancel, by system.
func projectCover(ps *PlayerSession) map[string]int {
	var out map[string]int
	for i := range ps.Outposts {
		if n := ps.Outposts[i].Project.Works().Hazard; n > 0 {
			if out == nil {
				out = map[string]int{}
			}
			out[ps.Outposts[i].SystemID] += n
		}
	}
	return out
}

// warehouseSize is how much a pilot can store in a system, in m³.
func (ps *PlayerSession) warehouseSize(sysID string) float64 {
	size := catalog.Rules.Market.WarehouseCapacity * ps.effect("warehouse")
	for i := range ps.Outposts {
		if ps.Outposts[i].SystemID == sysID {
			size += ps.Outposts[i].Project.Works().Warehouse
		}
	}
	return size
}

// liftGoodsLocked sends what a city with a Space Elevator made up to its owner's warehouse. Its people
// keep what they will need soon.
func (w *World) liftGoodsLocked(ps *PlayerSession, op *catalog.OutpostState, dt float64) {
	if op.Project.Works().Warehouse == 0 {
		return
	}
	if op.WorkSec += dt; op.WorkSec < liftEverySec {
		return
	}
	op.WorkSec = 0
	if !w.hasSystemMarket(ps, op.SystemID) {
		return // there is no warehouse to send them to
	}
	for _, rid := range catalog.ResourceOrder {
		if rid == catalog.Town.Care.Part {
			continue
		}
		if n := ps.fillWarehouse(op.SystemID, rid, max(0, op.Storage[rid]-planet.Reserve(op, rid))); n > 0 {
			takeGoods(op.Storage, rid, n)
			w.recordLedger(context.Background(), "salvage", moveEntries("world:salvage", "player:"+ps.ID, string(rid), int64(n)))
		}
	}
}

// berthPart is the next part that an Orbital Berth can make for its owner's ships in the system, and the ship it is for.
// It needs the research for the part, and all that goes into it in the warehouse there.
func berthPart(ps *PlayerSession, op *catalog.OutpostState) (*catalog.Site, catalog.RecipeDef) {
	parts := op.Project.Works().Parts
	if len(parts) == 0 {
		return nil, catalog.RecipeDef{}
	}
	store := ps.Warehouses[op.SystemID]
	for i := range ps.Player.Sites {
		s := &ps.Player.Sites[i]
		if s.SystemID != op.SystemID || catalog.Hulls[s.Chassis].Yard == nil {
			continue
		}
		missing := siteMissing(s)
		for _, rid := range parts {
			r := catalog.Recipes[rid]
			if missing[rid] == 0 || r.Requires != "" && !hasResearch(ps, r.Requires) {
				continue
			}
			enough := true
			for id, n := range r.Needs {
				enough = enough && store[id] >= n
			}
			if enough {
				return s, r
			}
		}
	}
	return nil, catalog.RecipeDef{}
}

// stepBerthsLocked lets the halls of Orbital Berths work, as fast as a station would.
func (w *World) stepBerthsLocked(ps *PlayerSession, dt float64) {
	for i := range ps.Outposts {
		op := &ps.Outposts[i]
		if len(op.Project.Works().Parts) == 0 {
			continue
		}
		op.WorkSec += dt
		for {
			s, r := berthPart(ps, op)
			if s == nil {
				op.WorkSec = 0
				break
			}
			if op.WorkSec < r.Seconds {
				break
			}
			op.WorkSec -= r.Seconds
			// The part belongs to the yard from the start, like any that is brought there.
			entries := moveEntries("npc:workshop", yardAccount, string(r.Makes), 1)
			for _, id := range catalog.ResourceOrder {
				if n := r.Needs[id]; n > 0 {
					ps.takeFromWarehouse(op.SystemID, id, n)
					entries = append(entries, moveEntries("player:"+ps.ID, "npc:workshop", string(id), int64(n))...)
				}
			}
			w.recordLedger(context.Background(), yardReason, entries)
			s.Given = maps.Clone(s.Given)
			if s.Given == nil {
				s.Given = map[catalog.ResourceID]int{}
			}
			s.Given[r.Makes]++
		}
	}
}

// forgetProjectHelperLocked leaves nothing of a deleted player on projects, theirs or not.
func (w *World) forgetProjectHelperLocked(id string) {
	w.renameProjectHelperLocked(id, "", store.FormerPilot)
}

func (w *World) renameProjectHelperLocked(id, newID, name string) {
	forget := func(p *catalog.Project) bool {
		if p == nil {
			return false
		}
		at := slices.IndexFunc(p.Helpers, func(h catalog.RelayHelper) bool { return h.ID == id })
		if at < 0 {
			return false
		}
		p.Helpers[at].ID, p.Helpers[at].Name = newID, name
		return true
	}
	for _, ps := range w.players {
		for i := range ps.Outposts {
			if forget(ps.Outposts[i].Project) && ps.ID != id {
				w.savePlayerLocked(context.Background(), ps)
			}
		}
	}
	changed := false
	for _, l := range w.lost {
		changed = forget(l.Colony.Project) || changed
	}
	// A town may share its project with the lost colony it was.
	w.townsDirty = w.townsDirty || changed
	for _, t := range w.towns {
		if t.op != nil && forget(t.op.Project) {
			w.townsDirty = true
		}
	}
	if changed {
		w.saveLostLocked()
	}
	w.saveTownsLocked()
}
