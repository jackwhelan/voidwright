package sim

import (
	"encoding/json"
	"fmt"
	"maps"
	"math/rand"
	"slices"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

const moveFerrite = `{"type":"CREATE_CONTRACT","kind":"move","fromSystemId":"core-0","targetSystemId":"far","resourceId":"ferrite","quantity":100,"rewardCredits":500}`

// newHaulWorld has a public station in another system, where the issuer wants 100 of their 150 ferrite.
func newHaulWorld(t *testing.T) (w *World, issuer, worker *PlayerSession, job func(string) string) {
	t.Helper()
	w = newContractWorld(t)
	w.sharedStructures = append(w.sharedStructures, catalog.SharedModularStructure{
		ModularStructure: catalog.ModularStructure{ID: "st-far", SystemID: frontierSys, HasMarket: true}, OwnerID: "npc:settlers", AccessMode: catalog.AccessPublic,
	})
	issuer, worker = w.players["issuer"], w.players["worker"]
	issuer.addToWarehouse("core-0", ferrite, 150)
	dockAt(w, "worker", "core-0", cradleDock)
	worker.Player.Cargo = map[catalog.ResourceID]int{}
	return w, issuer, worker, func(cmd string) string {
		return fmt.Sprintf(`{"type":%q,"contractId":%q,"jobId":%q}`, cmd, w.contracts[0].ID, w.contracts[0].ID)
	}
}

func postMove(extra string) string {
	var c map[string]any
	_ = json.Unmarshal([]byte(moveFerrite), &c)
	c["targetSystemId"] = frontierSys
	if extra != "" {
		_ = json.Unmarshal([]byte(extra), &c)
	}
	js, _ := json.Marshal(c)
	return string(js)
}

func TestMoveContract(t *testing.T) {
	w, issuer, worker, job := newHaulWorld(t)
	for _, bad := range []string{`{"quantity":151}`, `{"quantity":0}`, `{"targetSystemId":"core-0"}`, `{"targetSystemId":"core-1"}`,
		`{"fromSystemId":"core-1"}`, `{"resourceId":"relic"}`, `{"resourceId":"nothing"}`, `{"rewardCredits":1000}`, `{"rewardCredits":-5}`} {
		refuse(t, w, "issuer", postMove(bad))
	}
	do(t, w, "issuer", postMove(`{"title":"rude words"}`))
	if w.contracts[0].Title != fmt.Sprintf("100 %s to %s", catalog.Resources[ferrite].Name, w.stars[frontierSys].Name) {
		t.Errorf("title %q", w.contracts[0].Title)
	}
	credits(t, w, 495, 1000) // with the listing fee
	if n := issuer.Warehouses["core-0"][ferrite]; n != 50 {
		t.Fatalf("%d left in the warehouse, want 50", n)
	}
	refuse(t, w, "issuer", job("ACCEPT_CONTRACT"))
	refuse(t, w, "worker", job("LOAD_HAUL"))
	do(t, w, "worker", job("ACCEPT_CONTRACT"))
	refuse(t, w, "worker", job("DELIVER_HAUL"))
	worker.Player.DockedStationID = nil
	refuse(t, w, "worker", job("LOAD_HAUL"))
	dockAt(w, "worker", "core-0", cradleDock)
	do(t, w, "worker", job("LOAD_HAUL")) // a Vesper carries 60
	if n := worker.Player.Cargo[ferrite]; n != 60 || w.contracts[0].Loaded != 60 {
		t.Fatalf("%d in the hold, %d loaded", n, w.contracts[0].Loaded)
	}
	refuse(t, w, "issuer", job("CANCEL_CONTRACT"))
	worker.Player.Cargo[ferrite] = 10 // the rest sold or hidden
	refuse(t, w, "worker", job("LOAD_HAUL"))
	worker.Player.Cargo[ferrite] = 60
	dockAt(w, "worker", frontierSys, "st-far")
	do(t, w, "worker", job("DELIVER_HAUL"))
	credits(t, w, 495, 1000)
	refuse(t, w, "worker", job("DELIVER_HAUL"))
	dockAt(w, "worker", "core-0", cradleDock)
	do(t, w, "worker", job("LOAD_HAUL"))
	dockAt(w, "worker", frontierSys, "st-far")
	do(t, w, "worker", job("COMPLETE_CONTRACT"))
	credits(t, w, 495, 1500)
	if n := issuer.Warehouses[frontierSys][ferrite]; n != 100 || len(w.contracts) != 0 {
		t.Errorf("%d arrived, %d contracts left", n, len(w.contracts))
	}
	if worker.Haul.Record != (catalog.HaulRecord{Done: 1}) {
		t.Errorf("record %+v", worker.Haul.Record)
	}
}

func TestMoveContractsThatFail(t *testing.T) {
	start := time.UnixMilli(20_000 * dayMs)
	for name, c := range map[string]struct {
		run                   func(w *World, job func(string) string)
		issuer, worker        int64
		here, there           int // the issuer's ferrite
		record                catalog.HaulRecord
		stillOpen, stillTaken bool
	}{
		"withdrawn":               {func(w *World, job func(string) string) { do(t, w, "issuer", job("CANCEL_CONTRACT")) }, 995, 1000, 150, 0, catalog.HaulRecord{}, false, false},
		"given up before loading": {func(w *World, job func(string) string) { do(t, w, "worker", job("CANCEL_CONTRACT")) }, 495, 1000, 50, 0, catalog.HaulRecord{}, true, false},
		"put back": {func(w *World, job func(string) string) {
			do(t, w, "worker", job("LOAD_HAUL"))
			do(t, w, "worker", job("DROP_HAUL"))
		}, 495, 1000, 50, 0, catalog.HaulRecord{}, true, false},
		"stolen": {func(w *World, job func(string) string) {
			do(t, w, "worker", job("LOAD_HAUL"))
			dockAt(w, "worker", frontierSys, "st-far")
			do(t, w, "worker", job("DROP_HAUL"))
		}, 995, 1000, 90, 0, catalog.HaulRecord{Missed: 1}, false, false},
		"half done and late": {func(w *World, job func(string) string) {
			do(t, w, "worker", job("LOAD_HAUL"))
			dockAt(w, "worker", frontierSys, "st-far")
			do(t, w, "worker", job("DELIVER_HAUL"))
			w.now = func() time.Time { return start.Add(25 * time.Hour) }
			w.expireHaulsLocked(t.Context())
		}, 695, 1300, 90, 60, catalog.HaulRecord{Missed: 1}, false, false},
		"delivered when time was up": {func(w *World, job func(string) string) {
			do(t, w, "worker", job("LOAD_HAUL"))
			dockAt(w, "worker", frontierSys, "st-far")
			worker := w.players["worker"]
			worker.Player.Cargo[ferrite] = 20
			do(t, w, "worker", job("DELIVER_HAUL"))
			worker.Player.Cargo[ferrite] = 40
			w.now = func() time.Time { return start.Add(24 * time.Hour) }
			late := job("DELIVER_HAUL")
			for range 2 { // before any sweep
				if err := w.Dispatch("worker", []byte(late)); err == nil {
					t.Error("delivered too late")
				}
			}
			w.expireHaulsLocked(t.Context())
		}, 895, 1100, 90, 20, catalog.HaulRecord{Missed: 1}, false, false},
		"withdrawn when time was up": {func(w *World, job func(string) string) {
			w.now = func() time.Time { return start.Add(24 * time.Hour) }
			if err := w.Dispatch("issuer", []byte(job("CANCEL_CONTRACT"))); err == nil {
				t.Error("withdrew a job that had ended")
			}
		}, 995, 1000, 150, 0, catalog.HaulRecord{Missed: 1}, false, false},
		"taken after a week": {func(w *World, job func(string) string) {
			do(t, w, "worker", job("DROP_HAUL"))
			w.now = func() time.Time { return start.Add(7 * 24 * time.Hour) }
			refuse(t, w, "worker", job("ACCEPT_CONTRACT"))
		}, 995, 1000, 150, 0, catalog.HaulRecord{}, false, false},
		"not late yet": {func(w *World, job func(string) string) {
			w.now = func() time.Time { return start.Add(23 * time.Hour) }
			w.expireHaulsLocked(t.Context())
		}, 495, 1000, 50, 0, catalog.HaulRecord{}, false, true},
		"nobody came": {func(w *World, job func(string) string) {
			do(t, w, "worker", job("DROP_HAUL"))
			w.now = func() time.Time { return start.Add(7 * 24 * time.Hour) }
			w.expireHaulsLocked(t.Context())
		}, 995, 1000, 150, 0, catalog.HaulRecord{}, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			w, issuer, worker, job := newHaulWorld(t)
			w.now = func() time.Time { return start }
			do(t, w, "issuer", postMove(""))
			do(t, w, "worker", job("ACCEPT_CONTRACT"))
			c.run(w, job)
			credits(t, w, c.issuer, c.worker)
			if a, b := issuer.Warehouses["core-0"][ferrite], issuer.Warehouses[frontierSys][ferrite]; a != c.here || b != c.there {
				t.Errorf("the issuer has %d and %d, want %d and %d", a, b, c.here, c.there)
			}
			if worker.Haul.Record != c.record {
				t.Errorf("record %+v, want %+v", worker.Haul.Record, c.record)
			}
			status := ""
			if len(w.contracts) > 0 {
				status = w.contracts[0].Status
			}
			if (status == "open") != c.stillOpen || (status == "accepted") != c.stillTaken {
				t.Errorf("status %q", status)
			}
		})
	}
}

