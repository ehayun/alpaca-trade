package outcomes

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"alpaca-app/internal/logic/trade"
)

// after is the time from the close to the update: the last automatic scan is 20 minutes after the close, and the
// data is 16 minutes late.
const after = 30 * time.Minute

// Keep updates the check points once on each trading day, `after` the close, until ctx ends. When the app starts
// after that time, it updates at once, so a day that the app missed is done late.
func Keep(ctx context.Context, cfg Config, get Candles) {
	done, retry := "", time.Time{}
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		now := time.Now()
		if day := trade.Day(now); day != done && now.After(retry) {
			_, close, ok, err := trade.Session(ctx, now)
			switch {
			case err != nil:
				g.Log().Errorf(ctx, "scan outcomes, market calendar: %+v", err)
			case !ok:
				done = day // no trading today
			case now.After(close.Add(after)):
				if n, err := Update(ctx, cfg, get, day); err != nil {
					g.Log().Errorf(ctx, "scan outcomes: %+v", err)
					retry = now.Add(15 * time.Minute) // do not ask Alpaca every minute
				} else {
					done = day
					g.Log().Infof(ctx, "scan outcomes: %d check points", n)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
