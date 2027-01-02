package solo

import (
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/sim"
)

func TestTestTools(t *testing.T) {
	disk := device{}
	g, err := Open(42077, nil)
	if err != nil {
		t.Fatal(err)
	}
	g.TakeMessages()
	refused := func(tool string) bool {
		command(g, `{"type":"TEST_TOOL","tool":"`+tool+`"}`)
		return strings.Contains(strings.Join(g.TakeMessages(), ""), "cmd_error")
	}
	use := func(tool string) {
		t.Helper()
		if refused(tool) {
			t.Fatal(tool, "was refused")
		}
	}
	snapshot := func() (s catalog.SimStateSnapshot) {
		_ = g.world.WithSnapshot(pilotID, true, func(now *catalog.SimStateSnapshot) { s = *now })
		return s
	}
	if !refused("nonsense") {
		t.Error("an unknown tool was not refused")
	}

	ordinary := 0 // cruisers have buttons of their own
	for _, h := range catalog.Hulls {
		if !h.Heavy {
			ordinary++
		}
	}
	use(sim.ToolEverything)
	use(sim.ToolEverything) // a second time changes nothing
	s := snapshot()
	if len(s.UnlockedResearch) != len(catalog.ResearchTree) || len(s.Player.Ships) != ordinary || !s.AllCharted {
		t.Errorf("%d projects, %d ships, map %v", len(s.UnlockedResearch), len(s.Player.Ships), s.AllCharted)
	}
	for _, ship := range s.Player.Ships {
		for _, id := range append(append([]string{}, ship.Mounts...), ship.Bays...) {
			if ship.Chassis != catalog.HullVesper && id == "" {
				t.Errorf("the %s has an empty slot", ship.Chassis)
			}
		}
	}

	// The frigates can be flown from the nearest shipyard.
	command(g, `{"type":"DOCK","targetId":"station-cradle-exchange"}`)
	for i := 0; i < 1200 && snapshot().Player.DockedStationID == nil; i++ {
		g.Tick(0.05)
	}
	for _, chassis := range []catalog.HullID{catalog.HullVesper, "halberd", "auger"} {
		command(g, fmt.Sprintf(`{"type":"BOARD_SHIP","shipId":%d}`, s.Player.ShipOf(chassis).ID))
		if now := snapshot().Player; now.HullID != chassis {
			t.Errorf("flying a %s, not a %s", now.HullID, chassis)
		}
	}
	g.TakeMessages()

	// A colony is founded, and then grows to the last stage with its people fed.
	use(sim.ToolColony)
	for stage := range catalog.Town.Stages {
		if s = snapshot(); len(s.Outposts) != 1 || s.Outposts[0].Stage != stage {
			t.Fatalf("after %d uses: %+v", stage+1, s.Outposts)
		}
		use(sim.ToolColony)
	}
	use(sim.ToolShift)
	op := snapshot().Outposts[0]
	if last := catalog.Town.Stages[op.Stage]; op.Population < last.People/2 || len(op.Buildings) > last.Places || op.Works.PowerUsed > op.Works.PowerMade {
		t.Errorf("%.0f people, %d buildings, power %d of %d", op.Population, len(op.Buildings), op.Works.PowerUsed, op.Works.PowerMade)
	}
	// Two absences in a row count as one: 60 days, of which 14 are free.
	use(sim.ToolAway)
	first := snapshot().Outposts[0].Neglect
	use(sim.ToolAway)
	if second := snapshot().Outposts[0].Neglect; first < 30 || first > 34 || second < 88 || second > 90 {
		t.Errorf("neglect %.1f, then %.1f", first, second)
	}
	// A phone that let the game sleep for 60 days is no different.
	command(g, fmt.Sprintf(`{"type":"REPAIR_COLONY","outpostId":%q}`, op.ID))
	g.Tick(0.05)
	if now := snapshot().Outposts[0]; now.Neglect != 0 {
		t.Errorf("neglect %.1f after a repair", now.Neglect)
	}
	g.ticked = g.ticked.Add(-60 * 24 * time.Hour)
	g.Tick(0.05)
	if now := snapshot().Outposts[0]; now.Neglect < 88 {
		t.Errorf("neglect %.1f after the device slept", now.Neglect)
	}
	for _, n := range planet.Needs(&op) {
		if _, met := op.Supplied[n.ID]; !met {
			t.Errorf("no %s after eight hours", n.ID)
		}
	}

	// What defence and salvage need.
	use(sim.ToolFortify)
	command(g, `{"type":"UNDOCK"}`)
	use(sim.ToolWreck)
	if !refused(sim.ToolLoseShip) {
		t.Error("lost a ship in the Core")
	}
	use(sim.ToolRepair)

	// A named hunter, and a trace of another.
	use(sim.ToolNamed)
	use(sim.ToolTrace)
	hunted, traced := false, false
	for _, h := range snapshot().Hunt.Hunters {
		hunted = hunted || h.Fights
		traced = traced || h.Traces > 0 && !h.Fights
	}
	if !hunted || !traced {
		t.Errorf("hunters after the tools: %+v", snapshot().Hunt)
	}

	// Left alone for longer still, it is lost.
	command(g, fmt.Sprintf(`{"type":"REPAIR_COLONY","outpostId":%q}`, op.ID))
	use(sim.ToolAway)
	use(sim.ToolAway)
	use(sim.ToolAway)
	if now := snapshot(); len(now.Outposts) != 0 || len(now.Holdings.Lost) != 1 || now.Holdings.Lost[0].Name == "" {
		t.Fatalf("after 90 days: %d colonies, lost %+v", len(now.Outposts), now.Holdings.Lost)
	}
	use(sim.ToolColony)

	// It is all there after a restart.
	use(sim.ToolJumps)
	use(sim.ToolRepair)
	use(sim.ToolGoods)
	g.Save()
	disk.keep(g)
	if g, err = Open(42077, maps.Clone(disk)); err != nil {
		t.Fatal(err)
	}
	if s = snapshot(); !s.InstantJump || len(s.Outposts) != 1 || len(s.Player.Ships) != ordinary || s.Player.Fuel < s.Stats.MaxFuel {
		t.Errorf("after a restart: jumps %v, %d colonies, %d ships, fuel %.0f", s.InstantJump, len(s.Outposts), len(s.Player.Ships), s.Player.Fuel)
	}
}

