package scanner

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"alpaca-app/internal/model"
)

func flat(n int, close float64) []model.Candle {
	out := make([]model.Candle, n)
	for i := range out {
		out[i] = model.Candle{Time: "d", Close: close}
	}
	return out
}

func TestCurrentMatches(t *testing.T) {
	for _, times := range [][2]string{
		{"2026-12-18T14:30", "2026-12-18T18:30"},
		{"2026-12-17", "2026-12-18"},
	} {
		last := map[string]string{"A": times[0], "B": times[1], "C": times[0], "D": times[0]}
		matches := []model.ScanMatch{
			{Symbol: "A", Signal: model.SignalBuy}, {Symbol: "B", Signal: model.SignalSell},
			{Symbol: "C", Signal: model.SignalExit, Held: true}, {Symbol: "D"},
		}
		got := currentMatches(matches, last, times[1])
		if len(got) != 2 || got[0].Symbol != "B" || got[1].Symbol != "C" {
			t.Fatalf("newest %s: got %+v", times[1], got)
		}
	}
}

func TestEvaluate(t *testing.T) {
	// Flat price: all EMAs equal the price, spread 0.
	m, ok := Evaluate("FLAT", flat(250, 50))
	if !ok || m.SpreadPct != 0 || m.EMA200 != 50 || m.Close != 50 {
		t.Fatalf("flat: %+v ok=%v", m, ok)
	}

	// A jump at the end moves EMA 20 more than EMA 200, so the spread grows.
	c := append(flat(240, 100), flat(10, 120)...)
	m, ok = Evaluate("JUMP", c)
	if !ok || !(m.EMA20 > m.EMA100 && m.EMA100 > m.EMA200) {
		t.Fatalf("jump: %+v", m)
	}
	want := (m.EMA20 - m.EMA200) / 120 * 100
	if math.Abs(m.SpreadPct-want) > 1e-9 || m.SpreadPct < 2 {
		t.Fatalf("spread = %v, want %v (> 2)", m.SpreadPct, want)
	}

	// EMAs close together, but the last close is far away: only the price spread is large.
	c = append(flat(249, 100), flat(1, 110)...)
	m, _ = Evaluate("GAP", c)
	if m.SpreadPct > 1 || m.PriceSpreadPct < 8 || m.Spread(false) != m.SpreadPct || m.Spread(true) != m.PriceSpreadPct {
		t.Fatalf("gap: spread %.2f, with price %.2f", m.SpreadPct, m.PriceSpreadPct)
	}
	want = (110 - m.EMA200) / 110 * 100 // close is the highest value, EMA 200 the lowest
	if math.Abs(m.PriceSpreadPct-want) > 1e-9 {
		t.Fatalf("price spread = %v, want %v", m.PriceSpreadPct, want)
	}

	// Too little history for EMA 200.
	if _, ok := Evaluate("NEW", flat(199, 10)); ok {
		t.Fatal("199 candles: want ok=false")
	}
}

func TestTurn(t *testing.T) {
	// Each step of SMA 200 has the sign of (new close - the close that leaves the window), here 100:
	// 110 is blue, 90 and 100 (flat, as in Pine) are red.
	for _, c := range []struct {
		name   string
		closes [3]float64 // oldest first
		want   string
	}{
		{"red blue blue", [3]float64{90, 110, 110}, model.SignalBuy},
		{"flat blue blue", [3]float64{100, 110, 110}, model.SignalBuy},
		{"blue red red", [3]float64{110, 90, 90}, model.SignalSell},
		{"blue flat red", [3]float64{110, 100, 90}, model.SignalSell},
		{"one blue only", [3]float64{90, 90, 110}, ""},
		{"one red only", [3]float64{110, 110, 90}, ""},
		{"red blue red", [3]float64{90, 110, 90}, ""},
		{"blue red blue", [3]float64{110, 90, 110}, ""},
		{"all blue", [3]float64{110, 110, 110}, ""}, // also an older turn
		{"all red", [3]float64{90, 90, 90}, ""},
	} {
		candles := flat(250, 100)
		for _, v := range c.closes {
			candles = append(candles, model.Candle{Close: v})
		}
		if got, ok := Turn(candles); !ok || got != c.want {
			t.Errorf("%s: got %q ok=%v, want %q", c.name, got, ok, c.want)
		}
	}
	if _, ok := Turn(flat(202, 10)); ok {
		t.Error("202 candles: want ok=false")
	}
	if _, ok := Turn(flat(203, 10)); !ok {
		t.Error("203 candles: want ok=true")
	}
}

