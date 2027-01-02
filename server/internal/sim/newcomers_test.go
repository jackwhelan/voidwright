package sim

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

// newcomerWorld has a pilot made a moment ago, without a password, beside issuer at Cradle Prime.
func newcomerWorld(t *testing.T) (*World, *PlayerSession) {
	t.Helper()
	w := marketWorld(t)
	at := time.Now()
	w.now = func() time.Time { return at }
	id := fmt.Sprintf("p-%d-1", at.UnixMilli())
	js, _ := w.RegisterNewPlayer(id, "fresh")
	_ = w.store.CreatePlayer(t.Context(), store.PlayerRecord{ID: id, Callsign: "fresh", CurrentSystemID: "core-0", StateJSON: js, UpdatedAtMs: 1})
	w.AcceptRules(id, catalog.Rules.ConductVersion)
	w.SetSignIn(id, true, 0)
	dockAt(w, id, catalog.CoreHomeSystemID, cradleDock)
	ps := w.players[id]
	ps.Player.Credits = 100_000
	setCargo(w, id, 20)
	return w, ps
}

// Every way to pass something to another pilot, each as a fresh guest would try it.
func TestNewGuestsCannotGiveAnythingAway(t *testing.T) {
	type attempt struct {
		name    string
		prepare func(w *World, me *PlayerSession)
		command func(w *World) string
	}
	say := func(cmd string) func(*World) string { return func(*World) string { return cmd } }
	accept := func(w *World) string {
		return `{"type":"ACCEPT_CONTRACT","contractId":"` + w.contracts[len(w.contracts)-1].ID + `"}`
	}
	post := func(cmd string) func(*World, *PlayerSession) {
		return func(w *World, _ *PlayerSession) { do(t, w, "issuer", cmd) }
	}
	tolls := func(w *World, me *PlayerSession) {
		relay(w, "a", frontierSys, "issuer", 201)
		relay(w, "b", relaySysB, "issuer", 40)
		me.CurrentSystemID, me.Player.DockedStationID, me.Player.Fuel = frontierSys, nil, 100
		me.Charted[frontierSys], me.Charted[relaySysB] = true, true
	}
	site := func(w *World, _ *PlayerSession) {
		w.players["issuer"].Player.Sites = []catalog.Site{{ID: 1, Chassis: "caravan", SystemID: catalog.CoreHomeSystemID, Open: true}}
	}
	for _, a := range []attempt{
		{"credits", nil, say(`{"type":"P2P_TRANSFER","targetCallsign":"issuer","credits":1}`)},
		{"goods", nil, say(`{"type":"P2P_TRANSFER","targetCallsign":"issuer","resourceId":"ferrite","quantity":1}`)},
		{"a job", nil, say(`{"type":"CREATE_CONTRACT","kind":"escort","targetSystemId":"` + frontierSys + `","rewardCredits":1}`)},
		{"a haul", func(_ *World, me *PlayerSession) { me.addToWarehouse("core-0", ferrite, 5) },
			say(`{"type":"CREATE_CONTRACT","kind":"move","fromSystemId":"core-0","targetSystemId":"core-1","resourceId":"ferrite","quantity":5,"rewardCredits":1}`)},
		{"a deposit", post(`{"type":"CREATE_CONTRACT","kind":"escort","targetSystemId":"` + frontierSys + `","rewardCredits":1,"collateralCredits":500}`), accept},
		{"cheap supplies", post(`{"type":"CREATE_CONTRACT","kind":"haul","targetSystemId":"core-0","resourceId":"ferrite","quantity":20,"rewardCredits":1}`), accept},
		{"a dear offer to buy", nil, say(order("buy", 1000, 5, ""))},
		{"a cheap offer to sell", nil, say(order("sell", 1, 5, ""))},
		{"buying dear from a pilot", func(w *World, _ *PlayerSession) {
			setCargo(w, "issuer", 5)
			w.orders = append(w.orders, waiting("sell", 1000))
		},
			say(order("buy", 1000, 5, `,"immediate":true`))},
		{"selling cheap to a pilot", func(w *World, _ *PlayerSession) { w.orders = append(w.orders, waiting("buy", 1)); dryColonies(w) },
			say(order("sell", 1, 5, `,"immediate":true`))},
		{"a toll", tolls, say(`{"type":"JUMP_SYSTEM","targetSystemId":"` + relaySysB + `"}`)},
		{"a toll on a long road", tolls, say(`{"type":"JUMP_SYSTEM","targetSystemId":"` + relaySysB + `","fuelFrom":"deuterium"}`)},
		{"parts for a ship", site, say(`{"type":"GIVE_PARTS","ownerId":"issuer","siteId":1}`)},
		{"goods for a grand project", func(w *World, _ *PlayerSession) {
			hex, ps := 3, w.players["issuer"]
			ps.Outposts = []catalog.OutpostState{{ID: "o", PlanetID: "core-0-p0", SystemID: "core-0", Tier: catalog.OutpostTierColony, Hex: &hex, Project: &catalog.Project{Kind: "deep_core", Hex: 9}}}
			w.settlers["core-0-p0"] = []*PlayerSession{ps}
		}, say(`{"type":"GIVE_TO_PROJECT","planetId":"core-0-p0","hex":3}`)},
	} {
		t.Run(a.name, func(t *testing.T) {
			w, me := newcomerWorld(t)
			if a.prepare != nil {
				a.prepare(w, me)
			}
			cmd := a.command(w)
			if err := w.Dispatch(me.ID, json.RawMessage(cmd)); err == nil || err.Code != "NEW_GUEST" {
				t.Fatalf("%s: %v", cmd, err)
			}
			if me.Player.Credits != 100_000 || me.Player.Cargo[ferrite] != 20 {
				t.Fatalf("they still lost something: %d cr and %v", me.Player.Credits, me.Player.Cargo)
			}
			w.SetSignIn(me.ID, false, 1)
			if err := w.Dispatch(me.ID, json.RawMessage(cmd)); err != nil && err.Code == "NEW_GUEST" {
				t.Fatalf("still refused with a password: %v", err)
			}
			w.SetSignIn(me.ID, true, 1)
			later := w.now().Add(newcomerFor)
			w.now = func() time.Time { return later }
			if err := w.Dispatch(me.ID, json.RawMessage(cmd)); err != nil && err.Code == "NEW_GUEST" {
				t.Fatalf("still refused after a day: %v", err)
			}
		})
	}
}

