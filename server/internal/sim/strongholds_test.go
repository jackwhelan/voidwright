package sim

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

// atStronghold puts a tough pilot beside a stronghold.
func atStronghold(w *World, id string, h *stronghold) *PlayerSession {
	ps, _ := away(w, id, h.SystemID)
	ps.Player.X, ps.Player.Y = h.X+450, h.Y
	return ps
}

// besiege is how a cruiser fights here: it circles, shoots at drones while there are many, and otherwise at an open part, each until it is
// gone.
func besiege(t *testing.T, w *World, ps *PlayerSession, inst *SystemInstance) {
	t.Helper()
	p := &ps.Player
	var target *catalog.DroneEntity
	// Those that hit hardest from afar first, then whatever is near.
	first := map[string]float64{"marksman": 2000, "sentinel": 1000, "mender": 500}
	worth := func(d *catalog.DroneEntity) float64 { return math.Hypot(d.X-p.X, d.Y-p.Y) - first[d.Variant] }
	crew, parts, way := 0, 0, 0.7
	for _, d := range inst.State.Drones {
		if d.Beam != nil && d.Beam.SecLeft > 0 && catalog.DroneTypes[d.Variant].Fixed {
			way = -0.7 // out of its path
		}
		if d.Beam != nil && d.Beam.SecLeft > 0 && d.Beam.SecLeft < 0.5 {
			do(t, w, ps.ID, `{"type":"BRACE"}`)
		}
		if !catalog.DroneTypes[d.Variant].Fixed {
			crew++
		} else if !d.Covered {
			parts++
		}
	}
	for i := range inst.State.Drones {
		d := &inst.State.Drones[i]
		if catalog.DroneTypes[d.Variant].Fixed != (crew > 2 || parts == 0) && !d.Covered && (target == nil || worth(d) < worth(target)) {
			target = d
		}
		if d.Sealed && flyingCapital(ps) { // what only this ship can do
			target = d
			break
		}
		if p.Aim != nil && p.Aim.TargetID == d.ID {
			target = d
			break
		}
	}
	if target == nil {
		return
	}
	dx, dy := target.X-p.X, target.Y-p.Y
	dist := math.Hypot(dx, dy)
	in := clamp((dist-380)/150, -1, 1)
	do(t, w, ps.ID, fmt.Sprintf(`{"type":"MANUAL_THRUST","x":%f,"y":%f}`, dx/dist*in-dy/dist*way, dy/dist*in+dx/dist*way))
	do(t, w, ps.ID, fmt.Sprintf(`{"type":"AIM","angle":%f,"firing":%t,"targetId":"%s"}`, math.Atan2(dy, dx), p.WeaponHeat < 0.9, target.ID))
}

// siegeTime is how long a fleet takes to beat a stronghold, or limit, and the damage each ship takes in a minute.
func siegeTime(t *testing.T, level int, solo bool, limit float64, fleet ...catalog.HullID) (sec, hurt float64) {
	t.Helper()
	w := newContractWorld(t)
	w.solo = solo
	h := w.strongholds[level-1]
	inst := w.ensureSystem(h.SystemID)
	inst.State.Derelicts = nil
	guns := []string{"railgun", "weapon", "autocannon", "railgun"}
	var pilots []*scriptedPilot
	for i, chassis := range fleet {
		id := fmt.Sprintf("pilot-%d", i)
		_, _ = w.RegisterNewPlayer(id, id)
		ps := atStronghold(w, id, h)
		if catalog.Hulls[chassis].Heavy {
			tool := map[catalog.HullID]string{catalog.HullMonolith: ToolMonolith, catalog.HullHaven: ToolHaven, catalog.HullLeviathan: ToolLeviathan}[chassis]
			if err := w.UseTestTool(id, cmp.Or(tool, ToolCruiser)); err != nil {
				t.Fatal(err)
			}
			if n := catalog.Hulls[chassis].Mounts; n > 2 { // armed for the job
				ps.Player.Flown().Mounts = repeat("railgun_h", n)
			}
			ps.Player.X, ps.Player.Y = h.X+450, h.Y+float64(i)*60
			pilots = append(pilots, &scriptedPilot{ps: ps})
			continue
		}
		pilots = append(pilots, armed(w, ps, chassis, repeat(guns[i%len(guns)]+"_t3", catalog.Hulls[chassis].Mounts)))
	}
	w.openStrongholdLocked(h)
	beaten := *h // keeps the damage map
	for ; sec < limit && h.State == catalog.StrongholdFight; sec += 0.05 {
		before := 0.0
		for _, s := range pilots {
			if isHeavy(&s.ps.Player) {
				s.ps.Player.Hull = math.Max(s.ps.Player.Hull, 1e5) // never dies
				besiege(t, w, s.ps, inst)
			} else {
				s.act(t, w, inst, sec)
			}
			before += vitality(s.ps)
		}
		w.Step(0.05)
		for _, s := range pilots {
			before -= vitality(s.ps)
		}
		hurt += math.Max(0, before)
	}
	if len(fleet) > 1 {
		shares, rewards := beaten.shares()
		for i, s := range pilots {
			t.Logf("%s: %.0f%% of %.1f rewards", fleet[i], shares[s.ps.ID]*100, rewards)
		}
	}
	return sec, hurt / float64(len(fleet)) / (sec / 60)
}

