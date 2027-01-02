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
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

// Paid jobs to move goods: "move" contracts, whose goods wait in the issuer's warehouse, and jobs of
// NPC colonies. Haulers leave no deposit. What others see is how often they delivered.

// haulState is what is saved of a pilot's hauling.
type haulState struct {
	Taken         []catalog.HaulJob  `json:"taken,omitempty"`
	Record        catalog.HaulRecord `json:"record"`
	Day           int64              `json:"day,omitempty"`  // which Used counts for
	Used          []string           `json:"used,omitempty"` // places on boards whose job of the day they took
	BarredUntilMs int64              `json:"barredUntilMs,omitempty"`
	SkippedDays   int64              `json:"skippedDays,omitempty"` // by ToolDay
}

// haulOffers are the jobs on the board of the station where a pilot is docked.
type haulOffers struct {
	key  string
	jobs []catalog.HaulJob
}

// haulPay is what moving goods is worth. suggestedPay in src/sim-core/hauls.ts does the same.
func haulPay(rid catalog.ResourceID, units int, ly float64, hazard int) int64 {
	h, res := catalog.Rules.Haul, catalog.Resources[rid]
	loads := math.Ceil(float64(units)*res.VolumePerUnit/h.Load - 1e-9)
	trip := (h.Credits + h.PerLY*ly) * (1 + h.PerHazard*float64(hazard))
	return int64(math.Round(loads*trip + h.ValueShare*float64(units)*float64(res.BasePrice)))
}

func (w *World) payBetween(rid catalog.ResourceID, units int, from, to string) int64 {
	a, b := w.stars[from], w.stars[to]
	return haulPay(rid, units, starDist(a, b), max(a.HazardLevel, b.HazardLevel))
}

func (w *World) haulDueMs(from, to string) int64 {
	h := catalog.Rules.Haul
	hours := h.Hours
	if starDist(w.stars[from], w.stars[to]) > h.FarLY {
		hours = h.FarHours
	}
	return w.now().UnixMilli() + hours*3_600_000
}

func proven(r catalog.HaulRecord) bool {
	h := catalog.Rules.Haul
	return r.Done >= h.ProvenJobs && float64(r.Done) >= h.ProvenShare*float64(r.Done+r.Missed)
}

func haulsAtOnce(ps *PlayerSession) int {
	if proven(ps.Haul.Record) {
		return catalog.Rules.Haul.AtOnce
	}
	return catalog.Rules.Haul.AtOnceUnproven
}

// roomForHaulLocked says why a pilot cannot take another job.
func (w *World) roomForHaulLocked(ps *PlayerSession) *CmdError {
	n := len(ps.Haul.Taken)
	for _, ct := range w.contracts {
		if ct.Kind == "move" && ct.Status == "accepted" && *ct.AssigneeID == ps.ID {
			n++
		}
	}
	if n < haulsAtOnce(ps) {
		return nil
	}
	if proven(ps.Haul.Record) {
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("You can have %d haul jobs at once. Finish one first.", n)}
	}
	return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("Finish your haul job first. You can take %d at once when you have delivered %d and kept %.0f%% of your jobs.",
		catalog.Rules.Haul.AtOnce, catalog.Rules.Haul.ProvenJobs, catalog.Rules.Haul.ProvenShare*100)}
}

// showRecordLocked puts a pilot's record on the contracts they work on, for others to see.
func (w *World) showRecordLocked(ps *PlayerSession) {
	for i := range w.contracts {
		if ct := &w.contracts[i]; ct.Kind == "move" && ct.AssigneeID != nil && *ct.AssigneeID == ps.ID {
			r := ps.Haul.Record
			ct.AssigneeRecord = &r
		}
	}
}

func (w *World) countHaulLocked(ps *PlayerSession, kept bool) {
	if kept {
		ps.Haul.Record.Done++
	} else {
		ps.Haul.Record.Missed++
	}
	ps.Dirty = true
	w.showRecordLocked(ps)
}

// Jobs of NPC colonies

func (w *World) haulDay(ps *PlayerSession) int64 {
	return w.now().UnixMilli()/dayMs + ps.Haul.SkippedDays
}

func (w *World) haulViewLocked(ps *PlayerSession) catalog.HaulView {
	v := catalog.HaulView{Offers: slices.Clone(w.haulOffersLocked(ps)), Taken: slices.Clone(ps.Haul.Taken),
		Record: ps.Haul.Record, Proven: proven(ps.Haul.Record), AtOnce: haulsAtOnce(ps)}
	if ps.Haul.BarredUntilMs > w.now().UnixMilli() {
		v.BarredUntil = ps.Haul.BarredUntilMs
	}
	if v.Offers == nil {
		v.Offers = []catalog.HaulJob{}
	}
	if v.Taken == nil {
		v.Taken = []catalog.HaulJob{}
	}
	return v
}

