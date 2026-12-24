package engine

import (
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"alpaca-app/internal/model"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestAccountGuard(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		ok   bool
	}{
		{"no keys", map[string]string{"APCA_API_KEY_ID": "P"}, false},
		{"half", map[string]string{EnvKey: "E"}, false},
		{"paper key", map[string]string{EnvKey: "P", EnvSecret: "ES", "APCA_API_KEY_ID": "P"}, false},
		{"live key", map[string]string{EnvKey: "E", EnvSecret: "ES", "APCA_LIVE_API_KEY_ID": "E"}, false},
		{"live secret", map[string]string{EnvKey: "E", EnvSecret: "LS", "APCA_LIVE_API_SECRET_KEY": "LS"}, false},
		{"own", map[string]string{EnvKey: "E", EnvSecret: "ES", "APCA_API_KEY_ID": "P", "APCA_LIVE_API_KEY_ID": "L"}, true},
	}
	for _, c := range cases {
		cl, q, err := newClient(env(c.env))
		if (err == nil) != c.ok || (cl != nil) != c.ok || (q != nil) != c.ok {
			t.Errorf("%s: client %v, err %v", c.name, cl != nil, err)
		}
	}
	if _, _, err := newClient(env(nil)); err != ErrNoKeys {
		t.Errorf("no keys: %v", err)
	}
	// The URL is fixed in the code, and the engine makes no other trading client.
	src := readSource(t, "account.go")
	if !strings.Contains(src, "BaseURL: trade.PaperURL") || strings.Count(src, "alpaca.NewClient(") != 1 {
		t.Error("the engine client must have the paper URL fixed in the code")
	}
}

func TestBreaker(t *testing.T) {
	p := Defaults
	now := time.Date(2026, 12, 23, 15, 0, 0, 0, time.UTC)
	b := Breaker{}
	steps := []struct {
		h    Health
		day  string
		want Level
	}{
		{Health{DayPct: -1}, "d1", Green},
		{Health{DayPct: -2.1}, "d1", Yellow},
		{Health{DayPct: -1}, "d1", Yellow}, // a level only goes up during a day
		{Health{SlipBps: 20}, "d1", Orange},
		{Health{}, "d2", Green}, // a new day
		{Health{HighVol: true}, "d2", Yellow},
		{Health{DayPct: -4.5}, "d2", Orange},
		{Health{WeekPct: -6}, "d2", Red},
		{Health{}, "d3", Red}, // RED stays
	}
	for i, s := range steps {
		b = next(b, s.h, p, s.day, now)
		if b.Level != s.want {
			t.Fatalf("step %d: %s, want %s (%s)", i, b.Level, s.want, b.Reason)
		}
	}
	for _, h := range []Health{{FeedAge: 3 * time.Minute}, {DesyncRun: 3}, {Panic: true}} {
		if got := next(Breaker{}, h, p, "d", now).Level; got != Red {
			t.Errorf("%+v: %s, want RED", h, got)
		}
	}
	if Yellow.sizeFactor() != 0.5 || Orange.sizeFactor() != 0 {
		t.Error("size factor")
	}
	var l Level
	if err := l.UnmarshalText([]byte("ORANGE")); err != nil || l != Orange {
		t.Error("level text")
	}
	p.Dir = t.TempDir()
	if writeLock(p, b) != nil || !locked(p) || release(p) != nil || locked(p) || release(p) != nil {
		t.Error("lock file")
	}
}

