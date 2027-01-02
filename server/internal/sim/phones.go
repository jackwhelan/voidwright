package sim

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// Messages to phones, when the server has a push service. What a pilot is told is the list from ahead.go. The
// server takes it once they have left and sends each message when it is due, so it stops when they play on any
// device, and waits while the server is down. Without a push service the app sets them like alarms instead.
// docs/plans/notifications.md

const (
	maxPhones = 5
	// The app says the same: QUIET_FROM, QUIET_TO, EVENING, LEAST_WARNING and HOUR in phone-alerts.ts.
	quietFrom, quietTo = 22, 8
	quietEvening       = 30 * time.Minute
	leastWarning       = 30 * time.Minute
	doneTogether       = time.Hour
	// What others did while the pilot was away is told at most this often.
	newsEverySec = 3600.0
	tryEverySec  = 10.0
)

// phone is a device that a pilot wants messages on.
type phone struct {
	Token  string  `json:"token"` // its address at the push service
	Colony bool    `json:"colony,omitempty"`
	Raid   bool    `json:"raid,omitempty"`
	Done   bool    `json:"done,omitempty"`
	Quiet  bool    `json:"quiet,omitempty"`
	Zone   string  `json:"zone"`
	Hour12 bool    `json:"hour12,omitempty"`
	Told   float64 `json:"told,omitempty"` // up to what time of this absence it has heard everything
	next   float64 // before which there is nothing to look for
}

func (p *phone) wants(kind string) bool {
	return kind == catalog.AheadColony && p.Colony || kind == catalog.AheadRaid && p.Raid || kind == catalog.AheadDone && p.Done
}

// PhoneMessage is one to send now.
type PhoneMessage struct {
	Pilot, Token      string
	Kind, Title, Text string
	Tag               string    // a later message with the same tag replaces it
	Until             time.Time // when it is no use any more; zero if it stays true
	told              float64
	absence           int // which one it belongs to
}

// SetPush says that there is a push service, so that apps register with it.
func (w *World) SetPush(on bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.push = on
}

func (w *World) setPhoneLocked(ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c phone
	if json.Unmarshal(raw, &c) != nil || c.Token == "" || len(c.Token) > 1024 || !utf8.ValidString(c.Token) {
		return &CmdError{Code: "INVALID_INPUT", Message: "Invalid phone."}
	}
	if _, err := w.zoneLocked(c.Zone); err != nil {
		c.Zone = "UTC"
	}
	if !w.push {
		return &CmdError{Code: "FORBIDDEN", Message: "This server sends no notifications."}
	}
	c.Told = 0
	same := func(p phone) bool { return p.Token == c.Token }
	for _, other := range w.players { // somebody else signed in on that phone before
		if slices.ContainsFunc(other.Phones, same) {
			other.Phones = slices.DeleteFunc(other.Phones, same)
			other.Dirty = true
		}
	}
	if c.Colony || c.Raid || c.Done {
		ps.Phones = append(ps.Phones, c)
		ps.Phones = ps.Phones[max(0, len(ps.Phones)-maxPhones):]
	}
	ps.Dirty = true
	return nil
}

// tryPhoneLocked sends a message at once, to see that they arrive.
func (w *World) tryPhoneLocked(ps *PlayerSession) *CmdError {
	if len(ps.Phones) == 0 || !w.push {
		return &CmdError{Code: "FORBIDDEN", Message: "This server has no phone of yours to send to."}
	}
	if w.simTime < ps.phoneTryAt {
		return &CmdError{Code: "RATE_LIMITED", Message: "One is on its way. Wait a moment."}
	}
	ps.phoneTryAt = w.simTime + tryEverySec
	for _, p := range ps.Phones {
		w.phoneTries = append(w.phoneTries, PhoneMessage{Pilot: ps.ID, Token: p.Token, Kind: catalog.AheadColony, Tag: "online-try",
			Title: "Notifications work", Text: "The server can reach this phone while the game is closed.", Until: w.now().Add(time.Hour)})
	}
	return nil
}

// tellAwayLocked is for what others did, which nobody could foretell.
func (w *World) tellAwayLocked(ps *PlayerSession, title, text string) {
	if ps == nil || ps.Online || len(ps.Phones) == 0 {
		return
	}
	w.planAwayLocked(ps)
	at := (math.Floor(ps.OfflineSec/newsEverySec) + 1) * newsEverySec
	ps.AwayPlan = append(ps.AwayPlan, catalog.AheadNote{Kind: catalog.AheadDone, InSec: at, Title: title, Text: text})
	for i := range ps.Phones {
		ps.Phones[i].next = 0
	}
	ps.Dirty = true
}

// tellFilledLocked tells the owner of an offer that is used up.
func (w *World) tellFilledLocked(o *catalog.MarketOrder) {
	if o.Remaining > 0 {
		return
	}
	what, verb := catalog.Resources[o.ResourceID].Name, "sold"
	if o.Side != "sell" {
		verb = "bought"
	}
	w.tellAwayLocked(w.players[o.OwnerID], fmt.Sprintf("You %s %d %s", verb, o.Quantity, what), "Your offer on the exchange is complete.")
}

// planAwayLocked keeps what will happen to a pilot who has just left, in seconds since then.
func (w *World) planAwayLocked(ps *PlayerSession) {
	if ps.AwayPlan != nil {
		return
	}
	ps.AwayPlan = w.workOutAheadLocked(ps)
	ps.absence++
	for i := range ps.AwayPlan {
		n := &ps.AwayPlan[i]
		n.InSec += ps.OfflineSec
		if n.BySec > 0 {
			n.BySec += ps.OfflineSec
		}
	}
	for i := range ps.Phones {
		ps.Phones[i].Told, ps.Phones[i].next = 0, 0
	}
	ps.Dirty = true
}

