package sim

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
)

// What the crew remember and want: lines in their story, a wish, friends, and a place to settle down.
// docs/plans/people-and-events.md

func addLine(m *catalog.CrewMember, text string, big bool) {
	m.Log = append(m.Log, catalog.CrewLine{Text: text, Big: big})
	if len(m.Log) > catalog.Lives.LogMost {
		small := slices.IndexFunc(m.Log, func(l catalog.CrewLine) bool { return !l.Big })
		m.Log = slices.Delete(m.Log, max(0, small), max(0, small)+1)
	}
}

func addHabit(m *catalog.CrewMember, id string) bool {
	if m.Habit == id || slices.Contains(m.More, id) {
		return false
	}
	m.More = append(slices.Clone(m.More), id)
	return true
}

func habitText(id string) string {
	h := catalog.CrewHabits[id]
	return h.Name + ": " + h.Text
}

func pairKey(a, b int) string { return fmt.Sprintf("%d-%d", min(a, b), max(a, b)) }

// tellTripLocked writes what happened to those who came home from a trip, and sees who has become friends.
func (w *World) tellTripLocked(ps *PlayerSession, e *catalog.Expedition, fetched bool) {
	if e.Steps == 0 || w.simulated {
		return
	}
	d, body := &catalog.Lives, w.planetLocked(e.PlanetID)
	place := body.body.Name
	with := map[string]string{"place": place}
	for _, out := range e.Crew {
		m := ps.crewMember(out.ID)
		if m == nil {
			continue
		}
		what := ""
		switch {
		case m.Trips <= 1:
			what = "first"
		case out.Hurt:
			what = "hurt"
		case e.Stored[catalog.ResourceRelic] > 0:
			what = "relic"
		case e.Deep != "":
			what = e.Deep
		case fetched:
			what = "fetched"
		case ps.Crew.Trip%2 == 0 && planet.GoalReached(e):
			what = "goal"
		}
		if lines := d.Log[what]; len(lines) > 0 {
			addLine(m, fill(lines[ps.chance("line", ps.Crew.Trip*10+m.ID).Int(0, len(lines)-1)], with), what == "first")
		}
		if wish, ok := catalog.WishesByID[m.Wish]; ok && !m.WishDone {
			if wish.Kind == catalog.WishWorld && body.profile.World == wish.Of || wish.Kind == catalog.WishDeep && e.Deep != "" ||
				wish.Kind == catalog.WishRelic && e.Stored[catalog.ResourceRelic] > 0 {
				w.grantWishLocked(ps, m, place)
			}
		}
	}
	for i := range e.Crew {
		for j := range i {
			a, b := ps.crewMember(e.Crew[i].ID), ps.crewMember(e.Crew[j].ID)
			if a == nil || b == nil {
				continue
			}
			if ps.Lives.Together == nil {
				ps.Lives.Together = map[string]int{}
			}
			key := pairKey(a.ID, b.ID)
			ps.Lives.Together[key]++
			if ps.Lives.Together[key] == d.FriendTrips {
				makeFriends(a, b, place)
				w.pushEvent(ps, "success", fmt.Sprintf("%s and %s are friends now.", firstName(*a), firstName(*b)))
			}
		}
	}
}

func makeFriends(a, b *catalog.CrewMember, place string) {
	lines := catalog.Lives.Log["friends"]
	for _, p := range [][2]*catalog.CrewMember{{a, b}, {b, a}} {
		p[0].Friends = append(slices.Clone(p[0].Friends), catalog.CrewFriend{ID: p[1].ID, Name: p[1].Name})
		addLine(p[0], fill(lines[(a.ID+b.ID+len(a.Friends))%len(lines)], map[string]string{"friend": firstName(*p[1]), "place": place}), true)
	}
}

