package sim

import "github.com/jackwhelan/voidwright/server/internal/catalog"

// Test-only: these return live state after unlocking, so they are only safe
// while nothing else is using the World.

func (w *World) BuildSnapshot(playerID string) (*catalog.SimStateSnapshot, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buildSnapshotLocked(playerID, true)
}

func (w *World) BuildTickSnapshot(playerID string) (*catalog.SimStateSnapshot, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buildSnapshotLocked(playerID, false)
}
