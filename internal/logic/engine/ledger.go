package engine

import (
	"bufio"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Autopsy is the post-mortem of one closed trade, of the shadow book or of the account.
type Autopsy struct {
	At          time.Time `json:"at"`
	Book        string    `json:"book"` // "shadow" or "paper"
	Sleeve      string    `json:"sleeve"`
	Symbol      string    `json:"symbol"`
	Long        bool      `json:"long"`
	EntryDay    string    `json:"entryDay"`
	ExitDay     string    `json:"exitDay"`
	Entry       float64   `json:"entry"`
	Exit        float64   `json:"exit"`
	Qty         float64   `json:"qty"`
	ReturnPct   float64   `json:"returnPct"` // after costs; for a short, the fall of the price
	R           float64   `json:"r"`         // the result in units of the planned risk
	SlipBps     float64   `json:"slipBps"`   // slippage of entry and exit together
	Reason      string    `json:"reason"`    // why it ended: target, stop, time, regime, breaker
	RegimeIn    string    `json:"regimeIn"`
	RegimeOut   string    `json:"regimeOut"`
	HoldCandles int       `json:"holdCandles"`
}

var ledgerMu sync.Mutex

func ledgerPath(p Params) string { return filepath.Join(p.Dir, "trade_ledger.jsonl") }

// appendLedger adds autopsies to the end of the ledger; it never rewrites the file.
func appendLedger(p Params, list ...Autopsy) error {
	if len(list) == 0 {
		return nil
	}
	ledgerMu.Lock()
	defer ledgerMu.Unlock()
	if err := os.MkdirAll(p.Dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(ledgerPath(p), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	for _, a := range list {
		if err := enc.Encode(a); err != nil {
			f.Close()
			return err
		}
	}
	return f.Close()
}

// readLedger returns the last n autopsies, newest first.
func readLedger(p Params, n int) ([]Autopsy, error) {
	ledgerMu.Lock()
	defer ledgerMu.Unlock()
	f, err := os.Open(ledgerPath(p))
	if errors.Is(err, fs.ErrNotExist) {
		return []Autopsy{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var all []Autopsy
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		var a Autopsy
		if json.Unmarshal(sc.Bytes(), &a) == nil {
			all = append(all, a)
		}
	}
	out := []Autopsy{}
	for i := len(all) - 1; i >= 0 && len(out) < n; i-- {
		out = append(out, all[i])
	}
	return out, sc.Err()
}
