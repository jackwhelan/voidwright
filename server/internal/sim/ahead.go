package sim

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
)

// What a pilot would want to hear of if they stopped playing now. Everything that happens to somebody who is
// away follows from how they left, so it is known in advance: the phone app sets these messages like alarms
// when the game closes, online and in solo, and nothing has to be sent to it. docs/plans/notifications.md

const (
	// How far ahead messages are worked out. Who stays away longer has heard enough.
	aheadDays = 120.0
	// Colonies to which the same happens within this many days share one message.
	aheadShareDays = 7.0
	// Warnings before disarray and before a loss. The last one comes a day ahead.
	aheadWarnDays = 7.0
	// A phone may show a message up to an hour late, to save its battery.
	raidAheadSec = 2 * 3600.0
	// How old the list may get while nothing is ordered, and when much is.
	aheadEverySec, aheadLeastSec = 60.0, 5.0
)

// aheadLocked is worked out now and then, as it changes little.
func (w *World) aheadLocked(ps *PlayerSession) []catalog.AheadNote {
	since := w.simTime - ps.aheadAt
	if ps.ahead == nil || since >= aheadEverySec || ps.aheadCommands != ps.commands && (w.solo || since >= aheadLeastSec) {
		ps.ahead, ps.aheadAt, ps.aheadCommands = w.workOutAheadLocked(ps), w.simTime, ps.commands
	}
	return ps.ahead
}

func (w *World) workOutAheadLocked(ps *PlayerSession) []catalog.AheadNote {
	out := append([]catalog.AheadNote{}, w.coloniesAheadLocked(ps)...)
	out = append(out, w.blastAheadLocked(ps)...)
	out = append(append(out, w.raidsAheadLocked(ps)...), w.doneAheadLocked(ps)...)
	out = slices.DeleteFunc(out, func(n catalog.AheadNote) bool { return n.InSec > aheadDays*daySec })
	for i := range out {
		out[i].InSec, out[i].BySec = math.Ceil(out[i].InSec), math.Ceil(out[i].BySec)
	}
	slices.SortStableFunc(out, func(a, b catalog.AheadNote) int { return cmp.Compare(a.InSec, b.InSec) })
	return out
}

// decline is what becomes of a colony that is left alone, in days from now.
type decline struct {
	op       *catalog.OutpostState
	begins   float64
	disarray float64 // below 0 if it is in disarray already
	empty    float64 // when nothing is left of its condition
	parts    bool    // it begins for want of parts
	rate     float64
	stock    float64 // days that its parts last
	lead     float64 // days that somebody is in charge
}

// declinesLocked says when each colony would fall, as stepCareLocked will have it.
func (w *World) declinesLocked(ps *PlayerSession) (out []decline) {
	c := catalog.Town.Care
	sent := w.partsSentLocked(ps)
	for i := range ps.Outposts {
		op := &ps.Outposts[i]
		if op.Tier != catalog.OutpostTierColony || op.Hex == nil {
			continue
		}
		perDay := planet.PartsPerDay(op)
		stored := op.Storage[c.Part]
		if !op.Stocked { // founded a moment ago
			stored += max(c.FirstLeast, int(math.Ceil(perDay*c.FirstDays)))
		}
		parts := (op.PartLeft + float64(stored)) / perDay
		if stock := ps.Warehouses[op.SystemID][c.Part]; stock > 0 {
			parts += float64(stock) / partsUsedIn(ps, op.SystemID)
		}
		lead, rate := c.LeaderDays, c.FallPerDay
		if g := op.Governor; g != nil {
			def := catalog.GovernorTypes[g.Type]
			parts += sent[op.ID]
			lead = math.Max(0, planet.LeadDays(op)-g.Since)
			if def.FallPerDay > 0 {
				rate = def.FallPerDay
			}
		}
		d := decline{op: op, begins: math.Min(parts, lead), parts: parts < lead, rate: rate, stock: parts, lead: lead}
		neglect := math.Max(0, op.Neglect-c.RisePerDay*d.begins)
		worst := 100 - c.Stages[len(c.Stages)-2].Least
		if d.disarray = d.begins + (worst-neglect)/rate; neglect > worst {
			d.disarray = -1
		}
		if d.empty = d.begins + (100-neglect)/rate; d.empty < c.SafeDays {
			d.empty = c.SafeDays + (100-math.Max(99, neglect))/rate
		}
		out = append(out, d)
	}
	return out
}

