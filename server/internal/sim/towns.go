package sim

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

// Colonies run by NPCs make part of what their people use. While pilots bring the rest they grow, build
// on free land and reach the next stage. Those nobody has ever brought anything stay as the seed made them.

const (
	townsStateKey  = "npc_towns"
	townStepDays   = 1.0 / 24
	townMostDays   = 366 // caught up on at once
	townsSaveEvery = 60  // seconds of play. A crash loses no more.
)

// npcTown is what is saved of a colony that has changed, or that a player had.
type npcTown struct {
	Colony   catalog.OutpostState           `json:"colony"`
	Base     float64                        `json:"base"` // people it never falls below. 0 for what deleted players left.
	Stock    map[catalog.ResourceID]float64 `json:"stock"`
	Supplied float64                        `json:"supplied"` // days in this stage
	AtMs     int64                          `json:"atMs"`     // up to when it has been worked out
	Given    map[string]float64             `json:"given,omitempty"`
	Founders []townFounders                 `json:"founders,omitempty"`
	Works    townWorks                      `json:"works,omitzero"`

	op   *catalog.OutpostState // the one on the ground, which Colony is a copy of when saved
	full bool                  // it found no room for more homes when it last looked
}

// townFounders brought most of what a colony needed to reach a stage.
type townFounders struct {
	Stage int       `json:"stage"`
	By    []founder `json:"by"`
}

type founder struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
}

func (w *World) loadTownsLocked(ctx context.Context) error {
	w.towns = map[string]*npcTown{}
	if w.store == nil {
		return nil
	}
	js, err := w.store.LoadWorldState(ctx, townsStateKey)
	if err != nil || js == "" {
		return err
	}
	if err := json.Unmarshal([]byte(js), &w.towns); err != nil {
		return fmt.Errorf("NPC colonies: %w", err)
	}
	return nil
}

func (w *World) saveTownsLocked() {
	if !w.townsDirty || w.store == nil {
		return
	}
	for _, t := range w.towns {
		if t.op != nil {
			t.Colony = *t.op
		}
	}
	js, _ := json.Marshal(w.towns)
	w.townsDirty, w.townsSavedAt = false, w.simTime
	w.saved("NPC colonies", w.store.SaveWorldState(context.Background(), townsStateKey, string(js)))
}

// settleNPCLocked puts a colony on the ground that no player owns, and returns the one that stands there.
func (w *World) settleNPCLocked(op catalog.OutpostState, owner catalog.NPCOwner) *catalog.OutpostState {
	ps := &PlayerSession{ID: owner.ID, Callsign: owner.Name, Outposts: []catalog.OutpostState{op}}
	w.settleLocked(op.PlanetID, ps)
	return &ps.Outposts[0]
}

func (w *World) settleTownLocked(t *npcTown, owner catalog.NPCOwner) {
	t.op = w.settleNPCLocked(t.Colony, owner)
}

func (w *World) newTownLocked(op *catalog.OutpostState, base float64) *npcTown {
	t := &npcTown{Base: base, Stock: map[catalog.ResourceID]float64{}, AtMs: w.now().UnixMilli(), Given: map[string]float64{}, op: op}
	w.towns[op.ID], w.townsDirty = t, true
	return t
}

// dropTownLocked takes a colony off the ground.
func (w *World) dropTownLocked(t *npcTown) {
	id, planetID := t.op.ID, t.op.PlanetID
	w.settlers[planetID] = slices.DeleteFunc(slices.Clone(w.settlers[planetID]), func(o *PlayerSession) bool {
		return isNPC(o.ID) && o.Outposts[0].ID == id
	})
	delete(w.towns, id)
	w.townsDirty = true
}

// townUses is what a colony needs from pilots in a day.
func townUses(op *catalog.OutpostState, n catalog.NeedDef) float64 {
	return planet.PerHour(op, n) * 24 * catalog.NPCs.Growth.Imports
}

// shrinks is whether a colony loses people because a supply has run out.
func (t *npcTown) shrinks() bool {
	return t.op != nil && t.op.Population > t.Base+0.5 && slices.ContainsFunc(planet.Needs(t.op), func(n catalog.NeedDef) bool {
		return t.Stock[n.ID] <= 0
	})
}

