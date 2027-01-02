package sim

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

// skyWorld is a world whose clock the test moves, with two pilots who know how to sell. again opens it anew.
type skyWorld struct {
	*World
	at    time.Time
	again func() *skyWorld
}

func newSkyWorld(t *testing.T) *skyWorld {
	t.Helper()
	open, at := storetest.New(t), time.Unix(1_800_000_000, 0)
	var make func(at time.Time) *skyWorld
	make = func(at time.Time) *skyWorld {
		w, err := NewWorld(42077, 20, open())
		if err != nil {
			t.Fatal(err)
		}
		s := &skyWorld{World: w, at: at}
		w.now = func() time.Time { return s.at }
		w.PlaceNPCs()
		s.again = func() *skyWorld {
			w.saveAll()
			w.WaitForSaves()
			return make(s.at)
		}
		return s
	}
	s := make(at)
	comesFrom(t, 0)
	for _, id := range []string{"worker", "issuer"} {
		js, err := s.RegisterNewPlayer(id, id)
		if err != nil {
			t.Fatal(err)
		}
		s.AcceptRules(id, catalog.Rules.ConductVersion)
		if err := s.store.CreatePlayer(t.Context(), store.PlayerRecord{ID: id, Callsign: id, CurrentSystemID: "core-0", StateJSON: js}); err != nil {
			t.Fatal(err)
		}
		s.players[id].MilestonesFlags["m1"] = true
	}
	return s
}

// comesFrom sets the share of comets that start in deep space, for one test.
func comesFrom(t *testing.T, deep float64) {
	was := catalog.Sky.Comet.DeepShare
	catalog.Sky.Comet.DeepShare = deep
	t.Cleanup(func() { catalog.Sky.Comet.DeepShare = was })
}

func (s *skyWorld) online(ids ...string) {
	for _, id := range ids {
		s.players[id].Online, s.players[id].Connections = true, 1
	}
}

// pass moves the clock on, with a look at the sky every hour.
func (s *skyWorld) pass(days float64) {
	for range int(days*24 + 0.5) {
		s.at = s.at.Add(time.Hour)
		s.stepSkyLocked()
	}
}

func (s *skyWorld) near(id string) *PlayerSession {
	ps, _ := away(s.World, id, s.sky.Now.sys())
	x, y := s.skySpotLocked()
	ps.Player.X, ps.Player.Y = x+150, y
	return ps
}

func TestEventsComeOneAtATimeAndEndByThemselves(t *testing.T) {
	s := newSkyWorld(t)
	s.pass(30)
	if s.sky.Number != 0 {
		t.Fatal("an event began with nobody there to see it")
	}
	s.online("worker")
	var ends []int64
	last, kinds, names, starts := int32(0), "", []string{}, []int64{}
	for range 120 * 24 {
		s.at = s.at.Add(time.Hour)
		s.stepSkyLocked()
		if e := s.sky.Now; e != nil && e.Number != last {
			last = e.Number
			kinds += string(e.Kind) + " "
			names, starts = append(names, e.Name), append(starts, e.StartMs)
			if n := len(ends); n > 0 && e.StartMs-ends[n-1] < 7*dayMs {
				t.Errorf("only %d hours of quiet", (e.StartMs-ends[n-1])/hourMs)
			}
		}
		if len(s.sky.Chronicle) > len(ends) {
			ends = append(ends, s.sky.Chronicle[0].AtMs)
		}
	}
	if !strings.HasPrefix(kinds, "comet comet nova comet ") || last > 6 {
		t.Errorf("in 120 days came %s", kinds)
	}
	if len(s.sky.Changes) != 0 || s.sky.Chronicle[0].End == catalog.SkyBroken {
		t.Errorf("events without pilots left something: %+v %+v", s.sky.Changes, s.sky.Chronicle)
	}
	// The comet that nobody opened came back once, about a month after it first came.
	if days := (starts[1] - starts[0]) / dayMs; names[1] != names[0] || names[3] == names[0] || days < 24 || days > 32 {
		t.Errorf("comets came as %v, the second after %d days", names, days)
	}
}

