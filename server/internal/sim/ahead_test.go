package sim

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
)

// What is foretold when a pilot leaves is compared with what then happens.

func notesOf(w *World, ps *PlayerSession, kind string) (out []catalog.AheadNote) {
	for _, n := range w.workOutAheadLocked(ps) {
		if n.Kind == kind {
			out = append(out, n)
		}
	}
	return out
}

func TestDeclineIsForetold(t *testing.T) {
	const step = 600.0
	for _, c := range []struct {
		governor       string
		parts          int
		neglect, since float64
		buy            bool
		credits        int64
	}{
		{"", 0, 0, 0, false, 0}, {"", 3, 0, 0, false, 0}, {"", 1000, 0, 0, false, 0}, {"", 1000, 60, 0, false, 0}, {"", 0, 90, 0, false, 0},
		{"tycoon", 1000, 0, 0, false, 0}, {"tycoon", 1000, 0, 2, false, 0}, {"tycoon", 1000, 20, 5, false, 0}, {"tycoon", 0, 88, 0, false, 0},
		{"steward", 1000, 0, 3, false, 0}, {"steward", 8, 0, 0, false, 0}, {"steward", 1, 0, 0, true, 1e6}, {"caretaker", 1000, 10, 0, false, 0},
	} {
		name := fmt.Sprintf("%+v", c)
		w, ps, op, _ := town(t)
		ps.Warehouses, ps.Player.Credits = map[string]map[catalog.ResourceID]int{}, c.credits
		op.Stocked, op.Storage, op.Neglect, op.Works.Levels = true, map[catalog.ResourceID]int{partID: c.parts}, c.neglect, 39
		op.Delivery = &catalog.DeliveryPlan{Buy: c.buy}
		if c.governor != "" {
			op.Governor = &catalog.Governor{Type: c.governor, Name: "A", Since: c.since}
		}
		told := w.declinesLocked(ps)
		if len(told) != 1 {
			t.Fatal(name, told)
		}
		lost := lossesOf(ps, told)
		ps.Online = false
		begins, disarray, gone := -1.0, -1.0, -1.0
		for sec := 0.0; sec < 110*testDay && gone < 0; sec += step {
			was := op.Neglect
			ps.OfflineSec += step
			w.stepGovernorsLocked(ps, step)
			w.stepCareLocked(ps, step)
			switch day := (sec + step) / testDay; {
			case len(ps.Outposts) == 0:
				gone = day
			case begins < 0 && op.Neglect > was:
				begins = day
			}
			if len(ps.Outposts) > 0 && disarray < 0 && planet.Condition(op) < 25 {
				disarray = (sec + step) / testDay
			}
		}
		near := func(what string, got, want float64) {
			if math.Abs(got-want) > 0.1 {
				t.Errorf("%s: %s foretold for day %.2f, but it was day %.2f", name, what, got, want)
			}
		}
		near("decline", told[0].begins, begins)
		if c.neglect <= 75 {
			near("disarray", told[0].disarray, disarray)
		}
		near("loss", lost[0].at, gone)
	}
}

// Of several colonies, one is lost at a time. Messages about them are put together.
func TestLossesAreForetold(t *testing.T) {
	w, ps := holder(t, 4, 0)
	ps.Warehouses = map[string]map[catalog.ResourceID]int{}
	for i := range ps.Outposts {
		hex := 1
		op := &ps.Outposts[i]
		op.Hex, op.Stocked, op.Population, op.PlanetName = &hex, true, float64(900-i*200), fmt.Sprint("P", i)
	}
	told := lossesOf(ps, w.declinesLocked(ps))
	var order []string
	for i, l := range told {
		order = append(order, l.op.PlanetName)
		if want := 50 + 3*float64(i); math.Abs(l.at-want) > 0.01 {
			t.Errorf("loss %d on day %.1f, want %.0f", i, l.at, want)
		}
	}
	if fmt.Sprint(order) != "[P3 P2 P1 P0]" {
		t.Error(order)
	}
	notes := notesOf(w, ps, catalog.AheadColony)
	if len(notes) < 5 || len(notes) > 8 {
		t.Errorf("%d messages", len(notes))
	}
	for i, n := range notes {
		if n.InSec <= 0 || n.Title == "" || !strings.HasSuffix(n.Text, ".") || i > 0 && n.InSec < notes[i-1].InSec {
			t.Errorf("message %d: %+v", i, n)
		}
		t.Logf("day %.1f: %s: %s", n.InSec/testDay, n.Title, n.Text)
	}
	if n := notes[0]; n.Title != "P0 is falling apart" && n.Title != "P3 is falling apart" || !strings.Contains(n.Text, "3 more colonies") {
		t.Errorf("%+v", n)
	}
}

