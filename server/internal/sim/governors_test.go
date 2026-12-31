package sim

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
)

const testDay = 24 * 3600.0

func TestGovernors(t *testing.T) {
	w, ps, op, _ := town(t)
	ps.Online = true
	do := func(format string, args ...any) *CmdError { return w.Dispatch("p", fmt.Appendf(nil, format, args...)) }
	appoint := func(kind string) *CmdError {
		return do(`{"type":"APPOINT_GOVERNOR","outpostId":"outpost-1","governor":"%s"}`, kind)
	}
	// hold makes the free choices.
	hold := func() *CmdError {
		choices := []string{}
		for _, id := range op.Governor.Agenda {
			free := slices.IndexFunc(catalog.Councils[id].Choices, func(c catalog.CouncilChoice) bool { return c.Credits == 0 && c.Ore == 0 })
			choices = append(choices, fmt.Sprint(free))
		}
		return do(`{"type":"HOLD_COUNCIL","outpostId":"outpost-1","choices":[%s]}`, strings.Join(choices, ","))
	}
	days := func(n float64) {
		for ; n > 1e-9; n -= 0.05 {
			w.stepGovernorsLocked(ps, 0.05*testDay)
		}
	}

	ps.UnlockedResearch = slices.DeleteFunc(ps.UnlockedResearch, func(id catalog.ResearchID) bool { return id == "colony_specialisation" })
	for _, kind := range []string{"tycoon", "caretaker", "steward", "", "king"} {
		if appoint(kind) == nil {
			t.Fatalf("appointed %q too early", kind)
		}
	}
	ps.UnlockedResearch = append(ps.UnlockedResearch, "colony_specialisation")
	op.Event = &catalog.ColonyEvent{ID: "storm", SecLeft: 60}
	credits := ps.Player.Credits
	if err := appoint("tycoon"); err != nil {
		t.Fatal(err)
	}
	if ps.Player.Credits != credits-1000 || op.Event != nil || op.Margin != 10 {
		t.Fatalf("paid %d, margin %d, event %v", credits-ps.Player.Credits, op.Margin, op.Event)
	}
	if hold() == nil {
		t.Fatal("held a council that nobody asked for")
	}

	// Councils on time earn trust, up to a limit, and no question comes back at once.
	for _, want := range []int{15, 20, 25, 30, 30} {
		days(1.5)
		asked := op.Governor.Agenda
		if len(asked) != 2 || slices.ContainsFunc(asked, func(id string) bool { return slices.Contains(op.Governor.Recent, id) }) {
			t.Fatalf("asks %v after %v", asked, op.Governor.Recent)
		}
		if err := hold(); err != nil {
			t.Fatal(err)
		}
		if op.Margin != want || op.Governor.Since != 0 || len(op.Governor.Agenda) != 0 {
			t.Fatalf("margin %d instead of %d, %+v", op.Margin, want, op.Governor)
		}
	}

	// A late one takes it all, until one is on time again.
	days(2.5)
	if op.Margin != 0 || planet.Unrest(op) {
		t.Fatalf("margin %d when late", op.Margin)
	}
	_ = hold()
	if op.Margin != 0 {
		t.Fatalf("margin %d after a late council", op.Margin)
	}
	days(1.5)
	if _ = hold(); op.Margin != 10 {
		t.Fatalf("margin %d after one on time", op.Margin)
	}

	// Left alone for long, the mines stop.
	op.Population, op.Works.Mines, op.Works.Jobs, op.Works.Data = 500, map[catalog.ResourceID]float64{ferrite: 50}, 0, 1
	op.Storage, op.StorageCapacity = map[catalog.ResourceID]int{}, 1e6
	dug := func() int {
		before := op.Storage[ferrite]
		w.stepTownLocked(ps, op, w.planetLocked(op.PlanetID).profile, 4*3600, 1)
		return op.Storage[ferrite] - before
	}
	usual := dug()
	days(13.2)
	if n := dug(); usual == 0 || n != 0 || !planet.Unrest(op) {
		t.Fatalf("dug %d, then %d in unrest", usual, n)
	}
	if _ = hold(); dug() == 0 {
		t.Fatal("a council does not end the unrest")
	}

	// A Caretaker can take over at any time, and then stays. Its margin reaches farms and wages too.
	food, wages := planet.Grows(op), planet.Wages(op, w.planetLocked(op.PlanetID).profile)
	op.Governor.Served = 1
	if appoint("") == nil {
		t.Fatal("dismissed a governor who had just come")
	}
	credits = ps.Player.Credits
	if err := appoint("caretaker"); err != nil || ps.Player.Credits != credits || op.Margin != -25 {
		t.Fatalf("%v, paid %d, margin %d", err, credits-ps.Player.Credits, op.Margin)
	}
	if planet.Grows(op) > food || planet.Wages(op, w.planetLocked(op.PlanetID).profile) > wages {
		t.Error("a Caretaker does not earn less")
	}
	if appoint("tycoon") == nil {
		t.Fatal("changed governors twice in a day")
	}
	days(40)
	if op.Margin != -25 || planet.Asleep(op) {
		t.Fatal("a Caretaker minds 40 days")
	}
	if days(6); !planet.Asleep(op) {
		t.Fatal("a Caretaker never minds")
	}
	if err := appoint(""); err != nil || op.Governor != nil || op.NextEventSec <= 0 || op.Margin != 0 {
		t.Fatalf("%v, %+v", err, op.Governor)
	}
}

