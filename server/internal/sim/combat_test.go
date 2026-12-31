package sim

import (
	"encoding/json"
	"math"
	"slices"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// duel puts an online player in the frontier, off from a single drone by dx, with nothing else nearby.
func duel(t *testing.T, dx float64) (*World, *PlayerSession, *SystemInstance) {
	t.Helper()
	w, err := NewWorld(42077, 20, nil)
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	_, _ = w.RegisterNewPlayer("p", "Pilot")
	w.SetPlayerOnline("p", true)
	ps, inst := w.players["p"], w.ensureSystem(frontierSys)
	inst.State.Star.HazardLevel = 0
	inst.State.Drones = inst.State.Drones[:1]
	d := &inst.State.Drones[0]
	d.X, d.Y, d.VX, d.VY = 3000, 0, 0, 0
	d.AnchorX, d.AnchorY = d.X, d.Y
	ps.CurrentSystemID = frontierSys
	ps.Player.X, ps.Player.Y = d.X+dx, 0
	return w, ps, inst
}

func run(w *World, seconds, dt float64) {
	for i := 0; i < int(math.Round(seconds/dt)); i++ {
		w.Step(dt)
	}
}

// aimAt points the ship's weapon where the drone will be.
func aimAt(t *testing.T, w *World, ps *PlayerSession, d catalog.DroneEntity, fire bool) {
	t.Helper()
	ang := interceptAngle(ps.Player.X, ps.Player.Y, d.X, d.Y, d.VX, d.VY, catalog.Rules.Combat.ShotSpeed[w.computeStats(ps).WeaponType])
	raw, _ := json.Marshal(map[string]interface{}{"type": "AIM", "angle": ang, "firing": fire})
	if err := w.Dispatch(ps.ID, raw); err != nil {
		t.Fatal(err)
	}
}

func vitality(ps *PlayerSession) float64 { return ps.Player.Hull + ps.Player.Shield }

func TestDroneAggroRules(t *testing.T) {
	dock := "somewhere"
	for name, tc := range map[string]struct {
		dx      float64
		setup   func(*PlayerSession)
		damaged bool
	}{
		"in range":     {200, func(*PlayerSession) {}, true},
		"out of range": {900, func(*PlayerSession) {}, false},
		"docked":       {200, func(ps *PlayerSession) { ps.Player.DockedStationID = &dock }, false},
	} {
		t.Run(name, func(t *testing.T) {
			w, ps, _ := duel(t, tc.dx)
			tc.setup(ps)
			before := vitality(ps)
			run(w, 4, 0.05)
			if damaged := vitality(ps) < before; damaged != tc.damaged {
				t.Fatalf("damaged = %v, want %v (%.1f -> %.1f)", damaged, tc.damaged, before, vitality(ps))
			}
		})
	}
}

func TestDroneAttacksNearestOnlinePlayer(t *testing.T) {
	w, far, inst := duel(t, 260)
	add := func(id string, dx float64, online bool) *PlayerSession {
		_, _ = w.RegisterNewPlayer(id, id)
		w.SetPlayerOnline(id, online)
		ps := w.players[id]
		ps.CurrentSystemID = frontierSys
		ps.Player.X, ps.Player.Y = inst.State.Drones[0].X+dx, 0
		return ps
	}
	near, offline := add("near", -160, true), add("offline", -60, false)
	b1, b2, b3 := vitality(far), vitality(near), vitality(offline)
	run(w, 2, 0.05)
	if vitality(near) >= b2 || vitality(far) != b1 || vitality(offline) != b3 {
		t.Fatalf("near %.1f->%.1f far %.1f->%.1f offline %.1f->%.1f", b2, vitality(near), b1, vitality(far), b3, vitality(offline))
	}
}

func TestPlayerDestroysMovingDroneAtAnyTickRate(t *testing.T) {
	for _, hz := range []float64{10, 15, 20, 60} {
		w, ps, inst := duel(t, 200)
		ps.Player.Hull = 1e6
		id := inst.State.Drones[0].ID
		if err := w.Dispatch("p", json.RawMessage(`{"type":"ATTACK","targetId":"`+id+`"}`)); err != nil {
			t.Fatal(err)
		}
		for range int(40 * hz) {
			if len(inst.State.Drones) == 0 {
				break
			}
			aimAt(t, w, ps, inst.State.Drones[0], ps.Player.WeaponHeat < 0.8)
			w.Step(1 / hz)
		}
		if len(inst.State.Drones) != 0 {
			t.Fatalf("%v Hz: drone survived 40s with %.0f hull", hz, inst.State.Drones[0].Hull)
		}
		if ps.StatsTracker.DronesDestroyed != 1 || len(inst.State.Wrecks) != 1 {
			t.Fatalf("%v Hz: kills=%d wrecks=%d, want 1 and 1", hz, ps.StatsTracker.DronesDestroyed, len(inst.State.Wrecks))
		}
		if sel := ps.Player.SelectedTargetID; sel == nil || *sel != inst.State.Wrecks[0].ID {
			t.Fatalf("%v Hz: selection should move to the wreck", hz)
		}
	}
}

func TestInsuranceOnShipLoss(t *testing.T) {
	const distance = 40.0
	for name, tc := range map[string]struct {
		tier     catalog.InsuranceTierID
		core     bool
		keepShip bool
		tierLeft catalog.InsuranceTierID
	}{
		"uninsured":          {catalog.InsuranceNone, false, false, catalog.InsuranceNone},
		"beyond coverage":    {catalog.InsuranceNearGulf, false, false, catalog.InsuranceNearGulf},
		"covered":            {catalog.InsuranceDeepFrontier, false, true, catalog.InsuranceNone},
		"unlimited":          {catalog.InsuranceUnchartedVoid, false, true, catalog.InsuranceNone},
		"core tow is free":   {catalog.InsuranceNone, true, true, catalog.InsuranceNone},
		"core keeps premium": {catalog.InsuranceNearGulf, true, true, catalog.InsuranceNearGulf},
	} {
		t.Run(name, func(t *testing.T) {
			w, ps, inst := duel(t, 200)
			sysID := frontierSys
			if tc.core {
				sysID = "core-1"
				ps.CurrentSystemID = sysID
				inst = w.ensureSystem(sysID)
			}
			star := w.stars[sysID]
			star.DistanceLY = distance
			w.stars[sysID] = star
			p := &ps.Player
			p.InsuranceTier = tc.tier
			addShip(p, catalog.HullKestrel)
			p.ShipID = addShip(p, catalog.HullAegis)
			fitForTest(p, "shield_t2")
			p.Parts["drive_t2"] = 1
			syncOwned(p)
			p.Cargo[catalog.ResourceFerrite] = 7

			if !w.damagePlayerLocked(ps, 1e6, "test") {
				t.Fatal("ship survived")
			}
			kept := p.HullID == catalog.HullAegis && p.Equipped[catalog.SlotShield] == "shield_t2"
			if kept != tc.keepShip || p.InsuranceTier != tc.tierLeft {
				t.Fatalf("kept ship = %v tier = %s, want %v and %s", kept, p.InsuranceTier, tc.keepShip, tc.tierLeft)
			}
			if ps.CurrentSystemID != catalog.CoreHomeSystemID || p.DockedStationID == nil || p.Hull != w.computeStats(ps).MaxHull {
				t.Fatal("player was not recovered, docked and repaired at home")
			}
			if slices.Contains(p.OwnedHulls, catalog.HullAegis) != tc.keepShip || slices.Contains(p.OwnedModules, "shield_t2") != tc.keepShip {
				t.Fatalf("ownership after loss: hulls %v modules %v, want lost ship kept = %v", p.OwnedHulls, p.OwnedModules, tc.keepShip)
			}
			for _, id := range []string{"drive_t2", "shield_t1", "weapon_t1"} {
				if !slices.Contains(p.OwnedModules, id) {
					t.Fatalf("spare or starter module %s was lost: %v", id, p.OwnedModules)
				}
			}
			if !slices.Contains(p.OwnedHulls, catalog.HullKestrel) || !slices.Contains(p.OwnedHulls, catalog.HullVesper) {
				t.Fatalf("spare or starter hull was lost: %v", p.OwnedHulls)
			}
			held, wrecks := p.Cargo[catalog.ResourceFerrite], len(inst.State.Wrecks)
			if tc.core && (held != 7 || wrecks != 0) || !tc.core && (held != 0 || wrecks != 1 || inst.State.Wrecks[0].Cargo[catalog.ResourceFerrite] != 7) {
				t.Fatalf("cargo held = %d, wrecks = %d", held, wrecks)
			}
		})
	}
}

func TestInsuranceMustBeBoughtDocked(t *testing.T) {
	w, ps, _ := duel(t, 900)
	ps.Player.Credits = 1_000_000
	buy := json.RawMessage(`{"type":"BUY_INSURANCE","tierId":"near_gulf"}`)
	if err := w.Dispatch("p", buy); err == nil || ps.Player.InsuranceTier != catalog.InsuranceNone {
		t.Fatalf("bought insurance in flight: %v", err)
	}
	dock := "station-cradle-exchange"
	ps.CurrentSystemID, ps.Player.DockedStationID = catalog.CoreHomeSystemID, &dock
	if err := w.Dispatch("p", buy); err == nil {
		t.Fatal("insured a starter ship, which is replaced for free")
	}
	ps.Player.ShipID = addShip(&ps.Player, catalog.HullAegis)
	syncOwned(&ps.Player)
	if err := w.Dispatch("p", buy); err != nil || ps.Player.InsuranceTier != catalog.InsuranceNearGulf {
		t.Fatalf("docked purchase: %v", err)
	}
}

func TestStationAndOutpostDefenses(t *testing.T) {
	for name, arm := range map[string]func(*World, *PlayerSession, *SystemInstance){
		"station turret": func(w *World, ps *PlayerSession, inst *SystemInstance) {
			d := inst.State.Drones[0]
			w.sharedStructures = append(w.sharedStructures, catalog.SharedModularStructure{OwnerID: ps.ID, ModularStructure: catalog.ModularStructure{
				ID: "st", SystemID: frontierSys, X: d.X + 150, Y: 0, TurretDPS: 28, MaxShield: 200, Shield: 100,
			}})
		},
		"outpost battery": func(w *World, ps *PlayerSession, inst *SystemInstance) {
			pl := inst.State.Planets[0]
			d := &inst.State.Drones[0]
			d.X, d.Y = math.Cos(pl.OrbitAngle)*pl.OrbitRadius+100, math.Sin(pl.OrbitAngle)*pl.OrbitRadius
			d.AnchorX, d.AnchorY = d.X, d.Y
			ps.Outposts = append(ps.Outposts, catalog.OutpostState{ID: "op", PlanetID: pl.ID, SystemID: frontierSys, DefenseLevel: 3, Storage: map[catalog.ResourceID]int{}})
			w.settleLocked(pl.ID, ps)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w, ps, inst := duel(t, 900)
			arm(w, ps, inst)
			credits := ps.Player.Credits
			run(w, 15, 0.05)
			if len(inst.State.Drones) != 0 {
				t.Fatalf("drone survived with %.0f hull", inst.State.Drones[0].Hull)
			}
			if ps.Player.Credits != credits {
				t.Fatalf("turrets paid their owner %d cr", ps.Player.Credits-credits)
			}
			for _, st := range w.sharedStructures {
				if st.Shield != st.MaxShield {
					t.Fatalf("station shield = %.0f, want %.0f", st.Shield, st.MaxShield)
				}
			}
		})
	}
}

