package valuation

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gfile"

	"alpaca-app/internal/logic/fundamentals"
)

var now = time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)

// testRules are the real ones, so the tests check config.yaml too.
func testRules(t *testing.T) (r Rules) {
	t.Helper()
	j, err := gjson.LoadContent(gfile.GetBytes("../../../manifest/config/config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := j.Get("valuation").Scan(&r); err != nil || r.MinIndustry != 5 || len(r.CyclicalIndustries) < 5 {
		t.Fatalf("%v: %+v", err, r)
	}
	return r
}

func p(v float64) *float64 { return &v }

// company has 24 quarters with EPS 1.25 (5 a year; the year before 4) at 100 million shares, and an average P/E
// of 20. At a price of 50 its P/E is 10, and its score in a group with a median of 20 is 5.
func company(symbol string) *fundamentals.Company {
	c := &fundamentals.Company{
		Symbol: symbol, Name: symbol, Sector: "Technology", Industry: "Software - Application", Currency: "USD",
		EPS: p(5), ForwardEPS: p(6.25), PEG: p(0.9), FetchedAt: now,
	}
	end := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	for i := range 24 {
		eps := 1.25
		if i >= 4 {
			eps = 1
		}
		c.Quarters = append(c.Quarters, fundamentals.Quarter{
			End: end.AddDate(0, -3*i+1, -1).Format(time.DateOnly), Revenue: p(1000e6 - float64(i)*10e6),
			NetIncome: p(eps * 100e6), FCF: p(eps * 80e6), Shares: p(100e6), Price: p(80),
		})
	}
	return c
}

// screen runs the rules on c at a price of 50 with 6 peers at a P/E of 20 (P/S 2.5), and gives the result of c only.
func screen(t *testing.T, c *fundamentals.Company, peers int) *Result {
	t.Helper()
	all, quotes := []*fundamentals.Company{c}, map[string]Quote{c.Symbol: {Price: 50, Day: "2026-12-18", Volume: 1e6}}
	for i := range peers {
		peer := company(fmt.Sprint("PEER", i))
		peer.Sector, peer.Industry = c.Sector, c.Industry
		all, quotes[peer.Symbol] = append(all, peer), Quote{Price: 100, Day: "2026-12-18"}
	}
	res := testRules(t).Screen(all, quotes, now)
	res.Rows = slices.DeleteFunc(res.Rows, func(r Row) bool { return r.Symbol != c.Symbol })
	return res
}

func TestProfit(t *testing.T) {
	type C = fundamentals.Company
	setEPS := func(c *C, from, to int, eps float64) {
		for i := from; i < to; i++ {
			c.Quarters[i].NetIncome = p(eps * 100e6)
		}
	}
	setFCF := func(c *C, fcf float64) {
		for i := range c.Quarters {
			c.Quarters[i].FCF = p(fcf)
		}
	}
	cyclical := func(c *C) { // P/E 10 against an average of 80: a possible peak
		c.Industry = "Semiconductors"
		for i := range c.Quarters {
			c.Quarters[i].Price = p(400)
		}
	}
	tests := []struct {
		name    string
		change  func(c *C)
		peers   int
		points  []int // nil = not in the table
		warn    []string
		trap    string
		missing string
	}{
		{name: "all points", peers: 6, points: []int{1, 2, 3, 4, 5}},
		{name: "step 3: below the median, not below 0.7 of it", peers: 6, change: func(c *C) { // P/E 16 of 20
			setEPS(c, 0, 4, 0.78125)
			setEPS(c, 4, 24, 0.5)
			c.EPS, c.ForwardEPS = p(3.125), p(4)
		}, points: []int{2, 3, 4, 5}},
		{name: "step 3: above the median", peers: 6, change: func(c *C) {
			setEPS(c, 0, 4, 0.5)
			c.EPS, c.ForwardEPS = p(2), p(2.5)
		}},
		{name: "step 3: a small industry", peers: 3, points: []int{2, 3, 4, 5}, warn: []string{WarnSmall}},
		{name: "step 4: above its average", peers: 6, change: func(c *C) {
			for i := range c.Quarters {
				c.Quarters[i].Price = p(30)
			}
		}, points: []int{1, 3, 4, 5}},
		{name: "step 4: a short history", peers: 6, change: func(c *C) { c.Quarters = c.Quarters[:12] },
			points: []int{1, 3, 4, 5}, warn: []string{WarnNoAverage}},
		{name: "step 5: the same profit", peers: 6, change: func(c *C) { c.ForwardEPS = p(5) }, points: []int{1, 2, 4, 5}},
		{name: "step 5: a lower profit", peers: 6, change: func(c *C) { c.ForwardEPS = p(4.5) }},
		{name: "step 5: a loss ahead", peers: 6, change: func(c *C) { c.ForwardEPS = p(-1) }},
		{name: "step 5: no estimate", peers: 6, change: func(c *C) { c.ForwardEPS = nil },
			points: []int{1, 2, 4, 5}, warn: []string{WarnNoForward}},
		{name: "step 6: the last quarter did not grow", peers: 6, change: func(c *C) {
			c.Quarters[0].NetIncome, c.Quarters[1].NetIncome = p(90e6), p(160e6)
		}, points: []int{1, 2, 4, 5}, warn: []string{WarnUnconfirmed}},
		{name: "step 6: the year did not grow", peers: 6, change: func(c *C) { setEPS(c, 5, 8, 2) },
			points: []int{1, 2, 4, 5}, warn: []string{WarnUnconfirmed}},
		{name: "step 6: no year before", peers: 6, change: func(c *C) { c.Quarters[6].NetIncome = nil },
			points: []int{1, 2, 4, 5}, warn: []string{WarnNoGrowth}},
		{name: "point 4: a high PEG", peers: 6, change: func(c *C) { c.PEG = p(1.1) }, points: []int{1, 2, 3, 5}},
		{name: "point 4: no PEG", peers: 6, change: func(c *C) { c.PEG = nil }, points: []int{1, 2, 3, 5}, warn: []string{WarnNoPEG}},
		{name: "point 5: no FCF", peers: 6, change: func(c *C) { c.Quarters[2].FCF = nil }, points: []int{1, 2, 3, 4}, warn: []string{WarnNoFCF}},
		{name: "one-off profit", peers: 6, change: func(c *C) { setFCF(c, 60e6) }, points: []int{2, 3, 4, 5}, warn: []string{WarnOneOff}},
		{name: "one-off profit with a negative FCF", peers: 6, change: func(c *C) { setFCF(c, -1e6) }, points: []int{2, 3, 4}, warn: []string{WarnOneOff}},
		{name: "one-off profit takes it out", peers: 6, change: func(c *C) { setFCF(c, -1e6); c.PEG = p(2) }, trap: TrapOneOff},
		{name: "low score", peers: 6, change: func(c *C) { c.ForwardEPS, c.PEG = p(5), p(2); setFCF(c, 5e6) }},
		{name: "bank", peers: 6, change: func(c *C) { c.Sector = "Financial Services" }, points: []int{1, 2, 3, 4, 5}, warn: []string{WarnFinance}},
		{name: "peak: the cyclical P/E is used", peers: 6, change: cyclical, points: []int{1, 2, 3, 4, 5}, warn: []string{WarnCycle}},
		{name: "peak: the revenue fell", peers: 6, change: func(c *C) { cyclical(c); c.Quarters[0].Revenue = p(900e6) }, trap: TrapCycle},
		{name: "peak: expensive over the cycle", peers: 6, change: func(c *C) { cyclical(c); setEPS(c, 8, 20, 0.1) }},
		{name: "the same P/E in another industry is no peak", peers: 6, change: func(c *C) { cyclical(c); c.Industry = "Software - Application" },
			points: []int{1, 2, 3, 4, 5}},
		{name: "peak: no 5 years", peers: 6, change: func(c *C) { cyclical(c); c.Quarters = c.Quarters[:18] }, missing: MissCycle},
		{name: "currency", peers: 6, change: func(c *C) { c.Currency = "TWD" }, missing: MissCurrency},
		{name: "a quarter is missing", peers: 6, change: func(c *C) { c.Quarters = slices.Delete(c.Quarters, 1, 2) }, missing: MissEPS},
		{name: "an old report", peers: 6, change: func(c *C) { c.Quarters = c.Quarters[2:] }, missing: MissOld},
		{name: "another number of shares", peers: 6, change: func(c *C) { c.EPS = p(25) }, missing: MissMismatch},
		{name: "no industry", peers: 0, change: func(c *C) { c.Industry = "" }, missing: MissIndustry},
	}
	for _, tt := range tests {
		c := company("X")
		if tt.change != nil {
			tt.change(c)
		}
		res := screen(t, c, tt.peers)
		var points []int
		warn, trap, missing := []string{}, "", ""
		for _, r := range res.Rows {
			points, warn = r.Points, r.Warnings
			if r.Score != len(points) {
				t.Errorf("%s: score %d of %v", tt.name, r.Score, points)
			}
		}
		for _, o := range res.Traps {
			trap = o.Reason
		}
		for _, o := range res.Missing {
			missing = o.Reason
		}
		if !slices.Equal(points, tt.points) || !slices.Equal(warn, append([]string{}, tt.warn...)) || trap != tt.trap || missing != tt.missing {
			t.Errorf("%s: points %v, warnings %v, trap %q, missing %q", tt.name, points, warn, trap, missing)
		}
	}
}

func TestLowYield(t *testing.T) {
	c := company("X")
	for i := range c.Quarters {
		c.Quarters[i].Shares, c.Quarters[i].NetIncome = p(1000e6), p(*c.Quarters[i].NetIncome*10)
		c.Quarters[i].FCF = p(370e6) // 1.48 of 50 billion
	}
	res := screen(t, c, 6)
	if len(res.Rows) != 1 || slices.Contains(res.Rows[0].Points, 5) || math.Abs(*res.Rows[0].FCFYield-0.0296) > 1e-9 {
		t.Errorf("%+v", res.Rows)
	}
}

// Step 7: a P/E of 50 in a group with a median of 100.
func TestHighPE(t *testing.T) {
	for _, tt := range []struct {
		name                 string
		forward, growth, peg float64
		in                   bool
	}{
		{"in", 2, 0.25, 1.5, true}, {"forward P/E", 1.9, 0.25, 1.5, false},
		{"growth", 2, 0.24, 1.5, false}, {"PEG", 2, 0.25, 1.6, false},
	} {
		c := company("X")
		c.EPS, c.ForwardEPS, c.PEG = p(1), p(tt.forward), p(tt.peg)
		for i := range c.Quarters {
			q := &c.Quarters[i]
			q.NetIncome, q.FCF, q.Revenue = p(25e6), p(40e6), p(1000e6)
			if i >= 4 {
				q.NetIncome, q.Revenue = p(20e6), p(1000e6/(1+tt.growth))
			}
		}
		all, quotes := []*fundamentals.Company{c}, map[string]Quote{"X": {Price: 50, Day: "2026-12-18"}}
		for i := range 6 {
			peer := company(fmt.Sprint("PEER", i))
			all, quotes[peer.Symbol] = append(all, peer), Quote{Price: 500, Day: "2026-12-18"}
		}
		res := testRules(t).Screen(all, quotes, now)
		if got := slices.ContainsFunc(res.Rows, func(r Row) bool { return r.Symbol == "X" }); got != tt.in {
			t.Errorf("%s: in the table: %v", tt.name, got)
		}
	}
}

// Step 8: a loss. The peers have a P/S of about 2.5.
func TestLoss(t *testing.T) {
	for _, tt := range []struct {
		name           string
		sales, growth  float64
		margin, before float64
		peers, losses  int
		missing        string
	}{
		{"in", 1000e6, 0.21, -0.1, -0.2, 6, 1, ""},
		{"expensive", 300e6, 0.2, -0.1, -0.2, 6, 0, ""},
		{"slow", 1000e6, 0.19, -0.1, -0.2, 6, 0, ""},
		{"the margin fell", 1000e6, 0.2, -0.2, -0.1, 6, 0, ""},
		{"a small industry", 1000e6, 0.2, -0.1, -0.2, 2, 0, MissPeers},
		{"no revenue", 0, 0.2, -0.1, -0.2, 6, 0, MissRevenue},
	} {
		c := company("X")
		c.EPS = nil
		for i := range c.Quarters {
			q := &c.Quarters[i]
			q.Revenue = p(tt.sales)
			q.NetIncome = p(tt.margin*tt.sales - 1) // no revenue is still a loss
			if i >= 4 {
				q.Revenue = p(tt.sales / (1 + tt.growth))
				q.NetIncome = p(tt.before * *q.Revenue)
			}
		}
		res := screen(t, c, tt.peers)
		missing := ""
		for _, o := range res.Missing {
			missing = o.Reason
		}
		if len(res.Losses) != tt.losses || missing != tt.missing || len(res.Rows) != 0 {
			t.Errorf("%s: losses %+v, missing %q", tt.name, res.Losses, missing)
		}
	}
}

func TestOrderAndQuotes(t *testing.T) {
	r := testRules(t)
	a, b, c, d, e := company("A"), company("B"), company("C"), company("D"), company("E")
	a.PEG, b.PEG, c.PEG = p(0.9), p(0.5), p(3)
	quotes := map[string]Quote{"D": {Price: 50, Day: "2026-12-01"}, "E": {Price: 50, Day: "2026-12-18", Split: true}}
	all := []*fundamentals.Company{a, b, c, d, e}
	for _, s := range all[:3] {
		quotes[s.Symbol] = Quote{Price: 50, Day: "2026-12-18"}
	}
	for i := range 6 {
		peer := company(fmt.Sprint("PEER", i))
		all, quotes[peer.Symbol] = append(all, peer), Quote{Price: 100, Day: "2026-12-18"}
	}
	res := r.Screen(all, quotes, now)
	var order []string
	for _, r := range res.Rows {
		order = append(order, r.Symbol)
	}
	if !slices.Equal(order, []string{"B", "A", "C"}) {
		t.Errorf("order %v", order)
	}
	if len(res.Missing) != 2 || res.Missing[0].Reason != MissPrice || res.Missing[1].Reason != MissSplit {
		t.Errorf("missing %+v", res.Missing)
	}
	if g := res.Groups[a.Industry]; g.Count != 11 || *g.MedianPE != 20 || res.PriceDay != "2026-12-18" {
		t.Errorf("%+v, %s", g, res.PriceDay)
	}
}
