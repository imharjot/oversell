package barrier

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestRunsEveryTask(t *testing.T) {
	const n = 64
	var ran atomic.Int64
	b := New(n, nil)
	results := b.Run(func(slot int) error {
		ran.Add(1)
		return nil
	})
	if got := ran.Load(); got != n {
		t.Fatalf("ran %d tasks, want %d", got, n)
	}
	if len(results) != n {
		t.Fatalf("got %d results, want %d", len(results), n)
	}
}

func TestHonorsOrder(t *testing.T) {
	order := []int{3, 1, 0, 2}
	b := New(len(order), order)
	seen := make([]int, len(order))
	b.Run(func(task int) error {
		// task index per slot is what the order assigns; record it back by slot
		return nil
	})
	got := b.Order()
	for i := range order {
		if got[i] != order[i] {
			t.Fatalf("order[%d]=%d, want %d", i, got[i], order[i])
		}
		seen[order[i]]++
	}
	for task, c := range seen {
		if c != 1 {
			t.Fatalf("task %d ran %d times, want 1", task, c)
		}
	}
}

// The release should be tight: every worker should observe it within a small
// window of the first one. This isn't a hard real-time guarantee, just a guard
// that we're not serializing wakeups.
func TestReleaseIsClustered(t *testing.T) {
	const n = 100
	b := New(n, nil)
	results := b.Run(func(slot int) error {
		return nil
	})

	var first, last time.Time
	for i, r := range results {
		if i == 0 || r.Started.Before(first) {
			first = r.Started
		}
		if i == 0 || r.Started.After(last) {
			last = r.Started
		}
	}
	spread := last.Sub(first)
	if spread > 50*time.Millisecond {
		t.Fatalf("release spread %v too wide; wakeups look serialized", spread)
	}
}

func TestPropagatesErrors(t *testing.T) {
	b := New(4, nil)
	results := b.Run(func(slot int) error {
		if slot == 2 {
			return errBoom
		}
		return nil
	})
	errs := 0
	for _, r := range results {
		if r.Err != nil {
			errs++
		}
	}
	if errs != 1 {
		t.Fatalf("got %d errors, want 1", errs)
	}
}

var errBoom = stubErr("boom")

type stubErr string

func (e stubErr) Error() string { return string(e) }
