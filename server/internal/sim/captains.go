package sim

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// Every AI ship has a captain, at no cost. They get better with the hours they work, and now and then ask their pilot
// something. docs/plans/people-and-events.md

// captainOf is nil for a ship that has just been bought.
func (ps *PlayerSession) captainOf(shipID string) *catalog.Captain {
	for i := range ps.Lives.Captains {
		if c := &ps.Lives.Captains[i]; c.ShipID == shipID {
			return c
		}
	}
	return nil
}

func (ps *PlayerSession) fleetShip(id string) *catalog.AutomatedShip {
	for i := range ps.FleetShips {
		if ps.FleetShips[i].ID == id {
			return &ps.FleetShips[i]
		}
	}
	return nil
}

// manShipsLocked gives each AI ship a captain: one who waits, or else somebody new. Captains whose ship is gone wait.
func (w *World) manShipsLocked(ps *PlayerSession) {
	v := &ps.Lives
	for i := range v.Captains {
		if c := &v.Captains[i]; c.ShipID != "" && ps.fleetShip(c.ShipID) == nil {
			c.ShipID, c.LateSec, c.Note, ps.Dirty = "", 0, "", true
		}
	}
	for i := range ps.FleetShips {
		ship := &ps.FleetShips[i]
		c := ps.captainOf(ship.ID)
		if c == nil {
			if c = ps.captainOf(""); c == nil {
				v.Captains = append(v.Captains, w.newCaptainLocked(ps))
				c = &v.Captains[len(v.Captains)-1]
			}
			c.ShipID, c.Strength, ps.Dirty = ship.ID, catalog.StrengthFor(c, ship.Role), true
		}
		ship.CargoCapacity = math.Round(catalog.FleetShipDefs[ship.Role].CargoCapacity*(1+c.Strong(catalog.StrengthPacks))*10) / 10
	}
	for len(v.Captains) > max(catalog.Lives.Captains.Most, len(ps.FleetShips)) {
		least := -1
		for i, c := range v.Captains {
			if c.ShipID == "" && c.Crew == nil && (least < 0 || c.Hours < v.Captains[least].Hours) {
				least = i
			}
		}
		if least < 0 {
			break
		}
		v.Captains = slices.Delete(v.Captains, least, least+1)
	}
}

func (w *World) newCaptainLocked(ps *PlayerSession) catalog.Captain {
	v, manners := &ps.Lives, catalog.Lives.Captains.Manners
	v.NextCaptain++
	var m catalog.CrewMember
	for n := range 20 {
		m = newCrewMember(fmt.Sprintf("%s:captain:%d:%d", ps.ID, v.NextCaptain, n), 0, catalog.RolePilot)
		if !ps.knowsName(firstName(m)) {
			break
		}
	}
	c := catalog.Captain{Name: m.Name, Face: m.Face, Manner: manners[(v.NextCaptain+int(hashShipID(ps.ID)%100))%len(manners)].ID}
	if w.veterans {
		c.Hours = catalog.Lives.Captains.Hours[2]
	}
	return c
}

// knowsName tells whether somebody who works for the pilot has a first name.
func (ps *PlayerSession) knowsName(first string) bool {
	is := func(name string) bool { return strings.HasPrefix(name, first+" ") }
	return slices.ContainsFunc(ps.Crew.Members, func(m catalog.CrewMember) bool { return is(m.Name) }) ||
		slices.ContainsFunc(ps.Lives.Captains, func(c catalog.Captain) bool { return is(c.Name) }) ||
		slices.ContainsFunc(ps.Lives.Settled, func(s catalog.Settler) bool { return is(s.Name) })
}

func captainManner(c *catalog.Captain) catalog.CaptainManner {
	list := catalog.Lives.Captains.Manners
	return list[max(0, slices.IndexFunc(list, func(m catalog.CaptainManner) bool { return m.ID == c.Manner }))]
}

// workCaptain adds to the experience of a ship's captain, and returns how long the ship works in that time: less
// while it is late, and more when it found a shorter way.
func workCaptain(ps *PlayerSession, ship *catalog.AutomatedShip, dt float64) float64 {
	c := ps.captainOf(ship.ID)
	if c == nil {
		return dt
	}
	if !isRecalled(ship) {
		c.Hours += dt / 3600
	}
	if c.LateSec <= 0 { // what it saved comes at once
		dt, c.LateSec = dt-c.LateSec, 0
		return dt
	}
	late := math.Min(dt, c.LateSec)
	c.LateSec -= late
	return dt - late
}

