package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/alpacahq/alpaca-trade-api-go/v3/alpaca"
	"github.com/alpacahq/alpaca-trade-api-go/v3/marketdata"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/shopspring/decimal"

	"alpaca-app/internal/logic/jsonfile"
	"alpaca-app/internal/logic/market"
	"alpaca-app/internal/logic/trade"
	"alpaca-app/internal/model"
)

// Universe is what the engine trades and watches. Index are the symbols of the radar.
type Universe struct {
	Symbols []string
	Pairs   [][2]string
}

var index = []string{"SPY", "QQQ", "VIXY"}

// Engine runs the three loops. One goroutine (Run) does all the work; the page reads a copy of the status.
type Engine struct {
	p      Params
	u      Universe
	client broker             // the engine account, paper only; nil without keys
	quotes *marketdata.Client // IEX quotes on the key of the engine
	fetch  func(ctx context.Context, symbols []string, days int) (map[string][]model.Candle, error)

	mu      sync.Mutex
	st      Status
	sleeves []Sleeve
	saved   savedState
	logged  map[string]bool    // trades already in the ledger
	entries map[string][]entry // of the last daily cycle, by sleeve: the kernel finds its exits in them
	book    map[string]*bookEntry
	slips   []float64 // slippage of the last paper trades, newest last
	desync  int
	quoteAt time.Time // the last good IEX quote; a quote that keeps failing becomes a stale feed
}

// savedState is engine.json: what the engine must keep across restarts.
type savedState struct {
	Started     string            `json:"started"`     // first day of the engine; the live shadow book starts here
	Week        string            `json:"week"`        // year and week of WeekEquity
	WeekEquity  float64           `json:"weekEquity"`  // equity at the start of the week
	FirstDay    string            `json:"firstDay"`    // the day the engine first read its account
	FirstEquity float64           `json:"firstEquity"` // the equity it read then
	Regimes     map[string]string `json:"regimes"`     // regime of each day, for the post-mortems
}

// New makes the engine. Without its keys the engine still runs the radar and the shadow book, and shows that the
// account is not connected; with keys that are not its own it does not start.
func New(p Params, u Universe, getenv func(string) string) (*Engine, error) {
	client, quotes, err := newClient(getenv)
	if err != nil && err != ErrNoKeys {
		return nil, err
	}
	e := &Engine{p: p, u: u, quotes: quotes, logged: map[string]bool{}, book: map[string]*bookEntry{},
		fetch: func(ctx context.Context, symbols []string, days int) (map[string][]model.Candle, error) {
			return market.CandlesMulti(ctx, symbols, days, false)
		}}
	if client != nil { // a nil *alpaca.Client in the interface would not be nil
		e.client = client
	}
	e.st = Status{Keys: client != nil, Orders: p.Orders, Limits: p, Breaker: Breaker{Level: Green}, Sleeves: []Sleeve{}, Book: []bookEntry{}}
	readJSON(filepath.Join(p.Dir, "engine.json"), &e.saved)
	readJSON(filepath.Join(p.Dir, "regime_state.json"), &e.st.Regime)
	readJSON(filepath.Join(p.Dir, "breaker.json"), &e.st.Breaker)
	readJSON(filepath.Join(p.Dir, "book.json"), &e.book)
	for _, b := range e.book {
		e.st.Book = append(e.st.Book, *b)
	}
	if e.saved.Regimes == nil {
		e.saved.Regimes = map[string]string{}
	}
	if locked(p) {
		e.st.Breaker.Level = Red
	}
	old, _ := readLedger(p, 1<<30)
	for _, a := range old {
		e.logged[ledgerKey(a)] = true
		if a.Book == "paper" && len(e.slips) < 20 {
			e.slips = append([]float64{a.SlipBps}, e.slips...) // readLedger gives the newest first
		}
	}
	return e, nil
}

func readJSON(path string, v any) {
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, v)
	}
}

