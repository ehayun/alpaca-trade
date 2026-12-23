package engine

import "time"

// Status is everything the /engine page shows.
type Status struct {
	Keys        bool         `json:"keys"` // the keys of the engine account are on the server
	Account     *AccountView `json:"account"`
	Regime      Regime       `json:"regime"`
	Breaker     Breaker      `json:"breaker"`
	Locked      bool         `json:"locked"`
	Orders      bool         `json:"orders"` // the kernel sends orders (engine.orders)
	Book        []bookEntry  `json:"book"`   // the positions and pending entries of the kernel
	Sleeves     []Sleeve     `json:"sleeves"`
	Started     string       `json:"started"`
	CycleDay    string       `json:"cycleDay"`
	CycleAt     time.Time    `json:"cycleAt"`
	ReconcileAt time.Time    `json:"reconcileAt"`
	Error       string       `json:"error"` // the last error, cleared by the next good daily cycle
	Ledger      []Autopsy    `json:"ledger"`
	Limits      Params       `json:"limits"`
	spike       bool
}

// AccountView is the engine account.
type AccountView struct {
	Equity     float64        `json:"equity"`
	Cash       float64        `json:"cash"`
	LastEquity float64        `json:"lastEquity"`
	DayPct     float64        `json:"dayPct"`
	WeekPct    float64        `json:"weekPct"`
	FeedAgeSec float64        `json:"feedAgeSec"` // age of the last IEX trade of SPY; 0 outside trading hours
	Positions  []PositionView `json:"positions"`
	Orders     []OrderView    `json:"orders"`
}

type PositionView struct {
	Symbol   string  `json:"symbol"`
	Qty      float64 `json:"qty"`
	AvgEntry float64 `json:"avgEntry"`
	Price    float64 `json:"price"`
	PL       float64 `json:"pl"`
}

type OrderView struct {
	Symbol   string  `json:"symbol"`
	Side     string  `json:"side"`
	Type     string  `json:"type"`
	Qty      float64 `json:"qty"`
	Limit    float64 `json:"limit"`
	Status   string  `json:"status"`
	ClientID string  `json:"clientId"`
}

// Status is a copy of the state, with the last 30 autopsies of the ledger.
func (e *Engine) Status() Status {
	e.mu.Lock()
	s := e.st
	s.Started = e.saved.Started
	e.mu.Unlock()
	s.Locked = locked(e.p)
	s.Ledger, _ = readLedger(e.p, 30)
	return s
}
