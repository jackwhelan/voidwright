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
		if days := (c.UntilMs - c.AtMs) / dayMs; days < 150 || days > 210 || !marked() {
			t.Fatalf("%s lasts %d days", c.Kind, days)
		}
		until := c.UntilMs
		news := func(after int) []catalog.TelemetryEvent { return s.players["worker"].Events[after:] }

		s.at = time.UnixMilli(until - 8*dayMs)
		s.stepSkyLocked()
		s.players["worker"].Events = nil // it holds 24
		had := 0
		s.pass(2)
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
