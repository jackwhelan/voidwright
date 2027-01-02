package catalog

import (
	"fmt"
	"slices"
)

// Expeditions with a crew: who goes, what they pack, and the places only they can deal with.

const (
	RoleGeologist = "geologist"
	RoleEngineer  = "engineer"
	RoleMedic     = "medic"
	RoleGuard     = "guard"
	RolePilot     = "pilot"

	ItemCamp    = "camp"
	ItemDrill   = "drill"
	ItemClimb   = "climbing"
	ItemMedkit  = "medkit"
	ItemFlares  = "flares"
	ItemScanner = "scanner"

	GoalSites = "sites"
	GoalUnder = "under"
	GoalFar   = "far"
	GoalOre   = "ore"

	FindMimic = "f_mimic"
	WayHall   = "way_hall"
)

type CrewRole struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Text string `json:"text"`
	Says string `json:"says"` // when their skill counts
}

// CrewHabit is a small strength or weakness that comes with a person.
type CrewHabit struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Text     string `json:"text"`
	Power    int    `json:"power"`
	Camp     int    `json:"camp"` // more power from each camp
	Air      int    `json:"air"`
	Capacity int    `json:"capacity"`
	Rest     int    `json:"rest"` // hours
	Odds     int    `json:"odds"`
	Data     int    `json:"data"` // with each goal
}

type CrewItem struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Text     string `json:"text"`
	Slots    int    `json:"slots"`
	Credits  int64  `json:"credits"`
	Most     int    `json:"most"`
	Uses     int    `json:"uses"`  // in one trip; 0 if it works by itself, or as often as wanted
	Spent    bool   `json:"spent"` // what was used is gone, the rest comes home
	Power    int    `json:"power"`
	Capacity int    `json:"capacity"`
	Air      int    `json:"air"`
}

type CrewGoal struct {
	ID   string   `json:"id"`
	Name string   `json:"name"`
	Text string   `json:"text"`
	Need int      `json:"need"`
	Data int      `json:"data"` // Survey Data for reaching it
	Pack []string `json:"pack"` // what suits it, the most useful first
}

type CrewOutcome struct {
	Text   string      `json:"text"`
	Loot   []LootRange `json:"loot"`
	Damage int         `json:"damage"`
	Power  int         `json:"power"`
	Heal   bool        `json:"heal"` // one injury
}

// CrewChoice goes well at Odds percent, and better with somebody of its role. Only a dangerous one
// can injure anybody.
type CrewChoice struct {
	Label  string       `json:"label"`
	Role   string       `json:"role"`
	Power  int          `json:"power"` // air, underground
	Odds   int          `json:"odds"`
	Danger bool         `json:"danger"`
	Good   CrewOutcome  `json:"good"`
	Bad    *CrewOutcome `json:"bad"`
}

// CrewPlace is a place only a crew can deal with: a site, an evening at camp, or a find underground.
type CrewPlace struct {
	ID      string       `json:"id"`
	Name    string       `json:"name"`
	Text    string       `json:"text"`
	Weight  int          `json:"weight"`
	On      string       `json:"on"`    // the terrain it can be on; any solid ground if empty
	Trait   string       `json:"trait"` // only on planets with it
	Near    string       `json:"near"`  // or also in this kind of region
	Life    bool         `json:"life"`  // only where something lives
	Leads   string       `json:"leads"` // what kind of way down it is
	Under   []string     `json:"under"` // for finds, the kinds of way down
	Choices []CrewChoice `json:"choices"`
}

// UnderDef is a kind of way down.
type UnderDef struct {
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	Text      string      `json:"text"`
	Levels    [2]int      `json:"levels"`
	Rocks     int         `json:"rocks"` // percent of the floor
	Finds     int         `json:"finds"` // on the first level, and one more on each below
	Mimics    int         `json:"mimics"`
	Slow      int         `json:"slow"` // percent of the floor that costs more air
	SlowName  string      `json:"slowName"`
	Creatures int         `json:"creatures"` // on the first level, and one more on each below
	Creature  string      `json:"creature"`
	Air       int         `json:"air"` // pockets of it on each level
	Cells     int         `json:"cells"`
	Core      []LootRange `json:"core"` // at the very end
	CoreText  string      `json:"coreText"`
}

