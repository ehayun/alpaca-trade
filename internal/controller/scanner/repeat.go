package scanner

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"sync"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	v1 "alpaca-app/api/scanner/v1"
	"alpaca-app/internal/logic/scanner"
	"alpaca-app/internal/logic/trade"
	"alpaca-app/internal/model"
)

// The repeated scan (docs/scan-repeat-plan.md). One for the whole app; its state is in a file, so it goes on after
// a restart.

var repeat struct {
	mu     sync.Mutex
	st     model.ScanRepeat
	loaded bool
}

func repeatFile(ctx context.Context) string {
	return g.Cfg().MustGet(ctx, "scanner.repeat.file", "data/scan-repeat.json").String()
}

func repeatResultFile(ctx context.Context) string {
	return g.Cfg().MustGet(ctx, "scanner.repeat.resultFile", "data/scan-repeat-result.json").String()
}

// repeatState returns the state; the caller holds repeat.mu.
func repeatState(ctx context.Context) (model.ScanRepeat, error) {
	if !repeat.loaded {
		st, err := scanner.LoadRepeat(repeatFile(ctx))
		if err != nil {
			return st, gerror.Wrap(err, "load the repeated scan")
		}
		repeat.st, repeat.loaded = st, true
	}
	return repeat.st, nil
}

// setRepeat saves the state; the caller holds repeat.mu.
func setRepeat(ctx context.Context, st model.ScanRepeat) error {
	if err := scanner.SaveRepeat(repeatFile(ctx), st); err != nil {
		return gerror.Wrap(err, "save the repeated scan")
	}
	repeat.st = st
	return nil
}

func (c *ControllerV1) Repeat(ctx context.Context, req *v1.RepeatReq) (res *v1.RepeatRes, err error) {
	repeat.mu.Lock()
	defer repeat.mu.Unlock()
	st, err := repeatState(ctx)
	return &st, err
}

// SetRepeat turns the repeated scan on with fixed settings, or off. A new start forgets the last result, so the
// first run tells all its signals.
func (c *ControllerV1) SetRepeat(ctx context.Context, req *v1.SetRepeatReq) (res *v1.SetRepeatRes, err error) {
	repeat.mu.Lock()
	defer repeat.mu.Unlock()
	st, err := repeatState(ctx)
	if err != nil {
		return nil, err
	}
	st.On, st.Next = req.On, nil
	if req.On {
		st.Settings = model.RepeatSettings{
			H4: req.H4, Frame: req.Frame, Combined: req.Combined, Trend: req.Trend, Momentum: req.Momentum, Activity: req.Activity,
			List: req.List, MinVolume: req.MinVolume, Account: trade.AccountID(ctx),
		}
		if _, err := scanOptions(ctx, st.Settings); err != nil {
			return nil, err
		}
		now := time.Now()
		st.StartedAt, st.LastRun = &now, nil
		if err := os.Remove(repeatResultFile(ctx)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, gerror.Wrap(err, "remove the last result of the repeated scan")
		}
	}
	if err := setRepeat(ctx, st); err != nil {
		return nil, err
	}
	return &st, nil
}

// repeatSaved is the last result of the repeated scan while it is on; nil otherwise ("סריקה שמורה").
func repeatSaved(ctx context.Context) (*model.ScanStatus, error) {
	repeat.mu.Lock()
	st, err := repeatState(ctx)
	repeat.mu.Unlock()
	if err != nil || !st.On {
		return nil, err
	}
	return scanner.Load(repeatResultFile(ctx))
}

