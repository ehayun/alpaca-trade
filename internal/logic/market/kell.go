package market

import (
	"math"
	"sort"

	"alpaca-app/internal/model"
)

// The price cycle of Oliver Kell ("Victory in Stock Trading"), with the rules of the backtest of 30/12/26
// (docs/kell-indicator.md). A buy holds until a wedge drop; the marks of a buy do not repeat while it holds.
const (
	kellBelow     = 5    // wedge pop: closes below EMA 20 before the close above EMA 10 and 20
	kellCrossback = 15   // EMA crossback: candles after the wedge pop in which a touch of EMA 10 counts
	kellBase      = 8    // base n' break: candles of the base, all closes above EMA 20
	kellBaseRange = 0.15 // and the high of the base at most this much above its low
	kellATRs      = 2.0  // extension: the close this many ATR (14) above EMA 10
)

// KellExit is the EMA of the wedge drop: 10 on 4 hours, 20 on daily and weekly candles (the best of the backtest).
func KellExit(h4 bool) int {
	if h4 {
		return 10
	}
	return 20
}

// KellMarks finds the signals in the candles. weak(i) tells if the market is weak at candle i; it marks the buys.
// MACD (12, 26, 9) filters them: while the MACD line is above its signal line (histogram above 0) there is no WD,
// and while it is below (histogram below 0) there is no buy.
func KellMarks(c []model.Candle, exit int, weak func(i int) bool) []model.KellMark {
	_, _, h := MACD(c, MACDFast, MACDSlow, MACDSignal)
	return kellMarks(c, exit, weak, Values(h, len(c)))
}

func kellMarks(c []model.Candle, exit int, weak func(i int) bool, hist []float64) []model.KellMark {
	n := len(c)
	rising := func(i int) bool { return hist[i] > 0 } // false with NaN
	falling := func(i int) bool { return hist[i] < 0 }
	e10, e20 := Values(EMA(c, 10), n), Values(EMA(c, 20), n)
	stop := e20
	if exit == 10 {
		stop = e10
	}
	atr := rma(trueRange(c), 14)
	out := []model.KellMark{}
	mark := func(i int, kind string, buy bool) {
		out = append(out, model.KellMark{Time: c[i].Time, Kind: kind, Weak: buy && weak(i)})
	}
	held, used := false, map[string]bool{}
	pop, ext, extended := -1, 0, false
	buy := func(i int, kind string) bool {
		if falling(i) || used[kind] {
			return false
		}
		mark(i, kind, true)
		used[kind], held = true, true
		return true
	}
	for i := kellBase; i < n; i++ {
		if math.IsNaN(e20[i-kellBase]) {
			continue
		}
		b := c[i]
		if held && b.Close < stop[i] && !rising(i) {
			mark(i, "WD", false)
			held, used, ext, extended = false, map[string]bool{}, 0, false
		}
		if held {
			x := !math.IsNaN(atr[i]) && b.Close > e10[i]+kellATRs*atr[i]
			if x && !extended {
				ext++
				mark(i, "EX"+string(rune('0'+min(ext, 9))), false)
			}
			extended = x
		}
		below := true
		for j := i - kellBelow; j < i; j++ {
			below = below && c[j].Close < e20[j]
		}
		if below && b.Close > e10[i] && b.Close > e20[i] {
			if buy(i, "WP") {
				pop = i
			}
			continue
		}
		if pop >= 0 && (c[i-1].Close <= e20[i-1] || i-1-pop > kellCrossback) {
			pop = -1
		}
		if p := i - 1; pop >= 0 && p > pop && c[p].Low <= e10[p] && b.High > c[p].High {
			if buy(i, "CB") {
				pop = -1
			}
		}
		hi, lo, above := 0.0, math.Inf(1), true
		for j := i - kellBase; j < i; j++ {
			hi, lo, above = max(hi, c[j].High), min(lo, c[j].Low), above && c[j].Close > e20[j]
		}
		if above && hi/lo-1 <= kellBaseRange && b.Close > hi {
			buy(i, "BB")
		}
	}
	return out
}

// KellWeak tells if the market is weak at candle i of all: QQQ (daily candles) closed below its EMA 20 on the day of
// the candle; on 4 hours the day before, which has closed, and on a weekly chart the last day of the week.
func KellWeak(all, qqq []model.Candle, h4, weekly bool) func(i int) bool {
	qe := Values(EMA(qqq, 20), len(qqq))
	below := func(day string, strict bool) bool { // QQQ at the last day up to day
		k := sort.Search(len(qqq), func(j int) bool {
			if strict {
				return qqq[j].Time >= day
			}
			return qqq[j].Time > day
		}) - 1
		return k >= 0 && !math.IsNaN(qe[k]) && qqq[k].Close < qe[k]
	}
	return func(i int) bool {
		switch {
		case h4:
			return below(all[i].Time[:10], true)
		case weekly && i+1 < len(all):
			return below(all[i+1].Time, true)
		default:
			return below(all[i].Time, false)
		}
	}
}

// kellIndicator is the indicator from day `from` on, over all the candles.
func kellIndicator(all, qqq []model.Candle, from string, h4, weekly bool) *model.Kell {
	marks := []model.KellMark{}
	for _, m := range KellMarks(all, KellExit(h4), KellWeak(all, qqq, h4, weekly)) {
		if m.Time >= from {
			marks = append(marks, m)
		}
	}
	return &model.Kell{EMA10: since(EMA(all, 10), from), EMA20: since(EMA(all, 20), from), Marks: marks}
}