func TestChanceDecidesWhereACometShowsUp(t *testing.T) {
	s := newSkyWorld(t)
	comesFrom(t, 0.5)
	busy, deep := s.skyBusyLocked(), 0
	for range 60 {
		s.sky.Number++
		e := &skyEvent{Number: s.sky.Number, Kind: catalog.SkyComet}
		if !s.placeCometLocked(e) || len(e.Path) != 5 {
			t.Fatal("no path")
		}
		if e.Inward {
			deep++
		}
		for e.Stop = range e.Path {
			star, band := s.stars[e.sys()], catalog.Sky.Comet.StopsLY[e.reach()]
			if star.HazardLevel > catalog.Sky.Comet.StopHazard[e.reach()] || busy[star.ID] || star.HasCoreStation || star.DistanceLY < band[0]-1 || star.DistanceLY > band[1]+1 {
				t.Errorf("stop %d is %s, %.0f LY out with hazard %d", e.Stop+1, star.ID, star.DistanceLY, star.HazardLevel)
			}
		}
		e.Stop = 0
		if first := s.stars[e.sys()]; e.Inward != (first.DistanceLY > 200) || (whereabouts(first) == "safe space") == e.Inward {
			t.Errorf("starts %.0f LY out, in %s", first.DistanceLY, whereabouts(first))
		}
	}
	if deep < 15 || deep > 45 {
		t.Errorf("%d of 60 comets start in deep space", deep)
	}
}

func TestACometFromDeepSpaceHasItsBestHeartFirst(t *testing.T) {
	s := newSkyWorld(t)
	comesFrom(t, 1)
	s.online("worker")
	s.startSkyLocked(catalog.SkyComet)
	ps := s.players["worker"]
	s.workAtCometLocked(ps, 99)
	s.stepSkyLocked()
	if ps.Player.Cargo["neutronium"] != 1 || !s.skyViewLocked(ps).Event.Inward {
		t.Errorf("hold %v", ps.Player.Cargo)
	}
}

func TestHalfAPartEarnsHalf(t *testing.T) {
	s := newSkyWorld(t)
	s.online("worker")
	s.swelling(t)
	ps := s.players["worker"]
	had, data := ps.Player.Credits, catalog.Sky.Nova.Data
	check := func(points float64, credits int64, clues int) {
		t.Helper()
		s.helpSettlersLocked(ps, points)
		got := 0
		if credits > 0 {
			got = data
		}
		if ps.Player.Credits-had != credits || ps.Player.Cargo["data_precursor"] != got || len(ps.DeepNotes) != clues {
			t.Errorf("after %v more: %d cr, hold %v, %d clues", points, ps.Player.Credits-had, ps.Player.Cargo, len(ps.DeepNotes))
		}
	}
	check(14, 0, 0)
	check(1, catalog.Sky.Credits/2, 0)
	check(14, catalog.Sky.Credits/2, 0)
	check(1, catalog.Sky.Credits, 1)
	check(30, catalog.Sky.Credits, 1)
	// The ore goes by the piece: of three, one comes first.
	p := s.sky.Now.partOf("issuer")
	for _, c := range []struct {
		work float64
		ore  int
	}{{15, 1}, {30, 3}} {
		p.Work = c.work
		s.paySkyLocked(s.players["issuer"], "You have", "chronite", 3, 20)
		if s.players["issuer"].Player.Cargo["chronite"] != c.ore {
			t.Errorf("%v minutes earn %v", c.work, s.players["issuer"].Player.Cargo)
		}
	}
}

