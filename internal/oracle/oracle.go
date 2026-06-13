// Package oracle reads a target's observable state over HTTP and checks
// declared business invariants against it. The design goal is low false
// positives: a slow server that still ends up consistent must pass.
package oracle

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// State mirrors the fields the sample backends expose at GET /state. A real
// target only needs to return the subset an invariant references.
type State struct {
	Stock      int `json:"stock"`
	UnitsSold  int `json:"units_sold"`
	Oversold   int `json:"oversold"`
	InitialQty int `json:"initial_qty"`
}

// Invariant is one business rule checked against a settled State. Name is what
// gets reported; Check returns false when the rule is broken.
type Invariant struct {
	Name  string
	Check func(State) bool
}

// Violation describes a broken invariant together with the state that broke it.
type Violation struct {
	Invariant string
	State     State
	Detail    string
}

func (v Violation) Error() string {
	return fmt.Sprintf("invariant %q violated: %s", v.Invariant, v.Detail)
}

// Probe fetches state from a target's /state endpoint.
type Probe struct {
	client   *http.Client
	stateURL string
}

func NewProbe(stateURL string) *Probe {
	return &Probe{
		client:   &http.Client{Timeout: 5 * time.Second},
		stateURL: stateURL,
	}
}

// Fetch reads the current observable state.
func (p *Probe) Fetch(ctx context.Context) (State, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.stateURL, nil)
	if err != nil {
		return State{}, err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return State{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return State{}, fmt.Errorf("state probe: status %d: %s", resp.StatusCode, body)
	}
	var st State
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		return State{}, fmt.Errorf("state probe: decode: %w", err)
	}
	return st, nil
}

// SettleAndFetch polls state until it stops changing, so a still-draining queue
// of in-flight requests isn't mistaken for a final answer. It samples every
// interval and returns once two consecutive reads match or the context ends.
// This is the slowness guard: we wait for quiescence before judging.
func (p *Probe) SettleAndFetch(ctx context.Context, interval time.Duration) (State, error) {
	prev, err := p.Fetch(ctx)
	if err != nil {
		return State{}, err
	}
	for {
		select {
		case <-ctx.Done():
			return prev, ctx.Err()
		case <-time.After(interval):
		}
		cur, err := p.Fetch(ctx)
		if err != nil {
			return prev, err
		}
		if cur == prev {
			return cur, nil
		}
		prev = cur
	}
}

// Evaluate runs every invariant against st and returns the first violation, or
// nil if all hold. First-only keeps the report focused; the offending state is
// the same for all of them.
func Evaluate(st State, invs []Invariant) *Violation {
	for _, inv := range invs {
		if !inv.Check(st) {
			return &Violation{
				Invariant: inv.Name,
				State:     st,
				Detail:    describe(inv.Name, st),
			}
		}
	}
	return nil
}

func describe(name string, st State) string {
	switch name {
	case "no-oversell":
		return fmt.Sprintf("units_sold=%d exceeds initial_qty=%d (server-reported oversold=%d)",
			st.UnitsSold, st.InitialQty, st.Oversold)
	default:
		return fmt.Sprintf("state=%+v", st)
	}
}

// NoOversell is the invariant for checkout-last-item: you can never sell more
// units than ever existed. Negative remaining stock is the same failure seen
// from the other side, so we flag that too.
func NoOversell() Invariant {
	return Invariant{
		Name: "no-oversell",
		Check: func(st State) bool {
			return st.UnitsSold <= st.InitialQty && st.Stock >= 0
		},
	}
}
