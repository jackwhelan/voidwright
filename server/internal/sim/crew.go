package sim

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

// A pilot's crew: hiring, packing, rest, and waiting on a planet while their ship is away. What
// happens on the ground is in internal/planet.

var crewSupplies = []catalog.ResourceID{"life_support", "food"}

func (ps *PlayerSession) crewRoster() int {
	return catalog.Expeditions.Rules.Roster + ps.bonus("crewRoster")
}
func (ps *PlayerSession) crewSlots() int {
	return catalog.Expeditions.Rules.Slots + ps.bonus("landerSlots")
}
func (ps *PlayerSession) crewCamps() int {
	return catalog.Expeditions.Rules.Camps + ps.bonus("crewCamps")
}

func (ps *PlayerSession) crewMember(id int) *catalog.CrewMember {
	for i := range ps.Crew.Members {
		if ps.Crew.Members[i].ID == id {
			return &ps.Crew.Members[i]
		}
	}
	return nil
}

func (ps *PlayerSession) crewOut(id int) bool {
	return ps.Expedition != nil && slices.ContainsFunc(ps.Expedition.Crew, func(m catalog.CrewMember) bool { return m.ID == id })
}

// crewOffer is who a pilot can hire today. Somebody else each day, for each pilot.
type crewOffer struct {
	day    int64
	people []catalog.CrewMember
}

func (w *World) crewForHireLocked(ps *PlayerSession) []catalog.CrewMember {
	day := w.now().UnixMilli() / dayMs
	if ps.offer.day != day || ps.offer.people == nil {
		ps.offer = crewOffer{day: day}
		for i := range catalog.Expeditions.Rules.Candidates {
			ps.offer.people = append(ps.offer.people, newCrewMember(fmt.Sprintf("%s:crew:%d:%d", ps.ID, day, i),
				int(day)*10+i, catalog.Expeditions.Roles[(int(day)+i)%len(catalog.Expeditions.Roles)].ID))
		}
	}
	out := []catalog.CrewMember{}
	for _, m := range ps.offer.people {
		if !slices.Contains(ps.Crew.Hired, m.ID) {
			out = append(out, m)
		}
	}
	return out
}

func newCrewMember(seed string, id int, role string) catalog.CrewMember {
	d := catalog.Expeditions
	rng := prng.NewSeededRng(prng.HashString(seed))
	name := d.Names.First[rng.Int(0, len(d.Names.First)-1)] + " " + d.Names.Last[rng.Int(0, len(d.Names.Last)-1)]
	return catalog.CrewMember{ID: id, Name: name, Role: role, Habit: d.Habits[rng.Int(0, len(d.Habits)-1)].ID,
		Face: uint32(rng.Int(0, 1<<30)), Skill: 1}
}

func firstName(m catalog.CrewMember) string {
	first, _, _ := strings.Cut(m.Name, " ")
	return first
}

func (w *World) crewViewLocked(ps *PlayerSession) *catalog.CrewView {
	c := &ps.Crew
	v := &catalog.CrewView{Members: make([]catalog.CrewMemberView, 0, len(c.Members)), Candidates: w.crewForHireLocked(ps),
		Roster: ps.crewRoster(), Slots: ps.crewSlots(), Camps: ps.crewCamps(), Gear: c.Gear, Last: c.Last, Memorial: c.Memorial}
	if v.Gear == nil {
		v.Gear = map[string]int{}
	}
	v.Boats = ps.boats()
	now := w.now().UnixMilli()
	for _, m := range c.Members {
		rest := int(math.Ceil(float64(m.ReadyMs-now) / 60_000))
		if rest <= 0 {
			rest, m.Hurt = 0, false
		}
		m.ReadyMs = 0
		v.Members = append(v.Members, catalog.CrewMemberView{CrewMember: m, RestMin: rest, Out: ps.crewOut(m.ID)})
	}
	return v
}

