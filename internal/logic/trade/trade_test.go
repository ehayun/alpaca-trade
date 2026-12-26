package trade

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/alpacahq/alpaca-trade-api-go/v3/alpaca"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/shopspring/decimal"

	"alpaca-app/internal/consts"
	"alpaca-app/internal/model"
)

func TestBuildOrder(t *testing.T) {
	req, err := BuildOrder(model.OrderInput{Symbol: " aapl ", Side: "buy", Type: "limit", Qty: "2", LimitPrice: "150.5"})
	if err != nil {
		t.Fatal(err)
	}
	if req.Symbol != "AAPL" || req.Qty.String() != "2" || req.LimitPrice.String() != "150.5" ||
		req.Side != alpaca.Buy || req.TimeInForce != alpaca.Day {
		t.Fatalf("unexpected request: %+v", req)
	}

	if req, err = BuildOrder(model.OrderInput{Symbol: "MSFT", Side: "sell", Type: "market", Qty: "0.5"}); err != nil || req.LimitPrice != nil {
		t.Fatalf("market order: %+v %v", req, err)
	}

	req, err = BuildOrder(model.OrderInput{Symbol: "A", Side: "sell", Type: "market", Qty: "7", StopPrice: "12.34"})
	if err != nil || req.OrderClass != alpaca.OTO || req.TimeInForce != alpaca.GTC || req.TakeProfit != nil || req.StopLoss.StopPrice.String() != "12.34" {
		t.Fatalf("order with a stop: %+v %v", req, err)
	}

	req, err = BuildOrder(model.OrderInput{Symbol: "A", Side: "buy", Type: "market", Qty: "2", StopPrice: "95", TakeProfit: "105"})
	if err != nil || req.OrderClass != alpaca.Bracket || req.TimeInForce != alpaca.GTC || req.TakeProfit.LimitPrice.String() != "105" || req.StopLoss.StopPrice.String() != "95" {
		t.Fatalf("bracket: %+v %v", req, err)
	}

	bad := []model.OrderInput{
		{Symbol: "A", Side: "buy", Type: "market", Qty: "1", StopPrice: "x"},
		{Symbol: "A", Side: "buy", Type: "market", Qty: "1", StopPrice: "-1"},
		{Symbol: "A", Side: "buy", Type: "market", Qty: "1", StopPrice: "9", TakeProfit: "x"},
		{Symbol: "A", Side: "buy", Type: "market", Qty: "1.5", StopPrice: "9"},
		{Symbol: "A", Side: "buy", Type: "market", Qty: "0"},
		{Symbol: "A", Side: "buy", Type: "market", Qty: "abc"},
		{Symbol: "A", Side: "buy", Type: "limit", Qty: "1"},
		{Symbol: "A", Side: "buy", Type: "limit", Qty: "1", LimitPrice: "-3"},
		{Symbol: "A", Side: "buy", Type: "stop", Qty: "1"},
		{Symbol: "A", Side: "short", Type: "market", Qty: "1"},
	}
	for _, in := range bad {
		if _, err := BuildOrder(in); gerror.Code(err) != consts.CodeUser || err.Error() == "" {
			t.Errorf("%+v: want user error, got %v", in, err)
		}
	}
}

