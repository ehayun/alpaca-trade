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

func TestToH4(t *testing.T) {
	var bars []marketdata.Bar
	for i, s := range []string{"2026-12-18 09:00", "2026-12-18 09:30", "2026-12-18 13:00", "2026-12-18 13:30", "2026-12-18 15:30", "2026-12-18 16:00", "2026-07-01 09:30"} {
		p := float64(i + 1)
		bars = append(bars, marketdata.Bar{Timestamp: at(s), Open: p, High: p + 0.5, Low: p - 0.5, Close: p + 0.1, Volume: 10})
	}
	got := toH4(bars)
	want := []model.Candle{
		{Time: "2026-12-18T14:30", Open: 2, High: 3.5, Low: 1.5, Close: 3.1, Volume: 20},
		{Time: "2026-12-18T18:30", Open: 4, High: 5.5, Low: 3.5, Close: 5.1, Volume: 20},
		{Time: "2026-07-01T13:30", Open: 7, High: 7.5, Low: 6.5, Close: 7.1, Volume: 10}, // summer time
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func TestH4Slot(t *testing.T) {
	for trade, want := range map[string]string{
		"2026-12-18 13:29": "2026-12-18T14:30",
		"2026-12-18 13:30": "2026-12-18T18:30",
		"2026-12-18 19:59": "2026-12-18T18:30", // after hours: the last candle of the day
		"2026-12-17 20:00": "2026-12-18T14:30", // night: the first candle of the next day
		"2026-12-18 04:00": "2026-12-18T14:30",
		"2026-12-20 21:00": "2026-12-21T14:30", // Sunday night
	} {
		if got := h4Slot(at(trade)); got != want {
			t.Errorf("%s: got %s, want %s", trade, got, want)
		}
	}
	if got := nextH4("2026-12-18T14:30"); got != "2026-12-18T18:30" {
		t.Errorf("next in the day: %s", got)
	}
	if got := nextH4("2026-12-18T18:30"); got != "2026-12-21T14:30" { // Friday to Monday
		t.Errorf("next day: %s", got)
	}
	if !H4Open("2026-12-18T14:30", at("2026-12-18 13:29")) || H4Open("2026-12-18T14:30", at("2026-12-18 13:30")) ||
		!H4Open("2026-12-18T18:30", at("2026-12-18 15:59")) || H4Open("2026-12-18T18:30", at("2026-12-18 16:00")) || H4Open("", time.Now()) {
		t.Error("H4Open")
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
	if f, err := h4Load("AAA"); err != nil || len(f.Candles) != 8 || !f.From.Equal(from) {
		t.Errorf("stored: %+v %v", f, err)
	}
}

func TestWithLatestH4(t *testing.T) {
	candles := []model.Candle{{Time: "2026-12-18T14:30", Open: 9, High: 10, Low: 8, Close: 9}, {Time: "2026-12-18T18:30", Open: 9, High: 10, Low: 8, Close: 9}}
	price := 12.0
	for trade, want := range map[string]string{"2026-12-18 17:00": "2026-12-18T18:30", "2026-12-21 05:00": "2026-12-21T14:30"} {
		ts := at(trade)
		got := withLatest(candles, model.Quote{Price: &price, Time: &ts, Extended: true}, nil, at("2026-12-18 16:00"), false)
		if last := got[len(got)-1]; last.Time != want || last.Close != 12 || !last.Provisional {
			t.Errorf("%s: %+v", trade, last)
		}
	}
}
