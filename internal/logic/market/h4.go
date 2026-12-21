package market

import (
	"context"
	"encoding/gob"
	"errors"
	"io/fs"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/alpacahq/alpaca-trade-api-go/v3/marketdata"

	"alpaca-app/internal/model"
)

// Candles of 4 hours: two for each trading day, 9:30-13:30 and 13:30-16:00 in New York, regular hours only.
// The 4-hour bars of Alpaca start at round UTC hours and include other sessions, so these come from 30-minute bars.
// ponytail: after an early close (about three days a year) the trades until 16:00 count as regular.
//
// Alpaca returns only some 700 intraday bars for each request, so a year of all stocks takes hours. The candles are
// therefore kept in files, one for each symbol, and a scan asks only for the days since the last one.

const (
	h4Time      = "2006-01-02T15:04" // Candle.Time of a 4-hour candle: its start in UTC. The first 10 characters are the trading day.
	h4Second    = 13*60 + 30         // minute of the New York day at which the second candle starts
	h4History   = 365                // calendar days in the store: ~500 candles
	h4ChartDays = 90                 // the default range of the 4-hour chart, as in chart.js
	// H4MaxDays is the longest range of the 4-hour chart, in calendar days.
	H4MaxDays = 730
)

// H4Dir is the folder of the stored candles.
var H4Dir = "data/h4"

// h4Paced is for the requests of many symbols: at most 150 a minute in all, as in a daily scan.
var h4Paced = marketdata.NewClient(marketdata.ClientOpts{
	HTTPClient: &http.Client{Timeout: 30 * time.Second, Transport: &paced{every: 400 * time.Millisecond}},
})

// paced sends requests with a minimum time between them.
type paced struct {
	every time.Duration
	mu    sync.Mutex
	next  time.Time
}

func (p *paced) RoundTrip(r *http.Request) (*http.Response, error) {
	p.mu.Lock()
	time.Sleep(time.Until(p.next))
	p.next = time.Now().Add(p.every)
	p.mu.Unlock()
	return http.DefaultTransport.RoundTrip(r)
}

// h4File is what the store has for one symbol.
type h4File struct {
	From    time.Time // the history was requested from here
	Checked time.Time // and until here
	Candles []model.Candle
}

// IsH4 tells if the candles are of 4 hours.
func IsH4(candles []model.Candle) bool {
	return len(candles) > 0 && len(candles[0].Time) > len(time.DateOnly)
}

// H4SecondHalf tells if a 4-hour candle is the second one of its day. The first starts at 13:30 or 14:30 UTC.
func H4SecondHalf(c model.Candle) bool { return c.Time[11:13] > "16" }

// H4Open tells if the 4-hour candle that starts at start is still open at now.
func H4Open(start string, now time.Time) bool {
	t, err := time.Parse(h4Time, start)
	if err != nil {
		return false
	}
	length := (h4Second - regularOpen) * time.Minute
	if H4SecondHalf(model.Candle{Time: start}) {
		length = (regularClose - h4Second) * time.Minute
	}
	return now.Before(t.Add(length))
}

// h4Slot is the time of the candle of a trade. Outside regular hours it is the last candle of the day after the
// close, and the first one of the next trading day in the night and before the open.
func h4Slot(t time.Time) string {
	ny := t.In(newYork)
	minute := ny.Hour()*60 + ny.Minute()
	start := regularOpen
	if minute >= h4Second && minute < nightOpen {
		start = h4Second
	}
	day, _ := time.ParseInLocation(time.DateOnly, tradingDay(t), newYork)
	return time.Date(day.Year(), day.Month(), day.Day(), 0, start, 0, 0, newYork).UTC().Format(h4Time)
}

// nextH4 is the time of the candle after the one at start.
func nextH4(start string) string {
	t, _ := time.Parse(h4Time, start)
	if !H4SecondHalf(model.Candle{Time: start}) {
		return h4Slot(t.Add((h4Second - regularOpen) * time.Minute))
	}
	return h4Slot(t.Add((nightOpen - h4Second) * time.Minute))
}

// toH4 joins 30-minute bars, oldest first, into candles of 4 hours.
func toH4(bars []marketdata.Bar) []model.Candle {
	var out []model.Candle
	for _, b := range bars {
		ny := b.Timestamp.In(newYork)
		if minute := ny.Hour()*60 + ny.Minute(); minute < regularOpen || minute >= regularClose {
			continue
		}
		at := h4Slot(b.Timestamp)
		if len(out) == 0 || out[len(out)-1].Time != at {
			out = append(out, model.Candle{Time: at, Open: b.Open, High: b.High, Low: b.Low})
		}
		c := &out[len(out)-1]
		c.High, c.Low, c.Close = max(c.High, b.High), min(c.Low, b.Low), b.Close
		c.Volume += b.Volume
	}
	return out
}

func h4Fetch(client *marketdata.Client, symbols []string, start, end time.Time) (map[string][]model.Candle, error) {
	bars, err := client.GetMultiBars(symbols, marketdata.GetBarsRequest{
		TimeFrame: marketdata.NewTimeFrame(30, marketdata.Min), Adjustment: marketdata.AdjustmentSplit,
		Start: start, End: end, PageLimit: MaxPage,
	})
	if err != nil {
		return nil, err
	}
	out := make(map[string][]model.Candle, len(bars))
	for s, b := range bars {
		out[s] = toH4(b)
	}
	return out, nil
}

