// Package scanner runs the SMA 200 + MACD + Ichimoku strategy on the stocks of the S&P 500, Russell 2000 and
// Nasdaq Composite. It is the only scan: the other scan modes were removed on 24/12/26.
package scanner

import (
	"bufio"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"alpaca-app/internal/logic/jsonfile"
	userlists "alpaca-app/internal/logic/lists"
	"alpaca-app/internal/logic/market"
	"alpaca-app/internal/logic/trade"
	"alpaca-app/internal/model"
)

// Index components: S&P 500, Nasdaq-100, Dow 30. Update them by hand when an index changes.
//
//go:embed symbols/*.txt
var lists embed.FS

const (
	historyDays = 1000                   // ~690 trading days: EMA 200 settles to within a fraction of a percent
	dataDelay   = 16 * time.Minute       // see market.Range
	perCall     = 400 * time.Millisecond // at most 150 requests a minute; Alpaca allows 200, and the page needs some too
	chunkSize   = 100                    // symbols per Alpaca request; the SDK pages through the bars
)

var (
	mu       sync.Mutex
	status   = model.ScanStatus{Matches: []model.ScanMatch{}}
	pageScan model.ScanStatus // the last scan of the page, while a scan with Options.Done runs
)

// Symbols returns the unique symbols of all index lists, sorted.
func Symbols() []string {
	files, _ := lists.ReadDir("symbols")
	var all strings.Builder
	for _, f := range files {
		data, err := lists.ReadFile("symbols/" + f.Name())
		if err != nil {
			panic(err) // embedded at build time; cannot fail
		}
		all.Write(data)
		all.WriteByte('\n')
	}
	return sortedSymbols(all.String())
}

