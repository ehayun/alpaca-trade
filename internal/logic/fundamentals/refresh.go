package fundamentals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"alpaca-app/internal/logic/jsonfile"
	"alpaca-app/internal/model"
)

const (
	maxAge      = 7 * 24 * time.Hour
	historyDays = 6*365 + 90             // weekly candles for 20 report dates, with room for late reports
	chunkSize   = 100                    // symbols per Alpaca request
	workers     = 8                      // requests to the provider at the same time
	perCompany  = 100 * time.Millisecond // 600 a minute; EODHD allows 1000
	perCandles  = 2 * time.Second        // 3 to 4 Alpaca requests for one chunk; leaves room for the page and the scans
	retryEvery  = time.Hour              // after a refresh that did not finish, e.g. when the daily quota ended
)

// Store is the content of the data file.
type Store struct {
	CompletedAt time.Time            `json:"completedAt"` // end of the last refresh that went over all symbols
	Companies   map[string]*Company  `json:"companies"`
	NoData      map[string]time.Time `json:"noData"` // symbols the provider does not know, and when it said so
}

// Status is the progress of the refresh.
type Status struct {
	Enabled     bool       `json:"enabled"` // there is a key
	Running     bool       `json:"running"`
	Done        int        `json:"done"`
	Total       int        `json:"total"`
	Companies   int        `json:"companies"` // in the data file
	CompletedAt *time.Time `json:"completedAt"`
	Failed      bool       `json:"failed"` // the last refresh stopped; it goes on in an hour
}

// Refresher keeps the data file up to date. Listed and Weekly come from Alpaca.
type Refresher struct {
	File     string
	Provider Provider // nil without a key
	Listed   func(ctx context.Context) ([]string, error)
	Weekly   func(ctx context.Context, symbols []string, days int) (map[string][]model.Candle, error)

	mu     sync.Mutex
	store  *Store
	status Status
	pace   time.Duration // tests set it to skip the waits
}

func (r *Refresher) load() (*Store, error) {
	if r.store != nil {
		return r.store, nil
	}
	s := &Store{}
	data, err := os.ReadFile(r.File)
	if err == nil {
		err = json.Unmarshal(data, s)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read %s: %w", r.File, err)
	}
	if s.Companies == nil {
		s.Companies = map[string]*Company{}
	}
	if s.NoData == nil {
		s.NoData = map[string]time.Time{}
	}
	r.store = s
	return s, nil
}

// Companies returns the companies in the data file, sorted by symbol.
// A company is replaced, never changed in place, so sharing it is safe.
func (r *Refresher) Companies() ([]*Company, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, err := r.load()
	if err != nil {
		return nil, err
	}
	out := make([]*Company, 0, len(s.Companies))
	for _, c := range s.Companies {
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b *Company) int { return strings.Compare(a.Symbol, b.Symbol) })
	return out, nil
}

func (r *Refresher) Status() Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	st := r.status
	st.Enabled = r.Provider != nil
	if s, err := r.load(); err == nil {
		st.Companies = len(s.Companies)
		if !s.CompletedAt.IsZero() {
			at := s.CompletedAt
			st.CompletedAt = &at
		}
	}
	return st
}

// Run refreshes the data once a week until ctx ends. A refresh that stopped goes on where it was, an hour later.
func (r *Refresher) Run(ctx context.Context) {
	if r.Provider == nil {
		return
	}
	for {
		if err := r.Refresh(ctx); err != nil {
			g.Log().Errorf(ctx, "refresh company data: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(retryEvery):
		}
	}
}

// Refresh gets every company that is older than a week, when the last full refresh is.
func (r *Refresher) Refresh(ctx context.Context) (err error) {
	r.mu.Lock()
	s, err := r.load()
	if err != nil || time.Since(s.CompletedAt) < maxAge {
		r.mu.Unlock()
		return err
	}
	r.status = Status{Running: true}
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.status.Running, r.status.Failed = false, err != nil
	}()

	symbols, err := r.universe(ctx)
	if err != nil {
		return err
	}
	var due []string
	r.mu.Lock()
	for _, sym := range symbols {
		old := s.NoData[sym]
		if c := s.Companies[sym]; c != nil {
			old = c.FetchedAt
		}
		if time.Since(old) > maxAge-24*time.Hour { // a day less, or a slow refresh would move some companies to the next week
			due = append(due, sym)
		}
	}
	r.status.Total, r.status.Done = len(symbols), len(symbols)-len(due)
	r.mu.Unlock()

	failed := 0
	for i := 0; i < len(due); i += chunkSize {
		n, err := r.chunk(ctx, s, due[i:min(i+chunkSize, len(due))])
		failed += n
		if i/chunkSize%5 == 4 || err != nil {
			if saveErr := r.save(s); saveErr != nil {
				return saveErr
			}
		}
		if err != nil {
			return err
		}
	}
	r.mu.Lock()
	for sym := range s.Companies { // not listed any more
		if _, ok := slices.BinarySearch(symbols, sym); !ok {
			delete(s.Companies, sym)
		}
	}
	ok := failed*100 <= len(symbols) // a few companies that fail wait for the next week
	if ok {
		s.CompletedAt = time.Now()
	}
	r.mu.Unlock()
	if err := r.save(s); err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%d companies failed", failed)
	}
	return nil
}

