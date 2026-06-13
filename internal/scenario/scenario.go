// Package scenario defines what a single fuzz run actually does to a target and
// which invariants it checks afterward. checkout-last-item is the only fully
// wired scenario in v1; the others are registered as stubs so the surface is
// real and the gaps are honest.
package scenario

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/imharjot/oversell/internal/oracle"
)

// Scenario is one race to provoke. Request runs for a single worker during the
// coordinated release; Invariants are checked once the dust settles. Keeping
// these two halves on one interface is what makes double-spend, coupon-redeem,
// etc. drop-in: implement the type, register it.
type Scenario interface {
	Name() string
	// Request performs the worker's single action against the bound target.
	// slot is the worker's task index from the release plan.
	Request(ctx context.Context, client *http.Client, slot int) error
	// Invariants returns the rules the oracle checks against settled state.
	Invariants() []oracle.Invariant
}

// registry holds the built scenarios by name.
var registry = map[string]func(string) Scenario{}

func register(name string, build func(target string) Scenario) {
	registry[name] = build
}

// Get returns a scenario by name, configured for target.
func Get(name, target string) (Scenario, error) {
	build, ok := registry[name]
	if !ok {
		return nil, fmt.Errorf("unknown scenario %q (have: %v)", name, Names())
	}
	return build(target), nil
}

// Names lists the registered scenario names.
func Names() []string {
	out := make([]string, 0, len(registry))
	for n := range registry {
		out = append(out, n)
	}
	return out
}

func init() {
	register("checkout-last-item", func(target string) Scenario {
		return &checkoutLastItem{target: target}
	})
}

// checkoutLastItem fires one POST /checkout per worker. With more workers than
// stock, a racy backend lets several "win" the last unit.
type checkoutLastItem struct {
	target string
}

func (s *checkoutLastItem) Name() string { return "checkout-last-item" }

func (s *checkoutLastItem) Request(ctx context.Context, client *http.Client, slot int) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.target+"/checkout", nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	// We don't care about the body; a sold-out 409 is a perfectly fine
	// outcome. The verdict comes from the oracle reading /state, not from
	// per-request status codes.
	resp.Body.Close()
	return nil
}

func (s *checkoutLastItem) Invariants() []oracle.Invariant {
	return []oracle.Invariant{oracle.NoOversell()}
}

// StateURL returns the conventional state endpoint for a target. Scenarios use
// /checkout for actions and /state for observation in v1.
func StateURL(target string) string {
	return target + "/state"
}

// DefaultClient is a short-timeout client suited to hammering localhost. Pulled
// out so the runner and scenarios share one configuration.
func DefaultClient() *http.Client {
	return &http.Client{Timeout: 5 * time.Second}
}