func TestSellingEverythingKeepsTheGoodsOfJobs(t *testing.T) {
	w, _, worker, job := newHaulWorld(t)
	do(t, w, "issuer", postMove(`{"quantity":20}`))
	do(t, w, "worker", job("ACCEPT_CONTRACT"))
	do(t, w, "worker", job("LOAD_HAUL"))
	worker.Haul.Taken = []catalog.HaulJob{{ID: "job", ResourceID: ferrite, Quantity: 10, Loaded: 10, Delivered: 4, DueAtMs: 1 << 60}}
	worker.Player.Cargo[ferrite] += 6 + 3 // three of their own
	do(t, w, "worker", `{"type":"SELL_CARGO"}`)
	if n := worker.Player.Cargo[ferrite]; n != 26 {
		t.Fatalf("%d left in the hold, want the 26 of both jobs", n)
	}
	refuse(t, w, "worker", `{"type":"SELL_CARGO"}`)
	do(t, w, "worker", `{"type":"SELL_CARGO","resourceId":"ferrite"}`)
	if n := worker.Player.Cargo[ferrite]; n != 0 {
		t.Errorf("%d left after selling them by name", n)
	}
}

func TestJobsThatAskForARecord(t *testing.T) {
	w, _, worker, job := newHaulWorld(t)
	for _, bad := range []string{`{"leastDone":-1}`, `{"leastDone":2.5}`, `{"leastDone":1001}`, `{"leastKept":101}`} {
		refuse(t, w, "issuer", postMove(bad))
	}
	do(t, w, "issuer", postMove(`{"quantity":1,"rewardCredits":10,"leastDone":9,"leastKept":90}`))
	for range 3 {
		do(t, w, "issuer", postMove(`{"quantity":1,"rewardCredits":10}`))
	}
	do(t, w, "issuer", postMove(`{"quantity":1,"rewardCredits":10,"leastKept":80}`))
	for _, r := range []catalog.HaulRecord{{}, {Done: 8}, {Done: 9, Missed: 2}} {
		worker.Haul.Record = r
		refuse(t, w, "worker", job("ACCEPT_CONTRACT"))
	}
	worker.Haul.Record = catalog.HaulRecord{Done: 9, Missed: 1}
	do(t, w, "worker", job("ACCEPT_CONTRACT"))
	if r := w.contracts[0].AssigneeRecord; r == nil || r.Done != 9 {
		t.Errorf("others see %+v", r)
	}
	accept := func(i int) string {
		return fmt.Sprintf(`{"type":"ACCEPT_CONTRACT","contractId":%q}`, w.contracts[i].ID)
	}
	worker.Haul.Record = catalog.HaulRecord{}
	refuse(t, w, "worker", accept(4)) // no record is not a good one
	do(t, w, "worker", accept(1))     // three at once for everyone
	do(t, w, "worker", accept(2))
	refuse(t, w, "worker", accept(3))
}

