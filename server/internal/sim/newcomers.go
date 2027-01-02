package sim

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// Anyone can make guests by the dozen, so for their first day they cannot pass what they have to
// others. Otherwise one person could pour the starting credits and first earnings of many guests
// into one pilot. A password lifts it at once. Guests can still receive, sell, buy and work.

// newcomerFor is how long a pilot counts as new.
const newcomerFor = 24 * time.Hour

// newcomerGifts is how many credits' worth a new pilot with a password can send others in that time.
const newcomerGifts = 10_000

// fairTimes is how far from its base price a new guest may trade a good with another pilot:
// at most this many times as much when they buy, and at least one part in this many when they sell.
const fairTimes = 3

// bornAtMs is when a pilot was made, which their ID says. It is 0 for any other ID.
func bornAtMs(id string) int64 {
	made, _, _ := strings.Cut(strings.TrimPrefix(id, "p-"), "-")
	ms, err := strconv.ParseInt(made, 10, 64)
	if err != nil || !strings.HasPrefix(id, "p-") {
		return 0
	}
	return ms
}

// newUntilMsLocked is when a pilot stops being new, or 0 if they are not.
func (w *World) newUntilMsLocked(ps *PlayerSession) int64 {
	until := bornAtMs(ps.ID) + newcomerFor.Milliseconds()
	if w.solo || w.now().UnixMilli() >= until {
		return 0
	}
	return until
}

func (w *World) newGuestLocked(ps *PlayerSession) bool { return ps.Guest && w.newUntilMsLocked(ps) > 0 }

// newGuestErr says what a guest cannot do yet, such as "send credits", and what to do about it.
func newGuestErr(what string) *CmdError {
	return &CmdError{Code: "NEW_GUEST", Message: fmt.Sprintf("Guests can %s after their first day. Keep your pilot with a password in settings to do it now.", what)}
}

// mayGiveLocked checks a gift of credits and goods, worth this much in all.
func (w *World) mayGiveLocked(ps *PlayerSession, worth int64) *CmdError {
	if w.newGuestLocked(ps) {
		return newGuestErr("send credits and goods")
	}
	if left := newcomerGifts - ps.GaveNew; w.newUntilMsLocked(ps) > 0 && worth > left {
		return &CmdError{Code: "LIMIT", Message: fmt.Sprintf("On your first day you can send credits and goods worth %s cr. You have %s cr left.", commas(newcomerGifts), commas(left))}
	}
	return nil
}

func goodsValue(rid catalog.ResourceID, units int) int64 {
	return catalog.Resources[rid].BasePrice * int64(units)
}

// givesAwayLocked says if a trade with another pilot at this price would be a gift by a new guest.
func (w *World) givesAwayLocked(ps *PlayerSession, side string, rid catalog.ResourceID, price int64) bool {
	if !w.newGuestLocked(ps) {
		return false
	}
	base := catalog.Resources[rid].BasePrice
	return side == "buy" && price > base*fairTimes || side == "sell" && price*fairTimes < base
}

// mayAcceptLocked keeps a new guest from jobs that could hand over what they have: with a deposit to
// forfeit, or that pay far less than the goods are worth.
func (w *World) mayAcceptLocked(ps *PlayerSession, ct *catalog.ContractItem) *CmdError {
	if !w.newGuestLocked(ps) {
		return nil
	}
	if ct.CollateralCredits > 0 {
		return newGuestErr("take jobs with a deposit")
	}
	if ct.Kind == "haul" && ct.RewardCredits*fairTimes < goodsValue(ct.ResourceID, ct.Quantity) {
		return newGuestErr("take jobs that pay so little for the goods")
	}
	return nil
}

// mayPayTollsLocked keeps a new guest from paying another pilot more than NPCs ever ask.
func (w *World) mayPayTollsLocked(ps *PlayerSession, tolls []relayToll) *CmdError {
	most := catalog.NPCs.TollByHazard[len(catalog.NPCs.TollByHazard)-1]
	for _, t := range tolls {
		if t.amount > most && w.newGuestLocked(ps) {
			return newGuestErr(fmt.Sprintf("pay relay tolls above %d cr", most))
		}
	}
	return nil
}
