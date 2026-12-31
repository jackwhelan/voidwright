package sim

import (
	"context"
	"encoding/json"
)

const lastRunKey = "lastRun"

// LastRun is when a server last had this world open.
type LastRun struct {
	AtMs    int64 `json:"atMs"`
	Stopped bool  `json:"stopped,omitempty"` // it was told to stop, and did not crash
}

// LastRun returns what was saved before this server opened the world, if it is asked before MarkRunning.
func (w *World) LastRun(ctx context.Context) (last LastRun, err error) {
	if w.store == nil {
		return last, nil
	}
	js, err := w.store.LoadWorldState(ctx, lastRunKey)
	if err != nil || js == "" {
		return last, err
	}
	return last, json.Unmarshal([]byte(js), &last)
}

// MarkRunning records that the world is open now. As it writes, it also shows whether saving works
// while nobody plays.
func (w *World) MarkRunning() { w.markRun(false) }

// MarkStopped records that the server is about to stop as it should.
func (w *World) MarkStopped() { w.markRun(true) }

func (w *World) markRun(stopped bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.store != nil {
		js, _ := json.Marshal(LastRun{AtMs: w.now().UnixMilli(), Stopped: stopped})
		w.saved("last run", w.store.SaveWorldState(context.Background(), lastRunKey, string(js)))
	}
}
