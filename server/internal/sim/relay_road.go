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

// relayFill is how one relay jump is fuelled: the tank first, then whatever the pilot chose.
type relayFill struct {
	tank      float64 // what is left in it
	deuterium int
	credits   int64
}

// fillRelay mirrors fillRelay in src/sim-core/queries.ts.
func fillRelay(tank float64, need int, from string) (relayFill, bool) {
	short := float64(need) - tank
	switch {
	case short <= 0:
		return relayFill{tank: -short}, true
	case from == catalog.FuelDeuterium:
		units := int(math.Ceil(short / catalog.Rules.Services.DeuteriumFuelYield))
		return relayFill{tank: float64(units)*catalog.Rules.Services.DeuteriumFuelYield - short, deuterium: units}, true
	case from == catalog.FuelCredits:
		bought := math.Ceil(short)
		return relayFill{tank: bought - short, credits: int64(math.Ceil(bought * catalog.Rules.Travel.RelayFuelPrice))}, true
	}
	return relayFill{}, false
}

// departByRelayLocked pays a relay jump's fuel and toll. It reports false, taking nothing, if the
// pilot can no longer cover them or the link has changed.
func (w *World) departByRelayLocked(ps *PlayerSession, from, to catalog.StarSystemDef, need int, fuelFrom string, quoted int64) bool {
	fill, ok := fillRelay(ps.Player.Fuel, need, fuelFrom)
	if !ok || fill.deuterium > ps.Player.Cargo[catalog.ResourceDeuterium] {
		w.pushEvent(ps, "warn", "Jump aborted: not enough fuel to travel on.")
		return false
	}
	if fill.credits > 0 && ps.Player.Credits < fill.credits+totalToll(w.relayTollsLocked(ps.ID, from.ID, to.ID)) {
		w.pushEvent(ps, "warn", fmt.Sprintf("Jump aborted: need %d cr for fuel.", fill.credits))
		return false
	}
	if !w.payRelayTollsLocked(ps, from.ID, to.ID, quoted) {
		return false
	}
	ps.Player.Fuel = fill.tank
	if fill.deuterium > 0 {
		takeGoods(ps.Player.Cargo, catalog.ResourceDeuterium, fill.deuterium)
		w.pushEvent(ps, "info", fmt.Sprintf("Used %d Deuterium Ice as fuel.", fill.deuterium))
	}
	if fill.credits > 0 {
		ps.Player.Credits -= fill.credits
		w.recordLedger(context.Background(), "refuel", moveEntries("player:"+ps.ID, "npc:exchange", "credits", fill.credits))
		w.pushEvent(ps, "info", fmt.Sprintf("Paid %d cr for fuel.", fill.credits))
	}
	return true
}

// startRelayRoadLocked starts a trip along several linked relays in one go. It costs the fuel and
// tolls of every jump, each taken as that jump starts, but a pilot must have enough for all of them.
// fuelFrom is what to use when the tank runs short, if anything.
func (w *World) startRelayRoadLocked(ps *PlayerSession, stats catalog.ComputedShipStats, route []string, fuelFrom string, maxToll *int64) *CmdError {
	if fuelFrom != "" && fuelFrom != catalog.FuelDeuterium && fuelFrom != catalog.FuelCredits {
		return &CmdError{Code: "INVALID_INPUT", Message: "Unknown fuel choice."}
	}
	if err := w.groundHoldsShipLocked(ps); err != nil {
		return err
	}
	if len(route) > catalog.Rules.Travel.MaxRelayStops {
		return &CmdError{Code: "INVALID_INPUT", Message: fmt.Sprintf("One trip can pass at most %d relays.", catalog.Rules.Travel.MaxRelayStops)}
	}
	ends := w.relayEndsLocked(ps.ID)
	from := w.stars[ps.CurrentSystemID]
	stops, toll := make([]catalog.RelayStop, 0, len(route)), int64(0)
	tank, deuterium, bought, covered := ps.Player.Fuel, 0, int64(0), true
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
		tolls := w.relayTollsLocked(ps.ID, from.ID, id)
		if err := w.mayPayTollsLocked(ps, tolls); err != nil {
			return err
		}
		due := totalToll(tolls)
		stops = append(stops, catalog.RelayStop{SystemID: id, TollCredits: due})
		fill, ok := fillRelay(tank, relayFuel(from, to, stats), fuelFrom)
		covered = covered && ok
		tank, deuterium, bought = fill.tank, deuterium+fill.deuterium, bought+fill.credits
		toll += due
		from = to
	}
	if !covered || deuterium > ps.Player.Cargo[catalog.ResourceDeuterium] {
		return &CmdError{Code: "INSUFFICIENT_FUEL", Message: "Not enough fuel for the whole trip."}
	}
	if maxToll != nil && toll > *maxToll {
		return &CmdError{Code: "CONFLICT", Message: fmt.Sprintf("Relay tolls are now %d cr. Check the route and jump again.", toll)}
	}
	if ps.Player.Credits < toll+bought {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("Need %d cr for the whole trip.", toll+bought)}
	}
	cur, first := w.stars[ps.CurrentSystemID], w.stars[route[0]]
	ps.Player.DockedStationID = nil
	ps.Player.Order = catalog.ShipOrder{Type: "IDLE"}
	ps.Player.JumpSpool = &catalog.JumpSpoolState{
		TargetSystemID: first.ID, Remaining: spoolSec(ps), Duration: spoolSec(ps),
		FuelCost: relayFuel(cur, first, stats), TransitDuration: relaySeconds(cur, first),
		IsRelayJump: true, TollCredits: stops[0].TollCredits, Stops: stops[1:], FuelFrom: fuelFrom,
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
	if !w.departByRelayLocked(ps, from, to, relayFuel(from, to, stats), jt.FuelFrom, jt.Stops[0].TollCredits) {
		return false
	}
	ps.crossedGulf(jt, from)
	next := newTransit(from, to, relaySeconds(from, to), true, jt.Stops[1:])
	next.Elapsed, next.FuelFrom = jt.Elapsed-jt.Duration, jt.FuelFrom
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
	// Where a guest comes out is up to their captain.
	if jt := ps.Player.JumpTransit; jt != nil && len(jt.Stops) > 0 && !isAboard(&ps.Player) {
		short := *jt
		short.Stops = nil
		ps.Player.JumpTransit = &short
		w.pushEvent(ps, "info", "You will come out in "+jt.TargetSystemName+".")
	}
}