// stockTownLocked counts what a pilot brought, but not what they bought there. More than it can store is
// of no use to it.
func (w *World) stockTownLocked(ps *PlayerSession, op *catalog.OutpostState, rid catalog.ResourceID, units int) {
	key := op.ID + ":" + string(rid)
	own := min(units, ps.boughtFrom[key])
	if own > 0 {
		ps.boughtFrom[key] -= own
	}
	if units > own {
		w.bringToTownLocked(ps, op, rid, units-own)
	}
}

// stillBought is the part of boughtFrom that the pilot can still have. What they used up must not
// stand in the way of what they bring there later.
func (ps *PlayerSession) stillBought() map[string]int {
	out := map[string]int{}
	for key, n := range ps.boughtFrom {
		rid := catalog.ResourceID(key[strings.LastIndex(key, ":")+1:])
		have := ps.Player.Cargo[rid]
		for _, goods := range ps.Warehouses {
			have += goods[rid]
		}
		for i := range ps.Outposts {
			have += ps.Outposts[i].Storage[rid]
		}
		if n = min(n, have); n > 0 {
			out[key] = n
		}
	}
	return out
}

// bringToTownLocked counts goods that are known to come from elsewhere.
func (w *World) bringToTownLocked(ps *PlayerSession, op *catalog.OutpostState, rid catalog.ResourceID, units int) {
	if !slices.ContainsFunc(planet.Needs(op), func(n catalog.NeedDef) bool { return n.ID == rid }) {
		return
	}
	t := w.towns[op.ID]
	if t == nil {
		t = w.newTownLocked(op, op.Population)
	}
	w.advanceTownLocked(t)
	for _, n := range planet.Needs(op) {
		if n.ID != rid {
			continue
		}
		most := math.Max(1, townUses(op, n)*catalog.NPCs.Growth.StockDays)
		used := math.Max(0, math.Min(float64(units), most-t.Stock[rid]))
		t.Stock[rid] += used
		if t.Given == nil {
			t.Given = map[string]float64{}
		}
		t.Given[ps.ID] += used * float64(catalog.Resources[rid].BasePrice)
	}
	w.townsDirty = true
}

// stepTownsLocked works out at most some of those that are an hour behind, and saves them now and then.
func (w *World) stepTownsLocked(most int) {
	now := w.now().UnixMilli()
	for _, id := range slices.Sorted(maps.Keys(w.towns)) {
		t := w.towns[id]
		if most <= 0 {
			break
		}
		if t.op != nil && now-t.AtMs >= 3_600_000 {
			w.advanceTownLocked(t)
			most--
		}
	}
	if w.townsDirty && w.simTime >= w.townsSavedAt+townsSaveEvery {
		w.saveTownsLocked()
	}
}

// advanceTownLocked brings a colony up to now.
func (w *World) advanceTownLocked(t *npcTown) {
	now := w.now().UnixMilli()
	days := math.Min(townMostDays, float64(now-t.AtMs)/dayMs)
	if days <= 0 {
		return
	}
	g, op := catalog.NPCs.Growth, t.op
	t.AtMs, t.full, w.townsDirty = now, false, true
	built := false
	for left := days; left > 1e-9; left -= townStepDays {
		d := math.Min(left, townStepDays)
		supplied := true
		for _, n := range planet.Needs(op) {
			if t.Stock[n.ID] -= townUses(op, n) * d; t.Stock[n.ID] <= 0 {
				delete(t.Stock, n.ID)
				supplied = false
			}
		}
		if !supplied {
			op.Population = math.Max(math.Min(t.Base, op.Population), op.Population*(1-g.ShrinkPerDay*d))
			if t.Base == 0 && op.Population <= g.ClosesAt {
				w.closeTownLocked(t)
				return
			}
			continue
		}
		t.Supplied += d
		op.Population = math.Max(op.Population, math.Min(planet.PopulationCap(op), op.Population*(1+g.GrowPerDay*d)))
		built = w.enlargeTownLocked(t) || built
	}
	if built {
		w.sendGroundLocked(op.PlanetID)
	}
}

