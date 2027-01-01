package catalog

import (
	"fmt"
	"math"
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
	// Offers are what colonies post on the exchange, each for a day.
	Offers struct {
		Slots []struct { // the offers each colony can have
			Side   string     `json:"side"`
			What   string     `json:"what"`   // supply or comfort, for what its people lack or enjoy, or one of the lists below
			Pays   [2]float64 `json:"pays"`   // or asks, as a share of the value
			Worth  [2]float64 `json:"worth"`  // credits of goods, for each stage of the colony
			Chance float64    `json:"chance"` // of having one on a day
			Stage  int        `json:"stage"`  // from which a colony has it
		} `json:"slots"`
		Ore   []ResourceID `json:"ore"`
		Made  []ResourceID `json:"made"`
		Alone float64      `json:"alone"` // times the amounts for one pilot, falling to 1
		Crowd int          `json:"crowd"` // for this many seen in a week
	} `json:"offers"`
	// Works are what colonies build. Each asks for two goods every week.
	Works struct {
		Pays     float64 `json:"pays"`     // as a share of the value
		Worth    float64 `json:"worth"`    // of each good, for each stage of the colony
		Supplied float64 `json:"supplied"` // days that it counts as, towards the next stage
		Kinds    []struct {
			Name  string        `json:"name"`
			Goods [2]ResourceID `json:"goods"`
		} `json:"kinds"`
	} `json:"works"`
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
	most, least := 0.0, math.Inf(1)
	for _, s := range NPCs.Offers.Slots {
		if s.Side == "buy" {
			most = max(most, s.Pays[1])
		} else {
			least = min(least, s.Pays[0])
		}
		if s.Pays[0] <= 0 || s.Pays[1] < s.Pays[0] || s.Worth[0] <= 0 || s.Worth[1] < s.Worth[0] || !slices.Contains([]string{"supply", "comfort", "ore", "made"}, s.What) {
			return fmt.Errorf("an offer of NPC colonies to %s %s makes no sense", s.Side, s.What)
		}
	}
	// Whoever buys from a colony or the station must not gain by selling to another colony.
	if least <= most || Rules.Market.MultiplierMin*Rules.Market.ExchangeSells <= most || NPCs.Trade.SellsAt <= most {
		return fmt.Errorf("NPC colonies must ask more than others pay")
	}
	for _, id := range slices.Concat(NPCs.Offers.Ore, NPCs.Offers.Made) {
		if _, ok := Resources[id]; !ok {
			return fmt.Errorf("NPC colonies trade unknown goods %q", id)
		}
	}
	works := NPCs.Works
	if works.Worth <= 0 || works.Supplied < 0 || len(works.Kinds) == 0 || works.Pays <= 0 || least <= works.Pays || Rules.Market.MultiplierMin*Rules.Market.ExchangeSells <= works.Pays {
		return fmt.Errorf("what NPC colonies build needs kinds and goods, and must pay less than others ask")
	}
	for _, k := range works.Kinds {
		for _, id := range k.Goods {
			if res, ok := Resources[id]; !ok || res.Group == "supply" || k.Name == "" {
				return fmt.Errorf("NPC colonies build %q with bad goods %q", k.Name, id)
			}
		}
	}
	if NPCs.Offers.Alone < 1 || NPCs.Offers.Crowd < 2 {
		return fmt.Errorf("the offers of NPC colonies must shrink as pilots join")
	}
	if len(NPCs.TollByHazard) != hazardLevels || len(NPCs.StationDefence) != hazardLevels {
		return fmt.Errorf("NPC tolls and defences need %d hazard levels", hazardLevels)
	}
	if NPCs.UnusedDays <= 0 || len(NPCs.Names.First) == 0 || len(NPCs.Names.Second) == 0 {
		return fmt.Errorf("NPCs need names and a number of days")
	}
	return nil
}
