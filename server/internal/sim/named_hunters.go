package sim

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/prng"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

// Named Hive hunters: five for the whole galaxy, one for each hazard. Each breaks off its first fight, and bears the
// scar from then on. It waits in its lair until someone finishes it. How they fight is in hunter_fights.go. They are not
// the carrier that looks for capital ships, which is in notice.go.

const (
	hunterSalt      int32 = 40127
	huntersStateKey       = "namedHunters"
)

// namedHunter is saved without its fight.
type namedHunter struct {
	Number   int32               `json:"number"` // how many have lived here; decides everything random about it
	Name     string              `json:"name"`
	Look     string              `json:"look"`
	Habits   []string            `json:"habits"`
	Weakness string              `json:"weakness"`
	AroundID string              `json:"aroundId"` // the middle of its region
	SystemID string              `json:"systemId"`
	State    catalog.HunterState `json:"state"`
	Earned   map[string]bool     `json:"earned,omitempty"` // pilots who did their part before it fled
	ScarBy   []founder           `json:"scarBy,omitempty"`
	ReturnAt int64               `json:"returnAt,omitempty"` // ms, once it is dead
	RoamAt   int64               `json:"roamAt,omitempty"`

	slot  int // from 0
	fight *hunterFight
}

// hunt is what one pilot knows of a hunter.
type hunt struct {
	Traces int  `json:"traces"`
	Fought bool `json:"fought,omitempty"` // and did their part: they know its habits, and where it went
	Weak   bool `json:"weak,omitempty"`   // they found its weakness in a fight
}

func (h *namedHunter) id() string {
	return fmt.Sprintf("hunter-%d-%d", h.slot+1, h.Number)
}

func (h *namedHunter) def() *catalog.HunterSlot { return &catalog.Hunters.Slots[h.slot] }

func (h *namedHunter) has(habit string) bool { return slices.Contains(h.Habits, habit) }

func (h *namedHunter) lives() bool { return h.State != catalog.HunterGone }

// loadNamedHuntersLocked restores the hunters, or brings the first ones.
func (w *World) loadNamedHuntersLocked(ctx context.Context) error {
	var saved []*namedHunter
	if w.store != nil {
		js, err := w.store.LoadWorldState(ctx, huntersStateKey)
		if err != nil {
			return err
		}
		if js != "" {
			if err := json.Unmarshal([]byte(js), &saved); err != nil {
				return fmt.Errorf("hunters: %w", err)
			}
		}
	}
	born := false
	for i := range catalog.Hunters.Slots {
		var h *namedHunter
		if i < len(saved) {
			h = saved[i]
		}
		if h == nil || !w.knowsHunterLocked(h) {
			number := int32(0)
			if h != nil {
				number = h.Number + 1
			}
			h, born = w.bearHunterLocked(i, number), true
		}
		h.slot = i
		w.named = append(w.named, h)
	}
	if born {
		w.saveHuntersLocked()
	}
	return nil
}

// knowsHunterLocked is false for a saved hunter that this version of the game cannot show.
func (w *World) knowsHunterLocked(h *namedHunter) bool {
	_, at := w.stars[h.SystemID]
	_, around := w.stars[h.AroundID]
	return at && around && catalog.HunterLooks[h.Look].ID != "" && catalog.HunterWeaknesses[h.Weakness].ID != "" &&
		!slices.ContainsFunc(h.Habits, func(id string) bool { return catalog.HunterHabits[id].ID == "" })
}

func (w *World) saveHuntersLocked() {
	if w.store == nil {
		return
	}
	js, _ := json.Marshal(w.named)
	w.saved("hunters", w.store.SaveWorldState(context.Background(), huntersStateKey, string(js)))
}

