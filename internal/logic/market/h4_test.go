package market

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alpacahq/alpaca-trade-api-go/v3/marketdata"

	"alpaca-app/internal/model"
)

func at(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, newYork)
	if err != nil {
		panic(err)
	}
	return t
}

// useCalendar counts the half-hours from the first day, with Monday to Friday from 9:30 to 16:00 and the days of
// special: a close time ("13:00") or "" for a holiday.
func useCalendar(t *testing.T, from, to string, special map[string]string) {
	anchor := H4Anchor
	t.Cleanup(func() { H4Anchor = anchor; SetSessions(nil) })
	H4Anchor = at(from + " 09:30")
	var days []Session
	for _, d := range weekdays(H4Anchor, at(to+" 23:00")) {
		day := d.Open.Format(time.DateOnly)
		if close, ok := special[day]; ok {
			if close == "" {
				continue
			}
			d.Close = at(day + " " + close)
		}
		days = append(days, d)
	}
	SetSessions(days)
}

// Half-hours from Monday 14/12/26 9:30 (New York, UTC-5): candle 0 is Monday 9:30-13:30, candle 1 is Monday
// 13:30-16:00 and Tuesday 9:30-11:00, candle 2 is Tuesday 11:00-15:00.
func TestToH4(t *testing.T) {
	useCalendar(t, "2026-12-14", "2026-12-31", nil)
	var bars []model.Candle
	for i, s := range []string{"2026-12-14 09:00", "2026-12-14 09:30", "2026-12-14 13:00", "2026-12-14 13:30", "2026-12-14 15:30", "2026-12-14 16:00", "2026-12-15 10:30", "2026-12-15 11:00"} {
		p := float64(i + 1)
		bars = append(bars, model.Candle{Time: at(s).UTC().Format(h4Time), Open: p, High: p + 0.5, Low: p - 0.5, Close: p + 0.1, Volume: 10})
	}
	got := toH4(bars)
	want := []model.Candle{
		{Time: "2026-12-14T14:30", Open: 2, High: 3.5, Low: 1.5, Close: 3.1, Volume: 20},
		{Time: "2026-12-14T18:30", Open: 4, High: 7.5, Low: 3.5, Close: 7.1, Volume: 30}, // over the night
		{Time: "2026-12-15T16:00", Open: 8, High: 8.5, Low: 7.5, Close: 8.1, Volume: 10},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func TestH4Slot(t *testing.T) {
	useCalendar(t, "2026-12-14", "2026-12-31", nil)
	for trade, want := range map[string]string{
		"2026-12-14 13:29": "2026-12-14T14:30",
		"2026-12-14 13:30": "2026-12-14T18:30",
		"2026-12-14 19:59": "2026-12-14T18:30", // after hours: the candle of the last half-hour of the day
		"2026-12-14 20:00": "2026-12-14T18:30", // night: the candle of the first half-hour of the next day, the same one
		"2026-12-15 04:00": "2026-12-14T18:30",
		"2026-12-15 11:00": "2026-12-15T16:00",
	} {
		if got := h4Slot(at(trade)); got != want {
			t.Errorf("%s: got %s, want %s", trade, got, want)
		}
	}
	if got := nextH4("2026-12-14T14:30"); got != "2026-12-14T18:30" {
		t.Errorf("next: %s", got)
	}
	if got := nextH4("2026-12-14T18:30"); got != "2026-12-15T16:00" {
		t.Errorf("next over the night: %s", got)
	}
	if !H4Open("2026-12-14T18:30", at("2026-12-15 10:59")) || H4Open("2026-12-14T18:30", at("2026-12-15 11:00")) ||
		!H4Open("2026-12-14T14:30", at("2026-12-14 13:29")) || H4Open("2026-12-14T14:30", at("2026-12-14 13:30")) || H4Open("", time.Now()) {
		t.Error("H4Open")
	}
}

// A short day and a holiday do not move the count: Wednesday 23/12 has half-hours 0-12, the short Thursday 24/12
// (close 13:00) 13-19, Friday 25/12 is a holiday, and Monday 28/12 starts at 20.
func TestH4ShortDay(t *testing.T) {
	useCalendar(t, "2026-12-23", "2026-12-31", map[string]string{"2026-12-24": "13:00", "2026-12-25": ""})
	for trade, want := range map[string]string{
		"2026-12-24 10:00": "2026-12-23T18:30", // candle 1: Wednesday 13:30-16:00 and Thursday 9:30-11:00
		"2026-12-24 12:30": "2026-12-24T16:00", // candle 2: Thursday 11:00-13:00 and Monday 9:30-11:30
		"2026-12-24 14:00": "2026-12-24T16:00", // after the short close
		"2026-12-25 10:00": "2026-12-24T16:00", // the holiday: the first half-hour of Monday
		"2026-12-28 11:30": "2026-12-28T16:30", // candle 3
	} {
		if got := h4Slot(at(trade)); got != want {
			t.Errorf("%s: got %s, want %s", trade, got, want)
		}
	}
	if !H4Open("2026-12-24T16:00", at("2026-12-28 11:29")) || H4Open("2026-12-24T16:00", at("2026-12-28 11:30")) {
		t.Error("H4Open over the holiday")
	}
	if _, ok := halfOf(at("2026-12-24 13:30")); ok {
		t.Error("after the short close is not in the session")
	}
}

// The store: a download, an update that asks only for the last days, and a split that gets all again.
func TestH4Store(t *testing.T) {
	H4Dir = t.TempDir()
	price, starts := 100.0, []string{}
	var days []string
	for _, d := range []int{0, 1, 2, 3, 4, 7, 8, 9} { // Monday to Friday, then Monday to Wednesday
		days = append(days, at("2026-12-07 09:30").AddDate(0, 0, d).UTC().Format(time.RFC3339))
	}
	shown := 5
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := r.URL.Query().Get("start")
		starts = append(starts, start[:10])
		bars := ""
		for _, d := range days[:shown] {
			if d[:10] >= start[:10] {
				bars += fmt.Sprintf(`,{"t":%q,"o":%v,"h":%v,"l":%v,"c":%v,"v":5}`, d, price, price, price, price)
			}
		}
		fmt.Fprintf(w, `{"bars":{"AAA":[%s]},"next_page_token":null}`, bars[min(1, len(bars)):])
	}))
	defer srv.Close()
	c := marketdata.NewClient(marketdata.ClientOpts{BaseURL: srv.URL})
	from := at("2026-01-01 00:00")
	if _, err := h4Download(c, "AAA", from); err != nil {
		t.Fatal(err)
	}
	shown = 7
	got, err := h4Update(t.Context(), c, []string{"AAA", "NEW"})
	if err != nil || len(got) != 1 || len(got["AAA"]) != 7 {
		t.Fatalf("update: %v %v", got, err)
	}
	if fmt.Sprint(starts) != "[2026-01-01 2026-12-10]" { // the last stored day is 11/12; the one before it is asked again
		t.Errorf("requests from %v", starts)
	}
	shown, price = 8, 50 // a split 2:1
	got, err = h4Update(t.Context(), c, []string{"AAA"})
	if err != nil || len(got["AAA"]) != 8 || got["AAA"][0].Close != 50 {
		t.Fatalf("split: %v %v", got, err)
	}
	if f, err := h4Load("AAA"); err != nil || len(f.Bars) != 8 || !f.From.Equal(from) {
		t.Errorf("stored: %+v %v", f, err)
	}
}

func TestWithLatestH4(t *testing.T) {
	useCalendar(t, "2026-12-14", "2026-12-31", nil)
	candles := []model.Candle{{Time: "2026-12-14T14:30", Open: 9, High: 10, Low: 8, Close: 9}, {Time: "2026-12-14T18:30", Open: 9, High: 10, Low: 8, Close: 9}}
	price := 12.0
	// after hours and the night: the open candle 1; after hours on Tuesday: candle 3 (Tuesday 15:00 to Wednesday 12:30)
	for trade, want := range map[string]string{"2026-12-14 17:00": "2026-12-14T18:30", "2026-12-15 05:00": "2026-12-14T18:30", "2026-12-15 17:00": "2026-12-15T20:00"} {
		ts := at(trade)
		got := withLatest(candles, model.Quote{Price: &price, Time: &ts, Extended: true}, nil, at("2026-12-14 16:00"), false)
		if last := got[len(got)-1]; last.Time != want || last.Close != 12 || !last.Provisional {
			t.Errorf("%s: %+v", trade, last)
		}
	}
}
