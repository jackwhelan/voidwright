package sim

import (
	"fmt"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

func answerStory(t *testing.T, w *World, id, person string, answer int) {
	t.Helper()
	n := len(w.players[id].Story.Of[person].Answers)
	do(t, w, id, fmt.Sprintf(`{"type":"READ_STORY","person":%q,"chapter":%d}`, person, n))
	do(t, w, id, fmt.Sprintf(`{"type":"ANSWER_STORY","person":%q,"chapter":%d,"answer":%d}`, person, n, answer))
}

func storyWorld(t *testing.T) (*World, *PlayerSession, *time.Time) {
	t.Helper()
	w := tollWorld(t)
	now := time.UnixMilli(1_900_000_000_000)
	w.now = func() time.Time { return now }
	ps := w.players["worker"]
	ps.Online = true
	return w, ps, &now
}

// makeFact gives a pilot so much of what a chapter waits for.
func makeFact(t *testing.T, ps *PlayerSession, what string, n int) {
	t.Helper()
	colony := func(stage int) {
		ps.Outposts = append(ps.Outposts, catalog.OutpostState{ID: fmt.Sprint("story-", len(ps.Outposts)), Tier: catalog.OutpostTierColony, Stage: stage, Governor: &catalog.Governor{}})
	}
	switch what {
	case "sold":
		ps.MilestonesFlags["m1"] = true
	case "upgraded":
		ps.MilestonesFlags["m2"] = true
	case "gulf":
		ps.MilestonesFlags["m4"] = true
	case "hauls":
		ps.Haul.Record.Done = n
	case "earned":
		ps.StatsTracker.TotalCreditsEarned = int64(n)
	case "ore":
		ps.StatsTracker.OreMined = n
	case "traces", "veins":
		for i := range n {
			ps.noteDeep(fmt.Sprint("story-", i), deepNote{Found: what == "veins"})
		}
	case "kills":
		ps.StatsTracker.DronesDestroyed = n
	case "raids", "calls", "nests":
		for range n {
			ps.did(what)
		}
	case "trips":
		ps.Crew.Trip = n
	case "relics":
		ps.StatsTracker.RelicsRecovered = n
	case "holdings", "colonies", "governors":
		for range n {
			colony(1)
		}
	case "stage":
		colony(n)
	default:
		t.Fatalf("no way to reach %q", what)
	}
}

// Every chapter comes by each of the things that can bring it, and both answers lead to an ending.
func TestStoriesCanBeTold(t *testing.T) {
	for _, p := range catalog.People.People {
		for way := range 3 {
			for answer := range 2 {
				w, ps, now := storyWorld(t)
				for i, c := range p.Chapters {
					*now = now.Add(time.Duration(catalog.People.RestHours * float64(time.Hour)))
					need := c.When[min(way, len(c.When)-1)]
					if s := ps.Story.Of[p.ID]; !ps.earnedChapter(&c) {
						if w.stepStoriesLocked(ps); s != nil && s.Waiting {
							t.Errorf("%s %d came before %+v", p.ID, i+1, need)
						}
						makeFact(t, ps, need.What, need.N)
					}
					w.stepStoriesLocked(ps)
					if s := ps.Story.Of[p.ID]; s == nil || !s.Waiting {
						t.Fatalf("%s %d did not come with %+v", p.ID, i+1, need)
					}
					answerStory(t, w, ps.ID, p.ID, answer)
				}
				w.stepStoriesLocked(ps)
				if v := ps.storiesView()[p.ID]; v.Waiting || len(v.Answers) != len(p.Chapters) || v.Answers[3] != answer {
					t.Errorf("%s ends with %+v", p.ID, v)
				}
			}
		}
	}
}

func TestStoriesNeverPileUp(t *testing.T) {
	w, ps, now := storyWorld(t)
	for _, f := range []string{"sold", "ore", "kills", "trips", "stage", "gulf", "hauls"} {
		makeFact(t, ps, f, 100_000)
	}
	unread := func() (n int) {
		w.stepStoriesLocked(ps)
		for _, v := range ps.storiesView() {
			if v.Unread {
				n++
			}
		}
		return n
	}
	if n := unread(); n != catalog.People.Unread {
		t.Fatalf("%d unread", n)
	}
	// Reading one makes room for somebody else, and answering doesn't bring the next chapter on the same day.
	answerStory(t, w, ps.ID, "maren", 0)
	if n := unread(); n != catalog.People.Unread || ps.Story.Of["maren"].Waiting || !ps.Story.Of["sethi"].Waiting {
		t.Errorf("%d unread, %+v", n, ps.storiesView())
	}
	*now = now.Add(24 * time.Hour)
	do(t, w, ps.ID, `{"type":"READ_STORY","person":"rook","chapter":0}`)
	if w.stepStoriesLocked(ps); !ps.Story.Of["maren"].Waiting {
		t.Error("the second chapter did not come a day later")
	}
	// A second tap on an answer changes nothing.
	refused(t, w, ps.ID, `{"type":"ANSWER_STORY","person":"maren","chapter":0,"answer":1}`, "NOT_FOUND")
	refused(t, w, ps.ID, `{"type":"ANSWER_STORY","person":"maren","chapter":1,"answer":2}`, "INVALID_INPUT")
	refused(t, w, ps.ID, `{"type":"READ_STORY","person":"nobody","chapter":0}`, "NOT_FOUND")
}

func TestStoryGifts(t *testing.T) {
	w, ps, _ := storyWorld(t)
	makeFact(t, ps, "sold", 1)
	w.stepStoriesLocked(ps)
	full := w.computeStats(ps).MaxFuel
	ps.Player.Fuel = full - 5
	answerStory(t, w, ps.ID, "maren", 0)
	if ps.Player.Fuel != full {
		t.Errorf("%.0f of %.0f fuel", ps.Player.Fuel, full)
	}
	notes := len(ps.DeepNotes)
	w.giveStoryGiftLocked(ps, &catalog.StoryGift{Vein: true, Goods: map[catalog.ResourceID]int{catalog.ResourceHiveCore: 1}})
	if len(ps.DeepNotes) != notes+1 || ps.Player.Cargo[catalog.ResourceHiveCore]+ps.Warehouses[ps.CurrentSystemID][catalog.ResourceHiveCore] != 1 {
		t.Errorf("gifts: %v, %v", ps.DeepNotes, ps.Player.Cargo)
	}

	// The big ones go to a warehouse: here if there is a market, or at Cradle.
	for _, at := range []string{ps.CurrentSystemID, "cluster-vela-1"} {
		ps.CurrentSystemID = at
		for _, p := range catalog.People.People {
			w.giveStoryGiftLocked(ps, p.Chapters[len(p.Chapters)-1].Gift)
		}
	}
	for _, p := range catalog.People.People {
		for id, n := range p.Chapters[len(p.Chapters)-1].Gift.Goods {
			if got := ps.Warehouses[catalog.CoreHomeSystemID][id]; got != 2*n {
				t.Errorf("%d %s of %s at Cradle, want %d", got, id, p.ID, 2*n)
			}
		}
	}
}