// bearHunterLocked makes up the next hunter of a slot. Without room for it in the galaxy it is gone from the start.
func (w *World) bearHunterLocked(slot int, number int32) *namedHunter {
	d := &catalog.Hunters
	rng := prng.NewSeededRng(prng.HashCoords(w.worldSeed, int32(slot), number, hunterSalt))
	h := &namedHunter{Number: number, State: catalog.HunterGone, slot: slot}
	names, looks := slices.Clone(d.Names), slices.Clone(d.Looks)
	for i, o := range w.named { // no two alike at once
		if i != slot || number > 0 {
			names = slices.DeleteFunc(names, func(n string) bool { return n == o.Name })
			looks = slices.DeleteFunc(looks, func(l catalog.HunterLook) bool { return l.ID == o.Look })
		}
	}
	look := looks[rng.Int(0, len(looks)-1)]
	h.Name, h.Look = names[rng.Int(0, len(names)-1)], look.ID
	fits := func(all []catalog.HunterTrait) []catalog.HunterTrait {
		return slices.DeleteFunc(slices.Clone(all), func(t catalog.HunterTrait) bool { return !t.Fits(look) })
	}
	habits := fits(d.Habits)
	for range 2 {
		i := rng.Int(0, len(habits)-1)
		h.Habits = append(h.Habits, habits[i].ID)
		habits = slices.Delete(habits, i, i+1)
	}
	weak := fits(d.Weaknesses)
	h.Weakness = weak[rng.Int(0, len(weak)-1)].ID

	def := h.def()
	var around []string
	for _, s := range w.starList {
		if s.HazardLevel == def.Hazard && math.Hypot(s.X, s.Y) <= def.MaxLY {
			around = append(around, s.ID)
		}
	}
	slices.Sort(around)
	for len(around) > 0 {
		i := rng.Int(0, len(around)-1)
		h.AroundID = around[i]
		if sites := w.hunterSitesLocked(h); len(sites) >= 3 { // so that it can move, and has somewhere to hide
			h.State, h.SystemID = catalog.HunterRoams, sites[rng.Int(0, len(sites)-1)]
			h.RoamAt = w.now().UnixMilli() + int64(d.RoamHours*3_600_000)
			return h
		}
		around = slices.Delete(around, i, i+1)
	}
	h.AroundID = ""
	return h
}

// hunterSitesLocked are the systems where a hunter can live: those of its hazard in its region where nothing else is.
func (w *World) hunterSitesLocked(h *namedHunter) []string {
	busy, mid := w.skyBusyLocked(), w.stars[h.AroundID]
	for i := range w.sharedStructures {
		busy[w.sharedStructures[i].SystemID] = true
	}
	for id := range w.raids {
		busy[id] = true
	}
	if w.sky.Now != nil {
		busy[w.sky.Now.sys()] = true
	}
	for _, o := range w.named {
		if o.slot != h.slot {
			busy[o.SystemID] = true
		}
	}
	var sites []string
	w.starIndex.Near(mid.X, mid.Y, catalog.Hunters.RegionLY, func(s catalog.StarSystemDef, _ float64) {
		if s.HazardLevel == h.def().Hazard && !s.HasCoreStation && !busy[s.ID] {
			sites = append(sites, s.ID)
		}
	})
	slices.Sort(sites)
	return sites
}

// inRegion says whether a system is where a hunter hunts.
func (w *World) inRegion(h *namedHunter, sysID string) bool {
	return h.lives() && starDist(w.stars[h.AroundID], w.stars[sysID]) <= catalog.Hunters.RegionLY
}

// moveOnLocked sends a hunter to another system of its region.
func (w *World) moveOnLocked(h *namedHunter) {
	sites := slices.DeleteFunc(w.hunterSitesLocked(h), func(id string) bool { return id == h.SystemID })
	now := w.now().UnixMilli()
	h.RoamAt = now + int64(catalog.Hunters.RoamHours*3_600_000)
	if len(sites) > 0 {
		rng := prng.NewSeededRng(prng.HashCoords(w.worldSeed^prng.HashString(h.id()), int32(now/1000), 1, hunterSalt))
		h.SystemID = sites[rng.Int(0, len(sites)-1)]
	}
}

// stepHuntersElsewhereLocked runs once a second for what does not need pilots nearby.
func (w *World) stepHuntersElsewhereLocked(dt float64) {
	now, changed := w.now().UnixMilli(), false
	for i, h := range w.named {
		switch {
		case h.State == catalog.HunterGone:
			if h.AroundID != "" && now >= h.ReturnAt {
				w.named[i] = w.bearHunterLocked(i, h.Number+1)
				changed = true
			}
		case h.fight != nil:
			if len(w.pilotsAtLocked(h.fight.sysID)) == 0 {
				if h.fight.empty += dt; h.fight.empty >= catalog.Hunters.EmptySec {
					w.endHuntLocked(h)
				}
			}
		case h.State == catalog.HunterRoams && now >= h.RoamAt && !w.watchedLocked(h):
			w.moveOnLocked(h)
			changed = true
		}
	}
	if changed {
		w.saveHuntersLocked()
	}
}