// destroyParts destroys every part that stands open, and returns how many there were.
func destroyParts(w *World, h *stronghold, by string) (n int) {
	inst := w.ensureSystem(h.SystemID)
	for {
		i := slices.IndexFunc(inst.State.Drones, func(d catalog.DroneEntity) bool {
			return d.CallID == h.ID && catalog.DroneTypes[d.Variant].Fixed && !d.Covered
		})
		if i < 0 {
			return n
		}
		w.hitDroneLocked(inst, i, by, catalog.WeaponRailgun, 1e7, 1, 1)
		n++
	}
}

func known(w *World, ps *PlayerSession, h *stronghold) *catalog.Stronghold {
	for _, v := range w.strongholdsKnownLocked(ps) {
		if v.ID == h.ID {
			return &v
		}
	}
	return nil
}

func TestThreeStrongholdsFartherAndStronger(t *testing.T) {
	w := newContractWorld(t)
	if len(w.strongholds) != 3 {
		t.Fatalf("%d strongholds", len(w.strongholds))
	}
	looks := map[string]bool{}
	for i, h := range w.strongholds {
		level, star := h.level(), w.stars[h.SystemID]
		looks[level.Look] = true
		if w.landmarks.Sites[h.SystemID] != "" {
			t.Errorf("stronghold %d is at a landmark", h.Level)
		}
		if ly := math.Hypot(star.X, star.Y); h.Level != i+1 || star.HazardLevel != level.Hazard || ly < level.MinLY || ly > level.MaxLY {
			t.Errorf("stronghold %d is at %.0f LY, hazard %d", h.Level, ly, star.HazardLevel)
		}
		for _, pl := range w.ensureSystem(h.SystemID).State.Planets {
			if d := math.Hypot(h.X, h.Y) - pl.OrbitRadius; d < catalog.Encounters.Stronghold.Outside-1 {
				t.Errorf("a planet passes %.0f from stronghold %d", d, h.Level)
			}
		}
	}
	if len(looks) != 3 {
		t.Errorf("looks: %v", looks)
	}
}

func TestRaidsLeaveClues(t *testing.T) {
	w, ps, _ := raided(t)
	d := catalog.Encounters.Stronghold
	if len(w.strongholdsKnownLocked(ps)) != 0 {
		t.Fatal("strongholds are known from the start")
	}
	for clue := 1; clue <= d.Clues; clue++ {
		nextRaid(t, w, ps)
		all := w.strongholdsKnownLocked(ps)
		if len(all) != 1 || all[0].Clues != clue {
			t.Fatalf("after %d raids: %+v", clue, all)
		}
		v := all[0]
		h := w.strongholds[v.Level-1]
		if clue == d.Clues {
			if v.SystemID != h.SystemID || v.RadiusLY != 0 || v.X != h.X {
				t.Fatalf("not found: %+v", v)
			}
			continue
		}
		if v.SystemID != "" || v.X != 0 || v.Y != 0 || v.RadiusLY != d.ClueLY[clue-1] {
			t.Fatalf("clue %d gives too much away: %+v", clue, v)
		}
		if off := math.Hypot(v.MapX-h.MapX, v.MapY-h.MapY); off > v.RadiusLY || off == 0 {
			t.Fatalf("it is %.1f LY from the middle of a circle of %.0f", off, v.RadiusLY)
		}
	}
	// Beating every wave is worth two.
	other := w.players["issuer"]
	r := &raid{SystemID: ps.CurrentSystemID, Hazard: 1}
	r.Cleared = len(r.level().Waves)
	w.clueFromRaidLocked(other, r)
	if got := w.strongholdsKnownLocked(other); len(got) != 1 || got[0].Clues != 2 {
		t.Fatalf("%+v", got)
	}
}

