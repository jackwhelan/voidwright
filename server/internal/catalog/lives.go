package catalog

import (
	"fmt"
	"math"
	"slices"
)

// The lives of a pilot's crew and of the captains of their AI ships: what they say, want and remember. The texts
// are in lives.json. docs/plans/people-and-events.md

// WishDef is something a member of the crew would like. Kind says what makes it come true: a trip to a world of the
// kind Of, a black hole ("hole"), the bottom of a way down ("deep"), the colony they come from ("home"), a place far
// from Cradle ("far") or a relic brought home ("relic").
type WishDef struct {
	ID   string   `json:"id"`
	Kind string   `json:"kind"`
	Of   string   `json:"of"`
	Name string   `json:"name"`
	How  string   `json:"how"`
	Log  string   `json:"log"`
	Told []string `json:"told"`
	Done []string `json:"done"`
}

const (
	WishWorld = "world"
	WishHole  = "hole"
	WishDeep  = "deep"
	WishHome  = "home"
	WishFar   = "far"
	WishRelic = "relic"
)

type LetterText struct {
	Title   string       `json:"title"`
	Text    []string     `json:"text"`
	Answers []WordAnswer `json:"answers"`
	Late    string       `json:"late"` // instead of a reply, if it can't be done any more
}

// WordAnswer is an answer to a letter, and what comes of it. With Odds, Bad can happen instead.
type WordAnswer struct {
	Text     string    `json:"text"`
	Odds     int       `json:"odds"`
	Epitaph  string    `json:"epitaph"`
	WordDone           // if it goes well
	Bad      *WordDone `json:"bad"`
}

type WordDone struct {
	Reply    string             `json:"reply"`
	LateMin  float64            `json:"lateMin"`  // the ship does nothing for so long
	HurryMin float64            `json:"hurryMin"` // it does so much more at once
	Goods    map[ResourceID]int `json:"goods"`
	Hours    float64            `json:"hours"` // of experience for the captain
	Note     string             `json:"note"`  // stays on the captain's page
}

// CaptainWord is something a captain asks. The last answer is the safe one, which they choose by themselves.
type CaptainWord struct {
	ID      string              `json:"id"`
	Roles   []AutomatedShipRole `json:"roles"`
	Title   string              `json:"title"`
	Text    []string            `json:"text"`
	Answers []WordAnswer        `json:"answers"`
}

const (
	StrengthQuick   = "quick"
	StrengthPacks   = "packs"
	StrengthThrifty = "thrifty"
	StrengthTough   = "tough"
)

type CaptainStrength struct {
	ID      string                       `json:"id"`
	Percent float64                      `json:"percent"` // for a veteran
	Roles   []AutomatedShipRole          `json:"roles"`
	Crew    []string                     `json:"crew"` // roles in a crew that lead to it
	Name    string                       `json:"name"`
	Text    map[AutomatedShipRole]string `json:"text"`
}

// CaptainManner is a way of talking: one line for each stage of a captain, one while they wait for a ship, and one
// that ends every word of theirs.
type CaptainManner struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Lines []string `json:"lines"`
	Waits string   `json:"waits"`
	Sign  string   `json:"sign"`
}

type livesData struct {
	LogMost        int     `json:"logMost"`
	LettersKept    int     `json:"lettersKept"`
	LetterGapMin   float64 `json:"letterGapMin"` // between two from the crew and captains together
	FriendTrips    int     `json:"friendTrips"`
	FriendOdds     int     `json:"friendOdds"` // in every choice while two friends are along
	MournHours     int     `json:"mournHours"`
	WishTrips      int     `json:"wishTrips"`
	StayTrips      int     `json:"stayTrips"`
	StayAgainTrips int     `json:"stayAgainTrips"` // after a no
	StayMost       int     `json:"stayMost"`       // in one colony
	StayMorale     float64 `json:"stayMorale"`     // for each of them
	WriteDays      [2]int  `json:"writeDays"`
	FarLY          float64 `json:"farLY"`
	HomeWithinLY   float64 `json:"homeWithinLY"`

	Log           map[string][]string `json:"log"`
	Wishes        []WishDef           `json:"wishes"`
	WishTitle     string              `json:"wishTitle"`
	WishDoneTitle string              `json:"wishDoneTitle"`
	Grief         LetterText          `json:"grief"`
	Stay          LetterText          `json:"stay"`
	Settled       []LetterText        `json:"settled"`
	Gone          LetterText          `json:"gone"`

	Captains struct {
		Hours          [3]float64        `json:"hours"` // from which a captain is new, steady and a veteran
		Names          [3]string         `json:"names"`
		Strengths      []CaptainStrength `json:"strengths"`
		Manners        []CaptainManner   `json:"manners"`
		WordAfterHours float64           `json:"wordAfterHours"` // of work
		WordHours      [2]int            `json:"wordHours"`      // from one word to the next, of the whole fleet
		WordLastsHours float64           `json:"wordLastsHours"`
		Most           int               `json:"most"` // captains a pilot can have, with and without a ship
		Words          []CaptainWord     `json:"words"`
	} `json:"captains"`
}

