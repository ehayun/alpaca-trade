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
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"alpaca-app/internal/logic/jsonfile"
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
	SMATurn      bool   // find SMA 200 turns that held for the last two bars (the last may be open); the spread limit is not used
	MACDConfirm  bool   // with SMATurn: the turn can be older, and MACD must confirm it now (see Confirm)
	Window       int    // with MACDConfirm: the most candles since the turn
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
		MaxSpreadPct: opts.MaxSpreadPct, PriceClose: opts.PriceClose, Weekly: opts.Weekly, SMATurn: opts.SMATurn,
		MACDConfirm: opts.MACDConfirm, Window: opts.Window, Matches: []model.ScanMatch{},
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
			switch {
			case ok && opts.SMATurn && opts.MACDConfirm:
				ok = Confirm(&m, candles[s], opts.Window)
			case ok && opts.SMATurn:
				m.Signal, ok = Turn(candles[s])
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