func waiting(side string, price int64) catalog.MarketOrder {
	return catalog.MarketOrder{ID: "ord-x", SystemID: "core-0", OwnerID: "issuer", OwnerCallsign: "issuer", Side: side,
		ResourceID: ferrite, Price: price, Quantity: 5, Remaining: 5, CreatedAtMs: time.Now().UnixMilli()}
}

// dryColonies leaves only offers of pilots.
func dryColonies(w *World) {
	for _, ps := range w.players {
		ps.ExchangeAllowance = 0
	}
}

func TestNewGuestsCanReceiveAndTrade(t *testing.T) {
	w, me := newcomerWorld(t)
	if got := w.ownSnapshotLocked(me).Multiplayer.GiftsFromMs; got != w.now().Add(newcomerFor).UnixMilli() {
		t.Errorf("they are told %d", got)
	}
	do(t, w, "issuer", `{"type":"P2P_TRANSFER","targetCallsign":"fresh","credits":500}`)
	setCargo(w, "issuer", 5)
	do(t, w, "issuer", order("sell", 8, 5, ""))
	do(t, w, me.ID, order("buy", 8, 5, ""))
	do(t, w, me.ID, order("sell", 9, 5, ""))
	if me.Warehouses["core-0"][ferrite] != 5 || me.Player.Cargo[ferrite] != 15 {
		t.Errorf("after trading: %v and %v", me.Warehouses, me.Player.Cargo)
	}
}

