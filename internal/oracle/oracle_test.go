package oracle

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestNoOversellHolds(t *testing.T) {
	st := State{Stock: 0, UnitsSold: 1, InitialQty: 1}
	if v := Evaluate(st, []Invariant{NoOversell()}); v != nil {
		t.Fatalf("expected no violation, got %v", v)
	}
}

func TestNoOversellCatchesExcessSales(t *testing.T) {
	st := State{Stock: 0, UnitsSold: 3, InitialQty: 1, Oversold: 2}
	v := Evaluate(st, []Invariant{NoOversell()})
	if v == nil {
		t.Fatal("expected a violation for units_sold > initial_qty")
	}
	if v.Invariant != "no-oversell" {
		t.Fatalf("invariant name = %q", v.Invariant)
	}
}

func TestNoOversellCatchesNegativeStock(t *testing.T) {
	st := State{Stock: -1, UnitsSold: 1, InitialQty: 1}
	if v := Evaluate(st, []Invariant{NoOversell()}); v == nil {
		t.Fatal("expected a violation for negative stock")
	}
}

func TestFetchReadsState(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"stock":2,"units_sold":3,"oversold":0,"initial_qty":5}`))
	}))
	defer srv.Close()

	st, err := NewProbe(srv.URL).Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := State{Stock: 2, UnitsSold: 3, InitialQty: 5}
	if st != want {
		t.Fatalf("got %+v, want %+v", st, want)
	}
}

func TestFetchNonOK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusInternalServerError)
	}))
	defer srv.Close()

	if _, err := NewProbe(srv.URL).Fetch(context.Background()); err == nil {
		t.Fatal("expected error on 500")
	}
}

// SettleAndFetch must wait out a backend that is still mutating state, so a
// slow-but-consistent server isn't judged mid-flight.
func TestSettleWaitsForQuiescence(t *testing.T) {
	var sold atomic.Int64
	// First few reads climb, then the value freezes. Settling should return the
	// frozen value, not an early one.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v := sold.Load()
		if v < 3 {
			sold.Add(1)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"stock":0,"units_sold":` + itoa(int(v)) + `,"oversold":0,"initial_qty":3}`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	st, err := NewProbe(srv.URL).SettleAndFetch(ctx, 5*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if st.UnitsSold != 3 {
		t.Fatalf("settled at units_sold=%d, want 3", st.UnitsSold)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
