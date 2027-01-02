package sim

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// plainCaptains takes away what captains are good at, for tests about something else.
func plainCaptains(w *World, ps *PlayerSession) {
	w.manShipsLocked(ps)
	for i := range ps.Lives.Captains {
		ps.Lives.Captains[i].Strength = ""
	}
}

func liveWorld(t *testing.T) (*World, *PlayerSession, *time.Duration) {
	w, ps, later := crewWorld(t, "core-0-p0")
	ps.Online = true
	return w, ps, later
}

// home ends a trip of some of the crew on which they did something.
func (w *World) homeFrom(ps *PlayerSession, change func(e *catalog.Expedition), ids ...int) {
	e := &catalog.Expedition{PlanetID: "core-0-p0", MaxHull: 5, Steps: 3, Stored: map[catalog.ResourceID]int{}, Packed: map[string]int{}, Items: map[string]int{}}
	for _, id := range ids {
		m := *ps.crewMember(id)
		m.Log = nil
		e.Crew = append(e.Crew, m)
	}
	if change != nil {
		change(e)
	}
	ps.Crew.Trip++
	ps.Expedition = e
	w.bringCrewHomeLocked(ps, 0)
}

func TestEveryShipHasACaptain(t *testing.T) {
	w, ps := fleetWorld(t, 3)
	w.stepLivesLocked(ps) // as with a fleet from before there were captains
	names := map[string]bool{}
	for i := range ps.FleetShips {
		c := ps.captainOf(ps.FleetShips[i].ID)
		if c == nil || c.Strength == "" || math.Abs(c.Share()-1.0/3) > 1e-9 {
			t.Fatalf("ship %d: %+v", i, c)
		}
		names[c.Name] = true
	}
	if len(names) != 3 || len(ps.Lives.Captains) != 3 {
		t.Errorf("%d names, %d captains", len(names), len(ps.Lives.Captains))
	}
	c := ps.captainOf(ps.FleetShips[0].ID)
	pass(w, 3600)
	if math.Abs(c.Hours-1) > 0.01 {
		t.Errorf("%v hours after an hour", c.Hours)
	}
	c.Hours = 50
	if math.Abs(c.Share()-2.0/3) > 1e-9 {
		t.Error("not steady after 50 hours")
	}
	// A ship that is gone leaves its captain waiting, and the next one is theirs.
	who, gone := c.Name, ps.FleetShips[0].ID
	ps.FleetShips = ps.FleetShips[1:]
	w.manShipsLocked(ps)
	if c := ps.captainOf(""); c == nil || c.Name != who {
		t.Fatalf("waiting: %+v", c)
	}
	do(t, w, ps.ID, hireMiner)
	last := ps.FleetShips[len(ps.FleetShips)-1]
	if c := ps.captainOf(last.ID); last.ID == gone || c == nil || c.Name != who || c.Hours < 50 || len(ps.Lives.Captains) != 3 {
		t.Errorf("the new ship has %+v", c)
	}
}

// Each strength does what the client says it does.
func TestCaptainStrengths(t *testing.T) {
	w, ps := fleetWorld(t, 1)
	plainCaptains(w, ps)
	ship, c := &ps.FleetShips[0], &ps.Lives.Captains[0]
	c.Hours = 200
	near, far := w.stars["core-0"], w.stars["cluster-vela-0"]
	leg := w.legSecondsLocked(ps, ship, near, far)
	c.Strength = catalog.StrengthQuick
	if got := w.legSecondsLocked(ps, ship, near, far); math.Abs(got-leg*0.94) > 1 {
		t.Errorf("a trip takes %v instead of %v s", got, leg)
	}
	c.Strength = catalog.StrengthThrifty
	if got := fleetUpkeep(ps); math.Abs(got-135) > 1e-9 {
		t.Errorf("costs %v an hour", got)
	}
	c.Strength = catalog.StrengthPacks
	w.manShipsLocked(ps)
	if want := catalog.FleetShipDefs[ship.Role].CargoCapacity * 1.06; math.Abs(ship.CargoCapacity-want) > 0.1 {
		t.Errorf("carries %v, want %v", ship.CargoCapacity, want)
	}
	for _, role := range []catalog.AutomatedShipRole{catalog.RoleMiner, catalog.RoleHauler, catalog.RoleEscort} {
		for face := range uint32(5) {
			if s := catalog.StrengthFor(&catalog.Captain{Face: face}, role); s == "" {
				t.Errorf("a %s captain is good at nothing", role)
			}
		}
	}
	if s := catalog.StrengthFor(&catalog.Captain{Crew: &catalog.CrewMember{Role: catalog.RoleGuard}}, catalog.RoleEscort); s != catalog.StrengthTough {
		t.Errorf("a Guard leads to %q", s)
	}
}

