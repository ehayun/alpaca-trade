package market

import (
	"reflect"
	"testing"
	"time"

	"github.com/alpacahq/alpaca-trade-api-go/v3/marketdata"

	"alpaca-app/internal/model"
)

func nyTime(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.ParseInLocation("2006-01-02 15:04", s, newYork)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestTradingDay(t *testing.T) {
	for _, c := range []struct{ trade, prev, last, day, start string }{
		{"2026-12-17 16:00", "2026-12-16", "2026-12-17", "2026-12-17", "2026-12-17 16:00"},
		{"2026-12-17 19:59", "2026-12-16", "2026-12-17", "2026-12-17", "2026-12-17 16:00"},
		{"2026-12-17 20:00", "2026-12-16", "2026-12-17", "2026-12-18", "2026-12-17 16:00"},
		{"2026-12-18 01:43", "2026-12-16", "2026-12-17", "2026-12-18", "2026-12-17 16:00"},
		{"2026-12-18 09:29", "2026-12-17", "2026-12-18", "2026-12-18", "2026-12-17 16:00"}, // the bar of the day is there already
		{"2026-12-20 20:30", "2026-12-17", "2026-12-18", "2026-12-21", "2026-12-18 16:00"}, // Sunday night is Monday, after Friday
		{"2026-12-28 05:00", "2026-12-23", "2026-12-24", "2026-12-28", "2026-12-24 16:00"}, // after a holiday
		{"2026-12-01 05:00", "", "", "2026-12-01", "2026-11-30 16:00"},                     // no bars
	} {
		snap := &marketdata.Snapshot{}
		if c.last != "" {
			snap.PrevDailyBar = &marketdata.Bar{Timestamp: nyTime(t, c.prev+" 00:00")}
			snap.DailyBar = &marketdata.Bar{Timestamp: nyTime(t, c.last+" 00:00")}
		}
		at := nyTime(t, c.trade)
		if day, start := tradingDay(at), extendedStart(at, snap); day != c.day || !start.Equal(nyTime(t, c.start)) {
			t.Errorf("%s: got %s, start %s", c.trade, day, start)
		}
	}
}

func TestWithLatest(t *testing.T) {
	// MU: the daily candles of 16 and 17 December 2026 (Thursday).
	candles := []model.Candle{
		{Time: "2026-12-16", Open: 788, High: 811, Low: 777, Close: 801},
		{Time: "2026-12-17", Open: 816, High: 877, Low: 811, Close: 859},
	}
	week := []model.Candle{{Time: "2026-12-14", Open: 765, High: 877, Low: 738, Close: 859}}
	ext := []model.Candle{{Open: 805, High: 806, Low: 795, Close: 799}, {Open: 799, High: 808, Low: 797, Close: 798}}
	for _, c := range []struct {
		name, trade, barsEnd string
		price                float64
		extended, weekly     bool
		ext                  []model.Candle
		n                    int // candles in the result
		last                 model.Candle
	}{
		{"night: a new candle", "2026-12-18 01:43", "2026-12-18 01:42", 798, true, false, ext, 3,
			model.Candle{Time: "2026-12-18", Open: 805, High: 808, Low: 795, Close: 798, Provisional: true}},
		{"night without bars", "2026-12-17 20:05", "2026-12-17 19:50", 804, true, false, nil, 3,
			model.Candle{Time: "2026-12-18", Open: 804, High: 804, Low: 804, Close: 804, Provisional: true}},
		{"after hours: the candle of the day", "2026-12-17 18:00", "2026-12-17 17:45", 794, true, false, ext, 2,
			model.Candle{Time: "2026-12-17", Open: 816, High: 877, Low: 794, Close: 794, Provisional: true}},
		{"regular trade after the bar", "2026-12-17 12:00", "2026-12-17 11:45", 880, false, false, nil, 2,
			model.Candle{Time: "2026-12-17", Open: 816, High: 880, Low: 811, Close: 880}},
		{"regular trade that the bar has", "2026-12-17 15:59", "2026-12-17 23:00", 850, false, false, nil, 2, candles[1]},
		{"first minutes of a day", "2026-12-18 09:31", "2026-12-18 09:16", 800, false, false, nil, 3,
			model.Candle{Time: "2026-12-18", Open: 800, High: 800, Low: 800, Close: 800}},
		{"old trade", "2026-11-27 17:00", "2026-12-18 01:42", 700, true, false, nil, 2, candles[1]},
		{"weekly: same week", "2026-12-18 01:43", "2026-12-18 01:42", 798, true, true, ext, 1,
			model.Candle{Time: "2026-12-14", Open: 765, High: 877, Low: 738, Close: 798, Provisional: true}},
		{"weekly: Sunday night", "2026-12-20 20:30", "2026-12-20 20:15", 798, true, true, ext, 2,
			model.Candle{Time: "2026-12-21", Open: 805, High: 808, Low: 795, Close: 798, Provisional: true}},
	} {
		in := candles
		if c.weekly {
			in = week
		}
		before := append([]model.Candle{}, in...)
		at := nyTime(t, c.trade)
		got := withLatest(in, model.Quote{Price: &c.price, Time: &at, Extended: c.extended}, c.ext, nyTime(t, c.barsEnd), c.weekly)
		if len(got) != c.n || got[len(got)-1] != c.last {
			t.Errorf("%s: got %+v", c.name, got)
		}
		if !reflect.DeepEqual(in, before) {
			t.Errorf("%s: the input changed", c.name)
		}
	}
	at, price := nyTime(t, "2026-12-18 01:43"), 1.0
	if got := withLatest(nil, model.Quote{Price: &price, Time: &at, Extended: true}, nil, at, false); len(got) != 0 {
		t.Errorf("no candles: got %+v", got)
	}
}
