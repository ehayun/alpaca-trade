package scanner

import (
	"math"
	"time"

	"alpaca-app/internal/logic/market"
	"alpaca-app/internal/model"
)

// The trend scan (docs/trend-scan.md): the trend of the weekly and of the daily candles first. When both go up, a
// looser buy of the strategy; when both go down, the exits of the strategy for held stocks.

// closedCandles leaves out the last candle while it is open: the daily candle of openDay, or a 4-hour candle
// before its end.
func closedCandles(c []model.Candle, h4 bool, openDay string, now time.Time) []model.Candle {
	n := len(c)
	if n == 0 {
		return c
	}
	if h4 && market.H4Open(c[n-1].Time, now.Add(-dataDelay)) || !h4 && c[n-1].Time == openDay {
		return c[:n-1]
	}
	return c
}

const (
	weekEMA  = 30 // weekly trend: the close against this EMA of weekly closes
	weekBack = 4  // and the EMA against its value this many weeks before
	// trendBars is how many candles back a trigger counts, the last candle included.
	trendBars    = 5
	trendQuality = 2 // the lowest quality of a buy
)

// Trends.
const (
	trendUp   = "up"
	trendDown = "down"
	trendNone = "none"
)

// weeks makes weekly candles of daily candles; a week starts on Monday. The last week can be partial.
func weeks(c []model.Candle) []model.Candle {
	var out []model.Candle
	key := ""
	for _, d := range c {
		t, err := time.Parse(time.DateOnly, d.Time[:10])
		if err != nil {
			continue
		}
		y, w := t.ISOWeek()
		if k := time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, w*7).Format(time.DateOnly); k != key {
			key = k
			out = append(out, d)
			continue
		}
		last := &out[len(out)-1]
		last.High, last.Low, last.Close, last.Volume = max(last.High, d.High), min(last.Low, d.Low), d.Close, last.Volume+d.Volume
	}
	return out
}

// weeklyTrend: up when the last weekly close is above EMA 30 and the EMA is above its value 4 weeks before; down
// for the mirror.
func weeklyTrend(daily []model.Candle) string {
	w := weeks(daily)
	n := len(w)
	ema := market.Values(market.EMA(w, weekEMA), n)
	if n <= weekBack || math.IsNaN(ema[n-1-weekBack]) {
		return trendNone
	}
	now, before, close := ema[n-1], ema[n-1-weekBack], w[n-1].Close
	switch {
	case close > now && now > before:
		return trendUp
	case close < now && now < before:
		return trendDown
	}
	return trendNone
}

// dailyTrend: up when the close is above the top of the cloud and SMA 200 rises (blue); down when the close is
// below the bottom of the cloud and SMA 200 does not rise (red).
func dailyTrend(c []model.Candle) string {
	n := len(c)
	sma := market.Values(market.SMA(c, market.SMAPeriod), n)
	top, bottom := market.CloudEdges(c)
	if n < 2 || math.IsNaN(sma[n-2]) || len(top) == 0 {
		return trendNone
	}
	up, close := sma[n-1] > sma[n-2], c[n-1].Close
	switch {
	case close > tail(top, n)(n-1) && up:
		return trendUp
	case close < tail(bottom, n)(n-1) && !up:
		return trendDown
	}
	return trendNone
}

// trendTrigger finds the newest trigger of the strategy (see Strategy) in the last trendBars candles: a price cross
// of SMA 200, or else a cloud break. It returns the kind (model.TriggerCross or model.TriggerCloud) and the candle.
func trendTrigger(c []model.Candle) (kind, day string) {
	n := len(c)
	sma := market.Values(market.SMA(c, market.SMAPeriod), n)
	top, bottom := market.CloudEdges(c)
	cloud, cloudBottom := tail(top, n), tail(bottom, n)
	for i := n - 1; i >= max(1, n-trendBars); i-- {
		if math.IsNaN(sma[i-1]) || i-1 < n-len(top) {
			break
		}
		b, prev := c[i], c[i-1]
		jump := relVolume(c[:i+1], volumeDays) > maxRelVolume && strong(c[:i+1])
		switch {
		case prev.Low <= sma[i-1] && (b.Low > sma[i] || jump && b.Close > sma[i]):
			return model.TriggerCross, b.Time
		case prev.Low <= cloud(i-1) && prev.High >= cloudBottom(i-1) && b.Low > cloud(i):
			return model.TriggerCloud, b.Time
		}
	}
	return "", ""
}

// trendSignal sets the signal of a match from the closed daily candles c.
//   - Both trends up: a buy when a trigger came in the last trendBars candles, MACD is above its signal line (the
//     histogram does not need to grow), the close is above the top of the cloud, and the quality is at least
//     trendQuality.
//   - Both trends down: an exit of a held stock when an exit rule of the strategy holds.
func trendSignal(m *model.ScanMatch, c []model.Candle, held bool) {
	n := len(c)
	st, ok := Strategy(c)
	if !ok {
		return
	}
	m.Trend = &model.Trend{Weekly: weeklyTrend(c), Daily: dailyTrend(c)}
	switch {
	case m.Trend.Weekly == trendDown && m.Trend.Daily == trendDown:
		if held && (st.Exit || st.Weak) {
			m.Signal, m.Held = model.SignalExit, true
		}
		return
	case m.Trend.Weekly != trendUp || m.Trend.Daily != trendUp:
		return
	}
	kind, day := trendTrigger(c)
	_, _, h := market.MACD(c, market.MACDFast, market.MACDSlow, market.MACDSignal)
	top, _ := market.CloudEdges(c)
	if kind == "" || !(market.Values(h, n)[n-1] > 0) || c[n-1].Close <= tail(top, n)(n-1) {
		return
	}
	if q := Quality(c); q.Score >= trendQuality {
		m.Signal, m.Quality = model.SignalBuy, q
		m.Trend.Trigger, m.Trend.Day = kind, dayOf(day)
	}
}