func h4Path(symbol string) string { return filepath.Join(H4Dir, symbol+".gob") }

// h4Load returns nil, nil when the store does not have the symbol.
func h4Load(symbol string) (*h4File, error) {
	f, err := os.Open(h4Path(symbol))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var v h4File
	return &v, gob.NewDecoder(f).Decode(&v)
}

// h4Save writes a temp file and renames it, so a reader never sees half a file, also with two writers.
func h4Save(symbol string, v *h4File) error {
	if err := os.MkdirAll(H4Dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(H4Dir, "tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // no file is left after an error
	if err := errors.Join(gob.NewEncoder(f).Encode(v), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), h4Path(symbol))
}

// h4Download gets the whole history of one symbol from `from` on and stores it. A symbol without data gets an
// empty file, so it is not asked for again.
func h4Download(client *marketdata.Client, symbol string, from time.Time) ([]model.Candle, error) {
	_, end := Range(time.Now(), 0)
	got, err := h4Fetch(client, []string{symbol}, from, end)
	if err != nil {
		return nil, err
	}
	return got[symbol], h4Save(symbol, &h4File{From: from, Checked: end, Candles: got[symbol]})
}

// H4Download gets the history of one symbol for the store.
func H4Download(symbol string) error {
	from, _ := Range(time.Now(), h4History)
	_, err := h4Download(h4Paced, symbol, from)
	return err
}

// H4Update brings the stored symbols up to date and returns their candles. Symbols that are not in the store
// are missing from the map.
func H4Update(ctx context.Context, symbols []string) (map[string][]model.Candle, error) {
	return h4Update(ctx, h4Paced, symbols)
}

func h4Update(ctx context.Context, client *marketdata.Client, symbols []string) (map[string][]model.Candle, error) {
	files, groups := map[string]*h4File{}, map[string][]string{} // groups: the symbols by the day of the last update
	for _, s := range symbols {
		f, err := h4Load(s)
		if err != nil {
			return nil, err
		}
		if f != nil {
			files[s] = f
			day := f.Checked.Format(time.DateOnly)
			groups[day] = append(groups[day], s)
		}
	}
	out := make(map[string][]model.Candle, len(files))
	for _, group := range groups {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		start := files[group[0]].Checked.AddDate(0, 0, -1)
		if day := overlapDay(files, group); day != "" {
			start, _ = time.Parse(time.DateOnly, day)
		}
		_, end := Range(time.Now(), 0)
		got, err := h4Fetch(client, group, start, end)
		if err != nil {
			return nil, err
		}
		for _, s := range group {
			f := files[s]
			merged, ok := mergeH4(f.Candles, got[s])
			if !ok { // a split changed the old prices
				if merged, err = h4Download(client, s, f.From); err != nil {
					return nil, err
				}
			} else if err := h4Save(s, &h4File{From: f.From, Checked: end, Candles: merged}); err != nil {
				return nil, err
			}
			out[s] = merged
		}
	}
	return out, nil
}

// overlapDay is the last trading day but one in the store: the last can be partial, and the one before it shows
// if the prices changed.
func overlapDay(files map[string]*h4File, symbols []string) string {
	last, before := "", ""
	for _, s := range symbols {
		c := files[s].Candles
		for _, x := range c[max(0, len(c)-4):] {
			switch day := x.Time[:len(time.DateOnly)]; {
			case day > last:
				last, before = day, last
			case day < last && day > before:
				before = day
			}
		}
	}
	return before
}

// mergeH4 puts new candles over the old ones. ok is false when a candle that was closed has another price now.
func mergeH4(old, fresh []model.Candle) (merged []model.Candle, ok bool) {
	if len(fresh) == 0 {
		return old, true
	}
	keep := len(old)
	for keep > 0 && old[keep-1].Time >= fresh[0].Time {
		keep--
	}
	for i, c := range old[keep:] {
		if i < len(fresh) && keep+i < len(old)-1 && c.Time == fresh[i].Time && math.Abs(c.Close/fresh[i].Close-1) > 0.01 {
			return nil, false
		}
	}
	return append(append([]model.Candle{}, old[:keep]...), fresh...), true
}

// h4Chart returns the stored candles of one symbol up to date; it gets the history when the store does not go
// back to `from`.
func h4Chart(ctx context.Context, symbol string, from time.Time) ([]model.Candle, error) {
	f, err := h4Load(symbol)
	if err != nil {
		return nil, err
	}
	if f == nil || f.From.After(from.AddDate(0, 0, 1)) {
		return h4Download(client, symbol, from)
	}
	got, err := h4Update(ctx, client, []string{symbol})
	return got[symbol], err
}

// H4Stored returns the time of the last update of each symbol in the store.
func H4Stored() (map[string]time.Time, error) {
	entries, err := os.ReadDir(H4Dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	out := make(map[string]time.Time, len(entries))
	for _, e := range entries {
		symbol, ok := strings.CutSuffix(e.Name(), ".gob")
		if info, err := e.Info(); ok && err == nil {
			out[symbol] = info.ModTime()
		}
	}
	return out, nil
}
