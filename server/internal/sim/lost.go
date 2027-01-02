package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

// What becomes of colonies that their owners neglect until nothing is left of their condition. Big ones
// revolt and run themselves. Small ones fall into ruin.

const lostStateKey = "lost_colonies"

// lostColony is saved with all others as one value.
type lostColony struct {
	Colony catalog.OutpostState `json:"colony"`
	Name   string               `json:"name,omitempty"`   // that it gave itself. Ruins have none.
	Former string               `json:"former,omitempty"` // player ID of who lost it, unless they gave it up or were deleted
	AtMs   int64                `json:"atMs"`
	Trust  float64              `json:"trust,omitempty"` // in its former owner, up to 100
	Today  trustToday           `json:"today,omitzero"`
}

func (l *lostColony) ruin() bool                    { return l.Name == "" }
func (l *lostColony) daysAgo(now time.Time) float64 { return float64(now.UnixMilli()-l.AtMs) / dayMs }

func (w *World) loadLostLocked(ctx context.Context) error {
	if w.store == nil {
		return nil
	}
	js, err := w.store.LoadWorldState(ctx, lostStateKey)
	if err != nil || js == "" {
		return err
	}
	if err := json.Unmarshal([]byte(js), &w.lost); err != nil {
		return fmt.Errorf("lost colonies: %w", err)
	}
	return nil
}

func (w *World) saveLostLocked() {
	if w.store != nil {
		js, _ := json.Marshal(w.lost)
		w.saved("lost colonies", w.store.SaveWorldState(context.Background(), lostStateKey, string(js)))
	}
}

// placeLostLocked puts the colonies that run themselves back on the ground when the world is opened. If
// saving was cut off in between, a colony may be with its owner as well, and then it stays theirs.
func (w *World) placeLostLocked() {
	n := len(w.lost)
	w.lost = slices.DeleteFunc(w.lost, func(l *lostColony) bool {
		return slices.ContainsFunc(w.settlers[l.Colony.PlanetID], func(ps *PlayerSession) bool {
			return slices.ContainsFunc(ps.Outposts, func(o catalog.OutpostState) bool {
				return o.Hex != nil && o.PlanetID == l.Colony.PlanetID && *o.Hex == *l.Colony.Hex
			})
		})
	})
	if len(w.lost) < n {
		w.saveLostLocked()
	}
	for _, l := range w.lost {
		if !l.ruin() {
			w.placeIndependentLocked(l)
		}
	}
}

func (w *World) placeIndependentLocked(l *lostColony) {
	if t := w.towns[l.Colony.ID]; t != nil {
		w.settleTownLocked(t, catalog.NPCs.Settlers)
	} else {
		w.settleNPCLocked(l.Colony, catalog.NPCs.Settlers)
	}
}

func (w *World) npcColonyNameLocked(op *catalog.OutpostState) string {
	for _, l := range w.lost {
		if l.Colony.ID == op.ID {
			return l.Name
		}
	}
	return w.npcColonies[op.SystemID].name
}

func (w *World) forgetLostLocked(gone []*lostColony) {
	w.lost = slices.DeleteFunc(w.lost, func(o *lostColony) bool { return slices.Contains(gone, o) })
	w.saveLostLocked()
}

// forgetFormerLocked removes a deleted player from what they lost.
func (w *World) forgetFormerLocked(id string) {
	w.forgetFounderLocked(id)
	changed := false
	for _, l := range w.lost {
		if l.Former == id {
			l.Former, changed = "", true
		}
	}
	if changed {
		w.saveLostLocked()
	}
}

func (w *World) nameTakenLocked(l *lostColony) bool {
	for _, c := range w.npcColonies {
		if c.name == l.Name {
			return true
		}
	}
	return slices.ContainsFunc(w.lost, func(o *lostColony) bool { return o != l && o.Name == l.Name })
}

// ruinsNearLocked are those that a colony on a hex would replace.
func (w *World) ruinsNearLocked(planetID string, hex, width int) (out []*lostColony) {
	for _, l := range w.lost {
		if l.ruin() && l.Colony.PlanetID == planetID && planet.Distance(*l.Colony.Hex, hex, width, true) < catalog.Planets.Settlement.MinDistance {
			out = append(out, l)
		}
	}
	return out
}

