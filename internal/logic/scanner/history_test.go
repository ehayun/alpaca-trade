package scanner

import (
	"os"
	"path/filepath"
	"testing"

	"alpaca-app/internal/model"
)

func TestSaveHistory(t *testing.T) {
	dir := t.TempDir()
	opts := Options{H4: true, ResultFile: filepath.Join(dir, "scan.json")}
	s := model.ScanStatus{Candle: "2026-12-18T14:30", Matches: []model.ScanMatch{{Symbol: "AKAM", Signal: model.SignalBuy}}}
	if err := saveHistory(opts, s); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "scan-history", "2026-12-18T1430-h4.json")
	if got, err := Load(path); err != nil || got == nil || got.Matches[0].Symbol != "AKAM" {
		t.Fatalf("%v %+v", err, got)
	}
	s.Candle = "" // a scan without a candle is not kept
	if err := saveHistory(opts, s); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "scan-history", "-h4.json")); !os.IsNotExist(err) {
		t.Fatalf("a scan without a candle was kept: %v", err)
	}
}
