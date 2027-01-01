package scanner

import (
	"testing"

	"alpaca-app/internal/model"
)

// jumpDay is 70 flat days of 100, then a day that closes at close with volume times the volume before.
func jumpDay(close float64, volume uint64) []model.Candle {
	c := trendDays(71, 0)
	c[70].Open, c[70].Close, c[70].Volume = 101, close, volume*1000
	return c
}

func TestMomentumSignal(t *testing.T) {
	m, ok := momentumSignal("X", jumpDay(105, 4))
	if !ok || m.Signal != model.SignalBuy || m.Momentum.Open != 101 || m.Momentum.Change < 4.99 || m.Momentum.RelVolume != 4 {
		t.Errorf("a +5%% day with 4 times the volume: %v %+v %+v", ok, m, m.Momentum)
	}
	if _, ok := momentumSignal("X", jumpDay(104.9, 4)); ok {
		t.Error("+4.9% is not a signal")
	}
	if _, ok := momentumSignal("X", jumpDay(110, 3)); ok {
		t.Error("3 times the volume exactly is not a signal")
	}
	if _, ok := momentumSignal("X", jumpDay(110, 4)[10:]); ok {
		t.Error("fewer than 64 days is not a signal")
	}
}

func TestNotStock(t *testing.T) {
	for name, want := range map[string]bool{
		"Akamai Technologies, Inc. Common Stock":         false,
		"Direxion Daily Semiconductor Bull 3X Shares":    true,
		"Dragonfly Energy Holdings Corp. Warrant":        true,
		"Roundhill NVDA WeeklyPay ETF":                   true,
		"Shortwave Inc. Common Stock":                    false,
		"Themes ETF Trust Leverage Shares 100% TSLA ETF": true,
	} {
		if notStock.MatchString(name) != want {
			t.Errorf("%s: want %v", name, want)
		}
	}
}
