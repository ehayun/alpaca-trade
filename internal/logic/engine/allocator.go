package engine

import (
	"math"
	"slices"
)

// Sleeve is the state of one sleeve, weights.json in the plan and a row on the page.
type Sleeve struct {
	Name       string     `json:"name"`
	Title      string     `json:"title"`
	Regimes    []string   `json:"regimes"`
	Validation Validation `json:"validation"`
	LiveN      int        `json:"liveN"`    // closed shadow trades since the engine started
	LiveMean   float64    `json:"liveMean"` // percent a trade
	Health     float64    `json:"health"`   // live mean / out-of-sample mean; 1 until there are minLive trades
	Weight     float64    `json:"weight"`   // share of the equity
	Risk       float64    `json:"risk"`     // risk of one trade, share of the equity
	Why        string     `json:"why"`      // why the weight is 0, or what cut it
	Open       []Shadow   `json:"open"`     // open positions of the shadow book
	Fills      fillStats  `json:"fills"`    // of the live shadow book
}

// Shadow is a position of the live shadow book, for the page.
type Shadow struct {
	Symbol    string  `json:"symbol"`
	Other     string  `json:"other,omitempty"`
	Long      bool    `json:"long"`
	EntryDay  string  `json:"entryDay"`
	Entry     float64 `json:"entry"`
	ReturnPct float64 `json:"returnPct"`
}

// minLive is how many live shadow trades the health ratio needs; before that the sleeve has the health of its
// validation.
const minLive = 10

// health is the live expectancy health ratio: the live mean of the shadow book against the out-of-sample mean.
func health(liveN int, liveMean float64, v Validation) float64 {
	switch {
	case v.Mean <= 0:
		return 0
	case liveN < minLive:
		return 1
	}
	return math.Max(0, math.Min(liveMean/v.Mean, 2))
}

// allocate gives each sleeve its weight. The smallest limit wins:
//   - 0 when the validation failed, the regime is not one of the sleeve, or the health is below HealthMin
//   - KellyFraction of the Kelly of the lower bound, times the health (at most 1), at most SleeveMax
//   - two sleeves whose daily results correlate above CorrHaircut both get 1/(1+correlation) of their weight
//   - the sum is at most 1: no leverage
//
// The risk of one trade goes from RiskMin at the health limit to RiskMax at a health of 1.
func allocate(list []Sleeve, regime string, p Params) {
	for i := range list {
		s := &list[i]
		s.Weight, s.Risk, s.Why = 0, 0, ""
		switch {
		case !s.Validation.Passed:
			s.Why = "לא עבר את הבדיקה על העבר"
		case !slices.Contains(s.Regimes, regime):
			s.Why = "לא מתאים למצב השוק"
		case s.Health < p.HealthMin:
			s.Why = "בריאות נמוכה"
		case s.Validation.Kelly <= 0:
			s.Why = "הגבול התחתון של התוחלת לא מעל 0"
		default:
			s.Weight = math.Min(p.KellyFraction*s.Validation.Kelly*math.Min(s.Health, 1), p.SleeveMax)
			if s.Weight == p.SleeveMax {
				s.Why = "תקרה לאסטרטגיה"
			}
			span := math.Max(1-p.HealthMin, 1e-9)
			s.Risk = p.RiskMin + (p.RiskMax-p.RiskMin)*math.Min(math.Max((s.Health-p.HealthMin)/span, 0), 1)
		}
	}
	for i := range list {
		for j := i + 1; j < len(list); j++ {
			if list[i].Weight == 0 || list[j].Weight == 0 {
				continue
			}
			if r := correlation(list[i].Validation.oos, list[j].Validation.oos); r > p.CorrHaircut {
				list[i].Weight /= 1 + r
				list[j].Weight /= 1 + r
				list[i].Why, list[j].Why = "קיצוץ מתאם", "קיצוץ מתאם"
			}
		}
	}
	sum := 0.0
	for _, s := range list {
		sum += s.Weight
	}
	if sum > 1 {
		for i := range list {
			list[i].Weight /= sum
		}
	}
}

// correlation of the daily results (the sum of the returns of the trades that ended that day) of two sleeves,
// on the days where one of them has a result. 0 with fewer than 10 such days.
func correlation(a, b []position) float64 {
	da, db := byExitDay(a), byExitDay(b)
	days := map[string]bool{}
	for d := range da {
		days[d] = true
	}
	for d := range db {
		days[d] = true
	}
	if len(days) < 10 {
		return 0
	}
	x, y := make([]float64, 0, len(days)), make([]float64, 0, len(days))
	for d := range days {
		x, y = append(x, da[d]), append(y, db[d])
	}
	mx, my := mean(x), mean(y)
	var sxy, sxx, syy float64
	for i := range x {
		sxy += (x[i] - mx) * (y[i] - my)
		sxx += (x[i] - mx) * (x[i] - mx)
		syy += (y[i] - my) * (y[i] - my)
	}
	if sxx == 0 || syy == 0 {
		return 0
	}
	return sxy / math.Sqrt(sxx*syy)
}

func byExitDay(list []position) map[string]float64 {
	out := map[string]float64{}
	for _, t := range list {
		out[t.ExitDay] += t.ReturnPct
	}
	return out
}
