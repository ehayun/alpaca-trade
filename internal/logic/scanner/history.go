package scanner

import (
	"path/filepath"
	"strings"

	"alpaca-app/internal/logic/outcomes"
	"alpaca-app/internal/model"
)

// HistoryDir is the folder of the scan history, next to the result file.
func HistoryDir(resultFile string) string {
	return filepath.Join(filepath.Dir(resultFile), "scan-history")
}

// HistoryFile is the file of one candle in the history: one for each daily candle and one for each 4-hour candle.
func HistoryFile(dir, candle string, h4 bool) string {
	if IsCombined(candle) {
		return filepath.Join(dir, candle+".json") // one file for each day, the last run of the day wins
	}
	frame := "daily"
	if h4 {
		frame = "h4"
	}
	return filepath.Join(dir, strings.ReplaceAll(candle, ":", "")+"-"+frame+".json")
}

// saveHistory keeps each strategy scan under its newest candle, for the analysis of the signals and of the
// ratings later. A later scan of the same candle replaces the file, so the scan after the close wins.
// ponytail: one file per candle, about 500 a year with the 4-hour scans; a database when that is too many.
func saveHistory(opts Options, s model.ScanStatus) error {
	if s.Candle == "" {
		return nil
	}
	if err := Save(HistoryFile(HistoryDir(opts.ResultFile), s.Candle, opts.H4), s); err != nil {
		return err
	}
	if opts.OutcomesFile == "" {
		return nil
	}
	return outcomes.Record(opts.OutcomesFile, s, dayOf(s.Candle))
}
