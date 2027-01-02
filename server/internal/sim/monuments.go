package sim

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

// Monuments do nothing but stand there with their owner's callsign, in space or on a hex of a colony.
// Every pilot can have one in each system.

const (
	monumentAccount  = "npc:treasury"
	monumentReason   = "monument"
	monumentGap      = 230.0 // from stations and other monuments
	monumentListSecs = 5     // how old the list of them all may be
)

// monumentHere is a pilot's monument in a system: one of the two, or neither.
func monumentHere(ps *PlayerSession, sysID string) (*catalog.SpaceMonument, *catalog.OutpostState) {
	for i := range ps.Monuments {
		if ps.Monuments[i].SystemID == sysID {
			return &ps.Monuments[i], nil
		}
	}
	for i := range ps.Outposts {
		if op := &ps.Outposts[i]; op.SystemID == sysID && op.Monument != nil {
			return nil, op
		}
	}
	return nil, nil
}

func (w *World) monumentCommandLocked(ps *PlayerSession, command string, raw json.RawMessage) *CmdError {
	var c struct {
		Kind      string `json:"kind"`
		OutpostID string `json:"outpostId"`
		Hex       *int   `json:"hex"`
	}
	bad := &CmdError{Code: "INVALID_INPUT", Message: "Invalid monument command."}
	if json.Unmarshal(raw, &c) != nil {
		return bad
	}
	if command == "REMOVE_MONUMENT" {
		return w.removeMonumentLocked(ps, c.OutpostID)
	}
	if (c.OutpostID == "") != (c.Hex == nil) {
		return bad
	}
	if err := w.nobodyBuildsLocked(ps.CurrentSystemID); err != nil {
		return err
	}
	def, known := catalog.MonumentsByID[c.Kind]
	if !known {
		return bad
	}
	if c.OutpostID == "" && !def.Space {
		return &CmdError{Code: "FORBIDDEN", Message: "A " + def.Name + " stands on the ground. Build it in a colony of yours."}
	}
	if space, city := monumentHere(ps, ps.CurrentSystemID); space != nil || city != nil {
		return &CmdError{Code: "FORBIDDEN", Message: "You have a monument in this system already."}
	}
	var op *catalog.OutpostState
	where := w.stars[ps.CurrentSystemID].Name
	if c.OutpostID == "" {
		if w.monumentsInLocked(ps.CurrentSystemID) >= catalog.Monuments.Spots {
			return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("%d monuments float here already. Yours can still stand in a colony.", catalog.Monuments.Spots)}
		}
	} else {
		if op = ps.outpost(c.OutpostID); op == nil || op.Hex == nil {
			return &CmdError{Code: "INVALID_INPUT", Message: "Colony not found."}
		}
		if op.SystemID != ps.CurrentSystemID {
			return &CmdError{Code: "FORBIDDEN", Message: "Fly to " + op.SystemName + " to build there."}
		}
		if why := planet.CheckMonument(op, w.surfaceLocked(w.planetLocked(op.PlanetID)), w.othersOnLocked(op), *c.Hex); why != "" {
			return &CmdError{Code: "FORBIDDEN", Message: why}
		}
		where = op.PlanetName + " in " + op.SystemName
	}
	credits := catalog.Monuments.Credits
	if ps.Player.Credits < credits {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("A monument costs %d cr.", credits)}
	}
	if !w.canAffordPooledLocked(ps, def.Goods, true) {
		return &CmdError{Code: "INSUFFICIENT_ORE", Message: "Bring all its goods to this system first, in your hold or in anything of yours that stores them here."}
	}
	ps.Player.Credits -= credits
	entries := append([]store.LedgerEntry{
		{Account: "player:" + ps.ID, Asset: "credits", Debit: credits},
		{Account: monumentAccount, Asset: "credits", Credit: credits},
	}, w.consumePooledLocked(ps, def.Goods, true, monumentAccount)...)
	w.recordLedger(context.Background(), monumentReason, entries)
	if op != nil {
		op.Monument = &catalog.Monument{Kind: c.Kind, Hex: *c.Hex}
		w.sendGroundLocked(op.PlanetID)
	} else {
		w.placeMonumentLocked(ps, c.Kind)
	}
	w.monuments = nil
	for _, other := range w.players {
		if other == ps {
			w.pushEvent(ps, "success", fmt.Sprintf("Your %s stands at %s, on everyone's map.", def.Name, where))
		} else if other.Online {
			w.pushEvent(other, "info", fmt.Sprintf("%s raised a monument at %s: a %s.", ps.Callsign, where, def.Name))
		}
	}
	w.savePlayerLocked(context.Background(), ps)
	return nil
}