func TestLeavingMidCombatLeavesTheShipVulnerable(t *testing.T) {
	w, ps, _ := duel(t, 200)
	run(w, 1, 0.05)
	if !ps.inCombat() {
		t.Fatal("a targeted player should be in combat")
	}
	_, _ = w.RegisterNewPlayer("peer", "Peer")
	w.SetPlayerOnline("peer", true)
	w.players["peer"].CurrentSystemID = frontierSys
	w.players["peer"].Player.X = -5000

	w.SetPlayerOnline("p", false)
	before := vitality(ps)
	run(w, 10, 0.05)
	if vitality(ps) >= before {
		t.Fatal("ship took no damage after its pilot disconnected")
	}
	if snap, _ := w.BuildSnapshot("peer"); len(snap.Multiplayer.Peers) != 1 {
		t.Fatal("lingering ship should stay visible to others")
	}
	ps.Player.Hull = 1e6 // still under fire: the linger must end regardless
	run(w, 5.2, 0.05)
	if ps.Online {
		t.Fatal("ship should leave after the linger expires")
	}
	before = vitality(ps)
	run(w, 3, 0.05)
	if vitality(ps) != before {
		t.Fatal("departed ship took damage")
	}
}

func TestLingeringShipCanBeDestroyed(t *testing.T) {
	w, ps, inst := duel(t, 200)
	run(w, 1, 0.05)
	w.SetPlayerOnline("p", false)
	ps.Player.Hull, ps.Player.Shield = 1, 0
	ps.Player.Cargo[catalog.ResourceFerrite] = 5
	run(w, 5, 0.05)
	if ps.CurrentSystemID != catalog.CoreHomeSystemID || len(inst.State.Wrecks) != 1 {
		t.Fatalf("ship should be destroyed: system %s wrecks %d", ps.CurrentSystemID, len(inst.State.Wrecks))
	}
	if ps.Online {
		t.Fatal("a destroyed, disconnected player should go offline")
	}
}

