package sim

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"math/rand"
	"slices"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

// oldWorld is a world that has been played for months: pilots with colonies and AI ships,
// stations and relays, many explored systems, and a busy market.
func oldWorld(tb testing.TB, pilots int) (*World, []*PlayerSession, *rand.Rand) {
	tb.Helper()
	w, err := NewWorld(42077, 20, storetest.Open(tb))
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(w.WaitForSaves)
	w.SetBroadcast(func(ev BroadcastEvent) { _, _ = json.Marshal(ev.Payload) })
	rng := rand.New(rand.NewSource(7))
	var near []catalog.StarSystemDef
	for _, s := range w.starList {
		if s.DistanceLY < 300 {
			near = append(near, s)
		}
	}
	slices.SortFunc(near, func(a, b catalog.StarSystemDef) int { return int(1000 * (a.DistanceLY - b.DistanceLY)) })
	near = near[:min(len(near), 1500)]
	for _, s := range near {
		w.ensureSystem(s.ID)
		w.discoveries[s.ID] = catalog.SystemDiscovery{SystemID: s.ID, FirstChartedBy: "Someone", FirstChartedAt: 1}
	}
	var all []*PlayerSession
	for i := range pilots {
		id := fmt.Sprintf("load-%d", i)
		if _, err := w.RegisterNewPlayer(id, id); err != nil {
			tb.Fatal(err)
		}
		ps := w.players[id]
		all = append(all, ps)
		ps.Player.Credits = 1e8
		ps.OfflineSec = float64(rng.Intn(20) * 3600)
		ps.UnlockedResearch = slices.Collect(maps.Keys(catalog.ResearchTree))
		for range 150 {
			ps.Charted[near[rng.Intn(len(near))].ID] = true
		}
		for o := range 3 {
			s := near[rng.Intn(len(near))]
			planets := w.ensureSystem(s.ID).State.Planets
			if len(planets) == 0 {
				continue
			}
			pl := planets[rng.Intn(len(planets))]
			op := catalog.OutpostState{ID: fmt.Sprintf("op-%d", o), PlanetID: pl.ID, PlanetName: pl.Name, SystemID: s.ID, SystemName: s.Name,
				Tier: catalog.OutpostTierColony, PrimaryResource: pl.PrimaryResource, SecondaryResource: pl.SecondaryResource, Richness: 1,
				ExtractorLevel: 2, RefineryLevel: 1, DefenseLevel: 1, Population: 300, FuelCapacity: 100,
				Storage: map[catalog.ResourceID]int{}, StorageCapacity: 5000}
			planet.InitOutpost(&op, w.planetLocked(pl.ID).profile)
			ps.Outposts = append(ps.Outposts, op)
			w.settleLocked(pl.ID, ps)
		}
		for f := range 6 {
			role := []catalog.AutomatedShipRole{catalog.RoleMiner, catalog.RoleHauler, catalog.RoleEscort}[f%3]
			ps.FleetShips = append(ps.FleetShips, catalog.AutomatedShip{ID: fmt.Sprintf("ship-%d", f), Name: fmt.Sprintf("AI ship %d", f), Role: role,
				HomeSystemID: "core-0", TargetSystemID: near[rng.Intn(len(near))].ID, ResourceID: catalog.ResourceOrder[0], State: "idle",
				CargoCapacity: 90, Cargo: map[catalog.ResourceID]int{}})
		}
		if i%4 == 0 {
			s := near[rng.Intn(len(near))]
			st := catalog.SharedModularStructure{OwnerID: id, OwnerCallsign: id, AccessMode: catalog.AccessPublic}
			st.ID, st.Name, st.SystemID, st.X, st.Y = "st-"+id, "Station "+id, s.ID, 900, 200
			st.Grid = map[string]catalog.GridTileType{"2,2": "core", "2,1": "reactor", "2,3": "relay", "1,1": "market", "1,2": "vault", "3,2": "turret"}
			st.Storage, st.StorageCapacity = map[catalog.ResourceID]int{}, 500
			st.HasJumpRelay, st.HasMarket, st.RelayRangeLY, st.TurretDPS = i%8 == 0, true, catalog.Rules.Travel.RelayRangeLY, 20
			w.sharedStructures = append(w.sharedStructures, st)
		}
		for o := range 4 {
			w.orders = append(w.orders, catalog.MarketOrder{ID: fmt.Sprintf("ord-%d-%d", i, o), SystemID: near[rng.Intn(60)].ID, OwnerID: id, OwnerCallsign: id,
				Side: "sell", ResourceID: catalog.ResourceOrder[o], Price: 1e6, Quantity: 5, Remaining: 5, CreatedAtMs: time.Now().UnixMilli()})
		}
	}
	w.PlaceNPCs()
	return w, all, rng
}