func (w *World) placeMonumentLocked(ps *PlayerSession, kind string) {
	x, y := w.clearSiteLocked(ps.CurrentSystemID, 330, monumentGap)
	ps.Monuments = append(ps.Monuments, catalog.SpaceMonument{Kind: kind, SystemID: ps.CurrentSystemID, X: x, Y: y})
}

// monumentsInLocked counts those that float in a system.
func (w *World) monumentsInLocked(sysID string) (n int) {
	w.monumentsNearLocked(sysID, func(catalog.SpaceMonument) { n++ })
	return n
}

func (w *World) monumentsNearLocked(sysID string, see func(catalog.SpaceMonument)) {
	for _, ps := range w.players {
		for _, m := range ps.Monuments {
			if m.SystemID == sysID {
				see(m)
			}
		}
	}
}

// removeMonumentLocked takes down the pilot's monument in the system they are in, for part of what it cost.
// Without a colony it is the one in space. A colony that was won back may have brought another.
func (w *World) removeMonumentLocked(ps *PlayerSession, outpostID string) *CmdError {
	var space *catalog.SpaceMonument
	var city *catalog.OutpostState
	if outpostID == "" {
		space, _ = monumentHere(ps, ps.CurrentSystemID)
	} else if op := ps.outpost(outpostID); op != nil && op.Monument != nil && op.SystemID == ps.CurrentSystemID {
		city = op
	}
	var kind string
	switch {
	case space != nil:
		kind = space.Kind
		ps.Monuments = slices.DeleteFunc(ps.Monuments, func(m catalog.SpaceMonument) bool { return m.SystemID == ps.CurrentSystemID })
	case city != nil:
		next := *city
		next.Monument = nil
		if why := planet.TryTown(&next, w.surfaceLocked(w.planetLocked(city.PlanetID))); why != "" {
			return &CmdError{Code: "FORBIDDEN", Message: why}
		}
		kind, city.Monument = city.Monument.Kind, nil
		w.sendGroundLocked(city.PlanetID)
	default:
		return &CmdError{Code: "INVALID_INPUT", Message: "You have no such monument in this system."}
	}
	def, share, me := catalog.MonumentsByID[kind], catalog.Monuments.RefundShare, "player:"+ps.ID
	back := int64(float64(catalog.Monuments.Credits) * share)
	ps.Player.Credits += back
	entries := moveEntries(monumentAccount, me, "credits", back)
	for _, rid := range catalog.ResourceOrder {
		if n := int(float64(def.Goods[rid]) * share); n > 0 {
			ps.addToWarehouse(ps.CurrentSystemID, rid, n)
			entries = append(entries, moveEntries(monumentAccount, me, string(rid), int64(n))...)
		}
	}
	w.recordLedger(context.Background(), monumentReason, entries)
	w.monuments = nil
	w.pushEvent(ps, "success", def.Name+" taken down. Half of what it cost is back, the goods in your warehouse here.")
	w.savePlayerLocked(context.Background(), ps)
	return nil
}

