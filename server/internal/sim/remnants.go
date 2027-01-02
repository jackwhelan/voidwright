package sim

import (
	"fmt"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// The sky goes round. A nebula or black hole that an event left lasts about three months, and then becomes a star
// again, which may burst one day. Nothing that anybody built is lost by it, and the colony of those who were saved
// stays. What comes from the galaxy's seed never changes.

// leaveRemnantLocked puts a nebula or black hole where a star was.
func (w *World) leaveRemnantLocked(c catalog.SkyChange) {
	c.UntilMs = c.AtMs + int64(w.skyRng(4).Range(catalog.Sky.RemnantDays[0], catalog.Sky.RemnantDays[1])*dayMs)
	w.sky.Changes = append(w.sky.Changes, c)
}

// stepRemnantsLocked tells of those that change soon, and turns back those whose time has come.
func (w *World) stepRemnantsLocked(now int64) {
	due := func(c catalog.SkyChange) bool {
		return c.UntilMs > 0 && (now >= c.UntilMs || !c.Warned && now >= c.UntilMs-int64(catalog.Sky.TurnWarnDays*dayMs))
	}
	if !slices.ContainsFunc(w.sky.Changes, due) {
		return
	}
	w.sky.Changes = slices.Clone(w.sky.Changes) // snapshots that are on their way hold the old one
	for i := range w.sky.Changes {
		c := &w.sky.Changes[i]
		switch {
		case !due(*c):
		case now >= c.UntilMs:
			w.turnBackLocked(c)
		default:
			c.Warned = true
			in := awayText(float64(c.UntilMs-now) / 1000)
			msg := fmt.Sprintf("The %s is gathering into a star. In %s it will be gone from your map.", c.Name, in)
			if c.Kind == catalog.SkyHole {
				msg = fmt.Sprintf("The black hole %s is fading. In %s it will be a star again, and fling no more ships.", c.Name, in)
			}
			w.tellSkyNewsLocked(msg)
			w.saveSkyLocked()
		}
	}
}

func (w *World) turnBackLocked(c *catalog.SkyChange) {
	star := w.stars[c.SystemID]
	line := skyLine{ChronicleLine: catalog.ChronicleLine{AtMs: c.UntilMs, Kind: catalog.SkyNova, Name: c.Name, SystemID: c.SystemID, End: catalog.SkyGathered}}
	msg := fmt.Sprintf("The %s has gathered into a star. %s shines again.", c.Name, star.Name)
	if c.Kind == catalog.SkyHole {
		line.End = catalog.SkyFaded
		msg = fmt.Sprintf("The black hole %s has faded. %s shines again.", c.Name, star.Name)
	}
	c.Was, c.Kind, c.AtMs, c.UntilMs, c.RadiusLY = c.Kind, catalog.SkyStar, c.UntilMs, 0, 0
	w.writeSkyLocked(line)
	w.changeSkyLocked()
	w.tellSkyNewsLocked(msg)
	w.saveSkyLocked()
}

func (w *World) tellSkyNewsLocked(msg string) {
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
			if c.UntilMs <= now+warn {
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
