package engine

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/alpacahq/alpaca-trade-api-go/v3/alpaca"
	"github.com/shopspring/decimal"
)

// The execution kernel (phase 4) sends the orders of the sleeves to the engine account. No model and no page is in
// this path: it reads only the weights, the regime and the breaker. engine.orders in config.yaml turns it on.
//
//   - After the daily cycle, on closed candles: exits first, then entries for the sleeves with a weight above 0.
//   - A single stock (sleeves A and D): a limit order at the signal close, good till canceled, with its stop
//     (OTO). The next daily cycle cancels it when it did not fill: the shadow book also gives it one candle.
//   - A pair (sleeve B): two market orders for the next open.
//   - An exit: a market order for the next open, after the stop leg is canceled.
//   - Every order has a client_order_id made of the sleeve, the symbol and the signal day, so a retry after a lost
//     reply cannot send a second order: Alpaca refuses an id it has seen, and the kernel then reads that order.
//   - YELLOW: entries at half size. ORANGE: no entries, exits only. RED: everything closed by the breaker (trip).

// broker is what the kernel needs from Alpaca; *alpaca.Client has it, and the tests have a fake.
type broker interface {
	GetAccount() (*alpaca.Account, error)
	GetPositions() ([]alpaca.Position, error)
	GetOrders(alpaca.GetOrdersRequest) ([]alpaca.Order, error)
	GetOrderByClientOrderID(string) (*alpaca.Order, error)
	PlaceOrder(alpaca.PlaceOrderRequest) (*alpaca.Order, error)
	CancelOrder(string) error
	CloseAllPositions(alpaca.CloseAllPositionsRequest) ([]alpaca.Order, error)
}

// bookEntry is a position of the engine, from its entry order to its close. book.json keeps them.
type bookEntry struct {
	ID        string  `json:"id"` // client_order_id of the entry; the other leg is ID+"-b", the exits ID+"-x", ID+"-xb"
	Sleeve    string  `json:"sleeve"`
	Symbol    string  `json:"symbol"`
	Other     string  `json:"other,omitempty"`
	Long      bool    `json:"long"` // the side of Symbol; Other is the other way
	SignalDay string  `json:"signalDay"`
	Qty       float64 `json:"qty"`
	OtherQty  float64 `json:"otherQty,omitempty"`
	Ref       float64 `json:"ref"` // the close of the signal: the limit, or the price a market entry is measured against
	OtherRef  float64 `json:"otherRef,omitempty"`
	Stop      float64 `json:"stop,omitempty"`
	State     string  `json:"state"` // pending, open, exiting
	Entry     float64 `json:"entry"` // fill prices
	OtherFill float64 `json:"otherFill,omitempty"`
	ExitRef   float64 `json:"exitRef,omitempty"` // the close when the exit was sent
	Reason    string  `json:"reason,omitempty"`
}

func bookKey(sleeve, symbol, other string) string { return sleeve + ":" + symbol + "/" + other }

func entryID(e entry) string {
	id := "eng-" + e.Sleeve + "-" + e.Symbol
	if e.Other != "" {
		id += "-" + e.Other
	}
	return id + "-" + e.c[e.Index].Time
}

func dec(v float64) *decimal.Decimal {
	d := decimal.NewFromFloat(v)
	return &d
}

func f64(d *decimal.Decimal) float64 {
	if d == nil {
		return 0
	}
	return d.InexactFloat64()
}

// submit places an order once. When Alpaca refuses the id because it was used, the order is already there.
func (e *Engine) submit(req alpaca.PlaceOrderRequest) (*alpaca.Order, error) {
	o, err := e.client.PlaceOrder(req)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "client_order_id") {
		return e.client.GetOrderByClientOrderID(req.ClientOrderID)
	}
	return o, err
}

func side(buy bool) alpaca.Side {
	if buy {
		return alpaca.Buy
	}
	return alpaca.Sell
}