func TestRaidsAreForetold(t *testing.T) {
	w, ps, op := raided(t)
	setHazard(w, op.SystemID, 5)
	op.DefenseLevel, ps.Raids.Clock = 0, 5*3600
	notes := notesOf(w, ps, catalog.AheadRaid)
	ps.Online = false
	var arrived []float64
	for sec := 60.0; sec < 30*raidDay; sec += 60 {
		was := ps.Raids.Now != nil && ps.Raids.Now.Arrived
		if w.stepRaidClockLocked(ps, 60); !was && ps.Raids.Now != nil && ps.Raids.Now.Arrived {
			arrived = append(arrived, sec)
		}
	}
	if len(notes) != 3 || len(arrived) != 3 {
		t.Fatalf("%d foretold, %d came", len(notes), len(arrived))
	}
	for i, n := range notes {
		if math.Abs(n.BySec-arrived[i]) > 300 || n.BySec-n.InSec != raidAheadSec || !strings.Contains(n.Text, catalog.AheadTime) {
			t.Errorf("raid %d came after %.0f s: %+v", i, arrived[i], n)
		}
	}

	w, ps, op = raided(t)
	setHazard(w, op.SystemID, 1)
	op.DefenseLevel = 3
	if notes = notesOf(w, ps, catalog.AheadRaid); len(notes) != 1 || math.Abs(notes[0].InSec-12*raidDay) > 1 {
		t.Errorf("warned of raids that the defences stop: %+v", notes)
	}
	// One level holds for 5 days. Then it is too weak for the second and third raid.
	op.DefenseLevel = 1
	if notes = notesOf(w, ps, catalog.AheadRaid); len(notes) != 3 || !strings.Contains(notes[0].Title, "wearing out") || math.Abs(notes[0].InSec-3*raidDay) > 1 || notes[1].BySec < 5*raidDay {
		t.Errorf("defences that wane: %+v", notes)
	}
	// The first raid takes nothing. The next do.
	setHazard(w, op.SystemID, 5)
	if ps.Raids.Number = 0; len(notesOf(w, ps, catalog.AheadRaid)) != 2 {
		t.Error("warned of the free raid")
	}
}

func TestFinishedWorkIsForetold(t *testing.T) {
	w, ps := holder(t, 1, 0)
	ps.ResearchQueue = []catalog.ResearchJob{{ID: "outpost_automation", SecLeft: 600}, {ID: "heavy_drives", SecLeft: 1000}}
	ps.Jobs = []catalog.ProductionJob{{ID: 1, Makes: "plate", Count: 5, Place: "a", SystemID: "core-0", SecLeft: 100}, {ID: 2, Makes: "plate", Count: 5, Place: "a", SystemID: "core-0", SecLeft: 200}, {ID: 3, Makes: "plate", Count: 5, Place: "b", SystemID: "core-0", SecLeft: 250}}
	notes := notesOf(w, ps, catalog.AheadDone)
	if len(notes) != 2 {
		t.Fatalf("%+v", notes)
	}
	w.stepResearchLocked(ps, notes[1].InSec-2)
	w.stepJobsLocked(ps, notes[0].InSec-2)
	if len(ps.ResearchQueue) != 1 || len(ps.Jobs) != 1 {
		t.Errorf("finished too soon: %+v %+v", ps.ResearchQueue, ps.Jobs)
	}
	w.stepResearchLocked(ps, 4)
	w.stepJobsLocked(ps, 4)
	if len(ps.ResearchQueue) != 0 || len(ps.Jobs) != 0 {
		t.Errorf("not finished: %+v %+v", ps.ResearchQueue, ps.Jobs)
	}
}

// The list goes to clients, so it must not change with every frame, but soon after an order.
func TestAheadIsKeptForAWhile(t *testing.T) {
	w, ps := holder(t, 1, 0)
	at := func(sec float64) int {
		w.simTime += sec
		return len(w.aheadLocked(ps))
	}
	before := at(0)
	ps.Jobs = []catalog.ProductionJob{{ID: 1, Makes: "plate", Count: 5, Place: "a", SystemID: "core-0", SecLeft: 9000}}
	if at(10) != before || at(60) != before+1 {
		t.Error("not once a minute")
	}
	ps.Jobs = nil
	if ps.commands++; at(1) != before+1 || at(6) != before {
		t.Error("not soon after an order")
	}
	ps.Jobs = []catalog.ProductionJob{{ID: 1, Makes: "plate", Count: 5, Place: "a", SystemID: "core-0", SecLeft: 9000}}
	w.solo = true
	if ps.commands++; at(0) != before+1 {
		t.Error("not at once in solo")
	}
}

func BenchmarkAhead(b *testing.B) {
	t := &testing.T{}
	w, ps := holder(t, 10, 10)
	for i := range ps.Outposts {
		if hex := 1; ps.Outposts[i].Tier == catalog.OutpostTierColony {
			ps.Outposts[i].Hex, ps.Outposts[i].Stocked = &hex, true
		}
	}
	for b.Loop() {
		w.workOutAheadLocked(ps)
	}
}
