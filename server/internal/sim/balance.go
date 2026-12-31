package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"math"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// The exchange's allowance follows the money supply. Once a day the server compares the credits
// each active player holds with a week earlier, and buys less from everyone if they grew too fast
// or more if they shrank. Solo has no shared supply to protect, so it keeps the normal allowance.

const (
	balanceStateKey = "economyBalance"
	daySec          = 24 * 3600
)

// balanceState is saved as one value.
type balanceState struct {
	Percent int            `json:"percent"`         // of the normal allowance
	Fixed   bool           `json:"fixed,omitempty"` // set by an operator, so the server leaves it alone
	Samples []supplySample `json:"samples"`         // oldest first
}

// supplySample is what active players held at the start of a day.
type supplySample struct {
	Day     int64 `json:"day"` // since 1970, UTC
	Credits int64 `json:"credits"`
	Players int   `json:"players"`
}

func (s supplySample) perPlayer() float64 { return float64(s.Credits) / float64(max(1, s.Players)) }

func (w *World) loadBalanceLocked(ctx context.Context) error {
	w.balance.Percent = 100
	if w.store == nil {
		return nil
	}
	js, err := w.store.LoadWorldState(ctx, balanceStateKey)
	if err != nil || js == "" {
		return err
	}
	if err := json.Unmarshal([]byte(js), &w.balance); err != nil {
		return fmt.Errorf("economy balance: %w", err)
	}
	b := catalog.Rules.Market.Balance
	w.balance.Percent = min(max(w.balance.Percent, b.MinPercent), b.MaxPercent)
	return nil
}

func (w *World) saveBalanceLocked() {
	if w.store == nil {
		return
	}
	js, _ := json.Marshal(w.balance)
	w.saved("economy balance", w.store.SaveWorldState(context.Background(), balanceStateKey, string(js)))
}

// allowanceLocked is the most the exchange will pay a player, and how much of that returns an hour.
func (w *World) allowanceLocked() (most, perHour float64) {
	m, share := catalog.Rules.Market, float64(w.balance.Percent)/100
	return m.AllowanceMax * share, m.AllowancePerHour * share
}

// heldShareLocked is how much of the allowance a pilot gets for the credits they hold. Those who only save would
// otherwise pile up credits without end, and push down what everyone else can sell. It is part of the automatic
// allowance, so solo and an operator's fixed amount leave it out.
func (w *World) heldShareLocked(ps *PlayerSession) float64 {
	full := catalog.Rules.Market.Balance.FullCredits
	if w.balance.Fixed || float64(ps.Player.Credits) <= full {
		return 1
	}
	return full / float64(ps.Player.Credits)
}

func (ps *PlayerSession) activeWithin(days int) bool {
	return ps.Online || ps.OfflineSec < float64(days)*daySec
}

// activeSupplyLocked adds up the credits of players seen lately, with those locked in their orders and contracts.
func (w *World) activeSupplyLocked() supplySample {
	var s supplySample
	active := func(id string) bool {
		ps := w.players[id]
		return ps != nil && ps.activeWithin(catalog.Rules.Market.Balance.Days)
	}
	for id, ps := range w.players {
		if active(id) {
			s.Players++
			s.Credits += ps.Player.Credits
		}
	}
	for _, o := range w.orders {
		if o.Side == "buy" && active(o.OwnerID) {
			s.Credits += o.Price * int64(o.Remaining)
		}
	}
	for _, ct := range w.contracts {
		if (ct.Status == "open" || ct.Status == "accepted") && active(ct.IssuerID) {
			s.Credits += ct.RewardCredits
		}
		if ct.Status == "accepted" && ct.AssigneeID != nil && active(*ct.AssigneeID) {
			s.Credits += ct.CollateralCredits
		}
	}
	return s
}

// balanceEconomyLocked takes the day's sample and adjusts the allowance, once each UTC day.
func (w *World) balanceEconomyLocked() {
	today, st := w.now().Unix()/daySec, &w.balance
	if n := len(st.Samples); n > 0 && st.Samples[n-1].Day >= today {
		return
	}
	s := w.activeSupplyLocked()
	if s.Players == 0 {
		return // nobody to compare with
	}
	s.Day = today
	st.Samples = append(st.Samples, s)
	b := catalog.Rules.Market.Balance
	// Keep one sample that is a full week old, and everything since.
	for len(st.Samples) > 1 && st.Samples[1].Day <= today-int64(b.Days) {
		st.Samples = st.Samples[1:]
	}
	if before := st.Samples[0]; !st.Fixed && before.Day <= today-int64(b.Days) && before.Credits > 0 {
		switch then, now := before.perPlayer(), s.perPlayer(); {
		case now > then*(1+b.Tolerance):
			st.Percent = max(b.MinPercent, st.Percent-b.StepPercent)
		case now < then*(1-b.Tolerance):
			st.Percent = min(b.MaxPercent, st.Percent+b.StepPercent)
		}
	}
	w.saveBalanceLocked()
}

// ignoreGrantLocked keeps an operator's gift from looking like growth, by treating it as if the player had always had it.
func (w *World) ignoreGrantLocked(ps *PlayerSession, credits int64) {
	if len(w.balance.Samples) == 0 || !ps.activeWithin(catalog.Rules.Market.Balance.Days) {
		return
	}
	for i := range w.balance.Samples {
		w.balance.Samples[i].Credits += credits
	}
	w.saveBalanceLocked()
}

// SetAllowance fixes the exchange's allowance at a percentage of normal, or hands it back to the server when percent is 0.
func (w *World) SetAllowance(percent int) (string, error) {
	b := catalog.Rules.Market.Balance
	if percent != 0 && (percent < b.MinPercent || percent > b.MaxPercent) {
		return "", fmt.Errorf("the allowance must be %d to %d percent of normal, or auto", b.MinPercent, b.MaxPercent)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.balance.Fixed = percent != 0; w.balance.Fixed {
		w.balance.Percent = percent
	}
	w.saveBalanceLocked()
	return "The exchange " + w.allowanceTextLocked(), nil
}

func (w *World) allowanceTextLocked() string {
	most, perHour := w.allowanceLocked()
	how := "adjusted automatically"
	if w.balance.Fixed {
		how = "fixed by an operator"
	}
	return fmt.Sprintf("buys up to %s cr from each player, refilling by %s an hour: %d%% of normal, %s",
		commas(int64(math.Round(most))), commas(int64(math.Round(perHour))), w.balance.Percent, how)
}