func TestLeavingOutOfCombatIsImmediate(t *testing.T) {
	w, ps, _ := duel(t, 900)
	run(w, 1, 0.05)
	w.SetPlayerOnline("p", false)
	if ps.Online {
		t.Fatal("peaceful disconnect should be immediate")
	}

	w, ps, _ = duel(t, 200)
	run(w, 1, 0.05)
	dock := "somewhere"
	ps.Player.DockedStationID = &dock
	w.SetPlayerOnline("p", false)
	if ps.Online {
		t.Fatal("docked player should be able to leave at once")
	}
}

func TestReconnectAndSecondConnection(t *testing.T) {
	w, ps, inst := duel(t, 200)
	ps.Player.Hull = 1e6
	inst.State.Drones[0].Hull = 1e6 // it must outlast the ship's return fire
	run(w, 1, 0.05)
	w.SetPlayerOnline("p", false)
	run(w, 5, 0.05)
	w.SetPlayerOnline("p", true)
	run(w, 20, 0.05)
	if !ps.Online {
		t.Fatal("reconnecting should cancel the linger")
	}

	// Closing one of two tabs must not make a still-playing pilot untouchable.
	w.SetPlayerOnline("p", true)
	w.SetPlayerOnline("p", false)
	run(w, 20, 0.05)
	before := vitality(ps)
	run(w, 3, 0.05)
	if !ps.Online || vitality(ps) >= before {
		t.Fatal("player with an open connection became untouchable")
	}
}

