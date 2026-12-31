// Package market fetches prices and news from Alpaca market data.
package market

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/alpacahq/alpaca-trade-api-go/v3/marketdata"
	"github.com/gogf/gf/v2/frame/g"

	"alpaca-app/internal/model"
)

// Reads APCA_API_KEY_ID / APCA_API_SECRET_KEY from the environment.
var client = marketdata.NewClient(marketdata.ClientOpts{})

var newYork = mustLoad("America/New_York")

// SMAPeriod is the simple moving average of the scanner.
const SMAPeriod = 200

// MACD settings (the usual defaults): EMA 12 - EMA 26, signal = EMA 9 of the MACD line.
const (
	MACDFast   = 12
	MACDSlow   = 26
	MACDSignal = 9
)

// ATRPeriod is the usual period of the average true range.
const ATRPeriod = 14

// Ichimoku settings (the usual defaults). The cloud over a candle comes from cloudShift candles before it.
const (
	ichimokuConversion = 9
	ichimokuBase       = 26
	ichimokuSpanB      = 52
	cloudShift         = 26 - 1 // TradingView: displacement - 1
)

// MaxPage is the most bars Alpaca returns per request. Its default is 1000, which takes ten times the requests
// of a limited 200 per minute.
const MaxPage = 10000

// emaWarmupDays of extra history (~1030 trading days) let EMA 200 settle before the first shown day:
// the starting value's weight drops to (1-2/201)^1030 ≈ 0.003%, so values match a full-history EMA.
const emaWarmupDays = 1500

// Candles returns daily (or weekly) candles for the last `days` calendar days, with MACD, the Ichimoku cloud
// and the given moving averages.
// A weekly candle is dated on the first trading day of its week. The last candle has the latest price, also
// outside regular hours, and so do the lines.
// With h4 the candles are of 4 hours. Their history starts h4History days back, so EMA 200 is approximate.
// With kell it has the Kell indicator too (kell.go), and with wave3 the setups of Elliott waves 1 and 2 (elliott.go).
func Candles(ctx context.Context, symbol string, days int, weekly, h4, kell, wave3 bool, averages []model.Average) (c model.Chart, err error) {
	start, end := Range(time.Now(), days)
	tf, warmup := marketdata.OneDay, emaWarmupDays
	if weekly {
		// ponytail: the same bar count of warmup needs 5x the days; Alpaca has data from 2016 only, so EMA 200 is approximate.
		tf, warmup = marketdata.OneWeek, emaWarmupDays*5
	}
	var all []model.Candle
	if h4 {
		// A range of the default 90 days is in the store; a longer one gets as much history before it.
		all, err = h4Chart(ctx, symbol, start.AddDate(0, 0, -(h4History-h4ChartDays)))
	} else {
		all, err = dayCandles(symbol, tf, start.AddDate(0, 0, -warmup), end)
	}
	if err != nil {
		return c, err
	}
	all, latest := latestCandle(ctx, symbol, all, end, weekly)
	c.Latest = latest
	from := start.In(newYork).Format(time.DateOnly)
	c.Candles = []model.Candle{}
	for _, v := range all {
		if v.Time >= from {
			c.Candles = append(c.Candles, v)
		}
	}
	c.Averages = withPoints(averages, all, from)
	line, signal, hist := MACD(all, MACDFast, MACDSlow, MACDSignal)
	c.MACD = model.MACD{MACD: since(line, from), Signal: since(signal, from), Hist: since(hist, from)}
	c.Cloud = []model.CloudPoint{}
	for _, p := range Cloud(all, weekly) {
		if p.Time >= from {
			c.Cloud = append(c.Cloud, p)
		}
	}
	if kell && len(all) > 0 {
		first, _ := time.ParseInLocation(time.DateOnly, all[0].Time[:10], newYork)
		qqq, err := dayCandles("QQQ", marketdata.OneDay, first.AddDate(0, 0, -60), end)
		if err != nil {
			return c, err
		}
		c.Kell = kellIndicator(all, qqq, from, h4, weekly)
	}
	if wave3 {
		c.Wave3 = []model.Wave3{}
		for _, w := range Wave3(all) {
			if w.End == "" || w.End >= from {
				c.Wave3 = append(c.Wave3, w)
			}
		}
	}
	return c, nil
}

func dayCandles(symbol string, tf marketdata.TimeFrame, start, end time.Time) ([]model.Candle, error) {
	bars, err := client.GetBars(symbol, marketdata.GetBarsRequest{
		TimeFrame: tf, Adjustment: marketdata.AdjustmentSplit, Start: start, End: end,
	})
	return ToCandles(bars), err
}

