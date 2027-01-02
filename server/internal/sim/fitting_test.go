package sim

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// fitForTest puts a module in the ship flown, out of nowhere.
func fitForTest(p *catalog.PlayerState, id string) {
	ship := p.Flown()
	at := firstOf(ship, catalog.Modules[id].Slot)
	if catalog.IsStarter(id) {
		id = ""
	}
	setPart(ship, *at, id)
	syncOwned(p)
}

func docked(t *testing.T) (*World, *PlayerSession) {
	w := newContractWorld(t)
	dockAt(w, "worker", "core-0", cradleDock)
	w.players["worker"].Player.Credits = 1e6
	return w, w.players["worker"]
}

// count is how many of a part the pilot has anywhere.
func count(p *catalog.PlayerState, id string) int {
	n := p.Parts[id]
	for i := range p.Ships {
		for _, f := range p.Ships[i].Fitted() {
			if f == id {
				n++
			}
		}
	}
	return n
}

func TestSpareSlotsTakeTanksAndLasers(t *testing.T) {
	w, ps := docked(t)
	p := &ps.Player
	do(t, w, "worker", `{"type":"BUY_HULL","hullId":"kestrel"}`)
	do(t, w, "worker", `{"type":"BUY_MODULE","moduleId":"mining_t2","slot":"mount","index":1}`)
	one := w.computeStats(ps)
	do(t, w, "worker", `{"type":"BUY_MODULE","moduleId":"mining_t2","slot":"mount","index":2}`)
	do(t, w, "worker", `{"type":"BUY_MODULE","moduleId":"tank_t2","slot":"bay","index":0}`)
	do(t, w, "worker", `{"type":"BUY_MODULE","moduleId":"tank_t2","slot":"bay","index":4}`)
	two := w.computeStats(ps)
	if math.Abs(two.MiningYieldPerSec-one.MiningYieldPerSec*1.35) > 1e-9 || two.MaxFuel != 480 {
		t.Fatalf("two lasers mine %.3f against %.3f, tanks hold %.0f", two.MiningYieldPerSec, one.MiningYieldPerSec, two.MaxFuel)
	}
	if two.TotalAssetValue != one.TotalAssetValue+catalog.GearValue("mining_t2")+2*catalog.GearValue("tank_t2") {
		t.Fatalf("insured for %d", two.TotalAssetValue)
	}

	credits := p.Credits
	for _, cmd := range []string{
		`{"type":"BUY_MODULE","moduleId":"mining_t2","slot":"mount","index":2}`, // a second tap
		`{"type":"BUY_MODULE","moduleId":"mining_t2","slot":"mount","index":3}`,
		`{"type":"BUY_MODULE","moduleId":"mining_t2","slot":"mount","index":-1}`,
		`{"type":"BUY_MODULE","moduleId":"tank_t2","slot":"mount","index":0}`,
		`{"type":"BUY_MODULE","moduleId":"drive_t2","slot":"shield"}`,
		`{"type":"BUY_MODULE","moduleId":"drive_t2","slot":"engine"}`,
		`{"type":"FIT_PART","shipId":2,"slot":"mount","index":0,"partId":"railgun_t1"}`, // not owned
		`{"type":"FIT_PART","shipId":9,"slot":"mount","index":0,"partId":null}`,
		`{"type":"BUY_HULL","hullId":"vesper","another":true}`,
	} {
		refuse(t, w, "worker", cmd)
	}
	if p.Credits != credits {
		t.Fatal("a refused command took credits")
	}

	do(t, w, "worker", `{"type":"BUY_MODULE","moduleId":"railgun_t1","slot":"mount","index":0}`)
	do(t, w, "worker", `{"type":"BUY_MODULE","moduleId":"lance_t1","slot":"mount","index":1}`)
	if g := w.computeStats(ps).Guns; len(g) != 2 || g[0].Type != catalog.WeaponLance {
		t.Fatalf("a second weapon does not work beside the first: %+v", g)
	}
	do(t, w, "worker", fmt.Sprintf(`{"type":"FIT_PART","shipId":%d,"slot":"mount","index":1,"partId":"mining_t2"}`, p.ShipID))
	do(t, w, "worker", `{"type":"FIT_PART","shipId":2,"slot":"mount","index":2,"partId":null}`)
	if p.Parts["mining_t2"] != 1 || count(p, "mining_t2") != 2 {
		t.Fatalf("a part taken off is not with the spares: %v", p.Parts)
	}
	p.Fuel = 480
	do(t, w, "worker", `{"type":"FIT_PART","shipId":2,"slot":"bay","index":0,"partId":null}`)
	if p.Fuel != 240 {
		t.Fatalf("%.0f fuel in one tank of 240", p.Fuel)
	}
	p.DockedStationID = nil
	refuse(t, w, "worker", `{"type":"FIT_PART","shipId":2,"slot":"bay","index":0,"partId":"tank_t2"}`)
}