func TestStrongholdIsFoundByPingAndCallsEveryone(t *testing.T) {
	w := newContractWorld(t)
	d, h := catalog.Encounters.Stronghold, w.strongholds[0]
	star := w.stars[h.SystemID]
	other := w.players["issuer"]
	other.Online = true
	w.scanForStrongholdsLocked(other, w.stars["core-0"], math.Hypot(star.X, star.Y)-1)
	if known(w, other, h) != nil {
		t.Fatal("a ping found a stronghold out of range")
	}
	w.scanForStrongholdsLocked(other, star, 1)
	if v := known(w, other, h); v == nil || v.SystemID != h.SystemID {
		t.Fatalf("a ping did not find it: %+v", v)
	}
	delete(other.HiveClues, h.ID)

	ps := atStronghold(w, "worker", h)
	ps.Player.X = h.X + d.WakeRange + 100
	refuse(t, w, "worker", `{"type":"ATTACK_STRONGHOLD"}`)
	ps.Player.X = h.X + 400
	do(t, w, "worker", `{"type":"ATTACK_STRONGHOLD"}`)
	refuse(t, w, "worker", `{"type":"ATTACK_STRONGHOLD"}`)
	if v := known(w, other, h); h.SecLeft != d.GatherSec || v == nil || v.State != catalog.StrongholdWaking || !other.Charted[h.SystemID] {
		t.Fatalf("an attack must call every pilot online, and give them time: %+v", v)
	}
	steps(w, d.GatherSec-5)
	if h.State != catalog.StrongholdWaking {
		t.Fatal("the fight began before pilots could gather")
	}
	steps(w, 7)
	if h.State != catalog.StrongholdFight || h.Phase != 1 || h.Left != len(h.level().PylonAt) {
		t.Fatalf("the fight did not begin: %+v", h.Stronghold)
	}
}

func TestStrongholdFallsInThreePhases(t *testing.T) {
	open := storetest.New(t)
	st := open()
	w, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Unix(1_800_000_000, 0)
	w.now = func() time.Time { return at }
	for _, id := range []string{"worker", "issuer"} {
		js, _ := w.RegisterNewPlayer(id, id)
		_ = st.CreatePlayer(t.Context(), store.PlayerRecord{ID: id, Callsign: id, CurrentSystemID: "core-0", StateJSON: js, UpdatedAtMs: 1})
	}
	d, h := catalog.Encounters.Stronghold, w.strongholds[0]
	level := h.level()
	helper, idle := atStronghold(w, "worker", h), atStronghold(w, "issuer", h)
	inst := w.ensureSystem(h.SystemID)
	w.openStrongholdLocked(h)
	// Covered parts can't be hurt.
	for i := range inst.State.Drones {
		if dr := &inst.State.Drones[i]; dr.Covered {
			was := dr.Hull + dr.Shield
			w.hitDroneLocked(inst, i, helper.ID, catalog.WeaponRailgun, 1e7, 1, 1)
			if dr.Hull+dr.Shield != was {
				t.Fatalf("a covered %s was hurt", dr.Variant)
			}
		}
	}
	wrecks, paid := len(inst.State.Wrecks), helper.Player.Credits
	for phase, want := range []int{len(h.level().PylonAt), len(h.level().HangarAt)} {
		steps(w, 1)
		if h.Phase != phase+1 || h.Left != want {
			t.Fatalf("phase %d with %d left, want phase %d with %d", h.Phase, h.Left, phase+1, want)
		}
		if n := destroyParts(w, h, helper.ID); n != want {
			t.Fatalf("%d parts were open in phase %d, want %d", n, phase+1, want)
		}
	}
	steps(w, 6)
	if h.Phase != 3 || h.Hull <= 0 || h.Hull >= 0.7 {
		t.Fatalf("phase %d at %.2f hull", h.Phase, h.Hull)
	}
	if !slices.ContainsFunc(inst.State.Drones, func(dr catalog.DroneEntity) bool {
		return dr.CallID == h.ID && dr.Launched && !catalog.DroneTypes[dr.Variant].Fixed
	}) {
		t.Fatal("it launched no drones")
	}
	// More pilots than it is built for make the heart stronger, once each.
	i := slices.IndexFunc(inst.State.Drones, func(dr catalog.DroneEntity) bool { return dr.Variant == catalog.DroneHeart })
	was := inst.State.Drones[i].MaxHull
	for i := range int(level.Pilots) + 1 {
		h.damage[fmt.Sprint(i)] = h.DamageNeed
	}
	steps(w, 1)
	i = slices.IndexFunc(inst.State.Drones, func(dr catalog.DroneEntity) bool { return dr.Variant == catalog.DroneHeart })
	if got := inst.State.Drones[i].MaxHull; got <= was*(1+1.5*d.Growth) || got > was*(1+2.5*d.Growth) {
		t.Fatalf("its heart went from %.0f to %.0f for two pilots more", was, got)
	}
	if len(inst.State.Wrecks) != wrecks || helper.Player.Credits != paid {
		t.Fatal("its parts are worth something by themselves")
	}

	credits, idleCredits, place, id := helper.Player.Credits, idle.Player.Credits, h.SystemID, h.ID
	destroyParts(w, h, helper.ID)
	steps(w, 2)
	goods := helper.Warehouses["core-0"]
	if helper.Player.Credits < credits+level.Credits || goods[catalog.ResourceHiveCore] != level.Cores || goods[catalog.ResourceRelic] != level.Relics {
		t.Fatalf("helper was not paid: %d credits, %v", helper.Player.Credits, goods)
	}
	if idle.Player.Credits != idleCredits || idle.Raids.Peace != 0 || len(idle.Warehouses["core-0"]) != 0 {
		t.Fatal("a pilot who did nothing was rewarded")
	}
	if helper.Raids.Peace <= 0 || w.raidsViewLocked(helper).PeaceHours != int(d.PeaceHours) {
		t.Fatalf("no time without raids: %v", helper.Raids.Peace)
	}
	if h.SystemID == place || w.strongholdInLocked(place) != nil || helper.HiveClues[id] != 0 || slices.ContainsFunc(inst.State.Drones, func(dr catalog.DroneEntity) bool { return dr.CallID == id }) {
		t.Fatal("the stronghold did not leave")
	}
	if v := known(w, helper, w.strongholds[1]); v == nil || v.SystemID != w.strongholds[1].SystemID || known(w, idle, w.strongholds[1]) != nil {
		t.Fatal("beating one must show its helpers the next")
	}

	// A restart remembers that it is gone, and it returns on time somewhere else.
	w.savePlayerLocked(t.Context(), helper)
	w.WaitForSaves()
	w, err = NewWorld(42077, 20, open())
	if err != nil {
		t.Fatal(err)
	}
	w.now = func() time.Time { return at }
	back := w.strongholds[0]
	if back.State != catalog.StrongholdReturning || back.SystemID != h.SystemID || back.number != 1 {
		t.Fatalf("after a restart: %+v", back.Stronghold)
	}
	if ps := w.players["worker"]; ps.Raids.Peace <= 0 || known(w, ps, w.strongholds[1]) == nil {
		t.Fatalf("after a restart the pilot has %v seconds without raids and knows %v", ps.Raids.Peace, ps.HiveClues)
	}
	at = at.Add(time.Duration(d.ReturnHours*float64(time.Hour)) - time.Minute)
	w.stepStrongholdsElsewhereLocked(1)
	if w.strongholds[0].State != catalog.StrongholdReturning {
		t.Fatal("it returned early")
	}
	at = at.Add(2 * time.Minute)
	w.stepStrongholdsElsewhereLocked(1)
	if w.strongholds[0].State != catalog.StrongholdQuiet || w.strongholds[0].ID == id {
		t.Fatal("it did not return as a new one")
	}
}