// Goods of a colony change hands where the ship can get to: its spaceport, a station, or beside its planet.
func TestWhereColoniesLoad(t *testing.T) {
	w, _ := NewWorld(42077, 20, nil)
	w.PlaceNPCs()
	if _, err := w.RegisterNewPlayer("p", "Pilot"); err != nil {
		t.Fatal(err)
	}
	ps := w.players["p"]
	ps.AllCharted = true
	ports, camps := 0, 0
	for _, id := range slices.Sorted(maps.Keys(w.npcColonies)) {
		w.ensureSystem(id)
		op := w.colonyThereLocked(id)
		if op == nil || w.stars[id].HasCoreStation {
			continue
		}
		job := catalog.HaulJob{ID: "job:x", FromSystemID: id, ToSystemID: "core-0", ResourceID: ferrite, Quantity: 1, RewardCredits: 1, DueAtMs: 1 << 60}
		ps.Haul.Taken, ps.Player.Cargo = []catalog.HaulJob{job}, map[catalog.ResourceID]int{}
		ps.CurrentSystemID, ps.Player.DockedStationID, ps.Player.X, ps.Player.Y = id, nil, 1e5, 0
		load := `{"type":"LOAD_HAUL","jobId":"job:x"}`
		refuse(t, w, "p", load)
		stop := w.haulStopLocked(ps)
		if stop == nil || stop.Ready || stop.PlanetID != op.PlanetID || (stop.StationID != "") != (op.Port != nil) {
			t.Fatalf("%s: %+v", id, stop)
		}
		x, y, r, _ := w.planetNowLocked(id, op.PlanetID)
		ps.Player.X, ps.Player.Y = x+r*catalog.Rules.Map.PlanetSize+28, y // as "Fly into orbit" does
		if op.Port != nil {
			ports++
			refuse(t, w, "p", load)
			ps.Player.DockedStationID = &stop.StationID
		} else if w.hasPublicDockLocked(id) {
			continue
		} else {
			camps++
		}
		if !w.haulStopLocked(ps).Ready {
			t.Errorf("%s: not ready", id)
		}
		do(t, w, "p", load)
	}
	if ports == 0 || camps == 0 {
		t.Errorf("%d spaceports and %d colonies without", ports, camps)
	}
	t.Logf("%d spaceports, %d without", ports, camps)
}

