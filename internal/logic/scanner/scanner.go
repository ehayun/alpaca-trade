// Package scanner finds index stocks whose EMA 20, 100 and 200 are close together, or whose SMA 200 just turned.
package scanner

import (
	"bufio"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"alpaca-app/internal/logic/market"
	"alpaca-app/internal/model"
)

// Index components: S&P 500, Nasdaq-100, Dow 30. Update them by hand when an index changes.
//
//go:embed symbols/*.txt
var lists embed.FS

const (
	historyDays = 1000 // ~690 trading days: EMA 200 settles to within a fraction of a percent
	// ponytail: Alpaca has data from 2016 only (~520 weeks), so weekly EMA 200 is approximate, like on the chart.
	weeklyHistoryDays = historyDays * 5
	chunkSize         = 100 // symbols per Alpaca request; the SDK pages through the bars
)

var (
	mu     sync.Mutex
	status = model.ScanStatus{Matches: []model.ScanMatch{}}
)

// Symbols returns the unique symbols of all index lists, sorted.
func Symbols() []string {
	files, _ := lists.ReadDir("symbols")
	var out []string
	for _, f := range files {
		data, err := lists.ReadFile("symbols/" + f.Name())
		if err != nil {
			panic(err) // embedded at build time; cannot fail
		}
		sc := bufio.NewScanner(strings.NewReader(string(data)))
		for sc.Scan() {
			if s := strings.TrimSpace(sc.Text()); s != "" && !strings.HasPrefix(s, "#") {
				out = append(out, s)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Status returns the current scan state. Matches is replaced, never changed in place, so sharing it is safe.
func Status() model.ScanStatus {
	mu.Lock()
	defer mu.Unlock()
	return status
}

// Options of one scan.
type Options struct {
	MaxSpreadPct float64
	PriceClose   bool   // the close must also be inside the limit (spread of EMAs + close)
	Weekly       bool   // weekly candles, not daily
	SMATurn      bool   // find SMA 200 turns on the last closed bar; the spread limit is not used
	ResultFile   string // a successful result is written here
}

// Start begins a scan in the background and returns at once; if a scan is running, it changes nothing.
func Start(opts Options) model.ScanStatus {
	mu.Lock()
	defer mu.Unlock()
	if status.Running {
		return status
	}
	symbols := Symbols()
	now := time.Now()
	status = model.ScanStatus{
		Running: true, StartedAt: &now, Total: len(symbols),
		MaxSpreadPct: opts.MaxSpreadPct, PriceClose: opts.PriceClose, Weekly: opts.Weekly, SMATurn: opts.SMATurn, Matches: []model.ScanMatch{},
	}
	go run(symbols, opts)
	return status
}

func run(symbols []string, opts Options) {
	ctx := context.Background()
	matches, scanned, failed := []model.ScanMatch{}, 0, false
	defer func() {
		if r := recover(); r != nil {
			g.Log().Errorf(ctx, "scan panic: %v", r)
			failed = true
		}
		now := time.Now()
		mu.Lock()
		defer mu.Unlock()
		status.Running, status.Failed, status.FinishedAt = false, failed, &now
		status.Scanned = scanned
		if !failed {
			status.Matches = matches
			if err := Save(opts.ResultFile, status); err != nil {
				g.Log().Errorf(ctx, "save scan: %+v", err)
			}
		}
	}()

	days := historyDays
	if opts.Weekly {
		days = weeklyHistoryDays
	}
	for i := 0; i < len(symbols); i += chunkSize {
		chunk := symbols[i:min(i+chunkSize, len(symbols))]
		candles, err := market.CandlesMulti(ctx, chunk, days, opts.Weekly)
		if err != nil {
			g.Log().Errorf(ctx, "scan %s..%s: %+v", chunk[0], chunk[len(chunk)-1], err)
			failed = true
			return
		}
		for _, s := range chunk {
			m, ok := Evaluate(s, candles[s])
			if ok && opts.SMATurn {
				m.Signal, ok = Turn(market.Closed(candles[s], time.Now(), opts.Weekly))
			}
			if !ok {
				continue
			}
			scanned++
			if opts.SMATurn && m.Signal != "" || !opts.SMATurn && m.Spread(opts.PriceClose) <= opts.MaxSpreadPct {
				matches = append(matches, m)
			}
		}
		mu.Lock()
		status.Done = i + len(chunk)
		mu.Unlock()
	}
	slices.SortFunc(matches, func(a, b model.ScanMatch) int {
		if opts.SMATurn {
			return strings.Compare(a.Signal+a.Symbol, b.Signal+b.Symbol)
		}
		sa, sb := a.Spread(opts.PriceClose), b.Spread(opts.PriceClose)
		if sa < sb {
			return -1
		}
		if sa > sb {
			return 1
		}
		return strings.Compare(a.Symbol, b.Symbol)
	})
}

// Save writes a finished scan to path as JSON. It writes a temp file and renames it,
// so a reader never sees half a file.
func Save(path string, s model.ScanStatus) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Load reads the scan saved at path; it returns nil, nil when there is no saved scan.
func Load(path string) (*model.ScanStatus, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var s model.ScanStatus
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// Evaluate computes the last EMAs and their spread, without and with the close;
// ok is false without enough history for EMA 200.
func Evaluate(symbol string, candles []model.Candle) (m model.ScanMatch, ok bool) {
	if len(candles) < 200 {
		return m, false
	}
	last := candles[len(candles)-1].Close
	if last <= 0 {
		return m, false
	}
	e20, e100, e200 := lastEMA(candles, 20), lastEMA(candles, 100), lastEMA(candles, 200)
	hi, lo := max(e20, e100, e200), min(e20, e100, e200)
	return model.ScanMatch{
		Symbol: symbol, Close: last, EMA20: e20, EMA100: e100, EMA200: e200,
		SpreadPct:      (hi - lo) / last * 100,
		PriceSpreadPct: (max(hi, last) - min(lo, last)) / last * 100,
	}, true
}

// Turn compares the last two steps of SMA 200, with the color rule of the chart line (rising or not).
// The signal is empty when the last step keeps the color; ok is false with fewer than 202 candles.
func Turn(candles []model.Candle) (signal string, ok bool) {
	const need = market.SMAPeriod + 2 // three SMA values
	if len(candles) < need {
		return "", false
	}
	sma := market.SMA(candles[len(candles)-need:], market.SMAPeriod)
	before, now := sma[1].Value > sma[0].Value, sma[2].Value > sma[1].Value
	switch {
	case now && !before:
		return model.SignalBuy, true
	case before && !now:
		return model.SignalSell, true
	}
	return "", true
}

func lastEMA(candles []model.Candle, period int) float64 {
	pts := market.EMA(candles, period)
	return pts[len(pts)-1].Value
}
