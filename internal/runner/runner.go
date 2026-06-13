// Package runner wires the seed, barrier, scenario, and oracle into one fuzz
// run and produces a verdict.
package runner

import (
	"context"
	"time"

	"github.com/imharjot/oversell/internal/barrier"
	"github.com/imharjot/oversell/internal/oracle"
	"github.com/imharjot/oversell/internal/rng"
	"github.com/imharjot/oversell/internal/scenario"
)

// Config controls a single run.
type Config struct {
	Target      string
	Scenario    string
	Concurrency int
	Seed        int64
	MaxJitter   time.Duration // per-request jitter ceiling; 0 disables
	SettleEvery time.Duration // poll interval while waiting for state to settle
}

// Result is the outcome of a run, including enough to replay and report it.
type Result struct {
	Seed        int64
	Scenario    string
	Concurrency int
	SendOrder   []int             // worker slot -> task index, the recorded release order
	Errors      int               // tasks that returned a transport error
	FinalState  oracle.State      // settled observable state
	Violation   *oracle.Violation // nil means the run passed
}

// Passed reports whether no invariant was violated.
func (r Result) Passed() bool { return r.Violation == nil }

// Run executes one coordinated burst against cfg.Target and checks the
// scenario's invariants against the settled state.
func Run(ctx context.Context, cfg Config) (Result, error) {
	sc, err := scenario.Get(cfg.Scenario, cfg.Target)
	if err != nil {
		return Result{}, err
	}

	plan := rng.Build(cfg.Seed, cfg.Concurrency, cfg.MaxJitter)
	client := scenario.DefaultClient()

	b := barrier.New(cfg.Concurrency, plan.Order)
	results := b.Run(func(slot int) error {
		// Apply the seed-determined jitter after release. plan.Jitter is
		// indexed by worker slot, same as the barrier's results.
		if j := jitterFor(plan, slot); j > 0 {
			time.Sleep(j)
		}
		return sc.Request(ctx, client, slot)
	})

	errCount := 0
	for _, res := range results {
		if res.Err != nil {
			errCount++
		}
	}

	settleEvery := cfg.SettleEvery
	if settleEvery <= 0 {
		settleEvery = 20 * time.Millisecond
	}
	probe := oracle.NewProbe(scenario.StateURL(cfg.Target))

	settleCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	st, err := probe.SettleAndFetch(settleCtx, settleEvery)
	if err != nil && err != context.DeadlineExceeded {
		return Result{}, err
	}

	out := Result{
		Seed:        cfg.Seed,
		Scenario:    sc.Name(),
		Concurrency: cfg.Concurrency,
		SendOrder:   b.Order(),
		Errors:      errCount,
		FinalState:  st,
		Violation:   oracle.Evaluate(st, sc.Invariants()),
	}
	return out, nil
}

// jitterFor maps a worker slot to its planned jitter. Guards against a slot
// outside the plan (shouldn't happen, but keeps Run total).
func jitterFor(plan rng.Plan, slot int) time.Duration {
	if slot < 0 || slot >= len(plan.Jitter) {
		return 0
	}
	return plan.Jitter[slot]
}