func TestPilotsOpenACometAndLeaveAFieldOfIce(t *testing.T) {
	s := newSkyWorld(t)
	s.online("worker", "issuer")
	if !s.startSkyLocked(catalog.SkyComet) {
		t.Fatal("no comet")
	}
	s.stepSkyLocked()
	e, site := s.sky.Now, s.sky.Now.sys()
	before := universe.HydrateStarSystem(s.stars[site], nil).Asteroids
	if v := s.skyViewLocked(s.players["worker"]); v.Event == nil || v.Event.Phase != catalog.SkyShell || len(v.Event.Path) != 5 || e.Need != 55 {
		t.Fatalf("the pilot sees %+v, with %v minutes to do", v.Event, e.Need)
	}

	// Mining its ice counts the time it took, and the ice comes back.
	ps := s.near("worker")
	inst := s.ensureSystem(site)
	ice := slices.IndexFunc(inst.State.Asteroids, func(a catalog.AsteroidNode) bool { return isCometIce(a.ID) })
	if ice < 0 {
		t.Fatal("the comet has no ice")
	}
	rate, units := s.computeStats(ps).MiningYieldPerSec, inst.State.Asteroids[ice].Amount
	s.mineAsteroidLocked(ps, inst, ice, units)
	if got, want := e.Parts["worker"].Work, float64(units)/rate/60; math.Abs(got-want) > 1e-6 || math.Abs(e.Done-want) > 1e-6 {
		t.Errorf("%d units counted for %v minutes, want %v", units, got, want)
	}
	count := func() (n int) {
		for _, a := range inst.State.Asteroids {
			if isCometIce(a.ID) {
				n++
			}
		}
		return n
	}
	if count() != catalog.Sky.Comet.Ice.Pieces-1 {
		t.Errorf("%d pieces of ice", count())
	}
	s.simTime += catalog.Sky.Comet.Ice.BackSec + 1
	s.stepSkyLocked()
	if count() != catalog.Sky.Comet.Ice.Pieces {
		t.Error("the ice did not come back")
	}

	// A shot at it counts as well, and stops there.
	had := e.Done
	x, y := s.skySpotLocked()
	dps := s.computeStats(ps).WeaponDPS
	inst.State.Projectiles = []catalog.ProjectileEntity{{OwnerID: "worker", FromPlayer: true, X: x - 200, Y: y, VX: 4000, Life: 1, Damage: dps * 60}}
	s.stepSystemProjectiles(inst, 0.05)
	if got := e.Done - had; math.Abs(got-catalog.Sky.Comet.GunShare) > 1e-6 || len(inst.State.Projectiles) != 0 {
		t.Errorf("a minute of fire counted for %v", got)
	}

	// The work outlives a restart, and then it breaks.
	worked := e.Parts["worker"].Work
	s = s.again()
	s.online("worker", "issuer")
	if e = s.sky.Now; e == nil || e.sys() != site || math.Abs(e.Parts["worker"].Work-worked) > 1e-6 {
		t.Fatalf("after a restart: %+v", e)
	}
	ps = s.near("worker")
	s.workAtCometLocked(ps, 40)
	s.workAtCometLocked(s.players["issuer"], 20)
	s.stepSkyLocked()
	if e.phase() != catalog.SkyHeart || ps.Player.Cargo["voidglass"] != 1 || ps.Player.Cargo["data_precursor"] == 0 || e.Parts["issuer"].Paid {
		t.Fatalf("phase %s, hold %v", e.phase(), ps.Player.Cargo)
	}
	s.workAtCometLocked(s.players["issuer"], 11)
	if !e.Parts["issuer"].Paid {
		t.Error("a latecomer got nothing from the open heart")
	}
	s.workAtCometLocked(ps, 60)
	if ps.Player.Cargo["voidglass"] != 1 {
		t.Error("paid twice")
	}
	s.pass(catalog.Sky.Comet.HeartHours/24 + 0.1)
	if s.sky.Now != nil || s.sky.Chronicle[0].End != catalog.SkyBroken || len(s.sky.Chronicle[0].Who) != 2 {
		t.Fatalf("%+v %+v", s.sky.Now, s.sky.Chronicle)
	}

	// The ice stays, also after a restart.
	total := func(belt []catalog.AsteroidNode, ore catalog.ResourceID) (n int) {
		for _, a := range belt {
			if a.ResourceID == ore {
				n += a.MaxAmount
			}
		}
		return n
	}
	for range 2 {
		belt := s.ensureSystem(site).State.Asteroids
		for _, ore := range []catalog.ResourceID{"deuterium", "helion3"} {
			if total(belt, ore) < max(total(before, ore)*3/2, 30) {
				t.Errorf("%d %s, and %d before", total(belt, ore), ore, total(before, ore))
			}
		}
		if slices.ContainsFunc(belt, func(a catalog.AsteroidNode) bool { return isCometIce(a.ID) }) {
			t.Error("ice of the comet stayed behind")
		}
		s = s.again()
	}
}