func TestAWholeLayoutIsFittedAtOnceOrNotAtAll(t *testing.T) {
	w, ps := docked(t)
	p := &ps.Player
	do(t, w, "worker", `{"type":"BUY_MODULE","moduleId":"tank_t2"}`)
	do(t, w, "worker", `{"type":"BUY_MODULE","moduleId":"weapon_t2"}`)
	do(t, w, "worker", `{"type":"BUY_MODULE","moduleId":"shield_t2"}`)
	do(t, w, "worker", `{"type":"BUY_HULL","hullId":"kestrel","another":true}`)
	p.Parts["mining_t2"] = 1
	p.Fuel = 240
	before, _ := json.Marshal(p)
	credits := p.Credits

	for _, cmd := range []string{
		`{"type":"FIT_LAYOUT","shipId":1,"mounts":["mining_t2","mining_t2"],"bays":["",""]}`,                      // one is missing
		`{"type":"FIT_LAYOUT","shipId":1,"mounts":["mining_t3",""],"bays":["",""],"buy":true}`,                    // not sold
		`{"type":"FIT_LAYOUT","shipId":1,"core":{"drive":"drive_t4"},"mounts":["",""],"bays":["",""],"buy":true}`, // only from another
		`{"type":"FIT_LAYOUT","shipId":1,"mounts":["weapon_t2","tank_t2"],"bays":["",""],"buy":true}`,             // a tank in a mount
		`{"type":"FIT_LAYOUT","shipId":1,"mounts":["tank_t2",""],"bays":["",""]}`,
		`{"type":"FIT_LAYOUT","shipId":1,"mounts":["","",""],"bays":["",""]}`,
		`{"type":"FIT_LAYOUT","shipId":1,"mounts":["nonsense",""],"bays":["",""]}`,
		`{"type":"FIT_LAYOUT","shipId":1,"core":{"engine":"drive_t2"},"mounts":["",""],"bays":["",""]}`,
		`{"type":"FIT_LAYOUT","shipId":7,"mounts":["",""],"bays":["",""]}`,
	} {
		refuse(t, w, "worker", cmd)
	}
	if after, _ := json.Marshal(p); string(after) != string(before) {
		t.Fatal("a refused layout changed something")
	}

	// The tank and the gun change places without losing fuel, the spare laser goes in, and a second tank is bought.
	do(t, w, "worker", `{"type":"FIT_LAYOUT","shipId":1,"core":{"shield":"shield_t2"},"mounts":["mining_t2","weapon_t2"],"bays":["tank_t2","tank_t2"],"buy":true}`)
	ship := p.Flown()
	if !slices.Equal(ship.Mounts, []string{"mining_t2", "weapon_t2"}) || !slices.Equal(ship.Bays, []string{"tank_t2", "tank_t2"}) || ship.Core["shield"] != "shield_t2" {
		t.Fatalf("fitted %+v", ship)
	}
	if spent := credits - p.Credits; spent != catalog.Modules["tank_t2"].Cost || p.Fuel != 240 || len(p.Parts) != 0 {
		t.Fatalf("spent %d, %.0f fuel, spares %v", spent, p.Fuel, p.Parts)
	}
	// Another ship can take parts from this one. What it does not name is taken off.
	do(t, w, "worker", `{"type":"FIT_LAYOUT","shipId":2,"mounts":["mining_t2","",""],"bays":["tank_t2","","","",""]}`)
	do(t, w, "worker", `{"type":"FIT_LAYOUT","shipId":1,"mounts":["","weapon_t2"],"bays":["",""]}`)
	if count(p, "tank_t2") != 2 || count(p, "mining_t2") != 1 || p.Parts["shield_t2"] != 1 || p.Parts["tank_t2"] != 1 {
		t.Fatalf("parts were made or lost: %v, spares %v", p.Ships, p.Parts)
	}
	p.Credits = 100
	refuse(t, w, "worker", `{"type":"FIT_LAYOUT","shipId":1,"mounts":["mining_t2","mining_t2"],"bays":["",""],"buy":true}`)
	p.DockedStationID = nil
	refuse(t, w, "worker", `{"type":"FIT_LAYOUT","shipId":1,"mounts":["",""],"bays":["",""]}`)
}

