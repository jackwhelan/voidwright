package sim

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// MaxCreditGrant bounds one operator grant, to catch typos.
const MaxCreditGrant = 1_000_000_000

var (
	ErrPlayerNotFound = errors.New("no player has that callsign")
	ErrInvalidGrant   = fmt.Errorf("amount must be between 1 and %d credits", int64(MaxCreditGrant))
)

// GrantCredits gives a player credits on the operator's behalf, online or not,
// and returns their exact callsign and new balance.
func (w *World) GrantCredits(callsign string, amount int64) (string, int64, error) {
	if amount < 1 || amount > MaxCreditGrant {
		return "", 0, ErrInvalidGrant
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, ps := range w.players {
		if !strings.EqualFold(ps.Callsign, strings.TrimSpace(callsign)) {
			continue
		}
		ctx := context.Background()
		ps.Player.Credits += amount
		w.recordLedger(ctx, "admin_grant", moveEntries("npc:admin", "player:"+ps.ID, "credits", amount))
		w.pushEvent(ps, "success", fmt.Sprintf("Shard operator granted you %d cr.", amount))
		w.savePlayerLocked(ctx, ps)
		return ps.Callsign, ps.Player.Credits, nil
	}
	return "", 0, ErrPlayerNotFound
}