type ExpeditionData struct {
	Rules struct {
		Size             int     `json:"size"`
		Roster           int     `json:"roster"`
		Slots            int     `json:"slots"`
		Power            int     `json:"power"`
		Hull             int     `json:"hull"`
		Capacity         float64 `json:"capacity"`
		Camps            int     `json:"camps"`
		HireCredits      int64   `json:"hireCredits"`
		Candidates       int     `json:"candidates"`
		RestHours        int     `json:"restHours"`
		HurtDays         int     `json:"hurtDays"`
		ClinicHurtDays   int     `json:"clinicHurtDays"`
		SkillTrips       []int   `json:"skillTrips"` // trips to reach skill 2, 3
		WaitDays         int     `json:"waitDays"`
		RescueCredits    int64   `json:"rescueCredits"`
		SupplyPrice      float64 `json:"supplyPrice"` // times their value, for supplies the pilot lacks
		CampPower        int     `json:"campPower"`
		CampEventPercent int     `json:"campEventPercent"`
		RoleOdds         int     `json:"roleOdds"`
		SkillOdds        int     `json:"skillOdds"`
		GuardOdds        int     `json:"guardOdds"`
		MostOdds         int     `json:"mostOdds"`
		EngineerSaves    int     `json:"engineerSaves"`
		GeologistPercent int     `json:"geologistPercent"`
		HurtPercent      int     `json:"hurtPercent"`  // how often a dangerous choice that goes wrong hurts somebody
		OreWorth         float64 `json:"oreWorth"`     // ore worth more a unit than this turns up in smaller amounts
		MedicPercent     int     `json:"medicPercent"` // of injuries that still happen
		Death            int     `json:"death"`        // percent of injuries
		DeathSafe        int     `json:"deathSafe"`
		DeathHurt        int     `json:"deathHurt"`
		DrillPower       int     `json:"drillPower"`
		DrillMin         int     `json:"drillMin"`
		DrillMax         int     `json:"drillMax"`
		ScanRadius       int     `json:"scanRadius"`
		ClimbCost        int     `json:"climbCost"`
		LeastSites       int     `json:"leastSites"`
		HexesPerSite     float64 `json:"hexesPerSite"` // times those for a rover's sites
		WayPercent       int     `json:"wayPercent"`   // of these sites that are ways down
		EntryPower       int     `json:"entryPower"`
	} `json:"rules"`
	Boat struct {
		WorkSec     float64 `json:"workSec"`     // between two things that a crew by itself does
		HoldPerSlot float64 `json:"holdPerSlot"` // m³ of a ship's hold for one more slot of equipment
		MostSlots   int     `json:"mostSlots"`
		Reserve     int     `json:"reserve"` // power they keep for ground that is worse than it looked
		SiteWorth   float64 `json:"siteWorth"`
		OreWorth    float64 `json:"oreWorth"`
		HexWorth    float64 `json:"hexWorth"`
		GoalWorth   float64 `json:"goalWorth"` // times as much for what their goal asks
	} `json:"boat"`
	Cave struct {
		Width      int `json:"width"`
		Height     int `json:"height"`
		Air        int `json:"air"`
		SlowCost   int `json:"slowCost"`
		AirPocket  int `json:"airPocket"`
		Strike     int `json:"strike"` // air lost to a creature
		Sight      int `json:"sight"`
		DriveOff   int `json:"driveOff"`  // air to chase a creature away; half with a Guard
		ForceDoor  int `json:"forceDoor"` // air an Engineer needs for a door
		FindGrowth int `json:"findGrowth"`
		DamageAir  int `json:"damageAir"` // what a point of damage costs down there
	} `json:"cave"`
	Roles  []CrewRole  `json:"roles"`
	Habits []CrewHabit `json:"habits"`
	Names  struct {
		First []string `json:"first"`
		Last  []string `json:"last"`
	} `json:"names"`
	Items []CrewItem            `json:"items"`
	Goals []CrewGoal            `json:"goals"`
	Sites []CrewPlace           `json:"sites"`
	Extra map[string]CrewChoice `json:"extra"` // what a crew can also do at a rover's site
	Camp  []CrewPlace           `json:"camp"`
	Finds []CrewPlace           `json:"finds"`
	Under []UnderDef            `json:"under"`
}

var (
	Expeditions = mustLoad[ExpeditionData]("expeditions.json")
	CrewRoles   = index(Expeditions.Roles, func(r CrewRole) string { return r.ID })
	CrewHabits  = index(Expeditions.Habits, func(h CrewHabit) string { return h.ID })
	CrewItems   = index(Expeditions.Items, func(i CrewItem) string { return i.ID })
	CrewGoals   = index(Expeditions.Goals, func(g CrewGoal) string { return g.ID })
	UnderKinds  = index(Expeditions.Under, func(u UnderDef) string { return u.ID })
	CrewPlaces  = index(slices.Concat(Expeditions.Sites, Expeditions.Camp, Expeditions.Finds), func(p CrewPlace) string { return p.ID })
)