// kernelDaily sends the orders of one day. It runs after the daily cycle, in the loop goroutine.
func (e *Engine) kernelDaily(ctx context.Context, list []Sleeve) {
	e.mu.Lock()
	level, acct, at := e.st.Breaker.Level, e.st.Account, e.st.ReconcileAt
	e.mu.Unlock()
	// No orders on an old view of the account: the reconciliation runs every 5 minutes outside trading hours.
	if level == Red || locked(e.p) || acct == nil || acct.Equity <= 0 || time.Since(at) > 15*time.Minute {
		return
	}
	open, err := e.client.GetOrders(alpaca.GetOrdersRequest{Status: "open", Limit: 500, Nested: true})
	if err != nil {
		e.fail(ctx, "kernel orders", err)
		return
	}
	e.cancelStale(ctx, open)
	e.exits(ctx, open)
	if level.sizeFactor() > 0 {
		for _, s := range list {
			if s.Weight > 0 {
				e.enter(ctx, s, acct.Equity, level.sizeFactor())
			}
		}
	}
	e.saveBook(ctx)
}

// cancelStale cancels the entries that did not fill on the candle after their signal.
func (e *Engine) cancelStale(ctx context.Context, open []alpaca.Order) {
	for _, o := range open {
		b := e.byID(o.ClientOrderID)
		if b == nil || b.State != "pending" || o.FilledQty.IsPositive() {
			continue
		}
		if err := e.client.CancelOrder(o.ID); err != nil {
			e.fail(ctx, "cancel "+o.ClientOrderID, err)
			continue
		}
		delete(e.book, bookKey(b.Sleeve, b.Symbol, b.Other))
	}
}

func (e *Engine) byID(id string) *bookEntry {
	for _, b := range e.book {
		if b.ID == id || b.ID+"-b" == id {
			return b
		}
	}
	return nil
}

// exits sends a market order for each open position whose rule or time is up on the last close.
func (e *Engine) exits(ctx context.Context, open []alpaca.Order) {
	for _, b := range e.book {
		if b.State != "open" {
			continue
		}
		x, ok := e.findEntry(b)
		if !ok {
			continue
		}
		due, why := exitDue(x)
		if !due {
			continue
		}
		for _, o := range open { // the stop leg holds the shares; the engine account is only the engine's
			for _, l := range append([]alpaca.Order{o}, o.Legs...) {
				if l.Symbol == b.Symbol && (l.Status == "new" || l.Status == "accepted" || l.Status == "held" || l.Status == "pending_new") {
					if err := e.client.CancelOrder(l.ID); err != nil {
						e.fail(ctx, "cancel stop "+b.Symbol, err)
					}
				}
			}
		}
		last := len(x.c) - 1
		if _, err := e.submit(alpaca.PlaceOrderRequest{Symbol: b.Symbol, Qty: dec(b.Qty), Side: side(!b.Long), Type: alpaca.Market,
			TimeInForce: alpaca.Day, ClientOrderID: b.ID + "-x"}); err != nil {
			e.fail(ctx, "exit "+b.Symbol, err)
			continue
		}
		if b.Other != "" {
			if _, err := e.submit(alpaca.PlaceOrderRequest{Symbol: b.Other, Qty: dec(b.OtherQty), Side: side(b.Long), Type: alpaca.Market,
				TimeInForce: alpaca.Day, ClientOrderID: b.ID + "-xb"}); err != nil {
				e.fail(ctx, "exit "+b.Other, err)
			}
		}
		b.State, b.Reason, b.ExitRef = "exiting", why, x.c[last].Close
	}
}

// findEntry is the signal of a book entry in the entries of the last daily cycle.
func (e *Engine) findEntry(b *bookEntry) (entry, bool) {
	for _, x := range e.entries[b.Sleeve] {
		if x.Symbol == b.Symbol && x.Other == b.Other && x.c[x.Index].Time == b.SignalDay {
			return x, true
		}
	}
	return entry{}, false
}

// exitDue tells if the rule or the time of an entry ended the trade on a close up to the last candle, the same
// test as the shadow book (the stop is at Alpaca).
func exitDue(x entry) (bool, string) {
	j := x.Index + 1
	for k := j; k < len(x.c); k++ {
		if ok, why := x.exit(k); ok {
			return true, why
		}
		if k-j+1 >= x.Hold {
			return true, "זמן"
		}
	}
	return false, ""
}

