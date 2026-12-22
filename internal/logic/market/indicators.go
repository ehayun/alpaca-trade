package market

import (
	"math"

	"alpaca-app/internal/model"
)

// The indicators of the seven-indicator strategy, as TradingView computes them (ta.rsi, ta.dmi, ta.supertrend,
// ta.bbw, ta.mcginley). Each returns one value for each candle; NaN where there are too few candles before it.

// McGinley is the McGinley Dynamic of the closes: it starts with EMA(period), then
// MD = MD[1] + (close - MD[1]) / (period * (close / MD[1])^4).
func McGinley(candles []model.Candle, period int) []model.Point {
	start := EMA(candles, period)
	if len(start) == 0 {
		return nil
	}
	md := start[0].Value
	out := []model.Point{start[0]}
	for _, c := range candles[len(candles)-len(start)+1:] {
		md += (c.Close - md) / (float64(period) * math.Pow(c.Close/md, 4))
		out = append(out, model.Point{Time: c.Time, Value: md})
	}
	return out
}

// Values gives the points one value for each candle, NaN before the first point.
func Values(pts []model.Point, n int) []float64 {
	out := nans(n)
	for i, p := range pts {
		out[n-len(pts)+i] = p.Value
	}
	return out
}

func nans(n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = math.NaN()
	}
	return out
}

// rma is the moving average of Wilder (ta.rma): the simple average of the first period values that are not NaN,
// then smoothed with 1/period.
func rma(v []float64, period int) []float64 {
	out, sum, count := nans(len(v)), 0.0, 0
	for i, x := range v {
		switch {
		case math.IsNaN(x):
		case count < period:
			sum += x
			if count++; count == period {
				out[i] = sum / float64(period)
			}
		default:
			out[i] = (out[i-1]*float64(period-1) + x) / float64(period)
		}
	}
	return out
}

// trueRange of each candle; NaN for the first, which has no close before it (TradingView: high - low there,
// but ta.atr starts its average on the second candle as well).
func trueRange(candles []model.Candle) []float64 {
	out := nans(len(candles))
	for i := 1; i < len(candles); i++ {
		prev := candles[i-1].Close
		out[i] = max(candles[i].High, prev) - min(candles[i].Low, prev)
	}
	return out
}

// RSI of the closes.
func RSI(candles []model.Candle, period int) []float64 {
	up, down := nans(len(candles)), nans(len(candles))
	for i := 1; i < len(candles); i++ {
		d := candles[i].Close - candles[i-1].Close
		up[i], down[i] = max(d, 0), max(-d, 0)
	}
	u, d := rma(up, period), rma(down, period)
	out := nans(len(candles))
	for i := range out {
		if d[i] == 0 {
			out[i] = 100
		} else if !math.IsNaN(u[i]) {
			out[i] = 100 - 100/(1+u[i]/d[i])
		}
	}
	return out
}

// ADX with the same period for the directional lines and for its smoothing (ta.dmi(period, period)).
func ADX(candles []model.Candle, period int) []float64 {
	n := len(candles)
	plus, minus := nans(n), nans(n)
	for i := 1; i < n; i++ {
		up, down := candles[i].High-candles[i-1].High, candles[i-1].Low-candles[i].Low
		plus[i], minus[i] = 0, 0
		if up > down && up > 0 {
			plus[i] = up
		}
		if down > up && down > 0 {
			minus[i] = down
		}
	}
	tr, p, m := rma(trueRange(candles), period), rma(plus, period), rma(minus, period)
	dx := nans(n)
	for i := range dx {
		pi, mi := 100*p[i]/tr[i], 100*m[i]/tr[i]
		if pi+mi == 0 {
			dx[i] = 0
		} else if !math.IsNaN(pi + mi) {
			dx[i] = 100 * math.Abs(pi-mi) / (pi + mi)
		}
	}
	return rma(dx, period)
}

// Supertrend returns its line and whether the trend is up, as ta.supertrend(factor, period).
func Supertrend(candles []model.Candle, period int, factor float64) (line []float64, up []bool) {
	n := len(candles)
	atr := rma(trueRange(candles), period)
	line, up = nans(n), make([]bool, n)
	var upper, lower float64
	for i, c := range candles {
		if math.IsNaN(atr[i]) {
			continue
		}
		mid := (c.High + c.Low) / 2
		u, l := mid+factor*atr[i], mid-factor*atr[i]
		if i == 0 || math.IsNaN(atr[i-1]) { // the first value: TradingView starts in a down trend
			upper, lower, up[i], line[i] = u, l, false, u
			continue
		}
		prev := candles[i-1].Close
		if !(l > lower || prev < lower) {
			l = lower
		}
		if !(u < upper || prev > upper) {
			u = upper
		}
		if !up[i-1] {
			up[i] = c.Close > u
		} else {
			up[i] = c.Close >= l
		}
		upper, lower = u, l
		line[i] = u
		if up[i] {
			line[i] = l
		}
	}
	return line, up
}

// BBWidth is the width of the Bollinger bands in percent of their middle: (upper - lower) / middle * 100, with
// the population standard deviation, as ta.bbw.
func BBWidth(candles []model.Candle, period int, mult float64) []float64 {
	out := nans(len(candles))
	for end := period; end <= len(candles); end++ {
		sum, sq := 0.0, 0.0
		for _, c := range candles[end-period : end] {
			sum += c.Close
			sq += c.Close * c.Close
		}
		mean := sum / float64(period)
		sd := math.Sqrt(max(sq/float64(period)-mean*mean, 0))
		out[end-1] = 2 * mult * sd / mean * 100
	}
	return out
}

// SMAOf is the simple average of the last period values; NaN while one of them is NaN.
func SMAOf(v []float64, period int) []float64 {
	out := nans(len(v))
	for end := period; end <= len(v); end++ {
		sum := 0.0
		for _, x := range v[end-period : end] {
			sum += x
		}
		out[end-1] = sum / float64(period)
	}
	return out
}

// Donchian is the lowest low and the highest high of the period candles before each candle, the candle itself
// not included.
func Donchian(candles []model.Candle, period int) (low, high []float64) {
	low, high = nans(len(candles)), nans(len(candles))
	for i := period; i < len(candles); i++ {
		low[i], high[i] = math.Inf(1), math.Inf(-1)
		for _, c := range candles[i-period : i] {
			low[i], high[i] = min(low[i], c.Low), max(high[i], c.High)
		}
	}
	return low, high
}
