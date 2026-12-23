package engine

import (
	"fmt"
	"math"
	"time"

	"alpaca-app/internal/logic/market"
	"alpaca-app/internal/model"
)

// Regimes of the market. Each sleeve trades only in the regimes it is made for.
const (
	QuietTrend     = "QUIET_TREND"
	VolExpansion   = "VOL_EXPANSION"
	MeanRevertChop = "MEAN_REVERT_CHOP"
	MacroEventRisk = "MACRO_EVENT_RISK"
)

// Telemetry are the numbers of one radar run, from closed daily candles.
type Telemetry struct {
	SPY        float64 `json:"spy"`
	SPYDayPct  float64 `json:"spyDayPct"`  // change of the last day
	VolRatio   float64 `json:"volRatio"`   // realized volatility of 10 days / of 60 days, SPY
	Vol60      float64 `json:"vol60"`      // realized volatility of 60 days, yearly, in percent
	ADX        float64 `json:"adx"`        // ADX 14 of SPY
	QQQTrend   bool    `json:"qqqTrend"`   // QQQ above its SMA 50
	SPYTrend   bool    `json:"spyTrend"`   // SPY above its SMA 50
	VIXY5dPct  float64 `json:"vixy5dPct"`  // change of VIXY in 5 days
	BreadthPct float64 `json:"breadthPct"` // share of the universe above its SMA 50
}

// Regime is the state file of the radar, state/regime_state.json in the plan.
type Regime struct {
	Regime      string    `json:"regime"`    // the regime the engine uses
	Raw         string    `json:"raw"`       // what the last run saw
	Candidate   string    `json:"candidate"` // a new regime, not yet seen Ticks runs in a row
	Count       int       `json:"count"`     // runs in a row of the candidate
	At          time.Time `json:"at"`
	SPYAt       float64   `json:"spyAt"` // the price of SPY at the run, for the spike check
	Telemetry   Telemetry `json:"telemetry"`
	Invalidated []string  `json:"invalidated"` // what would end the regime
}

// telemetry needs 70 closed daily candles of SPY, QQQ and VIXY; universe gives the breadth.
func telemetry(spy, qqq, vixy []model.Candle, universe map[string][]model.Candle) (t Telemetry, ok bool) {
	if len(spy) < 70 || len(qqq) < 60 || len(vixy) < 6 {
		return t, false
	}
	n := len(spy)
	t.SPY = spy[n-1].Close
	t.SPYDayPct = 100 * (spy[n-1].Close/spy[n-2].Close - 1)
	v10, v60 := realizedVol(spy, 10), realizedVol(spy, 60)
	t.Vol60 = 100 * v60
	if v60 > 0 {
		t.VolRatio = v10 / v60
	}
	t.ADX = market.ADX(spy, 14)[n-1]
	t.SPYTrend, t.QQQTrend = aboveSMA(spy, 50), aboveSMA(qqq, 50)
	t.VIXY5dPct = 100 * (vixy[len(vixy)-1].Close/vixy[len(vixy)-6].Close - 1)
	above, all := 0, 0
	for _, c := range universe {
		if len(c) >= 50 {
			all++
			if aboveSMA(c, 50) {
				above++
			}
		}
	}
	if all > 0 {
		t.BreadthPct = 100 * float64(above) / float64(all)
	}
	return t, !math.IsNaN(t.ADX)
}

func aboveSMA(c []model.Candle, n int) bool {
	s := market.SMA(c, n)
	return len(s) > 0 && c[len(c)-1].Close > s[len(s)-1].Value
}

// realizedVol is the yearly standard deviation of the log returns of the last n candles.
func realizedVol(c []model.Candle, n int) float64 {
	if len(c) <= n {
		return 0
	}
	var sum, sq float64
	for i := len(c) - n; i < len(c); i++ {
		r := math.Log(c[i].Close / c[i-1].Close)
		sum, sq = sum+r, sq+r*r
	}
	mean := sum / float64(n)
	return math.Sqrt(max(sq/float64(n)-mean*mean, 0) * 252)
}

// classify gives the regime of the numbers. The checks go from the most dangerous regime to the calmest.
func classify(t Telemetry, p Params) string {
	switch {
	case t.VIXY5dPct >= p.VixJumpPct || math.Abs(t.SPYDayPct) >= p.ShockPct:
		return MacroEventRisk
	case t.VolRatio >= p.VolRatio:
		return VolExpansion
	case t.ADX >= p.TrendADX && t.VolRatio < 1.1:
		return QuietTrend
	}
	return MeanRevertChop
}

// invalidation tells what ends each regime, with the numbers of the limits.
func invalidation(regime string, p Params) []string {
	macro := fmt.Sprintf("VIXY עולה %.0f%% ב-5 ימים או SPY זז %.1f%% ביום", p.VixJumpPct, p.ShockPct)
	switch regime {
	case QuietTrend:
		return []string{macro, fmt.Sprintf("יחס התנודתיות 10/60 מעל %.2f", p.VolRatio), fmt.Sprintf("ADX של SPY מתחת ל-%.0f", p.TrendADX)}
	case VolExpansion:
		return []string{macro, fmt.Sprintf("יחס התנודתיות 10/60 יורד מתחת ל-%.2f", p.VolRatio)}
	case MeanRevertChop:
		return []string{macro, fmt.Sprintf("יחס התנודתיות 10/60 מעל %.2f", p.VolRatio), fmt.Sprintf("ADX של SPY מעל %.0f עם תנודתיות נמוכה", p.TrendADX)}
	}
	return []string{fmt.Sprintf("VIXY מתחת ל-%.0f%% ב-5 ימים ו-SPY פחות מ-%.1f%% ביום, %d הרצות ברצף", p.VixJumpPct, p.ShockPct, p.Ticks)}
}

// step is the hysteresis, outside of any model: a new regime counts only after p.Ticks runs in a row.
// The first run of all takes the regime at once.
func step(prev Regime, raw string, t Telemetry, p Params, now time.Time) Regime {
	r := Regime{Regime: prev.Regime, Raw: raw, At: now, SPYAt: t.SPY, Telemetry: t}
	switch {
	case prev.Regime == "":
		r.Regime = raw
	case raw == prev.Regime:
	case raw == prev.Candidate:
		r.Candidate, r.Count = raw, prev.Count+1
	default:
		r.Candidate, r.Count = raw, 1
	}
	if r.Candidate != "" && r.Count >= p.Ticks {
		r.Regime, r.Candidate, r.Count = r.Candidate, "", 0
	}
	r.Invalidated = invalidation(r.Regime, p)
	return r
}

// spike tells if SPY moved more than p.SpikePct since the last run, so the radar runs before its time.
func spike(prev Regime, spyNow float64, p Params) bool {
	return prev.SPYAt > 0 && spyNow > 0 && math.Abs(100*(spyNow/prev.SPYAt-1)) >= p.SpikePct
}
