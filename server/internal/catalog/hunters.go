package catalog

import (
	"fmt"
	"slices"
)

// Named Hive hunters: a few large Hive ships with a name, two habits and a weakness. docs/plans/people-and-events.md

// HunterState is what a hunter does.
type HunterState string

const (
	HunterRoams HunterState = "roams" // it has not been beaten, and will break off its first fight
	HunterLair  HunterState = "lair"  // it bears a scar, and runs no more
	HunterGone  HunterState = "gone"  // it is dead, and another comes in its place
)

// Habits.
const (
	HabitVeil   = "veil"
	HabitBrood  = "brood"
	HabitRage   = "rage"
	HabitRush   = "rush"
	HabitFan    = "fan"
	HabitMines  = "mines"
	HabitMend   = "mend"
	HabitBlink  = "blink"
	HabitSkin   = "skin"
	HabitBurst  = "burst"
	HabitReach  = "reach"
	HabitDouble = "double"
	HabitNurse  = "nurse"
	HabitDance  = "dance"
)

// Weaknesses.
const (
	WeakBehind = "behind"
	WeakClose  = "close"
	WeakAfar   = "afar"
	WeakMetal  = "metal"
	WeakFire   = "fire"
	WeakRecoil = "recoil"
	WeakTired  = "tired"
	WeakSun    = "sun"
	WeakStun   = "stun"
	WeakSteady = "steady"
)

// HunterSlot is one of the hunters in the galaxy, by the hazard where it lives.
type HunterSlot struct {
	Hazard int      `json:"hazard"`
	MaxLY  float64  `json:"maxLY"` // from Cradle
	Hull   float64  `json:"hull"`  // without armour: one with armour has less of it
	Shield float64  `json:"shield"`
	DPS    float64  `json:"dps"`
	Harm   float64  `json:"harm"` // of beams and mines, against those of common drones
	Speed  float64  `json:"speed"`
	Cores  int      `json:"cores"`
	Data   int      `json:"data"`
	Pack   []string `json:"pack"` // what guards its lair with it
	Ship   string   `json:"ship"` // the smallest that suits it
}

// HunterLook is what a hunter looks like, and the kind of Hive ship it fights like.
type HunterLook struct {
	ID     string  `json:"id"`
	Flies  string  `json:"flies"`
	What   string  `json:"what"`
	Trophy string  `json:"trophy"`
	Guns   float64 `json:"guns"` // share of the slot's damage, as some have a beam or mines too
	Beam   float64 `json:"beam"` // the same for its harm
}

// HunterTrait is a habit or a weakness. What the numbers mean depends on which.
type HunterTrait struct {
	ID       string   `json:"id"`
	Name     string   `json:"name,omitempty"`
	Text     string   `json:"text"`
	Needs    string   `json:"needs,omitempty"` // guns or beam
	NotFor   []string `json:"notFor,omitempty"`
	EverySec float64  `json:"everySec,omitempty"`
	ForSec   float64  `json:"forSec,omitempty"`
	N        int      `json:"n,omitempty"`
	By       float64  `json:"by,omitempty"`
	Within   float64  `json:"within,omitempty"`
	Mult     float64  `json:"mult,omitempty"` // damage to a weak spot
}

// Fits says whether a kind of Hive ship can have a trait.
func (t HunterTrait) Fits(l HunterLook) bool {
	def := DroneTypes[l.Flies]
	return !(t.Needs == "guns" && (l.Guns == 0 || def.Beam != nil) || t.Needs == "beam" && def.Beam == nil || slices.Contains(t.NotFor, l.Flies))
}

type hunterRules struct {
	Person     string        `json:"person"`     // who tells of them
	Class      string        `json:"class"`      // of their wrecks
	ShowKills  int           `json:"showKills"`  // drones a pilot destroys before they hear of hunters
	RegionLY   float64       `json:"regionLY"`   // how far a hunter goes from the middle of its region
	Traces     int           `json:"traces"`     // until a pilot knows all about one
	ComesAt    int           `json:"comesAt"`    // traces, from which it may come for the pilot
	ComeChance float64       `json:"comeChance"` // in an ambush in its region
	ReturnDays float64       `json:"returnDays"`
	RoamHours  float64       `json:"roamHours"`
	FleeAt     float64       `json:"fleeAt"` // share of its hull
	FleeSec    float64       `json:"fleeSec"`
	FleeSpeed  float64       `json:"fleeSpeed"`
	Share      float64       `json:"share"`  // of its strength that a pilot must take in one of the fights
	Growth     float64       `json:"growth"` // for each further pilot
	MaxPilots  float64       `json:"maxPilots"`
	EmptySec   float64       `json:"emptySec"`   // without pilots, until it leaves
	CalmSec    float64       `json:"calmSec"`    // with nobody to hunt, until it heals
	HealPerSec float64       `json:"healPerSec"` // share of its strength
	LearnShare float64       `json:"learnShare"` // extra damage, as a share of its hull, that shows a pilot its weakness
	Radius     float64       `json:"radius"`
	Sight      float64       `json:"sight"`
	WakeRange  float64       `json:"wakeRange"` // of the place where it waits
	TurnRate   float64       `json:"turnRate"`  // of one with a soft back, a second
	Slots      []HunterSlot  `json:"slots"`
	Looks      []HunterLook  `json:"looks"`
	Habits     []HunterTrait `json:"habits"`
	Weaknesses []HunterTrait `json:"weaknesses"`
	Parts      []DronePart   `json:"parts"`
	Names      []string      `json:"names"`
}

var (
	Hunters          = mustLoad[hunterRules]("hunters.json")
	HunterLooks      = index(Hunters.Looks, func(l HunterLook) string { return l.ID })
	HunterHabits     = index(Hunters.Habits, func(t HunterTrait) string { return t.ID })
	HunterWeaknesses = index(Hunters.Weaknesses, func(t HunterTrait) string { return t.ID })
)