func TestReturnFireIsSlowerThanAPilot(t *testing.T) {
	shots := func(byHand bool) int {
		w, ps, inst := duel(t, 200)
		ps.Player.Hull = 1e6
		inst.State.Drones[0].Hull = 1e6
		n := 0
		for range 5 * 20 {
			if byHand {
				aimAt(t, w, ps, inst.State.Drones[0], true)
			}
			before := ps.Player.WeaponCooldown
			w.Step(0.05)
			if ps.Player.WeaponCooldown > before {
				n++
			}
		}
		if ps.Player.VX != 0 && !byHand {
			t.Fatal("the ship moved by itself")
		}
		return n
	}
	idle, hand := shots(false), shots(true)
	if idle == 0 || hand < idle*3 {
		t.Fatalf("%d shots when idle, %d by hand", idle, hand)
	}
}

func TestSentinelBeamWarnsThenHitsItsLine(t *testing.T) {
	for name, dodge := range map[string]bool{"stands still": false, "moves off the line": true} {
		t.Run(name, func(t *testing.T) {
			w, ps, inst := duel(t, 300)
			d := &inst.State.Drones[0]
			d.Variant, d.DPS, d.Hull = "sentinel", 0, 1e6
			ps.Player.Hull = 1e6
			w.Step(0.05)
			if d.Beam == nil || d.Beam.SecLeft < 1.4 {
				t.Fatalf("no warning: %+v", d.Beam)
			}
			before := vitality(ps)
			if dodge {
				ps.Player.Y += 80
			}
			run(w, 1.7, 0.05)
			if hit := before-vitality(ps) > 50; hit == dodge {
				t.Fatalf("hit = %v", hit)
			}
			if !dodge && ps.Player.HitDelay == 0 {
				t.Fatal("a hit should hold back the shield")
			}
		})
	}
}

