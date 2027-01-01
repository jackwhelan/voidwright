package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

// A colony that revolted can be won back by the pilot who lost it, and by nobody else. It trusts whoever
// brings what its people use and does the job it has each day. Nothing is paid for either.

// trustToday is what was done on one day. Days count from when the colony was lost.
type trustToday struct {
	Day    int     `json:"day"`
	Points float64 `json:"points,omitempty"` // from supplies
	Done   int     `json:"done,omitempty"`   // of the job
}

// trustTodayLocked starts a new day if it is time. What the colony asks for goes by its people then, and
// stays the same all day.
func (w *World) trustTodayLocked(l *lostColony) trustToday {
	if day := int(l.daysAgo(w.now())); l.Today.Day != day {
		l.Today = trustToday{Day: day}
		if town := w.towns[l.Colony.ID]; town != nil {
			l.Colony = *town.op
		}
	}
	return l.Today
}

// trustJob is the job of a day. Without a resource it is to destroy drones.
func trustJob(l *lostColony, day int) (rid catalog.ResourceID, need int) {
	t := catalog.Town.Care.Trust
	if day%t.DronesEvery == t.DronesEvery-1 {
		return "", t.Drones
	}
	rid = t.Goods[prng.NewSeededRng(prng.HashString(fmt.Sprintf("%s:%d", l.Colony.ID, day))).Int(0, len(t.Goods)-1)]
	return rid, int(math.Ceil((t.JobWorth + t.JobWorthPerPerson*l.Colony.Population) / float64(catalog.Resources[rid].BasePrice)))
}

// trustWants is how many points each unit of what a colony uses is worth. All that it uses in a day
// is worth the most that supplies can earn in one.
func trustWants(op *catalog.OutpostState) map[catalog.ResourceID]float64 {
	t := catalog.Town.Care.Trust
	part := catalog.Town.Care.Part
	price := func(rid catalog.ResourceID) float64 { return float64(catalog.Resources[rid].BasePrice) }
	worth := planet.PartsPerDay(op) * price(part)
	for _, n := range planet.Needs(op) {
		worth += planet.PerHour(op, n) * 24 * price(n.ID)
	}
	each := t.Supplies / math.Max(worth, t.LeastWorth)
	out := map[catalog.ResourceID]float64{part: price(part) * each}
	for _, n := range planet.Needs(op) {
		out[n.ID] = price(n.ID) * each
	}
	return out
}

func (w *World) showTrustLocked(l *lostColony, out *catalog.LostColony) {
	now := w.trustTodayLocked(l)
	rid, need := trustJob(l, now.Day)
	out.Trust = int(l.Trust)
	out.Wants, out.WantsLeft = trustWants(&l.Colony), math.Max(0, math.Min(100-l.Trust, catalog.Town.Care.Trust.Supplies-now.Points))
	out.Job = &catalog.TrustJob{ResourceID: rid, Need: need, Done: now.Done, HoursLeft: int(math.Ceil((float64(now.Day+1) - l.daysAgo(w.now())) * 24))}
}

// colonyOn is whether a pilot has a colony on a planet. There can be only one, so it stands in the way of another.
func colonyOn(ps *PlayerSession, planetID string) bool {
	return slices.ContainsFunc(ps.Outposts, func(o catalog.OutpostState) bool {
		return o.PlanetID == planetID && o.Tier == catalog.OutpostTierColony
	})
}

// canWinBack is whether a pilot may still win a colony back.
func (w *World) canWinBack(ps *PlayerSession, l *lostColony) bool {
	return l.Former == ps.ID && !l.ruin() && l.daysAgo(w.now()) < catalog.Town.Care.Trust.Days
}

// helpColonyLocked gives goods from the hold to a colony that its former owner wants back: first to the
// job of the day if it asks for them, then to its people. Nothing is taken that would earn no trust.
func (w *World) helpColonyLocked(ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		ColonyID   string             `json:"colonyId"`
		ResourceID catalog.ResourceID `json:"resourceId"`
		Units      int                `json:"units"`
	}
	if json.Unmarshal(raw, &c) != nil || c.Units < 0 {
		return &CmdError{Code: "INVALID_INPUT", Message: "Invalid delivery."}
	}
	at := slices.IndexFunc(w.lost, func(l *lostColony) bool { return l.Colony.ID == c.ColonyID })
	if at < 0 || !w.canWinBack(ps, w.lost[at]) {
		return &CmdError{Code: "FORBIDDEN", Message: "That colony is not one you can win back."}
	}
	l := w.lost[at]
	if l.Colony.SystemID != ps.CurrentSystemID {
		return &CmdError{Code: "FORBIDDEN", Message: "Fly to " + l.Colony.SystemName + " to help " + l.Name + "."}
	}
	if colonyOn(ps, l.Colony.PlanetID) {
		return &CmdError{Code: "FORBIDDEN", Message: l.Name + " cannot come back while you have another colony on " + l.Colony.PlanetName + "."}
	}
	have := ps.Player.Cargo[c.ResourceID]
	if have <= 0 {
		return &CmdError{Code: "INSUFFICIENT_ORE", Message: "There is none in your hold."}
	}
	if c.Units > 0 {
		have = min(have, c.Units)
	}
	t, today, points := catalog.Town.Care.Trust, w.trustTodayLocked(l), 0.0
	used := 0
	if rid, need := trustJob(l, today.Day); rid == c.ResourceID && today.Done < need {
		used = min(have, need-today.Done)
		if today.Done += used; today.Done == need {
			points += t.Job
		}
	}
	if each, left := trustWants(&l.Colony)[c.ResourceID], math.Min(100-l.Trust-points, t.Supplies-today.Points); each > 0 && left > 1e-9 && have > used {
		n := min(have-used, int(math.Ceil(left/each-1e-9)))
		got := math.Min(left, float64(n)*each)
		used, points, today.Points = used+n, points+got, today.Points+got
	}
	if used == 0 {
		return &CmdError{Code: "FORBIDDEN", Message: l.Name + " needs no more of that today."}
	}
	removeCargo(ps, c.ResourceID, used)
	if town := w.towns[l.Colony.ID]; town != nil {
		w.stockTownLocked(ps, town.op, c.ResourceID, used)
	}
	w.recordLedger(context.Background(), "colony_trust", moveEntries("player:"+ps.ID, "npc:exchange", string(c.ResourceID), int64(used)))
	w.pushEvent(ps, "success", fmt.Sprintf("Gave %d %s to %s.", used, catalog.Resources[c.ResourceID].Name, l.Name))
	l.Today = today
	w.gainTrustLocked(ps, l, points)
	return nil
}

