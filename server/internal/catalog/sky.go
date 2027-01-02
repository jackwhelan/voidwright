package catalog

import (
	"fmt"
	"slices"
)

// What happens to the whole galaxy, one thing at a time: a comet or a supernova. Players change the sky
// with them for good. docs/plans/people-and-events.md

type SkyKind string

const (
	SkyComet SkyKind = "comet"
	SkyNova  SkyKind = "nova"
)

// SkyPhase is how far an event is.
type SkyPhase string

const (
	SkyShell SkyPhase = "shell" // the comet is whole
	SkyHeart SkyPhase = "heart" // it broke open
	SkySwell SkyPhase = "swell" // the star grows
	SkyLight SkyPhase = "light" // it has burst
)

// What an event leaves in the galaxy, on top of what the seed puts there. A black hole and a nebula work like those
// of the seed.
const (
	SkyIce    = "ice"
	SkyHole   = "black_hole"
	SkyNebula = "nebula"
	SkyColony = "colony"
	SkyStar   = "new_star" // what was a nebula or black hole from an event
)

type SkyChange struct {
	SystemID string  `json:"systemId"`
	Kind     string  `json:"kind"`
	Name     string  `json:"name"`
	RadiusLY float64 `json:"radiusLY,omitempty"`
	People   int     `json:"people,omitempty"`
	AtMs     int64   `json:"atMs"`
	UntilMs  int64   `json:"untilMs,omitempty"` // when a nebula or black hole changes back into a star
	Was      string  `json:"was,omitempty"`     // of a new star, its kind before
	Warned   bool    `json:"warned,omitempty"`
}

// SkyEnd is how an event ended.
type SkyEnd string

const (
	SkyBroken   SkyEnd = "broken"   // the comet's heart lay open
	SkyAway     SkyEnd = "away"     // it left whole
	SkySaved    SkyEnd = "saved"    // a nebula and a colony
	SkySeen     SkyEnd = "seen"     // a black hole, as pilots measured the star
	SkyQuiet    SkyEnd = "quiet"    // nobody came
	SkyGathered SkyEnd = "gathered" // much later, its nebula became a star again
	SkyFaded    SkyEnd = "faded"    // or its black hole did
)

// ChronicleLine is an event that is over, in the history of the galaxy.
type ChronicleLine struct {
	AtMs     int64    `json:"atMs"`
	Kind     SkyKind  `json:"kind"`
	Name     string   `json:"name"`
	SystemID string   `json:"systemId"`
	End      SkyEnd   `json:"end"`
	By       []string `json:"by,omitempty"` // those who did most
	Pilots   int      `json:"pilots"`       // all of them
	Colony   string   `json:"colony,omitempty"`
}

// SkyRisk is a place of a pilot that a star would reach when it bursts, or is born again.
type SkyRisk struct {
	StarID   string  `json:"starId"`
	Cause    string  `json:"cause"` // what is there now: star, nebula or black_hole
	InSec    int64   `json:"inSec"` // until then, in whole minutes until the last two
	ID       string  `json:"id"`
	Cost     int64   `json:"cost"` // of its shield
	Shielded bool    `json:"shielded"`
	Name     string  `json:"name"`
	SystemID string  `json:"systemId"`
	LY       float64 `json:"ly"`
	Kind     string  `json:"kind"` // outpost, colony or station
}

// SkyEvent is what happens now, as one pilot sees it.
type SkyEvent struct {
	ID       string   `json:"id"`
	Kind     SkyKind  `json:"kind"`
	Name     string   `json:"name"`
	Phase    SkyPhase `json:"phase"`
	SystemID string   `json:"systemId"`
	Path     []string `json:"path,omitempty"` // of the comet
	Stop     int      `json:"stop"`           // where on it, from 0
	Inward   bool     `json:"inward"`         // the comet comes from deep space, so its stops count from the far end
	NextSec  int64    `json:"nextSec"`        // until it moves on, or the star bursts, or this phase ends, in whole minutes until the last two
	EndsSec  int64    `json:"endsSec"`
	X        float64  `json:"x"` // of the comet or the camp in its system
	Y        float64  `json:"y"`
	Back     bool     `json:"back,omitempty"` // the comet was here before
	Done     float64  `json:"done"`           // share of the shell that is gone
	Need     float64  `json:"need"`           // minutes of work, for all pilots together
	Part     float64  `json:"part"`           // of this pilot, of Sky.FullPart
	Half     bool     `json:"half"`           // they have what half a part earns
	Paid     bool     `json:"paid"`           // they have their reward
	Pilots   int      `json:"pilots"`         // who took part
	Seen     bool     `json:"seen"`           // they have opened the page
	// Of a supernova:
	People   int     `json:"people"`   // still at the camp
	Saved    float64 `json:"saved"`    // points for the people, and for the measurements
	Measured float64 `json:"measured"` // of all pilots
	Helped   float64 `json:"helped"`   // points of this pilot for the people
	Probes   []int   `json:"probes"`   // rings they have measured
	Probing  float64 `json:"probing"`  // seconds until the probe is out, or 0
	Left     SkyEnd  `json:"left,omitempty"`
	Colony   string  `json:"colony,omitempty"`
}

