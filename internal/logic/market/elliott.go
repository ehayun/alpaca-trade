package market

import (
	"math"

	"alpaca-app/internal/model"
)

// Waves 1 and 2 of Elliott, and the start of wave 3 (docs/elliott-wave3.md). Up moves only.
const (
	pivotBars  = 6    // a pivot is the highest high (lowest low) of this many candles on each side
	pivotATRs  = 0.45 // a swing smaller than this part of ATR 14 is left out
	wave2Least = 0.382
	wave2Most  = 0.786
)

// Wave3Targets are the parts of wave 1 that T1, T2 and T3 add to the low of wave 2.
var Wave3Targets = [3]float64{1, 1.618, 2.618}

type pivot struct {
	i    int
	px   float64
	high bool
}

// Wave3 finds every setup of waves 1 and 2, as it was known on each candle: a pivot shows only pivotBars candles
// after it, so a setup starts on the candle that confirms the low of wave 2.
//   - Wave 1: a pivot low (0) and the next pivot high (1). Wave 2: the next pivot low (2), above 0, that gives back
//     38.2% to 78.6% of wave 1.
//   - Wave 3 starts on the first close above 1 (Crossed).
//   - A setup ends on a close below 2 (Reset), or when the next pivot shows or 2 is replaced by a lower low.
func Wave3(c []model.Candle) []model.Wave3 {
	n := len(c)
	atr := rma(trueRange(c), ATRPeriod)
	var piv []pivot
	out := []model.Wave3{}
	active := -1 // the index in out of the setup that holds
	for k := 2 * pivotBars; k < n; k++ {
		changed := addPivot(c, &piv, k-pivotBars, atr)
		if changed && active >= 0 {
			out[active].End, active = c[k].Time, -1
		}
		if m := len(piv); changed && m >= 3 && !piv[m-1].high && piv[m-2].high && !piv[m-3].high {
			p0, p1, p2 := piv[m-3], piv[m-2], piv[m-1]
			back := (p1.px - p2.px) / (p1.px - p0.px)
			if p2.px > p0.px && back >= wave2Least && back <= wave2Most {
				w := model.Wave3{
					Points: []model.Point{{Time: c[p0.i].Time, Value: p0.px}, {Time: c[p1.i].Time, Value: p1.px}, {Time: c[p2.i].Time, Value: p2.px}},
					From:   c[k].Time, Trigger: p1.px, Reset: p2.px,
				}
				for j, t := range Wave3Targets {
					w.Targets[j] = p2.px + t*(p1.px-p0.px)
				}
				out, active = append(out, w), len(out)
			}
		}
		if active < 0 {
			continue
		}
		w := &out[active]
		switch {
		case c[k].Close < w.Reset:
			w.End, w.Failed, active = c[k].Time, true, -1
		case w.Crossed == "" && c[k].Close > w.Trigger:
			w.Crossed = c[k].Time
		}
	}
	return out
}

// addPivot adds candle j to the pivots when it is one; true when the list changed. A pivot of the same side as
// the last one replaces it when it goes further. A pivot of the other side needs a swing of pivotATRs.
func addPivot(c []model.Candle, piv *[]pivot, j int, atr []float64) bool {
	hi, lo := true, true
	for d := 1; d <= pivotBars; d++ {
		hi = hi && c[j].High > c[j-d].High && c[j].High >= c[j+d].High
		lo = lo && c[j].Low < c[j-d].Low && c[j].Low <= c[j+d].Low
	}
	if hi == lo || math.IsNaN(atr[j]) {
		return false // none, or both: not clear
	}
	p := pivot{i: j, px: c[j].Low, high: hi}
	if hi {
		p.px = c[j].High
	}
	m := len(*piv)
	switch {
	case m == 0:
	case (*piv)[m-1].high == p.high:
		if last := (*piv)[m-1]; p.high && p.px <= last.px || !p.high && p.px >= last.px {
			return false
		}
		(*piv)[m-1] = p
		return true
	case math.Abs(p.px-(*piv)[m-1].px) < pivotATRs*atr[j]:
		return false
	}
	*piv = append(*piv, p)
	return true
}
