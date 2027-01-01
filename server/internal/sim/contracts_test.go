package sim

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

const frontierSys = "cluster-vela-0"

func newContractWorld(t testing.TB) *World {
	t.Helper()
	st := storetest.Open(t)
	w, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	t.Cleanup(w.WaitForSaves) // before the store closes
	for _, id := range []string{"issuer", "worker"} {
		js, _ := w.RegisterNewPlayer(id, id)
		w.AcceptRules(id, catalog.Rules.ConductVersion)
		_ = st.CreatePlayer(t.Context(), store.PlayerRecord{ID: id, Callsign: id, CurrentSystemID: "core-0", StateJSON: js, UpdatedAtMs: 1})
		w.players[id].Player.Credits = 1000
	}
	return w
}

func do(t *testing.T, w *World, who, cmd string) {
	t.Helper()
	if err := w.Dispatch(who, json.RawMessage(cmd)); err != nil {
		t.Fatalf("%s %s: %v", who, cmd, err)
	}
}

func refuse(t *testing.T, w *World, who, cmd string) {
	t.Helper()
	before := w.players[who].Player.Credits
	if err := w.Dispatch(who, json.RawMessage(cmd)); err == nil {
		t.Fatalf("%s %s: expected refusal", who, cmd)
	}
	if after := w.players[who].Player.Credits; after != before {
		t.Fatalf("%s %s: refused but credits moved %d -> %d", who, cmd, before, after)
	}
}

func credits(t *testing.T, w *World, issuer, worker int64) {
	t.Helper()
	i, k := w.players["issuer"].Player.Credits, w.players["worker"].Player.Credits
	if i != issuer || k != worker {
		t.Fatalf("credits issuer=%d worker=%d, want %d and %d", i, k, issuer, worker)
	}
}

// post creates a contract as issuer, has worker accept it, and returns a command builder for it.
func post(t *testing.T, w *World, terms string) func(string) string {
	t.Helper()
	do(t, w, "issuer", `{"type":"CREATE_CONTRACT","rewardCredits":400,`+terms+`}`)
	id := w.contracts[len(w.contracts)-1].ID
	cmd := func(typ string) string { return fmt.Sprintf(`{"type":%q,"contractId":%q}`, typ, id) }
	do(t, w, "worker", cmd("ACCEPT_CONTRACT"))
	return cmd
}

func TestHaulContractRequiresDelivery(t *testing.T) {
	w := newContractWorld(t)
	cmd := post(t, w, `"kind":"haul","targetSystemId":"core-0","resourceId":"ferrite","quantity":10,"collateralCredits":100`)
	credits(t, w, 600, 900)
	if got := w.players["issuer"].Events[0].Message; !strings.HasPrefix(got, "Job posted. 400 cr") {
		t.Fatalf("the issuer was told %q, want that the job was posted", got)
	}
	worker := &w.players["worker"].Player
	dock := "station-cradle-exchange"

	refuse(t, w, "worker", cmd("COMPLETE_CONTRACT")) // nothing done
	worker.Cargo[catalog.ResourceFerrite] = 12
	refuse(t, w, "worker", cmd("COMPLETE_CONTRACT")) // not docked
	worker.DockedStationID = &dock
	w.players["worker"].CurrentSystemID = "core-1"
	refuse(t, w, "worker", cmd("COMPLETE_CONTRACT")) // wrong system
	w.players["worker"].CurrentSystemID = "core-0"
	worker.Cargo[catalog.ResourceFerrite] = 9
	refuse(t, w, "worker", cmd("COMPLETE_CONTRACT")) // short
	worker.Cargo[catalog.ResourceFerrite] = 12

	do(t, w, "worker", cmd("COMPLETE_CONTRACT"))
	credits(t, w, 600, 1400)
	if got := worker.Cargo[catalog.ResourceFerrite]; got != 2 {
		t.Fatalf("worker cargo = %d, want 2", got)
	}
	if got := w.players["issuer"].Warehouses["core-0"][catalog.ResourceFerrite]; got != 10 {
		t.Fatalf("issuer has %d in the warehouse there, want 10", got)
	}
	refuse(t, w, "worker", cmd("COMPLETE_CONTRACT")) // no double payout
	refuse(t, w, "issuer", cmd("CANCEL_CONTRACT"))
}

func TestSupplyContractOutlivesTheStation(t *testing.T) {
	w, _, worker, _ := newHaulWorld(t)
	w.sharedStructures[0].OwnerID = "issuer"
	cmd := post(t, w, `"kind":"haul","targetSystemId":"`+frontierSys+`","resourceId":"ferrite","quantity":10,"collateralCredits":900`)
	worker.Player.Cargo[ferrite] = 10
	dockAt(w, "worker", frontierSys, "")
	worker.Player.DockedStationID = nil
	refuse(t, w, "worker", cmd("COMPLETE_CONTRACT")) // there is a station to dock at
	do(t, w, "issuer", `{"type":"SET_RELAY_ACCESS","structureId":"st-far","accessMode":"PRIVATE"}`)
	do(t, w, "worker", cmd("COMPLETE_CONTRACT"))
	credits(t, w, 600, 1400)
	if n := w.players["issuer"].Warehouses[frontierSys][ferrite]; n != 10 {
		t.Errorf("%d arrived", n)
	}
}

