package market

import (
	"fmt"
	"slices"
	"testing"

	"alpaca-app/internal/model"
)

// kellCandles are daily candles of the closes, each with a range of 1 around its close.
func kellCandles(closes ...float64) []model.Candle {
	out := make([]model.Candle, len(closes))
	for i, c := range closes {
		out[i] = model.Candle{Time: fmt.Sprintf("2026-%02d-%02d", 1+i/28, 1+i%28), Open: c, High: c + 0.5, Low: c - 0.5, Close: c}
	}
	return out
}

func repeat(v float64, n int) []float64 { return slices.Repeat([]float64{v}, n) }

// flat is a MACD histogram of 0: it filters no mark.
func flat(c []model.Candle) []float64 { return make([]float64, len(c)) }

func kinds(marks []model.KellMark) (out []string) {
	for _, m := range marks {
		out = append(out, m.Kind)
	}
	return out
}

func TestKellMarks(t *testing.T) {
	never := func(int) bool { return false }
	var closes []float64
	closes = append(closes, repeat(100, 40)...)
	closes = append(closes, repeat(96, 6)...)   // below EMA 20
	closes = append(closes, 99, 99.5, 100)      // wedge pop on the first
	closes = append(closes, 99.2, 101)          // a touch of EMA 10, then a higher high: crossback
	closes = append(closes, 105, 110, 115, 120) // far above EMA 10: one extension
	closes = append(closes, 90)                 // below EMA 20: wedge drop
	closes = append(closes, repeat(80, 30)...)  // no buy
	c := kellCandles(closes...)
	c[49].Low = 98 // the touch goes down to EMA 10
	got := kinds(kellMarks(c, 20, never, flat(c)))
	if want := []string{"WP", "CB", "EX1", "WD"}; !slices.Equal(got, want) {
		t.Fatalf("marks %v, want %v", got, want)
	}

	// a base of 8 candles above EMA 20 in a range of 15%, then a close above it
	closes = repeat(100, 40)
	for i := range 10 {
		closes = append(closes, 101+float64(i%2))
	}
	closes = append(closes, 103, 103.5, 104) // the break; no second mark while it holds
	got = kinds(kellMarks(kellCandles(closes...), 20, never, flat(kellCandles(closes...))))
	if want := []string{"BB"}; !slices.Equal(got, want) {
		t.Fatalf("base marks %v, want %v", got, want)
	}

	// a range of more than 15% is no base
	closes = repeat(100, 40)
	closes = append(closes, 101, 120, 101, 120, 101, 120, 101, 120, 121)
	if got := kinds(kellMarks(kellCandles(closes...), 20, never, flat(kellCandles(closes...)))); slices.Contains(got, "BB") {
		t.Fatalf("wide base marked %v", got)
	}
}

// MACD filters the marks: no WD while its histogram is above 0, no buy while it is below 0.
func TestKellMACD(t *testing.T) {
	never := func(int) bool { return false }
	closes := append(repeat(100, 40), repeat(96, 6)...)
	closes = append(closes, 99, 99.5, 100, 90, 89, 88) // a wedge pop, then closes below EMA 20
	c := kellCandles(closes...)
	pop, drop := 46, 49
	hist := func(up, down bool) []float64 {
		h := make([]float64, len(c))
		for i := range h {
			h[i] = 0 // neither above nor below
		}
		if up {
			h[drop-1], h[drop] = 0.1, 0.2
		}
		if down {
			h[pop-1], h[pop] = -0.1, -0.2
		}
		return h
	}
	for _, tc := range []struct {
		name     string
		up, down bool
		want     []string
	}{
		{"no filter", false, false, []string{"WP", "WD"}},
		{"MACD above its signal at the drop: the WD waits a candle", true, false, []string{"WP", "WD"}},
		{"MACD below its signal at the pop: no buy, so no WD", false, true, nil},
	} {
		got := kinds(kellMarks(c, 20, never, hist(tc.up, tc.down)))
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: marks %v, want %v", tc.name, got, tc.want)
		}
	}
	marks := kellMarks(c, 20, never, hist(true, false))
	if marks[1].Time != c[drop+1].Time {
		t.Errorf("the WD is on %s, want %s", marks[1].Time, c[drop+1].Time)
	}
}

func TestKellWeak(t *testing.T) {
	closes := append(repeat(100, 40), append(repeat(96, 6), 103)...)
	c := kellCandles(closes...)
	// QQQ falls on the day of the pop, so it closes below its EMA 20 then
	qqq := kellCandles(append(repeat(300, 46), 250)...)
	k := kellIndicator(c, qqq, c[0].Time, false, false)
	if len(k.Marks) != 1 || k.Marks[0].Kind != "WP" || !k.Marks[0].Weak {
		t.Fatalf("daily marks %+v, want one weak WP", k.Marks)
	}
	// on 4 hours the day before counts: QQQ was above then
	h4 := slices.Clone(c)
	for i := range h4 {
		h4[i].Time += "T14:30"
	}
	k = kellIndicator(h4, qqq, h4[0].Time[:10], true, false)
	if len(k.Marks) != 1 || k.Marks[0].Weak {
		t.Fatalf("4-hour marks %+v, want one WP that is not weak", k.Marks)
	}
	if len(k.EMA10) != len(c)-9 || len(k.EMA20) != len(c)-19 {
		t.Fatalf("EMA points %d and %d", len(k.EMA10), len(k.EMA20))
	}
}