func TestWalkForward(t *testing.T) {
	s := walkForward(60, 5, 3)
	if len(s) != 5 {
		t.Fatalf("%d folds", len(s))
	}
	for k, f := range s {
		if f.TestStart != (k+1)*10 || f.TrainEnd != f.TestStart-3 || f.TestEnd <= f.TestStart {
			t.Errorf("fold %d: %+v", k, f)
		}
	}
	if s[4].TestEnd != 60 || walkForward(3, 5, 1) != nil {
		t.Error("ends")
	}
	days := make([]string, 60)
	for i := range days {
		days[i] = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i).Format(time.DateOnly)
	}
	p := Defaults
	p.Folds, p.Embargo, p.MinTrade = 5, 3, 2
	trades := []position{
		{EntryDay: days[1], ExitDay: days[5], ReturnPct: 1},
		{EntryDay: days[8], ExitDay: days[12], ReturnPct: 9}, // ends in the test of fold 1: purged from its train
		{EntryDay: days[10], ExitDay: days[14], ReturnPct: 2},
		{EntryDay: days[25], ExitDay: days[27], ReturnPct: -1},
		{EntryDay: days[45], ExitDay: days[46], ReturnPct: 3},
		{EntryDay: days[55], ExitDay: days[58], ReturnPct: 1, Open: true}, // open: not counted
	}
	v := validate(trades, days, p)
	if f := v.Folds[0]; f.TrainN != 1 || f.TrainMean != 1 || f.TestN != 1 || f.TestMean != 2 {
		t.Errorf("fold 1: %+v", f)
	}
	if v.N != 3 || math.Abs(v.Mean-4.0/3) > 1e-9 || v.Passed {
		t.Errorf("validation: %+v", v) // 2 of 5 folds above 0: not passed
	}
}

func candles(prices ...[4]float64) []model.Candle {
	out := make([]model.Candle, len(prices))
	for i, p := range prices {
		out[i] = model.Candle{Time: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i).Format(time.DateOnly),
			Open: p[0], High: p[1], Low: p[2], Close: p[3], Volume: 1000}
	}
	return out
}

func TestFill(t *testing.T) {
	p := Defaults
	p.MissRate, p.SlipMin = 0, 10
	never := func(int) (bool, string) { return false, "" }
	c := candles([4]float64{100, 101, 99, 100}, [4]float64{100, 100.5, 99.995, 100.2}, [4]float64{100, 101, 98, 100})
	e := entry{Sleeve: "A", Symbol: "X", Long: true, Index: 0, c: c, Limit: true, Stop: math.NaN(), Hold: 30, exit: never}
	var st fillStats
	if _, ok := fill(e, p, &st); ok || st.NotReached != 1 { // touched the limit, did not trade through
		t.Errorf("touch filled: %+v", st)
	}
	e.Index = 1 // limit 100.2; the next low 98 trades through
	tr, ok := fill(e, p, &st)
	if !ok || tr.Entry != 100 || !tr.Open { // opened below the limit: the open price
		t.Errorf("trade through: %+v", tr)
	}
	p.MissRate = 1
	if _, ok := fill(e, p, &st); ok || st.Missed != 1 {
		t.Error("queue miss")
	}
	p.MissRate = 0
	// A stop with a gap fills at the open, with slippage.
	c = candles([4]float64{100, 101, 99, 100}, [4]float64{100, 100, 98, 99}, [4]float64{90, 91, 89, 90})
	e = entry{Sleeve: "A", Symbol: "X", Long: true, Index: 0, c: c, Limit: true, Stop: 95, Hold: 30, exit: never}
	tr, ok = fill(e, p, &st)
	want := 90 * (1 - (10+0.05*10000*2/90)/10000)
	if !ok || tr.Reason != "סטופ" || math.Abs(tr.Exit-want) > 1e-9 || tr.ExitIdx != 2 {
		t.Errorf("gap stop: %+v, want exit %v", tr, want)
	}
	// A rule exit on a close fills at the next open; a market entry pays slippage.
	c = candles([4]float64{100, 101, 99, 100}, [4]float64{100, 102, 99, 101}, [4]float64{105, 106, 104, 105}, [4]float64{110, 111, 109, 110})
	e = entry{Sleeve: "B", Symbol: "X", Long: true, Index: 0, c: c, Stop: math.NaN(), Hold: 30, exit: func(j int) (bool, string) { return j == 2, "rule" }}
	tr, ok = fill(e, p, &st)
	if !ok || tr.Reason != "rule" || tr.ExitIdx != 3 || tr.Entry <= 100 || tr.Exit >= 110 {
		t.Errorf("rule exit: %+v", tr)
	}
	// Hold: the most candles.
	e.exit, e.Hold = never, 1
	if tr, _ = fill(e, p, &st); tr.Reason != "זמן" || tr.ExitIdx != 2 {
		t.Errorf("hold: %+v", tr)
	}
}