// enter sends the entries of today's signals of one sleeve, within its capital.
func (e *Engine) enter(ctx context.Context, s Sleeve, equity, factor float64) {
	free := s.Weight * equity
	for _, b := range e.book {
		if b.Sleeve == s.Name {
			free -= b.Qty*b.Ref + b.OtherQty*b.OtherRef
		}
	}
	risk := equity * s.Risk * factor
	for _, x := range e.entries[s.Name] {
		if x.Index != len(x.c)-1 || e.book[bookKey(x.Sleeve, x.Symbol, x.Other)] != nil || free <= 0 {
			continue
		}
		b := &bookEntry{ID: entryID(x), Sleeve: x.Sleeve, Symbol: x.Symbol, Other: x.Other, Long: x.Long, SignalDay: x.c[x.Index].Time,
			Ref: x.c[x.Index].Close, State: "pending"}
		var err error
		if x.Other == "" {
			b.Stop = math.Round(x.Stop*100) / 100
			b.Qty = math.Floor(math.Min(risk/math.Abs(b.Ref-b.Stop), free/b.Ref))
			if b.Qty < 1 {
				continue
			}
			_, err = e.submit(alpaca.PlaceOrderRequest{Symbol: b.Symbol, Qty: dec(b.Qty), Side: side(b.Long), Type: alpaca.Limit,
				LimitPrice: dec(math.Round(b.Ref*100) / 100), TimeInForce: alpaca.GTC, OrderClass: alpaca.OTO,
				StopLoss: &alpaca.StopLoss{StopPrice: dec(b.Stop)}, ClientOrderID: b.ID})
		} else {
			// ponytail: a pair has no stop at Alpaca; its size takes a move of 10% against each leg as the risk.
			leg := math.Min(free/2, risk/0.10)
			b.OtherRef = x.o[x.Index].Close
			b.Qty, b.OtherQty = math.Floor(leg/b.Ref), math.Floor(leg/b.OtherRef)
			if b.Qty < 1 || b.OtherQty < 1 {
				continue
			}
			_, err = e.submit(alpaca.PlaceOrderRequest{Symbol: b.Symbol, Qty: dec(b.Qty), Side: side(b.Long), Type: alpaca.Market,
				TimeInForce: alpaca.Day, ClientOrderID: b.ID})
			if err == nil {
				_, err = e.submit(alpaca.PlaceOrderRequest{Symbol: b.Other, Qty: dec(b.OtherQty), Side: side(!b.Long), Type: alpaca.Market,
					TimeInForce: alpaca.Day, ClientOrderID: b.ID + "-b"})
			}
		}
		if err != nil {
			e.fail(ctx, "entry "+b.ID, err)
		}
		e.book[bookKey(b.Sleeve, b.Symbol, b.Other)] = b // also after an error: the reconciliation finds what is there
		free -= b.Qty*b.Ref + b.OtherQty*b.OtherRef
	}
}

// kernelReconcile updates the book from the orders and positions of the account. It returns the reconciliations in a
// row where the account and the book do not agree, and the average slippage of the last paper trades.
func (e *Engine) kernelReconcile(ctx context.Context, positions []alpaca.Position, now time.Time) (int, float64) {
	orders, err := e.client.GetOrders(alpaca.GetOrdersRequest{Status: "all", Limit: 500, After: now.AddDate(0, 0, -30), Nested: true})
	if err != nil {
		e.fail(ctx, "kernel orders", err)
		return e.desync, mean(e.slips)
	}
	byID := map[string]alpaca.Order{}
	for _, o := range orders {
		byID[o.ClientOrderID] = o
		for _, l := range o.Legs {
			byID[o.ClientOrderID+"/stop"] = l
		}
	}
	held := map[string]float64{}
	for _, p := range positions {
		held[p.Symbol] = p.Qty.InexactFloat64() // negative for a short
	}
	changed := false
	var done []Autopsy
	for k, b := range e.book {
		switch b.State {
		case "pending":
			o, ok := byID[b.ID]
			if !ok {
				continue
			}
			other, okOther := byID[b.ID+"-b"]
			switch {
			case o.Status == "filled" && (b.Other == "" || okOther && other.Status == "filled"):
				b.State, b.Entry, b.Qty, changed = "open", f64(o.FilledAvgPrice), o.FilledQty.InexactFloat64(), true
				if b.Other != "" {
					b.OtherFill, b.OtherQty = f64(other.FilledAvgPrice), other.FilledQty.InexactFloat64()
				}
			case !o.FilledQty.IsPositive() && (o.Status == "canceled" || o.Status == "expired" || o.Status == "rejected"):
				delete(e.book, k)
				changed = true
			}
		default: // open or exiting: closed when the account holds none of it
			if held[b.Symbol] != 0 || b.Other != "" && held[b.Other] != 0 {
				continue
			}
			done = append(done, e.paperAutopsy(b, byID, now))
			delete(e.book, k)
			changed = true
		}
	}
	want := map[string]float64{}
	for _, b := range e.book {
		if b.State == "pending" {
			continue // a partial fill is still on its way
		}
		sign := map[bool]float64{true: 1, false: -1}
		want[b.Symbol] += sign[b.Long] * b.Qty
		if b.Other != "" {
			want[b.Other] -= sign[b.Long] * b.OtherQty
		}
	}
	pending := map[string]bool{}
	for _, b := range e.book {
		if b.State == "pending" {
			pending[b.Symbol], pending[b.Other] = true, true
		}
	}
	e.desync++
	if sameBook(want, held, pending) {
		e.desync = 0
	}
	for _, a := range done {
		e.slips = append(e.slips, a.SlipBps)
		if len(e.slips) > 20 {
			e.slips = e.slips[1:]
		}
	}
	if err := appendLedger(e.p, done...); err != nil {
		e.fail(ctx, "ledger", err)
	}
	if changed {
		e.saveBook(ctx)
	}
	return e.desync, mean(e.slips)
}

