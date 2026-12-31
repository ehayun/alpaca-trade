package scanner

import (
	"testing"
	"time"

	"alpaca-app/internal/model"
)

// trendDays are trading days from Monday 2024-01-01, with a close that moves step a day.
func trendDays(n int, step float64) []model.Candle {
	var out []model.Candle
	c := 100.0
	for d := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC); len(out) < n; d = d.AddDate(0, 0, 1) {
		if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
			continue
		}
		c += step
		out = append(out, model.Candle{Time: d.Format(time.DateOnly), Open: c - step, High: c + 0.5, Low: c - 0.5, Close: c, Volume: 1000})
	}
	return out
}

func TestWeeks(t *testing.T) {
	w := weeks(trendDays(7, 1)) // Monday to Friday, then Monday and Tuesday
	if len(w) != 2 || w[0].Time != "2024-01-01" || w[0].Close != 105 || w[0].High != 105.5 || w[0].Low != 100.5 || w[0].Volume != 5000 || w[1].Close != 107 {
		t.Errorf("weeks %+v", w)
	}
}

func TestTrends(t *testing.T) {
	up, down := trendDays(400, 0.2), trendDays(400, -0.1)
	if weeklyTrend(up) != trendUp || dailyTrend(up) != trendUp {
		t.Errorf("rise: %s %s", weeklyTrend(up), dailyTrend(up))
	}
	if weeklyTrend(down) != trendDown || dailyTrend(down) != trendDown {
		t.Errorf("fall: %s %s", weeklyTrend(down), dailyTrend(down))
	}
	// A steady rise has no trigger: it never touches SMA 200 or the cloud.
	if k, _ := trendTrigger(up); k != "" {
		t.Errorf("trigger %s", k)
	}
	// Flat, then a jump over SMA 200 and the cloud on the candle before the last: a price cross.
	c := trendDays(300, 0)
	c = append(c, model.Candle{Time: "2025-02-24", Open: 100, High: 106, Low: 104, Close: 105, Volume: 1000},
		model.Candle{Time: "2025-02-25", Open: 105, High: 107, Low: 105, Close: 106, Volume: 1000})
	if k, d := trendTrigger(c); k != model.TriggerCross || d != "2025-02-24" {
		t.Errorf("cross: %s %s", k, d)
	}
}
