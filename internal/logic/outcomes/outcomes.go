// Package outcomes rates each signal of the strategy scan by what the price did after it: on the signal day, and some
// trading days after it. It runs next to the user's own rating (package ratings), and keeps its results in one JSON file.
package outcomes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"sync"
	"time"

	"alpaca-app/internal/logic/jsonfile"
	"alpaca-app/internal/model"
)

// The grades of a check point.
const (
	Good    = "good"    // a buy made at least the line; an exit: the stock fell at least the line
	Neutral = "neutral" // a smaller profit (exit: a smaller fall)
	Bad     = "bad"     // a buy lost (exit: the stock rose)
)

// Config holds the check points: Days[i] trading days after the signal day, where a profit of Lines[i] percent is a success.
type Config struct {
	File  string
	Days  []int
	Lines []float64
}

// Default is the plan of 24/12/26: the signal day, 1 and 2 days after it, and 2 weeks.
var Default = Config{File: "data/scan-outcomes.json", Days: []int{0, 1, 2, 10}, Lines: []float64{1, 1, 1, 3}}

// Point is the result at one check point. The percents are from the entry price.
type Point struct {
	Day    string  `json:"day"`    // the trading day of the point
	Close  float64 `json:"close"`  // the close of the stock on that day
	Return float64 `json:"return"` // %
	High   float64 `json:"high"`   // % of the highest high from the signal day to this day
	Low    float64 `json:"low"`    // % of the lowest low in the same days
	SPY    float64 `json:"spy"`    // the close of SPY on that day, for the analysis; not used for the grade
	Grade  string  `json:"grade"`
}

// Signal is one signal of the strategy scan, from the first scan that showed it.
type Signal struct {
	Candle  string           `json:"candle"` // as in model.ScanStatus and in the ratings
	H4      bool             `json:"h4"`
	Symbol  string           `json:"symbol"`
	Signal  string           `json:"signal"`            // buy or exit
	Type    string           `json:"type,omitempty"`    // a buy: cloud or cross
	Score   *int             `json:"score,omitempty"`   // a daily buy: the quality score
	Day     string           `json:"day"`               // the New York trading day of the signal, day 0
	At      time.Time        `json:"at"`                // the end of the first scan that showed it
	Entry   float64          `json:"entry"`             // the price in that scan
	SPYBase float64          `json:"spyBase,omitempty"` // the close of SPY on the day before day 0
	Points  map[string]Point `json:"points"`            // by the number of trading days after day 0
}

func key(h4 bool, candle, symbol string) string { return fmt.Sprint(h4, "|", candle, "|", symbol) }

var mu sync.Mutex // one writer at a time: Record and Update read, change and write the whole file

// Load returns all signals; the map is empty when there is no file yet.
func Load(path string) (map[string]Signal, error) {
	out := map[string]Signal{}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]Signal{}
	}
	return out, nil
}

// Of returns the signals of one scan by symbol.
func Of(path, candle string, h4 bool) (map[string]Signal, error) {
	all, err := Load(path)
	if err != nil {
		return nil, err
	}
	out := map[string]Signal{}
	for _, s := range all {
		if s.Candle == candle && s.H4 == h4 {
			out[s.Symbol] = s
		}
	}
	return out, nil
}

// Record adds the signals of a finished strategy scan that are not in the file yet, so the first scan of a candle
// that shows a signal gives its entry price. day is the New York trading day of the scan's newest candle.
// ponytail: each scan writes the whole file; a database when there are tens of thousands of signals.
func Record(path string, s model.ScanStatus, day string) error {
	if s.Candle == "" || s.FinishedAt == nil {
		return nil
	}
	mu.Lock()
	defer mu.Unlock()
	all, err := Load(path)
	if err != nil {
		return err
	}
	added := false
	for _, m := range s.Matches {
		k := key(s.H4, s.Candle, m.Symbol)
		if _, ok := all[k]; ok || m.Signal != model.SignalBuy && m.Signal != model.SignalExit || m.Close <= 0 {
			continue
		}
		sig := Signal{Candle: s.Candle, H4: s.H4, Symbol: m.Symbol, Signal: m.Signal, Day: day, At: *s.FinishedAt, Entry: m.Close, Points: map[string]Point{}}
		if m.Signal == model.SignalBuy {
			sig.Type = "cross"
			if m.CloudBreak {
				sig.Type = "cloud"
			}
			if m.Quality != nil {
				sig.Score = &m.Quality.Score
			}
		}
		all[k], added = sig, true
	}
	if !added {
		return nil
	}
	return jsonfile.Write(path, all)
}