var (
	Lives      = mustLoad[livesData]("lives.json")
	WishesByID = index(Lives.Wishes, func(d WishDef) string { return d.ID })
)

// Captain runs an AI ship, or waits for one. Crew is set for somebody from the pilot's own crew, who can go back to it.
type Captain struct {
	Name     string      `json:"name"`
	Face     uint32      `json:"face"`
	Manner   string      `json:"manner"`
	Strength string      `json:"strength"`
	Hours    float64     `json:"hours"`            // at work
	ShipID   string      `json:"shipId,omitempty"` // without one while they wait
	LateSec  float64     `json:"lateSec,omitempty"`
	Note     string      `json:"note,omitempty"`
	Crew     *CrewMember `json:"crew,omitempty"`
}

// Share is how much of their strength a captain has: a third when new, and all of it as a veteran.
func (c *Captain) Share() float64 {
	n := 1
	for i, h := range Lives.Captains.Hours {
		if c.Hours >= h {
			n = i + 1
		}
	}
	return float64(n) / float64(len(Lives.Captains.Hours))
}

// Strong is the share by which a captain is better at something, 0 if that is not what they are good at.
func (c *Captain) Strong(at string) float64 {
	if c == nil || c.Strength != at {
		return 0
	}
	for _, s := range Lives.Captains.Strengths {
		if s.ID == at {
			return s.Percent / 100 * c.Share()
		}
	}
	return 0
}

// StrengthFor is what somebody is good at on a kind of ship, the same each time: what their work in the crew taught
// them, or else what their face was dealt.
func StrengthFor(c *Captain, role AutomatedShipRole) string {
	var fits []CaptainStrength
	for _, s := range Lives.Captains.Strengths {
		if slices.Contains(s.Roles, role) {
			if c.Crew != nil && slices.Contains(s.Crew, c.Crew.Role) {
				return s.ID
			}
			fits = append(fits, s)
		}
	}
	return fits[int(c.Face)%len(fits)].ID
}

// Letter is a message from somebody in the crew, a captain, or somebody who has settled. Held ones have not come yet.
type Letter struct {
	ID      int      `json:"id"`
	From    string   `json:"from"`
	Line    string   `json:"line"` // who they are
	Face    uint32   `json:"face"`
	Role    string   `json:"role"` // in the crew, for the colour of their suit
	Title   string   `json:"title"`
	Text    []string `json:"text"`
	Answers []string `json:"answers,omitempty"`
	Chosen  *int     `json:"chosen,omitempty"`
	Alone   bool     `json:"alone,omitempty"` // they chose by themselves
	Reply   string   `json:"reply,omitempty"`
	Got     string   `json:"got,omitempty"` // what came of it, in plain words
	Unread  bool     `json:"unread,omitempty"`

	Held    bool   `json:"held,omitempty"`
	Kind    string `json:"kind,omitempty"`
	Who     int    `json:"who,omitempty"`     // in the crew
	About   string `json:"about,omitempty"`   // a ship, colony or name
	Word    string `json:"word,omitempty"`    // in Lives.Captains.Words
	UntilMs int64  `json:"untilMs,omitempty"` // when a captain chooses by themselves
}

func (l *Letter) Open() bool { return len(l.Answers) > 0 && l.Chosen == nil }

// CrewFriend keeps the name, as a friend may have left the crew.
type CrewFriend struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// CrewLine is something that happened to somebody. Small ones are forgotten first.
type CrewLine struct {
	Text string `json:"text"`
	Big  bool   `json:"big,omitempty"`
}

// Settler is somebody from the crew who lives in a colony of the pilot now.
type Settler struct {
	CrewMember
	OutpostID string `json:"outpostId"`
	Place     string `json:"place"`
	WriteMs   int64  `json:"writeMs,omitempty"`
	Wrote     int    `json:"wrote,omitempty"`
}

// Habits are all that somebody has, their own first.
func (m *CrewMember) Habits() []CrewHabit {
	out := []CrewHabit{CrewHabits[m.Habit]}
	for _, id := range m.More {
		out = append(out, CrewHabits[id])
	}
	return out
}

// Good tells whether a habit has no bad side.
func (h CrewHabit) Good() bool {
	return h.Rest <= 0 && min(h.Camp, h.Capacity, h.Air, h.Power, h.Data, h.Odds) >= 0
}

// RestHours is how much longer somebody rests by habit.
func (m *CrewMember) RestHours() (n int) {
	for _, h := range m.Habits() {
		n += h.Rest
	}
	return n
}

// FriendsAlong tells whether two friends are on a trip, both of them on their feet.
func FriendsAlong(crew []CrewMember) bool {
	for _, m := range crew {
		for _, f := range m.Friends {
			if !m.Hurt && slices.ContainsFunc(crew, func(o CrewMember) bool { return o.ID == f.ID && !o.Hurt }) {
				return true
			}
		}
	}
	return false
}

