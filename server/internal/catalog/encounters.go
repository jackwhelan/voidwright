package catalog

import (
	"fmt"
	"slices"
)

type DistressLevel struct {
	Hazard  int                `json:"hazard"`
	Credits int64              `json:"credits"` // for every pilot who helped
	Goods   map[ResourceID]int `json:"goods"`
	Waves   [][][]string       `json:"waves"` // for each wave, the groups it may be
}

// RaidLevel is how strong a raid is at one hazard level.
type RaidLevel struct {
	Strength int                `json:"strength"` // the defence points that keep a holding safe
	Credits  int64              `json:"credits"`  // for every pilot who helped
	Goods    map[ResourceID]int `json:"goods"`
	Waves    [][][]string       `json:"waves"`
}

// RaidLoss is what a raid does to a holding that is not defended well enough.
type RaidLoss struct {
	Ore    float64 `json:"ore"`    // share of what it stores
	Slower int     `json:"slower"` // percent, until it is repaired
	Parts  int     `json:"parts"`  // to repair it at once
	Repair int64   `json:"repair"` // times the price of the place, for the same
}

type raidRules struct {
	EveryHours   float64 `json:"everyHours"` // of a pilot's raid clock
	PerPlaces    int     `json:"perPlaces"`  // one raid in that time for each of this many places
	AwayRate     float64 `json:"awayRate"`   // how fast the clock runs while they are away
	MostAway     int     `json:"mostAway"`   // raids in one absence
	WarnMin      float64 `json:"warnMin"`
	LoginMin     float64 `json:"loginMin"` // no warning comes this soon after they return
	RetrySec     float64 `json:"retrySec"` // while something else happens in every system it could hit
	EmptySec     float64 `json:"emptySec"` // the fight is over once nobody has been there for this long
	FightSec     float64 `json:"fightSec"`
	RangeLY      float64 `json:"rangeLY"` // who is called to help
	WaveGapSec   float64 `json:"waveGapSec"`
	WaveDistance float64 `json:"waveDistance"`
	AttackRange  float64 `json:"attackRange"`
	DownSec      float64 `json:"downSec"`      // of one drone's fire, to shoot down a turret or shield until the fight is over
	DownWhenSafe float64 `json:"downWhenSafe"` // the share that can fall at a place whose defences are enough
	MinDamage    float64 `json:"minDamage"`
	ExtraDrone   string  `json:"extraDrone"`
	MaxExtra     int     `json:"maxExtra"`
	MaxReports   int     `json:"maxReports"`
	SafeShare    float64 `json:"safeShare"`    // of the reward, for an owner whose defences need no help
	PerHundredM3 float64 `json:"perHundredM3"` // how much stored ore draws raids, compared with one level
	Points       struct {
		Turret  int `json:"turret"`
		Shield  int `json:"shield"`
		Defence int `json:"defence"` // each level of an outpost or colony
		Escort  int `json:"escort"`
		Spire   int `json:"spire"` // an Aegis Spire, for all its owner has in the system
		// A ship's ward in the Storm Shield of a colony, by module.
		Wards map[string]int `json:"wards"`
	} `json:"points"`
	// Wane is how defences weaken when nobody looks after them.
	Wane struct {
		Days     float64 `json:"days"`     // at full strength
		PerPoint float64 `json:"perPoint"` // more days for each point of a place's own defences
		PerDay   float64 `json:"perDay"`   // the share they lose each day after that
		WarnDays float64 `json:"warnDays"` // before a place stops being safe
		// PointsPerPart is how many points one maintenance part brings back to full strength.
		PointsPerPart int `json:"pointsPerPart"`
	} `json:"wane"`
	Light       RaidLoss `json:"light"` // with at least half of the points
	Heavy       RaidLoss `json:"heavy"`
	RepairHours float64  `json:"repairHours"` // of work, until damage is gone by itself
	// Repair is the price of repairing a place at once, which grows with its size.
	Repair struct {
		Outpost int64   `json:"outpost"`
		Stages  []int64 `json:"stages"` // of a colony
		Module  int64   `json:"module"` // for each one of a station
	} `json:"repair"`
	Levels []RaidLevel `json:"levels"` // by hazard, from 1
}

// Bounty is a job from the game's own board.
type Bounty struct {
	Title    string             `json:"title"`
	Zone     SecurityZone       `json:"zone"`
	Variants []string           `json:"variants,omitempty"` // any drone if empty
	Count    int                `json:"count"`
	Credits  int64              `json:"credits"`
	Goods    map[ResourceID]int `json:"goods"`
}

