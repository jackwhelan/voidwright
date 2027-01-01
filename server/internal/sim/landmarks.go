package sim

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

// Where landmarks are comes from the seed, in internal/universe. This is what players do with
// them.

const landmarksStateKey = "landmarks"

type relayRepair struct {
	Given   map[catalog.ResourceID]int `json:"given"`
	Helpers []catalog.RelayHelper      `json:"helpers"`
	Done    bool                       `json:"done,omitempty"`
}

// landmarkState is what players have changed. It is saved as one value.
type landmarkState struct {
	Relays map[string]*relayRepair `json:"relays"`          // by system ID
	Day    int64                   `json:"day"`             // that Sold is about
	Sold   map[string][]int        `json:"sold"`            // system ID -> swaps made of each offer
	Spent  map[string]int64        `json:"spent,omitempty"` // system ID -> credits its trader paid
}

func (w *World) loadLandmarksLocked(ctx context.Context) error {
	w.landmarks = universe.LandmarksOf(w.worldSeed)
	if w.store != nil {
		js, err := w.store.LoadWorldState(ctx, landmarksStateKey)
		if err != nil {
			return err
		}
		if js != "" {
			if err := json.Unmarshal([]byte(js), &w.landmarkState); err != nil {
				return fmt.Errorf("landmarks: %w", err)
			}
		}
	}
	if w.landmarkState.Relays == nil {
		w.landmarkState.Relays = map[string]*relayRepair{}
	}
	return nil
}

func (w *World) saveLandmarksLocked() {
	if w.store != nil {
		js, _ := json.Marshal(w.landmarkState)
		w.saved("landmarks", w.store.SaveWorldState(context.Background(), landmarksStateKey, string(js)))
	}
}

func (w *World) relayRepairedLocked(sysID string) bool {
	r := w.landmarkState.Relays[sysID]
	return r != nil && r.Done
}

func (w *World) repairedRelaysLocked() []string {
	out := []string{}
	for _, id := range slices.Sorted(maps.Keys(w.landmarkState.Relays)) {
		if w.landmarkState.Relays[id].Done {
			out = append(out, id)
		}
	}
	return out
}

// offersLocked are a trader's swaps today, less those already made.
func (w *World) offersLocked(star catalog.StarSystemDef) []catalog.TraderOffer {
	if day := w.now().UnixMilli() / 86_400_000; day != w.landmarkState.Day || w.landmarkState.Sold == nil {
		w.landmarkState.Day, w.landmarkState.Sold, w.landmarkState.Spent = day, map[string][]int{}, nil
	}
	offers := universe.TraderOffers(star, w.landmarkState.Day)
	for i, n := range w.landmarkState.Sold[star.ID] {
		if i < len(offers) {
			offers[i].Left = max(0, offers[i].Left-n)
		}
	}
	return offers
}

func (w *World) landmarkViewLocked(sysID string) *catalog.LandmarkView {
	kind, ok := w.landmarks.Sites[sysID]
	if !ok {
		return nil
	}
	star := w.stars[sysID]
	v := &catalog.LandmarkView{Kind: kind}
	switch kind {
	case catalog.LandmarkBlackHole:
		v.Name = "Black hole"
	case catalog.LandmarkRelay:
		v.Name, v.Need, v.Given = "Dead relay", universe.RelayGoods(star), map[catalog.ResourceID]int{}
		v.X, v.Y = universe.LandmarkSpot(star)
		if r := w.landmarkState.Relays[sysID]; r != nil {
			v.Given, v.Repaired = maps.Clone(r.Given), r.Done
			v.Helpers = slices.Clone(r.Helpers)
			slices.SortStableFunc(v.Helpers, func(a, b catalog.RelayHelper) int { return cmp.Compare(b.Units, a.Units) })
			v.Helpers = v.Helpers[:min(len(v.Helpers), 8)]
		}
		if v.Repaired {
			v.Name = "Precursor relay"
		}
	case catalog.LandmarkTrader:
		v.Name, v.Offers = universe.TraderName(star), w.offersLocked(star)
		v.Purse = catalog.Landmarks.Trader.Purse - w.landmarkState.Spent[sysID]
		v.X, v.Y = universe.LandmarkSpot(star)
	}
	return v
}

// atLandmarkLocked refuses unless the pilot is close to a landmark of that kind.
func (w *World) atLandmarkLocked(ps *PlayerSession, kind catalog.LandmarkKind, what string) *CmdError {
	if w.landmarks.Sites[ps.CurrentSystemID] == kind && ps.Player.JumpTransit == nil && ps.Player.DockedStationID == nil {
		x, y := universe.LandmarkSpot(w.stars[ps.CurrentSystemID])
		if math.Hypot(ps.Player.X-x, ps.Player.Y-y) <= catalog.Landmarks.UseRange {
			return nil
		}
	}
	return &CmdError{Code: "OUT_OF_RANGE", Message: "Fly close to " + what + " first."}
}