// HunterMark makes a drone a named hunter, or its double. It is all that others see of it.
type HunterMark struct {
	Look  string `json:"look"`
	Scar  bool   `json:"scar,omitempty"`
	Veil  bool   `json:"veil,omitempty"`  // hard to see
	Glow  bool   `json:"glow,omitempty"`  // about to charge
	Rush  bool   `json:"rush,omitempty"`  // charging
	Still bool   `json:"still,omitempty"` // out of breath or stunned
	Weak  bool   `json:"weak,omitempty"`  // was just hit where it hurts
	Flees bool   `json:"flees,omitempty"`

	Double bool    `json:"-"` // an image, which does no harm
	Harm   float64 `json:"-"` // of its beams and mines, against those of its kind
	Fan    float64 `json:"-"` // three shots at a time, each with this share of the damage
	Reach  float64 `json:"-"` // how much further away it stays and shoots
	Dance  float64 `json:"-"` // how much faster it weaves
}

// HunterView is a hunter as one pilot knows it.
type HunterView struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	Look     string      `json:"look"`
	Hazard   int         `json:"hazard"`
	State    HunterState `json:"state"`
	AroundID string      `json:"aroundId"` // the middle of its region
	Traces   int         `json:"traces"`
	Fought   bool        `json:"fought,omitempty"`
	Habits   []string    `json:"habits"`             // those they know
	Weakness string      `json:"weakness,omitempty"` // once they know it
	SystemID string      `json:"systemId,omitempty"` // the same
	X        float64     `json:"x"`
	Y        float64     `json:"y"`
	ScarBy   []string    `json:"scarBy,omitempty"`
	Fights   bool        `json:"fights,omitempty"` // it is in this pilot's system, and awake
	Hull     float64     `json:"hull"`             // share, in a fight
	Part     float64     `json:"part"`             // of this pilot in this fight, 1 for a share of the reward
	Sure     bool        `json:"sure,omitempty"`   // they have earned it
	BackSec  int64       `json:"backSec,omitempty"`
}

// Trophy is what a pilot keeps of a hunter.
type Trophy struct {
	Name   string `json:"name"`
	Look   string `json:"look"`
	Hazard int    `json:"hazard"`
	Ship   HullID `json:"ship"`
	AtMs   int64  `json:"atMs"`
}

type HuntView struct {
	Seen     bool         `json:"seen"`    // they have opened the page
	Hunters  []HunterView `json:"hunters"` // none until they hear of them
	Trophies []Trophy     `json:"trophies"`
}

func validateHunters() error {
	h := Hunters
	if err := requireNonZero(struct {
		A, B, C, D, E, F, G, H, I, J, K, L, M, N float64
	}{h.RegionLY, h.ComeChance, h.ReturnDays, h.RoamHours, h.FleeAt, h.FleeSec, h.FleeSpeed, h.Share, h.Growth, h.MaxPilots, h.EmptySec, h.CalmSec, h.HealPerSec, h.LearnShare}); err != nil {
		return fmt.Errorf("hunters: %w", err)
	}
	if h.Radius <= 0 || h.Sight <= 0 || h.WakeRange <= 0 || h.TurnRate <= 0 || h.ShowKills < 1 || h.Traces < 1 || h.ComesAt > h.Traces || PeopleByID[h.Person].ID == "" {
		return fmt.Errorf("the rules of hunters are incomplete")
	}
	if last := Drones.Classes[len(Drones.Classes)-1]; last.ID != h.Class {
		return fmt.Errorf("hunters must be the highest class of Hive ships")
	}
	if err := validateParts("hunters", DroneClasses[h.Class], h.Parts); err != nil {
		return err
	}
	for i, s := range h.Slots {
		if s.Hazard != i+1 || s.MaxLY <= 0 || s.Hull <= 0 || s.Shield <= 0 || s.DPS <= 0 || s.Harm <= 0 || s.Speed <= 0 || s.Cores < 1 || s.Data < 1 || s.Ship == "" {
			return fmt.Errorf("hunter slot %d is incomplete", i+1)
		}
		for _, v := range s.Pack {
			if DroneTypes[v].Variant == "" {
				return fmt.Errorf("hunter slot %d has unknown drone %q", i+1, v)
			}
		}
	}
	if len(h.Names) < 4*len(h.Slots) || len(h.Looks) < len(h.Slots) {
		return fmt.Errorf("there are too few names or looks for hunters")
	}
	for _, l := range h.Looks {
		def := DroneTypes[l.Flies]
		// One that holds ships could not be escaped.
		if def.Variant == "" || def.Fixed || def.Hold != nil || l.What == "" || l.Trophy == "" || (l.Guns > 0) != (def.DPS > 0) || (l.Beam > 0) != (def.Beam != nil || def.Mines != nil) {
			return fmt.Errorf("hunter look %q is incomplete", l.ID)
		}
		habits, weak := 0, 0
		for _, t := range h.Habits {
			if t.Fits(l) {
				habits++
			}
		}
		for _, t := range h.Weaknesses {
			if t.Fits(l) {
				weak++
			}
		}
		if habits < 2 || weak < 1 {
			return fmt.Errorf("hunter look %q has too few habits or weaknesses to choose from", l.ID)
		}
	}
	for _, t := range h.Habits {
		if t.Name == "" || t.Text == "" {
			return fmt.Errorf("habit %q needs a name and a text", t.ID)
		}
	}
	for _, t := range h.Weaknesses {
		if t.Text == "" || t.Mult <= 1 {
			return fmt.Errorf("weakness %q needs a text, and must hurt", t.ID)
		}
	}
	return nil
}