func TestDeletedPlayersLeaveNoHauls(t *testing.T) {
	for _, gone := range []string{"issuer", "worker"} {
		w, issuer, worker, job := newHaulWorld(t)
		do(t, w, "issuer", postMove(""))
		do(t, w, "worker", job("ACCEPT_CONTRACT"))
		do(t, w, "worker", job("LOAD_HAUL"))
		dockAt(w, "worker", frontierSys, "st-far")
		if err := w.DeletePlayer(t.Context(), gone, gone); err != nil {
			t.Fatal(err)
		}
		if len(w.contracts) != 0 || w.contractEscrowLocked() != 0 {
			t.Errorf("without the %s: %+v", gone, w.contracts)
		}
		if gone == "issuer" && (worker.Player.Credits != 1500 || worker.Player.Cargo[ferrite] != 60) {
			t.Errorf("the hauler has %d cr", worker.Player.Credits)
		}
		if gone == "worker" && (issuer.Player.Credits != 995 || issuer.Warehouses["core-0"][ferrite] != 90) {
			t.Errorf("the issuer has %d cr and %v", issuer.Player.Credits, issuer.Warehouses)
		}
	}
}

// Whatever players do, and wherever the server stops, no credits or goods appear or vanish.
func TestRandomHaulsBalance(t *testing.T) {
	t.Parallel() // long, and only reads the rules
	open := storetest.New(t)
	db := open()
	rng := rand.New(rand.NewSource(7))
	at := time.UnixMilli(20_000 * dayMs)
	var w *World
	firstID := int64(0)
	start := func() {
		var err error
		if w, err = NewWorld(42077, 20, db); err != nil {
			t.Fatal(err)
		}
		// IDs count from the time of the start, and this test restarts sooner than any server.
		firstID += 1_000_000
		w.nextID = firstID
		w.now = func() time.Time { return at }
		w.sharedStructures = []catalog.SharedModularStructure{{
			ModularStructure: catalog.ModularStructure{ID: "st-far", SystemID: frontierSys, HasMarket: true}, OwnerID: "npc:settlers", AccessMode: catalog.AccessPublic,
		}}
	}
	start()
	ids := []string{"a", "b", "c"}
	for _, id := range ids {
		js, _ := w.RegisterNewPlayer(id, id)
		if err := db.CreatePlayer(t.Context(), store.PlayerRecord{ID: id, Callsign: id, CurrentSystemID: "core-0", StateJSON: js}); err != nil {
			t.Fatal(err)
		}
		ps := w.players[id]
		ps.Player.Credits, ps.Player.Cargo = 100_000, map[catalog.ResourceID]int{}
		ps.addToWarehouse("core-0", ferrite, 500)
	}
	if err := w.FlushAll(); err != nil {
		t.Fatal(err)
	}
	total := func() (int64, int) {
		c, g := wealth(t, w, db)
		for _, ct := range w.contracts {
			g += ct.Quantity - ct.Loaded
		}
		return c, g
	}
	wantC, wantG := total()
	done := map[string]int{}
	for i := range 6000 {
		who := ids[rng.Intn(3)]
		if rng.Intn(2) == 0 {
			dockAt(w, who, "core-0", cradleDock)
		} else {
			dockAt(w, who, frontierSys, "st-far")
		}
		from, to := "core-0", frontierSys
		if rng.Intn(2) == 0 {
			from, to = to, from
		}
		if i%7 == 0 {
			_ = w.Dispatch(who, json.RawMessage(`{"type":"DEPOSIT_GOODS","resourceId":"ferrite"}`))
		}
		cmd := fmt.Sprintf(`{"type":"CREATE_CONTRACT","kind":"move","fromSystemId":%q,"targetSystemId":%q,"resourceId":"ferrite","quantity":%d,"rewardCredits":%d}`, from, to, 1+rng.Intn(150), 1+rng.Intn(999))
		kind := "CREATE"
		if n := len(w.contracts); n > 0 && rng.Intn(8) > 0 {
			kind = []string{"ACCEPT_CONTRACT", "LOAD_HAUL", "LOAD_HAUL", "DELIVER_HAUL", "DELIVER_HAUL", "ACCEPT_CONTRACT", "LOAD_HAUL", "DELIVER_HAUL", "CANCEL_CONTRACT"}[rng.Intn(9)]
			if kind == "CANCEL_CONTRACT" && rng.Intn(4) > 0 {
				kind = "ACCEPT_CONTRACT"
			}
			ct := &w.contracts[rng.Intn(n)]
			for range 20 { // mostly one that someone works on, except to accept it
				if (ct.AssigneeID == nil) == (kind == "ACCEPT_CONTRACT") {
					break
				}
				ct = &w.contracts[rng.Intn(n)]
			}
			id := ct.ID
			if ct.AssigneeID != nil && rng.Intn(5) > 0 { // mostly as they should
				who = *ct.AssigneeID
				if at := (map[string]string{"LOAD_HAUL": ct.OriginSystemID, "DELIVER_HAUL": ct.TargetSystemID})[kind]; at != "" {
					dockAt(w, who, at, map[string]string{"core-0": cradleDock, frontierSys: "st-far"}[at])
				}
			}
			cmd = fmt.Sprintf(`{"type":%q,"contractId":%q}`, kind, id)
		}
		if w.Dispatch(who, json.RawMessage(cmd)) == nil {
			done[kind]++
		}
		at = at.Add(time.Duration(rng.Intn(20)) * time.Minute)
		if i%10 == 0 {
			w.mu.Lock()
			w.expireHaulsLocked(t.Context())
			w.mu.Unlock()
		}
		if i%1000 == 999 { // as after a crash: only what was saved as it happened is left
			w.WaitForSaves()
			_ = db.Close()
			db = open()
			start()
		}
		if i%100 == 99 {
			w.WaitForSaves()
			if c, g := total(); c != wantC || g != wantG {
				t.Fatalf("after %d steps: %d cr and %d ferrite, want %d and %d", i, c, g, wantC, wantG)
			}
		}
	}
	if len(done) != 5 || done["DELIVER_HAUL"] < 100 {
		t.Errorf("too little happened: %v", done)
	}
	_ = db.Close()
}