// colonyThereLocked is the colony that NPCs have in a system since the world began, if it has been
// built. It is nil for a system nobody has been near.
func (w *World) colonyThereLocked(sysID string) (op *catalog.OutpostState) {
	inst := w.systems[sysID]
	if inst == nil {
		return nil
	}
	for _, pl := range inst.State.Planets {
		w.holdingsOnLocked(pl.ID, func(_ *PlayerSession, o *catalog.OutpostState) {
			if o.ID == "npc-colony-"+sysID {
				op = o
			}
		})
	}
	return op
}

// haulOffersLocked lists the jobs of the day at the station where a pilot is docked, without those they
// took. They stay the same while the pilot is there, and are the same for others who know the same systems.
func (w *World) haulOffersLocked(ps *PlayerSession) []catalog.HaulJob {
	if ps.Player.DockedStationID == nil || len(w.npcColonies) == 0 {
		return nil
	}
	day, sysID := w.haulDay(ps), ps.CurrentSystemID
	used := 0
	if ps.Haul.Day == day {
		used = len(ps.Haul.Used)
	}
	key := fmt.Sprint(day, sysID, landedAt(&ps.Player), len(ps.Charted), ps.AllCharted, used)
	if ps.offers.key != key {
		ps.offers = haulOffers{key, append(w.passengerOffersLocked(ps, day), w.makeOffersLocked(ps, day, sysID)...)}
	}
	return ps.offers.jobs
}

func (w *World) makeOffersLocked(ps *PlayerSession, day int64, sysID string) []catalog.HaulJob {
	r := catalog.Rules.Haul.Colonies
	near := func(of string) []catalog.StarSystemDef { // colonies the pilot can find, nearest first
		var out []catalog.StarSystemDef
		here := w.stars[of]
		w.starIndex.Near(here.X, here.Y, r.WithinLY, func(s catalog.StarSystemDef, _ float64) {
			if _, ok := w.npcColonies[s.ID]; !ok || !ps.AllCharted && !ps.Charted[s.ID] {
				return
			}
			if w.systems[s.ID] != nil && w.colonyThereLocked(s.ID) == nil {
				return // there was no room for it
			}
			out = append(out, s)
		})
		slices.SortFunc(out, func(a, b catalog.StarSystemDef) int {
			return cmp.Or(cmp.Compare(starDist(here, a), starDist(here, b)), cmp.Compare(a.ID, b.ID))
		})
		return out
	}
	var out []catalog.HaulJob
	from := near(sysID)
	for slot := range r.Jobs {
		place := fmt.Sprintf("%s:%d", sysID, slot)
		rng := prng.NewSeededRng(prng.HashString(fmt.Sprintf("%d:%d:%s:haul", w.worldSeed, day, place)))
		if len(from) == 0 {
			break
		}
		a := from[rng.Int(0, min(len(from), r.Jobs)-1)]
		to := slices.DeleteFunc(near(a.ID), func(s catalog.StarSystemDef) bool { return s.ID == a.ID })
		if len(to) == 0 {
			continue
		}
		// The first job of a board goes to one of the nearest colonies, and the last to one of the furthest.
		b := to[rng.Int(len(to)*slot/r.Jobs, max(len(to)*slot/r.Jobs, len(to)*(slot+1)/r.Jobs-1))]
		if ps.Haul.Day == day && slices.Contains(ps.Haul.Used, place) {
			continue
		}
		rid, units := w.wantedLocked(b.ID, slot == r.Jobs-1, rng)
		out = append(out, catalog.HaulJob{
			ID: fmt.Sprintf("job:%d:%s:%s:%s", day, place, b.ID, rid), FromSystemID: a.ID, ToSystemID: b.ID,
			From: w.npcColonies[a.ID].name, To: w.npcColonies[b.ID].name,
			ResourceID: rid, Quantity: units, RewardCredits: w.payBetween(rid, units, a.ID, b.ID),
		})
	}
	return out
}

// wantedLocked is what a colony wants brought: the supply it is shortest of, or goods to build with.
func (w *World) wantedLocked(sysID string, building bool, rng *prng.SeededRng) (catalog.ResourceID, int) {
	r := catalog.Rules.Haul.Colonies
	most := func(rid catalog.ResourceID) float64 {
		res := catalog.Resources[rid]
		return math.Floor(math.Min(r.MostVolume/res.VolumePerUnit, r.MostValue/float64(res.BasePrice)))
	}
	if !building {
		op, stock := w.townNeedsLocked(sysID)
		if rid, units := shortestSupply(op, stock, rng); units >= 1 {
			return rid, int(math.Max(1, math.Min(units, most(rid))))
		}
	}
	rid := r.Goods[rng.Int(0, len(r.Goods)-1)]
	return rid, int(math.Ceil(most(rid) * rng.Range(0.5, 1)))
}

// townNeedsLocked is a colony as far as its needs go, and what pilots have brought it. It need not be built yet.
func (w *World) townNeedsLocked(sysID string) (*catalog.OutpostState, map[catalog.ResourceID]float64) {
	if t := w.towns["npc-colony-"+sysID]; t != nil && t.op != nil {
		return t.op, t.Stock
	}
	c := w.npcColonies[sysID]
	return &catalog.OutpostState{Stage: c.stage, Population: float64(c.people)}, nil
}

