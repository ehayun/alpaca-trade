package lists

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/frame/g"

	"alpaca-app/internal/logic/jsonfile"
)

const msgBadSymbol = "סימול המניה אינו תקין"

// ExcludedFile is the file of the excluded symbols.
func ExcludedFile(ctx context.Context) string {
	return g.Cfg().MustGet(ctx, "lists.excludedFile", "data/excluded.json").String()
}

// Excluded returns the symbols that the scanner does not scan, sorted; empty when there is no file yet.
func Excluded(path string) ([]string, error) {
	out := []string{}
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
		out = []string{}
	}
	return out, nil
}

// Exclude removes a symbol from all lists of listsPath, with all its dates, and adds it to the excluded symbols of
// path. It returns the excluded symbols.
func Exclude(listsPath, path, symbol string) ([]string, error) {
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	if !symbolRe.MatchString(symbol) {
		return nil, userErr(msgBadSymbol)
	}
	err := change(listsPath, func(all map[string][]Item) error {
		for name, items := range all {
			all[name] = slices.DeleteFunc(items, func(i Item) bool { return i.Symbol == symbol })
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return changeExcluded(path, func(out []string) []string {
		if slices.Contains(out, symbol) {
			return out
		}
		out = append(out, symbol)
		slices.Sort(out)
		return out
	})
}

// Restore lets the scanner scan a symbol again. The items that Exclude removed from the lists do not come back.
func Restore(path, symbol string) ([]string, error) {
	return changeExcluded(path, func(out []string) []string {
		return slices.DeleteFunc(out, func(s string) bool { return s == symbol })
	})
}

func changeExcluded(path string, edit func([]string) []string) ([]string, error) {
	mu.Lock()
	defer mu.Unlock()
	out, err := Excluded(path)
	if err != nil {
		return nil, err
	}
	out = edit(out)
	return out, jsonfile.Write(path, out)
}
