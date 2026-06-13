package sample

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// BuggyServer decrements stock with a non-atomic read-modify-write and a
// deliberate gap between the read and the write. Two requests that both read
// stock==1 will both decide the sale is fine and both commit, so units_sold
// climbs past the stock that ever existed. That's the oversell we want to
// catch.
type BuggyServer struct {
	mu        sync.Mutex // guards unitsSold/oversold only, NOT the stock check
	initial   int
	stock     int
	unitsSold int
	oversold  int

	// gap widens the TOCTOU window. Tests can lower it; the default still
	// reproduces without being flaky.
	gap time.Duration
}

func NewBuggyServer(stock int) *BuggyServer {
	return &BuggyServer{initial: stock, stock: stock, gap: 200 * time.Microsecond}
}

// SetGap tunes the artificial delay between read and write.
func (s *BuggyServer) SetGap(d time.Duration) { s.gap = d }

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

	// Unguarded read of stock. This is the bug: the check and the decrement
	// are not one atomic step.
	current := s.stock
	if current <= 0 {
		writeJSON(w, http.StatusConflict, checkoutResult{OK: false, Reason: "sold out"})
		return
	}

	// Window where another goroutine reads the same `current` before we write.
	if s.gap > 0 {
		time.Sleep(s.gap)
	}

	s.stock = current - 1

	s.mu.Lock()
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
