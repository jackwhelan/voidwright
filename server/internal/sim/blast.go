package sim

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// What the burst of a star does to the places of pilots around it. Each pilot has a week to shield all of theirs at
// once, for nothing, from anywhere. Without that, outposts are destroyed, colonies are lost as by neglect, and stations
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
	for id, ps := range w.players {
		for i := range ps.Outposts {
			op := &ps.Outposts[i]
			if ly, ok := near[op.SystemID]; ok {
				kind := "outpost"
				if op.Hex != nil {
					kind = "colony"
				}
				out[id] = append(out[id], catalog.SkyRisk{Name: op.PlanetName, SystemID: op.SystemID, LY: ly, Kind: kind})
			}
		}
	}
	for i := range w.sharedStructures {
		st := &w.sharedStructures[i]
		if ly, ok := near[st.SystemID]; ok && w.players[st.OwnerID] != nil {
			out[st.OwnerID] = append(out[st.OwnerID], catalog.SkyRisk{Name: st.Name, SystemID: st.SystemID, LY: ly, Kind: "station"})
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

// shieldPlacesLocked covers all that a pilot has near the star, also what they build there later.
func (w *World) shieldPlacesLocked(ps *PlayerSession) *CmdError {
	e := w.sky.Now
	if e == nil || e.phase() != catalog.SkySwell || len(w.skyPlay.risks[ps.ID]) == 0 {
		return &CmdError{Code: "INVALID_STATE", Message: "Nothing of yours is in danger from a star now."}
	}
	if p := e.partOf(ps.ID); !p.Shielded {
		p.Shielded = true
		w.pushEvent(ps, "success", "Your places are shielded. They will stand when "+w.stars[e.sys()].Name+" bursts.")
		w.saveSkyLocked()
	}
	return nil
}

// inDangerLocked is what a pilot would lose, and in how many seconds.
func (w *World) inDangerLocked(ps *PlayerSession) ([]catalog.SkyRisk, float64) {
	e := w.sky.Now
	if e == nil || e.phase() != catalog.SkySwell || e.Parts[ps.ID] != nil && e.Parts[ps.ID].Shielded {
		return nil, 0
	}
	return w.skyPlay.risks[ps.ID], float64(e.nextMs()-w.now().UnixMilli()) / 1000
}

// blastAheadLocked is what a phone says of a star while its pilot is away.
func (w *World) blastAheadLocked(ps *PlayerSession) (out []catalog.AheadNote) {
	at, left := w.inDangerLocked(ps)
	if len(at) == 0 || w.solo && left > catalog.Sky.SoloAwayHours*3600 { // a solo game stands still before then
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
		if p := e.Parts[id]; p != nil && p.Shielded {
			w.pushEvent(ps, "success", fmt.Sprintf("%s burst. Your shields held, and nothing of yours was lost.", star.Name))
			continue
		}
		reached := map[string]bool{}
		for _, r := range at {
			reached[r.SystemID] = true
		}
		for i := len(ps.Outposts) - 1; i >= 0; i-- {
			op := ps.Outposts[i]
			switch {
			case !reached[op.SystemID]:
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
			if st.OwnerID != id || !reached[st.SystemID] {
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