// creditTrustKillLocked counts a drone for the colonies whose job of the day that is, wherever outside the Core it was.
func (w *World) creditTrustKillLocked(ps *PlayerSession, star catalog.StarSystemDef) {
	if star.Security == catalog.SecurityCore {
		return
	}
	for _, l := range slices.Clone(w.lost) { // one that is won back leaves the list
		if !w.canWinBack(ps, l) || colonyOn(ps, l.Colony.PlanetID) {
			continue
		}
		today := w.trustTodayLocked(l)
		rid, need := trustJob(l, today.Day)
		if rid != "" || today.Done >= need {
			continue
		}
		today.Done++
		l.Today = today
		if today.Done < need {
			w.pushEvent(ps, "info", fmt.Sprintf("%d of %d drones destroyed for %s.", today.Done, need, l.Name))
			w.gainTrustLocked(ps, l, 0)
		} else {
			w.gainTrustLocked(ps, l, catalog.Town.Care.Trust.Job)
		}
	}
}

func (w *World) gainTrustLocked(ps *PlayerSession, l *lostColony, points float64) {
	before := l.Trust
	l.Trust = math.Min(100, l.Trust+points)
	if l.Trust >= 100-1e-6 {
		w.rejoinLocked(ps, l)
		return
	}
	if math.Floor(l.Trust) > math.Floor(before) {
		w.pushEvent(ps, "success", fmt.Sprintf("%s trusts you a little more: %d of 100.", l.Name, int(l.Trust)))
	}
	w.savePlayerLocked(context.Background(), ps) // first, so that goods are never back in the hold after they earned trust
	w.saveLostLocked()
}

// rejoinLocked gives a colony back to the pilot who has won its trust.
func (w *World) rejoinLocked(ps *PlayerSession, l *lostColony) {
	op := l.Colony
	if town := w.towns[op.ID]; town != nil { // it may have changed since
		op = *town.op
		w.dropTownLocked(town)
	}
	// A planet has one outpost of each pilot. One without a Hub becomes part of the colony.
	if at := slices.IndexFunc(ps.Outposts, func(o catalog.OutpostState) bool { return o.PlanetID == op.PlanetID }); at >= 0 {
		if back := upgradesBack(ps, &ps.Outposts[at]); back > 0 {
			ps.Player.Credits += back
			w.recordLedger(context.Background(), "colony_removal", moveEntries("npc:treasury", "player:"+ps.ID, "credits", back))
		}
		w.storeInWarehouseLocked(ps, &ps.Outposts[at])
		ps.Outposts = slices.Delete(ps.Outposts, at, at+1)
	}
	op.ID = fmt.Sprintf("outpost-%d", ps.NextOutpostID)
	ps.NextOutpostID++
	op.Founded = nextFounding(ps)
	op.Neglect = 100 - catalog.Town.Care.Trust.Condition
	op.Supplied = map[catalog.ResourceID]float64{}
	for _, n := range planet.Needs(&op) {
		op.Supplied[n.ID] = 1
	}
	// Its own turrets only: those that its hazard called for went with the settlers who ran it.
	planet.Rebuild(&op, w.surfaceLocked(w.planetLocked(op.PlanetID)))
	planet.ScheduleEvent(&op, w.planetLocked(op.PlanetID).profile)
	ps.Outposts = append(ps.Outposts, op)
	w.settleLocked(op.PlanetID, ps)
	w.pushEvent(ps, "success", fmt.Sprintf("%s trusts you again. Your colony on %s is yours once more.", l.Name, op.PlanetName))
	// First, so that a colony is never with nobody if saving is cut off.
	w.savePlayerLocked(context.Background(), ps)
	w.forgetLostLocked([]*lostColony{l})
	w.saveTownsLocked()
	w.nudgeMarketTowardDemandLocked(op.SystemID)
	w.sendGroundLocked(op.PlanetID)
}
