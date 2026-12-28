package prng

import (
	"math"
	"testing"
)

func TestHashStringGolden(t *testing.T) {
	cases := []struct {
		in   string
		want uint32
	}{
		{"", 2166136261},
		{"core-0", 3359831771},
		{"Voidwright", 3351058250},
		{"42077:planet:0", 1053696611},
		{"αβγ", 1808165787},
		{"🚀", 1261604408},
		{"42077:core-0", 3530566329},
		{"42077:cluster-vela", 1482915856},
	}
	for _, tc := range cases {
		if got := HashString(tc.in); got != tc.want {
			t.Errorf("HashString(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestHashCoordsGolden(t *testing.T) {
	cases := []struct {
		seed       uint32
		x, y, salt int32
		want       uint32
	}{
		{42077, 0, 0, 0, 1621029146},
		{42077, 1, -1, 17, 2103421672},
		{42077, -1, 1, 99, 1608685159},
		{0, 0, 0, 0, 932591415},
		{0, -5, -10, -3, 190756109},
		{42077, 12345, -67890, 42, 3130155059},
		{42077, 0, 0, 1, 2289300672},
		{42077, 11, 23, 7, 2649703356},
		{42077, -1, -1, 991, 1203364358},
	}
	for _, tc := range cases {
		if got := HashCoords(tc.seed, tc.x, tc.y, tc.salt); got != tc.want {
			t.Errorf("HashCoords(%d,%d,%d,%d) = %d, want %d", tc.seed, tc.x, tc.y, tc.salt, got, tc.want)
		}
	}
}

func TestSeededRngGolden(t *testing.T) {
	r := NewSeededRng(42077)
	want := []float64{
		0.64320727577432990,
		0.24364584241993725,
		0.76213614456355572,
		0.71562657621689141,
		0.019744635326787829,
	}
	for i, w := range want {
		got := r.Next()
		if math.Abs(got-w) > 1e-15 {
			t.Errorf("draw %d = %.17f, want %.17f", i, got, w)
		}
	}

	r0 := NewSeededRng(0)
	if got := r0.Next(); math.Abs(got-0.00032974570058286190) > 1e-15 {
		t.Errorf("zero seed guard draw 0 = %.17f", got)
	}

	rChain := NewSeededRng(42077)
	_ = rChain.Range(-100, 250)
	if g := rChain.Int(1, 10); g != 3 {
		t.Errorf("Int(1,10) = %d, want 3", g)
	}
	if g := rChain.Int(-5, 5); g != 3 {
		t.Errorf("Int(-5,5) = %d, want 3", g)
	}
	if g := rChain.Chance(0.5); g != false {
		t.Errorf("Chance(0.5) = %v, want false", g)
	}
	if g := Pick(rChain, []string{"a", "b", "c", "d"}); g != "a" {
		t.Errorf("Pick = %q, want a", g)
	}
}
