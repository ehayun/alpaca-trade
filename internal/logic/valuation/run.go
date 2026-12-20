package valuation

import (
	"context"
	"math"
	"sync"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"alpaca-app/internal/consts"
	"alpaca-app/internal/logic/fundamentals"
	"alpaca-app/internal/model"
)

const (
	priceDays  = 45  // calendar days of daily candles: enough for 20 trading days and a holiday week
	volumeDays = 20  // trading days of the average volume
	chunkSize  = 100 // symbols per request; 45 days of them fit one page
	perChunk   = 400 * time.Millisecond
)

// Status is the state of the screen, with the last result.
type Status struct {
	Running bool                `json:"running"`
	Failed  bool                `json:"failed"`
	Done    int                 `json:"done"`
	Total   int                 `json:"total"`
	Data    fundamentals.Status `json:"data"`
	Result  *Result             `json:"result"` // kept in memory only
}

// Runner screens in the background, one screen at a time.
type Runner struct {
	Rules   Rules
	Data    *fundamentals.Refresher
	Candles func(ctx context.Context, symbols []string, days int, weekly bool) (map[string][]model.Candle, error)

	mu     sync.Mutex
	status Status
}

// Status leaves the result out while a new screen runs: the page has it, and it is large.
func (r *Runner) Status() Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.status
	s.Data = r.Data.Status()
	if s.Running {
		s.Result = nil
	}
	return s
}

// Start begins a screen; it does nothing while one runs.
func (r *Runner) Start(ctx context.Context) (Status, error) {
	companies, err := r.Data.Companies()
	if err != nil {
		return Status{}, err
	}
	if len(companies) == 0 {
		return Status{}, gerror.NewCode(consts.CodeUser, "עדיין אין נתוני דוחות, ולכן אי אפשר לסנן")
	}
	r.mu.Lock()
	if !r.status.Running {
		r.status.Running, r.status.Failed, r.status.Done, r.status.Total = true, false, 0, len(companies)
		go r.run(context.WithoutCancel(ctx), companies) // the screen goes on after the request
	}
	r.mu.Unlock()
	return r.Status(), nil
}

func (r *Runner) run(ctx context.Context, companies []*fundamentals.Company) {
	var res *Result
	defer func() {
		if p := recover(); p != nil {
			g.Log().Errorf(ctx, "valuation screen: panic: %v", p)
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		r.status.Running, r.status.Failed = false, res == nil
		if res != nil {
			r.status.Result = res
		}
	}()
	quotes := make(map[string]Quote, len(companies))
	for i := 0; i < len(companies); i += chunkSize {
		next := time.Now().Add(perChunk)
		chunk := companies[i:min(i+chunkSize, len(companies))]
		symbols := make([]string, len(chunk))
		for j, c := range chunk {
			symbols[j] = c.Symbol
		}
		candles, err := r.Candles(ctx, symbols, priceDays, false)
		if err != nil { // without all the prices the medians are wrong
			g.Log().Errorf(ctx, "valuation screen: prices: %v", err)
			return
		}
		for _, c := range chunk {
			if q, ok := quoteOf(c, candles[c.Symbol]); ok {
				quotes[c.Symbol] = q
			}
		}
		r.mu.Lock()
		r.status.Done = i + len(chunk)
		r.mu.Unlock()
		time.Sleep(time.Until(next))
	}
	res = r.Rules.Screen(companies, quotes, time.Now())
}

// quoteOf gets the last close and the average volume, and finds a split after the figures were fetched.
func quoteOf(c *fundamentals.Company, days []model.Candle) (q Quote, ok bool) {
	if len(days) == 0 {
		return q, false
	}
	last := days[len(days)-1]
	q = Quote{Price: last.Close, Day: last.Time}
	recent := days[max(0, len(days)-volumeDays):]
	for _, d := range recent {
		q.Volume += d.Close * float64(d.Volume) / float64(len(recent))
	}
	if c.WeekOpen > 0 && days[0].Time <= c.Week {
		for _, d := range days {
			if d.Time >= c.Week { // the first day of that week: the same open, unless a split changed the history
				q.Split = math.Abs(d.Open/c.WeekOpen-1) > 0.05
				break
			}
		}
	}
	return q, true
}
