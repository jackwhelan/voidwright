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