func TestNewPilotsWithAPasswordSendALittle(t *testing.T) {
	w, me := newcomerWorld(t)
	w.SetSignIn(me.ID, false, 1)
	send := func(n int) string {
		return fmt.Sprintf(`{"type":"P2P_TRANSFER","targetCallsign":"issuer","credits":%d}`, n)
	}
	refuse(t, w, me.ID, send(newcomerGifts+1))
	do(t, w, me.ID, send(newcomerGifts-5))
	refuse(t, w, me.ID, send(6))
	refuse(t, w, me.ID, `{"type":"P2P_TRANSFER","targetCallsign":"issuer","resourceId":"ferrite","quantity":20}`)
	do(t, w, me.ID, send(5))
	w.WaitForSaves()
	rec, err := w.store.GetPlayerByID(t.Context(), me.ID)
	if err != nil || !strings.Contains(rec.StateJSON, `"gaveNew":10000`) {
		t.Errorf("a restart would forget what they sent: %v", err)
	}
	later := w.now().Add(newcomerFor)
	w.now = func() time.Time { return later }
	do(t, w, me.ID, send(20_000))

	// Whoever gives most of what they earn away is in the report.
	r, err := w.EconomyReport(t.Context(), 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	r.Print(&out)
	if len(r.Givers) != 1 || r.Givers[0].Callsign != "fresh" || r.Givers[0].Gave != 30_000 || !strings.Contains(out.String(), "Gave other pilots more than half") {
		t.Errorf("givers: %+v", r.Givers)
	}
}

func TestFullServer(t *testing.T) {
	w := newContractWorld(t)
	w.RegisterNewPlayer("third", "third")
	away := func(sec float64) { w.players["third"].OfflineSec = sec }
	if !w.Enter("issuer", 2) || !w.Enter("worker", 2) || !w.Full(2) || w.Full(0) || w.Full(3) {
		t.Fatal("two pilots fill two places")
	}
	if away(KeepsPlace.Seconds()); w.Enter("third", 2) {
		t.Error("a third came in")
	}
	if !w.Enter("issuer", 2) {
		t.Error("a second device of someone online was turned away")
	}
	if away(KeepsPlace.Seconds() - 1); !w.Enter("third", 2) {
		t.Error("someone who was just here was turned away")
	}
}

func TestInnerLandIsKeptForNewPilots(t *testing.T) {
	w := newContractWorld(t)
	const id = "core-0-p0"
	s := w.surfaceLocked(w.planetLocked(id))
	settler := w.players["issuer"]
	home := func(ps *PlayerSession, planetID string, hex int) {
		ps.Outposts = append(ps.Outposts, catalog.OutpostState{ID: fmt.Sprintf("o%d", hex), PlanetID: planetID, SystemID: "core-0", Tier: catalog.OutpostTierColony, Hex: &hex})
		w.settlers[planetID] = []*PlayerSession{ps}
	}
	home(settler, id, 0)
	late := w.players["worker"]
	hex := 1
	late.Outposts = []catalog.OutpostState{{ID: "far", PlanetID: "x-p0", SystemID: frontierSys, Tier: catalog.OutpostTierColony, Hex: &hex}}
	for h := 7; !w.keptForNewLocked(late, id); h += 7 {
		if h >= len(s.Terrain) {
			t.Fatal("the land never runs out")
		}
		home(settler, id, h)
	}
	if !w.planetInfoLocked(late, w.ensureSystem("core-0"))[id].Kept {
		t.Error("the planet screen doesn't say so")
	}
	late.Outposts = nil
	if w.keptForNewLocked(late, id) || w.planetInfoLocked(late, w.ensureSystem("core-0"))[id].Kept {
		t.Error("it is kept from someone without a colony")
	}
}