// monumentsLocked lists every monument for the map. Colonies change hands and pilots their names without
// telling it, so it makes the list again every few seconds.
func (w *World) monumentsLocked() []catalog.MonumentView {
	if w.monuments != nil && math.Abs(w.simTime-w.monumentsAt) < monumentListSecs {
		return w.monuments
	}
	out := make([]catalog.MonumentView, 0, len(w.monuments))
	for _, ps := range w.players {
		for _, m := range ps.Monuments {
			out = append(out, catalog.MonumentView{SpaceMonument: m, By: ps.Callsign})
		}
		for i := range ps.Outposts {
			if op := &ps.Outposts[i]; op.Monument != nil {
				out = append(out, catalog.MonumentView{SpaceMonument: catalog.SpaceMonument{Kind: op.Monument.Kind, SystemID: op.SystemID}, By: ps.Callsign, PlanetID: op.PlanetID})
			}
		}
	}
	slices.SortFunc(out, func(a, b catalog.MonumentView) int {
		return cmp.Or(cmp.Compare(a.SystemID, b.SystemID), cmp.Compare(a.By, b.By), cmp.Compare(a.PlanetID, b.PlanetID))
	})
	w.monuments, w.monumentsAt = out, w.simTime
	return out
}

// landStatuesLocked takes down what floats in space from before only some kinds could, and gives back all that it cost.
func (w *World) landStatuesLocked(ps *PlayerSession) {
	me := "player:" + ps.ID
	ps.Monuments = slices.DeleteFunc(ps.Monuments, func(m catalog.SpaceMonument) bool {
		def, known := catalog.MonumentsByID[m.Kind]
		if !known || def.Space {
			return false
		}
		ps.Player.Credits += catalog.Monuments.Credits
		entries := moveEntries(monumentAccount, me, "credits", catalog.Monuments.Credits)
		for _, rid := range catalog.ResourceOrder {
			if n := def.Goods[rid]; n > 0 {
				ps.addToWarehouse(m.SystemID, rid, n)
				entries = append(entries, moveEntries(monumentAccount, me, string(rid), int64(n))...)
			}
		}
		w.recordLedger(context.Background(), monumentReason, entries)
		w.noticeLocked(ps, "info", fmt.Sprintf("A %s now only stands in colonies, so yours in %s is taken down. You have all it cost back: %d cr, and its goods in your warehouse there.", def.Name, w.stars[m.SystemID].Name, catalog.Monuments.Credits))
		ps.Dirty = true
		return true
	})
}

// monumentForTestLocked raises a monument here for nothing, or turns the pilot's own into the next kind: those that
// can float in space, and the others in a colony if there is one with room.
func (w *World) monumentForTestLocked(ps *PlayerSession) string {
	list, at := catalog.Monuments.Monuments, -1
	kindAt := func(kind string) int {
		return slices.IndexFunc(list, func(m catalog.MonumentDef) bool { return m.ID == kind })
	}
	space, city := monumentHere(ps, ps.CurrentSystemID)
	home, hex := city, -1
	if space != nil {
		at = kindAt(space.Kind)
	} else if city != nil {
		at, hex = kindAt(city.Monument.Kind), city.Monument.Hex
	}
	for i := range ps.Outposts {
		if op := &ps.Outposts[i]; home == nil && op.SystemID == ps.CurrentSystemID && op.Hex != nil {
			if hex = planet.MonumentSpot(op, w.surfaceLocked(w.planetLocked(op.PlanetID)), w.othersOnLocked(op)); hex >= 0 {
				home = op
			}
		}
	}
	at = (at + 1) % len(list)
	for home == nil && !list[at].Space {
		at = (at + 1) % len(list)
	}
	kind := list[at].ID
	if city != nil {
		city.Monument = nil
	}
	if list[at].Space {
		if space != nil {
			space.Kind = kind
		} else {
			w.placeMonumentLocked(ps, kind)
		}
	} else {
		ps.Monuments = slices.DeleteFunc(ps.Monuments, func(m catalog.SpaceMonument) bool { return m.SystemID == ps.CurrentSystemID })
		home.Monument = &catalog.Monument{Kind: kind, Hex: hex}
	}
	if home != nil {
		w.sendGroundLocked(home.PlanetID)
	}
	w.monuments = nil
	said := "Your " + list[at].Name + " floats in space here."
	if !list[at].Space {
		said = "Your " + list[at].Name + " stands on " + home.PlanetName + "."
	}
	if home == nil {
		return said + " Found a colony here to see the statues too."
	}
	return said + " Use this tool again for the next kind."
}
