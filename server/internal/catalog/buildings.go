package catalog

import (
	"fmt"
	"math"
)

// StageDef is how far a colony has grown. Each stage gives it more people, places and land.
type StageDef struct {
	ID       string             `json:"id"`
	Name     string             `json:"name"`
	People   float64            `json:"people"`
	Places   int                `json:"places"` // buildings beside the Hub
	Border   int                `json:"border"`
	Mines    int                `json:"mines"`
	Credits  int64              `json:"credits"` // to reach it
	Goods    map[ResourceID]int `json:"goods"`
	Supplied bool               `json:"supplied"` // only a colony that has every supply can become one
}

// BuildingDef lists what a building does at each of its levels.
type BuildingDef struct {
	ID      string             `json:"id"`
	Name    string             `json:"name"`
	Text    string             `json:"text"`
	Credits int64              `json:"credits"`
	Goods   map[ResourceID]int `json:"goods"`
	Power   []int              `json:"power"` // made, or used if below 0
	Jobs    []int              `json:"jobs"`
	Homes   []int              `json:"homes"`
	Storage []float64          `json:"storage"`
	Data    []float64          `json:"data"` // an hour
	Food    []float64          `json:"food"` // an hour
	Morale  []float64          `json:"morale"`
	Defence []int              `json:"defence"`
	Hazard  []int              `json:"hazard"`
	One     bool               `json:"one"` // to a colony
}

// At is a level's value from one of the lists above, or 0 where a building has none.
func At[T int | float64](list []T, level int) T {
	if level < 1 || level > len(list) {
		return 0
	}
	return list[level-1]
}

// NeedDef is a supply that people use from a stage on. Having it only makes them happier.
type NeedDef struct {
	ID          ResourceID `json:"id"`
	Stage       int        `json:"stage"`
	HoursPer100 float64    `json:"hoursPer100"` // how long one unit lasts 100 people
	Without     float64    `json:"without"`     // how many people live in a colony that has none
}

// ComfortDef is an extra that people enjoy from a stage on. Going without one has no bad effects.
type ComfortDef struct {
	ID          ResourceID `json:"id"`
	Stage       int        `json:"stage"`
	HoursPer100 float64    `json:"hoursPer100"`
	Work        float64    `json:"work"`  // more from mines and labs, as a share
	Wages       float64    `json:"wages"` // likewise
}

// CareStage is what a condition means for a colony.
type CareStage struct {
	Name   string  `json:"name"`
	Least  float64 `json:"least"`  // the lowest condition that counts as this
	Output float64 `json:"output"` // share of what it makes
	Wages  float64 `json:"wages"`
	Stuck  bool    `json:"stuck"` // nobody moves in, and it can't reach the next stage
}

// TrustRules say how the former owner of a colony that revolted wins it back: with 100 points of trust.
type TrustRules struct {
	Days              float64      `json:"days"`       // after which it is gone for good
	Supplies          float64      `json:"supplies"`   // points a day at most, for what its people use in a day
	LeastWorth        float64      `json:"leastWorth"` // of those supplies, for small colonies
	Job               float64      `json:"job"`        // points for the job of the day
	Goods             []ResourceID `json:"goods"`      // that jobs ask for,
	JobWorth          float64      `json:"jobWorth"`   // worth this much
	JobWorthPerPerson float64      `json:"jobWorthPerPerson"`
	Drones            int          `json:"drones"`
	DronesEvery       int          `json:"dronesEvery"` // days, on which the job is to destroy drones
	Condition         float64      `json:"condition"`   // in which it comes back
}

// CareRules are how colonies wear down without maintenance parts, or without anyone in charge.
// Days are real ones, whether or not the owner plays.
type CareRules struct {
	Part          ResourceID `json:"part"`
	LevelsPerPart float64    `json:"levelsPerPart"` // building levels that use one part a day
	StockDays     float64    `json:"stockDays"`     // of parts that deliveries keep there
	WarnDays      float64    `json:"warnDays"`
	FirstDays     float64    `json:"firstDays"`  // of parts that a colony starts with,
	FirstLeast    int        `json:"firstLeast"` // and at least so many
	FallPerDay    float64    `json:"fallPerDay"`
	RisePerDay    float64    `json:"risePerDay"`
	LeaderDays    float64    `json:"leaderDays"` // that a colony without a governor waits for its owner
	SafeDays      float64    `json:"safeDays"`   // away, in which no colony is ever lost
	BackAt        float64    `json:"backAt"`     // the least condition an owner finds who was away for a day or more
	LossDays      float64    `json:"lossDays"`   // at least, between two colonies that one owner loses
	// A colony that is lost collapses if no more than CollapsePeople live there, or no more than
	// RevoltPeople and no relay joins it to Cradle. Otherwise it revolts.
	CollapsePeople float64     `json:"collapsePeople"`
	RevoltPeople   float64     `json:"revoltPeople"`
	ClaimDays      float64     `json:"claimDays"`  // only the former owner may settle on ruins,
	ClaimShare     float64     `json:"claimShare"` // at this share of the price
	Trust          TrustRules  `json:"trust"`
	RuinDays       float64     `json:"ruinDays"` // until the buildings are gone
	Stages         []CareStage `json:"stages"`   // from the best
}

