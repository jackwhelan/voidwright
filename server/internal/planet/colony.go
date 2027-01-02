package planet

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

// InitOutpost sets the part of an outpost's state that depends on where it stands.
func InitOutpost(op *catalog.OutpostState, p *Profile) {
	op.BuildPercent, op.SiteGrowth, op.Morale = p.Effects.Build, 100, catalog.Planets.Colony.StartMorale
}

// CheckSettlement returns why a colony cannot go on a hex, or "".
func CheckSettlement(g *Ground, hex int, others []int) string {
	if hex < 0 || hex >= len(g.Record.Known) || !knows(g.Record, hex, explored) {
		return "Explore the ground with a rover before settling on it."
	}
	if t := g.terrain(hex); !t.Buildable {
		return "You cannot build on " + strings.ToLower(t.Name) + "."
	}
	if g.Surface.VaultHex == hex {
		return "A vault takes up that hex."
	}
	least := catalog.Planets.Settlement.MinDistance
	if slices.ContainsFunc(others, func(o int) bool { return Distance(o, hex, g.Surface.Width, true) < least }) {
		return fmt.Sprintf("Settlements must be at least %d hexes apart.", least)
	}
	return ""
}

// TakenShare is how much of the land that could be built on is too close to a Hub for another one.
func TakenShare(s *Surface, hubs []int) float64 {
	near := make([]bool, len(s.Terrain))
	for _, hub := range hubs {
		for _, h := range Within(hub, catalog.Planets.Settlement.MinDistance-1, s.Width, s.Height) {
			near[h] = true
		}
	}
	land, taken := 0, 0
	for h, t := range []byte(s.Terrain) {
		if catalog.TerrainByChar[t].Buildable {
			land++
			if near[h] {
				taken++
			}
		}
	}
	return float64(taken) / float64(max(1, land))
}

func MoraleMult(op *catalog.OutpostState) float64 {
	if op.Tier != catalog.OutpostTierColony {
		return 1
	}
	return catalog.Planets.Colony.OutputAtZero + op.Morale*catalog.Planets.Colony.OutputPerMorale
}

func eventRng(op *catalog.OutpostState, p *Profile, what string) *prng.SeededRng {
	return prng.NewSeededRng(prng.HashString(fmt.Sprintf("%d:%s:%s:%d", p.Seed, op.ID, what, op.EventCount)))
}

func ScheduleEvent(op *catalog.OutpostState, p *Profile) {
	c := catalog.Planets.Colony
	op.EventCount++
	minutes := eventRng(op, p, "when").Int(c.EventMinMinutes, c.EventMaxMinutes)
	op.NextEventSec = float64(minutes * 60 * (100 - p.Risk) / 100)
}

// RestingMorale is where morale settles by itself.
func RestingMorale(op *catalog.OutpostState) float64 {
	needs := Needs(op)
	met := 0
	for _, n := range needs {
		if _, ok := op.Supplied[n.ID]; ok {
			met++
		}
	}
	return catalog.Planets.Colony.MoraleFloor + op.Works.Morale + op.Variety + catalog.Colonies.Regions[op.Region].Morale + catalog.Town.NeedsMorale*float64(met)/float64(max(1, len(needs))) +
		catalog.Lives.StayMorale*float64(op.Settled)
}

// MoraleLoss is how much morale people lose each hour: less where life is comfortable.
func MoraleLoss(p *Profile) float64 {
	c := catalog.Planets.Colony
	return c.MoraleLossPerHour - float64(p.Habitability)*c.MoraleKeptPerComfort
}

