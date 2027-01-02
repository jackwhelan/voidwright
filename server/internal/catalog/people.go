package catalog

import (
	"fmt"
	"slices"
)

// The people who write to a pilot. Their texts are in people.json, which the client reads too.

// StoryFacts are what a chapter can wait for. Each only ever grows, or can be reached again, so no story gets stuck.
var StoryFacts = []string{"sold", "upgraded", "gulf", "hauls", "earned", "ore", "traces", "veins", "kills", "raids", "calls", "nests", "trips", "relics", "holdings", "colonies", "stage", "governors"}

type StoryNeed struct {
	What string `json:"what"`
	N    int    `json:"n"`
}

type StoryAnswer struct {
	Text  string `json:"text"`
	Reply string `json:"reply"` // what they say to it
}

// StoryGift comes with an answer, whichever it is.
type StoryGift struct {
	Fuel  int                `json:"fuel,omitempty"`
	Goods map[ResourceID]int `json:"goods,omitempty"`
	Big   bool               `json:"big,omitempty"`  // the end of a story: the goods go to a warehouse, where no drone can get them
	Vein  bool               `json:"vein,omitempty"` // the nearest hidden ore that the pilot knows nothing of
}

type StoryChapter struct {
	Title   string        `json:"title"`
	When    []StoryNeed   `json:"when"` // any of them
	Text    []string      `json:"text"`
	Endings [][]string    `json:"endings,omitempty"` // instead of Text, by the answer that counts
	Counts  bool          `json:"counts,omitempty"`  // the answer is remembered
	Answers []StoryAnswer `json:"answers"`
	Gift    *StoryGift    `json:"gift,omitempty"`
}

type PersonDef struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Role     string         `json:"role"`
	Chapters []StoryChapter `json:"chapters"`
}

type peopleData struct {
	Unread    int         `json:"unread"`    // messages at a time, of everybody together
	RestHours float64     `json:"restHours"` // before a chapter that the pilot had already earned
	People    []PersonDef `json:"people"`
}

var (
	People     = mustLoad[peopleData]("people.json")
	PeopleByID = index(People.People, func(p PersonDef) string { return p.ID })
)

// StoryView is how far a pilot is with one person.
type StoryView struct {
	Answers []int `json:"answers"`           // one for each chapter that is over
	Waiting bool  `json:"waiting,omitempty"` // the next one has come
	Unread  bool  `json:"unread,omitempty"`
}

func validatePeople() error {
	if People.Unread < 1 || People.RestHours <= 0 || len(People.People) == 0 {
		return fmt.Errorf("people.json lacks a rule")
	}
	for _, p := range People.People {
		if p.Name == "" || p.Role == "" || len(p.Chapters) == 0 {
			return fmt.Errorf("person %q needs a name, a role and chapters", p.ID)
		}
		counted := 0 // answers of the choice that counts, once it was made
		for i, c := range p.Chapters {
			at := fmt.Sprintf("chapter %d of %q", i+1, p.ID)
			if c.Title == "" || len(c.When) == 0 || len(c.Answers) != 2 {
				return fmt.Errorf("%s needs a title, something to wait for and two answers", at)
			}
			for _, n := range c.When {
				if n.N < 1 || !slices.Contains(StoryFacts, n.What) {
					return fmt.Errorf("%s waits for unknown %q", at, n.What)
				}
			}
			for _, a := range c.Answers {
				if a.Text == "" || a.Reply == "" {
					return fmt.Errorf("%s has an empty answer", at)
				}
			}
			if (len(c.Text) == 0) == (len(c.Endings) == 0) || len(c.Endings) > 0 && len(c.Endings) != counted {
				return fmt.Errorf("%s needs a text, or an ending for each answer that counted before", at)
			}
			if c.Counts {
				counted = len(c.Answers)
			}
			if last := i == len(p.Chapters)-1; last != (c.Gift != nil && c.Gift.Big) {
				return fmt.Errorf("%s: each story ends with its one big gift", at)
			}
			if c.Gift != nil {
				for id, n := range c.Gift.Goods {
					if _, ok := Resources[id]; !ok || n < 1 {
						return fmt.Errorf("%s gives unknown %q", at, id)
					}
				}
			}
		}
	}
	return nil
}