func TestTheHiveWantsACometFarFromHome(t *testing.T) {
	s := newSkyWorld(t)
	s.online("worker")
	s.startSkyLocked(catalog.SkyComet)
	waves := func() int {
		s.stepSkyLocked()
		ps, inst := s.near("worker"), s.ensureSystem(s.sky.Now.sys())
		inst.State.Drones = nil
		for range 100 {
			s.stepCometHiveLocked(inst, 1)
			ps.Player.Hull = 1e6
		}
		return len(inst.State.Drones)
	}
	if waves() != 0 {
		t.Error("drones came to a stop near home")
	}
	s.ageSkyLocked(int64(2 * catalog.Sky.Comet.StopHours * hourMs))
	if n := waves(); n == 0 || s.sky.Now.Stop != 2 {
		t.Fatalf("%d drones at stop %d", n, s.sky.Now.Stop+1)
	}
	inst := s.ensureSystem(s.sky.Now.sys())
	had := s.sky.Now.Done
	s.hitDroneLocked(inst, 0, "worker", catalog.WeaponRailgun, 1e6, 1, 1)
	if s.sky.Now.Done != had+catalog.Sky.Comet.KillMin {
		t.Error("a drone counted for nothing")
	}
	s.advanceSkyLocked()
	if slices.ContainsFunc(inst.State.Drones, func(d catalog.DroneEntity) bool { return d.CallID != "" }) {
		t.Error("drones stayed when the comet left")
	}
}

// swelling starts a supernova for the test.
func (s *skyWorld) swelling(t *testing.T) *skyEvent {
	t.Helper()
	s.online("worker", "issuer")
	if !s.startSkyLocked(catalog.SkyNova) || s.sky.Now.Kind != catalog.SkyNova {
		t.Fatal("no star bursts")
	}
	return s.sky.Now
}

func TestAStarNeverBurstsWhereAPlayerBuilt(t *testing.T) {
	s := newSkyWorld(t)
	sites := s.novaSitesLocked()
	if len(sites) < 20 {
		t.Fatalf("only %d stars can burst", len(sites))
	}
	s.players["worker"].Monuments = []catalog.SpaceMonument{{SystemID: sites[0]}}
	if slices.Contains(s.novaSitesLocked(), sites[0]) {
		t.Error("a star with a monument may burst")
	}
	for _, other := range s.starList {
		s.players["worker"].Monuments = append(s.players["worker"].Monuments, catalog.SpaceMonument{SystemID: other.ID})
	}
	if !s.startSkyLocked(catalog.SkyNova) || s.sky.Now.Kind != catalog.SkyComet {
		t.Error("without a place for a supernova, a comet must come")
	}
}

// besideAStar gives two pilots an outpost and a colony, and one of them a station, near a star that swells.
func besideAStar(t *testing.T) (s *skyWorld, e *skyEvent, station string) {
	s = newSkyWorld(t)
	e = s.swelling(t)
	return s, e, s.settleNear(t, s.stars[e.sys()])
}

