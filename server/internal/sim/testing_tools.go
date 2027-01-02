package sim

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
)

// Tools for trying the game without playing for hours first. Only solo offers them, in
// internal/solo: Dispatch does not know them, so no command from a client reaches them on a server.

const (
	ToolEverything = "everything" // credits, research, ships, parts, goods and the map
	ToolGoods      = "goods"      // fills the warehouse in this system
	ToolCruiser    = "cruiser"    // puts the pilot in a cruiser, wherever they are
	ToolCaravan    = "caravan"    // the same with the flying factory
	ToolMonolith   = "monolith"   // the same with the battleship
	ToolHaven      = "haven"      // the same with the carrier
	ToolLeviathan  = "leviathan"  // the same with the flagship
	ToolHunter     = "hunter"     // brings the Hive carrier that hunts capital ships
	ToolSnare      = "snare"      // brings an ambush that keeps the pilot from jumping
	ToolRepair     = "repair"     // hull, shields and fuel
	ToolWing       = "wing"       // brings two pilots who only pretend, for a wing, and then changes who leads
	ToolCrew       = "crew"       // a rested crew of every role, with equipment and supplies
	ToolJumps      = "jumps"      // turns instant jumps on or off
	ToolColony     = "colony"     // founds a colony in this system, or moves the pilot's own here up a stage
	ToolEmpire     = "empire"     // founds Towns in this system and the nearest ones
	ToolProject    = "project"    // finishes a grand project in the pilot's City here, another each time
	ToolPort       = "port"       // builds a Spaceport in the pilot's Town or City here, or raises it a level
	ToolMonument   = "monument"   // raises a monument in this system, another kind each time
	ToolVeins      = "veins"      // puts the nearest vein of each very rare ore on the pilot's map
	ToolHour       = "hour"       // plays an hour of everything that works by itself
	ToolShift      = "shift"      // the same for eight hours
	ToolDay        = "day"        // the same for a day, after which colonies that revolted have another job, and stations new haul jobs
	ToolStory      = "story"      // brings the next message from one of the people who write
	ToolWord       = "word"       // a captain asks something; with no AI ship, the pilot gets one first
	ToolOldHands   = "oldhands"   // the crew are friends with 20 trips and a wish each, and every captain is a veteran
	ToolWish       = "wish"       // the next wish of somebody in the crew comes true
	ToolAway       = "away"       // makes it as if the pilot had not played for 30 days

	ToolRaid = "raid" // sends drones to raid a holding, and brings them at once when used again

	ToolWreck    = "wreck"    // leaves the wreck of a Hive ship with a part in it beside the pilot's, a stronger one each time
	ToolLoseShip = "loseship" // destroys the pilot's ship
	ToolFortify  = "fortify"  // raises the Storm Shield of the pilot's colony here to its highest level, and gives one of each ward

	ToolComet   = "comet"   // brings a comet, in place of what goes on in the sky
	ToolNova    = "nova"    // the same with a star that is about to burst
	ToolSkySkip = "skyskip" // moves that on: the comet to its next stop, and the star to a minute before it bursts
	ToolSkyTurn = "skyturn" // nebulae and black holes from events change back, in a week and then at once
	ToolSkyPart = "skypart" // does the pilot's part of it

	ToolStronghold = "stronghold" // shows where the nearest Hive stronghold is, then the next

	ToolNamed = "named" // brings a named hunter, the same one again after it has fled
	ToolTrace = "trace" // gives the pilot the next trace of one

	toolCredits = 100_000_000
	toolGoods   = 1000 // of each kind
	toolSpares  = 8    // of each part
	toolTowns   = 4    // founded at a time
)