func TestAimIsRefusedOrIgnoredWhenItMakesNoSense(t *testing.T) {
	w, ps, _ := duel(t, 900)
	for _, raw := range []string{`{"type":"AIM","angle":"x"}`, `{"type":"AIM","angle":1e999}`} {
		if w.Dispatch("p", json.RawMessage(raw)) == nil {
			t.Fatalf("%s accepted", raw)
		}
	}
	dock := "somewhere"
	ps.Player.DockedStationID = &dock
	if err := w.Dispatch("p", json.RawMessage(`{"type":"AIM","angle":1,"firing":true}`)); err != nil || ps.Player.Aim != nil {
		t.Fatalf("aimed while docked: %v %v", err, ps.Player.Aim)
	}
	ps.Player.DockedStationID = nil
	_ = w.Dispatch("p", json.RawMessage(`{"type":"AIM","angle":1,"firing":true}`))
	w.SetPlayerOnline("p", false)
	if ps.Player.Aim != nil {
		t.Fatal("a pilot who left keeps firing")
	}
}

// arm fits a weapon with a full rack.
func arm(w *World, ps *PlayerSession, id string) {
	fitForTest(&ps.Player, id)
	ps.Player.Missiles = w.computeStats(ps).Magazine
}

func TestAShotDrawsTheDroneToTheShooterOnly(t *testing.T) {
	w, ps, inst := duel(t, -370)
	arm(w, ps, "railgun_t3")
	_, _ = w.RegisterNewPlayer("miner", "Miner")
	w.SetPlayerOnline("miner", true)
	miner := w.players["miner"]
	miner.CurrentSystemID = frontierSys
	miner.Player.X, miner.Player.Y = inst.State.Drones[0].X+350, 0 // nearer, but out of its sight
	inst.State.Drones[0].Hull = 1e6
	aimAt(t, w, ps, inst.State.Drones[0], true)
	run(w, 1, 0.05)
	d := inst.State.Drones[0]
	if d.AlertLeft == 0 || d.VX >= 0 {
		t.Fatalf("the drone should fly at the shooter: alert %v, vx %v", d.AlertLeft, d.VX)
	}
	if miner.CombatLeft != 0 {
		t.Fatal("a bystander was drawn into the fight")
	}
}

