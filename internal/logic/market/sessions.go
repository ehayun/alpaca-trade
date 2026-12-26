package market

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

// The 4-hour candles are one series over the days (Eli, 26/12/26): each candle is 8 half-hours of the regular
// session in a row, counted from a fixed start, so a candle can begin on one day and end on the next. A closed candle
// never changes. The half-hours come from the trading calendar, so holidays and short days do not move the count.

// H4Anchor is the first half-hour of the count: the open of 2 January 2024 in New York. Bars before it are dropped.
var H4Anchor = time.Date(2024, 1, 2, 9, 30, 0, 0, newYork)

const (
	halfHour      = 30 * time.Minute
	halvesInH4    = 8
	calendarAhead = 400 // days: the future candles of the cloud need the calendar
)

// Session is the regular session of one trading day.
type Session struct{ Open, Close time.Time }

// LoadSessions gets the trading calendar from H4Anchor until about a year ahead; cmd sets it (trade.Sessions).
var LoadSessions func(ctx context.Context, from, to time.Time) ([]Session, error)

type calDay struct {
	Session
	first int // the number of the first half-hour of the day, counted from H4Anchor
}

var calendar struct {
	mu    sync.Mutex
	days  []calDay
	retry time.Time // the next load; zero = never (tests)
	real  bool      // the days come from the trading calendar, not from Monday to Friday
}

// sessions returns the calendar. It is loaded again each day, because Alpaca has only the days until the end of the
// year, and Monday to Friday stand in after them. Until a load works (or without LoadSessions, in tests), Monday to
// Friday from 9:30 to 16:00 stand in for all days, and a load is tried again after 10 minutes. A failed load keeps
// the calendar of the last load that worked.
func sessions() []calDay {
	calendar.mu.Lock()
	defer calendar.mu.Unlock()
	if calendar.days != nil && (calendar.retry.IsZero() || time.Now().Before(calendar.retry)) {
		return calendar.days
	}
	to := time.Now().AddDate(0, 0, calendarAhead)
	if LoadSessions != nil {
		got, err := LoadSessions(context.Background(), H4Anchor, to)
		if err == nil && len(got) > 0 {
			// Alpaca has the calendar only until the end of the year; Monday to Friday stand in after it
			got = append(got, weekdays(got[len(got)-1].Open.AddDate(0, 0, 1), to)...)
			calendar.days, calendar.retry, calendar.real = count(got), time.Now().Add(24*time.Hour), true
			return calendar.days
		}
		g.Log().Errorf(context.Background(), "4-hour candles: the trading calendar: %v; Monday to Friday stand in", err)
		calendar.retry = time.Now().Add(10 * time.Minute)
	}
	if calendar.days == nil {
		calendar.days = count(weekdays(H4Anchor, to))
	}
	return calendar.days
}

// CalendarReady tells if the 4-hour candles come from the trading calendar. When it is false, Monday to Friday stand
// in: good for the chart, but the candles of a short day or a holiday are wrong, so the trader sends no orders.
func CalendarReady() bool {
	sessions()
	calendar.mu.Lock()
	defer calendar.mu.Unlock()
	return calendar.real
}

// SetSessions puts a calendar in place, for tests.
func SetSessions(days []Session) {
	calendar.mu.Lock()
	defer calendar.mu.Unlock()
	calendar.days, calendar.retry, calendar.real = nil, time.Time{}, days != nil
	if days != nil {
		calendar.days = count(days)
	}
}

func weekdays(from, to time.Time) (out []Session) {
	for d := from.In(newYork); d.Before(to); d = d.AddDate(0, 0, 1) {
		if d.Weekday() != time.Saturday && d.Weekday() != time.Sunday {
			open := time.Date(d.Year(), d.Month(), d.Day(), 9, 30, 0, 0, newYork)
			out = append(out, Session{open, open.Add(390 * time.Minute)})
		}
	}
	return out
}

func count(days []Session) []calDay {
	out, n := make([]calDay, 0, len(days)), 0
	for _, d := range days {
		if d.Open.Before(H4Anchor) {
			continue
		}
		out = append(out, calDay{d, n})
		n += int(d.Close.Sub(d.Open) / halfHour)
	}
	return out
}

// halfOf is the number of the half-hour of t; ok is false outside the regular session.
func halfOf(t time.Time) (n int, ok bool) {
	days := sessions()
	i := sort.Search(len(days), func(i int) bool { return days[i].Close.After(t) })
	if i == len(days) || t.Before(days[i].Open) {
		return 0, false
	}
	return days[i].first + int(t.Sub(days[i].Open)/halfHour), true
}

// halfNear is the half-hour of t, also outside the session: after the close (until the night session) the last
// half-hour of the day, in the night and before the open the first one of the next trading day.
func halfNear(t time.Time) int {
	if n, ok := halfOf(t); ok {
		return n
	}
	days := sessions()
	i := sort.Search(len(days), func(i int) bool { return days[i].Close.After(t) }) // the next session
	if i > 0 {
		prev := days[i-1]
		ny := t.In(newYork)
		if sameDay(prev.Open, ny) && ny.Hour()*60+ny.Minute() < nightOpen {
			return prev.first + int(prev.Close.Sub(prev.Open)/halfHour) - 1
		}
	}
	if i == len(days) {
		i-- // beyond the calendar: the last day
	}
	return days[i].first
}

func sameDay(a, b time.Time) bool {
	return a.In(newYork).Format(time.DateOnly) == b.In(newYork).Format(time.DateOnly)
}

// halfStart is the start of half-hour n.
func halfStart(n int) time.Time {
	days := sessions()
	i := sort.Search(len(days), func(i int) bool { return days[i].first > n }) - 1
	if i < 0 {
		return H4Anchor
	}
	return days[i].Open.Add(time.Duration(n-days[i].first) * halfHour)
}

// h4Of is the number of the 4-hour candle of half-hour n.
func h4Of(n int) int { return n / halvesInH4 }

// h4Start is the time of 4-hour candle k, as Candle.Time.
func h4Start(k int) string { return halfStart(k * halvesInH4).UTC().Format(h4Time) }

// h4End is the end of 4-hour candle k: the end of its last half-hour.
func h4End(k int) time.Time { return halfStart(k*halvesInH4 + halvesInH4 - 1).Add(halfHour) }