// partsSentLocked is for how many days deliveries can bring each colony parts, by ID. While the owner is away
// only governors see to them. They share the warehouses and the credits, so this is about right, not exact.
func (w *World) partsSentLocked(ps *PlayerSession) map[string]float64 {
	part := catalog.Town.Care.Part
	var joined map[string]bool
	var own, buy, fund []*catalog.OutpostState
	ownUse, buyCost, fundCost, keep := 0.0, 0.0, 0.0, int64(0)
	funded := ps.CareFund > 0 && hasResearch(ps, catalog.Colonies.Systems.Research)
	for i := range ps.Outposts {
		op := &ps.Outposts[i]
		plan := deliveryPlan(op)
		if op.Governor == nil || op.Hex == nil || !plan.Own && !plan.Buy && !funded {
			continue
		}
		if joined == nil {
			joined = w.relayNetworkLocked(ps.ID)
		}
		if w.stars[op.SystemID].Security != catalog.SecurityCore && !joined[op.SystemID] {
			continue
		}
		use := planet.PartsPerDay(op)
		if funded {
			fund, fundCost = append(fund, op), fundCost+use*w.fundPrice(op)
		}
		if plan.Own {
			own, ownUse = append(own, op), ownUse+use
		}
		if plan.Buy {
			far := starDist(w.stars[catalog.CoreHomeSystemID], w.stars[op.SystemID])
			buy, buyCost, keep = append(buy, op), buyCost+use*float64(catalog.Resources[part].BasePrice)*(catalog.Town.Delivery.BuysAt+freightShare(far)), max(keep, plan.Keep)
		}
	}
	out := map[string]float64{}
	if len(own) > 0 {
		spare := 0
		for sysID := range ps.Warehouses {
			if w.stars[sysID].Security == catalog.SecurityCore || joined[sysID] {
				spare += w.spareSuppliesLocked(ps, sysID, part)
			}
		}
		for _, op := range own {
			out[op.ID] += float64(spare) / ownUse
		}
	}
	for _, op := range buy {
		out[op.ID] += math.Max(0, float64(ps.Player.Credits-keep)) / buyCost
	}
	for _, op := range fund {
		out[op.ID] += float64(ps.CareFund) / fundCost
	}
	return out
}

// loss is a colony that will be gone, and when.
type loss struct {
	decline
	at float64
}

// lossesOf puts the losses in order. As in loseColonyLocked, the smallest goes first, and then none for a while.
func lossesOf(ps *PlayerSession, falling []decline) (out []loss) {
	left, now := slices.Clone(falling), math.Max(ps.LossWaitSec/daySec, catalog.Town.Care.SafeDays)
	for len(left) > 0 && now <= aheadDays+aheadWarnDays {
		at := -1
		next := math.Inf(1)
		for i, d := range left {
			next = math.Min(next, d.empty)
			if d.empty <= now && (at < 0 || d.op.Population < left[at].op.Population) {
				at = i
			}
		}
		if at < 0 {
			now = next
			continue
		}
		out = append(out, loss{left[at], now})
		left = slices.Delete(left, at, at+1)
		now += catalog.Town.Care.LossDays
	}
	return out
}

// shareNotes makes one message of things of a kind that happen close together. each has when, in days, in order.
func shareNotes[T any](each []T, when func(T) float64, write func(first T, more int) (title, text string)) (out []catalog.AheadNote) {
	slices.SortStableFunc(each, func(a, b T) int { return cmp.Compare(when(a), when(b)) })
	for i := 0; i < len(each); {
		n := i + 1
		for n < len(each) && when(each[n]) < when(each[i])+aheadShareDays {
			n++
		}
		title, text := write(each[i], n-i-1)
		out = append(out, catalog.AheadNote{Kind: catalog.AheadColony, InSec: when(each[i]) * daySec, Title: title, Text: text})
		i = n
	}
	return out
}

func others(more int, one, many string) string {
	switch more {
	case 0:
		return ""
	case 1:
		return " " + one
	}
	return fmt.Sprintf(" "+many, more)
}

