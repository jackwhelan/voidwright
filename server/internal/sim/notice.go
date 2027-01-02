package sim

import (
	"fmt"
	"math"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

// The Hive notices ships as big as its own. The longer a capital ship flies outside the Core, the more it knows, until
// a carrier comes for it. Docking and jumping on make it lose track. Leaving the ship in space for a small one does not.

const noticeSalt int32 = 20903

// stepNoticeLocked runs for every pilot online, wherever they are.
func (w *World) stepNoticeLocked(ps *PlayerSession, dt float64) {
	p, r := &ps.Player, catalog.Encounters.Notice
	big := catalog.Hulls[p.HullID].Pilots >= r.Pilots
	flying := big && p.DockedStationID == nil && p.JumpTransit == nil
	left := leftInSpace(ps)
	if p.NoticeIn > 0 {
		if !flying && left == nil {
			p.Notice, p.NoticeIn = 0, 0
			w.pushEvent(ps, "success", "The Hive lost your trail.")
		} else if p.NoticeIn -= dt; p.NoticeIn <= 0 {
			p.Notice, p.NoticeIn = 0, 0
			w.sendHunterLocked(ps)
		}
		return
	}
	star := w.stars[ps.CurrentSystemID]
	switch {
	case left != nil:
		// It learns nothing new, and forgets nothing.
	case !flying:
		if p.JumpTransit == nil {
			p.Notice = math.Max(0, p.Notice-dt/r.EmptySec)
		}
	case star.Security == catalog.SecurityCore || ps.inCombat() || w.hiveAwakeLocked(star.ID):
		// It has other worries.
	default:
		if p.Notice += dt / r.FillSec; p.Notice >= 1 {
			w.warnOfHunterLocked(ps)
		}
	}
}

// leftInSpace is the big ship that a pilot has left in open space in the system they are in, or nil. What they fly or where
// they dock meanwhile does not hide it.
func leftInSpace(ps *PlayerSession) *catalog.Ship {
	p := &ps.Player
	if catalog.Hulls[p.HullID].Pilots >= catalog.Encounters.Notice.Pilots || p.JumpTransit != nil {
		return nil
	}
	for i := range p.Ships {
		s := &p.Ships[i]
		if catalog.Hulls[s.Chassis].Pilots >= catalog.Encounters.Notice.Pilots && !s.Crippled && s.Place != nil && s.Place.SystemID == ps.CurrentSystemID && s.Place.StationID == "" {
			return s
		}
	}
	return nil
}

func (w *World) warnOfHunterLocked(ps *PlayerSession) {
	r := catalog.Encounters.Notice
	ps.Player.Notice, ps.Player.NoticeIn = 1, r.WarnSec
	w.pushEvent(ps, "danger", fmt.Sprintf("The Hive has found your %s! A carrier arrives in %.0f seconds. Dock, jump or get ready.", catalog.Hulls[ps.Player.HullID].Name, r.WarnSec))
}

// hiveAwakeLocked says whether pilots fight a nest, a stronghold or a named hunter in a system.
func (w *World) hiveAwakeLocked(sysID string) bool {
	n := w.nestInLocked(sysID)
	return n != nil && n.awake() || slices.ContainsFunc(w.strongholds, func(h *stronghold) bool { return h.SystemID == sysID && h.awake() }) ||
		slices.ContainsFunc(w.named, func(h *namedHunter) bool { return h.fight != nil && h.fight.sysID == sysID })
}

// sendHunterLocked brings a Hive carrier with escorts, as strong as the pilots who are there.
func (w *World) sendHunterLocked(ps *PlayerSession) {
	r, p := catalog.Encounters.Notice, &ps.Player
	inst := w.ensureSystem(ps.CurrentSystemID)
	here := w.pilotsAtLocked(ps.CurrentSystemID)
	strength, x, y := strengthOfAll(here), p.X, p.Y
	if s := leftInSpace(ps); s != nil { // it comes for the big ship, and is as strong as if its captain were at the helm
		x, y = s.Place.X, s.Place.Y
		strength += catalog.Hulls[s.Chassis].Pilots
		if slices.Contains(here, ps) {
			strength -= strengthOf(ps)
		} else {
			here = append(here, ps)
		}
	}
	strength = math.Min(strength, float64(catalog.Encounters.Nest.MaxPilots))
	group := append([]string{catalog.Encounters.Nest.Boss}, r.Drones...)
	for i := range int((strength - r.Pilots) * 1.5) {
		group = append(group, r.Extra[i%len(r.Extra)])
	}
	rng := prng.NewSeededRng(prng.HashCoords(inst.State.Star.Seed, int32(w.simTime), 0, noticeSalt))
	from := rng.Range(0, math.Pi*2)
	for i, dr := range w.addVisitorsLocked(inst, rng, group, x+math.Cos(from)*r.Distance, y+math.Sin(from)*r.Distance, x, y, "") {
		dr.AlertLeft, dr.AlertedBy = catalog.Encounters.Ambush.AlertSec, ps.ID
		if i == 0 {
			dr.Name = catalog.DroneTypes[dr.Variant].Name
			dr.Hull, dr.Shield = r.HullPerPilot*strength, r.ShieldPerPilot*strength
			dr.MaxHull, dr.MaxShield, dr.MineCooldown = dr.Hull, dr.Shield, r.LaunchSec
		}
	}
	w.tellLocked(here, "danger", "A Hive carrier attacks! Its Snare keeps you from jumping and docking.")
}

// stepHuntersLocked makes carriers that came for a ship launch drones while they hunt. A nest looks after its own.
func (w *World) stepHuntersLocked(inst *SystemInstance, dt float64) {
	r := catalog.Encounters.Notice
	for i := range inst.State.Drones {
		dr := &inst.State.Drones[i]
		if dr.Variant != catalog.Encounters.Nest.Boss || dr.CallID != "" || !dr.Hunting {
			continue
		}
		if dr.MineCooldown -= dt; dr.MineCooldown > 0 {
			continue
		}
		dr.MineCooldown = r.LaunchSec
		out := 0
		for _, o := range inst.State.Drones {
			if o.Launched && o.CallID == "" {
				out++
			}
		}
		if out+len(r.Launch) > r.MaxLaunched {
			continue
		}
		x, y, alert, by := dr.X, dr.Y, dr.AlertLeft, dr.AlertedBy
		rng := prng.NewSeededRng(prng.HashCoords(inst.State.Star.Seed, int32(w.simTime), 1, noticeSalt))
		for _, d := range w.addVisitorsLocked(inst, rng, r.Launch, x, y, x, y, "") {
			d.Launched, d.AlertLeft, d.AlertedBy = true, alert, by
		}
		return // the list has changed
	}
}

// loseTrailLocked is a finished jump, after which the Hive knows less.
func loseTrail(p *catalog.PlayerState) {
	p.Notice = math.Max(0, p.Notice-catalog.Encounters.Notice.JumpShare)
}
