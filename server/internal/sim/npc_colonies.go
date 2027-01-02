package sim

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

// npcColony is a colony that the map's seed puts in a system. Nothing about it is saved.
type npcColony struct {
	name   string
	owner  catalog.NPCOwner
	stage  int
	people int
}

// chooseColoniesLocked decides which systems have one. The numbers in each zone are fixed, so that
// every world starts with neighbours.
func (w *World) chooseColoniesLocked(zones [6][]catalog.StarSystemDef) {
	w.npcColonies = make(map[string]npcColony)
	rng := func(id string) *prng.SeededRng {
		return prng.NewSeededRng(prng.HashString(fmt.Sprintf("%d:%s:npc-colony", w.worldSeed, id)))
	}
	names := map[string]bool{}
	for zone, stars := range zones {
		def := catalog.NPCs.Colonies[zone]
		draw := make(map[string]int, len(stars))
		for _, s := range stars {
			draw[s.ID] = rng(s.ID).Int(0, 1<<30)
		}
		stars = slices.Clone(stars)
		slices.SortFunc(stars, func(a, b catalog.StarSystemDef) int {
			return cmp.Or(cmp.Compare(draw[a.ID], draw[b.ID]), cmp.Compare(a.ID, b.ID))
		})
		owner := catalog.NPCs.Lanterns
		if zone < 2 {
			owner = catalog.NPCs.Authority
		} else if zone < 4 {
			owner = catalog.NPCs.Settlers
		}
		n := int(float64(len(stars))*def.Share + 0.5)
		towns := int(float64(n)*def.Town + 0.5)
		for i, s := range stars[:n] {
			c := npcColony{owner: owner, stage: 1, name: npcName("npc-colony-" + s.ID)}
			for i := 2; names[c.name]; i++ {
				c.name = npcName(fmt.Sprint("npc-colony-", s.ID, i))
			}
			names[c.name] = true
			if i < towns {
				c.stage = 2
			}
			people := catalog.NPCs.ColonyPeople[c.stage]
			c.people = rng(s.ID+":people").Int(people[0], people[1])
			w.npcColonies[s.ID] = c
		}
	}
}

// placeTownsLocked puts the colonies that have changed on the ground when the world is opened, and builds
// those of systems that are open already.
func (w *World) placeTownsLocked() {
	for sysID, c := range w.npcColonies {
		if t := w.towns["npc-colony-"+sysID]; t != nil {
			w.settleTownLocked(t, c.owner)
		}
	}
	for _, inst := range w.systems {
		w.placeColonyLocked(inst)
	}
	// Those from before there were spaceports get theirs once all are on the ground, so that none is in the way of another.
	for _, planetID := range slices.Sorted(maps.Keys(w.settlers)) {
		w.holdingsOnLocked(planetID, func(owner *PlayerSession, op *catalog.OutpostState) {
			if isNPC(owner.ID) && op.Hex != nil && op.Port == nil {
				w.addPortLocked(op)
			}
		})
	}
}

// addPortLocked builds the spaceport that an NPC colony has at its stage, if there is room.
func (w *World) addPortLocked(op *catalog.OutpostState) {
	planet.AddPort(op, w.surfaceLocked(w.planetLocked(op.PlanetID)), w.othersOnLocked(op))
	w.townsDirty = w.townsDirty || op.Port != nil && w.towns[op.ID] != nil
}

// placeColonyLocked builds the NPC colony of a system, if it has one, when the first pilot comes
// near. The ground is always the same, so it stands in the same place each time, unless a player's
// colony had that place first. Its owner is no player:
// it is in no list, and only becomes an npcTown once pilots supply it.
func (w *World) placeColonyLocked(inst *SystemInstance) {
	star := inst.State.Star
	c, ok := w.npcColonies[star.ID]
	if !ok {
		return
	}
	if w.towns["npc-colony-"+star.ID] != nil {
		return // it has stood there since the world was opened
	}
	planets := slices.Clone(inst.State.Planets)
	slices.SortStableFunc(planets, func(a, b catalog.PlanetBody) int {
		return cmp.Compare(w.planetLocked(b.ID).profile.Habitability, w.planetLocked(a.ID).profile.Habitability)
	})
	for _, pl := range planets {
		d := w.planetLocked(pl.ID)
		op := catalog.OutpostState{
			ID: "npc-colony-" + star.ID, PlanetID: pl.ID, PlanetName: pl.Name, SystemID: star.ID, SystemName: star.Name,
			Tier: catalog.OutpostTierColony, Stage: c.stage, Population: float64(c.people), Morale: catalog.Planets.Colony.StartMorale,
			Storage: map[catalog.ResourceID]int{},
		}
		var others []*catalog.OutpostState
		w.holdingsOnLocked(pl.ID, func(_ *PlayerSession, o *catalog.OutpostState) { others = append(others, o) })
		if planet.BuildNPCTown(&op, w.surfaceLocked(d), w.hazardLocked(star.ID), others) {
			w.settleNPCLocked(op, c.owner)
			return
		}
	}
}
