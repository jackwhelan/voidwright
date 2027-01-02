package sim

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// What a star does to the places of pilots around it when it bursts, and when it is born again from what it left. Each pilot has a week to shield theirs for
// credits, from anywhere. Without that, outposts are destroyed, colonies are lost as by neglect, and stations
// are damaged. Ships, monuments, warehouses and everything in the Core are safe.

// skyDanger is a star that will soon reach what stands around it.
type skyDanger struct {
	star  catalog.StarSystemDef
	cause string // what is there now
	atMs  int64
}

const dangerStar = "star" // it bursts. Otherwise a nebula or black hole becomes a star.

// did is what happened, for the news.
func (d *skyDanger) did() string {
	switch d.cause {
	case catalog.SkyNebula:
		return "The nebula at " + d.star.Name + " became a star"
	case catalog.SkyHole:
		return "The black hole at " + d.star.Name + " became a star"
	}
	return d.star.Name + " burst"
}

func (w *World) dangersLocked() (out []skyDanger) {
	if e := w.sky.Now; e != nil && e.phase() == catalog.SkySwell {
		out = append(out, skyDanger{w.stars[e.sys()], dangerStar, e.nextMs()})
	}
	for _, c := range w.sky.Changes {
		if c.Warned && c.UntilMs > 0 {
			out = append(out, skyDanger{w.stars[c.SystemID], c.Kind, c.UntilMs})
		}
	}
	return out
}

// openRisksLocked are the places of a pilot that a star would reach, and that have no shield yet.
func (w *World) openRisksLocked(ps *PlayerSession, starID string) []catalog.SkyRisk {
	return slices.DeleteFunc(unshielded(w.skyPlay.risks[ps.ID]), func(r catalog.SkyRisk) bool { return r.StarID != starID })
}

// risksAtLocked are the places that a star would reach, by owner.
func (w *World) risksAtLocked(star catalog.StarSystemDef) map[string][]catalog.SkyRisk {
	near := map[string]float64{star.ID: 0}
	w.starIndex.Near(star.X, star.Y, catalog.Sky.Nova.Blast.ReachLY, func(s catalog.StarSystemDef, ly float64) {
		if s.Security != catalog.SecurityCore {
			near[s.ID] = math.Ceil(ly)
		}
	})
	out := map[string][]catalog.SkyRisk{}
	add := func(ps *PlayerSession, h holding, kind string) {
		r := catalog.SkyRisk{StarID: star.ID, ID: h.id, Name: h.name, SystemID: h.sysID, LY: near[h.sysID], Kind: kind, Cost: w.shieldPriceLocked(&h)}
		r.Shielded = slices.Contains(w.sky.Shields[star.ID][ps.ID], h.id)
		out[ps.ID] = append(out[ps.ID], r)
	}
	for _, ps := range w.players {
		for i := range ps.Outposts {
			op := &ps.Outposts[i]
			if _, in := near[op.SystemID]; in {
				kind := "outpost"
				if op.Hex != nil {
					kind = "colony"
				}
				add(ps, outpostHolding(op), kind)
			}
		}
	}
	for i := range w.sharedStructures {
		st := &w.sharedStructures[i]
		if _, in := near[st.SystemID]; in && w.players[st.OwnerID] != nil {
			add(w.players[st.OwnerID], stationHolding(st), "station")
		}
	}
	return out
}

// holdingWorthLocked is about what a holding cost its owner in credits.
func (w *World) holdingWorthLocked(h *holding) (worth float64) {
	if h.st != nil {
		for _, tile := range h.st.Grid {
			worth += float64(catalog.GridTiles[tile].CostCredits)
		}
		return worth
	}
	op := h.op
	worth = float64(catalog.OutpostDeployCost(w.stars[op.SystemID].Security))
	for track, level := range map[catalog.OutpostUpgradeTrack]int{
		catalog.UpgradeExtractor: op.ExtractorLevel, catalog.UpgradeRefinery: op.RefineryLevel, catalog.UpgradeDefense: op.DefenseLevel,
	} {
		for l := catalog.Rules.Outpost.Upgrades[track].StartLevel; op.Tier != catalog.OutpostTierColony && l < level; l++ {
			worth += float64(catalog.OutpostUpgradeCost(track, l, op.BuildPercent, 1))
		}
	}
	if op.Tier == catalog.OutpostTierColony {
		worth += float64(catalog.SettlementCost(op.BuildPercent, 1, 0, 0))
		for stage := 1; stage <= op.Stage; stage++ {
			worth += float64(catalog.StageCost(stage, op.BuildPercent, 1))
		}
		for _, b := range op.Buildings {
			worth += catalog.BuildingWorth(catalog.BuildingsByID[b.Kind], b.Level) * float64(op.BuildPercent) / 100
		}
		if op.Port != nil {
			worth += catalog.BuildingWorth(catalog.Ports.Building, op.Port.Level) * float64(op.BuildPercent) / 100
		}
		worth += float64(len(op.Roads)) * float64(catalog.RoadCost(op.BuildPercent, 1))
	}
	return worth
}

