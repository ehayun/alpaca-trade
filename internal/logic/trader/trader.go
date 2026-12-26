// Package trader is the automatic trader on its own account (docs/auto-trader-plan.md). On each trading day, 1 hour
// after the open, it runs the strategy scan on daily candles and then on 4-hour candles, and sends an order for each
// signal on a stock that the account does not have: a buy for a buy signal and a short for a sell (exit) signal,
// 2 shares from the daily run and 1 from the 4-hour run. Each order has a bracket: a take profit and a stop loss at 5%.
// Only the bracket closes a position; a signal never does. Its records are its own, in Config.Dir.
package trader

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"alpaca-app/internal/logic/jsonfile"
	"alpaca-app/internal/logic/trade"
	"alpaca-app/internal/model"
)

// Run kinds.
const (
	Daily = "daily"
	H4    = "h4"
)

// Config comes from trader in config.yaml.
type Config struct {
	Dir           string        // the records: log.jsonl, state.json and scans/
	AfterOpen     time.Duration // from the open to the daily run
	DailyShares   int
	H4Shares      int
	TakeProfitPct float64
	StopLossPct   float64
}

// Entry is one line of the log: an order that was sent, or a signal that was skipped, or a run.
type Entry struct {
	Time    time.Time `json:"time"`
	Run     string    `json:"run"`              // Daily or H4
	Symbol  string    `json:"symbol,omitempty"` // empty for a line about the run
	Signal  string    `json:"signal,omitempty"` // model.SignalBuy or model.SignalExit
	Side    string    `json:"side,omitempty"`   // buy, or sell for a short
	Qty     int       `json:"qty,omitempty"`
	Price   float64   `json:"price,omitempty"`  // the close of the scan
	Target  float64   `json:"target,omitempty"` // take profit
	Stop    float64   `json:"stop,omitempty"`   // stop loss
	OrderID string    `json:"orderId,omitempty"`
	Skipped string    `json:"skipped,omitempty"` // why no order was sent (Hebrew, for the page)
	Note    string    `json:"note,omitempty"`    // a line about the run: how many stocks and signals, or its error
}

// Hebrew text of the log, for the page.
const (
	msgBusy       = "יש כבר פוזיציה או פקודה פתוחה במניה"
	msgNoPrice    = "אין מחיר"
	msgFailed     = "הפקודה נכשלה: "
	msgClosed     = "השוק נסגר"
	msgNoCalendar = "לוח המסחר של Alpaca לא נטען: נרות 4 השעות לא מדויקים, הריצה לא רצה"
)

// order is what decide wants to send.
type order struct {
	entry Entry
	in    model.OrderInput
}

// decide makes the orders of the signals of one run. busy has the symbols with a position or an open order; a
// symbol gets one order a run.
func decide(cfg Config, run, day string, matches []model.ScanMatch, busy map[string]bool, now time.Time) (orders []order, skipped []Entry) {
	qty := cfg.DailyShares
	if run == H4 {
		qty = cfg.H4Shares
	}
	for _, m := range matches {
		e := Entry{Time: now, Run: run, Symbol: m.Symbol, Signal: m.Signal, Price: m.Close}
		if m.Signal != model.SignalBuy && m.Signal != model.SignalExit {
			continue
		}
		if busy[m.Symbol] {
			e.Skipped = msgBusy
			skipped = append(skipped, e)
			continue
		}
		if m.Close <= 0 {
			e.Skipped = msgNoPrice
			skipped = append(skipped, e)
			continue
		}
		busy[m.Symbol] = true
		up, down := price(m.Close*(1+cfg.TakeProfitPct/100)), price(m.Close*(1-cfg.StopLossPct/100))
		e.Qty, e.Side, e.Target, e.Stop = qty, "buy", up, down
		if m.Signal == model.SignalExit { // a short: the profit is when the price goes down
			e.Side, e.Target, e.Stop = "sell", price(m.Close*(1-cfg.TakeProfitPct/100)), price(m.Close*(1+cfg.StopLossPct/100))
		}
		orders = append(orders, order{e, model.OrderInput{
			ClientOrderID: fmt.Sprintf("auto-%s-%s", day, m.Symbol), // one order for a stock a day, also after a restart
			Symbol:        m.Symbol, Side: e.Side, Type: "market", Qty: strconv.Itoa(qty),
			StopPrice: strconv.FormatFloat(e.Stop, 'f', -1, 64), TakeProfit: strconv.FormatFloat(e.Target, 'f', -1, 64),
			Short: e.Side == "sell",
		}})
	}
	return orders, skipped
}

// price rounds to the tick of Alpaca: a cent from $1, else a hundredth of a cent.
func price(p float64) float64 {
	if p >= 1 {
		return math.Round(p*100) / 100
	}
	return math.Round(p*10000) / 10000
}

// send sends the orders of one run to the account of the trader and returns the log of the run.
func send(ctx context.Context, cfg Config, run, day string, matches []model.ScanMatch, close time.Time) []Entry {
	now := time.Now()
	busy, err := trade.Busy(ctx)
	if err != nil {
		return []Entry{{Time: now, Run: run, Note: "קריאת החשבון נכשלה: " + err.Error()}}
	}
	orders, log := decide(cfg, run, day, matches, busy, now)
	for _, o := range orders {
		if !time.Now().Before(close) { // a market order would wait for the next open, with an old signal
			o.entry.Skipped = msgClosed
			log = append(log, o.entry)
			continue
		}
		got, err := trade.PlaceOrder(ctx, o.in)
		if err != nil {
			o.entry.Skipped = msgFailed + err.Error()
		} else {
			o.entry.OrderID = got.ID
		}
		log = append(log, o.entry)
	}
	return log
}

var mu sync.Mutex // the files of Config.Dir

func appendLog(cfg Config, entries []Entry) error {
	mu.Lock()
	defer mu.Unlock()
	if err := os.MkdirAll(cfg.Dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(cfg.Dir, "log.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	for _, e := range entries {
		if err := enc.Encode(e); err != nil {
			f.Close()
			return err
		}
	}
	return f.Close()
}

// Log returns the last n lines of the log, the newest first.
func Log(cfg Config, n int) ([]Entry, error) {
	mu.Lock()
	defer mu.Unlock()
	data, err := os.ReadFile(filepath.Join(cfg.Dir, "log.jsonl"))
	if errors.Is(err, os.ErrNotExist) {
		return []Entry{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Entry{}
	dec := json.NewDecoder(bytes.NewReader(data))
	for dec.More() {
		var e Entry
		if err := dec.Decode(&e); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	out = out[max(0, len(out)-n):]
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}

// state is the last day of each run, so a restart does not run it again.
type state struct {
	Daily string `json:"daily"`
	H4    string `json:"h4"`
}

func loadState(cfg Config) state {
	var s state
	if data, err := os.ReadFile(filepath.Join(cfg.Dir, "state.json")); err == nil {
		json.Unmarshal(data, &s) // a broken file is no runs yet
	}
	return s
}

func saveState(cfg Config, s state) error {
	return jsonfile.Write(filepath.Join(cfg.Dir, "state.json"), s)
}

// saveScan keeps the scan of a run: scans/<day>-<run>.json.
func saveScan(cfg Config, day, run string, s model.ScanStatus) error {
	return jsonfile.Write(filepath.Join(cfg.Dir, "scans", day+"-"+run+".json"), s)
}