// Candles gets the daily candles of the symbols, about `days` calendar days back.
type Candles func(ctx context.Context, symbols []string, days int) (map[string][]model.Candle, error)

// lookBack is how far back the update looks, in calendar days: 10 trading days and the day before day 0, with holidays.
const lookBack = 24

// Update writes the check points that are known. today is the last trading day whose daily candle is closed.
// A point is written once and does not change. A signal older than lookBack days is not looked at again.
func Update(ctx context.Context, cfg Config, get Candles, today string) (int, error) {
	if len(cfg.Lines) != len(cfg.Days) {
		return 0, fmt.Errorf("outcomes: %d days and %d lines", len(cfg.Days), len(cfg.Lines))
	}
	mu.Lock()
	all, err := Load(cfg.File)
	mu.Unlock()
	if err != nil {
		return 0, err
	}
	t, err := time.Parse(time.DateOnly, today)
	if err != nil {
		return 0, err
	}
	oldest := t.AddDate(0, 0, -lookBack).Format(time.DateOnly)
	symbols := []string{"SPY"}
	for _, s := range all {
		if s.Day >= oldest && len(s.Points) < len(cfg.Days) {
			symbols = append(symbols, s.Symbol)
		}
	}
	if len(symbols) == 1 {
		return 0, nil
	}
	slices.Sort(symbols)
	candles, err := get(ctx, slices.Compact(symbols), lookBack+15)
	if err != nil {
		return 0, err
	}

	mu.Lock() // the scans can add signals in the meantime: read again, and change only the points
	defer mu.Unlock()
	if all, err = Load(cfg.File); err != nil {
		return 0, err
	}
	n := 0
	for k, s := range all {
		if s.Day < oldest || len(s.Points) == len(cfg.Days) {
			continue
		}
		if added := points(&s, cfg, candles[s.Symbol], candles["SPY"], today); added > 0 {
			all[k], n = s, n+added
		}
	}
	if n == 0 {
		return 0, nil
	}
	return n, jsonfile.Write(cfg.File, all)
}

// points adds the check points of s that its candles and today allow, and returns how many.
func points(s *Signal, cfg Config, c, spy []model.Candle, today string) int {
	d := slices.IndexFunc(c, func(x model.Candle) bool { return x.Time == s.Day })
	if d < 0 || s.Entry <= 0 {
		return 0
	}
	spyAt := func(day string) float64 {
		if i := slices.IndexFunc(spy, func(x model.Candle) bool { return x.Time == day }); i >= 0 {
			return spy[i].Close
		}
		return 0
	}
	if s.SPYBase == 0 && d > 0 {
		s.SPYBase = spyAt(c[d-1].Time)
	}
	n := 0
	for i, days := range cfg.Days {
		name := fmt.Sprint(days)
		at := d + days
		if _, ok := s.Points[name]; ok || at >= len(c) || c[at].Time > today {
			continue
		}
		hi, lo := c[d].High, c[d].Low
		for _, x := range c[d : at+1] {
			hi, lo = max(hi, x.High), min(lo, x.Low)
		}
		pct := func(v float64) float64 { return 100 * (v/s.Entry - 1) }
		p := Point{Day: c[at].Time, Close: c[at].Close, Return: pct(c[at].Close), High: pct(hi), Low: pct(lo), SPY: spyAt(c[at].Time)}
		p.Grade = grade(s.Signal, p.Return, cfg.Lines[i])
		if s.Points == nil {
			s.Points = map[string]Point{}
		}
		s.Points[name] = p
		n++
	}
	return n
}

// grade rates a return: for a buy a profit of at least line is good, a smaller profit neutral and a loss bad.
// An exit is the mirror: the stock should fall.
func grade(signal string, ret, line float64) string {
	if signal == model.SignalExit {
		ret = -ret
	}
	switch {
	case ret >= line:
		return Good
	case ret >= 0:
		return Neutral
	}
	return Bad
}