// The pylons of the far one have shields that only a capital ship breaks. After that everyone can hurt them.
func TestTheFarStrongholdNeedsACapitalShip(t *testing.T) {
	w := newContractWorld(t)
	for _, h := range w.strongholds[:2] {
		if h.level().Seal != 0 {
			t.Fatalf("stronghold %d needs a capital ship too", h.Level)
		}
	}
	h := w.strongholds[2]
	small, big := atStronghold(w, "worker", h), atStronghold(w, "issuer", h)
	inst := w.ensureSystem(h.SystemID)
	heard := len(small.Events)
	w.openStrongholdLocked(h)
	if got := small.Events[:len(small.Events)-heard]; len(got) != 1 || !strings.Contains(got[0].Message, "No capital ship is here") {
		t.Fatalf("pilots were not told: %+v", got)
	}
	pylon := &inst.State.Drones[slices.IndexFunc(inst.State.Drones, func(d catalog.DroneEntity) bool { return d.Variant == catalog.DronePylon })]
	hit := func(ps *PlayerSession, amount float64) {
		t.Helper()
		i := slices.IndexFunc(inst.State.Drones, func(d catalog.DroneEntity) bool { return d.ID == pylon.ID })
		w.hitDroneLocked(inst, i, ps.ID, catalog.WeaponRailgun, amount, 1, 1)
	}
	for _, hull := range []catalog.HullID{catalog.HullAegis, catalog.HullRampart} {
		small.Player.HullID = hull
		hit(small, 1e7)
		if pylon.Shield != h.level().Seal || pylon.Hull != pylon.MaxHull || h.damage[small.ID] != 0 {
			t.Fatalf("a %s hurt a shielded pylon: %+v", hull, pylon)
		}
		if small.Player.X, small.Player.Y = pylon.X+100, pylon.Y; w.returnTargetLocked(small, inst, 2000) != nil {
			t.Fatalf("the guns of a %s look for a pylon they can't hurt", hull)
		}
	}
	// Turrets and patrols belong to nobody in a capital ship.
	damageDrone(inst.State.Drones, pylon, 1e7, 1, 1, 1)
	if pylon.Shield != h.level().Seal {
		t.Fatal("a turret broke the shield")
	}
	for _, hull := range []catalog.HullID{catalog.HullMonolith, catalog.HullHaven, catalog.HullLeviathan} {
		big.Player.HullID = hull
		pylon.Hull, pylon.Shield, pylon.Sealed = pylon.MaxHull, h.level().Seal, true
		hit(big, 1000)
		if pylon.Shield != h.level().Seal-1000 || !pylon.Sealed {
			t.Fatalf("a %s left the shield at %.0f", hull, pylon.Shield)
		}
		hit(small, 1e7)
		if pylon.Shield != h.level().Seal-1000 {
			t.Fatal("a small ship hurt a damaged shield")
		}
		hit(big, 1e4)
		if pylon.Sealed || pylon.Shield != 0 {
			t.Fatalf("a %s did not break the shield: %+v", hull, pylon)
		}
	}
	was := pylon.Hull
	if hit(small, 1000); pylon.Hull >= was || h.damage[small.ID] == 0 {
		t.Fatal("a small ship can't hurt a pylon whose shield is gone")
	}
}

