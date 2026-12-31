package sim

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"hash/maphash"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

// Outposts, colonies and explored ground are saved in rows of their own (store.PlayerPart), and
// only when they changed. This file also finds who has settled on a planet.

type partKey struct{ kind, id string }

var partSeed = maphash.MakeSeed()

const (
	partUnsaved = 0 // to be saved again, whatever it is
	partGone    = 1 // deleted, and its row too
)

func partHash(js []byte) uint64 { return max(2, maphash.Bytes(partSeed, js)) }

// changedPartsLocked lists what differs from what was saved last, and counts it as saved.
func (ps *PlayerSession) changedPartsLocked() []store.PlayerPart {
	var out []store.PlayerPart
	check := func(key partKey, v any) {
		js, _ := json.Marshal(v)
		if h := partHash(js); ps.savedParts[key] != h {
			ps.savedParts[key] = h
			out = append(out, store.PlayerPart{OwnerID: ps.ID, Kind: key.kind, ID: key.id, JSON: string(js)})
		}
	}
	for i := range ps.Outposts {
		check(partKey{store.PartOutpost, ps.Outposts[i].ID}, &ps.Outposts[i])
	}
	for id := range ps.touchedGround {
		if rec := ps.PlanetRecords[id]; rec != nil {
			check(partKey{store.PartGround, id}, rec)
		}
	}
	clear(ps.touchedGround)
	for key, h := range ps.savedParts {
		if h != partGone && key.kind == store.PartOutpost && ps.outpost(key.id) == nil {
			ps.savedParts[key] = partGone
			out = append(out, store.PlayerPart{OwnerID: ps.ID, Kind: key.kind, ID: key.id})
		}
	}
	return out
}

// forgetSavedLocked makes the next save write everything again, because one has failed.
func (ps *PlayerSession) forgetSavedLocked() {
	for key := range ps.savedParts {
		ps.savedParts[key] = partUnsaved
	}
	for id := range ps.PlanetRecords {
		ps.touchedGround[id] = true
	}
}

// loadPartsLocked adds the saved rows to their players. A save from before there were rows still
// has everything in the player's own record, and moves over when it is next saved.
func (w *World) loadPartsLocked(ctx context.Context) (map[string][]store.PlayerPart, error) {
	all, err := w.store.LoadPlayerParts(ctx)
	if err != nil {
		return nil, err
	}
	byOwner := make(map[string][]store.PlayerPart)
	for _, p := range all {
		byOwner[p.OwnerID] = append(byOwner[p.OwnerID], p)
	}
	return byOwner, nil
}

// addPartsLocked fails if one cannot be read, so that nothing is saved over it.
func (ps *PlayerSession) addPartsLocked(parts []store.PlayerPart) error {
	for _, p := range parts {
		var err error
		switch p.Kind {
		case store.PartOutpost:
			var op catalog.OutpostState
			if err = json.Unmarshal([]byte(p.JSON), &op); err == nil {
				ps.Outposts = append(ps.Outposts, op)
			}
		case store.PartGround:
			var rec catalog.PlanetRecord
			if err = json.Unmarshal([]byte(p.JSON), &rec); err == nil {
				ps.PlanetRecords[p.ID] = &rec
			}
		default:
			slog.Warn("a saved part of a player is of an unknown kind", "player", p.OwnerID, "kind", p.Kind)
			continue
		}
		if err != nil {
			return fmt.Errorf("%s %s: %w", p.Kind, p.ID, err)
		}
		ps.savedParts[partKey{p.Kind, p.ID}] = partHash([]byte(p.JSON))
	}
	// In the order they were built, as rows come in any order.
	slices.SortStableFunc(ps.Outposts, func(a, b catalog.OutpostState) int { return cmp.Compare(outpostNumber(a.ID), outpostNumber(b.ID)) })
	return nil
}

func outpostNumber(id string) int {
	n, _ := strconv.Atoi(id[strings.LastIndexByte(id, '-')+1:])
	return n
}

// settleLocked records that a player has an outpost on a planet. All code that adds one calls it.
func (w *World) settleLocked(planetID string, ps *PlayerSession) {
	if !slices.Contains(w.settlers[planetID], ps) {
		w.settlers[planetID] = append(w.settlers[planetID], ps)
	}
}

func (w *World) unsettleLocked(ps *PlayerSession) {
	for i := range ps.Outposts {
		id := ps.Outposts[i].PlanetID
		w.settlers[id] = slices.DeleteFunc(slices.Clone(w.settlers[id]), func(o *PlayerSession) bool { return o == ps })
		if len(w.settlers[id]) == 0 {
			delete(w.settlers, id)
		}
	}
}

// holdingsOnLocked calls fn for each outpost and colony on a planet.
func (w *World) holdingsOnLocked(planetID string, fn func(ps *PlayerSession, op *catalog.OutpostState)) {
	for _, ps := range w.settlers[planetID] {
		for i := range ps.Outposts {
			if ps.Outposts[i].PlanetID == planetID {
				fn(ps, &ps.Outposts[i])
			}
		}
	}
}
