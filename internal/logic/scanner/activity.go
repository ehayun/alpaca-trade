package scanner

import (
	"cmp"
	"slices"

	"alpaca-app/internal/model"
)

// The active-trading scan (docs/timeframes-activity-scan-plan.md): the stocks with the most dollar volume over the
// last activityDays closed daily candles. Manual only; no signal of a strategy.
const (
	activityDays = 20
	activityTop  = 30 // rows in the result
)

// activityMatch gives the averages of the last activityDays of the closed daily candles c; ok is false with fewer.
func activityMatch(symbol string, c []model.Candle) (model.ScanMatch, bool) {
	if len(c) < activityDays {
		return model.ScanMatch{}, false
	}
	var a model.Activity
	for _, x := range c[len(c)-activityDays:] {
		a.Dollars += x.Close * float64(x.Volume)
		a.Shares += float64(x.Volume)
		if x.Close > 0 {
			a.Range += (x.High - x.Low) / x.Close
		}
	}
	a.Dollars, a.Shares, a.Range = a.Dollars/activityDays, a.Shares/activityDays, a.Range/activityDays*100
	return model.ScanMatch{Symbol: symbol, Close: c[len(c)-1].Close, Signal: model.SignalBuy, AvgVolume: a.Dollars, Activity: &a}, true
}

// topActivity keeps the activityTop matches with the most dollar volume, the most first.
func topActivity(matches []model.ScanMatch) []model.ScanMatch {
	slices.SortFunc(matches, func(a, b model.ScanMatch) int { return cmp.Compare(b.Activity.Dollars, a.Activity.Dollars) })
	return matches[:min(activityTop, len(matches))]
}