func TestCouncilsAfterLongStepsAndNewReleases(t *testing.T) {
	w, _, op, _ := town(t)
	p := w.planetLocked(op.PlanetID).profile
	op.Governor = &catalog.Governor{Type: "tycoon", Trust: 20, Agenda: []string{"gone", "seam"}}
	planet.StepGovernor(op, p, 14)
	if !op.Governor.Missed || op.Governor.Trust != 0 {
		t.Errorf("one long step forgot that the council was late: %+v", op.Governor)
	}
	if planet.StepGovernor(op, p, 0.01); len(op.Governor.Agenda) != 2 || slices.Contains(op.Governor.Agenda, "gone") {
		t.Errorf("still asks %v", op.Governor.Agenda)
	}
	op.BoostPercent, op.BoostSec = 35, 1000
	op.Governor.Agenda = []string{"night_shift", "rival"} // +15 and -15
	if r := planet.HoldCouncil(op, []int{0, 1}, testDay); r.Err != "" || op.BoostSec != 0 {
		t.Errorf("%v, the old boost still runs: %d", r.Err, op.BoostPercent)
	}
}

func TestStewardsLoseMarginSlowly(t *testing.T) {
	op := &catalog.OutpostState{Governor: &catalog.Governor{Type: "steward"}}
	for since, want := range map[float64]int{0: 0, 7: 0, 7.5: -5, 14.5: -10, 100: -15} {
		op.Governor.Since = since
		if got := planet.Margin(op, true); got != want {
			t.Errorf("margin %d after %v days, not %d", got, since, want)
		}
	}
}

func TestOwnHand(t *testing.T) {
	w, ps, op, _ := town(t)
	op.Event = &catalog.ColonyEvent{ID: "wages", SecLeft: 60}
	if err := w.Dispatch("p", []byte(`{"type":"RESOLVE_COLONY_EVENT","outpostId":"outpost-1","choice":0}`)); err != nil {
		t.Fatal(err)
	}
	if w.stepPlayerOutpostsLocked(ps, 1, true); op.Margin != catalog.Governors.OwnHand {
		t.Fatalf("margin %d", op.Margin)
	}
	op.Event = &catalog.ColonyEvent{ID: "wages", SecLeft: 1}
	w.stepPlayerOutpostsLocked(ps, 2, true)
	if w.stepPlayerOutpostsLocked(ps, 1, true); op.Margin != 0 {
		t.Fatalf("margin %d after nobody answered", op.Margin)
	}
}

// In solo a day is 1.5 hours of play, and nothing passes while the game is closed.
func TestSoloCouncilDays(t *testing.T) {
	w, ps, op, _ := town(t)
	w.solo = true
	op.Governor = &catalog.Governor{Type: "tycoon", Name: "A"}
	ps.Online = false
	w.stepGovernorsLocked(ps, 3600)
	if op.Governor.Since != 0 {
		t.Error("a closed game ran the clock")
	}
	ps.Online = true
	if w.stepGovernorsLocked(ps, 5400); math.Abs(op.Governor.Since-1) > 1e-9 {
		t.Errorf("%v days in 1.5 hours", op.Governor.Since)
	}
}