func TestLanceFocusGrowsOnTargetAndFades(t *testing.T) {
	w, ps, inst := duel(t, 150)
	arm(w, ps, "lance_t1")
	ps.Player.Hull, inst.State.Drones[0].Hull = 1e6, 1e6
	for range 40 {
		aimAt(t, w, ps, inst.State.Drones[0], true)
		w.Step(0.05)
	}
	held := ps.Player.LanceFocus
	if held < 0.6 {
		t.Fatalf("focus %.2f after 2 s on target", held)
	}
	_ = w.Dispatch("p", json.RawMessage(`{"type":"AIM","angle":0,"firing":true}`)) // away from the drone
	run(w, 0.5, 0.05)
	if ps.Player.LanceFocus >= held {
		t.Fatalf("focus %.2f after missing", ps.Player.LanceFocus)
	}
}

func TestMissilesFollowHitAGroupAndRunOut(t *testing.T) {
	w, ps, inst := duel(t, -200)
	arm(w, ps, "missiles_t1")
	ps.Player.Hull = 1e6
	second := inst.State.Drones[0]
	second.ID, second.Y = "second", 40
	inst.State.Drones = append(inst.State.Drones, second)
	for i := range inst.State.Drones {
		inst.State.Drones[i].Shield, inst.State.Drones[i].Hull, inst.State.Drones[i].Speed = 0, 1, 0
	}
	// Aimed well to the side of both.
	_ = w.Dispatch("p", json.RawMessage(`{"type":"AIM","angle":-0.5,"firing":true}`))
	run(w, 2, 0.05)
	if ps.StatsTracker.DronesDestroyed != 2 || len(inst.State.Wrecks) != 1 {
		t.Fatalf("%d kills and %d wrecks, want 2 in one wreck", ps.StatsTracker.DronesDestroyed, len(inst.State.Wrecks))
	}
	run(w, 12, 0.05)
	if ps.Player.Missiles >= 1 {
		t.Fatalf("%.1f missiles left after 14 s of fire", ps.Player.Missiles)
	}
	dock := inst.State.Star.ID + "-dock"
	ps.Player.DockedStationID = &dock
	w.Step(0.05)
	if ps.Player.Missiles != w.computeStats(ps).Magazine {
		t.Fatalf("docking should fill the rack, got %.1f", ps.Player.Missiles)
	}
}

func TestTakingOverAfterReturnFireDoesNotWait(t *testing.T) {
	w, ps, inst := duel(t, 200)
	arm(w, ps, "railgun_t1")
	inst.State.Drones[0].Hull = 1e6
	w.Step(0.05)
	if ps.Player.WeaponCooldown < 3 {
		t.Fatalf("return fire should be slow, cooldown %.1f", ps.Player.WeaponCooldown)
	}
	aimAt(t, w, ps, inst.State.Drones[0], true)
	w.Step(0.05)
	if ps.Player.WeaponCooldown > 1.4 {
		t.Fatalf("%.1f s until the pilot can fire", ps.Player.WeaponCooldown)
	}
}

// pack puts a group of drones 250 from the player, who sits still with plenty of hull.
func pack(t *testing.T, variants ...string) (*World, *PlayerSession, *SystemInstance) {
	t.Helper()
	w, ps, inst := duel(t, -250)
	ps.Player.Hull = 1e6
	first := inst.State.Drones[0]
	inst.State.Drones = nil
	for i, v := range variants {
		def, d := catalog.DroneTypes[v], first
		d.ID, d.Variant, d.Slot, d.Y = v, v, i, float64(i)*40
		d.Hull, d.MaxHull, d.Shield, d.MaxShield = def.Hull, def.Hull, def.Shield, def.Shield
		d.AggroRange, d.DPS, d.WeaponRange, d.Speed = def.AggroRange, def.DPS, def.WeaponRange, def.Speed
		inst.State.Drones = append(inst.State.Drones, d)
	}
	return w, ps, inst
}

