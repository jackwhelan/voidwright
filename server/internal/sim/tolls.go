package sim

import (
	"context"
	"fmt"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

type relayToll struct {
	ownerID string
	amount  int64
}

// relayTollsLocked lists the tolls due for a relay jump, one per end of the link.
// An end is free when the player or a friend who lets them use it owns a relay there, or it is the Cradle Prime anchor or a repaired Precursor relay;
// otherwise the cheapest public relay in that system is used.
// Mirrors getRelayToll in src/sim-core/queries.ts.
func (w *World) relayTollsLocked(playerID, fromID, toID string) []relayToll {
	var due []relayToll
	for _, sysID := range [2]string{fromID, toID} {
		if sysID == catalog.CoreHomeSystemID || w.relayRepairedLocked(sysID) {
			continue
		}
		var best *catalog.SharedModularStructure
		for i := range w.sharedStructures {
			st := &w.sharedStructures[i]
			if !st.HasJumpRelay || st.SystemID != sysID {
				continue
			}
			if st.OwnerID == playerID || w.friendsLocked(st.OwnerID, playerID) && st.AccessMode != catalog.AccessPrivate {
				best = nil
				break
			}
			if st.AccessMode == catalog.AccessPublic && (best == nil || st.TollCredits < best.TollCredits) {
				best = st
			}
		}
		if best != nil && best.TollCredits > 0 {
			due = append(due, relayToll{ownerID: best.OwnerID, amount: best.TollCredits})
		}
	}
	return due
}

func totalToll(tolls []relayToll) int64 {
	var sum int64
	for _, t := range tolls {
		sum += t.amount
	}
	return sum
}

// payRelayTollsLocked charges the tolls as the ship departs. It reports false, charging
// nothing, if the link has closed, costs more than was quoted, or can no longer be afforded.
func (w *World) payRelayTollsLocked(ps *PlayerSession, fromID, toID string, quoted int64) bool {
	if !w.isRelayLinkedLocked(ps.ID, fromID, toID) {
		w.pushEvent(ps, "warn", "Jump aborted: the Jump Relay link closed.")
		return false
	}
	tolls := w.relayTollsLocked(ps.ID, fromID, toID)
	total := totalToll(tolls)
	if total > quoted {
		w.pushEvent(ps, "warn", fmt.Sprintf("Jump aborted: the relay toll rose to %d cr.", total))
		return false
	}
	if ps.Player.Credits < total {
		w.pushEvent(ps, "warn", fmt.Sprintf("Jump aborted: need %d cr for the relay toll.", total))
		return false
	}
	ctx := context.Background()
	for _, t := range tolls {
		ps.Player.Credits -= t.amount
		account, owner := w.payOwnerLocked(t.ownerID, t.amount)
		if owner != nil {
			w.pushEvent(owner, "info", fmt.Sprintf("%s paid your %d cr relay toll.", ps.Callsign, t.amount))
			w.savePlayerLocked(ctx, owner)
		}
		w.recordLedger(ctx, "relay_toll", moveEntries("player:"+ps.ID, account, "credits", t.amount))
	}
	for i := range w.sharedStructures {
		if st := &w.sharedStructures[i]; st.HasJumpRelay && (st.SystemID == fromID || st.SystemID == toID) {
			w.useStationLocked(st)
		}
	}
	if total > 0 {
		w.pushEvent(ps, "info", fmt.Sprintf("Paid %d cr in relay tolls.", total))
	}
	return true
}