func (w *World) expeditionViewLocked(ps *PlayerSession) *catalog.ExpeditionView {
	e := ps.Expedition
	if e == nil {
		return nil
	}
	v := &catalog.ExpeditionView{Expedition: *e, Under: planet.CaveView(e)}
	v.Expedition.Under, v.UntilMs = nil, 0
	if e.UntilMs > 0 {
		v.WaitHours = max(1, int(math.Ceil(float64(e.UntilMs-w.now().UnixMilli())/3_600_000)))
	}
	return v
}

func (w *World) hireCrewLocked(ps *PlayerSession, id int) *CmdError {
	offer := w.crewForHireLocked(ps)
	at := slices.IndexFunc(offer, func(m catalog.CrewMember) bool { return m.ID == id })
	if at < 0 {
		return &CmdError{Code: "CONFLICT", Message: "They have found other work. Look again tomorrow."}
	}
	if len(ps.Crew.Members) >= ps.crewRoster() {
		return &CmdError{Code: "LIMIT", Message: fmt.Sprintf("You have room for %d crew.", ps.crewRoster())}
	}
	cost := catalog.Expeditions.Rules.HireCredits
	if ps.Player.Credits < cost {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("Hiring costs %d cr.", cost)}
	}
	w.payForCrewLocked(ps, cost, "crew_hire")
	day := int(ps.offer.day)
	ps.Crew.Hired = append(slices.DeleteFunc(ps.Crew.Hired, func(h int) bool { return h/10 != day }), id)
	ps.Crew.Members = append(ps.Crew.Members, offer[at])
	w.pushEvent(ps, "success", offer[at].Name+" joined your crew.")
	return nil
}

func (w *World) payForCrewLocked(ps *PlayerSession, cost int64, what string) {
	if cost = min(cost, ps.Player.Credits); cost > 0 {
		ps.Player.Credits -= cost
		w.recordLedger(context.Background(), what, moveEntries("player:"+ps.ID, "npc:treasury", "credits", cost))
	}
}

func (w *World) dismissCrewLocked(ps *PlayerSession, id int) *CmdError {
	m := ps.crewMember(id)
	if m == nil {
		return &CmdError{Code: "INVALID_INPUT", Message: "Nobody like that works for you."}
	}
	if ps.crewOut(id) {
		return &CmdError{Code: "CONFLICT", Message: "They are on the ground. Bring them home first."}
	}
	w.pushEvent(ps, "info", m.Name+" left your crew.")
	ps.dropStay(id)
	ps.Crew.Members = slices.DeleteFunc(ps.Crew.Members, func(m catalog.CrewMember) bool { return m.ID == id })
	return nil
}

