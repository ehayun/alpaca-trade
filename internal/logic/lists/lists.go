// Package lists keeps the user's named lists of symbols in one JSON file: name -> items.
package lists

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // the server can be without a time zone database

	"github.com/gogf/gf/v2/errors/gerror"

	"alpaca-app/internal/consts"
	"alpaca-app/internal/logic/jsonfile"
)

const (
	MsgNoName    = "יש להזין שם לרשימה"
	MsgExists    = "כבר קיימת רשימה בשם הזה"
	MsgNoList    = "הרשימה לא נמצאה"
	MsgNoSymbols = "לא נמצאו סימולי מניות"
	msgBadFile   = "לא ניתן לקרוא את הקובץ"
)

var (
	mu       sync.Mutex // one writer at a time: a change reads and writes the whole file
	symbolRe = regexp.MustCompile(`^[A-Z.]{1,10}$`)
	dateRe   = regexp.MustCompile(`\d{4}-\d\d-\d\d(?:[T ]\d\d:\d\d(?::\d\d(?:\.\d+)?)?(?:Z|[+-]\d\d:\d\d)?)?`)

	symbolHeaders = []string{"ticker", "tickers", "symbol", "symbols", "סימול"}
	dateHeaders   = []string{"time", "date", "datetime", "date time", "תאריך", "זמן"}

	israel = mustLoad("Asia/Jerusalem")
)

// Item is a symbol of a list. Date is empty, a day (YYYY-MM-DD) or a time in UTC (RFC 3339), for example of an
// alert. A symbol can be in a list a number of times, with different dates.
type Item struct {
	Symbol string `json:"symbol"`
	Date   string `json:"date,omitempty"`
}

// UnmarshalJSON also reads a plain string, which is a symbol without a date: the first version of the file.
func (i *Item) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		*i = Item{}
		return json.Unmarshal(data, &i.Symbol)
	}
	type plain Item
	return json.Unmarshal(data, (*plain)(i))
}

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

func userErr(msg string) error { return gerror.NewCode(consts.CodeUser, msg) }

// Load returns all lists; the map is empty when there is no file yet.
func Load(path string) (map[string][]Item, error) {
	out := map[string][]Item{}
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
		out = map[string][]Item{}
	}
	return out, nil
}

// Create makes a new list from a text (see parse); an empty text makes an empty list.
func Create(path, name, text string) (items []Item, skipped []string, err error) {
	if name = strings.TrimSpace(name); name == "" {
		return nil, nil, userErr(MsgNoName)
	}
	var added []Item
	skipped = []string{}
	if strings.TrimSpace(text) != "" {
		if added, skipped, err = parse(text); err != nil {
			return nil, nil, err
		}
	}
	items = merge([]Item{}, added)
	return items, skipped, change(path, func(all map[string][]Item) error {
		if _, ok := all[name]; ok {
			return userErr(MsgExists)
		}
		all[name] = items
		return nil
	})
}

// Add adds the symbols of a text to a list and returns the whole list.
func Add(path, name, text string) (items []Item, skipped []string, err error) {
	added, skipped, err := parse(text)
	if err != nil {
		return nil, nil, err
	}
	err = change(path, func(all map[string][]Item) error {
		old, ok := all[name]
		if !ok {
			return userErr(MsgNoList)
		}
		items = merge(old, added)
		all[name] = items
		return nil
	})
	return items, skipped, err
}

// merge adds items to a list. A symbol with a new date is a new item, but it first fills an item that has no date.
// A symbol without a date is added only when the list does not have the symbol.
// ponytail: it searches the list for each item; use a map when a list has tens of thousands of items.
func merge(items, added []Item) []Item {
	for _, a := range added {
		same := func(i Item) bool { return i.Symbol == a.Symbol && (a.Date == "" || i.Date == a.Date) }
		if slices.ContainsFunc(items, same) {
			continue
		}
		if at := slices.Index(items, Item{Symbol: a.Symbol}); at >= 0 {
			items[at] = a
		} else {
			items = append(items, a)
		}
	}
	return items
}

// Remove removes one item from a list.
func Remove(path, name string, item Item) error {
	return change(path, func(all map[string][]Item) error {
		if _, ok := all[name]; !ok {
			return userErr(MsgNoList)
		}
		all[name] = slices.DeleteFunc(all[name], func(i Item) bool { return i == item })
		return nil
	})
}

