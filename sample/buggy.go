package sample

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// BuggyServer models the classic check-then-act inventory bug: it reads stock,
// decides the sale is fine, then commits the decrement as a *separate* step.
// Two requests can both read stock==1, both decide "fine", and both commit, so
// units_sold climbs past the stock that ever existed. That's the oversell.
//
// Every field is still touched under the mutex, so there's no memory data race
// to trip the race detector. The defect is logical, not a torn read. That also
// matches reality: a real backend's read and write are each safe on their own
// (a DB SELECT then an UPDATE); the bug is that they aren't one transaction.
type BuggyServer struct {
	mu        sync.Mutex
	initial   int
	stock     int
	unitsSold int
	oversold  int

	// gap is how long a request sits between deciding to sell and committing
	// the decrement. It widens the window so the race reproduces reliably
	// instead of depending on lucky scheduling.
	gap time.Duration
}

func NewBuggyServer(stock int) *BuggyServer {
	return &BuggyServer{initial: stock, stock: stock, gap: 2 * time.Millisecond}
}

// SetGap tunes the delay between the check and the commit.
func (s *BuggyServer) SetGap(d time.Duration) {
	s.mu.Lock()
	s.gap = d
	s.mu.Unlock()
}

func (s *BuggyServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/checkout", s.checkout)
	mux.HandleFunc("/state", s.state)
	return mux
}

func (s *BuggyServer) checkout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	// Step 1: read + decide, then release the lock. This is the "time of
	// check".
	s.mu.Lock()
	current := s.stock
	gap := s.gap
	s.mu.Unlock()

	if current <= 0 {
		writeJSON(w, http.StatusConflict, checkoutResult{OK: false, Reason: "sold out"})
		return
	}

	// The window. Other requests run their own step 1 here and see the same
	// stock we did, because nobody has committed yet.
	if gap > 0 {
		time.Sleep(gap)
	}

	// Step 2: commit, based on the stale decision from step 1. We blindly
	// decrement instead of re-checking under the lock.
	s.mu.Lock()
	s.stock = current - 1
	s.unitsSold++
	if s.unitsSold > s.initial {
		s.oversold++
	}
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, checkoutResult{OK: true})
}

func (s *BuggyServer) state(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	st := State{Stock: s.stock, UnitsSold: s.unitsSold, Oversold: s.oversold, InitialQty: s.initial}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, st)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