func TestJobsOfNPCColonies(t *testing.T) {
	w, _ := NewWorld(42077, 20, nil)
	w.PlaceNPCs()
	if _, err := w.RegisterNewPlayer("p", "Pilot"); err != nil {
		t.Fatal(err)
	}
	ps, now := w.players["p"], time.UnixMilli(20_000*dayMs+3_600_000)
	w.now = func() time.Time { return now }
	ps.Player.Cargo = map[catalog.ResourceID]int{}
	if len(w.haulOffersLocked(ps)) != 0 {
		t.Error("a board in open space")
	}
	send := func(kind, id string) *CmdError {
		return w.Dispatch("p", []byte(fmt.Sprintf(`{"type":%q,"jobId":%q}`, kind, id)))
	}
	dock := "any"
	run := func(j catalog.HaulJob) {
		t.Helper()
		ps.CurrentSystemID, ps.Player.DockedStationID = j.FromSystemID, &dock
		for ps.Haul.Taken[0].Loaded < j.Quantity {
			if err := send("LOAD_HAUL", j.ID); err != nil {
				t.Fatal(err)
			}
			ps.CurrentSystemID = j.ToSystemID
			if err := send("DELIVER_HAUL", j.ID); err != nil {
				t.Fatal(err)
			}
			if len(ps.Haul.Taken) == 0 {
				return
			}
			ps.CurrentSystemID = j.FromSystemID
		}
	}

	supplies := 0
	for day := range 12 {
		dockAt(w, "p", "core-0", cradleDock)
		now = now.Add(24 * time.Hour)
		if day == 0 {
			first := w.haulOffersLocked(ps)
			now = now.Add(2 * time.Hour) // 3 in the morning
			if !slices.Equal(first, w.haulOffersLocked(ps)) {
				t.Error("new jobs before it is time")
			}
			now = now.Add(time.Hour)
			if slices.Equal(first, w.haulOffersLocked(ps)) {
				t.Error("no new jobs after four hours")
			}
		}
		ps.ExchangeAllowance = catalog.Rules.Market.AllowanceMax
		offers := w.haulOffersLocked(ps)
		if len(offers) != 3 {
			t.Fatalf("day %d: %+v", day, offers)
		}
		j := offers[day%3]
		if day == 0 {
			t.Logf("%+v", offers)
		}
		volume := float64(j.Quantity) * catalog.Resources[j.ResourceID].VolumePerUnit
		if j.Quantity < 1 || volume > 120 || j.RewardCredits < 150 || j.RewardCredits > 2500 || !ps.Charted[j.FromSystemID] || !ps.Charted[j.ToSystemID] || j.FromSystemID == j.ToSystemID {
			t.Errorf("day %d: %+v", day, j)
		}
		if err := send("TAKE_HAUL", j.ID); err != nil {
			t.Fatal(err)
		}
		if w.paidTodayLocked(ps) != float64(j.RewardCredits) || len(w.haulOffersLocked(ps)) != 2 {
			t.Errorf("%.0f set aside, %d offers left", w.paidTodayLocked(ps), len(w.haulOffersLocked(ps)))
		}
		if send("TAKE_HAUL", j.ID) == nil {
			t.Error("took a job twice")
		}
		before := ps.Player.Credits
		run(j)
		if ps.Player.Credits != before+j.RewardCredits {
			t.Errorf("paid %d, want %d", ps.Player.Credits-before, j.RewardCredits)
		}
		town := w.towns["npc-colony-"+j.ToSystemID]
		if catalog.Resources[j.ResourceID].Group == "supply" {
			supplies++
			if town == nil || town.Stock[j.ResourceID] < float64(j.Quantity)-1 || town.Given["p"] <= 0 {
				t.Errorf("%d %s did not count for the colony: %+v", j.Quantity, j.ResourceID, town)
			}
		}
	}
	if supplies < 4 || ps.Haul.Record.Done != 12 {
		t.Errorf("%d supply runs, record %+v", supplies, ps.Haul.Record)
	}

	// Pay fits inside what colonies pay in a day.
	dockAt(w, "p", "core-0", cradleDock)
	now = now.Add(24 * time.Hour)
	ps.NPCTrade = npcTrade{Day: now.UnixMilli() / dayMs, Paid: catalog.NPCs.Trade.CreditsPerDay - 1}
	j := w.haulOffersLocked(ps)[0]
	if send("TAKE_HAUL", j.ID) == nil {
		t.Error("took a job that colonies cannot pay today")
	}
	// Giving up before loading costs nothing. Keeping the goods does.
	ps.NPCTrade = npcTrade{}
	ps.ExchangeAllowance = catalog.Rules.Market.AllowanceMax
	if err := send("TAKE_HAUL", j.ID); err != nil {
		t.Fatal(err)
	}
	if err := send("DROP_HAUL", j.ID); err != nil || w.paidTodayLocked(ps) != 0 || ps.Haul.Record.Missed != 0 || ps.ExchangeAllowance != catalog.Rules.Market.AllowanceMax {
		t.Errorf("%v, %.0f set aside, record %+v", err, w.paidTodayLocked(ps), ps.Haul.Record)
	}
	j = w.haulOffersLocked(ps)[0]
	if err := send("TAKE_HAUL", j.ID); err != nil {
		t.Fatal(err)
	}
	ps.CurrentSystemID, ps.Player.DockedStationID = j.FromSystemID, &dock
	if err := send("LOAD_HAUL", j.ID); err != nil {
		t.Fatal(err)
	}
	now = now.Add(24 * time.Hour)
	w.expireHaulsLocked(t.Context())
	dockAt(w, "p", "core-0", cradleDock)
	if ps.Haul.Record.Missed != 1 || len(ps.Haul.Taken) != 0 || send("TAKE_HAUL", w.haulOffersLocked(ps)[0].ID) == nil {
		t.Errorf("kept the goods without a consequence: %+v", ps.Haul)
	}
	now = now.Add(72 * time.Hour)
	if err := send("TAKE_HAUL", w.haulOffersLocked(ps)[0].ID); err != nil {
		t.Errorf("three days later: %v", err)
	}
}

