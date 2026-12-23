package engine

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/alpacahq/alpaca-trade-api-go/v3/alpaca"
	"github.com/shopspring/decimal"
)

// fake is an account in memory: the orders it got, by client_order_id.
type fake struct {
	placed    []alpaca.PlaceOrderRequest
	orders    map[string]alpaca.Order
	positions []alpaca.Position
	canceled  []string
}

func (f *fake) GetAccount() (*alpaca.Account, error) { return &alpaca.Account{}, nil }
func (f *fake) GetPositions() ([]alpaca.Position, error) {
	return f.positions, nil
}
func (f *fake) GetOrders(alpaca.GetOrdersRequest) ([]alpaca.Order, error) {
	var out []alpaca.Order
	for _, o := range f.orders {
		out = append(out, o)
	}
	return out, nil
}
func (f *fake) GetOrderByClientOrderID(id string) (*alpaca.Order, error) {
	o, ok := f.orders[id]
	if !ok {
		return nil, errors.New("not found")
	}
	return &o, nil
}
func (f *fake) PlaceOrder(r alpaca.PlaceOrderRequest) (*alpaca.Order, error) {
	if _, ok := f.orders[r.ClientOrderID]; ok {
		return nil, errors.New("client_order_id must be unique")
	}
	f.placed = append(f.placed, r)
	o := alpaca.Order{ID: "id-" + r.ClientOrderID, ClientOrderID: r.ClientOrderID, Symbol: r.Symbol, Status: "new"}
	f.orders[r.ClientOrderID] = o
	return &o, nil
}
func (f *fake) CancelOrder(id string) error {
	f.canceled = append(f.canceled, id)
	return nil
}
func (f *fake) CloseAllPositions(alpaca.CloseAllPositionsRequest) ([]alpaca.Order, error) { return nil, nil }

func kernelEngine(t *testing.T, level Level) (*Engine, *fake) {
	p := Defaults
	p.Dir, p.Orders = t.TempDir(), true
	f := &fake{orders: map[string]alpaca.Order{}}
	e := &Engine{p: p, client: f, book: map[string]*bookEntry{}, entries: map[string][]entry{}, saved: savedState{Regimes: map[string]string{}}}
	e.st.Breaker.Level = level
	e.st.Account, e.st.ReconcileAt = &AccountView{Equity: 100000}, time.Now()
	// One signal of sleeve A on the last candle: close 100, stop 95.
	c := candles([4]float64{99, 100, 98, 99}, [4]float64{99, 101, 98, 100})
	e.entries["A"] = []entry{{Sleeve: "A", Symbol: "X", Long: true, Index: 1, c: c, Limit: true, Stop: 95, Hold: 30,
		exit: func(int) (bool, string) { return false, "" }}}
	return e, f
}

var sleeveA = []Sleeve{{Name: "A", Weight: 0.35, Risk: 0.01}}

func TestKernelGating(t *testing.T) {
	cases := []struct {
		level Level
		qty   float64
	}{{Green, 200}, {Yellow, 100}, {Orange, 0}, {Red, 0}} // risk 1000 / 5 a share; half on YELLOW
	for _, c := range cases {
		e, f := kernelEngine(t, c.level)
		e.kernelDaily(t.Context(), sleeveA)
		got := 0.0
		if len(f.placed) > 0 {
			got = f.placed[0].Qty.InexactFloat64()
			r := f.placed[0]
			if r.Type != alpaca.Limit || r.OrderClass != alpaca.OTO || r.StopLoss.StopPrice.InexactFloat64() != 95 || r.ClientOrderID != "eng-A-X-2026-01-02" {
				t.Errorf("%s: order %+v", c.level, r)
			}
		}
		if got != c.qty || len(f.placed) > 1 {
			t.Errorf("%s: qty %v, want %v (%d orders)", c.level, got, c.qty, len(f.placed))
		}
	}
	e, f := kernelEngine(t, Green) // the sleeve capital caps the size: 35% of 100000 at 100 a share
	e.kernelDaily(t.Context(), []Sleeve{{Name: "A", Weight: 0.35, Risk: 0.5}})
	if q := f.placed[0].Qty.InexactFloat64(); q != 350 {
		t.Errorf("capital cap: %v", q)
	}
}

