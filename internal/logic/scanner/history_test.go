package scanner

import (
	"os"
	"path/filepath"
	"testing"

	"alpaca-app/internal/model"
)

func TestSaveHistory(t *testing.T) {
	dir := t.TempDir()
	opts := Options{Strategy: true, H4: true, ResultFile: filepath.Join(dir, "scan.json")}
	s := model.ScanStatus{Candle: "2026-12-18T14:30", Matches: []model.ScanMatch{{Symbol: "AKAM", Signal: model.SignalBuy}}}
	if err := saveHistory(opts, s); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "scan-history", "2026-12-18T1430-h4.json")
	if got, err := Load(path); err != nil || got == nil || got.Matches[0].Symbol != "AKAM" {
		t.Fatalf("%v %+v", err, got)
	}
	opts.Strategy = false // other scans are not kept
	s.Candle = "2026-12-19"
	if err := saveHistory(opts, s); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "scan-history", "2026-12-19-h4.json")); !os.IsNotExist(err) {
		t.Fatalf("a spread scan was kept: %v", err)
	}
}