// What takes goods by itself, or all of them at once, leaves those of a job alone for as long as it can.
func TestGoodsOfJobsGoLast(t *testing.T) {
	w := newContractWorld(t)
	ps := w.players["worker"]
	need := universe.RelayGoods(w.stars[testRelay])[ferrite]
	ps.Haul.Taken = []catalog.HaulJob{{ID: "job", ResourceID: ferrite, Quantity: 50, Loaded: 50, DueAtMs: 1 << 60}}
	hold := func(n int) { ps.Player.Cargo = map[catalog.ResourceID]int{ferrite: n} }
	left := func(hold, stored int) {
		t.Helper()
		if ps.Player.Cargo[ferrite] != hold || ps.Warehouses["core-0"][ferrite] != stored {
			t.Errorf("%d in the hold and %d stored, want %d and %d", ps.Player.Cargo[ferrite], ps.Warehouses["core-0"][ferrite], hold, stored)
		}
	}

	dockAt(w, "worker", "core-0", cradleDock)
	ps.UnlockedResearch = append(ps.UnlockedResearch, "basic_refining")
	ps.Player.Credits = 1e6
	ps.addToWarehouse("core-0", ferrite, 30)
	hold(54)
	do(t, w, "worker", `{"type":"START_JOB","makes":"plate","count":5}`) // 4 of their own, and 16 stored
	left(50, 14)
	do(t, w, "worker", `{"type":"START_JOB","makes":"plate","count":5}`) // there is no other way
	left(44, 0)

	atSite(w, "worker", testRelay)
	hold(50)
	refuse(t, w, "worker", `{"type":"REPAIR_RELAY"}`)
	hold(60)
	do(t, w, "worker", `{"type":"REPAIR_RELAY"}`)
	left(50, 0)
	hold(50 + need)
	do(t, w, "worker", `{"type":"REPAIR_RELAY"}`)
	left(60, 0)
}