// mournLocked is what a death does to friends: they rest, and keep the habit of who is gone. One of them writes.
func (w *World) mournLocked(ps *PlayerSession, dead catalog.CrewMember, where string) {
	d, wrote := &catalog.Lives, false
	with := map[string]string{"friend": firstName(dead), "place": where}
	for i := range ps.Crew.Members {
		m := &ps.Crew.Members[i]
		at := slices.IndexFunc(m.Friends, func(f catalog.CrewFriend) bool { return f.ID == dead.ID })
		if at < 0 {
			continue
		}
		m.Friends = slices.Delete(slices.Clone(m.Friends), at, at+1)
		addLine(m, fill(d.Log["lost"][0], with), true)
		if ps.crewOut(m.ID) {
			m.Mourns = true
		} else {
			m.ReadyMs = max(m.ReadyMs, w.now().UnixMilli()+int64(d.MournHours)*3600_000)
		}
		kept := addHabit(m, dead.Habit)
		if !wrote {
			wrote = true
			l := letterFrom(m, letterGrief, d.Grief, with)
			l.About = dead.Name
			if kept {
				l.Got = fmt.Sprintf("%s keeps up a habit of %s's. %s", firstName(*m), firstName(dead), habitText(dead.Habit))
			}
			ps.writeLetter(l)
		}
	}
	maps.DeleteFunc(ps.Lives.Together, func(key string, _ int) bool {
		a, b, _ := strings.Cut(key, "-")
		return a == fmt.Sprint(dead.ID) || b == fmt.Sprint(dead.ID)
	})
}

// wishText fills in what a wish is about.
func (w *World) wishText(m *catalog.CrewMember) map[string]string {
	return map[string]string{"place": m.WishHome, "system": w.stars[m.WishAt].Name, "ly": fmt.Sprintf("%.0f", catalog.Lives.FarLY)}
}

func (w *World) makeWishLocked(ps *PlayerSession, m *catalog.CrewMember) {
	taken := func(id string) bool {
		return slices.ContainsFunc(ps.Crew.Members, func(o catalog.CrewMember) bool { return o.Wish == id })
	}
	var homes []string
	for _, id := range slices.Sorted(maps.Keys(w.npcColonies)) {
		if w.stars[id].DistanceLY <= catalog.Lives.HomeWithinLY && id != ps.CurrentSystemID {
			homes = append(homes, id)
		}
	}
	far := w.stars[ps.CurrentSystemID].DistanceLY >= catalog.Lives.FarLY // no use to wish for where they are
	var free []catalog.WishDef
	for _, d := range catalog.Lives.Wishes {
		if !taken(d.ID) && (d.Kind != catalog.WishHome || len(homes) > 0) && (d.Kind != catalog.WishFar || !far) {
			free = append(free, d)
		}
	}
	rng := ps.chance("wish", m.ID)
	d := free[rng.Int(0, len(free)-1)]
	m.Wish = d.ID
	if d.Kind == catalog.WishHome {
		m.WishAt = homes[rng.Int(0, len(homes)-1)]
		m.WishHome = w.npcColonies[m.WishAt].name
	}
	ps.writeLetter(letterFrom(m, "", catalog.LetterText{Title: catalog.Lives.WishTitle, Text: d.Told}, w.wishText(m)))
}

func (w *World) grantWishLocked(ps *PlayerSession, m *catalog.CrewMember, place string) {
	d := catalog.WishesByID[m.Wish]
	m.WishDone = true
	addLine(m, fill(d.Log, map[string]string{"place": place}), true)
	l := letterFrom(m, "", catalog.LetterText{Title: catalog.Lives.WishDoneTitle, Text: d.Done}, w.wishText(m))
	var good []string
	for _, h := range catalog.Expeditions.Habits {
		if h.Good() && m.Habit != h.ID && !slices.Contains(m.More, h.ID) {
			good = append(good, h.ID)
		}
	}
	if len(good) > 0 {
		id := good[ps.chance("habit", m.ID).Int(0, len(good)-1)]
		addHabit(m, id)
		l.Got = fmt.Sprintf("%s has another habit. %s", firstName(*m), habitText(id))
	}
	ps.writeLetter(l)
	w.pushEvent(ps, "success", fmt.Sprintf("A wish of %s came true.", firstName(*m)))
}