// On a shared server more drones come for one pilot alone at the far stronghold, unless they fly a Leviathan.
func TestTheFarStrongholdIsHarderAloneOnline(t *testing.T) {
	w := newContractWorld(t)
	h := w.strongholds[2]
	big, friend := atStronghold(w, "issuer", h), atStronghold(w, "worker", h)
	inst := w.ensureSystem(h.SystemID)
	big.Player.HullID, friend.Player.HullID = catalog.HullMonolith, catalog.HullAegis
	big.FleetShips = slices.Repeat([]catalog.AutomatedShip{{ID: "e", Role: catalog.RoleEscort, State: fleetWing, TargetSystemID: h.SystemID}}, 6)
	w.openStrongholdLocked(h)
	h.damage[big.ID] = 1e5
	launched := func() (n int) { // around it, when as many have come as may
		for range 8 {
			h.launchIn = 0
			w.stepStrongholdLocked(inst, 1)
		}
		for _, d := range inst.State.Drones {
			if d.CallID == h.ID && !catalog.DroneTypes[d.Variant].Fixed {
				n++
			}
		}
		inst.State.Drones = slices.DeleteFunc(inst.State.Drones, func(d catalog.DroneEntity) bool { return !catalog.DroneTypes[d.Variant].Fixed })
		return n
	}
	w.stepStrongholdLocked(inst, 0.05)
	if h.Alone {
		t.Error("a friend has no time to do something")
	}
	h.launches = 2
	check := func(what string, alone bool) {
		t.Helper()
		if got, want := launched(), map[bool]int{false: 5, true: 8}[alone]; got != want || h.Alone != alone {
			t.Errorf("%s: %d drones, alone %v", what, got, h.Alone)
		}
	}
	check("a friend who does nothing", true)
	w.solo = true
	check("solo", false)
	w.solo = false
	big.Player.HullID = catalog.HullLeviathan
	check("a Leviathan", false)
	big.Player.HullID = catalog.HullHaven
	check("a Haven", true)
	h.damage[friend.ID] = 100
	check("a friend who fights", false)
	h.damage[friend.ID], h.soaked[friend.ID] = 0, 1e4
	check("a friend who is only shot at", true)
	h.damage[friend.ID], h.soaked[friend.ID] = 100, 0
	friend.CurrentSystemID = "core-0"
	check("a friend who left after doing little", true)
	h.damage[friend.ID] = h.DamageNeed
	check("a friend who did their part and lost their ship", false)
}

