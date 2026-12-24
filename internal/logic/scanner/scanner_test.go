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
			{Symbol: "A", Signal: model.SignalBuy}, {Symbol: "B", Signal: model.SignalExit},
			{Symbol: "C", Signal: model.SignalExit, Held: true}, {Symbol: "D"},
		}
		got := currentMatches(matches, last, times[1])
		if len(got) != 2 || got[0].Symbol != "B" || got[1].Symbol != "C" {
			t.Fatalf("newest %s: got %+v", times[1], got)
		}
	}
}

func TestEvaluate(t *testing.T) {
	if m, ok := Evaluate("FLAT", flat(250, 50)); !ok || m.EMA200 != 50 || m.Close != 50 {
		t.Fatalf("flat: %+v ok=%v", m, ok)
	}
	if _, ok := Evaluate("NEW", flat(199, 10)); ok {
		t.Fatal("199 candles: want ok=false")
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
	in := model.ScanStatus{FinishedAt: &now, Total: 518, Scanned: 514,
		Matches: []model.ScanMatch{{Symbol: "WRB", Close: 71.91, Signal: model.SignalBuy}}}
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