type BuildingData struct {
	Care              CareRules    `json:"care"`
	Stages            []StageDef   `json:"stages"`
	Needs             []NeedDef    `json:"needs"`
	Comforts          []ComfortDef `json:"comforts"`
	NeedsMorale       float64      `json:"needsMorale"` // with everything there
	WarnHours         float64      `json:"warnHours"`   // of a supply left when the owner is told
	ShortHours        float64      `json:"shortHours"`  // without a supply before people leave
	ShortLeavePerHour float64      `json:"shortLeavePerHour"`
	SupplyHours       float64      `json:"supplyHours"` // of supplies that Collect leaves behind
	Delivery          struct {
		Freight         float64 `json:"freight"` // of the goods' value, and more by distance
		FreightPer100LY float64 `json:"freightPer100LY"`
		BuysAt          float64 `json:"buysAt"` // of their value, before freight
		Keeps           []int64 `json:"keeps"`  // the balances an owner can choose to keep. The first is usual.
	} `json:"delivery"`
	FoodShare       float64   `json:"foodShare"` // of its storage that a colony fills with Food
	FarmBesideWater float64   `json:"farmBesideWater"`
	FarmFertile     float64   `json:"farmFertile"`
	RoadCredits     int64     `json:"roadCredits"`
	MoveShare       float64   `json:"moveShare"`
	RefundShare     float64   `json:"refundShare"`
	LevelCredits    []float64 `json:"levelCredits"`
	LevelGoods      []int     `json:"levelGoods"`
	WorkersShare    float64   `json:"workersShare"` // of the people
	MinePerHour     []float64 `json:"minePerHour"`  // for each size of deposit, by how rare the ore is
	MineLevels      []float64 `json:"mineLevels"`
	RareMines       int       `json:"rareMines"`
	// Percent for a mine beside another, and the most from that and from everything together.
	BesideMine           float64 `json:"besideMine"`
	MostBeside           float64 `json:"mostBeside"`
	MostBonus            float64 `json:"mostBonus"`
	VentPower            float64 `json:"ventPower"`
	MoraleBesideGreen    float64 `json:"moraleBesideGreen"`
	MoraleBesideIndustry float64 `json:"moraleBesideIndustry"`
	MostMorale           float64 `json:"mostMorale"` // buildings add or take this at most
	WagePer100           float64 `json:"wagePer100"` // credits an hour
	UpkeepPerLevel       float64 `json:"upkeepPerLevel"`
	GrowthPerHour        float64 `json:"growthPerHour"`
	LeastGrowthPerHour   float64 `json:"leastGrowthPerHour"`
	LeavePerHour         float64 `json:"leavePerHour"` // of those without a home
	MoraleGainPerHour    float64 `json:"moraleGainPerHour"`
	// Colonies need Extreme Habitats to become a town in such gravity, or on such a world.
	HardGravity int           `json:"hardGravity"`
	HardWorld   string        `json:"hardWorld"`
	Buildings   []BuildingDef `json:"buildings"`
}

var (
	Town          = mustLoad[BuildingData]("buildings.json")
	BuildingsByID = index(Town.Buildings, func(b BuildingDef) string { return b.ID })
)

const (
	BuildingHub    = "hub"
	BuildingMine   = "mine"
	BuildingLevels = 3
)

// Building stands on one hex of a colony. The Hub is not in the list, as every colony has one.
type Building struct {
	Hex   int    `json:"hex"`
	Kind  string `json:"kind"`
	Level int    `json:"level"`
}

// ColonyWorks is what a colony's buildings add up to. It is worked out when they change.
type ColonyWorks struct {
	Homes     int                    `json:"homes"`
	Jobs      int                    `json:"jobs"`
	PowerMade int                    `json:"powerMade"`
	PowerUsed int                    `json:"powerUsed"`
	Levels    int                    `json:"levels"`
	Mines     map[ResourceID]float64 `json:"mines"` // units an hour with everyone at work and nothing else changing it
	Data      float64                `json:"data"`  // an hour
	Food      float64                `json:"food"`  // an hour
	Morale    float64                `json:"morale"`
	Hazard    int                    `json:"hazard"` // levels cancelled
}