type SkyView struct {
	Event     *SkyEvent       `json:"event"`
	Changes   []SkyChange     `json:"changes"`
	AtRisk    []SkyRisk       `json:"atRisk"` // of this pilot, the soonest first
	Chronicle []ChronicleLine `json:"chronicle"`
}

type SkyIceDef struct {
	Ore    ResourceID `json:"ore"`
	Least  int        `json:"least"`
	Most   int        `json:"most"`
	Weight float64    `json:"weight"`
}

type skyRules struct {
	FirstDays    float64    `json:"firstDays"`    // until the first event of a world
	QuietDays    [2]float64 `json:"quietDays"`    // between two events
	ActiveDays   float64    `json:"activeDays"`   // a pilot who played within these counts towards how much is needed
	RemnantDays  [2]float64 `json:"remnantDays"`  // how long a nebula or black hole from an event lasts
	TurnWarnDays float64    `json:"turnWarnDays"` // before one changes back
	FullPart     float64    `json:"fullPart"`     // minutes, or points, for the whole reward
	Credits      int64      `json:"credits"`      // for a full part, and half of it for half
	UseRange     float64    `json:"useRange"`
	Comet        struct {
		Person     string       `json:"person"` // who tells pilots of it
		StopHours  float64      `json:"stopHours"`
		HeartHours float64      `json:"heartHours"`
		StopsLY    [][2]float64 `json:"stopsLY"`    // from Cradle
		StopHazard []int        `json:"stopHazard"` // the most hazard each stop may have
		DeepShare  float64      `json:"deepShare"`  // of the comets that start far out and come inwards
		Turn       float64      `json:"turn"`       // how far its path may bend
		ReturnDays float64      `json:"returnDays"` // the least until one that nobody opened is the next event
		ShellMin   float64      `json:"shellMin"`   // of work for one pilot
		PilotMin   float64      `json:"pilotMin"`   // more for each further one
		MostMin    float64      `json:"mostMin"`
		GunShare   float64      `json:"gunShare"` // worth of a second of fire, as guns have to cool
		KillMin    float64      `json:"killMin"`  // worth of a drone
		Radius     float64      `json:"radius"`
		Ice        struct {
			Pieces  int         `json:"pieces"`
			BackSec float64     `json:"backSec"`
			Near    float64     `json:"near"`
			Far     float64     `json:"far"`
			Goods   []SkyIceDef `json:"goods"`
		} `json:"ice"`
		Hive struct {
			FromStop int     `json:"fromStop"` // from 1, outwards
			FirstSec float64 `json:"firstSec"`
			EverySec float64 `json:"everySec"`
			Distance float64 `json:"distance"`
		} `json:"hive"`
		Hearts []struct {
			Ore   ResourceID `json:"ore"`
			Units int        `json:"units"`
		} `json:"hearts"` // by stop, outwards
		Data  int `json:"data"`
		Field struct {
			Share  float64            `json:"share"` // more of each ore than the belt had
			Least  map[ResourceID]int `json:"least"`
			Pieces int                `json:"pieces"` // of each
		} `json:"field"`
		Names []string `json:"names"`
	} `json:"comet"`
	Nova struct {
		Person    string     `json:"person"`
		SwellDays float64    `json:"swellDays"`
		LightDays float64    `json:"lightDays"`
		LightLY   float64    `json:"lightLY"` // from where its light is seen
		SiteLY    [2]float64 `json:"siteLY"`
		Blast     struct {   // of a star, on places nobody shielded
			ReachLY       float64 `json:"reachLY"`
			NearShare     float64 `json:"nearShare"` // how often it is a star near somebody's place, if there is one
			StationSlower int     `json:"stationSlower"`
			RepairHours   float64 `json:"repairHours"`
			// What a shield costs, as a share of what the place cost.
			PriceShare float64 `json:"priceShare"`
			PriceLeast float64 `json:"priceLeast"`
			PriceMost  float64 `json:"priceMost"`
		} `json:"blast"`
		WarnSec      float64                `json:"warnSec"`
		HullLoss     float64                `json:"hullLoss"`
		HullLeast    float64                `json:"hullLeast"`
		People       int                    `json:"people"`
		PilotPeople  int                    `json:"pilotPeople"` // more for each further pilot
		MostPeople   int                    `json:"mostPeople"`
		PersonPoints float64                `json:"personPoints"`
		PersonVolume float64                `json:"personVolume"`
		Supplies     map[ResourceID]float64 `json:"supplies"` // people that one unit helps
		ProbePoints  float64                `json:"probePoints"`
		ProbeSec     float64                `json:"probeSec"`
		Rings        []struct {
			Name string  `json:"name"`
			From float64 `json:"from"`
			To   float64 `json:"to"`
		} `json:"rings"`
		HeatWithin   float64    `json:"heatWithin"`
		HeatShare    float64    `json:"heatShare"` // of hull and shield, each second
		WardHeat     float64    `json:"wardHeat"`  // what a ward lets through
		NebulaLY     float64    `json:"nebulaLY"`
		ColonyLY     [2]float64 `json:"colonyLY"`
		ColonyPeople [2]int     `json:"colonyPeople"`
		Data         int        `json:"data"`
	} `json:"nova"`
	Chronicle int `json:"chronicle"` // lines that are kept
}

