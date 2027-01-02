package sim

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

type planetData struct {
	star    catalog.StarSystemDef
	body    catalog.PlanetBody
	profile *planet.Profile
	// The ground takes far more memory than the rest, so it is made when someone looks at it, and
	// dropped once nobody has for a while. The seed always gives the same again.
	surface *planet.Surface
	sites   map[int]map[int]string // by epoch
	usedAt  time.Time
	hubs    []int   // of the colonies that taken was worked out for
	taken   float64 // share of its land that colonies keep others from
}

// groundKept is how long the ground of a planet stays in memory after its last use.
const groundKept = 10 * time.Minute

func (w *World) surfaceLocked(d *planetData) *planet.Surface {
	if d.usedAt = w.now(); d.surface == nil {
		d.surface = planet.NewSurface(d.profile, d.body, d.star.Security)
	}
	return d.surface
}

// sitesLocked remembers the places on a planet, which every command about it needs.
func (w *World) sitesLocked(d *planetData, epoch int) map[int]string {
	s := w.surfaceLocked(d)
	if _, ok := d.sites[epoch]; !ok {
		if len(d.sites) > 2 { // a rover can still be out in an old one
			clear(d.sites)
		}
		if d.sites == nil {
			d.sites = map[int]map[int]string{}
		}
		d.sites[epoch] = planet.Sites(d.profile, s, epoch)
	}
	return d.sites[epoch]
}

func (w *World) dropGroundLocked() {
	for _, d := range w.planets {
		if d.surface != nil && w.now().Sub(d.usedAt) > groundKept {
			d.surface, d.sites = nil, nil
		}
	}
}

// SetSurfaceSecret decides what lies on every planet. Players know the world seed, so without
// a secret they could work out hidden ground for themselves. Changing it redraws every planet.
func (w *World) SetSurfaceSecret(secret string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.surfaceSecret = secret
	w.planets = make(map[string]*planetData)
	w.deep = nil
}

// surfaceSeed falls back to solo's seed when there is no secret.
func (w *World) surfaceSeed(plain uint32, what string) uint32 {
	if w.surfaceSecret == "" {
		return plain
	}
	mac := hmac.New(sha256.New, []byte(w.surfaceSecret))
	mac.Write([]byte("planet-surface:" + what))
	return binary.LittleEndian.Uint32(mac.Sum(nil))
}

func (w *World) planetLocked(planetID string) *planetData {
	if d, ok := w.planets[planetID]; ok {
		return d
	}
	cut := strings.LastIndex(planetID, "-p")
	if cut < 0 {
		return nil
	}
	star, ok := w.stars[planetID[:cut]]
	if !ok {
		return nil
	}
	for _, pl := range universe.HydrateStarSystem(star, nil).Planets {
		if pl.ID != planetID {
			continue
		}
		w.keepOldOresLocked(&pl)
		p := planet.NewProfile(w.surfaceSeed(planet.Seed(star.Seed, planetID), planetID), pl, star.Security)
		d := &planetData{star: star, body: pl, profile: p}
		w.planets[planetID] = d
		return d
	}
	return nil
}

// keepOldOresLocked leaves a planet with an outpost on it as it was before ore was spread out, so
// that nobody's mines stop.
func (w *World) keepOldOresLocked(pl *catalog.PlanetBody) {
	w.holdingsOnLocked(pl.ID, func(_ *PlayerSession, op *catalog.OutpostState) {
		if op.PrimaryResource != "" && op.SecondaryResource != "" {
			pl.PrimaryResource, pl.SecondaryResource = op.PrimaryResource, op.SecondaryResource
		}
	})
}

func (w *World) siteEpoch() int {
	return int(w.now().UnixMilli() / (int64(catalog.Planets.Rules.SiteDays) * 86_400_000))
}

// groundLocked is a planet with what the player knows of it, or nil if they have never been
// there and create is not set.
func (w *World) groundLocked(ps *PlayerSession, planetID string, create bool) *planet.Ground {
	d := w.planetLocked(planetID)
	if d == nil {
		return nil
	}
	rec := ps.PlanetRecords[planetID]
	if rec == nil {
		if !create {
			return nil
		}
		rec = planet.NewRecord(d.profile, w.siteEpoch())
		ps.PlanetRecords[planetID] = rec
	}
	// Nothing moves while a rover is down there.
	if ps.Expedition == nil || ps.Expedition.PlanetID != planetID {
		planet.Refresh(rec, w.siteEpoch())
	}
	ps.touchedGround[planetID] = true
	seed := d.profile.Seed
	return &planet.Ground{
		Planet: d.body, Profile: d.profile, Surface: w.surfaceLocked(d), Record: rec, Sites: w.sitesLocked(d, rec.Epoch),
		Luck: func(what string) uint32 {
			return w.surfaceSeed(planet.HashLuck(seed, what), ps.ID+":"+planetID+":"+what)
		},
	}
}