func (w *World) ruinsOnLocked(ps *PlayerSession, planetID string) (out []catalog.SurfaceRuin) {
	c := catalog.Town.Care
	for _, l := range w.lost {
		if !l.ruin() || l.Colony.PlanetID != planetID {
			continue
		}
		days := l.daysAgo(w.now())
		r := catalog.SurfaceRuin{Hex: *l.Colony.Hex, Days: int(days)}
		if days < c.RuinDays {
			r.Buildings, r.Roads, r.Project, r.Monument, r.Port = l.Colony.Buildings, l.Colony.Roads, l.Colony.Project.View(), l.Colony.Monument, l.Colony.Port.View()
		}
		if days < c.ClaimDays && l.Former != "" {
			r.Claim, r.Mine = int(math.Ceil(c.ClaimDays-days)), l.Former == ps.ID
		}
		out = append(out, r)
	}
	return out
}

// lostByLocked lists what a player lost for as long as they can do something about it.
func (w *World) lostByLocked(ps *PlayerSession) (out []catalog.LostColony) {
	for _, l := range w.lost {
		days := catalog.Town.Care.ClaimDays
		if !l.ruin() {
			days = catalog.Town.Care.Trust.Days
		}
		left := days - l.daysAgo(w.now())
		if l.Former != ps.ID || left <= 0 {
			continue
		}
		op := &l.Colony
		one := catalog.LostColony{ID: op.ID, PlanetID: op.PlanetID, PlanetName: op.PlanetName, SystemID: op.SystemID, SystemName: op.SystemName,
			Name: l.Name, DaysLeft: int(math.Ceil(left))}
		if !l.ruin() {
			w.showTrustLocked(l, &one)
			one.Blocked = colonyOn(ps, l.Colony.PlanetID)
		}
		out = append(out, one)
	}
	return out
}

func (w *World) joinedLocked(ps *PlayerSession, sysID string) bool {
	return w.stars[sysID].Security == catalog.SecurityCore || w.relayNetworkLocked(ps.ID)[sysID]
}

// loseColonyLocked takes the smallest colony with nothing left of its condition, and then none for a while.
func (w *World) loseColonyLocked(ps *PlayerSession) {
	at := -1
	for i := range ps.Outposts {
		if op := &ps.Outposts[i]; op.Hex != nil && op.Neglect >= 100 && (at < 0 || op.Population < ps.Outposts[at].Population) {
			at = i
		}
	}
	if at < 0 {
		return
	}
	ps.LossWaitSec = catalog.Town.Care.LossDays * 24 * 3600
	name := ps.Outposts[at].PlanetName
	if l := w.releaseColonyLocked(ps, at, ps.ID); l.ruin() {
		w.pushEvent(ps, "danger", fmt.Sprintf("Your colony on %s was neglected for too long, and its people have left. For %.0f days, only you can settle in its ruins, at half the price.", name, catalog.Town.Care.ClaimDays))
	} else {
		w.pushEvent(ps, "danger", fmt.Sprintf("Your colony on %s was neglected for too long, and has declared itself independent. It now calls itself %s. Earn its trust within %.0f days to win it back.", name, l.Name, catalog.Town.Care.Trust.Days))
	}
	w.savePlayerLocked(context.Background(), ps)
}

// releaseColonyLocked takes a colony from its owner. It runs itself from now on, or falls into ruin.
func (w *World) releaseColonyLocked(ps *PlayerSession, at int, former string) *lostColony {
	return w.releaseAsLocked(ps, at, former, planet.Collapses(&ps.Outposts[at], w.joinedLocked(ps, ps.Outposts[at].SystemID)), catalog.NPCs.Growth.RevoltKeeps)
}

