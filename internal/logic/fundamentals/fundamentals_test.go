package fundamentals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"alpaca-app/internal/model"
)

// The fixtures are parts of real answers for EODHD's public demo key, of 2026-12-20.
func load(t *testing.T, name string) *Company {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var in eodhdCompany
	if err := json.Unmarshal(data, &in); err != nil {
		t.Fatal(err)
	}
	return in.company(strings.ToUpper(name), time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC))
}

func TestCompany(t *testing.T) {
	c := load(t, "msft")
	if c.Industry != "Software - Infrastructure" || c.Currency != "USD" || len(c.Quarters) != keepQuarters || c.PEG == nil || *c.PEG != 1.4334 {
		t.Fatalf("%+v", c)
	}
	q := c.Quarters[0]
	if q.End != "2026-09-30" || q.Report != "2026-10-28" || *q.Revenue != 92279e6 || *q.NetIncome != 36629e6 || *q.FCF != 18633e6 || *q.Shares != 7446e6 {
		t.Errorf("last quarter: %+v", q)
	}
	eps := 0.0
	for _, q := range c.Quarters[:4] {
		eps += *q.NetIncome / *q.Shares
	}
	if math.Abs(eps-*c.EPS) > 0.05 {
		t.Errorf("our EPS %.2f, the provider's %.2f", eps, *c.EPS)
	}
	// The fiscal year ends on 2027-06-30, in 192 days; the rest of the 12 months is in the next one.
	want := 192.0/365*20.0825 + 173.0/365*24.2758
	if c.ForwardEPS == nil || math.Abs(*c.ForwardEPS-want) > 0.001 {
		t.Errorf("forward EPS %v, want %.4f", c.ForwardEPS, want)
	}
}

func TestEmptyParts(t *testing.T) {
	var in eodhdCompany
	err := json.Unmarshal([]byte(`{"General":{"Name":"X","Industry":"Software—Application"},"Highlights":{"PEGRatio":0,"EarningsShare":null},"Earnings":[],"outstandingShares":{"quarterly":[]},"Financials":{"Income_Statement":{"currency_symbol":"USD","quarterly":{"2026-09-30":{"totalRevenue":"NA","netIncome":"-5.5"}}},"Cash_Flow":[]}}`), &in)
	if err != nil {
		t.Fatal(err)
	}
	c := in.company("X", time.Now())
	if c.PEG != nil || c.EPS != nil || c.ForwardEPS != nil || c.Industry != "Software - Application" || len(c.Quarters) != 1 {
		t.Fatalf("%+v", c)
	}
	if q := c.Quarters[0]; q.Revenue != nil || *q.NetIncome != -5.5 || q.FCF != nil || q.Shares != nil || q.Report != "" {
		t.Errorf("%+v", q)
	}
}

func TestForwardEPS(t *testing.T) {
	now := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	if got := forwardEPS(map[string]float64{"2025-12-31": 1, "2026-12-31": 2}, now); got != nil {
		t.Errorf("without the next year: got %v", *got)
	}
	if got := forwardEPS(map[string]float64{"2027-12-31": 3}, now); got == nil || *got != 3 {
		t.Errorf("a full year ahead: got %v", got)
	}
}

func TestAddPrices(t *testing.T) {
	c := &Company{Quarters: []Quarter{{Report: "2026-10-28"}, {Report: "2026-07-29"}, {}}}
	addPrices(c, []model.Candle{{Time: "2026-06-01", Close: 1}, {Time: "2026-10-26", Close: 7}, {Time: "2026-11-02", Close: 8}})
	if c.Quarters[0].Price == nil || *c.Quarters[0].Price != 7 || c.Quarters[1].Price != nil || c.Quarters[2].Price != nil {
		t.Errorf("%+v", c.Quarters)
	}
}

// The key must not get into an error, because errors go to the log.
func TestKeyIsSecret(t *testing.T) {
	const key = "SECRETKEY"
	for _, status := range []int{401, 402, 500} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) }))
		_, err := EODHD{Key: key, Base: s.URL}.Company(t.Context(), "A")
		if err == nil || strings.Contains(err.Error(), key) || errors.Is(err, ErrStop) != (status != 500) {
			t.Errorf("status %d: %v", status, err)
		}
		s.Close()
	}
	if _, err := (EODHD{Key: key, Base: "http://127.0.0.1:1"}).Company(t.Context(), "A"); err == nil || strings.Contains(err.Error(), key) {
		t.Errorf("no connection: %v", err)
	}
}

type fake struct {
	mu    sync.Mutex
	calls []string
	quota int
}

func (f *fake) Symbols(context.Context) ([]string, error) {
	return []string{"A", "B", "BAD", "OTC"}, nil
}
func (f *fake) Company(_ context.Context, s string) (*Company, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) >= f.quota {
		return nil, fmt.Errorf("%w: status 402", ErrStop)
	}
	f.calls = append(f.calls, s)
	if s == "BAD" {
		return nil, ErrNoData
	}
	return &Company{Symbol: s, FetchedAt: time.Now()}, nil
}

func TestRefresh(t *testing.T) {
	p := &fake{quota: 0}
	r := &Refresher{
		File: t.TempDir() + "/f.json", Provider: p, pace: 1,
		Listed: func(context.Context) ([]string, error) { return []string{"B", "A", "BAD", "ETF"}, nil },
		Weekly: func(context.Context, []string, int) (map[string][]model.Candle, error) { return nil, nil },
	}
	if err := r.Refresh(t.Context()); !errors.Is(err, ErrStop) || !r.Status().Failed {
		t.Fatalf("no quota: %v, %+v", err, r.Status())
	}
	p.quota = 10
	r2 := &Refresher{File: r.File, Provider: p, Listed: r.Listed, Weekly: r.Weekly, pace: 1}
	if err := r2.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	st := r2.Status()
	if st.Companies != 2 || st.CompletedAt == nil || len(p.calls) != 3 {
		t.Fatalf("%+v, calls %v", st, p.calls)
	}
	r3 := &Refresher{File: r.File, Provider: r2.Provider, Listed: r.Listed, Weekly: r.Weekly, pace: 1}
	if err := r3.Refresh(t.Context()); err != nil || len(p.calls) != 3 {
		t.Errorf("a second refresh in the same week: %v, calls %v", err, p.calls)
	}
}
