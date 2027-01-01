package sim

import (
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

const (
	relaySysC = "cluster-vela-2"
	road      = `{"type":"JUMP_SYSTEM","via":["` + relaySysB + `"],"targetSystemId":"` + relaySysC + `"`
)

// roadWorld is tollWorld with a third relay further on. The trip costs 100+40 and then 40+7.
func roadWorld(t *testing.T) (*World, *PlayerSession) {
	w := tollWorld(t)
	relay(w, "c", relaySysC, "issuer", 7)
	ps := w.players["worker"]
	ps.Charted[relaySysC] = true
	return w, ps
}

func untilStop(t *testing.T, w *World, ps *PlayerSession, sysID string) {
	t.Helper()
	for i := 0; i < 20000 && (ps.Player.JumpSpool != nil || ps.Player.JumpTransit != nil); i++ {
		w.Step(0.05)
	}
	if ps.CurrentSystemID != sysID || ps.Player.JumpTransit != nil {
		t.Fatalf("came out in %s, want %s", ps.CurrentSystemID, sysID)
	}
}

func untilPast(t *testing.T, w *World, ps *PlayerSession) {
	t.Helper()
	for i := 0; i < 20000; i++ {
		if jt := ps.Player.JumpTransit; jt != nil && jt.TargetSystemID == relaySysC {
			return
		}
		w.Step(0.05)
	}
	t.Fatal("never travelled on")
}

func TestRelayRoadChargesEachJumpAsItStarts(t *testing.T) {
	w, ps := roadWorld(t)
	stats := w.computeStats(ps)
	first := relayFuel(w.stars[frontierSys], w.stars[relaySysB], stats)
	second := relayFuel(w.stars[relaySysB], w.stars[relaySysC], stats)
	refuse(t, w, "worker", road+`,"maxTollCredits":186}`)
	do(t, w, "worker", road+`,"maxTollCredits":187}`)
	run(w, 2, 0.05)
	if wantCredits(t, w, "worker", 860); ps.Player.Fuel != float64(100-first) {
		t.Fatalf("fuel after the first jump = %v", ps.Player.Fuel)
	}
	if ps.Player.JumpTransit.TargetSystemID != relaySysB || len(ps.Player.JumpTransit.Stops) != 1 {
		t.Fatalf("transit %+v", ps.Player.JumpTransit)
	}
	untilPast(t, w, ps)
	if ps.CurrentSystemID != frontierSys {
		t.Error("the ship was in the middle system")
	}
	untilStop(t, w, ps, relaySysC)
	if wantCredits(t, w, "worker", 813); ps.Player.Fuel != float64(100-first-second) {
		t.Errorf("fuel at the end = %v, want %d", ps.Player.Fuel, 100-first-second)
	}
}

func TestRelayRoadEndsWhereTheWayChanges(t *testing.T) {
	for name, change := range map[string]func(*World, *PlayerSession){
		"closed":  func(w *World, _ *PlayerSession) { w.sharedStructures[2].AccessMode = catalog.AccessPrivate },
		"removed": func(w *World, _ *PlayerSession) { w.sharedStructures = w.sharedStructures[:2] },
		"dearer":  func(w *World, _ *PlayerSession) { w.sharedStructures[2].TollCredits = 8 },
		"broke":   func(_ *World, ps *PlayerSession) { ps.Player.Credits = 46 },
		"dry":     func(_ *World, ps *PlayerSession) { ps.Player.Fuel = 0 },
	} {
		t.Run(name, func(t *testing.T) {
			w, ps := roadWorld(t)
			do(t, w, "worker", road+"}")
			run(w, 2, 0.05)
			change(w, ps)
			credits, fuel := ps.Player.Credits, ps.Player.Fuel
			untilStop(t, w, ps, relaySysB)
			if ps.Player.Credits != credits || ps.Player.Fuel != fuel {
				t.Error("charged for a jump that was not made")
			}
		})
	}
}

func TestRelayRoadCanBeCutShort(t *testing.T) {
	w, ps := roadWorld(t)
	do(t, w, "worker", road+"}")
	run(w, 2, 0.05)
	do(t, w, "worker", `{"type":"CANCEL_JUMP"}`)
	untilStop(t, w, ps, relaySysB)
	wantCredits(t, w, "worker", 860)
}

func TestAGuestDoesNotCutARoadShort(t *testing.T) {
	w, ps := roadWorld(t)
	if err := w.UseTestTool("worker", ToolCaravan); err != nil {
		t.Fatal(err)
	}
	_, _ = w.RegisterNewPlayer("friend", "Friend")
	friend := w.players["friend"]
	w.SetPlayerOnline("friend", true)
	for _, x := range []*PlayerSession{ps, friend} {
		x.CurrentSystemID, x.Player.DockedStationID = frontierSys, nil
		x.Charted[frontierSys], x.Charted[relaySysB], x.Charted[relaySysC] = true, true, true
	}
	friend.Player.X, friend.Player.Y = ps.Player.X+300, ps.Player.Y
	dockAboard(t, w, ps, friend)
	do(t, w, "worker", road+"}")
	for i := 0; i < 4000 && friend.Player.JumpTransit == nil; i++ {
		w.Step(0.05)
	}
	credits := friend.Player.Credits
	do(t, w, "friend", `{"type":"CANCEL_JUMP"}`)
	if heard(friend, "You will come out") {
		t.Error("a guest is told that they come out early")
	}
	untilStop(t, w, ps, relaySysC)
	w.Step(0.05)
	if friend.CurrentSystemID != relaySysC || !isAboard(&friend.Player) || friend.Player.Credits != credits {
		t.Errorf("the guest is in %s, aboard %v, with %d credits", friend.CurrentSystemID, isAboard(&friend.Player), friend.Player.Credits)
	}
}

func TestRelayRoadRefusals(t *testing.T) {
	w, ps := roadWorld(t)
	try := func(why string) {
		t.Helper()
		refuse(t, w, "worker", road+"}")
		if ps.Player.JumpSpool != nil {
			t.Errorf("%s: the drive is charging", why)
		}
	}
	ps.Player.Credits = 186
	try("tolls")
	ps.Player.Credits, ps.Player.Fuel = 1000, 1
	try("fuel")
	ps.Player.Fuel = 100
	ps.Charted[relaySysB] = false
	try("uncharted")
	ps.Charted[relaySysB] = true
	w.sharedStructures[1].AccessMode = catalog.AccessPrivate
	try("private")
	long := `{"type":"JUMP_SYSTEM","targetSystemId":"` + relaySysC + `","via":["` + relaySysB + `"`
	for range catalog.Rules.Travel.MaxRelayStops {
		long += `,"` + relaySysB + `"`
	}
	refuse(t, w, "worker", long+"]}")
	refuse(t, w, "worker", `{"type":"JUMP_SYSTEM","targetSystemId":"nowhere","via":["`+relaySysB+`"]}`)
}

func TestRelayRoadSurvivesARestart(t *testing.T) {
	w, ps := roadWorld(t)
	do(t, w, "worker", road+"}")
	run(w, 2, 0.05)
	js, transit, _ := w.marshalPlayerState(ps)
	open := storetest.New(t)
	st := open()
	if _, err := NewWorld(42077, 20, st); err != nil { // marks the store as this map's
		t.Fatal(err)
	}
	if err := st.CreatePlayer(t.Context(), store.PlayerRecord{ID: "worker", Callsign: "worker", CurrentSystemID: frontierSys, StateJSON: js, InTransitJSON: transit}); err != nil {
		t.Fatal(err)
	}
	again, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	jt := again.players["worker"].Player.JumpTransit
	if jt == nil || jt.TargetSystemID != relaySysB || len(jt.Stops) != 1 || jt.Stops[0] != (catalog.RelayStop{SystemID: relaySysC, TollCredits: 47}) {
		t.Fatalf("after a restart: %+v", jt)
	}
}

func TestRelayRoadFuelChoices(t *testing.T) {
	w, ps := roadWorld(t)
	stats := w.computeStats(ps)
	need := relayFuel(w.stars[frontierSys], w.stars[relaySysB], stats) + relayFuel(w.stars[relaySysB], w.stars[relaySysC], stats)
	units := (need - 1 + 17) / 18 // a tank with 1 unit in it
	bought := int64(need-1) * 6

	reset := func(deuterium int, credits int64) {
		ps.CurrentSystemID, ps.Player.Fuel, ps.Player.Credits = frontierSys, 1, credits
		ps.Player.Cargo = map[catalog.ResourceID]int{catalog.ResourceDeuterium: deuterium}
	}
	reset(units-1, 1000)
	refuse(t, w, "worker", road+`,"fuelFrom":"deuterium"}`)
	reset(units, 1000)
	refuse(t, w, "worker", road+`,"fuelFrom":"wishes"}`)
	do(t, w, "worker", road+`,"fuelFrom":"deuterium"}`)
	untilStop(t, w, ps, relaySysC)
	wantCredits(t, w, "worker", 813)
	if left := float64(1 + units*18 - need); ps.Player.Cargo[catalog.ResourceDeuterium] != 0 || ps.Player.Fuel != left {
		t.Errorf("left with %v and %v fuel, want none and %v", ps.Player.Cargo, ps.Player.Fuel, left)
	}

	reset(5, 187+bought-1)
	refuse(t, w, "worker", road+`,"fuelFrom":"credits"}`)
	reset(5, 187+bought)
	do(t, w, "worker", road+`,"fuelFrom":"credits"}`)
	untilStop(t, w, ps, relaySysC)
	if wantCredits(t, w, "worker", 0); ps.Player.Fuel != 0 || ps.Player.Cargo[catalog.ResourceDeuterium] != 5 {
		t.Errorf("left with %v and %v fuel", ps.Player.Cargo, ps.Player.Fuel)
	}
}

func TestRelayRoadEndsWhenTheChosenFuelIsGone(t *testing.T) {
	for _, from := range []string{"deuterium", "credits"} {
		t.Run(from, func(t *testing.T) {
			w, ps := roadWorld(t)
			ps.Player.Fuel, ps.Player.Credits = 1, 100000
			ps.Player.Cargo = map[catalog.ResourceID]int{catalog.ResourceDeuterium: 99}
			do(t, w, "worker", road+`,"fuelFrom":"`+from+`"}`)
			run(w, 2, 0.05)
			ps.Player.Fuel, ps.Player.Credits = 0, 48 // enough for the toll alone
			ps.Player.Cargo = map[catalog.ResourceID]int{}
			untilStop(t, w, ps, relaySysB)
			if wantCredits(t, w, "worker", 48); ps.Player.Fuel != 0 {
				t.Errorf("fuel %v", ps.Player.Fuel)
			}
		})
	}
}
