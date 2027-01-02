package catalog

import "fmt"

// PortData is about spaceports: one to a colony, where ships land, trade and pick up passengers.
type PortData struct {
	Stage          int         `json:"stage"` // that a colony must have reached
	Past           int         `json:"past"`  // hexes beyond the border that its middle may be
	Building       BuildingDef `json:"building"`
	Growth         []float64   `json:"growth"` // how much faster people come, by level, while there are visitors
	Wages          []float64   `json:"wages"`  // how much more they earn
	LeastCondition float64     `json:"leastCondition"`
	NPCLevels      []int       `json:"npcLevels"` // of those in colonies that no player owns, by stage
	Passengers     struct {
		Volume   float64          `json:"volume"` // m³ of the hold that each takes
		Jobs     int              `json:"jobs"`   // on a board
		WithinLY float64          `json:"withinLY"`
		Groups   []PassengerGroup `json:"groups"`
	} `json:"passengers"`
}

// PassengerGroup is who may want to travel.
type PassengerGroup struct {
	Name   string `json:"name"`
	Least  int    `json:"least"`
	Most   int    `json:"most"`
	Settle bool   `json:"settle"` // they stay, if it is a colony of the pilot who brings them
}

var Ports = mustLoad[PortData]("ports.json")

// Port is a colony's spaceport. It takes as much ground as a grand project.
type Port struct {
	Hex    int        `json:"hex"` // its middle
	Level  int        `json:"level"`
	Access AccessMode `json:"access,omitempty"` // who may land, everyone if empty
	Tax    float64    `json:"tax,omitempty"`    // percent of sales between players there
}

// PortView is what anyone can see of one.
type PortView struct {
	Hex   int `json:"hex"`
	Level int `json:"level"`
}

func (p *Port) View() *PortView {
	if p == nil {
		return nil
	}
	return &PortView{p.Hex, p.Level}
}

func validatePorts() error {
	d := Ports
	if b := d.Building; d.Stage >= len(Town.Stages) || b.Credits <= 0 || len(b.Goods) == 0 || len(b.Power) != BuildingLevels || len(b.Jobs) != BuildingLevels ||
		len(d.Growth) != BuildingLevels || len(d.Wages) != BuildingLevels || len(d.NPCLevels) != len(Town.Stages) || d.Passengers.Volume <= 0 || len(d.Passengers.Groups) == 0 {
		return fmt.Errorf("ports.json is missing a rule")
	}
	for id, n := range d.Building.Goods {
		if Resources[id].BasePrice <= 0 || n <= 0 {
			return fmt.Errorf("a spaceport needs a bad amount of %q", id)
		}
	}
	for _, g := range d.Passengers.Groups {
		if g.Name == "" || g.Least < 1 || g.Most < g.Least {
			return fmt.Errorf("passengers %q have bad numbers", g.Name)
		}
	}
	return nil
}