func TestCaptainsAskAtMostOnceADay(t *testing.T) {
	w, ps := fleetWorld(t, 3)
	now := time.UnixMilli(1_900_000_000_000)
	w.now = func() time.Time { return now }
	w.stepLivesLocked(ps)
	for i := range 12 - len(ps.FleetShips) {
		s := ps.FleetShips[0]
		s.ID, s.Role = fmt.Sprint("more-", i), []catalog.AutomatedShipRole{catalog.RoleHauler, catalog.RoleEscort}[i%2]
		ps.FleetShips = append(ps.FleetShips, s)
	}
	w.manShipsLocked(ps)
	for i := range ps.Lives.Captains {
		ps.Lives.Captains[i].Hours = 5
	}
	ps.Online = false
	w.stepLivesLocked(ps)
	if len(ps.Lives.Letters) != 0 {
		t.Error("asked somebody who is not there")
	}
	ps.Online = true
	days, seen := map[int64]int{}, 0
	for range 24 * 20 {
		had := ps.Lives.NextLetter
		w.stepLivesLocked(ps)
		if ps.Lives.NextLetter > had {
			days[now.UnixMilli()/dayMs] += ps.Lives.NextLetter - had
			seen++
		}
		now = now.Add(time.Hour)
	}
	for day, n := range days {
		if n > 1 {
			t.Errorf("%d words on day %d", n, day)
		}
	}
	if seen < 10 || seen > 20 {
		t.Errorf("%d words in 20 days", seen)
	}
	// Nobody answered, so each captain did the safe thing, and no ship is late.
	for _, l := range ps.Lives.Letters[:len(ps.Lives.Letters)-1] {
		if l.Chosen == nil || !l.Alone || *l.Chosen != 1 || l.Reply == "" {
			t.Errorf("%+v", l)
		}
	}
	for _, c := range ps.Lives.Captains {
		if c.LateSec != 0 {
			t.Errorf("%s is late", c.Name)
		}
	}
	if len(ps.Lives.Letters) > catalog.Lives.LettersKept {
		t.Errorf("%d letters are kept", len(ps.Lives.Letters))
	}
}

// Every answer to every word can be given, and no ship is lost by any.
func TestEveryWordCanBeAnswered(t *testing.T) {
	w, ps := fleetWorld(t, 1) // one for all, as each world opens a database
	w.manShipsLocked(ps)
	for _, word := range catalog.Lives.Captains.Words {
		for answer, a := range word.Answers {
			replies := map[string]bool{}
			for try := range 40 {
				ps.FleetShips[0].Role = word.Roles[0]
				ps.Lives.NextLetter, ps.Lives.Letters, ps.Lives.Words = try, nil, nil
				for _, other := range catalog.Lives.Captains.Words {
					if other.ID != word.ID {
						ps.Lives.Words = append(ps.Lives.Words, other.ID)
					}
				}
				if !w.askWordLocked(ps, 0) {
					t.Fatal("no word")
				}
				l := ps.lettersView()[0]
				if l.Title != word.Title || !l.Unread {
					t.Fatalf("%+v", l)
				}
				do(t, w, ps.ID, fmt.Sprintf(`{"type":"READ_LETTER","id":%d}`, l.ID))
				do(t, w, ps.ID, fmt.Sprintf(`{"type":"ANSWER_LETTER","id":%d,"answer":%d}`, l.ID, answer))
				refuse(t, w, ps.ID, fmt.Sprintf(`{"type":"ANSWER_LETTER","id":%d,"answer":%d}`, l.ID, answer))
				l = ps.lettersView()[0]
				replies[l.Reply] = true
				if len(ps.FleetShips) != 1 || l.Unread || a.Bad == nil && (a.LateMin > 0 || len(a.Goods) > 0) != (l.Got != "") {
					t.Errorf("%s, %d: %+v", word.ID, answer, l)
				}
				if a.Bad == nil {
					break
				}
			}
			if a.Bad != nil && len(replies) != 2 {
				t.Errorf("%s always ends the same way", word.ID)
			}
		}
	}
	// A late ship does nothing for that time, and then goes on.
	w, ps = fleetWorld(t, 1)
	plainCaptains(w, ps)
	ps.Lives.Captains[0].LateSec = 600
	pass(w, 590)
	if stored(w, ps.ID) != 0 {
		t.Error("a late ship worked")
	}
	pass(w, 600)
	if stored(w, ps.ID) == 0 {
		t.Error("it never went on")
	}
}