// repairRelayLocked hands over everything in the hold that the dead relay here still needs, except the goods of haul jobs.
func (w *World) repairRelayLocked(ps *PlayerSession) *CmdError {
	if err := w.atLandmarkLocked(ps, catalog.LandmarkRelay, "a dead relay"); err != nil {
		return err
	}
	sysID := ps.CurrentSystemID
	r := w.landmarkState.Relays[sysID]
	if r != nil && r.Done {
		return &CmdError{Code: "INVALID_STATE", Message: "This relay works already."}
	}
	if r == nil {
		r = &relayRepair{Given: map[catalog.ResourceID]int{}}
	}
	need, notTheirs, units, done := universe.RelayGoods(w.stars[sysID]), w.haulGoodsLocked(ps), 0, true
	for _, rid := range catalog.ResourceOrder {
		n := min(ps.Player.Cargo[rid]-notTheirs[rid], need[rid]-r.Given[rid])
		if n > 0 {
			takeGoods(ps.Player.Cargo, rid, n)
			r.Given[rid] += n
			units += n
			w.recordLedger(context.Background(), "repair_relay", moveEntries("player:"+ps.ID, "world:relay", string(rid), int64(n)))
		}
		done = done && r.Given[rid] >= need[rid]
	}
	if units == 0 {
		return &CmdError{Code: "INSUFFICIENT_ORE", Message: "You carry nothing of your own that this relay still needs."}
	}
	at := slices.IndexFunc(r.Helpers, func(h catalog.RelayHelper) bool { return h.ID == ps.ID })
	if at < 0 {
		r.Helpers, at = append(r.Helpers, catalog.RelayHelper{ID: ps.ID, Name: ps.Callsign}), len(r.Helpers)
	}
	r.Helpers[at].Units += units
	r.Done = done
	w.landmarkState.Relays[sysID] = r
	w.savePlayerLocked(context.Background(), ps)
	w.saveLandmarksLocked()
	if !done {
		w.pushEvent(ps, "success", fmt.Sprintf("Fitted %d units to the dead relay.", units))
		return nil
	}
	for _, other := range w.players {
		if other.Online {
			w.pushEvent(other, "success", fmt.Sprintf("%s finished repairing the Precursor relay in %s. Everyone can use it.", ps.Callsign, w.stars[sysID].Name))
		}
	}
	return nil
}

// traderServiceLocked sells fuel or repairs, as much as the pilot can pay for.
func (w *World) traderServiceLocked(ps *PlayerSession, stats catalog.ComputedShipStats, repair bool) *CmdError {
	if err := w.atLandmarkLocked(ps, catalog.LandmarkTrader, "a trader"); err != nil {
		return err
	}
	p, t := &ps.Player, catalog.Landmarks.Trader
	level, most, price, reason := &p.Fuel, stats.MaxFuel, t.FuelPrice, "trader_fuel"
	if repair {
		level, most, price, reason = &p.Hull, stats.MaxHull, t.RepairPrice, "trader_repair"
	}
	need := most - *level
	if need <= 0 {
		return &CmdError{Code: "INVALID_STATE", Message: "You need none."}
	}
	cost := int64(math.Ceil(need * price))
	if p.Credits < cost {
		need = math.Floor(float64(p.Credits) / price)
		cost = int64(math.Ceil(need * price))
		if need < 1 {
			return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: "Insufficient credits."}
		}
	}
	p.Credits -= cost
	*level = math.Min(most, *level+need)
	w.recordLedger(context.Background(), reason, moveEntries("player:"+ps.ID, "npc:trader", "credits", cost))
	return nil
}