func validateLives() error {
	d := &Lives
	if min(d.LogMost, d.LettersKept, d.FriendTrips, d.FriendOdds, d.MournHours, d.WishTrips, d.StayTrips, d.StayAgainTrips, d.StayMost, d.WriteDays[0]) < 1 ||
		d.WriteDays[1] < d.WriteDays[0] || min(d.LetterGapMin, d.StayMorale, d.FarLY, d.HomeWithinLY) <= 0 || d.WishTitle == "" || d.WishDoneTitle == "" {
		return fmt.Errorf("a rule is missing")
	}
	for _, what := range []string{"first", "hurt", "fetched", "hall", "cave", "mine", "tube", "relic", "goal", "skill", "friends", "lost", "captain", "back"} {
		if len(d.Log[what]) == 0 {
			return fmt.Errorf("no line for %q", what)
		}
	}
	if len(d.Log["skill"]) != len(Expeditions.Rules.SkillTrips) {
		return fmt.Errorf("a line is needed for each level of skill")
	}
	for _, w := range d.Wishes {
		if !slices.Contains([]string{WishWorld, WishHole, WishDeep, WishHome, WishFar, WishRelic}, w.Kind) || w.Name == "" || w.How == "" || w.Log == "" || len(w.Told) == 0 || len(w.Done) == 0 {
			return fmt.Errorf("wish %q is incomplete", w.ID)
		}
		if w.Kind == WishWorld && !slices.ContainsFunc(Planets.Worlds, func(o WorldDef) bool { return o.Name == w.Of }) {
			return fmt.Errorf("wish %q is about the unknown world %q", w.ID, w.Of)
		}
	}
	if len(WishesByID) != len(d.Wishes) || len(d.Wishes) < Expeditions.Rules.Roster {
		return fmt.Errorf("too few wishes")
	}
	for _, t := range append([]LetterText{d.Grief, d.Stay, d.Gone}, d.Settled...) {
		if t.Title == "" || len(t.Text) == 0 {
			return fmt.Errorf("letter %q is incomplete", t.Title)
		}
	}
	if len(d.Grief.Answers) != 2 || len(d.Stay.Answers) != 2 || len(d.Settled) == 0 {
		return fmt.Errorf("letters need two answers")
	}
	c := &d.Captains
	if c.Hours[0] != 0 || c.Hours[1] <= 0 || c.Hours[2] <= c.Hours[1] || c.WordAfterHours <= 0 || c.WordHours[0] < 24 || c.WordHours[1] < c.WordHours[0] ||
		c.WordLastsHours <= 0 || c.WordLastsHours > float64(c.WordHours[0]) || c.Most < 1 {
		return fmt.Errorf("the captains lack a rule")
	}
	words := map[AutomatedShipRole]int{}
	for _, role := range []AutomatedShipRole{RoleMiner, RoleHauler, RoleEscort} {
		if !slices.ContainsFunc(c.Strengths, func(s CaptainStrength) bool {
			return slices.Contains(s.Roles, role) && s.Text[role] != "" && s.Percent > 0
		}) {
			return fmt.Errorf("captains of a %s are good at nothing", role)
		}
	}
	for _, m := range c.Manners {
		if m.Name == "" || len(m.Lines) != len(c.Hours) || m.Waits == "" || m.Sign == "" {
			return fmt.Errorf("manner %q is incomplete", m.ID)
		}
	}
	for _, w := range c.Words {
		if w.Title == "" || len(w.Text) == 0 || len(w.Answers) != 2 {
			return fmt.Errorf("word %q is incomplete", w.ID)
		}
		for _, r := range w.Roles {
			words[r]++
		}
		for i, a := range w.Answers {
			if a.Text == "" || a.Reply == "" || (a.Bad != nil) != (a.Odds > 0) || i == len(w.Answers)-1 && (a.Bad != nil || a.LateMin > 0) {
				return fmt.Errorf("word %q needs a reply to each answer, and a safe one at the end", w.ID)
			}
			for _, done := range []*WordDone{&a.WordDone, a.Bad} {
				if done == nil {
					continue
				}
				worth := 0.0
				for id, n := range done.Goods {
					if Resources[id].ID == "" || n < 1 {
						return fmt.Errorf("word %q gives unknown %q", w.ID, id)
					}
					worth += float64(n) * float64(Resources[id].BasePrice)
				}
				if done.Reply == "" || worth > 800 || math.Max(done.LateMin, done.HurryMin) > 60 {
					return fmt.Errorf("word %q gives or takes too much", w.ID)
				}
			}
		}
	}
	for _, role := range []AutomatedShipRole{RoleMiner, RoleHauler, RoleEscort} {
		if words[role] < 3 {
			return fmt.Errorf("captains of a %s have little to say", role)
		}
	}
	return nil
}
