package market

import (
	"math"
	"testing"

	"alpaca-app/internal/model"
)

func closes(v ...float64) []model.Candle {
	out := make([]model.Candle, len(v))
	for i, c := range v {
		out[i] = model.Candle{Time: string(rune('a' + i)), Open: c, High: c, Low: c, Close: c}
	}
	return out
}

func near(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-4 {
		t.Errorf("%s: got %v, want %v", name, got, want)
	}
}

// The values are worked out by hand from the formulas of TradingView.
func TestIndicators(t *testing.T) {
	md := McGinley(closes(10, 10, 10, 12), 3)
	if len(md) != 2 {
		t.Fatalf("McGinley points: %v", md)
	}
	near(t, "McGinley start = EMA", md[0].Value, 10)
	near(t, "McGinley", md[1].Value, 10+2/(3*math.Pow(1.2, 4)))

	rsi := RSI(closes(1, 2, 3, 2), 2)
	if !math.IsNaN(rsi[1]) {
		t.Errorf("RSI before its period: %v", rsi[1])
	}
	near(t, "RSI only up", rsi[2], 100)
	near(t, "RSI", rsi[3], 50)

	near(t, "BB width", BBWidth(closes(1, 3), 2, 2)[1], 200)

	c := closes(10, 10, 10)
	c[0].Low, c[1].Low, c[2].Low, c[1].High = 5, 4, 6, 12
	low, high := Donchian(c, 2)
	near(t, "Donchian low of the candles before", low[2], 4)
	near(t, "Donchian high", high[2], 12)

	var up, down []float64
	for i := range 40 {
		up, down = append(up, 100+float64(i)), append(down, 100-float64(i))
	}
	rising := closes(up...)
	for i := range rising {
		rising[i].High, rising[i].Low = rising[i].Close+0.5, rising[i].Close-0.5
	}
	near(t, "ADX of a steady rise", ADX(rising, 5)[39], 100)
	if _, st := Supertrend(rising, 5, 3); !st[39] {
		t.Error("Supertrend of a rise is not up")
	}
	if _, st := Supertrend(closes(down...), 5, 3); st[39] {
		t.Error("Supertrend of a fall is up")
	}
}

func TestParseAveragesMD(t *testing.T) {
	a, ok := ParseAverages("EMA20,MD14")
	if !ok || a[1].Type != "MD" || a[1].Period != 14 {
		t.Errorf("%v %v", a, ok)
	}
	if _, ok := ParseAverages("MDX14"); ok {
		t.Error("MDX14 is not an average")
	}
}