// settleNear gives both pilots an outpost and a colony near a star, and a station.
func (s *skyWorld) settleNear(t *testing.T, star catalog.StarSystemDef) (station string) {
	t.Helper()
	var near []string
	s.starIndex.Near(star.X, star.Y, catalog.Sky.Nova.Blast.ReachLY, func(o catalog.StarSystemDef, _ float64) {
		if o.ID != star.ID && len(s.ensureSystem(o.ID).State.Planets) > 1 {
			near = append(near, o.ID)
		}
	})
	if len(near) == 0 {
		t.Fatal("no system near the star")
	}
	planets := s.ensureSystem(near[0]).State.Planets
	hex := 40
	for _, id := range []string{"worker", "issuer"} {
		s.players[id].Outposts = []catalog.OutpostState{
			{ID: id + "-far", PlanetID: "core-0-planet-0", PlanetName: "Home", SystemID: "core-0", Tier: catalog.OutpostTierOutpost},
			{ID: id + "-camp", PlanetID: planets[0].ID, PlanetName: planets[0].Name, SystemID: near[0], Tier: catalog.OutpostTierOutpost},
			{ID: id + "-town", PlanetID: planets[1].ID, PlanetName: planets[1].Name, SystemID: near[0], Tier: catalog.OutpostTierColony, Hex: &hex, Population: 5},
		}
		s.sharedStructures = append(s.sharedStructures, catalog.SharedModularStructure{ModularStructure: catalog.ModularStructure{ID: "st-" + id, Name: "Post " + id, SystemID: near[0]}, OwnerID: id})
	}
	s.findRisksLocked()
	return "st-"
}

func TestABurstSparesOnlyShieldedPlaces(t *testing.T) {
	s, e, station := besideAStar(t)
	s.online("worker", "issuer")
	s.players["issuer"].MilestonesFlags = map[string]bool{} // has sold nothing yet, and must still hear of it
	s.tellOfSkyLocked()
	for _, id := range []string{"worker", "issuer"} {
		v := s.skyViewLocked(s.players[id])
		if v.Event == nil || len(v.AtRisk) != 3 || len(unshielded(v.AtRisk)) != 3 {
			t.Fatalf("%s sees %+v", id, v)
		}
	}
	s.shieldAll(t, "worker")
	if v := s.skyViewLocked(s.players["worker"]); len(unshielded(v.AtRisk)) > 0 {
		t.Error("the shields don't show")
	}
	s.at = time.UnixMilli(e.nextMs() - 1000)
	s.stepSkyLocked()
	if len(s.players["issuer"].Outposts) != 3 {
		t.Fatal("something was lost before the burst")
	}
	s.at = s.at.Add(2 * time.Second)
	s.stepSkyLocked()
	if n := len(s.players["worker"].Outposts); n != 3 {
		t.Errorf("shielded places: %d of 3 stand", n)
	}
	if left := s.players["issuer"].Outposts; len(left) != 1 || left[0].SystemID != "core-0" {
		t.Errorf("unshielded places: %+v stand", left)
	}
	if lost := s.lostByLocked(s.players["issuer"]); len(lost) != 1 {
		t.Errorf("the colony can't be won back: %+v", lost)
	}
	for _, id := range []string{"worker", "issuer"} {
		h := s.holdingLocked(s.players[id], station+id)
		if hit := h.damage.Slower > 0; hit != (id == "issuer") {
			t.Errorf("the station of %s: %+v", id, h.damage)
		}
	}
	refused(t, s.World, "worker", fmt.Sprintf(`{"type":"SHIELD_PLACES","starId":"%s","ids":["worker-camp"],"most":5000}`, e.sys()), "INVALID_STATE")
}

// shieldAll pays for every place that a pilot has in danger.
func (s *skyWorld) shieldAll(t *testing.T, id string) {
	t.Helper()
	ps, cost := s.players[id], int64(0)
	var ids []string
	star := ""
	for _, r := range unshielded(s.skyPlay.risks[id]) {
		star, ids, cost = r.StarID, append(ids, `"`+r.ID+`"`), cost+r.Cost
	}
	ps.Player.Credits = cost + 7
	do(t, s.World, id, fmt.Sprintf(`{"type":"SHIELD_PLACES","starId":"%s","ids":[%s],"most":%d}`, star, strings.Join(ids, ","), cost))
	if ps.Player.Credits != 7 {
		t.Errorf("paid %d of %d", cost+7-ps.Player.Credits, cost)
	}
}

