package scanner

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"time"

	"alpaca-app/internal/logic/jsonfile"
	"alpaca-app/internal/logic/market"
	"alpaca-app/internal/model"
)

// The repeated scan (docs/scan-repeat-plan.md): the settings are fixed when it is turned on, and it runs on the
// server after the close of each candle of its time frame, on trading days only.

// repeatAfter is the time from the end of a candle to its run: the data is dataDelay late.
const repeatAfter = dataDelay + time.Minute

// maxAlerts is how many runs with new signals the state keeps.
const maxAlerts = 50

// RepeatFrame is the frame of the candles of the settings, in minutes; 0 = daily.
func RepeatFrame(s model.RepeatSettings) int {
	if s.H4 {
		return market.H4
	}
	return s.Frame
}

// RepeatTimes returns the runs of one trading session, oldest first: repeatAfter after the end of each candle.
// The combined scan runs on daily and 4-hour candles, so after each 4-hour candle and after the close.
func RepeatTimes(s model.RepeatSettings, open, close time.Time) []time.Time {
	ends := market.FrameEnds(RepeatFrame(s), open, close)
	if s.Combined {
		ends = market.FrameEnds(market.H4, open, close)
		if len(ends) == 0 || !ends[len(ends)-1].Equal(close) {
			ends = append(ends, close)
		}
	}
	out := make([]time.Time, len(ends))
	for i, e := range ends {
		out[i] = e.Add(repeatAfter)
	}
	return out
}

// NewSignals are the matches of cur that prev does not have with the same signal.
func NewSignals(prev, cur []model.ScanMatch) []model.ScanMatch {
	had := map[string]bool{}
	for _, m := range prev {
		had[m.Symbol+"|"+m.Signal] = true
	}
	out := []model.ScanMatch{}
	for _, m := range cur {
		if !had[m.Symbol+"|"+m.Signal] {
			out = append(out, m)
		}
	}
	return out
}

// AddAlert adds the new signals of a run to the state; a run without new signals adds nothing.
func AddAlert(st *model.ScanRepeat, at time.Time, matches []model.ScanMatch) {
	if len(matches) == 0 {
		return
	}
	st.LastID++
	st.Alerts = append(st.Alerts, model.RepeatAlert{ID: st.LastID, At: at, Matches: matches})
	st.Alerts = st.Alerts[max(0, len(st.Alerts)-maxAlerts):]
}

// LoadRepeat reads the state at path; a missing file is a repeated scan that is off.
func LoadRepeat(path string) (model.ScanRepeat, error) {
	st := model.ScanRepeat{Alerts: []model.RepeatAlert{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	return st, json.Unmarshal(data, &st)
}

// SaveRepeat writes the state to path.
func SaveRepeat(path string, st model.ScanRepeat) error { return jsonfile.Write(path, st) }
