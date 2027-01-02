package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// What the burst of a star does to the places of pilots around it. Each pilot has a week to shield theirs for
// credits, from anywhere. Without that, outposts are destroyed, colonies are lost as by neglect, and stations
// are damaged. Ships, monuments, warehouses and everything in the Core are safe.

// risksAtLocked are the places that a star would reach, by owner.
func (w *World) risksAtLocked(star catalog.StarSystemDef) map[string][]catalog.SkyRisk {
	near := map[string]float64{}
	w.starIndex.Near(star.X, star.Y, catalog.Sky.Nova.Blast.ReachLY, func(s catalog.StarSystemDef, ly float64) {
		if s.Security != catalog.SecurityCore {
			near[s.ID] = math.Ceil(ly)
		}
	})
	out := map[string][]catalog.SkyRisk{}
	add := func(ps *PlayerSession, h holding, kind string) {
		r := catalog.SkyRisk{ID: h.id, Name: h.name, SystemID: h.sysID, LY: near[h.sysID], Kind: kind, Cost: w.shieldPriceLocked(&h)}
		if e := w.sky.Now; e != nil && e.Parts[ps.ID] != nil {
			r.Shielded = slices.Contains(e.Parts[ps.ID].Shielded, h.id)
		}
		out[ps.ID] = append(out[ps.ID], r)
	}
	for _, ps := range w.players {
		for i := range ps.Outposts {
			if op := &ps.Outposts[i]; near[op.SystemID] > 0 {
				kind := "outpost"
				if op.Hex != nil {
					kind = "colony"
				}
				add(ps, outpostHolding(op), kind)
			}
		}
	}
	for i := range w.sharedStructures {
		if st := &w.sharedStructures[i]; near[st.SystemID] > 0 && w.players[st.OwnerID] != nil {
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
	if e := w.sky.Now; e != nil && e.phase() == catalog.SkySwell {
		w.skyPlay.risks = w.risksAtLocked(w.stars[e.sys()])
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
		IDs  []string `json:"ids"`
		Most int64    `json:"most"`
	}
	_ = json.Unmarshal(raw, &c)
	w.findRisksLocked() // with today's prices
	var chosen []catalog.SkyRisk
	cost := int64(0)
	for _, r := range unshielded(w.skyPlay.risks[ps.ID]) {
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
	p := w.sky.Now.partOf(ps.ID)
	for _, r := range chosen {
		p.Shielded = append(p.Shielded, r.ID)
	}
	w.findRisksLocked()
	ps.Dirty = true
	w.pushEvent(ps, "success", fmt.Sprintf("%s shielded for %s cr, and will stand when %s bursts.", riskNames(chosen)+map[bool]string{true: " are", false: " is"}[len(chosen) > 1], commas(cost), w.stars[w.sky.Now.sys()].Name))
	w.saveSkyLocked()
	w.savePlayerLocked(context.Background(), ps) // both, so that nobody pays for nothing
	return nil
}

// inDangerLocked is what a pilot would lose, and in how many seconds.
func (w *World) inDangerLocked(ps *PlayerSession) ([]catalog.SkyRisk, float64) {
	e := w.sky.Now
	if e == nil || e.phase() != catalog.SkySwell {
		return nil, 0
	}
	return unshielded(w.skyPlay.risks[ps.ID]), float64(e.nextMs()-w.now().UnixMilli()) / 1000
}

// blastAheadLocked is what a phone says of a star while its pilot is away.
func (w *World) blastAheadLocked(ps *PlayerSession) (out []catalog.AheadNote) {
	at, left := w.inDangerLocked(ps)
	if len(at) == 0 {
		return nil
	}
	for _, days := range []float64{3, 1} {
		in := left - days*daySec
		if in <= 0 {
			if days > 1 {
				continue
			}
			in = left / 2
		}
		out = append(out, catalog.AheadNote{Kind: catalog.AheadColony, InSec: in, BySec: left, Title: "A star is about to burst",
			Text: fmt.Sprintf("It destroys %s by %s. Open the game to shield your places.", riskNames(at), catalog.AheadTime)})
	}
	return out
}

// warnAwayLocked tells the phones of those who were away when a star began to swell.
func (w *World) warnAwayLocked() {
	for id := range w.skyPlay.risks {
		ps := w.players[id]
		if ps.Online || len(ps.Phones) == 0 || ps.AwayPlan == nil { // a plan that is not made yet will have it
			continue
		}
		for _, n := range w.blastAheadLocked(ps) {
			n.InSec, n.BySec = n.InSec+ps.OfflineSec, n.BySec+ps.OfflineSec
			ps.AwayPlan = append(ps.AwayPlan, n)
		}
		for i := range ps.Phones {
			ps.Phones[i].next = 0
		}
		ps.Dirty = true
	}
}

// strikePlacesLocked is the burst itself, for everyone who did not shield their places.
func (w *World) strikePlacesLocked(e *skyEvent, star catalog.StarSystemDef) {
	blast := &catalog.Sky.Nova.Blast
	for id, at := range w.risksAtLocked(star) {
		ps := w.players[id]
		left := unshielded(at)
		if len(left) < len(at) {
			held := slices.DeleteFunc(slices.Clone(at), func(r catalog.SkyRisk) bool { return !r.Shielded })
			w.pushEvent(ps, "success", fmt.Sprintf("%s burst. The shields of %s held.", star.Name, riskNames(held)))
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
				w.pushEvent(ps, "danger", fmt.Sprintf("%s burst, and destroyed your outpost on %s.", star.Name, op.PlanetName))
				w.sendGroundLocked(op.PlanetID)
			default:
				if l := w.releaseColonyLocked(ps, i, ps.ID); l.ruin() {
					w.pushEvent(ps, "danger", fmt.Sprintf("%s burst, and your colony on %s lies in ruins. For %.0f days, only you can settle there, at half the price.", star.Name, op.PlanetName, catalog.Town.Care.ClaimDays))
				} else {
					w.pushEvent(ps, "danger", fmt.Sprintf("%s burst, and nobody had shielded %s. Its people run it themselves now, as %s. Earn their trust within %.0f days to win it back.", star.Name, op.PlanetName, l.Name, catalog.Town.Care.Trust.Days))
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
			w.pushEvent(ps, "danger", fmt.Sprintf("%s burst, and damaged %s. Repair it under Empire.", star.Name, st.Name))
		}
		w.savePlayerLocked(context.Background(), ps)
	}
}
