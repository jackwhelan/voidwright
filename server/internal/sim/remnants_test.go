package sim

import (
	"slices"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

func (s *skyWorld) burst(t *testing.T, left catalog.SkyEnd) string {
	t.Helper()
	e := s.swelling(t)
	if left == catalog.SkySaved {
		s.helpSettlersLocked(s.players["worker"], 30)
	} else {
		e.Measured, e.partOf("worker").Measured = 30, 30
	}
	s.at = time.UnixMilli(e.nextMs())
	s.stepSkyLocked()
	if e.Left != left {
		t.Fatalf("left %q", e.Left)
	}
	s.pass(catalog.Sky.Nova.LightDays + 0.1)
	return e.sys()
}

func TestWhatAStarLeavesBecomesAStarAgain(t *testing.T) {
	for _, left := range []catalog.SkyEnd{catalog.SkySaved, catalog.SkySeen} {
		s := newSkyWorld(t)
		site := s.burst(t, left)
		s.sky.Paused = true // no other event comes between
		marked := func() bool {
			_, clouded := s.landmarks.Clouded[site]
			return clouded || s.landmarks.Sites[site] == catalog.LandmarkBlackHole
		}
		c := &s.sky.Changes[0]
		if days := (c.UntilMs - c.AtMs) / dayMs; days < 75 || days > 105 || !marked() {
			t.Fatalf("%s lasts %d days", c.Kind, days)
		}
		until := c.UntilMs
		news := func(after int) []catalog.TelemetryEvent { return s.players["worker"].Events[after:] }

		s.at = time.UnixMilli(until - 8*dayMs)
		s.stepSkyLocked()
		s.players["worker"].Events = nil // it holds 24
		had := 0
		s.pass(2)
		until = s.sky.Changes[0].UntilMs // a week from when it was told
		if len(news(had)) != 1 || !marked() {
			t.Errorf("a week before: %+v", news(had))
		}
		colonies := len(s.npcColonies)
		marks := s.skyMarksLocked(until / (catalog.Rules.DeepVeins.MoveDays * dayMs))
		s = s.again()
		s.online("worker", "issuer")
		s.at = time.UnixMilli(until)
		s.stepSkyLocked()
		end := map[catalog.SkyEnd]catalog.SkyEnd{catalog.SkySaved: catalog.SkyGathered, catalog.SkySeen: catalog.SkyFaded}[left]
		if marked() || s.sky.Chronicle[0].End != end || len(s.npcColonies) != colonies {
			t.Errorf("after %s: %+v", left, s.sky.Chronicle[0])
		}
		turn := until / (catalog.Rules.DeepVeins.MoveDays * dayMs)
		if s.skyMarksLocked(turn) != marks || s.skyMarksLocked(turn+1) != "" {
			t.Error("the ore near it must stay until all ore moves, and no longer")
		}
		if s = s.again(); marked() || s.skyBusyLocked()[site] || s.nextKindLocked() != catalog.SkyComet {
			t.Error("after a restart it is not a star like any other")
		}
		if left == catalog.SkySaved && !slices.ContainsFunc(s.sky.Changes, func(c catalog.SkyChange) bool { return c.Kind == catalog.SkyColony }) {
			t.Error("the colony of the saved is gone")
		}
	}
}

func TestABornStarSparesOnlyShieldedPlaces(t *testing.T) {
	s := newSkyWorld(t)
	site := s.burst(t, catalog.SkySeen)
	s.sky.Paused = true
	station := s.settleNear(t, s.stars[site])
	here := s.ensureSystem(site).State.Planets[0] // and right beside it
	s.players["issuer"].Outposts = append(s.players["issuer"].Outposts, catalog.OutpostState{ID: "issuer-here", PlanetID: here.ID, PlanetName: here.Name, SystemID: site, Tier: catalog.OutpostTierOutpost})
	if len(s.skyPlay.risks) > 0 {
		t.Fatal("in danger months before")
	}
	// Even if the game was closed for long, its pilot has the whole week.
	s.at = time.UnixMilli(s.sky.Changes[0].UntilMs + 20*dayMs)
	ps := s.players["worker"]
	ps.Online, ps.Connections = false, 0
	s.stepSkyLocked()
	if notes := s.blastAheadLocked(ps); len(notes) != 2 || notes[0].Title != "A star is about to be born" {
		t.Errorf("the phone says %+v", notes)
	}
	s.online("worker")
	v := s.skyViewLocked(ps)
	if len(unshielded(v.AtRisk)) != 3 || v.AtRisk[0].Cause != catalog.SkyHole || v.AtRisk[0].InSec != 7*daySec || len(s.skyPlay.risks["issuer"]) != 4 {
		t.Fatalf("at risk: %+v", v.AtRisk)
	}
	s.shieldAll(t, "worker")
	stations := s.sharedStructures // made for the test, so not in the store
	s = s.again()
	s.sharedStructures = stations
	s.online("worker", "issuer")
	s.pass(6.9)
	if len(s.players["issuer"].Outposts) != 4 {
		t.Fatal("lost before its time")
	}
	s.pass(0.2)
	if left := s.players["issuer"].Outposts; len(left) != 1 || len(s.players["worker"].Outposts) != 3 || len(s.sky.Shields) != 0 {
		t.Errorf("%+v stand without shields, and %d with", left, len(s.players["worker"].Outposts))
	}
	if s.holdingLocked(s.players["issuer"], station+"issuer").damage.Slower == 0 {
		t.Error("the station is whole")
	}
	if len(s.skyPlay.risks) > 0 {
		t.Error("still in danger")
	}
}