// releaseAsLocked does that once it is decided which. keeps is the share of its people that one which
// runs itself never falls below.
func (w *World) releaseAsLocked(ps *PlayerSession, at int, former string, collapses bool, keeps float64) *lostColony {
	op := ps.Outposts[at]
	if op.Ward != "" && op.Hex != nil { // lost with the colony
		op.Ward = ""
		op.Works = planet.TownWorks(&op, w.surfaceLocked(w.planetLocked(op.PlanetID)))
	}
	l := &lostColony{Former: former, AtMs: w.now().UnixMilli()}
	// Nothing about how its owner ran it, or that lay in its store, stays.
	l.Colony = catalog.OutpostState{
		ID: w.genID("lost"), PlanetID: op.PlanetID, PlanetName: op.PlanetName, SystemID: op.SystemID, SystemName: op.SystemName, Tier: op.Tier,
		PrimaryResource: op.PrimaryResource, SecondaryResource: op.SecondaryResource, Richness: op.Richness, ExtractorLevel: op.ExtractorLevel, RefineryLevel: op.RefineryLevel,
		Stage: op.Stage, Buildings: op.Buildings, Roads: op.Roads, Project: op.Project, Monument: op.Monument, Works: op.Works, StorageCapacity: op.StorageCapacity, BuildPercent: op.BuildPercent,
		Hex: op.Hex, SiteGrowth: op.SiteGrowth, Population: op.Population, Morale: catalog.Planets.Colony.StartMorale, Storage: map[catalog.ResourceID]int{},
		Region: op.Region, Speciality: op.Speciality,
	}
	if op.Port != nil { // from now on it is open to everyone, without tax
		l.Colony.Port = &catalog.Port{Hex: op.Port.Hex, Level: op.Port.Level}
	}
	ps.leaveHome(&ps.Outposts[at]) // whoever ran it still runs the others
	ps.Outposts = slices.Delete(ps.Outposts, at, at+1)
	if !slices.ContainsFunc(ps.Outposts, func(o catalog.OutpostState) bool { return o.PlanetID == op.PlanetID }) {
		w.settlers[op.PlanetID] = slices.DeleteFunc(slices.Clone(w.settlers[op.PlanetID]), func(o *PlayerSession) bool { return o == ps })
	}
	w.lost = append(w.lost, l)
	if collapses {
		l.Colony.Population = 0
	} else {
		l.Name = npcName(l.Colony.ID)
		for i := 2; w.nameTakenLocked(l); i++ {
			l.Name = npcName(fmt.Sprint(l.Colony.ID, i))
		}
		// It gets the protection that its hazard calls for, like every colony run by NPCs.
		l.Colony.DefenseLevel = max(op.DefenseLevel, min(w.hazardLocked(op.SystemID), catalog.OutpostUpgradeMaxLevel(catalog.UpgradeDefense)))
		town := w.newTownLocked(w.settleNPCLocked(l.Colony, catalog.NPCs.Settlers), op.Population*keeps)
		w.addPortLocked(town.op)
		w.saveTownsLocked()
	}
	// First, so that a colony is never with nobody if saving is cut off.
	w.saveLostLocked()
	w.nudgeMarketTowardDemandLocked(op.SystemID)
	w.sendGroundLocked(op.PlanetID)
	return l
}

// storeInWarehouseLocked collects all that an outpost holds before it is gone.
func (w *World) storeInWarehouseLocked(ps *PlayerSession, op *catalog.OutpostState) {
	for _, rid := range catalog.ResourceOrder {
		if n := op.Storage[rid]; n > 0 {
			ps.addToWarehouse(op.SystemID, rid, n)
			w.recordLedger(context.Background(), "salvage", moveEntries("world:salvage", "player:"+ps.ID, string(rid), int64(n)))
		}
	}
}