// watchedLocked says whether a pilot is in a hunter's region, who may be on the way to it.
func (w *World) watchedLocked(h *namedHunter) bool {
	for _, ps := range w.players {
		if ps.Online && w.inRegion(h, ps.CurrentSystemID) {
			return true
		}
	}
	return false
}

// ageHuntersLocked makes everything about them longer ago.
func (w *World) ageHuntersLocked(ms int64) {
	for _, h := range w.named {
		h.ReturnAt -= ms
		h.RoamAt -= ms
	}
	w.saveHuntersLocked()
}

// What pilots know.

func (ps *PlayerSession) hunt(h *namedHunter) *hunt {
	if k := ps.Hunts[h.id()]; k != nil {
		return k
	}
	return &hunt{}
}

// learnsLocked is where to write down what a pilot finds out. It forgets hunters that are gone.
func (w *World) learnsLocked(ps *PlayerSession, h *namedHunter) *hunt {
	if ps.Hunts == nil {
		ps.Hunts = map[string]*hunt{}
	}
	for id := range ps.Hunts {
		if !slices.ContainsFunc(w.named, func(o *namedHunter) bool { return o.id() == id }) {
			delete(ps.Hunts, id)
		}
	}
	k := ps.Hunts[h.id()]
	if k == nil {
		k = &hunt{}
		ps.Hunts[h.id()] = k
	}
	ps.Dirty = true
	return k
}

// placed is whether a pilot knows where a hunter is.
func (k *hunt) placed() bool { return k.Fought || k.Traces >= catalog.Hunters.Traces }

func (k *hunt) weakness() bool { return k.Weak || k.Traces >= catalog.Hunters.Traces }

func (ps *PlayerSession) hearsOfHunters() bool {
	return ps.StatsTracker.DronesDestroyed >= catalog.Hunters.ShowKills || len(ps.Hunts) > 0 || len(ps.Trophies) > 0
}

// traceLocked tells a pilot more of the hunter in whose region they are.
func (w *World) traceLocked(ps *PlayerSession, sysID string, most int) {
	var at *namedHunter
	from := w.stars[sysID]
	for _, h := range w.named {
		if w.inRegion(h, sysID) && ps.hunt(h).Traces < most && (at == nil || starDist(from, w.stars[h.AroundID]) < starDist(from, w.stars[at.AroundID])) {
			at = h
		}
	}
	if at != nil {
		w.giveTraceLocked(ps, at)
	}
}

func (w *World) giveTraceLocked(ps *PlayerSession, h *namedHunter) {
	d, k := &catalog.Hunters, w.learnsLocked(ps, h)
	knew := k.placed()
	k.Traces++
	said := ""
	switch k.Traces {
	case d.Traces:
		said = fmt.Sprintf("You know where it is now: %s. And you know what hurts it.", w.stars[h.SystemID].Name)
		if knew {
			said = "You know what hurts it now."
		}
		ps.Charted[h.SystemID] = true
	case d.ComesAt:
		said = "You know how it fights. It knows of you too, and may come for you here."
	default:
		said = "You know what it looks like, and one of its habits."
	}
	w.pushEvent(ps, "warn", fmt.Sprintf("A trace of the Hive hunter %s, %d of %d. %s", h.Name, k.Traces, d.Traces, said))
}

// scanForHuntersLocked is part of a deep-space ping, which finds no more than the first trace.
func (w *World) scanForHuntersLocked(ps *PlayerSession) {
	if ps.hearsOfHunters() {
		w.traceLocked(ps, ps.CurrentSystemID, 1)
	}
}

