package outcomes

import (
	"context"
	"math"
	"path/filepath"
	"testing"
	"time"

	"alpaca-app/internal/model"
)

func day(i int) string { return time.Date(2026, 12, 1+i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly) }

// candles of 15 days from 2026-12-01; close = 100 + step*i, high and low 1 from the close.
func series(step float64) []model.Candle {
	out := make([]model.Candle, 15)
	for i := range out {
		v := 100 + step*float64(i)
		out[i] = model.Candle{Time: day(i), Close: v, High: v + 1, Low: v - 1}
	}
	return out
}

func TestRecordAndUpdate(t *testing.T) {
	cfg := Default
	cfg.File = filepath.Join(t.TempDir(), "o.json")
	at := time.Now()
	q := &model.Quality{Score: 4}
	first := model.ScanStatus{Candle: day(1), FinishedAt: &at, Matches: []model.ScanMatch{
		{Symbol: "UP", Close: 101, Signal: model.SignalBuy, CloudBreak: true, Quality: q},
		{Symbol: "DOWN", Close: 99, Signal: model.SignalExit},
		{Symbol: "NONE", Close: 50}, // no signal
	}}
	if err := Record(cfg.File, first, day(1)); err != nil {
		t.Fatal(err)
	}
	later := first
	later.Matches = []model.ScanMatch{{Symbol: "UP", Close: 200, Signal: model.SignalBuy}} // a later scan of the same candle
	if err := Record(cfg.File, later, day(1)); err != nil {
		t.Fatal(err)
	}

	get := func(ctx context.Context, symbols []string, days int) (map[string][]model.Candle, error) {
		return map[string][]model.Candle{"UP": series(1), "DOWN": series(-1), "SPY": series(0.5)}, nil
	}
	n, err := Update(context.Background(), cfg, get, day(3)) // the closed days: up to day 0 + 2
	if err != nil || n != 6 {
		t.Fatalf("first update: %d %v", n, err)
	}
	all, _ := Of(cfg.File, day(1), false)
	up := all["UP"]
	if len(all) != 2 || up.Entry != 101 || up.Type != "cloud" || *up.Score != 4 || up.SPYBase != 100 {
		t.Fatalf("signals: %+v", all)
	}
	// UP: entry 101 = the close of day 0; +1 a day. Day 0: 0% = neutral, day 1: +0.99% < 1% = neutral, day 2: +1.98% = good.
	for name, want := range map[string]string{"0": Neutral, "1": Neutral, "2": Good} {
		if up.Points[name].Grade != want {
			t.Errorf("UP point %s: %+v, want %s", name, up.Points[name], want)
		}
	}
	if p := up.Points["2"]; math.Abs(p.High-100*(104.0/101-1)) > 1e-9 || p.SPY != 101.5 {
		t.Errorf("UP high and SPY: %+v", p)
	}
	// DOWN is an exit: the stock falls 1 a day from 99, so day 1 = -1.01%: good.
	if g := all["DOWN"].Points["1"].Grade; g != Good {
		t.Errorf("DOWN point 1: %s", g)
	}
	if _, ok := up.Points["10"]; ok {
		t.Error("point 10 before its day")
	}

	if n, err = Update(context.Background(), cfg, get, day(14)); err != nil || n != 2 { // only the two points of day 10
		t.Fatalf("second update: %d %v", n, err)
	}
	all, _ = Of(cfg.File, day(1), false)
	if p := all["UP"].Points["10"]; p.Day != day(11) || p.Grade != Good { // +10.9% >= 3%
		t.Errorf("UP point 10: %+v", p)
	}
	if p := all["DOWN"].Points["10"]; p.Grade != Good {
		t.Errorf("DOWN point 10: %+v", p)
	}
}

func TestGrade(t *testing.T) {
	for _, c := range []struct {
		signal string
		ret    float64
		want   string
	}{
		{model.SignalBuy, 3, Good}, {model.SignalBuy, 2.9, Neutral}, {model.SignalBuy, 0, Neutral}, {model.SignalBuy, -0.1, Bad},
		{model.SignalExit, -3, Good}, {model.SignalExit, -1, Neutral}, {model.SignalExit, 0.5, Bad},
	} {
		if got := grade(c.signal, c.ret, 3); got != c.want {
			t.Errorf("%s %.1f: %s, want %s", c.signal, c.ret, got, c.want)
		}
	}
}
