package sample

import (
	"net/http"
	"sync"
	"time"
)

// CorrectServer is the same backend with the check-and-decrement held under a
// single lock, so the stock read and write can't be interleaved. Same wire
// format as BuggyServer, so the tool points at it unchanged and should always
// pass.
type CorrectServer struct {
	mu        sync.Mutex
	initial   int
	stock     int
	unitsSold int
	gap       time.Duration
}

func NewCorrectServer(stock int) *CorrectServer {
	return &CorrectServer{initial: stock, stock: stock}
}

func (s *CorrectServer) SetGap(d time.Duration) {
	s.mu.Lock()
	s.gap = d
	s.mu.Unlock()
}

func (s *CorrectServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/checkout", s.checkout)
	mux.HandleFunc("/state", s.state)
	return mux
}

func (s *CorrectServer) checkout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	s.mu.Lock()
	if s.stock <= 0 {
		s.mu.Unlock()
		writeJSON(w, http.StatusConflict, checkoutResult{OK: false, Reason: "sold out"})
		return
	}
	// The same gap the buggy server uses, but here it sits inside the lock so
	// it can't open a race window. Keeps the comparison honest.
	if s.gap > 0 {
		time.Sleep(s.gap)
	}
	s.stock--
	s.unitsSold++
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, checkoutResult{OK: true})
}

func (s *CorrectServer) state(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	st := State{Stock: s.stock, UnitsSold: s.unitsSold, Oversold: 0, InitialQty: s.initial}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, st)
}