// shortestSupply is the supply a colony is shortest of, and what it can use of it in the days it stores for.
func shortestSupply(op *catalog.OutpostState, stock map[catalog.ResourceID]float64, rng *prng.SeededRng) (catalog.ResourceID, float64) {
	needs, best, least := planet.Needs(op), catalog.NeedDef{}, 1.0
	if len(needs) == 0 {
		return "", 0
	}
	first := rng.Int(0, len(needs)-1) // among those it is equally short of
	for i := range needs {
		n := needs[(first+i)%len(needs)]
		if full := stock[n.ID] / (townUses(op, n) * catalog.NPCs.Growth.StockDays); full < least-1e-9 {
			best, least = n, full
		}
	}
	if best.ID == "" {
		return "", 0
	}
	return best.ID, math.Ceil(townUses(op, best)*catalog.NPCs.Growth.StockDays - stock[best.ID] - 1e-9)
}

// takeHaulLocked takes a job from the board. Its pay is set aside at once, out of what NPC colonies pay
// the pilot in a day, so that it is certain when they deliver.
func (w *World) takeHaulLocked(ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		JobID string `json:"jobId"`
	}
	_ = json.Unmarshal(raw, &c)
	offers := w.haulOffersLocked(ps)
	at := slices.IndexFunc(offers, func(j catalog.HaulJob) bool { return j.ID == c.JobID })
	if at < 0 {
		return &CmdError{Code: "NOT_FOUND", Message: "That job is gone. Look at the others."}
	}
	job, now := offers[at], w.now().UnixMilli()
	if left := ps.Haul.BarredUntilMs - now; left > 0 {
		return &CmdError{Code: "FORBIDDEN", Message: "Colonies give you no jobs for another " + hoursLeft(left) + ", because you did not deliver."}
	}
	if err := w.roomForHaulLocked(ps); err != nil {
		return err
	}
	if w.npcTradeLeftLocked(ps) < float64(job.RewardCredits) {
		return &CmdError{Code: "EXCHANGE_LIMIT", Message: "Colonies cannot pay you that much more today. Try a smaller job, or come back tomorrow."}
	}
	if isPassengers(&job) {
		if err := w.boardPassengersLocked(ps, job); err != nil {
			return err
		}
		w.usePlaceLocked(ps, job.ID)
		return nil
	}
	for _, id := range []string{job.FromSystemID, job.ToSystemID} {
		if w.ensureSystem(id); w.colonyThereLocked(id) == nil {
			ps.offers = haulOffers{}
			return &CmdError{Code: "NOT_FOUND", Message: "That colony has closed. Look at the other jobs."}
		}
	}
	w.usePlaceLocked(ps, job.ID)
	w.startJobOfColonyLocked(ps, job)
	w.pushEvent(ps, "success", fmt.Sprintf("Job taken. Pick up %d %s from %s in %s.", job.Quantity, catalog.Resources[job.ResourceID].Name, job.From, w.stars[job.FromSystemID].Name))
	return nil
}

// usePlaceLocked notes that a pilot took the job of the day from a place on a board. The ID of a job names the place.
func (w *World) usePlaceLocked(ps *PlayerSession, jobID string) {
	day := w.haulDay(ps)
	if ps.Haul.Day != day {
		ps.Haul.Day, ps.Haul.Used = day, nil
	}
	places := []string{}
	for slot := range catalog.Rules.Haul.Colonies.Jobs {
		places = append(places, fmt.Sprintf("%s:%d", ps.CurrentSystemID, slot))
	}
	for slot := range catalog.Ports.Passengers.Jobs {
		places = append(places, fmt.Sprintf("%s:%d", landedAt(&ps.Player), slot))
	}
	for _, place := range places {
		if strings.HasPrefix(jobID, fmt.Sprintf("job:%d:%s:", day, place)) || strings.HasPrefix(jobID, fmt.Sprintf("trip:%d:%s:", day, place)) {
			ps.Haul.Used = append(ps.Haul.Used, place)
		}
	}
}

// startJobOfColonyLocked adds a job to those a pilot works on, and sets its pay aside.
func (w *World) startJobOfColonyLocked(ps *PlayerSession, job catalog.HaulJob) {
	w.setAsideLocked(ps, float64(job.RewardCredits))
	job.DueAtMs, job.TakenDay = w.haulDueMs(job.FromSystemID, job.ToSystemID), w.now().UnixMilli()/dayMs
	ps.Haul.Taken = append(ps.Haul.Taken, job)
}

// setAsideLocked counts credits towards what NPC colonies pay a pilot today, or gives them back.
func (w *World) setAsideLocked(ps *PlayerSession, credits float64) {
	most, _ := w.allowanceLocked()
	ps.NPCTrade = npcTrade{Day: w.now().UnixMilli() / dayMs, Paid: math.Max(0, w.paidTodayLocked(ps)+credits)}
	ps.ExchangeAllowance = math.Max(0, math.Min(math.Max(most, ps.ExchangeAllowance), ps.ExchangeAllowance-credits))
}