// CandlesMulti returns daily (or weekly) candles for the last `days` calendar days for many symbols at once.
// Symbols without data are missing from the map.
func CandlesMulti(ctx context.Context, symbols []string, days int, weekly bool) (map[string][]model.Candle, error) {
	start, end := Range(time.Now(), days)
	tf := marketdata.OneDay
	if weekly {
		tf = marketdata.OneWeek
	}
	bars, err := client.GetMultiBars(symbols, marketdata.GetBarsRequest{
		TimeFrame:  tf,
		Adjustment: marketdata.AdjustmentSplit,
		Start:      start,
		End:        end,
		PageLimit:  MaxPage,
	})
	if err != nil {
		return nil, err
	}
	out := make(map[string][]model.Candle, len(bars))
	for s, b := range bars {
		out[s] = ToCandles(b)
	}
	return out, nil
}

// ParseAverages reads the moving averages of the chart, e.g. "EMA20,SMA200,MD14" (MD: McGinley Dynamic). ok is false when one is not valid.
func ParseAverages(list string) (out []model.Average, ok bool) {
	for _, s := range strings.Split(list, ",") {
		typ := strings.TrimRight(s, "0123456789")
		if typ != "EMA" && typ != "SMA" && typ != "MD" {
			return nil, false
		}
		period, err := strconv.Atoi(s[len(typ):])
		if err != nil || period < 2 || period > 400 {
			return nil, false
		}
		out = append(out, model.Average{Type: typ, Period: period})
	}
	return out, len(out) <= 10
}

// withPoints computes the averages over all candles, then keeps only the days from `from` (YYYY-MM-DD) on.
func withPoints(averages []model.Average, all []model.Candle, from string) []model.Average {
	out := make([]model.Average, len(averages))
	for i, a := range averages {
		f := map[string]func([]model.Candle, int) []model.Point{"EMA": EMA, "SMA": SMA, "MD": McGinley}[a.Type]
		a.Points = since(f(all, a.Period), from)
		out[i] = a
	}
	return out
}

// since keeps the points from day `from` (YYYY-MM-DD) on; never nil, so it marshals as [].
func since(pts []model.Point, from string) []model.Point {
	out := []model.Point{}
	for _, p := range pts {
		if p.Time >= from {
			out = append(out, p)
		}
	}
	return out
}

// EMA of the closes, seeded with the simple average of the first `period` closes.
// It has no points when there are fewer than `period` candles.
func EMA(candles []model.Candle, period int) []model.Point {
	closes := make([]model.Point, len(candles))
	for i, c := range candles {
		closes[i] = model.Point{Time: c.Time, Value: c.Close}
	}
	return emaOf(closes, period)
}

// emaOf is the EMA of point values, seeded with the simple average of the first `period` values.
func emaOf(pts []model.Point, period int) []model.Point {
	if period < 1 || len(pts) < period {
		return nil
	}
	sum := 0.0
	for _, p := range pts[:period] {
		sum += p.Value
	}
	ema := sum / float64(period)
	k := 2 / float64(period+1)
	out := []model.Point{{Time: pts[period-1].Time, Value: ema}}
	for _, p := range pts[period:] {
		ema = p.Value*k + ema*(1-k)
		out = append(out, model.Point{Time: p.Time, Value: ema})
	}
	return out
}

// SMA is the simple moving average of the closes; no points when there are fewer than `period` candles.
// Each window is summed on its own, so rounding does not build up and a flat price gives a flat line.
func SMA(candles []model.Candle, period int) []model.Point {
	if period < 1 || len(candles) < period {
		return nil
	}
	out := make([]model.Point, 0, len(candles)-period+1)
	for end := period; end <= len(candles); end++ {
		sum := 0.0
		for _, c := range candles[end-period : end] {
			sum += c.Close
		}
		out = append(out, model.Point{Time: candles[end-1].Time, Value: sum / float64(period)})
	}
	return out
}

// MACD returns the MACD line (fast EMA - slow EMA, from the day the slow EMA starts),
// the signal line (EMA of the MACD line) and the histogram (MACD - signal, from the day the signal starts).
func MACD(candles []model.Candle, fast, slow, signal int) (line, sig, hist []model.Point) {
	f, s := EMA(candles, fast), EMA(candles, slow)
	if len(s) == 0 || len(f) < len(s) {
		return nil, nil, nil
	}
	f = f[len(f)-len(s):] // both now end on the last candle and start on the slow EMA's first day
	line = make([]model.Point, len(s))
	for i := range s {
		line[i] = model.Point{Time: s[i].Time, Value: f[i].Value - s[i].Value}
	}
	sig = emaOf(line, signal)
	hist = make([]model.Point, len(sig))
	for i, p := range sig {
		hist[i] = model.Point{Time: p.Time, Value: line[len(line)-len(sig)+i].Value - p.Value}
	}
	return line, sig, hist
}

