package catalog

import (
	"fmt"
	"maps"
)

// ProjectDef is a grand project: one great work to a city, that many pilots can bring goods for.
type ProjectDef struct {
	ID          string             `json:"id"`
	Name        string             `json:"name"`
	Text        string             `json:"text"`
	Effect      string             `json:"effect"`
	Goods       map[ResourceID]int `json:"goods"`
	Warehouse   float64            `json:"warehouse"`   // m³ more in its owner's warehouse in the system, which the city's goods go to by themselves
	Homes       int                `json:"homes"`       // more
	People      float64            `json:"people"`      // more than its stage can have
	LeastMorale float64            `json:"leastMorale"` // morale never falls below it
	Research    float64            `json:"research"`    // how much faster its owner's research is
	Labs        float64            `json:"labs"`        // times what Labs in the city make
	Mines       int                `json:"mines"`       // more than its stage can have
	Digs        float64            `json:"digs"`        // how much more its mines dig
	Hazard      int                `json:"hazard"`      // levels cancelled for all its owner has in the system
	Damage      float64            `json:"damage"`      // a second to drones,
	Range       float64            `json:"range"`       // this far from the planet
	Yard        float64            `json:"yard"`        // how much faster its owner's big ships are built in the system, on top of what any City does
	Parts       []ResourceID       `json:"parts"`       // that it makes for those ships, out of its owner's warehouse there
}

type ProjectData struct {
	Credits     int64        `json:"credits"`
	Stage       int          `json:"stage"`       // that a colony must have reached
	Past        int          `json:"past"`        // hexes beyond the border that its middle may be
	RaisedAt    float64      `json:"raisedAt"`    // the share given at which it looks half built
	RefundShare float64      `json:"refundShare"` // of what was given, when it is taken down
	Names       int          `json:"names"`       // of helpers that are shown
	Projects    []ProjectDef `json:"projects"`
}

var (
	Projects     = mustLoad[ProjectData]("projects.json")
	ProjectsByID = index(Projects.Projects, func(p ProjectDef) string { return p.ID })
)

// ProjectHexes is how much ground one takes: a hex and those around it.
const ProjectHexes = 7

// Project is one that was begun. It stays with the city if its owner loses that.
type Project struct {
	Kind    string             `json:"kind"`
	Hex     int                `json:"hex"` // its middle
	Credits int64              `json:"credits"`
	Given   map[ResourceID]int `json:"given,omitempty"`
	Helpers []RelayHelper      `json:"helpers,omitempty"` // in the order they first gave. Units are by worth.
	Done    bool               `json:"done,omitempty"`
}

// Works is the project if it is finished and has an effect, and otherwise one without any.
func (p *Project) Works() ProjectDef {
	if p == nil || !p.Done {
		return ProjectDef{}
	}
	return ProjectsByID[p.Kind]
}

// Share is how much of a project has been given, by worth, from 0 to 1.
func (p *Project) Share() float64 {
	if p.Done {
		return 1
	}
	given, all := float64(p.Credits), float64(Projects.Credits)
	for rid, n := range ProjectsByID[p.Kind].Goods {
		given += float64(min(n, p.Given[rid])) * float64(Resources[rid].BasePrice)
		all += float64(n) * float64(Resources[rid].BasePrice)
	}
	return given / all
}

// Level is how far it looks built: 1 for its foundations, 2 half way and 3 when it is done.
func (p *Project) Level() int {
	switch {
	case p.Done:
		return 3
	case p.Share() >= Projects.RaisedAt:
		return 2
	}
	return 1
}

// Complete is whether everything has been given.
func (p *Project) Complete() bool {
	for rid, n := range ProjectsByID[p.Kind].Goods {
		if p.Given[rid] < n {
			return false
		}
	}
	return p.Credits >= Projects.Credits
}

// View is what anyone can see of a project.
func (p *Project) View() *ProjectView {
	if p == nil {
		return nil
	}
	v := &ProjectView{Kind: p.Kind, Hex: p.Hex, Level: p.Level(), Done: p.Done}
	if !p.Done {
		v.Credits, v.Given = p.Credits, maps.Clone(p.Given)
	}
	for _, h := range p.Helpers[:min(len(p.Helpers), Projects.Names)] {
		v.Helpers = append(v.Helpers, h.Name)
	}
	v.More = len(p.Helpers) - len(v.Helpers)
	return v
}

type ProjectView struct {
	Kind    string             `json:"kind"`
	Hex     int                `json:"hex"`
	Level   int                `json:"level"`
	Done    bool               `json:"done,omitempty"`
	Credits int64              `json:"credits,omitempty"`
	Given   map[ResourceID]int `json:"given,omitempty"`
	Helpers []string           `json:"helpers,omitempty"`
	More    int                `json:"more,omitempty"` // helpers not named here
}

func validateProjects() error {
	d := Projects
	if d.Credits <= 0 || d.Stage >= len(Town.Stages) || d.RefundShare > 1 || len(d.Projects) == 0 {
		return fmt.Errorf("projects.json is missing a rule")
	}
	for _, p := range d.Projects {
		if p.Name == "" || p.Effect == "" || len(p.Goods) == 0 {
			return fmt.Errorf("project %q is incomplete", p.ID)
		}
		for _, id := range p.Parts {
			if Recipes[id].Makes == "" {
				return fmt.Errorf("project %q makes %q, which has no recipe", p.ID, id)
			}
		}
		for id, n := range p.Goods {
			if Resources[id].BasePrice <= 0 || n <= 0 {
				return fmt.Errorf("project %q needs a bad amount of %q", p.ID, id)
			}
		}
	}
	return nil
}
