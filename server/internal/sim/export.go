package sim

import (
	"context"
	"encoding/json"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// Deed is something in the shared galaxy that keeps a player's name.
type Deed struct {
	What  string `json:"what"`
	Where string `json:"where,omitempty"`
	Units int    `json:"units,omitempty"`
}

// ExportPilot returns a player's own state as it is saved, and where else their name stands. It leaves
// out what the game still hides from them. It also saves them, so that the database is up to date
// once ConfirmSaves returns.
func (w *World) ExportPilot(id string) (pilot map[string]any, deeds []Deed, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	ps := w.players[id]
	if ps == nil {
		return nil, nil, ErrPlayerNotFound
	}
	w.savePlayerLocked(context.Background(), ps)
	js, _, err := w.marshalPlayerState(ps)
	if err != nil {
		return nil, nil, err
	}
	if err := json.Unmarshal([]byte(js), &pilot); err != nil {
		return nil, nil, err
	}
	if trip, ok := pilot["expedition"].(map[string]any); ok {
		delete(trip, "under") // the whole cave, explored or not
	}
	if raids, ok := pilot["raids"].(map[string]any); ok {
		delete(raids, "clock") // when the next one comes
	}
	delete(pilot, "awayPlan") // the same
	delete(pilot, "friendRequests")
	pilot["friends"] = w.friendsExportLocked(ps)
	return pilot, w.deedsLocked(id), nil
}

func (w *World) deedsLocked(id string) []Deed {
	deeds := []Deed{}
	helped := func(what, where string, helpers []catalog.RelayHelper) {
		for _, h := range helpers {
			if h.ID == id {
				deeds = append(deeds, Deed{what, where, h.Units})
			}
		}
	}
	for sysID, r := range w.landmarkState.Relays {
		helped("helped repair a relay", sysID, r.Helpers)
	}
	project := func(op *catalog.OutpostState) {
		if op.Project != nil {
			helped("helped with a grand project", op.PlanetID, op.Project.Helpers)
		}
	}
	for _, ps := range w.players {
		for i := range ps.Outposts {
			project(&ps.Outposts[i])
		}
		for _, s := range ps.Player.Sites {
			helped("helped build a "+catalog.Hulls[s.Chassis].Name, s.SystemID, s.Helpers)
		}
		for _, s := range ps.Player.Ships { // where it is now is for its owner to know
			helped("helped build a "+catalog.Hulls[s.Chassis].Name, "", s.Helpers)
		}
	}
	for _, t := range w.towns {
		for _, stage := range t.Founders {
			for _, f := range stage.By {
				if f.ID == id {
					deeds = append(deeds, Deed{What: "helped a colony grow", Where: t.op.PlanetID})
				}
			}
		}
	}
	for _, h := range w.named {
		for _, f := range h.ScarBy {
			if f.ID == id {
				deeds = append(deeds, Deed{What: "scarred the Hive hunter " + h.Name, Where: h.SystemID})
			}
		}
		if h.fight != nil && h.fight.damage[id] > 0 {
			deeds = append(deeds, Deed{What: "fights the Hive hunter " + h.Name, Where: h.fight.sysID, Units: int(h.fight.damage[id])})
		}
	}
	for _, l := range w.sky.Chronicle {
		for _, f := range l.Who {
			if f.ID == id {
				deeds = append(deeds, Deed{What: "helped at a " + skyWord[l.Kind], Where: l.SystemID})
			}
		}
	}
	if e := w.sky.Now; e != nil && e.Parts[id] != nil && e.Parts[id].total() > 0 {
		deeds = append(deeds, Deed{What: "helps at a " + skyWord[e.Kind], Where: e.sys(), Units: int(e.Parts[id].total())})
	}
	for _, l := range w.lost {
		project(&l.Colony)
		if l.Former == id {
			deeds = append(deeds, Deed{What: "lost a colony", Where: l.Colony.PlanetID})
		}
	}
	return deeds
}
