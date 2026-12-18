// Package jsonfile writes the app's small data files.
package jsonfile

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Write saves v to path as JSON. It writes a temp file and renames it, so a reader never sees half a file.
// Two writers of one path must hold a common lock.
func Write(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
