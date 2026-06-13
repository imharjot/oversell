# Design notes

How the three moving parts fit together: the release barrier, the invariant
oracle, and seed-based replay.

## The release barrier

`internal/barrier` exists to make N requests arrive at the target as close to
the same moment as one machine can manage. Volume isn't the point — landing
inside the same check-then-act window is.

The shape:

1. Build the barrier with `n` workers and an `order` (a permutation of `[0,n)`
   that fixes which task each worker runs — that's what makes a run
   reproducible).
2. `Run` spawns `n` goroutines. Each one announces it's parked (sends on a
   buffered `ready` channel), then blocks on `<-release`.
3. The main goroutine waits until all `n` workers are parked, then `close`s the
   `release` channel.

Closing a channel wakes every receiver from a single event. That's deliberately
tighter than a `sync.Cond` broadcast, which signals waiters one at a time and
tends to serialize the wakeups. Waiting for all workers to be parked before the
close matters too: otherwise the release would be racing goroutine startup and
the early workers would fire before the stragglers exist.

This is best-effort simultaneity. The runtime still schedules goroutines onto
real threads in some order, and the kernel serializes the actual socket writes.
The barrier removes the client-side staggering we can control; it can't remove
the staggering we can't (see the limitations in the README).

## The oracle

`internal/oracle` decides pass/fail. After the burst it reads the target's
`/state` endpoint and runs the scenario's invariants against it. For
`checkout-last-item` the invariant is `no-oversell`: `units_sold <= initial_qty`
and `stock >= 0`.

The design priority is **low false positives** — a server that's merely slow but
still ends up consistent must pass. Two things guard that:

- **Settling.** `SettleAndFetch` polls `/state` on an interval and only returns
  once two consecutive reads are identical. A backend still draining in-flight
  checkouts keeps changing, so we wait for it to go quiet before judging. We're
  reading the *settled* state, not a mid-flight snapshot.
- **Observable state, not response codes.** The verdict comes from what the
  server believes its inventory is after the dust settles, not from how
  individual requests responded. A request that got a `409 sold out` is a
  correct outcome, not evidence of a bug. Counting error responses would
  conflate "the server correctly rejected me" with "the server is broken."

The invariant set is open: `Invariant` is just a name plus a
`func(State) bool`, so new rules are a few lines.

## Seed and replay

`internal/rng` turns one `int64` seed into the whole client-side schedule:

- the **release order** — a Fisher-Yates shuffle of `[0,n)` that assigns a task
  index to each worker slot, and
- optional **per-request jitter** — a small delay each worker waits after the
  barrier releases, bounded by `--jitter-ms`.

Both come from a `math/rand` source seeded with that one value, so the same seed
reconstructs the same plan byte for byte. The shuffle runs over our own
`*rand.Rand`, not the global source, so nothing else in the process can perturb
it.

Every run prints its seed up front, and a violation report echoes it back in a
ready-to-paste `replay:` line. Re-running with `--seed S` reproduces the same
client-side interleaving. The recorded send order (`SendOrder` on the result) is
the exact slot-to-task mapping that produced the failure.

One honest caveat: replay pins the *client* side. It does not pin the server's
internal scheduling, so a replay reproduces the same release plan but not
necessarily the same server-side interleaving. For check-then-act bugs with a
wide window that's enough to see the failure again; for very tight windows it
may take a few tries.

## Layout

```
main.go                     entrypoint -> cmd.Execute
cmd/                        cobra commands: run, serve, reporting
internal/barrier/           coordinated release
internal/rng/               seed -> release order + jitter
internal/oracle/            /state probe, settling, invariants
internal/scenario/          Scenario interface + checkout-last-item (+ stubs)
internal/runner/            wires it all together; integration tests
sample/                     bundled buggy and correct demo backends
```
