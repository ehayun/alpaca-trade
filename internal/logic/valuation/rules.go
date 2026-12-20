// Package valuation screens US stocks by their multiples, with the rules of docs/valuation-screen.md.
// All figures are reported figures; the only estimates are the forward EPS and the PEG.
package valuation

import (
	"cmp"
	"slices"
	"time"

	"alpaca-app/internal/logic/fundamentals"
)

// metrics are the figures of one company at one price.
type metrics struct {
	Listed
	c            *fundamentals.Company
	eps          float64
	pe           float64 // 0 with a loss
	averagePE    *float64
	eps5         *float64 // average yearly EPS of 5 years
	ps           *float64
	growth       *float64 // revenue, the last 4 quarters against the 4 before
	marginChange *float64
	netIncome    float64
	fcf          *float64
	cap          float64
	epsGrew      *bool // the last quarter and the last 4 quarters, each against the year before
	revenueFell  *bool // the last quarter against the quarter before
}

// Screen applies the rules to all companies. The medians come from all of them.
func (r Rules) Screen(companies []*fundamentals.Company, quotes map[string]Quote, now time.Time) *Result {
	res := &Result{
		RunAt: now, DataFrom: now, Rules: r, Rows: []Row{}, Losses: []Loss{}, Traps: []Out{}, Missing: []Out{},
		Groups: map[string]*Group{},
	}
	for _, q := range quotes {
		res.PriceDay = max(res.PriceDay, q.Day)
	}
	var all []metrics
	pes, pss := map[string][]float64{}, map[string][]float64{}
	for _, c := range companies {
		if c.FetchedAt.Before(res.DataFrom) {
			res.DataFrom = c.FetchedAt
		}
		if res.Groups[c.Industry] == nil {
			res.Groups[c.Industry] = &Group{}
		}
		res.Groups[c.Industry].Count++
		m, reason := r.measure(c, quotes[c.Symbol], now)
		if reason != "" {
			res.Missing = append(res.Missing, Out{m.Listed, reason})
			continue
		}
		all = append(all, m)
		if m.pe > 0 {
			pes[c.Industry] = append(pes[c.Industry], m.pe)
		}
		if m.ps != nil {
			pss[c.Industry] = append(pss[c.Industry], *m.ps)
		}
	}
	for name, g := range res.Groups {
		g.MedianPE, g.MedianPS = r.median(pes[name]), r.median(pss[name])
	}

	for _, m := range all {
		g := res.Groups[m.Industry]
		var missing string
		if m.pe == 0 {
			loss, ok, reason := r.loss(m, g)
			missing = reason
			if ok {
				res.Losses = append(res.Losses, loss)
			}
		} else {
			row, ok, trap, reason := r.profit(m, g)
			missing = reason
			if trap != "" {
				res.Traps = append(res.Traps, Out{m.Listed, trap})
			} else if ok {
				res.Rows = append(res.Rows, row)
			}
		}
		if missing != "" {
			res.Missing = append(res.Missing, Out{m.Listed, missing})
		}
	}
	slices.SortStableFunc(res.Rows, func(a, b Row) int {
		if c := cmp.Compare(b.Score, a.Score); c != 0 {
			return c
		}
		if a.PEG == nil || b.PEG == nil { // no PEG comes last
			return cmp.Compare(btoi(a.PEG == nil), btoi(b.PEG == nil))
		}
		return cmp.Compare(*a.PEG, *b.PEG)
	})
	slices.SortStableFunc(res.Losses, func(a, b Loss) int { return cmp.Compare(a.PS/a.MedianPS, b.PS/b.MedianPS) })
	return res
}