// finishJobLocked ends a job of a colony and pays for the share that was delivered.
func (w *World) finishJobLocked(ps *PlayerSession, job *catalog.HaulJob, late bool) {
	j := *job
	ps.Haul.Taken = slices.DeleteFunc(slices.Clone(ps.Haul.Taken), func(o catalog.HaulJob) bool { return o.ID == j.ID })
	ps.Dirty = true
	paid := j.RewardCredits * int64(j.Delivered) / int64(j.Quantity)
	if paid > 0 {
		ps.Player.Credits += paid
		ps.StatsTracker.TotalCreditsEarned += paid
		w.recordLedger(context.Background(), "npc_haul", moveEntries("npc:exchange", "player:"+ps.ID, "credits", paid))
	}
	switch {
	case isPassengers(&j) && j.Delivered == j.Quantity:
		w.countHaulLocked(ps, true)
		w.pushEvent(ps, "success", fmt.Sprintf("%s got off at %s. +%d cr.", j.Group, j.To, paid))
	case j.Delivered == j.Quantity:
		w.countHaulLocked(ps, true)
		w.pushEvent(ps, "success", fmt.Sprintf("Job done: %d %s for %s. +%d cr.", j.Quantity, catalog.Resources[j.ResourceID].Name, j.To, paid))
	case late || j.Loaded > j.Delivered:
		w.countHaulLocked(ps, false)
		ps.Haul.BarredUntilMs = w.now().UnixMilli() + catalog.Rules.Haul.Colonies.BarDays*dayMs
		w.pushEvent(ps, "warn", fmt.Sprintf("You did not finish the job for %s. It is on your record, and colonies give you no jobs for %d days.", j.To, catalog.Rules.Haul.Colonies.BarDays))
	default:
		if j.TakenDay == w.now().UnixMilli()/dayMs {
			w.setAsideLocked(ps, -float64(j.RewardCredits-paid))
		}
		w.pushEvent(ps, "info", "You gave up the job for "+j.To+". It is not on your record.")
	}
}

// Work on any job

// haul is a job of either kind that a pilot works on.
type haul struct {
	from, to          string
	rid               catalog.ResourceID
	quantity          int
	loaded, delivered *int
	job               *catalog.HaulJob
	ct                *catalog.ContractItem
}

func contractHaul(ct *catalog.ContractItem) *haul {
	return &haul{ct.OriginSystemID, ct.TargetSystemID, ct.ResourceID, ct.Quantity, &ct.Loaded, &ct.Delivered, nil, ct}
}

func (w *World) haulOfLocked(ps *PlayerSession, id string) *haul {
	for i := range ps.Haul.Taken {
		if j := &ps.Haul.Taken[i]; j.ID == id {
			return &haul{j.FromSystemID, j.ToSystemID, j.ResourceID, j.Quantity, &j.Loaded, &j.Delivered, j, nil}
		}
	}
	for i := range w.contracts {
		if ct := &w.contracts[i]; ct.ID == id && ct.Kind == "move" && ct.Status == "accepted" && *ct.AssigneeID == ps.ID {
			return contractHaul(ct)
		}
	}
	return nil
}

// haulGoodsLocked is what a pilot has loaded for their jobs and not delivered yet. haulGoods in src/sim-core/hauls.ts
// does the same.
func (w *World) haulGoodsLocked(ps *PlayerSession) map[catalog.ResourceID]int {
	out := map[catalog.ResourceID]int{}
	for _, j := range ps.Haul.Taken {
		if isPassengers(&j) {
			continue
		}
		out[j.ResourceID] += j.Loaded - j.Delivered
	}
	for _, ct := range w.contracts {
		if ct.Kind == "move" && ct.Status == "accepted" && *ct.AssigneeID == ps.ID {
			out[ct.ResourceID] += ct.Loaded - ct.Delivered
		}
	}
	return out
}

// atStopLocked says why a pilot cannot load or unload in a system. Colonies send a shuttle to any ship in
// their system. Players' goods are in a warehouse, so the ship must dock if there is anywhere to.
func (w *World) atStopLocked(ps *PlayerSession, h *haul, sysID string) *CmdError {
	if ps.CurrentSystemID != sysID || ps.Player.JumpTransit != nil {
		return &CmdError{Code: "OUT_OF_RANGE", Message: "Fly to " + w.stars[sysID].Name + " first."}
	}
	if h.ct != nil && (ps.Player.DockedStationID == nil || isAboard(&ps.Player)) && w.hasPublicDockLocked(sysID) {
		return &CmdError{Code: "NOT_DOCKED", Message: "Dock in " + w.stars[sysID].Name + " first."}
	}
	return nil
}