// BuildingCost is what one level costs. Building is dearer on hard planets, in credits only.
func BuildingCost(def BuildingDef, level, buildPercent int, costMult float64) (int64, map[ResourceID]int) {
	goods := make(map[ResourceID]int, len(def.Goods))
	for id, n := range def.Goods {
		goods[id] = n * Town.LevelGoods[level-1]
	}
	return townCredits(float64(def.Credits)*Town.LevelCredits[level-1], buildPercent, costMult), goods
}

func townCredits(credits float64, buildPercent int, costMult float64) int64 {
	return int64(math.Round(credits * float64(buildPercent) * costMult / 100))
}

// BuildingWorth is what all levels of a building cost in credits before discounts.
func BuildingWorth(def BuildingDef, level int) (credits float64) {
	for l := range level {
		credits += float64(def.Credits) * Town.LevelCredits[l]
	}
	return credits
}

func MoveCost(def BuildingDef, level, buildPercent int, costMult float64) int64 {
	return int64(math.Round(BuildingWorth(def, level) * Town.MoveShare * float64(buildPercent) * costMult / 100))
}

// BuildingRefund is the credits that come back for a building.
func BuildingRefund(def BuildingDef, level, buildPercent int, costMult float64) int64 {
	return int64(math.Floor(BuildingWorth(def, level) * Town.RefundShare * float64(buildPercent) * costMult / 100))
}

func RoadCost(buildPercent int, costMult float64) int64 {
	return townCredits(float64(Town.RoadCredits), buildPercent, costMult)
}

func StageCost(stage, buildPercent int, costMult float64) int64 {
	return townCredits(float64(Town.Stages[stage].Credits), buildPercent, costMult)
}

func validateBuildings() error {
	d := Town
	if len(d.Stages) == 0 || len(d.LevelCredits) != BuildingLevels || len(d.LevelGoods) != BuildingLevels || len(d.MineLevels) != BuildingLevels || len(d.MinePerHour) != 3 || Town.Care.Trust.Days <= 0 || len(Town.Care.Trust.Goods) == 0 || Town.Care.Trust.DronesEvery <= 0 {
		return fmt.Errorf("buildings.json is missing a rule")
	}
	goods := func(list map[ResourceID]int) error {
		for id, n := range list {
			if _, ok := Resources[id]; !ok || n <= 0 {
				return fmt.Errorf("a building needs a bad amount of %q", id)
			}
		}
		return nil
	}
	for i, s := range d.Stages {
		if s.Name == "" || s.People <= 0 || i > 0 && (s.People <= d.Stages[i-1].People || s.Border < d.Stages[i-1].Border) {
			return fmt.Errorf("stage %q is incomplete, or smaller than the one before", s.ID)
		}
		if err := goods(s.Goods); err != nil {
			return err
		}
	}
	for _, id := range []string{BuildingHub, BuildingMine} {
		if _, ok := BuildingsByID[id]; !ok {
			return fmt.Errorf("building %q is missing", id)
		}
	}
	for _, b := range d.Buildings {
		levels := BuildingLevels
		if b.ID == BuildingHub {
			levels = 1
		}
		if b.Name == "" || len(b.Power) != levels {
			return fmt.Errorf("building %q is incomplete", b.ID)
		}
		if err := goods(b.Goods); err != nil {
			return err
		}
	}
	for _, n := range d.Needs {
		if Resources[n.ID].Group != "supply" || n.HoursPer100 <= 0 || n.Stage >= len(d.Stages) {
			return fmt.Errorf("colonies need a bad supply %q", n.ID)
		}
	}
	for _, n := range d.Comforts {
		if Resources[n.ID].Group != "supply" || n.HoursPer100 <= 0 || n.Stage >= len(d.Stages) || n.Work+n.Wages <= 0 {
			return fmt.Errorf("colonies enjoy a bad extra %q", n.ID)
		}
	}
	c := d.Care
	if Resources[c.Part].Group != "supply" || c.LevelsPerPart <= 0 || c.StockDays <= 0 || c.FallPerDay <= 0 || c.RisePerDay <= 0 || c.LeaderDays <= 0 ||
		len(c.Stages) == 0 || c.Stages[len(c.Stages)-1].Least != 0 {
		return fmt.Errorf("colonies lack a rule for their care")
	}
	if Worlds[d.HardWorld].Name == "" {
		return fmt.Errorf("unknown world %q", d.HardWorld)
	}
	return nil
}