func TestCrewBecomeCaptains(t *testing.T) {
	w, ps, _ := liveWorld(t)
	if _, err := w.wordForTestLocked(ps); err != nil {
		t.Fatal(err)
	}
	ship := ps.FleetShips[0].ID
	old := ps.captainOf(ship).Name
	take := map[string]any{"type": "CREW_CAPTAIN", "crewId": 5, "shipId": ship}
	if try(w, ps.ID, take) == nil {
		t.Error("somebody of skill 2 took a ship")
	}
	m := ps.crewMember(5)
	m.Skill = 3
	name := m.Name
	must(t, w, ps.ID, take)
	c := ps.captainOf(ship)
	if ps.crewMember(5) != nil || c.Name != name || c.Share() != 1 || c.Strength != catalog.StrengthQuick || len(c.Crew.Log) == 0 {
		t.Fatalf("%+v", c)
	}
	if wait := ps.captainOf(""); wait == nil || wait.Name != old {
		t.Errorf("waiting: %+v", wait)
	}
	giveCrewLocked(ps) // must not reuse the ID
	for _, m := range ps.Crew.Members {
		if m.ID == 5 {
			t.Error("two people with one ID")
		}
	}
	back := map[string]any{"type": "CREW_CAPTAIN", "crewId": 5, "shipId": ""}
	if try(w, ps.ID, back) == nil {
		t.Error("came back to a full crew")
	}
	ps.Crew.Members = ps.Crew.Members[:3]
	must(t, w, ps.ID, back)
	if ps.crewMember(5) == nil || ps.captainOf(ship).Name != old {
		t.Errorf("after coming back: %+v", ps.captainOf(ship))
	}
}

func TestFriendsAndMourning(t *testing.T) {
	w, ps, later := liveWorld(t)
	for range 3 {
		w.homeFrom(ps, nil, 1, 2)
		*later += 24 * time.Hour
	}
	a, b := ps.crewMember(1), ps.crewMember(2)
	if len(a.Friends) != 1 || a.Friends[0].ID != 2 || len(b.Friends) != 1 || len(ps.crewMember(3).Friends) != 0 {
		t.Fatalf("%+v, %+v", a.Friends, b.Friends)
	}
	if !catalog.FriendsAlong([]catalog.CrewMember{*a, *b}) || catalog.FriendsAlong([]catalog.CrewMember{*a, *ps.crewMember(3)}) {
		t.Error("wrong friends")
	}
	a.Habit, b.Habit = "sings", "light"
	w.buryCrewLocked(ps, []catalog.CrewMember{*b}, "Vesta")
	a = ps.crewMember(1)
	if len(a.Habits()) != 2 || a.Habits()[1].ID != "light" || len(a.Friends) != 0 || a.ReadyMs < w.now().Add(47*time.Hour).UnixMilli() {
		t.Errorf("after the death: %+v", a)
	}
	for range 10 { // wishes may come first
		ps.Lives.LetterMs = 0
		for i := range ps.Lives.Letters {
			ps.Lives.Letters[i].Unread = ps.Lives.Letters[i].Held
		}
		w.stepLettersLocked(ps)
	}
	l := ps.Lives.Letters[len(ps.Lives.Letters)-1]
	if l.Kind != letterGrief || l.Held {
		t.Fatalf("%+v", l)
	}
	must(t, w, ps.ID, map[string]any{"type": "ANSWER_LETTER", "id": l.ID, "answer": 1})
	if got := ps.Crew.Memorial[0]; !strings.HasSuffix(got, "Vesta: still owes a friend a spoon") {
		t.Errorf("the memorial says %q", got)
	}
}

// Each wish can come true, and then gives a second habit.
func TestEveryWishCanComeTrue(t *testing.T) {
	for _, wish := range catalog.Lives.Wishes {
		w, ps, _ := liveWorld(t)
		m := ps.crewMember(1)
		for i := range ps.Crew.Members {
			ps.Crew.Members[i].Wish, ps.Crew.Members[i].WishDone = "x", true
		}
		m.Wish, m.WishDone, m.WishAt, m.WishHome = wish.ID, false, "cluster-vela-0", "Home"
		w.stepLivesLocked(ps)
		if m.WishDone {
			t.Errorf("%s came true at once", wish.ID)
		}
		switch wish.Kind {
		case catalog.WishWorld:
			found := false
			for _, s := range w.stars {
				for _, pl := range w.ensureSystem(s.ID).State.Planets {
					if !found && w.planetLocked(pl.ID).profile.World == wish.Of {
						found = true
						w.homeFrom(ps, func(e *catalog.Expedition) { e.PlanetID = pl.ID }, 1)
					}
				}
				if found {
					break
				}
			}
		case catalog.WishDeep:
			w.homeFrom(ps, func(e *catalog.Expedition) { e.Deep = "cave" }, 1)
		case catalog.WishRelic:
			w.homeFrom(ps, func(e *catalog.Expedition) { e.Stored[catalog.ResourceRelic] = 1 }, 1)
		case catalog.WishHome:
			ps.CurrentSystemID = "cluster-vela-0"
		case catalog.WishHole:
			for id, kind := range w.landmarks.Sites {
				if kind == catalog.LandmarkBlackHole {
					ps.CurrentSystemID = id
				}
			}
		case catalog.WishFar:
			for _, s := range w.stars {
				if s.DistanceLY > catalog.Lives.FarLY && w.landmarks.Sites[s.ID] == "" {
					ps.CurrentSystemID = s.ID
				}
			}
		}
		w.stepLivesLocked(ps)
		if m = ps.crewMember(1); !m.WishDone || len(m.More) != 1 || !catalog.CrewHabits[m.More[0]].Good() || len(ps.Lives.Letters) != 1 {
			t.Errorf("%s: %+v", wish.ID, m)
		}
		for _, text := range append(ps.Lives.Letters[0].Text, m.Log[len(m.Log)-1].Text) {
			if strings.ContainsAny(text, "{}") {
				t.Errorf("%s: %q", wish.ID, text)
			}
		}
	}
}