// measure computes the figures of a company, or tells which basic figure is missing.
func (r Rules) measure(c *fundamentals.Company, quote Quote, now time.Time) (m metrics, missing string) {
	q, price := c.Quarters, quote.Price
	m = metrics{Listed: Listed{c.Symbol, c.Name, c.Industry, price, quote.Volume}, c: c}
	switch {
	case price <= 0 || daysUntil(quote.Day, now) > r.MaxPriceAge:
		return m, MissPrice
	case quote.Split:
		return m, MissSplit
	case c.Industry == "":
		return m, MissIndustry
	case c.Currency != "USD":
		return m, MissCurrency
	}
	eps := yearly(q, 0, epsOf)
	if eps == nil {
		return m, MissEPS
	}
	if daysUntil(q[0].End, now) > r.MaxReportAge {
		return m, MissOld
	}
	m.eps = *eps
	// Another number of shares (an ADR) or an error in the data. Small values differ a lot without a reason.
	if p := c.EPS; p != nil && max(*p, m.eps) > 0.1 && (min(*p, m.eps) <= 0 || max(*p, m.eps)/min(*p, m.eps) > r.MaxEPSDisparity) {
		return m, MissMismatch
	}
	if m.eps > 0 {
		m.pe = price / m.eps
	}
	m.netIncome = *yearly(q, 0, incomeOf) // epsOf needs it, so it is there
	m.cap = price * *q[0].Shares
	m.fcf = yearly(q, 0, func(q fundamentals.Quarter) *float64 { return q.FCF })

	revenue, before := yearly(q, 0, revenueOf), yearly(q, 4, revenueOf)
	if revenue != nil && *revenue > 0 {
		v := m.cap / *revenue
		m.ps = &v
		if before != nil && *before > 0 {
			growth := *revenue / *before - 1
			m.growth = &growth
			if income := yearly(q, 4, incomeOf); income != nil {
				change := m.netIncome / *revenue - *income / *before
				m.marginChange = &change
			}
		}
	}
	if epsBefore := yearly(q, 4, epsOf); epsBefore != nil { // it also proves that quarter 4 is the same quarter a year ago
		grew := *epsOf(q[0]) > *epsOf(q[4]) && m.eps > *epsBefore
		m.epsGrew = &grew
	}
	if q[0].Revenue != nil && q[1].Revenue != nil {
		fell := *q[0].Revenue < *q[1].Revenue
		m.revenueFell = &fell
	}

	sum, n := 0.0, 0
	for i := range 20 {
		if i >= len(q) || q[i].Price == nil {
			continue
		}
		if e := yearly(q, i, epsOf); e != nil && *e > 0 {
			sum += *q[i].Price / *e
			n++
		}
	}
	if n >= r.MinHistory {
		v := sum / float64(n)
		m.averagePE = &v
	}
	total := 0.0
	for i := 0; i < 20; i += 4 {
		e := yearly(q, i, epsOf)
		if e == nil {
			return m, ""
		}
		total += *e / 5
	}
	m.eps5 = &total
	return m, ""
}

// profit runs steps 3 to 7, the traps and the score. ok is false for a company that fails a step or has a low score.
func (r Rules) profit(m metrics, g *Group) (row Row, ok bool, trap, missing string) {
	c := m.c
	row = Row{
		Listed: m.Listed, PE: m.pe, MedianPE: g.MedianPE,
		AveragePE: m.averagePE, PEG: c.PEG, Points: []int{}, Warnings: []string{},
	}
	warn := func(w string) { row.Warnings = append(row.Warnings, w) }

	pe, peak := m.pe, false
	if m.averagePE == nil {
		warn(WarnNoAverage)
	} else if r.Cyclical(c.Sector, c.Industry) && m.pe < r.CycleRatio**m.averagePE {
		if m.eps5 == nil {
			return row, false, "", MissCycle
		}
		if *m.eps5 <= 0 {
			return row, false, "", "" // a loss over the cycle: not cheaper than its peers
		}
		peak, pe = true, m.Price / *m.eps5
		row.CyclicalPE = &pe
		warn(WarnCycle)
	}

	// Step 3.
	cheap := false
	if g.MedianPE == nil {
		warn(WarnSmall)
	} else {
		ratio := pe / *g.MedianPE
		if ratio >= 1 {
			return row, false, "", ""
		}
		cheap = ratio < r.CheapRatio
	}
	// Step 5.
	growing := false
	if c.ForwardEPS == nil {
		warn(WarnNoForward)
	} else {
		if *c.ForwardEPS <= 0 {
			return row, false, "", ""
		}
		forward := m.Price / *c.ForwardEPS
		ratio := forward / m.pe
		row.ForwardPE, row.ForwardRatio = &forward, &ratio
		if ratio > r.DeclineRatio {
			return row, false, "", ""
		}
		growing = ratio <= r.GrowthRatio
	}
	// Step 7.
	if m.pe > r.HighPE && !(row.ForwardPE != nil && *row.ForwardPE <= r.HighForwardPE &&
		m.growth != nil && *m.growth >= r.HighGrowth && c.PEG != nil && *c.PEG <= r.HighPEG) {
		return row, false, "", ""
	}

	point := func(n int, ok bool) {
		if ok {
			row.Points = append(row.Points, n)
		}
	}
	oneOff := m.fcf != nil && m.netIncome >= r.OneOffRatio**m.fcf
	if oneOff {
		warn(WarnOneOff)
	}
	point(1, cheap && !oneOff)
	point(2, m.averagePE != nil && pe < *m.averagePE)
	// Step 6.
	point(3, growing && m.epsGrew != nil && *m.epsGrew)
	if growing && m.epsGrew == nil {
		warn(WarnNoGrowth)
	} else if growing && !*m.epsGrew {
		warn(WarnUnconfirmed)
	}
	if c.PEG == nil {
		warn(WarnNoPEG)
	}
	point(4, c.PEG != nil && *c.PEG <= r.PEG)
	if m.fcf == nil {
		warn(WarnNoFCF)
	} else {
		v := *m.fcf / m.cap
		row.FCFYield = &v
		point(5, v >= r.FCFYield)
	}
	if c.Sector == "Financial Services" {
		warn(WarnFinance)
	}
	row.Score = len(row.Points)

	// A trap is told only for a company that the table would show without it.
	if peak && (m.revenueFell == nil || *m.revenueFell) && row.Score >= r.MinScore {
		if m.revenueFell == nil {
			return row, false, "", MissCycle
		}
		return row, false, TrapCycle, ""
	}
	if oneOff && cheap && row.Score == r.MinScore-1 {
		return row, false, TrapOneOff, ""
	}
	return row, row.Score >= r.MinScore, "", ""
}

