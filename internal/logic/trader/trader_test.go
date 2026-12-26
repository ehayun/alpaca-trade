package trader

import (
	"testing"
	"time"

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