// hallKey is where openedVaults keeps whether a planet's Precursor hall is empty.
func hallKey(planetID string) string { return planetID + ":hall" }

func (w *World) settlementsLocked(planetID string) []catalog.SurfaceSettlement {
	out := make([]catalog.SurfaceSettlement, 0)
	w.holdingsOnLocked(planetID, func(owner *PlayerSession, op *catalog.OutpostState) {
		if op.Hex != nil {
			s := catalog.SurfaceSettlement{Hex: *op.Hex, Owner: owner.Callsign, Stage: op.Stage, Buildings: op.Buildings, Roads: op.Roads, Project: op.Project.View(), Monument: op.Monument, Port: op.Port.View()}
			if isNPC(owner.ID) {
				s.Name = w.npcColonyNameLocked(op)
			}
			s.Look = w.lookLocked(owner, op)
			out = append(out, s)
		}
	})
	slices.SortFunc(out, func(a, b catalog.SurfaceSettlement) int { return a.Hex - b.Hex })
	return out
}

// planetView is a planet that a player has open on one of their devices or tabs.
type planetView struct {
	conn     int64
	planetID string
	sent     *catalog.SurfaceView // as last sent. nil if all of it is still to be sent
}

// viewPlanetLocked opens a planet on one connection, in place of what it had open. None with an empty ID.
func (w *World) viewPlanetLocked(ps *PlayerSession, conn int64, planetID string) {
	ps.views = slices.DeleteFunc(ps.views, func(v *planetView) bool { return v.conn == conn })
	if planetID != "" {
		v := &planetView{conn: conn, planetID: planetID}
		ps.views = append(ps.views, v)
		w.sendSurfaceLocked(ps, v)
	}
}

// CloseView forgets the planet that a connection had open, once no more commands come over it.
func (w *World) CloseView(playerID string, conn int64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if ps := w.players[playerID]; ps != nil {
		w.viewPlanetLocked(ps, conn, "")
	}
}

// sendSurfaceLocked sends a planet that a player has open: all of it after VIEW_PLANET, and then only
// what changed. It is too big to go in every snapshot.
func (w *World) sendSurfaceLocked(ps *PlayerSession, v *planetView) {
	if w.broadcastFn == nil {
		return
	}
	g := w.groundLocked(ps, v.planetID, true)
	settled := w.settlementsLocked(v.planetID)
	for i := range settled {
		settled[i].Mine = settled[i].Owner == ps.Callsign
	}
	view, old := planet.View(g, w.openedVaults[v.planetID], w.openedVaults[hallKey(v.planetID)], settled), v.sent
	if len(view.Regions) > 0 { // after the first scan, like everything else that others left
		view.Ruins = w.ruinsOnLocked(ps, v.planetID)
	}
	v.sent = view
	ev := BroadcastEvent{Type: "surface", Recipients: map[string]bool{ps.ID: true}, Conn: v.conn, Payload: view, Missed: func() { v.sent = nil }}
	if old != nil && old.PlanetID == view.PlanetID {
		view.Rev = old.Rev + 1
		ev.Type, ev.Payload = "surface_change", planet.Changes(old, view)
	}
	w.broadcastFn(ev)
}

// lookLocked is what anyone sees of how a colony is doing. One that no player owns is only ever strained,
// while it loses people for want of supplies.
func (w *World) lookLocked(owner *PlayerSession, op *catalog.OutpostState) int {
	if !isNPC(owner.ID) {
		return planet.Look(op)
	}
	if t := w.towns[op.ID]; t != nil && t.shrinks() {
		return 1
	}
	return 0
}

// showLooksLocked sends the planets a player has open again once a colony there is doing better or worse,
// which no command tells them about, and those that did not get through.
func (w *World) showLooksLocked(ps *PlayerSession) {
	if !ps.Online {
		return
	}
	for _, v := range ps.views {
		if v.sent == nil || w.looksChangedLocked(v) {
			w.sendSurfaceLocked(ps, v)
		}
	}
}