func (w *World) traderSwapLocked(ps *PlayerSession, offer int, give, get catalog.ResourceID) *CmdError {
	if err := w.atLandmarkLocked(ps, catalog.LandmarkTrader, "a trader"); err != nil {
		return err
	}
	star := w.stars[ps.CurrentSystemID]
	offers := w.offersLocked(star)
	// The goods are checked too, as the offers change at midnight.
	if offer < 0 || offer >= len(offers) || offers[offer].Give != give || offers[offer].Get != get {
		return &CmdError{Code: "CONFLICT", Message: "The trader has other offers now."}
	}
	o := offers[offer]
	if o.Left <= 0 {
		return &CmdError{Code: "CONFLICT", Message: "The trader has no more of that today."}
	}
	if ps.Player.Cargo[o.Give] < o.Units {
		return &CmdError{Code: "INSUFFICIENT_ORE", Message: fmt.Sprintf("You need %d %s.", o.Units, catalog.Resources[o.Give].Name)}
	}
	takeGoods(ps.Player.Cargo, o.Give, o.Units)
	if w.cargoFitLocked(ps, o.Get) < o.Gets {
		ps.Player.Cargo[o.Give] += o.Units
		return &CmdError{Code: "CARGO_FULL", Message: "Make room in your hold first."}
	}
	ps.Player.Cargo[o.Get] += o.Gets
	ctx, me := context.Background(), "player:"+ps.ID
	w.recordLedger(ctx, "trader_swap", append(moveEntries(me, "npc:trader", string(o.Give), int64(o.Units)), moveEntries("npc:trader", me, string(o.Get), int64(o.Gets))...))
	sold := w.landmarkState.Sold[star.ID]
	if sold == nil {
		sold = make([]int, len(offers))
		w.landmarkState.Sold[star.ID] = sold
	}
	sold[offer]++
	w.savePlayerLocked(ctx, ps)
	w.saveLandmarksLocked()
	w.pushEvent(ps, "success", fmt.Sprintf("Swapped %d %s for %d %s.", o.Units, catalog.Resources[o.Give].Name, o.Gets, catalog.Resources[o.Get].Name))
	return nil
}

// traderBuysLocked sells goods from the hold to a trader, who pays well until their purse is empty. It counts
// towards the limit on new credits, like all that the game pays.
func (w *World) traderBuysLocked(ps *PlayerSession, rid catalog.ResourceID, units int) *CmdError {
	if err := w.atLandmarkLocked(ps, catalog.LandmarkTrader, "a trader"); err != nil {
		return err
	}
	res, ok := catalog.Resources[rid]
	if !ok || res.Made() {
		return &CmdError{Code: "INVALID_INPUT", Message: "The trader does not buy that."}
	}
	have := min(units, ps.Player.Cargo[rid])
	if have <= 0 {
		return &CmdError{Code: "INSUFFICIENT_ORE", Message: "There is none in your hold."}
	}
	star := w.stars[ps.CurrentSystemID]
	w.offersLocked(star) // a new day fills the purse
	left := float64(catalog.Landmarks.Trader.Purse - w.landmarkState.Spent[star.ID])
	each := catalog.Landmarks.Trader.BuysAt * float64(res.BasePrice)
	sold := min(have, int(math.Min(left, ps.ExchangeAllowance)/each+1e-9))
	if sold <= 0 {
		if left < each {
			return &CmdError{Code: "EXCHANGE_LIMIT", Message: "The trader has spent all they had for today."}
		}
		return &CmdError{Code: "EXCHANGE_LIMIT", Message: "You have sold all you can to the game for now." + w.onServer(" Sell to other pilots, or come back later.", " Come back later.")}
	}
	paid := int64(float64(sold)*each + 1e-9)
	takeGoods(ps.Player.Cargo, rid, sold)
	ps.Player.Credits += paid
	ps.StatsTracker.TotalCreditsEarned += paid
	ps.ExchangeAllowance = math.Max(0, ps.ExchangeAllowance-float64(paid))
	if w.landmarkState.Spent == nil {
		w.landmarkState.Spent = map[string]int64{}
	}
	w.landmarkState.Spent[star.ID] += paid
	ctx, me := context.Background(), "player:"+ps.ID
	w.recordLedger(ctx, "trader_sale", append(moveEntries(me, "npc:trader", string(rid), int64(sold)), moveEntries("npc:trader", me, "credits", paid)...))
	w.savePlayerLocked(ctx, ps)
	w.saveLandmarksLocked()
	w.pushEvent(ps, "success", fmt.Sprintf("Sold %d %s for +%d cr.", sold, res.Name, paid))
	return nil
}

func (w *World) inNebulaLocked(sysID string) bool {
	_, ok := w.landmarks.Clouded[sysID]
	return ok
}

// scanRangeLocked is how far a ping reaches from where the pilot is.
func (w *World) scanRangeLocked(ps *PlayerSession, stats catalog.ComputedShipStats) float64 {
	if w.inNebulaLocked(ps.CurrentSystemID) {
		return stats.ScanRangeLY * catalog.Landmarks.Nebula.ScanMult
	}
	return stats.ScanRangeLY
}

// landmarkNews tells a pilot about landmarks in systems they have just charted.
func (w *World) landmarkNewsLocked(ps *PlayerSession, sysID string) {
	what := map[catalog.LandmarkKind]string{
		catalog.LandmarkBlackHole: "a black hole", catalog.LandmarkRelay: "a dead Precursor relay", catalog.LandmarkTrader: "a lone trader",
	}[w.landmarks.Sites[sysID]]
	if what != "" && !w.relayRepairedLocked(sysID) {
		w.pushEvent(ps, "success", fmt.Sprintf("You found %s in %s.", what, w.stars[sysID].Name))
	}
}