func (w *World) workOnHaulLocked(ctx context.Context, ps *PlayerSession, what string, raw json.RawMessage) *CmdError {
	var c struct {
		JobID      string `json:"jobId"`
		ContractID string `json:"contractId"`
	}
	_ = json.Unmarshal(raw, &c)
	h := w.haulOfLocked(ps, cmp.Or(c.JobID, c.ContractID))
	if h == nil {
		return &CmdError{Code: "NOT_FOUND", Message: "You do not have that job."}
	}
	if h.job != nil && isPassengers(h.job) {
		if what != "DROP_HAUL" {
			return &CmdError{Code: "FORBIDDEN", Message: "They get off by themselves when you land at " + h.job.To + "."}
		}
		// Nobody is to blame if they are still where they came aboard, or if there is nowhere to take them.
		port := w.portLocked(h.job.ToStationID)
		if isPort(landedAt(&ps.Player)) && ps.CurrentSystemID == h.from || port == nil || port.AccessMode == catalog.AccessPrivate && port.OwnerID != ps.ID {
			h.job.Loaded = 0
		}
		w.finishJobLocked(ps, h.job, false)
		return nil
	}
	switch what {
	case "LOAD_HAUL":
		return w.loadHaulLocked(ctx, ps, h)
	case "DELIVER_HAUL":
		return w.deliverHaulLocked(ctx, ps, h)
	}
	w.putBackLocked(ctx, ps, h)
	if h.ct != nil {
		return w.dropMoveLocked(ctx, ps, h.ct)
	}
	w.finishJobLocked(ps, h.job, false)
	return nil
}

// holder is the ledger account of whoever has the goods until they are loaded.
func (h *haul) holder() string {
	if h.ct != nil {
		return contractEscrow
	}
	return "npc:exchange"
}

func (w *World) loadHaulLocked(ctx context.Context, ps *PlayerSession, h *haul) *CmdError {
	if err := w.atStopLocked(ps, h, h.from); err != nil {
		return err
	}
	name := catalog.Resources[h.rid].Name
	left := h.quantity - *h.loaded
	if left <= 0 {
		return &CmdError{Code: "FORBIDDEN", Message: "All of it is loaded. Bring it to " + w.stars[h.to].Name + "."}
	}
	// So nobody can run off with more than one hold full.
	if missing := *h.loaded - *h.delivered - ps.Player.Cargo[h.rid]; missing > 0 {
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("Deliver what you took before you load more. %d %s of it are not in your hold.", missing, name)}
	}
	n := min(left, w.cargoFitLocked(ps, h.rid))
	if n <= 0 {
		return &CmdError{Code: "CARGO_FULL", Message: "Make room in your hold first."}
	}
	ps.Player.Cargo[h.rid] += n
	*h.loaded += n
	w.recordLedger(ctx, "haul_goods", moveEntries(h.holder(), "player:"+ps.ID, string(h.rid), int64(n)))
	w.pushEvent(ps, "success", fmt.Sprintf("Loaded %d of %d %s for %s.", *h.loaded, h.quantity, name, w.stars[h.to].Name))
	if h.ct != nil {
		w.saveContractLocked(ctx, h.ct)
		if issuer := w.players[h.ct.IssuerID]; issuer != nil {
			w.pushEvent(issuer, "info", fmt.Sprintf("%s loaded %d %s in %s.", ps.Callsign, n, name, w.stars[h.from].Name))
			issuer.Dirty = true
		}
	} else {
		if ps.boughtFrom == nil {
			ps.boughtFrom = map[string]int{}
		}
		ps.boughtFrom["npc-colony-"+h.from+":"+string(h.rid)] += n // it must not count as brought there
	}
	return nil
}

func (w *World) deliverHaulLocked(ctx context.Context, ps *PlayerSession, h *haul) *CmdError {
	if err := w.atStopLocked(ps, h, h.to); err != nil {
		return err
	}
	name := catalog.Resources[h.rid].Name
	aboard := *h.loaded - *h.delivered
	if aboard <= 0 {
		return &CmdError{Code: "FORBIDDEN", Message: "Load the goods in " + w.stars[h.from].Name + " first."}
	}
	n := min(aboard, ps.Player.Cargo[h.rid])
	if n <= 0 {
		return &CmdError{Code: "INSUFFICIENT_ORE", Message: "There is no " + name + " in your hold."}
	}
	removeCargo(ps, h.rid, n)
	*h.delivered += n
	done := *h.delivered == h.quantity
	if !done {
		w.pushEvent(ps, "success", fmt.Sprintf("Delivered %d of %d %s.", *h.delivered, h.quantity, name))
	}
	if h.ct != nil {
		if issuer := w.players[h.ct.IssuerID]; issuer != nil {
			issuer.addToWarehouse(h.to, h.rid, n)
			w.pushEvent(issuer, "info", fmt.Sprintf("%d %s arrived in your warehouse in %s.", n, name, w.stars[h.to].Name))
			w.savePlayerLocked(ctx, issuer)
		}
		w.recordLedger(ctx, "haul_goods", moveEntries("player:"+ps.ID, "player:"+h.ct.IssuerID, string(h.rid), int64(n)))
		if done {
			w.finishMoveLocked(ctx, h.ct, ps, false)
		} else {
			w.saveContractLocked(ctx, h.ct)
		}
		return nil
	}
	w.recordLedger(ctx, "haul_goods", moveEntries("player:"+ps.ID, "npc:exchange", string(h.rid), int64(n)))
	ps.forgetSource(h, n)
	if op := w.colonyThereLocked(h.to); op != nil && catalog.Resources[h.rid].Group == "supply" {
		w.bringToTownLocked(ps, op, h.rid, n)
	}
	if done {
		w.finishJobLocked(ps, h.job, false)
	}
	return nil
}

