package trader

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"alpaca-app/internal/logic/market"
	"alpaca-app/internal/logic/scanner"
	"alpaca-app/internal/logic/trade"
	"alpaca-app/internal/model"
)

func TestDecide(t *testing.T) {
	cfg := Config{DailyShares: 2, H4Shares: 1, TakeProfitPct: 5, StopLossPct: 5}
	matches := []model.ScanMatch{
		{Symbol: "AAA", Signal: model.SignalBuy, Close: 100},
		{Symbol: "BBB", Signal: model.SignalExit, Close: 50},
		{Symbol: "HELD", Signal: model.SignalExit, Close: 10}, // the account has it: a signal never closes it
		{Symbol: "CHEAP", Signal: model.SignalBuy, Close: 0.5},
		{Symbol: "AAA", Signal: model.SignalBuy, Close: 100}, // one order for a symbol
		{Symbol: "NONE", Close: 10},
	}
	busy := map[string]bool{"HELD": true}
	orders, skipped := decide(cfg, Daily, "2026-12-28", matches, busy, time.Now())
	if len(orders) != 3 || len(skipped) != 2 || skipped[0].Symbol != "HELD" || skipped[1].Symbol != "AAA" {
		t.Fatalf("orders %+v\nskipped %+v", orders, skipped)
	}
	buy, short, cheap := orders[0].in, orders[1].in, orders[2].in
	if buy.Side != "buy" || buy.Short || buy.Qty != "2" || buy.TakeProfit != "105" || buy.StopPrice != "95" || buy.Type != "market" ||
		buy.ClientOrderID != "auto-2026-12-28-AAA" {
		t.Errorf("buy %+v", buy)
	}
	if short.Side != "sell" || !short.Short || short.TakeProfit != "47.5" || short.StopPrice != "52.5" {
		t.Errorf("short %+v", short)
	}
	if cheap.TakeProfit != "0.525" || cheap.StopPrice != "0.475" {
		t.Errorf("a price under $1 %+v", cheap)
	}
	orders, _ = decide(cfg, H4, "2026-12-28", matches[:1], map[string]bool{}, time.Now())
	if orders[0].in.Qty != "1" {
		t.Errorf("4 hours: %+v", orders[0].in)
	}
}

func TestLogAndState(t *testing.T) {
	cfg := Config{Dir: t.TempDir()}
	if got, err := Log(cfg, 10); err != nil || len(got) != 0 {
		t.Fatalf("no file: %v %v", got, err)
	}
	appendLog(cfg, []Entry{{Symbol: "A"}, {Symbol: "B"}})
	appendLog(cfg, []Entry{{Symbol: "C"}})
	if got, _ := Log(cfg, 2); len(got) != 2 || got[0].Symbol != "C" || got[1].Symbol != "B" {
		t.Errorf("log %+v", got)
	}
	if s := loadState(cfg); s.Daily != "" {
		t.Errorf("no state %+v", s)
	}
	saveState(cfg, state{Daily: "2026-12-28"})
	if s := loadState(cfg); s.Daily != "2026-12-28" || s.H4 != "" {
		t.Errorf("state %+v", s)
	}
}

func TestNoOrderAfterClose(t *testing.T) {
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	http.DefaultTransport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet {
			t.Errorf("an order was sent: %s %s", r.Method, r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`[]`)), Header: http.Header{}, Request: r}, nil
	})
	keys := map[string]string{"APCA_API_KEY_ID": "pk", "APCA_API_SECRET_KEY": "ps", "APCA_AUTO_API_KEY_ID": "PKa", "APCA_AUTO_API_SECRET_KEY": "as"}
	if err := trade.Init(func(k string) string { return keys[k] }); err != nil {
		t.Fatal(err)
	}
	ctx, _ := trade.WithAccount(context.Background(), trade.AutoAccount)
	cfg := Config{DailyShares: 2, TakeProfitPct: 5, StopLossPct: 5}
	got := send(ctx, cfg, Daily, "2026-12-28", []model.ScanMatch{{Symbol: "A", Signal: model.SignalBuy, Close: 10}}, time.Now().Add(-time.Minute))
	if len(got) != 1 || got[0].Skipped != msgClosed || got[0].OrderID != "" {
		t.Errorf("after the close: %+v", got)
	}
}

func TestH4NeedsCalendar(t *testing.T) {
	market.SetSessions(nil)
	got := Run(context.Background(), Config{}, scanner.Options{}, H4, "2026-12-28", time.Now().Add(time.Hour))
	if len(got) != 1 || got[0].Note != msgNoCalendar {
		t.Errorf("no calendar: %+v", got)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