// UseTestTool does what one of the tools does for a pilot.
func (w *World) UseTestTool(playerID, tool string) *CmdError {
	w.mu.Lock()
	defer w.mu.Unlock()
	ps := w.players[playerID]
	if ps == nil {
		return &CmdError{Code: "FORBIDDEN", Message: "Player session not found."}
	}
	if ps.Player.JumpTransit != nil {
		return &CmdError{Code: "IN_TRANSIT", Message: "Test tools work again once you arrive."}
	}
	ps.commands++
	here, said := w.stars[ps.CurrentSystemID].Name, ""
	switch tool {
	case ToolEverything:
		w.giveEverythingLocked(ps)
		said = "You have every ship, part and research project, the whole map, and goods in your warehouse in " + here + ". Board a ship at a shipyard."
	case ToolGoods:
		fillStoreLocked(ps)
		said = fmt.Sprintf("Your warehouse in %s now has %d of everything.", here, toolGoods)
	case ToolCaravan:
		if err := w.boardCruiserLocked(ps, catalog.HullCaravan); err != nil {
			return err
		}
		said = "You fly a Caravan. Its Refinery and Assembly Plant are on the Ship tab, and work on while you fly."
	case ToolCruiser:
		if err := w.boardCruiserLocked(ps, catalog.HullRampart); err != nil {
			return err
		}
		said = "You fly a Rampart. Tap Helm to steer it and turn its guns."
	case ToolMonolith:
		if err := w.boardCruiserLocked(ps, catalog.HullMonolith); err != nil {
			return err
		}
		said = "You fly a Monolith. Tap Helm, and give it time to turn."
	case ToolHaven:
		if err := w.boardCruiserLocked(ps, catalog.HullHaven); err != nil {
			return err
		}
		said = "You fly a Haven. The small ships on its deck are on the Deck page, where you can launch them or change their parts."
	case ToolLeviathan:
		if err := w.boardCruiserLocked(ps, catalog.HullLeviathan); err != nil {
			return err
		}
		said = "You fly the Leviathan. Tap Helm, and turn early: it takes its time."
	case ToolHunter:
		if catalog.Hulls[ps.Player.HullID].Pilots < catalog.Encounters.Notice.Pilots || ps.Player.DockedStationID != nil {
			return &CmdError{Code: "FORBIDDEN", Message: "Fly a Monolith, a Haven or the Leviathan first, and undock."}
		}
		ps.Player.Notice, ps.Player.NoticeIn = 1, 10
		said = "The Hive is on its way. Its carrier arrives in 10 seconds."
	case ToolSnare:
		if ps.Player.DockedStationID != nil {
			return &CmdError{Code: "FORBIDDEN", Message: "Undock first."}
		}
		w.ambushLocked(ps, w.ensureSystem(ps.CurrentSystemID), 1)
		said = "A Snare and its friends are here. Try to jump."
	case ToolWing:
		said = w.partyForTestLocked(ps)
	case ToolCrew:
		giveCrewLocked(ps)
		said = "You have a rested crew of every role, equipment for a few trips, and supplies in your warehouse here. Open a planet and land them."
	case ToolRepair:
		w.restoreShipLocked(ps)
		said = "Ship repaired and refuelled."
	case ToolJumps:
		ps.InstantJump = !ps.InstantJump
		said = "Instant jumps are off."
		if ps.InstantJump {
			said = "Instant jumps are on. You reach any system on your map at once, without fuel."
		}
	case ToolColony:
		var err *CmdError
		if said, err = w.growColoniesLocked(ps); err != nil {
			return err
		}
	case ToolEmpire:
		var err *CmdError
		if said, err = w.empireForTestLocked(ps); err != nil {
			return err
		}
	case ToolMonument:
		said = w.monumentForTestLocked(ps)
	case ToolProject:
		var err *CmdError
		if said, err = w.projectForTestLocked(ps); err != nil {
			return err
		}
	case ToolPort:
		var err *CmdError
		if said, err = w.portForTestLocked(ps); err != nil {
			return err
		}
	case ToolVeins:
		said = w.markVeinsLocked(ps)
	case ToolHour:
		w.playOnLocked(3600)
		said = "One hour has passed."
	case ToolShift:
		w.playOnLocked(8 * 3600)
		said = "Eight hours have passed."
	case ToolDay:
		w.ageSkyLocked(dayMs)
		w.ageHuntersLocked(dayMs)
		w.ageLostLocked(1)
		w.ageHaulsLocked(ps, 1)
		ageCrewLocked(ps, 24*3600)
		w.stepSitesLocked(ps, 24*3600)
		ps.triedAwaySec = w.leaveSoloLocked(ps, ps.triedAwaySec, 24*3600)
		said = "It is as if you had been away for a day."
	case ToolAway:
		w.ageSkyLocked(30 * dayMs)
		w.ageHuntersLocked(30 * dayMs)
		w.ageLostLocked(30)
		w.ageHaulsLocked(ps, 30)
		ageCrewLocked(ps, 30*24*3600)
		// Used several times in a row, it is one absence.
		w.stepSitesLocked(ps, 30*24*3600)
		ps.triedAwaySec = w.leaveSoloLocked(ps, ps.triedAwaySec, 30*24*3600)
		said = "It is as if you had been away for 30 days. Look at your colonies in Empire."
	case ToolStory:
		var err *CmdError
		if said, err = w.storyForTestLocked(ps); err != nil {
			return err
		}
	case ToolWord, ToolOldHands, ToolWish:
		var err *CmdError
		switch tool {
		case ToolWord:
			said, err = w.wordForTestLocked(ps)
		case ToolOldHands:
			said = w.oldHandsForTestLocked(ps)
		default:
			said, err = w.wishForTestLocked(ps)
		}
		if err != nil {
			return err
		}
	case ToolWreck:
		if ps.Player.DockedStationID != nil {
			return &CmdError{Code: "FORBIDDEN", Message: "Undock first."}
		}
		said = w.wreckForTestLocked(ps)
	case ToolLoseShip:
		if ps.Player.DockedStationID != nil || w.stars[ps.CurrentSystemID].Security == catalog.SecurityCore {
			return &CmdError{Code: "FORBIDDEN", Message: "Undock outside the Core first. Inside it, no ship is ever lost."}
		}
		w.destroyPlayerShipLocked(ps, "a test tool")
		said = "Your ship was destroyed."
	case ToolFortify:
		var err *CmdError
		if said, err = w.fortifyForTestLocked(ps); err != nil {
			return err
		}
	case ToolComet, ToolNova, ToolSkySkip, ToolSkyPart, ToolSkyTurn:
		var err *CmdError
		switch tool {
		case ToolComet:
			said, err = w.skyForTestLocked(ps, catalog.SkyComet)
		case ToolNova:
			said, err = w.skyForTestLocked(ps, catalog.SkyNova)
		case ToolSkyTurn:
			said, err = w.turnSkyForTestLocked()
		case ToolSkySkip:
			said, err = w.skySkipForTestLocked()
		default:
			said, err = w.skyPartForTestLocked(ps)
		}
		if err != nil {
			return err
		}
	case ToolStronghold:
		said = w.strongholdForTestLocked(ps)
	case ToolNamed, ToolTrace:
		var err *CmdError
		if tool == ToolNamed {
			said, err = w.bringHunterForTestLocked(ps)
		} else {
			said, err = w.traceForTestLocked(ps)
		}
		if err != nil {
			return err
		}
	case ToolRaid:
		var err *CmdError
		if said, err = w.raidForTestLocked(ps); err != nil {
			return err
		}
	default:
		return &CmdError{Code: "INVALID_INPUT", Message: "Unknown test tool."}
	}
	w.pushEvent(ps, "success", said)
	w.savePlayerLocked(context.Background(), ps)
	return nil
}

