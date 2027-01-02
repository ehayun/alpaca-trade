package scanner

import (
	"math"
	"testing"

	"alpaca-app/internal/model"
)

func TestActivity(t *testing.T) {
	var c []model.Candle
	for i := range activityDays + 5 {
		v := uint64(100)
		if i < 5 {
			v = 1e6 // older than the 20 days: not counted
		}
		c = append(c, model.Candle{High: 11, Low: 9, Close: 10, Volume: v})
	}
	m, ok := activityMatch("AAA", c)
	if !ok || m.Activity.Dollars != 1000 || m.Activity.Shares != 100 || math.Abs(m.Activity.Range-20) > 1e-9 || m.AvgVolume != 1000 {
		t.Errorf("match: %+v %+v", m, m.Activity)
	}
	if _, ok := activityMatch("AAA", c[:activityDays-1]); ok {
		t.Error("too few days")
	}
	var matches []model.ScanMatch
	for i := range activityTop + 2 {
		matches = append(matches, model.ScanMatch{Activity: &model.Activity{Dollars: float64(i)}})
	}
	top := topActivity(matches)
	if len(top) != activityTop || top[0].Activity.Dollars != activityTop+1 {
		t.Errorf("top: %d, first %v", len(top), top[0].Activity.Dollars)
	}
}
