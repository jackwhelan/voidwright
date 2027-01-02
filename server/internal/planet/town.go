package planet

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// Colonies are built hex by hex around their Hub. Every change is tried on a copy with TryTown, so a
// colony never has buildings that are cut off or without power.

func stageOf(op *catalog.OutpostState) catalog.StageDef { return catalog.Town.Stages[op.Stage] }

// Borders lists the hexes a colony may build on.
func Borders(op *catalog.OutpostState, s *Surface) []int {
	return Within(*op.Hex, stageOf(op).Border, s.Width, s.Height)
}

func BuildingAt(op *catalog.OutpostState, hex int) *catalog.Building {
	for i := range op.Buildings {
		if op.Buildings[i].Hex == hex {
			return &op.Buildings[i]
		}
	}
	return nil
}

// Settle shows a colony's owner all the ground it may ever build on.
func Settle(g *Ground, hex int) {
	stages := catalog.Town.Stages
	reach := stages[len(stages)-1].Border + max(catalog.Projects.Past, catalog.Ports.Past) + 1 // where a grand project or a spaceport may stand
	learn(g.Record, Within(hex, reach, g.Surface.Width, g.Surface.Height), knowRough|knowTerrain|knowDeposits|explored)
}

// SeeTown shows a pilot who lands in a colony the land around it, but not what lies under it.
func SeeTown(g *Ground, hex int) {
	stages := catalog.Town.Stages
	learn(g.Record, Within(hex, stages[len(stages)-1].Border+catalog.Ports.Past+3, g.Surface.Width, g.Surface.Height), knowRough|knowTerrain)
}

// Occupied is whether something of a colony stands on a hex.
func Occupied(op *catalog.OutpostState, hex, width int) bool {
	return op.Hex != nil && *op.Hex == hex || BuildingAt(op, hex) != nil || slices.Contains(op.Roads, hex) || op.Monument != nil && op.Monument.Hex == hex || op.Project != nil && Distance(op.Project.Hex, hex, width, true) <= 1 ||
		op.Port != nil && Distance(op.Port.Hex, hex, width, true) <= 1
}

// CheckSpot returns why nothing can stand on a hex, or "". Land between two colonies belongs to the
// one whose Hub is nearer, and to whoever builds first if both are as near.
func CheckSpot(op *catalog.OutpostState, s *Surface, others []*catalog.OutpostState, hex int) string {
	if hex < 0 || hex >= len(s.Terrain) || !slices.Contains(Borders(op, s), hex) {
		return "That is outside your borders."
	}
	if t := catalog.TerrainByChar[s.Terrain[hex]]; !t.Buildable {
		return "You cannot build on " + strings.ToLower(t.Name) + "."
	}
	if s.VaultHex == hex {
		return "A vault takes up that hex."
	}
	return checkFree(op, s, others, hex)
}

// checkFree is whether something stands on a hex, or another colony has a better claim to it.
func checkFree(op *catalog.OutpostState, s *Surface, others []*catalog.OutpostState, hex int) string {
	if Occupied(op, hex, s.Width) {
		return "Something stands there already."
	}
	for _, o := range others {
		if o.Hex != nil && o != op && (Occupied(o, hex, s.Width) || Distance(*o.Hex, hex, s.Width, true) < Distance(*op.Hex, hex, s.Width, true)) {
			return "That land belongs to the colony next door."
		}
	}
	return ""
}

// TryTown returns why a colony's buildings do not work together, or "".
func TryTown(op *catalog.OutpostState, s *Surface) string {
	stage := stageOf(op)
	if len(op.Buildings) > stage.Places {
		return fmt.Sprintf("A %s has room for %d buildings.", strings.ToLower(stage.Name), stage.Places)
	}
	count, rare := map[string]int{}, 0
	for _, b := range op.Buildings {
		def := catalog.BuildingsByID[b.Kind]
		if count[b.Kind]++; def.One && count[b.Kind] > 1 {
			return "A colony can have one " + def.Name + "."
		}
		if b.Kind != catalog.BuildingMine {
			continue
		}
		d, ok := s.Deposits[b.Hex]
		if !ok {
			return "A mine needs a deposit under it."
		}
		if tier := catalog.Resources[d.ResourceID].Tier; tier == 3 {
			rare++
		}
	}
	if n, most := count[catalog.BuildingMine], stage.Mines+op.Project.Works().Mines; n > most {
		return fmt.Sprintf("A %s can have %s.", strings.ToLower(stage.Name), plural(most, "mine"))
	}
	if rare > catalog.Town.RareMines {
		return fmt.Sprintf("A colony can have %s of rare ore.", plural(catalog.Town.RareMines, "mine"))
	}
	if !connected(op, s) {
		return "Every building must touch the Hub, another building or a road, in one group."
	}
	if w := TownWorks(op, s); w.PowerUsed > w.PowerMade {
		return fmt.Sprintf("Not enough power: %d of %d. Build or upgrade a Generator first.", w.PowerUsed, w.PowerMade)
	}
	return ""
}

