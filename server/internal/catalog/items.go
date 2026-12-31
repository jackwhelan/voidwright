package catalog

import (
	"cmp"
	"slices"
)

// Item is something an operator can give a player: goods, a module or a ship.
type Item struct {
	ID, Name, Kind string
}

const (
	ItemGoods  = "goods"
	ItemModule = "module"
	ItemShip   = "ship"
)

// Items lists every item in the game, without those only planned, by kind and then by ID. No two share an ID.
func Items() []Item {
	var out []Item
	for id, r := range Resources {
		out = append(out, Item{string(id), r.Name, ItemGoods})
	}
	for id, m := range Modules {
		if !m.Planned {
			out = append(out, Item{id, m.Name, ItemModule})
		}
	}
	for id, h := range Hulls {
		if !h.Planned {
			out = append(out, Item{string(id), h.Name, ItemShip})
		}
	}
	slices.SortFunc(out, func(a, b Item) int { return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.ID, b.ID)) })
	return out
}
