package modular

import (
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

func TestValidateModularGrid(t *testing.T) {
	starter := catalog.StarterStationGrid()
	val := ValidateModularGrid(starter, nil)
	if !val.Valid || val.PowerGenerated != 6 || val.NetPower != 6 || val.TotalCreditCost != 2700 {
		t.Fatalf("unexpected starter validation: %+v", val)
	}

	// Aliasing payloads rejected
	for _, bad := range []string{" 2,1 ", "02,1", "2,1,0", "+2,1", "-0,1", "5,0"} {
		g := map[string]catalog.GridTileType{"2,2": catalog.TileCore, bad: catalog.TileReactor}
		if ValidateModularGrid(g, nil).Valid {
			t.Errorf("expected invalid key %q to fail", bad)
		}
	}

	// Unknown tile cannot bridge BFS
	bridge := map[string]catalog.GridTileType{
		"2,2": catalog.TileCore,
		"2,1": catalog.GridTileType("bogus"),
		"2,0": catalog.TileReactor,
	}
	vb := ValidateModularGrid(bridge, nil)
	if vb.Valid || len(vb.DisconnectedKeys) != 1 || vb.DisconnectedKeys[0] != "2,0" {
		t.Fatalf("expected bogus bridge to leave 2,0 disconnected: %+v", vb)
	}

	// Diagonal not connected
	diag := map[string]catalog.GridTileType{"2,2": catalog.TileCore, "3,3": catalog.TileReactor}
	if ValidateModularGrid(diag, nil).Valid {
		t.Fatalf("expected diagonal tile to fail BFS connectivity")
	}

	// Power deficit
	lowPwr := map[string]catalog.GridTileType{"2,2": catalog.TileCore, "2,1": catalog.TileTurret, "2,3": catalog.TileShield}
	if ValidateModularGrid(lowPwr, nil).Valid {
		t.Fatalf("expected power deficit to fail")
	}

	// Relay research gate
	relay := catalog.JumpRelayPresetGrid()
	if ValidateModularGrid(relay, nil).Valid {
		t.Fatalf("expected relay preset to require jump_relay_tech")
	}
	vr := ValidateModularGrid(relay, map[catalog.ResearchID]bool{catalog.ResearchJumpRelayTech: true})
	if !vr.Valid || !vr.HasJumpRelay || vr.MaxShield != 480 || vr.TotalCreditCost != 7900 {
		t.Fatalf("unexpected relay preset validation: %+v", vr)
	}

	// Delta cost and storage resize
	credits, ore := ComputeGridUpgradeDeltaCost(starter, map[string]catalog.GridTileType{
		"2,2": catalog.TileCore, "2,1": catalog.TileReactor, "2,3": catalog.TileVault,
	})
	if credits != 650 || ore[catalog.ResourceFerrite] != 16 {
		t.Fatalf("unexpected delta cost: %d %v", credits, ore)
	}
	if err := ValidateStorageResize(200, 120); err != ErrStorageShrink {
		t.Fatalf("expected ErrStorageShrink, got %v", err)
	}
	if err := ValidateStorageResize(120, 120); err != nil {
		t.Fatalf("expected equal resize ok, got %v", err)
	}

	// Deterministic blueprint hash
	h1 := HashBlueprintGrid(relay)
	h2 := HashBlueprintGrid(catalog.JumpRelayPresetGrid())
	if h1 == "" || h1 != h2 {
		t.Fatalf("blueprint hash mismatch: %q vs %q", h1, h2)
	}
}