func (w *World) looksChangedLocked(v *planetView) bool {
	sent := make(map[int]int, len(v.sent.Settlements))
	for _, s := range v.sent.Settlements {
		sent[s.Hex] = s.Look
	}
	return slices.ContainsFunc(w.settlementsLocked(v.planetID), func(s catalog.SurfaceSettlement) bool {
		look, known := sent[s.Hex]
		return known && look != s.Look
	})
}

func (w *World) planetInfoLocked(ps *PlayerSession, inst *SystemInstance) map[string]catalog.PlanetInfo {
	out := make(map[string]catalog.PlanetInfo, len(inst.State.Planets))
	for _, pl := range inst.State.Planets {
		info := planet.Info(w.planetLocked(pl.ID).profile, ps.PlanetRecords[pl.ID])
		w.holdingsOnLocked(pl.ID, func(owner *PlayerSession, op *catalog.OutpostState) {
			if op.Hex != nil {
				town := catalog.TownLights{Hex: *op.Hex, Stage: op.Stage, Look: w.lookLocked(owner, op), Project: op.Project.Works().ID}
				if op.Monument != nil {
					town.Monument = op.Monument.Kind
				}
				if isNPC(owner.ID) {
					town.Name, town.Owner, town.People = w.npcColonyNameLocked(op), owner.Callsign, int(op.Population)
					town.Sells = w.sellsSupplies(op.SystemID)
					w.showTownLocked(op.ID, &town)
					town.Works = w.showWorksLocked(op)
				}
				info.Towns = append(info.Towns, town)
			}
		})
		info.Kept = len(info.Towns) > 0 && w.keptForNewLocked(ps, pl.ID)
		out[pl.ID] = info
	}
	return out
}