func TestStrongholdRewardsAreSharedByDamage(t *testing.T) {
	d := catalog.Encounters.Stronghold
	for _, tc := range []struct {
		name    string
		damage  []float64 // the first two are pilots, and the rest add up as others would
		rewards float64
		first   float64 // share
	}{
		{"alone", []float64{150_000}, 1, 1},
		{"two who did the same", []float64{80_000, 80_000}, 2, 0.5},
		{"one who did most of it", []float64{120_000, 40_000}, 2, 0.15 + 0.7*0.75},
		{"a second account that does the least it can", []float64{150_000, 3000}, 1.15, 0.15 + 0.7*150/153},
		{"one who did too little", []float64{150_000, 2999}, 1, 1},
	} {
		w := newContractWorld(t)
		h := w.strongholds[0]
		level := h.level()
		var pilots []*PlayerSession
		paid := 0.0
		cores, relics := 0, 0
		for i, dealt := range tc.damage {
			ps := atStronghold(w, []string{"worker", "issuer"}[i], h)
			h.damage[ps.ID] = dealt
			pilots, paid = append(pilots, ps), paid-float64(ps.Player.Credits)
		}
		if got := known(w, pilots[0], h); got != nil {
			t.Fatal("known too early")
		}
		w.findStrongholdLocked(pilots[0], h)
		if got := known(w, pilots[0], h).Share; math.Abs(got-tc.first) > 0.006 {
			t.Errorf("%s: the screen says %.2f", tc.name, got)
		}
		before := pilots[0].Player.Credits
		w.beatStrongholdLocked(h)
		for _, ps := range pilots {
			paid += float64(ps.Player.Credits)
			cores += ps.Warehouses["core-0"][catalog.ResourceHiveCore]
			relics += ps.Warehouses["core-0"][catalog.ResourceRelic]
		}
		if want := float64(level.Credits) * tc.rewards; math.Abs(paid-want) > 1 {
			t.Errorf("%s: %.0f credits in all, want %.0f", tc.name, paid, want)
		}
		if want := float64(level.Credits) * tc.rewards * tc.first; math.Abs(float64(pilots[0].Player.Credits-before)-want) > 1 {
			t.Errorf("%s: the first gets %d, want %.0f", tc.name, pilots[0].Player.Credits-before, want)
		}
		if cores != int(math.Round(float64(level.Cores)*tc.rewards)) || relics != int(math.Round(float64(level.Relics)*tc.rewards)) {
			t.Errorf("%s: %d cores and %d relics in all", tc.name, cores, relics)
		}
		for i, ps := range pilots {
			if got := ps.Raids.Peace == d.PeaceHours*3600; got != (tc.damage[i] >= h.DamageNeed) {
				t.Errorf("%s: pilot %d has peace: %v", tc.name, i, got)
			}
		}
	}
	// A ship that repairs its guests earns the fixed part without a shot, and only for guests who fight.
	w := newContractWorld(t)
	h := w.strongholds[0]
	fighter, captain := atStronghold(w, "worker", h), atStronghold(w, "issuer", h)
	if err := w.UseTestTool(captain.ID, ToolHaven); err != nil {
		t.Fatal(err)
	}
	captain.Player.X, captain.Player.Y = h.X+5000, h.Y
	w.openStrongholdLocked(h)
	at := aboardPrefix + captain.ID
	fighter.Player.DockedStationID = &at
	repair := func() {
		for h.mended[captain.ID] < h.DamageNeed {
			was := h.mended[captain.ID]
			fighter.Player.Hull = 1
			if w.rideLocked(fighter, 1); h.mended[captain.ID] == was {
				return
			}
		}
	}
	if repair(); h.mended[captain.ID] != 0 {
		t.Fatal("repairs of a pilot who does not fight count")
	}
	h.damage[fighter.ID] = 150_000
	repair()
	if shares, rewards := h.shares(); math.Abs(shares[captain.ID]-d.FixedShare/2) > 1e-9 || math.Abs(shares[fighter.ID]+shares[captain.ID]-1) > 1e-9 || rewards >= 1.2 {
		t.Fatalf("shares %v of %.2f rewards", shares, rewards)
	}
	for _, tc := range []struct {
		units  int
		shares []float64
		want   []int
	}{{6, []float64{0.9, 0.1}, []int{5, 1}}, {2, []float64{0.4, 0.3, 0.3}, []int{1, 1, 0}}, {0, []float64{1}, []int{0}}, {7, []float64{0.5, 0.5}, []int{4, 3}}} {
		if got := divide(tc.units, tc.shares); !slices.Equal(got, tc.want) {
			t.Errorf("%d by %v: %v, want %v", tc.units, tc.shares, got, tc.want)
		}
	}
}

// A ship left there keeps earning with what its guns do and with the damage it takes, as Jack chose.
func TestAShipLeftThereEarnsTheFixedPart(t *testing.T) {
	w := newContractWorld(t)
	h := w.strongholds[2]
	ps := atStronghold(w, "worker", h)
	if err := w.UseTestTool(ps.ID, ToolMonolith); err != nil {
		t.Fatal(err)
	}
	w.openStrongholdLocked(h)
	before := vitality(ps)
	w.hitPlayerLocked(ps, 1000)
	if got := before - vitality(ps); got <= 0 || h.soaked[ps.ID] != got {
		t.Fatalf("took %.0f, and %.0f counts", got, h.soaked[ps.ID])
	}
	h.soaked[ps.ID] = h.DamageNeed
	h.damage["issuer"] = 150_000
	shares, rewards := h.shares()
	if fixed := catalog.Encounters.Stronghold.FixedShare / 2; math.Abs(shares[ps.ID]-fixed) > 1e-9 || rewards != 1 {
		t.Fatalf("shares %v of %.2f rewards", shares, rewards)
	}
	w.hitPlayerLocked(ps, 1e9)
	if got := h.soaked[ps.ID] - h.DamageNeed; got > before {
		t.Fatalf("a hit of a billion counts %.0f", got)
	}
}