// startCrewLocked lands a crew. Equipment and supplies that are missing are bought on the way down.
func (w *World) startCrewLocked(ps *PlayerSession, g *planet.Ground, hex int, pack catalog.CrewPack) *CmdError {
	r := catalog.Expeditions.Rules
	if len(pack.Crew) == 0 || len(pack.Crew) > r.Size {
		return &CmdError{Code: "INVALID_INPUT", Message: fmt.Sprintf("Between 1 and %d people can go.", r.Size)}
	}
	var crew []catalog.CrewMember
	for i, id := range pack.Crew {
		m := ps.crewMember(id)
		if m == nil || slices.Contains(pack.Crew[:i], id) {
			return &CmdError{Code: "INVALID_INPUT", Message: "Nobody like that works for you."}
		}
		if m.ReadyMs > w.now().UnixMilli() {
			return &CmdError{Code: "CONFLICT", Message: m.Name + " is still resting."}
		}
		m.Hurt, m.ReadyMs = false, 0
		goes := *m
		goes.Log = nil // their story stays home
		crew = append(crew, goes)
	}
	items := map[string]int{}
	for id, n := range pack.Items {
		if n != 0 {
			items[id] = n
		}
	}
	if why := planet.CheckPack(items, ps.crewSlots()+boatSlots(ps.Player.ShipByID(pack.Boat)), ps.crewCamps()); why != "" {
		return &CmdError{Code: "FORBIDDEN", Message: why}
	}
	cost := 0.0
	for id, n := range items {
		cost += float64(max(0, n-ps.Crew.Gear[id])) * float64(catalog.CrewItems[id].Credits)
	}
	lacking, own, notTheirs := map[catalog.ResourceID]int{}, map[catalog.ResourceID]int{}, w.haulGoodsLocked(ps)
	for _, rid := range crewSupplies {
		own[rid] = max(0, ps.Player.Cargo[rid]-notTheirs[rid]) // what is aboard for haul jobs is not for eating
		lacking[rid] = max(0, len(crew)-own[rid]-ps.Warehouses[ps.CurrentSystemID][rid])
		cost += float64(lacking[rid]) * float64(catalog.Resources[rid].BasePrice) * r.SupplyPrice
	}
	price := int64(math.Ceil(cost))
	if ps.Player.Credits < price {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("The equipment and supplies you lack cost %d cr.", price)}
	}
	e, res := planet.StartCrew(g, hex, ps.effect("roverStrain"), crew, items, pack.Goal, ps.Crew.Trip+1)
	if e == nil {
		return &CmdError{Code: "FORBIDDEN", Message: res.Err}
	}
	w.payForCrewLocked(ps, price, "expedition_supplies")
	for _, rid := range crewSupplies {
		n := len(crew) - lacking[rid]
		hold := min(n, own[rid])
		takeGoods(ps.Player.Cargo, rid, hold)
		if n > hold {
			ps.takeFromWarehouse(ps.CurrentSystemID, rid, n-hold)
		}
		if n > 0 {
			w.recordLedger(context.Background(), "expedition_supplies", moveEntries("player:"+ps.ID, "world:expedition", string(rid), int64(n)))
		}
	}
	for id, n := range items {
		if own := ps.Crew.Gear[id]; own > n {
			ps.Crew.Gear[id] = own - n
		} else {
			delete(ps.Crew.Gear, id)
		}
	}
	pack.Items = items
	ps.Crew.Last, ps.Crew.Trip = &pack, ps.Crew.Trip+1
	ps.Expedition, ps.Player.JumpSpool = e, nil
	if pack.Boat != 0 {
		res = w.launchBoatLocked(ps, pack.Boat)
	}
	return w.finishGroundLocked(ps, res)
}

// buryCrew takes those who died off the roster, and keeps their names.
func (w *World) buryCrewLocked(ps *PlayerSession, dead []catalog.CrewMember, where string) {
	for _, m := range dead {
		ps.dropStay(m.ID)
		ps.Crew.Members = slices.DeleteFunc(ps.Crew.Members, func(o catalog.CrewMember) bool { return o.ID == m.ID })
		ps.Crew.Memorial = append(ps.Crew.Memorial, fmt.Sprintf("%s, %s, %s", m.Name, catalog.CrewRoles[m.Role].Name, where))
		if n := len(ps.Crew.Memorial); n > 20 {
			ps.Crew.Memorial = ps.Crew.Memorial[n-20:]
		}
		w.mournLocked(ps, m, where)
	}
}