func Delete(path, name string) error {
	return change(path, func(all map[string][]Item) error {
		delete(all, name)
		return nil
	})
}

// change does not write when the file cannot be read, so a broken file never loses the other lists.
func change(path string, edit func(map[string][]Item) error) error {
	mu.Lock()
	defer mu.Unlock()
	all, err := Load(path)
	if err != nil {
		return err
	}
	if err := edit(all); err != nil {
		return err
	}
	return jsonfile.Write(path, all)
}

// parse reads the symbols of a text, in the order of the text. The text is a CSV with a Ticker or Symbol column and
// maybe a Time or Date column (a TradingView export or alerts log), or plain symbols with commas, spaces or new
// lines between them, each with a date after it or without one: "AAA,2026-12-18 15:00". "NYSE:A" gives A.
// skipped are the values that are not a symbol or a date. A text without symbols is an error.
func parse(text string) (items []Item, skipped []string, err error) {
	raw, err := split(strings.TrimPrefix(text, "\ufeff"))
	if err != nil {
		return nil, nil, userErr(msgBadFile)
	}
	skipped = []string{}
	skip := func(v string) {
		if !slices.Contains(skipped, v) {
			skipped = append(skipped, v)
		}
	}
	for _, r := range raw {
		s := strings.ToUpper(strings.Trim(r.Symbol, "\"' "))
		s = s[strings.LastIndex(s, ":")+1:]
		date, ok := parseDate(r.Date)
		if !ok {
			skip(r.Date)
		}
		if symbolRe.MatchString(s) {
			items = append(items, Item{Symbol: s, Date: date})
		} else if s != "" {
			skip(s)
		}
	}
	if len(items) == 0 {
		return nil, nil, userErr(MsgNoSymbols)
	}
	return items, skipped, nil
}

// parseDate changes a date to the format of Item. A time without a zone is in Israel time, as the page shows it.
func parseDate(text string) (date string, ok bool) {
	text = strings.Replace(strings.TrimSpace(text), " ", "T", 1)
	if text == "" {
		return "", true
	}
	if _, err := time.Parse(time.DateOnly, text); err == nil {
		return text, true
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04Z07:00", "2006-01-02T15:04:05", "2006-01-02T15:04"} {
		if t, err := time.ParseInLocation(layout, text, israel); err == nil {
			return t.UTC().Format(time.RFC3339), true
		}
	}
	return "", false
}

// split finds the values of a text; they are not checked.
func split(text string) ([]Item, error) {
	r := csv.NewReader(strings.NewReader(text))
	r.FieldsPerRecord, r.LazyQuotes = -1, true
	header, _ := r.Read() // an error here only means that the text is not a CSV
	column := func(names []string) int {
		return slices.IndexFunc(header, func(h string) bool {
			return slices.Contains(names, strings.ToLower(strings.TrimSpace(h)))
		})
	}
	col, dateCol := column(symbolHeaders), column(dateHeaders)
	if col < 0 {
		return splitPlain(text), nil
	}
	var out []Item
	for {
		rec, err := r.Read()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		if col >= len(rec) {
			continue
		}
		var i Item
		i.Symbol, _, _ = strings.Cut(rec[col], ",") // the alerts log has "BATS:IRT, 1D"
		if dateCol >= 0 && dateCol < len(rec) {
			i.Date = rec[dateCol]
		}
		out = append(out, i)
	}
}

func splitPlain(text string) (out []Item) {
	symbols := func(s string) {
		for _, f := range strings.Fields(s) {
			if f = strings.Trim(f, "\"'"); f != "" {
				out = append(out, Item{Symbol: f})
			}
		}
	}
	for _, f := range strings.FieldsFunc(text, func(c rune) bool { return strings.ContainsRune(",;\t\r\n", c) }) {
		if strings.HasPrefix(strings.TrimSpace(f), "###") { // the title of a section in a TradingView list
			continue
		}
		for at := dateRe.FindStringIndex(f); at != nil; at = dateRe.FindStringIndex(f) {
			symbols(f[:at[0]])
			if n := len(out); n > 0 && out[n-1].Date == "" {
				out[n-1].Date = f[at[0]:at[1]]
			} else {
				out = append(out, Item{Symbol: f[at[0]:at[1]]}) // a date without a symbol: parse skips it
			}
			f = f[at[1]:]
		}
		symbols(f)
	}
	return out
}