func TestKernelIdempotent(t *testing.T) {
	e, f := kernelEngine(t, Green)
	e.kernelDaily(t.Context(), sleeveA)
	e.kernelDaily(t.Context(), sleeveA) // the same day again: the book has the entry
	if len(f.placed) != 1 {
		t.Fatalf("%d orders", len(f.placed))
	}
	e.book = map[string]*bookEntry{} // the reply was lost and the book was not saved: Alpaca refuses the id
	e.kernelDaily(t.Context(), sleeveA)
	if len(f.placed) != 1 || len(e.book) != 1 || e.st.Error != "" {
		t.Fatalf("retry: %d orders, book %d, error %q", len(f.placed), len(e.book), e.st.Error)
	}
}

func TestKernelReconcile(t *testing.T) {
	e, f := kernelEngine(t, Green)
	e.kernelDaily(t.Context(), sleeveA)
	id := "eng-A-X-2026-01-02"
	filled := decimal.NewFromInt(200)
	price := decimal.NewFromFloat(100)
	f.orders[id] = alpaca.Order{ID: "1", ClientOrderID: id, Symbol: "X", Status: "filled", FilledQty: filled, FilledAvgPrice: &price,
		Legs: []alpaca.Order{{ID: "2", Symbol: "X", Status: "new"}}}
	f.positions = []alpaca.Position{{Symbol: "X", Qty: filled}}
	now := time.Now()
	if d, _ := e.kernelReconcile(t.Context(), f.positions, now); d != 0 || e.book[bookKey("A", "X", "")].State != "open" {
		t.Fatalf("fill: desync %d, %+v", d, e.book[bookKey("A", "X", "")])
	}
	f.positions = append(f.positions, alpaca.Position{Symbol: "Y", Qty: decimal.NewFromInt(5)}) // not of the engine
	for i := 1; i <= 3; i++ {
		if d, _ := e.kernelReconcile(t.Context(), f.positions, now); d != i {
			t.Fatalf("desync %d, want %d", d, i)
		}
	}
	if next(Breaker{}, Health{DesyncRun: 3}, e.p, "d", now).Level != Red {
		t.Error("3 desyncs must be RED")
	}
	// The stop filled at 94.9: the position is gone, the ledger has the post-mortem with the slippage.
	stop := decimal.NewFromFloat(94.9)
	o := f.orders[id]
	o.Legs = []alpaca.Order{{ID: "2", Symbol: "X", Status: "filled", FilledAvgPrice: &stop}}
	f.orders[id] = o
	f.positions = nil
	d, slip := e.kernelReconcile(t.Context(), f.positions, now)
	list, _ := readLedger(e.p, 5)
	if d != 0 || len(e.book) != 0 || len(list) != 1 || list[0].Reason != "סטופ" || math.Abs(list[0].ReturnPct+5.1) > 1e-9 ||
		math.Abs(slip-10000*(1-94.9/95)) > 1e-6 || math.Abs(list[0].R+1.02) > 1e-9 {
		t.Fatalf("stop: desync %d, book %d, ledger %+v, slip %v", d, len(e.book), list, slip)
	}
}

func TestKernelExit(t *testing.T) {
	e, f := kernelEngine(t, Orange) // exits run also on ORANGE
	x := e.entries["A"][0]
	x.Index = 0
	x.exit = func(j int) (bool, string) { return j == 1, "שפל 10 נרות" }
	e.entries["A"] = []entry{x}
	e.book[bookKey("A", "X", "")] = &bookEntry{ID: "eng-A-X-2026-01-01", Sleeve: "A", Symbol: "X", Long: true, SignalDay: "2026-01-01", Qty: 10, State: "open"}
	f.orders["eng-A-X-2026-01-01"] = alpaca.Order{ID: "1", ClientOrderID: "eng-A-X-2026-01-01", Symbol: "X", Status: "filled",
		Legs: []alpaca.Order{{ID: "stop-1", Symbol: "X", Status: "new"}}}
	e.kernelDaily(t.Context(), sleeveA)
	b := e.book[bookKey("A", "X", "")]
	if len(f.placed) != 1 || f.placed[0].ClientOrderID != "eng-A-X-2026-01-01-x" || f.placed[0].Side != alpaca.Sell || b.State != "exiting" {
		t.Fatalf("exit: %+v %+v", f.placed, b)
	}
	if len(f.canceled) != 1 || f.canceled[0] != "stop-1" {
		t.Errorf("the stop leg must be canceled: %v", f.canceled)
	}
}

func TestKernelOldView(t *testing.T) {
	e, f := kernelEngine(t, Green)
	e.st.ReconcileAt = time.Now().Add(-time.Hour) // the account was not read for an hour: no orders
	e.kernelDaily(t.Context(), sleeveA)
	if len(f.placed) != 0 {
		t.Fatalf("%d orders on an old view", len(f.placed))
	}
}
