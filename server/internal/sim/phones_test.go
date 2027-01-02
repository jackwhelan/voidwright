package sim

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

const addPhone = `{"type":"SET_PHONE","token":"%s","colony":true,"raid":true,"done":%t,"quiet":%t,"zone":"Europe/Dublin"}`

// timeAway lets time pass for a pilot who is gone, without what else happens in it.
func timeAway(w *World, clock *time.Time, ps *PlayerSession, sec float64) {
	ps.OfflineSec += sec
	*clock = clock.Add(seconds(sec))
}

func withPhone(t *testing.T, done, quiet bool) (*World, *PlayerSession, *time.Time) {
	w, ps, op, _ := town(t)
	clock := time.Date(2027, 1, 4, 12, 0, 0, 0, time.UTC)
	w.now = func() time.Time { return clock }
	op.Stocked, op.Storage, op.Neglect = true, map[catalog.ResourceID]int{partID: 1000}, 0
	w.SetPush(true)
	do(t, w, ps.ID, fmt.Sprintf(addPhone, "phone", done, quiet))
	return w, ps, &clock
}

func leave(w *World, ps *PlayerSession) { ps.Online, ps.OfflineSec = false, 0 }

func TestPhoneHearsEverythingOnce(t *testing.T) {
	w, ps, clock := withPhone(t, false, false)
	want := notesOf(w, ps, catalog.AheadColony)
	if len(want) < 3 {
		t.Fatal(want)
	}
	if len(w.PhoneMessagesDue()) != 0 {
		t.Error("told while playing")
	}
	leave(w, ps)
	var titles []string
	for i := 0; ps.OfflineSec < want[len(want)-1].InSec+7200; i++ {
		due := w.PhoneMessagesDue()
		if again := w.PhoneMessagesDue(); len(again) != len(due) {
			t.Fatal("forgotten before it was reported")
		}
		for _, m := range due {
			if m.Token != "phone" || !strings.HasPrefix(m.Tag, "online-colony-") {
				t.Errorf("%+v", m)
			}
			titles = append(titles, m.Title)
			w.PhoneTold(m, false)
		}
		if i%2 == 0 { // a restart
			js, _, err := w.marshalPlayerState(ps)
			var saved persistedPlayerState
			if err != nil || json.Unmarshal([]byte(js), &saved) != nil {
				t.Fatal(err)
			}
			ps.Phones, ps.AwayPlan = saved.Phones, saved.AwayPlan
			*clock = clock.Add(time.Hour)
		}
		timeAway(w, clock, ps, 1800)
	}
	var expect []string
	for _, n := range want {
		expect = append(expect, n.Title)
	}
	if !slices.Equal(titles, expect) {
		t.Errorf("told %q, want %q", titles, expect)
	}
}

func TestPlayingElsewhereStartsOver(t *testing.T) {
	w, ps, clock := withPhone(t, false, false)
	leave(w, ps)
	w.PhoneMessagesDue()
	timeAway(w, clock, ps, ps.AwayPlan[0].InSec-60)
	w.SetPlayerOnline(ps.ID, true)
	if ps.AwayPlan != nil {
		t.Fatal("the old plan stays")
	}
	leave(w, ps)
	if timeAway(w, clock, ps, 120); len(w.PhoneMessagesDue()) != 0 {
		t.Error("warned of something that the pilot has just put off")
	}
}

func TestPhonesAreForgotten(t *testing.T) {
	w, ps, _ := withPhone(t, false, false)
	for i := range 7 {
		do(t, w, ps.ID, fmt.Sprintf(addPhone, fmt.Sprint("n", i), false, false))
	}
	if len(ps.Phones) != maxPhones || ps.Phones[maxPhones-1].Token != "n6" {
		t.Fatalf("%+v", ps.Phones)
	}
	do(t, w, ps.ID, `{"type":"SET_PHONE","token":"n6","zone":"Nowhere/Land"}`)
	w.PhoneTold(PhoneMessage{Pilot: ps.ID, Token: "n5"}, true)
	if len(ps.Phones) != maxPhones-2 {
		t.Fatalf("%+v", ps.Phones)
	}
	other := w.newDefaultSession("other", "Other")
	w.players["other"] = other
	do(t, w, "other", fmt.Sprintf(addPhone, "n4", false, false))
	if len(ps.Phones) != maxPhones-3 || len(other.Phones) != 1 {
		t.Error("a phone belongs to two pilots")
	}
	for _, bad := range []string{`{"type":"SET_PHONE","colony":true}`, `{"type":"SET_PHONE","token":"` + strings.Repeat("x", 2000) + `"}`} {
		refuse(t, w, ps.ID, bad)
	}
	w.SetPush(false)
	refuse(t, w, ps.ID, fmt.Sprintf(addPhone, "n9", false, false))
}

func TestTryPhone(t *testing.T) {
	w, ps, _ := withPhone(t, false, true)
	do(t, w, ps.ID, `{"type":"TRY_PHONE"}`)
	refuse(t, w, ps.ID, `{"type":"TRY_PHONE"}`)
	if got := w.PhoneMessagesDue(); len(got) != 1 || got[0].Token != "phone" || len(w.PhoneMessagesDue()) != 0 {
		t.Errorf("%+v", got)
	}
}