func TestShipsKeepTheirPartsTuningAndDamage(t *testing.T) {
	w, ps := docked(t)
	p := &ps.Player
	do(t, w, "worker", `{"type":"BUY_MODULE","moduleId":"shield_t2"}`)
	do(t, w, "worker", `{"type":"BUY_HULL","hullId":"kestrel","another":true}`)
	do(t, w, "worker", `{"type":"BUY_HULL","hullId":"kestrel","another":true}`)
	if len(p.Ships) != 3 || p.HullID != catalog.HullVesper {
		t.Fatalf("after buying two for the hangar: %v, in the %s", p.Ships, p.HullID)
	}
	do(t, w, "worker", `{"type":"BUY_MODULE","moduleId":"drive_t2"}`)
	p.Tuning["drive"], p.Hull = "drive_reach", 30
	vesper := w.computeStats(ps)

	do(t, w, "worker", `{"type":"BOARD_SHIP","shipId":2}`)
	if s := w.computeStats(ps); p.Hull != s.MaxHull || p.Equipped[catalog.SlotShield] != "shield_t1" || len(p.Tuning) != 0 {
		t.Fatalf("a bare ship came with %v, tuning %v, hull %.0f", p.Equipped, p.Tuning, p.Hull)
	}
	do(t, w, "worker", `{"type":"FIT_PART","shipId":2,"slot":"shield","partId":"shield_t2"}`) // out of the Vesper
	do(t, w, "worker", `{"type":"FIT_PART","shipId":1,"slot":"shield","partId":"shield_t2"}`) // and back
	if p.Equipped[catalog.SlotShield] != "shield_t1" || count(p, "shield_t2") != 1 || p.Shield != w.computeStats(ps).MaxShield {
		t.Fatalf("moving a part between ships: %v, shield %.0f", p.Equipped, p.Shield)
	}
	do(t, w, "worker", `{"type":"BOARD_SHIP","shipId":1}`)
	if s := w.computeStats(ps); !reflect.DeepEqual(s, vesper) || math.Abs(p.Hull-30) > 1e-9 {
		t.Fatalf("the Vesper changed in the hangar: hull %.0f, %+v, want %+v", p.Hull, s, vesper)
	}
	do(t, w, "worker", `{"type":"BOARD_SHIP","shipId":3,"bringParts":true}`)
	if p.Equipped[catalog.SlotShield] != "shield_t2" || p.Tuning["drive"] != "drive_reach" || len(p.ShipByID(1).Fitted()) != 0 {
		t.Fatalf("bringing the parts: %v, tuning %v, left %v", p.Equipped, p.Tuning, p.ShipByID(1))
	}
	do(t, w, "worker", `{"type":"BOARD_SHIP","shipId":1}`)
	if math.Abs(p.Hull-30) > 1e-9 {
		t.Fatalf("leaving the damaged ship repaired it to %.0f", p.Hull)
	}
	refuse(t, w, "worker", `{"type":"BOARD_SHIP","shipId":7}`)
	for len(p.Ships) < catalog.Rules.Fitting.MaxShips {
		do(t, w, "worker", `{"type":"BUY_HULL","hullId":"kestrel","another":true}`)
	}
	refuse(t, w, "worker", `{"type":"BUY_HULL","hullId":"kestrel","another":true}`)
}

func TestASmallerShipLeavesPartsWithTheSpares(t *testing.T) {
	w, ps := docked(t)
	p := &ps.Player
	p.ShipID = addShip(p, catalog.HullMeridian)
	ship := p.Flown()
	ship.Mounts = []string{"mining_t2", "mining_t3", "weapon_t2"}
	ship.Bays = []string{"tank_t2", "tank_t2", "tank_t3", "", "tank_t2"}
	p.Ships[0].Bays[1] = "tank_t2"
	syncOwned(p)
	want := map[string]int{"mining_t2": 1, "mining_t3": 1, "weapon_t2": 1, "tank_t2": 4, "tank_t3": 1}
	do(t, w, "worker", `{"type":"BOARD_SHIP","shipId":1,"bringParts":true}`)
	v := p.Flown()
	if !slices.Equal(v.Mounts, []string{"weapon_t2", "mining_t3"}) || !slices.Equal(v.Bays, []string{"tank_t3", "tank_t2"}) {
		t.Fatalf("took along %v and %v", v.Mounts, v.Bays)
	}
	for id, n := range want {
		if count(p, id) != n {
			t.Errorf("%d %s, want %d", count(p, id), id, n)
		}
	}
}

func TestLosingAShipTakesOnlyWhatWasFitted(t *testing.T) {
	w, ps := docked(t)
	p := &ps.Player
	do(t, w, "worker", `{"type":"BUY_HULL","hullId":"kestrel","another":true}`)
	p.Ships[0].Bays[0], p.Ships[0].Tuning = "tank_t2", map[string]string{"drive": "drive_reach"}
	p.ShipID = 2
	p.Ships[1].Bays = []string{"tank_t2", "tank_t2", "", "", ""}
	p.Tuning = map[string]string{"shield": "shield_heavy"}
	p.Parts["tank_t2"] = 1
	loseShip(p)
	if len(p.Ships) != 1 || p.ShipID != 1 || count(p, "tank_t2") != 2 || p.Tuning["drive"] == "" || p.Tuning["shield"] != "" {
		t.Fatalf("left with %+v, spares %v, tuning %v", p.Ships, p.Parts, p.Tuning)
	}
	loseShip(p)
	if len(p.Ships) != 1 || count(p, "tank_t2") != 1 || len(p.Tuning) != 0 {
		t.Fatalf("after losing the Vesper: %+v, spares %v, tuning %v", p.Ships, p.Parts, p.Tuning)
	}
}