func TestShortError(t *testing.T) {
	order := func(side alpaca.Side, qty string) alpaca.PlaceOrderRequest {
		q := decimal.RequireFromString(qty)
		return alpaca.PlaceOrderRequest{Symbol: "A", Side: side, Qty: &q}
	}
	pos := func(qty int64) *alpaca.Position { return &alpaca.Position{Qty: decimal.NewFromInt(qty)} }
	ok := alpaca.Asset{Tradable: true, Shortable: true, EasyToBorrow: true}
	hard, never, halted := ok, ok, ok
	hard.EasyToBorrow, never.Shortable, halted.Tradable = false, false, false

	for _, c := range []struct {
		name  string
		req   alpaca.PlaceOrderRequest
		asset alpaca.Asset
		pos   *alpaca.Position
		allow bool
	}{
		{"no position", order(alpaca.Sell, "10"), ok, nil, true},
		{"adds to a short", order(alpaca.Sell, "10"), ok, pos(-5), true},
		{"long position open", order(alpaca.Sell, "10"), ok, pos(5), false},
		{"buy", order(alpaca.Buy, "10"), ok, nil, false},
		{"part of a share", order(alpaca.Sell, "0.5"), ok, nil, false},
		{"hard to borrow", order(alpaca.Sell, "10"), hard, nil, false},
		{"not shortable", order(alpaca.Sell, "10"), never, nil, false},
		{"not tradable", order(alpaca.Sell, "10"), halted, nil, false},
	} {
		err := shortError(c.req, &c.asset, c.pos)
		if c.allow && err != nil || !c.allow && gerror.Code(err) != consts.CodeUser {
			t.Errorf("%s: got %v, want allow=%v", c.name, err, c.allow)
		}
	}
}

func TestRejected(t *testing.T) {
	buyingPower := fmt.Errorf("wrapped: %w", &alpaca.APIError{StatusCode: 403, Message: "insufficient buying power"})
	if err := rejected(buyingPower, "נדחה"); gerror.Code(err) != consts.CodeUser || err.Error() != "נדחה: insufficient buying power" {
		t.Fatalf("4xx must become a user error, got %v", err)
	}
	for _, err := range []error{
		&alpaca.APIError{StatusCode: 401, Message: "request is not authorized"},
		&alpaca.APIError{StatusCode: 500, Message: "boom"},
		errors.New("network down"),
	} {
		if gerror.Code(rejected(err, "x")) == consts.CodeUser {
			t.Errorf("%v must stay hidden from the user", err)
		}
	}
	if rejected(nil, "x") != nil {
		t.Fatal("nil must stay nil")
	}
}

func TestPaperOnly(t *testing.T) {
	if PaperURL != "https://paper-api.alpaca.markets" {
		t.Fatal("trading must point at the paper API")
	}
}

func TestToFills(t *testing.T) {
	late := time.Date(2026, 3, 3, 2, 30, 0, 0, time.UTC) // 21:30 on 2 March in New York
	price := decimal.RequireFromString("101.25")
	got := toFills([]alpaca.Order{
		{ID: "n1", Side: alpaca.Buy, FilledAt: &late, FilledQty: decimal.NewFromInt(3), FilledAvgPrice: &price},
		{Side: alpaca.Sell, Status: "canceled"}, // no fill: dropped
		{Side: alpaca.Sell, FilledAt: &late, FilledQty: decimal.Zero, FilledAvgPrice: &price},
	}, Notes{"n1": "פריצה"})
	if len(got) != 1 || got[0].Day != "2026-03-02" || got[0].Side != "buy" || got[0].Qty.String() != "3" || got[0].Price.String() != "101.25" || got[0].Note != "פריצה" {
		t.Fatalf("unexpected fills: %+v", got)
	}
	if toFills(nil, nil) == nil {
		t.Fatal("no fills must be [] in JSON, not null")
	}
}