// sameBook compares the shares the book expects with the account; symbols with a pending entry are left out.
func sameBook(want, held map[string]float64, pending map[string]bool) bool {
	for s, q := range held {
		if !pending[s] && math.Abs(want[s]-q) > 1e-9 {
			return false
		}
	}
	for s, q := range want {
		if !pending[s] && q != 0 && held[s] == 0 {
			return false
		}
	}
	return true
}

// paperAutopsy is the post-mortem of a closed position of the account, from its fills.
func (e *Engine) paperAutopsy(b *bookEntry, byID map[string]alpaca.Order, now time.Time) Autopsy {
	exit, reason, ref := 0.0, b.Reason, b.ExitRef
	if o, ok := byID[b.ID+"-x"]; ok && o.Status == "filled" {
		exit = f64(o.FilledAvgPrice)
	} else if o, ok := byID[b.ID+"/stop"]; ok && o.Status == "filled" {
		exit, reason, ref = f64(o.FilledAvgPrice), "סטופ", b.Stop
	} else {
		reason = "נסגר מחוץ למנוע" // the breaker, or by hand
	}
	bps := func(fill, ref float64, buy bool) float64 {
		if fill == 0 || ref == 0 {
			return 0
		}
		if buy {
			return 10000 * (fill/ref - 1)
		}
		return 10000 * (1 - fill/ref)
	}
	slip := bps(b.Entry, b.Ref, b.Long) + bps(exit, ref, !b.Long)
	e.mu.Lock()
	regimes := e.saved.Regimes
	e.mu.Unlock()
	day := now.Format(time.DateOnly)
	a := Autopsy{At: now, Book: "paper", Sleeve: b.Sleeve, Symbol: b.Symbol, Long: b.Long, EntryDay: b.SignalDay, ExitDay: day,
		Entry: b.Entry, Exit: exit, Qty: b.Qty, SlipBps: slip, Reason: reason, RegimeIn: regimes[b.SignalDay], RegimeOut: regimes[day]}
	if b.Other != "" {
		a.Symbol += "/" + b.Other
	}
	if exit > 0 && b.Entry > 0 {
		a.ReturnPct = legReturn(b.Entry, exit, b.Long)
		if o, ok := byID[b.ID+"-xb"]; ok && b.Other != "" && o.Status == "filled" && b.OtherFill > 0 {
			a.ReturnPct = (a.ReturnPct + legReturn(b.OtherFill, f64(o.FilledAvgPrice), !b.Long)) / 2
		}
		if b.Stop > 0 {
			a.R = a.ReturnPct / (100 * math.Abs(b.Entry-b.Stop) / b.Entry)
		}
	}
	return a
}

func (e *Engine) saveBook(ctx context.Context) {
	e.save(ctx, "book.json", e.book)
	list := make([]bookEntry, 0, len(e.book))
	for _, b := range e.book {
		list = append(list, *b)
	}
	e.mu.Lock()
	e.st.Book = list
	e.mu.Unlock()
}