func TestHiveModulesUseUpOneOfSeveral(t *testing.T) {
	w, ps := docked(t)
	p := &ps.Player
	p.ShipID = addShip(p, catalog.HullKestrel)
	p.Flown().Mounts = []string{"mining_t3", "mining_t3", ""}
	syncOwned(p)
	p.Cargo[catalog.ResourceHiveCore] = 30
	do(t, w, "worker", `{"type":"BUY_MODULE","moduleId":"mining_t4","slot":"mount","index":1}`)
	if !slices.Equal(p.Flown().Mounts, []string{"mining_t3", "mining_t4", ""}) || len(p.Parts) != 0 {
		t.Fatalf("fitted %v, spares %v", p.Flown().Mounts, p.Parts)
	}
}

func TestOldSavesGetShips(t *testing.T) {
	const old = `{"hullId":"aegis","ownedHulls":["vesper","kestrel","aegis"],"hull":100,
		"equipped":{"drive":"drive_t2","tank":"tank_t2","scanner":"scanner_t1","shield":"shield_t3","mining":"mining_t1","weapon":"lance_t2"},
		"ownedModules":["drive_t1","tank_t1","scanner_t1","shield_t1","mining_t1","weapon_t1","drive_t2","tank_t2","shield_t3","shield_t2","lance_t2","weapon_t2"],
		"tuning":{"weapon":"weapon_power"}}`
	var p catalog.PlayerState
	if err := json.Unmarshal([]byte(old), &p); err != nil {
		t.Fatal(err)
	}
	loadShips(&p)
	s := p.Flown()
	if len(p.Ships) != 3 || s.Chassis != catalog.HullAegis || p.Hull != 100 || p.Tuning["weapon"] == "" ||
		!slices.Equal(s.Fitted(), []string{"drive_t2", "shield_t3", "lance_t2", "tank_t2"}) ||
		!reflect.DeepEqual(p.Parts, map[string]int{"shield_t2": 1, "weapon_t2": 1}) {
		t.Fatalf("loaded %+v, spares %v", p.Ships, p.Parts)
	}
	var was catalog.PlayerState // older clients still find what they knew
	_ = json.Unmarshal([]byte(old), &was)
	slices.Sort(was.OwnedModules)
	got := slices.Sorted(slices.Values(p.OwnedModules))
	if !slices.Equal(got, was.OwnedModules) || !reflect.DeepEqual(p.Equipped, was.Equipped) || p.HullID != was.HullID || !slices.Equal(p.OwnedHulls, was.OwnedHulls) {
		t.Fatalf("the old fields became %v, %v, %v", got, p.Equipped, p.OwnedHulls)
	}
	raw, _ := json.Marshal(p)
	var again catalog.PlayerState
	if err := json.Unmarshal(raw, &again); err != nil {
		t.Fatal(err)
	}
	if loadShips(&again); !reflect.DeepEqual(again, p) {
		t.Fatalf("saving and loading changed\n%+v into\n%+v", p, again)
	}
}

func TestAnUnpackedWeaponWithoutAMountBecomesASpare(t *testing.T) {
	w, ps := docked(t)
	p := &ps.Player
	p.Flown().Mounts = []string{"mining_t2", "mining_t2"}
	syncOwned(p)
	p.Cargo["packed_lance_t2"] = 1
	do(t, w, "worker", `{"type":"UNPACK_GEAR","resourceId":"packed_lance_t2"}`)
	told := slices.ContainsFunc(ps.Events, func(e catalog.TelemetryEvent) bool {
		return e.Message == "Unpacked Focused Lance II. It is with your spare parts."
	})
	if p.Parts["lance_t2"] != 1 || !told {
		t.Fatalf("spares %v, events %v", p.Parts, ps.Events)
	}
}

func TestATierFourLanceFromAWreckUnpacks(t *testing.T) {
	w, ps := docked(t)
	ps.Player.Cargo["packed_lance_t4"] = 1
	do(t, w, "worker", `{"type":"UNPACK_GEAR","resourceId":"packed_lance_t4"}`)
	if !containsStr(ps.Player.OwnedModules, "lance_t4") || ps.Player.Cargo["packed_lance_t4"] != 0 {
		t.Fatalf("owns %v", ps.Player.OwnedModules)
	}
	refuse(t, w, "worker", `{"type":"START_JOB","makes":"packed_lance_t4","count":1}`)
}