// sortedSymbols reads a list with one symbol per line; # starts a comment line.
func sortedSymbols(list string) []string {
	var out []string
	sc := bufio.NewScanner(strings.NewReader(list))
	for sc.Scan() {
		if s := strings.TrimSpace(sc.Text()); s != "" && !strings.HasPrefix(s, "#") {
			out = append(out, s)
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
	H4           bool     // candles of 4 hours, from the store (see KeepH4), not daily
	Combined     bool     // daily candles, and a signal only when the 4-hour candles give the same one (see combine); not with H4
	Symbols      []string // the symbols of a saved list (List); nil = the symbols of the strategy
	List         string   // the name of the saved list of Symbols
	Trend        bool     // the weekly and daily trends, then a looser strategy (trend.go); daily candles only
	Momentum     bool     // a day of +5% with 3 times the volume (momentum.go); closed daily candles only
	Activity     bool     // the most traded stocks (activity.go); closed daily candles only
	Frame        int      // market.H1 or market.M15: candles of 1 hour (from the store) or 15 minutes (from Alpaca); 0 = daily, or H4
	Test         bool     // a manual test: nothing is written (statistics, result, history, outcomes)
	AsOf         string   // YYYY-MM-DD: the scan sees the candles until this day (the next trading day when it is not one); empty = now
	Account      string   // the account whose positions are held (trade.WithAccount); empty = paper, as in an automatic scan
	MinVolume    float64  // see model.ScanStatus
	MinQuality   int      // a daily buy with a lower quality score is left out; 0 = all
	Auto         bool     // started by the schedule
	ResultFile   string   // a successful result is written here
	StatsFile    string   // the statistics of every scan are added here
	OutcomesFile string   // its signals are added here for their check points (package outcomes)
	ClosedOnly   bool     // with H4: a 4-hour candle that is still open is left out, so the signals are of closed candles
	// Done makes the scan one of another part of the app (the automatic trader): the page keeps its last scan, and
	// Done gets the result. Use it with Test, so nothing of the page is written.
	Done func(model.ScanStatus)
}

// mode is the name of the scan in the statistics.
func (o Options) mode() string {
	if o.Activity {
		return "activity"
	}
	if o.Momentum {
		return "momentum"
	}
	if o.Trend {
		return "trend"
	}
	if o.Combined {
		return "combined"
	}
	return "strategy"
}

// Start begins a scan in the background and returns at once; if a scan is running, it changes nothing,
// and an automatic scan is written to the statistics as skipped.
func Start(opts Options) model.ScanStatus {
	s, _ := TryStart(opts)
	return s
}

// TryStart is Start, and tells if the scan started.
func TryStart(opts Options) (model.ScanStatus, bool) {
	mu.Lock()
	defer mu.Unlock()
	now := time.Now()
	if status.Running {
		if opts.Auto {
			saveStat(opts, model.ScanStat{StartedAt: now, Result: model.ScanSkipped})
		}
		return status, false
	}
	if opts.Done != nil {
		pageScan = status
	}
	symbols := scanSymbols(userlists.ExcludedFile(context.Background()), opts.Symbols)
	status = model.ScanStatus{
		Running: true, StartedAt: &now, Total: len(symbols),
		H4: opts.H4, Combined: opts.Combined, Trend: opts.Trend, Momentum: opts.Momentum, Activity: opts.Activity, Frame: opts.Frame, Test: opts.Test, AsOf: opts.AsOf, Strategy: true, MinVolume: opts.MinVolume, Auto: opts.Auto, List: opts.List,
		Matches: []model.ScanMatch{},
	}
	go run(symbols, opts)
	return status, true
}

// scanSymbols returns the symbols (nil: the symbols of the strategy) without the excluded symbols of path. When
// path cannot be read, it logs the error and returns all symbols, rather than no scan.
func scanSymbols(path string, symbols []string) []string {
	if symbols == nil {
		symbols = StrategySymbols()
	} else {
		symbols = slices.Compact(slices.Sorted(slices.Values(symbols)))
	}
	excluded, err := userlists.Excluded(path)
	if err != nil {
		g.Log().Errorf(context.Background(), "scan: read the excluded symbols: %+v", err)
	}
	return slices.DeleteFunc(symbols, func(s string) bool { return slices.Contains(excluded, s) })
}

func run(symbols []string, opts Options) {
	ctx := context.Background()
	started := time.Now()
	matches, failed, provisional := []model.ScanMatch{}, false, false
	candle := "" // the newest candle of the scan
	stat := model.ScanStat{StartedAt: started}
	addError := func(symbols []string, err error) {
		e := model.ScanError{Count: len(symbols), Message: err.Error()}
		if len(symbols) > 0 {
			e.Symbols = symbols[0] + ".." + symbols[len(symbols)-1]
		}
		g.Log().Errorf(ctx, "scan %s: %+v", e.Symbols, err)
		stat.Errors = append(stat.Errors, e)
	}
	defer func() {
		if r := recover(); r != nil {
			addError(nil, fmt.Errorf("panic: %v", r))
			failed = true
		}
		now := time.Now()
		stat.Seconds = now.Sub(started).Seconds()
		stat.Matches = len(matches)
		for _, m := range matches {
			switch m.Signal {
			case model.SignalBuy:
				stat.Buys++
			case model.SignalExit:
				stat.Exits++
			}
		}
		switch {
		case failed:
			stat.Result, stat.Matches, stat.Buys, stat.Exits = model.ScanFailed, 0, 0, 0
		case len(stat.Errors) > 0:
			stat.Result = model.ScanPartial
		default:
			stat.Result = model.ScanOK
		}
		mu.Lock()
		defer mu.Unlock()
		stat.Total = status.Total
		if !opts.Test {
			saveStat(opts, stat)
		}
		status.Provisional = provisional
		status.Running, status.Failed, status.FinishedAt = false, failed, &now
		status.Scanned = stat.Scanned
		if !failed {
			status.Matches = matches
			status.Candle = candle
		}
		if !failed && !opts.Test {
			if err := Save(opts.ResultFile, status); err != nil {
				g.Log().Errorf(ctx, "save scan: %+v", err)
			}
			if opts.Trend || opts.Momentum || opts.Activity || opts.Frame > 0 {
				// no history or outcomes: they are for the strategy of daily and 4-hour candles
			} else if err := saveHistory(opts, status); err != nil {
				g.Log().Errorf(ctx, "save scan history: %+v", err)
			}
		}
		if opts.Done != nil {
			go opts.Done(status)
			status = pageScan
		}
	}()

	var err error
	if provisional, err = dayOpen(ctx, started); err != nil {
		addError(nil, fmt.Errorf("market calendar: %w", err))
		provisional = true // not known, so do not call a signal final
	}
	if opts.AsOf != "" && opts.AsOf < trade.Day(started) {
		provisional = false // the candles of a past day are closed
	}
	openDay := "" // the day whose daily candle is not closed yet
	if provisional {
		openDay = trade.Day(started)
	}
	held := map[string]bool{}
	if actx, err := trade.WithAccount(ctx, opts.Account); err != nil {
		addError(nil, fmt.Errorf("open positions: %w", err))
	} else {
		symbols = addHeld(actx, symbols, held, addError)
	}

	frame := opts.Frame // of intraday candles; 0 = daily
	if opts.H4 {
		frame = market.H4
	}
	calls := 0
	lastBySymbol, lastTime := map[string]string{}, ""
	for i := 0; i < len(symbols); i += chunkSize {
		chunk := symbols[i:min(i+chunkSize, len(symbols))]
		var candles, h4 map[string][]model.Candle
		var err error
		if frame > 0 {
			candles, err = h4Candles(ctx, chunk, held, frame)
		} else if candles, err = market.CandlesMulti(ctx, chunk, historyDays, false); err == nil && opts.Combined {
			h4, err = h4Candles(ctx, chunk, held, market.H4)
		}
		if opts.AsOf != "" {
			upTo(candles, opts.AsOf)
			upTo(h4, opts.AsOf)
		}
		if opts.H4 && opts.ClosedOnly {
			closedOnly(candles, started.Add(-dataDelay))
		}
		if err != nil {
			addError(chunk, err)
			setDone(i + len(chunk))
			continue
		}
		bars := 0
		for _, s := range chunk {
			bars += len(candles[s])
			if len(candles[s]) == 0 {
				stat.NoData++
				continue
			}
			lastBySymbol[s] = candles[s][len(candles[s])-1].Time
			lastTime = max(lastTime, lastBySymbol[s])
			if opts.Activity {
				c := closedCandles(candles[s], false, openDay, started)
				m, ok := activityMatch(s, c)
				if !ok {
					stat.Short++
					continue
				}
				stat.Scanned++
				if m.AvgVolume >= opts.MinVolume*1e6 {
					m.ATR = atr(c, "")
					matches = append(matches, m)
				}
				continue
			}
			if opts.Momentum {
				c := closedCandles(candles[s], false, openDay, started)
				if len(c) <= momentumDays {
					stat.Short++
					continue
				}
				stat.Scanned++
				m, ok := momentumSignal(s, c)
				if m.AvgVolume = avgVolume(c, false); ok && m.AvgVolume >= opts.MinVolume*1e6 {
					m.ATR = atr(c, "")
					m.RelVolume = relVolume(c, volumeDays)
					matches = append(matches, m)
				}
				continue
			}
			m, ok := Evaluate(s, candles[s])
			var st StrategyState
			if ok && !opts.Trend {
				st, ok = Strategy(candles[s])
			}
			if !ok {
				stat.Short++
				continue
			}
			switch {
			case opts.Trend:
				trendSignal(&m, closedCandles(candles[s], false, openDay, started), held[s])
			default:
				applyState(&m, st, held[s])
			}
			if m.Signal == model.SignalBuy && frame == 0 && !opts.Trend { // the limits of the quality are from daily signals only
				m.Quality = Quality(candles[s])
				if m.Quality.Score < opts.MinQuality {
					m.Signal = "" // the broad check: low scores did much worse (docs/scan-ratings-plan.md)
				}
			}
			if opts.Combined {
				combine(&m, h4[s], held[s])
			}
			stat.Scanned++
			m.BreakDay = dayOf(m.BreakDay)
			m.AvgVolume = avgVolume(candles[s], provisional)
			if frame == 0 {
				m.ATR = atr(candles[s], openDay)
			}
			m.RelVolume = relVolume(candles[s], volumeDays)
			if !m.Held && m.AvgVolume < opts.MinVolume*1e6 {
				continue // too thin to trade; the exit of a held stock always shows
			}
			if m.Signal != "" {
				matches = append(matches, m)
			}
		}
		setDone(i + len(chunk))
		calls += bars/market.MaxPage + 1
		time.Sleep(time.Until(started.Add(time.Duration(calls) * perCall)))
	}
	candle = lastTime
	if opts.Combined {
		candle = CombinedCandle(lastTime)
	}
	failed = stat.Scanned == 0 && len(stat.Errors) > 0
	if frame > 0 {
		provisional = market.FrameOpen(frame, lastTime, started.Add(-dataDelay))
	}
	if opts.Trend || opts.Momentum || opts.Activity {
		provisional = false // its signals are of closed candles
	}
	if opts.Momentum {
		matches = momentumAssets(ctx, matches, addError)
	}
	matches = currentMatches(matches, lastBySymbol, lastTime)
	if frame > 0 {
		addDailyATR(ctx, matches, openDay, addError)
	}
	if opts.Combined && opts.Symbols == nil { // the list of the day is of the whole market
		matches = mergeDay(opts.ResultFile, candle, matches, started)
	}
	slices.SortFunc(matches, func(a, b model.ScanMatch) int {
		if a.Gone != b.Gone {
			return map[bool]int{true: 1, false: -1}[a.Gone] // the signals of this run first
		}
		if a.Quality != nil && b.Quality != nil && a.Quality.Score != b.Quality.Score {
			return b.Quality.Score - a.Quality.Score // the best buys first
		}
		return strings.Compare(a.Signal+a.Symbol, b.Signal+b.Symbol)
	})
	if opts.Activity {
		matches = topActivity(matches)
	}
}

// Compare the full candle time so the two 4-hour candles of a day stay distinct.
// Keep an exit for a held position even if the stock has stopped trading.
func currentMatches(matches []model.ScanMatch, last map[string]string, newest string) []model.ScanMatch {
	return slices.DeleteFunc(matches, func(m model.ScanMatch) bool { return !m.Held && last[m.Symbol] != newest })
}

func setDone(n int) {
	mu.Lock()
	defer mu.Unlock()
	status.Done = n
}

// addHeld adds the open long positions of the account of ctx to the symbols and marks them in held, so an exit
// shows also for a stock that is not in the list. Without the positions the scan goes on.
func addHeld(ctx context.Context, symbols []string, held map[string]bool, addError func([]string, error)) []string {
	ps, err := trade.Held(ctx)
	if err != nil {
		addError(nil, fmt.Errorf("open positions: %w", err))
		return symbols
	}
	for _, s := range ps {
		held[s] = true
	}
	symbols = append(slices.Clone(symbols), ps...)
	slices.Sort(symbols)
	symbols = slices.Compact(symbols)
	mu.Lock()
	defer mu.Unlock()
	status.Total = len(symbols)
	return symbols
}

// dayOpen tells if the daily candle of today is still open in the data, which is 16 minutes late.
func dayOpen(ctx context.Context, now time.Time) (bool, error) {
	open, close, ok, err := trade.Session(ctx, now)
	return ok && now.After(open) && now.Before(close.Add(dataDelay)), err
}

// saveStat completes the statistics of a scan and writes them; a failure only goes to the log.
func saveStat(opts Options, s model.ScanStat) {
	s.Mode, s.H4, s.Frame, s.Auto = opts.mode(), opts.H4, opts.Frame, opts.Auto
	if s.Errors == nil {
		s.Errors = []model.ScanError{}
	}
	if err := addStat(opts.StatsFile, s); err != nil {
		g.Log().Errorf(context.Background(), "save scan statistics: %+v", err)
	}
}

// Save writes a finished scan to path as JSON.
func Save(path string, s model.ScanStatus) error { return jsonfile.Write(path, s) }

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

// Evaluate computes the last close and EMAs (the tooltip of a row); ok is false without enough history for EMA 200.
func Evaluate(symbol string, candles []model.Candle) (m model.ScanMatch, ok bool) {
	if len(candles) < 200 {
		return m, false
	}
	last := candles[len(candles)-1].Close
	if last <= 0 {
		return m, false
	}
	return model.ScanMatch{Symbol: symbol, Close: last, EMA20: lastEMA(candles, 20), EMA100: lastEMA(candles, 100), EMA200: lastEMA(candles, 200)}, true
}

// atr is Wilder's ATR of the closed daily candles, for the stop of an order; 0 when it is not known.
func atr(candles []model.Candle, openDay string) float64 {
	if n := len(candles); n > 0 && candles[n-1].Time == openDay {
		candles = candles[:n-1]
	}
	v, _ := market.ATR(candles, market.ATRPeriod)
	return v
}

// addDailyATR sets the ATR of the matches of a 4-hour scan, which has no daily candles of its own.
// After an error the ATR stays 0, and the page does not send an order with a stop for these stocks.
func addDailyATR(ctx context.Context, matches []model.ScanMatch, openDay string, addError func([]string, error)) {
	for chunk := range slices.Chunk(matches, chunkSize) {
		symbols := make([]string, len(chunk))
		for i, m := range chunk {
			symbols[i] = m.Symbol
		}
		candles, err := market.CandlesMulti(ctx, symbols, historyDays, false)
		if err != nil {
			addError(symbols, err)
			continue
		}
		for i := range chunk {
			chunk[i].ATR = atr(candles[chunk[i].Symbol], openDay)
		}
	}
}

// dayOf is the day of a candle time, also of a 4-hour candle.
func dayOf(t string) string { return t[:min(len(t), len(time.DateOnly))] }

// avgVolume is the average daily volume in dollars of the last 20 trading days: 20 daily candles, or the intraday
// candles of 20 days (a day has 13 half-hours: 1.625 candles of 4 hours, 7 of 1 hour, 26 of 15 minutes). A last
// candle that is still open has only a part of its volume, so it is left out; open tells it.
func avgVolume(candles []model.Candle, open bool) float64 {
	n, days := 20, 1.0
	if perDay := map[int]float64{market.H4: 13.0 / 8, market.H1: 7, market.M15: 26}[market.FrameOf(candles)]; perDay > 0 {
		n, days = int(20*perDay), 1/perDay
	}
	if open {
		candles = candles[:len(candles)-1]
	}
	candles = candles[max(0, len(candles)-n):]
	sum := 0.0
	for _, c := range candles {
		sum += float64(c.Volume) * c.Close
	}
	return sum / days / float64(max(1, len(candles)))
}

func lastEMA(candles []model.Candle, period int) float64 {
	pts := market.EMA(candles, period)
	return pts[len(pts)-1].Value
}