// BenchmarkLoad is one server tick in an old world of 400 pilots, with 100 of them online and
// doing the same thing. Compare "p99-ms" with the 50 ms a tick may take.
//
//	go test ./internal/sim -run '^$' -bench Load -benchtime 600x
func BenchmarkLoad(b *testing.B) {
	const online = 100
	fly := func(w *World, ps *PlayerSession, rng *rand.Rand) {
		a := rng.Float64() * 2 * math.Pi
		_ = w.Dispatch(ps.ID, fmt.Appendf(nil, `{"type":"MANUAL_THRUST","x":%f,"y":%f}`, math.Cos(a), math.Sin(a)))
	}
	send := func(w *World, ps *PlayerSession, cmd string, args ...any) {
		_ = w.Dispatch(ps.ID, fmt.Appendf(nil, cmd, args...))
	}
	spread := func(w *World, i int, zone catalog.SecurityZone) string {
		n := 0
		for _, s := range w.starList {
			if s.Security == zone && w.systems[s.ID] != nil {
				if n == i%25 {
					return s.ID
				}
				n++
			}
		}
		return "core-0"
	}
	fight := func(w *World, ps *PlayerSession, rng *rand.Rand) {
		ps.Player.Hull, ps.Player.Shield = 100, 100
		if drones := w.systems[ps.CurrentSystemID].State.Drones; len(drones) > 0 {
			d := drones[rng.Intn(len(drones))]
			if math.Hypot(d.X-ps.Player.X, d.Y-ps.Player.Y) > 600 {
				ps.Player.X, ps.Player.Y = d.X+250, d.Y
			}
			send(w, ps, `{"type":"AIM","angle":%f,"firing":true}`, math.Atan2(d.Y-ps.Player.Y, d.X-ps.Player.X))
		}
	}
	// The first 40 pilots fight 20 drones that never fall in one system, and the others wait at home.
	crowd := func(guns ...string) func(*World, *PlayerSession, int) {
		return func(w *World, ps *PlayerSession, i int) {
			if i >= 40 {
				return
			}
			ps.CurrentSystemID = spread(w, 0, catalog.SecurityDeepVoid)
			ps.Player.ShipID = addShip(&ps.Player, catalog.HullAegis)
			copy(ps.Player.Flown().Mounts, guns)
			syncOwned(&ps.Player)
			if inst := w.systems[ps.CurrentSystemID]; i == 0 {
				first := inst.State.Drones[0]
				inst.State.Drones = nil
				for n := range 20 {
					first.ID, first.Slot, first.Y = fmt.Sprintf("crowd-%d", n), n, first.Y+20
					first.Hull, first.MaxHull = 1e9, 1e9
					inst.State.Drones = append(inst.State.Drones, first)
				}
			}
		}
	}
	// Five flagships with their escorts, 35 friends, and 40 drones that never fall.
	fleet := func(w *World, ps *PlayerSession, i int) {
		crowd("autocannon_t3", "railgun_t3", "weapon_t3", "missiles_t3")(w, ps, i)
		inst := w.systems[ps.CurrentSystemID]
		if i == 0 {
			for n, dr := range slices.Clone(inst.State.Drones) {
				dr.ID, dr.Slot, dr.X = fmt.Sprintf("crowd-%d", 20+n), 20+n, dr.X+300
				inst.State.Drones = append(inst.State.Drones, dr)
			}
		}
		if i < 5 {
			ps.Player.ShipID = addShip(&ps.Player, catalog.HullLeviathan)
			for m := range ps.Player.Flown().Mounts {
				ps.Player.Flown().Mounts[m] = "railgun_h"
			}
			syncOwned(&ps.Player)
			for n := range catalog.Hulls[catalog.HullLeviathan].Wing {
				ps.FleetShips = append(ps.FleetShips, catalog.AutomatedShip{ID: fmt.Sprintf("%s-wing-%d", ps.ID, n), Role: catalog.RoleEscort, HomeSystemID: catalog.CoreHomeSystemID,
					TargetSystemID: ps.CurrentSystemID, ResourceID: "ferrite", State: fleetWing, CycleDuration: 45, Cargo: map[catalog.ResourceID]int{}})
			}
		}
	}
	for _, c := range []struct {
		name  string
		start func(w *World, ps *PlayerSession, i int)
		act   func(w *World, ps *PlayerSession, rng *rand.Rand) // about every half second
	}{
		{"one system", func(*World, *PlayerSession, int) {}, fly},
		{"25 systems", func(w *World, ps *PlayerSession, i int) { ps.CurrentSystemID = spread(w, i, catalog.SecurityFrontier) }, fly},
		{"mining", func(w *World, ps *PlayerSession, i int) { ps.CurrentSystemID = spread(w, i, catalog.SecurityCore) }, func(w *World, ps *PlayerSession, _ *rand.Rand) {
			clear(ps.Player.Cargo)
			if rocks := w.systems[ps.CurrentSystemID].State.Asteroids; ps.Player.Order.Type != "MINE" && len(rocks) > 0 {
				ps.Player.X, ps.Player.Y = rocks[0].X+60, rocks[0].Y
				send(w, ps, `{"type":"MINE","targetId":%q}`, rocks[0].ID)
			}
		}},
		{"combat", func(w *World, ps *PlayerSession, i int) { ps.CurrentSystemID = spread(w, i, catalog.SecurityDeepVoid) }, fight},
		{"crowd, 1 gun", crowd("autocannon_t3"), fight},
		{"crowd, 4 guns", crowd("autocannon_t3", "railgun_t3", "weapon_t3", "missiles_t3"), fight},
		{"5 flagships", fleet, func(w *World, ps *PlayerSession, rng *rand.Rand) {
			fight(w, ps, rng)
			ps.Player.Hull = 1e6 // nobody falls
		}},
		{"jumping", func(*World, *PlayerSession, int) {}, func(w *World, ps *PlayerSession, rng *rand.Rand) {
			if ps.Player.JumpTransit == nil && ps.Player.JumpSpool == nil {
				ps.Player.Fuel, ps.Player.Hull = 100, 100
				here := w.stars[ps.CurrentSystemID]
				var to []string
				w.starIndex.Near(here.X, here.Y, w.computeStats(ps).JumpRangeLY, func(s catalog.StarSystemDef, _ float64) { to = append(to, s.ID) })
				id := to[rng.Intn(len(to))]
				ps.Charted[id] = true
				send(w, ps, `{"type":"JUMP_SYSTEM","targetSystemId":%q}`, id)
			}
		}},
		{"trading", func(w *World, ps *PlayerSession, _ int) {
			id := "station-cradle-exchange"
			ps.Player.DockedStationID = &id
		}, func(w *World, ps *PlayerSession, rng *rand.Rand) {
			if rng.Intn(10) > 0 {
				return // a trade every five seconds is plenty
			}
			side := []string{"buy", "sell"}[rng.Intn(2)]
			ps.Player.Cargo = map[catalog.ResourceID]int{catalog.ResourceOrder[0]: 20}
			send(w, ps, `{"type":"PLACE_MARKET_ORDER","side":%q,"resourceId":%q,"price":%d,"quantity":2}`, side, catalog.ResourceOrder[0], 8+rng.Intn(5))
		}},
		{"chat", func(*World, *PlayerSession, int) {}, func(w *World, ps *PlayerSession, _ *rand.Rand) {
			send(w, ps, `{"type":"SEND_CHAT","channel":"global","text":"hello out there"}`)
		}},
	} {
		b.Run(c.name, func(b *testing.B) {
			w, all, rng := oldWorld(b, 400)
			feeds := make([]Feed, online)
			for i := range feeds {
				ps := all[i]
				c.start(w, ps, i)
				feeds[i].PlayerID = ps.ID
				w.SetPlayerOnline(ps.ID, true)
			}
			w.WaitForSaves()
			took, sent := make([]float64, 0, b.N), 0
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				from := time.Now()
				for i := range feeds {
					if rng.Intn(10) == 0 {
						c.act(w, all[i], rng)
					}
				}
				w.Step(0.05)
				w.BeginFrame()
				for i := range feeds {
					sent += len(w.EncodeFrame(&feeds[i]))
				}
				took = append(took, time.Since(from).Seconds()*1000)
			}
			b.StopTimer()
			slices.Sort(took)
			b.ReportMetric(took[len(took)/2], "p50-ms")
			b.ReportMetric(took[len(took)*99/100], "p99-ms")
			b.ReportMetric(took[len(took)-1], "max-ms")
			b.ReportMetric(float64(sent)/float64(b.N*online), "bytes/frame")
			from := time.Now()
			w.WaitForSaves()
			b.ReportMetric(time.Since(from).Seconds(), "save-backlog-s")
		})
	}
}

