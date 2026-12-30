package scanner

import (
	"fmt"
	"testing"
	"time"

	"alpaca-app/internal/model"
)

// kellDays are daily candles of the closes from 2026-01-01 on, each with a range of 1 around its close.
func kellDays(closes ...float64) []model.Candle {
	out := make([]model.Candle, len(closes))
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, c := range closes {
		out[i] = model.Candle{Time: day.AddDate(0, 0, i).Format(time.DateOnly), Open: c, High: c + 0.5, Low: c - 0.5, Close: c, Volume: 1e6}
	}
	return out
}

func kellCloses(tail ...float64) []float64 {
	c := make([]float64, 0, 210)
	for range 200 {
		c = append(c, 100)
	}
	for range 6 {
		c = append(c, 99.5) // below EMA 20
	}
	return append(c, tail...)
}

func TestKellSignal(t *testing.T) {
	pop := kellDays(kellCloses(104)...) // a wedge pop on the last candle
	drop := kellDays(kellCloses(104, 105, 95)...)
	ext := kellDays(kellCloses(104, 100, 112)...) // back near EMA 10, then far above it: EX1
	qqq := kellDays(kellCloses(104)...)
	last := func(c []model.Candle) string { return c[len(c)-1].Time }
	for _, tc := range []struct {
		name    string
		c       []model.Candle
		openDay string
		held    bool
		signal  string
		kell    string
	}{
		{"wedge pop", pop, "", false, model.SignalBuy, "WP"},
		{"the pop candle is still open", pop, last(pop), false, "", ""},
		{"wedge drop of a held stock", drop, "", true, model.SignalExit, "WD"},
		{"wedge drop, not held", drop, "", false, "", ""},
		{"extension of a held stock", ext, "", true, model.SignalExit, "EX1"},
		{"extension, not held", ext, "", false, "", ""},
	} {
		var m model.ScanMatch
		kellSignal(&m, closedCandles(tc.c, false, tc.openDay, time.Now()), qqq, false, tc.held)
		if m.Signal != tc.signal || m.Kell != tc.kell || m.Held != (tc.signal == model.SignalExit) {
			t.Errorf("%s: %s", tc.name, fmt.Sprintf("signal %q kell %q held %v", m.Signal, m.Kell, m.Held))
		}
	}
}