// bringCrewHomeLocked ends a trip with a crew, however it went: people rest, equipment goes back in
// its lockers, and what they stored comes aboard. The haul has to be stored by now, or is lost.
func (w *World) bringCrewHomeLocked(ps *PlayerSession, fee int64) {
	e, r := ps.Expedition, catalog.Expeditions.Rules
	if e.Stored == nil { // nothing was, when the game was last saved
		e.Stored = map[catalog.ResourceID]int{}
	}
	ps.Expedition = nil
	ps.boatHome(e)
	clinic := slices.ContainsFunc(ps.Outposts, func(op catalog.OutpostState) bool {
		return slices.ContainsFunc(op.Buildings, func(b catalog.Building) bool { return b.Kind == "clinic" })
	})
	for _, out := range e.Crew {
		m := ps.crewMember(out.ID)
		if m == nil || e.Steps == 0 {
			continue
		}
		rest := r.RestHours + m.RestHours()
		if m.Hurt = out.Hurt; m.Hurt {
			rest = 24 * r.HurtDays
			if clinic {
				rest = 24 * r.ClinicHurtDays
			}
		}
		if m.Mourns {
			rest, m.Mourns = max(rest, catalog.Lives.MournHours), false
		}
		m.ReadyMs = w.now().Add(time.Duration(rest) * time.Hour).UnixMilli()
		m.Trips++
		for i, trips := range r.SkillTrips {
			if m.Trips >= trips && m.Skill < i+2 {
				m.Skill = i + 2
				addLine(m, catalog.Lives.Log["skill"][i], true)
				w.pushEvent(ps, "success", fmt.Sprintf("%s is now a level %d %s.", m.Name, m.Skill, catalog.CrewRoles[m.Role].Name))
			}
		}
	}
	w.tellTripLocked(ps, e, fee > 0)
	if ps.Crew.Gear == nil {
		ps.Crew.Gear = map[string]int{}
	}
	for id, n := range planet.Unused(e) {
		ps.Crew.Gear[id] += n
	}
	if fee = min(fee, ps.Player.Credits); fee > 0 {
		w.payForCrewLocked(ps, fee, "crew_rescue")
		w.pushEvent(ps, "warn", fmt.Sprintf("Rescue: -%d cr.", fee))
	}
	if len(e.Crew) > 0 && planet.GoalReached(e) {
		n := planet.GoalData(e)
		e.Stored[catalog.ResourceData] += n
		w.pushEvent(ps, "success", fmt.Sprintf("Goal reached: %s. +%d %s.", catalog.CrewGoals[e.Goal].Name, n, catalog.Resources[catalog.ResourceData].Name))
	}
	w.landFindsLocked(ps, e.Stored)
}

// landingSystem is where a pilot is, or where the jump they are in ends.
func (ps *PlayerSession) landingSystem() string {
	jt := ps.Player.JumpTransit
	if jt == nil {
		return ps.CurrentSystemID
	}
	if n := len(jt.Stops); n > 0 {
		return jt.Stops[n-1].SystemID
	}
	return jt.TargetSystemID
}

// landFindsLocked puts goods in the hold, and what does not fit in the pilot's warehouse in the system.
func (w *World) landFindsLocked(ps *PlayerSession, goods map[catalog.ResourceID]int) {
	w.transferLootLocked(ps, w.computeStats(ps), goods)
	if modular.ComputeStorageVolume(goods) == 0 {
		return
	}
	at := ps.landingSystem()
	for _, rid := range catalog.ResourceOrder {
		if n := goods[rid]; n > 0 {
			ps.addToWarehouse(at, rid, n)
			w.recordLedger(context.Background(), "salvage", moveEntries("world:salvage", "player:"+ps.ID, string(rid), int64(n)))
			if rid == catalog.ResourceRelic {
				ps.StatsTracker.RelicsRecovered += n
			}
		}
	}
	clear(goods)
	said := "Your hold is full. The rest is in your warehouse in " + w.stars[at].Name + "."
	if !w.hasSystemMarket(ps, at) {
		said = "Your hold is full. The rest is kept for you in " + w.stars[at].Name + ", and comes aboard when you next arrive there."
	}
	w.pushEvent(ps, "warn", said)
}

func (w *World) expeditionSystemLocked(e *catalog.Expedition) string {
	return w.planetLocked(e.PlanetID).star.ID
}

// groundHoldsShipLocked tells why a ship cannot leave yet: a crew can wait at a camp, a rover cannot.
func (w *World) groundHoldsShipLocked(ps *PlayerSession) *CmdError {
	e := ps.Expedition
	if e == nil || e.UntilMs > 0 || planet.AtCamp(e) {
		return nil
	}
	if e.Ship != 0 { // they can look after themselves, except down there
		return busyInside(e)
	}
	if len(e.Crew) == 0 {
		return &CmdError{Code: "CONFLICT", Message: "Bring your rover back aboard before jumping."}
	}
	return &CmdError{Code: "CONFLICT", Message: "Bring your crew back aboard before jumping, or have them wait at a camp."}
}

