package rng

import (
	"testing"
	"time"
)

func sameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestSameSeedSamePlan(t *testing.T) {
	a := Build(99, 32, time.Millisecond)
	b := Build(99, 32, time.Millisecond)
	if !sameInts(a.Order, b.Order) {
		t.Fatal("same seed produced different order")
	}
	for i := range a.Jitter {
		if a.Jitter[i] != b.Jitter[i] {
			t.Fatalf("jitter differs at %d", i)
		}
	}
}

func TestDifferentSeedDiffersUsually(t *testing.T) {
	a := Build(1, 64, 0)
	b := Build(2, 64, 0)
	if sameInts(a.Order, b.Order) {
		t.Fatal("distinct seeds gave identical order")
	}
}

func TestOrderIsPermutation(t *testing.T) {
	const n = 50
	p := Build(12345, n, 0)
	seen := make([]bool, n)
	for _, v := range p.Order {
		if v < 0 || v >= n {
			t.Fatalf("order value %d out of range", v)
		}
		if seen[v] {
			t.Fatalf("duplicate value %d in order", v)
		}
		seen[v] = true
	}
}

func TestJitterDisabled(t *testing.T) {
	p := Build(7, 10, 0)
	for i, j := range p.Jitter {
		if j != 0 {
			t.Fatalf("jitter[%d]=%v, want 0 when maxJitter=0", i, j)
		}
	}
}

func TestJitterWithinBound(t *testing.T) {
	const max = 3 * time.Millisecond
	p := Build(7, 200, max)
	for i, j := range p.Jitter {
		if j < 0 || j > max {
			t.Fatalf("jitter[%d]=%v outside [0,%v]", i, j, max)
		}
	}
}