// BenchmarkColonies is one server tick with 20,000 running colonies, on 2,000 pilots who are all
// online or have just left. It reports the time without sending anything.
//
//	go test ./internal/sim -run '^$' -bench Colonies -benchtime 200x
func BenchmarkColonies(b *testing.B) {
	w, err := NewWorld(42077, 20, nil)
	if err != nil {
		b.Fatal(err)
	}
	near := slices.Clone(w.starList)
	slices.SortFunc(near, func(x, y catalog.StarSystemDef) int { return cmp.Compare(x.DistanceLY, y.DistanceLY) })
	for i := range 2000 {
		id := fmt.Sprintf("p%d", i)
		if _, err := w.RegisterNewPlayer(id, id); err != nil {
			b.Fatal(err)
		}
		for c := range 10 {
			addColony(b, w, id, near[(i*7+c)%2000].ID)
		}
	}
	took := make([]float64, 0, b.N)
	b.ResetTimer()
	for range b.N {
		at := time.Now()
		w.Step(0.05)
		took = append(took, float64(time.Since(at).Microseconds())/1000)
	}
	b.StopTimer()
	slices.Sort(took)
	b.ReportMetric(took[len(took)/2], "p50-ms")
	b.ReportMetric(took[len(took)*99/100], "p99-ms")
	b.ReportMetric(took[len(took)-1], "max-ms")
}
