package sim

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
)

// revolted is a settlement of 400 that its pilot just lost.
func revolted(t *testing.T) (*World, *PlayerSession, *lostColony, *time.Time) {
	w, ps, op, s := town(t)
	now := time.UnixMilli(1_800_000_000_000)
	w.now = func() time.Time { return now }
	op.Population, op.Stage = 400, 1
	op.Buildings = []catalog.Building{{Hex: *op.Hex + 1, Kind: "habitat", Level: 1}}
	planet.Rebuild(op, s)
	return w, ps, w.releaseColonyLocked(ps, 0, ps.ID), &now
}

func help(w *World, who string, l *lostColony, rid catalog.ResourceID, units int) *CmdError {
	return w.Dispatch(who, []byte(fmt.Sprintf(`{"type":"HELP_COLONY","colonyId":%q,"resourceId":%q,"units":%d}`, l.Colony.ID, rid, units)))
}

func TestWinningAColonyBack(t *testing.T) {
	w, ps, l, now := revolted(t)
	planetID, trust := l.Colony.PlanetID, catalog.Town.Care.Trust
	if _, err := w.RegisterNewPlayer("q", "Other"); err != nil {
		t.Fatal(err)
	}
	w.players["q"].Player.Cargo["food"] = 10
	if help(w, "q", l, "food", 10) == nil {
		t.Error("someone else can win it")
	}
	if help(w, "p", l, "food", 1) == nil {
		t.Error("gave what is not there")
	}

	credits, days := ps.Player.Credits, 0
	for ; len(w.lost) > 0 && days < 20; days++ {
		before := l.Trust
		view := w.lostByLocked(ps)[0]
		if view.Job.Done != 0 || view.WantsLeft != trust.Supplies || view.DaysLeft != 90-days {
			t.Fatalf("day %d: %+v, job %+v", days, view, view.Job)
		}
		if view.Job.ResourceID == "" {
			for range view.Job.Need + 3 { // more are of no use
				w.creditTrustKillLocked(ps, catalog.StarSystemDef{Security: catalog.SecurityFrontier})
			}
		} else {
			// In two goes, the first of which earns nothing yet if its people have no use for the goods.
			ps.Player.Cargo[view.Job.ResourceID] = view.Job.Need
			if err := help(w, "p", l, view.Job.ResourceID, view.Job.Need-1); err != nil {
				t.Fatal(err)
			}
			if err := help(w, "p", l, view.Job.ResourceID, 0); err != nil {
				t.Fatal(err)
			}
		}
		if len(w.lost) == 0 {
			break
		}
		ps.Player.Cargo["food"] = 500
		if err := help(w, "p", l, "food", 0); err != nil {
			t.Fatal(err)
		}
		want := int(math.Ceil(trust.Supplies / trustWants(&l.Colony)["food"]))
		if used := 500 - ps.Player.Cargo["food"]; used != want {
			t.Errorf("took %d food, not %d", used, want)
		}
		if len(w.lost) == 0 {
			break
		}
		if got := l.Trust - before; math.Abs(got-trust.Supplies-trust.Job) > 1e-6 {
			t.Errorf("day %d earned %.2f", days, got)
		}
		if help(w, "p", l, "food", 0) == nil {
			t.Error("more food earned more on the same day")
		}
		*now = now.Add(24 * time.Hour)
	}
	if days != 4 || len(ps.Outposts) != 1 || ps.Player.Credits != credits {
		t.Fatalf("back after %d days, %d colonies, %d cr", days, len(ps.Outposts), ps.Player.Credits-credits)
	}
	op := &ps.Outposts[0]
	if planet.Condition(op) != 50 || op.Population > 400 || op.Population < 380 || len(op.Buildings) != 1 || op.ID == l.Colony.ID || op.Founded == 0 {
		t.Errorf("%+v", op)
	}
	if on := w.settlementsLocked(planetID); len(on) != 1 || on[0].Owner != "Pilot" || on[0].Name != "" {
		t.Errorf("on the ground: %+v", on)
	}
	w.stepCareLocked(ps, 3600)
	if op.NoParts || op.Neglect >= 50 {
		t.Errorf("it doesn't recover: %.1f, no parts %v", op.Neglect, op.NoParts)
	}
}

// The turrets that settlers get for the hazard are not the pilot's: they would vanish with the next building.
func TestWonBackWithItsOwnTurrets(t *testing.T) {
	w, ps, l, _ := revolted(t)
	w.towns[l.Colony.ID].op.DefenseLevel = 3 // as at hazard 3 and more
	ps.Player.Cargo["food"] = 5
	l.Trust = 99.9
	if err := help(w, "p", l, "food", 0); err != nil || len(ps.Outposts) != 1 {
		t.Fatal(err, "not won back")
	}
	op := &ps.Outposts[0]
	if op.DefenseLevel != 0 {
		t.Errorf("it has turrets of level %d and no building with any", op.DefenseLevel)
	}
	if got := w.defencePointsLocked(ps)[op.SystemID]; got != 0 {
		t.Errorf("%d points against raids from nothing", got)
	}
}

func TestWinningBackHasAnEnd(t *testing.T) {
	w, ps, l, now := revolted(t)
	ps.Player.Cargo["food"] = 5
	l.Trust = 99.9
	*now = now.Add(90 * 24 * time.Hour)
	if help(w, "p", l, "food", 0) == nil || len(w.lostByLocked(ps)) != 0 {
		t.Error("won back after 90 days")
	}
	*now = now.Add(-24 * time.Hour)
	if err := help(w, "p", l, "food", 0); err != nil || len(ps.Outposts) != 1 {
		t.Error(err, "not won back on the last day")
	}
}

// An outpost on the planet becomes part of the colony, but a second colony there stands in its way.
func TestWinningBackWithAnOutpostThere(t *testing.T) {
	w, ps, l, _ := revolted(t)
	o := l.Colony
	o.ID, o.Tier, o.Hex, o.Storage = "outpost-9", catalog.OutpostTierOutpost, nil, map[catalog.ResourceID]int{ferrite: 30}
	ps.Outposts = append(ps.Outposts, o)
	w.settleLocked(o.PlanetID, ps)
	ps.Player.Cargo["food"] = 5
	l.Trust = 99.9
	ps.Outposts[0].Tier = catalog.OutpostTierColony
	if err := help(w, "p", l, "food", 1); err == nil || l.Trust != 99.9 || ps.Player.Cargo["food"] != 5 || !w.lostByLocked(ps)[0].Blocked {
		t.Fatal("two colonies on one planet", err)
	}
	ps.Outposts[0].Tier, ps.Outposts[0].ExtractorLevel = catalog.OutpostTierOutpost, 3
	credits := ps.Player.Credits
	if err := help(w, "p", l, "food", 0); err != nil {
		t.Fatal(err)
	}
	if ps.Player.Cargo["food"] != 4 { // one was enough
		t.Errorf("%d food left", ps.Player.Cargo["food"])
	}
	if ps.Player.Credits <= credits {
		t.Error("nothing back for the upgrades of the outpost")
	}
	if len(w.lost) != 0 || len(ps.Outposts) != 1 || ps.Outposts[0].Hex == nil || ps.Warehouses[o.SystemID][ferrite] < 30 {
		t.Errorf("%d colonies, warehouse %v", len(ps.Outposts), ps.Warehouses[o.SystemID])
	}
	if on := w.settlers[o.PlanetID]; !slices.Contains(on, ps) || len(on) != 1 {
		t.Errorf("%d owners on the planet", len(on))
	}
}
