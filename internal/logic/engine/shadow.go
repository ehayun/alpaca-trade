package engine

import (
	"hash/fnv"
	"math"
	"slices"
	"strings"
)

// The shadow book fills the entries of the sleeves on the candles that came after them, with costs that Alpaca
// paper fills do not have (they fill at the quote, with no slippage, queue or impact):
//   - A signal is known only after the close, so every order is for the next candle.
//   - A limit order (at the signal close) fills only when the price trades through it by a tick; a touch is not
//     enough. Of the orders that traded through, a share MissRate still misses: the queue was ahead of us.
//   - A market order (a pair entry, a rule exit) fills at the next open; a stop fills at the stop, or at the open
//     after a gap. Both pay slippage: at least SlipMin, plus 5% of the range of the candle.
//
// The same code runs the backtest of the validation and the live shadow book, so both have the same costs.

const tick = 0.01

// position is one trade of the shadow book.
type position struct {
	Sleeve, Symbol, Other string
	Long                  bool
	Entry, Exit           float64 // prices of Symbol, after slippage
	EntryIdx, ExitIdx     int     // candles of the entry and of the exit, in the series of the entry
	EntryDay, ExitDay     string
	ReturnPct             float64 // after costs; for a pair, the average of the two legs
	RiskPct               float64 // planned risk, the distance to the stop as a share of the entry; 0 for a pair
	SlipBps               float64
	Reason                string
	Open                  bool // not closed at the end of the data; ReturnPct is at the last close
}

// fillStats count the orders of the shadow book.
type fillStats struct {
	Placed     int     `json:"placed"`
	Filled     int     `json:"filled"`
	Missed     int     `json:"missed"`     // traded through, lost in the queue
	NotReached int     `json:"notReached"` // the price did not trade through the limit
	SlipBps    float64 `json:"slipBps"`    // average slippage of the market and stop fills
	slipSum    float64
	slipN      int
}

func (f *fillStats) slip(bps float64) {
	f.slipSum += bps
	f.slipN++
	f.SlipBps = f.slipSum / float64(f.slipN)
}

// missed is the queue: a fixed share of the orders, chosen by a hash, so a run gives the same result again.
func missed(e entry, p Params) bool {
	h := fnv.New32a()
	h.Write([]byte(e.Sleeve + e.Symbol + e.c[e.Index].Time))
	return float64(h.Sum32()%10000)/10000 < p.MissRate
}

// slipBps of a market fill on a candle: the least slippage, plus 5% of the range of the candle.
func slipBps(p Params, high, low, price float64) float64 {
	return p.SlipMin + 0.05*10000*(high-low)/price
}

// withSlip moves a price against the order: a buy pays more, a sell gets less.
func withSlip(price, bps float64, buy bool) float64 {
	if buy {
		return price * (1 + bps/10000)
	}
	return price * (1 - bps/10000)
}

// simulate fills and closes the entries. One position for each sleeve and symbol (or pair) at a time.
func simulate(entries []entry, p Params) ([]position, fillStats) {
	slices.SortFunc(entries, func(a, b entry) int {
		if c := strings.Compare(a.Sleeve+a.Symbol+"/"+a.Other, b.Sleeve+b.Symbol+"/"+b.Other); c != 0 {
			return c
		}
		return a.Index - b.Index
	})
	var out []position
	var st fillStats
	busy := map[string]int{} // the candle where the position of a sleeve and symbol ends
	for _, e := range entries {
		key := e.Sleeve + e.Symbol + "/" + e.Other
		if end, ok := busy[key]; ok && e.Index <= end {
			continue
		}
		if t, ok := fill(e, p, &st); ok {
			busy[key] = t.ExitIdx
			out = append(out, t)
		}
	}
	return out, st
}

// fill opens one entry on the next candle and runs it to its exit.
func fill(e entry, p Params, st *fillStats) (position, bool) {
	c := e.c
	t := position{Sleeve: e.Sleeve, Symbol: e.Symbol, Other: e.Other, Long: e.Long}
	j := e.Index + 1
	if j >= len(c) {
		return t, false // the order is for the next candle, which is not here yet
	}
	x := c[j]
	if e.Limit {
		st.Placed++
		limit := c[e.Index].Close
		through := e.Long && x.Low < limit-tick || !e.Long && x.High > limit+tick
		switch {
		case !through:
			st.NotReached++
			return t, false
		case missed(e, p):
			st.Missed++
			return t, false
		}
		st.Filled++
		t.Entry = limit
		if e.Long && x.Open < limit || !e.Long && x.Open > limit {
			t.Entry = x.Open // the market opened past the limit
		}
	} else {
		bps := slipBps(p, x.High, x.Low, x.Open)
		st.slip(bps)
		t.SlipBps += bps
		t.Entry = withSlip(x.Open, bps, e.Long)
	}
	t.EntryIdx, t.EntryDay = j, x.Time
	hasStop := !math.IsNaN(e.Stop) && e.Stop > 0
	if hasStop {
		t.RiskPct = math.Abs(t.Entry-e.Stop) / t.Entry
	}
	ruleExit := false // the rule fired on the close before: a market order at this open
	for k := j; k < len(c); k++ {
		x := c[k]
		price, reason := 0.0, ""
		switch {
		case ruleExit:
			price, reason = x.Open, t.Reason
		case hasStop && (e.Long && x.Low <= e.Stop || !e.Long && x.High >= e.Stop):
			price, reason = e.Stop, "סטופ"
			if e.Long && x.Open < e.Stop || !e.Long && x.Open > e.Stop {
				price = x.Open // a gap past the stop
			}
		}
		if reason != "" {
			t.close(e, p, st, k, price, reason)
			return t, true
		}
		if ok, why := e.exit(k); ok {
			ruleExit, t.Reason = true, why
		} else if k-j+1 >= e.Hold {
			ruleExit, t.Reason = true, "זמן"
		}
	}
	last := len(c) - 1 // still open: at the last close
	t.Open, t.ExitIdx, t.ExitDay, t.Exit, t.Reason = true, last, c[last].Time, c[last].Close, ""
	t.ReturnPct = legReturn(t.Entry, t.Exit, e.Long)
	if e.o != nil {
		t.ReturnPct = (t.ReturnPct + legReturn(e.o[j].Open, e.o[last].Close, !e.Long)) / 2
	}
	return t, true
}

// close ends the position on candle k at price, with slippage; a pair closes its other leg at the same open.
func (t *position) close(e entry, p Params, st *fillStats, k int, price float64, reason string) {
	x := e.c[k]
	bps := slipBps(p, x.High, x.Low, price)
	st.slip(bps)
	t.SlipBps += bps
	t.Exit = withSlip(price, bps, !e.Long)
	t.ExitIdx, t.ExitDay, t.Reason = k, x.Time, reason
	t.ReturnPct = legReturn(t.Entry, t.Exit, e.Long)
	if o := e.o; o != nil {
		j := t.EntryIdx
		ob, xb := slipBps(p, o[j].High, o[j].Low, o[j].Open), slipBps(p, o[k].High, o[k].Low, o[k].Open)
		st.slip(ob)
		st.slip(xb)
		t.SlipBps += ob + xb
		other := legReturn(withSlip(o[j].Open, ob, !e.Long), withSlip(o[k].Open, xb, e.Long), !e.Long)
		t.ReturnPct = (t.ReturnPct + other) / 2
	}
}

func legReturn(entry, exit float64, long bool) float64 {
	if long {
		return 100 * (exit/entry - 1)
	}
	return 100 * (1 - exit/entry)
}
