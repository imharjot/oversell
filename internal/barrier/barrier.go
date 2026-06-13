// Package barrier coordinates firing N units of work as close to simultaneously
// as the runtime allows. The goal isn't throughput; it's stacking requests on
// top of a server's critical section to provoke TOCTOU races.
package barrier

import (
	"sync"
	"time"
)

// Task is one unit of work. slot is the worker's index in the release order
// (see Barrier.order). Returning an error doesn't stop the run; the caller
// decides what a failed task means.
type Task func(slot int) error

// Result records the outcome of a single task once the barrier releases.
type Result struct {
	Slot    int           // index into the release order
	Err     error         // non-nil if the task returned an error
	Started time.Time     // when the worker observed the release
	Took    time.Duration // wall time the task ran
}

// Barrier holds a fixed set of workers parked on a broadcast channel and lets
// them go at once. One Barrier is single-use: build it, Run it, read results.
type Barrier struct {
	n       int
	order   []int // order[i] is the task index assigned to worker i
	results []Result
}

// New builds a barrier for n workers. order must be a permutation of [0,n) that
// fixes which task each worker runs; it's how a seed makes a run reproducible.
// If order is nil the natural order 0..n-1 is used.
func New(n int, order []int) *Barrier {
	if order == nil {
		order = make([]int, n)
		for i := range order {
			order[i] = i
		}
	}
	return &Barrier{n: n, order: order, results: make([]Result, n)}
}

// Run parks n goroutines, then releases them by closing a single channel so
// every worker wakes from the same event. It blocks until all tasks return and
// hands back results indexed by worker slot.
//
// The close-the-channel trick gets us a single wakeup signal shared by all
// workers; it's tighter than waking them one by one with a Cond, which would
// serialize the wakeups.
func (b *Barrier) Run(task Task) []Result {
	release := make(chan struct{})
	ready := make(chan struct{}, b.n)
	var wg sync.WaitGroup
	wg.Add(b.n)

	for slot := 0; slot < b.n; slot++ {
		go func(slot int) {
			defer wg.Done()
			ready <- struct{}{} // announce we're parked
			<-release           // all workers unblock from this one close
			start := time.Now()
			err := task(b.order[slot])
			b.results[slot] = Result{
				Slot:    slot,
				Err:     err,
				Started: start,
				Took:    time.Since(start),
			}
		}(slot)
	}

	// Wait until every worker is parked on <-release before firing, so the
	// release isn't racing goroutine startup.
	for i := 0; i < b.n; i++ {
		<-ready
	}
	close(release)

	wg.Wait()
	return b.results
}

// Order returns the worker-slot to task-index mapping the barrier ran with.
func (b *Barrier) Order() []int {
	out := make([]int, len(b.order))
	copy(out, b.order)
	return out
}