func (ps *PlayerSession) forgetAwayPlan() {
	if ps.AwayPlan != nil {
		ps.AwayPlan, ps.Dirty = nil, true
	}
}

// PhoneMessagesDue is what to send now. Report each with PhoneTold before asking again.
func (w *World) PhoneMessagesDue() []PhoneMessage {
	w.mu.Lock()
	defer w.mu.Unlock()
	now, out := w.now(), w.phoneTries
	w.phoneTries = nil
	for _, ps := range w.players {
		if ps.Online || len(ps.Phones) == 0 || ps.BannedUntilMs > now.UnixMilli() {
			continue
		}
		w.planAwayLocked(ps)
		for i := range ps.Phones {
			p := &ps.Phones[i]
			if ps.OfflineSec < p.next {
				continue
			}
			p.next = math.Inf(1)
			zone, err := w.zoneLocked(p.Zone)
			if err != nil {
				zone = time.UTC
			}
			left := now.Add(-seconds(ps.OfflineSec)).In(zone)
			last, due := 0.0, false
			for _, a := range planPhone(ps.AwayPlan, left, p) {
				at := math.Max(a.at.Sub(left).Seconds(), last+1) // two of them never count as one
				last = at
				if at <= p.Told {
					continue
				}
				if at > ps.OfflineSec {
					if !due {
						p.next = at
					}
					break
				}
				p.next, due = 0, true // until it is reported
				m := PhoneMessage{Pilot: ps.ID, Token: p.Token, Kind: a.Kind, Title: a.Title, Text: a.Text, Tag: fmt.Sprintf("online-%s-%.0f", a.Kind, at), told: at, absence: ps.absence}
				if a.BySec > 0 {
					m.Until = left.Add(seconds(a.BySec))
				}
				out = append(out, m)
			}
		}
	}
	return out
}

// PhoneTold says that a message was sent, or that its phone is not there any more. Sending takes a while, so
// the pilot may have played and left again since: then it says nothing about the messages of this absence.
func (w *World) PhoneTold(m PhoneMessage, gone bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	ps := w.players[m.Pilot]
	if ps == nil {
		return
	}
	if gone {
		ps.Phones = slices.DeleteFunc(ps.Phones, func(p phone) bool { return p.Token == m.Token })
	}
	for i := range ps.Phones {
		if p := &ps.Phones[i]; p.Token == m.Token && ps.AwayPlan != nil && ps.absence == m.absence {
			p.Told = math.Max(p.Told, m.told)
		}
	}
	ps.Dirty = true
}

func seconds(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

func (w *World) zoneLocked(name string) (*time.Location, error) {
	if z := w.zones[name]; z != nil {
		return z, nil
	}
	if len(name) > 64 {
		return nil, fmt.Errorf("no such time zone")
	}
	z, err := time.LoadLocation(name)
	if err != nil {
		return nil, err
	}
	if name == "Local" {
		z = time.UTC
	}
	if w.zones == nil {
		w.zones = map[string]*time.Location{}
	}
	w.zones[name] = z
	return z, nil
}

type phoneNote struct {
	catalog.AheadNote
	at time.Time
}

// planPhone is planAlerts in phone-alerts.ts: what to show and when, for somebody who left then. The two are
// held together by TestPhonePlans.
func planPhone(ahead []catalog.AheadNote, left time.Time, p *phone) (out []phoneNote) {
	var notes, done []phoneNote
	for _, n := range ahead {
		if !p.wants(n.Kind) {
			continue
		}
		at, by := left.Add(seconds(n.InSec)), time.Time{}
		if n.BySec > 0 {
			by = left.Add(seconds(n.BySec))
		}
		if from, to, quiet := quietAround(at); quiet && p.Quiet {
			if by.IsZero() || by.Sub(to) >= leastWarning {
				at = to
			} else {
				at = from.Add(-quietEvening)
			}
			if at.Before(left) {
				continue
			}
		}
		n.Text = strings.ReplaceAll(n.Text, catalog.AheadTime, clockText(by, at, p.Hour12))
		notes = append(notes, phoneNote{n, at})
	}
	byTime := func(a, b phoneNote) int { return a.at.Compare(b.at) }
	slices.SortStableFunc(notes, byTime)
	flush := func() {
		if len(done) == 0 {
			return
		}
		last := done[len(done)-1]
		if len(done) > 1 {
			var titles []string
			for _, d := range done {
				titles = append(titles, d.Title)
			}
			last.Title, last.Text = "News from your empire", strings.Join(titles, ". ")+"."
		}
		out, done = append(out, last), nil
	}
	for _, n := range notes {
		if n.Kind != catalog.AheadDone {
			out = append(out, n)
			continue
		}
		if len(done) > 0 && n.at.Sub(done[0].at) > doneTogether {
			flush()
		}
		done = append(done, n)
	}
	flush()
	slices.SortStableFunc(out, byTime)
	return out
}

func quietAround(at time.Time) (from, to time.Time, quiet bool) {
	y, m, d := at.Date()
	if h := at.Hour(); h >= quietTo && h < quietFrom {
		return from, to, false
	} else if h < quietTo {
		d--
	}
	return time.Date(y, m, d, quietFrom, 0, 0, 0, at.Location()), time.Date(y, m, d+1, quietTo, 0, 0, 0, at.Location()), true
}

func clockText(at, readAt time.Time, hour12 bool) string {
	layout := "15:04"
	if hour12 {
		layout = "3:04 PM"
	}
	if at.YearDay() != readAt.YearDay() || at.Year() != readAt.Year() {
		layout += " on Monday"
	}
	return at.Format(layout)
}