// HivePhase is what a stronghold launches while one kind of its parts stands open.
type HivePhase struct {
	EverySec float64    `json:"everySec"`
	Launch   [][]string `json:"launch"` // the groups, in turn
}

// StrongholdLevel is one of the strongholds in the world.
type StrongholdLevel struct {
	Label      string             `json:"label"`
	Look       string             `json:"look"`
	Hazard     int                `json:"hazard"` // of the systems it may be in
	MinLY      float64            `json:"minLY"`  // from the centre of the Core
	MaxLY      float64            `json:"maxLY"`
	Pilots     float64            `json:"pilots"`               // it is built for this many, and grows with more
	MinDamage  float64            `json:"minDamage"`            // to earn a share
	Strength   float64            `json:"strength"`             // times the hull and shield of its parts in drones.json
	Seal       float64            `json:"seal,omitempty"`       // shield of each pylon that only capital ships can break
	AloneShare float64            `json:"aloneShare,omitempty"` // of the drones that come to one pilot alone on a shared server
	Credits    int64              `json:"credits"`              // one reward, as are the rest. Those who helped share as many as they earned together
	Cores      int                `json:"cores"`
	Relics     int                `json:"relics"`
	Goods      map[ResourceID]int `json:"goods"`
	PylonAt    [][2]float64       `json:"pylonAt"` // in shares of Size, where its picture shows them
	HangarAt   [][2]float64       `json:"hangarAt"`
	Extra      []string           `json:"extra"` // join each launch when more pilots come, in turn
	Phases     []HivePhase        `json:"phases"`
}

type strongholdRules struct {
	ReturnHours float64           `json:"returnHours"`
	GatherSec   float64           `json:"gatherSec"`
	AloneSec    float64           `json:"aloneSec"` // the same with nobody else to wait for
	EmptySec    float64           `json:"emptySec"` // it is whole again after this long without pilots
	RestSec     float64           `json:"restSec"`  // then nobody can attack it for this long
	WakeRange   float64           `json:"wakeRange"`
	PeaceHours  float64           `json:"peaceHours"` // without raids, for those who helped to beat it
	Clues       int               `json:"clues"`      // that show its system
	ClueLY      []float64         `json:"clueLY"`     // radius of the circle it is somewhere in, after each clue but the last
	MaxPilots   float64           `json:"maxPilots"`
	MaxLaunched int               `json:"maxLaunched"` // drones around it at once
	FewShare    float64           `json:"fewShare"`    // of the drones that come at least, however few pilots there are
	AloneBelow  float64           `json:"aloneBelow"`  // ships that count as this many pilots never fight alone
	FixedShare  float64           `json:"fixedShare"`  // of the reward is split evenly, and the rest by damage
	FullDamage  float64           `json:"fullDamage"`  // a pilot who does or repairs this much adds a whole reward to what is shared, and others less
	Growth      float64           `json:"growth"`      // share of its heart's hull it gains for each pilot above Pilots
	Size        float64           `json:"size"`        // from its middle to its edge
	Outside     float64           `json:"outside"`     // from the last planet's path to its middle
	Names       []string          `json:"names"`
	Levels      []StrongholdLevel `json:"levels"`
}

// The parts of a stronghold.
const (
	DronePylon  = "hive_pylon"
	DroneHangar = "hive_hangar"
	DroneHeart  = "hive_heart"
)

