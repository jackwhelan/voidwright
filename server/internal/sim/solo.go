package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

// Solo runs this same world on the player's own device, with one pilot in it. A server never
// stops, but solo does, so this file saves what a server only keeps in memory and catches up
// on the time in between.

const (
	soloStateKey = "solo"
	soloChunkSec = 4.0
	soloCareSec  = 3600.0
	// A device with a wrong clock may say that years have passed.
	soloMostAwaySec = 366 * 24 * 3600.0
)

// soloState is saved as one value.
type soloState struct {
	SavedAtMs int64                                                 `json:"savedAtMs"`
	Markets   map[string]map[catalog.ResourceID]float64             `json:"markets"`
	Reserves  map[string]map[catalog.ResourceID]*catalog.OreReserve `json:"reserves"`
}

// EnterSolo brings the only pilot into the world, making them if this is a new game, and
// catches up on the time since the last SaveSolo.
func (w *World) EnterSolo(id, callsign string) error {
	ctx := context.Background()
	w.mu.Lock()
	w.solo = true
	w.mu.Unlock()
	if !w.HasPlayer(id) {
		js, err := w.RegisterNewPlayer(id, callsign)
		if err != nil {
			return err
		}
		if w.store != nil {
			// Refused if there is a save that could not be read, so that a new pilot never replaces it.
			if err := w.store.CreatePlayer(ctx, store.PlayerRecord{ID: id, Callsign: callsign, CurrentSystemID: catalog.CoreHomeSystemID, StateJSON: js}); err != nil {
				return fmt.Errorf("the saved pilot cannot be read: %w", err)
			}
		}
		w.mu.Lock()
		ps := w.players[id]
		ps.Events = ps.Events[:0]
		w.pushEvent(ps, "info", "Solo game started.")
		w.mu.Unlock()
	}
	// Nobody else's credits need protecting, so the exchange always buys the normal amount.
	if _, err := w.SetAllowance(100); err != nil {
		return err
	}
	if w.store != nil {
		js, err := w.store.LoadWorldState(ctx, soloStateKey)
		if err != nil {
			return err
		}
		if js != "" {
			var st soloState
			if err := json.Unmarshal([]byte(js), &st); err != nil {
				return fmt.Errorf("saved markets: %w", err)
			}
			w.mu.Lock()
			if st.Markets != nil {
				w.markets = st.Markets
			}
			if st.Reserves != nil {
				w.reserves = st.Reserves
			}
			away := float64(w.now().UnixMilli()-st.SavedAtMs) / 1000
			w.catchUpSoloLocked(w.players[id], away)
			w.mu.Unlock()
		}
	}
	w.SetPlayerOnline(id, true)
	return nil
}

// catchUpSoloLocked plays the hours the game was closed. Production counts the pilot as away, so it stops
// at its usual limit. Research, workshops and building sites were caught up in full when the save was opened.
func (w *World) catchUpSoloLocked(ps *PlayerSession, sec float64) {
	if sec <= 0 {
		return
	}
	if ps.Player.JumpTransit != nil {
		ps.Player.JumpTransit.Elapsed += sec
	}
	queue, jobs, sites, credits := ps.ResearchQueue, ps.Jobs, ps.Player.Sites, ps.Player.Credits
	ps.ResearchQueue, ps.Jobs, ps.Player.Sites = nil, nil, nil
	if ps.OfflineSec == 0 {
		ps.Raids.Away = 0
	}
	busy := min(sec, catalog.Rules.Player.OfflineHours*3600)
	for left := busy; left > 1e-6; left -= soloChunkSec {
		w.behindSec = left + max(0, sec-busy)
		w.stepMacroLocked(min(left, soloChunkSec))
	}
	// After that everything rests, but colonies still wear down and governors still wait for their council.
	for left := min(sec, soloMostAwaySec) - busy; left > 1e-6; left -= soloCareSec {
		dt := min(left, soloCareSec)
		ps.OfflineSec += dt
		w.behindSec = left - dt
		w.stepGovernorsLocked(ps, dt)
		w.stepCareLocked(ps, dt)
		w.stepRaidClockLocked(ps, dt)
	}
	w.behindSec = 0
	ps.ResearchQueue, ps.Jobs, ps.Player.Sites = queue, jobs, sites
	if sec >= 60 && len(ps.Outposts)+len(ps.FleetShips) > 0 {
		msg := fmt.Sprintf("While you were away (%s), your outposts and AI ships kept working", awayText(sec))
		if d := ps.Player.Credits - credits; d != 0 {
			msg += fmt.Sprintf(": %s cr", signed(d))
		}
		w.pushEvent(ps, "success", msg+".")
	}
}

// ResumeSolo catches up on the time in which the device let the game sleep, or it was paused.
func (w *World) ResumeSolo(id string, sec float64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if ps := w.players[id]; ps != nil {
		sec = min(sec, soloMostAwaySec)
		w.stepResearchLocked(ps, sec)
		w.stepJobsLocked(ps, sec)
		w.stepSitesLocked(ps, sec)
		w.leaveSoloLocked(ps, 0, sec)
	}
}

// leaveSoloLocked plays as if the pilot closed the game for a while, after being away for some time before.
func (w *World) leaveSoloLocked(ps *PlayerSession, before, sec float64) (away float64) {
	online := ps.Online
	ps.Online, ps.OfflineSec = false, before
	w.catchUpSoloLocked(ps, sec)
	away = ps.OfflineSec
	welcomeBack(ps)
	w.restFromRaidsLocked(ps)
	ps.Online, ps.OfflineSec = online, 0
	return away
}

func awayText(sec float64) string {
	if sec < 3600 {
		return fmt.Sprintf("%.0f min", sec/60)
	}
	return fmt.Sprintf("%.0f h", sec/3600)
}

func signed(n int64) string {
	if n < 0 {
		return "-" + commas(-n)
	}
	return "+" + commas(n)
}

// SaveSolo saves the pilot, the system they are in, and what a server keeps only in memory.
// Everything else is saved when it changes. It returns once the store has it all.
func (w *World) SaveSolo(id string) {
	defer w.WaitForSaves()
	w.mu.Lock()
	defer w.mu.Unlock()
	ps, ctx := w.players[id], context.Background()
	if ps == nil || w.store == nil {
		return
	}
	w.saveTownsLocked()
	w.saveSkyLocked()
	w.savePlayerLocked(ctx, ps)
	w.saveSystemDeltaLocked(ctx, ps.CurrentSystemID)
	js, _ := json.Marshal(soloState{SavedAtMs: w.now().UnixMilli(), Markets: w.markets, Reserves: w.reserves})
	w.saved("solo state", w.store.SaveWorldState(ctx, soloStateKey, string(js)))
}

// onServer is text that only makes sense where there are other pilots, with what to say instead in a solo game.
func (w *World) onServer(text string, solo ...string) string {
	if w.solo {
		return strings.Join(solo, "")
	}
	return text
}
