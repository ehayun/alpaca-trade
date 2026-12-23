package engine

import (
	"math"

	"alpaca-app/internal/logic/market"
	"alpaca-app/internal/model"
)

// A sleeve finds entries on closed daily candles. The shadow book (shadow.go) fills them and runs their exits.
// The rules are fixed, so validation (validation.go) tests them and fits nothing.
type sleeve struct {
	Name    string
	Title   string   // Hebrew name for the page
	Regimes []string // the regimes it trades in; in any other regime it gets no weight
	entries func(data map[string][]model.Candle, pairs [][2]string) []entry
}

// entry is a plan made on the close of candle Index of Symbol (or of both legs of a pair).
type entry struct {
	Sleeve string
	Symbol string         // for a pair: the first leg
	Other  string         // for a pair: the second leg, traded the other way
	Long   bool           // the side of Symbol
	Index  int            // the signal candle, in c
	c, o   []model.Candle // the candles of Symbol and of Other, on the same days for a pair
	Limit  bool           // a limit order at the signal close for the next candle (maker); false = a market order at the next open
	Stop   float64
	Hold   int                        // the most candles to hold
	exit   func(j int) (bool, string) // a rule exit on the close of candle j
}

var sleeves = []sleeve{
	{Name: "A", Title: "פריצה אחרי דחיסת תנודתיות", Regimes: []string{QuietTrend, VolExpansion}, entries: compressionBreakout},
	{Name: "B", Title: "זוגות", Regimes: []string{MeanRevertChop, QuietTrend}, entries: pairsReversion},
	{Name: "D", Title: "המשך אחרי אירוע", Regimes: []string{QuietTrend, VolExpansion}, entries: postCatalyst},
}

// compressionBreakout (sleeve A): the Bollinger width was at its lowest of 120 candles within the last 5,
// and the close breaks the highest high of the 20 candles before. Long only. Stop 2 ATR below; exit on a
// close below the low of the 10 candles before, or after 30 candles.
func compressionBreakout(data map[string][]model.Candle, _ [][2]string) []entry {
	var out []entry
	for s, c := range data {
		if len(c) < 140 {
			continue
		}
		bbw := market.BBWidth(c, 20, 2)
		_, high20 := market.Donchian(c, 20)
		low10, _ := market.Donchian(c, 10)
		atr := atrSeries(c, 14)
		for i := 125; i < len(c); i++ {
			if !(c[i].Close > high20[i]) || !squeezed(bbw, i, 120, 5) || math.IsNaN(atr[i]) {
				continue
			}
			out = append(out, entry{Sleeve: "A", Symbol: s, Long: true, Index: i, c: c, Limit: true, Stop: c[i].Close - 2*atr[i], Hold: 30,
				exit: func(j int) (bool, string) { return c[j].Close < low10[j], "שפל 10 נרות" }})
		}
	}
	return out
}

// squeezed tells if the lowest of v over the last `window` values is one of the last `recent` values.
func squeezed(v []float64, i, window, recent int) bool {
	low, at := math.Inf(1), -1
	for k := i - window + 1; k <= i; k++ {
		if v[k] < low {
			low, at = v[k], k
		}
	}
	return at > i-recent
}

// postCatalyst (sleeve D): a gap of 4% or more at the open, with the volume of the day at least twice its
// average of 20 days, and a close in the half of the range on the side of the gap: the next days go on the same
// way. Long after a gap up, short after a gap down. Stop 1.5 ATR; exit after 20 candles.
// ponytail: the catalyst is the gap and the volume; Alpaca has no earnings calendar, so news is not checked.
func postCatalyst(data map[string][]model.Candle, _ [][2]string) []entry {
	var out []entry
	for s, c := range data {
		atr := atrSeries(c, 14)
		for i := 21; i < len(c); i++ {
			x, prev := c[i], c[i-1]
			gap := x.Open/prev.Close - 1
			if math.Abs(gap) < 0.04 || math.IsNaN(atr[i]) || float64(x.Volume) < 2*avgVol(c, i, 20) || x.High == x.Low {
				continue
			}
			pos := (x.Close - x.Low) / (x.High - x.Low)
			long := gap > 0
			if long && pos < 0.5 || !long && pos > 0.5 {
				continue
			}
			stop := x.Close - 1.5*atr[i]
			if !long {
				stop = x.Close + 1.5*atr[i]
			}
			out = append(out, entry{Sleeve: "D", Symbol: s, Long: long, Index: i, c: c, Limit: true, Stop: stop, Hold: 20,
				exit: func(int) (bool, string) { return false, "" }})
		}
	}
	return out
}

