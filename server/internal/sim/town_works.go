package sim

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

// Every colony run by NPCs builds something each week and asks for two goods for it. They pay well, out of
// what colonies pay a pilot in a day, and a colony that gets everything is closer to its next stage.

const (
	worksDays      = 7
	settledListSec = 5 // how old the list for the star map may be
)

// townWorks is what pilots brought for what a colony builds in one of its weeks.
type townWorks struct {
	Week  int64                      `json:"week"`
	Stage int                        `json:"stage"` // when the first of it came, so that what it asks for stays the same
	Given map[catalog.ResourceID]int `json:"given,omitempty"`
}

// worksNow is what a colony builds this week.
type worksNow struct {
	name     string
	left     map[catalog.ResourceID]int // only of what it still needs
	daysLeft int
	week     int64
	stage    int
}

func (w *World) worksLocked(op *catalog.OutpostState) worksNow {
	def, place := catalog.NPCs.Works, fmt.Sprintf("%d:%s:works", w.worldSeed, op.ID)
	// Colonies begin their weeks at different times.
	const weekMs = worksDays * dayMs
	now, begins := w.now().UnixMilli(), int64(prng.HashString(place))%weekMs
	week := (now - begins) / weekMs
	kind := def.Kinds[prng.NewSeededRng(prng.HashString(fmt.Sprintf("%s:%d", place, week))).Int(0, len(def.Kinds)-1)]
	out := worksNow{name: kind.Name, left: map[catalog.ResourceID]int{}, daysLeft: int(math.Ceil(float64((week+1)*weekMs+begins-now) / dayMs)), week: week, stage: op.Stage}
	var given map[catalog.ResourceID]int
	if t := w.towns[op.ID]; t != nil && t.Works.Week == week {
		out.stage, given = t.Works.Stage, t.Works.Given
	}
	for _, rid := range kind.Goods {
		need := int(math.Ceil(def.Worth * float64(max(1, out.stage)) / float64(catalog.Resources[rid].BasePrice)))
		if left := need - given[rid]; left > 0 {
			out.left[rid] = left
		}
	}
	return out
}

func (w *World) showWorksLocked(op *catalog.OutpostState) *catalog.TownWorksView {
	now := w.worksLocked(op)
	return &catalog.TownWorksView{Name: now.name, Left: now.left, DaysLeft: now.daysLeft}
}

// sellToWorksLocked sells goods from the hold for what a colony builds.
func (w *World) sellToWorksLocked(ps *PlayerSession, op *catalog.OutpostState, rid catalog.ResourceID, units, left int) *CmdError {
	have := min(ps.Player.Cargo[rid], left)
	if have <= 0 {
		return &CmdError{Code: "INSUFFICIENT_ORE", Message: "There is none in your hold."}
	}
	if units > 0 {
		have = min(have, units)
	}
	each := float64(catalog.Resources[rid].BasePrice) * catalog.NPCs.Works.Pays
	sold := min(have, int(w.npcTradeLeftLocked(ps)/each))
	if sold <= 0 {
		return &CmdError{Code: "EXCHANGE_LIMIT", Message: "Colonies have bought all they can from you for now. Come back tomorrow."}
	}
	now, t := w.worksLocked(op), w.towns[op.ID]
	if t == nil {
		t = w.newTownLocked(op, op.Population)
	}
	w.advanceTownLocked(t)
	if t.Works.Week != now.week || t.Works.Given == nil {
		t.Works = townWorks{Week: now.week, Stage: now.stage, Given: map[catalog.ResourceID]int{}}
	}
	t.Works.Given[rid] += sold
	if t.Given == nil {
		t.Given = map[string]float64{}
	}
	t.Given[ps.ID] += float64(sold) * float64(catalog.Resources[rid].BasePrice)
	w.townsDirty = true
	removeCargo(ps, rid, sold)
	name := w.npcColonyNameLocked(op)
	w.payForColonyLocked(ps, name, rid, sold, int64(math.Floor(float64(sold)*each)))
	if len(w.worksLocked(op).left) == 0 {
		if op.Stage+1 < len(catalog.Town.Stages) {
			t.Supplied += catalog.NPCs.Works.Supplied
		}
		w.pushEvent(ps, "success", fmt.Sprintf("%s has all it needs for %s. Thank you!", name, now.name))
		w.settled = nil
	}
	return nil
}

// settledLocked lists the colonies run by NPCs for the star map. It makes the list again every few seconds.
func (w *World) settledLocked() []catalog.SettledSystem {
	if w.settled != nil && math.Abs(w.simTime-w.settledAt) < settledListSec {
		return w.settled
	}
	out := make([]catalog.SettledSystem, 0, len(w.npcColonies)+len(w.lost))
	add := func(op *catalog.OutpostState, name string) {
		if t := w.towns[op.ID]; t != nil && t.op != nil {
			op = t.op
		}
		out = append(out, catalog.SettledSystem{SystemID: op.SystemID, Name: name, Stage: op.Stage, Wants: slices.Sorted(maps.Keys(w.worksLocked(op).left))})
	}
	for sysID, c := range w.npcColonies {
		if w.systems[sysID] != nil && w.colonyThereLocked(sysID) == nil {
			continue // there was no room for it
		}
		add(&catalog.OutpostState{ID: "npc-colony-" + sysID, SystemID: sysID, Stage: c.stage}, c.name)
	}
	for _, l := range w.lost {
		if !l.ruin() {
			add(&l.Colony, l.Name)
		}
	}
	slices.SortFunc(out, func(a, b catalog.SettledSystem) int {
		return cmp.Or(cmp.Compare(a.SystemID, b.SystemID), cmp.Compare(a.Name, b.Name))
	})
	w.settled, w.settledAt = out, w.simTime
	return out
}
