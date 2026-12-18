// Package notes keeps the user's note of each order in one JSON file: Alpaca order id -> text.
package notes

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"strings"
	"sync"

	"alpaca-app/internal/logic/jsonfile"
)

var mu sync.Mutex // one writer at a time: Set reads, changes and writes the whole file

// Load returns all notes; the map is empty when there is no file yet.
func Load(path string) (map[string]string, error) {
	out := map[string]string{}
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
	if out == nil { // the file holds null
		out = map[string]string{}
	}
	return out, nil
}

// Set saves the note of one order; an empty text deletes it.
// A file that cannot be read is an error and stays as it is, so a broken file never loses the other notes.
// ponytail: each save writes the whole file; use a database when there are tens of thousands of notes.
func Set(path, orderID, text string) error {
	mu.Lock()
	defer mu.Unlock()
	all, err := Load(path)
	if err != nil {
		return err
	}
	before := maps.Clone(all)
	if text = strings.TrimSpace(text); text == "" {
		delete(all, orderID)
	} else {
		all[orderID] = text
	}
	if maps.Equal(before, all) {
		return nil
	}
	return jsonfile.Write(path, all)
}