func validateExpeditions() error {
	d := Expeditions
	if err := requireNonZero(d.Rules); err != nil {
		return err
	}
	if err := requireNonZero(d.Boat); err != nil {
		return err
	}
	if err := requireNonZero(d.Cave); err != nil {
		return err
	}
	for _, id := range []string{RoleGeologist, RoleEngineer, RoleMedic, RoleGuard, RolePilot} {
		if CrewRoles[id].Name == "" {
			return fmt.Errorf("crew role %q is missing", id)
		}
	}
	for _, id := range []string{ItemCamp, ItemDrill, ItemClimb, ItemMedkit, ItemFlares, ItemScanner} {
		if CrewItems[id].Slots <= 0 {
			return fmt.Errorf("crew item %q is missing", id)
		}
	}
	if len(d.Rules.SkillTrips) == 0 || len(d.Roles) < d.Rules.Candidates || len(d.Names.First) == 0 || len(d.Names.Last) == 0 || len(d.Habits) == 0 {
		return fmt.Errorf("crew need skills, names and habits")
	}
	for _, i := range d.Items {
		if i.Credits <= 0 || i.Most <= 0 || i.Slots <= 0 || i.Spent && i.Uses <= 0 {
			return fmt.Errorf("crew item %q is incomplete", i.ID)
		}
	}
	for _, id := range []string{GoalSites, GoalUnder, GoalFar, GoalOre} {
		g := CrewGoals[id]
		if g.Need <= 0 || g.Data <= 0 {
			return fmt.Errorf("crew goal %q is incomplete", id)
		}
		for _, item := range g.Pack {
			if _, ok := CrewItems[item]; !ok {
				return fmt.Errorf("crew goal %q packs unknown item %q", id, item)
			}
		}
	}
	loot := func(where string, list []LootRange) error {
		for _, l := range list {
			if _, ok := Resources[ResourceID(l.Item)]; !ok && l.Item != "primary" && l.Item != "secondary" || l.Min <= 0 || l.Max < l.Min {
				return fmt.Errorf("%s has bad loot %q", where, l.Item)
			}
		}
		return nil
	}
	choice := func(where string, c CrewChoice) error {
		if _, ok := CrewRoles[c.Role]; c.Role != "" && !ok {
			return fmt.Errorf("%s needs unknown role %q", where, c.Role)
		}
		if c.Label == "" || c.Odds <= 0 || c.Odds > 100 || (c.Odds < 100) != (c.Bad != nil) || c.Danger && c.Bad == nil {
			return fmt.Errorf("%s has a choice without odds or without what goes wrong", where)
		}
		if err := loot(where, c.Good.Loot); err != nil || c.Bad == nil {
			return err
		}
		return loot(where, c.Bad.Loot)
	}
	for id, c := range d.Extra {
		if _, ok := Sites[id]; !ok {
			return fmt.Errorf("a crew choice is for unknown site %q", id)
		}
		if err := choice(id, c); err != nil {
			return err
		}
	}
	for _, p := range slices.Concat(d.Sites, d.Camp, d.Finds) {
		if _, taken := Sites[p.ID]; taken || p.Name == "" {
			return fmt.Errorf("place %q needs a name, and an id of its own", p.ID)
		}
		if _, ok := UnderKinds[p.Leads]; p.Leads != "" && !ok {
			return fmt.Errorf("place %q leads to unknown %q", p.ID, p.Leads)
		}
		if _, ok := Traits[p.Trait]; p.Trait != "" && !ok {
			return fmt.Errorf("place %q needs unknown trait %q", p.ID, p.Trait)
		}
		for _, c := range p.Choices {
			if err := choice(p.ID, c); err != nil {
				return err
			}
		}
		if (p.Leads == "") != (len(p.Choices) > 0) {
			return fmt.Errorf("place %q needs either choices or a way down", p.ID)
		}
	}
	for _, u := range d.Under {
		if u.Levels[0] < 1 || u.Levels[1] < u.Levels[0] {
			return fmt.Errorf("way down %q needs levels", u.ID)
		}
		if err := loot(u.ID, u.Core); err != nil {
			return err
		}
		if !slices.ContainsFunc(d.Finds, func(p CrewPlace) bool { return slices.Contains(p.Under, u.ID) }) {
			return fmt.Errorf("way down %q has nothing in it", u.ID)
		}
	}
	return nil
}