func TestWardenCoversOthersWhileItsShieldHolds(t *testing.T) {
	_, _, inst := pack(t, "warden", "scout")
	warden, scout := &inst.State.Drones[0], &inst.State.Drones[1]
	hit := func(dr *catalog.DroneEntity) float64 {
		before := dr.Shield + dr.Hull
		damageDrone(inst.State.Drones, dr, 10, 1, 1, 1)
		return before - dr.Shield - dr.Hull
	}
	if got := hit(scout); math.Abs(got-3) > 1e-9 {
		t.Fatalf("a covered drone took %v of 10", got)
	}
	if got := hit(warden); got != 10 {
		t.Fatalf("the Warden took %v of 10", got)
	}
	warden.Shield = 0
	if got := hit(scout); got != 10 {
		t.Fatalf("a drone took %v of 10 after the Warden's shield broke", got)
	}
	warden.Shield, scout.X = 100, warden.X+catalog.DroneTypes["warden"].Ward.Radius+1
	if got := hit(scout); got != 10 {
		t.Fatalf("a drone out of the circle took %v of 10", got)
	}
}

func TestArmourKeepsOutHullDamageUnlessPierced(t *testing.T) {
	d := catalog.DroneEntity{Variant: "sentinel", Hull: 100}
	damageDrone(nil, &d, 10, 1, 1, 0)
	blunt := 100 - d.Hull
	d.Hull = 100
	damageDrone(nil, &d, 10, 1, 1, 1)
	if pierced := 100 - d.Hull; pierced != 10 || math.Abs(blunt-10*(1-catalog.DroneTypes["sentinel"].Armour)) > 1e-9 {
		t.Fatalf("blunt %v, pierced %v", blunt, pierced)
	}
}

func TestMenderRepairsOthersOnly(t *testing.T) {
	w, _, inst := pack(t, "mender", "scout")
	inst.State.Drones[0].Hull, inst.State.Drones[1].Hull = 50, 50
	run(w, 2, 0.05)
	if m, s := inst.State.Drones[0].Hull, inst.State.Drones[1].Hull; m > 50 || s < 60 {
		t.Fatalf("mender %.0f, scout %.0f", m, s)
	}
}

func TestMarksmanFollowsThenLocks(t *testing.T) {
	w, ps, inst := pack(t, "marksman")
	r := catalog.DroneTypes["marksman"].Beam
	w.Step(0.05)
	d := &inst.State.Drones[0]
	if d.Beam == nil {
		t.Fatal("no aim")
	}
	ps.Player.Y = 100
	run(w, 0.5, 0.05)
	followed := d.Beam.Angle
	if math.Abs(normalizeAngle(followed-math.Atan2(ps.Player.Y-d.Y, ps.Player.X-d.X))) > 0.05 {
		t.Fatal("the sight does not follow")
	}
	for d.Beam.SecLeft > r.LockSec {
		w.Step(0.05)
	}
	ps.Player.Y, ps.Player.HitDelay = -200, 0 // out of the way after it locked
	run(w, r.LockSec+0.1, 0.05)
	if ps.Player.HitDelay != 0 {
		t.Fatal("it hit a ship that dodged")
	}
}

func TestMinesArmThenGoOffOnce(t *testing.T) {
	w, ps, inst := pack(t, "minelayer")
	run(w, 2, 0.05)
	mines := func() (n int) {
		for _, p := range inst.State.Projectiles {
			if p.Kind == catalog.ShotMine {
				n++
			}
		}
		return n
	}
	if mines() < 2 {
		t.Fatalf("%d mines after 2 seconds", mines())
	}
	mine := inst.State.Projectiles[slices.IndexFunc(inst.State.Projectiles, func(p catalog.ProjectileEntity) bool { return p.Kind == catalog.ShotMine })]
	inst.State.Drones, inst.State.Projectiles = nil, []catalog.ProjectileEntity{mine, mine}
	inst.State.Projectiles[1].Life = catalog.DroneTypes["minelayer"].Mines.LifeSec // only just laid
	ps.Player.X, ps.Player.Y, ps.Player.Shield = mine.X, mine.Y, 0
	before := vitality(ps)
	w.Step(0.05)
	if lost := before - vitality(ps); mines() != 1 || lost < mine.Damage-2 || lost > mine.Damage {
		t.Fatalf("%d mines left, lost %.1f", mines(), lost)
	}
}