// forgetSource is called for goods of a colony that have left the hold for good.
func (ps *PlayerSession) forgetSource(h *haul, units int) {
	if key := "npc-colony-" + h.from + ":" + string(h.rid); h.job != nil && ps.boughtFrom[key] > 0 {
		ps.boughtFrom[key] = max(0, ps.boughtFrom[key]-units)
	}
}

// putBackLocked returns what is still in the hold, if the pilot is where they loaded it.
func (w *World) putBackLocked(ctx context.Context, ps *PlayerSession, h *haul) {
	n := min(*h.loaded-*h.delivered, ps.Player.Cargo[h.rid])
	if n <= 0 || w.atStopLocked(ps, h, h.from) != nil {
		return
	}
	removeCargo(ps, h.rid, n)
	*h.loaded -= n
	ps.forgetSource(h, n)
	w.recordLedger(ctx, "haul_goods", moveEntries("player:"+ps.ID, h.holder(), string(h.rid), int64(n)))
}

// Contracts to move a player's goods

func (w *World) createMoveLocked(ctx context.Context, ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		From          string             `json:"fromSystemId"`
		To            string             `json:"targetSystemId"`
		ResourceID    catalog.ResourceID `json:"resourceId"`
		Quantity      float64            `json:"quantity"`
		RewardCredits float64            `json:"rewardCredits"`
		ProvenOnly    bool               `json:"provenOnly"`
	}
	if json.Unmarshal(raw, &c) != nil || !isWholeInRange(c.RewardCredits, 1, maxContractCredits) || !isWholeInRange(c.Quantity, 1, maxContractQuantity) {
		return &CmdError{Code: "INVALID_INPUT", Message: "Choose how many to move, and a reward."}
	}
	res, ok := catalog.Resources[c.ResourceID]
	if !ok || c.ResourceID == catalog.ResourceRelic || c.ResourceID == catalog.ResourceHiveCore {
		return &CmdError{Code: "INVALID_INPUT", Message: "Nobody may carry that for you."}
	}
	if c.From == c.To || !w.hasPublicDockLocked(c.From) || !w.hasPublicDockLocked(c.To) {
		return &CmdError{Code: "INVALID_INPUT", Message: "Goods can move between two systems with public stations."}
	}
	units, reward := int(c.Quantity), int64(c.RewardCredits)
	if ps.Warehouses[c.From][c.ResourceID] < units {
		return &CmdError{Code: "INSUFFICIENT_ORE", Message: "You don't have that many in your warehouse in " + w.stars[c.From].Name + "."}
	}
	if err := w.canPostLocked(ps); err != nil {
		return err
	}
	fee := feeOn(reward, catalog.Rules.Market.ListingFeeShare)
	if ps.Player.Credits < reward+fee {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("This needs %d cr, including a %d cr listing fee.", reward+fee, fee)}
	}
	ps.Player.Credits -= reward + fee
	ps.takeFromWarehouse(c.From, c.ResourceID, units)
	w.recordLedger(ctx, "contract_escrow", append(moveEntries("player:"+ps.ID, contractEscrow, "credits", reward),
		moveEntries("player:"+ps.ID, contractEscrow, string(c.ResourceID), int64(units))...))
	w.recordLedger(ctx, "listing_fee", moveEntries("player:"+ps.ID, "npc:market_fee", "credits", fee))
	ct := catalog.ContractItem{
		ID: w.genID("ctr"), Kind: "move", IssuerID: ps.ID, IssuerCallsign: ps.Callsign,
		OriginSystemID: c.From, TargetSystemID: c.To, ResourceID: c.ResourceID, Quantity: units,
		RewardCredits: reward, Status: "open", ProvenOnly: c.ProvenOnly, CreatedAtMs: w.now().UnixMilli(),
		// Made by the game, so that nobody has to check what players write here.
		Title: fmt.Sprintf("%d %s to %s", units, res.Name, w.stars[c.To].Name),
	}
	w.contracts = append(w.contracts, ct)
	w.saveContractLocked(ctx, &ct)
	return nil
}

