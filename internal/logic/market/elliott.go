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
	wave4Least = 0.236 // wave 4 gives back this part of wave 3, or more
	wave4Most  = 0.5
)

// Wave3Targets are the parts of wave 1 that T1, T2 and T3 add to the low of wave 2, and Wave5Targets to the low of
// wave 4.
var (
	Wave3Targets = [3]float64{1, 1.618, 2.618}
	Wave5Targets = [3]float64{0.618, 1, 1.618}
)

type pivot struct {
	i    int
	px   float64
	high bool
}

// Wave3 finds every setup for wave 3 or wave 5, as it was known on each candle: a pivot shows only pivotBars
// candles after it, so a setup starts on the candle that confirms its last pivot (2 or 4).
//   - Wave 1: a pivot low (0) and the next pivot high (1). Wave 2: the next pivot low (2), above 0, that gives back
//     38.2% to 78.6% of wave 1. Wave 3 starts on the first close above 1 (Crossed); the reset is 2.
//   - Wave 3: the next pivot high (3), above 1 and longer than wave 1. Wave 4: the next pivot low (4), above 1, that
//     gives back 23.6% to 50% of wave 3. Wave 5 starts on the first close above 3; the reset is 1.
//   - A setup ends on a close below its reset (Failed), or when the next pivot shows or its last pivot is replaced.
func Wave3(c []model.Candle) []model.Wave3 {
	n := len(c)
	atr := rma(trueRange(c), ATRPeriod)
	var piv []pivot
	out := []model.Wave3{}
	active := -1                    // the index in out of the setup that holds
	type follow struct{ w, at int } // a crossed setup out[w] whose last pivot is piv[at]
	var follows []follow
	for k := 2 * pivotBars; k < n; k++ {
		changed := addPivot(c, &piv, k-pivotBars, atr)
		if changed && active >= 0 {
			if w := out[active]; w.Crossed != "" {
				follows = append(follows, follow{active, len(piv) - 2})
			}
			out[active].End, active = c[k].Time, -1
		}
		if changed { // the pivots after a crossed setup: 3 and 4 after wave 3, 5 after wave 5
			kept := follows[:0]
			for _, f := range follows {
				w := &out[f.w]
				need := 2
				if w.Wave == 5 {
					need = 1
				}
				w.After = nil
				for _, p := range piv[f.at+1 : min(len(piv), f.at+1+need)] {
					w.After = append(w.After, model.Point{Time: c[p.i].Time, Value: p.px})
				}
				if len(piv) <= f.at+need+1 { // the last of them can still move
					kept = append(kept, f)
				}
			}
			follows = kept
		}
		if w, ok := setup(c, piv); changed && ok {
			w.From = c[k].Time
			out, active = append(out, w), len(out)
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

// setup is the setup that the last pivots make, when they make one: wave 5 before wave 3.
func setup(c []model.Candle, piv []pivot) (w model.Wave3, ok bool) {
	m := len(piv)
	if m < 3 || piv[m-1].high {
		return w, false
	}
	points := func(ps []pivot) []model.Point {
		out := make([]model.Point, len(ps))
		for i, p := range ps {
			out[i] = model.Point{Time: c[p.i].Time, Value: p.px}
		}
		return out
	}
	wave2 := func(p0, p1, p2 pivot) bool {
		back := (p1.px - p2.px) / (p1.px - p0.px)
		return p2.px > p0.px && back >= wave2Least && back <= wave2Most
	}
	if m >= 5 {
		p0, p1, p2, p3, p4 := piv[m-5], piv[m-4], piv[m-3], piv[m-2], piv[m-1]
		back := (p3.px - p4.px) / (p3.px - p2.px)
		if wave2(p0, p1, p2) && p3.px > p1.px && p3.px-p2.px > p1.px-p0.px && p4.px > p1.px && back >= wave4Least && back <= wave4Most {
			w = model.Wave3{Wave: 5, Points: points(piv[m-5:]), Trigger: p3.px, Reset: p1.px}
			for j, t := range Wave5Targets {
				w.Targets[j] = p4.px + t*(p1.px-p0.px)
			}
			return w, true
		}
	}
	p0, p1, p2 := piv[m-3], piv[m-2], piv[m-1]
	if !wave2(p0, p1, p2) {
		return w, false
	}
	w = model.Wave3{Wave: 3, Points: points(piv[m-3:]), Trigger: p1.px, Reset: p2.px}
	for j, t := range Wave3Targets {
		w.Targets[j] = p2.px + t*(p1.px-p0.px)
	}
	return w, true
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