// loss is step 8.
func (r Rules) loss(m metrics, g *Group) (l Loss, ok bool, missing string) {
	if m.ps == nil || m.growth == nil || m.marginChange == nil {
		return l, false, MissRevenue
	}
	if g.MedianPS == nil {
		return l, false, MissPeers
	}
	l = Loss{
		Listed: m.Listed,
		PS:     *m.ps, MedianPS: *g.MedianPS, Growth: *m.growth, MarginChange: *m.marginChange,
	}
	return l, l.PS < l.MedianPS && l.Growth >= r.LossGrowth && l.MarginChange > 0, ""
}

func (r Rules) median(v []float64) *float64 {
	if len(v) < r.MinIndustry {
		return nil
	}
	v = slices.Sorted(slices.Values(v))
	m := (v[(len(v)-1)/2] + v[len(v)/2]) / 2
	return &m
}

func incomeOf(q fundamentals.Quarter) *float64  { return q.NetIncome }
func revenueOf(q fundamentals.Quarter) *float64 { return q.Revenue }

func epsOf(q fundamentals.Quarter) *float64 {
	if q.NetIncome == nil || q.Shares == nil {
		return nil
	}
	v := *q.NetIncome / *q.Shares
	return &v
}

// yearly adds 4 quarters in a row from index i on; nil when one is missing.
// With i = 4 it also checks that the quarters continue from the 4 before them.
func yearly(q []fundamentals.Quarter, i int, value func(fundamentals.Quarter) *float64) *float64 {
	if len(q) < i+4 {
		return nil
	}
	sum := 0.0
	for j := i; j < i+4; j++ {
		v := value(q[j])
		if v == nil || j > 0 && !follows(q[j].End, q[j-1].End) {
			return nil
		}
		sum += *v
	}
	return &sum
}

// follows tells if one quarter ends about 3 months after the other.
func follows(before, after string) bool {
	a, err1 := time.Parse(time.DateOnly, before)
	b, err2 := time.Parse(time.DateOnly, after)
	days := b.Sub(a).Hours() / 24
	return err1 == nil && err2 == nil && days > 75 && days < 110
}

// daysUntil counts the days from a day until now. A day that is not valid is very long ago.
func daysUntil(day string, now time.Time) int {
	t, _ := time.Parse(time.DateOnly, day)
	return int(now.Sub(t).Hours() / 24)
}

// Cyclical tells if the profit of an industry goes up and down with the economy or with prices.
func (r Rules) Cyclical(sector, industry string) bool {
	return slices.Contains(r.CyclicalSectors, sector) || slices.Contains(r.CyclicalIndustries, industry)
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}
