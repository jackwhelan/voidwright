package catalog

import "fmt"

type DistressLevel struct {
	Hazard  int                `json:"hazard"`
	Credits int64              `json:"credits"` // for every pilot who helped
	Goods   map[ResourceID]int `json:"goods"`
	Waves   [][][]string       `json:"waves"` // for each wave, the groups it may be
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

type encounterData struct {
	Ambush struct {
		FillSec  map[SecurityZone]float64 `json:"fillSec"` // seconds of work until drones come
		WarnSec  float64                  `json:"warnSec"`
		Distance float64                  `json:"distance"`
		AlertSec float64                  `json:"alertSec"`
		LeaveSec float64                  `json:"leaveSec"` // drones with nobody to hunt leave after this long
		Groups   []DroneGroup             `json:"groups"`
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
			BossHull   float64            `json:"bossHull"`
			BossShield float64            `json:"bossShield"`
			Cores      int                `json:"cores"` // for every pilot who helped, as are the rest
			Credits    int64              `json:"credits"`
			Goods      map[ResourceID]int `json:"goods"`
			Extra      []string           `json:"extra"` // join each wave when more pilots come, in turn
			Waves      [][]string         `json:"waves"`
		} `json:"levels"`
		Stages []struct {
			At       float64  `json:"at"` // share of the boss's hull at which it begins
			EverySec float64  `json:"everySec"`
			Launch   []string `json:"launch"`
		} `json:"stages"`
	} `json:"nest"`
	Board struct {
		Hours     int        `json:"hours"`
		KillShare float64    `json:"killShare"` // of a drone's strength a pilot must take for it to count
		Slots     [][]Bounty `json:"slots"`
	} `json:"board"`
}

var Encounters = mustLoad[encounterData]("encounters.json")

func validateEncounters() error {
	a, d, b := Encounters.Ambush, Encounters.Distress, Encounters.Board
	if a.WarnSec < 15 || a.Distance <= 0 || a.AlertSec <= 0 || a.LeaveSec <= 0 || a.FillSec[SecurityFrontier] <= 0 || a.FillSec[SecurityDeepVoid] <= 0 || a.FillSec[SecurityCore] != 0 {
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