// letGoLocked gives up a colony at once, for its stores and half of the goods in its buildings.
func (w *World) letGoLocked(ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		OutpostID string `json:"outpostId"`
	}
	_ = json.Unmarshal(raw, &c)
	at := slices.IndexFunc(ps.Outposts, func(o catalog.OutpostState) bool { return o.ID == c.OutpostID && o.Hex != nil })
	if at < 0 {
		return &CmdError{Code: "INVALID_INPUT", Message: "Colony not found."}
	}
	if own := &ps.Outposts[at]; own.Ward != "" {
		w.takeWardLocked(ps, own)
		planet.Rebuild(own, w.surfaceLocked(w.planetLocked(own.PlanetID)))
	}
	op := ps.Outposts[at]
	back := map[catalog.ResourceID]int{}
	for _, b := range op.Buildings {
		for rid, n := range buildingGoods(b) {
			back[rid] += n
		}
	}
	if op.Port != nil {
		for rid, n := range goodsBack(catalog.Ports.Building, op.Port.Level) {
			back[rid] += n
		}
	}
	var entries []store.LedgerEntry
	for _, rid := range catalog.ResourceOrder {
		if n := back[rid]; n > 0 {
			ps.addToWarehouse(op.SystemID, rid, n)
			entries = append(entries, moveEntries("npc:treasury", "player:"+ps.ID, string(rid), int64(n))...)
		}
	}
	if len(entries) > 0 {
		w.recordLedger(context.Background(), "colony_removal", entries)
	}
	w.storeInWarehouseLocked(ps, &op)
	if l := w.releaseColonyLocked(ps, at, ""); l.ruin() {
		w.pushEvent(ps, "info", "You gave up "+op.PlanetName+", and its people have left.")
	} else {
		w.pushEvent(ps, "info", fmt.Sprintf("You let %s go. It runs itself now, as %s.", op.PlanetName, l.Name))
	}
	if ps.CurrentSystemID == op.SystemID && ps.Player.JumpTransit == nil {
		w.collectStrandedGoodsLocked(ps)
	}
	return nil
}

// buildingGoods are the goods that come back for a building.
func buildingGoods(b catalog.Building) map[catalog.ResourceID]int {
	return goodsBack(catalog.BuildingsByID[b.Kind], b.Level)
}

func goodsBack(def catalog.BuildingDef, atLevel int) map[catalog.ResourceID]int {
	out := map[catalog.ResourceID]int{}
	for rid, n := range def.Goods {
		total := 0
		for level := range atLevel {
			total += n * catalog.Town.LevelGoods[level]
		}
		out[rid] = int(float64(total) * catalog.Town.RefundShare)
	}
	return out
}

// welcomeBack gives an owner who was away a few days to save a colony that is almost lost.
func welcomeBack(ps *PlayerSession) {
	if ps.OfflineSec < 24*3600 {
		return
	}
	for i := range ps.Outposts {
		ps.Outposts[i].Neglect = math.Min(ps.Outposts[i].Neglect, 100-catalog.Town.Care.BackAt)
	}
}

// caretakerDays is how long a Caretaker holds a colony without its owner.
func (ps *PlayerSession) caretakerDays() float64 {
	return planet.LeadDays(&catalog.OutpostState{Governor: &catalog.Governor{Type: catalog.GovernorCaretaker}, Systems: hasResearch(ps, catalog.Colonies.Systems.Research)})
}

// goAwayLocked puts Caretakers in charge of all colonies, or brings back who ran them before.
func (w *World) goAwayLocked(ps *PlayerSession, away bool) *CmdError {
	def := catalog.GovernorTypes[catalog.GovernorCaretaker]
	if away && !hasResearch(ps, def.Research) {
		return &CmdError{Code: "FORBIDDEN", Message: "Research " + catalog.ResearchTree[def.Research].Name + " first."}
	}
	n := 0
	for i := range ps.Outposts {
		op := &ps.Outposts[i]
		if op.Hex == nil {
			continue
		}
		switch {
		case away && op.StandIn == nil && (op.Governor == nil || op.Governor.Type != def.ID):
			planet.StandIn(op, w.planetLocked(op.PlanetID).profile)
		case !away && op.StandIn != nil:
			planet.StandDown(op)
		default:
			continue
		}
		op.Margin = planet.Margin(op, false)
		n++
	}
	w.orderColoniesLocked(ps)
	switch {
	case n == 0:
		return &CmdError{Code: "INVALID_INPUT", Message: "Nothing would change."}
	case away:
		w.pushEvent(ps, "success", fmt.Sprintf("Caretakers look after your colonies for up to %.0f days. Press \"I'm back\" in Empire when you return.", ps.caretakerDays()))
	default:
		w.pushEvent(ps, "success", "Welcome back. Your colonies are run as before.")
	}
	return nil
}