// stepLivesLocked sees to everything in the lives of a pilot's people that time and travel bring.
func (w *World) stepLivesLocked(ps *PlayerSession) {
	w.manShipsLocked(ps)
	if w.simulated {
		return
	}
	w.stepSettledLocked(ps)
	if ps.Online {
		there := ps.Player.JumpTransit == nil
		for i := range ps.Crew.Members {
			m := &ps.Crew.Members[i]
			if m.Wish == "" && m.Trips >= catalog.Lives.WishTrips && !ps.crewOut(m.ID) {
				w.makeWishLocked(ps, m)
				continue
			}
			wish, ok := catalog.WishesByID[m.Wish]
			if !ok || m.WishDone || !there || ps.crewOut(m.ID) {
				continue
			}
			star := w.stars[ps.CurrentSystemID]
			if wish.Kind == catalog.WishHole && w.landmarks.Sites[star.ID] == catalog.LandmarkBlackHole || wish.Kind == catalog.WishHome && m.WishAt == star.ID {
				w.grantWishLocked(ps, m, cmp.Or(m.WishHome, star.Name))
			} else if wish.Kind == catalog.WishFar && star.DistanceLY >= catalog.Lives.FarLY {
				w.grantWishLocked(ps, m, star.Name)
			}
		}
		w.askToStayLocked(ps)
		w.stepWordsLocked(ps)
	}
	w.stepLettersLocked(ps)
}

// ---- Settling down

// roomToStay is the colony of a pilot with the most people that has room for another of their crew, or nil.
func (ps *PlayerSession) roomToStay() *catalog.OutpostState {
	var best *catalog.OutpostState
	for i := range ps.Outposts {
		op := &ps.Outposts[i]
		if op.Tier == catalog.OutpostTierColony && op.Hex != nil && op.Settled < catalog.Lives.StayMost && (best == nil || op.Population > best.Population) {
			best = op
		}
	}
	return best
}

func (w *World) askToStayLocked(ps *PlayerSession) {
	if slices.ContainsFunc(ps.Lives.Letters, func(l catalog.Letter) bool { return l.Kind == letterStay && l.Open() }) {
		return
	}
	for i := range ps.Crew.Members {
		m := &ps.Crew.Members[i]
		if m.Trips < max(catalog.Lives.StayTrips, m.AskTrips) || ps.crewOut(m.ID) {
			continue
		}
		op := ps.roomToStay()
		if op == nil {
			return
		}
		m.AskTrips = m.Trips + catalog.Lives.StayAgainTrips
		l := letterFrom(m, letterStay, catalog.Lives.Stay, map[string]string{"trips": fmt.Sprint(m.Trips), "place": op.PlanetName})
		l.About = op.ID
		ps.writeLetter(l)
		return
	}
}

// dropStay takes back the question of somebody who has left the crew.
func (ps *PlayerSession) dropStay(crewID int) {
	ps.Lives.Letters = slices.DeleteFunc(ps.Lives.Letters, func(l catalog.Letter) bool {
		return l.Who == crewID && (l.Held || l.Kind == letterStay && l.Open())
	})
}

func (w *World) answerStayLocked(ps *PlayerSession, l *catalog.Letter, answer int) {
	l.Reply = catalog.Lives.Stay.Answers[answer].Reply
	if answer != 0 {
		return
	}
	m, op := ps.crewMember(l.Who), ps.outpost(l.About)
	if m == nil || op == nil || op.Settled >= catalog.Lives.StayMost || ps.crewOut(l.Who) {
		l.Reply = catalog.Lives.Stay.Late
		return
	}
	op.Settled++
	ps.Lives.Settled = append(ps.Lives.Settled, catalog.Settler{CrewMember: *m, OutpostID: op.ID, Place: op.PlanetName})
	l.Got = fmt.Sprintf("%s lives on %s now. People there are %.0f points happier.", firstName(*m), op.PlanetName, catalog.Lives.StayMorale)
	w.pushEvent(ps, "success", fmt.Sprintf("%s settled on %s.", m.Name, op.PlanetName))
	ps.Crew.Members = slices.DeleteFunc(ps.Crew.Members, func(o catalog.CrewMember) bool { return o.ID == l.Who })
}