func TestStrongholdMustFallInOneGo(t *testing.T) {
	w := newContractWorld(t)
	d, h := catalog.Encounters.Stronghold, w.strongholds[0]
	ps := atStronghold(w, "worker", h)
	w.openStrongholdLocked(h)
	steps(w, 1)
	destroyParts(w, h, ps.ID)
	steps(w, 1)
	ps.Online = false
	steps(w, d.EmptySec-5)
	if h.State != catalog.StrongholdFight || h.Phase != 2 {
		t.Fatal("it must wait for a pilot who is only gone for a moment")
	}
	steps(w, 10)
	if h.State != catalog.StrongholdQuiet || h.Hull != 1 || len(h.damage) != 0 || len(w.ensureSystem(h.SystemID).State.Drones) != 0 {
		t.Fatalf("it is not whole again: %+v", h.Stronghold)
	}
	atStronghold(w, "worker", h)
	refuse(t, w, "worker", `{"type":"ATTACK_STRONGHOLD"}`)
	steps(w, d.RestSec)
	do(t, w, "worker", `{"type":"ATTACK_STRONGHOLD"}`)
	if h.SecLeft != d.AloneSec {
		t.Fatalf("a lone pilot waits %v seconds", h.SecLeft)
	}
	steps(w, d.AloneSec+2)
	if h.Phase != 1 || h.Left != len(h.level().PylonAt) {
		t.Fatalf("the next fight starts with %d pylons in phase %d", h.Left, h.Phase)
	}
}

func TestFirstStrongholdsStayAfterARestart(t *testing.T) {
	open := storetest.New(t)
	w, err := NewWorld(42077, 20, open())
	if err != nil {
		t.Fatal(err)
	}
	at := w.strongholds[0].SystemID
	w.WaitForSaves()
	w, err = NewWorld(42077, 20, open())
	if err != nil {
		t.Fatal(err)
	}
	// Without what was saved, a station there would send it elsewhere.
	w.sharedStructures = append(w.sharedStructures, catalog.SharedModularStructure{ModularStructure: catalog.ModularStructure{SystemID: at}})
	w.strongholds = nil
	if err := w.loadStrongholdsLocked(t.Context()); err != nil || w.strongholds[0].SystemID != at {
		t.Fatalf("it moved from %s to %s: %v", at, w.strongholds[0].SystemID, err)
	}
}

func TestCruiserGunsLeaveCoveredParts(t *testing.T) {
	w := newContractWorld(t)
	h := w.strongholds[0]
	ps := atStronghold(w, "worker", h)
	w.openStrongholdLocked(h)
	inst := w.ensureSystem(h.SystemID)
	heart := inst.State.Drones[slices.IndexFunc(inst.State.Drones, func(d catalog.DroneEntity) bool { return d.Variant == catalog.DroneHeart })]
	ps.Player.Aim = &catalog.AimState{TargetID: heart.ID}
	if got := w.followedLocked(ps, inst, 2000); got == nil || got.Variant != catalog.DronePylon {
		t.Fatalf("the guns follow %+v", got)
	}
}

func TestBeatingAStrongholdTurnsBackOnlyRaidsOnTheirWay(t *testing.T) {
	for _, arrived := range []bool{false, true} {
		w, ps, op := raided(t)
		w.startRaidLocked(ps, w.holdingLocked(ps, op.ID), 60)
		ps.Raids.Now.Arrived = arrived
		h := w.strongholds[0]
		h.damage[ps.ID] = h.DamageNeed
		w.beatStrongholdLocked(h)
		if (ps.Raids.Now != nil) != arrived {
			t.Errorf("arrived %v: %+v", arrived, ps.Raids.Now)
		}
	}
}

func TestPeaceStopsRaids(t *testing.T) {
	w, ps, _ := raided(t)
	for _, online := range []bool{true, false} {
		ps.Online, ps.Raids.Peace, ps.Raids.Reports = online, 7*raidDay, nil
		for range 7 * 24 {
			w.stepRaidClockLocked(ps, 3600)
		}
		if ps.Raids.Peace > 0 || len(ps.Raids.Reports) > 0 || ps.Raids.Now != nil {
			t.Fatalf("online %v: %v seconds left, reports %v, on its way %v", online, ps.Raids.Peace, ps.Raids.Reports, ps.Raids.Now)
		}
	}
	nextRaid(t, w, ps)
}

func TestStrongholdTestTool(t *testing.T) {
	w := newContractWorld(t)
	ps, _ := away(w, "worker", "cluster-vela-1")
	for i, h := range w.strongholds {
		if err := w.UseTestTool(ps.ID, ToolStronghold); err != nil {
			t.Fatal(err)
		}
		if got := w.strongholdsKnownLocked(ps); len(got) != i+1 || got[i].SystemID != h.SystemID {
			t.Fatalf("after %d uses: %+v", i+1, got)
		}
	}
}