// dispatchPlanetLocked handles commands about planets, and reports whether head was one.
func (w *World) dispatchPlanetLocked(ps *PlayerSession, inst *SystemInstance, conn int64, head string, raw json.RawMessage) (bool, *CmdError) {
	var c struct {
		PlanetID  string `json:"planetId"`
		OutpostID string `json:"outpostId"`
		Focus     string `json:"focus"`
		Sector    int    `json:"sector"`
		Hex       *int   `json:"hex"`
		Choice    *int   `json:"choice"`
		Action    string `json:"action"`
		CrewID    int    `json:"crewId"`
		Item      string `json:"item"`
		On        bool   `json:"on"`
		catalog.CrewPack
	}
	switch head {
	case "VIEW_PLANET", "SURVEY_PLANET", "START_EXPEDITION", "MOVE_ROVER", "RESOLVE_SITE", "VAULT_ACTION",
		"END_EXPEDITION", "FOUND_SETTLEMENT", "RESOLVE_COLONY_EVENT",
		"HIRE_CREW", "DISMISS_CREW", "USE_ITEM", "MOVE_LANDER", "MOVE_CREW", "CREW_ALONE":
	default:
		return false, nil
	}
	bad := &CmdError{Code: "INVALID_INPUT", Message: "Invalid planet command."}
	if json.Unmarshal(raw, &c) != nil {
		return true, bad
	}
	hex, choice := -1, -2
	if c.Hex != nil {
		hex = *c.Hex
	}
	if c.Choice != nil {
		choice = *c.Choice
	}
	here := slices.IndexFunc(inst.State.Planets, func(p catalog.PlanetBody) bool { return p.ID == c.PlanetID })

	switch head {
	case "HIRE_CREW":
		return true, w.hireCrewLocked(ps, c.CrewID)
	case "DISMISS_CREW":
		return true, w.dismissCrewLocked(ps, c.CrewID)
	case "RESOLVE_COLONY_EVENT":
		return true, w.resolveColonyEventLocked(ps, c.OutpostID, choice)
	case "FOUND_SETTLEMENT":
		return true, w.foundSettlementLocked(ps, c.OutpostID, hex)
	case "VIEW_PLANET":
		if here < 0 {
			c.PlanetID = ""
		} else {
			w.showProjectGroundLocked(ps, c.PlanetID)
		}
		w.viewPlanetLocked(ps, conn, c.PlanetID)
		return true, nil
	case "SURVEY_PLANET":
		if here < 0 {
			return true, bad
		}
		pl := inst.State.Planets[here]
		if !hasResearch(ps, catalog.ResearchSurveyProbes) && math.Hypot(math.Cos(pl.OrbitAngle)*pl.OrbitRadius-ps.Player.X, math.Sin(pl.OrbitAngle)*pl.OrbitRadius-ps.Player.Y) > catalog.Planets.Rules.SurveyRange {
			return true, &CmdError{Code: "OUT_OF_RANGE", Message: "Fly closer to " + pl.Name + " to scan it."}
		}
		r := planet.Survey(w.groundLocked(ps, pl.ID, true), c.Focus, c.Sector, ps.bonus("scanPasses"))
		if r.Err == "" && c.Focus != "" {
			w.transferLootLocked(ps, w.computeStats(ps), map[catalog.ResourceID]int{catalog.ResourceData: catalog.Planets.Rules.SurveyData})
		}
		return true, w.finishGroundLocked(ps, r)
	case "START_EXPEDITION":
		if here < 0 {
			return true, bad
		}
		if ps.Expedition != nil {
			return true, &CmdError{Code: "CONFLICT", Message: "You already have an expedition on the ground."}
		}
		if c.Boat != 0 {
			return true, w.sendBoatLocked(ps, c.PlanetID, hex, c.CrewPack)
		}
		g := w.groundLocked(ps, c.PlanetID, false)
		if g == nil {
			return true, &CmdError{Code: "FORBIDDEN", Message: "Scan the planet before landing."}
		}
		if len(c.Crew) > 0 {
			return true, w.startCrewLocked(ps, g, hex, c.CrewPack)
		}
		e, r := planet.Start(g, hex, ps.effect("roverStrain"))
		if e != nil {
			ps.Expedition = e
			ps.Player.JumpSpool = nil
		}
		return true, w.finishGroundLocked(ps, r)
	}

	e := ps.Expedition
	if e == nil {
		return true, &CmdError{Code: "INVALID_INPUT", Message: "You have no expedition on the ground."}
	}
	if e.Ship != 0 {
		if done, err := w.dispatchBoatLocked(ps, head, c.On); done {
			return true, err
		}
	}
	if e.UntilMs > 0 {
		if head != "END_EXPEDITION" {
			return true, &CmdError{Code: "FORBIDDEN", Message: "Fly back to " + w.planetLocked(e.PlanetID).body.Name + " to go on."}
		}
		w.pushEvent(ps, "info", "A rescue ship brought your crew home from "+w.planetLocked(e.PlanetID).body.Name+".")
		w.bringCrewHomeLocked(ps, catalog.Expeditions.Rules.RescueCredits)
		return true, nil
	}
	g, open := w.groundLocked(ps, e.PlanetID, true), w.openedVaults[e.PlanetID]
	hallEmpty := w.openedVaults[hallKey(e.PlanetID)]
	var r planet.Result
	switch head {
	case "MOVE_ROVER":
		r = planet.Move(g, e, hex)
	case "RESOLVE_SITE":
		r = planet.ResolveSite(g, e, choice, open, hallEmpty)
	case "VAULT_ACTION":
		r = planet.PlayVault(g, e, c.Action, hex, open, inst.State.Star.Security == catalog.SecurityCore)
	case "USE_ITEM":
		r = planet.UseItem(g, e, c.Item)
	case "MOVE_LANDER":
		r = planet.MoveLander(g, e)
	case "MOVE_CREW":
		r = planet.MoveCrew(g, e, hex, hallEmpty)
	case "END_EXPEDITION":
		r = planet.Result{Ended: "lost", Severity: "warn", Message: "The rover is lifted out in a hurry. Its haul stays behind."}
		if len(e.Crew) > 0 {
			r.Message = "Your crew is lifted out in a hurry. What they had not stored stays behind."
		}
		if e.Hex == e.Landing && e.Vault == nil && e.Under == nil {
			r = planet.Result{Ended: "home"}
		}
	}
	return true, w.finishGroundLocked(ps, r)
}