// ATR is the average true range of Wilder on the last candle: the simple average of the first `period` true ranges,
// then smoothed with 1/period. ok is false with fewer than period+1 candles.
func ATR(candles []model.Candle, period int) (atr float64, ok bool) {
	if period < 1 || len(candles) <= period {
		return 0, false
	}
	n := float64(period)
	for i := 1; i < len(candles); i++ {
		c, prev := candles[i], candles[i-1].Close
		tr := max(c.High, prev) - min(c.Low, prev)
		if i <= period {
			atr += tr / n
		} else {
			atr = (atr*(n-1) + tr) / n
		}
	}
	return atr, true
}

// Cloud returns the Ichimoku cloud over each candle, and after the last one for the cloudShift candles to come,
// as TradingView draws it. It has no points when there are too few candles.
func Cloud(candles []model.Candle, weekly bool) []model.CloudPoint {
	var out []model.CloudPoint
	for i := ichimokuSpanB; i <= len(candles); i++ {
		c := candles[:i]
		p := model.CloudPoint{
			A: (middle(c, ichimokuConversion) + middle(c, ichimokuBase)) / 2,
			B: middle(c, ichimokuSpanB),
		}
		if over := i - 1 + cloudShift; over < len(candles) {
			p.Time = candles[over].Time
		} else if len(out) > 0 {
			p.Time = nextCandleDay(out[len(out)-1].Time, weekly)
		} else {
			continue // fewer candles than the cloud needs to reach one of them
		}
		out = append(out, p)
	}
	return out
}

// nextCandleDay is the day of the candle after the one on day (YYYY-MM-DD), or its time for a candle of 4 hours.
// ponytail: it does not skip market holidays, so a future cloud point can be a day early on the time axis.
func nextCandleDay(day string, weekly bool) string {
	if len(day) > len(time.DateOnly) {
		return nextH4(day)
	}
	t, _ := time.Parse(time.DateOnly, day)
	if weekly {
		return t.AddDate(0, 0, 7).Format(time.DateOnly)
	}
	t = t.AddDate(0, 0, 1)
	for t.Weekday() == time.Saturday || t.Weekday() == time.Sunday {
		t = t.AddDate(0, 0, 1)
	}
	return t.Format(time.DateOnly)
}

// CloudEdges returns the top and the bottom of the cloud over each candle: the higher and the lower of span A and span B.
func CloudEdges(candles []model.Candle) (top, bottom []model.Point) {
	cloud := Cloud(candles, false)
	for _, p := range cloud[:max(0, len(cloud)-cloudShift)] {
		top = append(top, model.Point{Time: p.Time, Value: max(p.A, p.B)})
		bottom = append(bottom, model.Point{Time: p.Time, Value: min(p.A, p.B)})
	}
	return top, bottom
}

// middle is halfway between the highest high and the lowest low of the last n candles.
func middle(candles []model.Candle, n int) float64 {
	last := candles[len(candles)-n:]
	hi, lo := last[0].High, last[0].Low
	for _, c := range last[1:] {
		hi, lo = max(hi, c.High), min(lo, c.Low)
	}
	return (hi + lo) / 2
}

// Range ends 16 minutes before now: free plans can't query the latest 15 minutes of SIP data.
func Range(now time.Time, days int) (start, end time.Time) {
	end = now.Add(-16 * time.Minute)
	return end.AddDate(0, 0, -days), end
}

// ToCandles converts SDK bars to chart candles.
func ToCandles(bars []marketdata.Bar) []model.Candle {
	out := make([]model.Candle, len(bars))
	for i, b := range bars {
		out[i] = model.Candle{
			Time:   b.Timestamp.In(newYork).Format(time.DateOnly),
			Open:   b.Open,
			High:   b.High,
			Low:    b.Low,
			Close:  b.Close,
			Volume: b.Volume,
		}
	}
	return out
}

// Quote returns the latest price and the last day's data of one symbol, for the info tab.
func Quote(ctx context.Context, symbol string) (model.Quote, error) {
	quotes, err := LatestPrices(ctx, []string{symbol})
	return quotes[symbol], err
}

// quoteFeeds are the feeds the latest trade can come from. delayed_sip has all the exchanges, 15 minutes late,
// and gives the daily bars; iex is one exchange in real time; overnight is the night session.
var quoteFeeds = []marketdata.Feed{marketdata.DelayedSIP, marketdata.IEX, marketdata.Overnight}

