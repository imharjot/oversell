package runner

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/imharjot/oversell/sample"
)

// Same burst against the lock-guarded backend must pass: exactly one unit sells
// no matter how many requests pile onto it.
func TestCorrectBackendPasses(t *testing.T) {
	srv := httptest.NewServer(sample.NewCorrectServer(1).Handler())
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
	if !res.Passed() {
		t.Fatalf("expected pass, got violation: %v (state %+v)", res.Violation, res.FinalState)
	}
	if res.FinalState.UnitsSold != 1 {
		t.Fatalf("units_sold=%d, want exactly 1", res.FinalState.UnitsSold)
	}
	if res.FinalState.Stock != 0 {
		t.Fatalf("stock=%d, want 0", res.FinalState.Stock)
	}
}

// A correct backend with more stock than buyers should still pass and leave
// stock behind, so the oracle isn't just keying off "stock hit zero".
func TestCorrectBackendUndersold(t *testing.T) {
	srv := httptest.NewServer(sample.NewCorrectServer(10).Handler())
	defer srv.Close()

	cfg := Config{
		Target:      srv.URL,
		Scenario:    "checkout-last-item",
		Concurrency: 4,
		Seed:        1,
		SettleEvery: 5 * time.Millisecond,
	}

	res, err := Run(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Passed() {
		t.Fatalf("expected pass, got violation: %v", res.Violation)
	}
	if res.FinalState.UnitsSold != 4 || res.FinalState.Stock != 6 {
		t.Fatalf("got sold=%d stock=%d, want sold=4 stock=6",
			res.FinalState.UnitsSold, res.FinalState.Stock)
	}
}
