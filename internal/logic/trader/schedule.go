package trader

import (
	"context"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"alpaca-app/internal/logic/market"
	"alpaca-app/internal/logic/scanner"
	"alpaca-app/internal/logic/trade"
	"alpaca-app/internal/model"
)

const tick = 30 * time.Second

// Schedule runs the trader on each trading day, until ctx ends: the daily run at the open + cfg.AfterOpen, and the
// 4-hour run right after it. A run that was missed (the app was down) runs when the app is up again, before the close.
func Schedule(ctx context.Context, cfg Config, scan scanner.Options) {
	actx, err := trade.WithAccount(ctx, trade.AutoAccount)
	if err != nil {
		g.Log().Errorf(ctx, "trader: %+v", err)
		return
	}
	t := time.NewTicker(tick)
	defer t.Stop()
	var day string
	var open, close time.Time
	var ok bool
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		now := time.Now()
		if today := trade.Day(now); today != day {
			if open, close, ok, err = trade.Session(ctx, now); err != nil {
				g.Log().Errorf(ctx, "trader, market calendar: %+v", err)
				continue
			}
			day = today
		}
		// only in the session: a market order after the close would wait for the next open, with an old signal
		if !ok || now.Before(open.Add(cfg.AfterOpen)) || !now.Before(close) {
			continue
		}
		st := loadState(cfg)
		if st.H4 == day {
			continue
		}
		for _, run := range []string{Daily, H4} {
			if (run == Daily && st.Daily == day) || (run == H4 && st.H4 == day) {
				continue
			}
			entries := Run(actx, cfg, scan, run, day, close)
			if err := appendLog(cfg, entries); err != nil {
				g.Log().Errorf(ctx, "trader log: %+v", err)
			}
			if ctx.Err() != nil {
				return
			}
			if run == Daily {
				st.Daily = day
			} else {
				st.H4 = day
			}
			if err := saveState(cfg, st); err != nil {
				g.Log().Errorf(ctx, "trader state: %+v", err)
			}
		}
	}
}

// Run scans and sends the orders of one run, and returns its log: a line about the run, then a line for each signal.
func Run(ctx context.Context, cfg Config, scan scanner.Options, run, day string, close time.Time) []Entry {
	head := Entry{Time: time.Now(), Run: run}
	if run == H4 && !market.CalendarReady() {
		head.Note = msgNoCalendar
		return []Entry{head}
	}
	s, err := runScan(ctx, scan, run)
	if err != nil {
		head.Note = "הסריקה נכשלה: " + err.Error()
		return []Entry{head}
	}
	if err := saveScan(cfg, day, run, s); err != nil {
		g.Log().Errorf(ctx, "trader, save the scan: %+v", err)
	}
	entries := send(ctx, cfg, run, day, s.Matches, close)
	sent := 0
	for _, e := range entries {
		if e.OrderID != "" {
			sent++
		}
	}
	head.Note = fmt.Sprintf("נסרקו %d מניות, נר %s, %d איתותים, %d פקודות נשלחו", s.Scanned, s.Candle, len(s.Matches), sent)
	return append([]Entry{head}, entries...)
}

// runScan waits for a scan of the page, then runs the scan of the trader and waits for its result.
func runScan(ctx context.Context, opts scanner.Options, run string) (model.ScanStatus, error) {
	got := make(chan model.ScanStatus, 1)
	opts.H4, opts.ClosedOnly, opts.Combined = run == H4, run == H4, false
	opts.Test, opts.Account, opts.AsOf = true, trade.AutoAccount, ""
	opts.Done = func(s model.ScanStatus) { got <- s }
	for {
		if _, ok := scanner.TryStart(opts); ok {
			break
		}
		select {
		case <-ctx.Done():
			return model.ScanStatus{}, ctx.Err()
		case <-time.After(5 * time.Second): // a scan of the page runs
		}
	}
	select {
	case <-ctx.Done():
		return model.ScanStatus{}, ctx.Err()
	case s := <-got:
		if s.Failed {
			return s, fmt.Errorf("%d מניות נסרקו", s.Scanned)
		}
		return s, nil
	}
}
