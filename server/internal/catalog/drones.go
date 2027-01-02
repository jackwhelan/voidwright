package catalog

import (
	"fmt"
	"math"
	"slices"
)

// DroneMove is how a drone flies while it hunts a player.
type DroneMove string

const (
	MoveCircle   DroneMove = "circle"   // keeps its distance and weaves
	MoveSurround DroneMove = "surround" // takes its own place around the player
	MoveSupport  DroneMove = "support"  // hides behind a Warden, or keeps its distance
	MoveCircuit  DroneMove = "circuit"  // runs in a circle around the place it guards
)

// ShotMine is the kind of a mine, which is sent as a projectile that does not move.
const ShotMine WeaponType = "mine"

type DroneDef struct {
	Variant      string    `json:"variant"`
	Class        string    `json:"class"` // parts of a stronghold have none
	Name         string    `json:"name"`
	Label        string    `json:"label"`
	Tip          string    `json:"tip"`
	Fixed        bool      `json:"fixed"` // part of a stronghold, which cannot move
	Hull         float64   `json:"hull"`
	Shield       float64   `json:"shield"`
	ShieldRegen  float64   `json:"shieldRegen"`
	Armour       float64   `json:"armour"` // share of hull damage kept out, unless the weapon pierces it
	Radius       float64   `json:"radius"`
	Speed        float64   `json:"speed"`
	AggroRange   float64   `json:"aggroRange"`
	Move         DroneMove `json:"move"`
	Standoff     float64   `json:"standoff"` // distance kept from the player, or from the guarded place on a circuit
	DPS          float64   `json:"dps"`
	FireInterval float64   `json:"fireInterval"`
	ShotSpeed    float64   `json:"shotSpeed"`
	WeaponRange  float64   `json:"weaponRange"`
	Beam         *struct {
		ChargeSec   float64 `json:"chargeSec"`
		LockSec     float64 `json:"lockSec"` // it follows its target until this long before it fires
		CooldownSec float64 `json:"cooldownSec"`
		Damage      float64 `json:"damage"`
		Length      float64 `json:"length"`
		Width       float64 `json:"width"`
	} `json:"beam"`
	Ward *struct {
		Radius float64 `json:"radius"`
		Share  float64 `json:"share"` // of the damage to other drones, kept out while its shield holds
	} `json:"ward"`
	Hold *struct {
		Radius float64 `json:"radius"` // nobody can jump or dock inside it
		Behind float64 `json:"behind"` // how far it stays behind the strongest drone of its group
	} `json:"hold"`
	Repair *struct {
		Range      float64 `json:"range"`
		HullPerSec float64 `json:"hullPerSec"`
	} `json:"repair"`
	Mines *struct {
		EverySec float64 `json:"everySec"`
		ArmSec   float64 `json:"armSec"`
		LifeSec  float64 `json:"lifeSec"`
		Radius   float64 `json:"radius"`
		Damage   float64 `json:"damage"`
	} `json:"mines"`
	PointDefence *struct {
		Range    float64 `json:"range"`
		EverySec float64 `json:"everySec"` // to shoot down one missile
	} `json:"pointDefence"`
	Data int `json:"data"` // combat data in its wreck
	Loot []struct {
		ID  ResourceID `json:"id"`
		Min int        `json:"min"`
		Max int        `json:"max"`
	} `json:"loot"`
	// What may be hidden in its wreck. Its class says how often there is one of each tier, and the weight counts within a tier.
	Parts []DronePart `json:"parts"`
}

// DronePart is what may be hidden in a wreck.
type DronePart struct {
	ID     ResourceID `json:"id"`
	Weight int        `json:"weight"`
}

// DroneGroup is a set of drones that guard one place together.
type DroneGroup struct {
	Hazard int      `json:"hazard"`
	Weight int      `json:"weight"`
	Drones []string `json:"drones"`
}

// PartTiers are the kinds of parts in wrecks: one to build with, then modules of tier I to IV.
const PartTiers = 5

// DroneClass says how likely there is a part of each tier in the wreck of a Hive ship.
type DroneClass struct {
	ID     string             `json:"id"`
	Name   string             `json:"name"`
	Chance [PartTiers]float64 `json:"chance"`
}

// Any is how likely there is a part of any tier.
func (c DroneClass) Any() float64 {
	sum := 0.0
	for _, p := range c.Chance {
		sum += p
	}
	return math.Round(sum*1e6) / 1e6
}

// PartTier is the tier of the module in a crate, or 0 for a part to build with.
func PartTier(id ResourceID) int { return Modules[Resources[id].Unpacks].Tier }

type salvageRules struct {
	DataSec   float64 `json:"dataSec"`   // beside a wreck, until its second lot of Combat Data
	DataShare float64 `json:"dataShare"` // of what it had, for that
	PartSec   float64 `json:"partSec"`   // until the wreck is searched
	FadeSec   float64 `json:"fadeSec"`   // an empty wreck that nobody searched goes after this
}

type droneData struct {
	Salvage         salvageRules `json:"salvage"`
	WreckMergeRange float64      `json:"wreckMergeRange"` // a new wreck this close to another joins it
	Classes         []DroneClass `json:"classes"`         // from the weakest
	CoverDistance   float64      `json:"coverDistance"`   // how far behind a Warden supporters stay
	Types           []DroneDef   `json:"types"`
	Groups          []DroneGroup `json:"groups"`
}

