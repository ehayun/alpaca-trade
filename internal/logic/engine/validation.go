package engine

import (
	"math"
	"sort"
)

// split is one fold of the purged walk-forward, as indexes into the sorted list of days.
// Test is [TestStart, TestEnd). Train is the days before TrainEnd: TestStart minus the embargo, and a train trade
// must also exit before TrainEnd (purge), so no train trade overlaps the test or the days just before it.
type split struct{ TrainEnd, TestStart, TestEnd int }

// walkForward cuts n days into folds+1 equal blocks; fold k tests block k and trains on what is before it.
// The first block is train only.
func walkForward(n, folds, embargo int) []split {
	if folds < 1 || n < folds+1 {
		return nil
	}
	block := n / (folds + 1)
	out := make([]split, 0, folds)
	for k := 1; k <= folds; k++ {
		s := split{TestStart: k * block, TestEnd: (k + 1) * block}
		if k == folds {
			s.TestEnd = n
		}
		s.TrainEnd = max(s.TestStart-embargo, 0)
		out = append(out, s)
	}
	return out
}

// Fold is the result of one fold, for the page.
type Fold struct {
	From      string  `json:"from"`
	To        string  `json:"to"`
	TrainN    int     `json:"trainN"`
	TrainMean float64 `json:"trainMean"` // percent a trade, purged
	TestN     int     `json:"testN"`
	TestMean  float64 `json:"testMean"`
}

// Validation is the out-of-sample result of one sleeve.
type Validation struct {
	Folds    []Fold  `json:"folds"`
	N        int     `json:"n"`        // out-of-sample trades, all the folds
	Mean     float64 `json:"mean"`     // percent a trade, after costs
	LowerPct float64 `json:"lowerPct"` // lower bound of the mean, 95%
	WinPct   float64 `json:"winPct"`
	Kelly    float64 `json:"kelly"`  // full Kelly of the lower bound, a share of the capital
	Passed   bool    `json:"passed"` // enough trades, mean above 0, at least half of the folds above 0
	oos      []position
}

// validate runs the purged walk-forward on the closed trades of one sleeve. The rules are fixed, so a fold fits
// nothing: the train mean is shown to compare with the test mean, and only the test trades count.
func validate(trades []position, days []string, p Params) Validation {
	at := make(map[string]int, len(days))
	for i, d := range days {
		at[d] = i
	}
	v := Validation{Folds: []Fold{}}
	good := 0
	for _, s := range walkForward(len(days), p.Folds, p.Embargo) {
		var train, test []float64
		for _, t := range trades {
			if t.Open {
				continue
			}
			in, out := at[t.EntryDay], at[t.ExitDay]
			switch {
			case out < s.TrainEnd:
				train = append(train, t.ReturnPct)
			case in >= s.TestStart && in < s.TestEnd:
				test = append(test, t.ReturnPct)
				v.oos = append(v.oos, t)
			}
		}
		f := Fold{From: days[s.TestStart], To: days[s.TestEnd-1], TrainN: len(train), TrainMean: mean(train), TestN: len(test), TestMean: mean(test)}
		if f.TestN > 0 && f.TestMean > 0 {
			good++
		}
		v.Folds = append(v.Folds, f)
	}
	r := make([]float64, len(v.oos))
	wins := 0
	for i, t := range v.oos {
		r[i] = t.ReturnPct
		if t.ReturnPct > 0 {
			wins++
		}
	}
	v.N, v.Mean = len(r), mean(r)
	if v.N == 0 {
		return v
	}
	sd := stdev(r)
	v.LowerPct = v.Mean - 1.96*sd/math.Sqrt(float64(v.N))
	v.WinPct = 100 * float64(wins) / float64(v.N)
	if sd > 0 && v.LowerPct > 0 { // Kelly of a return: mean / variance, with returns as shares
		v.Kelly = (v.LowerPct / 100) / math.Pow(sd/100, 2)
	}
	v.Passed = v.N >= p.MinTrade && v.Mean > 0 && 2*good >= len(v.Folds)
	return v
}

func mean(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := 0.0
	for _, x := range v {
		s += x
	}
	return s / float64(len(v))
}

func stdev(v []float64) float64 {
	if len(v) < 2 {
		return 0
	}
	m, s := mean(v), 0.0
	for _, x := range v {
		s += (x - m) * (x - m)
	}
	return math.Sqrt(s / float64(len(v)-1))
}

// sortedDays is the sorted list of the days in set.
func sortedDays(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for d := range set {
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}