func (w *World) finishGroundLocked(ps *PlayerSession, r planet.Result) *CmdError {
	if r.Err != "" {
		return &CmdError{Code: "FORBIDDEN", Message: r.Err}
	}
	defer func() {
		for _, v := range ps.views {
			w.sendSurfaceLocked(ps, v)
		}
	}()
	e := ps.Expedition
	if r.VaultOpened {
		w.openedVaults[e.PlanetID] = true
		w.saveSystemDeltaLocked(context.Background(), ps.CurrentSystemID)
	}
	if r.HallOpened {
		w.openedVaults[hallKey(e.PlanetID)] = true
		w.saveSystemDeltaLocked(context.Background(), ps.CurrentSystemID)
	}
	if len(r.Dead) > 0 {
		w.buryCrewLocked(ps, r.Dead, w.planetLocked(e.PlanetID).body.Name)
	}
	if r.Message != "" {
		w.pushEvent(ps, r.Severity, r.Message)
	}
	if e != nil && e.Ship != 0 {
		if r.Ended != "" { // their own ship comes for them
			clear(e.Haul)
			w.liftOffLocked(ps)
		}
		return nil
	}
	if e != nil && e.MaxHull > 0 { // a crew's
		switch r.Ended {
		case "lost":
			w.bringCrewHomeLocked(ps, catalog.Planets.Rover.RepairFee)
		case "home":
			w.pushEvent(ps, "success", "Your crew is back aboard.")
			w.bringCrewHomeLocked(ps, 0)
		}
		return nil
	}
	switch r.Ended {
	case "lost":
		ps.Expedition = nil
		if fee := min(ps.Player.Credits, catalog.Planets.Rover.RepairFee); fee > 0 {
			ps.Player.Credits -= fee
			w.recordLedger(context.Background(), "rover_repair", moveEntries("player:"+ps.ID, "npc:treasury", "credits", fee))
			w.pushEvent(ps, "warn", fmt.Sprintf("Rover recovery and repairs: -%d cr.", fee))
		}
	case "home":
		ps.Expedition = nil
		w.transferLootLocked(ps, w.computeStats(ps), e.Haul)
		w.pushEvent(ps, "success", "Rover back aboard.")
		if len(e.Haul) > 0 {
			w.pushEvent(ps, "warn", "Your hold is full. What did not fit was left on the ground.")
		}
	}
	return nil
}

func (ps *PlayerSession) outpost(id string) *catalog.OutpostState {
	for i := range ps.Outposts {
		if ps.Outposts[i].ID == id {
			return &ps.Outposts[i]
		}
	}
	return nil
}

// foundSettlementLocked settles an outpost's people on a hex the player has explored. The outpost's
// rigs are taken down, and half of what its upgrades cost comes back.
// upgradesBack is what a pilot gets for the upgrades of an outpost that becomes a colony.
func upgradesBack(ps *PlayerSession, op *catalog.OutpostState) (back int64) {
	for track, level := range map[catalog.OutpostUpgradeTrack]int{
		catalog.UpgradeExtractor: op.ExtractorLevel, catalog.UpgradeRefinery: op.RefineryLevel, catalog.UpgradeDefense: op.DefenseLevel} {
		for l := catalog.Rules.Outpost.Upgrades[track].StartLevel; l < level; l++ {
			back += catalog.OutpostUpgradeCost(track, l, op.BuildPercent, ps.effect("buildCost")) / 2
		}
	}
	return back
}