func (w *World) acceptMoveLocked(ctx context.Context, ps *PlayerSession, ct *catalog.ContractItem) *CmdError {
	if ct.ProvenOnly && !proven(ps.Haul.Record) {
		h := catalog.Rules.Haul
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("This job is for proven haulers: %d deliveries, and %.0f%% of jobs kept. Jobs from colonies count.", h.ProvenJobs, h.ProvenShare*100)}
	}
	if err := w.roomForHaulLocked(ps); err != nil {
		return err
	}
	id, name := ps.ID, ps.Callsign
	ct.AssigneeID, ct.AssigneeCallsign, ct.Status = &id, &name, "accepted"
	ct.DueAtMs = w.haulDueMs(ct.OriginSystemID, ct.TargetSystemID)
	w.showRecordLocked(ps)
	w.saveContractLocked(ctx, ct)
	if issuer := w.players[ct.IssuerID]; issuer != nil {
		r := ps.Haul.Record
		w.pushEvent(issuer, "info", fmt.Sprintf("%s took your job: %s. They delivered %d of %d so far.", ps.Callsign, ct.Title, r.Done, r.Done+r.Missed))
		issuer.Dirty = true
	}
	return nil
}

// dropMoveLocked lets a hauler give up. If they have nothing of the issuer's and delivered nothing, the
// job is open to others again.
func (w *World) dropMoveLocked(ctx context.Context, ps *PlayerSession, ct *catalog.ContractItem) *CmdError {
	if ct.Loaded > 0 {
		w.finishMoveLocked(ctx, ct, ps, false)
		return nil
	}
	ct.Status, ct.AssigneeID, ct.AssigneeCallsign, ct.AssigneeRecord, ct.DueAtMs = "open", nil, nil, nil, 0
	w.saveContractLocked(ctx, ct)
	if issuer := w.players[ct.IssuerID]; issuer != nil {
		w.pushEvent(issuer, "info", fmt.Sprintf("%s gave up your job: %s. It is open again.", ps.Callsign, ct.Title))
		issuer.Dirty = true
	}
	return nil
}

func (w *World) cancelMoveLocked(ctx context.Context, ps *PlayerSession, ct *catalog.ContractItem) *CmdError {
	if ct.AssigneeID != nil && *ct.AssigneeID == ps.ID {
		w.putBackLocked(ctx, ps, contractHaul(ct))
		return w.dropMoveLocked(ctx, ps, ct)
	}
	if ct.IssuerID != ps.ID {
		return &CmdError{Code: "FORBIDDEN", Message: "You cannot cancel this contract."}
	}
	if ct.Loaded > 0 {
		return &CmdError{Code: "FORBIDDEN", Message: "Some of it is on its way already. The job ends when it is delivered or its time is up."}
	}
	w.withdrawMoveLocked(ctx, ct)
	return nil
}

// withdrawMoveLocked ends a job of which nothing was loaded, at no cost to anyone.
func (w *World) withdrawMoveLocked(ctx context.Context, ct *catalog.ContractItem) {
	if ct.AssigneeID != nil {
		if hauler := w.players[*ct.AssigneeID]; hauler != nil {
			w.pushEvent(hauler, "warn", fmt.Sprintf("%s withdrew the job: %s.", ct.IssuerCallsign, ct.Title))
			hauler.Dirty = true
		}
	}
	w.finishMoveLocked(ctx, ct, nil, false)
}

// finishMoveLocked ends a job and takes it off the board.
func (w *World) finishMoveLocked(ctx context.Context, ct *catalog.ContractItem, hauler *PlayerSession, late bool) {
	w.settleMoveLocked(ctx, ct, hauler, late)
	w.dropFinishedContractsLocked()
}

