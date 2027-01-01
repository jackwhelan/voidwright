package net

import (
	"slices"
	"sync"
	"time"
)

// beats remembers how long the last minute's updates took to work out: the game itself and what
// everyone is sent. At 20 a second, each has 50 ms.
type beats struct {
	mu   sync.Mutex
	took [1200]time.Duration
	n    int
}

func (b *beats) add(d time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.took[b.n%len(b.took)] = d
	b.n++
}

// read returns the middle one, the 99th of 100 and the longest, in milliseconds.
func (b *beats) read() (p50, p99, longest float64) {
	b.mu.Lock()
	took := slices.Clone(b.took[:min(b.n, len(b.took))])
	b.mu.Unlock()
	if len(took) == 0 {
		return 0, 0, 0
	}
	slices.Sort(took)
	ms := func(i int) float64 { return float64(took[i].Microseconds()) / 1000 }
	return ms(len(took) / 2), ms(len(took) * 99 / 100), ms(len(took) - 1)
}