func (w *World) foundSettlementLocked(ps *PlayerSession, outpostID string, hex int) *CmdError {
	op := ps.outpost(outpostID)
	if op == nil || op.Tier == catalog.OutpostTierColony {
		return &CmdError{Code: "INVALID_INPUT", Message: "There is no outpost here to settle."}
	}
	if op.SystemID != ps.CurrentSystemID {
		return &CmdError{Code: "FORBIDDEN", Message: "Fly to " + op.SystemName + " to found a colony there."}
	}
	if !hasResearch(ps, catalog.ResearchColonyHabitats) {
		return &CmdError{Code: "FORBIDDEN", Message: "Research Closed-Loop Colony Domes first."}
	}
	if w.stars[op.SystemID].Security != catalog.SecurityCore && !w.relayNetworkLocked(ps.ID)[op.SystemID] {
		return &CmdError{Code: "FORBIDDEN", Message: "Link this system to your Jump Relay Network before founding a colony here."}
	}
	if why := w.roomForColonyLocked(ps, op.SystemID); why != "" {
		return &CmdError{Code: "LIMIT", Message: why}
	}
	if w.keptForNewLocked(ps, op.PlanetID) {
		return &CmdError{Code: "LIMIT", Message: "The rest of this planet is kept for pilots without a colony. Go further out for your next."}
	}
	g := w.groundLocked(ps, op.PlanetID, false)
	if g == nil {
		return &CmdError{Code: "FORBIDDEN", Message: "Explore the ground with a rover before settling on it."}
	}
	var taken []int
	inTown := false
	w.holdingsOnLocked(op.PlanetID, func(_ *PlayerSession, o *catalog.OutpostState) {
		if o.Hex != nil {
			taken = append(taken, *o.Hex)
			inTown = inTown || planet.Occupied(o, hex, g.Surface.Width)
		}
	})
	if why := planet.CheckSettlement(g, hex, taken); why != "" {
		return &CmdError{Code: "FORBIDDEN", Message: why}
	}
	if inTown {
		return &CmdError{Code: "FORBIDDEN", Message: "Something stands there already."}
	}
	cost, back := w.foundingCostLocked(ps, op), upgradesBack(ps, op)
	ruins := w.ruinsNearLocked(op.PlanetID, hex, g.Surface.Width)
	for _, r := range ruins {
		if r.Former == "" || r.daysAgo(w.now()) >= catalog.Town.Care.ClaimDays {
			continue
		}
		if r.Former != ps.ID {
			return &CmdError{Code: "FORBIDDEN", Message: "The ruins here are kept for whoever lived in them, who may come back."}
		}
		if *r.Colony.Hex == hex {
			cost = int64(math.Round(float64(cost) * catalog.Town.Care.ClaimShare))
		}
	}
	if ps.Player.Credits < cost {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("Need %d cr to found a colony.", cost)}
	}

	ps.Player.Credits += back - cost
	w.recordLedger(context.Background(), "evolve_colony", moveEntries("player:"+ps.ID, "npc:treasury", "credits", cost))
	if back > 0 {
		w.recordLedger(context.Background(), "colony_removal", moveEntries("npc:treasury", "player:"+ps.ID, "credits", back))
	}
	w.settleOnLocked(ps, op, g, hex)
	if len(ruins) > 0 {
		w.forgetLostLocked(ruins)
		w.sendGroundLocked(op.PlanetID)
	}
	return nil
}

// settleOnLocked turns an outpost into a colony on a hex.
func (w *World) settleOnLocked(ps *PlayerSession, op *catalog.OutpostState, g *planet.Ground, hex int) {
	op.ExtractorLevel, op.RefineryLevel, op.FuelStock, op.FuelCapacity = 0, 0, 0, 0
	op.Founded = nextFounding(ps)
	op.Tier, op.Hex = catalog.OutpostTierColony, &hex
	op.SiteGrowth = planet.GroundGrowth(g.Surface, hex)
	op.Population = catalog.Rules.Colony.StartPopulation
	op.Supplied = map[catalog.ResourceID]float64{catalog.Town.Needs[0].ID: 1} // the founders bring some
	planet.Rebuild(op, g.Surface)
	planet.Settle(g, hex)
	planet.ScheduleEvent(op, g.Profile)
	w.nudgeMarketTowardDemandLocked(op.SystemID)
	ps.MilestonesFlags["m11"] = true
	w.pushEvent(ps, "success", "Colony founded on "+op.PlanetName+"!")
	w.sendGroundLocked(op.PlanetID)
}

func (w *World) resolveColonyEventLocked(ps *PlayerSession, outpostID string, choice int) *CmdError {
	op := ps.outpost(outpostID)
	if op == nil {
		return &CmdError{Code: "INVALID_INPUT", Message: "Outpost not found."}
	}
	option := planet.EventChoice(op, choice)
	if option == nil {
		return &CmdError{Code: "INVALID_INPUT", Message: "There is nothing to decide."}
	}
	if ps.Player.Credits < option.Credits {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("That costs %d cr.", option.Credits)}
	}
	d := w.planetLocked(op.PlanetID)
	r := planet.AnswerEvent(op, d.profile, d.body, choice)
	if r.Err != "" {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: r.Err}
	}
	op.OwnHand = true
	if option.Credits > 0 {
		ps.Player.Credits -= option.Credits
		w.recordLedger(context.Background(), "colony_event", moveEntries("player:"+ps.ID, "npc:treasury", "credits", option.Credits))
	}
	w.pushEvent(ps, r.Severity, op.PlanetName+": "+r.Message)
	return nil
}
