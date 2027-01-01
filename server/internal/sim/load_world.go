package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

// LoadWorld says how a world for cmd/loadtest looks.
type LoadWorld struct {
	Roles    []string // one for each pilot who will play: miner, trader, fighter, settler, traveller or idler
	Systems  int      // that those pilots are spread over
	Saved    int      // other pilots, who have been away for up to 20 hours
	Colonies int      // that the others have together
	OneOwner int      // how many of those belong to the first of them
	Explored int      // systems somebody has been to
	SameShip bool     // everyone flies the same one
}

// LoadPilot is one who will play.
type LoadPilot struct {
	ID, Callsign, Role string
	Places             []string // systems to play in, starting with the one they are in
}

// The password of a pilot made for a load test, which nobody can sign in with.
const loadPassword = "none"

// FillForLoadTest makes a new world look as if many pilots had played for months. It gives things away and
// is only for a world that will be thrown away, so cmd/loadtest makes one of its own.
func (w *World) FillForLoadTest(ctx context.Context, st store.Store, o LoadWorld) ([]LoadPilot, error) {
	if len(w.players) > 0 {
		return nil, fmt.Errorf("this world already has %d pilots", len(w.players))
	}
	rng := rand.New(rand.NewSource(7))
	near := slices.Clone(w.starList)
	slices.SortStableFunc(near, func(a, b catalog.StarSystemDef) int { return int(1000 * (a.DistanceLY - b.DistanceLY)) })
	core, rough := []string{catalog.CoreHomeSystemID}, []string{}
	for _, s := range near {
		switch {
		case s.ID == catalog.CoreHomeSystemID:
		case s.Security == catalog.SecurityCore:
			core = append(core, s.ID)
		case s.Security == catalog.SecurityFrontier:
			rough = append(rough, s.ID)
		}
	}
	o.Systems = max(1, o.Systems)
	core, rough = core[:min(o.Systems, len(core))], rough[:min(o.Systems, len(rough))]

	w.mu.Lock()
	for _, s := range near[:min(o.Explored, len(near))] {
		w.ensureSystem(s.ID)
		d := catalog.SystemDiscovery{SystemID: s.ID, FirstChartedBy: "Someone", FirstChartedAt: 1}
		w.discoveries[s.ID] = d
		if _, err := st.RecordDiscovery(ctx, d); err != nil {
			w.mu.Unlock()
			return nil, err
		}
	}
	w.mu.Unlock()

	add := func(id string) (*PlayerSession, error) {
		js, err := w.RegisterNewPlayer(id, id)
		if err != nil {
			return nil, err
		}
		if err := st.CreatePlayer(ctx, store.PlayerRecord{ID: id, Callsign: id, PasswordHash: loadPassword, CurrentSystemID: catalog.CoreHomeSystemID, StateJSON: js}); err != nil {
			return nil, err
		}
		w.SetGuest(id, false)
		w.AcceptRules(id, catalog.Rules.ConductVersion)
		return w.players[id], nil
	}
	station := func(ps *PlayerSession) error {
		grid := map[string]catalog.GridTileType{"2,2": "core", "2,1": "reactor", "2,3": "relay", "1,1": "reactor", "1,2": "vault", "3,2": "market"}
		raw, _ := json.Marshal(map[string]any{"type": "BUILD_STRUCTURE", "name": "Station " + ps.ID, "grid": grid})
		if err := w.Dispatch(ps.ID, raw); err != nil {
			return fmt.Errorf("a station in %s: %s", ps.CurrentSystemID, err.Message)
		}
		return nil
	}

	var pilots []LoadPilot
	built := map[string]bool{catalog.CoreHomeSystemID: true} // systems with a place to dock
	for i, role := range o.Roles {
		ps, err := add(fmt.Sprintf("load-%04d", i))
		if err != nil {
			return nil, err
		}
		places := core
		if role == "fighter" {
			places = rough
		}
		at := i % len(places)
		p := LoadPilot{ID: ps.ID, Callsign: ps.Callsign, Role: role, Places: slices.Concat(places[at:], places[:at])}
		w.mu.Lock()
		ps.CurrentSystemID = p.Places[0]
		w.giveEverythingLocked(ps)
		chassis := map[string]catalog.HullID{"miner": catalog.HullAuger, "fighter": catalog.HullHalberd, "traveller": catalog.HullAegis}[role]
		if chassis == "" && !o.SameShip {
			chassis = ps.Player.Ships[i%len(ps.Player.Ships)].Chassis
		} else if o.SameShip {
			chassis = catalog.HullAegis
		}
		if own := ps.Player.ShipOf(chassis); own != nil {
			ps.Player.ShipID = own.ID
			syncOwned(&ps.Player)
		}
		w.restoreShipLocked(ps)
		ps.Player.X, ps.Player.Y = rng.Float64()*1200-600, rng.Float64()*1200-600
		switch role {
		case "fighter": // they fly back to the fight when shot down
			ps.InstantJump = true
		case "traveller":
			ps.Player.Cargo = map[catalog.ResourceID]int{catalog.ResourceDeuterium: 50_000}
		case "settler":
			if _, cerr := w.foundForTestLocked(ps); cerr == nil {
				_, _ = w.growColoniesLocked(ps) // a full planet has no room to grow, which is fine
			}
		}
		w.mu.Unlock()
		if !built[p.Places[0]] && role != "fighter" {
			built[p.Places[0]] = true
			if err := station(ps); err != nil {
				return nil, err
			}
		}
		pilots = append(pilots, p)
	}

	left := o.Colonies
	for i := range o.Saved {
		ps, err := add(fmt.Sprintf("saved-%04d", i))
		if err != nil {
			return nil, err
		}
		w.mu.Lock()
		w.giveEverythingLocked(ps)
		ps.AllCharted = false
		ps.OfflineSec = float64(rng.Intn(20) * 3600)
		for range 150 {
			ps.Charted[near[rng.Intn(max(1, min(o.Explored, len(near))))].ID] = true
		}
		n := (left + o.Saved - i - 1) / (o.Saved - i)
		if i == 0 && o.OneOwner > 0 {
			n = min(o.OneOwner, left)
		}
		for range n {
			for range 20 { // some systems have no room
				ps.CurrentSystemID = near[rng.Intn(min(4000, len(near)))].ID
				if _, cerr := w.foundForTestLocked(ps); cerr == nil {
					left--
					if rng.Intn(4) == 0 {
						_, _ = w.growColoniesLocked(ps)
					}
					break
				}
			}
		}
		for f := range 6 {
			role := []catalog.AutomatedShipRole{catalog.RoleMiner, catalog.RoleHauler, catalog.RoleEscort}[f%3]
			target := near[rng.Intn(1500)].ID
			ps.FleetShips = append(ps.FleetShips, catalog.AutomatedShip{ID: fmt.Sprintf("ship-%d", f), Name: fmt.Sprintf("AI ship %d", f), Role: role,
				HomeSystemID: catalog.CoreHomeSystemID, TargetSystemID: target, ResourceID: catalog.ResourceOrder[0], State: "idle",
				CargoCapacity: 90, Cargo: map[catalog.ResourceID]int{}})
		}
		w.mu.Unlock()
		if i%4 == 0 {
			w.mu.Lock()
			ps.CurrentSystemID = near[1+rng.Intn(1499)].ID
			fillStoreLocked(ps)
			w.mu.Unlock()
			if err := station(ps); err != nil {
				return nil, err
			}
		}
		ps.CurrentSystemID = catalog.CoreHomeSystemID
		id := "station-cradle-exchange"
		ps.Player.DockedStationID = &id
		if i%4 < 2 {
			for o := range 4 {
				rid := catalog.ResourceOrder[o]
				raw := fmt.Appendf(nil, `{"type":"PLACE_MARKET_ORDER","side":"sell","resourceId":%q,"price":%d,"quantity":5}`, rid, 1000+rng.Intn(1000))
				if cerr := w.Dispatch(ps.ID, raw); cerr != nil {
					return nil, fmt.Errorf("an order: %s", cerr.Message)
				}
			}
		}
		if i%200 == 0 { // so that the queue of writes stays short
			w.WaitForSaves()
		}
	}
	return pilots, w.FlushAll()
}
