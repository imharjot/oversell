// Package rng turns a seed into the client-side randomness a run needs:
// the order workers are released in and a small per-request jitter. Same seed
// in, same plan out, so a violation can be replayed.
package rng

import (
	"math/rand"
	"time"
)

// Plan is the deterministic client-side schedule derived from a seed.
type Plan struct {
	Seed   int64
	Order  []int           // worker slot -> task index, a permutation of [0,n)
	Jitter []time.Duration // per-worker delay applied after release, indexed by slot
}

// NewSeed picks a seed from the wall clock. Callers print it so the run can be
// reproduced later with the same value.
func NewSeed() int64 {
	return time.Now().UnixNano()
}

// Build derives a Plan for n workers from seed. maxJitter caps the random delay
// each worker waits after the barrier releases; pass 0 for no jitter. The
// jitter is intentionally tiny: it nudges interleavings without defeating the
// point of releasing together.
func Build(seed int64, n int, maxJitter time.Duration) Plan {
	r := rand.New(rand.NewSource(seed))

	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	// Fisher-Yates over our own r so the shuffle is seed-determined, not tied
	// to the global rand state.
	for i := n - 1; i > 0; i-- {
		j := r.Intn(i + 1)
		order[i], order[j] = order[j], order[i]
	}

	jitter := make([]time.Duration, n)
	if maxJitter > 0 {
		for i := range jitter {
			jitter[i] = time.Duration(r.Int63n(int64(maxJitter) + 1))
		}
	}

	return Plan{Seed: seed, Order: order, Jitter: jitter}
}
