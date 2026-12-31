package catalog

import (
	"fmt"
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
	Settlers       NPCOwner `json:"settlers"` // take over what players leave behind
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
	if o := NPCs.Settlers; !strings.HasPrefix(o.ID, NPCPrefix) || !strings.Contains(o.Name, " ") {
		return fmt.Errorf("NPC owner %q needs an ID that starts with %q and a name with a space", o.ID, NPCPrefix)
	}
	if len(NPCs.TollByHazard) != hazardLevels || len(NPCs.StationDefence) != hazardLevels {
		return fmt.Errorf("NPC tolls and defences need %d hazard levels", hazardLevels)
	}
	if NPCs.UnusedDays <= 0 || len(NPCs.Names.First) == 0 || len(NPCs.Names.Second) == 0 {
		return fmt.Errorf("NPCs need names and a number of days")
	}
	return nil
}