// StepColony runs a colony's clock. It returns a message when something needs the owner or was
// decided without them.
func StepColony(op *catalog.OutpostState, p *Profile, pl catalog.PlanetBody, dt float64) string {
	c := catalog.Planets.Colony
	if rest := RestingMorale(op); op.Morale > rest {
		op.Morale = math.Max(rest, op.Morale-MoraleLoss(p)*dt/3600)
	} else {
		op.Morale = math.Min(rest, op.Morale+catalog.Town.MoraleGainPerHour*dt/3600)
	}
	op.Morale = math.Max(op.Morale, op.Project.Works().LeastMorale)
	op.BoostSec = math.Max(0, op.BoostSec-dt)
	if op.Governor != nil {
		return "" // councils take the place of events
	}
	if op.Event != nil {
		if op.Event.SecLeft -= dt; op.Event.SecLeft > 0 {
			return ""
		}
		def := catalog.ColonyEvents[op.Event.ID]
		r := AnswerEvent(op, p, pl, def.Safe)
		op.Morale = math.Max(0, op.Morale+c.IgnoredMorale)
		op.OwnHand = false
		return fmt.Sprintf("%s: nobody answered %q, and people noticed. %s", op.PlanetName, def.Name, r.Message)
	}
	if op.NextEventSec -= dt; op.NextEventSec > 0 {
		return ""
	}
	defs := make([]catalog.ColonyEventDef, 0, len(catalog.Planets.Events))
	for _, e := range catalog.Planets.Events {
		if e.Trait == "" || slices.Contains(p.Traits, e.Trait) {
			defs = append(defs, e)
		}
	}
	def := pickWeighted(eventRng(op, p, "what"), defs, func(e catalog.ColonyEventDef) int { return e.Weight })
	op.Event = &catalog.ColonyEvent{ID: def.ID, SecLeft: c.EventAnswerHours * 3600}
	return op.PlanetName + ": " + def.Name + ". The colony needs a decision."
}

// EventChoice is nil if the colony is not waiting for that choice.
func EventChoice(op *catalog.OutpostState, choice int) *catalog.EventChoice {
	if op.Event == nil {
		return nil
	}
	choices := catalog.ColonyEvents[op.Event.ID].Choices
	if choice < 0 || choice >= len(choices) {
		return nil
	}
	return &choices[choice]
}

// mostOre is the ore a colony has most of.
func mostOre(op *catalog.OutpostState) (best catalog.ResourceID) {
	for _, id := range catalog.ResourceOrder {
		if catalog.Resources[id].Group == "ore" && op.Storage[id] > op.Storage[best] {
			best = id
		}
	}
	return best
}

// AnswerEvent acts on a choice. The caller takes its credits; ore comes out of the colony's own storage.
func AnswerEvent(op *catalog.OutpostState, p *Profile, pl catalog.PlanetBody, choice int) Result {
	option := EventChoice(op, choice)
	if option == nil {
		return refuse("There is nothing to decide.")
	}
	if ore := mostOre(op); option.Ore > 0 {
		if op.Storage[ore] < option.Ore {
			return refuse("The colony needs %d units of one ore in storage for that.", option.Ore)
		}
		op.Storage[ore] -= option.Ore
	}
	rng := eventRng(op, p, fmt.Sprintf("answer%d", choice))
	out := pickWeighted(rng, option.Outcomes, func(o catalog.EventOutcome) int { return o.Weight })
	op.Morale = math.Max(0, math.Min(100, op.Morale+out.Morale))
	op.Population = math.Max(1, op.Population*(100+out.Population)/100)
	if out.Storage != 0 {
		for id, n := range op.Storage {
			if id == catalog.Town.Care.Part {
				continue // kept apart, for repairs
			}
			op.Storage[id] = n * (100 + out.Storage) / 100
		}
	}
	if out.BoostPercent != 0 {
		op.BoostPercent, op.BoostSec = out.BoostPercent, out.BoostHours*3600
	}
	var got []string
	for _, l := range rollLoot(rng, out.Loot, pl) {
		op.Storage[l.id] += l.n
		got = append(got, fmt.Sprintf("%d %s", l.n, catalog.Resources[l.id].Name))
	}
	op.Event = nil
	ScheduleEvent(op, p)
	r := Result{Message: out.Text, Severity: "success"}
	if len(got) > 0 {
		r.Message += " Stored " + strings.Join(got, ", ") + "."
	}
	if out.Morale < 0 {
		r.Severity = "warn"
	}
	return r
}
