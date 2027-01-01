package sim

import (
	"bytes"
	"cmp"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// bookDepth is how many offers pilots see of each good, for sale and wanted. Orders further back still
// trade once their turn comes. Without a limit a busy market would be most of what the server sends.
const bookDepth = 20

// orderBook is what everyone in a system sees of its market. It is kept until an order there changes.
type orderBook struct {
	best []catalog.MarketOrder
	raw  []byte // best as JSON, without the brackets
}

func (w *World) bookLocked(systemID string) *orderBook {
	if b := w.books[systemID]; b != nil {
		return b
	}
	here := make([]catalog.MarketOrder, 0)
	for i := range w.orders {
		if w.orders[i].SystemID == systemID {
			here = append(here, w.orders[i])
		}
	}
	slices.SortStableFunc(here, func(a, b catalog.MarketOrder) int {
		price := cmp.Compare(a.Price, b.Price)
		if a.Side == "buy" {
			price = -price
		}
		return cmp.Or(cmp.Compare(a.ResourceID, b.ResourceID), cmp.Compare(a.Side, b.Side), price, cmp.Compare(a.CreatedAtMs, b.CreatedAtMs))
	})
	b, n := &orderBook{best: here[:0]}, 0
	var last catalog.MarketOrder
	for _, o := range here {
		if n++; o.ResourceID != last.ResourceID || o.Side != last.Side {
			n = 1
		}
		if last = o; n <= bookDepth {
			b.best = append(b.best, o)
		}
	}
	b.raw = bytes.Trim(encode(b.best), "[]")
	w.books[systemID] = b
	return b
}

// ordersFurtherLocked lists a pilot's own orders that the book of their system leaves out, and
// those elsewhere.
func (w *World) ordersFurtherLocked(ps *PlayerSession, b *orderBook) (own []*catalog.MarketOrder) {
	for i := range w.orders {
		if o := &w.orders[i]; o.OwnerID == ps.ID &&
			(o.SystemID != ps.CurrentSystemID || !slices.ContainsFunc(b.best, func(x catalog.MarketOrder) bool { return x.ID == o.ID })) {
			own = append(own, o)
		}
	}
	return own
}
