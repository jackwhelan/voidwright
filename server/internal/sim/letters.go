package sim

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

// Letters from the crew, the captains of AI ships and those who have settled. They share the limit on unread
// messages with the five people in people.go. What makes somebody write is in crew_lives.go and captains.go.

type livesState struct {
	Captains    []catalog.Captain `json:"captains,omitempty"`
	NextCaptain int               `json:"nextCaptain,omitempty"`
	Letters     []catalog.Letter  `json:"letters,omitempty"`
	NextLetter  int               `json:"nextLetter,omitempty"`
	LetterMs    int64             `json:"letterMs,omitempty"` // before which no other held letter comes
	WordMs      int64             `json:"wordMs,omitempty"`   // the same for a captain's word
	Words       []string          `json:"words,omitempty"`    // that captains have said already
	Settled     []catalog.Settler `json:"settled,omitempty"`
	WriteMs     int64             `json:"writeMs,omitempty"` // when one of them writes
	Wrote       int               `json:"wrote,omitempty"`
	Together    map[string]int    `json:"together,omitempty"` // trips that two of the crew came home from
}

const (
	letterWord  = "word"
	letterGrief = "grief"
	letterStay  = "stay"
)

func fill(text string, with map[string]string) string {
	for k, v := range with {
		text = strings.ReplaceAll(text, "{"+k+"}", v)
	}
	return text
}

func fillAll(lines []string, with map[string]string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = fill(l, with)
	}
	return out
}

// chance seeds something in the lives of a pilot's people, by what it is about.
func (ps *PlayerSession) chance(about string, n int) *prng.SeededRng {
	return prng.NewSeededRng(prng.HashString(fmt.Sprintf("%s:%s:%d", ps.ID, about, n)))
}

// unreadMessages counts those from everybody.
func (ps *PlayerSession) unreadMessages() int {
	n := 0
	for _, s := range ps.Story.Of {
		if s.Waiting && !s.Read {
			n++
		}
	}
	for i := range ps.Lives.Letters {
		if l := &ps.Lives.Letters[i]; l.Unread && !l.Held {
			n++
		}
	}
	return n
}

// writeLetter keeps a letter until there is room for it among the unread ones.
func (ps *PlayerSession) writeLetter(l catalog.Letter) *catalog.Letter {
	v := &ps.Lives
	v.NextLetter++
	l.ID, l.Held, l.Unread = v.NextLetter, true, true
	if len(v.Letters) >= catalog.Lives.LettersKept {
		old := slices.IndexFunc(v.Letters, func(o catalog.Letter) bool { return !o.Held && !o.Unread && !o.Open() })
		v.Letters = slices.Delete(v.Letters, max(0, old), max(0, old)+1)
	}
	v.Letters = append(v.Letters, l)
	ps.Dirty = true
	return &v.Letters[len(v.Letters)-1]
}

func letterFrom(m *catalog.CrewMember, kind string, t catalog.LetterText, with map[string]string) catalog.Letter {
	l := catalog.Letter{From: m.Name, Line: catalog.CrewRoles[m.Role].Name + " in your crew", Face: m.Face, Role: m.Role, Kind: kind, Who: m.ID,
		Title: fill(t.Title, with), Text: fillAll(t.Text, with)}
	for _, a := range t.Answers {
		l.Answers = append(l.Answers, a.Text)
	}
	return l
}

// stepLettersLocked lets the oldest held letter come, and captains choose who have waited long enough.
func (w *World) stepLettersLocked(ps *PlayerSession) {
	now := w.now().UnixMilli()
	for i := range ps.Lives.Letters {
		if l := &ps.Lives.Letters[i]; l.Kind == letterWord && l.Open() && now >= l.UntilMs {
			safe := len(l.Answers) - 1
			l.Chosen, l.Alone, l.Unread, ps.Dirty = &safe, true, false, true
			if word := captainWord(l.Word); word != nil {
				l.Reply = word.Answers[safe].Reply
			}
		}
	}
	if !ps.Online || now < ps.Lives.LetterMs || ps.unreadMessages() >= catalog.People.Unread {
		return
	}
	for i := range ps.Lives.Letters {
		if l := &ps.Lives.Letters[i]; l.Held {
			w.letterComesLocked(ps, l)
			return
		}
	}
}

func (w *World) letterComesLocked(ps *PlayerSession, l *catalog.Letter) {
	l.Held, ps.Dirty = false, true
	ps.Lives.LetterMs = w.now().UnixMilli() + int64(catalog.Lives.LetterGapMin*60_000)
}

func (ps *PlayerSession) lettersView() []catalog.Letter {
	out := []catalog.Letter{}
	for _, l := range ps.Lives.Letters {
		if !l.Held {
			l.Kind, l.Who, l.About, l.Word, l.UntilMs = "", 0, "", "", 0
			out = append(out, l)
		}
	}
	return out
}

// livesCommandLocked handles the commands about letters, and about crew who take an AI ship. It reports whether head is one.
func (w *World) livesCommandLocked(ps *PlayerSession, head string, raw json.RawMessage) (bool, *CmdError) {
	if head != "READ_LETTER" && head != "ANSWER_LETTER" && head != "CREW_CAPTAIN" {
		return false, nil
	}
	var c struct {
		ID     int    `json:"id"`
		Answer int    `json:"answer"`
		CrewID int    `json:"crewId"`
		ShipID string `json:"shipId"`
	}
	if json.Unmarshal(raw, &c) != nil {
		return true, &CmdError{Code: "INVALID_INPUT", Message: "Invalid command."}
	}
	if head == "CREW_CAPTAIN" {
		if c.ShipID == "" {
			return true, w.captainBackLocked(ps, c.CrewID)
		}
		return true, w.crewCaptainLocked(ps, c.CrewID, c.ShipID)
	}
	at := slices.IndexFunc(ps.Lives.Letters, func(l catalog.Letter) bool { return l.ID == c.ID && !l.Held })
	if at < 0 {
		return true, &CmdError{Code: "NOT_FOUND", Message: "That message is gone."}
	}
	l := &ps.Lives.Letters[at]
	if head == "READ_LETTER" {
		l.Unread = false
		return true, nil
	}
	if !l.Open() {
		return true, &CmdError{Code: "NOT_FOUND", Message: "That message is answered already."}
	}
	if c.Answer < 0 || c.Answer >= len(l.Answers) {
		return true, &CmdError{Code: "INVALID_INPUT", Message: "Unknown answer."}
	}
	l.Chosen, l.Unread = &c.Answer, false
	switch l.Kind {
	case letterWord:
		w.answerWordLocked(ps, l, c.Answer)
	case letterGrief:
		a := catalog.Lives.Grief.Answers[c.Answer]
		l.Reply = a.Reply
		for i, line := range slices.Backward(ps.Crew.Memorial) {
			if strings.HasPrefix(line, l.About+",") {
				ps.Crew.Memorial[i] = line + ": " + a.Epitaph
				break
			}
		}
	case letterStay:
		w.answerStayLocked(ps, l, c.Answer)
	}
	return true, nil
}

// goodsText names goods, such as "2 Circuitry and 3 Food".
func goodsText(goods map[catalog.ResourceID]int) string {
	var out []string
	for _, id := range slices.Sorted(maps.Keys(goods)) {
		out = append(out, fmt.Sprintf("%d %s", goods[id], catalog.Resources[id].Name))
	}
	return strings.Join(out, " and ")
}