// settleMoveLocked ends a job, and leaves it to the caller to take it off the board. The hauler is paid for the
// share they delivered, and the issuer gets the rest of the reward and what was never loaded. Goods that were
// loaded and not delivered are gone.
func (w *World) settleMoveLocked(ctx context.Context, ct *catalog.ContractItem, hauler *PlayerSession, late bool) {
	issuer := w.players[ct.IssuerID]
	name := catalog.Resources[ct.ResourceID].Name
	paid := int64(0)
	if hauler != nil {
		paid = int64(math.Floor(float64(ct.RewardCredits) * float64(ct.Delivered) / float64(ct.Quantity)))
		if ct.Delivered == ct.Quantity {
			paid = ct.RewardCredits
		}
		hauler.Player.Credits += paid
		w.recordLedger(ctx, "contract_payout", moveEntries(contractEscrow, "player:"+hauler.ID, "credits", paid))
	}
	back, missing := ct.Quantity-ct.Loaded, ct.Loaded-ct.Delivered
	ct.Status = "cancelled"
	switch {
	case ct.Delivered == ct.Quantity:
		ct.Status = "completed"
		w.countHaulLocked(hauler, true)
		w.pushEvent(hauler, "success", fmt.Sprintf("Job done: %s (+%d cr).", ct.Title, paid))
	case hauler == nil:
	case late || missing > 0:
		w.countHaulLocked(hauler, false)
		w.pushEvent(hauler, "warn", fmt.Sprintf("You did not finish the job: %s. It is on your record. You were paid %d cr.", ct.Title, paid))
	default:
		w.pushEvent(hauler, "info", fmt.Sprintf("You gave up the job: %s. You were paid %d cr.", ct.Title, paid))
	}
	if issuer != nil {
		issuer.Player.Credits += ct.RewardCredits - paid
		issuer.addToWarehouse(ct.OriginSystemID, ct.ResourceID, back)
		w.recordLedger(ctx, "contract_refund", append(moveEntries(contractEscrow, "player:"+issuer.ID, "credits", ct.RewardCredits-paid),
			moveEntries(contractEscrow, "player:"+issuer.ID, string(ct.ResourceID), int64(back))...))
		if ct.Delivered == ct.Quantity {
			w.tellAwayLocked(issuer, "Your delivery has arrived", "Another pilot has finished your haul job.")
			w.pushEvent(issuer, "success", fmt.Sprintf("%s finished your job: %s.", hauler.Callsign, ct.Title))
		} else {
			w.tellAwayLocked(issuer, "Your haul job has ended", "Not everything was delivered.")
			msg := fmt.Sprintf("Your job ended: %s. %d delivered, %d back in your warehouse in %s.", ct.Title, ct.Delivered, back, w.stars[ct.OriginSystemID].Name)
			if missing > 0 {
				msg += fmt.Sprintf(" %d %s never arrived, and it is on the hauler's record.", missing, name)
			}
			w.pushEvent(issuer, "warn", msg)
		}
		w.savePlayerLocked(ctx, issuer)
	}
	if hauler != nil {
		w.savePlayerLocked(ctx, hauler)
	}
	w.saveContractLocked(ctx, ct)
}

// leaveMoveLocked settles a job when a player who posted or took it deletes their account. A hauler
// who has begun gets the whole reward, as there is nobody left to deliver to.
func (w *World) leaveMoveLocked(ctx context.Context, playerID, contractID string) {
	i := slices.IndexFunc(w.contracts, func(ct catalog.ContractItem) bool { return ct.ID == contractID })
	if i < 0 {
		return
	}
	ct := &w.contracts[i]
	var hauler *PlayerSession
	if ct.AssigneeID != nil {
		hauler = w.players[*ct.AssigneeID]
	}
	switch {
	case ct.IssuerID == playerID && (ct.Loaded == 0 || hauler == nil):
		w.withdrawMoveLocked(ctx, ct)
	case ct.IssuerID == playerID:
		hauler.Player.Credits += ct.RewardCredits
		goods := int64(ct.Quantity - ct.Loaded)
		w.recordLedger(ctx, "contract_payout", append(moveEntries(contractEscrow, "player:"+hauler.ID, "credits", ct.RewardCredits),
			moveEntries(contractEscrow, "npc:deleted", string(ct.ResourceID), goods)...))
		w.pushEvent(hauler, "success", fmt.Sprintf("Whoever posted this job has left the game: %s. You are paid in full (+%d cr) and keep what is in your hold.", ct.Title, ct.RewardCredits))
		ct.Status = "completed"
		w.savePlayerLocked(ctx, hauler)
		w.saveContractLocked(ctx, ct)
		w.dropFinishedContractsLocked()
	case hauler != nil && hauler.ID == playerID:
		w.putBackLocked(ctx, hauler, contractHaul(ct))
		_ = w.dropMoveLocked(ctx, hauler, ct)
	}
}

// expireHaulsLocked ends jobs whose time is up.
func (w *World) expireHaulsLocked(ctx context.Context) {
	now := w.now().UnixMilli()
	ended := false
	for i := range w.contracts {
		ct := &w.contracts[i]
		switch {
		case ct.Kind != "move":
		case ct.Status == "open" && now-ct.CreatedAtMs >= catalog.Rules.Haul.OpenDays*dayMs:
			w.settleMoveLocked(ctx, ct, nil, false)
			ended = true
		case ct.Status == "accepted" && now >= ct.DueAtMs:
			w.settleMoveLocked(ctx, ct, w.players[*ct.AssigneeID], true)
			ended = true
		}
	}
	if ended {
		w.dropFinishedContractsLocked()
	}
	for _, ps := range w.players {
		for _, j := range slices.Clone(ps.Haul.Taken) {
			if now >= j.DueAtMs {
				w.finishJobLocked(ps, &j, true)
				w.savePlayerLocked(ctx, ps)
			}
		}
	}
}

// ageHaulsLocked is for test tools: it makes it later for a pilot's jobs, and brings new ones.
func (w *World) ageHaulsLocked(ps *PlayerSession, days int64) {
	h := &ps.Haul
	h.SkippedDays += days
	h.BarredUntilMs -= days * dayMs
	for i := range h.Taken {
		h.Taken[i].DueAtMs -= days * dayMs
		h.Taken[i].TakenDay -= days
	}
	ps.NPCTrade = npcTrade{}
	w.expireHaulsLocked(context.Background())
}
