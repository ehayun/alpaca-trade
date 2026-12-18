package market

import (
	"context"
	"time"

	"github.com/alpacahq/alpaca-trade-api-go/v3/marketdata"
	"github.com/gogf/gf/v2/frame/g"

	"alpaca-app/internal/model"
)

// Minutes of the New York day at which the sessions change.
const (
	regularOpen  = 9*60 + 30
	regularClose = 16 * 60
	nightOpen    = 20 * 60 // the night session belongs to the next trading day
)

// latestCandle gets the latest price of a symbol and puts it into its candles (see withLatest). barsEnd is the
// end of the request that gave the candles. Without the latest price the candles stay as they are.
func latestCandle(ctx context.Context, symbol string, candles []model.Candle, barsEnd time.Time, weekly bool) ([]model.Candle, *model.Quote) {
	snaps, err := snapshots(ctx, []string{symbol})
	if err != nil {
		g.Log().Warningf(ctx, "latest price %s: %v", symbol, err)
		return candles, nil
	}
	q := quoteOf(snaps, symbol)
	if q.Price == nil {
		return candles, nil
	}
	if q.Time == nil {
		return candles, &q
	}
	var ext []model.Candle
	if from, night := extendedStart(*q.Time); q.Extended {
		// The night session of the exchanges' feed can start late; the overnight feed has it from the start.
		if o := snaps[len(snaps)-1][symbol]; night && o != nil && o.DailyBar != nil && !o.DailyBar.Timestamp.Before(from) {
			ext = append(ext, ToCandles([]marketdata.Bar{*o.DailyBar})...)
		}
		if from.Before(barsEnd) {
			bars, err := client.GetBars(symbol, marketdata.GetBarsRequest{
				TimeFrame: marketdata.NewTimeFrame(30, marketdata.Min), Adjustment: marketdata.AdjustmentSplit, Start: from, End: barsEnd,
			})
			if err != nil {
				g.Log().Warningf(ctx, "extended hours bars %s: %v", symbol, err)
			}
			ext = append(ext, ToCandles(bars)...)
		}
	}
	return withLatest(candles, q, ext, barsEnd, weekly), &q
}

// withLatest puts the latest trade into the last candle, or adds a candle when the trade is of a later trading
// day (or week). ext are the candles of the extended session of that trade, oldest first; they give the open,
// high and low. A candle with a trade outside regular hours is provisional: the daily bar of Alpaca has only the
// regular session, and replaces it later. A regular trade until barsEnd is in the daily bar already.
func withLatest(candles []model.Candle, q model.Quote, ext []model.Candle, barsEnd time.Time, weekly bool) []model.Candle {
	if len(candles) == 0 || !q.Extended && !q.Time.After(barsEnd) {
		return candles
	}
	day, last := tradingDay(*q.Time), candles[len(candles)-1]
	if day < last.Time {
		return candles // an old trade
	}
	c := model.Candle{Time: day, Open: *q.Price, High: *q.Price, Low: *q.Price, Close: *q.Price, Provisional: q.Extended}
	if len(ext) > 0 {
		c.Open = ext[0].Open
	}
	for _, e := range ext {
		c.High, c.Low = max(c.High, e.High), min(c.Low, e.Low)
	}
	out := append([]model.Candle{}, candles...)
	if day != last.Time && !(weekly && sameWeek(day, last.Time)) {
		return append(out, c)
	}
	last.High, last.Low = max(last.High, c.High), min(last.Low, c.Low)
	last.Close, last.Provisional = c.Close, c.Provisional
	out[len(out)-1] = last
	return out
}

// tradingDay is the New York trading day of a trade: from 20:00 it is the next day, without weekends.
func tradingDay(t time.Time) string {
	ny := t.In(newYork)
	if ny.Hour()*60+ny.Minute() >= nightOpen {
		ny = ny.AddDate(0, 0, 1)
	}
	for ny.Weekday() == time.Saturday || ny.Weekday() == time.Sunday {
		ny = ny.AddDate(0, 0, 1)
	}
	return ny.Format(time.DateOnly)
}

// extendedStart is the start of the extended session of a trade: 16:00 for after-hours trades,
// 20:00 of the evening before (night is true) for night and pre-market trades.
func extendedStart(t time.Time) (start time.Time, night bool) {
	ny := t.In(newYork)
	minute := ny.Hour()*60 + ny.Minute()
	day, hour := ny.Day(), nightOpen/60
	switch {
	case minute < regularOpen:
		day--
	case minute < nightOpen:
		hour = regularClose / 60
	}
	return time.Date(ny.Year(), ny.Month(), day, hour, 0, 0, 0, newYork), hour == nightOpen/60
}

func sameWeek(a, b string) bool {
	ta, errA := time.Parse(time.DateOnly, a)
	tb, errB := time.Parse(time.DateOnly, b)
	if errA != nil || errB != nil {
		return false
	}
	ya, wa := ta.ISOWeek()
	yb, wb := tb.ISOWeek()
	return ya == yb && wa == wb
}
