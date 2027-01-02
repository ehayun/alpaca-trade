package scanner

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"alpaca-app/internal/logic/trade"
)

// Plan holds the times of the automatic scans, relative to the trading day.
type Plan struct {
	First      time.Duration // from the open to the first scan
	Every      time.Duration // from one scan to the next, until the close, the close included
	AfterClose time.Duration // from the close to the last scan, the only one on a closed daily candle
}

// Times returns the scans of one trading day, oldest first.
func (p Plan) Times(open, close time.Time) []time.Time {
	var out []time.Time
	for t := open.Add(p.First); p.Every > 0 && !t.After(close); t = t.Add(p.Every) {
		out = append(out, t)
	}
	return append(out, close.Add(p.AfterClose))
}

// due tells if one of the times is after `last` and not after `now`.
func due(times []time.Time, last, now time.Time) bool {
	for _, t := range times {
		if t.After(last) && !t.After(now) {
			return true
		}
	}
	return false
}

// tick is how often the schedule looks at the clock. It compares wall clock times and does not sleep until the
// next scan: a Mac that slept runs a missed scan once, when it wakes up.
const tick = 30 * time.Second

// Schedule starts the automatic strategy scans of each trading day, until ctx ends.
func Schedule(ctx context.Context, plan Plan, opts Options) {
	opts.Auto = true
	var day string
	var times []time.Time
	last := time.Now().Round(0) // Round drops the monotonic clock, which stops while a Mac sleeps
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		now := time.Now().Round(0)
		if today := trade.Day(now); today != day {
			open, close, ok, err := trade.Session(ctx, now)
			if err != nil {
				g.Log().Errorf(ctx, "scan schedule, market calendar: %+v", err)
				continue // `last` stays, so a scan that is due in the meantime is not lost
			}
			day, times = today, nil
			if ok {
				times = plan.Times(open, close)
			}
		}
		if due(times, last, now) {
			if !waitForScan(ctx) { // after the daily scan of the same time, or a run of the repeated scan
				return
			}
			Start(opts)
		}
		last = now
	}
}
