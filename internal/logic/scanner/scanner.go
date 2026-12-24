// Package scanner finds index stocks whose EMA 20, 100 and 200 are close together, or whose SMA 200 just turned,
// and runs the SMA 200 + MACD + Ichimoku strategy and the seven-indicator strategy on a longer list.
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
	"alpaca-app/internal/logic/market"
	"alpaca-app/internal/logic/trade"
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
	dataDelay         = 16 * time.Minute       // see market.Range
	perCall           = 400 * time.Millisecond // at most 150 requests a minute; Alpaca allows 200, and the page needs some too
	chunkSize         = 100                    // symbols per Alpaca request; the SDK pages through the bars
)

var (
	mu     sync.Mutex
	status = model.ScanStatus{Matches: []model.ScanMatch{}}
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
	MaxSpreadPct float64
	PriceClose   bool // the close must also be inside the limit (spread of EMAs + close)
	Weekly       bool // weekly candles, not daily
	H4           bool // candles of 4 hours, from the store (see KeepH4); not with Weekly
	SMATurn      bool // find SMA 200 turns that held for the last two bars (the last may be open); the spread limit is not used
	MACDConfirm  bool // with SMATurn: the turn can be older, and MACD must confirm it now (see Confirm)
	Window       int  // with MACDConfirm: the most candles since the turn
	Strategy     bool // signals of the strategy (see Strategy) on its own list; of the settings above it uses only H4
	TrendBot     bool // signals of the seven-indicator strategy (see TrendBot) on the list of the strategy; of the settings above it uses Weekly and H4
	Bot          BotParams
	Account      string  // the account whose positions are held (trade.WithAccount); empty = paper, as in an automatic scan
	MinVolume    float64 // see model.ScanStatus
	MinQuality   int     // strategy scan: a daily buy with a lower quality score is left out; 0 = all
	Auto         bool    // started by the schedule
	ResultFile   string  // a successful result is written here
	StatsFile    string  // the statistics of every scan are added here
	OutcomesFile string  // strategy scan: its signals are added here for their check points (package outcomes)
}

// mode is the name of the scan in the statistics.
func (o Options) mode() string {
	switch {
	case o.Strategy:
		return "strategy"
	case o.TrendBot:
		return "trendbot"
	case o.SMATurn && o.MACDConfirm:
		return "confirm"
	case o.SMATurn:
		return "turn"
	}
	return "spread"
}