func TestEachPlaceHasItsOwnShield(t *testing.T) {
	s, e, _ := besideAStar(t)
	s.online("worker")
	ps, camp := s.players["worker"], int64(0)
	for _, r := range s.skyPlay.risks["worker"] {
		if r.Cost < 200 || r.Cost > 3000 {
			t.Errorf("%s costs %d", r.Name, r.Cost)
		}
		if r.ID == "worker-camp" {
			camp = r.Cost
		}
	}
	shield := func(most int64) string {
		return fmt.Sprintf(`{"type":"SHIELD_PLACES","starId":"%s","ids":["worker-camp","issuer-camp","worker-camp"],"most":%d}`, e.sys(), most)
	}
	ps.Player.Credits = camp - 1
	refused(t, s.World, "worker", shield(camp), "INSUFFICIENT_FUNDS")
	ps.Player.Credits = camp
	refused(t, s.World, "worker", shield(camp-1), "PRICE_CHANGED")
	do(t, s.World, "worker", shield(camp))
	if ps.Player.Credits != 0 {
		t.Errorf("%d cr left", ps.Player.Credits)
	}
	refused(t, s.World, "worker", shield(camp), "INVALID_STATE") // nobody pays twice
	s.at = time.UnixMilli(e.nextMs() + 1000)
	s.stepSkyLocked()
	if ps.outpost("worker-camp") == nil || ps.outpost("worker-town") != nil || s.players["issuer"].outpost("issuer-camp") != nil {
		t.Errorf("after the burst: %+v", ps.Outposts)
	}
}

func TestShieldsSurviveARestart(t *testing.T) {
	s, e, _ := besideAStar(t)
	s.online("worker")
	s.shieldAll(t, "worker")
	if len(s.again().sky.Shields[e.sys()]["worker"]) != 3 {
		t.Error("the shields are gone after a restart")
	}
}

func TestPhonesWarnOfABurst(t *testing.T) {
	s, _, _ := besideAStar(t)
	ps := s.players["worker"]
	notes := s.blastAheadLocked(ps)
	if len(notes) != 2 || notes[0].InSec >= notes[1].InSec || notes[1].BySec-notes[1].InSec < daySec-1 {
		t.Fatalf("notes: %+v", notes)
	}
	s.solo = true // as the star doesn't wait there either
	if solo := s.workOutAheadLocked(ps); !slices.ContainsFunc(solo, func(n catalog.AheadNote) bool { return n.Text == notes[1].Text }) {
		t.Errorf("a solo game says %+v", solo)
	}
	s.solo = false
	s.online("worker")
	s.shieldAll(t, "worker")
	if notes := s.blastAheadLocked(ps); len(notes) != 0 {
		t.Errorf("shielded, and still: %+v", notes)
	}
}

func TestSomeStarsBurstNearPlaces(t *testing.T) {
	s, e, _ := besideAStar(t)
	first := e.sys()
	hits := 0
	for range 40 {
		s.sky.Number++
		e := &skyEvent{Number: s.sky.Number, Kind: catalog.SkyNova}
		if !s.placeNovaLocked(e) {
			t.Fatal("no star")
		}
		if len(s.risksAtLocked(s.stars[e.sys()])) > 0 {
			hits++
		}
	}
	if hits < 10 || hits > 32 {
		t.Errorf("%d of 40 stars burst near a place such as %s", hits, first)
	}
}