// universe is every company that the provider calls a common stock or an ADR and that trades in Alpaca.
func (r *Refresher) universe(ctx context.Context) ([]string, error) {
	listed, err := r.Listed(ctx)
	if err != nil {
		return nil, fmt.Errorf("listed stocks: %w", err)
	}
	stocks, err := r.Provider.Symbols(ctx)
	if err != nil {
		return nil, err
	}
	slices.Sort(stocks)
	slices.Sort(listed)
	out := slices.DeleteFunc(slices.Compact(listed), func(s string) bool {
		_, ok := slices.BinarySearch(stocks, s)
		return !ok
	})
	if len(out) == 0 {
		return nil, errors.New("no stocks in both lists")
	}
	return out, nil
}

// chunk gets some companies and their prices at the report dates. One company that fails does not stop
// the others; ErrStop and a failure of the prices do.
func (r *Refresher) chunk(ctx context.Context, s *Store, symbols []string) (failed int, err error) {
	got := make([]*Company, len(symbols))
	errs := make([]error, len(symbols))
	var wg sync.WaitGroup
	slots := make(chan struct{}, workers)
	for i, sym := range symbols {
		if ctx.Err() != nil {
			break
		}
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			got[i], errs[i] = r.Provider.Company(ctx, sym)
		})
		r.wait(perCompany)
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	var known []string
	for i, err := range errs {
		switch {
		case errors.Is(err, ErrStop):
			return 0, err
		case err == nil:
			known = append(known, symbols[i])
		case !errors.Is(err, ErrNoData):
			failed++
			g.Log().Warningf(ctx, "company data %s: %v", symbols[i], err)
		}
	}
	if len(known) > 0 {
		candles, err := r.Weekly(ctx, known, historyDays)
		if err != nil {
			return failed, fmt.Errorf("weekly candles: %w", err)
		}
		for _, c := range got {
			if c != nil {
				addPrices(c, candles[c.Symbol])
			}
		}
		r.wait(perCandles)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, sym := range symbols {
		switch {
		case errs[i] == nil:
			s.Companies[sym] = got[i]
			delete(s.NoData, sym)
		case errors.Is(errs[i], ErrNoData):
			delete(s.Companies, sym)
			s.NoData[sym] = time.Now()
		}
	}
	r.status.Done += len(symbols)
	return failed, nil
}

func (r *Refresher) wait(d time.Duration) {
	if r.pace == 0 {
		time.Sleep(d)
	}
}

func (r *Refresher) save(s *Store) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return jsonfile.Write(r.File, s)
}

// addPrices sets the price of each quarter: the close of the week of its report.
func addPrices(c *Company, weeks []model.Candle) {
	if len(weeks) > 0 {
		c.Week, c.WeekOpen = weeks[len(weeks)-1].Time, weeks[len(weeks)-1].Open
	}
	for i := range c.Quarters {
		q := &c.Quarters[i]
		if q.Report == "" {
			continue
		}
		for j := len(weeks) - 1; j >= 0; j-- {
			if weeks[j].Time <= q.Report { // the candle has the day its week starts
				if daysBetween(weeks[j].Time, q.Report) < 7 {
					price := weeks[j].Close
					q.Price = &price
				}
				break
			}
		}
	}
}

func daysBetween(from, to string) int {
	a, _ := time.Parse(time.DateOnly, from)
	b, _ := time.Parse(time.DateOnly, to)
	return int(b.Sub(a).Hours() / 24)
}