// Start begins a scan in the background and returns at once; if a scan is running, it changes nothing,
// and an automatic scan is written to the statistics as skipped.
func Start(opts Options) model.ScanStatus {
	mu.Lock()
	defer mu.Unlock()
	now := time.Now()
	if status.Running {
		if opts.Auto {
			saveStat(opts, model.ScanStat{StartedAt: now, Result: model.ScanSkipped})
		}
		return status
	}
	symbols := Symbols()
	if opts.Strategy {
		opts = Options{Strategy: true, H4: opts.H4, Account: opts.Account, MinVolume: opts.MinVolume, MinQuality: opts.MinQuality, Auto: opts.Auto, ResultFile: opts.ResultFile, StatsFile: opts.StatsFile, OutcomesFile: opts.OutcomesFile}
		symbols = StrategySymbols()
	} else if opts.TrendBot {
		opts = Options{TrendBot: true, Bot: opts.Bot, Account: opts.Account, Weekly: opts.Weekly, H4: opts.H4, MinVolume: opts.MinVolume, ResultFile: opts.ResultFile, StatsFile: opts.StatsFile}
		symbols = StrategySymbols()
	}
	status = model.ScanStatus{
		Running: true, StartedAt: &now, Total: len(symbols),
		MaxSpreadPct: opts.MaxSpreadPct, PriceClose: opts.PriceClose, Weekly: opts.Weekly, H4: opts.H4, SMATurn: opts.SMATurn,
		MACDConfirm: opts.MACDConfirm, Window: opts.Window, Strategy: opts.Strategy, TrendBot: opts.TrendBot, MinVolume: opts.MinVolume, Auto: opts.Auto,
		Matches: []model.ScanMatch{},
	}
	go run(symbols, opts)
	return status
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
			case model.SignalSell, model.SignalExit:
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
		saveStat(opts, stat)
		status.Provisional = provisional
		status.Running, status.Failed, status.FinishedAt = false, failed, &now
		status.Scanned = stat.Scanned
		if !failed {
			status.Matches = matches
			status.Candle = candle
			if err := Save(opts.ResultFile, status); err != nil {
				g.Log().Errorf(ctx, "save scan: %+v", err)
			}
			if err := saveHistory(opts, status); err != nil {
				g.Log().Errorf(ctx, "save scan history: %+v", err)
			}
		}
	}()

	var err error
	if provisional, err = dayOpen(ctx, started); err != nil {
		addError(nil, fmt.Errorf("market calendar: %w", err))
		provisional = true // not known, so do not call a signal final
	}
	openDay := "" // the day whose daily candle is not closed yet
	if provisional {
		openDay = trade.Day(started)
	}
	held := map[string]bool{}
	if opts.Strategy || opts.TrendBot {
		if actx, err := trade.WithAccount(ctx, opts.Account); err != nil {
			addError(nil, fmt.Errorf("open positions: %w", err))
		} else {
			symbols = addHeld(actx, symbols, held, addError)
		}
	}

	days := historyDays
	if opts.Weekly {
		days = weeklyHistoryDays
	}
	calls := 0
	lastBySymbol, lastTime := map[string]string{}, ""
	for i := 0; i < len(symbols); i += chunkSize {
		chunk := symbols[i:min(i+chunkSize, len(symbols))]
		var candles map[string][]model.Candle
		var err error
		if opts.H4 {
			candles, err = h4Candles(ctx, chunk, held)
		} else {
			candles, err = market.CandlesMulti(ctx, chunk, days, opts.Weekly)
		}
		if err != nil {
			addError(chunk, err)
			if !opts.Strategy && !opts.TrendBot {
				failed = true
				return
			}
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
			m, ok := Evaluate(s, candles[s])
			switch {
			case ok && opts.Strategy:
				var st StrategyState
				if st, ok = Strategy(candles[s]); ok {
					applyState(&m, st, held[s])
					if m.Signal == model.SignalBuy && !opts.H4 { // the limits of the quality are from daily signals only
						m.Quality = Quality(candles[s])
						if m.Quality.Score < opts.MinQuality {
							m.Signal = "" // the broad check: low scores did much worse (docs/scan-ratings-plan.md)
						}
					}
				}
			case ok && opts.TrendBot:
				ok = TrendBot(&m, candles[s], opts.Bot, held[s])
			case ok && opts.SMATurn && opts.MACDConfirm:
				ok = Confirm(&m, candles[s], opts.Window)
			case ok && opts.SMATurn:
				m.Signal, ok = Turn(candles[s])
			}
			if !ok {
				stat.Short++
				continue
			}
			stat.Scanned++
			m.FlipDay, m.CrossDay, m.BreakDay = dayOf(m.FlipDay), dayOf(m.CrossDay), dayOf(m.BreakDay)
			m.AvgVolume = avgVolume(candles[s], opts.Weekly, provisional)
			if !opts.Weekly && !opts.H4 {
				m.ATR = atr(candles[s], openDay)
			}
			n := volumeDays
			if opts.Weekly {
				n = 4 // weeks
			}
			m.RelVolume = relVolume(candles[s], n)
			if !m.Held && m.AvgVolume < opts.MinVolume*1e6 {
				continue // too thin to trade; the exit of a held stock always shows
			}
			bySignal := opts.SMATurn || opts.Strategy || opts.TrendBot
			if bySignal && m.Signal != "" || !bySignal && m.Spread(opts.PriceClose) <= opts.MaxSpreadPct {
				matches = append(matches, m)
			}
		}
		setDone(i + len(chunk))
		calls += bars/market.MaxPage + 1
		time.Sleep(time.Until(started.Add(time.Duration(calls) * perCall)))
	}
	candle = lastTime
	failed = stat.Scanned == 0 && len(stat.Errors) > 0
	if opts.H4 {
		provisional = market.H4Open(lastTime, started.Add(-dataDelay))
	}
	if opts.Strategy || opts.TrendBot || opts.H4 {
		matches = currentMatches(matches, lastBySymbol, lastTime)
	}
	if opts.Weekly || opts.H4 {
		addDailyATR(ctx, matches, openDay, addError)
	}
	slices.SortFunc(matches, func(a, b model.ScanMatch) int {
		if a.Quality != nil && b.Quality != nil && a.Quality.Score != b.Quality.Score {
			return b.Quality.Score - a.Quality.Score // the best buys of the strategy first
		}
		if opts.SMATurn || opts.Strategy || opts.TrendBot {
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
	s.Mode, s.Weekly, s.H4, s.Auto = opts.mode(), opts.Weekly, opts.H4, opts.Auto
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

// atr is Wilder's ATR of the closed daily candles, for the stop of an order; 0 when it is not known.
func atr(candles []model.Candle, openDay string) float64 {
	if n := len(candles); n > 0 && candles[n-1].Time == openDay {
		candles = candles[:n-1]
	}
	v, _ := market.ATR(candles, market.ATRPeriod)
	return v
}

// addDailyATR sets the ATR of the matches of a weekly or 4-hour scan, which has no daily candles of its own.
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

// avgVolume is the average daily volume in dollars of the last 20 trading days: 20 daily, 4 weekly or 40 4-hour candles.
// A last candle that is still open has only a part of its volume, so it is left out; open tells it for a daily
// candle, and the last weekly candle is always left out.
// With 4-hour candles the whole open day is left out.
func avgVolume(candles []model.Candle, weekly, open bool) float64 {
	n, days := 20, 1.0
	if weekly {
		n, days = 4, 5 // ponytail: 5 trading days in each week, so a week with a holiday counts a little low
	}
	if market.IsH4(candles) {
		n, days = 40, 0.5
		for today := dayOf(candles[len(candles)-1].Time); open && len(candles) > 1 && dayOf(candles[len(candles)-1].Time) == today; {
			candles = candles[:len(candles)-1]
		}
		open = false
	}
	if weekly || open {
		candles = candles[:len(candles)-1]
	}
	candles = candles[max(0, len(candles)-n):]
	sum := 0.0
	for _, c := range candles {
		sum += float64(c.Volume) * c.Close
	}
	return sum / days / float64(max(1, len(candles)))
}

// Turn finds a color change of SMA 200 that held for two candles: the last two candles have the same color
// and the third from the end has the other one. Colors follow the chart line: blue when it rises, red when not.
// The signal is empty without such a change; ok is false with fewer than 203 candles.
func Turn(candles []model.Candle) (signal string, ok bool) {
	const need = market.SMAPeriod + 3 // four SMA values give three colors
	if len(candles) < need {
		return "", false
	}
	blue, n := lastRun(colors(candles[len(candles)-need:]))
	if n != 2 {
		return "", true
	}
	return signalOf(blue), true
}

// Confirm finds an SMA 200 color change that the MACD confirms: MACD crossed its signal line on the last candle
// in the direction of the color, and the line has had that color for two candles or more (as in Turn), since a
// change at most `window` candles back. When both happened on one candle, the second candle of the color gives
// the signal. It fills Signal, FlipDay and CrossDay of m.
func Confirm(m *model.ScanMatch, candles []model.Candle, window int) (ok bool) {
	if len(candles) < market.SMAPeriod+3 {
		return false
	}
	_, _, hist := market.MACD(candles, market.MACDFast, market.MACDSlow, market.MACDSignal)
	above := make([]bool, len(hist))
	for i, p := range hist {
		above[i] = p.Value > 0
	}
	signal, age, held := confirmed(colors(candles), above, window)
	if signal != "" {
		m.Signal = signal
		m.FlipDay = candles[len(candles)-age].Time
		m.CrossDay = candles[len(candles)-held].Time
	}
	return true
}

// confirmed is the rule of Confirm on the SMA colors (blue) and the MACD side (above its signal line),
// both ending on the last candle. age and held are the numbers of candles since the color change and since
// the cross, their own candles included.
func confirmed(blue, above []bool, window int) (signal string, age, held int) {
	color, age := lastRun(blue)
	side, held := lastRun(above)
	now := held == 1 && age >= 2 || held == 2 && age == 2 // the first candle on which both hold
	changed := age < len(blue) && held < len(above)       // the start of the data is not a change
	if !changed || color != side || !now || age > window {
		return "", 0, 0
	}
	return signalOf(color), age, held
}

// colors tells for each candle from the second SMA 200 value on if the line rises (blue).
func colors(candles []model.Candle) []bool {
	sma := market.SMA(candles, market.SMAPeriod)
	out := make([]bool, len(sma)-1)
	for i := range out {
		out[i] = sma[i+1].Value > sma[i].Value
	}
	return out
}

// lastRun returns the last value and how many times in a row it stands at the end.
func lastRun(vals []bool) (last bool, n int) {
	for i := len(vals) - 1; i >= 0 && vals[i] == vals[len(vals)-1]; i-- {
		n++
	}
	return n > 0 && vals[len(vals)-1], n
}

func signalOf(up bool) string {
	if up {
		return model.SignalBuy
	}
	return model.SignalSell
}

func lastEMA(candles []model.Candle, period int) float64 {
	pts := market.EMA(candles, period)
	return pts[len(pts)-1].Value
}