// Run is the loop, until ctx ends. Each tick: the kernel reconciles (often in trading hours, rarely outside them),
// the radar runs when it is due, and the daily cycle runs once after the close.
func (e *Engine) Run(ctx context.Context) {
	t := time.NewTicker(e.p.Reconcile)
	defer t.Stop()
	var day string
	var open, close time.Time
	var sessionOK bool
	var nextRadar time.Time
	ticks := 0
	for {
		now := time.Now().Round(0)
		if d := trade.Day(now); d != day {
			o, c, ok, err := trade.Session(ctx, now)
			if err != nil {
				e.fail(ctx, "market calendar", err)
			} else {
				day, open, close, sessionOK, nextRadar = d, o, c, ok, o
			}
		}
		inSession := sessionOK && !now.Before(open) && now.Before(close)
		if e.client != nil && (inSession || ticks%20 == 0) {
			e.guard(ctx, "kernel", func() { e.reconcile(ctx, now, inSession) })
		}
		if inSession && (!now.Before(nextRadar) || e.spikeDue()) {
			for !nextRadar.After(now) {
				nextRadar = nextRadar.Add(e.p.RadarEvery)
			}
			e.guard(ctx, "radar", func() { e.radar(ctx, now, true) })
		}
		ready := sessionOK && now.After(close.Add(20*time.Minute)) // the bars are 16 minutes late
		if day != "" && (e.lastCycleDay() == "" || ready && e.lastCycleDay() != day) {
			e.guard(ctx, "cycle", func() { e.cycle(ctx, now, day, ready) })
		}
		ticks++
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// guard runs one step. A panic sends the breaker to RED; an error is shown on the page.
func (e *Engine) guard(ctx context.Context, what string, f func()) {
	defer func() {
		if r := recover(); r != nil {
			e.fail(ctx, what, fmt.Errorf("panic: %v", r))
			e.trip(ctx, Health{Panic: true}, time.Now())
		}
	}()
	f()
}

func (e *Engine) fail(ctx context.Context, what string, err error) {
	g.Log().Errorf(ctx, "engine, %s: %+v", what, err)
	e.mu.Lock()
	e.st.Error = what + ": " + err.Error()
	e.mu.Unlock()
}

func (e *Engine) lastCycleDay() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.st.CycleDay
}

func (e *Engine) spikeDue() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.st.spike
}

// cycle is the work of the day after the close: the radar on closed candles, then the sleeves, the shadow book,
// the validation and the weights. At the first start it also runs during the day, on the candles closed until then.
func (e *Engine) cycle(ctx context.Context, now time.Time, day string, closed bool) {
	data, err := e.fetch(ctx, e.allSymbols(), 1100)
	if err != nil {
		e.fail(ctx, "daily candles", err)
		e.mu.Lock()
		e.st.CycleDay = "failed" // try again on the next ready tick, not at once
		e.mu.Unlock()
		return
	}
	if !closed {
		for s, c := range data {
			if n := len(c); n > 0 && c[n-1].Time == day {
				data[s] = c[:n-1] // the candle of today is not closed
			}
		}
	}
	e.mu.Lock()
	if e.saved.Started == "" {
		e.saved.Started = day
	}
	started := e.saved.Started
	e.mu.Unlock()
	e.radarOn(ctx, now, data)
	list, autopsies := e.runSleeves(data, started)
	e.mu.Lock()
	allocate(list, e.st.Regime.Regime, e.p)
	e.sleeves, e.st.Sleeves, e.st.CycleDay, e.st.CycleAt, e.st.Error = list, list, day, now, ""
	saved := e.saved
	e.mu.Unlock()
	if err := appendLedger(e.p, autopsies...); err != nil {
		e.fail(ctx, "ledger", err)
	}
	e.save(ctx, "weights.json", list)
	e.save(ctx, "engine.json", saved)
	if closed && e.p.Orders && e.client != nil {
		e.kernelDaily(ctx, list)
	}
}

// runSleeves runs each sleeve on all the data, validates it, and makes the live shadow book from the days since
// the engine started. Live trades that closed and are not in the ledger yet come back as autopsies.
func (e *Engine) runSleeves(data map[string][]model.Candle, started string) ([]Sleeve, []Autopsy) {
	e.entries = map[string][]entry{}
	universe := map[string][]model.Candle{}
	set := map[string]bool{}
	for _, s := range e.u.Symbols {
		if c := data[s]; len(c) > 0 {
			universe[s] = c
			for _, x := range c {
				set[x.Time] = true
			}
		}
	}
	days := sortedDays(set)
	e.mu.Lock()
	regimes := e.saved.Regimes
	e.mu.Unlock()
	var list []Sleeve
	var autopsies []Autopsy
	for _, sl := range sleeves {
		entries := sl.entries(universe, e.u.Pairs)
		e.entries[sl.Name] = entries
		all, _ := simulate(entries, e.p)
		var live []entry
		for _, x := range entries {
			if x.c[x.Index].Time >= started {
				live = append(live, x)
			}
		}
		trades, fills := simulate(live, e.p)
		s := Sleeve{Name: sl.Name, Title: sl.Title, Regimes: sl.Regimes, Validation: validate(all, days, e.p), Fills: fills, Open: []Shadow{}}
		var r []float64
		for _, t := range trades {
			if t.Open {
				s.Open = append(s.Open, Shadow{Symbol: t.Symbol, Other: t.Other, Long: t.Long, EntryDay: t.EntryDay, Entry: t.Entry, ReturnPct: t.ReturnPct})
				continue
			}
			r = append(r, t.ReturnPct)
			a := autopsy(t, regimes)
			if k := ledgerKey(a); !e.logged[k] {
				e.logged[k] = true
				autopsies = append(autopsies, a)
			}
		}
		s.LiveN, s.LiveMean = len(r), mean(r)
		s.Health = health(s.LiveN, s.LiveMean, s.Validation)
		list = append(list, s)
	}
	return list, autopsies
}

