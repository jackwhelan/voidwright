package sim

import (
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

// The scenario's results are recorded in testdata/parity_expected.json, so that a rule never changes
// unnoticed. tests/parity.test.ts holds the client's formulas and map to the tables among them.
// After changing a rule on purpose, record new results, and look at what differs:
//
//	go test ./internal/sim -run TestRecordedResults -update
var update = flag.Bool("update", false, "record new results in testdata/parity_expected.json")

type parityStep struct {
	Do        string                     `json:"do"`
	Command   map[string]interface{}     `json:"command"`
	Refused   bool                       `json:"refused"`
	Seconds   int                        `json:"seconds"`
	SystemID  string                     `json:"systemId"`
	PlanetID  string                     `json:"planetId"`
	StationID *string                    `json:"stationId"`
	Cargo     map[catalog.ResourceID]int `json:"cargo"`
	Credits   int64                      `json:"credits"`
	Hull      float64                    `json:"hull"`
	Name      string                     `json:"name"`
	Thrust    [2]float64                 `json:"thrust"`
	Weapon    string                     `json:"weapon"`
	Mounts    []string                   `json:"mounts"` // instead of the ship's own
	Slot      int                        `json:"slot"`
	Distance  float64                    `json:"distance"`
	Drones    [][2]float64               `json:"drones"`
	Group     []string                   `json:"group"` // variants that fight as one group; patrol drones on their own if empty
	Aim       map[string]interface{}     `json:"aim"`
	Tool      string                     `json:"tool"`
}

type parityScenario struct {
	Seed    uint32       `json:"seed"`
	Credits int64        `json:"credits"`
	Steps   []parityStep `json:"steps"`
}

type object = map[string]interface{}

func readTestdata(t *testing.T, name string, into interface{}) {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

func TestRecordedResults(t *testing.T) {
	t.Parallel() // long, and only reads the rules
	var sc parityScenario
	var want struct{ Tables, Checks object }
	readTestdata(t, "parity_scenario.json", &sc)
	readTestdata(t, "parity_expected.json", &want)

	got := object{"tables": parityTables(sc.Seed)}
	checks := object{}
	check := func(name string, state any) {
		checks[name] = toJSON(state)
		if !*update {
			t.Run(name, func(t *testing.T) { diffJSON(t, "", checks[name], want.Checks[name]) })
		}
	}
	if !*update {
		t.Run("tables", func(t *testing.T) { diffJSON(t, "", toJSON(got["tables"]), want.Tables) })
	}

	w := newContractWorld(t)
	delete(w.players, "issuer")
	ps := w.players["worker"]
	ps.Player.Credits = sc.Credits
	ps.Online = true // work stops for players who stay away
	epochMs := int64(catalog.Planets.Rules.SiteDays) * 86_400_000
	w.now = func() time.Time { return time.UnixMilli(1000 * epochMs) }
	for _, step := range sc.Steps {
		switch step.Do {
		case "command":
			if step.Command["structureId"] == "$last" {
				step.Command["structureId"] = w.sharedStructures[len(w.sharedStructures)-1].ID
			}
			if step.Command["outpostId"] == "$here" { // the pilot's colony in this system
				step.Command["outpostId"] = ps.Outposts[slices.IndexFunc(ps.Outposts, func(o catalog.OutpostState) bool { return o.SystemID == ps.CurrentSystemID && o.Hex != nil })].ID
			}
			if step.Command["hex"] == "$project" { // the nearest place for a grand project
				op := ps.outpost(step.Command["outpostId"].(string))
				step.Command["hex"] = planet.ProjectSpot(op, w.surfaceLocked(w.planetLocked(op.PlanetID)), w.othersOnLocked(op))
			}
			if step.Command["hex"] == "$port" { // where the spaceport is, or the nearest place for one
				op := ps.outpost(step.Command["outpostId"].(string))
				if op.Port != nil {
					step.Command["hex"] = op.Port.Hex
				} else {
					step.Command["hex"] = planet.PortSpot(op, w.surfaceLocked(w.planetLocked(op.PlanetID)), w.othersOnLocked(op))
				}
			}
			if step.Command["hex"] == "$monument" { // the nearest place for a monument
				step.Command["hex"] = monumentSpot(w, ps.outpost(step.Command["outpostId"].(string)))
			}
			if step.Command["id"] == "$last" { // the newest letter
				step.Command["id"] = ps.Lives.Letters[len(ps.Lives.Letters)-1].ID
			}
			if step.Command["shipId"] == "$ship" { // the first AI ship
				step.Command["shipId"] = ps.FleetShips[0].ID
			}
			raw, _ := json.Marshal(step.Command)
			if err := w.Dispatch(ps.ID, raw); (err != nil) != step.Refused {
				t.Fatalf("%s: refused = %v (%v), want %v", raw, err != nil, err, step.Refused)
			}
		case "tool":
			if err := w.UseTestTool(ps.ID, step.Tool); err != nil {
				t.Fatalf("%s: %v", step.Tool, err)
			}
		case "wait":
			for range step.Seconds {
				w.stepMacroLocked(1)
			}
		case "travel":
			w.enterJumpTransitLocked(ps)
			for range step.Seconds {
				if jt := ps.Player.JumpTransit; jt != nil {
					if jt.Elapsed++; jt.Elapsed >= jt.Duration && !w.passRelayLocked(ps, w.computeStats(ps)) {
						w.completeTransitArrivalLocked(ps)
					}
				}
			}
		case "orbit":
			for _, p := range w.ensureSystem(ps.CurrentSystemID).State.Planets {
				if p.ID == step.PlanetID {
					ps.Player.X, ps.Player.Y = math.Cos(p.OrbitAngle)*p.OrbitRadius, math.Sin(p.OrbitAngle)*p.OrbitRadius
				}
			}
		case "visit":
			x, y := universe.LandmarkSpot(w.stars[ps.CurrentSystemID])
			ps.Player.X, ps.Player.Y, ps.Player.DockedStationID = x+step.Distance, y, nil
		case "goto":
			ps.CurrentSystemID, ps.Player.DockedStationID = step.SystemID, step.StationID
			ps.Charted[step.SystemID] = true
		case "loadShip": // the first of the fleet
			ps.FleetShips[0].Cargo = step.Cargo
		case "setCargo":
			ps.Player.Cargo = step.Cargo
		case "setHull":
			ps.Player.Hull = step.Hull
		case "loseShip":
			w.destroyPlayerShipLocked(ps, "test")
		case "setCredits":
			ps.Player.Credits = step.Credits
		case "fly":
			inst, p := w.ensureSystem(ps.CurrentSystemID), &ps.Player
			step.Aim["type"] = "AIM"
			for _, c := range []object{{"type": "MANUAL_THRUST", "x": step.Thrust[0], "y": step.Thrust[1]}, step.Aim} {
				raw, _ := json.Marshal(c)
				if err := w.Dispatch(ps.ID, raw); err != nil {
					t.Fatalf("%s: %v", raw, err)
				}
			}
			inst.State.Projectiles = nil
			for range step.Seconds * 20 {
				w.stepPlayerPhysicsLocked(ps, inst, w.computeStats(ps), 0.05)
			}
			got := object{"vx": p.VX, "vy": p.VY, "angle": p.Angle, "weaponCooldown": p.WeaponCooldown, "weaponHeat": p.WeaponHeat,
				"overheated": p.Overheated, "coolDelay": p.CoolDelay, "hitDelay": p.HitDelay, "shots": len(inst.State.Projectiles), "lastShot": nil}
			if n := len(inst.State.Projectiles); n > 0 {
				s := inst.State.Projectiles[n-1]
				got["lastShot"] = []float64{s.VX, s.VY, s.Damage, s.Life}
			}
			check(step.Name, got)
		case "land": // at the spaceport they were told to dock at
			for i := 0; i < 2000 && ps.Player.DockedStationID == nil; i++ {
				w.stepPlayerPhysicsLocked(ps, w.ensureSystem(ps.CurrentSystemID), w.computeStats(ps), 0.05)
			}
			if landedAt(&ps.Player) == "" {
				t.Fatal("never landed")
			}
		case "duel":
			inst, p := w.ensureSystem(ps.CurrentSystemID), &ps.Player
			fitForTest(p, step.Weapon)
			ship := p.Flown()
			mounts := ship.Mounts
			if len(step.Mounts) > 0 {
				ship.Mounts = step.Mounts
			}
			p.X, p.Y, p.VX, p.VY, p.Hull = 2000, 0, 0, 0, 1e6
			ps.gunWait, p.WeaponHeat, p.CoolDelay, p.LanceFocus, p.Overheated = [4]float64{}, 0, 0, 0, false
			p.ManualThrust, p.Order = catalog.ManualThrust{}, catalog.ShipOrder{Type: "IDLE"}
			p.Missiles, w.simTime = w.computeStats(ps).Magazine, 1000
			p.Aim = &catalog.AimState{Firing: true}
			inst.State.Projectiles, inst.State.Drones, inst.State.Wrecks = nil, nil, nil
			for i, at := range step.Drones {
				d := catalog.DroneTypes["scout"]
				slot, anchor := 0, at
				if step.Group != nil {
					d, slot, anchor = catalog.DroneTypes[step.Group[i]], i, step.Drones[0]
				}
				inst.State.Drones = append(inst.State.Drones, catalog.DroneEntity{
					ID: fmt.Sprintf("duel-%d", i), Name: "Drone", Variant: d.Variant, Slot: slot, X: 2000 + at[0], Y: at[1], AnchorX: 2000 + anchor[0], AnchorY: anchor[1], PatrolRadius: 80,
					AggroRange: d.AggroRange, Hull: d.Hull, MaxHull: d.Hull, Shield: d.Shield, MaxShield: d.Shield, DPS: d.DPS, WeaponRange: d.WeaponRange, Speed: d.Speed,
				})
			}
			for range step.Seconds * 20 {
				w.stepPlayerPhysicsLocked(ps, inst, w.computeStats(ps), 0.05)
				p.Shield = 0
				w.stepDronesLocked(inst, 0.05)
				w.stepSystemProjectiles(inst, 0.05)
				w.simTime += 0.05
			}
			left := make([]interface{}, 0)
			for _, d := range inst.State.Drones {
				left = append(left, []float64{d.X, d.Y, d.Hull, d.Shield})
			}
			wrecks := make([]int, 0)
			for _, wr := range inst.State.Wrecks {
				wrecks = append(wrecks, wr.Cargo[catalog.ResourceDataCombat])
			}
			got := object{"drones": left, "hits": 1e6 - p.Hull, "shots": len(inst.State.Projectiles), "wrecks": wrecks, "missiles": p.Missiles, "lanceFocus": p.LanceFocus, "weaponHeat": p.WeaponHeat}
			check(step.Name, got)
			ship.Mounts = mounts
		case "ambush":
			inst, p := parityPlace(w, ps, 2000)
			p.AmbushSystemID, p.AmbushRisk = ps.CurrentSystemID, 0.9998
			risks := []float64{}
			for i := range step.Seconds * 20 {
				if i < 3 {
					w.raiseAmbushRiskLocked(ps, inst.State.Star, 0.05)
					risks = append(risks, p.AmbushRisk, p.AmbushIn)
				}
				w.stepPlayerPhysicsLocked(ps, inst, w.computeStats(ps), 0.05)
				p.Shield = 0 // only the guns count here, not the storm
				p.Hull += p.HazardDamageRate * 0.05
				w.stepDronesLocked(inst, 0.05)
				w.stepSystemProjectiles(inst, 0.05)
				stepVisitors(inst, 0.05)
				w.simTime += 0.05
			}
			drones := make([]interface{}, 0)
			for _, d := range inst.State.Drones {
				drones = append(drones, []interface{}{d.Variant, d.X, d.Y, d.Hull, d.LeaveIn})
			}
			got := object{"risks": risks, "drones": drones, "hits": 1e6 - p.Hull}
			check(step.Name, got)
		case "salvage": // the wreck that the test tool leaves, a second at a time
			inst, p := parityPlace(w, ps, 2000)
			inst.State.Drones, inst.State.Wrecks, p.Cargo = nil, nil, map[catalog.ResourceID]int{}
			if err := w.UseTestTool(ps.ID, ToolWreck); err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(object{"type": "SALVAGE", "targetId": inst.State.Wrecks[0].ID})
			if err := w.Dispatch(ps.ID, raw); err != nil {
				t.Fatal(err)
			}
			seconds := []any{}
			for range step.Seconds {
				for range 20 {
					w.stepPlayerPhysicsLocked(ps, inst, w.computeStats(ps), 0.05)
				}
				seconds = append(seconds, []any{p.SalvageSec, toJSON(p.Cargo), len(inst.State.Wrecks)})
			}
			check(step.Name, object{"seconds": seconds, "risk": p.AmbushRisk})
		case "convoy":
			inst, _ := parityPlace(w, ps, 9000)
			call := newCall(&inst.State, 7)
			w.calls = []*distressCall{call}
			run := func(seconds int) object {
				for range seconds * 20 {
					w.stepDronesLocked(inst, 0.05)
					w.stepSystemProjectiles(inst, 0.05)
					stepVisitors(inst, 0.05)
					w.stepCallsLocked(inst, 0.05)
					w.simTime += 0.05
				}
				drones := make([]interface{}, 0)
				for _, d := range inst.State.Drones {
					drones = append(drones, []interface{}{d.Variant, d.X, d.Y})
				}
				return object{"hull": call.Hull, "wave": call.Wave, "drones": drones}
			}
			start, waves := toJSON(call.DistressCall), []object{}
			for range call.Waves {
				waves = append(waves, run(step.Seconds))
				inst.State.Drones = nil
			}
			call.damage[ps.ID] = 100
			run(1)
			got := object{"start": start, "waves": waves, "open": len(w.calls)}
			check(step.Name, got)
		case "nest":
			inst, p := parityPlace(w, ps, 9000)
			n := newNest(&inst.State, step.Slot, 3)
			w.nests = []*hiveNest{n}
			start := toJSON(n.HiveNest)
			p.X, p.Y, n.State = n.X+260, n.Y, catalog.NestWaves
			run := func(seconds int) object {
				for range seconds * 20 {
					p.Shield = 0
					w.stepDronesLocked(inst, 0.05)
					w.stepSystemProjectiles(inst, 0.05)
					stepVisitors(inst, 0.05)
					w.stepNestLocked(inst, 0.05)
					w.simTime += 0.05
				}
				drones := make([]interface{}, 0)
				for _, d := range inst.State.Drones {
					drones = append(drones, []interface{}{d.Variant, d.Name, d.X, d.Y, d.Hull})
				}
				return object{"state": n.State, "wave": n.Wave, "stage": n.Stage, "hull": n.Hull, "hits": 1e6 - p.Hull, "drones": drones}
			}
			runs := []object{}
			for range n.Waves {
				runs = append(runs, run(step.Seconds))
				inst.State.Drones = nil
			}
			runs = append(runs, run(step.Seconds*2))
			for _, share := range []float64{0.6, 0.3} {
				inst.State.Drones[0].Hull = inst.State.Drones[0].MaxHull * share
				runs = append(runs, run(step.Seconds))
			}
			n.damage[ps.ID] = n.DamageNeed
			inst.State.Drones = inst.State.Drones[1:]
			run(1)
			got := object{"start": start, "runs": runs, "left": len(inst.State.Drones), "beaten": n.State == catalog.NestReturning}
			check(step.Name, got)
		case "stronghold":
			inst, p := parityPlace(w, ps, 9000)
			flown := p.HullID
			if catalog.Encounters.Stronghold.Levels[step.Slot-1].Seal > 0 {
				p.HullID = catalog.HullMonolith
			}
			h := w.placeStrongholdLocked(step.Slot, 3, inst.State.Star.ID)
			w.strongholds, w.nests, w.calls = []*stronghold{h}, nil, nil
			start := toJSON(h.Stronghold)
			p.X, p.Y = h.X+500, h.Y
			w.openStrongholdLocked(h)
			runs := []object{}
			for range hivePhases {
				for range step.Seconds * 20 {
					p.Hull, p.Shield = 1e6, 0
					w.stepDronesLocked(inst, 0.05)
					w.stepSystemProjectiles(inst, 0.05)
					stepVisitors(inst, 0.05)
					w.stepStrongholdLocked(inst, 0.05)
					w.simTime += 0.05
				}
				drones := make([]interface{}, 0)
				for _, d := range inst.State.Drones {
					drones = append(drones, []interface{}{d.Variant, d.X, d.Y, d.Hull, d.Shield, d.Covered, d.Sealed})
				}
				runs = append(runs, object{"phase": h.Phase, "left": h.Left, "hull": h.Hull, "drones": drones})
				destroyParts(w, h, ps.ID)
			}
			w.stepStrongholdLocked(inst, 0.05)
			p.HullID = flown
			check(step.Name, object{"start": start, "runs": runs, "beaten": h.State == catalog.StrongholdReturning, "peace": w.raidsViewLocked(ps).PeaceHours, "credits": ps.Player.Credits, "goods": toJSON(ps.Warehouses["core-0"])})
		case "raid":
			ps.CurrentSystemID = step.SystemID
			// One that nobody fights, one of which two waves are, and one that is beaten.
			inst, p := parityPlace(w, ps, 9000)
			op := &ps.Outposts[0]
			op.SystemID, op.PlanetID = inst.State.Star.ID, inst.State.Planets[0].ID
			op.Storage = map[catalog.ResourceID]int{ferrite: 200, "aetherite": 41, catalog.ResourceFood: 30}
			ps.Raids = raidState{Number: 1}
			delete(w.raids, op.SystemID)
			w.calls, w.nests = nil, nil
			run := func(seconds int) {
				for range seconds * 20 {
					p.Hull = 1e6
					w.stepDronesLocked(inst, 0.05)
					w.stepSystemProjectiles(inst, 0.05)
					stepVisitors(inst, 0.05)
					w.stepRaidFightLocked(inst, 0.05)
					w.simTime += 0.05
				}
			}
			runs := []object{}
			for _, waves := range []int{0, 1, 5} {
				w.startRaidLocked(ps, w.holdingLocked(ps, op.ID), 60)
				w.stepRaidClockLocked(ps, 60)
				fight := []object{}
				for i := 0; i < waves && ps.Raids.Now != nil; i++ {
					run(step.Seconds)
					drones := make([]interface{}, 0)
					for _, d := range inst.State.Drones {
						drones = append(drones, []interface{}{d.Variant, d.X, d.Y})
					}
					fight = append(fight, object{"raid": toJSON(w.raidsViewLocked(ps).Raids[0]), "drones": drones})
					for _, d := range inst.State.Drones {
						w.recordHitLocked(&d, ps.ID, 60)
					}
					inst.State.Drones = nil
					run(7)
				}
				inst.State.Drones = nil
				ps.Online = false
				w.stepRaidClockLocked(ps, 60)
				ps.Online = true
				v := w.raidsViewLocked(ps)
				runs = append(runs, object{"fight": fight, "report": toJSON(v.Reports[0]), "holding": toJSON(v.Holdings[op.ID]), "storage": toJSON(op.Storage), "raided": toJSON(op.Raided)})
			}
			// Its defences wane, and supplies restore them.
			ps.Raids.Peace = 1e9
			level := op.DefenseLevel
			op.DefenseLevel = 3
			worn := []object{}
			for i := range 2 {
				if i > 0 {
					if err := w.Dispatch(ps.ID, json.RawMessage(`{"type":"RESTORE_DEFENCES"}`)); err != nil {
						t.Fatal(err)
					}
				} else {
					w.stepRaidClockLocked(ps, 15*daySec)
				}
				v := w.raidsViewLocked(ps)
				worn = append(worn, object{"holding": toJSON(v.Holdings[op.ID]), "upkeep": toJSON(v.Upkeep), "credits": ps.Player.Credits})
			}
			op.DefenseLevel = level
			check(step.Name, object{"runs": runs, "credits": ps.Player.Credits, "worn": worn})
		case "check":
			check(step.Name, parityState(w, ps))
		default:
			t.Fatalf("unknown step %q", step.Do)
		}
	}
	if *update {
		got["checks"] = checks
		raw, err := json.MarshalIndent(rounded(toJSON(got)), "", " ")
		if err == nil {
			err = os.WriteFile("testdata/parity_expected.json", append(raw, '\n'), 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	} else if len(checks) != len(want.Checks) {
		t.Fatalf("compared %d checks, %d recorded", len(checks), len(want.Checks))
	}
}

// rounded keeps six decimals: the last digits of a float can differ between machines.
func rounded(v any) any {
	switch x := v.(type) {
	case float64:
		return math.Round(x*1e6) / 1e6
	case object:
		for k := range x {
			x[k] = rounded(x[k])
		}
	case []any:
		for i := range x {
			x[i] = rounded(x[i])
		}
	}
	return v
}

// parityPlace puts the pilot far out with nothing else around.
func parityPlace(w *World, ps *PlayerSession, x float64) (*SystemInstance, *catalog.PlayerState) {
	inst, p := w.ensureSystem(ps.CurrentSystemID), &ps.Player
	p.X, p.Y, p.VX, p.VY, p.Hull, p.Shield = x, 0, 0, 0, 1e6, 0
	ps.gunWait, p.WeaponHeat, p.CoolDelay, p.Overheated, p.Aim, p.DockedStationID = [4]float64{}, 0, 0, false, nil, nil
	p.ManualThrust, p.Order = catalog.ManualThrust{}, catalog.ShipOrder{Type: "IDLE"}
	w.simTime = 1000
	inst.State.Projectiles, inst.State.Wrecks, inst.State.Drones = nil, nil, nil
	return inst, p
}

func addStops(o object, stops []catalog.RelayStop) {
	ids := []string{}
	for _, s := range stops {
		ids = append(ids, s.SystemID)
	}
	if len(ids) > 0 {
		o["stops"] = ids
	}
}

func parityState(w *World, ps *PlayerSession) object {
	quotes := w.getMarketQuotesLocked(ps.CurrentSystemID)
	fleet := toJSON(ps.FleetShips).([]interface{})
	for _, f := range fleet {
		drop(f, "x", "y", "angle")
	}
	structures := make([]interface{}, 0)
	for _, st := range w.sharedStructures {
		s := toJSON(st.ModularStructure)
		drop(s, "id", "x", "y", "shield", "turretCooldown")
		structures = append(structures, s)
	}
	vaults := slices.Sorted(maps.Keys(w.openedVaults))
	var spool interface{}
	if sp := ps.Player.JumpSpool; sp != nil {
		spool = object{"target": sp.TargetSystemID, "fuel": sp.FuelCost, "hull": sp.HullCost, "seconds": sp.TransitDuration}
		addStops(spool.(object), sp.Stops)
	}
	var transit interface{}
	if jt := ps.Player.JumpTransit; jt != nil {
		transit = object{"from": jt.FromSystemID, "to": jt.TargetSystemID, "elapsed": jt.Elapsed, "seconds": jt.Duration}
		addStops(transit.(object), jt.Stops)
	}
	landmark := toJSON(w.landmarkViewLocked(ps.CurrentSystemID))
	if landmark != nil {
		drop(landmark, "helpers")
	}
	jobs := toJSON(ps.Jobs)
	for _, j := range jobs.([]any) {
		drop(j, "place")
	}
	letters := []object{}
	for _, l := range ps.lettersView() {
		letters = append(letters, object{"from": l.From, "title": l.Title, "chosen": l.Chosen, "got": l.Got, "unread": l.Unread})
	}
	return object{
		"fuel": ps.Player.Fuel, "spool": spool, "transit": transit, "systemsCharted": ps.StatsTracker.SystemsCharted, "landmark": landmark, "stories": ps.storiesView(),
		"relays": w.relayLinksLocked(ps.ID), "repairedRelays": w.repairedRelaysLocked(),
		"planetInfo": w.planetInfoLocked(ps, w.ensureSystem(ps.CurrentSystemID)), "expedition": ps.Expedition, "crew": ps.Crew,
		"planetRecords": ps.PlanetRecords, "vaults": append([]string{}, vaults...),
		"credits": ps.Player.Credits, "earned": ps.StatsTracker.TotalCreditsEarned, "cargo": ps.Player.Cargo,
		"ships": ps.Player.Ships, "parts": ps.Player.Parts, "shipId": ps.Player.ShipID,
		"hull": ps.Player.HullID, "equipped": ps.Player.Equipped, "insurance": []any{ps.Player.InsuranceTier, ps.Player.InsuredFor, ps.Player.ClaimWaitSec},
		"queue": ps.ResearchQueue, "jobs": jobs, "ownedModules": ps.Player.OwnedModules, "ownedHulls": ps.Player.OwnedHulls, "tuning": ps.Player.Tuning, "oreMined": ps.StatsTracker.OreMined, "hullPoints": ps.Player.Hull,
		"research": ps.UnlockedResearch, "stats": w.computeStats(ps), "outposts": ps.Outposts,
		"fleet": fleet, "structures": structures, "quotes": quotes, "markets": w.markets,
		"warehouses": ps.Warehouses, "allowance": ps.ExchangeAllowance, "fleetLimit": fleetLimit(ps),
		"fleetUnpaid": ps.FleetUnpaid, "reserves": w.fleetReservesLocked(ps), "readings": w.readingsLocked(ps),
		"captains": ps.captainsView(), "letters": letters,
	}
}

func drop(v interface{}, keys ...string) {
	for _, k := range keys {
		delete(v.(object), k)
	}
}

var parityGrids = map[string]map[string]catalog.GridTileType{
	"starter":    catalog.StarterStationGrid(),
	"relay":      catalog.JumpRelayPresetGrid(),
	"noPower":    {"2,2": "core", "2,1": "shipyard", "1,2": "turret"},
	"detached":   {"2,2": "core", "0,0": "reactor"},
	"noCore":     {"2,1": "reactor"},
	"twoMarkets": {"2,2": "core", "2,1": "reactor", "1,1": "reactor", "1,2": "market", "3,2": "market"},
}

func parityTables(seed uint32) object {
	all, unlocked := make([]catalog.ResearchID, 0), make(map[catalog.ResearchID]bool)
	for id := range catalog.ResearchTree {
		all, unlocked[id] = append(all, id), true
	}
	w := &World{}
	stats := object{}
	for id := range catalog.Hulls {
		for tier := 1; tier <= 3; tier++ {
			ps := &PlayerSession{Player: catalog.PlayerState{HullID: id, Equipped: map[catalog.ModuleSlot]string{}}}
			for _, slot := range catalog.SlotOrder {
				ps.Player.Equipped[slot] = fmt.Sprintf("%s_t%d", slot, tier)
			}
			loadShips(&ps.Player)
			stats[fmt.Sprintf("%s t%d", id, tier)] = w.computeStats(ps)
			ps.UnlockedResearch = all
			stats[fmt.Sprintf("%s t%d researched", id, tier)] = w.computeStats(ps)
		}
	}
	for id, m := range catalog.Modules {
		if m.Slot == catalog.SlotWeapon {
			ps := &PlayerSession{Player: catalog.PlayerState{HullID: catalog.HullVesper, Equipped: map[catalog.ModuleSlot]string{catalog.SlotWeapon: id}}}
			loadShips(&ps.Player)
			stats["weapon "+id] = w.computeStats(ps)
		}
	}
	for id, h := range catalog.Hulls { // one weapon, then lasers and tanks everywhere, from the worst to the best
		ship := newShip(1, id)
		for i := range ship.Mounts {
			ship.Mounts[i] = "mining_t" + fmt.Sprint(i%4+1)
		}
		ship.Mounts[h.Mounts-1] = "lance_t2"
		for i := range ship.Bays {
			ship.Bays[i] = "tank_t" + fmt.Sprint(i%2+2)
		}
		ps := &PlayerSession{Player: catalog.PlayerState{ShipID: 1, Ships: []catalog.Ship{ship}}}
		stats[fmt.Sprintf("%s full", id)] = w.computeStats(ps)
		guns := []string{"weapon_t1", "missiles_t3", "railgun_t3", "weapon_t2", "lance_t1"} // of several types and tiers
		copy(ps.Player.Ships[0].Mounts, guns)
		bays := []string{"armour_t1", "armour_t3", "hold_t3", "thrusters_t2", "thrusters_t3", "booster_t2", "booster_t1", "armour_t2"}
		if h.Bays < 5 {
			bays = bays[2:]
		}
		ps.Player.Ships[0].Bays = bays[:min(h.Bays, len(bays))]
		ps.Player.Tuning = map[string]string{"auxiliary": "aux_plating"}
		stats[fmt.Sprintf("%s armed", id)] = w.computeStats(ps)
		ps.Player.Ships[0].Bays = []string{"ward_t2", "ward_t3"} // only the best one counts
		stats[fmt.Sprintf("%s warded", id)] = w.computeStats(ps)
	}

	pay := object{}
	for _, rid := range []catalog.ResourceID{"food", "cobalt", "packed_freighter"} {
		pay[string(rid)] = []int64{haulPay(rid, 1, 5, 0), haulPay(rid, 90, 30, 1), haulPay(rid, 91, 412.7, 5)}
	}

	upgrades := object{}
	for _, track := range []catalog.OutpostUpgradeTrack{"extractor", "refinery", "defense"} {
		costs := make([]int64, catalog.OutpostUpgradeMaxLevel(track))
		for lvl := range costs {
			costs[lvl] = catalog.OutpostUpgradeCost(track, lvl, 100, 1)
		}
		upgrades[string(track)] = costs
	}
	grids := object{}
	for name, grid := range parityGrids {
		v := modular.ValidateModularGrid(grid, unlocked)
		credits, ore := modular.ComputeGridUpgradeDeltaCost(catalog.StarterStationGrid(), grid)
		refund, refundOre := modular.ComputeStructureSalvageRefund(grid)
		grids[name] = object{
			"stats": object{
				"valid": v.Valid, "storageCapacity": v.StorageCapacity, "maxShield": v.MaxShield, "turretDps": v.TurretDPS,
				"hasJumpRelay": v.HasJumpRelay, "hasMarket": v.HasMarket, "hasShipyard": v.HasShipyard,
			},
			"validWithoutResearch": modular.ValidateModularGrid(grid, nil).Valid,
			"upgradeFromStarter":   object{"credits": credits, "ore": ore},
			"refund":               object{"credits": refund, "ore": refundOre},
		}
	}
	systems := object{}
	for id, star := range universe.GenerateArchipelago(seed, 1).Stars {
		h := universe.HydrateStarSystem(star, nil)
		planets, asteroids, drones, loot := []interface{}{}, []interface{}{}, []interface{}{}, []interface{}{}
		for _, p := range h.Planets {
			planets = append(planets, []interface{}{p.PrimaryResource, p.SecondaryResource, p.Richness, p.OrbitRadius})
		}
		for _, a := range h.Asteroids {
			asteroids = append(asteroids, []interface{}{a.ResourceID, a.Amount})
		}
		for _, d := range h.Drones {
			drones = append(drones, []interface{}{d.ID, d.Variant, d.Slot, d.X, d.Y, d.FireCooldown, d.MaxHull, d.MaxShield, d.Loot})
		}
		for _, d := range h.Derelicts {
			loot = append(loot, d.Loot)
		}
		systems[id] = object{
			"at": []float64{star.X, star.Y}, "zone": star.Security, "hazard": star.HazardLevel,
			"planets": planets, "asteroids": asteroids, "drones": drones, "loot": loot,
		}
	}
	ground := object{}
	for _, star := range universe.GenerateArchipelago(seed, 1).Stars {
		if star.Security != catalog.SecurityCore {
			continue
		}
		for _, pl := range universe.HydrateStarSystem(star, nil).Planets {
			p := planet.NewProfile(planet.Seed(star.Seed, pl.ID), pl, star.Security)
			s := planet.NewSurface(p, pl, star.Security)
			var deposits, vents, fertile []string
			for h := range len(s.Terrain) {
				if d, ok := s.Deposits[h]; ok {
					deposits = append(deposits, fmt.Sprintf("%d:%s:%d", h, d.ResourceID, d.Size))
				}
				if s.Vents[h] {
					vents = append(vents, fmt.Sprint(h))
				}
				if s.Fertile[h] {
					fertile = append(fertile, fmt.Sprint(h))
				}
			}
			ground[pl.ID] = object{
				"climate": []interface{}{p.World, p.Gravity, p.Temperature, p.Water, p.Atmosphere, p.Radiation, p.Stability, p.Habitability, p.Width, p.Height, p.Risk},
				"traits":  p.Traits, "effects": p.Effects, "terrain": s.Terrain, "deposits": strings.Join(deposits, ","),
				"vents": strings.Join(vents, ","), "fertile": strings.Join(fertile, ","), "vault": s.VaultHex,
				"sites": planet.Sites(p, s, 1000),
			}
		}
	}
	vaults := []*catalog.VaultState{}
	for s := range uint32(6) {
		vaults = append(vaults, planet.NewVault(s+1))
	}
	openMap := map[catalog.SecurityZone]map[string]int{}
	for _, star := range universe.GenerateArchipelago(seed, catalog.Rules.Map.CellRadius).Stars {
		if openMap[star.Security] == nil {
			openMap[star.Security] = map[string]int{}
		}
		h := universe.HydrateStarSystem(star, nil)
		openMap[star.Security]["systems"]++
		openMap[star.Security]["relics"] += universe.RelicsIn(&h)
	}
	zones := []catalog.SecurityZone{"CORE", "FRONTIER", "DEEP_VOID"}
	mineable, deploy := object{}, []int64{}
	for _, z := range zones {
		ids := []catalog.ResourceID{}
		for _, r := range catalog.ResourceOrder {
			if catalog.IsResourceMineableInSecurity(r, z) {
				ids = append(ids, r)
			}
		}
		mineable[string(z)] = ids
		deploy = append(deploy, catalog.OutpostDeployCost(z))
	}
	var found []int64
	for n := range 25 {
		found = append(found, catalog.SettlementCost(80+n*3, 0.85, n, float64(n*83)))
	}
	town := object{"road": catalog.RoadCost(113, 0.85), "stage": catalog.StageCost(2, 113, 0.85)}
	for _, def := range catalog.Town.Buildings {
		var costs [][4]int64
		for level := 1; level <= catalog.BuildingLevels; level++ {
			credits, goods := catalog.BuildingCost(def, level, 113, 0.85)
			total := 0
			for _, n := range goods {
				total += n
			}
			costs = append(costs, [4]int64{credits, int64(total), catalog.MoveCost(def, level, 113, 0.85), catalog.BuildingRefund(def, level, 113, 0.85)})
		}
		town[def.ID] = costs
	}
	jumps := [][3]int{}
	for _, ly := range []float64{0, 3, 8.5, 16, 22.7, 30, 41.3, 52.8, 100, 150} {
		jumps = append(jumps, [3]int{
			catalog.ComputeJumpDurationSec(ly, false, false),
			catalog.ComputeJumpDurationSec(ly, true, false),
			catalog.ComputeJumpDurationSec(ly, true, true),
		})
	}
	boards := [][]string{}
	for day := range int64(12) {
		titles := []string{}
		for _, j := range boardJobs(seed, 20000+day) {
			titles = append(titles, j.Title)
		}
		boards = append(boards, titles)
	}
	galaxy := &World{worldSeed: seed}
	for _, s := range universe.GenerateArchipelago(seed, catalog.Rules.Map.CellRadius).Stars {
		galaxy.starList = append(galaxy.starList, s)
	}
	nests := make([][]string, len(catalog.Encounters.Nest.Slots))
	for slot := range nests {
		for number := range int32(6) {
			nests[slot] = append(nests[slot], galaxy.nestSiteLocked(slot, number))
		}
	}
	rare := [][]string{}
	for s := range uint32(16) {
		stars, found := universe.GenerateArchipelago(s, catalog.Rules.Map.CellRadius).Stars, []string{}
		universe.EnsureRareOres(stars)
		for _, id := range slices.Sorted(maps.Keys(stars)) {
			if ores := stars[id].ExtraOres; len(ores) > 0 {
				found = append(found, fmt.Sprintf("%s:%s:%v", id, ores[0], universe.OresIn(stars[id])[0]))
			}
		}
		rare = append(rare, found)
	}
	whole := universe.GenerateGalaxy(seed)
	samples, sum := object{}, 0.0
	for i, s := range whole.List {
		sum += math.Abs(s.X) + math.Abs(s.Y) + float64(s.HazardLevel)
		if i%100 != 0 {
			continue
		}
		h := universe.HydrateStarSystem(s, nil)
		drones, veins, planets := []string{}, []string{}, []string{}
		for _, d := range h.Drones {
			drones = append(drones, string(d.Variant))
		}
		for _, a := range h.Asteroids {
			veins = append(veins, fmt.Sprintf("%s:%d", a.ResourceID, a.MaxAmount))
		}
		for _, p := range h.Planets {
			planets = append(planets, fmt.Sprintf("%s:%s", p.PrimaryResource, p.SecondaryResource))
		}
		samples[s.ID] = []any{s.Name, s.X, s.Y, s.Region, s.Trait, s.HazardType, s.HazardLevel, universe.RelicsIn(&h),
			strings.Join(drones, ","), strings.Join(veins, ","), strings.Join(planets, ",")}
	}
	return object{
		"galaxy": object{"systems": len(whole.List), "clusters": len(whole.Clusters), "sum": math.Round(sum), "samples": samples},
		"nests":  nests, "boards": boards, "landmarks": parityLandmarks(seed, nil), "skyLandmarks": parityLandmarks(seed, skyChanges(seed)), "jumpSeconds": jumps, "deploy": deploy, "found": found, "town": town, "mineable": mineable, "upgrades": upgrades,
		"stats": stats, "haulPay": pay, "grids": grids, "systems": systems, "openMap": openMap, "ground": ground, "vaults": vaults, "rareOres": rare, "crew": parityCrew(),
	}
}

// parityCrew is what the client shows about a trip before the player decides.
func parityCrew() object {
	out := object{}
	for n, roles := range [][]string{{"geologist", "engineer", "medic"}, {"guard", "pilot"}, {"medic"}} {
		e := &catalog.Expedition{MaxHull: 5, Items: map[string]int{"climbing": n % 2}}
		for i, role := range roles {
			e.Crew = append(e.Crew, catalog.CrewMember{ID: i, Role: role, Habit: catalog.Expeditions.Habits[(i+3*n)%len(catalog.Expeditions.Habits)].ID, Skill: 1 + (i+n)%3, Hurt: n == 0 && i == 2})
		}
		if n == 1 { // friends, one of whom has a second habit
			e.Crew[0].Friends, e.Crew[1].More = []catalog.CrewFriend{{ID: 1}}, []string{"lucky"}
		}
		moves, choices := object{}, object{}
		for _, t := range catalog.Planets.Terrain {
			moves[t.ID] = planet.MoveCost(e, t)
		}
		for id := range catalog.CrewPlaces {
			list := []any{}
			for _, c := range planet.CrewChoices(id) {
				risk := 0
				if c.Danger {
					risk = max(1, int(math.Round(float64((100-planet.Odds(e, c))*planet.HurtOdds(e))/100)))
				}
				list = append(list, []int{planet.Odds(e, c), risk, planet.ChoiceCost(e, c)})
			}
			choices[id] = list
		}
		out[strings.Join(roles, " ")] = object{"moves": moves, "choices": choices}
	}
	return out
}

// skyChanges is one of each thing that an event can leave. skyChanges in parity.test.ts does the same.
func skyChanges(seed uint32) (out []catalog.SkyChange) {
	var wild []string
	for id, s := range universe.GenerateGalaxy(seed).Stars {
		if s.Security == catalog.SecurityDeepVoid && math.Hypot(s.X, s.Y) > 120 {
			wild = append(wild, id)
		}
	}
	slices.Sort(wild)
	for i, kind := range []string{"black_hole", "nebula", "ice", "colony"} {
		c := catalog.SkyChange{SystemID: wild[i*7], Name: fmt.Sprintf("Left %d", i)}
		raw, _ := json.Marshal(kind)
		_ = json.Unmarshal(raw, &c.Kind)
		if kind == "nebula" {
			c.RadiusLY = 25
		}
		out = append(out, c)
	}
	return out
}

func parityLandmarks(seed uint32, changes []catalog.SkyChange) object {
	l, stars := universe.LandmarksOf(seed), universe.GenerateGalaxy(seed).Stars
	if changes != nil {
		list := slices.Collect(maps.Values(stars))
		l = l.With(changes, stars, universe.IndexStars(list))
	}
	sites := []object{}
	for i, id := range slices.Sorted(maps.Keys(l.Sites)) {
		if i%10 == 0 {
			x, y := universe.LandmarkSpot(stars[id])
			sites = append(sites, object{
				"id": id, "kind": l.Sites[id], "x": x, "y": y, "goods": universe.RelayGoods(stars[id]),
				"name": universe.TraderName(stars[id]), "offers": universe.TraderOffers(stars[id], int64(20000+len(l.Sites))),
			})
		}
	}
	return object{"count": len(l.Sites), "clouded": len(l.Clouded), "nebulae": len(l.Nebulae), "first": l.Nebulae[:5], "sites": sites}
}

func toJSON(v interface{}) interface{} {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	var out interface{}
	_ = json.Unmarshal(raw, &out)
	return out
}

// diffJSON reports every difference, allowing for the six decimals results are recorded with.
func diffJSON(t *testing.T, at string, got, want interface{}) {
	t.Helper()
	switch g := got.(type) {
	case float64:
		if x, ok := want.(float64); ok && math.Abs(g-x) <= 2e-6 {
			return
		}
	case object:
		x, ok := want.(object)
		if !ok {
			break
		}
		for k := range g {
			diffJSON(t, at+"/"+k, g[k], x[k])
		}
		for k := range x {
			if _, ok := g[k]; !ok {
				t.Errorf("%s/%s: missing, recorded as %v", at, k, x[k])
			}
		}
		return
	case []interface{}:
		x, ok := want.([]interface{})
		if !ok || len(g) != len(x) {
			break
		}
		for i := range g {
			diffJSON(t, fmt.Sprintf("%s/%d", at, i), g[i], x[i])
		}
		return
	default:
		if got == want {
			return
		}
	}
	t.Errorf("%s: got %v, recorded %v", at, got, want)
}
