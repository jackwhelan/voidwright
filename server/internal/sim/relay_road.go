package sim

import (
	"context"
	"fmt"
	"math"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// relayFuel is what one relay jump burns.
func relayFuel(from, to catalog.StarSystemDef, stats catalog.ComputedShipStats) int {
	return catalog.JumpFuelCost(starDist(from, to), stats.FuelPerLY, from.ClusterID != to.ClusterID, true)
}

func relaySeconds(from, to catalog.StarSystemDef) float64 {
	return float64(catalog.ComputeJumpDurationSec(starDist(from, to), from.ClusterID != to.ClusterID, true))
}

// startRelayRoadLocked starts a trip along several linked relays in one go. It costs the fuel and
// tolls of every jump, each taken as that jump starts, but a pilot must have enough for all of them.
func (w *World) startRelayRoadLocked(ps *PlayerSession, stats catalog.ComputedShipStats, route []string, maxToll *int64) *CmdError {
	if ps.Expedition != nil {
		return &CmdError{Code: "CONFLICT", Message: "Bring your rover back aboard before jumping."}
	}
	if len(route) > catalog.Rules.Travel.MaxRelayStops {
		return &CmdError{Code: "INVALID_INPUT", Message: fmt.Sprintf("One trip can pass at most %d relays.", catalog.Rules.Travel.MaxRelayStops)}
	}
	ends := w.relayEndsLocked(ps.ID)
	from := w.stars[ps.CurrentSystemID]
	stops, fuel, toll := make([]catalog.RelayStop, 0, len(route)), 0, int64(0)
	for _, id := range route {
		to, ok := w.stars[id]
		if !ok || id == from.ID {
			return &CmdError{Code: "INVALID_INPUT", Message: "Invalid jump target."}
		}
		if !ps.knows(id) {
			return &CmdError{Code: "FORBIDDEN", Message: to.Name + " is uncharted."}
		}
		reachA, okA := ends[from.ID]
		reachB, okB := ends[id]
		if !okA || !okB || starDist(from, to) > math.Min(reachA, reachB) {
			return &CmdError{Code: "OUT_OF_RANGE", Message: fmt.Sprintf("No relay link from %s to %s.", from.Name, to.Name)}
		}
		due := totalToll(w.relayTollsLocked(ps.ID, from.ID, id))
		stops = append(stops, catalog.RelayStop{SystemID: id, TollCredits: due})
		fuel += relayFuel(from, to, stats)
		toll += due
		from = to
	}
	if ps.Player.Fuel < float64(fuel) {
		return &CmdError{Code: "INSUFFICIENT_FUEL", Message: fmt.Sprintf("Need %d fuel for the whole trip.", fuel)}
	}
	if maxToll != nil && toll > *maxToll {
		return &CmdError{Code: "CONFLICT", Message: fmt.Sprintf("Relay tolls are now %d cr. Check the route and jump again.", toll)}
	}
	if ps.Player.Credits < toll {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("Need %d cr for the relay tolls.", toll)}
	}
	cur, first := w.stars[ps.CurrentSystemID], w.stars[route[0]]
	ps.Player.DockedStationID = nil
	ps.Player.Order = catalog.ShipOrder{Type: "IDLE"}
	ps.Player.JumpSpool = &catalog.JumpSpoolState{
		TargetSystemID: first.ID, Remaining: catalog.Rules.Travel.SpoolSec, Duration: catalog.Rules.Travel.SpoolSec,
		FuelCost: relayFuel(cur, first, stats), TransitDuration: relaySeconds(cur, first),
		IsRelayJump: true, TollCredits: stops[0].TollCredits, Stops: stops[1:],
	}
	return nil
}

// passRelayLocked sends a ship that has reached a relay on to its next one, without stopping. It
// reports false if there is none, or the way on has changed, and the ship then comes out here.
func (w *World) passRelayLocked(ps *PlayerSession, stats catalog.ComputedShipStats) bool {
	jt := ps.Player.JumpTransit
	if len(jt.Stops) == 0 {
		return false
	}
	from, to := w.stars[jt.TargetSystemID], w.stars[jt.Stops[0].SystemID]
	fuel := float64(relayFuel(from, to, stats))
	if ps.Player.Fuel < fuel {
		w.pushEvent(ps, "warn", "Jump aborted: not enough fuel to travel on.")
		return false
	}
	if !w.payRelayTollsLocked(ps, from.ID, to.ID, jt.Stops[0].TollCredits) {
		return false
	}
	ps.Player.Fuel -= fuel
	ps.crossedGulf(jt, from)
	next := newTransit(from, to, relaySeconds(from, to), true, jt.Stops[1:])
	next.Elapsed = jt.Elapsed - jt.Duration
	ps.Player.JumpTransit = next
	w.pushEvent(ps, "info", "Passed the relay in "+from.Name+".")
	w.savePlayerLocked(context.Background(), ps)
	return true
}

func newTransit(from, to catalog.StarSystemDef, seconds float64, relay bool, stops []catalog.RelayStop) *catalog.JumpTransitState {
	return &catalog.JumpTransitState{
		FromSystemID: from.ID, FromSystemName: from.Name, FromX: from.X, FromY: from.Y,
		TargetSystemID: to.ID, TargetSystemName: to.Name, TargetClusterName: to.ClusterName, TargetX: to.X, TargetY: to.Y,
		DistanceLY: starDist(from, to), Duration: seconds,
		IsGulfCrossing: from.ClusterID != to.ClusterID, IsRelayJump: relay, Stops: stops,
	}
}

// cancelJumpLocked stops a drive that is charging, or has a ship on a relay road come out at the next relay.
func (w *World) cancelJumpLocked(ps *PlayerSession) {
	ps.Player.JumpSpool = nil
	if jt := ps.Player.JumpTransit; jt != nil && len(jt.Stops) > 0 {
		short := *jt
		short.Stops = nil
		ps.Player.JumpTransit = &short
		w.pushEvent(ps, "info", "You will come out in "+jt.TargetSystemName+".")
	}
}