// ageLostLocked makes it longer ago that colonies were lost, and that those run by NPCs were supplied.
func (w *World) ageLostLocked(days int64) {
	for _, l := range w.lost {
		l.AtMs -= days * dayMs
	}
	w.saveLostLocked()
	for _, t := range w.towns {
		t.AtMs -= days * dayMs
	}
	w.stepTownsLocked(math.MaxInt)
}

func (w *World) giveEverythingLocked(ps *PlayerSession) {
	p := &ps.Player
	p.Credits = max(p.Credits, toolCredits)
	for _, id := range slices.Sorted(maps.Keys(catalog.ResearchTree)) {
		if !hasResearch(ps, id) {
			ps.UnlockedResearch = append(ps.UnlockedResearch, id)
		}
	}
	ps.ResearchQueue = ps.ResearchQueue[:0]
	ps.AllCharted = true
	for id := range catalog.Modules {
		if !catalog.IsStarter(id) {
			p.Parts[id] = max(p.Parts[id], toolSpares)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(catalog.Hulls)) {
		if p.ShipOf(id) == nil && !catalog.Hulls[id].Heavy && len(p.Ships) < catalog.Rules.Fitting.MaxShips {
			addShip(p, id)
			fitForTrying(&p.Ships[len(p.Ships)-1])
		}
	}
	syncOwned(p)
	fillStoreLocked(ps)
	giveCrewLocked(ps)
	w.restoreShipLocked(ps)
}

// boardCruiserLocked puts the pilot in a cruiser or a capital ship with heavy parts. They get one if they have none.
func (w *World) boardCruiserLocked(ps *PlayerSession, chassis catalog.HullID) *CmdError {
	p := &ps.Player
	own := p.ShipOf(chassis)
	if own == nil {
		if len(p.Ships) >= catalog.Rules.Fitting.MaxShips {
			return hangarFull()
		}
		addShip(p, chassis)
		own = &p.Ships[len(p.Ships)-1]
		fitForTrying(own)
		syncOwned(p)
	}
	if at := own.Place; at != nil && w.reachLocked(ps, own) != nil { // it comes to you
		at.SystemID, at.StationID, at.X, at.Y = ps.CurrentSystemID, "", p.X, p.Y
		if p.DockedStationID != nil {
			at.StationID = *p.DockedStationID
		}
	}
	own.Crew, own.Crippled = catalog.Hulls[chassis].Crew, false
	if err := w.boardShipLocked(ps, own.ID, false); err != nil {
		return err
	}
	own = p.Flown()
	for _, s := range p.Ships {
		if len(own.Carries) < catalog.Hulls[chassis].Hangar && !catalog.Hulls[s.Chassis].Heavy && carrierOf(p, s.ID) == nil {
			enterHangar(p, own, s.ID, 0)
		}
	}
	w.restoreShipLocked(ps)
	return nil
}

// fitForTrying puts tier III parts in every place of a ship: lasers and holds on a miner, else mostly guns.
func fitForTrying(s *catalog.Ship) {
	heavy := catalog.Hulls[s.Chassis].Heavy
	var guns []string
	best := map[catalog.ModuleSlot]string{}
	for _, id := range catalog.ModuleOrder {
		if m := catalog.Modules[id]; m.Tier != 3 || heavy && !fitsHeavy(m) || m.Heavy && !heavy {
			continue
		} else if m.Slot == catalog.SlotWeapon {
			guns = append(guns, id)
		} else {
			best[m.Slot] = id
		}
	}
	for _, slot := range catalog.CoreSlots {
		s.Core[slot] = best[slot]
	}
	miner := catalog.Hulls[s.Chassis].MiningSpeedMult >= 1.5
	for i := range s.Mounts {
		s.Mounts[i] = guns[i%len(guns)]
		if miner && i > 0 {
			s.Mounts[i] = best[catalog.SlotMining]
		}
	}
	bays := []catalog.ModuleSlot{catalog.SlotWard, catalog.SlotArmour, catalog.SlotBooster, catalog.SlotThrusters, catalog.SlotTank, catalog.SlotHold}
	if miner {
		bays = []catalog.ModuleSlot{catalog.SlotWard, catalog.SlotHold, catalog.SlotTank, catalog.SlotArmour, catalog.SlotHold}
	}
	if heavy {
		bays = []catalog.ModuleSlot{catalog.SlotWard, catalog.SlotArmour, catalog.SlotBooster, catalog.SlotTank, catalog.SlotArmour, catalog.SlotBooster}
	}
	if s.Chassis == catalog.HullLeviathan {
		bays = []catalog.ModuleSlot{catalog.SlotWard, catalog.SlotArmour, catalog.SlotBooster, catalog.SlotArmour, catalog.SlotTank, catalog.SlotBooster, catalog.SlotHold}
	}
	if s.Chassis == catalog.HullCaravan || s.Chassis == catalog.HullHaven {
		bays = []catalog.ModuleSlot{catalog.SlotWard, catalog.SlotHold, catalog.SlotArmour, catalog.SlotHold, catalog.SlotBooster, catalog.SlotHold, catalog.SlotTank, catalog.SlotHold}
	}
	for i := range s.Bays {
		s.Bays[i] = best[bays[i%len(bays)]]
	}
}

// fillStoreLocked leaves out packed gear, which the ships and spare parts already cover.
func fillStoreLocked(ps *PlayerSession) {
	for _, rid := range catalog.ResourceOrder {
		if catalog.Resources[rid].Group != "gear" {
			ps.addToWarehouse(ps.CurrentSystemID, rid, toolGoods-ps.Warehouses[ps.CurrentSystemID][rid])
		}
	}
}

// markVeinsLocked tells a pilot of the nearest vein of each very rare ore, as a ping from here would.
func (w *World) markVeinsLocked(ps *PlayerSession) string {
	here := w.stars[ps.CurrentSystemID]
	nearest := map[catalog.ResourceID]*deepSite{}
	away := func(s *deepSite) float64 { return starDist(here, s.star) }
	for _, s := range w.deepLocked().list {
		best := nearest[s.vein.ResourceID]
		if s.star.ID != here.ID && w.deepUnitsLocked(s) > 0 && (best == nil || away(s) < away(best)) {
			nearest[s.vein.ResourceID] = s
		}
	}
	for _, rid := range catalog.ResourceOrder {
		if s := nearest[rid]; s != nil {
			w.noteDeepLocked(ps, here, s)
		}
	}
	return "The nearest vein of each very rare ore is on your map."
}

func (w *World) restoreShipLocked(ps *PlayerSession) {
	stats := w.computeStats(ps)
	ps.Player.Hull, ps.Player.Shield, ps.Player.Fuel = stats.MaxHull, stats.MaxShield, stats.MaxFuel
}

// playOnLocked runs outposts, colonies, AI ships, research and workshops, but not the space around the pilot.
func (w *World) playOnLocked(sec float64) {
	for _, ps := range w.players {
		ageCrewLocked(ps, sec)
	}
	for ; sec > 1e-6; sec -= soloChunkSec {
		w.stepMacroLocked(min(sec, soloChunkSec))
	}
}

func (w *World) growColoniesLocked(ps *PlayerSession) (string, *CmdError) {
	said := ""
	for i := range ps.Outposts {
		op := &ps.Outposts[i]
		if op.SystemID != ps.CurrentSystemID || op.Hex == nil {
			continue
		}
		var others []*catalog.OutpostState
		w.holdingsOnLocked(op.PlanetID, func(_ *PlayerSession, o *catalog.OutpostState) {
			if o != op {
				others = append(others, o)
			}
		})
		ground := w.surfaceLocked(w.planetLocked(op.PlanetID))
		if !planet.GrowTown(op, ground, w.hazardLocked(op.SystemID), others) {
			return "", &CmdError{Code: "FORBIDDEN", Message: "There is no room to grow around " + op.PlanetName + "'s Hub."}
		}
		w.sendGroundLocked(op.PlanetID)
		said += fmt.Sprintf("%s is now a full %s. ", op.PlanetName, catalog.Town.Stages[op.Stage].Name)
	}
	if said != "" {
		w.nudgeMarketTowardDemandLocked(ps.CurrentSystemID)
		return said[:len(said)-1], nil
	}
	op := w.foundForTestLocked(ps, ps.CurrentSystemID)
	if op == nil {
		return "", &CmdError{Code: "FORBIDDEN", Message: "No planet here has room for a colony."}
	}
	return "Colony founded on " + op.PlanetName + ". Use this tool again to grow it.", nil
}

// empireForTestLocked founds Towns in this system and the nearest ones without a colony of the pilot, close
// enough for one governor to run them.
func (w *World) empireForTestLocked(ps *PlayerSession) (string, *CmdError) {
	here := w.stars[ps.CurrentSystemID]
	var near []catalog.StarSystemDef
	for _, star := range w.stars {
		if starDist(here, star) <= catalog.Colonies.Team.WithinLY/2 && !slices.ContainsFunc(ps.Outposts, func(o catalog.OutpostState) bool { return o.SystemID == star.ID && o.Hex != nil }) {
			near = append(near, star)
		}
	}
	slices.SortFunc(near, func(a, b catalog.StarSystemDef) int {
		return cmp.Or(cmp.Compare(starDist(here, a), starDist(here, b)), cmp.Compare(a.ID, b.ID))
	})
	var names []string
	for _, star := range near {
		if len(names) == toolTowns {
			break
		}
		op := w.foundForTestLocked(ps, star.ID)
		if op == nil {
			continue
		}
		ground := w.surfaceLocked(w.planetLocked(op.PlanetID))
		for op.Stage < catalog.Colonies.Speciality.Stage && planet.GrowTown(op, ground, w.hazardLocked(op.SystemID), w.othersOnLocked(op)) {
		}
		w.sendGroundLocked(op.PlanetID)
		ps.Charted[star.ID] = true
		names = append(names, op.PlanetName)
	}
	if len(names) == 0 {
		return "", &CmdError{Code: "FORBIDDEN", Message: "No system near here has room for another colony."}
	}
	return fmt.Sprintf("You have %d new Towns: %s. Give one a governor in Empire, then let them run the others too.", len(names), strings.Join(names, ", ")), nil
}

// foundForTestLocked founds a colony on the most habitable planet of a system with room for one. It costs
// nothing, and needs no research, relay or free place among the colonies near Cradle. Nil means no room.
func (w *World) foundForTestLocked(ps *PlayerSession, sysID string) *catalog.OutpostState {
	planets := slices.Clone(w.ensureSystem(sysID).State.Planets)
	slices.SortStableFunc(planets, func(a, b catalog.PlanetBody) int {
		return w.planetLocked(b.ID).profile.Habitability - w.planetLocked(a.ID).profile.Habitability
	})
	for _, pl := range planets {
		g := w.groundLocked(ps, pl.ID, true)
		var taken []int
		w.holdingsOnLocked(pl.ID, func(_ *PlayerSession, o *catalog.OutpostState) {
			if o.Hex != nil {
				taken = append(taken, *o.Hex)
			}
		})
		planet.Reveal(g)
		hex := planet.BestSpot(g, taken)
		if hex < 0 {
			continue
		}
		at := slices.IndexFunc(ps.Outposts, func(o catalog.OutpostState) bool { return o.PlanetID == pl.ID })
		if at < 0 {
			at = len(ps.Outposts)
			w.placeOutpostLocked(ps, w.stars[sysID], pl)
		}
		w.settleOnLocked(ps, &ps.Outposts[at], g, hex)
		return &ps.Outposts[at]
	}
	return nil
}

// portForTestLocked builds a spaceport in the pilot's Town or City here, and raises it each further time. After the
// highest level it starts over.
func (w *World) portForTestLocked(ps *PlayerSession) (string, *CmdError) {
	at := slices.IndexFunc(ps.Outposts, func(o catalog.OutpostState) bool {
		return o.SystemID == ps.CurrentSystemID && o.Hex != nil && o.Stage >= catalog.Ports.Stage
	})
	if at < 0 {
		return "", &CmdError{Code: "FORBIDDEN", Message: "You need a Town or City here first. Use \"Found or grow a colony here\" until you have one."}
	}
	op := &ps.Outposts[at]
	s, next := w.surfaceLocked(w.planetLocked(op.PlanetID)), catalog.Port{Level: 1}
	if op.Port != nil {
		next = *op.Port
		next.Level = next.Level%catalog.BuildingLevels + 1
	} else if next.Hex = planet.PortSpot(op, s, w.othersOnLocked(op)); next.Hex < 0 {
		return "", &CmdError{Code: "FORBIDDEN", Message: "There is no room or power for a Spaceport around " + op.PlanetName + "'s colony. Build a Generator or remove something first."}
	}
	was := op.Port
	op.Port = &next
	if why := planet.TryTown(op, s); why != "" {
		op.Port = was
		return "", &CmdError{Code: "FORBIDDEN", Message: why}
	}
	planet.Rebuild(op, s)
	w.sendGroundLocked(op.PlanetID)
	return fmt.Sprintf("%s has a Spaceport of level %d. Use this tool again for the next level.", op.PlanetName, next.Level), nil
}

// projectForTestLocked finishes the grand project that was begun in the pilot's City here. If there is a
// finished one, the next kind takes its place.
func (w *World) projectForTestLocked(ps *PlayerSession) (string, *CmdError) {
	at := slices.IndexFunc(ps.Outposts, func(o catalog.OutpostState) bool {
		return o.SystemID == ps.CurrentSystemID && o.Hex != nil && o.Stage >= catalog.Projects.Stage
	})
	if at < 0 {
		return "", &CmdError{Code: "FORBIDDEN", Message: "You need a City here first. Use \"Found or grow a colony here\" until you have one."}
	}
	op, list := &ps.Outposts[at], catalog.Projects.Projects
	if op.Project == nil || op.Project.Done {
		was := op.Project
		next := 0
		if was != nil {
			next = (slices.IndexFunc(list, func(p catalog.ProjectDef) bool { return p.ID == was.Kind }) + 1) % len(list)
		}
		op.Project = nil
		if why := planet.TryTown(op, w.surfaceLocked(w.planetLocked(op.PlanetID))); was != nil && strings.Contains(why, "mine") {
			op.Project = was
			return "", &CmdError{Code: "FORBIDDEN", Message: "Remove a Mine first. Your City can have one fewer without the " + catalog.ProjectsByID[was.Kind].Name + "."}
		}
		hex := planet.ProjectSpot(op, w.surfaceLocked(w.planetLocked(op.PlanetID)), w.othersOnLocked(op))
		if was != nil {
			hex = was.Hex
		}
		if hex < 0 {
			return "", &CmdError{Code: "FORBIDDEN", Message: "There is no room for a grand project around " + op.PlanetName + "'s City."}
		}
		op.Project = &catalog.Project{Kind: list[next].ID, Hex: hex, Helpers: []catalog.RelayHelper{{ID: ps.ID, Name: ps.Callsign}}}
	}
	def := catalog.ProjectsByID[op.Project.Kind]
	op.Project.Credits, op.Project.Given = catalog.Projects.Credits, maps.Clone(def.Goods)
	w.finishProjectLocked(ps, op, ps)
	w.sendGroundLocked(op.PlanetID)
	return "The " + def.Name + " on " + op.PlanetName + " is finished. Use this tool again for the next one.", nil
}

// wreckForTestLocked leaves the wreck of a Hive ship beside the pilot's, a stronger one each time. There is always a part in it.
func (w *World) wreckForTestLocked(ps *PlayerSession) string {
	p, inst := &ps.Player, w.ensureSystem(ps.CurrentSystemID)
	all := slices.DeleteFunc(slices.Clone(catalog.Drones.Types), func(d catalog.DroneDef) bool { return d.Fixed })
	chance := func(d catalog.DroneDef) float64 { return catalog.DroneClasses[d.Class].Any() }
	slices.SortStableFunc(all, func(a, b catalog.DroneDef) int { return cmp.Compare(chance(a), chance(b)) })
	def, round := all[ps.triedWrecks%len(all)], ps.triedWrecks/len(all)
	ps.triedWrecks++
	id, angle := w.genID("wreck"), float64(ps.triedWrecks)*0.8 // beside the last one, not on it
	wr := catalog.WreckEntity{ID: id, Name: def.Name + " Wreck", Origin: "drone", X: p.X + 200*math.Cos(angle), Y: p.Y + 200*math.Sin(angle), CreatedAt: w.simTime, Search: true,
		Cargo: map[catalog.ResourceID]int{catalog.ResourceDataCombat: def.Data}, More: (def.Data + 1) / 2, Part: def.Parts[round%len(def.Parts)].ID}
	for _, l := range def.Loot {
		wr.Cargo[l.ID] += l.Min
	}
	inst.State.Wrecks = append(inst.State.Wrecks, wr)
	p.SelectedTargetID = &id
	return fmt.Sprintf("The wreck of a %s drifts beside you, class %s, with a part in it. Press Salvage, and stay until the ring is full. Use this tool again for the next ship.",
		def.Label, catalog.DroneClasses[def.Class].Name)
}

// fortifyForTestLocked makes the pilot's colony here ready for a ward, and gives them one of each.
func (w *World) fortifyForTestLocked(ps *PlayerSession) (string, *CmdError) {
	at := slices.IndexFunc(ps.Outposts, func(o catalog.OutpostState) bool { return o.SystemID == ps.CurrentSystemID && o.Hex != nil })
	if at < 0 {
		return "", &CmdError{Code: "FORBIDDEN", Message: "You need a colony here first. Use \"Found or grow a colony\"."}
	}
	op := &ps.Outposts[at]
	if planet.WardShield(op) == nil && !planet.Fortify(op, w.surfaceLocked(w.planetLocked(op.PlanetID)), w.othersOnLocked(op)) {
		return "", &CmdError{Code: "FORBIDDEN", Message: "There is no room or power for a Storm Shield in your colony here. Grow it a stage, or remove a building."}
	}
	for id := range catalog.Encounters.Raid.Points.Wards {
		ps.Player.Parts[id] = max(ps.Player.Parts[id], 1)
	}
	syncOwned(&ps.Player)
	w.sendGroundLocked(op.PlanetID)
	return op.PlanetName + " has a Storm Shield of level 3, and you have a spare ward of each kind. Put one in on the colony's page, under All details.", nil
}
