package scanner

import (
	"strings"
	"time"

	"alpaca-app/internal/model"
)

// combinedSuffix ends the candle of a combined scan. The candle is the day, so all runs of a day share one list,
// one history file, and the same ratings (docs/combined-scan-plan.md).
// ponytail: the kind of the scan is in the candle, so the ratings and the outcomes need no field of their own.
const combinedSuffix = "-combined"

// CombinedCandle is the candle of a combined scan whose newest daily candle is newest.
func CombinedCandle(newest string) string { return dayOf(newest) + combinedSuffix }

// IsCombined tells if a candle is the candle of a combined scan.
func IsCombined(candle string) bool { return strings.HasSuffix(candle, combinedSuffix) }

// combine keeps the daily signal of m only when the 4-hour candles c give the same signal (a buy of either kind,
// or an exit), and adds the kind of the 4-hour buy.
func combine(m *model.ScanMatch, c []model.Candle, held bool) {
	var m4 model.ScanMatch
	if st, ok := Strategy(c); ok {
		applyState(&m4, st, held)
	}
	if m4.Signal != m.Signal {
		m.Signal = ""
		return
	}
	m.H4Cross, m.H4BreakDay = m4.PriceCross, dayOf(m4.BreakDay)
}

// mergeDay adds the stocks that an earlier run of the same day found and this run did not, marked Gone, and gives
// each stock the time of the run that found it first.
// ponytail: a stock whose candles failed in this run also shows as Gone; one more field when that is a problem.
func mergeDay(resultFile, candle string, matches []model.ScanMatch, now time.Time) []model.ScanMatch {
	earlier := map[string]model.ScanMatch{}
	if prev, err := Load(resultFile); err == nil && prev != nil && prev.Candle == candle {
		for _, m := range prev.Matches {
			earlier[m.Symbol] = m
		}
	}
	for i := range matches {
		matches[i].FoundAt = &now
		if e, ok := earlier[matches[i].Symbol]; ok && e.FoundAt != nil {
			matches[i].FoundAt = e.FoundAt
		}
		delete(earlier, matches[i].Symbol)
	}
	for _, e := range earlier {
		e.Gone = true
		matches = append(matches, e)
	}
	return matches
}