func TestToClosed(t *testing.T) {
	day1 := time.Date(2026, 3, 2, 15, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 3, 5, 15, 0, 0, 0, time.UTC)
	p := func(v string) *decimal.Decimal { d := decimal.RequireFromString(v); return &d }
	fill := func(sym string, side alpaca.Side, at *time.Time, qty int64, price string) alpaca.Order {
		return alpaca.Order{ID: sym + "-" + string(side) + price, Symbol: sym, Side: side, FilledAt: at, FilledQty: decimal.NewFromInt(qty), FilledAvgPrice: p(price)}
	}
	got := toClosed([]alpaca.Order{
		fill("AAPL", alpaca.Sell, &day2, 3, "110"),
		fill("AAPL", alpaca.Buy, &day1, 1, "100"),
		fill("AAPL", alpaca.Buy, &day1, 2, "103"),
		fill("MSFT", alpaca.Sell, &day1, 1, "90"),
		fill("MSFT", alpaca.Buy, &day1, 1, "100"),
		fill("NVDA", alpaca.Buy, &day1, 2, "50"), // only part sold: left out
		fill("NVDA", alpaca.Sell, &day1, 1, "55"),
		fill("TSLA", alpaca.Buy, &day1, 1, "10"), // open position: left out
		fill("TSLA", alpaca.Sell, &day1, 1, "12"),
		{Symbol: "AMD", Side: alpaca.Buy, Status: "canceled"}, // no fill
	}, map[string]bool{"TSLA": true}, Notes{"AAPL-sell110": "יעד", "AAPL-buy100": "פריצה", "TSLA-buy10": "x"})
	if len(got) != 2 {
		t.Fatalf("want AAPL and MSFT, got %+v", got)
	}
	a, m := got[0], got[1]
	if a.Symbol != "AAPL" || a.Day != "2026-03-05" || a.Qty.String() != "3" || a.AvgBuy.String() != "102" ||
		a.AvgSell.String() != "110" || a.RealizedPL.String() != "24" {
		t.Fatalf("AAPL: %+v", a)
	}
	if want := []model.OrderNote{{Day: "2026-03-05", Side: "sell", Text: "יעד"}, {Day: "2026-03-02", Side: "buy", Text: "פריצה"}}; !slices.Equal(a.Notes, want) {
		t.Fatalf("AAPL notes: %+v", a.Notes)
	}
	if m.Notes == nil {
		t.Fatal("no notes must be [] in JSON, not null")
	}
	if m.Symbol != "MSFT" || m.RealizedPL.String() != "-10" {
		t.Fatalf("MSFT: %+v", m)
	}
	if toClosed(nil, nil, nil) == nil {
		t.Fatal("no trades must be [] in JSON, not null")
	}
}

func TestPositionNotes(t *testing.T) {
	notes := Notes{"1": "old trade", "2": "old exit", "3": "entry", "4": "added", "5": "part exit", "9": "other"}
	order := func(id, sym string, side alpaca.Side, day int, qty int64) alpaca.Order {
		at := time.Date(2026, 3, day, 15, 0, 0, 0, time.UTC)
		return alpaca.Order{ID: id, Symbol: sym, Side: side, FilledAt: &at, FilledQty: decimal.NewFromInt(qty)}
	}
	texts := func(ns []model.OrderNote) (out []string) {
		for _, n := range ns {
			out = append(out, n.Text)
		}
		return out
	}
	// Bought and sold in full, then a new position: 10 + 5 - 3 = 12. Only the new one counts.
	long := []alpaca.Order{
		order("3", "A", alpaca.Buy, 4, 10), // not in order of the fill
		order("5", "A", alpaca.Sell, 6, 3),
		order("4", "A", alpaca.Buy, 5, 5),
		{ID: "c", Symbol: "A", Side: alpaca.Buy, Status: "canceled"},
		order("9", "B", alpaca.Buy, 5, 1),
		order("2", "A", alpaca.Sell, 3, 7),
		order("1", "A", alpaca.Buy, 2, 7),
	}
	if got := texts(positionNotes(long, "A", decimal.NewFromInt(12), notes)); !slices.Equal(got, []string{"part exit", "added", "entry"}) {
		t.Errorf("long: %v", got)
	}
	short := []alpaca.Order{order("3", "A", alpaca.Sell, 4, 10), order("2", "A", alpaca.Sell, 3, 7), order("1", "A", alpaca.Buy, 2, 7)}
	if got := texts(positionNotes(short, "A", decimal.NewFromInt(-10), notes)); !slices.Equal(got, []string{"entry"}) {
		t.Errorf("short: %v", got)
	}
	if got := positionNotes(nil, "A", decimal.NewFromInt(1), nil); got == nil {
		t.Error("no notes must be [] in JSON, not null")
	}
}