// shipUpkeep is what an AI ship costs an hour.
func shipUpkeep(ps *PlayerSession, ship *catalog.AutomatedShip) float64 {
	return catalog.Rules.Fleet.UpkeepPerShipHour * (1 - ps.captainOf(ship.ID).Strong(catalog.StrengthThrifty))
}

func fleetUpkeep(ps *PlayerSession) (sum float64) {
	for i := range ps.FleetShips {
		sum += shipUpkeep(ps, &ps.FleetShips[i])
	}
	return sum
}

func (ps *PlayerSession) captainsView() []catalog.Captain {
	out := slices.Clone(ps.Lives.Captains)
	for i := range out {
		out[i].Hours, out[i].LateSec = math.Floor(out[i].Hours), math.Ceil(out[i].LateSec/60)*60
	}
	return append([]catalog.Captain{}, out...)
}

// crewCaptainLocked puts somebody from the crew in command of an AI ship. Who had it waits for the next one.
func (w *World) crewCaptainLocked(ps *PlayerSession, crewID int, shipID string) *CmdError {
	m, ship := ps.crewMember(crewID), ps.fleetShip(shipID)
	switch {
	case m == nil || ship == nil:
		return &CmdError{Code: "INVALID_INPUT", Message: "Choose somebody from your crew, and one of your AI ships."}
	case m.Skill <= len(catalog.Expeditions.Rules.SkillTrips):
		return &CmdError{Code: "FORBIDDEN", Message: firstName(*m) + " needs skill 3 first."}
	case ps.crewOut(crewID):
		return &CmdError{Code: "CONFLICT", Message: "They are on the ground. Bring them home first."}
	}
	w.manShipsLocked(ps)
	old := ps.captainOf(shipID)
	old.ShipID, old.LateSec, old.Note = "", 0, ""
	who := *m
	addLine(&who, fill(catalog.Lives.Log["captain"][0], map[string]string{"ship": ship.Name}), true)
	c := catalog.Captain{Name: who.Name, Face: who.Face, Manner: catalog.Lives.Captains.Manners[int(who.Face)%len(catalog.Lives.Captains.Manners)].ID,
		Hours: catalog.Lives.Captains.Hours[2], ShipID: shipID, Crew: &who}
	c.Strength = catalog.StrengthFor(&c, ship.Role)
	ps.Lives.Captains = append(ps.Lives.Captains, c)
	ps.Crew.Members = slices.DeleteFunc(ps.Crew.Members, func(o catalog.CrewMember) bool { return o.ID == crewID })
	ps.dropStay(crewID)
	w.manShipsLocked(ps)
	w.pushEvent(ps, "success", fmt.Sprintf("%s is captain of %s now.", who.Name, ship.Name))
	return nil
}

// captainBackLocked brings somebody who came from the crew back to it.
func (w *World) captainBackLocked(ps *PlayerSession, crewID int) *CmdError {
	at := slices.IndexFunc(ps.Lives.Captains, func(c catalog.Captain) bool { return c.Crew != nil && c.Crew.ID == crewID })
	if at < 0 {
		return &CmdError{Code: "INVALID_INPUT", Message: "Nobody like that is a captain of yours."}
	}
	if len(ps.Crew.Members) >= ps.crewRoster() {
		return &CmdError{Code: "LIMIT", Message: fmt.Sprintf("You have room for %d crew.", ps.crewRoster())}
	}
	m := *ps.Lives.Captains[at].Crew
	addLine(&m, catalog.Lives.Log["back"][0], false)
	ps.Lives.Captains = slices.Delete(ps.Lives.Captains, at, at+1)
	ps.Crew.Members = append(ps.Crew.Members, m)
	w.manShipsLocked(ps)
	w.pushEvent(ps, "success", m.Name+" is back in your crew.")
	return nil
}

// ---- What they ask

func captainWord(id string) *catalog.CaptainWord {
	for i := range catalog.Lives.Captains.Words {
		if d := &catalog.Lives.Captains.Words[i]; d.ID == id {
			return d
		}
	}
	return nil
}

