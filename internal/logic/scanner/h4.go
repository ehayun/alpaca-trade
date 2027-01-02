package scanner

import (
	"context"
	"slices"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"alpaca-app/internal/logic/market"
	"alpaca-app/internal/model"
)

// h4Fresh is how old the stored 4-hour candles can get before they are updated without a scan. This keeps the
// update at the start of a scan short.
const h4Fresh = 12 * time.Hour

// H4Symbols returns the stocks of all scans. Those of the three scans with the short list come first, so these
// scans are complete first.
func H4Symbols() []string {
	out := Symbols()
	have := map[string]bool{}
	for _, s := range out {
		have[s] = true
	}
	for _, s := range StrategySymbols() {
		if !have[s] {
			out = append(out, s)
		}
	}
	return out
}

// H4Progress tells how many stocks have 4-hour candles in the store: of all stocks, and of the short list.
func H4Progress() (p model.H4Progress, err error) {
	stored, err := market.H4Stored()
	if err != nil {
		return p, err
	}
	count := func(symbols []string) (n int) {
		for _, s := range symbols {
			if _, ok := stored[s]; ok {
				n++
			}
		}
		return n
	}
	short, all := Symbols(), H4Symbols()
	return model.H4Progress{IndexReady: count(short), IndexTotal: len(short), Ready: count(all), Total: len(all)}, nil
}

// KeepH4 downloads the 4-hour candles that the store does not have, and then keeps them up to date, until ctx ends.
// It stops for the time of a scan, so both together stay below the request limit of Alpaca.
func KeepH4(ctx context.Context) {
	symbols := H4Symbols()
	for ctx.Err() == nil {
		if stored, err := market.H4Stored(); err != nil {
			g.Log().Errorf(ctx, "4-hour candles: %+v", err)
		} else {
			downloadH4(ctx, symbols, stored)
			updateH4(ctx, symbols, stored)
		}
		sleep(ctx, 10*time.Minute) // then again: what failed, and what is old by then
	}
}

func downloadH4(ctx context.Context, symbols []string, stored map[string]time.Time) {
	missing := slices.DeleteFunc(slices.Clone(symbols), func(s string) bool { _, ok := stored[s]; return ok })
	if len(missing) == 0 {
		return
	}
	g.Log().Infof(ctx, "4-hour candles: download of %d stocks", len(missing))
	failed := 0
	for _, s := range missing {
		if !waitForScan(ctx) {
			return
		}
		if err := market.H4Download(s); err != nil {
			g.Log().Warningf(ctx, "4-hour candles %s: %v", s, err)
			if failed++; failed >= 20 {
				return // no connection or a limit: try again later
			}
		}
	}
	g.Log().Infof(ctx, "4-hour candles: download finished, %d failed", failed)
}

func updateH4(ctx context.Context, symbols []string, stored map[string]time.Time) {
	old := slices.DeleteFunc(slices.Clone(symbols), func(s string) bool {
		at, ok := stored[s]
		return !ok || time.Since(at) < h4Fresh
	})
	for chunk := range slices.Chunk(old, chunkSize) {
		if !waitForScan(ctx) {
			return
		}
		if _, err := market.H4Update(ctx, chunk, market.H4); err != nil {
			g.Log().Warningf(ctx, "4-hour candles, update: %v", err)
			return
		}
	}
}

// waitForScan waits until no scan runs; false when ctx ended.
func waitForScan(ctx context.Context) bool {
	for Status().Running && ctx.Err() == nil {
		sleep(ctx, time.Second)
	}
	return ctx.Err() == nil
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// h4Candles returns the intraday candles of frame minutes of a chunk for a scan. Those of H1 and H4 are the stored
// ones, brought up to date; a held stock that the store does not have is downloaded, because its exit must show.
// Those of M15 come from Alpaca.
func h4Candles(ctx context.Context, symbols []string, held map[string]bool, frame int) (map[string][]model.Candle, error) {
	if frame == market.M15 {
		return market.M15Candles(ctx, symbols, market.M15ScanDays)
	}
	stored, err := market.H4Stored()
	if err != nil {
		return nil, err
	}
	for _, s := range symbols {
		if _, ok := stored[s]; !ok && held[s] {
			if err := market.H4Download(s); err != nil {
				return nil, err
			}
		}
	}
	return market.H4Update(ctx, symbols, frame)
}
