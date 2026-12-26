package trade

import (
	"context"
	"errors"
	"time"

	"github.com/alpacahq/alpaca-trade-api-go/v3/alpaca"

	"alpaca-app/internal/logic/market"
)

// Day is the New York day of a time, YYYY-MM-DD.
func Day(t time.Time) string { return t.In(newYork).Format(time.DateOnly) }

// Session returns the regular trading hours of the New York day of t, also on a short day.
// ok is false when the market is closed that day.
func Session(ctx context.Context, t time.Time) (open, close time.Time, ok bool, err error) {
	t = t.In(newYork)
	days, err := accounts[0].client.GetCalendar(alpaca.GetCalendarRequest{Start: t, End: t})
	if err != nil {
		return open, close, false, err
	}
	for _, d := range days {
		if d.Date != Day(t) {
			continue
		}
		if open, err = time.ParseInLocation("2006-01-02 15:04", d.Date+" "+d.Open, newYork); err != nil {
			return open, close, false, err
		}
		close, err = time.ParseInLocation("2006-01-02 15:04", d.Date+" "+d.Close, newYork)
		return open, close, err == nil, err
	}
	return open, close, false, nil
}

// Held returns the stocks with an open long position in the account of ctx; options and crypto are left out.
func Held(ctx context.Context) ([]string, error) {
	ps, err := clientOf(ctx).GetPositions()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range ps {
		if p.AssetClass == alpaca.USEquity && p.Qty.IsPositive() {
			out = append(out, p.Symbol)
		}
	}
	return out, nil
}

// Sessions returns the regular session of each trading day from from until to, also of short days, oldest first.
func Sessions(ctx context.Context, from, to time.Time) ([]market.Session, error) {
	days, err := accounts[0].client.GetCalendar(alpaca.GetCalendarRequest{Start: from, End: to})
	if err != nil {
		return nil, err
	}
	out := make([]market.Session, 0, len(days))
	for _, d := range days {
		open, err1 := time.ParseInLocation("2006-01-02 15:04", d.Date+" "+d.Open, newYork)
		close, err2 := time.ParseInLocation("2006-01-02 15:04", d.Date+" "+d.Close, newYork)
		if err := errors.Join(err1, err2); err != nil {
			return nil, err
		}
		out = append(out, market.Session{Open: open, Close: close})
	}
	return out, nil
}

// Busy returns the symbols of the account of ctx that have an open position or an open order.
func Busy(ctx context.Context) (map[string]bool, error) {
	ps, err := clientOf(ctx).GetPositions()
	if err != nil {
		return nil, err
	}
	os, err := openOrders(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, p := range ps {
		out[p.Symbol] = true
	}
	for _, o := range os {
		out[o.Symbol] = true
	}
	return out, nil
}