// Sky holds sky.json.
var Sky = mustLoad[skyRules]("sky.json")

func validateSky() error {
	s := &Sky
	if err := requireNonZero(s); err != nil {
		return err
	}
	c, n := &s.Comet, &s.Nova
	for _, who := range []string{c.Person, n.Person} {
		if _, ok := PeopleByID[who]; !ok {
			return fmt.Errorf("nobody called %q tells of it", who)
		}
	}
	if s.TurnWarnDays <= 0 || s.RemnantDays[0] < 30+s.TurnWarnDays || s.RemnantDays[1] < s.RemnantDays[0] {
		return fmt.Errorf("what events leave must last for more than a month")
	}
	if s.QuietDays[0] < 7 || s.QuietDays[1] < s.QuietDays[0] {
		return fmt.Errorf("there must be a quiet week between two events")
	}
	if len(c.StopsLY) != len(c.Hearts) || len(c.StopHazard) != len(c.Hearts) || len(c.Names) == 0 || len(c.Ice.Goods) == 0 || c.StopsLY[0][1] > 60 || c.Hive.FromStop < 2 || c.DeepShare < 0 || c.DeepShare > 1 {
		return fmt.Errorf("the comet needs a heart for each stop, and one near Cradle without the Hive")
	}
	for _, h := range c.Hearts {
		if !Resources[h.Ore].Hidden || h.Units < 1 {
			return fmt.Errorf("a comet's heart needs a very rare ore, not %q", h.Ore)
		}
	}
	for _, g := range c.Ice.Goods {
		if Resources[g.Ore].Group != "ore" || g.Least < 1 || g.Most < g.Least || g.Weight <= 0 {
			return fmt.Errorf("a comet has bad ice %q", g.Ore)
		}
	}
	for id, units := range c.Field.Least {
		if Resources[id].Group != "ore" || units < 1 {
			return fmt.Errorf("a field of ice has bad ore %q", id)
		}
	}
	for id, worth := range n.Supplies {
		if _, ok := Resources[id]; !ok || worth <= 0 {
			return fmt.Errorf("settlers can't use %q", id)
		}
	}
	if len(n.Rings) == 0 || slices.ContainsFunc(n.Rings, func(r struct {
		Name string  `json:"name"`
		From float64 `json:"from"`
		To   float64 `json:"to"`
	}) bool {
		return r.Name == "" || r.To <= r.From
	}) || float64(len(n.Rings))*n.ProbePoints < s.FullPart || n.Blast.ReachLY <= 0 || n.Blast.PriceShare <= 0 || n.Blast.PriceLeast > n.Blast.PriceMost || n.SiteLY[0] < 60 || n.Blast.StationSlower >= 100 || n.HullLoss >= 1 || n.HeatShare >= 0.1 {
		return fmt.Errorf("the supernova's rings must be worth a full part, and its nebula must touch nobody")
	}
	return nil
}