func TestChartAndEscortContracts(t *testing.T) {
	w := newContractWorld(t)
	chart := post(t, w, `"kind":"chart","targetSystemId":"`+frontierSys+`"`)
	refuse(t, w, "worker", chart("COMPLETE_CONTRACT"))
	w.players["worker"].Charted[frontierSys] = true
	do(t, w, "worker", chart("COMPLETE_CONTRACT"))
	if !w.players["issuer"].Charted[frontierSys] {
		t.Fatal("issuer did not receive the chart")
	}
	credits(t, w, 600, 1400)

	escort := post(t, w, `"kind":"escort","targetSystemId":"core-1"`)
	w.players["worker"].CurrentSystemID = "core-1"
	refuse(t, w, "worker", escort("COMPLETE_CONTRACT")) // issuer still home
	w.players["issuer"].CurrentSystemID = "core-1"
	do(t, w, "worker", escort("COMPLETE_CONTRACT"))
	credits(t, w, 200, 1800)
}

func TestBountyPaysOnFinalKillAndSurvivesRestart(t *testing.T) {
	w := newContractWorld(t)
	if n := len(w.ensureSystem(frontierSys).State.Drones); n < 2 {
		t.Fatalf("need 2 drones in %s, have %d", frontierSys, n)
	}
	cmd := post(t, w, `"kind":"bounty","targetSystemId":"`+frontierSys+`","quantity":2`)
	refuse(t, w, "worker", cmd("COMPLETE_CONTRACT"))

	// Destroy a drone with a real projectile owned by the given player.
	kill := func(w *World, owner string) {
		inst := w.ensureSystem(frontierSys)
		d := inst.State.Drones[0]
		n := len(inst.State.Drones)
		inst.State.Projectiles = append(inst.State.Projectiles, catalog.ProjectileEntity{
			FromPlayer: true, OwnerID: owner, X: d.X, Y: d.Y, Life: 1, Damage: 1e6, ShieldMult: 1, HullMult: 1,
		})
		w.Step(0.05)
		if len(inst.State.Drones) != n-1 {
			t.Fatal("drone survived")
		}
	}
	kill(w, "worker")
	credits(t, w, 600, 1000)

	w.FlushAll()
	w2, err := NewWorld(42077, 20, w.store.Store)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	refuse(t, w2, "worker", cmd("COMPLETE_CONTRACT"))
	// Kills by others, or in other systems, must not count.
	w2.creditDroneKillLocked("issuer", frontierSys)
	w2.creditDroneKillLocked("worker", "core-0")
	credits(t, w2, 600, 1000)
	kill(w2, "worker")
	credits(t, w2, 600, 1400)
	w2.creditDroneKillLocked("worker", frontierSys)
	credits(t, w2, 600, 1400)
}

func TestContractCancelAndAbandon(t *testing.T) {
	w := newContractWorld(t)
	cmd := post(t, w, `"kind":"haul","targetSystemId":"core-0","resourceId":"ferrite","quantity":1,"collateralCredits":100`)
	do(t, w, "worker", cmd("CANCEL_CONTRACT")) // abandon: collateral forfeited, reopened
	credits(t, w, 700, 900)
	if w.contracts[0].Status != "open" || w.contracts[0].AssigneeID != nil {
		t.Fatalf("abandoned contract = %+v, want open", w.contracts[0])
	}
	refuse(t, w, "worker", cmd("CANCEL_CONTRACT"))
	do(t, w, "worker", cmd("ACCEPT_CONTRACT"))
	do(t, w, "issuer", cmd("CANCEL_CONTRACT")) // withdraw: everyone made whole
	credits(t, w, 1100, 900)
	refuse(t, w, "worker", cmd("COMPLETE_CONTRACT"))
	refuse(t, w, "issuer", cmd("CANCEL_CONTRACT"))
}

func TestContractCreationRejectsImpossibleTerms(t *testing.T) {
	w := newContractWorld(t)
	for _, terms := range []string{
		`"kind":"haul","targetSystemId":"core-0","rewardCredits":400`,
		`"kind":"haul","targetSystemId":"core-1","resourceId":"ferrite","quantity":5,"rewardCredits":400`,
		`"kind":"haul","targetSystemId":"nowhere","resourceId":"ferrite","quantity":5,"rewardCredits":400`,
		`"kind":"bounty","targetSystemId":"` + frontierSys + `","quantity":999,"rewardCredits":400`,
		`"kind":"chart","targetSystemId":"core-1","rewardCredits":400`,
		`"kind":"escort","targetSystemId":"core-0","rewardCredits":400`,
		`"kind":"party","targetSystemId":"core-1","rewardCredits":400`,
		`"kind":"escort","targetSystemId":"core-1","rewardCredits":1e300`,
		`"kind":"escort","targetSystemId":"core-1","rewardCredits":400,"collateralCredits":1e300`,
	} {
		refuse(t, w, "issuer", `{"type":"CREATE_CONTRACT",`+terms+`}`)
	}
	if len(w.contracts) != 0 {
		t.Fatalf("%d impossible contracts were posted", len(w.contracts))
	}
}

// PostgreSQL text cannot hold NUL, so accepting one would silently lose the escrowed contract.
func TestCommandsRejectNULCharacters(t *testing.T) {
	w := newContractWorld(t)
	refuse(t, w, "issuer", `{"type":"CREATE_CONTRACT","kind":"haul","targetSystemId":"core-0","resourceId":"ferrite","quantity":1,"rewardCredits":100,"title":"a\u0000b"}`)
}