const (
	DroneScout    = "scout"
	DroneSentinel = "sentinel"
	DroneSnare    = "snare"
)

var (
	Drones     = mustLoad[droneData]("drones.json")
	DroneTypes = index(Drones.Types, func(d DroneDef) string { return d.Variant })

	DroneClasses = index(Drones.Classes, func(c DroneClass) string { return c.ID })
)

// GuardGroups are the groups found at a hazard level.
func GuardGroups(hazard int) []DroneGroup {
	var out []DroneGroup
	for _, g := range Drones.Groups {
		if g.Hazard == hazard {
			out = append(out, g)
		}
	}
	return out
}

// validateParts checks that there is a part of each tier that a class has a chance of, and no other.
func validateParts(of string, class DroneClass, parts []DronePart) error {
	has := [PartTiers]bool{}
	for _, p := range parts {
		if _, ok := Resources[p.ID]; !ok || p.Weight <= 0 {
			return fmt.Errorf("%s has bad part %q", of, p.ID)
		}
		has[PartTier(p.ID)] = true
	}
	for tier, chance := range class.Chance {
		if (chance > 0) != has[tier] {
			return fmt.Errorf("%s and its class do not agree on parts of tier %d", of, tier)
		}
	}
	return nil
}

func validateDrones() error {
	if Drones.WreckMergeRange <= 0 || Drones.CoverDistance <= 0 {
		return fmt.Errorf("drones need a wreck merge range and a cover distance")
	}
	s := Drones.Salvage
	if s.DataSec <= 0 || s.PartSec <= s.DataSec || s.DataShare <= 0 || s.FadeSec <= 0 {
		return fmt.Errorf("the rules of salvage are incomplete")
	}
	for i, c := range Drones.Classes {
		if c.Name == "" || slices.Min(c.Chance[:]) < 0 || c.Any() <= 0 || c.Any() > 1 || i > 0 && c.Any() < Drones.Classes[i-1].Any() {
			return fmt.Errorf("drone class %q needs at least the chance of a part that the one below it has", c.ID)
		}
		// Jack's rule: the highest tier is a tiny chance, and only from the highest class.
		if top := c.Chance[PartTiers-1]; top > 0.02 || top > 0 && i < len(Drones.Classes)-1 {
			return fmt.Errorf("drone class %q leaves tier IV modules too often", c.ID)
		}
	}
	for id, d := range DroneTypes {
		if d.Name == "" || d.Label == "" || d.Tip == "" || d.Hull <= 0 || d.Radius <= 0 || (d.Speed > 0) == d.Fixed || d.AggroRange <= 0 ||
			d.Standoff <= 0 || d.WeaponRange <= 0 || !d.Fixed && (d.Data <= 0 || len(d.Loot) == 0) {
			return fmt.Errorf("drone %q is incomplete", id)
		}
		if DroneClasses[d.Class].ID != d.Class || (d.Class == "") != d.Fixed || d.Fixed != (len(d.Parts) == 0) {
			return fmt.Errorf("drone %q needs a class and parts, unless it is fixed", id)
		}
		if err := validateParts(fmt.Sprintf("drone %q", id), DroneClasses[d.Class], d.Parts); err != nil {
			return err
		}
		if d.Armour < 0 || d.Armour >= 1 || (d.DPS > 0) != (d.FireInterval > 0) || (d.DPS > 0) != (d.ShotSpeed > 0) || (d.DPS <= 0 && d.Beam == nil) {
			return fmt.Errorf("drone %q needs armour below 1 and a way to attack", id)
		}
		switch d.Move {
		case MoveCircle, MoveSurround, MoveSupport, MoveCircuit:
		default:
			return fmt.Errorf("drone %q moves in an unknown way %q", id, d.Move)
		}
		for _, part := range []any{d.Beam, d.Ward, d.Repair, d.Mines, d.PointDefence} {
			if err := requireNonZero(part); err != nil {
				return fmt.Errorf("drone %q: %w", id, err)
			}
		}
		if b := d.Beam; b != nil && (b.LockSec > b.ChargeSec || b.ChargeSec < 1.5) {
			return fmt.Errorf("drone %q must warn for at least 1.5 seconds before its beam", id)
		}
		if m := d.Mines; m != nil && m.ArmSec >= m.LifeSec {
			return fmt.Errorf("drone %q lays mines that never arm", id)
		}
		for _, l := range d.Loot {
			if _, ok := Resources[l.ID]; !ok || l.Min <= 0 || l.Max < l.Min {
				return fmt.Errorf("drone %q has bad loot %q", id, l.ID)
			}
		}
	}
	for hazard := 1; hazard <= 3; hazard++ {
		groups := GuardGroups(hazard)
		if len(groups) == 0 {
			return fmt.Errorf("no drones guard hazard %d", hazard)
		}
		for _, g := range groups {
			if g.Weight <= 0 || len(g.Drones) == 0 {
				return fmt.Errorf("a drone group at hazard %d is incomplete", hazard)
			}
			for i, v := range g.Drones {
				if _, ok := DroneTypes[v]; !ok {
					return fmt.Errorf("a drone group names unknown drone %q", v)
				}
				// Relics are placed by a Sentinel's position in its system.
				if (v == DroneSentinel) != (hazard > 1 && i == 0) {
					return fmt.Errorf("groups above hazard 1 need one sentinel, in first place")
				}
			}
		}
	}
	return nil
}
