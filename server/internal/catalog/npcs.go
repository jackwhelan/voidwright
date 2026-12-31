package catalog

import (
	"fmt"
	"slices"
	"strings"
)

// NPCPrefix starts the ID of every owner that is not a player. No player ID or ledger account of
// a player starts like this.
const NPCPrefix = "npc:"

type NPCOwner struct {
	ID   string `json:"id"`
	Name string `json:"name"` // has a space, so no player can have it as a callsign
}

type npcData struct {
	Settlers   NPCOwner `json:"settlers"`   // take over what players leave behind
	Authority  NPCOwner `json:"authority"`  // relays in the Core and Frontier
	Deepway    NPCOwner `json:"deepway"`    // relays in the Deep Void
	Lanterns   NPCOwner `json:"lanterns"`   // relays further out
	RelayOneIn []int    `json:"relayOneIn"` // one NPC relay to this many systems, by zone from the Core outwards
	Colonies   []struct {
		Share float64 `json:"share"` // of the systems in a zone, from the Core outwards, that have a colony
		Town  float64 `json:"town"`  // the chance that it is a Town, and not a Settlement
	} `json:"colonies"`
	ColonyPeople   [][2]int `json:"colonyPeople"` // the fewest and most, by stage
	TollByHazard   []int64  `json:"tollByHazard"`
	StationDefence []struct {
		Shields int `json:"shields"`
		Turrets int `json:"turrets"`
	} `json:"stationDefence"` // by hazard level
	UnusedDays int `json:"unusedDays"` // after which a station taken over from a player closes
	Names      struct {
		First  []string `json:"first"`
		Second []string `json:"second"`
	} `json:"names"`
}

var NPCs = mustLoad[npcData]("npcs.json")

const hazardLevels = 6

func validateNPCs() error {
	for _, o := range []NPCOwner{NPCs.Settlers, NPCs.Authority, NPCs.Deepway, NPCs.Lanterns} {
		if !strings.HasPrefix(o.ID, NPCPrefix) || !strings.Contains(o.Name, " ") {
			return fmt.Errorf("NPC owner %q needs an ID that starts with %q and a name with a space", o.ID, NPCPrefix)
		}
	}
	if len(NPCs.RelayOneIn) != 6 || slices.Min(NPCs.RelayOneIn) < 1 {
		return fmt.Errorf("NPC relays need a number of at least 1 for each of 6 zones")
	}
	if len(NPCs.Colonies) != 6 || len(NPCs.ColonyPeople) != len(Town.Stages) {
		return fmt.Errorf("NPC colonies need 6 zones, and people for each stage")
	}
	for stage, n := range NPCs.ColonyPeople {
		if n[0] <= 0 || n[1] < n[0] || float64(n[1]) > Town.Stages[stage].People {
			return fmt.Errorf("NPC colonies of stage %d cannot have %d to %d people", stage, n[0], n[1])
		}
	}
	if len(NPCs.TollByHazard) != hazardLevels || len(NPCs.StationDefence) != hazardLevels {
		return fmt.Errorf("NPC tolls and defences need %d hazard levels", hazardLevels)
	}
	if NPCs.UnusedDays <= 0 || len(NPCs.Names.First) == 0 || len(NPCs.Names.Second) == 0 {
		return fmt.Errorf("NPCs need names and a number of days")
	}
	return nil
}