func TestSavesFromOtherVersionsAreSafe(t *testing.T) {
	w, ps := docked(t)
	p := &ps.Player
	p.ShipID = addShip(p, "frigate_of_tomorrow")
	p.Flown().Core[catalog.SlotDrive] = "drive_t2"
	unknown := p.ShipID
	if loadShips(p); p.HullID != catalog.HullVesper || p.ShipByID(unknown) == nil || count(p, "drive_t2") != 1 {
		t.Fatalf("flying %s, ships %+v", p.HullID, p.Ships)
	}
	if err := w.boardShipLocked(ps, unknown, false); err == nil {
		t.Fatal("boarded a ship this version does not know")
	}
	old := catalog.PlayerState{HullID: "gone", Equipped: map[catalog.ModuleSlot]string{catalog.SlotDrive: "drive_t2"}, OwnedModules: []string{"drive_t2"}}
	if loadShips(&old); old.HullID != catalog.HullVesper || count(&old, "drive_t2") != 1 {
		t.Fatalf("lost the drive: %+v", old.Ships)
	}
	p.Hull = math.NaN()
	if _, _, err := w.marshalPlayerState(ps); err == nil {
		t.Fatal("a state that cannot be written was not reported")
	}
}

func TestAShipWithoutValueDoesNotUseUpAPolicy(t *testing.T) {
	w, ps, _ := duel(t, 200)
	p := &ps.Player
	p.InsuranceTier, p.InsuredFor = catalog.InsuranceUnchartedVoid, 2741
	w.damagePlayerLocked(ps, 1e6, "test")
	if p.InsuranceTier != catalog.InsuranceUnchartedVoid || p.InsuredFor != 2741 || p.ClaimWaitSec != 0 {
		t.Fatalf("left with %s for %d, waiting %.0f s", p.InsuranceTier, p.InsuredFor, p.ClaimWaitSec)
	}
}

func TestBayPartsChangeTheShipAndKeepItsDamage(t *testing.T) {
	w, ps := docked(t)
	p := &ps.Player
	bare := w.computeStats(ps)
	p.Hull = bare.MaxHull / 2
	do(t, w, "worker", `{"type":"BUY_MODULE","moduleId":"armour_t2","slot":"bay","index":0}`)
	do(t, w, "worker", `{"type":"BUY_MODULE","moduleId":"armour_t1","slot":"bay","index":1}`)
	s := w.computeStats(ps)
	if want := bare.MaxHull + 80 + 40*0.35; s.MaxHull != want || p.Hull != want/2 {
		t.Fatalf("hull %.1f of %.1f, want half of %.1f", p.Hull, s.MaxHull, want)
	}
	if math.Abs(s.MaxSpeed-bare.MaxSpeed*0.92) > 1e-9 || math.Abs(s.TurnRate-bare.TurnRate*0.92) > 1e-9 {
		t.Fatalf("speed %.1f and turning %.2f, against %.1f and %.2f", s.MaxSpeed, s.TurnRate, bare.MaxSpeed, bare.TurnRate)
	}
	for i := range 2 {
		do(t, w, "worker", fmt.Sprintf(`{"type":"FIT_PART","shipId":%d,"slot":"bay","index":%d,"partId":null}`, p.ShipID, i))
	}
	if math.Abs(p.Hull-bare.MaxHull/2) > 1e-9 {
		t.Fatalf("taking armour off and on should not repair or hurt: hull %.1f", p.Hull)
	}
	p.Flown().Bays = []string{"armour_t3", "armour_t3", "armour_t3", "armour_t3", "armour_t3", "armour_t3", "armour_t3", "thrusters_t1"}
	if s := w.computeStats(ps); math.Abs(s.MaxSpeed-bare.MaxSpeed*1.08*0.75) > 1e-9 || math.Abs(s.FuelPerLY-bare.FuelPerLY*1.05) > 1e-9 {
		t.Fatalf("seven armour plates and a thruster: speed %.1f, fuel %.2f a light-year", s.MaxSpeed, s.FuelPerLY)
	}
}

// A hold cannot shrink below its cargo, whichever way its cargo hold would go.
func TestArmourDoesNotChangeTheRepairBill(t *testing.T) {
	w, ps := docked(t)
	p := &ps.Player
	bill := func() int64 {
		p.Hull = w.computeStats(ps).MaxHull / 2
		had := p.Credits
		do(t, w, "worker", `{"type":"REPAIR_HULL"}`)
		if p.Hull != w.computeStats(ps).MaxHull {
			t.Fatal("not repaired")
		}
		return had - p.Credits
	}
	bare := bill()
	do(t, w, "worker", `{"type":"BUY_MODULE","moduleId":"armour_t2","slot":"bay","index":0}`)
	if armoured := bill(); bare != 150 || armoured != bare {
		t.Fatalf("half a hull costs %d cr bare and %d with armour, want 150", bare, armoured)
	}
}