// winsAlone says whether a fully equipped capital ship with all research beats the far stronghold before it is destroyed.
func winsAlone(t *testing.T, tool string, solo bool, start float64) bool {
	t.Helper()
	w := newContractWorld(t)
	w.solo = solo
	h := w.strongholds[2]
	inst := w.ensureSystem(h.SystemID)
	inst.State.Derelicts = nil
	ps := atStronghold(w, "worker", h)
	ps.UnlockedResearch = slices.Sorted(maps.Keys(catalog.ResearchTree))
	if err := w.UseTestTool(ps.ID, tool); err != nil {
		t.Fatal(err)
	}
	ps.Player.Flown().Mounts = repeat("railgun_h", len(ps.Player.Flown().Mounts))
	w.restoreShipLocked(ps)
	ps.Player.X, ps.Player.Y = h.X+480*math.Cos(start), h.Y+480*math.Sin(start)
	w.openStrongholdLocked(h)
	hull, low, full, sec := ps.Player.HullID, 1e9, ps.Player.Hull, 0.0
	for ; sec < 25*60 && h.State == catalog.StrongholdFight && ps.Player.HullID == hull; sec += 0.05 {
		besiege(t, w, ps, inst)
		w.Step(0.05)
		low = math.Min(low, ps.Player.Hull)
	}
	won := h.State == catalog.StrongholdReturning
	t.Logf("%s, solo %v: won %v after %.1f min, hull down to %.0f%%, %.0f%% of it left", tool, solo, won, sec/60, max(0, low/full*100), h.Hull*100)
	return won
}

// Unlike the fleets below, these can be destroyed. A Monolith that braces and steers out of the beams wins in solo, and falls
// short alone on a shared server. A Leviathan wins there too.
func TestCapitalShipsAloneAtTheFarStronghold(t *testing.T) {
	// Small changes tip single fights, so the Monolith's are counted. It wins nearly all in solo.
	t.Run("monolith/solo", func(t *testing.T) {
		t.Parallel()
		const fights = 12
		var won atomic.Int32
		t.Run("fights", func(t *testing.T) {
			for i := range fights {
				t.Run(fmt.Sprint(i), func(t *testing.T) {
					t.Parallel()
					if winsAlone(t, ToolMonolith, true, 2*math.Pi*float64(i)/fights) {
						won.Add(1)
					}
				})
			}
		})
		if won.Load() < 10 {
			t.Errorf("won %d of %d", won.Load(), fights)
		}
	})
	for _, tc := range []struct {
		tool string
		won  bool
	}{{ToolMonolith, false}, {ToolLeviathan, true}} {
		for _, start := range []float64{0, 1.6, 3.1, 4.7} {
			t.Run(fmt.Sprintf("%s/online/%.1f", tc.tool, start), func(t *testing.T) {
				t.Parallel()
				if winsAlone(t, tc.tool, false, start) != tc.won {
					t.Errorf("want won: %v", tc.won)
				}
			})
		}
	}
}

// Real pilots, who dodge, flee and come back, take about half as long again as these, who never die.
func TestSieges(t *testing.T) {
	aegis, halberd, rampart, monolith := catalog.HullAegis, catalog.HullHalberd, catalog.HullRampart, catalog.HullMonolith
	for _, tc := range []struct {
		level     int
		fleet     []catalog.HullID
		min, max  float64 // minutes
		toughness float64 // most damage a minute for each ship, as a Rampart's own shield brings back 2,700
	}{
		{1, []catalog.HullID{rampart}, 10, 22, 4000},
		{1, slices.Repeat([]catalog.HullID{aegis}, 4), 5, 10, 2500},
		{1, slices.Repeat([]catalog.HullID{halberd}, 2), 6, 13, 3000},
		{2, slices.Repeat([]catalog.HullID{rampart}, 2), 7, 16, 4000},
		{2, slices.Repeat([]catalog.HullID{aegis}, 6), 5, 12, 3500},
		{3, []catalog.HullID{catalog.HullHaven, rampart, rampart}, 7, 22, 4000},
		{3, append([]catalog.HullID{catalog.HullHaven}, slices.Repeat([]catalog.HullID{aegis}, 7)...), 5, 20, 3500},
		{3, append([]catalog.HullID{monolith}, slices.Repeat([]catalog.HullID{aegis}, 7)...), 4, 14, 3500},
		{1, []catalog.HullID{monolith}, 3, 9, 4000},
		{2, []catalog.HullID{monolith}, 4, 14, 4000},
		{3, []catalog.HullID{monolith}, 8, 18, 4000},
		{3, []catalog.HullID{monolith, catalog.HullHaven}, 5, 13, 4000},
		{1, []catalog.HullID{catalog.HullLeviathan}, 2, 7, 5500},
		{3, []catalog.HullID{catalog.HullLeviathan}, 4, 12, 5500},
	} {
		t.Run(fmt.Sprintf("%d/%d %s", tc.level, len(tc.fleet), tc.fleet[0]), func(t *testing.T) {
			t.Parallel()
			sec, hurt := siegeTime(t, tc.level, len(tc.fleet) == 1, tc.max*60+60, tc.fleet...)
			t.Logf("level %d, %d %s: %.1f min, each takes %.0f damage a minute", tc.level, len(tc.fleet), tc.fleet[0], sec/60, hurt)
			if sec < tc.min*60 || sec > tc.max*60 || hurt > tc.toughness {
				t.Errorf("want %.0f to %.0f minutes, and at most %.0f damage a minute", tc.min, tc.max, tc.toughness)
			}
		})
	}
}