// KeepRepeat runs the repeated scan at its times, until ctx ends: after the end of each candle of its frame, on
// trading days of the market calendar only. A run waits while another scan runs.
func KeepRepeat(ctx context.Context) {
	const tick = 30 * time.Second
	var key string        // the day and the start of the settings of times
	var times []time.Time // the runs of the day
	last := time.Now().Round(0)
	pending, retry := false, time.Time{}
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		now := time.Now().Round(0)
		repeat.mu.Lock()
		st, err := repeatState(ctx)
		repeat.mu.Unlock()
		if err != nil || !st.On {
			pending, last = false, now
			continue
		}
		if k := trade.Day(now) + st.StartedAt.String(); k != key {
			open, close, ok, err := trade.Session(ctx, now)
			if err != nil {
				g.Log().Errorf(ctx, "repeated scan, market calendar: %+v", err)
				continue // `last` stays, so a run that is due in the meantime is not lost
			}
			key, times = k, nil
			if ok {
				times = scanner.RepeatTimes(st.Settings, open, close)
			}
		}
		if due(times, last, now) {
			pending = true
		}
		if pending && !now.Before(retry) {
			if runRepeat(ctx, st.Settings) {
				pending = false
			} else {
				retry = now.Add(time.Minute) // another scan runs
			}
		}
		last = now
		setNext(ctx, st, times, now)
	}
}

// due tells if one of the times is after last and not after now.
func due(times []time.Time, last, now time.Time) bool {
	for _, t := range times {
		if t.After(last) && !t.After(now) {
			return true
		}
	}
	return false
}

// setNext keeps the next run in the state: the next of today, or the first of the next trading day.
func setNext(ctx context.Context, st model.ScanRepeat, times []time.Time, now time.Time) {
	var next *time.Time
	for _, t := range times {
		if t.After(now) {
			next = &t
			break
		}
	}
	if next == nil {
		if st.Next != nil && st.Next.After(now) {
			return // known already
		}
		days, err := trade.Sessions(ctx, now.AddDate(0, 0, 1), now.AddDate(0, 0, 10))
		if err != nil {
			g.Log().Warningf(ctx, "repeated scan, the next run: %v", err)
			return
		}
		for _, d := range days {
			if t := scanner.RepeatTimes(st.Settings, d.Open, d.Close); len(t) > 0 && t[0].After(now) {
				next = &t[0]
				break
			}
		}
	}
	repeat.mu.Lock()
	defer repeat.mu.Unlock()
	if repeat.st.On && repeat.st.StartedAt.Equal(*st.StartedAt) {
		repeat.st.Next = next // in memory only: it is computed again after a restart
	}
}

// runRepeat starts one run; false when another scan runs. The page keeps its list (Options.Done).
func runRepeat(ctx context.Context, s model.RepeatSettings) bool {
	opts, err := scanOptions(ctx, s)
	if err != nil {
		g.Log().Errorf(ctx, "repeated scan: %+v", err)
		return true // it cannot run: wait for the next time
	}
	opts.Test = true // nothing of the page is written; the result goes to its own file
	opts.Done = func(r model.ScanStatus) { repeatDone(ctx, r) }
	_, ok := scanner.TryStart(opts)
	return ok
}

// repeatDone saves the result of a run, and the signals that the last result did not have.
func repeatDone(ctx context.Context, r model.ScanStatus) {
	if r.Failed || r.FinishedAt == nil {
		g.Log().Errorf(ctx, "repeated scan: the run failed")
		return
	}
	prev, err := scanner.Load(repeatResultFile(ctx))
	if err != nil {
		g.Log().Errorf(ctx, "repeated scan, the last result: %+v", err)
	}
	var before []model.ScanMatch
	if prev != nil {
		before = prev.Matches
	}
	r.Test, r.Repeat = false, true
	repeat.mu.Lock()
	defer repeat.mu.Unlock()
	st, err := repeatState(ctx)
	if err != nil || !st.On {
		return // turned off while it ran
	}
	if err := scanner.Save(repeatResultFile(ctx), r); err != nil {
		g.Log().Errorf(ctx, "repeated scan, save the result: %+v", err)
		return
	}
	scanner.AddAlert(&st, *r.FinishedAt, scanner.NewSignals(before, r.Matches))
	st.LastRun = r.FinishedAt
	if err := setRepeat(ctx, st); err != nil {
		g.Log().Errorf(ctx, "%+v", err)
	}
}