// A hold that is needed cannot come off, also when boarding a smaller ship moves every part first.
func TestAFullHoldBringingPartsChangesNothing(t *testing.T) {
	w, ps := docked(t)
	p := &ps.Player
	do(t, w, "worker", `{"type":"BUY_MODULE","moduleId":"hold_t2","slot":"bay","index":0}`)
	vesper := p.ShipID
	p.ShipID = addShip(p, catalog.HullKestrel)
	hold := w.computeStats(ps).CargoCapacity
	p.Cargo = map[catalog.ResourceID]int{catalog.ResourceFerrite: int(hold / catalog.Resources[catalog.ResourceFerrite].VolumePerUnit)}
	before, _ := json.Marshal(p)
	refuse(t, w, "worker", fmt.Sprintf(`{"type":"BOARD_SHIP","shipId":%d,"bringParts":true}`, vesper))
	if after, _ := json.Marshal(p); string(after) != string(before) {
		t.Fatal("a refused swap changed something")
	}
}

func TestAFullHoldKeepsItsCargoHold(t *testing.T) {
	w, ps := docked(t)
	p := &ps.Player
	do(t, w, "worker", `{"type":"BUY_MODULE","moduleId":"hold_t2","slot":"bay","index":0}`)
	first := p.ShipID
	addShip(p, catalog.HullVesper)
	other := p.NextShipID
	hold := w.computeStats(ps).CargoCapacity
	p.Cargo = map[catalog.ResourceID]int{catalog.ResourceFerrite: int(hold / catalog.Resources[catalog.ResourceFerrite].VolumePerUnit)}
	before, _ := json.Marshal(p)
	for _, cmd := range []string{
		`{"type":"FIT_PART","shipId":FLOWN,"slot":"bay","index":0,"partId":null}`,
		`{"type":"BUY_MODULE","moduleId":"tank_t2","slot":"bay","index":0}`,
		`{"type":"FIT_PART","shipId":OTHER,"slot":"bay","index":1,"partId":"hold_t2"}`,
		`{"type":"FIT_LAYOUT","shipId":FLOWN,"mounts":["",""],"bays":["","tank_t2"],"buy":true}`,
		`{"type":"FIT_LAYOUT","shipId":OTHER,"mounts":["",""],"bays":["hold_t2",""]}`,
		`{"type":"BOARD_SHIP","shipId":OTHER}`,
	} {
		refuse(t, w, "worker", strings.NewReplacer("FLOWN", fmt.Sprint(first), "OTHER", fmt.Sprint(other)).Replace(cmd))
		if after, _ := json.Marshal(p); string(after) != string(before) {
			t.Fatalf("%s changed something", cmd)
		}
	}
	do(t, w, "worker", fmt.Sprintf(`{"type":"BOARD_SHIP","shipId":%d,"bringParts":true}`, other))
	if p.Flown().Bays[0] != "hold_t2" {
		t.Fatal("the cargo hold did not come along")
	}
}

// Each kind of work needs another chassis, whatever is bolted on. Parts are of tier II, which everyone can buy.
func TestEveryJobHasItsOwnBestChassis(t *testing.T) {
	w, ps := docked(t)
	p := &ps.Player
	type score struct {
		chassis catalog.HullID
		value   float64
	}
	best := map[string]score{}
	kinds := []string{"hold_t2", "armour_t2", "booster_t2", "thrusters_t2", "tank_t2"}
	for id, hull := range catalog.Hulls {
		if hull.Length > 60 { // a frigate costs several times as much, and may do more
			continue
		}
		for _, tool := range []string{"weapon_t2", "mining_t2"} {
			var fill func(bays []string, from int)
			fill = func(bays []string, from int) {
				if len(bays) < hull.Bays {
					for i := from; i < len(kinds); i++ {
						fill(append(slices.Clone(bays), kinds[i]), i)
					}
					return
				}
				p.Ships = []catalog.Ship{{ID: 1, Chassis: id, Core: map[catalog.ModuleSlot]string{"drive": "drive_t2", "shield": "shield_t2"}, Mounts: repeat(tool, hull.Mounts), Bays: bays}}
				p.ShipID = 1
				s := w.computeStats(ps)
				dps := 0.0
				for _, g := range s.Guns {
					dps += g.DPS
				}
				for job, v := range map[string]float64{
					"fighting":  dps * (s.MaxHull + s.MaxShield + 20*s.ShieldRegen),
					"mining":    s.MiningYieldPerSec,
					"hauling":   s.CargoCapacity,
					"exploring": s.JumpRangeLY * s.ScanRangeLY, // a Freighter full of tanks flies further, but cannot cross the gaps
				} {
					if v > best[job].value {
						best[job] = score{id, v}
					}
				}
			}
			fill(nil, 0)
		}
	}
	for job, want := range map[string]catalog.HullID{"fighting": catalog.HullAegis, "mining": catalog.HullKestrel, "hauling": catalog.HullFreighter, "exploring": catalog.HullMeridian} {
		if best[job].chassis != want {
			t.Errorf("%s is best in a %s, want a %s", job, best[job].chassis, want)
		}
	}
	t.Log(best)
}