// The tool founds and grows colonies in every zone, whatever the limits near Cradle and without relays.
// A cruiser has no mining lasers, so the time until its hold is full was infinite, and the save could not be opened.
func TestCruiserToolWhileMining(t *testing.T) {
	disk := device{}
	g, err := Open(42077, nil)
	if err != nil {
		t.Fatal(err)
	}
	var rock string
	_ = g.world.WithSnapshot(pilotID, false, func(s *catalog.SimStateSnapshot) { rock = s.ActiveSystem.Asteroids[0].ID })
	command(g, `{"type":"MINE","targetId":"`+rock+`"}`)
	if p := pilot(t, g); p.Order.Type != "MINE" {
		t.Fatal("not mining:", p.Order)
	}
	command(g, `{"type":"TEST_TOOL","tool":"`+sim.ToolCruiser+`"}`)
	if p := pilot(t, g); p.HullID != catalog.HullRampart || p.Order.Type != "IDLE" {
		t.Errorf("flying a %s with the order %s", p.HullID, p.Order.Type)
	}
	g.Save()
	disk.keep(g)
	if _, err := Open(42077, disk); err != nil {
		t.Error("the save cannot be opened:", err)
	}
}

func TestToolGrowsColoniesInEveryZone(t *testing.T) {
	g, err := Open(42077, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{sim.ToolEverything, sim.ToolJumps} {
		if err := g.world.UseTestTool(pilotID, tool); err != nil {
			t.Fatal(err)
		}
	}
	zones := map[catalog.SecurityZone]string{}
	_ = g.world.WithSnapshot(pilotID, true, func(s *catalog.SimStateSnapshot) {
		for _, star := range s.KnownStars {
			if star.ID != s.CurrentSystemID && zones[star.Security] == "" {
				zones[star.Security] = star.ID
			}
		}
	})
	if len(zones) < 3 {
		t.Fatalf("only %d zones on the map", len(zones))
	}
	for _, id := range zones {
		command(g, `{"type":"JUMP_SYSTEM","targetSystemId":"`+id+`"}`)
		g.Tick(0.1) // no longer, as drones may shoot
		var at string
		_ = g.world.WithSnapshot(pilotID, false, func(s *catalog.SimStateSnapshot) { at = s.CurrentSystemID })
		if at != id {
			t.Fatalf("in %s, not %s", at, id)
		}
		for range len(catalog.Town.Stages) {
			if err := g.world.UseTestTool(pilotID, sim.ToolColony); err != nil {
				t.Errorf("%s: %s", id, err.Message)
			}
		}
	}
}

func TestRaidTool(t *testing.T) {
	g, err := Open(42077, nil)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := func() (s catalog.SimStateSnapshot) {
		_ = g.world.WithSnapshot(pilotID, true, func(now *catalog.SimStateSnapshot) { s = *now })
		return s
	}
	use := func(tool string) *sim.CmdError { return g.world.UseTestTool(pilotID, tool) }
	if use(sim.ToolRaid) == nil {
		t.Error("a raid in the Core")
	}
	_ = use(sim.ToolEverything)
	_ = use(sim.ToolJumps)
	var there string
	for _, star := range snapshot().KnownStars {
		if star.Security == catalog.SecurityFrontier && star.HazardLevel == 1 {
			there = star.ID
			break
		}
	}
	command(g, `{"type":"JUMP_SYSTEM","targetSystemId":"`+there+`"}`)
	g.Tick(0.1)
	for _, want := range []bool{false, true} { // under way, then arrived
		if err := use(sim.ToolRaid); err != nil {
			t.Fatal(err)
		}
		for range 30 {
			g.Tick(0.1)
		}
		s := snapshot()
		if len(s.Raids.Raids) != 1 || s.Raids.Raids[0].Arrived != want || s.Raids.Raids[0].Free || s.Raids.Raids[0].OreAtRisk == 0 || s.CurrentSystemID != there {
			t.Fatalf("%+v", s.Raids)
		}
	}
	if use(sim.ToolRaid) == nil {
		t.Error("a second raid during the first")
	}
	if len(snapshot().ActiveSystem.Drones) == 0 {
		t.Error("no drones came")
	}
	_ = use(sim.ToolHour)
	if s := snapshot(); len(s.Raids.Reports) != 1 || s.Raids.Reports[0].Slower != 50 || s.Outposts[0].Raided.Slower != 50 {
		t.Errorf("%+v", s.Raids)
	}
	command(g, `{"type":"REPAIR_HOLDING","holdingId":"`+snapshot().Outposts[0].ID+`"}`)
	command(g, `{"type":"CLOSE_RAID_REPORTS"}`)
	if s := snapshot(); len(s.Raids.Reports) != 0 || s.Outposts[0].Raided.Slower != 0 {
		t.Errorf("%+v", s.Raids)
	}
}

func TestStoryTool(t *testing.T) {
	g, err := Open(42077, nil)
	if err != nil {
		t.Fatal(err)
	}
	stories := func() (now map[string]catalog.StoryView) {
		_ = g.world.WithSnapshot(pilotID, true, func(s *catalog.SimStateSnapshot) { now = maps.Clone(s.Stories) })
		return now
	}
	for range catalog.People.People {
		command(g, `{"type":"TEST_TOOL","tool":"story"}`)
	}
	for _, p := range catalog.People.People {
		if !stories()[p.ID].Unread {
			t.Error(p.ID, "has not written")
		}
	}
	g.TakeMessages()
	command(g, `{"type":"TEST_TOOL","tool":"story"}`)
	if !strings.Contains(strings.Join(g.TakeMessages(), ""), "cmd_error") {
		t.Error("a sixth message while all five wait")
	}
	command(g, `{"type":"ANSWER_STORY","person":"rook","chapter":0,"answer":1}`)
	command(g, `{"type":"TEST_TOOL","tool":"story"}`)
	if s := stories()["rook"]; len(s.Answers) != 1 || !s.Waiting {
		t.Errorf("%+v", s)
	}
}

// A server passes every command to Dispatch, which must not know this one.
func TestServerHasNoTestTools(t *testing.T) {
	g, err := Open(42077, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.world.Dispatch(pilotID, []byte(`{"type":"TEST_TOOL","tool":"everything"}`)); err == nil {
		t.Error("the server took a test tool")
	}
}

func TestSkyTools(t *testing.T) {
	g, err := Open(42077, nil)
	if err != nil {
		t.Fatal(err)
	}
	use := func(tool string) catalog.SkyView {
		t.Helper()
		g.TakeMessages()
		command(g, `{"type":"TEST_TOOL","tool":"`+tool+`"}`)
		if said := strings.Join(g.TakeMessages(), ""); strings.Contains(said, "cmd_error") {
			t.Fatal(tool, "was refused:", said)
		}
		var v catalog.SkyView
		_ = g.world.WithSnapshot(pilotID, true, func(now *catalog.SimStateSnapshot) { v = now.Sky })
		return v
	}
	if v := use(sim.ToolComet); v.Event == nil || v.Event.Kind != catalog.SkyComet || v.Event.Stop != 0 {
		t.Fatalf("no comet: %+v", v.Event)
	}
	if v := use(sim.ToolSkySkip); v.Event.Stop != 1 {
		t.Errorf("the comet is at stop %d", v.Event.Stop)
	}
	use(sim.ToolColony) // in the Core, where nothing is in danger
	if v := use(sim.ToolNova); v.Event == nil || v.Event.Kind != catalog.SkyNova || len(v.AtRisk) > 0 {
		t.Fatalf("no supernova: %+v", v.Event)
	}
	if v := use(sim.ToolSkyPart); !v.Event.Paid {
		t.Error("the part is not done")
	}
	use(sim.ToolSkySkip)
	if v := use(sim.ToolSkySkip); v.Event == nil || v.Event.Phase != catalog.SkyLight || v.Event.Left != catalog.SkySaved {
		t.Errorf("the star has not burst: %+v", v.Event)
	}
	if v := use(sim.ToolSkySkip); v.Event != nil || len(v.Chronicle) != 1 {
		t.Errorf("the event is not over: %+v", v)
	}
	if v := use(sim.ToolSkyTurn); v.Changes[0].Kind != catalog.SkyNebula {
		t.Errorf("gone without a warning: %+v", v.Changes)
	}
	if v := use(sim.ToolSkyTurn); v.Changes[0].Kind != catalog.SkyStar || v.Chronicle[0].End != catalog.SkyGathered {
		t.Errorf("still there: %+v", v)
	}
}

// What the crew and the captains say can be tried at once.
func TestLivesTools(t *testing.T) {
	g, err := Open(42077, nil)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := func() (s catalog.SimStateSnapshot) {
		_ = g.world.WithSnapshot(pilotID, true, func(now *catalog.SimStateSnapshot) { s = *now })
		return s
	}
	for _, tool := range []string{sim.ToolOldHands, sim.ToolWord, sim.ToolWord, sim.ToolWish} {
		g.TakeMessages()
		command(g, `{"type":"TEST_TOOL","tool":"`+tool+`"}`)
		if out := strings.Join(g.TakeMessages(), ""); strings.Contains(out, "cmd_error") {
			t.Fatal(tool, out)
		}
	}
	s := snapshot()
	if len(s.Captains) == 0 || len(s.Captains) < len(s.FleetShips) || len(s.Letters) < 2 || s.FleetUpkeep <= 0 {
		t.Fatalf("%d captains, %d ships, %d letters", len(s.Captains), len(s.FleetShips), len(s.Letters))
	}
	done := 0
	for _, m := range s.Crew.Members {
		if m.Skill < 3 || m.Wish == "" || len(m.Friends) == 0 {
			t.Errorf("%+v", m)
		}
		if m.WishDone {
			done++
		}
	}
	if done != 1 {
		t.Errorf("%d wishes came true", done)
	}
}
