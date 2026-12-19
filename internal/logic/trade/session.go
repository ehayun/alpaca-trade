package trade

import (
	"context"
	"time"

	"github.com/alpacahq/alpaca-trade-api-go/v3/alpaca"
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

// Held returns the stocks with an open long position in the paper account; options and crypto are left out.
func Held(ctx context.Context) ([]string, error) {
	ps, err := accounts[0].client.GetPositions()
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
