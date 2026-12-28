package prng

import (
	"math"
	"unicode/utf16"
)

// HashString matches src/sim-core/prng.ts hashString (32-bit FNV-1a over UTF-16 code units).
func HashString(input string) uint32 {
	var h uint32 = 2166136261
	for _, u := range utf16.Encode([]rune(input)) {
		h ^= uint32(u)
		h *= 16777619
	}
	return h
}

// HashCoords matches src/sim-core/prng.ts hashCoords bit-for-bit.
func HashCoords(seed uint32, x, y, salt int32) uint32 {
	h := seed ^ 0x9e3779b9
	h = (h ^ uint32(x)) * 0x85ebca6b
	h = (h ^ uint32(y)) * 0xc2b2ae35
	h = (h ^ uint32(salt)) * 0x27d4eb2f
	h ^= h >> 16
	return h
}

// SeededRng implements Mulberry32 matching src/sim-core/prng.ts bit-for-bit.
type SeededRng struct {
	state uint32
}

func NewSeededRng(seed uint32) *SeededRng {
	if seed == 0 {
		seed = 0x6d2b79f5
	}
	return &SeededRng{state: seed}
}

// Next returns a float64 in [0, 1).
func (r *SeededRng) Next() float64 {
	r.state += 0x6d2b79f5
	t := (r.state ^ (r.state >> 15)) * (1 | r.state)
	t = (t + ((t ^ (t >> 7)) * (61 | t))) ^ t
	return float64(t^(t>>14)) / 4294967296.0
}

func (r *SeededRng) Range(min, max float64) float64 {
	return min + r.Next()*(max-min)
}

func (r *SeededRng) Int(min, maxInclusive int) int {
	return int(math.Floor(r.Range(float64(min), float64(maxInclusive+1))))
}

func (r *SeededRng) Chance(p float64) bool {
	return r.Next() < p
}

// Pick returns an element from items using r.Next() (package-level since Go disallows generic methods).
func Pick[T any](r *SeededRng, items []T) T {
	u := r.Next()
	if len(items) == 0 {
		var zero T
		return zero
	}
	idx := int(math.Floor(u * float64(len(items))))
	if idx >= len(items) {
		idx = len(items) - 1
	}
	return items[idx]
}
