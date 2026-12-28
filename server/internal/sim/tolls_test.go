package sim

import (
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

const relaySysB = "cluster-vela-1"

// tollWorld parks "worker" at a relay system, with "issuer" and "third" owning tolled relays.
func tollWorld(t *testing.T) *World {
	t.Helper()
	w := newContractWorld(t)
	w.RegisterNewPlayer("third", "third")
	w.SetPlayerOnline("worker", true)
	ps := w.players["worker"]
	ps.CurrentSystemID = frontierSys
	ps.Player.DockedStationID = nil
	ps.Player.Fuel = 100
	ps.Charted[frontierSys], ps.Charted[relaySysB] = true, true
	relay(w, "a", frontierSys, "issuer", 100)
	relay(w, "b", relaySysB, "third", 40)
	return w
}

func relay(w *World, id, sys, owner string, toll int64) {
	st := catalog.SharedModularStructure{OwnerID: owner, OwnerCallsign: owner, AccessMode: catalog.AccessPublic, TollCredits: toll}
	st.ID, st.SystemID, st.HasJumpRelay = id, sys, true
	w.sharedStructures = append(w.sharedStructures, st)
}

func wantCredits(t *testing.T, w *World, who string, want int64) {
	t.Helper()
	if got := w.players[who].Player.Credits; got != want {
		t.Fatalf("%s credits = %d, want %d", who, got, want)
	}
}

const jumpB = `{"type":"JUMP_SYSTEM","targetSystemId":"` + relaySysB + `"}`

func TestRelayTollPaidToBothEndsOnDeparture(t *testing.T) {
	w := tollWorld(t)
	third := w.players["third"].Player.Credits
	do(t, w, "worker", jumpB)
	if got := w.players["worker"].Player.JumpSpool.TollCredits; got != 140 {
		t.Fatalf("quoted toll = %d, want 140", got)
	}
	wantCredits(t, w, "worker", 1000)
	run(w, 2, 0.05)
	if w.players["worker"].Player.JumpTransit == nil {
		t.Fatal("ship did not depart")
	}
	wantCredits(t, w, "worker", 860)
	wantCredits(t, w, "issuer", 1100)
	wantCredits(t, w, "third", third+40)
}

func TestCancelledRelayJumpIsFree(t *testing.T) {
	w := tollWorld(t)
	do(t, w, "worker", jumpB)
	do(t, w, "worker", `{"type":"CANCEL_JUMP"}`)
	run(w, 2, 0.05)
	if w.players["worker"].Player.JumpTransit != nil {
		t.Fatal("cancelled jump departed")
	}
	wantCredits(t, w, "worker", 1000)
	wantCredits(t, w, "issuer", 1000)
}

func TestRelayTollUsesOwnThenCheapestRelay(t *testing.T) {
	w := tollWorld(t)
	due := func(from, to string) int64 { return totalToll(w.relayTollsLocked("worker", from, to)) }
	relay(w, "a2", frontierSys, "third", 25)
	if got := due(frontierSys, relaySysB); got != 65 {
		t.Fatalf("cheapest relay: toll = %d, want 65", got)
	}
	relay(w, "mine", frontierSys, "worker", 999)
	if got := due(frontierSys, relaySysB); got != 40 {
		t.Fatalf("own relay at one end: toll = %d, want 40", got)
	}
	relay(w, "cradle", catalog.CoreHomeSystemID, "issuer", 500)
	if got := due(catalog.CoreHomeSystemID, relaySysB); got != 40 {
		t.Fatalf("Cradle Prime anchor must be free: toll = %d, want 40", got)
	}
}

func TestRelayTollNeverExceedsQuote(t *testing.T) {
	w := tollWorld(t)
	refuse(t, w, "worker", `{"type":"JUMP_SYSTEM","targetSystemId":"`+relaySysB+`","maxTollCredits":139}`)
	do(t, w, "worker", `{"type":"JUMP_SYSTEM","targetSystemId":"`+relaySysB+`","maxTollCredits":140}`)

	abort := func(why string) {
		t.Helper()
		fuel := w.players["worker"].Player.Fuel
		run(w, 2, 0.05)
		p := w.players["worker"].Player
		if p.JumpTransit != nil || p.JumpSpool != nil || p.Fuel != fuel {
			t.Fatalf("%s: jump should abort without using fuel", why)
		}
		wantCredits(t, w, "issuer", 1000)
	}
	w.sharedStructures[0].TollCredits = 50000
	abort("toll raised")
	wantCredits(t, w, "worker", 1000)

	w.sharedStructures[0].TollCredits = 100
	do(t, w, "worker", jumpB)
	w.sharedStructures[1].AccessMode = catalog.AccessPrivate
	abort("relay closed")

	w.sharedStructures[1].AccessMode = catalog.AccessPublic
	do(t, w, "worker", jumpB)
	w.players["worker"].Player.Credits = 139
	abort("credits spent")
	wantCredits(t, w, "worker", 139)
	refuse(t, w, "worker", jumpB)
}
