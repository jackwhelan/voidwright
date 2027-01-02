package sim

import (
	"context"
	"encoding/json"
	"math"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// Five people who write to a pilot. A chapter comes once the pilot has done something they would do anyway,
// and waits until it is answered. docs/plans/people-and-events.md

type storyState struct {
	Did map[string]int            `json:"did,omitempty"` // what nothing else counts
	Of  map[string]*storyProgress `json:"of,omitempty"`
}

type storyProgress struct {
	Answers []int `json:"answers,omitempty"` // one for each chapter that is over
	Waiting bool  `json:"waiting,omitempty"` // the next one has come
	Read    bool  `json:"read,omitempty"`
	RestMs  int64 `json:"restMs,omitempty"` // before which the next one does not come
}

func (ps *PlayerSession) did(what string) {
	if ps.Story.Did == nil {
		ps.Story.Did = map[string]int{}
	}
	ps.Story.Did[what]++
	ps.Dirty = true
}

// storyFact is how much a pilot has done of one of catalog.StoryFacts.
func (ps *PlayerSession) storyFact(what string) int {
	flag := func(id string) int {
		if ps.MilestonesFlags[id] {
			return 1
		}
		return 0
	}
	count := func(fits func(op *catalog.OutpostState) bool) (n int) {
		for i := range ps.Outposts {
			if fits(&ps.Outposts[i]) {
				n++
			}
		}
		return n
	}
	colony := func(op *catalog.OutpostState) bool { return op.Tier == catalog.OutpostTierColony }
	switch what {
	case "sold":
		return flag("m1")
	case "upgraded":
		return flag("m2")
	case "gulf":
		return flag("m4")
	case "hauls":
		return ps.Haul.Record.Done
	case "earned":
		return int(min(ps.StatsTracker.TotalCreditsEarned, math.MaxInt32))
	case "ore":
		return ps.StatsTracker.OreMined
	case "traces":
		return len(ps.DeepNotes)
	case "veins":
		n := 0
		for _, note := range ps.DeepNotes {
			if note.Found {
				n++
			}
		}
		return n
	case "kills":
		return ps.StatsTracker.DronesDestroyed
	case "raids": // those before this was counted are in the reports
		n := 0
		for _, r := range ps.Raids.Reports {
			if r.Beaten {
				n++
			}
		}
		return max(n, ps.Story.Did[what])
	case "calls", "nests":
		return ps.Story.Did[what]
	case "trips":
		return ps.Crew.Trip
	case "relics":
		return ps.StatsTracker.RelicsRecovered
	case "holdings":
		return len(ps.Outposts)
	case "colonies":
		return count(colony)
	case "governors":
		return count(func(op *catalog.OutpostState) bool { return colony(op) && op.Governor != nil })
	case "stage":
		best := 0
		for i := range ps.Outposts {
			if op := &ps.Outposts[i]; colony(op) {
				best = max(best, op.Stage)
			}
		}
		return best
	}
	return 0
}

func (ps *PlayerSession) earnedChapter(c *catalog.StoryChapter) bool {
	return slices.ContainsFunc(c.When, func(n catalog.StoryNeed) bool { return ps.storyFact(n.What) >= n.N })
}

// next is the chapter that waits or comes next, or nil after the last.
func (s *storyProgress) next(p *catalog.PersonDef) *catalog.StoryChapter {
	if len(s.Answers) >= len(p.Chapters) {
		return nil
	}
	return &p.Chapters[len(s.Answers)]
}

func (ps *PlayerSession) storyOf(id string) *storyProgress {
	s := ps.Story.Of[id]
	if s == nil {
		s = &storyProgress{}
		if ps.Story.Of == nil {
			ps.Story.Of = map[string]*storyProgress{}
		}
		ps.Story.Of[id] = s
	}
	return s
}

// stepStoriesLocked brings the chapters that are due, but never more unread ones than a pilot wants to see at once.
func (w *World) stepStoriesLocked(ps *PlayerSession) {
	if !ps.Online || w.simulated {
		return
	}
	unread := 0
	for _, s := range ps.Story.Of {
		if s.Waiting && !s.Read {
			unread++
		}
	}
	now := w.now().UnixMilli()
	for i := range catalog.People.People {
		if unread >= catalog.People.Unread {
			return
		}
		p := &catalog.People.People[i]
		s := ps.Story.Of[p.ID]
		if s == nil {
			s = &storyProgress{}
		}
		if c := s.next(p); c == nil || s.Waiting || now < s.RestMs || !ps.earnedChapter(c) {
			continue
		}
		s = ps.storyOf(p.ID)
		s.Waiting, s.Read, ps.Dirty = true, false, true
		unread++
	}
}

// storyCommandLocked handles the commands about messages, and reports whether head is one.
func (w *World) storyCommandLocked(ps *PlayerSession, head string, raw json.RawMessage) (bool, *CmdError) {
	if head != "READ_STORY" && head != "ANSWER_STORY" {
		return false, nil
	}
	var c struct {
		Person  string `json:"person"`
		Chapter int    `json:"chapter"` // from 0, so that a second tap does not answer the next one
		Answer  int    `json:"answer"`
	}
	if json.Unmarshal(raw, &c) != nil {
		return true, &CmdError{Code: "INVALID_INPUT", Message: "Invalid command."}
	}
	p, ok := catalog.PeopleByID[c.Person]
	s := ps.Story.Of[c.Person]
	if !ok || s == nil || !s.Waiting || c.Chapter != len(s.Answers) {
		return true, &CmdError{Code: "NOT_FOUND", Message: "That message is answered already."}
	}
	if head == "READ_STORY" {
		s.Read = true
		return true, nil
	}
	chapter := s.next(&p)
	if c.Answer < 0 || c.Answer >= len(chapter.Answers) {
		return true, &CmdError{Code: "INVALID_INPUT", Message: "Unknown answer."}
	}
	s.Answers = append(s.Answers, c.Answer)
	s.Waiting, s.Read, s.RestMs = false, false, 0
	// Whoever has done it all long ago still gets a story, not a pile of letters.
	if then := s.next(&p); then != nil && ps.earnedChapter(then) {
		s.RestMs = w.now().UnixMilli() + int64(catalog.People.RestHours*3600_000)
	}
	w.giveStoryGiftLocked(ps, chapter.Gift)
	return true, nil
}

// giveStoryGiftLocked says only where a big gift is. The message with the gift says what it is.
func (w *World) giveStoryGiftLocked(ps *PlayerSession, g *catalog.StoryGift) {
	if g == nil {
		return
	}
	if g.Fuel > 0 {
		if add := min(float64(g.Fuel), w.computeStats(ps).MaxFuel-ps.Player.Fuel); add > 0 {
			ps.Player.Fuel += add
		}
	}
	if g.Big {
		at := ps.landingSystem()
		if !w.hasSystemMarket(ps, at) {
			at = catalog.CoreHomeSystemID
		}
		for _, id := range catalog.ResourceOrder {
			if n := g.Goods[id]; n > 0 {
				ps.addToWarehouse(at, id, n)
				w.recordLedger(context.Background(), "story_gift", moveEntries("npc:story", "player:"+ps.ID, string(id), int64(n)))
			}
		}
		w.pushEvent(ps, "success", "Your gift is in your warehouse in "+w.stars[at].Name+".")
	} else if len(g.Goods) > 0 {
		goods := make(map[catalog.ResourceID]int, len(g.Goods))
		for id, n := range g.Goods {
			goods[id] = n
		}
		w.landFindsLocked(ps, goods)
	}
	if g.Vein {
		w.tellOfVeinLocked(ps)
	}
}

// tellOfVeinLocked puts the nearest vein that a pilot knows nothing of on their map, as a scan would.
func (w *World) tellOfVeinLocked(ps *PlayerSession) {
	here := w.stars[ps.CurrentSystemID]
	var best *deepSite
	for _, s := range w.deepLocked().list {
		if _, known := ps.DeepNotes[s.vein.ID]; known || s.star.ID == here.ID || w.deepUnitsLocked(s) == 0 {
			continue
		}
		if best == nil || starDist(here, s.star) < starDist(here, best.star) {
			best = s
		}
	}
	if best != nil {
		w.noteDeepLocked(ps, here, best, hasResearch(ps, catalog.ResearchAnomalyMapping))
	}
}

func (ps *PlayerSession) storiesView() map[string]catalog.StoryView {
	out := make(map[string]catalog.StoryView, len(ps.Story.Of))
	for id, s := range ps.Story.Of {
		out[id] = catalog.StoryView{Answers: append([]int{}, s.Answers...), Waiting: s.Waiting, Unread: s.Waiting && !s.Read}
	}
	return out
}

// storyForTestLocked brings the next chapter at once, of whoever has told the least.
func (w *World) storyForTestLocked(ps *PlayerSession) (string, *CmdError) {
	var who *catalog.PersonDef
	waiting := false
	for i := range catalog.People.People {
		p := &catalog.People.People[i]
		s := ps.storyOf(p.ID)
		waiting = waiting || s.Waiting
		if !s.Waiting && s.next(p) != nil && (who == nil || len(s.Answers) < len(ps.Story.Of[who.ID].Answers)) {
			who = p
		}
	}
	switch {
	case who != nil:
		s := ps.storyOf(who.ID)
		s.Waiting, s.Read = true, false
		return who.Name + " wrote to you. Close this page to see it.", nil
	case waiting:
		return "", &CmdError{Code: "FORBIDDEN", Message: "Everybody waits for an answer. Answer one, then tap this again."}
	}
	return "", &CmdError{Code: "FORBIDDEN", Message: "You have heard all five stories."}
}
