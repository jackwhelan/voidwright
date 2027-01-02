package sim

import (
	"fmt"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// The sky goes round. A nebula or black hole that an event left lasts about three months, and then becomes a star
// again, which may burst one day. That is as dangerous to places around it as the burst was, as in blast.go. The colony
// of those who were saved stays. What comes from the galaxy's seed never changes.

// leaveRemnantLocked puts a nebula or black hole where a star was.
func (w *World) leaveRemnantLocked(c catalog.SkyChange) {
	c.UntilMs = c.AtMs + int64(w.skyRng(4).Range(catalog.Sky.RemnantDays[0], catalog.Sky.RemnantDays[1])*dayMs)
	w.sky.Changes = append(w.sky.Changes, c)
}

// stepRemnantsLocked tells of those that change soon, and turns back those whose time has come. There is always a full
// week between the two, also if the game was closed.
func (w *World) stepRemnantsLocked(now int64) {
	warn := int64(catalog.Sky.TurnWarnDays * dayMs)
	due := func(c catalog.SkyChange) bool {
		return c.UntilMs > 0 && (c.Warned && now >= c.UntilMs || !c.Warned && now >= c.UntilMs-warn)
	}
	if !slices.ContainsFunc(w.sky.Changes, due) {
		return
	}
	w.sky.Changes = slices.Clone(w.sky.Changes) // snapshots that are on their way hold the old one
	for i := range w.sky.Changes {
		if c := &w.sky.Changes[i]; due(*c) {
			if c.Warned {
				w.turnBackLocked(c)
			} else {
				c.Warned, c.UntilMs = true, max(c.UntilMs, now+warn)
				w.warnOfTurnLocked(c)
			}
		}
	}
	w.findRisksLocked()
	w.saveSkyLocked()
}

func (w *World) warnOfTurnLocked(c *catalog.SkyChange) {
	d := skyDanger{w.stars[c.SystemID], c.Kind, c.UntilMs}
	w.findRisksLocked()
	in := awayText(float64(c.UntilMs-w.now().UnixMilli()) / 1000)
	msg := fmt.Sprintf("The %s is gathering into a star. In %s it will be gone from your map.", c.Name, in)
	if c.Kind == catalog.SkyHole {
		msg = fmt.Sprintf("The black hole %s is fading. In %s it will be a star again, and fling no more ships.", c.Name, in)
	}
	for _, ps := range w.players {
		if at := w.openRisksLocked(ps, c.SystemID); ps.Online && len(at) > 0 {
			w.pushEvent(ps, "danger", fmt.Sprintf("A star will be born at %s in %s, and would destroy %s. Shield your places under Jobs or Empire.", d.star.Name, in, riskNames(at)))
		} else if ps.Online && readyForSky(ps) {
			w.pushEvent(ps, "info", msg)
		}
	}
	w.warnAwayLocked(d)
}

func (w *World) turnBackLocked(c *catalog.SkyChange) {
	star := w.stars[c.SystemID]
	w.strikePlacesLocked(skyDanger{star: star, cause: c.Kind})
	line := skyLine{ChronicleLine: catalog.ChronicleLine{AtMs: c.UntilMs, Kind: catalog.SkyNova, Name: c.Name, SystemID: c.SystemID, End: catalog.SkyGathered}}
	msg := fmt.Sprintf("The %s has gathered into a star. %s shines again.", c.Name, star.Name)
	if c.Kind == catalog.SkyHole {
		line.End = catalog.SkyFaded
		msg = fmt.Sprintf("The black hole %s has faded. %s shines again.", c.Name, star.Name)
	}
	c.Was, c.Kind, c.AtMs, c.UntilMs, c.RadiusLY = c.Kind, catalog.SkyStar, c.UntilMs, 0, 0
	w.writeSkyLocked(line)
	w.changeSkyLocked()
	for _, ps := range w.players {
		if ps.Online && readyForSky(ps) {
			w.pushEvent(ps, "info", msg)
		}
	}
}

// turnSkyForTestLocked brings every nebula and black hole from an event to a week before its end, and then to it.
func (w *World) turnSkyForTestLocked() (string, *CmdError) {
	now, warn := w.now().UnixMilli(), int64(catalog.Sky.TurnWarnDays*dayMs)
	n, over := 0, false
	w.sky.Changes = slices.Clone(w.sky.Changes)
	for i := range w.sky.Changes {
		if c := &w.sky.Changes[i]; c.UntilMs > 0 {
			n++
			if c.Warned {
				c.UntilMs, over = now, true
			} else {
				c.UntilMs = now + warn
			}
		}
	}
	if n == 0 {
		return "", &CmdError{Code: "FORBIDDEN", Message: "No star has left anything yet. Make one burst, and do your part before it does."}
	}
	w.stepRemnantsLocked(now)
	if over {
		return "It is a star again. Look at your map, and at the chronicle under In the sky.", nil
	}
	return "It changes back in a week. Use this again to see it happen.", nil
}