type encounterData struct {
	// Notice is how the Hive comes for capital ships that fly outside the Core.
	Notice struct {
		Pilots         float64  `json:"pilots"`    // it notices ships worth this many
		FillSec        float64  `json:"fillSec"`   // in flight, until it comes
		EmptySec       float64  `json:"emptySec"`  // docked, until it has forgotten
		JumpShare      float64  `json:"jumpShare"` // forgotten with each jump
		WarnSec        float64  `json:"warnSec"`
		Distance       float64  `json:"distance"`
		HullPerPilot   float64  `json:"hullPerPilot"` // of its carrier
		ShieldPerPilot float64  `json:"shieldPerPilot"`
		Drones         []string `json:"drones"` // beside the carrier
		Extra          []string `json:"extra"`  // more of them for more pilots
		Launch         []string `json:"launch"`
		LaunchSec      float64  `json:"launchSec"`
		MaxLaunched    int      `json:"maxLaunched"`
	} `json:"notice"`
	Ambush struct {
		FillSec     map[SecurityZone]float64 `json:"fillSec"` // seconds of work until drones come
		WarnSec     float64                  `json:"warnSec"`
		Distance    float64                  `json:"distance"`
		AlertSec    float64                  `json:"alertSec"`
		LeaveSec    float64                  `json:"leaveSec"`    // drones with nobody to hunt leave after this long
		SnareChance float64                  `json:"snareChance"` // that one of them keeps the pilot from jumping
		Groups      []DroneGroup             `json:"groups"`
	} `json:"ambush"`
	Distress struct {
		WaitSec           float64         `json:"waitSec"` // outside the Core, on average, until a pilot hears a call
		RangeLY           float64         `json:"rangeLY"`
		NearLY            float64         `json:"nearLY"` // how far from that pilot it can be
		AnswerSec         float64         `json:"answerSec"`
		ConvoyHull        float64         `json:"convoyHull"`
		ConvoyDamageShare float64         `json:"convoyDamageShare"` // of a drone's damage, while it hunts nobody
		AttackRange       float64         `json:"attackRange"`
		WaveGapSec        float64         `json:"waveGapSec"`
		WaveDistance      float64         `json:"waveDistance"`
		MinDamage         float64         `json:"minDamage"`  // to count as having helped
		ExtraDrone        string          `json:"extraDrone"` // one more a wave for every pilot after the first
		MaxExtra          int             `json:"maxExtra"`
		Names             []string        `json:"names"`
		Levels            []DistressLevel `json:"levels"`
	} `json:"distress"`
	Nest struct {
		ReturnHours  float64  `json:"returnHours"`
		GatherSec    float64  `json:"gatherSec"`
		AloneSec     float64  `json:"aloneSec"` // the same with nobody else to wait for
		EmptySec     float64  `json:"emptySec"` // it goes back to sleep after this long without pilots
		RestSec      float64  `json:"restSec"`  // then nobody can wake it for this long
		WakeRange    float64  `json:"wakeRange"`
		WaveGapSec   float64  `json:"waveGapSec"`
		WaveDistance float64  `json:"waveDistance"`
		Pilots       int      `json:"pilots"` // it is built for this many, and grows with more
		MaxPilots    int      `json:"maxPilots"`
		ExtraDrones  int      `json:"extraDrones"` // in each wave, for every pilot above Pilots
		BossGrowth   float64  `json:"bossGrowth"`  // share of its hull it gains for each
		MinDamage    float64  `json:"minDamage"`   // to earn a share
		Boss         string   `json:"boss"`
		MaxLaunched  int      `json:"maxLaunched"` // drones around the boss at once
		Names        []string `json:"names"`
		Slots        []struct {
			Zone  SecurityZone `json:"zone"`
			MinLY float64      `json:"minLY"` // from the centre of the Core
			MaxLY float64      `json:"maxLY"`
			Level int          `json:"level"`
		} `json:"slots"`
		Levels []struct {
			BossHull    float64            `json:"bossHull"`
			BossShield  float64            `json:"bossShield"`
			BigShipHarm map[HullID]float64 `json:"bigShipHarm"` // times the damage its drones do to some ships
			Cores       int                `json:"cores"`       // for every pilot who helped, as are the rest
			Credits     int64              `json:"credits"`
			Goods       map[ResourceID]int `json:"goods"`
			Extra       []string           `json:"extra"` // join each wave when more pilots come, in turn
			Waves       [][]string         `json:"waves"`
		} `json:"levels"`
		Stages []struct {
			At       float64  `json:"at"` // share of the boss's hull at which it begins
			EverySec float64  `json:"everySec"`
			Launch   []string `json:"launch"`
		} `json:"stages"`
	} `json:"nest"`
	Raid       raidRules       `json:"raid"`
	Stronghold strongholdRules `json:"stronghold"`
	Board      struct {
		Hours     int        `json:"hours"`
		KillShare float64    `json:"killShare"` // of a drone's strength a pilot must take for it to count
		Slots     [][]Bounty `json:"slots"`
	} `json:"board"`
}

var Encounters = mustLoad[encounterData]("encounters.json")