// ---- What a player has

// CrewMember is somebody on a pilot's roster. Times are in milliseconds since 1970.
type CrewMember struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Role    string `json:"role"`
	Habit   string `json:"habit"`
	Face    uint32 `json:"face"`
	Trips   int    `json:"trips"`
	Skill   int    `json:"skill"`          // 1 to 3
	Hurt    bool   `json:"hurt,omitempty"` // on this trip, or resting because of it
	ReadyMs int64  `json:"readyMs,omitempty"`

	// Their life, see lives.go.
	More     []string     `json:"more,omitempty"` // further habits
	Friends  []CrewFriend `json:"friends,omitempty"`
	Log      []CrewLine   `json:"log,omitempty"`
	Wish     string       `json:"wish,omitempty"`
	WishAt   string       `json:"wishAt,omitempty"` // the system they come from, for WishHome
	WishHome string       `json:"wishHome,omitempty"`
	WishDone bool         `json:"wishDone,omitempty"`
	Mourns   bool         `json:"mourns,omitempty"`   // and rests longer once home
	AskTrips int          `json:"askTrips,omitempty"` // from how many trips on they ask to settle again
}

// CrewState is everything of a pilot's crew that outlasts a trip.
type CrewState struct {
	Members  []CrewMember   `json:"members,omitempty"`
	Hired    []int          `json:"hired,omitempty"` // of the people on offer today
	Gear     map[string]int `json:"gear,omitempty"`
	Trip     int            `json:"trip,omitempty"` // how many there have been
	Last     *CrewPack      `json:"last,omitempty"`
	Memorial []string       `json:"memorial,omitempty"`
}

// CrewPack is who and what went on a trip, so that the next can be packed the same way.
type CrewPack struct {
	Crew  []int          `json:"crew"`
	Items map[string]int `json:"items"`
	Goal  string         `json:"goal"`
	Boat  int            `json:"boat,omitempty"` // the ship from the hangar that takes them
}

// CrewBoat is a ship in the hangar that can take a crew down.
type CrewBoat struct {
	ShipID int     `json:"shipId"`
	Slots  int     `json:"slots"` // for equipment
	Speed  float64 `json:"speed"`
}

// CrewView is what the client shows of it.
type CrewView struct {
	Members    []CrewMemberView `json:"members"`
	Candidates []CrewMember     `json:"candidates"`
	Roster     int              `json:"roster"`
	Slots      int              `json:"slots"`
	Camps      int              `json:"camps"`
	Gear       map[string]int   `json:"gear"`
	Last       *CrewPack        `json:"last"`
	Memorial   []string         `json:"memorial"`
	Boats      []CrewBoat       `json:"boats,omitempty"` // on a ship that can send them
}

type CrewMemberView struct {
	CrewMember
	RestMin int  `json:"restMin"` // minutes until they can go again
	Out     bool `json:"out"`
}

// ---- A trip

// CaveCreature walks around underground, one room at a time.
type CaveCreature struct {
	Hex  int  `json:"hex"`
	Gone bool `json:"gone,omitempty"`
}

// CaveLevel has tiles '#' rock, '.' floor, '~' slow ground, 'E' the way up, '>' the way down,
// 'f' a find, 'm' a creature that looks like one, 'a' air, 'c' power cell, 'D' door, 'O' open door
// and 'X' core.
type CaveLevel struct {
	Tiles     string         `json:"tiles"`
	Seen      int            `json:"seen"` // a bit for each room
	Creatures []CaveCreature `json:"creatures"`
}

type CaveState struct {
	Kind   string      `json:"kind"`
	Levels []CaveLevel `json:"levels"`
	Level  int         `json:"level"` // from 0
	Hex    int         `json:"hex"`
	Air    int         `json:"air"`
	MaxAir int         `json:"maxAir"`
	Cells  int         `json:"cells"`
	Turn   int         `json:"turn"`
}

// CaveView is the level the crew is on, as far as they have seen it. '?' is what they have not.
type CaveView struct {
	Kind      string `json:"kind"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Tiles     string `json:"tiles"`
	Level     int    `json:"level"`
	Levels    int    `json:"levels"`
	Hex       int    `json:"hex"`
	Air       int    `json:"air"`
	MaxAir    int    `json:"maxAir"`
	Cells     int    `json:"cells"`
	WayOut    int    `json:"wayOut"` // the air it takes to get back to the surface
	Creatures []int  `json:"creatures"`
	Moving    bool   `json:"moving"` // the creatures move after the next step
}