func plural(n int, what string) string {
	if n == 1 {
		return "one " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

func connected(op *catalog.OutpostState, s *Surface) bool {
	reached := map[int]bool{*op.Hex: true}
	for next := []int{*op.Hex}; len(next) > 0; {
		at := next[0]
		next = next[1:]
		for _, h := range Neighbors(at, s.Width, s.Height, true) {
			if !reached[h] && Occupied(op, h, s.Width) {
				reached[h] = true
				next = append(next, h)
			}
		}
	}
	n := 1 + len(op.Buildings) + len(op.Roads)
	if op.Project != nil {
		n += catalog.ProjectHexes
	}
	if op.Port != nil {
		n += catalog.ProjectHexes
	}
	if op.Monument != nil {
		n++
	}
	return len(reached) == n
}

// TownWorks adds up what a colony's buildings do.
func TownWorks(op *catalog.OutpostState, s *Surface) catalog.ColonyWorks {
	d := catalog.Town
	out := catalog.ColonyWorks{Mines: map[catalog.ResourceID]float64{}}
	add := func(def catalog.BuildingDef, b catalog.Building) {
		power := catalog.At(def.Power, b.Level)
		if power > 0 {
			made := power
			if s.Vents[b.Hex] {
				power += int(float64(made) * d.VentPower)
			}
			if def.ID != catalog.BuildingHub {
				power += int(float64(made) * catalog.Colonies.Regions[op.Region].Power / 100)
			}
			out.PowerMade += power
		}
		out.PowerUsed -= min(0, power)
		out.Homes += catalog.At(def.Homes, b.Level)
		out.Jobs += catalog.At(def.Jobs, b.Level)
		out.Data += catalog.At(def.Data, b.Level)
		if food := catalog.At(def.Food, b.Level); food > 0 {
			water, fertile := 0.0, 0.0
			for _, h := range append(Neighbors(b.Hex, s.Width, s.Height, true), b.Hex) {
				if s.Terrain[h] == 'w' {
					water = d.FarmBesideWater
				}
				if s.Fertile[h] {
					fertile = d.FarmFertile
				}
			}
			out.Food += food * (1 + water + fertile)
		}
		out.Hazard += catalog.At(def.Hazard, b.Level)
	}
	hub := catalog.BuildingsByID[catalog.BuildingHub]
	add(hub, catalog.Building{Hex: *op.Hex, Kind: hub.ID, Level: 1})
	for _, b := range op.Buildings {
		def := catalog.BuildingsByID[b.Kind]
		add(def, b)
		out.Levels += b.Level
		mines, green, water := 0, 0, 0
		for _, h := range Neighbors(b.Hex, s.Width, s.Height, true) {
			if s.Terrain[h] == 'w' {
				water++
			}
			if o := BuildingAt(op, h); o != nil {
				switch o.Kind {
				case catalog.BuildingMine:
					mines++
				case "park":
					if b.Kind == "habitat" {
						green++
					}
				case "habitat":
					if b.Kind == "park" {
						green++
					}
				}
			}
		}
		morale := catalog.At(def.Morale, b.Level)
		switch b.Kind {
		case "park":
			if green+water > 0 {
				morale *= 2
			}
		case "habitat":
			if green+water > 0 {
				morale += d.MoraleBesideGreen
			}
			if mines > 0 {
				morale += d.MoraleBesideIndustry
			}
		case catalog.BuildingMine:
			dep := s.Deposits[b.Hex]
			out.Mines[dep.ResourceID] += d.MinePerHour[catalog.Resources[dep.ResourceID].Tier-1] * float64(dep.Size) *
				d.MineLevels[b.Level-1] * (1 + math.Min(d.MostBeside, float64(mines)*d.BesideMine)/100)
		}
		out.Morale += morale
	}
	if op.Port != nil {
		add(catalog.Ports.Building, catalog.Building{Hex: op.Port.Hex, Kind: catalog.Ports.Building.ID, Level: op.Port.Level})
		out.Levels += op.Port.Level
	}
	out.Hazard = min(catalog.WorstHazard, out.Hazard+catalog.Modules[op.Ward].HazardRating)
	great := op.Project.Works()
	out.Homes += great.Homes
	if great.Labs > 0 {
		out.Data *= great.Labs
	}
	for rid := range out.Mines {
		out.Mines[rid] *= 1 + great.Digs
	}
	out.Morale = math.Max(-d.MostMorale, math.Min(d.MostMorale, out.Morale))
	return out
}

// Rebuild works out again what a colony's buildings do, after they changed.
func Rebuild(op *catalog.OutpostState, s *Surface) {
	op.Works = TownWorks(op, s)
	op.StorageCapacity, op.DefenseLevel = 0, 0
	for _, b := range append([]catalog.Building{{Kind: catalog.BuildingHub, Level: 1}}, op.Buildings...) {
		def := catalog.BuildingsByID[b.Kind]
		op.StorageCapacity += catalog.At(def.Storage, b.Level)
		op.DefenseLevel += catalog.At(def.Defence, b.Level)
	}
	op.DefenseLevel = min(op.DefenseLevel, catalog.OutpostUpgradeMaxLevel(catalog.UpgradeDefense))
}

// WardShield is the Storm Shield of a colony, if it can hold a ward.
func WardShield(op *catalog.OutpostState) *catalog.Building {
	for i := range op.Buildings {
		if b := &op.Buildings[i]; b.Kind == "storm_shield" && b.Level >= catalog.BuildingLevels {
			return b
		}
	}
	return nil
}

// Needs lists what a colony's people want by now.
func Needs(op *catalog.OutpostState) []catalog.NeedDef {
	n := 0
	for n < len(catalog.Town.Needs) && catalog.Town.Needs[n].Stage <= op.Stage {
		n++
	}
	return catalog.Town.Needs[:n]
}

// PerHour is how much of a supply a colony uses.
func PerHour(op *catalog.OutpostState, n catalog.NeedDef) float64 {
	return op.Population / 100 / n.HoursPer100
}

// Comforts lists the extras a colony's people could enjoy by now.
func Comforts(op *catalog.OutpostState) (out []catalog.ComfortDef) {
	for _, c := range catalog.Town.Comforts {
		if c.Stage <= op.Stage {
			out = append(out, c)
		}
	}
	return out
}

// ComfortPerHour is how much of an extra a colony uses.
func ComfortPerHour(op *catalog.OutpostState, c catalog.ComfortDef) float64 {
	return op.Population / 100 / c.HoursPer100
}

// Comfort is how much more mines and labs make, and people earn, with the extras that a colony has.
func Comfort(op *catalog.OutpostState) (work, wages float64) {
	work, wages = 1, 1
	for _, c := range Comforts(op) {
		if _, has := op.Supplied[c.ID]; has {
			work, wages = work+c.Work, wages+c.Wages
		}
	}
	return work, wages
}

// Reserve is how much of a supply Collect leaves in a colony for its people.
func Reserve(op *catalog.OutpostState, rid catalog.ResourceID) int {
	for _, n := range Needs(op) {
		if n.ID == rid {
			return int(math.Ceil(PerHour(op, n) * catalog.Town.SupplyHours))
		}
	}
	for _, c := range Comforts(op) {
		if c.ID == rid {
			return int(math.Ceil(ComfortPerHour(op, c) * catalog.Town.SupplyHours))
		}
	}
	return 0
}

// PopulationCap is how many people a colony has homes for, within its stage.
func PopulationCap(op *catalog.OutpostState) float64 {
	return math.Min(stageOf(op).People+op.Project.Works().People, float64(op.Works.Homes))
}

// Staffed is the share of jobs that people fill, from 0 to 1.
func Staffed(op *catalog.OutpostState) float64 {
	if op.Works.Jobs == 0 {
		return 1
	}
	return math.Min(1, op.Population*catalog.Town.WorkersShare/float64(op.Works.Jobs))
}

// Grows is the food that a colony's farms grow in an hour.
func Grows(op *catalog.OutpostState) float64 {
	return op.Works.Food * Staffed(op) * WorkMult(op) * catalog.SpecialityMult(op.Speciality, catalog.WorkFarms)
}

// OutputBonus is what the planet, its region, morale, events and a speciality do to the mines. Together they
// add only so much.
func OutputBonus(op *catalog.OutpostState, p *Profile) float64 {
	bonus := float64(p.Effects.Output-100)/100 + MoraleMult(op) - 1
	if op.BoostSec > 0 {
		bonus += float64(op.BoostPercent) / 100
	}
	bonus += catalog.Colonies.Regions[op.Region].Mines / 100
	digs := catalog.SpecialityMult(op.Speciality, catalog.WorkMines)
	if digs > 1 {
		bonus += digs - 1
	}
	return math.Max(0, math.Min(1+catalog.Town.MostBonus/100, 1+bonus)) * math.Min(1, digs)
}

// Wages are what a colony earns its owner in an hour, after the upkeep of its buildings and its governor's pay.
func Wages(op *catalog.OutpostState, p *Profile) float64 {
	d := catalog.Town
	costs := float64(op.Works.Levels) * d.UpkeepPerLevel
	if op.Governor != nil {
		costs += catalog.Governors.PayPerHour
	}
	_, more := Comfort(op)
	more += catalog.At(catalog.Ports.Wages, Visitors(op)) * portMult(op)
	return math.Max(0, op.Population/100*d.WagePer100*catalog.SpecialityMult(op.Speciality, catalog.WorkWages)*float64(p.Effects.Wages)/100*more*MoraleMult(op)*MarginMult(op)*Care(op).Wages-costs)
}

// portMult is how much more a spaceport brings a colony that is there for trade.
func portMult(op *catalog.OutpostState) float64 {
	if catalog.Specialities[op.Speciality].More == catalog.WorkWages {
		return 1 + catalog.Colonies.Speciality.Port/100
	}
	return 1
}

// SupplyCap is how many people a colony can grow to with the supplies it has.
func SupplyCap(op *catalog.OutpostState) float64 {
	most := math.Inf(1)
	for _, n := range Needs(op) {
		if _, met := op.Supplied[n.ID]; !met {
			most = math.Min(most, n.Without)
		}
	}
	return most
}

// StepPeople lets people come, or leave if there are more than there are homes for. A colony without a
// supply can't grow past what it can hold without it, and after a while people above that leave.
func StepPeople(op *catalog.OutpostState, p *Profile, dt float64) {
	d, most := catalog.Town, PopulationCap(op)
	if op.Population > most {
		op.Population = math.Max(most, op.Population*(1-d.LeavePerHour*dt/3600))
		return
	}
	fed := SupplyCap(op)
	if op.Population >= fed {
		for _, n := range Needs(op) {
			if _, met := op.Supplied[n.ID]; !met && op.Short[n.ID] >= d.ShortHours && op.Population > n.Without {
				lack := 1.0 // fewer leave if farms feed most people
				if n.ID == catalog.ResourceFood {
					lack = math.Max(0, 1-Grows(op)/PerHour(op, n))
				}
				op.Population = math.Max(n.Without, op.Population*(1-d.ShortLeavePerHour*lack*dt/3600))
				return // no faster if more is missing
			}
		}
		return
	}
	if Asleep(op) || Care(op).Stuck {
		return
	}
	most = math.Min(most, fed)
	rate := math.Max(d.LeastGrowthPerHour, op.Population*d.GrowthPerHour) * (1 + catalog.At(catalog.Ports.Growth, Visitors(op))*portMult(op) + catalog.Colonies.Regions[op.Region].Growth/100) * float64(p.Effects.Growth) / 100 * float64(op.SiteGrowth) / 100 * MoraleMult(op)
	op.Population = math.Min(most, op.Population+rate*dt/3600)
}

// Moving up to the next stage: why not, or "".
func CheckStage(op *catalog.OutpostState, p *Profile, hardened bool) string {
	d := catalog.Town
	if op.Stage+1 >= len(d.Stages) {
		return "This colony cannot grow any further yet."
	}
	if now := stageOf(op); op.Population < now.People-0.5 {
		return fmt.Sprintf("A %s moves up once %.0f people live there.", strings.ToLower(now.Name), now.People)
	}
	if Care(op).Stuck {
		return "This colony is too run-down to grow. Repair it first."
	}
	if op.Stage >= 1 && !hardened && NeedsHardening(p) {
		return "Research Extreme Habitats to grow a town on a world like this."
	}
	if next := d.Stages[op.Stage+1]; next.Supplied {
		for _, n := range Needs(op) {
			if _, met := op.Supplied[n.ID]; !met {
				return fmt.Sprintf("Its people need %s before it becomes a %s.", catalog.Resources[n.ID].Name, next.Name)
			}
		}
	}
	return ""
}

func NeedsHardening(p *Profile) bool {
	return p.Gravity >= catalog.Town.HardGravity || p.World == catalog.Town.HardWorld
}
