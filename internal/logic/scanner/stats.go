package scanner

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"sync"

	"alpaca-app/internal/logic/jsonfile"
	"alpaca-app/internal/model"
)

// maxStats is how many scans the statistics file keeps.
const maxStats = 200

var statsMu sync.Mutex

// LoadStats returns the statistics of the last scans, newest first; none when there is no file.
func LoadStats(path string) ([]model.ScanStat, error) {
	out := []model.ScanStat{}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	return out, json.Unmarshal(data, &out)
}

// addStat puts the statistics of one scan at the top of the file.
func addStat(path string, s model.ScanStat) error {
	statsMu.Lock()
	defer statsMu.Unlock()
	all, err := LoadStats(path)
	if err != nil {
		return err
	}
	all = append([]model.ScanStat{s}, all...)
	return jsonfile.Write(path, all[:min(len(all), maxStats)])
}
