package market

import (
	"context"
	"sort"
	"time"

	"alpaca-app/internal/model"
)

// Candles of 1 hour and of 15 minutes (docs/timeframes-activity-scan-plan.md). They start again at the open of each
// trading day, as on TradingView, so the last hour of a day is 15:30 to 16:00. The hours come from the 30-minute
// bars of the store (h4.go); the 15-minute bars come from Alpaca on each request and are not stored.
// The candles of 4 hours are one series over the days (sessions.go).

// The intraday frames, in minutes.
const (
	M15 = 15
	H1  = 60
	H4  = 240
)

const (
	m15Warmup = 10 // calendar days before the chart range: more than 200 candles for EMA 200
	// M15MaxDays is the longest range of the 15-minute chart, in calendar days: about 60 trading days.
	M15MaxDays = 90
	// M15ScanDays is the history of a 15-minute scan, in calendar days: about 20 trading days, 500 candles.
	M15ScanDays = 30
)

// FrameOf is the length in minutes of intraday candles (M15, H1 or H4), by the smallest step between the last
// ones; 0 for daily or weekly candles.
// ponytail: one intraday candle alone counts as H4.
func FrameOf(c []model.Candle) int {
	if !IsH4(c) {
		return 0
	}
	step := H4
	for i := max(1, len(c)-30); i < len(c); i++ {
		a, errA := time.Parse(h4Time, c[i-1].Time)
		b, errB := time.Parse(h4Time, c[i].Time)
		if errA == nil && errB == nil && b.After(a) {
			step = min(step, int(b.Sub(a)/time.Minute))
		}
	}
	switch {
	case step <= M15:
		return M15
	case step <= H1:
		return H1
	}
	return H4
}

// sessionOf is the regular session that has t; ok is false outside the regular session.
func sessionOf(t time.Time) (Session, bool) {
	days := sessions()
	i := sort.Search(len(days), func(i int) bool { return days[i].Close.After(t) })
	if i == len(days) || t.Before(days[i].Open) {
		return Session{}, false
	}
	return days[i].Session, true
}

func minutes(frame int) time.Duration { return time.Duration(frame) * time.Minute }

// slot is the time of the candle of frame minutes of a trade. Outside regular hours it is as h4Slot: the last
// candle of the day after the close, and the first one of the next trading day in the night and before the open.
func slot(frame int, t time.Time) string {
	if frame == H4 {
		return h4Slot(t)
	}
	if _, ok := halfOf(t); !ok {
		s := halfStart(halfNear(t))
		if s.Before(t) {
			s = s.Add(halfHour - time.Minute) // after the close: in the last half-hour of the day
		}
		t = s
	}
	d, ok := sessionOf(t)
	if !ok {
		return t.UTC().Format(h4Time)
	}
	return d.Open.Add(t.Sub(d.Open) / minutes(frame) * minutes(frame)).UTC().Format(h4Time)
}

// FrameOpen tells if the candle of frame minutes that starts at start is still open at now.
func FrameOpen(frame int, start string, now time.Time) bool {
	if frame == H4 {
		return H4Open(start, now)
	}
	t, err := time.Parse(h4Time, start)
	if err != nil {
		return false
	}
	d, ok := sessionOf(t)
	if !ok {
		return false
	}
	end := t.Add(minutes(frame))
	if d.Close.Before(end) {
		end = d.Close
	}
	return now.Before(end)
}

// nextSlot is the time of the candle after the one at start.
func nextSlot(frame int, start string) string {
	if frame == H4 {
		return nextH4(start)
	}
	t, _ := time.Parse(h4Time, start)
	next := t.Add(minutes(frame))
	if _, ok := sessionOf(next); !ok {
		days := sessions()
		i := sort.Search(len(days), func(i int) bool { return days[i].Open.After(t) })
		if i < len(days) {
			next = days[i].Open
		}
	}
	return next.UTC().Format(h4Time)
}

// toFrame joins bars of the regular session, oldest first, into candles of frame minutes. The bars are of 30
// minutes for H1 and H4, and of 15 minutes for M15.
func toFrame(frame int, bars []model.Candle) []model.Candle {
	if frame == H4 {
		return toH4(bars)
	}
	var out []model.Candle
	for _, b := range bars {
		t, err := time.Parse(h4Time, b.Time)
		if err != nil {
			continue
		}
		if _, ok := halfOf(t); !ok {
			continue
		}
		if k := slot(frame, t); len(out) == 0 || out[len(out)-1].Time != k {
			out = append(out, model.Candle{Time: k, Open: b.Open, High: b.High, Low: b.Low})
		}
		c := &out[len(out)-1]
		c.High, c.Low, c.Close = max(c.High, b.High), min(c.Low, b.Low), b.Close
		c.Volume += b.Volume
	}
	return out
}

// M15Candles gets the 15-minute candles of the regular session of the last `days` calendar days from Alpaca, at the
// pace of a scan. Symbols without data are missing from the map.
func M15Candles(ctx context.Context, symbols []string, days int) (map[string][]model.Candle, error) {
	start, end := Range(time.Now(), days)
	got, err := intradayFetch(h4Paced, symbols, start, end, M15)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]model.Candle, len(got))
	for s, bars := range got {
		if c := toFrame(M15, bars); len(c) > 0 {
			out[s] = c
		}
	}
	return out, ctx.Err()
}

// FrameEnds returns the times at which candles of frame minutes end in the session from open to close, oldest first;
// frame 0 is the daily candle, which ends at the close. The last candle of a day can be shorter.
func FrameEnds(frame int, open, close time.Time) []time.Time {
	var out []time.Time
	for e := open.Add(halfHour); frame == H4 && !e.After(close); e = e.Add(halfHour) {
		if n, ok := halfOf(e.Add(-time.Minute)); ok && h4End(h4Of(n)).Equal(e) {
			out = append(out, e)
		}
	}
	if frame == H4 || frame == 0 {
		if frame == 0 {
			out = append(out, close)
		}
		return out
	}
	for e := open.Add(minutes(frame)); e.Before(close); e = e.Add(minutes(frame)) {
		out = append(out, e)
	}
	return append(out, close)
}