func (w *World) huntViewLocked(ps *PlayerSession) catalog.HuntView {
	v := catalog.HuntView{Seen: ps.HuntSeen, Hunters: []catalog.HunterView{}, Trophies: append([]catalog.Trophy{}, ps.Trophies...)}
	if !ps.hearsOfHunters() {
		return v
	}
	for _, h := range w.named {
		if h.AroundID == "" {
			continue
		}
		k := ps.hunt(h)
		o := catalog.HunterView{ID: h.id(), Name: h.Name, Hazard: h.def().Hazard, State: h.State, AroundID: h.AroundID, Traces: k.Traces, Fought: k.Fought, Hull: 1, Habits: []string{}}
		if k.Traces > 0 || k.Fought || h.State != catalog.HunterRoams {
			o.Look = h.Look
		}
		switch {
		case k.Fought || k.Traces >= 2:
			o.Habits = h.Habits
		case k.Traces == 1:
			o.Habits = h.Habits[:1]
		}
		if k.weakness() {
			o.Weakness = h.Weakness
		}
		for _, f := range h.ScarBy {
			o.ScarBy = append(o.ScarBy, f.Name)
		}
		if h.State == catalog.HunterGone {
			o.BackSec = max(0, (h.ReturnAt-w.now().UnixMilli())/1000)
		} else if k.placed() {
			o.SystemID = h.SystemID
			if h.SystemID == ps.CurrentSystemID {
				o.X, o.Y = w.hunterSpotLocked(h)
			}
		}
		if f := h.fight; f != nil && f.sysID == ps.CurrentSystemID {
			o.Fights, o.Hull = true, f.hull
			o.Part = math.Min(1, math.Floor(w.countedLocked(f.damage, ps, h.need())/h.need()*100)/100)
		}
		o.Sure = h.Earned[ps.ID]
		v.Hunters = append(v.Hunters, o)
	}
	return v
}

// need is the damage that earns a share.
func (h *namedHunter) need() float64 {
	return (h.def().Hull + h.def().Shield) * catalog.Hunters.Share
}

// hunterSpotLocked is where in its system a hunter waits.
func (w *World) hunterSpotLocked(h *namedHunter) (x, y float64) {
	return openSpot(&w.ensureSystem(h.SystemID).State, float64(prng.HashString(h.id())%628)/100)
}

// What happens to them.

// scarHunterLocked is the end of a hunter's first fight. It hides in a lair, and whoever did their part knows where.
func (w *World) scarHunterLocked(h *namedHunter) {
	f := h.fight
	h.State, h.Earned = catalog.HunterLair, map[string]bool{}
	w.moveOnLocked(h)
	star := w.stars[h.SystemID]
	for _, ps := range h.earnersLocked(w) {
		h.Earned[ps.ID] = true
		if len(h.ScarBy) < 3 {
			h.ScarBy = append(h.ScarBy, founder{ps.ID, ps.Callsign})
		}
		w.learnsLocked(ps, h).Fought = true
		ps.Charted[h.SystemID] = true
		w.pushEvent(ps, "success", fmt.Sprintf("%s runs, and it will keep that scar. It hides in %s. Finish it there: it won't run twice.", h.Name, star.Name))
	}
	for _, ps := range w.pilotsAtLocked(f.sysID) {
		if !h.Earned[ps.ID] {
			w.pushEvent(ps, "info", h.Name+" breaks off, and is gone.")
		}
	}
	w.saveHuntersLocked()
}

// earnersLocked are the pilots who have done their part, in this fight or the one before it. A wing counts as one. The best are first.
func (h *namedHunter) earnersLocked(w *World) []*PlayerSession {
	var by []*PlayerSession
	dealt := map[string]float64{}
	if h.fight != nil {
		dealt = h.fight.damage
	}
	earned := w.earnedLocked(dealt, h.need(), catalog.Rules.Wing.LeastShare)
	for id, ps := range w.players {
		if slices.Contains(earned, ps) || h.Earned[id] {
			by = append(by, ps)
		}
	}
	slices.SortFunc(by, func(a, b *PlayerSession) int {
		return cmp.Or(cmp.Compare(dealt[b.ID], dealt[a.ID]), cmp.Compare(a.Callsign, b.Callsign))
	})
	return by
}

// beatHunterLocked pays everyone who did their part, and lets the next one come some days later.
func (w *World) beatHunterLocked(h *namedHunter) {
	d, def, now := &catalog.Hunters, h.def(), w.now().UnixMilli()
	by := h.earnersLocked(w)
	names := make([]string, 0, 3)
	for i, ps := range by {
		if i < cap(names) {
			names = append(names, ps.Callsign)
		}
		ps.did("nests")
		ps.Trophies = append(ps.Trophies, catalog.Trophy{Name: h.Name, Look: h.Look, Hazard: def.Hazard, Ship: ps.Player.HullID, AtMs: now})
		w.payHunterLocked(ps, h)
	}
	who := strings.Join(names, ", ")
	if more := len(by) - len(names); more > 0 {
		who += fmt.Sprintf(" and %d more", more)
	}
	for _, ps := range w.players {
		if ps.Online && who != "" && !slices.Contains(by, ps) {
			w.pushEvent(ps, "info", fmt.Sprintf("The Hive hunter %s is dead, by the hand of %s.", h.Name, who))
		}
	}
	w.endHuntLocked(h)
	h.State, h.ReturnAt = catalog.HunterGone, now+int64(d.ReturnDays*float64(dayMs))
	w.saveHuntersLocked()
}

