package valuation

import (
	"context"
	"testing"
	"time"

	"alpaca-app/internal/logic/fundamentals"
	"alpaca-app/internal/logic/jsonfile"
	"alpaca-app/internal/model"
)

func TestQuoteOf(t *testing.T) {
	days := []model.Candle{{Time: "2026-12-14", Open: 10, Close: 10, Volume: 100}, {Time: "2026-12-15", Open: 11, Close: 20, Volume: 100}}
	c := &fundamentals.Company{Week: "2026-12-14", WeekOpen: 10}
	q, ok := quoteOf(c, days)
	if !ok || q.Split || q.Price != 20 || q.Volume != 1500 || q.Day != "2026-12-15" {
		t.Errorf("%+v", q)
	}
	c.WeekOpen = 100 // a split of 10 to 1 since then
	if q, _ := quoteOf(c, days); !q.Split {
		t.Error("the split is not found")
	}
	if _, ok := quoteOf(c, nil); ok {
		t.Error("a quote without candles")
	}
}

func TestRunner(t *testing.T) {
	file := t.TempDir() + "/f.json"
	r := &Runner{
		Rules: testRules(t), Data: &fundamentals.Refresher{File: file},
		Candles: func(context.Context, []string, int, bool) (map[string][]model.Candle, error) {
			return map[string][]model.Candle{"X": {{Time: time.Now().Format(time.DateOnly), Open: 50, Close: 50, Volume: 1}}}, nil
		},
	}
	if _, err := r.Start(t.Context()); err == nil {
		t.Fatal("started without data")
	}
	list, err := r.Industries()
	if err != nil || len(list) < 140 || list[0].Name == "" || list[0].Text == "" || list[0].SectorName == "" {
		t.Fatalf("%d industries, %v", len(list), err)
	}

	if err := jsonfile.Write(file, fundamentals.Store{Companies: map[string]*fundamentals.Company{"X": company("X")}}); err != nil {
		t.Fatal(err)
	}
	r.Data = &fundamentals.Refresher{File: file}
	if s, err := r.Start(t.Context()); err != nil || !s.Running || s.Total != 1 || s.Data.Enabled {
		t.Fatalf("%+v, %v", s, err)
	}
	for r.Status().Running {
		time.Sleep(10 * time.Millisecond)
	}
	if s := r.Status(); s.Failed || s.Result == nil || s.Result.Groups["Software - Application"].Count != 1 {
		t.Errorf("%+v", s)
	}
	if list, err = r.Industries(); err != nil || len(list) != 1 || list[0].Count != 1 || list[0].Name != "תוכנה - יישומים" {
		t.Errorf("%+v, %v", list, err)
	}
}