func (w *World) coloniesAheadLocked(ps *PlayerSession) []catalog.AheadNote {
	falling := w.declinesLocked(ps)
	if len(falling) == 0 {
		return nil
	}
	c := catalog.Town.Care
	losses := lossesOf(ps, falling)

	begin := slices.DeleteFunc(slices.Clone(falling), func(d decline) bool { return d.begins <= 0 })
	// Someone who leaves with less than a day to go hears of it halfway.
	out := shareNotes(begin, func(d decline) float64 { return math.Max(d.begins-1, d.begins/2) }, func(d decline, more int) (string, string) {
		why := "Nobody has been in charge there for a while."
		switch {
		case d.parts:
			why = "It is running out of " + catalog.Resources[c.Part].Name + "."
		case d.op.Governor != nil:
			why = d.op.Governor.Name + " is waiting for a council."
		}
		return d.op.PlanetName + " needs you", why + " Within a day it starts to fall apart." + others(more, "Another colony follows soon after.", "%d more colonies follow soon after.")
	})

	disarray := slices.DeleteFunc(slices.Clone(falling), func(d decline) bool { return d.disarray <= aheadWarnDays })
	out = append(out, shareNotes(disarray, func(d decline) float64 { return d.disarray - aheadWarnDays }, func(d decline, more int) (string, string) {
		return d.op.PlanetName + " is falling apart", fmt.Sprintf("In %.0f days it will be in disarray: its wages stop, and after that it can be lost.", aheadWarnDays) +
			others(more, "Another colony follows soon after.", "%d more colonies follow soon after.")
	})...)

	fate := func(l loss, ruin, revolt string) string {
		if planet.Collapses(l.op, w.joinedLocked(ps, l.op.SystemID)) {
			return ruin
		}
		return revolt
	}
	goes := func(l loss) string { return fate(l, "falls into ruin", "breaks away from you") }
	out = append(out, shareNotes(losses, func(l loss) float64 { return l.at - aheadWarnDays }, func(l loss, more int) (string, string) {
		return "You are about to lose " + l.op.PlanetName, fmt.Sprintf("In %.0f days it %s. Open the game to save it.", aheadWarnDays, goes(l)) +
			others(more, "Another colony is next.", "%d more colonies are next.")
	})...)
	out = append(out, shareNotes(losses, func(l loss) float64 { return l.at - 1 }, func(l loss, more int) (string, string) {
		return "Last day to save " + l.op.PlanetName, "Within a day it " + goes(l) + "." + others(more, "Another colony is next.", "%d more colonies are next.")
	})...)
	return append(out, shareNotes(losses, func(l loss) float64 { return l.at }, func(l loss, more int) (string, string) {
		return l.op.PlanetName + fate(l, " lies in ruins", " has broken away"),
			fate(l, fmt.Sprintf("Its people have left. For %.0f days, only you can settle there, at a lower price.", c.ClaimDays),
				fmt.Sprintf("Its people run it themselves now. Earn their trust within %.0f days to win it back.", c.Trust.Days)) +
				others(more, "Another colony is next.", "%d more colonies are next.")
	})...)
}

// raidsAheadLocked are the raids of this absence that would take something. Their clock runs on while the pilot
// is away, as in stepRaidClockLocked. Which holding they pick depends on the ore there, so it stays open.
func (w *World) raidsAheadLocked(ps *PlayerSession) (out []catalog.AheadNote) {
	rules, s := &catalog.Encounters.Raid, &ps.Raids
	all, guards := w.raidableLocked(ps), w.guardsLocked(ps)
	var points map[string]int // when a raid arrives, as defences wane
	weak := func(h holding) bool { return points[h.sysID] < raidNeed(ps, w.raidHazard(&h), 1) }
	// One that wears out sooner has been told in the game already.
	if first, days := w.firstUnsafeLocked(ps, all, guards); first != nil && days > rules.Wane.WarnDays {
		warn := rules.Wane.WarnDays
		out = append(out, catalog.AheadNote{Kind: catalog.AheadRaid, InSec: (days - warn) * daySec, Title: "The defences of " + first.name + " are wearing out",
			Text: fmt.Sprintf("In about %.0f days they no longer stop a raid. Open the game to look after them.", warn)})
	}
	at, clock, number, n := s.Peace, s.Clock, s.Number, 0
	if r := s.Now; r != nil { // they know of this one
		n++
		at += rules.EmptySec
		if !r.Arrived {
			at += r.SecLeft
		}
	}
	if clock <= 0 {
		clock = rules.EveryHours * 3600
	}
	for last := s.Last; n < rules.MostAway; n, number, last = n+1, number+1, "" {
		told := at + clock/rules.AwayRate
		arrives := told + rules.WarnMin*60*ps.effect("raidWarning")
		at, clock = arrives+rules.EmptySec, rules.EveryHours*3600
		points = pointsIn(guards, arrives)
		from := all
		if len(all) > 1 {
			from = slices.DeleteFunc(slices.Clone(all), func(h holding) bool { return h.id == last })
		}
		if number == 0 || !slices.ContainsFunc(from, weak) { // the first ever takes nothing
			continue
		}
		note := catalog.AheadNote{Kind: catalog.AheadRaid, InSec: arrives - raidAheadSec, BySec: arrives, Title: "A drone raid is coming"}
		if note.InSec < 0 {
			note.InSec = told
		}
		where, why := "one of your holdings", "Not all of them are well defended."
		if !slices.ContainsFunc(from, func(h holding) bool { return !weak(h) }) {
			why = "Your defences are too weak to stop them."
		}
		if len(from) == 1 {
			if where = "your station"; from[0].op != nil {
				where = from[0].name
			}
		}
		note.Text = fmt.Sprintf("Drones reach %s by %s. %s Open the game to fight them off.", where, catalog.AheadTime, why)
		out = append(out, note)
	}
	return out
}

