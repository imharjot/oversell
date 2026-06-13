package runner

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/imharjot/oversell/sample"
)

// End to end against the bundled buggy backend: with one unit of stock and many
// simultaneous checkouts, the read-modify-write race should let the server sell
// more than one, and the oracle should catch it.
func TestBuggyBackendOversells(t *testing.T) {
	srv := httptest.NewServer(sample.NewBuggyServer(1).Handler())
	defer srv.Close()

	cfg := Config{
		Target:      srv.URL,
		Scenario:    "checkout-last-item",
		Concurrency: 64,
		Seed:        2024,
		SettleEvery: 5 * time.Millisecond,
	}

	res, err := Run(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if res.Passed() {
		t.Fatalf("expected a violation, got pass with state %+v", res.FinalState)
	}
	if res.Violation.Invariant != "no-oversell" {
		t.Fatalf("unexpected invariant %q", res.Violation.Invariant)
	}
	if res.FinalState.UnitsSold <= res.FinalState.InitialQty {
		t.Fatalf("violation reported but units_sold=%d <= initial=%d",
			res.FinalState.UnitsSold, res.FinalState.InitialQty)
	}
	if len(res.SendOrder) != cfg.Concurrency {
		t.Fatalf("send order length %d, want %d", len(res.SendOrder), cfg.Concurrency)
	}
}
