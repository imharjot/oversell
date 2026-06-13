// Package sample contains throwaway HTTP backends used as oversell's demo
// targets. The buggy one has a real read-modify-write race on stock; the
// correct one guards the same critical section. They share a wire format so
// the tool can point at either without changes.
package sample

// State is the observable snapshot returned by GET /state. The oracle reads
// these fields to decide whether an invariant held.
type State struct {
	Stock      int `json:"stock"`       // units remaining
	UnitsSold  int `json:"units_sold"`  // successful checkouts
	Oversold   int `json:"oversold"`    // sales the server itself knows were over capacity
	InitialQty int `json:"initial_qty"` // stock at start, for units_sold <= initial_qty
}

// checkoutResult is the JSON body returned by POST /checkout.
type checkoutResult struct {
	OK     bool   `json:"ok"`
	Reason string `json:"reason,omitempty"`
}
