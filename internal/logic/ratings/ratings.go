// Package ratings keeps the user's rating of the signals of a strategy scan in one JSON file, for the analysis
// of the algorithm later. The scan itself is in the scan history (scanner.HistoryFile).
package ratings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"sync"
	"time"

	"alpaca-app/internal/logic/jsonfile"
)

// The ratings of a signal.
const (
	Good    = "good"
	Neutral = "neutral"
	Bad     = "bad"
)

// Rating is the user's view of one signal of one candle.
type Rating struct {
	Candle string    `json:"candle"` // the newest candle of the scan, as in model.ScanStatus
	H4     bool      `json:"h4"`     // a 4-hour scan, not daily
	Symbol string    `json:"symbol"`
	Signal string    `json:"signal"` // the signal of the scan: buy or exit
	Rating string    `json:"rating"` // Good, Neutral or Bad
	Reason string    `json:"reason,omitempty"`
	At     time.Time `json:"at"` // the last change
}

func (r Rating) key() string { return fmt.Sprint(r.H4, "|", r.Candle, "|", r.Symbol) }

var mu sync.Mutex // one writer at a time: Set reads, changes and writes the whole file

// Load returns all ratings; the map is empty when there is no file yet.
func Load(path string) (map[string]Rating, error) {
	out := map[string]Rating{}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]Rating{}
	}
	return out, nil
}

// Of returns the ratings of one scan by symbol.
func Of(path, candle string, h4 bool) (map[string]Rating, error) {
	all, err := Load(path)
	if err != nil {
		return nil, err
	}
	out := map[string]Rating{}
	for _, r := range all {
		if r.Candle == candle && r.H4 == h4 {
			out[r.Symbol] = r
		}
	}
	return out, nil
}

// Set saves one rating; an empty rating deletes it. A file that cannot be read is an error and stays as it is.
// ponytail: each save writes the whole file; a database when there are tens of thousands of ratings.
func Set(path string, r Rating) error {
	if r.Candle == "" || r.Symbol == "" {
		return errors.New("candle and symbol are required")
	}
	if r.Rating != "" && r.Rating != Good && r.Rating != Neutral && r.Rating != Bad {
		return fmt.Errorf("unknown rating %q", r.Rating)
	}
	mu.Lock()
	defer mu.Unlock()
	all, err := Load(path)
	if err != nil {
		return err
	}
	if r.Rating == "" {
		delete(all, r.key())
	} else {
		r.Reason, r.At = strings.TrimSpace(r.Reason), time.Now().UTC()
		all[r.key()] = r
	}
	return jsonfile.Write(path, all)
}