func TestConfirmed(t *testing.T) {
	// runs(false, 3, 2) = 3 times false, then 2 times true.
	runs := func(first bool, lengths ...int) (out []bool) {
		for i, n := range lengths {
			out = append(out, slices.Repeat([]bool{first == (i%2 == 0)}, n)...)
		}
		return out
	}
	for _, c := range []struct {
		name        string
		blue, above []bool
		window      int
		want        string
		age         int
	}{
		// SHOP 2026: blue from 4 November, MACD above its signal line from 1 December.
		{"SHOP 5 Nov: color only", runs(false, 4, 2), runs(true, 20, 10), 30, "", 0},
		{"SHOP 1 Dec: day of the cross", runs(false, 4, 19), runs(false, 27, 1), 30, model.SignalBuy, 19},
		{"SHOP 2 Dec: signal is over", runs(false, 4, 20), runs(false, 27, 2), 30, "", 0},
		{"sell", runs(true, 4, 19), runs(true, 27, 1), 30, model.SignalSell, 19},
		{"last day of the window", runs(false, 4, 30), runs(false, 27, 1), 30, model.SignalBuy, 30},
		{"out of the window", runs(false, 4, 31), runs(false, 27, 1), 30, "", 0},
		{"MACD against the color", runs(false, 4, 19), runs(true, 27, 1), 30, "", 0},
		{"cross on the second day of the color", runs(false, 4, 2), runs(false, 27, 1), 30, model.SignalBuy, 2},
		{"both on the same day, first day", runs(false, 4, 1), runs(false, 27, 1), 30, "", 0},
		{"both on the same day, second day", runs(false, 4, 2), runs(false, 27, 2), 30, model.SignalBuy, 2},
		{"color changed after the cross", runs(false, 23, 2), runs(false, 27, 3), 30, "", 0},
		{"color changed back and again", runs(false, 4, 10, 5, 6), runs(false, 27, 1), 30, model.SignalBuy, 6},
		{"no color change in the data", runs(true, 20), runs(false, 27, 1), 30, "", 0},
		{"no data", nil, nil, 30, "", 0},
	} {
		if got, age, _ := confirmed(c.blue, c.above, c.window); got != c.want || age != c.age {
			t.Errorf("%s: got %q %d, want %q %d", c.name, got, age, c.want, c.age)
		}
	}
}

func TestConfirm(t *testing.T) {
	// Flat, a jump (SMA turns blue), a slow fall (MACD goes below its signal line), then a rise (it crosses back).
	closes := slices.Repeat([]float64{100}, 250)
	add := func(n int, step float64) {
		for range n {
			closes = append(closes, closes[len(closes)-1]+step)
		}
	}
	closes = append(closes, 130)
	add(12, -1)
	add(10, 2)
	candles := make([]model.Candle, len(closes))
	for i, v := range closes {
		candles[i] = model.Candle{Time: time.Date(2026, 1, 1+i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly), Close: v}
	}
	var got []model.ScanMatch
	for n := 264; n <= len(candles); n++ { // each day of the rise
		var m model.ScanMatch
		if !Confirm(&m, candles[:n], 30) {
			t.Fatalf("%d candles: want ok", n)
		}
		if m.Signal != "" {
			if m.CrossDay != candles[n-1].Time {
				t.Errorf("cross day %s, want %s", m.CrossDay, candles[n-1].Time)
			}
			got = append(got, m)
		}
	}
	if len(got) != 1 || got[0].Signal != model.SignalBuy || got[0].FlipDay != candles[250].Time {
		t.Fatalf("want one buy with the flip on %s, got %+v", candles[250].Time, got)
	}
	if Confirm(&model.ScanMatch{}, candles[:202], 30) {
		t.Error("202 candles: want ok=false")
	}
}

func TestSymbols(t *testing.T) {
	s := Symbols()
	if len(s) < 500 || !slices.IsSorted(s) || len(slices.Compact(slices.Clone(s))) != len(s) {
		t.Fatalf("got %d symbols, want 500+ sorted and unique", len(s))
	}
	for _, want := range []string{"AAPL", "BRK.B", "MSFT"} {
		if !slices.Contains(s, want) {
			t.Fatalf("missing %s", want)
		}
	}
}

func TestSaveLoad(t *testing.T) {
	path := t.TempDir() + "/sub/scan.json"
	if s, err := Load(path); s != nil || err != nil {
		t.Fatalf("no file: got %+v, %v; want nil, nil", s, err)
	}
	now := time.Date(2026, 10, 10, 5, 44, 0, 0, time.UTC)
	in := model.ScanStatus{FinishedAt: &now, Total: 518, Scanned: 514, MaxSpreadPct: 2,
		Matches: []model.ScanMatch{{Symbol: "WRB", Close: 71.91, SpreadPct: 0.18}}}
	if err := Save(path, in); err != nil {
		t.Fatal(err)
	}
	out, err := Load(path)
	if err != nil || out == nil || !out.FinishedAt.Equal(now) || out.Scanned != 514 || len(out.Matches) != 1 || out.Matches[0] != in.Matches[0] {
		t.Fatalf("got %+v, %v", out, err)
	}
}

func TestATROpenDay(t *testing.T) {
	var c []model.Candle
	for i := range 20 {
		c = append(c, model.Candle{Time: fmt.Sprintf("2026-12-%02d", i+1), High: 11, Low: 9, Close: 10})
	}
	c[19].High = 100 // the open candle
	if got := atr(c, "2026-12-20"); math.Abs(got-2) > 1e-9 {
		t.Fatalf("the open candle must not count, got %v", got)
	}
	if got := atr(c, ""); got < 3 {
		t.Fatalf("a closed last candle must count, got %v", got)
	}
}
