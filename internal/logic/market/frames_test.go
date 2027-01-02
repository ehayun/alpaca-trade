package market

import (
	"testing"

	"alpaca-app/internal/model"
)

// Hours and 15 minutes start again each day; the last hour of the day is 15:30 to 16:00 (14:30 to 15:00 in UTC).
func TestFrames(t *testing.T) {
	useCalendar(t, "2026-12-14", "2026-12-31", nil)
	utc := func(s string) string { return at(s).UTC().Format(h4Time) }
	for _, c := range []struct {
		frame       int
		trade, want string
	}{
		{H1, "2026-12-14 10:29", "2026-12-14 09:30"},
		{H1, "2026-12-14 15:45", "2026-12-14 15:30"},
		{H1, "2026-12-14 17:00", "2026-12-14 15:30"}, // after the close: the last candle
		{H1, "2026-12-15 05:00", "2026-12-15 09:30"}, // in the night: the first candle of the next day
		{M15, "2026-12-14 10:20", "2026-12-14 10:15"},
		{M15, "2026-12-14 17:00", "2026-12-14 15:45"},
	} {
		if got := slot(c.frame, at(c.trade)); got != utc(c.want) {
			t.Errorf("slot %d %s: %s", c.frame, c.trade, got)
		}
	}
	if got := nextSlot(H1, utc("2026-12-14 15:30")); got != utc("2026-12-15 09:30") {
		t.Errorf("next hour: %s", got)
	}
	if got := nextSlot(M15, utc("2026-12-14 09:45")); got != utc("2026-12-14 10:00") {
		t.Errorf("next 15 minutes: %s", got)
	}
	if !FrameOpen(H1, utc("2026-12-14 15:30"), at("2026-12-14 15:59")) || FrameOpen(H1, utc("2026-12-14 15:30"), at("2026-12-14 16:00")) {
		t.Error("open hour")
	}
	var bars []model.Candle // 30-minute bars from 9:30 to 11:30
	for i, s := range []string{"09:30", "10:00", "10:30", "11:00", "11:30"} {
		bars = append(bars, model.Candle{Time: utc("2026-12-14 " + s), Open: float64(i), High: float64(i + 1), Low: float64(i), Close: float64(i), Volume: 1})
	}
	got := toFrame(H1, bars)
	if len(got) != 3 || got[1].Time != utc("2026-12-14 10:30") || got[1].Open != 2 || got[1].Close != 3 || got[1].Volume != 2 || FrameOf(got) != H1 {
		t.Errorf("hours: %+v", got)
	}
	if FrameOf(toFrame(H4, bars)) != H4 || FrameOf([]model.Candle{{Time: "2026-12-14"}}) != 0 {
		t.Error("frame of the candles")
	}
}

func TestFrameEnds(t *testing.T) {
	useCalendar(t, "2026-12-14", "2026-12-31", map[string]string{"2026-12-24": "13:00"})
	open, close := at("2026-12-14 09:30"), at("2026-12-14 16:00")
	if e := FrameEnds(H1, open, close); len(e) != 7 || !e[0].Equal(at("2026-12-14 10:30")) || !e[6].Equal(close) {
		t.Errorf("hours: %v", e)
	}
	if e := FrameEnds(M15, open, close); len(e) != 26 {
		t.Errorf("15 minutes: %d", len(e))
	}
	if e := FrameEnds(0, open, close); len(e) != 1 || !e[0].Equal(close) {
		t.Errorf("day: %v", e)
	}
	// 4 hours, counted from Monday 9:30: the first candle ends at 13:30, the second on Tuesday at 11:00
	if e := FrameEnds(H4, open, close); len(e) != 1 || !e[0].Equal(at("2026-12-14 13:30")) {
		t.Errorf("4 hours, Monday: %v", e)
	}
	if e := FrameEnds(H4, at("2026-12-15 09:30"), at("2026-12-15 16:00")); len(e) != 2 || !e[0].Equal(at("2026-12-15 11:00")) {
		t.Errorf("4 hours, Tuesday: %v", e)
	}
	if e := FrameEnds(H1, at("2026-12-24 09:30"), at("2026-12-24 13:00")); len(e) != 4 || !e[3].Equal(at("2026-12-24 13:00")) {
		t.Errorf("short day: %v", e)
	}
}
