package market

import (
	"testing"
	"time"

	"alpaca-app/internal/model"
)

// path makes daily candles that walk in straight lines through the points, `steps` candles a leg, each with a
// range of 0.2 around its close.
func path(steps int, points ...float64) []model.Candle {
	var closes []float64
	for i := 1; i < len(points); i++ {
		for s := range steps {
			closes = append(closes, points[i-1]+(points[i]-points[i-1])*float64(s)/float64(steps))
		}
	}
	closes = append(closes, points[len(points)-1])
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	out := make([]model.Candle, len(closes))
	for i, c := range closes {
		out[i] = model.Candle{Time: day.AddDate(0, 0, i).Format(time.DateOnly), Open: c, High: c + 0.1, Low: c - 0.1, Close: c}
	}
	return out
}

func TestWave3(t *testing.T) {
	// 100 -> 120 (wave 1) -> 110 (half back, wave 2), then up through 120.
	c := path(10, 110, 105, 100, 120, 110, 125)
	w := Wave3(c)
	if len(w) != 1 {
		t.Fatalf("setups: %+v", w)
	}
	s := w[0]
	if s.Points[0].Value != 99.9 || s.Points[1].Value != 120.1 || s.Points[2].Value != 109.9 {
		t.Errorf("points %+v", s.Points)
	}
	if s.From != c[40+pivotBars].Time {
		t.Errorf("from %s, want the candle %d after the low of wave 2", s.From, pivotBars)
	}
	if s.Crossed == "" || s.End != "" || s.Failed {
		t.Errorf("crossed %q end %q failed %v", s.Crossed, s.End, s.Failed)
	}
	if want := 109.9 + 1.618*20.2; s.Targets[1] < want-1e-9 || s.Targets[1] > want+1e-9 {
		t.Errorf("T2 %v, want %v", s.Targets[1], want)
	}

	// The same, then a close below the low of wave 2: the setup fails.
	if w := Wave3(path(10, 110, 105, 100, 120, 110, 110.1, 105)); len(w) != 1 || !w[0].Failed || w[0].Crossed != "" {
		t.Errorf("reset: %+v", w)
	}
	// Wave 2 gives back too much (90%): no setup.
	if w := Wave3(path(10, 110, 105, 100, 120, 102, 125)); len(w) != 0 {
		t.Errorf("deep wave 2: %+v", w)
	}
	// Wave 2 gives back too little (20%): no setup.
	if w := Wave3(path(10, 110, 105, 100, 120, 116, 125)); len(w) != 0 {
		t.Errorf("shallow wave 2: %+v", w)
	}
}

func TestWave5(t *testing.T) {
	// 0=100, 1=120, 2=110, 3=145 (longer than wave 1), 4=135 (above 1, 29% of wave 3 back), then up through 145.
	c := path(10, 110, 105, 100, 120, 110, 145, 135, 150)
	var five []model.Wave3
	for _, w := range Wave3(c) {
		if w.Wave == 5 {
			five = append(five, w)
		}
	}
	if len(five) != 1 || len(five[0].Points) != 5 || five[0].Trigger != 145.1 || five[0].Reset != 120.1 || five[0].Crossed == "" {
		t.Fatalf("wave 5: %+v", five)
	}
	// Wave 4 below the high of wave 1: no wave 5.
	for _, w := range Wave3(path(10, 110, 105, 100, 120, 110, 145, 118, 150)) {
		if w.Wave == 5 {
			t.Errorf("wave 4 into wave 1: %+v", w)
		}
	}
}

func TestWaveAfter(t *testing.T) {
	// Wave 4 (112) below the high of wave 1 (120): no setup for wave 5, but the wave 3 setup keeps 3 and 4.
	ws := Wave3(path(10, 110, 105, 100, 120, 110, 145, 112, 150, 140))
	if len(ws) == 0 || len(ws[0].After) != 2 || ws[0].After[0].Value != 145.1 || ws[0].After[1].Value != 111.9 {
		t.Fatalf("after: %+v", ws)
	}
	// A valid wave 4, then wave 5 crosses 3 and turns: the wave 5 setup keeps 5.
	for _, w := range Wave3(path(10, 110, 105, 100, 120, 110, 145, 135, 160, 150)) {
		if w.Wave == 5 && (len(w.After) != 1 || w.After[0].Value != 160.1) {
			t.Errorf("wave 5 after: %+v", w)
		}
	}
}