func TestPointDefenceShootsDownMissiles(t *testing.T) {
	w, ps, inst := pack(t, "sentinel")
	missile := catalog.ProjectileEntity{ID: "m", Kind: catalog.WeaponMissiles, FromPlayer: true, OwnerID: ps.ID, X: 2900, Life: 5, Damage: 1}
	inst.State.Projectiles = []catalog.ProjectileEntity{missile, missile}
	w.stepDronesLocked(inst, 0.05)
	w.stepDronesLocked(inst, 0.05)
	left := 0
	for _, p := range inst.State.Projectiles {
		if p.FromPlayer {
			left++
		}
	}
	if left != 1 {
		t.Fatalf("%d missiles left, want 1: it needs time between shots", left)
	}
}

func TestSeveralGunsFireTogether(t *testing.T) {
	w, ps, inst := duel(t, -5000)
	inst.State.Drones = nil
	ship := ps.Player.Flown()
	stats := func(mounts ...string) catalog.ComputedShipStats {
		ship.Mounts = mounts
		return w.computeStats(ps)
	}
	one, four := stats("railgun_t3"), stats("railgun_t3", "railgun_t3", "railgun_t3", "railgun_t3")
	if math.Abs(four.WeaponDPS-1.5*one.WeaponDPS) > 1e-9 || len(four.Guns) != 1 || four.Guns[0].Count != 4 {
		t.Fatalf("four guns do %.1f against %.1f for one: %+v", four.WeaponDPS, one.WeaponDPS, four.Guns)
	}

	// fire returns the shots of each type, the damage they carry, and the time until the guns overheat.
	fire := func(mounts ...string) (map[catalog.WeaponType]int, float64, float64) {
		ship.Mounts = mounts
		ps.gunWait, ps.Player.WeaponHeat, ps.Player.CoolDelay, ps.Player.Overheated = [4]float64{}, 0, 0, false
		ps.Player.Missiles = w.computeStats(ps).Magazine
		shots, damage, sec := map[catalog.WeaponType]int{}, 0.0, 0.0
		for !ps.Player.Overheated && sec < 30 {
			ps.Player.Aim = &catalog.AimState{Firing: true}
			inst.State.Projectiles = nil
			w.stepWeaponLocked(ps, inst, w.computeStats(ps), 0.05)
			for _, pr := range inst.State.Projectiles {
				shots[pr.Kind]++
				damage += pr.Damage
			}
			sec += 0.05
		}
		return shots, damage, sec
	}
	shots1, damage1, sec1 := fire("railgun_t3")
	shots4, damage4, sec4 := fire("railgun_t3", "railgun_t3", "railgun_t3", "railgun_t3")
	if shots1["railgun"] != shots4["railgun"] || sec1 != sec4 || math.Abs(damage4-1.5*damage1) > 1e-6 {
		t.Fatalf("one: %v, %.0f in %.1f s; four: %v, %.0f in %.1f s", shots1, damage1, sec1, shots4, damage4, sec4)
	}
	mixed, _, sec := fire("railgun_t3", "autocannon_t3")
	if mixed["autocannon"] < 30 || mixed["railgun"] < 5 {
		t.Fatalf("each type should keep its own rate: %v in %.1f s", mixed, sec)
	}
	_, _, auto := fire("autocannon_t3")
	if sec < sec1 || sec > auto {
		t.Fatalf("a railgun overheats in %.1f s, an autocannon in %.1f, both in %.1f", sec1, auto, sec)
	}
	// Weak racks run cool, and must not cool a strong gun.
	if _, _, sec := fire("autocannon_t3", "missiles_t1", "missiles_t1", "missiles_t1"); sec > 1.3*auto {
		t.Fatalf("missile racks made the autocannon last %.1f s, against %.1f", sec, auto)
	}
}