func TestHysteresis(t *testing.T) {
	p := Defaults
	now := time.Now()
	r := step(Regime{}, QuietTrend, Telemetry{}, p, now)
	if r.Regime != QuietTrend {
		t.Fatal("first run")
	}
	r = step(r, VolExpansion, Telemetry{}, p, now)
	if r.Regime != QuietTrend || r.Candidate != VolExpansion || r.Count != 1 {
		t.Fatalf("one tick: %+v", r)
	}
	r = step(r, MeanRevertChop, Telemetry{}, p, now) // a different candidate starts again
	if r.Regime != QuietTrend || r.Count != 1 {
		t.Fatalf("other candidate: %+v", r)
	}
	r = step(r, MeanRevertChop, Telemetry{}, p, now)
	if r.Regime != MeanRevertChop || r.Candidate != "" || len(r.Invalidated) == 0 {
		t.Fatalf("two ticks: %+v", r)
	}
	if classify(Telemetry{SPYDayPct: -3}, p) != MacroEventRisk || classify(Telemetry{VolRatio: 1.4}, p) != VolExpansion ||
		classify(Telemetry{ADX: 25, VolRatio: 0.9}, p) != QuietTrend || classify(Telemetry{ADX: 10, VolRatio: 0.9}, p) != MeanRevertChop {
		t.Error("classify")
	}
}

func TestAllocate(t *testing.T) {
	p := Defaults
	ok := Validation{Passed: true, Mean: 1, Kelly: 4}
	list := []Sleeve{
		{Name: "A", Regimes: []string{QuietTrend}, Validation: ok, Health: 1},
		{Name: "B", Regimes: []string{MeanRevertChop}, Validation: ok, Health: 1},
		{Name: "D", Regimes: []string{QuietTrend}, Validation: Validation{Passed: false}, Health: 1},
		{Name: "E", Regimes: []string{QuietTrend}, Validation: ok, Health: 0.3},
		{Name: "F", Regimes: []string{QuietTrend}, Validation: Validation{Passed: true, Mean: 1, Kelly: 0.8}, Health: 0.7},
	}
	allocate(list, QuietTrend, p)
	want := []float64{0.35, 0, 0, 0, 0.25 * 0.8 * 0.7}
	for i, s := range list {
		if math.Abs(s.Weight-want[i]) > 1e-9 {
			t.Errorf("%s: weight %v, want %v (%s)", s.Name, s.Weight, want[i], s.Why)
		}
	}
	if list[0].Risk != p.RiskMax || list[4].Risk <= p.RiskMin || list[4].Risk >= p.RiskMax {
		t.Errorf("risk %v %v", list[0].Risk, list[4].Risk)
	}
	if health(5, -1, ok) != 1 || health(20, 0.5, ok) != 0.5 || health(20, 1, Validation{Mean: -1}) != 0 {
		t.Error("health")
	}
}

func readSource(t *testing.T, name string) string {
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestBases(t *testing.T) {
	s := savedState{Week: "2026-52", WeekEquity: 100000} // saved by a version without FirstDay
	v := AccountView{Equity: 52300, LastEquity: 100000} // a new paper account: last_equity is not a close
	setBases(&s, &v, "2026-52", "2026-12-23")
	if v.DayPct != 0 || v.WeekPct != 0 {
		t.Fatalf("first day: %+v", v)
	}
	v = AccountView{Equity: 51000, LastEquity: 52300} // the next day: the real close
	setBases(&s, &v, "2026-52", "2026-12-24")
	if math.Abs(v.DayPct-100*(51000.0/52300-1)) > 1e-9 || math.Abs(v.WeekPct-v.DayPct) > 1e-9 {
		t.Fatalf("next day: %+v", v)
	}
	v = AccountView{Equity: 50000, LastEquity: 51000} // a new week starts from the last close
	setBases(&s, &v, "2026-53", "2026-12-28")
	if s.WeekEquity != 51000 {
		t.Fatalf("new week: %+v", s)
	}
}
