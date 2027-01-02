package scanner

import (
	"fmt"
	"testing"
	"time"

	"alpaca-app/internal/logic/market"
	"alpaca-app/internal/model"
)

func TestRepeat(t *testing.T) {
	ny, _ := time.LoadLocation("America/New_York")
	at := func(s string) time.Time { v, _ := time.ParseInLocation("2006-01-02 15:04", s, ny); return v }
	open, close := at("2026-12-14 09:30"), at("2026-12-14 16:00")
	hhmm := func(ts []time.Time) string {
		out := ""
		for _, x := range ts {
			out += x.In(ny).Format("15:04 ")
		}
		return out
	}
	if got := hhmm(RepeatTimes(model.RepeatSettings{Frame: market.H1}, open, close)); got != "10:47 11:47 12:47 13:47 14:47 15:47 16:17 " {
		t.Errorf("hours: %s", got)
	}
	if got := RepeatTimes(model.RepeatSettings{Frame: market.M15}, open, close); len(got) != 26 || hhmm(got[:1]) != "10:02 " {
		t.Errorf("15 minutes: %s", hhmm(got))
	}
	if got := hhmm(RepeatTimes(model.RepeatSettings{}, open, close)); got != "16:17 " {
		t.Errorf("day: %s", got)
	}
	prev := []model.ScanMatch{{Symbol: "A", Signal: "buy"}, {Symbol: "B", Signal: "buy"}}
	cur := []model.ScanMatch{{Symbol: "A", Signal: "buy"}, {Symbol: "B", Signal: "exit"}, {Symbol: "C", Signal: "buy"}}
	if got := fmt.Sprint(NewSignals(prev, cur)); got != fmt.Sprint(cur[1:]) {
		t.Errorf("new: %s", got)
	}
	var st model.ScanRepeat
	for range maxAlerts + 3 {
		AddAlert(&st, open, cur[:1])
	}
	AddAlert(&st, open, nil)
	if len(st.Alerts) != maxAlerts || st.LastID != maxAlerts+3 || st.Alerts[0].ID != 4 {
		t.Errorf("alerts: %d, last %d", len(st.Alerts), st.LastID)
	}
}
