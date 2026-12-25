package lists

import (
	"os"
	"slices"
	"testing"
)

func plain(symbols ...string) (out []Item) {
	for _, s := range symbols {
		out = append(out, Item{Symbol: s})
	}
	return out
}

func TestParse(t *testing.T) {
	for name, c := range map[string]struct {
		text    string
		want    []Item
		skipped []string
	}{
		"lines":         {"IRT\r\ncpt\n\nBRK.B\n", plain("IRT", "CPT", "BRK.B"), nil},
		"tradingview":   {"###MY BANKS,NYSE:A,NASDAQ:AAPL", plain("A", "AAPL"), nil},
		"screener":      {"\ufeff\"Ticker\",\"Name Short\",\"Price\"\n\"AAPL\",\"Apple, Inc\",337.76\n\"GOOG.M\",\"Alphabet\",1\n", plain("AAPL", "GOOG.M"), nil},
		"header":        {"Symbol\nVZ\n", plain("VZ"), nil},
		"not a symbol":  {"VZ, 12.5 <b>", plain("VZ"), []string{"12.5", "<B>"}},
		"spaces, semis": {"VZ T;KO", plain("VZ", "T", "KO"), nil},
		"alerts log": {"Alert ID,Ticker,Name,Description,Time,Webhook status\n63,\"BATS:IRT, 1D\",,\"a, b\",2026-12-24T17:59:50Z,\n63,\"BATS:VZ, 1D\",,x,2026-12-23T14:35:39Z,\n",
			[]Item{{Symbol: "IRT", Date: "2026-12-24T17:59:50Z"}, {Symbol: "VZ", Date: "2026-12-23T14:35:39Z"}}, nil},
		"dates": {"AAA,2026-12-18 15:00\nBBB\nCCC 2026-07-01 15:00:30\n\"DDD\",\"2026-12-18\"\nEEE,2026-12-18T15:00-05:00", // Israel: +2 in winter, +3 in summer
			[]Item{{Symbol: "AAA", Date: "2026-12-18T13:00:00Z"}, {Symbol: "BBB", Date: ""}, {Symbol: "CCC", Date: "2026-07-01T12:00:30Z"}, {Symbol: "DDD", Date: "2026-12-18"}, {Symbol: "EEE", Date: "2026-12-18T20:00:00Z"}}, nil},
		"bad date": {"AAA,2026-13-45 15:00", plain("AAA"), []string{"2026-13-45 15:00"}},
	} {
		got, skipped, err := parse(c.text)
		if err != nil || !slices.Equal(got, c.want) || !slices.Equal(skipped, c.skipped) {
			t.Errorf("%s: got %v, skipped %v, %v", name, got, skipped, err)
		}
	}
	if _, _, err := parse("1 2"); err == nil {
		t.Error("no symbols: want an error")
	}
}

func TestMerge(t *testing.T) {
	got := merge(plain("VZ", "KO"), []Item{{Symbol: "VZ", Date: "2026-12-23"}, {Symbol: "VZ", Date: "2026-12-22"}, {Symbol: "VZ", Date: "2026-12-23"}, {Symbol: "VZ", Date: ""}, {Symbol: "T", Date: ""}, {Symbol: "T", Date: ""}})
	want := []Item{{Symbol: "VZ", Date: "2026-12-23"}, {Symbol: "KO", Date: ""}, {Symbol: "VZ", Date: "2026-12-22"}, {Symbol: "T", Date: ""}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestOldFile(t *testing.T) {
	path := t.TempDir() + "/lists.json"
	if err := os.WriteFile(path, []byte(`{"a": ["VZ", {"symbol": "KO", "date": "2026-12-18"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if all, err := Load(path); err != nil || !slices.Equal(all["a"], []Item{{Symbol: "VZ", Date: ""}, {Symbol: "KO", Date: "2026-12-18"}}) {
		t.Fatalf("got %v, %v", all, err)
	}
}

func TestBrokenFile(t *testing.T) {
	path := t.TempDir() + "/lists.json"
	if err := os.WriteFile(path, []byte(`{"a": [`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Create(path, "b", "VZ"); err == nil || Delete(path, "a") == nil {
		t.Fatal("want errors")
	}
	if data, _ := os.ReadFile(path); string(data) != `{"a": [` {
		t.Fatalf("the broken file was changed: %s", data)
	}
}

func TestScanItems(t *testing.T) {
	path := t.TempDir() + "/lists.json"
	buy := Item{Symbol: "akam", Date: "2026-12-24", Signal: "buy", Quality: 4}
	got, _, err := Create(path, "scan", "", buy, Item{Symbol: "ZETA", Date: "2026-12-24", Signal: "exit"})
	if err != nil || len(got) != 2 || got[0] != (Item{Symbol: "AKAM", Date: "2026-12-24", Signal: "buy", Quality: 4}) {
		t.Fatalf("%v %v", got, err)
	}
	// The same day again with a new quality replaces the item; a plain text adds no copy.
	got, _, err = Add(path, "scan", "AKAM,2026-12-24", Item{Symbol: "AKAM", Date: "2026-12-24", Signal: "buy", Quality: 5})
	if err != nil || len(got) != 2 || got[0].Quality != 5 {
		t.Fatalf("%v %v", got, err)
	}
	if _, _, err := Add(path, "scan", "", Item{Symbol: "AKAM", Signal: "short"}); err == nil {
		t.Error("a wrong signal must fail")
	}
	if _, _, err := Add(path, "scan", ""); err == nil {
		t.Error("nothing to add must fail")
	}
	if err := Remove(path, "scan", Item{Symbol: "AKAM", Date: "2026-12-24"}); err != nil {
		t.Fatal(err)
	}
	if all, _ := Load(path); len(all["scan"]) != 1 || all["scan"][0].Symbol != "ZETA" {
		t.Errorf("remove: %v", all["scan"])
	}
}

func TestExclude(t *testing.T) {
	dir := t.TempDir()
	path, excl := dir+"/lists.json", dir+"/excluded.json"
	Create(path, "a", "AKAM,2026-12-24\nAKAM,2026-12-18\nVZ")
	Create(path, "b", "akam ko")
	got, err := Exclude(path, excl, " akam ")
	if err != nil || !slices.Equal(got, []string{"AKAM"}) {
		t.Fatalf("%v %v", got, err)
	}
	if got, _ = Exclude(path, excl, "CCL"); !slices.Equal(got, []string{"AKAM", "CCL"}) {
		t.Errorf("second: %v", got)
	}
	all, _ := Load(path)
	if !slices.Equal(all["a"], plain("VZ")) || !slices.Equal(all["b"], plain("KO")) {
		t.Errorf("lists: %v", all)
	}
	if _, err := Exclude(path, excl, "1 2"); err == nil {
		t.Error("a bad symbol must fail")
	}
	if got, _ = Restore(excl, "AKAM"); !slices.Equal(got, []string{"CCL"}) {
		t.Errorf("restore: %v", got)
	}
	if got, _ := Excluded(dir + "/none.json"); len(got) != 0 {
		t.Errorf("no file: %v", got)
	}
}
