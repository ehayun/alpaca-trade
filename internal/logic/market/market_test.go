package market

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/alpacahq/alpaca-trade-api-go/v3/marketdata"

	"alpaca-app/internal/model"
)

func TestRange(t *testing.T) {
	now := time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)
	start, end := Range(now, 30)
	if want := now.Add(-16 * time.Minute); !end.Equal(want) {
		t.Fatalf("end = %v, want %v", end, want)
	}
	if want := end.AddDate(0, 0, -30); !start.Equal(want) {
		t.Fatalf("start = %v, want %v", start, want)
	}
}

func TestToCandles(t *testing.T) {
	// Alpaca stamps daily bars at 04:00 UTC (midnight New York); the date must stay the NY trading day.
	ts := time.Date(2026, 9, 8, 4, 0, 0, 0, time.UTC)
	got := ToCandles([]marketdata.Bar{{Timestamp: ts, Open: 1, High: 3, Low: 0.5, Close: 2, Volume: 10}})
	want := model.Candle{Time: "2026-09-08", Open: 1, High: 3, Low: 0.5, Close: 2, Volume: 10}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestToQuote(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, newYork)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	// MU on 2026-12-17 (Thursday): the daily bars of the 16th and the 17th.
	snap := &marketdata.Snapshot{
		DailyBar:     &marketdata.Bar{Timestamp: at("2026-12-17 00:00"), Open: 101, High: 112, Low: 99, Close: 108, Volume: 5},
		PrevDailyBar: &marketdata.Bar{Timestamp: at("2026-12-16 00:00"), Close: 100},
	}
	for _, c := range []struct {
		name, trade string
		extended    bool
		prevClose   float64
	}{
		{"pre-market, bar of the day exists", "2026-12-17 08:00", true, 100},
		{"open", "2026-12-17 09:30", false, 100},
		{"last minute", "2026-12-17 15:59", false, 100},
		{"after hours", "2026-12-17 16:00", true, 108},
		{"night, before midnight", "2026-12-17 21:00", true, 108},
		{"night, after midnight", "2026-12-18 01:43", true, 108},
		{"next day, its bar is not there yet", "2026-12-18 09:31", false, 108},
		{"Sunday night", "2026-12-20 20:30", true, 108},
		{"Sunday noon", "2026-12-20 12:00", true, 108},
	} {
		q := ToQuote(snap, &marketdata.Trade{Price: 110, Timestamp: at(c.trade)})
		if *q.Price != 110 || q.Extended != c.extended || *q.PrevClose != c.prevClose || *q.Change != 110-c.prevClose || !q.Time.Equal(at(c.trade)) {
			t.Errorf("%s: got extended %v, close %v, change %v", c.name, q.Extended, *q.PrevClose, *q.Change)
		}
	}

	// The newest trade of all feeds wins; a feed can have no trade.
	q := ToQuote(snap, &marketdata.Trade{Price: 1, Timestamp: at("2026-12-17 16:58")}, nil,
		&marketdata.Trade{Price: 2, Timestamp: at("2026-12-18 01:43")}, &marketdata.Trade{Price: 3, Timestamp: at("2026-11-27 00:57")})
	if *q.Price != 2 || *q.Open != 101 || *q.Volume != 5 {
		t.Errorf("newest trade: got %+v", q)
	}

	// No trade: the daily close is the price.
	if q = ToQuote(snap); *q.Price != 108 || *q.Change != 8 || *q.ChangePct != 8 || q.Time != nil || q.Extended {
		t.Errorf("no trade: got %+v", q)
	}

	// No daily bars (new listing) or no snapshot: no change, no panic.
	if q = ToQuote(&marketdata.Snapshot{}, &marketdata.Trade{Price: 1}); *q.Price != 1 || q.Change != nil || q.PrevClose != nil {
		t.Errorf("no bars: got %+v", q)
	}
	if q = ToQuote(nil); q.Price != nil {
		t.Errorf("no snapshot: got %+v", q)
	}
}

func TestEMA(t *testing.T) {
	c := func(day string, close float64) model.Candle { return model.Candle{Time: day, Close: close} }
	all := []model.Candle{c("2026-01-01", 1), c("2026-01-02", 2), c("2026-01-03", 3), c("2026-01-04", 6)}

	// Period 3: seed = (1+2+3)/3 = 2 on day 3; then k = 0.5: 6*0.5 + 2*0.5 = 4.
	want := []model.Point{{Time: "2026-01-03", Value: 2}, {Time: "2026-01-04", Value: 4}}
	if got := EMA(all, 3); !reflect.DeepEqual(got, want) {
		t.Fatalf("EMA = %+v, want %+v", got, want)
	}
	if got := EMA(all, 5); got != nil {
		t.Fatalf("too few candles: got %+v, want nil", got)
	}

	// Warm-up days are used for the EMA but cut from the result.
	emas := withPoints([]model.Average{{Type: "EMA", Period: 3}, {Type: "EMA", Period: 5}, {Type: "SMA", Period: 4}}, all, "2026-01-04")
	if len(emas) != 3 || !reflect.DeepEqual(emas[2].Points, SMA(all, 4)) || !reflect.DeepEqual(emas[0].Points, want[1:]) || len(emas[1].Points) != 0 {
		t.Fatalf("emas = %+v", emas)
	}
}