// stepSettledLocked counts who lives where, and has one of them write now and then. Those whose colony is gone get out.
func (w *World) stepSettledLocked(ps *PlayerSession) {
	v, d := &ps.Lives, &catalog.Lives
	if len(v.Settled) == 0 {
		return
	}
	for i := len(v.Settled) - 1; i >= 0; i-- {
		s := v.Settled[i]
		if op := ps.outpost(s.OutpostID); op == nil || op.Tier != catalog.OutpostTierColony {
			l := letterFrom(&s.CrewMember, "", d.Gone, map[string]string{"place": s.Place})
			l.Line = "Was in your crew"
			v.Settled = slices.Delete(v.Settled, i, i+1)
			ps.writeLetter(l)
		}
	}
	for i := range ps.Outposts {
		op := &ps.Outposts[i]
		op.Settled = 0
		for _, s := range v.Settled {
			if s.OutpostID == op.ID {
				op.Settled++
			}
		}
	}
	now := w.now().UnixMilli()
	if len(v.Settled) == 0 || !ps.Online || now < v.WriteMs {
		return
	}
	first := v.WriteMs == 0 // they have only just moved in
	v.WriteMs, ps.Dirty = now+int64(ps.chance("write", v.NextLetter).Int(d.WriteDays[0]*24, d.WriteDays[1]*24))*3600_000, true
	if first {
		return
	}
	s := &v.Settled[v.Wrote%len(v.Settled)]
	l := letterFrom(&s.CrewMember, "", d.Settled[v.Wrote%len(d.Settled)], nil)
	l.Line = "Lives on " + s.Place
	v.Wrote++
	ps.writeLetter(l)
}

// ---- Test tools

// wordForTestLocked has a captain ask something at once.
func (w *World) wordForTestLocked(ps *PlayerSession) (string, *CmdError) {
	bought := ""
	if len(ps.FleetShips) == 0 {
		def, home := catalog.FleetShipDefs[catalog.RoleMiner], catalog.CoreHomeSystemID
		ps.FleetShips = append(ps.FleetShips, catalog.AutomatedShip{ID: fmt.Sprintf("ship-%d", ps.NextFleetID), Name: fmt.Sprintf("%s #%d", def.Name, ps.NextFleetID),
			Role: catalog.RoleMiner, HomeSystemID: home, TargetSystemID: home, ResourceID: catalog.ResourceFerrite, State: "mining", CycleDuration: minerCycleSec,
			CargoCapacity: def.CargoCapacity, Cargo: map[catalog.ResourceID]int{}})
		ps.NextFleetID++
		bought = "You have an AI ship now. "
	}
	w.manShipsLocked(ps)
	if !w.askWordLocked(ps, 0) {
		return "", &CmdError{Code: "FORBIDDEN", Message: "All your AI ships are at home. Give one a job first."}
	}
	return bought + ps.Lives.Letters[len(ps.Lives.Letters)-1].From + " has a question. Close this page to see it.", nil
}

func (w *World) oldHandsForTestLocked(ps *PlayerSession) string {
	if len(ps.Crew.Members) < 2 {
		giveCrewLocked(ps)
	}
	place := ps.roomToStay()
	for i := range ps.Crew.Members {
		m := &ps.Crew.Members[i]
		m.Skill, m.Trips = len(catalog.Expeditions.Rules.SkillTrips)+1, max(m.Trips, catalog.Lives.StayTrips)
		m.ReadyMs, m.Hurt = 0, false
		if place == nil {
			m.AskTrips = 0
		}
		if len(m.Friends) == 0 && i > 0 {
			makeFriends(&ps.Crew.Members[i-1], m, w.stars[ps.CurrentSystemID].Name)
		}
	}
	w.manShipsLocked(ps)
	for i := range ps.Lives.Captains {
		c := &ps.Lives.Captains[i]
		c.Hours = max(c.Hours, catalog.Lives.Captains.Hours[2])
	}
	ps.Lives.LetterMs = 0
	w.stepLivesLocked(ps)
	said := "Everybody in your crew has skill 3, a friend and a wish. Your captains are veterans. Messages come one after the other."
	if place == nil {
		said += " Found a colony, and somebody will ask to live there."
	}
	return said
}

func (w *World) wishForTestLocked(ps *PlayerSession) (string, *CmdError) {
	for i := range ps.Crew.Members {
		m := &ps.Crew.Members[i]
		if m.WishDone || ps.crewOut(m.ID) {
			continue
		}
		if m.Wish == "" {
			w.makeWishLocked(ps, m)
		}
		w.grantWishLocked(ps, m, cmp.Or(m.WishHome, w.stars[ps.CurrentSystemID].Name))
		ps.Lives.LetterMs = 0
		return firstName(*m) + "'s wish came true. Close this page to read about it.", nil
	}
	return "", &CmdError{Code: "FORBIDDEN", Message: "Nobody in your crew has a wish left. Give yourself a crew first."}
}
