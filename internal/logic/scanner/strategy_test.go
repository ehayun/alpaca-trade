package scanner

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"alpaca-app/internal/model"
)

// path makes daily candles from closes; high and low are 1 from the close.
func path(closes []float64) []model.Candle {
	out := make([]model.Candle, len(closes))
	for i, v := range closes {
		day := time.Date(2025, 1, 1+i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
		out[i] = model.Candle{Time: day, High: v + 1, Low: v - 1, Close: v}
	}
	return out
}

// signals runs the strategy on each day and lists the days with a signal.
func signals(candles []model.Candle) (out []string) {
	for n := 1; n <= len(candles); n++ {
		s, _ := Strategy(candles[:n])
		if s.Buy {
			out = append(out, fmt.Sprintf("buy %d", n-1))
		}
		if s.Exit {
			out = append(out, fmt.Sprintf("exit %d", n-1))
		}
	}
	return out
}

func TestStrategy(t *testing.T) {
	// A fall of 260 days (SMA 200 is red from candle 200 on), then a rise that gets faster, then a crash.
	rise := func(red int) []model.Candle {
		closes := []float64{}
		for i := range 200 + red {
			closes = append(closes, 200-float64(i)*0.1)
		}
		last := closes[len(closes)-1]
		for i := range 30 { // jumps over the closes that leave the SMA window, so SMA 200 turns blue at once
			closes = append(closes, last+60+float64(i*i)*0.1)
		}
		return path(append(closes, 50, 50))
	}

	c := rise(60)
	got := signals(c)
	if fmt.Sprint(got) != "[buy 260 exit 290]" {
		t.Fatalf("red for 60 days: got %v", got)
	}
	if s, _ := Strategy(c[:261]); s.ArmDay != c[260].Time || s.Weak {
		t.Errorf("buy day: %+v", s)
	}
	if s, _ := Strategy(c); s.Exit || !s.Weak { // the day after the exit: no new signal, but the rule still holds
		t.Errorf("day after the exit: %+v", s)
	}

	// The red run is counted from the first color (candle 200): 13 days do not arm, 14 do.
	if s, _ := Strategy(rise(13)[:214]); !s.Buy || s.ArmDay != "" { // only the price cross gives this buy
		t.Errorf("red for 13 days: %+v", s)
	}
	if got := signals(rise(14)); len(got) == 0 || got[0] != "buy 214" {
		t.Errorf("red for 14 days: got %v", got)
	}
	if _, ok := Strategy(c[:201]); ok {
		t.Error("201 candles: want ok=false")
	}
}

// The price crosses a red SMA 200, which is the second way to buy and to exit.
func TestStrategyPriceCross(t *testing.T) {
	closes := []float64{}
	for i := range 300 { // a slow fall, so SMA 200 is red and about 10 above the price
		closes = append(closes, 200-float64(i)*0.1)
	}
	c := path(append(closes, 185, 186, 187)) // SMA 200 is near 180: the price jumps over it on candle 300
	if got := signals(c); fmt.Sprint(got) != "[buy 300]" {
		t.Fatalf("cross up: got %v", got)
	}
	s, _ := Strategy(c[:301])
	if s.ArmDay != "" || s.Weak { // not the color rule, and red alone does not ask to exit
		t.Errorf("buy day: %+v", s)
	}

	touch := slices.Clone(c[:301])
	touch[300].Low = 170 // the candle is on the line, not above it as a whole
	if got := signals(touch); len(got) != 0 {
		t.Errorf("the candle touches the line: got %v", got)
	}

	down := append(slices.Clone(c), model.Candle{Time: "2025-10-31", High: 171, Low: 169, Close: 170})
	if s, _ := Strategy(down); !s.Exit || !s.Weak {
		t.Errorf("cross down: %+v", s)
	}
}

// The price leaves the cloud upward below a red SMA 200, which is the third way to buy.
func TestStrategyCloudBreak(t *testing.T) {
	closes := []float64{}
	for i := range 300 { // a slow fall to 170: the cloud is at about 174 to 175, SMA 200 near 180
		closes = append(closes, 200-float64(i)*0.1)
	}
	c := path(append(closes, 174.5, 177)) // in the cloud, then above it as a whole
	if got := signals(c); fmt.Sprint(got) != "[buy 301]" {
		t.Fatalf("cloud break: got %v", got)
	}
	s, _ := Strategy(c)
	if s.BreakDay != c[301].Time || s.ArmDay != "" || s.Weak { // below SMA 200, but no exit on the day of the buy
		t.Errorf("buy day: %+v", s)
	}
	if got := signals(path(append(closes, 174.5, 177, 170))); fmt.Sprint(got) != "[buy 301 exit 302]" {
		t.Errorf("back below the cloud: got %v", got)
	}
	if got := signals(path(append(closes, 170, 177))); len(got) != 0 {
		t.Errorf("the candle before is below the cloud: got %v", got)
	}
	again := path(append(closes, 174.5, 177, 185, 188)) // then over SMA 200: a second buy without an exit between
	if got := signals(again); fmt.Sprint(got) != "[buy 301 buy 302]" {
		t.Errorf("second buy: got %v", got)
	}
	touch := slices.Clone(c)
	touch[301].Low = 174
	if got := signals(touch); len(got) != 0 {
		t.Errorf("the candle touches the cloud: got %v", got)
	}
}

// MACD can confirm a cloud break up to two candles after it, while the closes stay above the cloud.
func TestStrategyLateCloudBreak(t *testing.T) {
	base := []float64{}
	for i := range 300 { // a slow fall: the cloud is at about 172 to 174, SMA 200 near 180
		base = append(base, 200-float64(i)*0.1)
	}
	// Over the cloud, then back into it on candle 309, so MACD is below its signal line on the break, candle 310.
	base = append(base, 185, 190, 195, 198, 198, 195, 190, 185, 180, 175, 177.5)
	confirm := func(between ...float64) (StrategyState, []model.Candle) {
		c := path(append(append(slices.Clone(base), between...), 215))
		c[len(c)-1].Low = 178 // it touches SMA 200, so it is not a price cross
		s, _ := Strategy(c)
		return s, c
	}
	if s, _ := Strategy(path(base)); s.Buy {
		t.Fatalf("the day of the break: %+v", s)
	}
	for _, between := range [][]float64{{}, {177.5}} {
		if s, c := confirm(between...); !s.Buy || s.BreakDay != c[310].Time {
			t.Errorf("confirmed %d candles after the break: %+v", len(between)+1, s)
		}
	}
	if s, _ := confirm(177.5, 177.5); s.Buy {
		t.Errorf("three candles after the break is too late: %+v", s)
	}
	if s, _ := confirm(171); s.Buy {
		t.Errorf("a close below the cloud ends the break: %+v", s)
	}
}

func TestQuality(t *testing.T) {
	closes := []float64{}
	for i := range 300 { // a slow rise: every check but the volume holds
		closes = append(closes, 100+float64(i)*0.1)
	}
	c := path(closes)
	for i := range c {
		c[i].Volume = 100
	}
	with := func(change func(c []model.Candle, last *model.Candle)) model.Quality {
		x := slices.Clone(c)
		change(x, &x[len(x)-1])
		return *Quality(x)
	}
	for _, v := range []struct {
		name   string
		change func(c []model.Candle, last *model.Candle)
		want   model.Quality
	}{
		{"all", func(c []model.Candle, l *model.Candle) { l.Volume = 150 }, model.Quality{Score: 5, Trend: true, High: true, Early: true, Calm: true, Volume: true}},
		{"low volume", func(c []model.Candle, l *model.Candle) { l.Volume = 99 }, model.Quality{Score: 4, Trend: true, High: true, Early: true, Calm: true}},
		{"volume jump", func(c []model.Candle, l *model.Candle) { l.Volume = 201 }, model.Quality{Score: 4, Trend: true, High: true, Early: true, Calm: true}},
		{"far above the cloud", func(c []model.Candle, l *model.Candle) { l.Close, l.High = 140, 141 }, model.Quality{Score: 4, Trend: true, High: true, Calm: true, Volume: true}},
		{"an old high", func(c []model.Candle, l *model.Candle) { c[100].High = 200 }, model.Quality{Score: 4, Trend: true, Early: true, Calm: true, Volume: true}},
		{"below SMA 200", func(c []model.Candle, l *model.Candle) { l.Close, l.Low = 110, 109 }, model.Quality{Score: 4, High: true, Early: true, Calm: true, Volume: true}},
		{"wide days", func(c []model.Candle, l *model.Candle) {
			for i := len(c) - 14; i < len(c); i++ {
				c[i].Low -= 6
			}
		}, model.Quality{Score: 4, Trend: true, High: true, Early: true, Volume: true}},
	} {
		if got := with(v.change); got != v.want {
			t.Errorf("%s: got %+v, want %+v", v.name, got, v.want)
		}
	}
}

func TestRelVolume(t *testing.T) {
	c := make([]model.Candle, 22)
	for i := range c {
		c[i].Volume = 100
	}
	c[0].Volume, c[21].Volume = 9000, 460 // candle 0 is not in the average
	if got := relVolume(c, 20); got != 4.6 {
		t.Errorf("got %v, want 4.6", got)
	}
	if got := relVolume(make([]model.Candle, 22), 20); got != 0 {
		t.Errorf("no volume: got %v", got)
	}
}

func TestApplyState(t *testing.T) {
	for _, c := range []struct {
		name string
		s    StrategyState
		held bool
		want string
	}{
		{"buy", StrategyState{Buy: true}, false, model.SignalBuy},
		{"buy, already held", StrategyState{Buy: true, Weak: true}, true, model.SignalBuy},
		{"exit, not held", StrategyState{Exit: true, Weak: true}, false, model.SignalExit},
		{"held, the exit day was missed", StrategyState{Weak: true}, true, model.SignalExit},
		{"not held, no signal today", StrategyState{Weak: true}, false, ""},
	} {
		var m model.ScanMatch
		applyState(&m, c.s, c.held)
		if m.Signal != c.want || m.Held != (c.held && c.want == model.SignalExit) {
			t.Errorf("%s: %+v", c.name, m)
		}
	}
}

func TestAvgVolume(t *testing.T) {
	c := make([]model.Candle, 22)
	for i := range c {
		c[i] = model.Candle{Close: 2, Volume: 100}
	}
	c[0].Volume, c[1].Volume, c[21].Volume = 9000, 2100, 0 // the last candle just opened
	if got := avgVolume(c, false, false); got != 190 {     // candles 2 to 21
		t.Errorf("closed day: got %v", got)
	}
	if got := avgVolume(c, false, true); got != 400 { // candles 1 to 20
		t.Errorf("open day: got %v", got)
	}
	if got := avgVolume(c, true, false); got != 40 { // 4 weeks of 200 dollars, 5 days each
		t.Errorf("weekly: got %v", got)
	}
}

func TestPlanTimes(t *testing.T) {
	plan := Plan{First: 0, Every: 30 * time.Minute, AfterClose: 20 * time.Minute}
	at := func(h, m int) time.Time { return time.Date(2026, 12, 18, h, m, 0, 0, time.UTC) }
	for _, c := range []struct {
		close time.Time
		want  string
	}{
		{at(16, 0), "[09:30 10:00 10:30 11:00 11:30 12:00 12:30 13:00 13:30 14:00 14:30 15:00 15:30 16:00 16:20]"},
		{at(13, 0), "[09:30 10:00 10:30 11:00 11:30 12:00 12:30 13:00 13:20]"}, // short day
	} {
		var got []string
		for _, v := range plan.Times(at(9, 30), c.close) {
			got = append(got, v.Format("15:04"))
		}
		if fmt.Sprint(got) != c.want {
			t.Errorf("close %s: got %v, want %s", c.close.Format("15:04"), got, c.want)
		}
	}
	times := plan.Times(at(9, 30), at(16, 0))
	if !due(times, at(11, 29), at(11, 30)) || due(times, at(11, 30), at(11, 31)) || !due(times, at(12, 0), at(17, 0)) {
		t.Error("due: want once per time, and once after a sleep")
	}
}

func TestStats(t *testing.T) {
	file := t.TempDir() + "/stats.json"
	if all, err := LoadStats(file); err != nil || all == nil || len(all) != 0 {
		t.Fatalf("no file: %v, %v", all, err)
	}
	for i := range maxStats + 5 {
		saveStat(Options{Strategy: true, Auto: true, StatsFile: file}, model.ScanStat{Scanned: i, Result: model.ScanOK})
	}
	all, err := LoadStats(file)
	if err != nil || len(all) != maxStats || all[0].Scanned != maxStats+4 || all[0].Mode != "strategy" || !all[0].Auto || all[0].Errors == nil {
		t.Fatalf("got %d, %v, first %+v", len(all), err, all[0])
	}
	if len(StrategySymbols()) < 4000 {
		t.Error("strategy list is too short")
	}
}

// h4Times gives the candles the times of 4-hour candles, two for each day.
func h4Times(c []model.Candle) []model.Candle {
	for i := range c {
		day := time.Date(2025, 1, 1+i/2, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
		c[i].Time = day + []string{"T14:30", "T18:30"}[i%2]
	}
	return c
}

// On 4-hour candles SMA 200 must be red for 10 candles.
func TestStrategyH4(t *testing.T) {
	last := func(red int) StrategyState {
		closes := []float64{}
		for i := range 200 + red {
			closes = append(closes, 200-float64(i)*0.1)
		}
		s, _ := Strategy(h4Times(path(append(closes, closes[len(closes)-1]+60)))) // SMA 200 turns blue on this candle
		return s
	}
	if s := last(9); s.ArmDay != "" {
		t.Errorf("red for 9 candles: %+v", s)
	}
	if s := last(10); !s.Buy || s.ArmDay == "" {
		t.Errorf("red for 10 candles: %+v", s)
	}
}

func TestVolumeH4(t *testing.T) {
	c := h4Times(flat(50, 10))
	for i := range c {
		c[i].Volume = []uint64{300, 100}[i%2]
	}
	c[48].Volume, c[49].Volume = 9000, 200 // the last day
	if got := avgVolume(c, false, true); got != 4000 {
		t.Errorf("average daily volume without the open day: %v", got)
	}
	if got := relVolume(c, 20); got != 2 {
		t.Errorf("the last candle against the same hours: %v", got)
	}
	if got := avgVolume(c[:48], false, false); got != 4000 {
		t.Errorf("average daily volume: %v", got)
	}
}

// A wavy flat price, then a fast rise: the seven-indicator strategy buys once, on the first candle where all rules
// hold; the mirror sells short; a held stock exits below the Donchian low.
func TestTrendBot(t *testing.T) {
	var cl []float64
	for i := range 120 {
		cl = append(cl, 100+math.Sin(float64(i)))
	}
	rise := slices.Clone(cl)
	for range 15 {
		rise = append(rise, rise[len(rise)-1]*1.03)
	}
	signals := func(closes []float64, held bool) (out []string) {
		c := path(closes)
		for n := 110; n <= len(c); n++ {
			var m model.ScanMatch
			if TrendBot(&m, c[:n], DefaultBot, held) && m.Signal != "" {
				out = append(out, fmt.Sprintf("%d %s", n-1, m.Signal))
			}
		}
		return out
	}
	got := signals(rise, false)
	if len(got) != 1 || !strings.HasSuffix(got[0], " buy") {
		t.Errorf("rise: %v", got)
	}
	fall := slices.Clone(cl)
	for range 15 {
		fall = append(fall, fall[len(fall)-1]*0.97)
	}
	if got := signals(fall, false); len(got) != 1 || !strings.HasSuffix(got[0], " sell") {
		t.Errorf("fall: %v", got)
	}
	if got := signals(fall, true); len(got) == 0 || !strings.HasSuffix(got[0], " exit") {
		t.Errorf("held, fall: %v", got)
	}
}