func avgVol(c []model.Candle, i, n int) float64 {
	sum := 0.0
	for _, x := range c[i-n : i] {
		sum += float64(x.Volume)
	}
	return sum / float64(n)
}

// pairsReversion (sleeve B): the log ratio of two stocks of one sector against its average of 60 candles.
// At z >= 2 the first leg is sold and the second bought, at z <= -2 the other way; exit when |z| <= 0.5, stop at
// |z| >= 3.5, at most 20 candles. Both legs are market orders at the next open, so they open together.
func pairsReversion(data map[string][]model.Candle, pairs [][2]string) []entry {
	var out []entry
	for _, pr := range pairs {
		a, b := aligned(data[pr[0]], data[pr[1]])
		if len(a) < 80 {
			continue
		}
		z := pairZ(a, b, 60)
		atr := atrSeries(a, 14)
		for i := 61; i < len(a); i++ {
			if math.IsNaN(z[i]) || math.Abs(z[i]) < 2 || math.Abs(z[i-1]) >= 2 || math.IsNaN(atr[i]) {
				continue
			}
			sign := math.Copysign(1, z[i])
			out = append(out, entry{Sleeve: "B", Symbol: pr[0], Other: pr[1], Long: z[i] < 0, Index: i, c: a, o: b, Stop: math.NaN(), Hold: 20,
				exit: func(j int) (bool, string) {
					switch {
					case z[j]*sign <= 0.5:
						return true, "חזרה לממוצע"
					case z[j]*sign >= 3.5:
						return true, "סטופ z"
					}
					return false, ""
				}})
		}
	}
	return out
}

// aligned keeps the days that both series have, in order.
func aligned(a, b []model.Candle) ([]model.Candle, []model.Candle) {
	at := make(map[string]int, len(b))
	for i, x := range b {
		at[x.Time] = i
	}
	var oa, ob []model.Candle
	for _, x := range a {
		if j, ok := at[x.Time]; ok {
			oa, ob = append(oa, x), append(ob, b[j])
		}
	}
	return oa, ob
}

func pairZ(a, b []model.Candle, n int) []float64 {
	r := make([]float64, len(a))
	for i := range a {
		r[i] = math.Log(a[i].Close / b[i].Close)
	}
	out := make([]float64, len(a))
	for i := range out {
		out[i] = math.NaN()
		if i < n-1 {
			continue
		}
		var sum, sq float64
		for _, v := range r[i-n+1 : i+1] {
			sum, sq = sum+v, sq+v*v
		}
		mean := sum / float64(n)
		if sd := math.Sqrt(max(sq/float64(n)-mean*mean, 0)); sd > 0 {
			out[i] = (r[i] - mean) / sd
		}
	}
	return out
}

// atrSeries is Wilder's ATR of each candle, NaN before it has `period` true ranges.
func atrSeries(c []model.Candle, period int) []float64 {
	out := make([]float64, len(c))
	atr := 0.0
	for i := range c {
		out[i] = math.NaN()
		if i == 0 {
			continue
		}
		tr := max(c[i].High, c[i-1].Close) - min(c[i].Low, c[i-1].Close)
		switch {
		case i < period:
			atr += tr
		case i == period:
			atr = (atr + tr) / float64(period)
			out[i] = atr
		default:
			atr = (atr*float64(period-1) + tr) / float64(period)
			out[i] = atr
		}
	}
	return out
}