// firstUnsafeLocked is the first place whose defences stop being enough, and how many full days they still are.
func (w *World) firstUnsafeLocked(ps *PlayerSession, all []holding, guards []guard) (first *holding, days float64) {
	left := safeDays(guards, w.needsLocked(ps, all))
	for i := range all {
		if n, safe := left[all[i].sysID]; safe && n < mostSafeDays && (first == nil || float64(n) < days) {
			first, days = &all[i], float64(n)
		}
	}
	return first, days
}

// doneAheadLocked is when what the pilot has started is finished, and waits for them again.
func (w *World) doneAheadLocked(ps *PlayerSession) (out []catalog.AheadNote) {
	done := func(sec float64, title, text string) {
		out = append(out, catalog.AheadNote{Kind: catalog.AheadDone, InSec: sec, Title: title, Text: text})
	}
	if n := len(ps.ResearchQueue); n > 0 {
		sec := 0.0
		for _, j := range ps.ResearchQueue {
			sec += j.SecLeft
		}
		text := catalog.ResearchTree[ps.ResearchQueue[n-1].ID].Name + " is finished. Choose what to research next."
		if n > 1 {
			text = fmt.Sprintf("All %d projects are finished. Choose what to research next.", n)
		}
		done(sec/w.researchSpeedLocked(ps), "Your research is done", text)
	}
	if n := len(ps.Jobs); n > 0 {
		sec, last := map[string]float64{}, 0.0
		for _, j := range ps.Jobs {
			sec[j.Place] += j.SecLeft / w.stationWorkLocked(ps, j.Place)
			last = math.Max(last, sec[j.Place])
		}
		text := fmt.Sprintf("%d %s are ready.", ps.Jobs[0].Count, catalog.Resources[ps.Jobs[0].Makes].Name)
		if n > 1 {
			text = fmt.Sprintf("All %d jobs are finished.", n)
		}
		done(last, "Your workshops are done", text)
	}
	for _, s := range ps.Player.Sites {
		h := catalog.Hulls[s.Chassis]
		if h.Yard == nil || !siteReady(&s) {
			continue
		}
		sec := 0.0
		for s.Stage < len(yardStages) && siteReady(&s) {
			sec += s.SecLeft
			if s.Stage++; s.Stage < len(yardStages) {
				s.SecLeft = h.Yard.Seconds * yardStages[s.Stage]
			}
		}
		sec /= siteSpeed(ps, &s)
		if s.Stage < len(yardStages) && slices.ContainsFunc(ps.Outposts, func(o catalog.OutpostState) bool {
			ship, _ := berthPart(ps, &o)
			return ship != nil && ship.ID == s.ID
		}) {
			continue // an Orbital Berth is making the parts
		}
		if where := w.stars[s.SystemID].Name; s.Stage < len(yardStages) {
			done(sec, "Your "+h.Name+" needs parts", "The yard in "+where+" has stopped until you bring them: "+yardStageNames[s.Stage]+".")
		} else {
			done(sec, "Your "+h.Name+" is finished", "It waits in "+where+" for its crew and its parts.")
		}
	}
	return out
}