// shieldPriceLocked follows what a place cost.
func (w *World) shieldPriceLocked(h *holding) int64 {
	b := &catalog.Sky.Nova.Blast
	return int64(math.Ceil(math.Min(b.PriceMost, math.Max(b.PriceLeast, w.holdingWorthLocked(h)*b.PriceShare))/10) * 10)
}

func unshielded(at []catalog.SkyRisk) (out []catalog.SkyRisk) {
	for _, r := range at {
		if !r.Shielded {
			out = append(out, r)
		}
	}
	return out
}

func (w *World) findRisksLocked() {
	w.skyPlay.risks = nil
	all := w.dangersLocked()
	slices.SortStableFunc(all, func(a, b skyDanger) int { return cmp.Compare(a.atMs, b.atMs) })
	for _, d := range all {
		for id, at := range w.risksAtLocked(d.star) {
			for i := range at {
				at[i].Cause, at[i].InSec = d.cause, w.skySecLocked(d.atMs)
			}
			if w.skyPlay.risks == nil {
				w.skyPlay.risks = map[string][]catalog.SkyRisk{}
			}
			w.skyPlay.risks[id] = append(w.skyPlay.risks[id], at...)
		}
	}
}

// nearPlacesLocked are those of the stars that would reach somebody's place.
func (w *World) nearPlacesLocked(sites []string) []string {
	built := w.builtLocked()
	return slices.DeleteFunc(slices.Clone(sites), func(id string) bool {
		s, near := w.stars[id], false
		w.starIndex.Near(s.X, s.Y, catalog.Sky.Nova.Blast.ReachLY, func(o catalog.StarSystemDef, _ float64) { near = near || built[o.ID] })
		return !near || len(w.risksAtLocked(s)) == 0
	})
}

func riskNames(at []catalog.SkyRisk) string {
	names := make([]string, 0, 3)
	for _, r := range at[:min(len(at), 2)] {
		names = append(names, r.Name)
	}
	if more := len(at) - 2; more > 0 {
		names = append(names, fmt.Sprintf("%d more", more))
	}
	if last := len(names) - 1; last > 0 {
		return strings.Join(names[:last], ", ") + " and " + names[last]
	}
	return names[0]
}

// shieldPlacesLocked pays for the shields of some places at once. most is the price the pilot saw.
func (w *World) shieldPlacesLocked(ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		StarID string   `json:"starId"`
		IDs    []string `json:"ids"`
		Most   int64    `json:"most"`
	}
	_ = json.Unmarshal(raw, &c)
	w.findRisksLocked() // with today's prices
	var chosen []catalog.SkyRisk
	cost := int64(0)
	for _, r := range w.openRisksLocked(ps, c.StarID) {
		if slices.Contains(c.IDs, r.ID) {
			chosen, cost = append(chosen, r), cost+r.Cost
		}
	}
	switch {
	case len(chosen) == 0:
		return &CmdError{Code: "INVALID_STATE", Message: "Nothing there needs a shield now."}
	case cost > c.Most:
		return &CmdError{Code: "PRICE_CHANGED", Message: fmt.Sprintf("The price has gone up to %s cr, as the place has grown. Look again.", commas(cost))}
	case ps.Player.Credits < cost:
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("Need %s cr for the shields.", commas(cost))}
	}
	ps.Player.Credits -= cost
	w.recordLedger(context.Background(), "star_shield", moveEntries("player:"+ps.ID, "npc:treasury", "credits", cost))
	if w.sky.Shields == nil {
		w.sky.Shields = map[string]map[string][]string{}
	}
	by := w.sky.Shields[c.StarID]
	if by == nil {
		by = map[string][]string{}
		w.sky.Shields[c.StarID] = by
	}
	for _, r := range chosen {
		by[ps.ID] = append(by[ps.ID], r.ID)
	}
	w.findRisksLocked()
	ps.Dirty = true
	w.pushEvent(ps, "success", fmt.Sprintf("%s shielded for %s cr, and will stand when %s %s.", riskNames(chosen)+map[bool]string{true: " are", false: " is"}[len(chosen) > 1], commas(cost), w.stars[c.StarID].Name, map[bool]string{true: "bursts", false: "is a star again"}[chosen[0].Cause == dangerStar]))
	w.saveSkyLocked()
	w.savePlayerLocked(context.Background(), ps) // both, so that nobody pays for nothing
	return nil
}

