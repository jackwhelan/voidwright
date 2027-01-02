package catalog

import "fmt"

// MonumentDef is something a pilot builds only to be seen, with their callsign on everyone's map.
type MonumentDef struct {
	ID    string             `json:"id"`
	Name  string             `json:"name"`
	Text  string             `json:"text"`
	Goods map[ResourceID]int `json:"goods"`
	Space bool               `json:"space"` // it can float in space. The others only stand in colonies.
}

type MonumentData struct {
	Credits     int64         `json:"credits"`
	RefundShare float64       `json:"refundShare"` // of what it cost, when it is taken down
	Spots       int           `json:"spots"`       // in space, to a system. Colonies have no such limit.
	Monuments   []MonumentDef `json:"monuments"`
}

var (
	Monuments     = mustLoad[MonumentData]("monuments.json")
	MonumentsByID = index(Monuments.Monuments, func(m MonumentDef) string { return m.ID })
)

// Monument is one that stands in a colony, which it stays with.
type Monument struct {
	Kind string `json:"kind"`
	Hex  int    `json:"hex"`
}

// SpaceMonument is one that floats in a system.
type SpaceMonument struct {
	Kind     string  `json:"kind"`
	SystemID string  `json:"systemId"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
}

// MonumentView is what everyone sees of either.
type MonumentView struct {
	SpaceMonument
	By       string `json:"by"`
	PlanetID string `json:"planetId,omitempty"` // for one in a colony, which has no x and y of its own
}

func validateMonuments() error {
	d := Monuments
	if d.Credits <= 0 || d.RefundShare > 1 || d.Spots <= 0 || len(d.Monuments) == 0 {
		return fmt.Errorf("monuments.json is missing a rule")
	}
	for _, m := range d.Monuments {
		if m.Name == "" || m.Text == "" || len(m.Goods) == 0 {
			return fmt.Errorf("monument %q is incomplete", m.ID)
		}
		for id, n := range m.Goods {
			if Resources[id].BasePrice <= 0 || n <= 0 {
				return fmt.Errorf("monument %q needs a bad amount of %q", m.ID, id)
			}
		}
	}
	return nil
}