// enlargeTownLocked takes a colony to its next stage if it is ready, or makes room for more people once
// it is full.
func (w *World) enlargeTownLocked(t *npcTown) bool {
	op, stages, g := t.op, catalog.Town.Stages, catalog.NPCs.Growth
	most := stages[op.Stage].People
	raise := op.Stage+1 < len(stages) && t.Supplied >= g.StageDays && op.Population >= most*g.LeastFull
	if !raise && (t.full || op.Population < planet.PopulationCap(op)-1e-6 || float64(op.Works.Homes) >= most) {
		return false
	}
	s := w.surfaceLocked(w.planetLocked(op.PlanetID))
	var others []*catalog.OutpostState
	w.holdingsOnLocked(op.PlanetID, func(_ *PlayerSession, o *catalog.OutpostState) {
		if o != op {
			others = append(others, o)
		}
	})
	if raise {
		planet.RaiseStage(op, s, others)
		t.Supplied, t.full = 0, false
		w.nameFoundersLocked(t)
		return true
	}
	t.full = !planet.AddHomes(op, s, others)
	return !t.full
}

// nameFoundersLocked honours those who brought most for the stage that a colony has just reached.
func (w *World) nameFoundersLocked(t *npcTown) {
	total := 0.0
	for _, v := range t.Given {
		total += v
	}
	ids := slices.SortedFunc(maps.Keys(t.Given), func(a, b string) int {
		return cmp.Or(cmp.Compare(t.Given[b], t.Given[a]), cmp.Compare(a, b))
	})
	var by []founder
	name := w.npcColonyNameLocked(t.op)
	stage := catalog.Town.Stages[t.op.Stage].Name
	for _, id := range ids {
		ps := w.players[id]
		if ps == nil || t.Given[id] < total*catalog.NPCs.Growth.FounderShare || len(by) >= catalog.NPCs.Growth.Founders {
			continue
		}
		by = append(by, founder{ps.ID, ps.Callsign})
		w.pushEvent(ps, "success", fmt.Sprintf("%s is a %s now, thanks to what you brought. Your name stands there as one of its founders.", name, stage))
		ps.Dirty = true
	}
	if len(by) > 0 {
		t.Founders = append(t.Founders, townFounders{t.op.Stage, by})
	}
	t.Given = map[string]float64{}
}

// closeTownLocked removes a colony that a deleted player left, once hardly anyone lives there.
func (w *World) closeTownLocked(t *npcTown) {
	planetID, id := t.op.PlanetID, t.op.ID
	w.dropTownLocked(t)
	w.forgetLostLocked(slices.DeleteFunc(slices.Clone(w.lost), func(l *lostColony) bool { return l.Colony.ID != id }))
	w.sendGroundLocked(planetID)
}

// forgetFounderLocked leaves nothing of a deleted player in the colonies they helped.
func (w *World) forgetFounderLocked(id string) {
	for _, t := range w.towns {
		if _, ok := t.Given[id]; ok {
			delete(t.Given, id)
			w.townsDirty = true
		}
		for i := range t.Founders {
			for j := range t.Founders[i].By {
				if f := &t.Founders[i].By[j]; f.ID == id {
					*f, w.townsDirty = founder{Name: store.FormerPilot}, true
				}
			}
		}
	}
	w.saveTownsLocked()
}

func (w *World) showTownLocked(id string, out *catalog.TownLights) {
	t := w.towns[id]
	if t == nil {
		return
	}
	for _, n := range planet.Needs(t.op) {
		if left := t.Stock[n.ID]; left > 0 {
			if out.Stock == nil {
				out.Stock = map[catalog.ResourceID]float64{}
			}
			out.Stock[n.ID] = math.Max(0.1, roundTo(left/townUses(t.op, n), 10))
		}
	}
	out.Supplied, out.Full = int(t.Supplied), t.full
	for _, f := range t.Founders {
		names := make([]string, len(f.By))
		for i := range f.By {
			names[i] = f.By[i].Name
		}
		out.Founders = append(out.Founders, catalog.StageFounders{Stage: f.Stage, Names: names})
	}
}