// blastAheadLocked is what a phone says of stars while its pilot is away.
func (w *World) blastAheadLocked(ps *PlayerSession) (out []catalog.AheadNote) {
	for _, d := range w.dangersLocked() {
		out = append(out, w.dangerAheadLocked(ps, d)...)
	}
	return out
}

func (w *World) dangerAheadLocked(ps *PlayerSession, d skyDanger) (out []catalog.AheadNote) {
	at, left := w.openRisksLocked(ps, d.star.ID), float64(d.atMs-w.now().UnixMilli())/1000
	if len(at) == 0 {
		return nil
	}
	title := "A star is about to burst"
	if d.cause != dangerStar {
		title = "A star is about to be born"
	}
	for _, days := range []float64{3, 1} {
		in := left - days*daySec
		if in <= 0 {
			if days > 1 {
				continue
			}
			in = left / 2
		}
		out = append(out, catalog.AheadNote{Kind: catalog.AheadColony, InSec: in, BySec: left, Title: title,
			Text: fmt.Sprintf("It destroys %s by %s. Open the game to shield your places.", riskNames(at), catalog.AheadTime)})
	}
	return out
}

// warnAwayLocked tells the phones of those who were away when the week of warning began.
func (w *World) warnAwayLocked(d skyDanger) {
	for id := range w.skyPlay.risks {
		ps := w.players[id]
		if ps.Online || len(ps.Phones) == 0 || ps.AwayPlan == nil { // a plan that is not made yet will have it
			continue
		}
		for _, n := range w.dangerAheadLocked(ps, d) {
			n.InSec, n.BySec = n.InSec+ps.OfflineSec, n.BySec+ps.OfflineSec
			ps.AwayPlan = append(ps.AwayPlan, n)
		}
		for i := range ps.Phones {
			ps.Phones[i].next = 0
		}
		ps.Dirty = true
	}
}

// strikePlacesLocked is the moment itself, for everyone who did not shield their places.
func (w *World) strikePlacesLocked(d skyDanger) {
	blast, did := &catalog.Sky.Nova.Blast, d.did()
	defer delete(w.sky.Shields, d.star.ID)
	for id, at := range w.risksAtLocked(d.star) {
		ps := w.players[id]
		left := unshielded(at)
		if len(left) < len(at) {
			held := slices.DeleteFunc(slices.Clone(at), func(r catalog.SkyRisk) bool { return !r.Shielded })
			w.pushEvent(ps, "success", fmt.Sprintf("%s. The shields of %s held.", did, riskNames(held)))
		}
		if len(left) == 0 {
			continue
		}
		reached := map[string]bool{}
		for _, r := range left {
			reached[r.ID] = true
		}
		for i := len(ps.Outposts) - 1; i >= 0; i-- {
			op := ps.Outposts[i]
			switch {
			case !reached[op.ID]:
			case op.Hex == nil:
				ps.Outposts = slices.Delete(ps.Outposts, i, i+1)
				if !slices.ContainsFunc(ps.Outposts, func(o catalog.OutpostState) bool { return o.PlanetID == op.PlanetID }) {
					w.settlers[op.PlanetID] = slices.DeleteFunc(slices.Clone(w.settlers[op.PlanetID]), func(o *PlayerSession) bool { return o == ps })
				}
				w.pushEvent(ps, "danger", fmt.Sprintf("%s, and destroyed your outpost on %s.", did, op.PlanetName))
				w.sendGroundLocked(op.PlanetID)
			default:
				if l := w.releaseColonyLocked(ps, i, ps.ID); l.ruin() {
					w.pushEvent(ps, "danger", fmt.Sprintf("%s, and your colony on %s lies in ruins. For %.0f days, only you can settle there, at half the price.", did, op.PlanetName, catalog.Town.Care.ClaimDays))
				} else {
					w.pushEvent(ps, "danger", fmt.Sprintf("%s, and nobody had shielded %s. Its people run it themselves now, as %s. Earn their trust within %.0f days to win it back.", did, op.PlanetName, l.Name, catalog.Town.Care.Trust.Days))
				}
			}
		}
		for i := range w.sharedStructures {
			st := &w.sharedStructures[i]
			if st.OwnerID != id || !reached[st.ID] {
				continue
			}
			st.Raided = catalog.RaidDamage{Slower: max(st.Raided.Slower, blast.StationSlower), RepairSec: math.Max(st.Raided.RepairSec, blast.RepairHours*3600)}
			w.raidedStations[st.ID] = true
			w.saveStationLocked(st)
			w.pushEvent(ps, "danger", fmt.Sprintf("%s, and damaged %s. Repair it under Empire.", did, st.Name))
		}
		w.savePlayerLocked(context.Background(), ps)
	}
}