// leaveCrewLocked starts the wait of a crew whose ship is gone.
func (w *World) leaveCrewLocked(ps *PlayerSession) {
	if e := ps.Expedition; e != nil && e.UntilMs == 0 {
		days := catalog.Expeditions.Rules.WaitDays
		e.UntilMs = w.now().AddDate(0, 0, days).UnixMilli()
		if e.Ship != 0 {
			w.leaveBoatLocked(ps, days)
			return
		}
		w.pushEvent(ps, "info", fmt.Sprintf("Your crew waits at their camp on %s for up to %d days.", w.planetLocked(e.PlanetID).body.Name, days))
	}
}

// meetCrewLocked ends the wait when the ship is back in their system.
func (w *World) meetCrewLocked(ps *PlayerSession) {
	if e := ps.Expedition; e != nil && e.UntilMs > 0 && w.expeditionSystemLocked(e) == ps.CurrentSystemID {
		e.UntilMs = 0
		w.pushEvent(ps, "success", "Your crew on "+w.planetLocked(e.PlanetID).body.Name+" sees your ship.")
	}
}

func (w *World) stepCrewLocked(ps *PlayerSession) {
	if e := ps.Expedition; e != nil && e.UntilMs > 0 && w.now().UnixMilli() >= e.UntilMs {
		if e.Ship != 0 {
			w.boatComesAfterLocked(ps)
			return
		}
		w.pushEvent(ps, "warn", "Your crew waited long enough. A rescue ship brought them home from "+w.planetLocked(e.PlanetID).body.Name+".")
		w.bringCrewHomeLocked(ps, catalog.Expeditions.Rules.RescueCredits)
		ps.Dirty = true
	}
}

// ageCrewLocked makes it longer ago that crews began to rest or wait. Only test tools do.
func ageCrewLocked(ps *PlayerSession, sec float64) {
	ms := int64(sec * 1000)
	for i := range ps.Crew.Members {
		if m := &ps.Crew.Members[i]; m.ReadyMs > 0 {
			m.ReadyMs -= ms
		}
	}
	if ps.Expedition != nil && ps.Expedition.UntilMs > 0 {
		ps.Expedition.UntilMs = max(1, ps.Expedition.UntilMs-ms)
	}
}

// crewIDTaken tells whether somebody has an ID, also if they are a captain or have settled.
func (ps *PlayerSession) crewIDTaken(id int) bool {
	return ps.crewMember(id) != nil || slices.ContainsFunc(ps.Lives.Settled, func(s catalog.Settler) bool { return s.ID == id }) ||
		slices.ContainsFunc(ps.Lives.Captains, func(c catalog.Captain) bool { return c.Crew != nil && c.Crew.ID == id })
}

// giveCrewLocked gives a pilot a rested, skilled crew with one of each role, and equipment for a few trips.
func giveCrewLocked(ps *PlayerSession) {
	r := catalog.Expeditions.Rules
	for i, role := range catalog.Expeditions.Roles {
		if !slices.ContainsFunc(ps.Crew.Members, func(m catalog.CrewMember) bool { return m.Role == role.ID }) {
			id := i + 1
			for ps.crewIDTaken(id) {
				id += len(catalog.Expeditions.Roles)
			}
			m := newCrewMember(ps.ID+":tried:"+role.ID, id, role.ID)
			for n := 0; n < 100 && ps.knowsName(firstName(m)); n++ {
				m = newCrewMember(fmt.Sprintf("%s:tried:%s:%d", ps.ID, role.ID, n), id, role.ID)
			}
			m.Skill, m.Trips = 2, r.SkillTrips[0]
			ps.Crew.Members = append(ps.Crew.Members, m)
		}
	}
	for i := range ps.Crew.Members {
		ps.Crew.Members[i].Hurt, ps.Crew.Members[i].ReadyMs = false, 0
	}
	if ps.Crew.Gear == nil {
		ps.Crew.Gear = map[string]int{}
	}
	for _, item := range catalog.Expeditions.Items {
		ps.Crew.Gear[item.ID] = max(ps.Crew.Gear[item.ID], 6)
	}
	for _, rid := range crewSupplies {
		ps.addToWarehouse(ps.CurrentSystemID, rid, 30-ps.Warehouses[ps.CurrentSystemID][rid])
	}
}