func autopsy(t position, regimes map[string]string) Autopsy {
	a := Autopsy{At: time.Now(), Book: "shadow", Sleeve: t.Sleeve, Symbol: t.Symbol, Long: t.Long, EntryDay: t.EntryDay, ExitDay: t.ExitDay,
		Entry: t.Entry, Exit: t.Exit, ReturnPct: t.ReturnPct, SlipBps: t.SlipBps, Reason: t.Reason,
		RegimeIn: regimes[t.EntryDay], RegimeOut: regimes[t.ExitDay], HoldCandles: t.ExitIdx - t.EntryIdx}
	if t.Other != "" {
		a.Symbol += "/" + t.Other
	}
	if t.RiskPct > 0 {
		a.R = t.ReturnPct / (100 * t.RiskPct)
	}
	return a
}

// allSymbols are the symbols of the radar and of the universe, once each.
func (e *Engine) allSymbols() []string {
	list := append(append([]string{}, index...), e.u.Symbols...)
	slices.Sort(list)
	return slices.Compact(list)
}

func ledgerKey(a Autopsy) string { return a.Book + a.Sleeve + a.Symbol + a.EntryDay }

// radar runs the radar on new data; intraday the open candle is part of it.
func (e *Engine) radar(ctx context.Context, now time.Time, intraday bool) {
	data, err := e.fetch(ctx, e.allSymbols(), 140)
	if err != nil {
		e.fail(ctx, "radar candles", err)
		return
	}
	e.radarOn(ctx, now, data)
	e.mu.Lock()
	list := slices.Clone(e.sleeves) // the page may be reading the old list
	allocate(list, e.st.Regime.Regime, e.p)
	e.sleeves, e.st.Sleeves = list, list
	e.mu.Unlock()
	e.save(ctx, "weights.json", list)
}

func (e *Engine) radarOn(ctx context.Context, now time.Time, data map[string][]model.Candle) {
	universe := map[string][]model.Candle{}
	for _, s := range e.u.Symbols {
		universe[s] = data[s]
	}
	t, ok := telemetry(data["SPY"], data["QQQ"], data["VIXY"], universe)
	if !ok {
		e.fail(ctx, "radar", fmt.Errorf("not enough candles of %v", index))
		return
	}
	e.mu.Lock()
	r := step(e.st.Regime, classify(t, e.p), t, e.p, now)
	e.st.Regime, e.st.spike = r, false
	e.saved.Regimes[trade.Day(now)] = r.Regime
	saved := e.saved
	e.mu.Unlock()
	e.save(ctx, "regime_state.json", r)
	e.save(ctx, "engine.json", saved)
}

// reconcile reads the account, checks the feed and the spike, and runs the breaker.
func (e *Engine) reconcile(ctx context.Context, now time.Time, inSession bool) {
	acct, err := e.client.GetAccount()
	if err != nil {
		e.fail(ctx, "account", err)
		return
	}
	positions, err := e.client.GetPositions()
	if err != nil {
		e.fail(ctx, "positions", err)
		return
	}
	orders, err := e.client.GetOrders(alpaca.GetOrdersRequest{Status: "open", Limit: 100})
	if err != nil {
		e.fail(ctx, "orders", err)
		return
	}
	v := accountView(acct, positions, orders)
	h := Health{}
	if e.p.Orders {
		h.DesyncRun, h.SlipBps = e.kernelReconcile(ctx, positions, now)
	}
	if inSession {
		if e.quoteAt.IsZero() {
			e.quoteAt = now
		}
		if q, err := e.quotes.GetLatestTrade("SPY", marketdata.GetLatestTradeRequest{}); err != nil {
			e.fail(ctx, "IEX quote", err)
			h.FeedAge = now.Sub(e.quoteAt)
		} else {
			e.quoteAt = q.Timestamp
			h.FeedAge = now.Sub(q.Timestamp)
			v.FeedAgeSec = h.FeedAge.Seconds()
			e.mu.Lock()
			e.st.spike = spike(e.st.Regime, q.Price, e.p)
			e.mu.Unlock()
		}
	}
	e.mu.Lock()
	nyDay, _ := time.Parse(time.DateOnly, trade.Day(now))
	year, week := nyDay.ISOWeek()
	setBases(&e.saved, &v, fmt.Sprint(year, "-", week), trade.Day(now))
	if e.saved.WeekEquity > 0 {
		v.WeekPct = 100 * (v.Equity/e.saved.WeekEquity - 1)
	}
	h.DayPct, h.WeekPct = v.DayPct, v.WeekPct
	h.HighVol = e.st.Regime.Regime == VolExpansion || e.st.Regime.Regime == MacroEventRisk
	e.st.Account, e.st.ReconcileAt = &v, now
	saved := e.saved
	e.mu.Unlock()
	e.save(ctx, "engine.json", saved)
	e.trip(ctx, h, now)
	// RED stays flat: close again what is still there (a failed close, or an order that filled after it).
	e.mu.Lock()
	red := e.st.Breaker.Level == Red
	e.mu.Unlock()
	if red && (len(positions) > 0 || len(orders) > 0) {
		if _, err := e.client.CloseAllPositions(alpaca.CloseAllPositionsRequest{CancelOrders: true}); err != nil {
			e.fail(ctx, "flatten", err)
		}
	}
}

