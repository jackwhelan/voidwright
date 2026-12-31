package sim

import (
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
)

func TestDeliveries(t *testing.T) {
	w, ps, op, _ := town(t)
	const other = "core-1"
	op.Population, op.Stage = 1000, 0 // wants only life support: 0.1 an hour, so 5 in stock
	full := planet.Reserve(op, "life_support")
	empty := func() {
		op.Storage, op.DeliveryWaitSec = map[catalog.ResourceID]int{ferrite: 1e6}, 0 // no room left
		op.Supplied = nil
	}
	op.StorageCapacity = 100
	set := func(raw string) *CmdError {
		return w.Dispatch("p", []byte(`{"type":"SET_DELIVERY","outpostId":"outpost-1",`+raw+`}`))
	}

	// By default a colony gets its owner's goods, for freight, and buys nothing.
	ps.Warehouses[other] = map[catalog.ResourceID]int{"life_support": full + 3}
	credits := ps.Player.Credits
	empty()
	w.deliverSuppliesLocked(ps, op, 1)
	freight := credits - ps.Player.Credits
	value := int64(full) * catalog.Resources["life_support"].BasePrice
	if op.Storage["life_support"] != full || ps.Warehouses[other]["life_support"] != 3 || freight < value/10 || freight > value/5 {
		t.Fatalf("store %v, warehouse %v, freight %d of %d", op.Storage, ps.Warehouses[other], freight, value)
	}
	op.DeliveryWaitSec = 0
	op.Storage["life_support"] = full/2 + 1
	if w.deliverSuppliesLocked(ps, op, 1); op.Storage["life_support"] != full/2+1 {
		t.Error("filled up a colony with half of its supplies left")
	}
	delete(ps.Warehouses, other)
	empty()
	if w.deliverSuppliesLocked(ps, op, 1); op.Storage["life_support"] != 0 {
		t.Error("bought without being asked")
	}
	if op.DeliveryWaitSec <= 0 {
		t.Error("looks again at every step")
	}

	// Buying costs twice the value and freight, and stops at the balance to keep.
	if err := set(`"own":true,"buy":true,"keep":1000`); err != nil {
		t.Fatal(err)
	}
	empty()
	credits = ps.Player.Credits
	w.deliverSuppliesLocked(ps, op, 1)
	if paid := credits - ps.Player.Credits; op.Storage["life_support"] != full || paid < value*2 || paid > value*5/2 {
		t.Errorf("bought %d for %d", op.Storage["life_support"], paid)
	}
	empty()
	ps.Player.Credits = 1000 + 1000 // enough for two, a quarter and more
	if w.deliverSuppliesLocked(ps, op, 1); op.Storage["life_support"] != 2 || ps.Player.Credits < 1000 {
		t.Errorf("bought %d and kept %d cr", op.Storage["life_support"], ps.Player.Credits)
	}
	empty()
	ps.Player.Credits = 1500 // enough for one, which is too little to send
	if w.deliverSuppliesLocked(ps, op, 1); op.Storage["life_support"] != 0 || ps.Player.Credits != 1500 {
		t.Errorf("bought %d and kept %d cr", op.Storage["life_support"], ps.Player.Credits)
	}
	ps.Player.Credits = 1e6

	// What another colony lives from stays there.
	second := *op
	second.ID, second.SystemID, second.Storage = "outpost-2", other, map[catalog.ResourceID]int{}
	ps.Outposts = append(ps.Outposts, second)
	op = &ps.Outposts[0]
	ps.Warehouses[other] = map[catalog.ResourceID]int{"life_support": full}
	if n := w.spareSuppliesLocked(ps, other, "life_support"); n != 0 {
		t.Errorf("%d to spare from another colony", n)
	}
	ps.Warehouses[other]["life_support"] += 2
	if n := w.spareSuppliesLocked(ps, other, "life_support"); n != 2 {
		t.Errorf("%d to spare, want 2", n)
	}
	ps.Outposts = ps.Outposts[:1]

	// Off is off, and far colonies need relays.
	if err := set(`"own":false,"buy":false,"keep":0`); err != nil {
		t.Fatal(err)
	}
	ps.Warehouses[other] = map[catalog.ResourceID]int{"life_support": 50}
	empty()
	if w.deliverSuppliesLocked(ps, op, 1); op.Storage["life_support"] != 0 {
		t.Error("delivered though turned off")
	}
	if err := set(`"own":true,"buy":true,"keep":0`); err != nil {
		t.Fatal(err)
	}
	for id, star := range w.stars {
		if star.Security != catalog.SecurityCore && !w.relayNetworkLocked("p")[id] {
			op.SystemID = id
			break
		}
	}
	empty()
	if w.deliverSuppliesLocked(ps, op, 1); op.Storage["life_support"] != 0 {
		t.Error("delivered without relays")
	}

	for _, bad := range []string{`"own":true,"buy":true,"keep":5`, `"own":true,"buy":true,"keep":-1`, `"own":1,"keep":0`} {
		if set(bad) == nil {
			t.Error("accepted", bad)
		}
	}
}