func TestPhoneHearsOfOthers(t *testing.T) {
	w, ps, clock := withPhone(t, true, false)
	ps.Outposts = nil
	w.tellAwayLocked(ps, "Too early", "")
	leave(w, ps)
	o := &catalog.MarketOrder{OwnerID: ps.ID, Side: "sell", ResourceID: ferrite, Quantity: 40, Remaining: 1}
	w.tellFilledLocked(o)
	o.Remaining = 0
	timeAway(w, clock, ps, 100)
	w.tellFilledLocked(o)
	timeAway(w, clock, ps, 100)
	w.tellAwayLocked(ps, "Your contract is finished", "Text.")
	if len(w.PhoneMessagesDue()) != 0 {
		t.Error("not put together")
	}
	timeAway(w, clock, ps, 3600)
	got := w.PhoneMessagesDue()
	if len(got) != 1 || got[0].Text != fmt.Sprintf("You sold 40 %s. Your contract is finished.", catalog.Resources[ferrite].Name) {
		t.Fatalf("%+v", got)
	}
	w.PhoneTold(got[0], false)
	w.tellAwayLocked(ps, "Later", "Text.")
	timeAway(w, clock, ps, 3600)
	if got = w.PhoneMessagesDue(); len(got) != 1 || !strings.Contains(got[0].Title+got[0].Text, "Later") {
		t.Errorf("%+v", got)
	}
}

func TestLateAnswerOfAnEarlierAbsence(t *testing.T) {
	w, ps, clock := withPhone(t, true, false)
	ps.Outposts = nil
	leave(w, ps)
	w.tellAwayLocked(ps, "First", "")
	timeAway(w, clock, ps, 2*3600)
	old := w.PhoneMessagesDue()
	if len(old) != 1 {
		t.Fatalf("%+v", old)
	}
	w.SetPlayerOnline(ps.ID, true) // while it is being sent
	leave(w, ps)
	w.tellAwayLocked(ps, "Second", "")
	w.PhoneTold(old[0], false)
	timeAway(w, clock, ps, 3601)
	got := w.PhoneMessagesDue()
	if len(got) != 1 || got[0].Title != "Second" {
		t.Fatalf("after a late answer: %+v", got)
	}
	w.PhoneTold(got[0], false)
	if again := w.PhoneMessagesDue(); len(again) != 0 {
		t.Errorf("sent twice: %+v", again)
	}
	w.PhoneTold(old[0], true) // a phone that is gone is gone
	if len(ps.Phones) != 0 {
		t.Error("the phone is still there")
	}
}

// The phone and the server plan alike. tests/phone-alerts.test.ts replays what this records.
func TestPhonePlans(t *testing.T) {
	type planned struct {
		Kind  string `json:"kind"`
		AtMs  int64  `json:"atMs"`
		Title string `json:"title"`
		Text  string `json:"text"`
	}
	type plan struct {
		LeftMs int64     `json:"leftMs"`
		Quiet  bool      `json:"quiet"`
		Done   bool      `json:"done"`
		Plan   []planned `json:"plan"`
	}
	const hour = 3600.0
	zone, err := time.LoadLocation("Europe/Dublin")
	if err != nil {
		t.Fatal(err)
	}
	var all struct {
		Ahead []catalog.AheadNote `json:"ahead"`
		Plans []plan              `json:"plans"`
	}
	for i, at := range []float64{1, 2.5, 9, 13, 20, 30, 33.5, 46, 300} {
		all.Ahead = append(all.Ahead, catalog.AheadNote{Kind: catalog.AheadColony, InSec: at * hour, Title: fmt.Sprint("Colony ", i), Text: "Text."},
			catalog.AheadNote{Kind: catalog.AheadRaid, InSec: (at + 0.7) * hour, BySec: (at + 2.7) * hour, Title: fmt.Sprint("Raid ", i), Text: "By {time}."},
			catalog.AheadNote{Kind: catalog.AheadDone, InSec: (at + 0.2) * hour, Title: fmt.Sprint("Work ", i), Text: "Text."},
			catalog.AheadNote{Kind: catalog.AheadDone, InSec: (at + 0.9) * hour, Title: fmt.Sprint("More ", i), Text: "Text."})
	}
	// A usual day, one shortly before the clocks go forward, one in the quiet hours and one on New Year's Eve.
	for _, left := range []time.Time{time.Date(2027, 1, 4, 12, 0, 0, 0, zone), time.Date(2027, 3, 26, 21, 15, 0, 0, zone), time.Date(2027, 7, 1, 23, 30, 0, 0, zone), time.Date(2026, 12, 31, 7, 59, 0, 0, zone)} {
		for _, quiet := range []bool{true, false} {
			for _, done := range []bool{true, false} {
				p := plan{LeftMs: left.UnixMilli(), Quiet: quiet, Done: done}
				for _, n := range planPhone(all.Ahead, left, &phone{Colony: true, Raid: true, Done: done, Quiet: quiet}) {
					p.Plan = append(p.Plan, planned{n.Kind, n.at.UnixMilli(), n.Title, n.Text})
				}
				all.Plans = append(all.Plans, p)
			}
		}
	}
	js, _ := json.Marshal(all)
	const file = "testdata/phone_plans.json"
	if *update {
		if err := os.WriteFile(file, append(js, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	old, err := os.ReadFile(file)
	var a, b any
	if err != nil || json.Unmarshal(old, &a) != nil || json.Unmarshal(js, &b) != nil || !reflect.DeepEqual(a, b) {
		t.Error("the plans differ from the recorded ones. Change phone-alerts.ts as well, and record with -run TestPhonePlans -update")
	}
}
