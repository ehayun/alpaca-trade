// Package fundamentals keeps the reported figures of US-listed companies in a local file and refreshes them
// once a week. The figures come from a Provider (EODHD); the prices at the report dates come from Alpaca.
package fundamentals

import (
	"context"
	"errors"
	"time"
)

// keepQuarters is enough for 20 yearly sums of 4 quarters (23), and one more.
const keepQuarters = 24

// Quarter is one reported quarter, in the currency of the reports. A nil figure is not known.
type Quarter struct {
	End       string   `json:"end"`              // last day of the quarter, YYYY-MM-DD
	Report    string   `json:"report,omitempty"` // day of the report
	Revenue   *float64 `json:"revenue,omitempty"`
	NetIncome *float64 `json:"netIncome,omitempty"`
	FCF       *float64 `json:"fcf,omitempty"`
	Shares    *float64 `json:"shares,omitempty"` // diluted, adjusted for splits
	Price     *float64 `json:"price,omitempty"`  // close of the week of the report, adjusted for splits
}

// Company is what the valuation screen needs of one company.
type Company struct {
	Symbol     string    `json:"symbol"` // as in Alpaca, e.g. BRK.B
	Name       string    `json:"name"`
	Sector     string    `json:"sector"`
	Industry   string    `json:"industry"`
	Currency   string    `json:"currency"`             // of the reports
	EPS        *float64  `json:"eps,omitempty"`        // of the last 4 quarters, as the provider has it; a check on our own sum
	ForwardEPS *float64  `json:"forwardEps,omitempty"` // consensus estimate for the next 12 months
	PEG        *float64  `json:"peg,omitempty"`
	Quarters   []Quarter `json:"quarters"`           // newest first
	Week       string    `json:"week,omitempty"`     // first trading day of the last week with a price
	WeekOpen   float64   `json:"weekOpen,omitempty"` // and its open; another open for that day later means a split
	FetchedAt  time.Time `json:"fetchedAt"`
}

// Provider is a source of company figures.
type Provider interface {
	// Symbols lists the common stocks and ADRs on US exchanges, in the spelling of Alpaca.
	Symbols(ctx context.Context) ([]string, error)
	// Company returns ErrNoData when the source does not know the symbol.
	Company(ctx context.Context, symbol string) (*Company, error)
}

var (
	ErrNoData = errors.New("no data for the symbol")
	// ErrStop is an error that every other symbol would get too: a wrong key or no quota left.
	ErrStop = errors.New("the provider refuses")
)