func TestSMA(t *testing.T) {
	c := func(day string, close float64) model.Candle { return model.Candle{Time: day, Close: close} }
	all := []model.Candle{c("2026-01-01", 1), c("2026-01-02", 2), c("2026-01-03", 3), c("2026-01-04", 7)}

	want := []model.Point{{Time: "2026-01-03", Value: 2}, {Time: "2026-01-04", Value: 4}}
	if got := SMA(all, 3); !reflect.DeepEqual(got, want) {
		t.Fatalf("SMA = %+v, want %+v", got, want)
	}
	if got := SMA(all, 5); got != nil {
		t.Fatalf("too few candles: got %+v, want nil", got)
	}
}

func TestMACD(t *testing.T) {
	closes := func(vals ...float64) []model.Candle {
		out := make([]model.Candle, len(vals))
		for i, v := range vals {
			out[i] = model.Candle{Time: string(rune('a' + i)), Close: v}
		}
		return out
	}
	// fast 2, slow 3, signal 2 on closes 1,2,3,4,5,9:
	// EMA2 (k=2/3): b 1.5, c 2.5, d 3.5, e 4.5, f 7.5 · EMA3 (k=1/2): c 2, d 3, e 4, f 6.5
	// MACD: c 0.5, d 0.5, e 0.5, f 1 · signal (k=2/3): d 0.5, e 0.5, f 0.8333 · hist: d 0, e 0, f 0.1667
	line, sig, hist := MACD(closes(1, 2, 3, 4, 5, 9), 2, 3, 2)
	near := func(got []model.Point, want ...float64) bool {
		if len(got) != len(want) {
			return false
		}
		for i := range want {
			if math.Abs(got[i].Value-want[i]) > 1e-9 {
				return false
			}
		}
		return true
	}
	if !near(line, 0.5, 0.5, 0.5, 1) || line[0].Time != "c" {
		t.Fatalf("macd = %v", line)
	}
	if !near(sig, 0.5, 0.5, 2.0/3+0.5/3) || sig[0].Time != "d" {
		t.Fatalf("signal = %v", sig)
	}
	if !near(hist, 0, 0, 1-(2.0/3+0.5/3)) || hist[2].Time != "f" {
		t.Fatalf("hist = %v", hist)
	}
	// Too few candles for the slow EMA.
	if l, s, h := MACD(closes(1, 2), 2, 3, 2); l != nil || s != nil || h != nil {
		t.Fatalf("short: %v %v %v", l, s, h)
	}
}

func TestCloud(t *testing.T) {
	// 100 candles that rise by 1 a day; high and low are 1 from the close.
	candles := make([]model.Candle, 100)
	day := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC) // a Monday
	for i := range candles {
		v := float64(i)
		candles[i] = model.Candle{Time: day.Format(time.DateOnly), High: v + 1, Low: v - 1, Close: v}
		for day = day.AddDate(0, 0, 1); day.Weekday() == time.Saturday || day.Weekday() == time.Sunday; {
			day = day.AddDate(0, 0, 1)
		}
	}
	cloud := Cloud(candles, false)
	// From candle 51 (52 candles) to candle 99, each drawn 25 candles later.
	if len(cloud) != 49 || cloud[0].Time != candles[76].Time || cloud[23].Time != candles[99].Time || cloud[24].Time != day.Format(time.DateOnly) {
		t.Fatalf("got %d points, first %+v, last over a candle %+v, next %+v", len(cloud), cloud[0], cloud[23], cloud[24])
	}
	// On candle 51: conversion = 51-4, base = 51-12.5, span B = 51-25.5.
	if cloud[0].A != (47+38.5)/2 || cloud[0].B != 25.5 {
		t.Errorf("spans: %+v", cloud[0])
	}
	if top, bottom := CloudEdges(candles); len(top) != 24 || top[23].Time != candles[99].Time || top[0].Value != cloud[0].A || bottom[0].Value != cloud[0].B {
		t.Errorf("top: %d points, %+v", len(top), top[len(top)-1])
	}
	if next := nextCandleDay("2026-12-18", false); next != "2026-12-21" {
		t.Errorf("after a Friday: %s", next)
	}
	if next := nextCandleDay("2026-12-14", true); next != "2026-12-21" {
		t.Errorf("next week: %s", next)
	}
	if top, _ := CloudEdges(candles[:76]); Cloud(candles[:76], false) != nil || len(top) != 0 {
		t.Error("76 candles: want no cloud")
	}
}

func TestParseAverages(t *testing.T) {
	got, ok := ParseAverages("EMA20,SMA400")
	if !ok || len(got) != 2 || got[0].Type != "EMA" || got[0].Period != 20 || got[1].Type != "SMA" || got[1].Period != 400 {
		t.Fatalf("got %+v, %v", got, ok)
	}
	for _, bad := range []string{"", "EMA", "EMA1", "SMA401", "WMA20", "EMA20,", "EMA-5", "EMA2x", strings.Repeat("EMA20,", 10) + "EMA20"} {
		if _, ok := ParseAverages(bad); ok {
			t.Errorf("%q: want not valid", bad)
		}
	}
}

func TestATR(t *testing.T) {
	c := []model.Candle{
		{High: 11, Low: 9, Close: 10},
		{High: 12, Low: 10, Close: 11}, // 2
		{High: 15, Low: 13, Close: 14}, // gap up: 15 - 11 = 4
		{High: 14, Low: 13, Close: 13}, // 1
		{High: 11, Low: 10, Close: 10}, // gap down: 13 - 10 = 3
	}
	if _, ok := ATR(c[:2], 2); ok {
		t.Fatal("2 candles have one true range only")
	}
	// period 2: (2+4)/2 = 3, (3+1)/2 = 2, (2+3)/2 = 2.5
	if got, ok := ATR(c, 2); !ok || got != 2.5 {
		t.Fatalf("got %v %v, want 2.5", got, ok)
	}
}
