package summary

import (
	"math"
	"strings"
	"testing"
	"time"

	"alpaca-app/internal/model"
)

func TestPrompt(t *testing.T) {
	ts := time.Date(2026, 10, 9, 21, 3, 0, 0, time.UTC)
	m, q := 2.5, -1.25
	got := Prompt("AAPL", "Apple Inc.", []Returns{{Symbol: "AAPL", Month: &m, Quarter: &q}, {Symbol: "XLK", Month: &q}}, []model.News{
		{Headline: "Apple cuts orders", Summary: " Orders cut 15%. ", CreatedAt: ts},
		{Headline: "No summary here", CreatedAt: ts},
	})
	want := "Company: AAPL (Apple Inc.)\n\n" +
		"Returns (1 month, 3 months, since the start of the year); the first line is the stock, the others are the sector funds:\n" +
		"- AAPL: +2.5%, -1.2%, -\n- XLK: -1.2%, -, -\n" +
		"\nRecent news for AAPL:\n" +
		"\n- 2026-10-09 21:03 UTC | Apple cuts orders\n  Orders cut 15%.\n" +
		"\n- 2026-10-09 21:03 UTC | No summary here\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	if p := Prompt("X", "", nil, nil); !strings.Contains(p, "No recent news") {
		t.Errorf("no news: %s", p)
	}
}

func TestReturns(t *testing.T) {
	SectorETFs = []string{"XLK", "XLF"}
	var c []model.Candle
	day := time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC)
	for i := range 80 { // closes 100, 101, ... ; 2025-12-31 is i=30
		c = append(c, model.Candle{Time: day.AddDate(0, 0, i).Format(time.DateOnly), Close: float64(100 + i)})
	}
	r := returnsOf(map[string][]model.Candle{"AAPL": c, "XLK": c[:10]}, "AAPL", time.Date(2026, 2, 19, 0, 0, 0, 0, time.UTC))
	if len(r) != 2 || r[1].Symbol != "XLK" || r[1].Month != nil {
		t.Fatalf("%+v", r)
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
	if !near(*r[0].Month, 100*(179.0/158-1)) || !near(*r[0].Quarter, 100*(179.0/116-1)) || !near(*r[0].YTD, 100*(179.0/130-1)) {
		t.Errorf("returns %v %v %v", *r[0].Month, *r[0].Quarter, *r[0].YTD)
	}
}

func TestSummarizeWithoutKey(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "")
	_, err := Summarize(t.Context(), "AAPL")
	if err == nil || !strings.Contains(err.Error(), "ANTHROPIC_API_KEY") {
		t.Fatalf("err = %v, want missing-key user error", err)
	}
}
