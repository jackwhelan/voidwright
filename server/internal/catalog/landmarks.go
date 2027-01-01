package catalog

import "fmt"

// LandmarkKind is something worth finding that a system has.
type LandmarkKind string

const (
	LandmarkBlackHole LandmarkKind = "black_hole" // in place of the star
	LandmarkRelay     LandmarkKind = "relay"      // dead until repaired
	LandmarkTrader    LandmarkKind = "trader"
)

// Spread is a loose grid over the galaxy on which things are placed.
type Spread struct {
	EveryLY  float64 `json:"everyLY"`
	Offset   float64 `json:"offset"` // shifts the grid by this share of a step
	JitterLY float64 `json:"jitterLY"`
}

// TraderSwap is a deal a lone trader may offer.
type TraderSwap struct {
	Give   ResourceID `json:"give"`
	Units  int        `json:"units"`
	Get    ResourceID `json:"get"`
	Gets   int        `json:"gets"`
	Stock  int        `json:"stock"` // times a day, for everyone together
	Weight float64    `json:"weight"`
}

// Nebula is a cloud over a group of systems.
type Nebula struct {
	Name     string  `json:"name"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	RadiusLY float64 `json:"radiusLY"`
}

// TraderOffer is a swap that a trader has today.
type TraderOffer struct {
	Give  ResourceID `json:"give"`
	Units int        `json:"units"`
	Get   ResourceID `json:"get"`
	Gets  int        `json:"gets"`
	Left  int        `json:"left"`
}

// RelayHelper is someone who brought goods to a dead relay.
type RelayHelper struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Units int    `json:"units"`
}

// LandmarkView is the landmark of the system a player is in.
type LandmarkView struct {
	Kind     LandmarkKind       `json:"kind"`
	Name     string             `json:"name"`
	X        float64            `json:"x"`
	Y        float64            `json:"y"`
	Need     map[ResourceID]int `json:"need,omitempty"` // to repair a relay
	Given    map[ResourceID]int `json:"given,omitempty"`
	Helpers  []RelayHelper      `json:"helpers,omitempty"` // most first
	Repaired bool               `json:"repaired,omitempty"`
	Offers   []TraderOffer      `json:"offers,omitempty"`
	Purse    int64              `json:"purse"` // what a trader can still spend today
}

type landmarkRules struct {
	SiteReachLY float64 `json:"siteReachLY"` // how far from a grid point its system may be
	BlackHole   struct {
		Spread
		FlingLY   float64 `json:"flingLY"`
		HullShare float64 `json:"hullShare"` // lost to a fling
	} `json:"blackHole"`
	Relay struct {
		Spread
		RangeLY  float64            `json:"rangeLY"`
		Goods    map[ResourceID]int `json:"goods"`
		RingMult map[Ring]float64   `json:"ringMult"`
	} `json:"relay"`
	Trader struct {
		Spread
		FuelPrice   float64      `json:"fuelPrice"`
		RepairPrice float64      `json:"repairPrice"`
		Offers      int          `json:"offers"`
		BuysAt      float64      `json:"buysAt"` // a share of the value, for what a market also buys
		Purse       int64        `json:"purse"`  // credits to spend in a day, on all pilots
		Names       []string     `json:"names"`
		Swaps       []TraderSwap `json:"swaps"`
	} `json:"trader"`
	Nebula struct {
		Spread
		Chance       float64  `json:"chance"`
		MinLY        float64  `json:"minLY"`
		MaxLY        float64  `json:"maxLY"`
		First        []string `json:"first"`
		Last         []string `json:"last"`
		ScanMult     float64  `json:"scanMult"`
		SightMult    float64  `json:"sightMult"`    // how far drones notice pilots
		AmbushMult   float64  `json:"ambushMult"`   // how fast the risk rises
		ContactRange float64  `json:"contactRange"` // within which clients show other pilots
	} `json:"nebula"`
	UseRange float64 `json:"useRange"`
}

// Landmarks holds landmarks.json.
var Landmarks = mustLoad[landmarkRules]("landmarks.json")

func init() {
	if err := validateLandmarks(); err != nil {
		panic("catalog: landmarks: " + err.Error())
	}
}

func validateLandmarks() error {
	l := Landmarks
	for _, s := range []Spread{l.BlackHole.Spread, l.Relay.Spread, l.Trader.Spread, l.Nebula.Spread} {
		if s.EveryLY < 50 {
			return fmt.Errorf("a grid needs steps of 50 LY or more")
		}
	}
	if l.SiteReachLY <= 0 || l.UseRange <= 0 || l.BlackHole.FlingLY <= 0 || l.BlackHole.HullShare <= 0 || l.BlackHole.HullShare >= 1 {
		return fmt.Errorf("black holes are incomplete")
	}
	if l.Relay.RangeLY < Rules.Travel.RelayRangeLY || len(l.Relay.Goods) == 0 {
		return fmt.Errorf("relays need goods, and a range no shorter than that of new ones")
	}
	for id, n := range l.Relay.Goods {
		if _, ok := Resources[id]; !ok || n <= 0 {
			return fmt.Errorf("relay goods %q are wrong", id)
		}
	}
	for _, r := range []Ring{RingDeepVoid, RingOuterArms, RingFarReaches} {
		if l.Relay.RingMult[r] <= 0 {
			return fmt.Errorf("relays need a ringMult for %q", r)
		}
	}
	if l.Trader.FuelPrice <= Rules.Services.FuelPricePerUnit || l.Trader.RepairPrice <= Rules.Services.RepairPricePerHP ||
		len(l.Trader.Names) == 0 || l.Trader.Offers < 1 || len(l.Trader.Swaps) < l.Trader.Offers {
		return fmt.Errorf("traders are incomplete, or cheaper than a market")
	}
	if l.Trader.Purse <= 0 || l.Trader.BuysAt <= 0 || l.Trader.BuysAt >= 1 {
		return fmt.Errorf("traders need a purse, and must pay less than goods are worth")
	}
	for i, s := range l.Trader.Swaps {
		give, okGive := Resources[s.Give]
		get, okGet := Resources[s.Get]
		if !okGive || !okGet || s.Units < 1 || s.Gets < 1 || s.Stock < 1 || s.Weight <= 0 || float64(give.BasePrice*int64(s.Units)) < 1.2*float64(get.BasePrice*int64(s.Gets)) {
			return fmt.Errorf("swap %d is incomplete or too generous", i)
		}
	}
	if n := l.Nebula; n.MinLY <= 0 || n.MaxLY < n.MinLY || len(n.First) == 0 || len(n.Last) == 0 || n.ScanMult <= 0 || n.SightMult <= 0 || n.AmbushMult <= 0 {
		return fmt.Errorf("nebulae are incomplete")
	}
	return nil
}
