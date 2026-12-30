package store_test

import (
	"context"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

func TestLocalStoreKeepsOnlyChanges(t *testing.T) {
	ctx, st := context.Background(), store.NewLocalStore(nil)
	disk := map[string]string{}
	sync := func() int {
		changes := st.TakeChanges()
		for key, value := range changes {
			if value == nil {
				delete(disk, key)
			} else {
				disk[key] = *value
			}
		}
		return len(changes)
	}
	station := catalog.SharedModularStructure{ModularStructure: catalog.ModularStructure{ID: "s1", Name: "Yard"}, OwnerID: "me", AccessMode: catalog.AccessPublic, TollCredits: 5}
	for _, err := range []error{
		st.CreatePlayer(ctx, store.PlayerRecord{ID: "me", Callsign: "Me"}),
		st.SavePlayerState(ctx, "me", "core-1", `{"a":1}`, "", 7),
		st.SaveSystemDelta(ctx, "core-0", `{"charted":true}`, 1),
		st.SaveSharedStructure(ctx, station, `{"id":"s1","name":"Yard"}`),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if n := sync(); n != 3 {
		t.Fatalf("%d keys changed, want 3", n)
	}
	_ = st.SaveSystemDelta(ctx, "core-0", `{"charted":true}`, 2)
	if n := sync(); n != 0 {
		t.Fatalf("saving the same again changed %d keys", n)
	}

	st = store.NewLocalStore(disk)
	p, err := st.GetPlayerByCallsign(ctx, "Me")
	if err != nil || p.CurrentSystemID != "core-1" || p.StateJSON != `{"a":1}` {
		t.Fatalf("player %+v, %v", p, err)
	}
	stations, err := st.LoadSharedStructures(ctx)
	if err != nil || len(stations) != 1 || stations[0].Name != "Yard" || stations[0].TollCredits != 5 {
		t.Fatalf("stations %+v, %v", stations, err)
	}
	_ = st.DeleteSharedStructure(ctx, "s1")
	if sync(); disk["station/s1"] != "" {
		t.Fatal("the station is still on the device")
	}
}
