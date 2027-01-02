package catalog

import (
	"fmt"
	"math"
)

// Made is true for goods that only come from a recipe or a farm. The exchange does not trade them.
func (r ResourceDef) Made() bool {
	return r.Group == "refined" || r.Group == "component" || r.Group == "gear" || r.Group == "supply"
}

// GearValue is what a module or hull is worth to an insurer: the goods it is made of, or its price
// if nobody can make it. Shop prices are higher, and would make losing a ship on purpose pay.
func GearValue(id string) int64 {
	if v, ok := crateValues[id]; ok {
		return v
	}
	if m, ok := Modules[id]; ok {
		if m.From != "" {
			return m.Cost + GearValue(m.From)
		}
		return m.Cost
	}
	return Hulls[HullID(id)].Cost
}

// JobPlan is what a job takes. Missing is what the player still needs, in the most basic form they can use.
type JobPlan struct {
	Take    map[ResourceID]int
	Missing map[ResourceID]int
	Seconds float64
	Value   int64 // of the thing itself and everything made on the way
}

// Fee is what the job costs in credits.
func (p JobPlan) Fee() int64 {
	return int64(math.Ceil(float64(p.Value)*Rules.Production.FeeShare - 1e-9))
}

// PlanJob works out a job from what is in stock. canMake says whether the player and the place can make
// something themselves, which it does for parts that are short when deep is set.
// It mirrors planJob in src/sim-core/production.ts.
func PlanJob(makes ResourceID, count int, deep bool, stock func(ResourceID) int, canMake func(RecipeDef) bool) JobPlan {
	p := JobPlan{Take: map[ResourceID]int{}, Missing: map[ResourceID]int{}}
	var build func(id ResourceID, n int)
	build = func(id ResourceID, n int) {
		r := Recipes[id]
		p.Seconds += r.Seconds * float64(n)
		p.Value += Resources[id].BasePrice * int64(n)
		for _, need := range ResourceOrder {
			want := r.Needs[need] * n
			if want == 0 {
				continue
			}
			use := min(want, stock(need)-p.Take[need])
			if use > 0 {
				p.Take[need] += use
				want -= use
			}
			if part, ok := Recipes[need]; want > 0 && deep && ok && canMake(part) {
				build(need, want)
			} else if want > 0 {
				p.Missing[need] += want
			}
		}
	}
	build(makes, count)
	return p
}

func validateRecipes() error {
	for id, r := range Recipes {
		if !Resources[id].Made() || r.Seconds <= 0 || len(r.Needs) == 0 {
			return fmt.Errorf("recipe %q needs a made resource, a time and ingredients", id)
		}
		if _, ok := ResearchTree[r.Requires]; !ok {
			return fmt.Errorf("recipe %q needs known research", id)
		}
		if r.At != TileRefinery && r.At != TileAssembly && r.At != TileShipyard {
			return fmt.Errorf("recipe %q is made at an unknown tile", id)
		}
		var worth int64
		for need, n := range r.Needs {
			if _, ok := Resources[need]; !ok || n <= 0 || uses(need, id, 0) {
				return fmt.Errorf("recipe %q has a bad ingredient %q", id, need)
			}
			worth += Resources[need].BasePrice * int64(n)
		}
		if worth != Resources[id].BasePrice {
			return fmt.Errorf("%q should be priced at %d, the value of its ingredients", id, worth)
		}
	}
	for id, m := range Modules {
		if _, ok := crateValues[id]; m.BuiltOnly && !ok {
			return fmt.Errorf("module %q can be neither bought nor made", id)
		}
	}
	for id, h := range Hulls {
		if _, ok := crateValues[string(id)]; h.BuiltOnly && !ok {
			return fmt.Errorf("hull %q can be neither bought nor made", id)
		}
		if y := h.Yard; (y != nil) != h.Heavy {
			return fmt.Errorf("hull %q must be built in a yard if it is heavy, and not if not", id)
		} else if y != nil {
			if _, ok := ResearchTree[y.Requires]; !ok || y.Seconds <= 0 || len(y.Goods) == 0 || GridTiles[y.At].Type == "" || y.Most < 1 {
				return fmt.Errorf("hull %q needs known research, a time, goods, a tile that builds it and a limit", id)
			}
			for rid, n := range y.Goods {
				if _, ok := Resources[rid]; !ok || n <= 0 {
					return fmt.Errorf("hull %q is built from a bad part %q", id, rid)
				}
			}
		}
	}
	for id, r := range Resources {
		if _, ok := Recipes[id]; (r.Made() && !r.Grown && Modules[r.Unpacks].From == "") != ok { // a wreck may hide what no workshop makes
			return fmt.Errorf("%q needs a recipe if it is made and not grown, and none if not", id)
		}
		_, module := Modules[r.Unpacks]
		_, hull := Hulls[HullID(r.Unpacks)]
		if (r.Group == "gear") != (module || hull) {
			return fmt.Errorf("%q needs a module or hull inside if it is gear, and none if not", id)
		}
	}
	return nil
}

func uses(id, target ResourceID, depth int) bool {
	if id == target || depth > len(Recipes) {
		return true
	}
	for need := range Recipes[id].Needs {
		if uses(need, target, depth+1) {
			return true
		}
	}
	return false
}
