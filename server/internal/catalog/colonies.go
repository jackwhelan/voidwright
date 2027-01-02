package catalog

import (
	"fmt"
	"math"
)

// What a big empire needs on top of governors.json: colonies that share a governor, what each is for,
// what the region around it does, and what a governor builds without being asked.

// SpecialityDef is what a colony is for. It makes more of one thing and a little less of the others.
type SpecialityDef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Text string `json:"text"`
	More string `json:"more"` // one of the Work values
}

// What people in a colony do, as far as a speciality changes it.
const (
	WorkMines = "mines"
	WorkFarms = "farms"
	WorkLabs  = "labs"
	WorkWages = "wages"
)

// RegionColonyDef is what a region of the outer galaxy does to the colonies in it. Percentages, except as noted.
type RegionColonyDef struct {
	Text        string  `json:"text"`
	Mines       float64 `json:"mines"`
	RaidLevels  int     `json:"raidLevels"`  // that raids on a colony are stronger by
	CombatHours float64 `json:"combatHours"` // for each level of defence to make one Combat Data
	Precursor   float64 `json:"precursor"`   // of research data
	Power       float64 `json:"power"`       // more from generators
	Morale      float64 `json:"morale"`      // points
	Growth      float64 `json:"growth"`
}

// PlanWant is how many of a building a plan has at each stage.
type PlanWant struct {
	Kind  string `json:"kind"`
	Count []int  `json:"count"`
}

// PlanDef is a plan that a governor builds a colony by. Homes, power and protection come by themselves.
type PlanDef struct {
	ID    string     `json:"id"`
	Name  string     `json:"name"`
	Text  string     `json:"text"`
	Focus string     `json:"focus"` // the building whose levels are raised first
	Suits string     `json:"suits"` // the speciality it goes with
	Wants []PlanWant `json:"wants"`
}

type colonyData struct {
	Team struct {
		WithinLY    float64 `json:"withinLY"`    // of the colony where a governor lives
		Variety     float64 `json:"variety"`     // morale for each different speciality under one governor, from two on
		VarietyMost float64 `json:"varietyMost"` // altogether
	} `json:"team"`
	Speciality struct {
		Research ResearchID `json:"research"`
		Stage    int        `json:"stage"`
		Credits  int64      `json:"credits"` // to change it. The first is free and at once.
		Days     float64    `json:"days"`    // that a change takes
		More     float64    `json:"more"`    // percent
		Less     float64    `json:"less"`
		Port     float64    `json:"port"` // more from a spaceport in a colony for trade
	} `json:"speciality"`
	Specialities []SpecialityDef                 `json:"specialities"`
	Regions      map[RegionTrait]RegionColonyDef `json:"regions"`
	Systems      struct {
		Research      ResearchID `json:"research"`
		Parts         float64    `json:"parts"`         // the share of maintenance parts that colonies still use
		CaretakerDays float64    `json:"caretakerDays"` // more that a Caretaker leads without a council
		FundStep      int64      `json:"fundStep"`      // what the client offers to put aside at a time
		FundMost      int64      `json:"fundMost"`
	} `json:"systems"`
	Building struct {
		Budgets   []int64   `json:"budgets"` // credits a day that an owner can allow
		RetrySec  float64   `json:"retrySec"`
		Leaves    int64     `json:"leaves"`    // building never leaves an owner with less than this
		Workers   float64   `json:"workers"`   // the share of jobs that people must be able to fill once every home is taken
		HomesFull float64   `json:"homesFull"` // the share of homes taken when more are built
		Plans     []PlanDef `json:"plans"`
	} `json:"building"`
}

var (
	Colonies     = mustLoad[colonyData]("colonies.json")
	Specialities = index(Colonies.Specialities, func(s SpecialityDef) string { return s.ID })
	Plans        = index(Colonies.Building.Plans, func(p PlanDef) string { return p.ID })
)

// SpecialityMult is what a speciality does to one kind of work.
func SpecialityMult(speciality, work string) float64 {
	def, ok := Specialities[speciality]
	switch {
	case !ok:
		return 1
	case def.More == work:
		return 1 + Colonies.Speciality.More/100
	}
	return 1 - Colonies.Speciality.Less/100
}

// Variety is the morale that colonies under one governor gain from being for different things.
func Variety(different int) float64 {
	if different < 2 {
		return 0
	}
	return math.Min(Colonies.Team.VarietyMost, Colonies.Team.Variety*float64(different))
}

func validateColonies() error {
	d := Colonies
	if d.Team.WithinLY <= 0 || d.Speciality.Stage >= len(Town.Stages) || d.Speciality.Days <= 0 || d.Building.RetrySec <= 0 || d.Systems.Parts <= 0 || len(d.Building.Budgets) == 0 || d.Building.Budgets[0] != 0 {
		return fmt.Errorf("colonies.json lacks a rule")
	}
	for _, id := range []ResearchID{d.Speciality.Research, d.Systems.Research} {
		if _, ok := ResearchTree[id]; !ok {
			return fmt.Errorf("colonies.json needs unknown research %q", id)
		}
	}
	for _, s := range d.Specialities {
		if s.Name == "" || s.More != WorkMines && s.More != WorkFarms && s.More != WorkLabs && s.More != WorkWages {
			return fmt.Errorf("speciality %q is incomplete", s.ID)
		}
	}
	for _, trait := range []RegionTrait{TraitRich, TraitHive, TraitRuins, TraitStormy, TraitCalm, TraitQuiet} {
		if d.Regions[trait].Text == "" {
			return fmt.Errorf("colonies.json says nothing about region %q", trait)
		}
	}
	for _, p := range d.Building.Plans {
		if _, ok := BuildingsByID[p.Focus]; !ok || p.Name == "" || Specialities[p.Suits].ID == "" {
			return fmt.Errorf("plan %q is incomplete", p.ID)
		}
		for _, want := range p.Wants {
			if _, ok := BuildingsByID[want.Kind]; !ok || len(want.Count) != len(Town.Stages) {
				return fmt.Errorf("plan %q wants a bad number of %q", p.ID, want.Kind)
			}
		}
	}
	return nil
}