func TestWishesAreTold(t *testing.T) {
	w, ps, _ := liveWorld(t)
	for i := range ps.Crew.Members {
		ps.Crew.Members[i].Trips = 3
	}
	w.stepLivesLocked(ps)
	wishes := map[string]bool{}
	for _, m := range ps.Crew.Members {
		wishes[m.Wish] = true
	}
	if len(wishes) != 5 || wishes[""] {
		t.Errorf("%v", wishes)
	}
	if n := len(ps.lettersView()); n != 1 { // the rest wait
		t.Errorf("%d letters at once", n)
	}
	for _, l := range ps.Lives.Letters {
		if strings.ContainsAny(strings.Join(l.Text, ""), "{}") {
			t.Error(l.Text)
		}
	}
}

func TestSettlingDown(t *testing.T) {
	w, ps, later := liveWorld(t)
	op := w.foundForTestLocked(ps, ps.CurrentSystemID)
	for i := range ps.Crew.Members {
		ps.Crew.Members[i].Wish, ps.Crew.Members[i].WishDone, ps.Crew.Members[i].Trips = "x", true, 20
	}
	settle := func(answer int) catalog.Letter {
		t.Helper()
		ps.Lives.LetterMs = 0
		w.stepLivesLocked(ps)
		l := ps.Lives.Letters[len(ps.Lives.Letters)-1]
		if l.Kind != letterStay || !strings.Contains(l.Text[1], op.PlanetName) {
			t.Fatalf("%+v", l)
		}
		must(t, w, ps.ID, map[string]any{"type": "ANSWER_LETTER", "id": l.ID, "answer": answer})
		return ps.Lives.Letters[len(ps.Lives.Letters)-1]
	}
	settle(1)
	if len(ps.Crew.Members) != 5 {
		t.Error("somebody left after a no")
	}
	id := op.ID
	for range 3 {
		settle(0)
	}
	op = ps.outpost(id)
	if len(ps.Crew.Members) != 2 || op.Settled != 3 || len(ps.Lives.Settled) != 3 {
		t.Fatalf("%d in the crew, %d settled", len(ps.Crew.Members), op.Settled)
	}
	had := len(ps.Lives.Letters)
	ps.Crew.Members = nil
	w.stepLivesLocked(ps)
	if len(ps.Lives.Letters) != had {
		t.Error("a fourth asked")
	}
	// They write after a while, and get out if the colony is lost.
	*later += 19 * 24 * time.Hour
	w.stepLivesLocked(ps)
	if l := ps.Lives.Letters[len(ps.Lives.Letters)-1]; len(ps.Lives.Letters) != had+1 || l.Line != "Lives on "+op.PlanetName {
		t.Errorf("%+v", l)
	}
	js, _, _ := w.marshalPlayerState(ps)
	var saved persistedPlayerState
	if err := json.Unmarshal([]byte(js), &saved); err != nil || len(saved.Lives.Settled) != 3 {
		t.Errorf("saved %+v, %v", saved.Lives.Settled, err)
	}
	ps.Outposts = nil
	w.stepLivesLocked(ps)
	if len(ps.Lives.Settled) != 0 || len(ps.Lives.Letters) != had+4 {
		t.Errorf("%d live nowhere, %d letters", len(ps.Lives.Settled), len(ps.Lives.Letters))
	}
}

func TestStoriesStayShort(t *testing.T) {
	m := catalog.CrewMember{}
	addLine(&m, "big", true)
	for i := range 30 {
		addLine(&m, fmt.Sprint(i), false)
	}
	if len(m.Log) != catalog.Lives.LogMost || m.Log[0].Text != "big" || m.Log[len(m.Log)-1].Text != "29" {
		t.Errorf("%+v", m.Log)
	}
}