// stepWordsLocked brings a word from one captain of the fleet, at most once a day and only while the pilot plays.
func (w *World) stepWordsLocked(ps *PlayerSession) {
	if now := w.now().UnixMilli(); ps.Online && !ps.FleetUnpaid && now >= ps.Lives.WordMs && ps.unreadMessages() < catalog.People.Unread {
		w.askWordLocked(ps, catalog.Lives.Captains.WordAfterHours)
	}
}

// askWordLocked has one of the captains with enough hours ask something that nobody has asked before, if anything is left.
func (w *World) askWordLocked(ps *PlayerSession, hours float64) bool {
	type ask struct {
		ship *catalog.AutomatedShip
		word *catalog.CaptainWord
	}
	d, v := &catalog.Lives.Captains, &ps.Lives
	var fresh, all []ask
	for i := range ps.FleetShips {
		ship := &ps.FleetShips[i]
		if c := ps.captainOf(ship.ID); c == nil || c.Hours < hours || isRecalled(ship) {
			continue
		}
		for j := range d.Words {
			if word := &d.Words[j]; slices.Contains(word.Roles, ship.Role) {
				all = append(all, ask{ship, word})
				if !slices.Contains(v.Words, word.ID) {
					fresh = append(fresh, ask{ship, word})
				}
			}
		}
	}
	if len(all) == 0 {
		return false
	}
	if len(fresh) == 0 { // everything has been asked once
		fresh, v.Words = all, nil
	}
	rng := ps.chance("word", v.NextLetter)
	a := fresh[rng.Int(0, len(fresh)-1)]
	c := ps.captainOf(a.ship.ID)
	l := catalog.Letter{From: c.Name, Line: "Captain of " + a.ship.Name, Face: c.Face, Kind: letterWord, About: a.ship.ID, Word: a.word.ID,
		Title: a.word.Title, Text: append(slices.Clone(a.word.Text), captainManner(c).Sign), UntilMs: w.now().UnixMilli() + int64(d.WordLastsHours*3600_000)}
	if c.Crew != nil {
		l.Role = c.Crew.Role
	}
	for _, answer := range a.word.Answers {
		l.Answers = append(l.Answers, answer.Text)
	}
	v.Words = append(v.Words, a.word.ID)
	v.WordMs = w.now().UnixMilli() + int64(rng.Int(d.WordHours[0]*60, d.WordHours[1]*60))*60_000
	w.letterComesLocked(ps, ps.writeLetter(l))
	return true
}

// answerWordLocked carries out an answer. At worst a ship is late.
func (w *World) answerWordLocked(ps *PlayerSession, l *catalog.Letter, answer int) {
	word := captainWord(l.Word)
	if word == nil || answer >= len(word.Answers) { // from before the texts changed
		return
	}
	a := word.Answers[answer]
	done := a.WordDone
	if a.Bad != nil && ps.chance("answer", l.ID).Int(1, 100) > a.Odds {
		done = *a.Bad
	}
	l.Reply = done.Reply
	ship, c := ps.fleetShip(l.About), ps.captainOf(l.About)
	var got []string
	if len(done.Goods) > 0 {
		at := catalog.CoreHomeSystemID
		if ship != nil && w.hasSystemMarket(ps, ship.HomeSystemID) {
			at = ship.HomeSystemID
		}
		for _, id := range catalog.ResourceOrder {
			if n := done.Goods[id]; n > 0 {
				ps.addToWarehouse(at, id, n)
				w.recordLedger(context.Background(), "story_gift", moveEntries("npc:story", "player:"+ps.ID, string(id), int64(n)))
			}
		}
		got = append(got, goodsText(done.Goods)+" in your warehouse in "+w.stars[at].Name+".")
	}
	if ship == nil || c == nil {
		l.Got = strings.Join(got, " ")
		return
	}
	if done.LateMin > 0 {
		c.LateSec += done.LateMin * 60
		got = append(got, fmt.Sprintf("%s runs %.0f minutes late.", ship.Name, done.LateMin))
	}
	if done.HurryMin > 0 {
		c.LateSec -= done.HurryMin * 60
		got = append(got, fmt.Sprintf("%s is %.0f minutes ahead.", ship.Name, done.HurryMin))
	}
	if done.Hours > 0 {
		c.Hours += done.Hours
		got = append(got, fmt.Sprintf("%s learned as much as in %.0f hours at work.", strings.Fields(c.Name)[0], done.Hours))
	}
	if done.Note != "" {
		c.Note = done.Note
	}
	l.Got = strings.Join(got, " ")
}
