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
	Trade struct {
		CreditsPerDay float64 `json:"creditsPerDay"` // what all NPC colonies together pay one pilot in a day
		PaysMost      float64 `json:"paysMost"`      // for a supply, as a share of its value: with the first credit
		PaysLeast     float64 `json:"paysLeast"`     // and with the last one of the day
		SellsAt       float64 `json:"sellsAt"`
	} `json:"trade"`
	Growth struct {
		Imports      float64 `json:"imports"`      // share of what its people use that pilots have to bring
		StockDays    float64 `json:"stockDays"`    // most that counts as stored
		GrowPerDay   float64 `json:"growPerDay"`   // with some of everything stored
		ShrinkPerDay float64 `json:"shrinkPerDay"` // without, but never below what it started with
		StageDays    float64 `json:"stageDays"`    // supplied before it can reach the next stage,
		LeastFull    float64 `json:"leastFull"`    // and this share of the people its stage can have
		RevoltKeeps  float64 `json:"revoltKeeps"`  // share of its people that one which revolted never falls below
		ClosesAt     float64 `json:"closesAt"`     // people, for one that a deleted player left
		FounderShare float64 `json:"founderShare"` // of all that was brought for a stage, to be named as a founder of it
		Founders     int     `json:"founders"`     // at most
	} `json:"growth"`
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
	if len(NPCs.Colonies) != 6 || len(NPCs.ColonyPeople) == 0 || len(NPCs.ColonyPeople) > len(Town.Stages) {
		return fmt.Errorf("NPC colonies need 6 zones, and people for each stage they reach")
	}
	for stage, n := range NPCs.ColonyPeople {
		if n[0] <= 0 || n[1] < n[0] || float64(n[1]) > Town.Stages[stage].People {
			return fmt.Errorf("NPC colonies of stage %d cannot have %d to %d people", stage, n[0], n[1])
		}
	}
	// Whoever buys supplies here must not gain by selling them back.
	if t := NPCs.Trade; t.CreditsPerDay <= 0 || t.PaysLeast <= 0 || t.PaysMost < t.PaysLeast || t.SellsAt <= t.PaysMost {
		return fmt.Errorf("NPC colonies need a daily limit, and must sell for more than they pay")
	}
	if len(NPCs.TollByHazard) != hazardLevels || len(NPCs.StationDefence) != hazardLevels {
		return fmt.Errorf("NPC tolls and defences need %d hazard levels", hazardLevels)
	}
	if NPCs.UnusedDays <= 0 || len(NPCs.Names.First) == 0 || len(NPCs.Names.Second) == 0 {
		return fmt.Errorf("NPCs need names and a number of days")
	}
	return nil
}