func validateEncounters() error {
	a, d, b := Encounters.Ambush, Encounters.Distress, Encounters.Board
	if a.WarnSec < 15 || a.Distance <= 0 || a.AlertSec <= 0 || a.LeaveSec <= 0 || a.SnareChance < 0 || a.SnareChance > 1 || a.FillSec[SecurityFrontier] <= 0 || a.FillSec[SecurityDeepVoid] <= 0 || a.FillSec[SecurityCore] != 0 {
		return fmt.Errorf("ambushes need a warning of 15 seconds or more, and never happen in the Core")
	}
	drones := func(where string, group []string) error {
		if len(group) == 0 {
			return fmt.Errorf("%s has an empty group", where)
		}
		for _, v := range group {
			def, ok := DroneTypes[v]
			if !ok {
				return fmt.Errorf("%s has an unknown drone %q", where, v)
			}
			if where == "ambush" && def.AggroRange*Rules.Combat.AlertSight < a.Distance {
				return fmt.Errorf("an ambushing %s starts too far away to see its target", v)
			}
		}
		return nil
	}
	goods := func(where string, credits int64, g map[ResourceID]int) error {
		if credits <= 0 || len(g) == 0 {
			return fmt.Errorf("%s has no reward", where)
		}
		for id, n := range g {
			if _, ok := Resources[id]; !ok || n <= 0 || id == ResourceRelic {
				return fmt.Errorf("%s has a bad reward %q", where, id)
			}
		}
		return nil
	}
	hunt := Encounters.Notice
	if hunt.Pilots <= 0 || hunt.FillSec <= 0 || hunt.EmptySec <= 0 || hunt.JumpShare <= 0 || hunt.WarnSec < 30 || hunt.HullPerPilot <= 0 || hunt.LaunchSec <= 0 || hunt.MaxLaunched < len(hunt.Launch) {
		return fmt.Errorf("the Hive's notice of capital ships needs times, a hull and a warning of 30 seconds or more")
	}
	for _, group := range [][]string{hunt.Drones, hunt.Extra, hunt.Launch} {
		if err := drones("notice", group); err != nil {
			return err
		}
	}
	found := map[int]bool{}
	for _, g := range a.Groups {
		if g.Weight <= 0 {
			return fmt.Errorf("an ambush group has no weight")
		}
		found[g.Hazard] = true
		if err := drones("ambush", g.Drones); err != nil {
			return err
		}
	}
	if !found[1] || !found[2] || !found[3] || len(d.Levels) != 3 {
		return fmt.Errorf("ambushes and distress calls need every hazard level from 1 to 3")
	}
	if err := requireNonZero(d); err != nil {
		return fmt.Errorf("distress: %w", err)
	}
	if err := drones("distress", []string{d.ExtraDrone}); err != nil {
		return err
	}
	for i, l := range d.Levels {
		if l.Hazard != i+1 || len(l.Waves) == 0 {
			return fmt.Errorf("distress level %d is out of order or has no waves", i+1)
		}
		if err := goods("distress", l.Credits, l.Goods); err != nil {
			return err
		}
		for _, w := range l.Waves {
			if len(w) == 0 {
				return fmt.Errorf("distress level %d has a wave without groups", i+1)
			}
			for _, g := range w {
				if err := drones("distress", g); err != nil {
					return err
				}
			}
		}
	}
	n := Encounters.Nest
	if err := requireNonZero(n); err != nil {
		return fmt.Errorf("nest: %w", err)
	}
	if boss, ok := DroneTypes[n.Boss]; !ok || boss.PointDefence == nil || boss.Beam == nil || n.MaxPilots < n.Pilots || n.Stages[0].At != 1 {
		return fmt.Errorf("nests need a boss with a beam and point defence, and a first stage")
	}
	for i, s := range n.Slots {
		if s.Level < 1 || s.Level > len(n.Levels) || s.MaxLY <= s.MinLY || a.FillSec[s.Zone] == 0 {
			return fmt.Errorf("nest slot %d is incomplete", i)
		}
	}
	for i, l := range n.Levels {
		if l.BossHull <= 0 || l.BossShield <= 0 || l.Cores <= 0 || len(l.Waves) == 0 {
			return fmt.Errorf("nest level %d is incomplete", i+1)
		}
		if err := goods("nest", l.Credits, l.Goods); err != nil {
			return err
		}
		for _, g := range append([][]string{l.Extra}, l.Waves...) {
			if err := drones("nest", g); err != nil {
				return err
			}
		}
	}
	for i, s := range n.Stages {
		if s.EverySec <= 0 || s.At <= 0 || (i > 0 && s.At >= n.Stages[i-1].At) || len(s.Launch) > n.MaxLaunched {
			return fmt.Errorf("nest stage %d is out of order or incomplete", i+1)
		}
		if err := drones("nest", s.Launch); err != nil {
			return err
		}
	}
	r := Encounters.Raid
	if err := requireNonZero(r); err != nil {
		return fmt.Errorf("raid: %w", err)
	}
	if err := drones("raid", []string{r.ExtraDrone}); err != nil {
		return err
	}
	if len(r.Levels) != 5 || r.Heavy.Ore > 0.25 || r.Light.Ore > r.Heavy.Ore || r.Heavy.Slower >= 100 || r.Light.Slower > r.Heavy.Slower || r.MostAway > 3 || r.SafeShare > 1 {
		return fmt.Errorf("raids need five levels, and never take more than a quarter of the ore or come more than 3 times in an absence")
	}
	if p := r.Repair; len(p.Stages) != len(Town.Stages) || p.Outpost > p.Stages[0] || !slices.IsSorted(p.Stages) || r.Light.Repair > r.Heavy.Repair {
		return fmt.Errorf("repairs after a raid need a price for each stage of a colony, and must cost more for a bigger place")
	}
	for id, points := range r.Points.Wards {
		if Modules[id].Slot != SlotWard || points <= 0 {
			return fmt.Errorf("%q adds defence points to a colony, but is not a ward", id)
		}
	}
	for i, l := range r.Levels {
		if len(l.Waves) == 0 || l.Strength <= 0 || i > 0 && l.Strength <= r.Levels[i-1].Strength {
			return fmt.Errorf("raid level %d has no waves, or is weaker than the one before", i+1)
		}
		if err := goods("raid", l.Credits, l.Goods); err != nil {
			return err
		}
		for _, w := range l.Waves {
			if len(w) == 0 {
				return fmt.Errorf("raid level %d has a wave without groups", i+1)
			}
			for _, g := range w {
				if err := drones("raid", g); err != nil {
					return err
				}
			}
		}
	}
	h := Encounters.Stronghold
	if err := requireNonZero(h); err != nil {
		return fmt.Errorf("stronghold: %w", err)
	}
	if len(h.Levels) == 0 || len(h.ClueLY) != h.Clues-1 || len(h.Names) == 0 {
		return fmt.Errorf("strongholds need levels, names, and a circle for every clue but the last")
	}
	for _, part := range []string{DronePylon, DroneHangar, DroneHeart} {
		if !DroneTypes[part].Fixed {
			return fmt.Errorf("strongholds need a %s that cannot move", part)
		}
	}
	for _, l := range h.Levels {
		if err := requireNonZero(l); err != nil {
			return fmt.Errorf("stronghold: %w", err)
		}
		if err := goods("stronghold", l.Credits, l.Goods); err != nil {
			return err
		}
		if len(l.Phases) != 3 || len(l.PylonAt) == 0 || len(l.HangarAt) == 0 || l.MaxLY <= l.MinLY {
			return fmt.Errorf("the %s stronghold is incomplete", l.Label)
		}
		groups := [][]string{l.Extra}
		for _, p := range l.Phases {
			groups = append(groups, p.Launch...)
			if p.EverySec <= 0 || len(p.Launch) == 0 {
				return fmt.Errorf("the %s stronghold has a phase without launches", l.Label)
			}
		}
		for _, g := range groups {
			if err := drones("stronghold", g); err != nil {
				return err
			}
			if len(g) > h.MaxLaunched {
				return fmt.Errorf("the %s stronghold launches more drones than may be around it", l.Label)
			}
		}
	}
	if b.Hours <= 0 || b.KillShare <= 0 || b.KillShare > 1 || len(b.Slots) == 0 {
		return fmt.Errorf("the bounty board is incomplete")
	}
	for _, slot := range b.Slots {
		if len(slot) == 0 {
			return fmt.Errorf("the bounty board has an empty slot")
		}
		for _, j := range slot {
			if j.Title == "" || j.Count <= 0 || a.FillSec[j.Zone] == 0 {
				return fmt.Errorf("bounty %q is incomplete", j.Title)
			}
			for _, v := range j.Variants {
				if _, ok := DroneTypes[v]; !ok {
					return fmt.Errorf("bounty %q has an unknown drone %q", j.Title, v)
				}
			}
			if err := goods("bounty", j.Credits, j.Goods); err != nil {
				return err
			}
		}
	}
	return nil
}