// Saving, fitting and deleting builds never makes or loses a part.
func TestSavedBuilds(t *testing.T) {
	w, ps := docked(t)
	p := &ps.Player
	do(t, w, "worker", `{"type":"FIT_LAYOUT","shipId":1,"mounts":["mining_t2","weapon_t2"],"bays":["tank_t2","hold_t1"],"buy":true}`)
	parts := func() map[string]int {
		n := maps.Clone(p.Parts)
		for _, s := range p.Ships {
			for _, id := range s.Fitted() {
				n[id]++
			}
		}
		maps.DeleteFunc(n, func(_ string, v int) bool { return v == 0 })
		return n
	}
	had := parts()
	do(t, w, "worker", `{"type":"SAVE_BUILD","name":"  Rock   work ","chassis":"vesper","mounts":["mining_t2",""],"bays":["hold_t1",""]}`)
	do(t, w, "worker", `{"type":"SAVE_BUILD","name":"Fight","chassis":"vesper","mounts":["weapon_t2","weapon_t3"],"bays":["",""]}`) // one part is only wished for
	do(t, w, "worker", `{"type":"SAVE_BUILD","name":"Fight","chassis":"kestrel","mounts":["weapon_t2","",""],"bays":["","","","",""]}`)
	do(t, w, "worker", `{"type":"SAVE_BUILD","name":"Third","chassis":"vesper","mounts":["",""],"bays":["",""]}`)
	do(t, w, "worker", `{"type":"SAVE_BUILD","name":"Third","chassis":"vesper","mounts":["","mining_t2"],"bays":["",""]}`) // replaces it
	if len(p.Builds) != 4 || p.Builds[0].Name != "Rock work" || p.Builds[3].Mounts[1] != "mining_t2" {
		t.Fatalf("builds are %+v", p.Builds)
	}
	before, _ := json.Marshal(p)
	for _, cmd := range []string{
		`{"type":"SAVE_BUILD","name":"Fourth","chassis":"vesper","mounts":["",""],"bays":["",""]}`,
		`{"type":"SAVE_BUILD","name":" ","chassis":"vesper","mounts":["",""],"bays":["",""]}`,
		`{"type":"SAVE_BUILD","name":"123456789012345678901","chassis":"kestrel","mounts":["","",""],"bays":["","","","",""]}`,
		`{"type":"SAVE_BUILD","name":"A","chassis":"nothing","mounts":[],"bays":[]}`,
		`{"type":"SAVE_BUILD","name":"A","chassis":"aegis","mounts":["",""],"bays":["",""]}`,
		`{"type":"SAVE_BUILD","name":"Third","chassis":"vesper","mounts":["tank_t2",""],"bays":["",""]}`,
		`{"type":"SAVE_BUILD","name":"Third","chassis":"vesper","mounts":["nonsense",""],"bays":["",""]}`,
		`{"type":"DELETE_BUILD","name":"Rock work","chassis":"kestrel"}`,
		`{"type":"FIT_LAYOUT","shipId":1,"mounts":["weapon_t2","weapon_t3"],"bays":["",""]}`,
	} {
		refuse(t, w, "worker", cmd)
		if after, _ := json.Marshal(p); string(after) != string(before) {
			t.Fatalf("%s changed something", cmd)
		}
	}
	for _, b := range []catalog.Build{p.Builds[0], p.Builds[3]} {
		cmd, _ := json.Marshal(map[string]any{"type": "FIT_LAYOUT", "shipId": 1, "core": b.Core, "mounts": b.Mounts, "bays": b.Bays})
		do(t, w, "worker", string(cmd))
		if s := p.Flown(); !slices.Equal(s.Mounts, b.Mounts) || !slices.Equal(s.Bays, b.Bays) {
			t.Fatalf("the ship is %+v, not %+v", s, b)
		}
	}
	do(t, w, "worker", `{"type":"DELETE_BUILD","name":"Third","chassis":"vesper"}`)
	if now := parts(); len(p.Builds) != 3 || !maps.Equal(now, had) {
		t.Fatalf("%d builds, and parts went from %v to %v", len(p.Builds), had, now)
	}

	// A build that no longer goes with its chassis is dropped when the save is loaded.
	p.Builds = append(p.Builds, catalog.Build{Name: "Old", Chassis: "vesper", Mounts: []string{""}, Bays: []string{"", ""}})
	loadShips(p)
	if len(p.Builds) != 3 {
		t.Fatalf("builds after loading are %+v", p.Builds)
	}
}