func TestSettlersAreSavedAndFoundAColony(t *testing.T) {
	s := newSkyWorld(t)
	e := s.swelling(t)
	star := s.stars[e.sys()]
	ps := s.near("worker")
	if e.People != 20 {
		t.Fatalf("%d people for two pilots", e.People)
	}
	room := s.computeStats(ps).CargoCapacity
	do(t, s.World, "worker", `{"type":"TAKE_SETTLERS"}`)
	n := ps.Player.Settlers
	if n != min(10, int(room/3)) || e.People != 20-n || math.Abs(s.computeStats(ps).CargoCapacity-(room-float64(n)*3)) > 1e-6 {
		t.Fatalf("%d came aboard a hold of %v, %d stay", n, room, e.People)
	}
	refused(t, s.World, "worker", `{"type":"BUILD_MONUMENT","kind":"`+catalog.Monuments.Monuments[0].ID+`"}`, "FORBIDDEN")

	// A lost ship takes nobody with it.
	s.destroyPlayerShipLocked(ps, "a test")
	if ps.Player.Settlers != 0 || e.People != 20 {
		t.Fatalf("%d aboard and %d at the camp after the ship was lost", ps.Player.Settlers, e.People)
	}
	ps = s.near("worker")
	room = s.computeStats(ps).CargoCapacity
	ps.Player.Cargo = map[catalog.ResourceID]int{"food": int((room - 12) / catalog.Resources["food"].VolumePerUnit)}
	do(t, s.World, "worker", `{"type":"TAKE_SETTLERS"}`)
	if n = ps.Player.Settlers; n < 4 || n > 5 {
		t.Fatalf("%d came aboard with room for 4", n)
	}
	s = s.again()
	s.online("worker", "issuer")
	e, ps = s.sky.Now, s.players["worker"]
	if ps.Player.Settlers != n {
		t.Fatal("a restart lost the settlers")
	}
	dock := "station-cradle-exchange"
	ps.CurrentSystemID, ps.Player.JumpTransit, ps.Player.DockedStationID = catalog.CoreHomeSystemID, nil, &dock
	s.Step(0.05)
	if ps.Player.Settlers != 0 || e.Saved != float64(n)*3 {
		t.Fatalf("%d still aboard, %v points", ps.Player.Settlers, e.Saved)
	}

	// Supplies do the rest, and no more than that is taken.
	ps = s.near("worker")
	ps.Player.Cargo = map[catalog.ResourceID]int{"food": 30}
	do(t, s.World, "worker", `{"type":"GIVE_SUPPLIES","resourceId":"food"}`)
	if part := e.Parts["worker"]; part.Helped != 30 || !part.Paid || ps.Player.Cargo["food"] == 0 || ps.Player.Cargo["data_precursor"] == 0 || len(ps.DeepNotes) != 1 {
		t.Fatalf("%+v, hold %v, %d clues", part, ps.Player.Cargo, len(ps.DeepNotes))
	}
	refused(t, s.World, "worker", `{"type":"GIVE_SUPPLIES","resourceId":"food"}`, "INSUFFICIENT_ORE")

	// It bursts: nobody is lost, and its people found a colony.
	ps.Player.Hull = 5
	s.at = time.UnixMilli(e.nextMs())
	s.stepSkyLocked()
	if e.Left != catalog.SkySaved || ps.Player.JumpTransit == nil || ps.Player.Hull <= 0 || ps.Player.Cargo["food"] == 0 {
		t.Fatalf("left %q, transit %v, hull %v", e.Left, ps.Player.JumpTransit, ps.Player.Hull)
	}
	check := func() {
		t.Helper()
		if _, in := s.landmarks.Clouded[star.ID]; !in {
			t.Error("there is no nebula")
		}
		at := slices.IndexFunc(s.sky.Changes, func(c catalog.SkyChange) bool { return c.Kind == catalog.SkyColony })
		if at < 0 {
			t.Fatal("there is no colony")
		}
		c := s.sky.Changes[at]
		s.ensureSystem(c.SystemID)
		op := s.colonyThereLocked(c.SystemID)
		if op == nil || s.npcColonyNameLocked(op) != "New "+star.Name || s.towns[op.ID].Founders[0].By[0].Name != "worker" {
			t.Errorf("the colony is %+v", op)
		}
		if !slices.ContainsFunc(s.settledLocked(), func(l catalog.SettledSystem) bool { return l.SystemID == c.SystemID }) {
			t.Error("the map does not show the colony")
		}
	}
	check()
	s = s.again()
	check()
	if marks := universe.LandmarksOf(42077); len(marks.Nebulae) == len(s.landmarks.Nebulae) {
		t.Error("the landmarks of the seed were changed, which every world shares")
	}
}

