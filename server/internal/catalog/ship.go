package catalog

import (
	"cmp"
	"math"
	"slices"
)

// CoreSlots are the places every ship has one of.
var CoreSlots = []ModuleSlot{SlotDrive, SlotShield, SlotScanner}

// StarterModule is the free module a ship works with while nothing of that kind is fitted.
func StarterModule(slot ModuleSlot) string { return string(slot) + "_t1" }

// IsStarter is true for the modules that are free, never counted and never lost.
func IsStarter(id string) bool {
	m := Modules[id]
	return m.Tier == 1 && m.Cost == 0
}

// Flown is the ship the pilot is in.
func (p *PlayerState) Flown() *Ship { return p.ShipByID(p.ShipID) }

func (p *PlayerState) ShipByID(id int) *Ship {
	if i := slices.IndexFunc(p.Ships, func(s Ship) bool { return s.ID == id }); i >= 0 {
		return &p.Ships[i]
	}
	return nil
}

// ShipOf is the pilot's first ship of a chassis, or nil.
func (p *PlayerState) ShipOf(chassis HullID) *Ship {
	if i := slices.IndexFunc(p.Ships, func(s Ship) bool { return s.Chassis == chassis }); i >= 0 {
		return &p.Ships[i]
	}
	return nil
}

func (s *Ship) CorePart(slot ModuleSlot) ModuleDef {
	if m, ok := Modules[s.Core[slot]]; ok {
		return m
	}
	return Modules[StarterModule(slot)]
}

// mounted lists the modules of a kind in the mounts, or its starter module if there are none. The one
// that does the most comes first, and of equals the one nearest the bow.
func (s *Ship) mounted(slot ModuleSlot, does func(ModuleDef) float64) []ModuleDef {
	out := make([]ModuleDef, 0, len(s.Mounts))
	for _, id := range s.Mounts {
		if m := Modules[id]; m.Slot == slot {
			out = append(out, m)
		}
	}
	if len(out) == 0 {
		return append(out, Modules[StarterModule(slot)])
	}
	slices.SortStableFunc(out, func(a, b ModuleDef) int { return cmp.Compare(does(b), does(a)) })
	return out
}

// shareOf is how much of a part counts, by how many better ones of its kind there are.
func shareOf(shares []float64, i int) float64 { return shares[min(i, len(shares)-1)] }

// weaponRank decides which weapon counts most. Missiles rank lower than their damage, because a rack
// runs empty: otherwise adding one would weaken a gun for the rest of a long fight.
func weaponRank(m ModuleDef) float64 {
	if m.Magazine > 0 {
		return m.WeaponDps * Rules.Combat.Missile.RankShare
	}
	return m.WeaponDps
}

// Guns joins the weapons of each type into one, which fires them all at once. All weapons share one
// ranking (weaponRank), whatever their type. The best of a type decides its range, rate and magazine, and the
// type with the best weapon comes first.
func (s *Ship) Guns() []Gun {
	out := make([]Gun, 0, len(s.Mounts))
	for i, m := range s.mounted(SlotWeapon, weaponRank) {
		at := slices.IndexFunc(out, func(g Gun) bool { return g.Type == m.WeaponType })
		if at < 0 {
			at = len(out)
			out = append(out, Gun{Type: m.WeaponType, Range: m.WeaponRange, FireInterval: m.WeaponFireInterval, Magazine: m.Magazine})
		}
		out[at].Count++
		out[at].DPS += m.WeaponDps * shareOf(Rules.Fitting.WeaponShares, i)
	}
	return out
}

// Mining adds up the lasers. The best counts in full and decides the range.
func (s *Ship) Mining() (yield, reach float64) {
	lasers := s.mounted(SlotMining, func(m ModuleDef) float64 { return m.MiningYieldPerSec })
	for i, m := range lasers {
		yield += m.MiningYieldPerSec * shareOf(Rules.Fitting.RepeatShares, i)
	}
	return yield, lasers[0].MiningRange
}

// FuelCapacity is what the hull holds and all tanks together, or a starter tank if that is nothing.
func (s *Ship) FuelCapacity() float64 {
	fuel := Hulls[s.Chassis].BuiltInFuel
	for _, id := range s.Bays {
		fuel += Modules[id].FuelCapacity
	}
	return math.Max(fuel, Modules[StarterModule(SlotTank)].FuelCapacity)
}

// BayEffects is what the parts in the bays do together, apart from fuel tanks.
type BayEffects struct {
	Cargo, Hull, Shield float64 // added
	Speed, Turn, Fuel   float64 // multiplied
}

// BayEffects adds up the bays. Cargo holds count in full. Of the other kinds each further part adds
// less, but slows the ship or burns as much as the first.
func (s *Ship) BayEffects() BayEffects {
	e := BayEffects{Fuel: 1}
	var hull, shield, speed []float64
	slow, stiff := 0.0, 0.0
	for _, id := range s.Bays {
		m := Modules[id]
		e.Cargo += m.CargoBonus
		e.Fuel += m.FuelCost
		slow, stiff = slow+m.SpeedCost, stiff+m.TurnCost
		switch m.Slot {
		case SlotArmour:
			hull = append(hull, m.HullBonus)
		case SlotBooster:
			shield = append(shield, m.ShieldMax)
		case SlotThrusters:
			speed = append(speed, m.SpeedBonus)
		}
	}
	e.Hull, e.Shield = repeated(hull), repeated(shield)
	push, most := 1+repeated(speed), Rules.Fitting.MaxSlowdown
	e.Speed, e.Turn = push*(1-math.Min(slow, most)), push*(1-math.Min(stiff, most))
	return e
}

// WorstHazard is the most a system can have, and a ship can be rated for.
const WorstHazard = 5

// HazardRating is the shield, the hull and the best ward together. Further wards add nothing.
func (s *Ship) HazardRating() int {
	ward := 0
	for _, id := range s.Bays {
		if m := Modules[id]; m.Slot == SlotWard {
			ward = max(ward, m.HazardRating)
		}
	}
	return min(WorstHazard, s.CorePart(SlotShield).HazardRating+Hulls[s.Chassis].InnateHazardRating+ward)
}

// repeated adds up what parts of one kind give, the best in full.
func repeated(of []float64) float64 {
	slices.SortFunc(of, func(a, b float64) int { return cmp.Compare(b, a) })
	sum := 0.0
	for i, v := range of {
		sum += v * shareOf(Rules.Fitting.RepeatShares, i)
	}
	return sum
}

// Fitted lists every module in the ship, without starter modules.
func (s *Ship) Fitted() []string {
	var out []string
	for _, slot := range CoreSlots {
		if id := s.Core[slot]; id != "" {
			out = append(out, id)
		}
	}
	for _, id := range slices.Concat(s.Mounts, s.Bays) {
		if id != "" {
			out = append(out, id)
		}
	}
	return out
}

// Value is what the ship is worth to an insurer.
func (s *Ship) Value() int64 {
	v := GearValue(string(s.Chassis))
	for _, id := range s.Fitted() {
		v += GearValue(id)
	}
	return v
}