func TestEachShipHasItsOwnPolicy(t *testing.T) {
	w, ps := docked(t)
	p := &ps.Player
	p.Credits = 1_000_000
	board := func(id int) {
		t.Helper()
		if err := w.boardShipLocked(ps, id, false); err != nil {
			t.Fatal(err)
		}
	}
	lose := func() (paid int64) {
		before := p.Credits
		ps.CurrentSystemID = frontierSys
		w.damagePlayerLocked(ps, 1e6, "test")
		return p.Credits - before
	}
	insured := func(chassis catalog.HullID) (id int, value int64) {
		t.Helper()
		id = addShip(p, chassis)
		board(id)
		do(t, w, ps.ID, `{"type":"BUY_INSURANCE","tierId":"uncharted_void"}`)
		return id, p.Flown().Value()
	}
	payout := func(value int64) int64 { return int64(float64(value) * catalog.Rules.Insurance.PayShare) }
	_, frigateValue := insured(catalog.HullHalberd)
	frigate := p.ShipID
	_, kestrelValue := insured(catalog.HullKestrel)
	first := p.ShipID
	second, _ := insured(catalog.HullKestrel)
	if s := p.ShipByID(frigate); s.InsuranceTier != catalog.InsuranceUnchartedVoid || s.InsuredFor != frigateValue {
		t.Fatalf("the parked frigate has %s for %d", s.InsuranceTier, s.InsuredFor)
	}

	// The hold is too full for the Vesper, so nothing changes.
	p.Cargo[catalog.ResourceFerrite] = 140
	if err := w.boardShipLocked(ps, p.ShipOf(catalog.HullVesper).ID, false); err == nil || p.InsuredFor != kestrelValue || p.Flown().InsuredFor != 0 {
		t.Fatalf("refused with %v, insured for %d", err, p.InsuredFor)
	}
	p.Cargo = map[catalog.ResourceID]int{}

	if paid := lose(); paid != payout(kestrelValue) || p.InsuranceTier != catalog.InsuranceNone || p.ShipByID(second) != nil {
		t.Fatalf("a Kestrel worth %d paid %d, and the Vesper has %s", kestrelValue, paid, p.InsuranceTier)
	}
	board(first)
	if p.InsuranceTier != catalog.InsuranceUnchartedVoid || p.ClaimWaitSec <= 0 {
		t.Fatalf("the other Kestrel has %s and waits %.0f s", p.InsuranceTier, p.ClaimWaitSec)
	}
	if paid, cost := lose(), premium(catalog.InsurancePolicies[catalog.InsuranceUnchartedVoid], kestrelValue); paid != cost {
		t.Fatalf("a second Kestrel gave back %d of %d", paid, cost)
	}
	board(frigate)
	if p.ClaimWaitSec != 0 || p.InsuredFor != frigateValue {
		t.Fatalf("the frigate waits %.0f s and is insured for %d", p.ClaimWaitSec, p.InsuredFor)
	}
	if paid := lose(); paid != payout(frigateValue) {
		t.Fatalf("a frigate worth %d paid %d", frigateValue, paid)
	}
}

func TestOldPolicyGoesToTheShipItWasBoughtFor(t *testing.T) {
	kestrel, frigate := catalog.GearValue("kestrel"), catalog.GearValue("halberd")
	for name, tc := range map[string]struct {
		insuredFor int64
		want       catalog.HullID
	}{
		"for the frigate":              {frigate - 5, catalog.HullHalberd},
		"for the Kestrel":              {kestrel, catalog.HullKestrel},
		"gives back whichever is lost": {0, catalog.HullHalberd},
	} {
		w, ps := docked(t)
		p := &ps.Player
		addShip(p, catalog.HullKestrel)
		addShip(p, catalog.HullHalberd)
		p.InsuranceTier, p.InsuredFor, p.ClaimWaits = catalog.InsuranceDeepFrontier, tc.insuredFor, nil
		loadShips(p)
		loadShips(p) // later loads change nothing
		if s := p.ShipOf(tc.want); p.InsuranceTier != catalog.InsuranceNone || s.InsuranceTier != catalog.InsuranceDeepFrontier || s.InsuredFor != tc.insuredFor {
			t.Errorf("%s: flying with %s, ships %+v", name, p.InsuranceTier, p.Ships)
		}
		if err := w.boardShipLocked(ps, p.ShipOf(tc.want).ID, false); err != nil {
			t.Fatal(err)
		}
		// Better parts since then do not take it off the ship being flown.
		p.Flown().Core[catalog.SlotShield] = "shield_t3"
		addShip(p, tc.want)
		p.ClaimWaits = nil
		loadShips(p)
		if p.InsuranceTier != catalog.InsuranceDeepFrontier || p.InsuredFor != tc.insuredFor {
			t.Errorf("%s: boarded with %s", name, p.InsuranceTier)
		}
	}
}