// trip runs the breaker. On a new RED it writes the lock and closes all the positions of the engine account.
func (e *Engine) trip(ctx context.Context, h Health, now time.Time) {
	e.mu.Lock()
	before := e.st.Breaker
	b := next(before, h, e.p, trade.Day(now), now)
	e.st.Breaker = b
	e.mu.Unlock()
	if b == before {
		return
	}
	e.save(ctx, "breaker.json", b)
	if b.Level != Red || before.Level == Red {
		return
	}
	if err := writeLock(e.p, b); err != nil {
		e.fail(ctx, "lock", err)
	}
	if e.client == nil {
		return
	}
	if _, err := e.client.CloseAllPositions(alpaca.CloseAllPositionsRequest{CancelOrders: true}); err != nil {
		e.fail(ctx, "flatten", err)
	}
}

// Release removes the lock of RED: Eli's button on the page.
func (e *Engine) Release(ctx context.Context) error {
	if err := release(e.p); err != nil {
		return err
	}
	e.mu.Lock()
	e.st.Breaker = Breaker{Level: Green, Reason: "שוחרר ידנית", Since: time.Now(), Day: trade.Day(time.Now())}
	b := e.st.Breaker
	e.mu.Unlock()
	e.save(ctx, "breaker.json", b)
	return nil
}

func (e *Engine) save(ctx context.Context, name string, v any) {
	if err := jsonfile.Write(filepath.Join(e.p.Dir, name), v); err != nil {
		e.fail(ctx, name, err)
	}
}

func accountView(a *alpaca.Account, positions []alpaca.Position, orders []alpaca.Order) AccountView {
	f := func(d decimal.Decimal) float64 { return d.InexactFloat64() }
	v := AccountView{Equity: f(a.Equity), Cash: f(a.Cash), LastEquity: f(a.LastEquity), Positions: []PositionView{}, Orders: []OrderView{}}
	for _, p := range positions {
		pv := PositionView{Symbol: p.Symbol, Qty: f(p.Qty), AvgEntry: f(p.AvgEntryPrice)}
		if p.CurrentPrice != nil {
			pv.Price = f(*p.CurrentPrice)
		}
		if p.UnrealizedPL != nil {
			pv.PL = f(*p.UnrealizedPL)
		}
		v.Positions = append(v.Positions, pv)
	}
	for _, o := range orders {
		ov := OrderView{Symbol: o.Symbol, Side: string(o.Side), Type: string(o.Type), Status: o.Status, ClientID: o.ClientOrderID}
		if o.Qty != nil {
			ov.Qty = f(*o.Qty)
		}
		if o.LimitPrice != nil {
			ov.Limit = f(*o.LimitPrice)
		}
		v.Orders = append(v.Orders, ov)
	}
	return v
}

// setBases sets the day and week changes of the account. On the day the engine first reads the account, the base
// of both is the equity it read then: the last_equity of a new paper account is its first balance, not a close.
func setBases(s *savedState, v *AccountView, week, day string) {
	if s.FirstDay == "" {
		s.FirstDay, s.FirstEquity, s.Week = day, v.Equity, "" // also a week base from before this field
	}
	if s.Week != week {
		s.Week, s.WeekEquity = week, v.LastEquity
		if day == s.FirstDay {
			s.WeekEquity = s.FirstEquity
		}
	}
	base := v.LastEquity
	if day == s.FirstDay {
		base = s.FirstEquity
	}
	if base > 0 {
		v.DayPct = 100 * (v.Equity/base - 1)
	}
	if s.WeekEquity > 0 {
		v.WeekPct = 100 * (v.Equity/s.WeekEquity - 1)
	}
}