func (w *World) payHunterLocked(ps *PlayerSession, h *namedHunter) {
	def, entries := h.def(), []store.LedgerEntry{}
	for _, rid := range []catalog.ResourceID{catalog.ResourceHiveCore, catalog.ResourceDataCombat} {
		n := def.Cores
		if rid == catalog.ResourceDataCombat {
			n = def.Data
		}
		ps.addToWarehouse(catalog.CoreHomeSystemID, rid, n)
		entries = append(entries, moveEntries("npc:bounty", "player:"+ps.ID, string(rid), int64(n))...)
	}
	w.recordLedger(context.Background(), "encounter", entries)
	w.pushEvent(ps, "success", fmt.Sprintf("%s is dead. You keep its %s. %d Hive core%s and %d Combat Data are in your warehouse at Cradle Prime.",
		h.Name, catalog.HunterLooks[h.Look].Trophy, def.Cores, plural(def.Cores), def.Data))
	w.savePlayerLocked(context.Background(), ps)
}

// forgetHunterPilotLocked leaves nothing of a deleted player in what is known of hunters, but that somebody scarred one.
func (w *World) forgetHunterPilotLocked(id string) {
	for _, h := range w.named {
		delete(h.Earned, id)
		if h.fight != nil {
			delete(h.fight.damage, id)
			delete(h.fight.found, id)
		}
	}
	w.renameHunterPilotLocked(id, "", store.FormerPilot)
}

func (w *World) renameHunterPilotLocked(id, newID, name string) {
	changed := false
	for _, h := range w.named {
		for i := range h.ScarBy {
			if h.ScarBy[i].ID == id {
				h.ScarBy[i], changed = founder{newID, name}, true
			}
		}
	}
	if changed || newID == "" {
		w.saveHuntersLocked()
	}
}

// bringHunterForTestLocked brings a hunter to the pilot: one that bears a scar, or else the next one.
func (w *World) bringHunterForTestLocked(ps *PlayerSession) (string, *CmdError) {
	if ps.Player.DockedStationID != nil {
		return "", &CmdError{Code: "FORBIDDEN", Message: "Undock first."}
	}
	var h *namedHunter
	for _, o := range w.named {
		if o.fight != nil && o.fight.sysID == ps.CurrentSystemID {
			return "", &CmdError{Code: "FORBIDDEN", Message: o.Name + " is here already."}
		}
		if o.State == catalog.HunterLair && h == nil {
			h = o
		}
	}
	if h == nil {
		i := ps.triedHunters % len(w.named)
		ps.triedHunters++
		if h = w.named[i]; !h.lives() {
			h = w.bearHunterLocked(i, h.Number+1)
			w.named[i] = h
		}
	}
	if !h.lives() {
		return "", &CmdError{Code: "FORBIDDEN", Message: "This galaxy has no room for that hunter."}
	}
	w.endHuntLocked(h)
	w.learnsLocked(ps, h).Traces = catalog.Hunters.Traces
	w.saveHuntersLocked()
	w.comeForLocked(h, ps, 0)
	return fmt.Sprintf("%s is here, a hunter for hazard %d. A %s or better suits it. What hurts it is under Hive hunters in the menu. Use this tool again after it runs, and once more after it dies.",
		h.Name, h.def().Hazard, h.def().Ship), nil
}

// traceForTestLocked gives the next trace of the hunter they know most of, but not everything.
func (w *World) traceForTestLocked(ps *PlayerSession) (string, *CmdError) {
	var at *namedHunter
	for _, h := range w.named {
		if n := ps.hunt(h).Traces; h.lives() && n < catalog.Hunters.Traces && (at == nil || n > ps.hunt(at).Traces) {
			at = h
		}
	}
	if at == nil {
		return "", &CmdError{Code: "FORBIDDEN", Message: "You know all there is to know of every hunter."}
	}
	w.giveTraceLocked(ps, at)
	return "You have a new trace. Look under Hive hunters in the menu.", nil
}
