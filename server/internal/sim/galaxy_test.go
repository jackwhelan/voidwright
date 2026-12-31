package sim

import (
	"math"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// starAt finds a system about this far from Cradle Prime, near one direction.
func starAt(t *testing.T, w *World, ly, angle float64) catalog.StarSystemDef {
	t.Helper()
	best, off := catalog.StarSystemDef{}, math.Inf(1)
	w.starIndex.Near(ly*math.Cos(angle), ly*math.Sin(angle), 200, func(s catalog.StarSystemDef, d float64) {
		if d < off {
			best, off = s, d
		}
	})
	if best.ID == "" {
		t.Fatalf("no system near %.0f LY", ly)
	}
	return best
}

func newRelay(w *World, id, sys string, rangeLY float64) {
	relay(w, id, sys, "issuer", 0)
	w.sharedStructures[len(w.sharedStructures)-1].RelayRangeLY = rangeLY
}

func TestRelayRangeAndChains(t *testing.T) {
	w := newContractWorld(t)
	home, limit := catalog.CoreHomeSystemID, catalog.Rules.Travel.RelayRangeLY
	mid, far := starAt(t, w, 110, 0), starAt(t, w, 220, 0)
	newRelay(w, "far", far.ID, limit)
	if w.isRelayLinkedLocked("worker", home, far.ID) || w.relayNetworkLocked("worker")[far.ID] {
		t.Fatalf("a new relay links %.0f LY", far.DistanceLY)
	}
	newRelay(w, "mid", mid.ID, limit)
	if !w.isRelayLinkedLocked("worker", home, mid.ID) || !w.isRelayLinkedLocked("worker", mid.ID, far.ID) || !w.relayNetworkLocked("worker")[far.ID] {
		t.Fatal("a chain of relays does not join")
	}
	w.sharedStructures = nil
	newRelay(w, "old", far.ID, 0)
	if !w.isRelayLinkedLocked("worker", home, far.ID) {
		t.Fatal("a relay from before the limit stopped working")
	}
}

func TestFarAIShipsNeedRelays(t *testing.T) {
	w := newContractWorld(t)
	ps, far := w.players["worker"], starAt(t, w, 420, 0)
	ps.Charted[far.ID] = true
	send := func() *CmdError {
		_, err := w.validateFleetAssignmentLocked(ps, catalog.RoleEscort, catalog.CoreHomeSystemID, far.ID, "")
		return err
	}
	if send() == nil {
		t.Fatal("an AI ship was sent past the relays")
	}
	newRelay(w, "old", far.ID, 0)
	if err := send(); err != nil {
		t.Fatalf("refused on the network: %v", err)
	}
}

func TestMapForOldClients(t *testing.T) {
	w := newContractWorld(t)
	ps, far := w.players["worker"], starAt(t, w, 1500, 1)
	ps.Charted[far.ID] = true
	stars, clusters := w.mapForLocked(ps)
	known := map[string]bool{}
	for _, s := range stars {
		known[s.ID] = true
	}
	if len(stars) > 1500 || !known[far.ID] || !known["cell_-4_-4-1"] || len(clusters) > 400 {
		t.Fatalf("%d systems in %d clusters, far one %v", len(stars), len(clusters), known[far.ID])
	}
}

func TestMinersMoveOffOreThatIsGone(t *testing.T) {
	w := newContractWorld(t)
	ps := w.players["worker"]
	ship := catalog.AutomatedShip{Name: "Digger", ResourceID: catalog.ResourceAetherite}
	w.retargetMinerLocked(ps, &ship, w.stars[frontierSys])
	if ship.ResourceID == catalog.ResourceAetherite || w.reserveLocked(frontierSys, ship.ResourceID) == nil {
		t.Fatalf("still digs %s", ship.ResourceID)
	}
}

func TestOldOutpostsKeepTheirOre(t *testing.T) {
	w := newContractWorld(t)
	for _, s := range w.starList {
		for _, pl := range w.ensureSystem(s.ID).State.Planets {
			if s.Region != "" || pl.PrimaryResource == catalog.ResourceAetherite || s.Security != catalog.SecurityDeepVoid {
				continue
			}
			w.players["worker"].Outposts = []catalog.OutpostState{{PlanetID: pl.ID, PrimaryResource: catalog.ResourceAetherite, SecondaryResource: catalog.ResourceHelion3}}
			w.settleLocked(pl.ID, w.players["worker"])
			if got := w.planetLocked(pl.ID).body.PrimaryResource; got != catalog.ResourceAetherite {
				t.Fatalf("ground turned to %s", got)
			}
			return
		}
	}
}
