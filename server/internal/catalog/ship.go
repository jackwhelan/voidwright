package catalog

import (
	"math"
	"slices"
)

// CoreSlots are the places every ship has one of.
var CoreSlots = []ModuleSlot{SlotDrive, SlotShield, SlotScanner}

// StarterModule is the free module a ship works with while nothing of that kind is fitted.
func StarterModule(slot ModuleSlot) string { return string(slot) + "_t1" }

// IsStarter is true for the modules that are free, never counted and never lost.
func IsStarter(id string) bool { return id == StarterModule(Modules[id].Slot) }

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

// Weapon is the one weapon a ship has.
func (s *Ship) Weapon() ModuleDef {
	for _, id := range s.Mounts {
		if m := Modules[id]; m.Slot == SlotWeapon {
			return m
		}
	}
	return Modules[StarterModule(SlotWeapon)]
}

// Mining adds up the lasers. The best counts in full and decides the range.
func (s *Ship) Mining() (yield, reach float64) {
	lasers := make([]ModuleDef, 0, len(s.Mounts))
	for _, id := range s.Mounts {
		if m := Modules[id]; m.Slot == SlotMining {
			lasers = append(lasers, m)
		}
	}
	if len(lasers) == 0 {
		lasers = append(lasers, Modules[StarterModule(SlotMining)])
	}
	slices.SortFunc(lasers, func(a, b ModuleDef) int {
		if a.MiningYieldPerSec > b.MiningYieldPerSec {
			return -1
		} else if a.MiningYieldPerSec < b.MiningYieldPerSec {
			return 1
		}
		return 0
	})
	shares := Rules.Fitting.RepeatShares
	for i, m := range lasers {
		yield += m.MiningYieldPerSec * shares[min(i, len(shares)-1)]
	}
	return yield, lasers[0].MiningRange
}

// FuelCapacity is that of all tanks together, or of the starter tank if there are none.
func (s *Ship) FuelCapacity() float64 {
	fuel := 0.0
	for _, id := range s.Bays {
		fuel += Modules[id].FuelCapacity
	}
	return math.Max(fuel, Modules[StarterModule(SlotTank)].FuelCapacity)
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