func TestMeasuringAStarLeavesABlackHole(t *testing.T) {
	s := newSkyWorld(t)
	known := len(s.deepLocked().list)
	veins := map[string]bool{}
	for _, v := range s.deepLocked().list {
		veins[v.vein.ID] = true
	}
	e := s.swelling(t)
	star := s.stars[e.sys()]
	ps, inst := s.near("worker"), s.ensureSystem(e.sys())
	inst.State.Drones = nil
	scale := universe.SystemScale(star)
	ps.Player.X, ps.Player.Y = 3000*scale, 0
	refused(t, s.World, "worker", `{"type":"PLACE_PROBE"}`, "OUT_OF_RANGE")
	for i, ring := range catalog.Sky.Nova.Rings {
		ps.Player.X = (ring.From + ring.To) / 2 * scale
		ps.Player.Hull, ps.Player.Shield = s.computeStats(ps).MaxHull, 0
		do(t, s.World, "worker", `{"type":"PLACE_PROBE"}`)
		before := ps.Player.Hull
		for range int(catalog.Sky.Nova.ProbeSec*10) + 1 {
			s.stepSwellingLocked(inst, 0.1)
		}
		if e.Measured != float64(i+1)*10 {
			t.Fatalf("%v points after ring %d", e.Measured, i+1)
		}
		if hot := ps.Player.Hull < before; hot != (i == 2) || ps.Player.Hull < before/2 {
			t.Errorf("ring %d left %v of %v hull", i+1, ps.Player.Hull, before)
		}
		refused(t, s.World, "worker", `{"type":"PLACE_PROBE"}`, "INVALID_STATE")
	}
	if !e.Parts["worker"].Paid {
		t.Error("three probes are a full part")
	}
	s.at = time.UnixMilli(e.nextMs())
	s.stepSkyLocked()
	if e.Left != catalog.SkySeen || s.landmarks.Sites[star.ID] != catalog.LandmarkBlackHole || s.landmarkViewLocked(star.ID).Kind != catalog.LandmarkBlackHole {
		t.Fatalf("left %q", e.Left)
	}
	now := map[string]bool{}
	for _, v := range s.deepLocked().list {
		now[v.vein.ID] = true
	}
	for id := range veins {
		if !now[id] {
			t.Errorf("the vein %s is gone", id)
		}
	}
	if len(now) < known {
		t.Error("fewer veins than before")
	}
	s.pass(catalog.Sky.Nova.LightDays + 0.1)
	if s.sky.Now != nil || s.sky.Chronicle[0].End != catalog.SkySeen {
		t.Errorf("%+v", s.sky.Chronicle)
	}
}

func TestEventsForgetADeletedPilot(t *testing.T) {
	s := newSkyWorld(t)
	s.online("worker", "issuer")
	s.startSkyLocked(catalog.SkyComet)
	s.workAtCometLocked(s.players["worker"], 99)
	s.stepSkyLocked()
	s.pass(1.1)
	s.at = time.UnixMilli(s.sky.NextAt)
	s.stepSkyLocked()
	s.sky.Now.partOf("worker").Helped = 3
	if d := s.deedsLocked("worker"); len(d) != 2 {
		t.Errorf("an export names %v", d)
	}
	go func() { // the deletion waits for a step
		for range 100 {
			time.Sleep(20 * time.Millisecond)
			s.Step(0.05)
		}
	}()
	if err := s.DeletePlayer(t.Context(), "worker", "worker"); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if left := fmt.Sprintf("%+v %+v", s.sky.Chronicle, s.sky.Now.Parts); strings.Contains(left, "worker") {
		t.Error(left)
	}
}

func TestTheOperatorRunsEvents(t *testing.T) {
	s := newSkyWorld(t)
	try := func(do, kind, want string) {
		t.Helper()
		said, err := s.ControlSky(do, kind)
		if err != nil {
			said = err.Error()
		}
		if !strings.Contains(said, want) {
			t.Errorf("%s %s said %q", do, kind, said)
		}
	}
	try(SkyStart, "moon", "start a comet or a nova")
	try(SkyStart, "comet", "comet")
	try(SkyStart, "nova", "still going on")
	try(SkyStop, "", "Stopped")
	try(SkyPause, "", "sky resume")
	s.online("worker")
	s.pass(60)
	if s.sky.Now != nil {
		t.Error("an event came while they are paused")
	}
	try(SkyResume, "", "next one")
	s.pass(1)
	if s.sky.Now == nil {
		t.Error("no event came after that")
	}
}