// Solo games open paused, so commands come before the first sweep.
func TestOverdueJobsAfterReload(t *testing.T) {
	for _, what := range []string{"DELIVER_HAUL", "DROP_HAUL"} {
		w, _ := NewWorld(42077, 20, nil)
		w.PlaceNPCs()
		if _, err := w.RegisterNewPlayer("p", "Pilot"); err != nil {
			t.Fatal(err)
		}
		ps, now := w.players["p"], time.UnixMilli(20_000*dayMs)
		w.now = func() time.Time { return now }
		dockAt(w, "p", "core-0", cradleDock)
		j := w.haulOffersLocked(ps)[0]
		do(t, w, "p", fmt.Sprintf(`{"type":"TAKE_HAUL","jobId":%q}`, j.ID))
		if what == "DELIVER_HAUL" {
			ps.Haul.Taken[0].Loaded = j.Quantity
			ps.Player.Cargo = map[catalog.ResourceID]int{j.ResourceID: j.Quantity}
			ps.CurrentSystemID = j.ToSystemID
		}
		now = time.UnixMilli(ps.Haul.Taken[0].DueAtMs)
		before := ps.Player.Credits
		for range 2 {
			refuse(t, w, "p", fmt.Sprintf(`{"type":%q,"jobId":%q}`, what, j.ID))
		}
		w.expireHaulsLocked(t.Context())
		if ps.Haul.Record != (catalog.HaulRecord{Missed: 1}) || ps.Player.Credits != before || ps.Haul.BarredUntilMs != now.UnixMilli()+catalog.Rules.Haul.Colonies.BarDays*dayMs {
			t.Errorf("%s: %+v, paid %d", what, ps.Haul, ps.Player.Credits-before)
		}
	}
}

