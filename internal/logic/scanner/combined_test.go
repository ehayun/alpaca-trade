package scanner

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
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

func TestUpTo(t *testing.T) {
	day := func(s ...string) (c []model.Candle) {
		for _, x := range s {
			c = append(c, model.Candle{Time: x})
		}
		return c
	}
	all := map[string][]model.Candle{
		"D":  day("2026-12-18", "2026-12-21", "2026-12-22"),
		"H4": day("2026-12-18T14:30", "2026-12-18T18:30", "2026-12-21T14:30", "2026-12-21T18:30", "2026-12-22T14:30"),
		"F":  day("2026-12-18", "2026-12-21"),
	}
	upTo(all, "2026-12-19") // a Saturday: the next trading day, and no candle after it
	last := func(s string) string { return all[s][len(all[s])-1].Time }
	if last("D") != "2026-12-21" || last("H4") != "2026-12-21T18:30" || len(all["H4"]) != 4 || last("F") != "2026-12-21" {
		t.Errorf("%v", all)
	}
	upTo(all, "2027-01-04") // after the data: the last trading day
	if last("D") != "2026-12-21" {
		t.Errorf("%v", all["D"])
	}
}

func TestScanSymbols(t *testing.T) {
	path := t.TempDir() + "/excluded.json"
	all := StrategySymbols()
	if got := scanSymbols(path, nil); len(got) != len(all) {
		t.Fatalf("no file: %d of %d", len(got), len(all))
	}
	os.WriteFile(path, []byte(`["`+all[0]+`","`+all[5]+`"]`), 0o644)
	got := scanSymbols(path, nil)
	if len(got) != len(all)-2 || slices.Contains(got, all[0]) || slices.Contains(got, all[5]) {
		t.Errorf("excluded: %d of %d", len(got), len(all))
	}
	os.WriteFile(path, []byte(`{bad`), 0o644)
	if got := scanSymbols(path, nil); len(got) != len(all) {
		t.Errorf("bad file: %d of %d", len(got), len(all))
	}
	os.WriteFile(path, []byte(`["B"]`), 0o644)
	if got := scanSymbols(path, []string{"C", "B", "A", "C"}); !slices.Equal(got, []string{"A", "C"}) {
		t.Errorf("list: %v", got)
	}
}