// LatestPrices returns the latest price per symbol; symbols without a price are missing.
func LatestPrices(ctx context.Context, symbols []string) (map[string]model.Quote, error) {
	snaps, err := snapshots(ctx, symbols)
	if err != nil {
		return nil, err
	}
	out := make(map[string]model.Quote, len(symbols))
	for _, s := range symbols {
		if q := quoteOf(snaps, s); q.Price != nil {
			out[s] = q
		}
	}
	return out, nil
}

// snapshots asks each of quoteFeeds once; the results are in the order of the feeds.
// It fails only when the first feed fails: without the others the price can be older, but it is still correct.
func snapshots(ctx context.Context, symbols []string) ([]map[string]*marketdata.Snapshot, error) {
	snaps := make([]map[string]*marketdata.Snapshot, len(quoteFeeds))
	errs := make([]error, len(quoteFeeds))
	var wg sync.WaitGroup
	for i, feed := range quoteFeeds {
		wg.Go(func() {
			snaps[i], errs[i] = client.GetSnapshots(symbols, marketdata.GetSnapshotRequest{Feed: feed})
		})
	}
	wg.Wait()
	if errs[0] != nil {
		return nil, errs[0]
	}
	for i, err := range errs[1:] {
		if err != nil {
			g.Log().Warningf(ctx, "latest prices, feed %s: %v", quoteFeeds[i+1], err)
		}
	}
	return snaps, nil
}

// quoteOf is the quote of one symbol from the newest trade of all feeds.
func quoteOf(snaps []map[string]*marketdata.Snapshot, symbol string) model.Quote {
	var trades []*marketdata.Trade
	for _, m := range snaps {
		if m[symbol] != nil {
			trades = append(trades, m[symbol].LatestTrade)
		}
	}
	return ToQuote(snaps[0][symbol], trades...)
}

// ToQuote takes the newest trade as the price (the daily close if there is none) and compares it to the last
// regular close before that trade: after hours that is the close of the same day.
func ToQuote(s *marketdata.Snapshot, trades ...*marketdata.Trade) model.Quote {
	var q model.Quote
	if s == nil {
		s = &marketdata.Snapshot{}
	}
	closed := s.PrevDailyBar
	if d := s.DailyBar; d != nil {
		q.Price, q.Open, q.High, q.Low, q.Volume = &d.Close, &d.Open, &d.High, &d.Low, &d.Volume
	}
	var last *marketdata.Trade
	for _, t := range trades {
		if t != nil && (last == nil || t.Timestamp.After(last.Timestamp)) {
			last = t
		}
	}
	if last != nil {
		day, regular, after := session(last.Timestamp)
		q.Price, q.Time, q.Extended = &last.Price, &last.Timestamp, !regular
		// ponytail: the daily bar is 15 minutes late, so until 16:15 the close of the day is not final.
		if d := s.DailyBar; d != nil {
			if barDay := d.Timestamp.In(newYork).Format(time.DateOnly); barDay < day || barDay == day && after {
				closed = d
			}
		}
	}
	if closed != nil && closed.Close != 0 {
		q.PrevClose = &closed.Close
		if q.Price != nil {
			change := *q.Price - closed.Close
			pct := change / closed.Close * 100
			q.Change, q.ChangePct = &change, &pct
		}
	}
	return q
}

// session tells the New York day of a trade, and if it was in regular hours (9:30-16:00) or after them.
// ponytail: early-close days (about three a year) count as regular until 16:00; use Alpaca's calendar if that matters.
func session(t time.Time) (day string, regular, after bool) {
	ny := t.In(newYork)
	minute := ny.Hour()*60 + ny.Minute()
	after = minute >= regularClose
	weekend := ny.Weekday() == time.Saturday || ny.Weekday() == time.Sunday
	return ny.Format(time.DateOnly), minute >= regularOpen && !after && !weekend, after
}

// News returns the `limit` most recent articles for the symbol.
func News(ctx context.Context, symbol string, limit int) ([]model.News, error) {
	ns, err := client.GetNews(marketdata.GetNewsRequest{
		Symbols:    []string{symbol},
		Sort:       marketdata.SortDesc,
		TotalLimit: limit,
	})
	if err != nil {
		return nil, err
	}
	out := make([]model.News, len(ns))
	for i, n := range ns {
		out[i] = model.News{Headline: n.Headline, Summary: n.Summary, URL: n.URL, CreatedAt: n.CreatedAt}
	}
	return out, nil
}

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}
