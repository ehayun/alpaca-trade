package scanner

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"alpaca-app/internal/model"
)

func TestCombine(t *testing.T) {
	var closes []float64
	for i := range 300 { // as TestStrategyPriceCross: a buy on the last candle
		closes = append(closes, 200-float64(i)*0.1)
	}
	buy := path(append(closes, 185))
	flat := path(closes)

	m := model.ScanMatch{Signal: model.SignalBuy}
	combine(&m, buy, false)
	if m.Signal != model.SignalBuy || !m.H4Cross {
		t.Errorf("both buy: %+v", m)
	}
	m = model.ScanMatch{Signal: model.SignalBuy}
	combine(&m, flat, false)
	if m.Signal != "" {
		t.Errorf("no 4-hour buy: %+v", m)
	}
	m = model.ScanMatch{Signal: model.SignalExit, Held: true}
	combine(&m, buy, true)
	if m.Signal != "" {
		t.Errorf("a daily exit and a 4-hour buy: %+v", m)
	}
	if c := CombinedCandle("2026-12-24"); c != "2026-12-24-combined" || !IsCombined(c) || IsCombined("2026-12-24") {
		t.Error(c)
	}
	if f := HistoryFile("h", CombinedCandle("2026-12-24"), false); f != filepath.Join("h", "2026-12-24-combined.json") {
		t.Error(f)
	}
}

func TestMergeDay(t *testing.T) {
	file := filepath.Join(t.TempDir(), "scan-combined.json")
	morning := time.Date(2026, 12, 24, 14, 50, 0, 0, time.UTC)
	day := CombinedCandle("2026-12-24")
	first := mergeDay(file, day, []model.ScanMatch{{Symbol: "AKAM"}, {Symbol: "ZETA"}}, morning)
	if err := Save(file, model.ScanStatus{Candle: day, Matches: first}); err != nil {
		t.Fatal(err)
	}
	later := morning.Add(4 * time.Hour)
	got := mergeDay(file, day, []model.ScanMatch{{Symbol: "AKAM"}, {Symbol: "MU"}}, later)
	want := "[AKAM false 14:50 MU false 18:50 ZETA true 14:50]"
	var s []any
	for _, m := range got {
		s = append(s, m.Symbol, m.Gone, m.FoundAt.Format("15:04"))
	}
	if fmt.Sprint(s) != want {
		t.Errorf("got %v, want %s", s, want)
	}
	if next := mergeDay(file, CombinedCandle("2026-12-28"), []model.ScanMatch{{Symbol: "MU"}}, later); len(next) != 1 || next[0].Gone {
		t.Errorf("a new day starts a new list: %+v", next)
	}
}

func TestCombinedTimes(t *testing.T) {
	plan := Plan{First: 20 * time.Minute, Every: 4 * time.Hour, AfterClose: 25 * time.Minute}
	at := func(h, m int) time.Time { return time.Date(2026, 12, 18, h, m, 0, 0, time.UTC) }
	for close, want := range map[time.Time]string{at(16, 0): "[09:50 13:50 16:25]", at(13, 0): "[09:50 13:25]"} {
		var got []string
		for _, v := range plan.Times(at(9, 30), close) {
			got = append(got, v.Format("15:04"))
		}
		if fmt.Sprint(got) != want {
			t.Errorf("close %s: got %v, want %s", close.Format("15:04"), got, want)
		}
	}
}
