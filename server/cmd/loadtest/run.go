package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math/rand"
	"slices"
	"strings"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/sim"
)

// run1 is one world with everyone who plays in it.
type run1 struct {
	srv      *server
	mix      string
	together bool
	ctx      context.Context
	cancel   context.CancelFunc
	bots     []*bot
}

func (r *run1) start(p sim.LoadPilot, token string) {
	if r.cancel == nil {
		r.ctx, r.cancel = context.WithCancel(r.ctx)
	}
	n := len(r.bots)
	b := &bot{LoadPilot: p, run: r, token: token, zip: n%2 == 1, rng: rand.New(rand.NewSource(int64(n))),
		fields: map[string]json.RawMessage{}, size: map[string]int{}, sent: map[string]int{}, refused: map[string]map[string]int{}, seqs: map[int64]string{}}
	r.bots = append(r.bots, b)
	go b.live(r.ctx)
	go b.play(r.ctx)
}

func (r *run1) stop() {
	r.cancel()
	for _, b := range r.bots {
		b.write.Lock()
		if b.conn != nil {
			_ = b.conn.Close()
		}
		b.write.Unlock()
	}
}

// result is what one step measured.
type result struct {
	players, online, lost, full int
	updates                     float64 // a second, for the pilot who got the fewest
	gap95, gap99, gapMax        float64
	ping50, ping99              float64
	kb, kbMax                   float64 // a second for each pilot, and for the one with the most
	clock                       float64 // percent that the game runs too slow
	cpu, mem, disk              float64 // processors in use, MB, MB an hour
	m                           metrics
	ledger                      float64 // entries an hour
}

func at(sorted []float64, share float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	return sorted[min(len(sorted)-1, int(share*float64(len(sorted))))]
}

func (r *run1) measure(d time.Duration) result {
	bytes := make([]int64, len(r.bots))
	for i, b := range r.bots {
		b.mu.Lock()
		b.updates, b.lost, b.full, b.gaps, b.pings, b.clockAt = 0, 0, 0, nil, nil, time.Time{}
		b.mu.Unlock()
		bytes[i] = b.bytes.Load()
	}
	cpu, _ := r.srv.usage()
	before, disk, from := r.srv.metrics(), r.srv.size(), time.Now()
	time.Sleep(d)
	sec := time.Since(from).Seconds()
	out := result{players: len(r.bots), m: r.srv.metrics(), updates: 1e9}
	var gaps, pings []float64
	for i, b := range r.bots {
		b.mu.Lock()
		if b.online {
			out.online++
		}
		out.lost += b.lost
		out.full += b.full
		out.updates = min(out.updates, float64(b.updates)/sec)
		gaps, pings = append(gaps, b.gaps...), append(pings, b.pings...)
		if real := b.last.Sub(b.clockAt).Seconds(); !b.clockAt.IsZero() && real > 1 {
			out.clock = max(out.clock, 100*(1-(b.simTime-b.clockSim)/real))
		}
		b.mu.Unlock()
		kb := float64(b.bytes.Load()-bytes[i]) / 1000 / sec
		out.kb += kb / float64(len(r.bots))
		out.kbMax = max(out.kbMax, kb)
	}
	slices.Sort(gaps)
	slices.Sort(pings)
	out.gap95, out.gap99, out.gapMax = at(gaps, 0.95), at(gaps, 0.99), at(gaps, 1)
	out.ping50, out.ping99 = at(pings, 0.5), at(pings, 0.99)
	used, mem := r.srv.usage()
	out.cpu, out.mem = (used-cpu)/sec, mem
	out.disk = (r.srv.size() - disk) / sec * 3600
	out.ledger = float64(out.m.Ledger-before.Ledger) / sec * 3600
	return out
}

const header = "players online lost | updates/s | gap ms 95% 99% max | ping ms 50% 99% | KB/s avg max | slow % | step ms 50% 99% max | CPUs  MB   | saves waiting | full | ledger/h | disk MB/h"

func (x result) print() {
	fmt.Printf("%7d %6d %4d | %9.1f | %6.0f %4.0f %5.0f | %7.1f %5.1f | %8.1f %3.0f | %6.2f | %7.1f %5.1f %5.1f | %4.2f %5.0f | %13d | %4d | %8.0f | %6.0f\n",
		x.players, x.online, x.lost, x.updates, x.gap95, x.gap99, x.gapMax, x.ping50, x.ping99, x.kb, x.kbMax, x.clock,
		x.m.P50, x.m.P99, x.m.Max, x.cpu, x.mem, x.m.Wait, x.full, x.ledger, x.disk)
}

// printActions shows what the pilots did, so that a role that is stuck is noticed.
func (r *run1) printActions() {
	sent, refused, why := map[string]int{}, map[string]int{}, map[string]map[string]int{}
	for _, b := range r.bots {
		b.mu.Lock()
		for c, n := range b.sent {
			sent[c] += n
		}
		for c, reasons := range b.refused {
			if why[c] == nil {
				why[c] = map[string]int{}
			}
			for reason, n := range reasons {
				refused[c] += n
				why[c][reason] += n
			}
		}
		b.mu.Unlock()
	}
	size := map[string]int{}
	for _, b := range r.bots {
		b.mu.Lock()
		for k, n := range b.size {
			size[k] += n
		}
		b.mu.Unlock()
	}
	fmt.Print("\nwhat was sent, in MB before compression:")
	big := slices.SortedFunc(maps.Keys(size), func(x, y string) int { return size[y] - size[x] })
	for _, k := range big[:min(16, len(big))] {
		fmt.Printf(" %s %.1f", k, float64(size[k])/1e6)
	}
	fmt.Println("\n\ncommands (refused):")
	for _, c := range slices.Sorted(maps.Keys(sent)) {
		reasons := slices.SortedFunc(maps.Keys(why[c]), func(x, y string) int { return why[c][y] - why[c][x] })
		fmt.Printf("  %-20s %6d (%d) %s\n", c, sent[c], refused[c], strings.Join(reasons[:min(2, len(reasons))], "; "))
	}
}

// restart stops the server as an update does, starts it again and waits until everyone plays.
func (r *run1) restart() error {
	from := time.Now()
	stopped := r.srv.stop()
	for _, b := range r.bots {
		b.mu.Lock()
		b.online = false
		b.mu.Unlock()
	}
	started, err := r.srv.start()
	if err != nil {
		return err
	}
	for time.Since(from) < 3*time.Minute {
		back := 0
		for _, b := range r.bots {
			b.mu.Lock()
			if b.online {
				back++
			}
			b.mu.Unlock()
		}
		if back == len(r.bots) {
			fmt.Printf("\nrestart: stopped in %.1f s, started in %.1f s, everyone back %.1f s after it began\n", stopped.Seconds(), started.Seconds(), time.Since(from).Seconds())
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("not everyone came back within 3 minutes")
}