func TestManyHaulsExpireAtOnce(t *testing.T) {
	w, issuer, worker, _ := newHaulWorld(t)
	now := time.UnixMilli(20_000 * dayMs)
	w.now = func() time.Time { return now }
	w.contracts = nil
	had := issuer.Player.Credits
	for i := range 300 {
		ct := catalog.ContractItem{ID: fmt.Sprint("c", i), Kind: "move", IssuerID: "issuer", OriginSystemID: "core-0", TargetSystemID: frontierSys,
			ResourceID: ferrite, Quantity: 1, RewardCredits: 1, Status: "open", CreatedAtMs: now.UnixMilli()}
		if i%3 > 0 { // two in a row that run out, and one that stays
			ct.Status, ct.AssigneeID, ct.DueAtMs = "accepted", &worker.ID, now.UnixMilli()+int64(i%3-1)
		}
		w.contracts = append(w.contracts, ct)
	}
	now = now.Add(time.Millisecond)
	w.expireHaulsLocked(t.Context())
	w.expireHaulsLocked(t.Context())
	if len(w.contracts) != 100 || issuer.Player.Credits != had+200 || worker.Haul.Record.Missed != 200 {
		t.Errorf("%d left, %d cr back, %d missed", len(w.contracts), issuer.Player.Credits-had, worker.Haul.Record.Missed)
	}
}

func BenchmarkExpireHauls(b *testing.B) {
	for _, n := range []int{100, 1000, 10_000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			w, _ := NewWorld(42077, 20, nil)
			for i := range n {
				w.contracts = append(w.contracts, catalog.ContractItem{ID: fmt.Sprint(i), Kind: "move", Status: "open", CreatedAtMs: w.now().UnixMilli()})
			}
			for b.Loop() {
				w.expireHaulsLocked(b.Context())
			}
		})
	}
}
