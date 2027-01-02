package catalog

import (
	"fmt"
	"math"
)

type Terrain struct {
	ID        string `json:"id"`
	Char      string `json:"char"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	Rough     string `json:"rough"` // what an orbital scan shows: L land, H high ground, W liquid
	Cost      int    `json:"cost"`
	Buildable bool   `json:"buildable"`
}

// GroundEffects are all in percent.
type GroundEffects struct {
	Output int `json:"output"`
	Growth int `json:"growth"`
	Build  int `json:"build"`
	Wages  int `json:"wages"`
}

type WorldDef struct {
	Name   string `json:"name"`
	Note   string `json:"note"`
	Rare   bool   `json:"rare"`
	Shares []struct {
		Terrain string `json:"terrain"`
		Share   int    `json:"share"`
	} `json:"shares"` // lowest ground first
	Gravity        [2]int        `json:"gravity"`
	Temperature    [2]int        `json:"temperature"`
	Water          [2]int        `json:"water"`
	Atmosphere     []string      `json:"atmosphere"`
	Effects        GroundEffects `json:"effects"`
	VentPercent    int           `json:"ventPercent"`
	FertilePercent int           `json:"fertilePercent"`
}

// RegionDef is the character of one part of a larger planet. Land, High and Liquid say how much of
// that ground it has, in percent of what is usual on the planet.
type RegionDef struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Text           string `json:"text"`
	Land           int    `json:"land"`
	High           int    `json:"high"`
	Liquid         int    `json:"liquid"`
	Forest         int    `json:"forest"` // instead of Land, if set
	DepositPercent int    `json:"depositPercent"`
	LargeDeposits  bool   `json:"largeDeposits"`
	VentPercent    int    `json:"ventPercent"`
	FertilePercent int    `json:"fertilePercent"`
	SitePercent    int    `json:"sitePercent"` // how likely each place is to stand here
	Needs          string `json:"needs"`       // the terrain, or roughness, a planet must have for it
	Gas            bool   `json:"gas"`         // only on Gas Dwarfs, which have no others
}

type TraitDef struct {
	ID             string        `json:"id"`
	Name           string        `json:"name"`
	Text           string        `json:"text"`
	Weight         int           `json:"weight"`
	Effects        GroundEffects `json:"effects"`
	VentPercent    int           `json:"ventPercent"`
	FertilePercent int           `json:"fertilePercent"`
	Risk           int           `json:"risk"`
}

// LootRange names a resource, or "primary" / "secondary" for what the planet yields.
type LootRange struct {
	Item string `json:"item"`
	Min  int    `json:"min"`
	Max  int    `json:"max"`
}

type SiteOutcome struct {
	Weight int         `json:"weight"`
	Text   string      `json:"text"`
	Loot   []LootRange `json:"loot"`
	Damage int         `json:"damage"`
	Power  int         `json:"power"`
}

type SiteDef struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Text    string `json:"text"`
	Weight  int    `json:"weight"`
	Trait   string `json:"trait"`
	Choices []struct {
		Label    string        `json:"label"`
		Power    int           `json:"power"`
		Outcomes []SiteOutcome `json:"outcomes"`
	} `json:"choices"`
}

type EventOutcome struct {
	Weight       int         `json:"weight"`
	Text         string      `json:"text"`
	Morale       float64     `json:"morale"`
	Population   float64     `json:"population"` // percent
	Storage      int         `json:"storage"`    // percent
	BoostPercent int         `json:"boostPercent"`
	BoostHours   float64     `json:"boostHours"`
	Loot         []LootRange `json:"loot"`
}

type EventChoice struct {
	Label    string         `json:"label"`
	Credits  int64          `json:"credits"`
	Ore      int            `json:"ore"`
	Outcomes []EventOutcome `json:"outcomes"`
}

type ColonyEventDef struct {
	ID      string        `json:"id"`
	Name    string        `json:"name"`
	Text    string        `json:"text"`
	Weight  int           `json:"weight"`
	Trait   string        `json:"trait"`
	Safe    int           `json:"safe"` // the choice made when nobody answers
	Choices []EventChoice `json:"choices"`
}

type PlanetData struct {
	Rules struct {
		RareWorldOneIn int `json:"rareWorldOneIn"`
		SiteDays       int `json:"siteDays"`
		DepositPercent int `json:"depositPercent"`
		Sizes          []struct {
			Name         string  `json:"name"`
			MaxRadius    float64 `json:"maxRadius"`
			Width        int     `json:"width"`
			Height       int     `json:"height"`
			Passes       int     `json:"passes"` // close scans until sites move
			HexesPerSite int     `json:"hexesPerSite"`
		} `json:"sizes"`
		RegionWidth           int     `json:"regionWidth"`
		RegionHeight          int     `json:"regionHeight"`
		SurveyRange           float64 `json:"surveyRange"`
		SurveyData            int     `json:"surveyData"`
		TraitsKnownAfterHexes int     `json:"traitsKnownAfterHexes"`
	} `json:"rules"`
	Rover struct {
		Power             int     `json:"power"`
		PowerPerRadiation int     `json:"powerPerRadiation"`
		StormPower        int     `json:"stormPower"`
		Hull              int     `json:"hull"`
		Capacity          float64 `json:"capacity"`
		RepairFee         int64   `json:"repairFee"`
	} `json:"rover"`
	Settlement struct {
		MinDistance   int `json:"minDistance"`
		BorderRadius  int `json:"borderRadius"`
		WaterGrowth   int `json:"waterGrowth"`
		FertileGrowth int `json:"fertileGrowth"`
		MaxGrowth     int `json:"maxGrowth"`
	} `json:"settlement"`
	Colony struct {
		StartMorale       float64 `json:"startMorale"`
		MoraleFloor       float64 `json:"moraleFloor"`       // how far it falls by itself
		MoraleLossPerHour float64 `json:"moraleLossPerHour"` // on a planet with no comforts
		// MoraleKeptPerComfort is how much less is lost for each point of habitability.
		MoraleKeptPerComfort float64 `json:"moraleKeptPerComfort"`
		OutputAtZero         float64 `json:"outputAtZero"`
		OutputPerMorale      float64 `json:"outputPerMorale"`
		EventMinMinutes      int     `json:"eventMinMinutes"`
		EventMaxMinutes      int     `json:"eventMaxMinutes"`
		EventAnswerHours     float64 `json:"eventAnswerHours"`
		IgnoredMorale        float64 `json:"ignoredMorale"`
	} `json:"colony"`
	Vault struct {
		Width         int         `json:"width"`
		Height        int         `json:"height"`
		WallPercent   int         `json:"wallPercent"`
		Turns         int         `json:"turns"`
		EntryPower    int         `json:"entryPower"`
		FinalDoorCost int         `json:"finalDoorCost"`
		GuardSight    int         `json:"guardSight"`
		Loot          []LootRange `json:"loot"`
		CoreLoot      []LootRange `json:"coreLoot"`
		OuterLoot     []LootRange `json:"outerLoot"`
	} `json:"vault"`
	Terrain     []Terrain        `json:"terrain"`
	Regions     []RegionDef      `json:"regions"`
	RegionNames []string         `json:"regionNames"`
	Worlds      []WorldDef       `json:"worlds"`
	Traits      []TraitDef       `json:"traits"`
	Sites       []SiteDef        `json:"sites"`
	Events      []ColonyEventDef `json:"events"`
}

var (
	Planets       = mustLoad[PlanetData]("planets.json")
	TerrainByChar = index(Planets.Terrain, func(t Terrain) byte { return t.Char[0] })
	TerrainByID   = index(Planets.Terrain, func(t Terrain) string { return t.ID })
	Worlds        = index(Planets.Worlds, func(w WorldDef) string { return w.Name })
	Traits        = index(Planets.Traits, func(t TraitDef) string { return t.ID })
	Sites         = index(Planets.Sites, func(s SiteDef) string { return s.ID })
	ColonyEvents  = index(Planets.Events, func(e ColonyEventDef) string { return e.ID })
)

// SettlementCost is higher where building is hard, far from Cradle, and for each colony the pilot has.
func SettlementCost(buildPercent int, costMult float64, colonies int, distanceLY float64) int64 {
	c := Rules.Colony
	return int64(math.Round(float64(c.EvolveCredits) * float64(buildPercent) * costMult / 100 * math.Pow(c.FoundGrowth, float64(colonies)) * (1 + distanceLY/c.DistanceLY)))
}

func validatePlanets() error {
	d := Planets
	if d.Rules.SiteDays <= 0 || d.Rules.RegionWidth <= 0 || d.Rules.RegionHeight <= 0 || d.Rules.RareWorldOneIn <= 0 ||
		d.Rover.Power <= 0 || d.Rover.Capacity <= 0 || d.Vault.Turns <= 0 || d.Colony.EventMinMinutes <= 0 || d.Settlement.MinDistance <= 0 {
		return fmt.Errorf("planets.json is missing a rule")
	}
	if len(d.Rules.Sizes) == 0 || d.Rules.Sizes[len(d.Rules.Sizes)-1].MaxRadius < 99 {
		return fmt.Errorf("planet sizes must cover every radius")
	}
	for _, s := range d.Rules.Sizes {
		if s.Name == "" || s.Width <= 0 || s.Height <= 0 || s.Width%2 != 0 || s.Passes <= 0 || s.HexesPerSite <= 0 {
			return fmt.Errorf("planet size %q is incomplete", s.Name)
		}
	}
	if len(d.Regions) < 3 || len(d.RegionNames) < 18 {
		return fmt.Errorf("planets need more kinds of region, or more names for them")
	}
	for _, class := range []string{"Rocky Barren", "Silicate Rim", "Cryo-Crust", "Gas Dwarf", "Iron Core", "Tidal Arid", "Precursor World"} {
		if _, ok := Worlds[class]; !ok {
			return fmt.Errorf("world %q is missing", class)
		}
	}
	for _, w := range d.Worlds {
		total, buildable := 0, 0
		for _, s := range w.Shares {
			t, ok := TerrainByID[s.Terrain]
			if !ok {
				return fmt.Errorf("world %q has unknown terrain %q", w.Name, s.Terrain)
			}
			total += s.Share
			if t.Buildable {
				buildable += s.Share
			}
		}
		if total != 100 || buildable == 0 {
			return fmt.Errorf("world %q needs terrain adding up to 100, some of it buildable", w.Name)
		}
	}
	loot := func(list []LootRange) error {
		for _, l := range list {
			if _, ok := Resources[ResourceID(l.Item)]; !ok && l.Item != "primary" && l.Item != "secondary" {
				return fmt.Errorf("unknown loot %q", l.Item)
			}
			if l.Min < 0 || l.Max < l.Min {
				return fmt.Errorf("bad amounts for loot %q", l.Item)
			}
		}
		return nil
	}
	for _, list := range [][]LootRange{d.Vault.Loot, d.Vault.CoreLoot, d.Vault.OuterLoot} {
		if err := loot(list); err != nil {
			return err
		}
	}
	if _, ok := Traits["ruins"]; !ok {
		return fmt.Errorf("trait \"ruins\" is missing")
	}
	for _, s := range d.Sites {
		if _, ok := Traits[s.Trait]; s.Trait != "" && !ok {
			return fmt.Errorf("site %q needs unknown trait %q", s.ID, s.Trait)
		}
		for _, c := range s.Choices {
			if len(c.Outcomes) == 0 {
				return fmt.Errorf("site %q has a choice that leads nowhere", s.ID)
			}
			for _, o := range c.Outcomes {
				if err := loot(o.Loot); err != nil {
					return err
				}
			}
		}
	}
	for _, e := range d.Events {
		if _, ok := Traits[e.Trait]; e.Trait != "" && !ok {
			return fmt.Errorf("event %q needs unknown trait %q", e.ID, e.Trait)
		}
		if e.Safe < 0 || e.Safe >= len(e.Choices) || e.Choices[e.Safe].Credits != 0 || e.Choices[e.Safe].Ore != 0 {
			return fmt.Errorf("event %q needs a safe choice that costs nothing", e.ID)
		}
		for _, c := range e.Choices {
			if len(c.Outcomes) == 0 {
				return fmt.Errorf("event %q has a choice that leads nowhere", e.ID)
			}
			for _, o := range c.Outcomes {
				if err := loot(o.Loot); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// ---- What a player knows and has on the ground

// PlanetRecord keeps one char for each hex: bits for what is known, added to '0'.
type PlanetRecord struct {
	Known       string   `json:"known"`
	Epoch       int      `json:"epoch"`
	Passes      []string `json:"passes"` // "minerals:0" and so on, this epoch
	Used        []int    `json:"used"`   // hexes of sites already dealt with, this epoch
	TraitsKnown int      `json:"traitsKnown"`
}

type VaultGuard struct {
	Hex       int  `json:"hex"`
	Room      int  `json:"room"`
	GoingDown bool `json:"goingDown"`
	Disabled  bool `json:"disabled,omitempty"`
}

// VaultState is a puzzle in progress. Tiles: '#' wall, '.' floor, 'D' door, 'O' open door,
// 'c' power cell, 'X' core, 'E' entrance.
type VaultState struct {
	Width     int          `json:"width"`
	Height    int          `json:"height"`
	Tiles     string       `json:"tiles"`
	DoorCosts map[int]int  `json:"doorCosts"`
	Hex       int          `json:"hex"`
	Cells     int          `json:"cells"`
	TurnsLeft int          `json:"turnsLeft"`
	Guards    []VaultGuard `json:"guards"`
}

type Expedition struct {
	PlanetID string             `json:"planetId"`
	Landing  int                `json:"landing"`
	Hex      int                `json:"hex"`
	Power    int                `json:"power"`
	MaxPower int                `json:"maxPower"`
	Hull     int                `json:"hull"`
	Haul     map[ResourceID]int `json:"haul"`
	Site     *string            `json:"site"` // waiting for a choice
	Vault    *VaultState        `json:"vault"`
	Log      string             `json:"log"`

	// The rest is only for trips with a crew.
	Crew     []CrewMember       `json:"crew,omitempty"`
	MaxHull  int                `json:"maxHull,omitempty"`
	Capacity float64            `json:"capacity,omitempty"`
	Packed   map[string]int     `json:"packed,omitempty"`
	Items    map[string]int     `json:"items,omitempty"` // what is left, in uses for those that have them
	Camps    []int              `json:"camps,omitempty"`
	Stored   map[ResourceID]int `json:"stored,omitzero"` // at camps and the lander, and safe
	Goal     string             `json:"goal,omitempty"`
	Done     int                `json:"done,omitempty"` // towards the goal
	Dug      []int              `json:"dug,omitempty"`  // deposits drilled
	Flown    bool               `json:"flown,omitempty"`
	Trip     int                `json:"trip,omitempty"`
	Turn     int                `json:"turn,omitempty"` // counts what was left to luck
	Steps    int                `json:"steps,omitempty"`
	Under    *CaveState         `json:"under,omitempty"`
	Deep     string             `json:"deep,omitempty"`    // the kind of way down whose bottom they reached
	UntilMs  int64              `json:"untilMs,omitempty"` // how long they wait for a ship that has left

	// Only for a crew that a small ship from a hangar took down.
	Ship     int    `json:"ship,omitempty"`     // its ID
	Flying   string `json:"flying,omitempty"`   // FlyingDown or FlyingUp, or empty once it has landed
	Alone    bool   `json:"alone,omitempty"`    // they work by themselves
	Homeward bool   `json:"homeward,omitempty"` // and are on their way back to their ship
	Passed   []int  `json:"passed,omitempty"`   // places they left alone when they were by themselves
}

const (
	FlyingDown = "down"
	FlyingUp   = "up"
)

// ExpeditionView is an expedition as its player sees it: what is hidden underground is left out.
type ExpeditionView struct {
	Expedition
	Under     *CaveView `json:"under,omitempty"`
	WaitHours int       `json:"waitHours,omitempty"` // while the ship is away
}

type PlanetInfo struct {
	World        string       `json:"world"`
	Gravity      int          `json:"gravity"`
	Temperature  int          `json:"temperature"`
	Water        int          `json:"water"`
	Atmosphere   string       `json:"atmosphere"`
	Radiation    int          `json:"radiation"`
	Stability    int          `json:"stability"`
	Habitability int          `json:"habitability"`
	Traits       []string     `json:"traits"`
	HiddenTraits int          `json:"hiddenTraits"`
	Surveyed     bool         `json:"surveyed"`
	Towns        []TownLights `json:"towns,omitempty"` // whose lights everyone sees from orbit
	Kept         bool         `json:"kept,omitempty"`  // the rest of the land is for pilots without a colony, which this one has
}

// TownWorksView is what a colony run by NPCs builds this week. Left has no goods that it has enough of.
type TownWorksView struct {
	Name     string             `json:"name"`
	Left     map[ResourceID]int `json:"left,omitempty"`
	DaysLeft int                `json:"daysLeft"`
}

// SettledSystem is a colony run by NPCs, for the star map.
type SettledSystem struct {
	SystemID string       `json:"systemId"`
	Name     string       `json:"name"`
	Stage    int          `json:"stage"`
	Wants    []ResourceID `json:"wants,omitempty"` // for what it builds this week
}

type StageFounders struct {
	Stage int      `json:"stage"`
	Names []string `json:"names"`
}

type TownLights struct {
	Hex   int `json:"hex"`
	Stage int `json:"stage"`
	Look  int `json:"look,omitempty"` // how it is doing, see planet.Look
	// The grand project, which can be seen from orbit once it is finished.
	Project string `json:"project,omitempty"`
	// The kind of the monument that stands there, likewise.
	Monument string `json:"monument,omitempty"`
	// Only of colonies that no player owns.
	Name   string `json:"name,omitempty"`
	Owner  string `json:"owner,omitempty"`
	People int    `json:"people,omitempty"`
	Sells  bool   `json:"sells,omitempty"` // it sells supplies, and does not only buy them
	// Of those that pilots have brought supplies: days that each lasts, days supplied in this stage,
	// whether it has run out of land, and who brought most for each stage it reached.
	Stock    map[ResourceID]float64 `json:"stock,omitempty"`
	Supplied int                    `json:"supplied,omitempty"`
	Full     bool                   `json:"full,omitempty"`
	Founders []StageFounders        `json:"founders,omitempty"`
	Works    *TownWorksView         `json:"works,omitempty"` // what it builds this week
}

type Deposit struct {
	ResourceID ResourceID `json:"resourceId"`
	Size       int        `json:"size"` // 1..3
}

type SurfaceFeature struct {
	Deposit *Deposit `json:"deposit,omitempty"`
	Vent    bool     `json:"vent,omitempty"`
	Fertile bool     `json:"fertile,omitempty"`
	Site    string   `json:"site,omitempty"` // "signal" until explored
	Used    bool     `json:"used,omitempty"`
}

type SurfaceSettlement struct {
	Hex       int          `json:"hex"`
	Owner     string       `json:"owner"`
	Name      string       `json:"name,omitempty"` // of a colony that no player owns
	Stage     int          `json:"stage"`
	Look      int          `json:"look,omitempty"` // how it is doing, see planet.Look
	Buildings []Building   `json:"buildings,omitempty"`
	Roads     []int        `json:"roads,omitempty"`
	Project   *ProjectView `json:"project,omitempty"`
	Monument  *Monument    `json:"monument,omitempty"`
	Port      *PortView    `json:"port,omitempty"`
	Mine      bool         `json:"mine"`
}

// SurfaceView is one planet as one player knows it. Tiles: '?' unknown, L/H/W from a rough
// scan, otherwise a terrain char.
type SurfaceView struct {
	PlanetID    string                 `json:"planetId"`
	Width       int                    `json:"width"`
	Height      int                    `json:"height"`
	Known       string                 `json:"known"`
	Tiles       string                 `json:"tiles"`
	Features    map[int]SurfaceFeature `json:"features"`
	Passes      []string               `json:"passes"`
	Epoch       int                    `json:"epoch"`
	Settlements []SurfaceSettlement    `json:"settlements"`
	Ruins       []SurfaceRuin          `json:"ruins,omitempty"`
	NoWays      bool                   `json:"noWays,omitempty"`   // nothing to go down into, as on a gas dwarf
	Rev         int                    `json:"rev"`                // counts what was sent since the planet was opened
	Regions     []SurfaceRegion        `json:"regions,omitempty"`  // none before the first scan
	RegionOf    string                 `json:"regionOf,omitempty"` // a letter for each hex, from 'a'
}

// SurfaceRuin is what is left of a colony.
type SurfaceRuin struct {
	Hex       int          `json:"hex"`
	Days      int          `json:"days"` // since it was left
	Project   *ProjectView `json:"project,omitempty"`
	Monument  *Monument    `json:"monument,omitempty"`
	Port      *PortView    `json:"port,omitempty"`
	Buildings []Building   `json:"buildings,omitempty"`
	Roads     []int        `json:"roads,omitempty"`
	Claim     int          `json:"claim,omitempty"` // days in which only its former owner may settle here
	Mine      bool         `json:"mine,omitempty"`  // that is this player
}

type SurfaceRegion struct {
	Kind string `json:"kind"` // empty on planets too small to have regions
	Name string `json:"name"`
}

// SurfaceChange turns the SurfaceView before it, with one Rev less, into the next.
type SurfaceChange struct {
	PlanetID    string              `json:"planetId"`
	Rev         int                 `json:"rev"`
	Hexes       []SurfaceHex        `json:"hexes"`
	Passes      []string            `json:"passes"`
	Epoch       int                 `json:"epoch"`
	Settlements []SurfaceSettlement `json:"settlements"`
	Ruins       []SurfaceRuin       `json:"ruins,omitempty"`
	Regions     []SurfaceRegion     `json:"regions,omitempty"` // after the first scan
	RegionOf    string              `json:"regionOf,omitempty"`
}

type SurfaceHex struct {
	Hex     int             `json:"hex"`
	Known   string          `json:"known"`
	Tile    string          `json:"tile"`
	Feature *SurfaceFeature `json:"feature,omitempty"` // none if left out
}
