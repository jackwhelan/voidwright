package sim

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// MaxCreditGrant bounds one operator grant, to catch typos.
const MaxCreditGrant = 1_000_000_000

// MaxItemGrant bounds one gift of goods, for the same reason.
const MaxItemGrant = 1_000_000

var (
	ErrPlayerNotFound  = errors.New("no player has that callsign")
	ErrInvalidGrant    = fmt.Errorf("amount must be between 1 and %d credits", int64(MaxCreditGrant))
	ErrUnknownItem     = errors.New("no item has that ID: run list-items to see them")
	ErrInvalidQuantity = fmt.Errorf("quantity must be between 1 and %d", MaxItemGrant)
	ErrOneOnly         = errors.New("a player can own only one of each module and ship")
)

// GrantCredits gives a player credits on the operator's behalf, online or not,
// and returns their exact callsign and new balance.
func (w *World) GrantCredits(callsign string, amount int64) (string, int64, error) {
	if amount < 1 || amount > MaxCreditGrant {
		return "", 0, ErrInvalidGrant
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	ps := w.playerNamedLocked(callsign)
	if ps == nil {
		return "", 0, ErrPlayerNotFound
	}
	ctx := context.Background()
	ps.Player.Credits += amount
	w.recordLedger(ctx, "admin_grant", moveEntries("npc:admin", "player:"+ps.ID, "credits", amount))
	w.ignoreGrantLocked(ps, amount)
	w.pushEvent(ps, "success", fmt.Sprintf("Shard operator granted you %d cr.", amount))
	w.savePlayerLocked(ctx, ps)
	return ps.Callsign, ps.Player.Credits, nil
}

func (w *World) playerNamedLocked(callsign string) *PlayerSession {
	for _, ps := range w.players {
		if strings.EqualFold(ps.Callsign, strings.TrimSpace(callsign)) {
			return ps
		}
	}
	return nil
}

// GrantItem gives a player goods, a module or a ship, online or not, and describes what they got.
// Goods go into the hold, and what does not fit goes to their warehouse at Cradle Prime.
func (w *World) GrantItem(callsign, itemID string, quantity int) (string, error) {
	if quantity < 1 || quantity > MaxItemGrant {
		return "", ErrInvalidQuantity
	}
	items := catalog.Items()
	i := slices.IndexFunc(items, func(it catalog.Item) bool { return strings.EqualFold(it.ID, strings.TrimSpace(itemID)) })
	if i < 0 {
		return "", ErrUnknownItem
	}
	item := items[i]
	w.mu.Lock()
	defer w.mu.Unlock()
	ps := w.playerNamedLocked(callsign)
	if ps == nil {
		return "", ErrPlayerNotFound
	}
	ctx, got := context.Background(), item.Name
	if item.Kind != catalog.ItemGoods {
		if quantity != 1 {
			return "", ErrOneOnly
		}
		if catalog.IsStarter(item.ID) || item.ID == string(catalog.HullVesper) {
			return "", fmt.Errorf("every pilot already has a free %s", item.Name)
		}
		if item.Kind == catalog.ItemShip && len(ps.Player.Ships) >= catalog.Rules.Fitting.MaxShips {
			return "", fmt.Errorf("%s has no room for another ship", ps.Callsign)
		}
	}
	switch item.Kind {
	case catalog.ItemGoods:
		rid := catalog.ResourceID(item.ID)
		fits := min(quantity, w.cargoFitLocked(ps, rid))
		if fits > 0 {
			ps.Player.Cargo[rid] += fits
		}
		ps.addToWarehouse(catalog.CoreHomeSystemID, rid, quantity-fits)
		w.recordLedger(ctx, "admin_grant", moveEntries("npc:admin", "player:"+ps.ID, item.ID, int64(quantity)))
		got = fmt.Sprintf("%d %s", quantity, item.Name)
		if fits < quantity {
			got += fmt.Sprintf(" (%d in the hold, %d in the warehouse at Cradle Prime)", fits, quantity-fits)
		}
	case catalog.ItemModule:
		ps.Player.Parts[item.ID]++
		syncOwned(&ps.Player)
	case catalog.ItemShip:
		addShip(&ps.Player, catalog.HullID(item.ID))
	}
	w.pushEvent(ps, "success", "Shard operator gave you "+got+".")
	w.savePlayerLocked(ctx, ps)
	return ps.Callsign + " got " + got, nil
}

// The switches an operator can set for a player.
const (
	SwitchMap  = "map"  // they see every system, as if they had charted it
	SwitchJump = "jump" // they jump to any system they know, at once and for free
)

// SetSwitch turns one of them on or off, and describes the result. With the map revealed, what a
// player charts is still recorded, so they keep it, and still earn data and first discoveries.
func (w *World) SetSwitch(callsign, name string, on bool) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	ps := w.playerNamedLocked(callsign)
	if ps == nil {
		return "", ErrPlayerNotFound
	}
	var news, result string
	switch name {
	case SwitchMap:
		ps.AllCharted = on
		news, result = "Shard operator revealed the whole map to you.", " now sees the whole map"
		if !on {
			news, result = "Your map shows only what you have charted again.", " now sees only what they have charted"
		}
	case SwitchJump:
		ps.InstantJump = on
		news, result = "Shard operator turned on instant jumps for you.", " now jumps instantly to any charted system"
		if !on {
			news, result = "Your jumps are back to normal.", " now jumps as normal"
		}
	default:
		return "", errors.New("unknown switch")
	}
	w.pushEvent(ps, "success", news)
	w.savePlayerLocked(context.Background(), ps)
	return ps.Callsign + result, nil
}

// knows reports whether a player can see a system on the map.
func (ps *PlayerSession) knows(sysID string) bool {
	return ps.AllCharted || ps.Charted[sysID] || ps.led
}
