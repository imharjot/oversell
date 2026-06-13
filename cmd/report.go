package cmd

import (
	"fmt"
	"io"

	"github.com/imharjot/oversell/internal/runner"
)

// report prints a human-readable verdict. On a violation it shows the offending
// state and the recorded release order, plus the exact command to replay it.
func report(w io.Writer, res runner.Result, target string) {
	if res.Errors > 0 {
		fmt.Fprintf(w, "note: %d request(s) returned a transport error\n", res.Errors)
	}

	if res.Passed() {
		fmt.Fprintf(w, "PASS  no invariant violated\n")
		fmt.Fprintf(w, "      final state: units_sold=%d stock=%d initial=%d\n",
			res.FinalState.UnitsSold, res.FinalState.Stock, res.FinalState.InitialQty)
		return
	}

	v := res.Violation
	fmt.Fprintf(w, "VIOLATION  %s\n", v.Invariant)
	fmt.Fprintf(w, "      %s\n", v.Detail)
	fmt.Fprintf(w, "      send order (slot->task): %s\n", formatOrder(res.SendOrder))
	fmt.Fprintf(w, "      replay: oversell run --target %s --scenario %s --concurrency %d --seed %d\n",
		target, res.Scenario, res.Concurrency, res.Seed)
}

// formatOrder renders the release order compactly, truncating long runs so the
// line stays readable at high concurrency.
func formatOrder(order []int) string {
	const max = 24
	if len(order) <= max {
		return fmt.Sprint(order)
	}
	return fmt.Sprintf("%v ... (%d total)", order[:max], len(order))
}
